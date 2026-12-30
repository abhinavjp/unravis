package blackbox

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// rv1Store is a store holding the given samples (oldest first) as finished hours.
func rv1Store(t *testing.T, samples []Sample) (*Store, *clock, string) {
	t.Helper()
	dir, clk := logTempDir(t), &clock{t: samples[0].T}
	s := openT(t, dir, "store", clk)
	for _, smp := range samples {
		clk.t = smp.T
		if err := s.Append(smp, ""); err != nil {
			t.Fatal(err)
		}
	}
	// One sample in the hour after, so every hour of samples is a finished one (the file being written has no summary).
	clk.t = samples[len(samples)-1].T.Truncate(time.Hour).Add(time.Hour)
	if err := s.Append(Sample{V: FormatVersion, Run: "r1", Seq: 1 << 40, T: clk.t, CPU: sumF(1)}, ""); err != nil {
		t.Fatal(err)
	}
	clk.t = clk.t.Add(2 * time.Hour)
	return s, clk, dir
}

func rv1Minute(t *testing.T, s *Store, dir string, from, to, now time.Time) (Rollup, MinuteReport) {
	t.Helper()
	r, rep, err := ReadMinuteRollup(context.Background(), NewFolderSource(Location{Kind: LocFolder, Path: dir}), s.Manifest(), from, to, now)
	if err != nil {
		t.Fatal(err)
	}
	return r, rep
}

// rv1Pools is hours of one sample every 15 s with the given application pools, each with a queue row and a pool row.
func rv1Pools(start time.Time, hours int, pools func(hour int) []string) []Sample {
	var out []Sample
	for i := range hours * 240 {
		m := i / 4
		s := Sample{V: FormatVersion, Run: "r1", Seq: uint64(i + 1), T: start.Add(time.Duration(i) * 15 * time.Second), CPU: sumF(float64(m % 50)), HTTP: &HTTPGroup{}}
		for p, pool := range pools(m / 60) {
			s.HTTP.Queues = append(s.HTTP.Queues, HTTPQueue{Pool: pool, CurrentQueueSize: sumF(float64((m + p) % 7)), MaxQueueItemAge: sumF(1), RejectedRequests: sumF(2), ArrivalRate: sumF(float64(m))})
			s.HTTP.Pools = append(s.HTTP.Pools, AppPoolWAS{Pool: pool, State: sumF(3), WorkerProcesses: sumF(1), Recycles: sumF(float64(m / 30))})
		}
		out = append(out, s)
	}
	return out
}

// M1: a build that panics is a failed build of that hour (written to the diag line, not built again while the recording
// is as it was); the other hours are built and the pass, and so the recorder, goes on.
func TestBL1009ReviewAPanicInOneHoursBuildFailsThatHourOnly(t *testing.T) {
	realSummaryRunner(t)
	g := newSumRig(t, 5)
	bad := g.s.Manifest().Files[1].Name
	builds := 0
	summaryBuildProbe = func(f FileEntry) {
		if f.Name == bad {
			builds++
			panic("boom in " + f.Name)
		}
	}
	t.Cleanup(func() { summaryBuildProbe = nil })
	res := g.pass(100)
	if res.Panics != 1 || res.Failed != 1 || !strings.Contains(res.Panic, "boom") || res.Built == 0 {
		t.Fatalf("pass = %+v", res)
	}
	for _, n := range g.summaries() {
		if n == SummaryNameOf(bad) {
			t.Fatal("the hour whose build panicked has a summary")
		}
	}
	if again := g.pass(100); builds != 1 || again.Failed != 1 || again.Panics != 0 {
		t.Fatalf("the hour was built again: %d builds, %+v", builds, again)
	}
}

