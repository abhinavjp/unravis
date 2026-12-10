package blackbox

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

// fakeDiskSource is a fake CounterSource with the PDH Paths/RefreshInstances
// surface; readings are canned and refreshes are counted.
type fakeDiskSource struct {
	paths     []string
	readings  []CounterReading
	refreshes int
}

func (f *fakeDiskSource) Collect() ([]CounterReading, error) { return f.readings, nil }
func (f *fakeDiskSource) Close() error                       { return nil }
func (f *fakeDiskSource) Paths() []string                    { return f.paths }
func (f *fakeDiskSource) RefreshInstances() error            { f.refreshes++; return nil }

func newTestDiskCPU(src *fakeDiskSource) *diskCPUGroup {
	return &diskCPUGroup{src: src, eng: NewEngine(diskCPUSpecs(src.paths), 4), cores: 4}
}

func okReading(path string, v float64) CounterReading {
	return CounterReading{Path: path, Value: v, Status: 0, OK: true}
}

func collectDiskCPU(t *testing.T, g *diskCPUGroup, now time.Time) *DiskCPUGroup {
	t.Helper()
	v, err := g.Collect(now, 15)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if v == nil {
		return nil
	}
	grp, ok := v.(*DiskCPUGroup)
	if !ok {
		t.Fatalf("Collect returned %T, want *DiskCPUGroup", v)
	}
	return grp
}

// Avg. Disk sec/* are gauges in SECONDS: 0.002 s must become 2.0 ms.
func TestDiskCPULatencyMs(t *testing.T) {
	src := &fakeDiskSource{
		paths: []string{`\PhysicalDisk(0 C:)\Avg. Disk sec/Read`, `\PhysicalDisk(0 C:)\Avg. Disk sec/Write`},
		readings: []CounterReading{
			okReading(`\PhysicalDisk(0 C:)\Avg. Disk sec/Read`, 0.002),
			okReading(`\PhysicalDisk(0 C:)\Avg. Disk sec/Write`, 0.005),
		},
	}
	grp := collectDiskCPU(t, newTestDiskCPU(src), time.Unix(1000, 0))
	if grp == nil || len(grp.Disks) != 1 {
		t.Fatalf("group = %+v, want one disk row", grp)
	}
	d := grp.Disks[0]
	if d.ReadMs == nil || *d.ReadMs != 2.0 {
		t.Fatalf("ReadMs = %v, want 2.0 (0.002 s x 1000)", d.ReadMs)
	}
	if d.WriteMs == nil || *d.WriteMs != 5.0 {
		t.Fatalf("WriteMs = %v, want 5.0 (0.005 s x 1000)", d.WriteMs)
	}
}

// Two disk instances yield two rows; the _Total aggregate is excluded.
func TestDiskCPUPerDisk(t *testing.T) {
	src := &fakeDiskSource{
		paths: []string{
			`\PhysicalDisk(0 C:)\Avg. Disk sec/Read`,
			`\PhysicalDisk(1 D:)\Avg. Disk sec/Read`,
			`\PhysicalDisk(_Total)\Avg. Disk sec/Read`,
		},
		readings: []CounterReading{
			okReading(`\PhysicalDisk(0 C:)\Avg. Disk sec/Read`, 0.001),
			okReading(`\PhysicalDisk(1 D:)\Avg. Disk sec/Read`, 0.002),
			okReading(`\PhysicalDisk(_Total)\Avg. Disk sec/Read`, 0.003),
		},
	}
	grp := collectDiskCPU(t, newTestDiskCPU(src), time.Unix(1000, 0))
	if grp == nil || len(grp.Disks) != 2 {
		t.Fatalf("disks = %+v, want exactly 2 rows (_Total excluded)", grp)
	}
	if grp.Disks[0].Name != "0 C:" || grp.Disks[1].Name != "1 D:" {
		t.Fatalf("names = %q,%q; want 0 C:,1 D:", grp.Disks[0].Name, grp.Disks[1].Name)
	}
}

// ReadsPerSec is a rate: absent until two valid baselines, then emitted.
func TestDiskCPURateGated(t *testing.T) {
	p := `\PhysicalDisk(0 C:)\Disk Reads/sec`
	src := &fakeDiskSource{paths: []string{p}, readings: []CounterReading{okReading(p, 10)}}
	g := newTestDiskCPU(src)
	t0 := time.Unix(1000, 0)

	if grp := collectDiskCPU(t, g, t0); grp != nil && grp.Disks[0].ReadsPerSec != nil {
		t.Fatal("sample 1 emitted ReadsPerSec, want nil (first baseline)")
	}
	src.readings[0].Value = 20
	if grp := collectDiskCPU(t, g, t0.Add(15*time.Second)); grp != nil && grp.Disks[0].ReadsPerSec != nil {
		t.Fatal("sample 2 emitted ReadsPerSec, want nil (second baseline)")
	}
	src.readings[0].Value = 30
	grp := collectDiskCPU(t, g, t0.Add(30*time.Second))
	if grp == nil || grp.Disks[0].ReadsPerSec == nil || *grp.Disks[0].ReadsPerSec != 30 {
		t.Fatalf("sample 3 = %+v, want ReadsPerSec 30 after two baselines", grp)
	}
}

