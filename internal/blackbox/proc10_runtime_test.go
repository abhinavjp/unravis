package blackbox

import (
	"strings"
	"testing"
	"time"
)

// UK-01 round log showed `proc10:~50ms:empty` every round. Cause: proc10 kept
// only targets with Runtime == 2 (coreclr/hostfxr), so a host whose selected
// pools are .NET Framework (Runtime 1, clr.dll) paid the whole machine-wide
// \Process(*) read and then discarded every target. These tests pin the
// decision: every runtime that the resolver can name gets its figures, and an
// empty round carries a plain reason. NOT live-verified; see the typeperf
// commands in the packet report.

// Every runtime, including Framework (1), .NET Core and later (2) and unknown
// (0), yields a row, exactly as procIO does.
func TestProc10CoversEveryRuntime(t *testing.T) {
	src := &proc10FakeSource{}
	proc10Instance(src, "w3wp", 4321, 1000, 10, 1000, 2000)   // runtime 1
	proc10Instance(src, "dotnet", 7777, 1000, 20, 3000, 4000) // runtime 2
	proc10Instance(src, "svc", 900, 1000, 30, 5000, 6000)     // runtime 0 (pending)
	targets := []ResolvedTarget{
		{Key: "pool:fw", PID: 4321, Start: 1000, Runtime: 1},
		{Key: "pool:net10", PID: 7777, Start: 1000, Runtime: 2},
		{Key: "svc:unk", PID: 900, Start: 1000, Runtime: 0},
	}
	g := newProc10TestGroup(t, src, targets, nil)
	grp := proc10Collect(t, g, src, 3)
	if grp == nil || len(grp.Targets) != 3 {
		t.Fatalf("targets = %+v, want a row for each of the three runtimes", grp)
	}
	want := map[string]float64{"pool:fw": 10, "pool:net10": 20, "svc:unk": 30}
	for _, row := range grp.Targets {
		if row.CPUPct == nil || *row.CPUPct != want[row.Target] {
			t.Errorf("%s CPUPct = %v, want %v", row.Target, row.CPUPct, want[row.Target])
		}
		if row.WorkingSet == nil || row.PrivateBytes == nil {
			t.Errorf("%s working set / private bytes missing: %+v", row.Target, row)
		}
	}
	if r := g.EmptyReason(); r != "" {
		t.Errorf("EmptyReason = %q after a round with rows, want empty", r)
	}
}

// The UK-01 shape: only .NET Framework IIS pools, several workers of the same
// image so PDH names them w3wp, w3wp#1, w3wp#2. Instance names are matched to
// targets by PID (ID Process), never by suffix.
func TestProc10FrameworkPoolsWithRepeatedImageNames(t *testing.T) {
	src := &proc10FakeSource{}
	proc10Instance(src, "w3wp", 3100, 1000, 5, 1000, 2000)
	proc10Instance(src, "w3wp#1", 3200, 1000, 15, 3000, 4000)
	proc10Instance(src, "w3wp#2", 3300, 1000, 25, 5000, 6000)
	targets := []ResolvedTarget{
		{Key: "pool:api", PID: 3200, Start: 1000, Runtime: 1, Pool: "api"},
		{Key: "pool:web", PID: 3300, Start: 1000, Runtime: 1, Pool: "web"},
	}
	grp := proc10Collect(t, newProc10TestGroup(t, src, targets, nil), src, 3)
	if grp == nil || len(grp.Targets) != 2 {
		t.Fatalf("targets = %+v, want both Framework pools", grp)
	}
	api, web := grp.Targets[0], grp.Targets[1]
	if api.Target != "pool:api" || web.Target != "pool:web" {
		t.Fatalf("targets = %q,%q; want pool:api,pool:web", api.Target, web.Target)
	}
	if *api.CPUPct != 15 || *web.CPUPct != 25 {
		t.Errorf("cpu = %v,%v; want 15,25 (w3wp#1 -> PID 3200, w3wp#2 -> PID 3300; unselected w3wp never shown)", *api.CPUPct, *web.CPUPct)
	}
}