// M1: a panic anywhere else in the pass ends that pass with a diag line; it never leaves the goroutine.
func TestBL1009ReviewAPanicInThePassNeverLeavesItsGoroutine(t *testing.T) {
	realSummaryRunner(t)
	dir := logTempDir(t)
	r := &Recorder{}
	r.o.Diag = OpenDiagLog(dir, nil)
	r.summaryPass(func() SummaryPass { panic("the_pass_fell_over") })
	r.summaryPass(func() SummaryPass { return SummaryPass{Failed: 1, Panics: 1, Panic: "one hour fell over"} })
	r.o.Diag.Close()
	data, err := os.ReadFile(filepath.Join(dir, DiagFileName)) //nolint:gosec // G304: the test's own folder
	if err != nil || !strings.Contains(string(data), "the_pass_fell_over") || !strings.Contains(string(data), "one_hour_fell_over") {
		t.Fatalf("diag = %q, %v", data, err)
	}
	(&Recorder{}).summaryPass(func() SummaryPass { panic("no diag log") })
}

// M2: the recorder's pass goes through summaryRunner (one step below normal on Windows, see the Windows test), and a build
// in flight never holds the lock a sample needs.
func TestBL1009ReviewThePassRunsOnItsOwnRunnerAndABuildNeverBlocksASample(t *testing.T) {
	var through atomic.Int32
	was := summaryRunner
	summaryRunner = func(f func()) { through.Add(1); f() }
	t.Cleanup(func() { summaryRunner = was })
	g := newRig(t, func(c *Config) { c.Summaries = SummariesOnOff(true) })
	g.r.Tick(g.clk.t)
	for range 2*60*4 + 16 {
		g.tick(15 * time.Second)
	}
	waitSummaries(t, g.r)
	if through.Load() == 0 {
		t.Fatal("no summary pass went through summaryRunner")
	}

	h := newSumRig(t, 4)
	entered, release := make(chan struct{}), make(chan struct{})
	var once atomic.Bool
	summaryBuildProbe = func(FileEntry) {
		if once.CompareAndSwap(false, true) {
			close(entered)
			<-release
		}
	}
	t.Cleanup(func() { summaryBuildProbe = nil })
	done := make(chan SummaryPass)
	go func() { done <- h.pass(100) }()
	<-entered
	appended := make(chan error, 1)
	go func() {
		appended <- h.s.Append(Sample{V: FormatVersion, Run: "store", Seq: 1 << 40, T: h.clk.t, CPU: sumF(1)}, "")
	}()
	select {
	case err := <-appended:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a sample waited for a summary build")
	}
	close(release)
	<-done
}

// M3: a minute read holds the answer and one hour, and the answer is bounded: with many figures it answers the newest
// hours, says so through Limited and CoveredFrom, and the rest can be asked for.
func TestBL1009ReviewAMinuteReadWithManyFiguresIsBounded(t *testing.T) {
	start := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	var pools []string
	for p := range 115 {
		pools = append(pools, fmt.Sprintf("pool-%03d", p))
	}
	const hours = 6
	s, clk, dir := rv1Store(t, rv1Pools(start, hours, func(int) []string { return pools }))
	if res := s.SummarizePass(clk.t, SummaryOptions{NoRest: true, MaxBuild: 100}); res.Built != hours || res.Marked != 0 {
		t.Fatalf("pass = %+v", res)
	}
	end := start.Add(hours * time.Hour)
	whole, rep := rv1Minute(t, s, dir, start, end, clk.t)
	if rep.Limited || rep.SummaryHours != hours || len(whole) < 800 {
		t.Fatalf("the whole read: %d figures, %+v", len(whole), rep)
	}
	perHour := int64(len(whole)) * 60 * minuteBinBytes
	was := minuteRollupBudget
	minuteRollupBudget = perHour*2 - 1 // two hours fit, never a third
	t.Cleanup(func() { minuteRollupBudget = was })
	part, rep := rv1Minute(t, s, dir, start, end, clk.t)
	if !rep.Limited || !rep.CoveredFrom.Equal(end.Add(-2*time.Hour)) || rep.SummaryHours != 2 || rep.Raw.OmittedFiles != hours-2 {
		t.Fatalf("limited read: %+v", rep)
	}
	var held int64
	for key, fig := range part {
		held += int64(len(fig.Bins)) * minuteBinBytes
		want := whole[key].Bins[len(whole[key].Bins)-len(fig.Bins):]
		if len(fig.Bins) != 120 || fig.Bins[0] != want[0] || fig.Bins[119] != want[119] || fig.Bins[0].T.Before(rep.CoveredFrom) {
			t.Fatalf("%s: %d bins from %v", key, len(fig.Bins), fig.Bins[0].T)
		}
	}
	if held > minuteRollupBudget+perHour || len(part) != len(whole) || len(rep.Samples) != 120 {
		t.Fatalf("held %d bytes over a budget of %d; %d figures; %d sample minutes", held, minuteRollupBudget, len(part), len(rep.Samples))
	}
	rest, rep := rv1Minute(t, s, dir, start, rep.CoveredFrom, clk.t)
	if !rep.Limited || !rep.CoveredFrom.Equal(end.Add(-4*time.Hour)) || len(rest["cpu"].Bins) != 120 {
		t.Fatalf("the next read: %+v", rep)
	}
}

