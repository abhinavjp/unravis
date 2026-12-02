package blackbox

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// BL-691 part 1: aspnet and clr never opened on UK-01 (round log "aspnet:0:skipped,
// clr:0:skipped"). These tests pin every path string, every open decision (opens,
// not applicable, real error) and the silence of a not-applicable group. None of
// this is live-verified: it needs a Windows Server with ASP.NET and .NET Framework
// counters (see the typeperf commands in docs/blackbox/ROOT-CAUSE-SCENARIOS.md).

// fakePathSource is a pathCounterSource that holds exactly the paths it was given.
type fakePathSource struct {
	paths  []string
	closed bool
}

func (f *fakePathSource) Collect() ([]CounterReading, error) { return nil, nil }
func (f *fakePathSource) Close() error                       { f.closed = true; return nil }
func (f *fakePathSource) Paths() []string                    { return f.paths }

// swapTolerantOpen replaces both tolerant opens for one test. plain answers the
// plain open (ASP.NET), wild the wildcard open (CLR); each call is recorded.
func swapTolerantOpen(t *testing.T, plain, wild func(paths []string) (pathCounterSource, error)) (plainCalls, wildCalls *[][]string) {
	t.Helper()
	sp, sw := openTolerantPDH, openTolerantWildPDH
	t.Cleanup(func() { openTolerantPDH, openTolerantWildPDH = sp, sw })
	pc, wc := &[][]string{}, &[][]string{}
	openTolerantPDH = func(paths []string) (pathCounterSource, error) {
		*pc = append(*pc, paths)
		return plain(paths)
	}
	openTolerantWildPDH = func(paths []string) (pathCounterSource, error) {
		*wc = append(*wc, paths)
		return wild(paths)
	}
	return pc, wc
}

func pdhAbsentOpenErr() error {
	return fmt.Errorf("no counters: %w: %w", errPDHAbsent, errPDHMissing)
}

func neverCalled(t *testing.T) func([]string) (pathCounterSource, error) {
	return func([]string) (pathCounterSource, error) {
		t.Error("this open must not be called")
		return nil, errors.New("unexpected open")
	}
}