// A start time is still required for any runtime: no creation means no identity.
func TestProc10NoStartTimeIsNeverGuessed(t *testing.T) {
	src := &proc10FakeSource{}
	proc10Instance(src, "w3wp", 4321, 1000, 10, 1000, 2000)
	g := newProc10TestGroup(t, src, []ResolvedTarget{{Key: "pool:fw", PID: 4321, Runtime: 1}}, nil)
	for i := 0; i < 3; i++ {
		v, err := g.Collect(time.Unix(1000, 0).Add(time.Duration(i)*15*time.Second), 15)
		if err != nil || !isNilPayload(v) {
			t.Fatalf("tick %d: (%v, %v), want (nil, nil): identity unconfirmed", i, v, err)
		}
	}
}

// Footprint: when no selected target has a start time the group does not read
// the machine-wide query at all, and never re-expands instances (the process
// set is reported changed on every call here to prove that).
func TestProc10NoStartTimeCostsNothing(t *testing.T) {
	src := &proc10FakeSource{}
	proc10Instance(src, "w3wp", 4321, 1000, 10, 1000, 2000)
	g := newProc10TestGroup(t, src, []ResolvedTarget{{Key: "pool:fw", PID: 4321, Runtime: 1}}, func() bool { return true })
	if v, err := g.Collect(time.Unix(1000, 0), 15); err != nil || !isNilPayload(v) {
		t.Fatalf("(%v, %v), want (nil, nil)", v, err)
	}
	if src.collects != 0 || src.refreshes != 0 {
		t.Fatalf("collects=%d refreshes=%d, want 0,0 with no confirmable target", src.collects, src.refreshes)
	}
	if r := g.EmptyReason(); r != proc10ReasonNoStart {
		t.Fatalf("EmptyReason = %q, want %q", r, proc10ReasonNoStart)
	}
}

// A selected target whose PID the counters do not list says so.
func TestProc10EmptyReasonNoMatchingProcess(t *testing.T) {
	src := &proc10FakeSource{}
	proc10Instance(src, "w3wp", 4321, 1000, 10, 1000, 2000)
	g := newProc10TestGroup(t, src, []ResolvedTarget{{Key: "pool:gone", PID: 9999, Start: 1000, Runtime: 1}}, nil)
	if v, err := g.Collect(time.Unix(1000, 0), 15); err != nil || !isNilPayload(v) {
		t.Fatalf("(%v, %v), want (nil, nil)", v, err)
	}
	if r := g.EmptyReason(); r != proc10ReasonNoProcess {
		t.Fatalf("EmptyReason = %q, want %q", r, proc10ReasonNoProcess)
	}
}

// A process whose counters are all invalid says so, and the reason clears once
// rows come back.
func TestProc10EmptyReasonNoFiguresThenClears(t *testing.T) {
	src := &proc10FakeSource{}
	proc10Instance(src, "w3wp", 4321, 1000, 10, 1000, 2000)
	for i := range src.readings {
		if strings.HasSuffix(src.readings[i].Path, `\Working Set`) || strings.HasSuffix(src.readings[i].Path, `\Private Bytes`) || strings.HasSuffix(src.readings[i].Path, `\% Processor Time`) {
			src.readings[i].OK = false
		}
	}
	g := newProc10TestGroup(t, src, []ResolvedTarget{{Key: "pool:fw", PID: 4321, Start: 1000, Runtime: 1}}, nil)
	if v, err := g.Collect(time.Unix(1000, 0), 15); err != nil || !isNilPayload(v) {
		t.Fatalf("(%v, %v), want (nil, nil)", v, err)
	}
	if r := g.EmptyReason(); r != proc10ReasonNoFigures {
		t.Fatalf("EmptyReason = %q, want %q", r, proc10ReasonNoFigures)
	}
	for i := range src.readings {
		src.readings[i].OK = true
	}
	grp := proc10Collect(t, g, src, 3)
	if grp == nil || len(grp.Targets) != 1 {
		t.Fatalf("targets = %+v, want a row once counters are valid", grp)
	}
	if r := g.EmptyReason(); r != "" {
		t.Fatalf("EmptyReason = %q after rows, want cleared", r)
	}
}