// Multi-core CPU percentages are NOT capped at 100.
func TestDiskCPUMultiCoreNotCapped(t *testing.T) {
	p := `\Processor(_Total)\% Privileged Time`
	src := &fakeDiskSource{paths: []string{p}, readings: []CounterReading{okReading(p, 120)}}
	g := newTestDiskCPU(src)
	t0 := time.Unix(1000, 0)
	for i := 0; i < 2; i++ { // two baselines before the rate
		collectDiskCPU(t, g, t0.Add(time.Duration(i)*15*time.Second))
	}
	grp := collectDiskCPU(t, g, t0.Add(30*time.Second))
	if grp == nil || grp.CPU == nil || grp.CPU.PrivilegedPct == nil {
		t.Fatalf("group = %+v, want CPU.PrivilegedPct present", grp)
	}
	if *grp.CPU.PrivilegedPct != 120 {
		t.Fatalf("PrivilegedPct = %v, want 120 (not capped at 100)", *grp.CPU.PrivilegedPct)
	}
}

// An invalid counter leaves its field nil (never 0); nothing valid → nil group.
func TestDiskCPUMissingOmitted(t *testing.T) {
	rp := `\PhysicalDisk(0 C:)\Avg. Disk sec/Read`
	wp := `\PhysicalDisk(0 C:)\Avg. Disk sec/Write`
	src := &fakeDiskSource{
		paths: []string{rp, wp},
		readings: []CounterReading{
			okReading(rp, 0.002),
			{Path: wp, Value: 9, Status: 1, OK: false}, // invalid: must stay nil
		},
	}
	grp := collectDiskCPU(t, newTestDiskCPU(src), time.Unix(1000, 0))
	if grp == nil || len(grp.Disks) != 1 {
		t.Fatalf("group = %+v, want one disk row", grp)
	}
	d := grp.Disks[0]
	if d.ReadMs == nil {
		t.Fatal("valid ReadMs missing")
	}
	if d.WriteMs != nil {
		t.Fatalf("WriteMs = %v, want nil for invalid counter (never 0)", *d.WriteMs)
	}

	// Every reading invalid: the whole group is omitted, never zero-filled.
	src.readings = []CounterReading{{Path: rp, Value: 1, Status: 1, OK: false}}
	if grp := collectDiskCPU(t, newTestDiskCPU(src), time.Unix(1000, 0)); grp != nil {
		t.Fatalf("all-invalid collect = %+v, want nil group", grp)
	}
}

// Wildcards re-expand on a five-minute timer, not when a process comes or goes.
func TestDiskCPURefreshOnTimer(t *testing.T) {
	src := &fakeDiskSource{paths: []string{`\System\Processor Queue Length`}}
	g := newTestDiskCPU(src)
	t0 := time.Unix(1000, 0)

	collectDiskCPU(t, g, t0) // arms the timer, no refresh
	collectDiskCPU(t, g, t0.Add(15*time.Second))
	collectDiskCPU(t, g, t0.Add(wildcardRefreshEvery-time.Second))
	if src.refreshes != 0 {
		t.Fatalf("refreshes = %d, want 0 before the timer is due", src.refreshes)
	}
	collectDiskCPU(t, g, t0.Add(wildcardRefreshEvery))
	if src.refreshes != 1 {
		t.Fatalf("refreshes = %d, want 1 when due", src.refreshes)
	}
	collectDiskCPU(t, g, t0.Add(wildcardRefreshEvery+15*time.Second))
	if src.refreshes != 1 {
		t.Fatalf("refreshes = %d, want no second expansion inside the period", src.refreshes)
	}
	collectDiskCPU(t, g, t0.Add(2*wildcardRefreshEvery))
	if src.refreshes != 2 {
		t.Fatalf("refreshes = %d, want 2 after two periods", src.refreshes)
	}
}

// The group is registered mandatory (optional=false).
func TestDiskCPURegisteredMandatory(t *testing.T) {
	registryMu.Lock()
	reg, ok := registry["diskCpu"]
	registryMu.Unlock()
	if !ok {
		t.Fatal("diskCpu not registered")
	}
	if reg.optional {
		t.Fatal("diskCpu registered optional, want mandatory (false)")
	}
}