func TestASPNETPathStringsPinned(t *testing.T) {
	want := []string{
		`\ASP.NET\Requests Queued`,
		`\ASP.NET\Requests Rejected`,
		`\ASP.NET\Request Wait Time`,
		`\ASP.NET\Application Restarts`,
		`\ASP.NET\Requests Current`,
	}
	if got := aspnetPathsFor("ASP.NET"); !reflect.DeepEqual(got, want) {
		t.Errorf("version-neutral paths = %q, want %q", got, want)
	}
	wantV4 := make([]string, len(want))
	for i, p := range want {
		wantV4[i] = strings.Replace(p, `\ASP.NET\`, `\ASP.NET v4.0.30319\`, 1)
	}
	if got := aspnetPathsFor("ASP.NET v4.0.30319"); !reflect.DeepEqual(got, wantV4) {
		t.Errorf("v4.0.30319 paths = %q, want %q", got, wantV4)
	}
	if !reflect.DeepEqual(aspnetObjects, []string{"ASP.NET", "ASP.NET v4.0.30319"}) {
		t.Errorf("objects tried = %q, want the version-neutral object first, then v4.0.30319", aspnetObjects)
	}
	if !reflect.DeepEqual(aspnetPaths, want) {
		t.Errorf("aspnetPaths = %q, want the version-neutral set %q", aspnetPaths, want)
	}
}

func TestASPNETSpecsFollowTheOpenedObject(t *testing.T) {
	for _, object := range aspnetObjects {
		specs := aspnetSpecsFor(object)
		if len(specs) != 5 {
			t.Fatalf("%s: %d specs, want 5", object, len(specs))
		}
		for _, s := range specs {
			if !strings.HasPrefix(s.Path, `\`+object+`\`) {
				t.Errorf("%s: spec path %q is not on the opened object", object, s.Path)
			}
		}
		// Only Requests Rejected is a rate; the rest are gauges.
		for _, s := range specs {
			wantRate := strings.HasSuffix(s.Path, `\Requests Rejected`)
			if (s.Kind == KindRate) != wantRate {
				t.Errorf("%s: kind of %q = %v, rate want %v", object, s.Path, s.Kind, wantRate)
			}
		}
	}
}

func TestOpenASPNETSourceUsesFirstObjectThatHasCounters(t *testing.T) {
	var src *fakePathSource
	pc, _ := swapTolerantOpen(t, func(paths []string) (pathCounterSource, error) {
		src = &fakePathSource{paths: paths}
		return src, nil
	}, neverCalled(t))
	got, specs, err := openASPNETSource()
	if err != nil {
		t.Fatalf("openASPNETSource: %v", err)
	}
	if got != CounterSource(src) {
		t.Error("returned source is not the one opened")
	}
	if len(*pc) != 1 || !reflect.DeepEqual((*pc)[0], aspnetPathsFor("ASP.NET")) {
		t.Fatalf("opens = %q, want exactly one open of the version-neutral paths (no doubled per-round cost)", *pc)
	}
	if specs[0].Path != `\ASP.NET\Requests Queued` {
		t.Errorf("first spec = %q", specs[0].Path)
	}
}

func TestOpenASPNETSourceFallsBackToVersionedObject(t *testing.T) {
	pc, _ := swapTolerantOpen(t, func(paths []string) (pathCounterSource, error) {
		if strings.HasPrefix(paths[0], `\ASP.NET\`) {
			return nil, pdhAbsentOpenErr() // Server 2016+ with only the v4 object
		}
		return &fakePathSource{paths: paths}, nil
	}, neverCalled(t))
	_, specs, err := openASPNETSource()
	if err != nil {
		t.Fatalf("openASPNETSource: %v", err)
	}
	if len(*pc) != 2 {
		t.Fatalf("opens = %d, want 2 (neutral absent, then v4)", len(*pc))
	}
	for _, s := range specs {
		if !strings.HasPrefix(s.Path, `\ASP.NET v4.0.30319\`) {
			t.Errorf("spec %q, want the v4.0.30319 object that opened", s.Path)
		}
	}
}

func TestOpenASPNETSourceNothingIsNotApplicableWithReason(t *testing.T) {
	pc, _ := swapTolerantOpen(t, func([]string) (pathCounterSource, error) { return nil, pdhAbsentOpenErr() }, neverCalled(t))
	_, _, err := openASPNETSource()
	if !errors.Is(err, errNotApplicable) {
		t.Fatalf("err = %v, want not applicable (no ASP.NET here is no work, not a fault)", err)
	}
	if got := notApplicableReason(err); got != aspnetAbsentWhy {
		t.Errorf("reason = %q, want %q", got, aspnetAbsentWhy)
	}
	if len(*pc) != len(aspnetObjects) {
		t.Errorf("opens = %d, want one per object (%d)", len(*pc), len(aspnetObjects))
	}
}

func TestOpenASPNETSourceRealFailureStaysAnError(t *testing.T) {
	boom := errors.New("PdhOpenQuery: 0x800007D0")
	pc, _ := swapTolerantOpen(t, func([]string) (pathCounterSource, error) { return nil, boom }, neverCalled(t))
	_, _, err := openASPNETSource()
	if !errors.Is(err, boom) || errors.Is(err, errNotApplicable) {
		t.Fatalf("err = %v, want the real failure, never not-applicable", err)
	}
	if len(*pc) != 1 {
		t.Errorf("opens = %d, want 1: a real failure must not be retried on the other object", len(*pc))
	}
	// The mixed result (errPDHNoCounters without errPDHAbsent) is pinned against the
	// real PDH error values in pdh_wild_absent_windows_test.go.
}

func TestASPNETFactoryReportsNotApplicableWithReason(t *testing.T) {
	swapTolerantOpen(t, func([]string) (pathCounterSource, error) { return nil, pdhAbsentOpenErr() }, neverCalled(t))
	g, err := newASPNETGroup(GroupDeps{Cores: 4})
	if g != nil || !errors.Is(err, errNotApplicable) {
		t.Fatalf("(%v, %v), want (nil, not applicable)", g, err)
	}
	if notApplicableReason(err) == "" {
		t.Error("no plain reason attached")
	}
}

func TestASPNETFactoryUsesSpecsOfTheOpenedObject(t *testing.T) {
	var v4 []CounterReading
	swapTolerantOpen(t, func(paths []string) (pathCounterSource, error) {
		if strings.HasPrefix(paths[0], `\ASP.NET\`) {
			return nil, pdhAbsentOpenErr()
		}
		for _, p := range paths {
			v4 = append(v4, CounterReading{Path: p, Value: 4, OK: true})
		}
		return &readingSource{fakePathSource{paths: paths}, v4}, nil
	}, neverCalled(t))
	g, err := newASPNETGroup(GroupDeps{Cores: 4})
	if err != nil {
		t.Fatal(err)
	}
	v, err := g.Collect(time.Unix(1000, 0), 0)
	if err != nil {
		t.Fatal(err)
	}
	grp, _ := v.(*ASPNETGroup)
	if grp == nil || grp.RequestsQueued == nil || *grp.RequestsQueued != 4 || grp.RequestsCurrent == nil {
		t.Fatalf("group = %+v, want the v4 readings mapped to fields", grp)
	}
}

// readingSource is a fakePathSource that returns fixed readings.
type readingSource struct {
	fakePathSource
	readings []CounterReading
}

func (r *readingSource) Collect() ([]CounterReading, error) { return r.readings, nil }

func TestCLRPathStringsPinned(t *testing.T) {
	want := []string{
		`\.NET CLR Memory(*)\Process ID`,
		`\.NET CLR Memory(*)\Gen 0 heap size`,
		`\.NET CLR Memory(*)\Gen 1 heap size`,
		`\.NET CLR Memory(*)\Gen 2 heap size`,
		`\.NET CLR Memory(*)\Large Object Heap size`,
		`\.NET CLR Memory(*)\% Time in GC`,
		`\.NET CLR Memory(*)\Allocated Bytes/sec`,
		`\.NET CLR LocksAndThreads(*)\Contention Rate/sec`,
		`\.NET CLR LocksAndThreads(*)\# of current physical threads`,
		`\.NET CLR Exceptions(*)\# of Exceps Thrown/sec`,
		`\Process(*)\ID Process`,
		`\Process(*)\Elapsed Time`,
	}
	if !reflect.DeepEqual(clrPaths, want) {
		t.Errorf("clrPaths = %q, want %q", clrPaths, want)
	}
}

func TestOpenCLRSourceDecisions(t *testing.T) {
	memID := `\.NET CLR Memory(w3wp)\Process ID`
	cases := []struct {
		name       string
		open       func(paths []string) (pathCounterSource, error)
		wantNA     bool
		wantReason string
		wantErr    bool
		wantClosed bool
	}{
		{
			name: "memory counters present",
			open: func(p []string) (pathCounterSource, error) {
				return &fakePathSource{paths: []string{memID, `\Process(w3wp)\ID Process`}}, nil
			},
		},
		{
			name: "memory present, exceptions and locks absent (trimmed host): still opens",
			open: func(p []string) (pathCounterSource, error) {
				return &fakePathSource{paths: []string{memID, `\.NET CLR Memory(w3wp)\Gen 0 heap size`}}, nil
			},
		},
		{
			name:       "no CLR object at all",
			open:       func([]string) (pathCounterSource, error) { return nil, pdhAbsentOpenErr() },
			wantNA:     true,
			wantReason: clrAbsentWhy,
		},
		{
			name: "CLR objects other than Memory only: nothing to tie to a process",
			open: func([]string) (pathCounterSource, error) {
				return &fakePathSource{paths: []string{`\.NET CLR Exceptions(w3wp)\# of Exceps Thrown/sec`, `\Process(w3wp)\ID Process`}}, nil
			},
			wantNA:     true,
			wantReason: clrNoMemoryWhy,
			wantClosed: true,
		},
		{
			name:    "real PDH failure stays an error",
			open:    func([]string) (pathCounterSource, error) { return nil, errors.New("PdhExpandWildCardPath: 0x80000001") },
			wantErr: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var opened pathCounterSource
			_, wc := swapTolerantOpen(t, neverCalled(t), func(paths []string) (pathCounterSource, error) {
				s, err := c.open(paths)
				opened = s
				return s, err
			})
			src, err := openCLRSource()
			if len(*wc) != 1 || !reflect.DeepEqual((*wc)[0], clrPaths) {
				t.Fatalf("wildcard opens = %q, want one open of clrPaths", *wc)
			}
			switch {
			case c.wantNA:
				if !errors.Is(err, errNotApplicable) || src != nil {
					t.Fatalf("(%v, %v), want (nil, not applicable)", src, err)
				}
				if got := notApplicableReason(err); got != c.wantReason {
					t.Errorf("reason = %q, want %q", got, c.wantReason)
				}
			case c.wantErr:
				if err == nil || errors.Is(err, errNotApplicable) {
					t.Fatalf("err = %v, want a real error", err)
				}
			default:
				if err != nil || src == nil {
					t.Fatalf("(%v, %v), want an open source", src, err)
				}
			}
			if f, ok := opened.(*fakePathSource); ok && f.closed != c.wantClosed {
				t.Errorf("closed = %v, want %v (an unusable source must be released)", f.closed, c.wantClosed)
			}
		})
	}
}

