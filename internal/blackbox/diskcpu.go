package blackbox

import (
	"sort"
	"strings"
	"time"
)

func init() { RegisterGroup("diskCpu", false, newDiskCPUGroup) }

// diskCPUPaths are the English PDH paths this group samples. The disk
// wildcards expand per physical disk; the _Total aggregate is never a disk row, it is recorded on its own as the machine-wide total
// (DiskCPUGroup.Total), the figure Perfmon shows for "_Total".
func diskCPUPaths() []string {
	return []string{
		`\PhysicalDisk(*)\Avg. Disk sec/Read`,
		`\PhysicalDisk(*)\Avg. Disk sec/Write`,
		`\PhysicalDisk(*)\Disk Reads/sec`,
		`\PhysicalDisk(*)\Disk Writes/sec`,
		`\PhysicalDisk(*)\Split IO/Sec`,
		`\System\Processor Queue Length`,
		`\Processor(_Total)\% Privileged Time`,
		`\Processor(_Total)\% DPC Time`,
		`\Processor(_Total)\% Interrupt Time`,
		`\Processor Information(_Total)\% Processor Utility`,
		`\Processor Information(_Total)\% Processor Performance`,
		`\System\Context Switches/sec`,
	}
}

// diskCPUCorePaths are the per-processor counters (PK-COUNTERS C13): % Processor Time, % DPC Time and % Interrupt Time for
// every processor, so the busiest single core is seen even when the machine total looks idle. Only the maxima are recorded
// (3 numbers), never a row per core. They are OPTIONAL on the same query (no new query): if \Processor(*) cannot expand or
// add for any reason, they are left out and the maxima are absent, while the disk fields, dpcPct and interruptPct (plain
// _Total paths above) stay (review R-11). The _Total instance is never added by them, so the cost is 3N handles on an
// N-processor host.
func diskCPUCorePaths() []string {
	return []string{
		`\Processor(*)\% DPC Time`,
		`\Processor(*)\% Interrupt Time`,
		`\Processor(*)\% Processor Time`,
	}
}

// openDiskCPUPDH opens the diskCpu query: the machine and disk paths tolerant of a missing plain counter, the
// per-processor wildcards optional. A seam so tests can script a host without a live PDH.
var openDiskCPUPDH = func(paths, optional []string) (diskCPUSource, error) {
	src, err := NewPDHSourceTolerantOptional(paths, optional)
	if err != nil {
		return nil, err
	}
	return src, nil
}

// wildcardRefreshEvery is how often a machine-wide wildcard (disks, processors,
// network interfaces) is expanded again. A new disk or adapter is picked up
// within this time; a busy host no longer pays the expansion for every process
// that starts or stops.
const wildcardRefreshEvery = 5 * time.Minute

// refreshTimer says when a machine-wide wildcard is due. The first call only
// arms it: the source was expanded when it was built.
type refreshTimer struct{ next time.Time }

func (r *refreshTimer) due(now time.Time) bool {
	if r.next.IsZero() {
		r.next = now.Add(wildcardRefreshEvery)
		return false
	}
	if now.Before(r.next) {
		return false
	}
	r.next = now.Add(wildcardRefreshEvery)
	return true
}

// diskCPUSource is the PDH surface this group needs (faked in tests).
type diskCPUSource interface {
	CounterSource
	Paths() []string
	RefreshInstances() error
}

type diskCPUGroup struct {
	src     diskCPUSource
	eng     *Engine
	cores   int
	refresh refreshTimer
}

func newDiskCPUGroup(d GroupDeps) (Group, error) {
	// Tolerant: the machine counters are independent; the disk wildcard is not. The per-processor wildcards are optional:
	// their failure never removes the disk or machine readings (R-11).
	src, err := openDiskCPUPDH(diskCPUPaths(), diskCPUCorePaths())
	if err != nil {
		return nil, err
	}
	return &diskCPUGroup{
		src:   src,
		eng:   NewEngine(diskCPUSpecs(src.Paths()), d.Cores),
		cores: d.Cores,
	}, nil
}

