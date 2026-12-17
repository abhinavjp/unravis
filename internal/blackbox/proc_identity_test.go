package blackbox

import (
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/sampler"
)

// This file holds the wave-5 identity adversarial tests (W5-01..W5-04). They use
// the existing fake-source seams (no Windows, no live process/service ops) and
// assert on internal engine state / call counts, not only emitted rows.

// identityTestBase is the tick clock (unix seconds) the identity fixtures are
// written against: the first tick of every test collects at time.Unix(1000, 0).
const identityTestBase int64 = 1000

// elapsedFor returns the Elapsed Time reading (seconds) of a process that started
// at startUnix, as seen by the first tick. The group derives the start as tick
// time minus Elapsed Time, so this yields exactly startUnix on that tick.
func elapsedFor(startUnix int64) float64 {
	return float64(identityTestBase - startUnix)
}

// ageElapsed advances every Elapsed Time reading by secs, as the wall clock
// would between two ticks. Call it before each tick after the first so the
// derived start stays put.
func ageElapsed(rs []CounterReading, secs float64) {
	for i := range rs {
		if strings.HasSuffix(rs[i].Path, `\Elapsed Time`) {
			rs[i].Value += secs
		}
	}
}

// --- proc10 and procIO (W5-01, W5-03, W5-04): creation identity on the process read ---

// A creation more than the 3 s slack away from the target's is another process.
func TestProcTargetsRejectCreationBeyondSlack(t *testing.T) {
	for _, delta := range []int64{-60, -9, -4, 4, 9, 60} {
		f := &fakeProcs{rows: []sampler.ProcSample{fakeProc(100, 900+delta, 1, 1000, 0)}}
		for _, name := range []string{"proc10", "procIO"} {
			g := newProcGroup(t, name, f, ResolvedTarget{Key: "pool:a", PID: 100, Start: 900})
			if v := collectProcAt(t, g, 1000); !isNilPayload(v) {
				t.Fatalf("%s delta %d: %+v, want nothing", name, delta, v)
			}
		}
	}
}

// The view is taken once, before the read: a PID reused while the read ran is not
// reported under the captured target, and a later read of the same generation is.
func TestProcTargetsUseTheCapturedView(t *testing.T) {
	for _, tc := range []struct {
		creation int64
		wantRow  bool
	}{{950, false}, {900, true}} {
		f := &fakeProcs{rows: []sampler.ProcSample{fakeProc(100, tc.creation, 1, 1000, 0)}}
		calls := 0
		g, err := newProcIOGroup(GroupDeps{Processes: f.read, Targets: func() []ResolvedTarget {
			calls++
			return []ResolvedTarget{{Key: "pool:a", PID: 100, Start: 900 + int64(calls-1)*50}}
		}})
		if err != nil {
			t.Fatal(err)
		}
		if v := collectProcAt(t, g, 6000); isNilPayload(v) == tc.wantRow || calls != 1 {
			t.Fatalf("creation %d: %+v after %d target reads, want a row: %v", tc.creation, v, calls, tc.wantRow)
		}
	}
}

// Only the selected processes are remembered between rounds.
func TestProcTargetsRememberOnlyTargets(t *testing.T) {
	f := &fakeProcs{rows: []sampler.ProcSample{fakeProc(100, 900, 1, 1000, 0), fakeProc(300, 900, 9, 9000, 0)}}
	g := newProcGroup(t, "proc10", f, ResolvedTarget{Key: "pool:a", PID: 100, Start: 900})
	collectProcAt(t, g, 1000)
	if n := len(g.(*proc10Group).reader.prev); n != 1 {
		t.Fatalf("remembered %d processes, want 1", n)
	}
}

// --- CLR (W5-01): creation join via Process object, captured view, ambiguity ---