// M4: a pool has one spelling across the hours of a read, as in one fold of the raw samples: the oldest wins, whether an
// hour comes from its summary or from its raw samples.
func TestBL1009ReviewAPoolHasOneSpellingAcrossHours(t *testing.T) {
	start := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	samples := rv1Pools(start, 3, func(hour int) []string {
		if hour == 0 {
			return []string{"ApiPool", "other.pool"}
		}
		return []string{"apipool", "other.pool"}
	})
	s, clk, dir := rv1Store(t, samples)
	if res := s.SummarizePass(clk.t, SummaryOptions{NoRest: true, MaxBuild: 100}); res.Built != 3 {
		t.Fatalf("pass = %+v", res)
	}
	want := FoldRollup(samples)
	check := func(what string, summaryHours int) {
		t.Helper()
		got, rep := rv1Minute(t, s, dir, start, start.Add(3*time.Hour), clk.t)
		if rep.SummaryHours != summaryHours {
			t.Fatalf("%s: %+v", what, rep)
		}
		for key := range got {
			if strings.Contains(key, "apipool") {
				t.Fatalf("%s: a second spelling of the pool: %s", what, key)
			}
		}
		if len(got["http.ApiPool.currentQueueSize"].Bins) != 180 || len(got["http.ApiPool.poolRecycles"].Bins) != 180 {
			t.Fatalf("%s: the pool is not one line of 180 minutes", what)
		}
		sumEqual(t, what, got, want)
	}
	check("all from summaries", 3)
	if err := os.Remove(filepath.Join(dir, SummaryNameOf(FileNameFor(start.Add(time.Hour))))); err != nil {
		t.Fatal(err)
	}
	check("the middle hour from raw samples", 2)
	// Only the later spelling in the window: it is kept as it is.
	got, _ := rv1Minute(t, s, dir, start.Add(time.Hour), start.Add(3*time.Hour), clk.t)
	if got["http.apipool.currentQueueSize"] == nil || got["http.ApiPool.currentQueueSize"] != nil {
		t.Fatal("a window with one spelling was respelled")
	}
}

// L1: a build that failed on a write is tried again later (not at once, and not only after a restart); the hour is not
// latched as one the fold cannot read.
func TestBL1009ReviewAFailedWriteIsTriedAgainWithABackoff(t *testing.T) {
	g := newSumRig(t, 3)
	bad := g.s.Manifest().Files[0]
	blocker := filepath.Join(g.dir, SummaryNameOf(bad.Name))
	if err := os.MkdirAll(filepath.Join(blocker, "x"), 0o750); err != nil { // the rename onto a folder that is not empty fails
		t.Fatal(err)
	}
	tries := 0
	summaryBuildProbe = func(f FileEntry) {
		if f.Name == bad.Name {
			tries++
		}
	}
	t.Cleanup(func() { summaryBuildProbe = nil })
	now := g.clk.t
	pass := func() SummaryPass { return g.s.SummarizePass(now, SummaryOptions{NoRest: true, MaxBuild: 100}) }
	if res := pass(); res.Failed != 1 || tries != 1 {
		t.Fatalf("first pass: %+v, %d tries", res, tries)
	}
	if res := pass(); res.Failed != 1 || tries != 1 {
		t.Fatalf("tried again at once: %+v, %d tries", res, tries)
	}
	now = now.Add(summaryRetryFirst)
	if res := pass(); res.Failed != 1 || tries != 2 {
		t.Fatalf("not tried again after the first wait: %+v, %d tries", res, tries)
	}
	now = now.Add(summaryRetryFirst) // the second wait is twice as long
	if pass(); tries != 2 {
		t.Fatalf("the wait did not grow: %d tries", tries)
	}
	if err := os.RemoveAll(blocker); err != nil {
		t.Fatal(err)
	}
	now = now.Add(summaryRetryFirst)
	if res := pass(); res.Built != 1 || res.Failed != 0 || tries != 3 {
		t.Fatalf("not built once the write works: %+v, %d tries", res, tries)
	}
	if summaryRetryAfter(1) != summaryRetryFirst || summaryRetryAfter(100) != summaryRetryMax {
		t.Fatal("the wait is not bounded")
	}
}

