package blackbox

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCoreTier(t *testing.T) {
	want := []string{"diskCpu", "host", "iis", "memPressure", "mongo", "redis", "sqlHost"}
	names := append(registeredNames(), hostGroup)
	slices.Sort(names)
	var core []string
	for _, name := range names {
		if coreTier(name) {
			core = append(core, name)
		}
	}
	if !slices.Equal(core, want) {
		t.Fatalf("core tier = %v, want %v", core, want)
	}
}

type stressHost struct {
	calls int
	wait  time.Duration
}

func (h *stressHost) Collect(time.Time) (Sample, error) {
	h.calls++
	time.Sleep(h.wait)
	return Sample{CPU: fp64(99), Procs: []ProcRow{{PID: 123}}}, nil
}

func (*stressHost) Close() error { return nil }

type stressGroup struct {
	*fakeGroup
	wait time.Duration
}

func (g *stressGroup) Collect(now time.Time, dt float64) (any, error) {
	time.Sleep(g.wait)
	return g.fakeGroup.Collect(now, dt)
}

func testCoreGroups() []*fakeGroup {
	return []*fakeGroup{
		{name: "diskCpu", result: &DiskCPUGroup{}},
		{name: "memPressure", result: &MemPressureGroup{}},
		{name: "iis", optional: true, result: &IISGroup{}},
		{name: "redis", optional: true, result: &RedisGroup{}},
		{name: "sqlHost", optional: true, result: &SQLHostGroup{}},
	}
}

func TestHostBusyKeepsCadenceAndSlowResults(t *testing.T) {
	b := NewBudget(15)
	host := &stressHost{}
	groups := append(testCoreGroups(), &fakeGroup{name: "tcp", optional: true, result: &TCPGroup{}})
	slowCore := &stressGroup{fakeGroup: groups[0]}
	slowOptional := &stressGroup{fakeGroup: groups[len(groups)-1]}
	inputs := []Group{slowCore, groups[1], groups[2], groups[3], groups[4], slowOptional}
	c := NewGroupCollector(host, inputs, b).(*groupCollector)
	rounds := budgetWarmupCycles + budgetWindowTicks*(budgetOverWindows+1)
	for i := 0; i < rounds; i++ {
		host.wait, slowCore.wait, slowOptional.wait = 0, 0, 0
		if i == budgetWarmupCycles || i == budgetWarmupCycles+1 {
			host.wait = hostSerialWait + 100*time.Millisecond
			slowCore.wait, slowOptional.wait = groupSerialWait+100*time.Millisecond, groupSerialWait+100*time.Millisecond
		}
		now := t0.Add(time.Duration(i) * 15 * time.Second)
		b.Cycle(now, rdCalm, true)
		s, err := c.Collect(now)
		if err != nil || len(s.Missing) != 0 || s.CPU == nil || len(s.Procs) != 1 ||
			s.DiskCPU == nil || s.MemPressure == nil || s.IIS == nil || s.Redis == nil || s.SQLHost == nil || s.TCP == nil {
			t.Fatalf("round %d lost readings: missing=%v err=%v", i, s.Missing, err)
		}
		if len(c.ThrottleMarks()) != 0 || b.OptionalInterval() != 15 {
			t.Fatalf("round %d: optional cadence %d, markers %v", i, b.OptionalInterval(), c.ThrottleMarks())
		}
	}
	if host.calls != rounds {
		t.Fatalf("host calls = %d, want %d", host.calls, rounds)
	}
	for i, g := range groups {
		if g.calls != rounds || c.slots[i].failures != 0 || !c.slots[i].retry.IsZero() {
			t.Fatalf("%s: calls=%d, want %d with no backoff", g.name, g.calls, rounds)
		}
	}
}

