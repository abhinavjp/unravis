package blackbox

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

// Native-call accounting for the resolve step (RESOLVE-COST.md). Every
// expensive call the resolver can make goes through one of four seams, so a
// counting fake tells exactly what a round costs:
//
//	snap  = the machine-wide process read (one NtQuerySystemInformation; the
//	        host collector reuses it, so the resolver pays it first)
//	inst  = the W3SVC_W3WP instance listing (PdhEnumObjectsW refresh + PdhEnumObjectItemsW;
//	        about 140 ms on a quiet dev PC, far more on a busy server)
//	svc   = the running-services listing (one SCM call, a few ms)
//	mods  = one module snapshot of ONE process (CreateToolhelp32Snapshot, SNAPMODULE)
//
// The budgets these tests enforce:
//
//	quiet round (nothing changed):            N = 1, the process read, which is
//	                                          shared with the host collector and
//	                                          cannot be skipped.
//	churn round (an unrelated process came    N = 2, the process read plus the
//	or went, which is most rounds on a        cheap SCM service listing. The IIS
//	server):                                  instance listing (PDH refresh) and
//	                                          module reads stay at zero.

type costCounts struct {
	snap, inst, svc, mods int
	modPIDs               []uint32
}

type costFixture struct {
	procs []ProcInfo
	insts []string
	svcs  []svcProc
	mods  map[uint32][]string
	now   time.Time
	c     costCounts
	r     *Resolver
	nextP uint32
}

const costFiller = 300 // a server-sized process table

func newCostFixture() *costFixture {
	f := &costFixture{
		now:   time.Unix(1_000_000, 0),
		mods:  map[uint32][]string{},
		nextP: 20000,
	}
	for i := 0; i < costFiller; i++ {
		f.procs = append(f.procs, ProcInfo{PID: uint32(1000 + i), ParentPID: 4, Start: int64(500 + i), Name: "svchost.exe"})
	}
	f.procs = append(f.procs,
		ProcInfo{PID: 4321, ParentPID: 4, Start: 10_000, Name: "w3wp.exe"},
		ProcInfo{PID: 900, ParentPID: 4, Start: 9_000, Name: "sqlservr.exe"})
	f.insts = []string{"4321_Pool"}
	f.svcs = []svcProc{{name: "MSSQLSERVER", pid: 900}}
	f.mods[4321] = []string{"clr.dll"}
	f.mods[900] = []string{"coreclr.dll"} // confirmed runtime: no retry reads
	f.r = NewResolver()
	f.r.nowFn = func() time.Time { return f.now }
	f.r.snapshotFn = func() ([]ProcInfo, error) {
		f.c.snap++
		out := make([]ProcInfo, len(f.procs))
		copy(out, f.procs)
		return out, nil
	}
	f.r.loadModulesFn = func(pid uint32) ([]string, error) {
		f.c.mods++
		f.c.modPIDs = append(f.c.modPIDs, pid)
		if m, ok := f.mods[pid]; ok {
			return m, nil
		}
		return nil, errors.New("access denied")
	}
	f.r.instancesFn = func() ([]string, error) {
		f.c.inst++
		return append([]string(nil), f.insts...), nil
	}
	f.r.servicesFn = func() ([]svcProc, error) {
		f.c.svc++
		return append([]svcProc(nil), f.svcs...), nil
	}
	return f
}

var costTargets = []Target{{Kind: "appPool", Name: "Pool"}, {Kind: "service", Name: "MSSQLSERVER"}}

// round advances the clock one interval, runs one resolve, and returns the
// native calls it made and the view.
func (f *costFixture) round() (costCounts, *tickView) {
	f.c = costCounts{}
	f.now = f.now.Add(15 * time.Second)
	v := f.r.resolveTick(costTargets, f.now)
	return f.c, v
}

func (f *costFixture) churnOne() {
	// an unrelated short-lived process: one exits, one starts
	// (filler slots only: the two targets stay where they are)
	f.procs[int(f.nextP)%costFiller] = ProcInfo{PID: f.nextP, ParentPID: 4, Start: int64(2_000_000 + f.nextP), Name: "conhost.exe"}
	f.nextP++
}

