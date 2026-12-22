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
// events make up the rest (BL-622).
func TestBL622TrimEventsDropsRepeatsFirst(t *testing.T) {
	ev := func(kind string, m int) Event {
		return Event{T: t0.Add(time.Duration(m) * time.Minute), Kind: kind}
	}
	in := []Event{ev(EventRestart, 0), ev(EventHostSlow, 1), ev(EventHostStillSlow, 2), ev(EventThrottled, 3),
		ev(EventCollectStillFailing, 4), ev(EventWriteStillFailing, 5), ev(EventDiagStopped, 6), ev(EventHostStillSlow, 7)}
	got := trimEvents(slices.Clone(in), 5)
	want := []Event{in[0], in[1], in[5], in[6], in[7]}
	if !slices.Equal(got, want) {
		t.Fatalf("trim to 5:\n got %v\nwant %v", got, want)
	}
	// Six events must go and there are five repeats: all five go, then the oldest other event.
	got = trimEvents(slices.Clone(in), 2)
	want = []Event{in[1], in[6]}
	if !slices.Equal(got, want) {
		t.Fatalf("trim to 2:\n got %v\nwant %v", got, want)
	}
	if got := trimEvents(slices.Clone(in), len(in)); !slices.Equal(got, in) {
		t.Fatalf("nothing to trim: %v", got)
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
