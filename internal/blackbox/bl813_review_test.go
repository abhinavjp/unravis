package blackbox

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// A clock that steps back, or a limiter seeded from a future-dated event, must
// not hold a marker back: a negative delta is due.
func TestThrottleMarkerDueWhenClockStepsBack(t *testing.T) {
	dir := t.TempDir()
	clk := &clock{t: t0}
	store := openT(t, dir, "first", clk)
	marks := []throttleMark{{throttleOwnCPU, "events"}}
	future := t0.Add(2 * time.Hour)
	store.recordThrottled(future, marks)
	store.recordThrottled(t0, marks) // the clock stepped back two hours
	if got := eventsOfKinds(store.Manifest(), EventThrottled); len(got) != 2 {
		t.Fatalf("markers after a backward clock step = %+v, want 2", got)
	}
	// Inside the ten minute window going forward the limiter still holds.
	store.recordThrottled(t0.Add(time.Minute), marks)
	if got := eventsOfKinds(store.Manifest(), EventThrottled); len(got) != 2 {
		t.Fatalf("limiter stopped limiting: %+v", got)
	}

	// A restart seeds the limiter from the retained, future-dated event.
	if err := store.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	clk.t = t0.Add(time.Hour)
	store = openT(t, dir, "second", clk)
	store.recordThrottled(clk.t, marks)
	if got := eventsOfKinds(store.Manifest(), EventThrottled); len(got) != 3 {
		t.Fatalf("restart with a future-dated marker wrote %d markers, want 3: %+v", len(got), got)
	}
}

// lateErrHost blocks until released and then fails, the way a host read that
// ends after its round does.
type lateErrHost struct {
	release chan struct{}
	err     error
	calls   atomic.Int64
}

func (h *lateErrHost) Collect(time.Time) (Sample, error) {
	if h.calls.Add(1) == 1 {
		<-h.release
		return Sample{}, h.err
	}
	v := 7.0
	return Sample{CPU: &v}, nil
}
func (h *lateErrHost) Close() error { return nil }

func hostRecRig(t *testing.T, host Collector, groups ...Group) (*Recorder, *groupCollector, *Store, *clock) {
	t.Helper()
	gc := NewGroupCollector(host, groups, NewBudget(15)).(*groupCollector)
	cfg := Default()
	cfg.Name = "box"
	cfg.Folder = t.TempDir()
	cfg.Record.LogsCatalogue = false
	clk := &clock{t: t0}
	st := openT(t, cfg.Folder, "run1", clk)
	r := NewRecorder(RecorderOptions{Config: cfg, Store: st, Collector: gc, Disk: &pctDisk{pct: 80}, RunID: "run1",
		Now: clk.now, Mono: func() time.Duration { return 0 }})
	return r, gc, st, clk
}

// startStuckHost puts the host read in flight before the first round, so that round finds it busy. The other way, a round
// deadline of 100 ms, was a race on a busy machine: the time was up before the group's read had landed as well.
func startStuckHost(gc *groupCollector, now time.Time) {
	gc.innerW.start(now, func() (any, error) { return gc.inner.Collect(now) })
}

// A host error delivered at the top of a later round does not drop that round's
// group readings, and it is still reported.
func TestLateHostErrorKeepsGroupReadings(t *testing.T) {
	boom := errors.New("boom")
	host := &lateErrHost{release: make(chan struct{}), err: boom}
	tcp := &deadlineGroup{name: "tcp", result: &TCPGroup{RetransmitsPerSec: fp64(3)}}
	r, gc, st, clk := hostRecRig(t, host, tcp)

	startStuckHost(gc, clk.t)
	r.Tick(clk.t) // the host read stays in flight
	close(host.release)
	gc.innerW.wait(15 * time.Second) // the failed read lands before the next round

	clk.t = clk.t.Add(15 * time.Second)
	r.Tick(clk.t)
	if got := tcp.calls.Load(); got != 2 {
		t.Fatalf("groups ran %d times, want 2: a late host error must not skip them", got)
	}
	if !errors.Is(gc.HostError(), boom) {
		t.Fatalf("HostError = %v, want the late host error", gc.HostError())
	}
	got, _, err := ReadSamples(context.Background(), portableFolderSource(st.Dir()), st.Manifest(), t0, t0.Add(time.Hour))
	if err != nil || len(got) != 2 {
		t.Fatalf("read back %d samples: %v, want 2", len(got), err)
	}
	last := got[1]
	if last.TCP == nil || last.TCP.RetransmitsPerSec == nil || *last.TCP.RetransmitsPerSec != 3 {
		t.Fatalf("late host error dropped the group reading: %+v", last.TCP)
	}
	if last.CPU != nil || !missingHas(last, MissingHostError) || !last.HostSkipped() {
		t.Fatalf("host fields must be absent and marked: cpu %v missing %v", last.CPU, last.Missing)
	}
	if ev := eventsOfKinds(st.Manifest(), EventCollectFailed); len(ev) != 1 || ev[0].Detail != codeCollectFailed {
		t.Fatalf("collect-failed events = %+v, want one", ev)
	}
	// The next round reads the host again and recovers.
	clk.t = clk.t.Add(15 * time.Second)
	r.Tick(clk.t)
	if ev := eventsOfKinds(st.Manifest(), EventCollectRecovered); len(ev) != 1 {
		t.Fatalf("collect-recovered events = %+v, want one", ev)
	}
}