func TestOwnOverspendOnlyThinsOptionalGroups(t *testing.T) {
	for _, tc := range []struct {
		reason throttleReason
		self   SelfReading
	}{
		{throttleOwnCPU, SelfReading{CPUPct: 1.2, WallSeconds: 15}},
		{throttleOwnHeap, SelfReading{HeapInUse: 34 << 20}},
		{throttleOwnPrivate, SelfReading{Private: 132 << 20}},
	} {
		t.Run(string(tc.reason), func(t *testing.T) {
			g := newRig(t, func(cfg *Config) { cfg.IntervalSeconds = 15 })
			b := NewBudget(15)
			host := &stressHost{}
			core := testCoreGroups()
			optional := []*fakeGroup{
				{name: "events", optional: true, result: &EventsGroup{}},
				{name: "proc10", optional: true, result: &Proc10Group{}},
				{name: "procIO", optional: true, result: &ProcIOGroup{}},
			}
			var input []Group
			for _, group := range append(core, optional...) {
				input = append(input, group)
			}
			c := NewGroupCollector(host, input, b)
			g.r.o.Collector, g.r.o.Budget = c, b
			g.r.o.SelfUsage = func() (SelfReading, bool) { return tc.self, true }
			rounds := budgetWarmupCycles + budgetWindowTicks*budgetOverWindows + 2
			for i := 0; i < rounds; i++ {
				g.tick(15 * time.Second)
			}
			if b.OptionalInterval() != 30 || host.calls != rounds {
				t.Fatalf("optional cadence %d, host calls %d, want 30 and %d", b.OptionalInterval(), host.calls, rounds)
			}
			for _, group := range core {
				if group.calls != rounds {
					t.Fatalf("core %s calls = %d, want %d", group.name, group.calls, rounds)
				}
			}
			disk, err := ReadManifest(g.s.Dir())
			if err != nil {
				t.Fatal(err)
			}
			marks := eventsOfKinds(disk, EventThrottled)
			if len(marks) != len(optional) || disk.CadenceSeconds() != 15 {
				t.Fatalf("stored markers %v and cadence %d", marks, disk.CadenceSeconds())
			}
			for i, group := range optional {
				want := throttleMark{reason: tc.reason, group: group.name}
				if got, ok := parseThrottleDetail(marks[i].Detail); !ok || got != want || group.calls != rounds-2 {
					t.Fatalf("%s: calls=%d marker=%+v, want %d calls and %s", group.name, group.calls, marks[i], rounds-2, want.detail())
				}
			}
		})
	}
}

func TestSamplerBackoffAndRecovery(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"events", context.DeadlineExceeded},
		{"aspnet", errors.New("provider error")},
		{"proc10", errors.New("counter query failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := NewBudget(15)
			g := &fakeGroup{name: tc.name, optional: true, err: tc.err}
			healthy := &fakeGroup{name: "diskCpu", result: &DiskCPUGroup{}}
			c := NewGroupCollector(&stubCollector{}, []Group{g, healthy}, b).(*groupCollector)
			now := t0
			ticks := 0
			tick := func(wantCalls int, marked bool) {
				t.Helper()
				ticks++
				s, err := c.Collect(now)
				if err != nil || s.DiskCPU == nil || healthy.calls != ticks || g.calls != wantCalls || b.OptionalInterval() != 15 {
					t.Fatalf("tick %d calls=%d healthy=%d optional=%d err=%v", ticks, g.calls, healthy.calls, b.OptionalInterval(), err)
				}
				marks := c.ThrottleMarks()
				want := throttleMark{reason: throttleFailing, group: tc.name}
				if (marked && !slices.Equal(marks, []throttleMark{want})) || (!marked && len(marks) != 0) {
					t.Fatalf("tick %d markers=%v, marked=%t", ticks, marks, marked)
				}
			}
			for i := 1; i <= failureStrikes; i++ {
				tick(i, i == failureStrikes)
				if i < failureStrikes {
					now = now.Add(15 * time.Second)
				}
			}
			calls := failureStrikes
			for _, delay := range []time.Duration{30, 60, 120, 240, 480, 900, 900} {
				retry := now.Add(delay * time.Second)
				now = retry.Add(-15 * time.Second)
				tick(calls, true)
				now = retry
				calls++
				tick(calls, true)
			}
			g.err = nil // a successful empty read also covers a quiet event log
			now = now.Add(failureMaxDelay)
			tick(calls+1, false)
			now = now.Add(15 * time.Second)
			tick(calls+2, false)
			g.err = tc.err
			now = now.Add(15 * time.Second)
			tick(calls+3, false) // a new failure starts a fresh streak
		})
	}
}