// The round log explains an empty read: "proc10:50:empty(no-matching-process)",
// through the same wrappers BuildGroups puts around a real group.
func TestEmptyRoundNamesItsReasonInTheLog(t *testing.T) {
	src := &proc10FakeSource{}
	proc10Instance(src, "w3wp", 4321, 1000, 10, 1000, 2000)
	inner := newProc10TestGroup(t, src, []ResolvedTarget{{Key: "pool:gone", PID: 9999, Start: 1000, Runtime: 1}}, nil)
	b := NewBudget(15)
	wrapped := &trackedGroup{name: "proc10", tracker: &changeTracker{current: func() uint64 { return 0 }, acked: map[string]uint64{}}, inner: inner}
	c := NewGroupCollector(&stubCollector{}, []Group{wrapped}, b).(*groupCollector)
	s, err := c.Collect(time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if !missingHas(s, "proc10") {
		t.Fatalf("Missing = %v, want proc10 listed as before", s.Missing)
	}
	gt := c.GroupTimings()
	if len(gt) != 1 || gt[0].Outcome != "empty" || gt[0].Reason != proc10ReasonNoProcess {
		t.Fatalf("GroupTimings = %+v, want one empty with reason %q", gt, proc10ReasonNoProcess)
	}
	line := roundDiag{Groups: []groupTime{{Name: "proc10", Dur: 50 * time.Millisecond, Outcome: "empty", Reason: proc10ReasonNoProcess}, {Name: "iis", Outcome: "empty"}}}.groupsText()
	if line != "proc10:50:empty(no-matching-process),iis:0:empty" {
		t.Fatalf("groupsText = %q", line)
	}
}

// An empty round with no reason keeps the old text, so existing log readers see
// no change for the other groups.
func TestEmptyRoundWithoutReasonKeepsOldText(t *testing.T) {
	line := roundDiag{Groups: []groupTime{{Name: "events", Dur: 227 * time.Millisecond, Outcome: "empty"}}}.groupsText()
	if line != "events:227:empty" {
		t.Fatalf("groupsText = %q, want events:227:empty", line)
	}
}

// The reason must survive every wrapper BuildGroups can stack (lazy, every,
// tracked): deleting a forwarding method would silently drop it from the log.
func TestEmptyReasonForwardsThroughEveryWrapper(t *testing.T) {
	src := &proc10FakeSource{}
	proc10Instance(src, "w3wp", 4321, 1000, 10, 1000, 2000)
	inner := newProc10TestGroup(t, src, []ResolvedTarget{{Key: "pool:gone", PID: 9999, Start: 1000, Runtime: 1}}, nil)
	if _, err := inner.Collect(time.Unix(1000, 0), 15); err != nil {
		t.Fatal(err)
	}
	tracker := &changeTracker{current: func() uint64 { return 0 }, acked: map[string]uint64{}}
	wrappers := map[string]Group{
		"lazy":    &lazyGroup{name: "proc10", real: inner},
		"every":   &everyGroup{inner: inner},
		"tracked": &trackedGroup{name: "proc10", tracker: tracker, inner: inner},
		"stacked": &lazyGroup{name: "proc10", real: &everyGroup{inner: &trackedGroup{name: "proc10", tracker: tracker, inner: inner}}},
	}
	for name, g := range wrappers {
		if got := emptyReasonOf(g); got != proc10ReasonNoProcess {
			t.Errorf("%s: emptyReasonOf = %q, want %q", name, got, proc10ReasonNoProcess)
		}
	}
	if got := emptyReasonOf(&lazyGroup{name: "proc10"}); got != "" {
		t.Errorf("lazy group not built yet: reason = %q, want empty", got)
	}
}