func TestCLRNoTargetsStillDropsTheGroupBeforeAnyOpen(t *testing.T) {
	swapTolerantOpen(t, neverCalled(t), neverCalled(t))
	g, err := newCLRGroup(GroupDeps{Cores: 4})
	if g != nil || !errors.Is(err, errNoTargets) {
		t.Fatalf("(%v, %v), want (nil, errNoTargets) with no PDH touched", g, err)
	}
}

func TestHasFrameworkTarget(t *testing.T) {
	if hasFrameworkTarget(nil) {
		t.Error("no targets: want false")
	}
	if hasFrameworkTarget([]ResolvedTarget{{Runtime: 2}, {Runtime: 0}}) {
		t.Error("non-Framework runtimes only: want false")
	}
	if !hasFrameworkTarget([]ResolvedTarget{{Runtime: 2}, {Runtime: 1}}) {
		t.Error("a Framework target: want true")
	}
}

func TestCLRSkipsTheReadWithoutAFrameworkTarget(t *testing.T) {
	src := &countingSource{}
	g, err := newCLRGroup(GroupDeps{Source: src, Cores: 4,
		Targets: func() []ResolvedTarget { return []ResolvedTarget{{Runtime: 2}} }})
	if err != nil {
		t.Fatal(err)
	}
	v, err := g.Collect(time.Unix(1000, 0), 0)
	if v != nil || err != nil {
		t.Fatalf("(%v, %v), want (nil, nil)", v, err)
	}
	if src.collects != 0 {
		t.Fatalf("machine-wide reads = %d, want 0 when only non-Framework targets are selected", src.collects)
	}
}