func TestCoreGroupsNeverFailingBackoff(t *testing.T) {
	for _, name := range []string{"iis", "redis"} {
		t.Run(name, func(t *testing.T) {
			b := NewBudget(15)
			bad := &fakeGroup{name: name, optional: true, err: errors.New("counter query failed")}
			healthy := &fakeGroup{name: "diskCpu", result: &DiskCPUGroup{}}
			c := NewGroupCollector(&stubCollector{}, []Group{bad, healthy}, b).(*groupCollector)
			const rounds = 20
			for i := 1; i <= rounds; i++ {
				now := t0.Add(time.Duration(i-1) * 15 * time.Second)
				s, err := c.Collect(now)
				if err != nil || s.DiskCPU == nil || bad.calls != i || healthy.calls != i {
					t.Fatalf("round %d: calls=%d healthy=%d err=%v", i, bad.calls, healthy.calls, err)
				}
				if marks := c.ThrottleMarks(); len(marks) != 0 {
					t.Fatalf("round %d: unexpected markers %v", i, marks)
				}
				if !missingHas(s, name) || strings.Contains(strings.Join(s.Missing, ","), "skipped") {
					t.Fatalf("round %d: missing=%v, want the plain error entry", i, s.Missing)
				}
				if w := c.slots[0]; w.failures != 0 || w.delay != 0 || !w.retry.IsZero() {
					t.Fatalf("round %d: core slot entered back-off: %+v", i, w)
				}
			}
		})
	}
}