// BL-1019: the PhysicalDisk(_Total) aggregate is recorded as its own block (the figure Perfmon shows as _Total), in milliseconds, and is never a
// row of the disk list.
func TestBL1019DiskCPUTotalLatencies(t *testing.T) {
	rp, wp := `\PhysicalDisk(0 C:)\Avg. Disk sec/Read`, `\PhysicalDisk(0 C:)\Avg. Disk sec/Write`
	trp, twp := `\PhysicalDisk(_Total)\Avg. Disk sec/Read`, `\PhysicalDisk(_Total)\Avg. Disk sec/Write`
	src := &fakeDiskSource{
		paths: []string{rp, wp, `\PhysicalDisk(1 D:)\Avg. Disk sec/Read`, trp, twp},
		readings: []CounterReading{okReading(rp, 0.001), okReading(wp, 0.002), okReading(`\PhysicalDisk(1 D:)\Avg. Disk sec/Read`, 0.003),
			okReading(trp, 0.0025), okReading(twp, 0.0125)},
	}
	grp := collectDiskCPU(t, newTestDiskCPU(src), time.Unix(1000, 0))
	if grp == nil || grp.Total == nil || grp.Total.ReadMs == nil || grp.Total.WriteMs == nil {
		t.Fatalf("group = %+v, want a total block with both latencies", grp)
	}
	if got := *grp.Total.ReadMs; got < 2.4999 || got > 2.5001 {
		t.Fatalf("Total.ReadMs = %v, want 2.5 (0.0025 s x 1000)", got)
	}
	if got := *grp.Total.WriteMs; got < 12.4999 || got > 12.5001 {
		t.Fatalf("Total.WriteMs = %v, want 12.5", got)
	}
	if len(grp.Disks) != 2 {
		t.Fatalf("disks = %+v, want the 2 real disks only (the total is not a disk row)", grp.Disks)
	}
	for _, d := range grp.Disks {
		if strings.Contains(d.Name, "Total") {
			t.Fatalf("the aggregate leaked into the disk list: %+v", grp.Disks)
		}
	}
	b, err := json.Marshal(grp)
	if err != nil || !strings.Contains(string(b), `"total":{"readMs":2.5`) {
		t.Fatalf("JSON %s (err %v) lacks the total block", b, err)
	}
}

// A host without a _Total instance (or an unreadable one) keeps its per-disk rows and has no total: no error, never 0, no JSON key.
func TestDiskCPUTotalToleratedMissing(t *testing.T) {
	rp := `\PhysicalDisk(0 C:)\Avg. Disk sec/Read`
	trp := `\PhysicalDisk(_Total)\Avg. Disk sec/Read`
	for name, src := range map[string]*fakeDiskSource{
		"no total path":     {paths: []string{rp}, readings: []CounterReading{okReading(rp, 0.001)}},
		"total not read":    {paths: []string{rp, trp}, readings: []CounterReading{okReading(rp, 0.001)}},
		"total not valid":   {paths: []string{rp, trp}, readings: []CounterReading{okReading(rp, 0.001), {Path: trp, Status: 0xC0000BB8, OK: false}}},
		"total not numeric": {paths: []string{rp, trp}, readings: []CounterReading{okReading(rp, 0.001), okReading(trp, math.NaN())}},
	} {
		grp := collectDiskCPU(t, newTestDiskCPU(src), time.Unix(1000, 0))
		if grp == nil || len(grp.Disks) != 1 || grp.Total != nil {
			t.Fatalf("%s: group = %+v, want one disk and no total", name, grp)
		}
		if b, _ := json.Marshal(grp); strings.Contains(string(b), "total") {
			t.Fatalf("%s: JSON %s names a total", name, b)
		}
	}
	// Only the total is readable: the group still carries it.
	only := &fakeDiskSource{paths: []string{trp}, readings: []CounterReading{okReading(trp, 0.004)}}
	if grp := collectDiskCPU(t, newTestDiskCPU(only), time.Unix(1000, 0)); grp == nil || grp.Total == nil || len(grp.Disks) != 0 {
		t.Fatalf("total only: group = %+v", grp)
	} else if grp.Total.ReadMs == nil || grp.Total.WriteMs != nil {
		// One half of the pair missing: the other half is kept, the missing one is absent (never 0), like a per-disk row.
		t.Fatalf("total only: read=%v write=%v, want read set and write absent", grp.Total.ReadMs, grp.Total.WriteMs)
	} else if b, _ := json.Marshal(grp.Total); strings.Contains(string(b), "writeMs") {
		t.Fatalf("total only: JSON %s names writeMs", b)
	}
	// Nothing valid at all still leaves the group out.
	none := &fakeDiskSource{paths: []string{trp}, readings: []CounterReading{{Path: trp, OK: false, Status: 1}}}
	if grp := collectDiskCPU(t, newTestDiskCPU(none), time.Unix(1000, 0)); grp != nil {
		t.Fatalf("group = %+v, want nil", grp)
	}
}
