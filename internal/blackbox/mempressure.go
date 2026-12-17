package blackbox

import "time"

// BBX-4-04 memory pressure, machine-wide: hard page faults, kernel pool bytes
// and pagefile usage. Fixed English PDH paths, no wildcards, no per-process
// filtering, no text — numbers only. Missing counters stay nil, never 0.

func init() { RegisterGroup("memPressure", false, newMemPressureGroup) }

// memPressurePaths are the fixed English PDH paths this group samples. Every
// path is machine-wide (one instance each), so nothing is ever re-expanded.
// UNVERIFIED against a live server (see the packet's typeperf live check).
var memPressurePaths = []string{
	`\Memory\Pages Input/sec`,
	`\Memory\Pool Paged Bytes`,
	`\Memory\Pool Nonpaged Bytes`,
	`\Paging File(_Total)\% Usage`,
	`\Memory\Pages/sec`,
	`\Memory\Page Faults/sec`,
	`\Memory\Standby Cache Normal Priority Bytes`,
	`\Memory\Standby Cache Reserve Bytes`,
	`\Memory\Standby Cache Core Bytes`,
	`\Memory\Modified Page List Bytes`,
	`\Memory\Free & Zero Page List Bytes`,
	// PK-COUNTERS C28: the highest page-file use since boot, same Paging File(_Total) instance as % Usage (one more handle).
	// https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-server-2003/cc783501(v=ws.10)
	`\Paging File(_Total)\% Usage Peak`,
	// PK-COUNTERS C05: Windows Time service (Server 2016 and later). Counter names and units from Microsoft Learn
	// https://learn.microsoft.com/windows-server/networking/windows-time-service/windows-server-2016-improvements
	// (Computed Time Offset and NTP Roundtrip Delay in microseconds, Clock Frequency Adjustment (PPB) in parts per billion,
	// all absolute values). The plain "Clock Frequency Adjustment" counter is in nominal clock units, not parts per billion
	// (its own PDH help text, read on Windows 11, 2026-12-17), so the (PPB) one is read; a Windows without it leaves only
	// this value absent. The object and the three names were listed on Windows 11; the values are UNVERIFIED against w32tm. The tolerant open leaves the three out where the
	// object does not exist (older Windows, W32Time not registered): they are then absent, never 0. They ride in this
	// group's existing query so no new PDH query is opened.
	`\Windows Time Service\Computed Time Offset`,
	`\Windows Time Service\Clock Frequency Adjustment (PPB)`,
	`\Windows Time Service\NTP Roundtrip Delay`,
}

// memPressureSpecs binds each path to its output field and kind. Pages Input/sec
// is already per-second from PDH (KindPDHRate: two valid baselines, no delta);
// the pool byte counters and the pagefile percentage are gauges.
func memPressureSpecs() []CounterSpec {
	return []CounterSpec{
		{Path: `\Memory\Pages Input/sec`, Field: "hardFaultsPerSec", Kind: KindPDHRate},
		{Path: `\Memory\Pool Paged Bytes`, Field: "poolPagedBytes", Kind: KindGauge},
		{Path: `\Memory\Pool Nonpaged Bytes`, Field: "poolNonPagedBytes", Kind: KindGauge},
		{Path: `\Paging File(_Total)\% Usage`, Field: "pageFileUsagePct", Kind: KindGauge},
		{Path: `\Memory\Pages/sec`, Field: "pagesPerSec", Kind: KindPDHRate},
		{Path: `\Memory\Page Faults/sec`, Field: "pageFaultsPerSec", Kind: KindPDHRate},
		// Windows splits the standby list in three priority bands; the field is their sum.
		{Path: `\Memory\Standby Cache Normal Priority Bytes`, Field: "standbyBytes", Kind: KindGauge},
		{Path: `\Memory\Standby Cache Reserve Bytes`, Field: "standbyReserveBytes", Kind: KindGauge},
		{Path: `\Memory\Standby Cache Core Bytes`, Field: "standbyCoreBytes", Kind: KindGauge},
		{Path: `\Memory\Modified Page List Bytes`, Field: "modifiedBytes", Kind: KindGauge},
		{Path: `\Memory\Free & Zero Page List Bytes`, Field: "freeBytes", Kind: KindGauge},
		{Path: `\Paging File(_Total)\% Usage Peak`, Field: "pageFileUsagePeakPct", Kind: KindGauge},
		{Path: `\Windows Time Service\Computed Time Offset`, Field: "timeOffsetUs", Kind: KindGauge},
		{Path: `\Windows Time Service\Clock Frequency Adjustment (PPB)`, Field: "timeFreqAdjustPpb", Kind: KindGauge},
		{Path: `\Windows Time Service\NTP Roundtrip Delay`, Field: "timeRoundtripUs", Kind: KindGauge},
	}
}