func (g *diskCPUGroup) Name() string   { return "diskCpu" }
func (g *diskCPUGroup) Optional() bool { return false }
func (g *diskCPUGroup) Close() error   { return g.src.Close() }

// diskCPUSpecs binds every expanded path to a field. Disk fields are keyed by
// the full path (unique per instance+counter); the latency gauges stay in
// seconds here and are converted to ms in Collect.
func diskCPUSpecs(paths []string) []CounterSpec {
	specs := make([]CounterSpec, 0, len(paths))
	for _, p := range paths {
		switch {
		case strings.HasPrefix(p, `\PhysicalDisk(`):
			kind := KindPDHRate
			if strings.HasSuffix(p, `\Avg. Disk sec/Read`) || strings.HasSuffix(p, `\Avg. Disk sec/Write`) {
				kind = KindGauge
			}
			specs = append(specs, CounterSpec{Path: p, Field: p, Kind: kind})
		case p == `\System\Processor Queue Length`:
			specs = append(specs, CounterSpec{Path: p, Field: "queueLength", Kind: KindGauge})
		case p == `\Processor(_Total)\% Privileged Time`:
			specs = append(specs, CounterSpec{Path: p, Field: "privilegedPct", Kind: KindPDHRate})
		case p == `\Processor(_Total)\% DPC Time`:
			specs = append(specs, CounterSpec{Path: p, Field: "dpcPct", Kind: KindPDHRate})
		case p == `\Processor(_Total)\% Interrupt Time`:
			specs = append(specs, CounterSpec{Path: p, Field: "interruptPct", Kind: KindPDHRate})
		case p == `\Processor Information(_Total)\% Processor Utility`:
			specs = append(specs, CounterSpec{Path: p, Field: "utilityPct", Kind: KindPDHRate})
		case p == `\Processor Information(_Total)\% Processor Performance`:
			// A cooked percentage like Processor Utility (PDH formats it from two samples), so the same kind and the same warm-up gate.
			specs = append(specs, CounterSpec{Path: p, Field: "perfPct", Kind: KindPDHRate})
		case p == `\System\Context Switches/sec`:
			specs = append(specs, CounterSpec{Path: p, Field: "ctxSwitches", Kind: KindPDHRate})
		default:
			// One processor's % Processor Time / % DPC Time / % Interrupt Time: a cooked percentage like the totals above. Keyed
			// by the full path; Collect keeps only the maximum. The _Total % Processor Time has no spec (the host CPU line
			// already carries the machine total).
			if _, counter, ok := cpuCoreCounter(p); ok && counter != "" {
				specs = append(specs, CounterSpec{Path: p, Field: p, Kind: KindPDHRate})
			}
		}
	}
	return specs
}

// cpuCoreCounterNames maps the per-processor counters to the CPUSplit maximum they feed.
var cpuCoreCounterNames = map[string]string{
	"% Processor Time": "maxCorePct",
	"% DPC Time":       "maxCoreDpcPct",
	"% Interrupt Time": "maxCoreInterruptPct",
}