func (c costCounts) total() int { return c.snap + c.inst + c.svc + c.mods }

// TestResolveCostSteadyState: after the first round, a round with no change
// makes at most N = 1 native call (the process read).
func TestResolveCostSteadyState(t *testing.T) {
	f := newCostFixture()
	first, v := f.round()
	if len(v.targets) != 2 {
		t.Fatalf("setup: want both targets resolved, got %+v missing %v", v.targets, v.missing)
	}
	t.Logf("first round: %+v", first)
	for i := 0; i < 20; i++ {
		c, _ := f.round()
		if c.total() > 1 || c.snap != 1 {
			t.Fatalf("steady round %d made %+v native calls, want only the single process read (N=1)", i, c)
		}
	}
}

// TestResolveCostUnrelatedChurn is the case that matters on a real server: a
// short-lived unrelated process starts and exits every round. The IIS instance
// listing (PDH refresh) must not run for it; the process read stays the only
// call apart from the cheap service listing.
func TestResolveCostUnrelatedChurn(t *testing.T) {
	f := newCostFixture()
	f.round()
	var sum costCounts
	const rounds = 20
	for i := 0; i < rounds; i++ {
		f.churnOne()
		c, v := f.round()
		if len(v.targets) != 2 {
			t.Fatalf("round %d lost a target: %+v missing %v", i, v.targets, v.missing)
		}
		if c.total() > 2 {
			t.Fatalf("churn round %d made %+v native calls, want at most 2 (process read + service listing)", i, c)
		}
		sum.snap += c.snap
		sum.inst += c.inst
		sum.svc += c.svc
		sum.mods += c.mods
	}
	t.Logf("%d churn rounds: snap=%d inst=%d svc=%d mods=%d", rounds, sum.snap, sum.inst, sum.svc, sum.mods)
	if sum.inst != 0 {
		t.Fatalf("instance listing ran %d times for unrelated churn, want 0", sum.inst)
	}
	if sum.mods != 0 {
		t.Fatalf("module reads ran %d times for unrelated churn, want 0", sum.mods)
	}
	if sum.snap != rounds {
		t.Fatalf("process reads = %d, want %d (one per round)", sum.snap, rounds)
	}
}

// TestResolveCostNewWorkerReadsOnlyIt: one new w3wp (the old one recycled) costs
// exactly one instance listing and one module read, of the new worker only.
func TestResolveCostNewWorkerReadsOnlyIt(t *testing.T) {
	f := newCostFixture()
	f.round()
	f.procs = append(f.procs[:costFiller:costFiller], f.procs[costFiller+1:]...) // old 4321 gone
	f.procs = append(f.procs, ProcInfo{PID: 5000, ParentPID: 4, Start: 11_000, Name: "w3wp.exe"})
	f.insts = []string{"5000_Pool"}
	f.mods[5000] = []string{"clr.dll"}
	c, v := f.round()
	t.Logf("recycle round: %+v", c)
	if c.inst != 1 {
		t.Fatalf("instance listings = %d, want 1", c.inst)
	}
	if !reflect.DeepEqual(c.modPIDs, []uint32{5000}) {
		t.Fatalf("module reads = %v, want only the new worker [5000]", c.modPIDs)
	}
	var got *ResolvedTarget
	for i := range v.targets {
		if v.targets[i].Key == "pool:Pool" {
			got = &v.targets[i]
		}
	}
	if got == nil || got.PID != 5000 || got.Runtime != 1 {
		t.Fatalf("pool target = %+v, want the new worker 5000, runtime 1", got)
	}
	// And the next round is quiet again.
	if c, _ = f.round(); c.total() != 1 {
		t.Fatalf("after the recycle the round made %+v, want 1 call", c)
	}
}