// memPressureGroup samples the counters over one reused PDH query handle.
type memPressureGroup struct {
	src    CounterSource
	engine *Engine
	owned  bool // factory created the source: Close owns it
}

func newMemPressureGroup(d GroupDeps) (Group, error) {
	src, owned := d.Source, false
	if src == nil {
		// Tolerant: each counter is independent, so one this Windows lacks is
		// left out and the others still record.
		p, err := NewPDHSourceTolerant(memPressurePaths)
		if err != nil {
			return nil, err // no PDH (non-Windows) or counters unavailable: skipped
		}
		src, owned = p, true
	}
	return &memPressureGroup{
		src:    src,
		engine: NewEngine(memPressureSpecs(), d.Cores),
		owned:  owned,
	}, nil
}

func (g *memPressureGroup) Name() string   { return "memPressure" }
func (g *memPressureGroup) Optional() bool { return false }

func (g *memPressureGroup) Collect(now time.Time, _ float64) (any, error) {
	readings, err := g.src.Collect()
	if err != nil {
		return nil, err
	}
	out := g.engine.Process(now, readings)
	if len(out) == 0 {
		return nil, nil // nothing valid: group omitted, never zero-filled
	}
	var grp MemPressureGroup
	if v, ok := out["hardFaultsPerSec"]; ok {
		grp.HardFaultsPerSec = &v
	}
	if v, ok := out["poolPagedBytes"]; ok && v >= 0 {
		u := uint64(v)
		grp.PoolPagedBytes = &u
	}
	if v, ok := out["poolNonPagedBytes"]; ok && v >= 0 {
		u := uint64(v)
		grp.PoolNonPagedBytes = &u
	}
	if v, ok := out["pageFileUsagePct"]; ok {
		grp.PageFileUsagePct = &v
	}
	if v, ok := out["pagesPerSec"]; ok {
		grp.PagesPerSec = &v
	}
	if v, ok := out["pageFaultsPerSec"]; ok {
		grp.PageFaultsPerSec = &v
	}
	grp.StandbyBytes = memBytesSum(out, "standbyBytes", "standbyReserveBytes", "standbyCoreBytes")
	grp.ModifiedBytes = memBytes(out, "modifiedBytes")
	grp.FreeBytes = memBytes(out, "freeBytes")
	grp.PageFileUsagePeakPct = memF64(out, "pageFileUsagePeakPct")
	if off, adj, rt := memF64(out, "timeOffsetUs"), memF64(out, "timeFreqAdjustPpb"), memF64(out, "timeRoundtripUs"); off != nil || adj != nil || rt != nil {
		grp.TimeSync = &TimeSync{OffsetUs: off, FreqAdjustPpb: adj, RoundtripUs: rt}
	}
	return &grp, nil
}

// memF64 reads a gauge; nil when it was not read.
func memF64(out map[string]float64, field string) *float64 {
	v, ok := out[field]
	if !ok {
		return nil
	}
	p := new(float64)
	*p = v
	return p
}

// memBytes reads a byte gauge; nil when it was not read or is negative.
func memBytes(out map[string]float64, field string) *uint64 {
	if v, ok := out[field]; ok && v >= 0 {
		u := uint64(v)
		return &u
	}
	return nil
}

// memBytesSum adds the byte gauges that were read; nil only when none was.
func memBytesSum(out map[string]float64, fields ...string) *uint64 {
	var total uint64
	var any bool
	for _, f := range fields {
		if v, ok := out[f]; ok && v >= 0 {
			total += uint64(v)
			any = true
		}
	}
	if !any {
		return nil
	}
	return &total
}

// Close releases the query handle only when the factory created the source.
func (g *memPressureGroup) Close() error {
	if g.owned {
		return g.src.Close()
	}
	return nil
}