// A slow host read that ends in an error after the groups started keeps the
// group readings of that round.
func TestSlowHostErrorKeepsGroupReadings(t *testing.T) {
	boom := errors.New("boom")
	release := make(chan struct{})
	host := &lateErrHost{release: release, err: boom}
	// The group lets the stuck host read fail, so the error lands after the
	// groups started and before the round deadline.
	tcp := &releasingGroup{result: &TCPGroup{RetransmitsPerSec: fp64(5)}, release: release}
	r, gc, st, clk := hostRecRig(t, host, tcp)

	r.Tick(clk.t) // no short deadline: the round ends when the group and the host read have landed
	if !errors.Is(gc.HostError(), boom) {
		t.Fatalf("HostError = %v, want the slow host error", gc.HostError())
	}
	got, _, err := ReadSamples(context.Background(), portableFolderSource(st.Dir()), st.Manifest(), t0, t0.Add(time.Hour))
	if err != nil || len(got) != 1 {
		t.Fatalf("read back %d samples: %v, want the round kept", len(got), err)
	}
	if got[0].TCP == nil || got[0].CPU != nil || !missingHas(got[0], MissingHostError) {
		t.Fatalf("slow host error: tcp %v cpu %v missing %v", got[0].TCP, got[0].CPU, got[0].Missing)
	}
	if ev := eventsOfKinds(st.Manifest(), EventCollectFailed); len(ev) != 1 {
		t.Fatalf("collect-failed events = %+v, want one", ev)
	}
}

type releasingGroup struct {
	result  any
	release chan struct{}
}

func (g *releasingGroup) Name() string   { return "tcp" }
func (g *releasingGroup) Optional() bool { return true }
func (g *releasingGroup) Collect(time.Time, float64) (any, error) {
	close(g.release)
	return g.result, nil
}
func (g *releasingGroup) Close() error { return nil }

// With the host read stuck in flight for several rounds the shared target and
// process view still moves on every round, once per round.
func TestViewResolvesEveryRoundWhileHostReadIsInFlight(t *testing.T) {
	gate, _, _, _, procs := newGenRig(t, []string{"opt"}, "")
	release := make(chan struct{})
	defer close(release)
	gate.inner = NewGroupCollector(&blockingHost{release: release}, gate.inner.(*groupCollector).groups, NewBudget(15))
	var snaps atomic.Int64
	gate.resolver.snapshotFn = func() ([]ProcInfo, error) {
		snaps.Add(1)
		out := make([]ProcInfo, len(*procs))
		copy(out, *procs)
		return out, nil
	}

	now := time.Unix(1000, 0)
	last := gate.currentView().gen
	for i := 0; i < 5; i++ {
		*procs = append(*procs, ProcInfo{PID: uint32(2000 + i), Start: int64(2000 + i), StartTicks: int64(2000+i) * 10_000_000, Name: "x.exe"})
		before := snaps.Load()
		now = now.Add(15 * time.Second)
		if _, err := gate.collectUntil(now, time.Now().Add(60*time.Millisecond)); err != nil && !errors.Is(err, errHostBusy) {
			t.Fatal(err)
		}
		if gen := gate.currentView().gen; gen <= last {
			t.Fatalf("round %d: view generation %d did not advance past %d while the host read is stuck", i, gen, last)
		} else {
			last = gen
		}
		if n := snaps.Load() - before; n != 1 {
			t.Fatalf("round %d: %d process snapshots, want exactly one per round", i, n)
		}
	}
}