// cpuCoreCounter splits an expanded `\Processor(<n>)\<counter>` path into the processor instance and the CPUSplit field it
// feeds. The _Total instance is not a core: ok is false for it.
func cpuCoreCounter(path string) (inst, field string, ok bool) {
	const prefix = `\Processor(`
	if !strings.HasPrefix(path, prefix) {
		return "", "", false
	}
	rest := path[len(prefix):]
	i := strings.Index(rest, `)\`)
	if i < 0 || rest[:i] == "_Total" {
		return "", "", false
	}
	field, ok = cpuCoreCounterNames[rest[i+2:]]
	return rest[:i], field, ok
}

// diskInstanceCounter splits an expanded disk path into instance and counter.
func diskInstanceCounter(path string) (inst, counter string, ok bool) {
	const prefix = `\PhysicalDisk(`
	if !strings.HasPrefix(path, prefix) {
		return "", "", false
	}
	rest := path[len(prefix):]
	i := strings.Index(rest, `)\`)
	if i < 0 {
		return "", "", false
	}
	return rest[:i], rest[i+2:], true
}

func (g *diskCPUGroup) Collect(now time.Time, _ float64) (any, error) {
	// Disks and processors do not follow process starts and exits, so the
	// wildcards are re-expanded on a slow timer, never per tick and never because
	// some unrelated process came or went (PERF-06). Reconcile keeps the
	// baselines of the disks and processors that did not change (W1-02).
	if g.refresh.due(now) {
		if err := g.src.RefreshInstances(); err != nil {
			return nil, err
		}
		g.eng.Reconcile(diskCPUSpecs(g.src.Paths()))
	}
	readings, err := g.src.Collect()
	if err != nil {
		return nil, err
	}
	out := g.eng.Process(now, readings)

	byDisk := make(map[string]*DiskSplit)
	var total DiskTotal
	haveTotal := false
	coreMax := map[string]float64{}
	for field, v := range out {
		if _, f, ok := cpuCoreCounter(field); ok {
			if m, seen := coreMax[f]; !seen || v > m {
				coreMax[f] = v
			}
			continue
		}
		inst, counter, ok := diskInstanceCounter(field)
		if !ok {
			continue
		}
		if inst == "_Total" {
			// The machine-wide aggregate is not a disk row: only its two latencies are kept, in their own block.
			switch counter {
			case "Avg. Disk sec/Read":
				total.ReadMs = diskF64(v * 1000) // PDH reports seconds
				haveTotal = true
			case "Avg. Disk sec/Write":
				total.WriteMs = diskF64(v * 1000)
				haveTotal = true
			}
			continue
		}
		d := byDisk[inst]
		if d == nil {
			d = &DiskSplit{Name: inst}
			byDisk[inst] = d
		}
		switch counter {
		case "Avg. Disk sec/Read":
			d.ReadMs = diskF64(v * 1000) // PDH reports seconds
		case "Avg. Disk sec/Write":
			d.WriteMs = diskF64(v * 1000)
		case "Disk Reads/sec":
			d.ReadsPerSec = diskF64(v)
		case "Disk Writes/sec":
			d.WritesPerSec = diskF64(v)
		case "Split IO/Sec":
			d.SplitIOPerSec = diskF64(v)
		}
	}

	var grp DiskCPUGroup
	if len(byDisk) > 0 {
		names := make([]string, 0, len(byDisk))
		for n := range byDisk {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			grp.Disks = append(grp.Disks, *byDisk[n])
		}
	}
	if haveTotal {
		grp.Total = &total
	}
	var cpu CPUSplit
	have := false
	if v, ok := out["queueLength"]; ok {
		cpu.QueueLength = diskF64(v)
		have = true
	}
	if v, ok := out["privilegedPct"]; ok {
		cpu.PrivilegedPct = diskF64(v) // multi-core: never capped at 100
		have = true
	}
	if v, ok := out["dpcPct"]; ok {
		cpu.DPCPct = diskF64(v)
		have = true
	}
	if v, ok := out["interruptPct"]; ok {
		cpu.InterruptPct = diskF64(v)
		have = true
	}
	if v, ok := out["utilityPct"]; ok {
		cpu.UtilityPct = diskF64(v) // can pass 100 on boost; never capped
		have = true
	}
	if v, ok := out["perfPct"]; ok {
		cpu.PerfPct = diskF64(v) // above 100 is boost, below 100 is throttling or power saving; never capped
		have = true
	}
	if v, ok := out["ctxSwitches"]; ok {
		cpu.ContextSwitchesPerSec = diskF64(v)
		have = true
	}
	// The busiest single processor (C13). Absent until at least one processor has two baselines; never 0 by default.
	for f, dst := range map[string]**float64{"maxCorePct": &cpu.MaxCorePct, "maxCoreDpcPct": &cpu.MaxCoreDPCPct, "maxCoreInterruptPct": &cpu.MaxCoreInterruptPct} {
		if v, ok := coreMax[f]; ok {
			*dst = diskF64(v)
			have = true
		}
	}
	if have {
		grp.CPU = &cpu
	}
	if len(grp.Disks) == 0 && grp.CPU == nil && grp.Total == nil {
		return nil, nil // nothing valid: omit the group, never zero-fill
	}
	return &grp, nil
}

func diskF64(v float64) *float64 { return &v }