// TestResolveCostOverlappedRecycle: an overlapped recycle (old worker still up)
// is ambiguous, never first-wins; when the old worker exits the binding moves to
// the new one. Each step costs one instance listing.
func TestResolveCostOverlappedRecycle(t *testing.T) {
	f := newCostFixture()
	f.round()
	f.procs = append(f.procs, ProcInfo{PID: 5000, ParentPID: 4, Start: 11_000, Name: "w3wp.exe"})
	f.insts = []string{"4321_Pool", "5000_Pool"}
	f.mods[5000] = []string{"clr.dll"}
	c, v := f.round()
	if c.inst != 1 || v.status["Pool"] != targetAmbiguous {
		t.Fatalf("overlap: inst=%d status=%q, want 1 listing and %q", c.inst, v.status["Pool"], targetAmbiguous)
	}
	// Old worker exits: a bound identity vanished, so the list is read again.
	f.procs = append(f.procs[:costFiller:costFiller], f.procs[costFiller+1:]...)
	f.insts = []string{"5000_Pool"}
	c, v = f.round()
	if c.inst != 1 {
		t.Fatalf("old worker exit: instance listings = %d, want 1", c.inst)
	}
	found := false
	for _, tg := range v.targets {
		if tg.Key == "pool:Pool" && tg.PID == 5000 {
			found = true
		}
	}
	if !found {
		t.Fatalf("pool did not move to the new worker: %+v missing %v", v.targets, v.missing)
	}
}

// TestResolveCostReusedPIDNeverInherits: the worker's PID is reused by a
// different process (new start). The old binding must never be emitted, and the
// instance list is read again because the bound identity vanished.
func TestResolveCostReusedPIDNeverInherits(t *testing.T) {
	f := newCostFixture()
	f.round()
	f.procs[costFiller] = ProcInfo{PID: 4321, ParentPID: 4, Start: 99_999, Name: "notepad.exe"}
	f.insts = nil // IIS no longer lists it
	c, v := f.round()
	for _, tg := range v.targets {
		if tg.Key == "pool:Pool" {
			t.Fatalf("a reused PID inherited the pool binding: %+v", tg)
		}
	}
	if v.status["Pool"] != targetNotFound {
		t.Fatalf("status = %q, want %q", v.status["Pool"], targetNotFound)
	}
	if c.inst != 1 {
		t.Fatalf("instance listings = %d, want 1 (bound identity vanished)", c.inst)
	}
}

// TestResolveCostUnmappedWorkerRetriesOnALadder: a w3wp shows up in the process
// table before its counter instance is registered. It is retried, on a bounded
// doubling schedule (15 s, 30 s, ... capped at 2 min) and not every round, and
// the ladder resets once it is mapped.
func TestResolveCostUnmappedWorkerRetriesOnALadder(t *testing.T) {
	f := newCostFixture()
	f.round()
	f.procs = append(f.procs, ProcInfo{PID: 6000, ParentPID: 4, Start: 12_000, Name: "w3wp.exe"})
	var got []int
	for i := 0; i < 4; i++ {
		c, _ := f.round()
		got = append(got, c.inst)
	}
	// round 1 sees the new w3wp (listing, still unmapped); +15 s retry; +30 s wait; +45 s retry
	if want := []int{1, 1, 0, 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("listings per round = %v, want %v", got, want)
	}
	f.insts = []string{"4321_Pool", "6000_Other"}
	f.mods[6000] = []string{"clr.dll"}
	f.now = f.now.Add(2 * time.Minute) // the next retry is certainly due
	if c, _ := f.round(); c.inst != 1 {
		t.Fatalf("retry after registration: listings = %d, want 1", c.inst)
	}
	for i := 0; i < 5; i++ {
		if c, _ := f.round(); c.inst != 0 {
			t.Fatalf("mapped worker still retried (round %d, listings %d)", i, c.inst)
		}
	}
}