// Stopping the recorder abandons the waits (what has landed is still returned);
// a read in flight is not cancelled.
func TestCollectReturnsPromptlyOnStopWhileReadsStayInFlight(t *testing.T) {
	for _, tc := range []struct {
		name      string
		stuckHost bool
	}{{"host read in flight", true}, {"group read in flight", false}} {
		t.Run(tc.name, func(t *testing.T) {
			release := make(chan struct{})
			defer close(release)
			var host Collector = &stubCollector{}
			if tc.stuckHost {
				host = &blockingHost{release: release}
			}
			stalled := &deadlineGroup{name: "diskCpu", release: release}
			gc := NewGroupCollector(host, []Group{stalled}, NewBudget(15)).(*groupCollector)
			stop := make(chan struct{})
			gc.setStop(stop)
			time.AfterFunc(100*time.Millisecond, func() { close(stop) })

			start := time.Now()
			_, err := gc.collectUntil(time.Unix(1000, 0), time.Now().Add(time.Minute))
			if err != nil && !errors.Is(err, errHostBusy) {
				t.Fatalf("err = %v, want a sample or errHostBusy", err)
			}
			if d := time.Since(start); d > time.Second {
				t.Fatalf("collect took %v after stop, want it to return at once", d)
			}
			if tc.stuckHost && !gc.innerW.busy || !tc.stuckHost && !gc.slots[0].busy {
				t.Fatal("a read in flight was cancelled; stopping only abandons the wait")
			}
		})
	}
}

// The recorder wires its context into the collector, so Run returns without
// sitting out the round deadline, and a stop leaves no failure event.
func TestRunStopsPromptlyWhileHostReadIsInFlight(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	stalled := &deadlineGroup{name: "diskCpu", release: release}
	r, _, st, _ := hostRecRig(t, &blockingHost{release: release}, stalled)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	time.AfterFunc(150*time.Millisecond, cancel)
	start := time.Now()
	select {
	case err := <-done:
		t.Logf("Run returned: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancel while a read was in flight")
	}
	// Close waits at most its grace for an in-flight read; the 15 s round
	// deadline must not be sat out.
	if d := time.Since(start); d > groupCloseGrace+2*time.Second {
		t.Fatalf("Run took %v to stop", d)
	}
	if ev := eventsOfKinds(st.Manifest(), EventCollectFailed, EventHostSlow); len(ev) != 0 {
		t.Fatalf("stopping raised failure events: %+v", ev)
	}
}

// A dormant optional group is probed on its normal cadence even while the
// budget is widened: no skip, no Missing entry, no marker.
func TestDormantGroupIsNotSkippedWhileBudgetWidened(t *testing.T) {
	f := &naFactory{answer: notApplicable}
	c, b := newNACollector(t, f)
	t0 := time.Unix(1_000_000, 0)
	if _, err := c.Collect(t0); err != nil {
		t.Fatal(err)
	}
	if !dormantNow(c.groups[0]) {
		t.Fatal("setup: the group should be dormant")
	}
	widenBudget(b, t0, 2)
	if b.reason == "" || b.OptionalInterval() <= 15 {
		t.Fatalf("setup: budget not widened: %d %q", b.OptionalInterval(), b.reason)
	}
	c.slots[0].last = t0.Add(time.Second) // a recent attempt: ownSkip would hold a live group
	c.slots[0].retry = t0.Add(time.Hour)  // and a stale retry delay would hold it too
	now := t0.Add(5 * time.Second)
	s, err := c.Collect(now)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Missing) != 0 || len(c.ThrottleMarks()) != 0 {
		t.Fatalf("dormant group: Missing = %v markers = %v, want silent", s.Missing, c.ThrottleMarks())
	}
	for _, gt := range c.GroupTimings() {
		if gt.Outcome == "skipped" {
			t.Fatalf("dormant group was skipped: %+v", gt)
		}
	}
	if c.slots[0].last != now {
		t.Fatal("the dormant group was not probed this round")
	}
}

// portableFolderSource reads a recorder folder without ParseLocation, which
// only accepts Windows drive and share paths and so refuses a Linux temp dir.
func portableFolderSource(dir string) *FolderSource {
	return NewFolderSource(Location{Kind: LocFolder, Path: dir})
}
