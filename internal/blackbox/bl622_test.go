package blackbox

import (
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// bl622Host is a host read that can hang until released (a stalled process enumeration) or take a set time, and
// otherwise answers at once with its sample.
type bl622Host struct {
	sample  Sample
	block   atomic.Bool
	release chan struct{}
	sleep   atomic.Int64 // nanoseconds
}

func (h *bl622Host) Collect(time.Time) (Sample, error) {
	if h.block.Load() {
		<-h.release
	}
	time.Sleep(time.Duration(h.sleep.Load()))
	return h.sample, nil
}
func (h *bl622Host) Close() error { return nil }

// BL-622, nit 1 (from #353): busy rounds counted toward the step-up of the host budget. Ruled out: the step-up is gone.
// BL-813 (aef5d60ca) removed hostStep, noteHost and hostLimit; the host read now runs in its own slot
// (group_collector.go, collect) and is waited for at most until the round's deadline, the same every round, and a round
// whose read is still in flight from an earlier round is marked host: busy without waiting at all. Nothing a busy round
// does feeds a later round: after ten busy rounds the next slow read gets no more patience than it would on a fresh
// collector, and the budget (the only adaptive state the collector reads) is unchanged.
func TestBL622BusyHostRoundsFeedNoStepUp(t *testing.T) {
	v := 10.0
	host := &bl622Host{sample: Sample{CPU: &v}, release: make(chan struct{})}
	host.block.Store(true)
	tcp := &deadlineGroup{name: "tcp", result: &TCPGroup{RetransmitsPerSec: fp64(4)}}
	b := NewBudget(15)
	before := b.Persisted()
	gc := NewGroupCollector(host, []Group{tcp}, b).(*groupCollector)

	const roundBudget = 100 * time.Millisecond
	round := func(now time.Time) (Sample, time.Duration) {
		t.Helper()
		start := time.Now()
		s, err := gc.collectUntil(now, start.Add(roundBudget))
		if err != nil {
			t.Fatalf("round at %s: %v", now, err)
		}
		return s, time.Since(start)
	}
	now := t0
	for i := 0; i < 10; i++ {
		s, took := round(now)
		if !missingHas(s, MissingHostBusy) || s.CPU != nil || s.TCP == nil {
			t.Fatalf("busy round %d: missing %v cpu %v tcp %v", i, s.Missing, s.CPU, s.TCP)
		}
		if took > time.Second {
			t.Fatalf("busy round %d took %s: a busy round must not wait for the read in flight", i, took)
		}
		now = now.Add(15 * time.Second)
	}
	if got := b.Persisted(); !reflect.DeepEqual(got, before) {
		t.Fatalf("busy rounds changed the budget: %+v, was %+v", got, before)
	}

	// The stuck read ends and lands in the next round.
	host.block.Store(false)
	close(host.release)
	gc.innerW.wait(15 * time.Second)
	if s, _ := round(now); s.CPU == nil || *s.CPU != 10 || s.HostSkipped() {
		t.Fatalf("the late read did not land: cpu %v missing %v", s.CPU, s.Missing)
	}
	now = now.Add(15 * time.Second)

	// A read that takes far longer than the round is waited for only until the round's deadline, exactly as on a
	// fresh collector: ten busy rounds in a row bought it no extra time.
	host.sleep.Store(int64(2 * time.Second))
	s, took := round(now)
	if !missingHas(s, MissingHostBusy) || s.CPU != nil {
		t.Fatalf("a 2 s read in a %s round: missing %v cpu %v, want host: busy", roundBudget, s.Missing, s.CPU)
	}
	if took > time.Second {
		t.Fatalf("the round waited %s for the host read after ten busy rounds: the wait must not step up", took)
	}
	fresh := &bl622Host{sample: Sample{CPU: &v}}
	fresh.sleep.Store(int64(2 * time.Second))
	fc := NewGroupCollector(fresh, []Group{&deadlineGroup{name: "tcp", result: &TCPGroup{RetransmitsPerSec: fp64(4)}}}, NewBudget(15)).(*groupCollector)
	start := time.Now()
	fs, err := fc.collectUntil(t0, start.Add(roundBudget))
	if err != nil || !missingHas(fs, MissingHostBusy) || time.Since(start) > time.Second {
		t.Fatalf("fresh collector: err %v missing %v took %s", err, fs.Missing, time.Since(start))
	}
	if got := b.Persisted(); !reflect.DeepEqual(got, before) {
		t.Fatalf("the host rounds changed the budget: %+v, was %+v", got, before)
	}
}

// bl622HostKeys are the JSON names of the Sample's own top-level numbers that only the host read writes. The web
// charts treat every dotless line key as such a host line, except diskFreePct (web/src/lib/blackboxSeries.ts,
// isHostLine), and break those lines across a slow host read; netIn and netOut are drawn as netInBps and netOutBps.
var bl622HostKeys = []string{"cpu", "diskMs", "diskQueue", "memAvail", "memCommit", "memCommitLimit", "memCommitPct",
	"netIn", "netOut", "procExits", "procStartNamesMore", "procStarts", "procsMore", "sysHandles", "sysProcesses", "sysThreads"}

// bl622TopNumbers lists the top-level Sample fields that hold a number (directly or through a pointer), by JSON name.
func bl622TopNumbers() map[string]int {
	out := map[string]int{}
	st := reflect.TypeFor[Sample]()
	for i := range st.NumField() {
		f := st.Field(i)
		ft := f.Type
		if ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		switch ft.Kind() {
		case reflect.Int, reflect.Int64, reflect.Uint64, reflect.Float64:
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			out[name] = i
		}
	}
	return out
}

// BL-622, nit 3 (from #353): isHostLine in web/src/lib/blackboxSeries.ts treats every dotless line key except
// diskFreePct as a host line. Ruled out: a dotless key can only come from a top-level number of the sample (every group,
// process, events, SQL and IIS log line is written under its own dotted prefix; internal/server/blackbox_series.go
// walk, bbJoin), and every such number but the identity (v, seq) and diskFreePct, which the recorder adds, is written
// by the host read alone: a round whose host read is busy has none of them, a round whose host read lands has all.
// A new top-level number fails here until someone decides whether the web rule still holds for it.
func TestBL622DotlessKeysAreTheHostRead(t *testing.T) {
	top := bl622TopNumbers()
	names := make([]string, 0, len(top))
	for n := range top {
		if n != "v" && n != "seq" && n != "diskFreePct" {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, bl622HostKeys) {
		t.Fatalf("top-level sample numbers %v, want %v: check isHostLine in web/src/lib/blackboxSeries.ts for the new one", names, bl622HostKeys)
	}

	// A host read that fills every one of them.
	var full Sample
	fv := reflect.ValueOf(&full).Elem()
	for _, n := range bl622HostKeys {
		f := fv.Field(top[n])
		if f.Kind() == reflect.Pointer {
			f.Set(reflect.New(f.Type().Elem()))
			f = f.Elem()
		}
		switch f.Kind() {
		case reflect.Float64:
			f.SetFloat(1)
		case reflect.Uint64:
			f.SetUint(1)
		default:
			f.SetInt(1)
		}
	}
	host := &bl622Host{sample: full, release: make(chan struct{})}
	tcp := &deadlineGroup{name: "tcp", result: &TCPGroup{RetransmitsPerSec: fp64(4)}}
	gc := NewGroupCollector(host, []Group{tcp}, NewBudget(15)).(*groupCollector)
	set := func(s Sample) []string {
		var got []string
		sv := reflect.ValueOf(s)
		for _, n := range bl622HostKeys {
			if !sv.Field(top[n]).IsZero() {
				got = append(got, n)
			}
		}
		return got
	}

	s, err := gc.collectUntil(t0, time.Now().Add(time.Second))
	if err != nil || s.HostSkipped() || !slices.Equal(set(s), bl622HostKeys) {
		t.Fatalf("a host read that lands: err %v missing %v, set %v, want every one of %v", err, s.Missing, set(s), bl622HostKeys)
	}
	host.block.Store(true)
	if s, err = gc.collectUntil(t0.Add(15*time.Second), time.Now().Add(100*time.Millisecond)); err != nil || !s.HostSkipped() || s.TCP == nil {
		t.Fatalf("a busy host read: err %v missing %v tcp %v", err, s.Missing, s.TCP)
	}
	if got := set(s); len(got) != 0 {
		t.Fatalf("a round whose host read did not land still has %v: those lines are not host lines", got)
	}
	host.block.Store(false)
	close(host.release)
	gc.innerW.wait(15 * time.Second)
}

// trimEvents drops the oldest repeat events first and keeps the order; with too few repeats the oldest of the other
// events make up the rest (BL-622). The oldest throttled marker of a detail is not a repeat; the later ones are.
func TestBL622TrimEventsDropsRepeatsFirst(t *testing.T) {
	ev := func(kind, detail string, m int) Event {
		return Event{T: t0.Add(time.Duration(m) * time.Minute), Kind: kind, Detail: detail}
	}
	const host = "still-running:host"
	in := []Event{ev(EventRestart, "", 0), ev(EventHostSlow, "", 1), ev(EventThrottled, host, 2), ev(EventHostStillSlow, "", 3),
		ev(EventThrottled, host, 4), ev(EventCollectStillFailing, "", 5), ev(EventWriteStillFailing, "", 6),
		ev(EventDiagStopped, "", 7), ev(EventHostStillSlow, "", 8)}
	// Repeats: 3, 4, 5, 6 and 8. The marker at 2 is the first of its detail and stays.
	got := trimEvents(slices.Clone(in), 6)
	want := []Event{in[0], in[1], in[2], in[6], in[7], in[8]}
	if !slices.Equal(got, want) {
		t.Fatalf("trim to 6:\n got %v\nwant %v", got, want)
	}
	// Seven events must go and there are five repeats: all five go, then the two oldest other events.
	got = trimEvents(slices.Clone(in), 2)
	want = []Event{in[2], in[7]}
	if !slices.Equal(got, want) {
		t.Fatalf("trim to 2:\n got %v\nwant %v", got, want)
	}
	if got := trimEvents(slices.Clone(in), len(in)); !slices.Equal(got, in) {
		t.Fatalf("nothing to trim: %v", got)
	}
}

// BL-622 review: a throttled marker has no first event of its own, so the first marker of a run is the only record of
// when the hold-back began. The second and later markers of a run, those with a detail already in the window, go
// before any other event; the first marker of each detail goes only with the other events, oldest first.
func TestBL622LaterThrottledMarkersGoFirst(t *testing.T) {
	ev := func(kind, detail string, m int) Event {
		return Event{T: t0.Add(time.Duration(m) * time.Minute), Kind: kind, Detail: detail}
	}
	const heap, host = "own-heap:sql", "still-running:host"
	in := []Event{ev(EventThrottled, heap, 0), ev(EventRestart, "", 1), ev(EventThrottled, heap, 2), ev(EventThrottled, host, 3),
		ev(EventDiagStopped, "", 4), ev(EventThrottled, heap, 5), ev(EventThrottled, host, 6), ev(EventHostStillSlow, "", 7)}
	if got, want := repeatEvents(in), []bool{false, false, true, false, false, true, true, true}; !slices.Equal(got, want) {
		t.Fatalf("repeats %v, want %v", got, want)
	}
	got := trimEvents(slices.Clone(in), 5)
	want := []Event{in[0], in[1], in[3], in[4], in[7]}
	if !slices.Equal(got, want) {
		t.Fatalf("trim to 5: the later markers of a run must go before the other events\n got %v\nwant %v", got, want)
	}
	// Five events must go and there are four repeats: all four go, then the oldest other event, the first own-heap
	// marker. The first still-running marker stays.
	got = trimEvents(slices.Clone(in), 3)
	want = []Event{in[1], in[3], in[4]}
	if !slices.Equal(got, want) {
		t.Fatalf("trim to 3:\n got %v\nwant %v", got, want)
	}
}

// bl622SlowRun writes, through the store, a lone own-heap marker on day 1 and then a host read that stays slow for
// three days: host-slow, host-still-slow every 15 minutes and a still-running:host marker every 10 (the limiter's
// throttleMarkEvery), with a rare event in the middle. It returns when the lone marker, the first still-running
// marker and the rare event were written.
func bl622SlowRun(t *testing.T, st *Store, clk *clock) (heapAt, firstHostAt, midAt time.Time) {
	t.Helper()
	heapAt = clk.t
	st.recordThrottled(clk.t, []throttleMark{{reason: throttleOwnHeap, group: "sql"}})
	clk.t = clk.t.Add(time.Hour)
	st.Event(EventDiagStopped, "diag-log-stuck")
	clk.t = clk.t.Add(time.Hour)
	st.Event(EventHostSlow, "timeout")
	firstHostAt = clk.t
	hostMark := []throttleMark{{reason: throttleStillRunning, group: hostGroup}}
	const steps = 3 * 24 * 12 // three days of five minute steps
	for i := 0; i <= steps; i++ {
		if i > 0 && i%3 == 0 {
			st.Event(EventHostStillSlow, "code=timeout rounds=60")
		}
		st.recordThrottled(clk.t, hostMark)
		if i == steps/2 {
			st.Event(EventDiagResumed, "diag-log-ok")
			midAt = clk.t
		}
		clk.t = clk.t.Add(5 * time.Minute)
	}
	return heapAt, firstHostAt, midAt
}

func bl622HasEvent(evs []Event, kind, detail string, at time.Time) bool {
	for _, e := range evs {
		if e.Kind == kind && e.Detail == detail && e.T.Equal(at) {
			return true
		}
	}
	return false
}

// BL-622 review: a lone own-heap marker on day 1 (one hold-back, never repeated) survives a slow host run that raises
// far more repeats than the window holds. Before the review every throttled marker counted as a repeat, so this marker,
// the only record of the hold-back, was the first event to go.
func TestBL622LoneThrottledMarkerSurvivesSlowHostRun(t *testing.T) {
	clk := &clock{t: t0}
	st := openT(t, t.TempDir(), "run1", clk)
	heapAt, firstHostAt, midAt := bl622SlowRun(t, st, clk)

	m := st.Manifest()
	if len(m.Events) != maxEvents {
		t.Fatalf("%d events kept, want a full window of %d", len(m.Events), maxEvents)
	}
	for _, w := range []struct {
		kind, detail string
		at           time.Time
	}{
		{EventThrottled, "own-heap:sql", heapAt},
		{EventDiagStopped, "diag-log-stuck", heapAt.Add(time.Hour)},
		{EventHostSlow, "timeout", firstHostAt},
		{EventThrottled, "still-running:" + hostGroup, firstHostAt},
		{EventDiagResumed, "diag-log-ok", midAt},
	} {
		if !bl622HasEvent(m.Events, w.kind, w.detail, w.at) {
			t.Errorf("%s %s at +%s was pushed out of the window by the repeats of a host that stays slow", w.kind, w.detail, w.at.Sub(t0))
		}
	}
	if n := len(eventsOfKinds(m, EventThrottled)); n < maxEvents/2 {
		t.Fatalf("only %d throttled markers kept: the newest markers of the run should fill the window", n)
	}
}

// BL-622 review: the trimmed window is what reaches the disk, and a store opened again from the disk sees the same
// window (with its restart event added, trimmed by the same rule) and seeds its marker limiter from it.
func TestBL622TrimmedWindowSurvivesReopen(t *testing.T) {
	dir := t.TempDir()
	clk := &clock{t: t0}
	st := openT(t, dir, "run1", clk)
	heapAt, firstHostAt, midAt := bl622SlowRun(t, st, clk)
	before := st.Manifest().Events
	if err := st.Close("stop"); err != nil {
		t.Fatal(err)
	}
	same := func(a, b []Event) bool {
		return slices.EqualFunc(a, b, func(x, y Event) bool { return x.T.Equal(y.T) && x.Kind == y.Kind && x.Detail == y.Detail })
	}
	disk, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !same(disk.Events, before) {
		t.Fatalf("the manifest on disk holds %d events, not the %d of the window in memory", len(disk.Events), len(before))
	}

	clk.t = clk.t.Add(time.Minute)
	st2 := openT(t, dir, "run2", clk)
	got := st2.Manifest().Events
	want := trimEvents(append(slices.Clone(before), Event{T: clk.t, Kind: EventRestart, Detail: RestartAfterStop}), maxEvents)
	if !same(got, want) {
		t.Fatalf("reopened window differs:\n got %d events\nwant %d events", len(got), len(want))
	}
	for _, w := range []struct {
		kind, detail string
		at           time.Time
	}{
		{EventThrottled, "own-heap:sql", heapAt},
		{EventHostSlow, "timeout", firstHostAt},
		{EventDiagResumed, "diag-log-ok", midAt},
	} {
		if !bl622HasEvent(got, w.kind, w.detail, w.at) {
			t.Errorf("%s %s at +%s is gone after the reopen", w.kind, w.detail, w.at.Sub(t0))
		}
	}
	// The newest still-running marker is in the window, so the limiter seeded from it holds a marker due within
	// throttleMarkEvery back.
	st2.recordThrottled(clk.t, []throttleMark{{reason: throttleStillRunning, group: hostGroup}})
	if after := st2.Manifest().Events; !same(after, got) {
		t.Fatalf("a still-running marker due less than %s after the last one was written after the reopen", throttleMarkEvery)
	}
}

// BL-622, nit 2 (from #353): a host read that stays slow raises host-still-slow every failureEventEvery (15 minutes) and a
// throttled still-running:host marker every throttleMarkEvery (10 minutes). Over three days that is far more than the 200
// events the manifest keeps (maxEvents), and those repeats must not push the rare events out of the window: the event
// that came before the outage, the first host-slow event, one raised while the outage went on, and the recovered event.
func TestBL622HostThatStaysSlowDoesNotPushOtherEventsOut(t *testing.T) {
	host := &gateHost{release: make(chan struct{})}
	host.slow.Store(true)
	tcp := &deadlineGroup{name: "tcp", result: &TCPGroup{RetransmitsPerSec: fp64(4)}}
	gc := NewGroupCollector(host, []Group{tcp}, NewBudget(15)).(*groupCollector)

	cfg := Default()
	cfg.Name = "box"
	cfg.Folder = t.TempDir()
	cfg.Record.LogsCatalogue = false
	clk := &clock{t: t0}
	st := openT(t, cfg.Folder, "run1", clk)
	var mono time.Duration
	r := NewRecorder(RecorderOptions{Config: cfg, Store: st, Collector: gc, Disk: &pctDisk{pct: 80}, RunID: "run1",
		Now: clk.now, Mono: func() time.Duration { return mono }})
	// The per-minute summaries are on by default (BL-1009): a pass in flight ends before the temp folder is removed.
	t.Cleanup(func() { r.sumStop.Store(true); r.sumWG.Wait() })
	tick := func(d time.Duration) {
		clk.t = clk.t.Add(d)
		mono += d
		r.Tick(clk.t)
	}

	st.Event(EventDiagStopped, "diag-log-stuck") // a rare event just before the outage
	r.roundDeadline = time.Now().Add(100 * time.Millisecond)
	r.Tick(clk.t) // +0: the host read stays in flight from here on
	r.roundDeadline = time.Time{}
	const rounds = 3 * 24 * 4 // three days of 15 minute rounds, every one busy
	var midAt, lastSlowAt time.Time
	for i := 1; i <= rounds; i++ {
		tick(15 * time.Minute)
		if i == rounds/2 {
			st.Event(EventDiagResumed, "diag-log-ok") // a rare event in the middle of the outage
			midAt = clk.t
		}
	}
	lastSlowAt = clk.t
	close(host.release)
	host.slow.Store(false)
	gc.innerW.wait(15 * time.Second)
	tick(15 * time.Minute) // the host read is back

	m := st.Manifest()
	if len(m.Events) > maxEvents {
		t.Fatalf("%d events kept, the window is %d", len(m.Events), maxEvents)
	}
	repeats := len(eventsOfKinds(m, EventHostStillSlow, EventThrottled))
	if repeats < maxEvents/2 {
		t.Fatalf("only %d repeat events kept: the window should still hold the newest of them", repeats)
	}
	has := func(kind string, at time.Time) bool {
		for _, e := range eventsOfKinds(m, kind) {
			if e.T.Equal(at) {
				return true
			}
		}
		return false
	}
	for _, w := range []struct {
		kind string
		at   time.Time
	}{
		{EventDiagStopped, t0},
		{EventHostSlow, t0},
		{EventDiagResumed, midAt},
		{EventHostStillSlow, lastSlowAt}, // the newest repeat stays
		{EventHostRecovered, clk.t},
	} {
		if !has(w.kind, w.at) {
			t.Errorf("%s at +%s was pushed out of the event window by the repeats of a host that stays slow (%d events, %d repeats)",
				w.kind, w.at.Sub(t0), len(m.Events), repeats)
		}
	}
}