func TestCLRMidCollectPIDReplacement(t *testing.T) {
	src := &clrFakeSource{}
	src.paths = append(src.paths, clrInstancePaths("w3wp")...)
	src.readings = append(src.readings,
		clrReading(".NET CLR Memory", "w3wp", "Process ID", 100),
		clrReading(".NET CLR Memory", "w3wp", "Gen 0 heap size", 111),
	)
	clrProcessIdent(src, "w3wp", 100, 950) // replacement creation 950
	calls := 0
	targets := func() []ResolvedTarget {
		calls++
		if calls == 1 {
			return []ResolvedTarget{{Key: "pool:a", PID: 100, Start: 900, Runtime: 1}}
		}
		return []ResolvedTarget{{Key: "pool:a", PID: 100, Start: 950, Runtime: 1}}
	}
	g := newCLRTestGroup(t, src, targets, nil)
	if grp := clrCollect(t, g, time.Unix(1000, 0)); grp != nil {
		t.Fatalf("group = %+v, want nil (replacement creation must not match captured Start)", grp)
	}
	if calls != 1 {
		t.Fatalf("targets called %d times, want 1", calls)
	}
}

func TestCLRDuplicatePIDFailsClosed(t *testing.T) {
	src := &clrFakeSource{}
	src.paths = append(src.paths, clrInstancePaths("w3wp")...)
	src.paths = append(src.paths, clrInstancePaths("w3wp#1")...)
	src.readings = append(src.readings,
		clrReading(".NET CLR Memory", "w3wp", "Process ID", 100),
		clrReading(".NET CLR Memory", "w3wp#1", "Process ID", 100), // same PID
		clrReading(".NET CLR Memory", "w3wp", "Gen 0 heap size", 111),
		clrReading(".NET CLR Memory", "w3wp#1", "Gen 0 heap size", 222),
	)
	clrProcessIdent(src, "w3wp", 100, 900)
	g := newCLRTestGroup(t, src, func() []ResolvedTarget {
		return []ResolvedTarget{{Key: "pool:a", PID: 100, Start: 900, Runtime: 1}}
	}, nil)
	if grp := clrCollect(t, g, time.Unix(1000, 0)); grp != nil {
		t.Fatalf("group = %+v, want nil (ambiguous duplicate CLR PID)", grp)
	}
}

func TestCLRCreationMismatch(t *testing.T) {
	src := &clrFakeSource{}
	src.paths = append(src.paths, clrInstancePaths("w3wp")...)
	src.readings = append(src.readings,
		clrReading(".NET CLR Memory", "w3wp", "Process ID", 100),
		clrReading(".NET CLR Memory", "w3wp", "Gen 0 heap size", 111),
	)
	clrProcessIdent(src, "w3wp", 100, 906) // creation 906 != Start 900
	g := newCLRTestGroup(t, src, func() []ResolvedTarget {
		return []ResolvedTarget{{Key: "pool:a", PID: 100, Start: 900, Runtime: 1}}
	}, nil)
	if grp := clrCollect(t, g, time.Unix(1000, 0)); grp != nil {
		t.Fatalf("group = %+v, want nil (creation does not confirm Start)", grp)
	}
}

func TestCLRUnselectedNotProcessed(t *testing.T) {
	src := &clrFakeSource{}
	src.paths = append(src.paths, clrInstancePaths("sel")...)
	src.paths = append(src.paths, clrInstancePaths("unsel")...)
	src.readings = append(src.readings,
		clrReading(".NET CLR Memory", "sel", "Process ID", 100),
		clrReading(".NET CLR Memory", "unsel", "Process ID", 300),
		clrReading(".NET CLR Memory", "sel", "Allocated Bytes/sec", 50),
		clrReading(".NET CLR Memory", "unsel", "Allocated Bytes/sec", 999),
	)
	clrProcessIdent(src, "sel", 100, 900)
	clrProcessIdent(src, "unsel", 300, 900)
	g := newCLRTestGroup(t, src, func() []ResolvedTarget {
		return []ResolvedTarget{{Key: "pool:a", PID: 100, Start: 900, Runtime: 1}}
	}, nil)
	for i := 0; i < 3; i++ {
		clrCollect(t, g, time.Unix(1000+int64(i)*15, 0))
	}
	if _, ok := g.engine.history[clrPath(".NET CLR Memory", "unsel", "Allocated Bytes/sec")]; ok {
		t.Fatal("unselected CLR instance rate was processed/retained (W5-03)")
	}
	if _, ok := g.engine.history[clrPath(".NET CLR Memory", "sel", "Allocated Bytes/sec")]; !ok {
		t.Fatal("selected CLR instance rate missing from history")
	}
}

