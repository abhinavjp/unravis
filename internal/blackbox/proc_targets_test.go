package blackbox

import (
	"errors"
	"testing"
	"time"

	"api-audit-explorer/internal/sampler"
)

// fakeProcs is the system process read; reads counts how often it was taken.
type fakeProcs struct {
	rows  []sampler.ProcSample
	reads int
	err   error
}

func (f *fakeProcs) read(dst []sampler.ProcSample) ([]sampler.ProcSample, error) {
	f.reads++
	return append(dst, f.rows...), f.err
}

// fakeProc is one process started at the unix second start, with cpu seconds used
// so far, a working set of ws (private bytes ws+1) and io bytes read (written: twice that).
func fakeProc(pid uint32, start int64, cpu float64, ws, io uint64) sampler.ProcSample {
	return sampler.ProcSample{PID: pid, Have: sampler.HaveTimes | sampler.HaveMemory | sampler.HaveIO,
		Start: time.Unix(start, 0), CPUSeconds: cpu, WorkingSet: ws, PrivateBytes: ws + 1,
		ReadBytes: io, WriteBytes: 2 * io, PageFileBytes: ws + 2, VirtualBytes: ws + 3}
}

func newProcGroup(t *testing.T, name string, f *fakeProcs, targets ...ResolvedTarget) Group {
	t.Helper()
	factory := newProc10Group
	if name == "procIO" {
		factory = newProcIOGroup
	}
	g, err := factory(GroupDeps{Processes: f.read, Targets: func() []ResolvedTarget { return targets }})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func collectProcAt(t *testing.T, g Group, sec int64) any {
	t.Helper()
	v, err := g.Collect(time.Unix(sec, 0), 60)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// The first round has the gauges only; the next has the rates over the time between
// the rounds. Processor time is percent of one core and is never capped at 100.
// A process that is no target is never reported (BL-116).
func TestBL116ProcTargetsGaugesThenRates(t *testing.T) {
	f := &fakeProcs{rows: []sampler.ProcSample{fakeProc(10, 900, 5, 1000, 100), fakeProc(11, 900, 7, 9, 9)}}
	target := ResolvedTarget{Key: "svc:a", PID: 10, Start: 900}
	p10, pio := newProcGroup(t, "proc10", f, target), newProcGroup(t, "procIO", f, target)

	first := collectProcAt(t, p10, 1000).(*Proc10Group).Targets
	if len(first) != 1 || first[0].CPUPct != nil || *first[0].WorkingSet != 1000 || *first[0].PrivateBytes != 1001 {
		t.Fatalf("first proc10 = %+v", first)
	}
	io1 := collectProcAt(t, pio, 1000).(*ProcIOGroup).Targets
	if len(io1) != 1 || io1[0].IOReadBytesPerSec != nil || *io1[0].PageFileBytes != 1002 || *io1[0].VirtualBytes != 1003 || *io1[0].ElapsedSec != 100 {
		t.Fatalf("first procIO = %+v", io1)
	}

	f.rows[0] = fakeProc(10, 900, 5+90, 2000, 100+6000)
	if got := *collectProcAt(t, p10, 1060).(*Proc10Group).Targets[0].CPUPct; got != 150 {
		t.Fatalf("cpu = %v, want 150", got)
	}
	io2 := collectProcAt(t, pio, 1060).(*ProcIOGroup).Targets[0]
	if *io2.IOReadBytesPerSec != 100 || *io2.IOWriteBytesPerSec != 200 {
		t.Fatalf("rates = %v,%v; want 100,200", *io2.IOReadBytesPerSec, *io2.IOWriteBytesPerSec)
	}
}

// Rates are over the time between the reads, not between the rounds' own times.
func TestProcTargetsRatesUseTheReadTime(t *testing.T) {
	f := &fakeProcs{rows: []sampler.ProcSample{fakeProc(10, 900, 0, 1000, 0)}}
	g := newProcGroup(t, "proc10", f, ResolvedTarget{Key: "svc:a", PID: 10, Start: 900})
	at := time.Unix(1000, 0)
	g.(*proc10Group).reader.clock = func() time.Time { return at }
	collectProcAt(t, g, 1000)
	f.rows[0].CPUSeconds, at = 40, time.Unix(1080, 0) // the second group run started 20 s late
	if got := *collectProcAt(t, g, 1060).(*Proc10Group).Targets[0].CPUPct; got != 50 {
		t.Fatalf("cpu = %v, want 50 over the 80 s between the reads", got)
	}
}

// Identity is PID and creation time: another process under the same PID is not the
// target, and a new generation starts its rates again.
func TestProcTargetsReusedPID(t *testing.T) {
	f := &fakeProcs{rows: []sampler.ProcSample{fakeProc(10, 500, 5, 1000, 100)}}
	stale := newProcGroup(t, "proc10", f, ResolvedTarget{Key: "svc:a", PID: 10, Start: 900})
	if v := collectProcAt(t, stale, 1000); !isNilPayload(v) {
		t.Fatalf("another generation was reported: %+v", v)
	}
	if r := emptyReasonOf(stale); r != proc10ReasonNoProcess {
		t.Fatalf("reason = %q", r)
	}
	targets := []ResolvedTarget{{Key: "svc:a", PID: 10, Start: 500}}
	g, err := newProc10Group(GroupDeps{Processes: f.read, Targets: func() []ResolvedTarget { return targets }})
	if err != nil {
		t.Fatal(err)
	}
	collectProcAt(t, g, 1000)
	f.rows[0] = fakeProc(10, 1030, 90, 1000, 0)
	targets[0].Start = 1030
	if row := collectProcAt(t, g, 1060).(*Proc10Group).Targets[0]; row.CPUPct != nil {
		t.Fatalf("a rate crossed two processes: %v", *row.CPUPct)
	}
}

// A figure the read could not give is left out, never zero, and a round with no
// figure at all says why.
func TestProcTargetsMissingFigures(t *testing.T) {
	p := fakeProc(10, 900, 5, 1000, 100)
	p.Have = sampler.HaveTimes
	f := &fakeProcs{rows: []sampler.ProcSample{p}}
	target := ResolvedTarget{Key: "svc:a", PID: 10, Start: 900}
	g := newProcGroup(t, "proc10", f, target)
	if v := collectProcAt(t, g, 1000); !isNilPayload(v) || emptyReasonOf(g) != proc10ReasonNoFigures {
		t.Fatalf("(%v, %q)", v, emptyReasonOf(g))
	}
	io := collectProcAt(t, newProcGroup(t, "procIO", f, target), 1000).(*ProcIOGroup).Targets[0]
	if io.PageFileBytes != nil || io.VirtualBytes != nil || io.IOReadBytesPerSec != nil || io.ElapsedSec == nil {
		t.Fatalf("procIO = %+v", io)
	}
}

// With nothing selected, or no target with a readable start time, the machine is
// not read at all.
func TestProcTargetsReadNothingWithoutATarget(t *testing.T) {
	f := &fakeProcs{}
	for _, name := range []string{"proc10", "procIO"} {
		for _, targets := range [][]ResolvedTarget{nil, {{Key: "pool:x", PID: 4}}} {
			if v := collectProcAt(t, newProcGroup(t, name, f, targets...), 1000); !isNilPayload(v) {
				t.Fatalf("%s: %v", name, v)
			}
		}
	}
	if f.reads != 0 {
		t.Fatalf("reads = %d, want 0", f.reads)
	}
	g := newProcGroup(t, "proc10", f, ResolvedTarget{Key: "pool:x", PID: 4})
	collectProcAt(t, g, 1000)
	if r := emptyReasonOf(g); r != proc10ReasonNoStart {
		t.Fatalf("reason = %q", r)
	}
}

func TestProcTargetsReadErrorAndNoTargets(t *testing.T) {
	f := &fakeProcs{err: errors.New("refused")}
	g := newProcGroup(t, "procIO", f, ResolvedTarget{Key: "svc:a", PID: 10, Start: 900})
	if _, err := g.Collect(time.Unix(1000, 0), 60); err == nil {
		t.Fatal("a failed process read must fail the group")
	}
	for _, factory := range []func(GroupDeps) (Group, error){newProc10Group, newProcIOGroup} {
		if _, err := factory(GroupDeps{}); !errors.Is(err, errNoTargets) {
			t.Fatalf("err = %v, want errNoTargets", err)
		}
	}
}

// Process instance names may hold ")": the CLR and IIS groups split on ")\".
func TestParseProcessPathWithParen(t *testing.T) {
	inst, counter, ok := parseProcIOPath(`\Process(Svc (x86))\Page File Bytes`)
	if !ok || inst != "Svc (x86)" || counter != "Page File Bytes" {
		t.Fatalf("(%q, %q, %v)", inst, counter, ok)
	}
}

// The round log explains an empty read: "proc10:50:empty(no-matching-process)",
// through the same wrappers BuildGroups puts around a real group.
func TestEmptyRoundNamesItsReasonInTheLog(t *testing.T) {
	inner := newProcGroup(t, "proc10", &fakeProcs{rows: []sampler.ProcSample{fakeProc(4321, 1000, 1, 1<<20, 0)}}, ResolvedTarget{Key: "pool:gone", PID: 9999, Start: 1000, Runtime: 1})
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
	inner := newProcGroup(t, "proc10", &fakeProcs{rows: []sampler.ProcSample{fakeProc(4321, 1000, 1, 1<<20, 0)}}, ResolvedTarget{Key: "pool:gone", PID: 9999, Start: 1000, Runtime: 1})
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

// Footprint (docs/BACKLOG.md, recorder own processor): a round costs one process
// read per group and its allocations follow the targets, not the machine, however
// often processes start and exit. The PDH Process wildcards this replaced cost
// about 170 ms of processor time per group per round on a 600 process host.
func TestProcTargetsFootprint(t *testing.T) {
	perRound := func(processes int) float64 {
		f := &fakeProcs{}
		for i := range processes {
			f.rows = append(f.rows, fakeProc(uint32(100+i), 900, 1, 1000, 0))
		}
		targets := []ResolvedTarget{{Key: "svc:a", PID: 100, Start: 900}}
		var allocs float64
		for _, factory := range []func(GroupDeps) (Group, error){newProc10Group, newProcIOGroup} {
			g, err := factory(GroupDeps{Processes: f.read, Targets: func() []ResolvedTarget { return targets },
				ProcessSetChanged: func() bool { return true }})
			if err != nil {
				t.Fatal(err)
			}
			collectProcAt(t, g, 1000)
			before, round := f.reads, int64(1000)
			n := testing.AllocsPerRun(20, func() { round += 60; collectProcAt(t, g, round) })
			if got := f.reads - before; got != 21 { // AllocsPerRun warms up once
				t.Fatalf("process reads = %d for 21 rounds, want one each", got)
			}
			allocs += n
		}
		return allocs
	}
	small, big := perRound(10), perRound(2000)
	t.Logf("allocations per round: %v at 10 processes, %v at 2000", small, big)
	if big > small+4 || big > 40 {
		t.Fatalf("allocations per round grow with the process count: %v at 10, %v at 2000", small, big)
	}
}
