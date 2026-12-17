//go:build windows

package blackbox

import (
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// PK-COUNTERS (BL-1150, BL-1151, BL-1152) against the REAL Windows counters. The fake-source tests in counters_pk_test.go
// prove parsing; these prove the paths open, the values agree with Perfmon's and the added per-tick CPU stays in budget.
// Opt-in (UNRAVIS_REALTICK=1): they read the live system.

// pkRealBudget is the most CPU one tick of the added counters may cost on a real host, per group.
var pkRealBudget = map[string]time.Duration{"diskCpu": 6 * time.Millisecond, "memPressure": time.Millisecond}

func pkRealtick(t *testing.T) {
	t.Helper()
	if os.Getenv("UNRAVIS_REALTICK") == "" {
		t.Skip("set UNRAVIS_REALTICK=1 to read the real counters")
	}
}

// pkPerTick is the process CPU one Collect of src costs, over 5 s of calls so the 15.6 ms CPU clock does not dominate.
func pkPerTick(t *testing.T, src CounterSource) time.Duration {
	t.Helper()
	if _, err := src.Collect(); err != nil {
		t.Fatal(err)
	}
	n, start, c0 := 0, time.Now(), cpuSeconds()
	for time.Since(start) < 5*time.Second {
		if _, err := src.Collect(); err != nil {
			t.Fatal(err)
		}
		n++
	}
	return time.Duration((cpuSeconds() - c0) / float64(n) * float64(time.Second))
}

func TestRealPKAddedCost(t *testing.T) {
	pkRealtick(t)
	base := memPressurePaths[:11]
	for _, tc := range []struct {
		name          string
		before, after func() (*PDHSource, error)
	}{
		{"diskCpu",
			func() (*PDHSource, error) { return NewPDHSourceTolerantOptional(diskCPUPaths(), nil) },
			func() (*PDHSource, error) {
				return NewPDHSourceTolerantOptional(diskCPUPaths(), diskCPUCorePaths())
			}},
		{"memPressure",
			func() (*PDHSource, error) { return NewPDHSourceTolerant(base) },
			func() (*PDHSource, error) { return NewPDHSourceTolerant(memPressurePaths) }},
	} {
		var cost [2]time.Duration
		var handles [2]int
		for i, open := range []func() (*PDHSource, error){tc.before, tc.after} {
			src, err := open()
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			handles[i], cost[i] = len(src.Paths()), pkPerTick(t, src)
			_ = src.Close()
		}
		t.Logf("%s on %d cores: before %d handles %v CPU per tick, after %d handles %v", tc.name, CoreCount(), handles[0], cost[0], handles[1], cost[1])
		if d := cost[1] - cost[0]; d > pkRealBudget[tc.name] {
			t.Errorf("%s: the added counters cost %v CPU per tick, budget %v", tc.name, d, pkRealBudget[tc.name])
		}
	}
}

// BL-1151: the commit limit and machine totals the recorder writes, against the Perfmon counters the backlog names.
func TestRealPKHostTotalsMatchPerfmon(t *testing.T) {
	pkRealtick(t)
	paths := []string{`\Memory\Commit Limit`, `\Memory\% Committed Bytes In Use`, `\Process(_Total)\Handle Count`,
		`\System\Processes`, `\System\Threads`}
	ref, err := NewPDHSource(paths)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ref.Close() }()
	col, err := OSCollector(false)
	if err != nil {
		t.Fatal(err)
	}
	if err := col.Prime(time.Now()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	got, err := col.Collect(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	readings, err := ref.Collect()
	if err != nil {
		t.Fatal(err)
	}
	if got.MemCommitLimit == nil || got.MemCommitPct == nil || got.SysHandles == nil || got.SysProcesses == nil || got.SysThreads == nil {
		t.Fatalf("a total is absent: %+v", got)
	}
	ours := []float64{float64(*got.MemCommitLimit), *got.MemCommitPct, float64(*got.SysHandles), float64(*got.SysProcesses), float64(*got.SysThreads)}
	// relative tolerance: the machine moves between the two reads
	tol := []float64{0.001, 0.02, 0.05, 0.05, 0.05}
	for i, p := range paths {
		var want float64
		for _, r := range readings {
			if r.Path == p {
				want = r.Value
			}
		}
		t.Logf("%s: perfmon %.3f, recorder %.3f", p, want, ours[i])
		if want == 0 || math.Abs(ours[i]-want)/want > tol[i] {
			t.Errorf("%s: recorder %.3f, perfmon %.3f", p, ours[i], want)
		}
	}
}

// BL-1150: the busiest core on the real host: one instance per processor, never above 100.
func TestRealPKBusiestCore(t *testing.T) {
	pkRealtick(t)
	g, err := newDiskCPUGroup(GroupDeps{Cores: CoreCount()})
	if err != nil {
		t.Fatal(err)
	}
	dg := g.(*diskCPUGroup)
	defer func() { _ = dg.src.(*PDHSource).Close() }()
	cores := 0
	for _, p := range dg.src.Paths() {
		if inst, c, ok := pdhCounterOf(p); ok && c == "% Processor Time" && inst != "_Total" {
			cores++
		}
	}
	if cores != CoreCount() {
		t.Errorf("per-core %% Processor Time handles = %d, processors = %d", cores, CoreCount())
	}
	var grp *DiskCPUGroup
	for i := 0; i < 4; i++ {
		grp = collectDiskCPU(t, dg, time.Now())
		time.Sleep(time.Second)
	}
	if grp == nil || grp.CPU == nil || grp.CPU.MaxCorePct == nil || grp.CPU.MaxCoreDPCPct == nil || grp.CPU.MaxCoreInterruptPct == nil {
		t.Fatalf("maxima absent: %+v", grp)
	}
	t.Logf("%d cores: maxCorePct %.1f maxCoreDpcPct %.1f maxCoreInterruptPct %.1f", cores, *grp.CPU.MaxCorePct, *grp.CPU.MaxCoreDPCPct, *grp.CPU.MaxCoreInterruptPct)
	if *grp.CPU.MaxCorePct > 100 || *grp.CPU.MaxCoreDPCPct > 100 || *grp.CPU.MaxCoreInterruptPct > 100 {
		t.Errorf("a per-core percentage is above 100: %+v", grp.CPU)
	}
}

// BL-1152: the three Windows Time Service paths open on this Windows, including the parts-per-billion one.
func TestRealPKTimeSyncPathsOpen(t *testing.T) {
	pkRealtick(t)
	src, err := NewPDHSourceTolerant(memPressurePaths)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	for _, p := range memPressurePaths[12:] {
		if !slices.Contains(src.Paths(), p) {
			t.Errorf("%s did not open", p)
		}
	}
	readings, err := src.Collect()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range readings {
		if strings.Contains(r.Path, "Windows Time Service") {
			t.Logf("%s = %v (ok %v)", r.Path, r.Value, r.OK)
		}
	}
}

// pdhCounterOf returns the instance and counter name of a one-instance path.
func pdhCounterOf(path string) (inst, counter string, ok bool) {
	inst, ok = pdhInstanceSection(path)
	if !ok {
		return "", "", false
	}
	i := strings.IndexByte(path, '(')
	end := strings.Index(path[i+1:], `)\`)
	return inst, path[i+1+end+2:], true
}