type countingSource struct{ collects int }

func (c *countingSource) Collect() ([]CounterReading, error) { c.collects++; return nil, nil }
func (c *countingSource) Close() error                       { return nil }

// The skip decisions: a not-applicable group never shows in Missing, never strikes
// and says why exactly once at start; a real factory error is a failure, not quiet.
func TestBuildGroupsNotApplicableKeepsReasonAndStaysSilent(t *testing.T) {
	swapRegistry(t)
	why := "this server has no widget counters"
	f := &naFactory{answer: func(int) (Group, error) { return nil, notApplicableBecause(why) }}
	RegisterGroup("vm", true, f.build)
	groups := BuildGroups(GroupDeps{})
	lines := NotApplicableLines(groups)
	if len(lines) != 1 || lines[0] != [2]string{"vm", why} {
		t.Fatalf("lines = %v, want one (vm, reason)", lines)
	}
	c := NewGroupCollector(&stubCollector{}, groups, NewBudget(15)).(*groupCollector)
	s, err := c.Collect(time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Missing) != 0 || len(c.ThrottleMarks()) != 0 {
		t.Fatalf("Missing = %v, marks = %v, want silence", s.Missing, c.ThrottleMarks())
	}
}

func TestNotApplicableWithoutReasonAndRealErrorsAreNotListed(t *testing.T) {
	swapRegistry(t)
	RegisterGroup("vm", true, (&naFactory{answer: notApplicable}).build)
	RegisterGroup("iis", true, (&naFactory{answer: func(int) (Group, error) { return nil, errors.New("PDH exploded") }}).build)
	if lines := NotApplicableLines(BuildGroups(GroupDeps{})); len(lines) != 0 {
		t.Fatalf("lines = %v, want none: a bare not-applicable has no reason and a real error is not 'not applicable'", lines)
	}
}

