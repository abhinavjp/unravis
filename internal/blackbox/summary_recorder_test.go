package blackbox

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// waitSummaries waits for the pass the recorder started on its own goroutine.
func waitSummaries(t *testing.T, r *Recorder) {
	t.Helper()
	done := make(chan struct{})
	go func() { r.sumWG.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Minute): // only a hang guard: a -race pass on a loaded runner takes over 20 s
		t.Fatal("the summary pass did not end")
	}
}

func countSummaries(t *testing.T, dir string) int {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range ents {
		if ValidSummaryName(e.Name()) {
			n++
		}
	}
	return n
}

// TestBL1009RecorderWritesSummariesOnlyWhenAsked: on unless blackbox.json switches them off (owner decision D-1 A: a missing
// setting, an empty one and "minute": true are all on; only "minute": false is off); when on, the
// recorder builds the summary of a finished hour on its own goroutine, not at its start, not while its own cost is over the
// light budget and not while it is paused for a full drive.
func TestBL1009RecorderWritesSummariesOnlyWhenAsked(t *testing.T) {
	realSummaryRunner(t)
	// This test is about when summaries are written, not about the load limit (its own tests are in summary_test.go and
	// summary_review2_test.go): the pass does not rest, so how long it takes does not depend on how busy the machine is.
	summarySleep = func(time.Duration) {}
	t.Cleanup(func() { summarySleep = nil })
	if !Default().MinuteSummaries() || !(Config{Summaries: &SummarySettings{}}).MinuteSummaries() || !(Config{Summaries: SummariesOnOff(true)}).MinuteSummaries() {
		t.Fatal("summaries are not on by default")
	}
	if (Config{Summaries: SummariesOnOff(false)}).MinuteSummaries() {
		t.Fatal("\"minute\": false does not switch the summaries off")
	}
	offCfg := Default()
	offCfg.Name, offCfg.Folder, offCfg.LogPaths = "box", logTempDir(t), []string{logTempDir(t)}
	offCfg.Summaries = SummariesOnOff(false)
	offData, _ := json.Marshal(offCfg)
	if cfg, err := ParseConfig(offData); err != nil || cfg.MinuteSummaries() {
		t.Fatalf("the switch-off is not read from blackbox.json: %v", err)
	}
	asked := Default()
	asked.Name, asked.Folder, asked.LogPaths = "box", logTempDir(t), []string{logTempDir(t)}
	asked.Summaries = SummariesOnOff(true)
	data, _ := json.Marshal(asked)
	if cfg, err := ParseConfig(data); err != nil || !cfg.MinuteSummaries() {
		t.Fatalf("the setting is not read from blackbox.json: %v", err)
	}
	run := func(mut func(*Config), budget *Budget, diskPct float64) (int, *rig) {
		g := newRig(t, mut)
		g.r.o.Budget = budget
		g.r.Tick(g.clk.t)
		for range 2*60*4 + 16 { // two hours and four minutes at 15 s: hour 0 is finished, the grace is over
			g.tick(15 * time.Second)
		}
		g.disk.set(diskPct)
		// Past the next two summary passes. A pass always builds one hour and starts a second only while its work is under
		// summaryPassWork of real time, so on a busy machine two finished hours take two passes.
		for range 2*4*5 + 8 {
			// The clock here is the test's: a pass still in flight (slow under the race detector) would make the next one
			// be skipped as busy, so each round waits for it.
			waitSummaries(t, g.r)
			g.tick(15 * time.Second)
		}
		waitSummaries(t, g.r)
		return countSummaries(t, g.s.Dir()), g
	}
	off := func(c *Config) { c.Summaries = SummariesOnOff(false) }
	if n, _ := run(off, nil, 80); n != 0 {
		t.Fatalf("a recorder with the summaries switched off wrote %d summaries", n)
	}
	if n, _ := run(nil, nil, 80); n != 2 {
		t.Fatalf("a recorder with no setting wrote %d summaries, want 2 (on by default)", n)
	}
	on := func(c *Config) { c.Summaries = SummariesOnOff(true) }
	n, g := run(on, nil, 80)
	if n != 2 {
		t.Fatalf("the recorder wrote %d summaries, want 2 (two finished hours)", n)
	}
	src := NewFolderSource(Location{Kind: LocFolder, Path: g.s.Dir()})
	_, rep, err := ReadMinuteRollup(context.Background(), src, g.s.Manifest(), t0, g.clk.t, g.clk.t)
	if err != nil || rep.SummaryHours != 2 || len(rep.RawHours) != 1 || rep.RawHours[0].Reason != SummaryNotFinished {
		t.Fatalf("read = %+v, %v", rep, err)
	}
	// A stop waits for a pass in flight and nothing is written after it.
	if err := g.r.stop("test"); err != nil {
		t.Fatal(err)
	}
	if !g.r.sumStop.Load() {
		t.Fatal("the stop did not reach the summary pass")
	}
	// Over its own budget: the pass waits, and runs once the budget is calm again.
	_, g = run(off, nil, 80)
	g.r.o.Config.Summaries = SummariesOnOff(true)
	slowed := NewBudget(15)
	slowed.widen()
	if !slowed.Slowed() {
		t.Fatal("the budget is not slowed")
	}
	g.r.o.Budget = slowed
	g.r.lastSum = g.clk.t.Add(-time.Hour)
	g.r.summarize(g.clk.t)
	waitSummaries(t, g.r)
	if n := countSummaries(t, g.s.Dir()); n != 0 {
		t.Fatalf("a recorder over its budget wrote %d summaries", n)
	}
	g.r.o.Budget = nil
	for range 2 { // two finished hours: at most two passes (see run)
		g.r.lastSum = g.clk.t.Add(-time.Hour)
		g.r.summarize(g.clk.t)
		waitSummaries(t, g.r)
	}
	if n := countSummaries(t, g.s.Dir()); n != 2 {
		t.Fatalf("a calm recorder wrote %d summaries, want 2", n)
	}
	// Paused for a full drive: nothing is written.
	_, g = run(nil, nil, 80)
	g.r.o.Config.Summaries = SummariesOnOff(true)
	g.disk.set(1)
	for range 4 * 12 {
		g.tick(15 * time.Second)
	}
	waitSummaries(t, g.r)
	if !g.s.PausedDiskLow() || countSummaries(t, g.s.Dir()) != 0 {
		t.Fatalf("a paused recorder: paused %v, %d summaries", g.s.PausedDiskLow(), countSummaries(t, g.s.Dir()))
	}
}