// TestResolveCostNewWorkerGetsItsOwnShortLadder: a worker that never gets a
// counter instance sits at the 2 min step. A different worker that starts later
// and registers 15 s after it appears must still be retried at the short step,
// not at the old worker's cap.
func TestResolveCostNewWorkerGetsItsOwnShortLadder(t *testing.T) {
	f := newCostFixture()
	f.round()
	f.procs = append(f.procs, ProcInfo{PID: 6000, ParentPID: 4, Start: 12_000, Name: "w3wp.exe"})
	for i := 0; i < 20; i++ { // climb to the cap with a worker that never maps
		f.round()
	}
	f.procs = append(f.procs, ProcInfo{PID: 6100, ParentPID: 4, Start: 13_000, Name: "w3wp.exe"})
	if c, _ := f.round(); c.inst != 1 {
		t.Fatalf("new worker round: listings = %d, want 1", c.inst)
	}
	f.insts = []string{"4321_Pool", "6100_Other"}
	f.mods[6100] = []string{"clr.dll"}
	if c, _ := f.round(); c.inst != 1 {
		t.Fatalf("one round (15 s) after the new worker: listings = %d, want 1 (short step, not the cap)", c.inst)
	}
}

// TestResolveCostPendingRuntimeRetryIsTheOnlyRecurringRead documents what is
// NOT reduced: a selected target whose runtime is still pending (a native
// process, no CLR) is re-read once per retry window, never more, and never for
// processes that are not targets.
func TestResolveCostPendingRuntimeRetryIsTheOnlyRecurringRead(t *testing.T) {
	f := newCostFixture()
	f.mods[900] = []string{"kernel32.dll", "ntdll.dll"} // native: no CLR
	f.round()
	mods := 0
	const rounds = 20
	for i := 0; i < rounds; i++ {
		c, _ := f.round()
		mods += c.mods
		if len(c.modPIDs) > 0 && !reflect.DeepEqual(c.modPIDs, []uint32{900}) {
			t.Fatalf("round %d read modules of %v, want only the pending target 900", i, c.modPIDs)
		}
	}
	t.Logf("pending native target: %d module reads in %d rounds of 15 s (one per retry window)", mods, rounds)
	if mods > rounds {
		t.Fatalf("module reads = %d in %d rounds, want at most one per round", mods, rounds)
	}
}

// BenchmarkResolveTickSteady measures the Go-side work of one steady round over
// a server-sized process table (fakes cost nothing, so this is the resolver's
// own CPU: keys, maps, matching). The native calls are counted by the tests above.
func BenchmarkResolveTickSteady(b *testing.B) {
	f := newCostFixture()
	f.round()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f.now = f.now.Add(15 * time.Second)
		if v := f.r.resolveTick(costTargets, f.now); len(v.targets) != 2 {
			b.Fatal(fmt.Sprint("lost a target: ", v.missing))
		}
	}
}

// BenchmarkResolveTickChurn is the same with one unrelated process changing.
func BenchmarkResolveTickChurn(b *testing.B) {
	f := newCostFixture()
	f.round()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		f.churnOne()
		f.now = f.now.Add(15 * time.Second)
		if v := f.r.resolveTick(costTargets, f.now); len(v.targets) != 2 {
			b.Fatal(fmt.Sprint("lost a target: ", v.missing))
		}
	}
}

// TestResolveCostServiceOnlyTargetsNeverListIIS: with no app pool selected the
// IIS instance listing (and its PDH refresh) is never run, at all.
func TestResolveCostServiceOnlyTargetsNeverListIIS(t *testing.T) {
	f := newCostFixture()
	svcOnly := []Target{{Kind: "service", Name: "MSSQLSERVER"}}
	f.now = f.now.Add(15 * time.Second)
	v := f.r.resolveTick(svcOnly, f.now)
	if len(v.targets) != 1 || v.targets[0].PID != 900 {
		t.Fatalf("service target not resolved: %+v missing %v", v.targets, v.missing)
	}
	f.churnOne()
	f.now = f.now.Add(15 * time.Second)
	f.r.resolveTick(svcOnly, f.now)
	if f.c.inst != 0 {
		t.Fatalf("instance listing ran %d times with no app pool selected, want 0", f.c.inst)
	}
}