func TestNotApplicableReasonSurvivesWrappers(t *testing.T) {
	swapRegistry(t)
	RegisterGroup("vm", true, (&naFactory{answer: func(int) (Group, error) { return nil, notApplicableBecause("why now") }}).build)
	groups := BuildGroups(GroupDeps{})
	wrapped := []Group{
		&trackedGroup{name: "vm", inner: groups[0]},
		&everyGroup{inner: groups[0], every: time.Minute},
		&trackedGroup{name: "vm", inner: &everyGroup{inner: groups[0], every: time.Minute}},
	}
	for i, w := range wrapped {
		if got := notApplicableWhyOf(w); got != "why now" {
			t.Errorf("wrapper %d: reason = %q, want %q", i, got, "why now")
		}
	}
}

func TestNotApplicableReasonClearsOnceTheGroupBuilds(t *testing.T) {
	swapRegistry(t)
	f := &naFactory{answer: func(n int) (Group, error) {
		if n == 1 {
			return nil, notApplicableBecause("not yet")
		}
		return &fakeGroup{name: "vm", optional: true, result: balloonPayload()}, nil
	}}
	RegisterGroup("vm", true, f.build)
	groups := BuildGroups(GroupDeps{})
	c := NewGroupCollector(&stubCollector{}, groups, NewBudget(15)).(*groupCollector)
	t0 := time.Unix(1_000_000, 0)
	_, _ = c.Collect(t0)
	_, _ = c.Collect(t0.Add(notApplicableRecheck + time.Second))
	if lines := NotApplicableLines(groups); len(lines) != 0 {
		t.Fatalf("lines = %v, want none after the group built", lines)
	}
}