// TestBL1009SummaryOverTheRecorderURL: the recorder serves a summary under the same key guard as a recording and under its
// own name only; a recorder that has none (an older one, or summaries off) answers not found and the reader folds raw.
func TestBL1009SummaryOverTheRecorderURL(t *testing.T) {
	realSummaryRunner(t)
	g := newSrvRig(t)
	for range 60*4 + 12 {
		g.tick(15 * time.Second)
	}
	src := httpSource(t, g.ts, g.key)
	ctx := context.Background()
	rd, err := ProbeSource(ctx, src, g.clk.now)
	if err != nil {
		t.Fatal(err)
	}
	before, rep, err := ReadMinuteRollup(ctx, src, rd.Manifest, t0, g.clk.t, g.clk.t)
	if err != nil || rep.SummaryHours != 0 || len(rep.RawHours) != 2 || rep.RawHours[0].Reason != SummaryMissing || rep.RawHours[1].Reason != SummaryNotFinished {
		t.Fatalf("with no summary: %+v, %v", rep, err)
	}
	if res := g.s.SummarizePass(g.clk.t, SummaryOptions{NoRest: true}); res.Built != 1 {
		t.Fatalf("pass = %+v", res)
	}
	name := SummaryNameFor(t0)
	if resp, _ := g.get(t, "/files/"+name, ""); resp.StatusCode != http.StatusUnauthorized { //nolint:bodyclose // the get helper reads and closes the body
		t.Fatalf("a summary without the key: %d", resp.StatusCode)
	}
	if resp, body := g.get(t, "/files/"+name, g.key); resp.StatusCode != 200 || len(body) == 0 { //nolint:bodyclose // the get helper reads and closes the body
		t.Fatalf("a summary with the key: %d", resp.StatusCode)
	}
	for _, bad := range []string{"/files/" + name + ".tmp-1", "/files/x" + name, "/files/..%2F" + name, "/files/" + SummaryNameFor(t0.Add(-time.Hour))} {
		if resp, _ := g.get(t, bad, g.key); resp.StatusCode != http.StatusNotFound { //nolint:bodyclose // the get helper reads and closes the body
			t.Fatalf("%s: %d", bad, resp.StatusCode)
		}
	}
	after, rep, err := ReadMinuteRollup(ctx, src, rd.Manifest, t0, g.clk.t, g.clk.t)
	if err != nil || rep.SummaryHours != 1 || len(rep.RawHours) != 1 {
		t.Fatalf("with the summary: %+v, %v", rep, err)
	}
	sumEqual(t, "over the URL", after, before)
	if err := os.Remove(filepath.Join(g.s.Dir(), name)); err != nil {
		t.Fatal(err)
	}
}

// These tests belong to backlog item BL-1009 (per-minute summaries); docs/BACKLOG.md names this file under it.