// --- IIS (W5-02): verified worker identity ---

// A worker PID that is not a live process in the inventory is rejected even
// though its pool name matches.
func TestIISWrongWorkerPIDRejected(t *testing.T) {
	src := &iisFakeSource{paths: iisPoolPaths("999_pool-a")}
	src.readings = iisPoolReadings("999_pool-a", 1, 2, 3)
	// Inventory has PID 100 alive, NOT 999.
	iisWorkerIdent(src, "w3wp", 100, 10)
	g := newIISTestGroup(t, src, []ResolvedTarget{{Key: "pool:pool-a", PID: 100, Start: 10, Pool: "pool-a"}}, nil)
	if grp := collectIIS(t, g, time.Unix(1000, 0)); grp != nil {
		t.Fatalf("group = %+v, want nil (worker PID 999 not in inventory)", grp)
	}
}

// A recycled worker PID (alive but a different creation) is rejected for an
// in-process target: the creation must confirm the target's Start.
func TestIISStaleWorkerGenerationRejected(t *testing.T) {
	src := &iisFakeSource{paths: iisPoolPaths("100_pool-a")}
	src.readings = iisPoolReadings("100_pool-a", 1, 2, 3)
	iisWorkerIdent(src, "w3wp", 100, 950) // worker creation 950, target Start 10
	g := newIISTestGroup(t, src, []ResolvedTarget{{Key: "pool:pool-a", PID: 100, Start: 10, Pool: "pool-a"}}, nil)
	if grp := collectIIS(t, g, time.Unix(1000, 0)); grp != nil {
		t.Fatalf("group = %+v, want nil (stale worker generation)", grp)
	}
}

// Legitimate overlapping workers (web garden): every live worker of the selected
// pool is emitted, each verified against the inventory.
func TestIISOverlappingWorkers(t *testing.T) {
	src := &iisFakeSource{}
	src.paths = append(src.paths, iisPoolPaths("100_pool-a")...)
	src.paths = append(src.paths, iisPoolPaths("200_pool-a")...)
	src.readings = append(src.readings, iisPoolReadings("100_pool-a", 1, 2, 3)...)
	src.readings = append(src.readings, iisPoolReadings("200_pool-a", 7, 8, 9)...)
	iisWorkerIdent(src, "w3wp", 100, 10)
	iisWorkerIdent(src, "w3wp#1", 200, 20)
	// Target is worker 100 (in-process); worker 200 overlaps.
	g := newIISTestGroup(t, src, []ResolvedTarget{{Key: "pool:pool-a", PID: 100, Start: 10, Pool: "pool-a"}}, nil)
	grp := collectIIS(t, g, time.Unix(1000, 0))
	if grp == nil || len(grp.Workers) != 2 {
		t.Fatalf("group = %+v, want 2 overlapping workers", grp)
	}
	if grp.Workers[0].PID != 100 || grp.Workers[1].PID != 200 {
		t.Fatalf("worker PIDs = %d/%d, want 100/200", grp.Workers[0].PID, grp.Workers[1].PID)
	}
	if grp.Workers[1].ActiveRequests == nil || *grp.Workers[1].ActiveRequests != 7 {
		t.Fatalf("worker 200 ActiveRequests = %v, want 7", grp.Workers[1].ActiveRequests)
	}
}

