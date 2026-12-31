package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Tests of the second review of BL-1009 (26 December 2026): the space target, housekeeping with a summary that cannot be
// removed, and the load of a pass.

// rv2Store is a store over whole recorded hours (the lines of each hour), with one sample in the hour after them.
func rv2Store(t *testing.T, start time.Time, hours ...[]byte) (*Store, *clock, string) {
	t.Helper()
	dir := logTempDir(t)
	for i, raw := range hours {
		if err := os.WriteFile(filepath.Join(dir, FileNameFor(start.Add(time.Duration(i)*time.Hour))), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	clk := &clock{t: start.Add(time.Duration(len(hours)) * time.Hour)}
	s := openT(t, dir, "store", clk)
	if err := s.Append(Sample{V: FormatVersion, Run: "store", Seq: 1, T: clk.t, CPU: sumF(1)}, ""); err != nil {
		t.Fatal(err)
	}
	clk.t = clk.t.Add(10 * time.Minute)
	return s, clk, dir
}

// H2: an hour sampled every 30 s or slower has no summary, told from the hour itself; a reader says slow-sampling and
// gives the numbers of the raw samples. A stop inside a 15 s hour does not make it slow.
func TestBL1009ReviewAnHourSampledSlowlyHasNoSummary(t *testing.T) {
	start := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	at := func(h int) time.Time { return start.Add(time.Duration(h) * time.Hour) }
	small := sumShapes[0]
	holed := sumShapeHour(t, small, at(2), 15*time.Second)
	lines := slices.Collect(bytesLines(holed))
	holed = slices.Concat(append(lines[:40:40], lines[200:]...)...) // 40 minutes with nothing recorded
	s, clk, dir := rv2Store(t, start, sumShapeHour(t, small, at(0), 30*time.Second), sumShapeHour(t, small, at(1), 15*time.Second), holed, sumShapeHour(t, small, at(3), time.Minute))
	check := func(what string, first, last string) {
		t.Helper()
		got, rep := rv1Minute(t, s, dir, start, at(4), clk.t)
		if rep.SummaryHours != 2 || len(rep.RawHours) != 2 || rep.RawHours[0].Reason != first || rep.RawHours[1].Reason != last || !rep.RawHours[1].Hour.Equal(at(3)) {
			t.Fatalf("%s: %d summary hours, raw %+v", what, rep.SummaryHours, rep.RawHours)
		}
		if len(got["cpu"].Bins) != 60+60+20+60 {
			t.Fatalf("%s: %d minutes of cpu", what, len(got["cpu"].Bins))
		}
	}
	res := s.SummarizePass(clk.t, SummaryOptions{NoRest: true, MaxBuild: 100})
	if res.Built != 4 || res.Marked != 2 {
		t.Fatalf("pass = %+v, want 4 looked at and 2 of them marked", res)
	}
	check("marked", SummarySlow, SummarySlow)
	if res := s.SummarizePass(clk.t, SummaryOptions{NoRest: true, MaxBuild: 100}); res.Built != 0 {
		t.Fatalf("a slow hour is looked at again: %+v", res)
	}
	// With no file at all (the recorder is set to 30 s and runs no pass) the reader still says why.
	for _, h := range []int{0, 3} {
		if err := os.Remove(filepath.Join(dir, SummaryNameFor(at(h)))); err != nil {
			t.Fatal(err)
		}
	}
	check("no file", SummarySlow, SummarySlow)
}

func bytesLines(data []byte) func(func([]byte) bool) {
	return func(yield func([]byte) bool) {
		for len(data) > 0 {
			i := slices.Index(data, '\n') + 1
			if !yield(data[:i]) {
				return
			}
			data = data[i:]
		}
	}
}

// H2: a recorder set to 30 s or slower builds no summary, and a reader says so.
func TestBL1009ReviewARecorderAt30SecondsBuildsNoSummaries(t *testing.T) {
	realSummaryRunner(t)
	for _, tc := range []struct {
		seconds, want int
		reason        string
	}{{15, 1, ""}, {30, 0, SummarySlow}, {60, 0, SummarySlow}} {
		g := newRig(t, func(c *Config) { c.IntervalSeconds = tc.seconds })
		g.r.Tick(g.clk.t)
		every := time.Duration(tc.seconds) * time.Second
		for range int((time.Hour + 20*time.Minute) / every) {
			waitSummaries(t, g.r)
			g.tick(every)
		}
		waitSummaries(t, g.r)
		if n := countSummaries(t, g.s.Dir()); n != tc.want {
			t.Fatalf("at %d s: %d summary files, want %d", tc.seconds, n, tc.want)
		}
		if tc.reason == "" {
			continue
		}
		src := NewFolderSource(Location{Kind: LocFolder, Path: g.s.Dir()})
		_, rep, err := ReadMinuteRollup(t.Context(), src, g.s.Manifest(), t0, g.clk.t, g.clk.t)
		if err != nil || len(rep.RawHours) != 2 || rep.RawHours[0].Reason != tc.reason || rep.RawHours[1].Reason != SummaryNotFinished {
			t.Fatalf("at %d s: %+v, %v", tc.seconds, rep.RawHours, err)
		}
	}
}

// H2: the space target holds hour by hour. For every shape at 5 s and 15 s the stored file is at most a quarter of its
// recording; the shape whose summary would be larger has none, and the reader names it over-quarter.
func TestBL1009ReviewASummaryIsNeverMoreThanAQuarterOfItsRecording(t *testing.T) {
	start := time.Date(2026, 12, 20, 6, 0, 0, 0, time.UTC)
	kept, refused := 0, 0
	for _, sh := range sumShapes {
		for _, every := range []time.Duration{5 * time.Second, 15 * time.Second} {
			raw := sumShapeHour(t, sh, start, every)
			s, clk, dir := rv2Store(t, start, raw)
			if res := s.SummarizePass(clk.t, SummaryOptions{NoRest: true}); res.Built != 1 {
				t.Fatalf("%s: pass = %+v", sh.name, res)
			}
			info, err := os.Stat(filepath.Join(dir, SummaryNameFor(start)))
			if err != nil || info.Size()*4 > int64(len(raw)) {
				t.Fatalf("%s at %s: a summary of %d bytes for a recording of %d (%v)", sh.name, every, info.Size(), len(raw), err)
			}
			got, rep := rv1Minute(t, s, dir, start, start.Add(time.Hour), clk.t)
			if len(got["cpu"].Bins) != 60 {
				t.Fatalf("%s at %s: %d minutes", sh.name, every, len(got["cpu"].Bins))
			}
			if rep.SummaryHours == 1 {
				kept++
				continue
			}
			refused++
			if len(rep.RawHours) != 1 || rep.RawHours[0].Reason != SummaryOverQuarter || info.Size() > 4096 {
				t.Fatalf("%s at %s: raw hours %+v, a file of %d bytes", sh.name, every, rep.RawHours, info.Size())
			}
		}
	}
	if kept != 7 || refused != 1 {
		t.Fatalf("%d kept, %d refused: want only the busy shape with every figure moving at 15 s refused", kept, refused)
	}
}

// M3: a summary that cannot be removed (a reader holds it open) costs no recording, under the size limit and under the
// free-space limit: the recordings kept are those of the same folder with no summaries.
func TestBL1009ReviewAHeldSummaryCostsNoRecording(t *testing.T) {
	const hours = 30
	rig := func(summaries bool) *sumRig {
		g := newSumRig(t, hours)
		if summaries {
			g.pass(1000)
			g.s.removeSummaryFile = func(string) error { return errors.New("in use") }
		}
		return g
	}
	hk := func(g *sumRig, l Limits, d DiskSpace) Housekeeping {
		t.Helper()
		res, err := g.s.Housekeep(l, d, g.clk.t)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	probe := newSumRig(t, hours)
	rec := probe.s.Manifest().TotalBytes()
	for _, share := range []int64{101, 80} {
		with, without := rig(true), rig(false)
		sums := with.s.SummaryBytes()
		lim := Limits{KeepDays: 365, MaxBytes: rec * share / 100}
		if sums <= lim.MaxBytes-rec {
			t.Fatal("the summaries fit: the step proves nothing")
		}
		res, base := hk(with, lim, nil), hk(without, lim, nil)
		if !slices.Equal(recordingsOf(t, with.dir), recordingsOf(t, without.dir)) {
			t.Fatalf("size limit at %d%%: %d recordings went, without summaries %d", share, len(res.Removed), len(base.Removed))
		}
		if (share < 100) != (len(res.Removed) > 0) {
			t.Fatalf("size limit at %d%%: %d recordings went", share, len(res.Removed))
		}
		if want := with.s.Manifest().TotalBytes() + sums; res.Bytes != want { // every held file is still in the folder
			t.Fatalf("housekeeping says %d bytes, the folder holds %d", res.Bytes, want)
		}
	}
	total := rec * 20
	for _, short := range []int64{0, rec / 20} { // bytes under the limit with no summaries in the folder
		with, without := rig(true), rig(false)
		other := total - total/10 - rec + short
		lim := Limits{KeepDays: 365, MinFreePercent: 10}
		res, base := hk(with, lim, folderDisk{dir: with.dir, total: total, other: other}), hk(without, lim, folderDisk{dir: without.dir, total: total, other: other})
		if !slices.Equal(recordingsOf(t, with.dir), recordingsOf(t, without.dir)) {
			t.Fatalf("free space, %d bytes short: %d recordings went, without summaries %d", short, len(res.Removed), len(base.Removed))
		}
		if res.DiskLow != base.DiskLow || (short > 0) != (len(res.Removed) > 0) {
			t.Fatalf("free space, %d bytes short: %+v, without summaries %+v", short, res, base)
		}
		if res.FreePercent >= 10 {
			t.Fatalf("the drive reads %.3f%% free: the held summaries must still show in the reading", res.FreePercent)
		}
	}
}

// L4: the first pass after a start reads every summary once to check it, and rests for that work as a build does.
func TestBL1009ReviewCheckingTheSummariesAfterAStartRests(t *testing.T) {
	g := newSumRig(t, 8)
	if res := g.pass(100); res.Built != 6 {
		t.Fatalf("pass = %+v", res)
	}
	var rested time.Duration
	opts := SummaryOptions{sleep: func(d time.Duration) { rested += d }}
	var s2 *Store
	var took time.Duration
	// The clock of Windows moves in steps, so one quick check can measure as no work at all: more starts are tried until one is seen.
	for try := 0; try < 100 && rested == 0; try++ {
		s2 = openT(t, g.dir, "after-restart", g.clk)
		started := time.Now()
		if res := s2.SummarizePass(g.clk.t, opts); res.Built != 0 || res.Pending != 0 {
			t.Fatalf("after a restart: %+v", res)
		}
		took = time.Since(started)
	}
	if rested == 0 || rested > took*summarySlowRestFactor {
		t.Fatalf("the check of 6 summaries rested %s in a pass of %s", rested, took)
	}
	rested = 0
	s2.SummarizePass(g.clk.t, opts) // nothing is read again
	if again := rested; again > 10*time.Millisecond {
		t.Fatalf("a pass with nothing to check rested %s", again)
	}
}

// L5: a pass stops at its work allowance. It always builds one hour, so a backlog ends, and what is left of an hour past the
// allowance goes at the slow pace: in any 60 seconds the work stays well under 1 % of one core.
func TestBL1009ReviewAPassStopsAtItsWorkAllowance(t *testing.T) {
	g := newSumRig(t, 8)
	none := func(time.Duration) {}
	passes := 0
	for {
		res := g.s.SummarizePass(g.clk.t, SummaryOptions{passWork: time.Nanosecond, sleep: none})
		if res.Built == 0 {
			break
		}
		if passes++; res.Built != 1 || res.Pending != 6-passes {
			t.Fatalf("pass %d = %+v, want one hour", passes, res)
		}
	}
	if passes != 6 {
		t.Fatalf("%d passes for 6 hours", passes)
	}
	var rested time.Duration
	// A minute of work so far: more than any step of the clock of Windows.
	o := SummaryOptions{sleep: func(d time.Duration) { rested += d }, meter: &summaryMeter{started: time.Now().Add(-time.Minute)}, passWork: time.Hour}
	o.rest(time.Millisecond)
	if rested != summaryRestFactor*time.Millisecond {
		t.Fatalf("inside the allowance 1 ms of work rests %s", rested)
	}
	rested, o.passWork = 0, time.Nanosecond
	o.rest(time.Millisecond)
	if rested != summarySlowRestFactor*time.Millisecond {
		t.Fatalf("past the allowance 1 ms of work rests %s", rested)
	}
	// A stall (a slow disk, no free processor) is wall time, not work: it must not rest the pass for minutes.
	rested = 0
	o.rest(time.Minute)
	if rested != summarySlowRestFactor*summaryMaxWork {
		t.Fatalf("a minute's stall rests %s", rested)
	}
	// The recorder's own limit is budgetMaxCPUPct of one core over budgetWindowSeconds: the most a pass works in that time.
	window := time.Duration(budgetWindowSeconds * float64(time.Second))
	most := summaryPassWork + window/summarySlowRestFactor
	if limit := time.Duration(budgetMaxCPUPct / 100 * float64(window)); most > limit*7/10 {
		t.Fatalf("a pass may work %s in %s, the recorder's limit is %s", most, window, limit)
	}
	// 30 days at one hour a pass, as docs/blackbox/BL-1009-footprint.md states.
	if days := 720 * summaryPassEvery; days > 60*time.Hour {
		t.Fatalf("30 days take %s", days)
	}
}