// A process-set change that arrives while every selected target is still of
// unknown runtime (lazy detection) must not be lost: the skipped round returns no
// error, so the change tracker acks it, and the refresh has to be remembered.
func TestCLRRefreshSurvivesASkippedRoundWhenRuntimeFlipsToFramework(t *testing.T) {
	src := &clrFakeSource{paths: clrInstancePaths("w3wp")}
	src.readings = []CounterReading{
		clrReading(".NET CLR Memory", "w3wp", "Process ID", 100),
		clrReading(".NET CLR Memory", "w3wp", "Gen 0 heap size", 1),
	}
	clrProcessIdent(src, "w3wp", 100, 1)
	runtime := uint8(0) // not yet detected
	targets := func() []ResolvedTarget {
		return []ResolvedTarget{{Key: "pool:a", PID: 100, Start: 1, Runtime: runtime}}
	}
	gen := uint64(1)
	tracker := &changeTracker{current: func() uint64 { return gen }, acked: map[string]uint64{}}
	g := newCLRTestGroup(t, src, targets, func() bool { return tracker.dirty("clr") })
	tg := &trackedGroup{name: "clr", tracker: tracker, inner: g}
	now := time.Unix(1000, 0)

	// Round 1: generation 1 is new, the target is not Framework: skipped and acked.
	if v, err := tg.Collect(now, 15); v != nil || err != nil {
		t.Fatalf("skipped round = (%v, %v), want (nil, nil)", v, err)
	}
	if src.refreshes != 0 {
		t.Fatalf("refreshes = %d, want 0 while skipping", src.refreshes)
	}
	if tracker.dirty("clr") {
		t.Fatal("the skipped round was not acked: the test no longer models the ack-on-skip path")
	}
	// Round 2: the runtime is detected, with no new generation. The refresh that
	// the acked generation asked for must still happen, once.
	runtime = 1
	ageElapsed(src.readings, 15)
	v, err := tg.Collect(now.Add(15*time.Second), 15)
	if err != nil {
		t.Fatal(err)
	}
	if src.refreshes != 1 {
		t.Fatalf("refreshes = %d, want 1: the change seen on the skipped round must be refreshed", src.refreshes)
	}
	if grp, _ := v.(*CLRGroup); grp == nil || len(grp.Targets) != 1 {
		t.Fatalf("group = %+v, want the Framework target", v)
	}
	// Round 3: nothing new, so no further refresh.
	ageElapsed(src.readings, 15)
	if _, err := tg.Collect(now.Add(30*time.Second), 15); err != nil {
		t.Fatal(err)
	}
	if src.refreshes != 1 {
		t.Fatalf("refreshes = %d, want the stale flag cleared after one refresh", src.refreshes)
	}
}

// Every not-applicable reason is written in one diagnostics line; none may be cut
// by diagValue (160 bytes) and each stays well under it.
func TestEveryNotApplicableReasonFitsTheDiagLineUntruncated(t *testing.T) {
	for name, why := range map[string]string{
		"aspnet": aspnetAbsentWhy, "clr": clrAbsentWhy, "clr-no-memory": clrNoMemoryWhy,
	} {
		if len(why) >= 140 {
			t.Errorf("%s reason is %d bytes, want under 140", name, len(why))
		}
		if got := diagValue(why); len(got) != len(why) || strings.HasSuffix(got, "...") {
			t.Errorf("%s reason is cut or changed in length by diagValue: %q", name, got)
		}
		if strings.Contains(strings.ToLower(why), "not installed") && !strings.Contains(why, "cannot read") && !strings.Contains(why, "unreadable") {
			t.Errorf("%s reason claims 'not installed' without the account-cannot-read case: %q", name, why)
		}
	}
}

// Not-applicable reasons found through the real group registry also fit.
func TestRegisteredNotApplicableReasonsFitTheDiagLine(t *testing.T) {
	swapTolerantOpen(t, func([]string) (pathCounterSource, error) { return nil, pdhAbsentOpenErr() },
		func([]string) (pathCounterSource, error) { return nil, pdhAbsentOpenErr() })
	_, err1 := newASPNETGroup(GroupDeps{Cores: 4})
	_, err2 := newCLRGroup(GroupDeps{Cores: 4, Targets: func() []ResolvedTarget { return nil }})
	for _, err := range []error{err1, err2} {
		why := notApplicableReason(err)
		if why == "" || len(diagValue(why)) != len(why) {
			t.Errorf("reason %q is empty or truncated", why)
		}
	}
}