func TestOptionalGroupStillBacksOffAfterThreeErrors(t *testing.T) {
	b := NewBudget(15)
	bad := &fakeGroup{name: "events", optional: true, err: errors.New("provider error")}
	c := NewGroupCollector(&stubCollector{}, []Group{bad}, b).(*groupCollector)
	for i := 1; i <= failureStrikes; i++ {
		if _, err := c.Collect(t0.Add(time.Duration(i-1) * 15 * time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if want := []throttleMark{{reason: throttleFailing, group: "events"}}; !slices.Equal(c.ThrottleMarks(), want) {
		t.Fatalf("markers after %d errors = %v, want %v", failureStrikes, c.ThrottleMarks(), want)
	}
	if _, err := c.Collect(t0.Add(time.Duration(failureStrikes) * 15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if bad.calls != failureStrikes {
		t.Fatalf("calls = %d, want %d: the delayed round must be skipped", bad.calls, failureStrikes)
	}
}

func TestThrottledMarkersSurviveRestartAndRateLimit(t *testing.T) {
	dir := t.TempDir()
	clk := &clock{t: t0}
	store := openT(t, dir, "first", clk)
	marks := []throttleMark{{throttleFailing, "events"}, {throttleFailing, "aspnet"}, {throttleOwnCPU, "events"}, {throttleReadCap, "events"}}
	store.recordThrottled(clk.t, marks)
	if err := store.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	clk.t = t0.Add(9 * time.Minute)
	store = openT(t, dir, "second", clk)
	store.recordThrottled(clk.t, marks)
	if got := eventsOfKinds(store.Manifest(), EventThrottled); len(got) != len(marks) {
		t.Fatalf("restarted store repeated markers before ten minutes: %+v", got)
	}
	clk.t = t0.Add(throttleMarkEvery)
	store.recordThrottled(clk.t, marks)
	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := eventsOfKinds(m, EventThrottled)
	if len(got) != 2*len(marks) {
		t.Fatalf("on-disk throttled markers = %+v", got)
	}
	for i, event := range got {
		want := marks[i%len(marks)]
		if mark, ok := parseThrottleDetail(event.Detail); !ok || mark != want {
			t.Fatalf("event %d = %+v, want %s", i, event, want.detail())
		}
	}

	for _, detail := range []string{"host-high:events", "failing", "failing:", "failing:events:timeout", "failing:provider text"} {
		if _, ok := parseThrottleDetail(detail); ok {
			t.Errorf("accepted malformed marker detail %q", detail)
		}
	}
}

func TestReadCapThrottleDetail(t *testing.T) {
	want := throttleMark{reason: throttleReadCap, group: "events"}
	if got, ok := parseThrottleDetail("read-cap:events"); !ok || got != want {
		t.Fatalf("read-cap:events parsed as (%+v, %t), want %+v", got, ok, want)
	}
	for _, detail := range []string{"unknown:events", "read-cap:unknown", "read-cap:events:more", "read-cap:event log"} {
		if _, ok := parseThrottleDetail(detail); ok {
			t.Errorf("accepted invalid detail %q", detail)
		}
	}
	for _, name := range append(registeredNames(), hostGroup) {
		if !coreTier(name) {
			continue
		}
		if _, ok := parseThrottleDetail("read-cap:" + name); ok {
			t.Errorf("accepted read-cap for core group %q", name)
		}
	}
}

func TestEventsReadCapMarker(t *testing.T) {
	r := newRig(t, func(cfg *Config) { cfg.IntervalSeconds = 15 })
	sys, app := &fakeSubscription{}, &fakeSubscription{}
	// Give System a longer burst to also exercise a cap on its fair
	// share after Application has drained.
	sys.add(1, 3*maxEventsPerTick/2+1, r.clk.t)
	app.add(2, maxEventsPerTick/2+1, r.clk.t)
	events, _ := subsGroup(sys, app)
	groups := []Group{events}
	for _, g := range testCoreGroups() {
		groups = append(groups, g)
	}
	r.r.o.Collector = NewGroupCollector(r.col, groups, NewBudget(15))
	for range 4 {
		r.tick(15 * time.Second)
	}
	samples := readSamples(t, r.s.Dir())
	if len(samples) != 4 {
		t.Fatalf("stored %d samples, want 4", len(samples))
	}
	for i, sample := range samples {
		if sample.Events == nil || sample.Events.Truncated != (i < 3) {
			t.Fatalf("round %d: events = %+v", i, sample.Events)
		}
		if sample.CPU == nil || sample.DiskCPU == nil || sample.MemPressure == nil || sample.IIS == nil || sample.Redis == nil || sample.SQLHost == nil {
			t.Fatalf("round %d lost core samples: missing=%v", i, sample.Missing)
		}
	}
	m, err := ReadManifest(r.s.Dir())
	if err != nil {
		t.Fatal(err)
	}
	marks := eventsOfKinds(m, EventThrottled)
	if len(marks) != 1 || marks[0].Detail != "read-cap:events" || !marks[0].T.Equal(samples[0].T) {
		t.Fatalf("throttled markers = %+v, want one read-cap:events at the first cap", marks)
	}
}

func TestThrottleBookkeepingFootprintGate(t *testing.T) {
	g := newRig(t, nil)
	b := NewBudget(15)
	b.optional, b.reason = 30, throttleOwnCPU
	c := groupCollector{budget: b, base: 15 * time.Second}
	opt := &fakeGroup{name: "events", optional: true}
	now := t0.Add(15 * time.Second)
	c.mark(throttleOwnCPU, opt.name)
	g.s.recordThrottled(now, c.ThrottleMarks())
	g.s.SetBudget(b.Persisted())
	allocs := testing.AllocsPerRun(200, func() {
		c.marks = c.marks[:0]
		if c.ownSkip(opt, now, t0) {
			c.mark(b.reason, opt.name)
		}
		g.s.SetBudget(b.Persisted())
		g.s.recordThrottled(now, c.ThrottleMarks())
	})
	if allocs != 0 {
		t.Fatalf("steady optional skips and suppressed marker allocated %.2f times per tick, want 0", allocs)
	}
}
