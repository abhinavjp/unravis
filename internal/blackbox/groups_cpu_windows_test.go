//go:build windows

package blackbox

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestGroupCPUProfile measures the real own CPU of every registered recorder group over the real Windows native paths
// (PDH, registry, wevtapi, the TCP table, the process list, file reads). Opt-in: set UNRAVIS_GROUP_CPU=1; CI never runs it.
//
// Method (packet FP2-A, measurement only):
//   - each group is built by its PRODUCTION factory (no fakes, no BuildGroups wrappers, so a group the catalogue runs once
//     an hour is measured on every call here and the table says how often it runs in production). deps.Source stays nil,
//     so every group opens its own real PDH query exactly as it does in the recorder;
//   - targets: the test process itself (as "svc:blackbox-test") and, when one is running, the first svchost.exe (as
//     "svc:svchost"). A real recorder resolves app pools and services to PIDs the same way; the per-process groups
//     (proc10, procIO, clr, http, iis, aspnet) only do their per-target work for such targets;
//   - groups run ONE AT A TIME: three unmeasured warm-up calls, a GC, then N calls with 15 s of simulated time between them
//     (dt = 15) and a 50 ms real sleep so rate counters have a real interval to read;
//   - CPU is the process kernel+user time (GetProcessTimes) around each Collect call. It is process-wide, so Go GC and
//     profiler work during the call are included; the sleeps are outside the measured span. The Windows timer tick is
//     coarse, so one call's delta is often 0 or one tick: read the MEAN, the p95 is only a hint;
//   - allocations come from runtime.MemStats around the call; a CPU profile per group goes to $UNRAVIS_GROUP_CPU_OUT
//     (default D:\Scratch\fp-out), and the top five functions by flat time come from `go tool pprof -top`.
func TestGroupCPUProfile(t *testing.T) {
	if os.Getenv("UNRAVIS_GROUP_CPU") == "" {
		t.Skip("set UNRAVIS_GROUP_CPU=1 (opt-in: real PDH, registry, event log, TCP table, process list)")
	}
	// QueryProcessCycleTime, calibrated by the perf harness helper (GetProcessTimes only moves in 15.6 ms steps).
	calibrateCycles()
	const calls = 40
	const warm = 3
	outDir := os.Getenv("UNRAVIS_GROUP_CPU_OUT")
	if outDir == "" {
		outDir = `D:\Scratch\fp-out`
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg := Default()
	cfg.Name = "bb"
	cfg.Folder = filepath.Join(t.TempDir(), "UnravisBlackbox")
	cfg.Targets = []Target{{Kind: "service", Name: "blackbox-test"}}
	// extraCounters: 10 real, always-present counters (an owner adds a handful). sqlLog: the errlog item on, so the group is
	// built; this PC has no SQL Server, so only its instance discovery is measured, not an ERRORLOG read (unknown for the server).
	cfg.Counters = &CounterSettings{Extra: []string{
		`\Processor(_Total)\% Processor Time`, `\Processor(_Total)\% Privileged Time`, `\Memory\Available MBytes`,
		`\Memory\Pages/sec`, `\System\Processor Queue Length`, `\System\Context Switches/sec`,
		`\PhysicalDisk(_Total)\Disk Reads/sec`, `\PhysicalDisk(_Total)\Disk Writes/sec`,
		`\Network Interface(*)\Bytes Total/sec`, `\Paging File(_Total)\% Usage`,
	}}
	cfg.SQL = &SQLSettings{Extras: []string{SQLLogItemErrlog}}
	cores := CoreCount()

	targets := cpuTestTargets(t)
	t.Logf("machine: %d logical cores, %d targets: %s", cores, len(targets), cpuTargetNames(targets))

	// Host collector (core, not a catalogue group): the machine counters and the busiest-process list.
	var rows []cpuRow
	if col, err := OSCollector(cfg.Record.Processes); err == nil {
		now := time.Now()
		_ = col.Prime(now)
		rows = append(rows, cpuMeasure(t, outDir, cpuSubject{name: hostGroup, core: true, every: "every sample"}, calls, warm,
			func(time.Time, float64) (any, error) {
				return col.Collect(time.Now())
			}))
	} else {
		t.Logf("host collector not built: %v", err)
	}

	for _, name := range registeredNames() {
		registryMu.Lock()
		reg := registry[name]
		registryMu.Unlock()
		first := true
		deps := GroupDeps{
			Config: cfg, Cores: cores,
			Targets: func() []ResolvedTarget { return targets },
			// Changed once (the first read builds its per-process state), then steady, like a recorder between deployments.
			ProcessSetChanged: func() bool { c := first; first = false; return c },
			Generation:        func() uint64 { return 1 },
			SQLProcessSig:     func() uint64 { return 1 },
		}
		every := "every sample"
		if info, ok := CollectorOfGroup(name); ok {
			if e := cfg.CollectorEvery(info.ID); e > time.Duration(cfg.IntervalSeconds)*time.Second {
				every = "every " + e.String() + " in production (here: every call)"
			}
		}
		g, err := reg.factory(deps)
		for try := 0; err != nil && try < 2 && strings.Contains(err.Error(), "0x800007d2"); try++ {
			// PDH_MORE_DATA while expanding \Process(*): the process list changed between the size and the read calls. Retry.
			g, err = reg.factory(deps)
		}
		if err != nil {
			t.Logf("%-14s not built on this PC: %v", name, err)
			rows = append(rows, cpuRow{name: name, core: coreTier(name), every: every, note: "not built: " + err.Error()})
			continue
		}
		rows = append(rows, cpuMeasure(t, outDir, cpuSubject{name: name, core: coreTier(name), every: every, g: g}, calls, warm,
			func(now time.Time, dt float64) (any, error) { return g.Collect(now, dt) }))
		if cl, ok := g.(interface{ Close() error }); ok {
			_ = cl.Close()
		}
	}

	// Experiment (measurement only, no change to the recorder): how much of a PDH group's cost is the one PdhCollectQueryData
	// call, and does reading the same object through ONE query cost less than through two? Each source is opened and read
	// like a group's own, one at a time.
	union := func(lists ...[]string) []string {
		var out []string
		for _, l := range lists {
			out = append(out, l...)
		}
		return out
	}
	extra := cfg.Counters.Extra
	experiments := []struct {
		name  string
		paths []string
	}{
		{"proc10 alone", proc10Paths},
		{"procIO alone", procIOPaths()},
		{"proc10+procIO in one query", union(proc10Paths, procIOPaths())},
		{`\Process(*) one counter`, []string{`\Process(*)\ID Process`}},
		{"diskCpu alone", diskCPUPaths()},
		{`\PhysicalDisk(*) x5`, diskCPUPaths()[:5]},
		{`\Processor Information(_Total)`, []string{`\Processor Information(_Total)\% Processor Utility`}},
		{`\System x2 (queue length, context switches)`, []string{`\System\Processor Queue Length`, `\System\Context Switches/sec`}},
		{`\System Processor Queue Length alone`, []string{`\System\Processor Queue Length`}},
		{`\System Context Switches/sec alone`, []string{`\System\Context Switches/sec`}},
		{`\Processor(_Total) x3 (privileged, DPC, interrupt)`, []string{
			`\Processor(_Total)\% Privileged Time`, `\Processor(_Total)\% DPC Time`, `\Processor(_Total)\% Interrupt Time`}},
		{`\Processor(_Total) one counter`, []string{`\Processor(_Total)\% Privileged Time`}},
		{`\Processor Information(_Total) x3 (same three)`, []string{
			`\Processor Information(_Total)\% Privileged Time`, `\Processor Information(_Total)\% DPC Time`,
			`\Processor Information(_Total)\% Interrupt Time`}},
		{"extraCounters alone", extra},
		{"diskCpu+extraCounters in one query", union(diskCPUPaths(), extra)},
		{"tcp rate counters alone", tcpRatePaths()},
	}
	var expRows []cpuRow
	for _, e := range experiments {
		src, err := NewPDHSource(e.paths)
		if err != nil {
			t.Logf("experiment %q not built: %v", e.name, err)
			continue
		}
		expRows = append(expRows, cpuMeasure(t, outDir, cpuSubject{name: "exp-" + strconv.Itoa(len(expRows)), every: e.name}, 30, 3,
			func(time.Time, float64) (any, error) { r, err := src.Collect(); return r, err }))
		_ = src.Close()
	}

	sort.SliceStable(rows, func(i, j int) bool { return rows[i].cycMean > rows[j].cycMean })
	var b strings.Builder
	b.WriteString("\ngroup          tier      cpu ms/call: ticks mean (p95) | cycles mean (p95)  wall ms  allocs  bytes   ok/err  cadence / note\n")
	for _, r := range rows {
		tier := "optional"
		if r.core {
			tier = "core"
		}
		if r.calls == 0 {
			fmt.Fprintf(&b, "%-14s %-9s %s\n", r.name, tier, r.note)
			continue
		}
		fmt.Fprintf(&b, "%-14s %-9s %7.3f (%6.3f) | %7.3f (%6.3f)         %7.3f  %6d  %6d  %2d/%-2d   %s%s\n",
			r.name, tier, r.cpuMean, r.cpuP95, r.cycMean, r.cycP95, r.wallMean, r.allocs, r.bytes, r.okCalls, r.errCalls, r.every, r.note)
	}
	b.WriteString("\nTop 5 functions by flat CPU time per group (go tool pprof -top; the profile is sparse for cheap groups):\n")
	for _, r := range rows {
		if r.top != "" {
			b.WriteString("\n== " + r.name + " ==\n" + r.top)
		}
	}
	b.WriteString("\nExperiment: one PDH query (PdhCollectQueryData + read), cpu ms by cycles, 30 calls each:\n")
	for _, r := range expRows {
		fmt.Fprintf(&b, "  %-40s %7.3f ms (p95 %6.3f)  wall %7.3f  allocs %d\n", r.every, r.cycMean, r.cycP95, r.wallMean, r.allocs)
	}
	t.Log(b.String())
}

type cpuSubject struct {
	name  string
	core  bool
	every string
	g     Group
}

type cpuRow struct {
	name                      string
	core                      bool
	every, note, top          string
	calls, okCalls, errCalls  int
	cpuMean, cpuP95, wallMean float64 // milliseconds (GetProcessTimes, tick-quantised)
	cycMean, cycP95           float64 // milliseconds from QueryProcessCycleTime (fine-grained)
	allocs, bytes             uint64
}

// cpuMeasure runs one subject for warm+calls rounds and returns its row.
func cpuMeasure(t *testing.T, outDir string, s cpuSubject, calls, warm int, collect func(time.Time, float64) (any, error)) cpuRow {
	t.Helper()
	row := cpuRow{name: s.name, core: s.core, every: s.every}
	now := time.Now()
	one := func() (any, error) {
		now = now.Add(15 * time.Second)
		return collect(now, 15)
	}
	ack := func(v any) {
		switch x := v.(type) {
		case *EventsGroup:
			x.Ack()
		case *SQLLogGroup:
			x.Ack()
		}
	}
	for i := 0; i < warm; i++ {
		v, _ := one()
		ack(v)
		time.Sleep(50 * time.Millisecond)
	}
	runtime.GC()

	prof := filepath.Join(outDir, s.name+".pprof")
	f, err := os.Create(prof) //nolint:gosec // test output under a folder the operator chose
	if err != nil {
		t.Fatal(err)
	}
	// 1 ms sampling instead of the default 10 ms (the later StartCPUProfile logs a harmless "cannot set cpu profile rate" line).
	runtime.SetCPUProfileRate(1000)
	if err := pprof.StartCPUProfile(f); err != nil {
		t.Fatal(err)
	}

	h := windows.CurrentProcess()
	cpuNow := func() float64 {
		var c, e, k, u windows.Filetime
		if err := windows.GetProcessTimes(h, &c, &e, &k, &u); err != nil {
			t.Fatal(err)
		}
		ticks := uint64(k.HighDateTime)<<32 | uint64(k.LowDateTime) //nolint:gosec // FILETIME halves are plain bit fields
		ticks += uint64(u.HighDateTime)<<32 | uint64(u.LowDateTime) //nolint:gosec // FILETIME halves are plain bit fields
		return float64(ticks) / 1e4                                 // 100 ns ticks to ms
	}

	var cpu, cyc, wall []float64
	var a, b runtime.MemStats
	var allocs, bytes uint64
	for i := 0; i < calls; i++ {
		runtime.ReadMemStats(&a)
		y0 := rawCycles()
		c0, w0 := cpuNow(), time.Now()
		v, err := one()
		w1, c1 := time.Since(w0), cpuNow()
		cyc = append(cyc, float64(rawCycles()-y0)/(cyclesPerSec/1000))
		runtime.ReadMemStats(&b)
		ack(v)
		cpu = append(cpu, c1-c0)
		wall = append(wall, float64(w1.Microseconds())/1000)
		allocs += b.Mallocs - a.Mallocs
		bytes += b.TotalAlloc - a.TotalAlloc
		switch {
		case err == nil && v != nil:
			row.okCalls++
		default:
			row.errCalls++
			if err != nil && row.note == "" {
				row.note = "  [first error: " + err.Error() + "]"
			}
			if err == nil && row.note == "" && s.g != nil {
				if why := emptyReasonOf(s.g); why != "" {
					row.note = "  [empty: " + why + "]"
				} else {
					row.note = "  [returned no payload (nothing new or not applicable)]"
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	pprof.StopCPUProfile()
	_ = f.Close()

	row.calls = calls
	row.cpuMean, row.cpuP95 = avgOf(cpu), p95Of(cpu)
	row.cycMean, row.cycP95 = avgOf(cyc), p95Of(cyc)
	row.wallMean = avgOf(wall)
	row.allocs, row.bytes = allocs/uint64(calls), bytes/uint64(calls) //nolint:gosec // calls is a small positive constant
	// Flat time on Windows is mostly runtime.cgocall (the native call), so a second list shows the recorder's own functions by
	// cumulative time: that is where the native call is made from.
	row.top = pprofTop(prof, "-flat", "-nodecount=5") + "  -- by cumulative time, recorder and sampler functions only:\n" +
		pprofTop(prof, "-cum", "-nodecount=6", "-show=internal/(blackbox|sampler)", "-hide=cpuMeasure|TestGroupCPUProfile|cpuTest")
	t.Logf("%-14s cpu %.3f ms/call by cycles (ticks %.3f, p95 %.3f), wall %.3f ms, %d allocs, %d ok / %d not", s.name, row.cycMean, row.cpuMean, row.cpuP95, row.wallMean, row.allocs, row.okCalls, row.errCalls)
	return row
}

// cpuTestTargets is the target list: this process and the first svchost.exe, both with their real creation identity.
func cpuTestTargets(t *testing.T) []ResolvedTarget {
	t.Helper()
	procs, err := snapshotProcessList(true)
	if err != nil {
		t.Fatalf("process list: %v", err)
	}
	self := uint32(os.Getpid()) //nolint:gosec // a PID is never negative
	var out []ResolvedTarget
	var haveSvc bool
	for _, p := range procs {
		switch {
		case p.PID == self:
			out = append(out, ResolvedTarget{Key: "svc:blackbox-test", PID: p.PID, Start: p.Start, StartTicks: p.StartTicks, Runtime: p.Runtime})
		case !haveSvc && strings.EqualFold(p.Name, "svchost.exe"):
			haveSvc = true
			out = append(out, ResolvedTarget{Key: "svc:svchost", PID: p.PID, Start: p.Start, StartTicks: p.StartTicks, Runtime: p.Runtime})
		}
	}
	t.Logf("process list: %d processes", len(procs))
	return out
}

func cpuTargetNames(ts []ResolvedTarget) string {
	var n []string
	for _, x := range ts {
		n = append(n, x.Key)
	}
	return strings.Join(n, ", ")
}

func avgOf(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	var s float64
	for _, x := range v {
		s += x
	}
	return s / float64(len(v))
}

func p95Of(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return c[(len(c)*95)/100]
}

// pprofTop runs `go tool pprof -top` and keeps the table rows only.
func pprofTop(prof string, args ...string) string {
	a := append([]string{"tool", "pprof", "-top"}, args...)
	out, err := exec.Command("go", append(a, prof)...).CombinedOutput() //nolint:gosec // fixed arguments, opt-in test
	if err != nil {
		return "(go tool pprof failed: " + err.Error() + "; open " + prof + " by hand)\n"
	}
	var keep []string
	in := false
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.Contains(ln, "flat%") {
			in = true
		}
		if in && strings.TrimSpace(ln) != "" {
			keep = append(keep, ln)
		}
	}
	return strings.Join(keep, "\n") + "\n"
}