// L2: a summary with no recording goes at housekeeping, whatever the setting (no summary pass runs when they are off).
func TestBL1009ReviewHousekeepingSweepsASummaryWithNoRecording(t *testing.T) {
	g := newSumRig(t, 4)
	g.pass(100)
	kept := len(g.summaries())
	orphan := SummaryNameOf(FileNameFor(g.start.Add(-48 * time.Hour)))
	if err := os.WriteFile(filepath.Join(g.dir, orphan), []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := g.s.Housekeep(Limits{}, nil, g.clk.t); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(g.dir, orphan)); !os.IsNotExist(err) {
		t.Fatalf("the summary with no recording is still there: %v", err)
	}
	if len(g.summaries()) != kept || kept == 0 {
		t.Fatalf("housekeeping took a summary that has its recording: %d of %d left", len(g.summaries()), kept)
	}
}

// These tests belong to backlog item BL-1009 (per-minute summaries); docs/BACKLOG.md names this file under it.

// TestBL1540ALongWindowIsHeldAtTheStepNotCutShort: when one-minute bins do not fit the read's memory bound, a caller that says the
// width it draws gets the whole window at that width, with the numbers the full read merged to that width gives; a bucket two hours
// share keeps the order of its readings.
func TestBL1540ALongWindowIsHeldAtTheStepNotCutShort(t *testing.T) {
	const hours, step = 6, 17
	start := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	var pools []string
	for p := range 40 {
		pools = append(pools, fmt.Sprintf("pool-%03d", p))
	}
	s, clk, dir := rv1Store(t, rv1Pools(start, hours, func(int) []string { return pools }))
	if res := s.SummarizePass(clk.t, SummaryOptions{NoRest: true, MaxBuild: 100}); res.Built != hours {
		t.Fatalf("pass = %+v", res)
	}
	end := start.Add(hours * time.Hour)
	whole, _ := rv1Minute(t, s, dir, start, end, clk.t)
	was := minuteRollupBudget
	minuteRollupBudget = int64(len(whole))*60*minuteBinBytes*2 - 1 // two hours of one-minute bins
	t.Cleanup(func() { minuteRollupBudget = was })
	from := start.Add(7 * time.Minute)
	got, rep, err := ReadMinuteRollupWith(context.Background(), NewFolderSource(Location{Kind: LocFolder, Path: dir}), s.Manifest(), from, end, clk.t,
		MinuteReadOptions{StepMinutes: step})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Limited || !rep.CoveredFrom.Equal(from) || rep.StepMinutes != step {
		t.Fatalf("the wide read: %+v", rep)
	}
	in := Rollup{}
	for key, fig := range whole {
		cut := *fig
		cut.Bins = nil
		for _, b := range fig.Bins {
			if !b.T.Before(from) {
				cut.Bins = append(cut.Bins, b)
			}
		}
		in[key] = &cut
	}
	want := MergeRollup(in, step)
	if len(got) != len(want) {
		t.Fatalf("%d figures, want %d", len(got), len(want))
	}
	for key, fig := range want {
		if !slices.Equal(got[key].Bins, fig.Bins) {
			t.Fatalf("%s: %+v\nwant %+v", key, got[key].Bins, fig.Bins)
		}
	}
}