// Out-of-process .NET 10: the target PID is the runtime-2 child, the W3WP
// instance is the w3wp parent. The parent is verified alive in the inventory and
// emitted with its own worker PID, never the child PID.
func TestIISOutOfProcessParentChild(t *testing.T) {
	src := &iisFakeSource{paths: iisPoolPaths("1000_api")}
	src.readings = iisPoolReadings("1000_api", 3, 4, 5)
	iisWorkerIdent(src, "w3wp", 1000, 5)    // parent worker alive, created at 5
	iisWorkerIdent(src, "dotnet", 2000, 10) // child alive, created at 10
	g := newIISTestGroup(t, src, []ResolvedTarget{{Key: "pool:api", PID: 2000, Start: 10, Runtime: 2, Pool: "api"}}, nil)
	grp := collectIIS(t, g, time.Unix(1000, 0))
	if grp == nil || len(grp.Workers) != 1 {
		t.Fatalf("group = %+v, want 1 worker (out-of-process parent)", grp)
	}
	w := grp.Workers[0]
	if w.Pool != "api" || w.PID != 1000 {
		t.Fatalf("worker = %q pid %d, want api pid 1000 (the parent, not child 2000)", w.Pool, w.PID)
	}
	if w.ActiveRequests == nil || *w.ActiveRequests != 3 {
		t.Fatalf("ActiveRequests = %v, want 3", w.ActiveRequests)
	}
}

// A disappeared parent with a surviving child: the parent PID is no longer in
// the inventory, so its stale W3WP instance is rejected (no zero row).
func TestIISDisappearedParentRejected(t *testing.T) {
	src := &iisFakeSource{paths: iisPoolPaths("1000_api")}
	src.readings = iisPoolReadings("1000_api", 3, 4, 5)
	// Only the child survives in the inventory; the parent 1000 is gone.
	iisWorkerIdent(src, "dotnet", 2000, 10)
	g := newIISTestGroup(t, src, []ResolvedTarget{{Key: "pool:api", PID: 2000, Start: 10, Runtime: 2, Pool: "api"}}, nil)
	if grp := collectIIS(t, g, time.Unix(1000, 0)); grp != nil {
		t.Fatalf("group = %+v, want nil (parent worker no longer in inventory)", grp)
	}
}

// W5-03 source spy: an unselected pool's worker detail must never reach the
// engine, even though the source is read.
func TestIISUnselectedNotProcessed(t *testing.T) {
	src := &iisFakeSource{}
	src.paths = append(src.paths, iisPoolPaths("100_sel")...)
	src.paths = append(src.paths, iisPoolPaths("200_unsel")...)
	src.readings = append(src.readings, iisPoolReadings("100_sel", 1, 2, 3)...)
	src.readings = append(src.readings, iisPoolReadings("200_unsel", 9, 9, 9)...)
	iisWorkerIdent(src, "w3wp", 100, 10)
	iisWorkerIdent(src, "w3wp#1", 200, 10)
	g := newIISTestGroup(t, src, []ResolvedTarget{{Key: "pool:sel", PID: 100, Start: 10, Pool: "sel"}}, nil)
	// Source spy: the fake source serves BOTH pools' detail (it is in readings),
	// and the engine built a spec for the unselected pool (it was a candidate).
	if _, ok := g.engine.byPath[iisW3WPPath("200_unsel", "Active Requests")]; !ok {
		t.Fatal("unselected pool spec was not built (cannot prove it was filtered)")
	}
	grp := collectIIS(t, g, time.Unix(1000, 0))
	if grp == nil || len(grp.Workers) != 1 || grp.Workers[0].Pool != "sel" {
		t.Fatalf("group = %+v, want only the selected pool", grp)
	}
	// IIS counters are gauges (no rate history), so processing exclusion is
	// evidenced by the candidate spec being dropped from the output: the
	// unselected pool was read and built but never processed into a worker.
	for _, w := range grp.Workers {
		if w.Pool == "unsel" {
			t.Fatal("unselected pool detail was processed into a worker (W5-03)")
		}
	}
}
