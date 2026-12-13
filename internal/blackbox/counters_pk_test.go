package blackbox

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/sampler"
)

// PK-COUNTERS (BL-1150..BL-1155): the counters added to existing queries. Every test here runs over fakes, so it proves the
// parsing, the missing-never-0 rule and the read-back path, not that Windows has these counters (see the backlog items).

// pkCores is the processor count of the fakes: the diskCpu fixture has one counter per core and counter.
const pkCores = 4

// pkCorePaths is what the optional \Processor(*) wildcards add on an n-processor host: one path per core and counter, never
// _Total (the source skips it; the machine totals are plain paths).
func pkCorePaths(n int) []string {
	var out []string
	for _, c := range []string{"% Processor Time", "% DPC Time", "% Interrupt Time"} {
		for i := 0; i < n; i++ {
			out = append(out, `\Processor(`+strconv.Itoa(i)+`)\`+c)
		}
	}
	return out
}

// pkDiskCPU builds the diskCpu group over the given processor count; withCores false is a host where the optional
// per-processor wildcards could not open (and the set before PK-COUNTERS): only the _Total DPC and interrupt counters.
func pkDiskCPU(n int, withCores bool) (*diskCPUGroup, *fakeDiskSource) {
	src := &fakeDiskSource{}
	add := func(p string, v float64) {
		src.paths = append(src.paths, p)
		src.readings = append(src.readings, okReading(p, v))
	}
	add(`\PhysicalDisk(0 C:)\Avg. Disk sec/Read`, 0.002)
	add(`\PhysicalDisk(0 C:)\Disk Reads/sec`, 50)
	add(`\System\Processor Queue Length`, 1)
	add(`\Processor(_Total)\% Privileged Time`, 10)
	add(`\Processor Information(_Total)\% Processor Utility`, 20)
	add(`\System\Context Switches/sec`, 4000)
	add(`\Processor(_Total)\% DPC Time`, 2)
	add(`\Processor(_Total)\% Interrupt Time`, 1)
	if withCores {
		for _, p := range pkCorePaths(n) {
			v := 5.0
			switch p {
			case `\Processor(2)\% Processor Time`:
				v = 97 // the pinned core
			case `\Processor(0)\% DPC Time`:
				v = 31 // network interrupts landing on core 0
			case `\Processor(0)\% Interrupt Time`:
				v = 12
			}
			add(p, v)
		}
	}
	return &diskCPUGroup{src: src, eng: NewEngine(diskCPUSpecs(src.paths), n), cores: n}, src
}

// BL-1150: proved by this test.
func TestBL1150_BusiestCoreIsTheMaximumAndNeedsTwoBaselines(t *testing.T) {
	g, _ := pkDiskCPU(pkCores, true)
	t0 := time.Unix(1000, 0)
	for i := 0; i < 2; i++ {
		if grp := collectDiskCPU(t, g, t0.Add(time.Duration(i)*15*time.Second)); grp != nil && grp.CPU != nil && grp.CPU.MaxCorePct != nil {
			t.Fatalf("tick %d: a cooked per-core percentage was emitted before two baselines: %v", i, *grp.CPU.MaxCorePct)
		}
	}
	grp := collectDiskCPU(t, g, t0.Add(30*time.Second))
	if grp == nil || grp.CPU == nil {
		t.Fatal("no cpu block on the third tick")
	}
	c := grp.CPU
	if c.MaxCorePct == nil || *c.MaxCorePct != 97 {
		t.Errorf("maxCorePct = %v, want 97 (core 2)", c.MaxCorePct)
	}
	if c.MaxCoreDPCPct == nil || *c.MaxCoreDPCPct != 31 || c.MaxCoreInterruptPct == nil || *c.MaxCoreInterruptPct != 12 {
		t.Errorf("max DPC/interrupt = %v/%v, want 31/12", c.MaxCoreDPCPct, c.MaxCoreInterruptPct)
	}
	// The plain _Total paths still feed the machine-wide fields, as before.
	if c.DPCPct == nil || *c.DPCPct != 2 || c.InterruptPct == nil || *c.InterruptPct != 1 {
		t.Errorf("dpcPct/interruptPct = %v/%v, want 2/1 from the _Total paths", c.DPCPct, c.InterruptPct)
	}
	// No row per core is ever written.
	raw, _ := json.Marshal(grp)
	if bytes.Contains(raw, []byte(`Processor(`)) {
		t.Errorf("a per-core path leaked into the payload: %s", raw)
	}
}

func TestPKBusiestCoreAbsentWhenNoCoreReads(t *testing.T) {
	g, src := pkDiskCPU(pkCores, true)
	for i := range src.readings {
		if _, _, ok := cpuCoreCounter(src.readings[i].Path); ok {
			src.readings[i].OK = false
		}
	}
	var grp *DiskCPUGroup
	for i := 0; i < 3; i++ {
		grp = collectDiskCPU(t, g, time.Unix(int64(1000+15*i), 0))
	}
	if grp == nil || grp.CPU == nil {
		t.Fatal("the machine-wide fields must still be recorded")
	}
	if grp.CPU.MaxCorePct != nil || grp.CPU.MaxCoreDPCPct != nil || grp.CPU.MaxCoreInterruptPct != nil {
		t.Fatalf("unreadable cores must be absent, never 0: %+v", grp.CPU)
	}
}

func TestPKCPUCoreCounterParsing(t *testing.T) {
	for path, want := range map[string]string{
		`\Processor(0)\% Processor Time`:      "maxCorePct",
		`\Processor(63)\% DPC Time`:           "maxCoreDpcPct",
		`\Processor(1)\% Interrupt Time`:      "maxCoreInterruptPct",
		`\Processor(_Total)\% Processor Time`: "",
		`\Processor(0)\% Privileged Time`:     "",
		`\Processor Information(0,1)\% DPC`:   "",
	} {
		_, got, ok := cpuCoreCounter(path)
		if (want == "") == ok || got != want {
			t.Errorf("%s: got %q %v, want %q", path, got, ok, want)
		}
	}
}

// R-11: the per-processor wildcards are optional on the diskCpu query. The group is opened with the fixed paths and the
// per-core wildcards apart, and a host where \Processor(*) could not open (the source then holds only the fixed paths) still
// records the disk fields, dpcPct and interruptPct, with the per-core maxima absent. The Windows half (the source leaving a
// failed optional wildcard out) is TestDiskCPUProcessorWildcardFailureKeepsDiskAndTotals.
func TestPKDiskCPUSurvivesAProcessorWildcardThatCannotOpen(t *testing.T) {
	for _, p := range diskCPUPaths() {
		if strings.HasPrefix(p, `\Processor(*)`) {
			t.Errorf("fixed path %s is a per-processor wildcard: a failure to expand it would fail the whole group", p)
		}
	}
	saved := openDiskCPUPDH
	t.Cleanup(func() { openDiskCPUPDH = saved })
	var gotFixed, gotOptional []string
	_, fake := pkDiskCPU(pkCores, false) // what the source holds when the optional wildcards were left out
	openDiskCPUPDH = func(paths, optional []string) (diskCPUSource, error) {
		gotFixed, gotOptional = paths, optional
		return fake, nil
	}
	grp0, err := newDiskCPUGroup(GroupDeps{Cores: pkCores})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if !slices.Equal(gotFixed, diskCPUPaths()) || !slices.Equal(gotOptional, diskCPUCorePaths()) {
		t.Fatalf("opened with fixed %v optional %v", gotFixed, gotOptional)
	}
	g := grp0.(*diskCPUGroup)
	var grp *DiskCPUGroup
	for i := 0; i < 3; i++ {
		grp = collectDiskCPU(t, g, time.Unix(int64(1000+15*i), 0))
	}
	if grp == nil || grp.CPU == nil || len(grp.Disks) != 1 || grp.Disks[0].ReadMs == nil {
		t.Fatalf("disk and machine fields must survive: %+v", grp)
	}
	if grp.CPU.DPCPct == nil || *grp.CPU.DPCPct != 2 || grp.CPU.InterruptPct == nil || *grp.CPU.InterruptPct != 1 {
		t.Errorf("dpcPct/interruptPct = %v/%v, want 2/1", grp.CPU.DPCPct, grp.CPU.InterruptPct)
	}
	if grp.CPU.MaxCorePct != nil || grp.CPU.MaxCoreDPCPct != nil || grp.CPU.MaxCoreInterruptPct != nil {
		t.Errorf("per-core maxima must be absent, never 0: %+v", grp.CPU)
	}
}

// pkMemReadings are the memPressure fixture: the eleven existing paths plus, with extra, the four PK-COUNTERS ones.
func pkMemReadings(extra bool) []CounterReading {
	var out []CounterReading
	for i, p := range memPressurePaths {
		known := !slices.Contains([]string{`\Paging File(_Total)\% Usage Peak`, `\Windows Time Service\Computed Time Offset`,
			`\Windows Time Service\Clock Frequency Adjustment`, `\Windows Time Service\NTP Roundtrip Delay`}, p)
		if known || extra {
			out = append(out, memReading(p, float64(100+i)))
		}
	}
	return out
}

// BL-1152: proved by this test.
func TestBL1152_MemPressurePageFilePeakAndTimeSync(t *testing.T) {
	g := newMemPressureTestGroup(t, &memPressureFakeSource{readings: pkMemReadings(true)})
	v, err := g.Collect(time.Unix(1000, 0), 15)
	if err != nil {
		t.Fatal(err)
	}
	grp := v.(*MemPressureGroup)
	if grp.PageFileUsagePeakPct == nil || grp.TimeSync == nil || grp.TimeSync.OffsetUs == nil || grp.TimeSync.FreqAdjustPpb == nil || grp.TimeSync.RoundtripUs == nil {
		t.Fatalf("new fields missing: %+v %+v", grp, grp.TimeSync)
	}
	// A host without the Windows Time Service object (left out by the tolerant open) has no timeSync block at all.
	g = newMemPressureTestGroup(t, &memPressureFakeSource{readings: pkMemReadings(false)})
	v, _ = g.Collect(time.Unix(1000, 0), 15)
	grp = v.(*MemPressureGroup)
	raw, _ := json.Marshal(grp)
	if grp.TimeSync != nil || grp.PageFileUsagePeakPct != nil || bytes.Contains(raw, []byte("timeSync")) || bytes.Contains(raw, []byte("Peak")) {
		t.Fatalf("absent counters must be absent, never 0: %s", raw)
	}
}

func pkWASPath(pool, counter string) string { return appPoolWASPrefix + pool + `)\` + counter }

// pkHTTPSource builds the http fixture: pools queues, and with was the six APP_POOL_WAS counters of every pool plus _Total.
func pkHTTPSource(pools int, was bool) *httpFakeSource {
	src := &httpFakeSource{}
	add := func(p string, v float64) {
		src.paths = append(src.paths, p)
		src.readings = append(src.readings, CounterReading{Path: p, Value: v, OK: true})
	}
	names := []string{"_Total"}
	for i := 0; i < pools; i++ {
		names = append(names, "Pool "+strconv.Itoa(i)+" (Live)")
	}
	for _, n := range names[1:] {
		add(httpPath(n, "CurrentQueueSize"), 3)
		add(httpPath(n, "MaxQueueItemAge"), 2)
		add(httpPath(n, "RejectedRequests"), 0)
		add(httpPath(n, "ArrivalRate"), 50)
	}
	if was {
		for _, n := range names {
			for i, c := range appPoolWASCounters {
				add(pkWASPath(n, c.counter), float64(i+1))
			}
		}
	}
	return src
}

// BL-1153: proved by this test.
func TestBL1153_AppPoolWASRowsForEveryPool(t *testing.T) {
	src := pkHTTPSource(2, true)
	// Pool 1 is stopped: no queue counters at all, only WAS (a stopped pool is the reading C18 is for).
	src.readings = slices.DeleteFunc(src.readings, func(r CounterReading) bool {
		return r.Path == httpPath("Pool 1 (Live)", "CurrentQueueSize") || r.Path == httpPath("Pool 1 (Live)", "MaxQueueItemAge")
	})
	// One counter of pool 0 unreadable: absent, never 0.
	for i := range src.readings {
		if src.readings[i].Path == pkWASPath("Pool 0 (Live)", "Total Worker Process Ping Failures") {
			src.readings[i].OK = false
		}
	}
	g := newHTTPTestGroup(t, src, nil)
	v, err := g.Collect(time.Unix(1000, 0), 15)
	if err != nil {
		t.Fatal(err)
	}
	grp := v.(*HTTPGroup)
	if len(grp.Pools) != 2 || grp.Pools[0].Pool != "Pool 0 (Live)" || grp.Pools[1].Pool != "Pool 1 (Live)" {
		t.Fatalf("pools = %+v, want two rows by name (pool names with parentheses kept, _Total skipped)", grp.Pools)
	}
	p0, p1 := grp.Pools[0], grp.Pools[1]
	if p0.State == nil || *p0.State != 1 || p0.WorkerProcesses == nil || *p0.WorkerProcesses != 2 || p0.WorkerFailures == nil ||
		p0.WorkerStartupFailures == nil || p0.Recycles == nil || *p0.Recycles != 5 || p0.WorkerPingFailures != nil {
		t.Errorf("pool 0 row wrong: %+v", p0)
	}
	if p1.State == nil || p1.WorkerPingFailures == nil || *p1.WorkerPingFailures != 6 {
		t.Errorf("pool 1 row wrong: %+v", p1)
	}
	raw, _ := json.Marshal(grp)
	if bytes.Contains(raw, []byte("_Total")) {
		t.Errorf("the _Total instance became a pool row: %s", raw)
	}
	// Without the APP_POOL_WAS object the payload is what it was before: no "pools" key.
	g = newHTTPTestGroup(t, pkHTTPSource(2, false), nil)
	v, _ = g.Collect(time.Unix(1000, 0), 15)
	if raw, _ := json.Marshal(v); bytes.Contains(raw, []byte(`"pools"`)) {
		t.Fatalf("no WAS counters must mean no pools key: %s", raw)
	}
}

func TestPKAppPoolWASPathsAreInTheHTTPQuery(t *testing.T) {
	for _, c := range appPoolWASCounters {
		if !slices.Contains(httpPaths, `\APP_POOL_WAS(*)\`+c.counter) {
			t.Errorf("httpPaths lacks %s", c.counter)
		}
	}
	if pool, field, _, ok := parseHTTPPath(`\APP_POOL_WAS(A (B))\Total Application Pool Recycles`); !ok || pool != "A (B)" || field != "poolRecycles" {
		t.Errorf("parse = %q %q %v", pool, field, ok)
	}
	if _, _, _, ok := parseHTTPPath(`\APP_POOL_WAS(_Total)\Current Worker Processes`); ok {
		t.Error("_Total must not parse as a pool")
	}
}

// pkSQLGroup builds the sqlHost group over the given counter set and fixed readings for every path.
func pkSQLGroup(prefixes []string, counters []sqlHostCounter) (*sqlHostGroup, *sqlHostFakeSource) {
	paths, specs, targets := buildSQLHostTargets(prefixes, counters)
	src := &sqlHostFakeSource{}
	for i, p := range paths {
		src.readings = append(src.readings, sqlHostReading(p, float64(10+i)))
	}
	return &sqlHostGroup{src: src, engine: NewEngine(specs, 4), targets: targets, counters: counters, cores: 4}, src
}

// BL-1154: proved by this test.
func TestBL1154_SQLExtraCountersNamedInstanceBytesAndRates(t *testing.T) {
	counters := selectSQLHostCounters(Config{})
	g, src := pkSQLGroup([]string{"SQLServer:", "MSSQL$PAYROLL:"}, counters)
	want := map[string]float64{}
	for _, r := range src.readings {
		want[r.Path] = r.Value
	}
	tgt := func(prefix, object, inst, counter string) float64 {
		return want[sqlHostPath(prefix, object, inst, counter)]
	}
	collect := func(i int) *SQLHostGroup {
		v, err := g.Collect(time.Unix(int64(1000+15*i), 0), 15)
		if err != nil {
			t.Fatal(err)
		}
		return v.(*SQLHostGroup)
	}
	first := collect(0)
	if first.Instances[0].AttentionsPerSec != nil || first.Instances[0].LazyWritesPerSec != nil || first.Instances[0].LoginsPerSec != nil {
		t.Fatal("a rate was emitted before its two baselines (BL-121)")
	}
	if first.Instances[0].TempdbFreeBytes == nil {
		t.Fatal("a gauge must be emitted on the first tick")
	}
	collect(1)
	grp := collect(2)
	if len(grp.Instances) != 2 || grp.Instances[0].Instance != "MSSQLSERVER" || grp.Instances[1].Instance != "PAYROLL" {
		t.Fatalf("instances = %+v", grp.Instances)
	}
	named := grp.Instances[1]
	if named.AttentionsPerSec == nil || *named.AttentionsPerSec != tgt("MSSQL$PAYROLL:", "SQL Statistics", "", "SQL Attention rate") {
		t.Errorf("named attentions = %v", named.AttentionsPerSec)
	}
	if named.TempdbFreeBytes == nil || *named.TempdbFreeBytes != 1024*tgt("MSSQL$PAYROLL:", "Transactions", "", "Free Space in tempdb (KB)") {
		t.Errorf("tempdb free must be the KB counter times 1024: %v", named.TempdbFreeBytes)
	}
	if named.LogUsedBytes == nil || *named.LogUsedBytes != 1024*tgt("MSSQL$PAYROLL:", "Databases", "_Total", "Log File(s) Used Size (KB)") {
		t.Errorf("log used = %v", named.LogUsedBytes)
	}
	if named.PlanCachePages == nil || *named.PlanCachePages != tgt("MSSQL$PAYROLL:", "Plan Cache", "_Total", "Cache Pages") {
		t.Errorf("plan cache pages = %v", named.PlanCachePages)
	}
	for _, f := range []*float64{named.LoginsPerSec, named.LogoutsPerSec, named.LogSizeBytes, named.VersionStoreBytes,
		named.TargetServerMemoryBytes, named.TotalServerMemoryBytes, named.LazyWritesPerSec} {
		if f == nil {
			t.Fatalf("an extra counter is missing: %+v", named)
		}
	}
	// A narrowed tick list (Custom in the picker) narrows the thirteen; the extras, which the picker cannot show, stay on
	// unless named as off (R-22).
	extras := counterFields(sqlHostExtraCounters)
	if got := counterFields(selectSQLHostCounters(Config{SQL: &SQLSettings{HostCounters: []string{"userConnections"}}})); !slices.Equal(got, append([]string{"userConnections"}, extras...)) {
		t.Errorf("narrowed list read %v", got)
	}
	if got := counterFields(selectSQLHostCounters(Config{SQL: &SQLSettings{HostCounters: []string{"attentionsPerSec"}}})); !slices.Equal(got, extras) {
		t.Errorf("an extra named by itself read %v", got)
	}
	// The picker's thirteen are unchanged (the approved picker shows them; the catalog test pins them).
	if len(SQLHostCounterNames()) != 13 {
		t.Errorf("SQLHostCounterNames grew to %d", len(SQLHostCounterNames()))
	}
}

func TestPKSQLExtraCounterUnreadableIsAbsent(t *testing.T) {
	g, src := pkSQLGroup([]string{"SQLServer:"}, selectSQLHostCounters(Config{}))
	for i := range src.readings {
		if src.readings[i].Path == sqlHostPath("SQLServer:", "Transactions", "", "Version Store Size (KB)") {
			src.readings[i].OK = false
		}
	}
	v, _ := g.Collect(time.Unix(1000, 0), 15)
	raw, _ := json.Marshal(v)
	if bytes.Contains(raw, []byte("versionStoreBytes")) {
		t.Fatalf("unreadable counter written: %s", raw)
	}
}

// BL-1151: proved by this test.
func TestBL1151_HostTotalsFromTheExistingHostRead(t *testing.T) {
	src := &fakeSource{cores: 1, host: []sampler.HostSample{
		{CommittedBytes: 6 << 30, CommitLimitBytes: 8 << 30, Handles: 51000, Processes: 140, Threads: 2100},
		{CommittedBytes: 6 << 30}, // a source that does not read the new fields
	}}
	c := NewHostCollector(src, &fakeExtras{}, false)
	s, err := c.Collect(time.Unix(1000, 0))
	if err != nil {
		t.Fatal(err)
	}
	if s.MemCommitLimit == nil || *s.MemCommitLimit != 8<<30 || s.MemCommitPct == nil || *s.MemCommitPct != 75 ||
		s.SysHandles == nil || *s.SysHandles != 51000 || s.SysProcesses == nil || *s.SysProcesses != 140 || s.SysThreads == nil || *s.SysThreads != 2100 {
		t.Fatalf("host totals wrong: limit %v pct %v handles %v procs %v threads %v", s.MemCommitLimit, s.MemCommitPct, s.SysHandles, s.SysProcesses, s.SysThreads)
	}
	s, _ = c.Collect(time.Unix(1015, 0))
	raw, _ := json.Marshal(s)
	for _, k := range []string{"memCommitLimit", "memCommitPct", "sysHandles", "sysProcesses", "sysThreads"} {
		if bytes.Contains(raw, []byte(k)) {
			t.Errorf("%s written although not read: %s", k, raw)
		}
	}
}

// pkGolden is the NDJSON line the read-back chain checks. internal/server/blackbox_series_pk_test.go reads the same file
// and asserts the series keys, so the chain fake PDH values -> group payload -> NDJSON line -> series is one path.
const pkGolden = "testdata/pk_counters_sample.ndjson"

// pkSample collects every changed group over its fakes and assembles the sample the recorder would write.
func pkSample(t *testing.T) Sample {
	t.Helper()
	at := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s := Sample{Run: "pk", Seq: 1, T: at}
	host := NewHostCollector(&fakeSource{cores: 1, host: []sampler.HostSample{{CommittedBytes: 6 << 30, CommitLimitBytes: 8 << 30, Handles: 51000, Processes: 140, Threads: 2100}}}, &fakeExtras{}, false)
	hs, err := host.Collect(at)
	if err != nil {
		t.Fatal(err)
	}
	s.MemAvail, s.MemCommit, s.MemCommitLimit, s.MemCommitPct = hs.MemAvail, hs.MemCommit, hs.MemCommitLimit, hs.MemCommitPct
	s.SysHandles, s.SysProcesses, s.SysThreads = hs.SysHandles, hs.SysProcesses, hs.SysThreads

	dc, _ := pkDiskCPU(pkCores, true)
	var v any
	for i := 0; i < 3; i++ {
		if v, err = dc.Collect(at.Add(time.Duration(i-2)*15*time.Second), 15); err != nil {
			t.Fatal(err)
		}
	}
	applyGroup(&s, "diskCpu", v)
	mp := newMemPressureTestGroup(t, &memPressureFakeSource{readings: pkMemReadings(true)})
	v, _ = mp.Collect(at, 15)
	applyGroup(&s, "memPressure", v)
	hg := newHTTPTestGroup(t, pkHTTPSource(1, true), nil)
	hg.loadPoolSites = func() map[string]iisPoolSites { return nil } // never this PC's IIS configuration
	v, _ = hg.Collect(at, 15)
	applyGroup(&s, "http", v)
	sg, _ := pkSQLGroup([]string{"MSSQL$PAYROLL:"}, selectSQLHostCounters(Config{}))
	for i := 0; i < 3; i++ {
		v, _ = sg.Collect(at.Add(time.Duration(i-2)*15*time.Second), 15)
	}
	applyGroup(&s, "sqlHost", v)
	return s
}

func TestPKReadBackWriterToFileLine(t *testing.T) {
	smp := pkSample(t)
	dir := t.TempDir()
	clock := smp.T
	st, err := OpenStore(dir, StoreOptions{Name: "pk", Version: "test", Host: "pk", IntervalSeconds: 15, RunID: "pk", Now: func() time.Time { return clock }})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Append(smp, ""); err != nil {
		t.Fatal(err)
	}
	_ = st.Close("test-end")
	line, err := os.ReadFile(filepath.Clean(filepath.Join(dir, FileNameFor(smp.T)))) // the test's own temp folder
	if err != nil {
		t.Fatal(err)
	}
	var back Sample
	if err := json.Unmarshal(bytes.TrimSpace(line), &back); err != nil {
		t.Fatalf("file line is not a sample: %v", err)
	}
	for _, k := range []string{`"memCommitLimit"`, `"sysThreads"`, `"maxCorePct"`, `"maxCoreDpcPct"`, `"maxCoreInterruptPct"`, `"pageFileUsagePeakPct"`,
		`"timeSync"`, `"offsetUs"`, `"pools"`, `"poolState"`, `"poolRecycles"`, `"attentionsPerSec"`, `"tempdbFreeBytes"`, `"lazyWritesPerSec"`} {
		if !bytes.Contains(line, []byte(k)) {
			t.Errorf("file line lacks %s", k)
		}
	}
	if back.HTTP == nil || len(back.HTTP.Pools) != 1 || back.SQLHost == nil || back.SQLHost.Instances[0].TargetServerMemoryBytes == nil ||
		back.DiskCPU.CPU.MaxCorePct == nil || back.MemPressure.TimeSync.RoundtripUs == nil || back.SysProcesses == nil {
		t.Fatalf("the line did not read back into the same fields: %s", line)
	}
	if os.Getenv("PK_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(pkGolden, line, 0o600); err != nil { // #nosec G703 -- pkGolden is a fixed testdata path; written only with PK_UPDATE_GOLDEN=1
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(pkGolden)
	if err != nil {
		t.Fatalf("%v (run with PK_UPDATE_GOLDEN=1 to write it)", err)
	}
	// A Windows checkout (core.autocrlf) turns the file's line end into CRLF; the recorder writes LF.
	golden = bytes.ReplaceAll(golden, []byte("\r\n"), []byte("\n"))
	if !bytes.Equal(golden, line) {
		t.Fatalf("the writer's line differs from %s (the server read-back test reads that file):\nwant %s\ngot  %s", pkGolden, golden, line)
	}
}

// pkHandleCounts is the number of PDH counter handles PK-COUNTERS adds, by group, for a host with cores processors, pools
// app pools and sqlInstances SQL Server instances (wildcards expand per instance; _Total is an instance too).
func pkHandleCounts(cores, pools, sqlInstances int) map[string]int {
	return map[string]int{
		// % Processor Time, % DPC Time and % Interrupt Time per core (the optional wildcards never add _Total; the two _Total
		// totals stay the plain paths they were).
		"diskCpu":     3 * cores,
		"memPressure": 4, // % Usage Peak + 3 Windows Time Service counters
		"http":        len(appPoolWASCounters) * (pools + 1),
		"sqlHost":     len(sqlHostExtraCounters) * sqlInstances,
		"host":        0, // commit limit, handles, processes, threads: the GetPerformanceInfo read already made
	}
}

func TestPKHandleCountsAreStated(t *testing.T) {
	got := pkHandleCounts(8, 10, 1)
	want := map[string]int{"diskCpu": 24, "memPressure": 4, "http": 66, "sqlHost": 11, "host": 0}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %d handles, want %d", k, got[k], w)
		}
	}
	// The counted paths match the tables (a new counter must update the count above).
	if n := len(memPressurePaths) - 11; n != 4 {
		t.Errorf("memPressure gained %d paths, the count says 4", n)
	}
	if n, o := len(diskCPUPaths()), len(diskCPUCorePaths()); n != 12 || o != 3 {
		t.Errorf("diskCpu has %d fixed and %d optional path patterns, want 12 (as before) and 3 per-core wildcards", n, o)
	}
	t.Logf("added PDH handles on 8 cores, 10 pools, 1 SQL instance: %v (total %d)", got, got["diskCpu"]+got["memPressure"]+got["http"]+got["sqlHost"])
}

// Per-tick cost of the added counters over the fake PDH reader: each pair is the same group before (the counter set before
// PK-COUNTERS) and after. The native PDH format call per handle is not in these numbers (see the report).
func BenchmarkPKDiskCPU(b *testing.B) {
	for _, tc := range []struct {
		name  string
		cores bool
		n     int
	}{{"before", false, 8}, {"after8cores", true, 8}, {"after64cores", true, 64}} {
		b.Run(tc.name, func(b *testing.B) {
			g, _ := pkDiskCPU(tc.n, tc.cores)
			t0 := time.Unix(1000, 0)
			for i := 0; i < 3; i++ {
				_, _ = g.Collect(t0.Add(time.Duration(i)*15*time.Second), 15)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = g.Collect(t0.Add(time.Duration(i+3)*15*time.Second), 15)
			}
		})
	}
}

func BenchmarkPKMemPressure(b *testing.B) {
	for _, tc := range []struct {
		name  string
		extra bool
	}{{"before", false}, {"after", true}} {
		b.Run(tc.name, func(b *testing.B) {
			g, _ := newMemPressureGroup(GroupDeps{Source: &memPressureFakeSource{readings: pkMemReadings(tc.extra)}, Cores: 4})
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = g.Collect(time.Unix(int64(1000+15*i), 0), 15)
			}
		})
	}
}

func BenchmarkPKHTTPAppPoolWAS(b *testing.B) {
	for _, tc := range []struct {
		name  string
		was   bool
		pools int
	}{{"before10pools", false, 10}, {"after10pools", true, 10}, {"before60pools", false, 60}, {"after60pools", true, 60}} {
		b.Run(tc.name, func(b *testing.B) {
			g, _ := newHTTPGroup(GroupDeps{Source: pkHTTPSource(tc.pools, tc.was), Cores: 4})
			g.(*httpGroup).loadPoolSites = func() map[string]iisPoolSites { return nil }
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = g.Collect(time.Unix(int64(1000+15*i), 0), 15)
			}
		})
	}
}

func BenchmarkPKSQLHost(b *testing.B) {
	for _, tc := range []struct {
		name     string
		counters []sqlHostCounter
	}{{"before13", sqlHostCounters}, {"after24", selectSQLHostCounters(Config{})}} {
		b.Run(tc.name, func(b *testing.B) {
			g, _ := pkSQLGroup([]string{"SQLServer:"}, tc.counters)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_, _ = g.Collect(time.Unix(int64(1000+15*i), 0), 15)
			}
		})
	}
}

func BenchmarkPKHostTotals(b *testing.B) {
	for _, tc := range []struct {
		name string
		hs   sampler.HostSample
	}{{"before", sampler.HostSample{CommittedBytes: 6 << 30}}, {"after", sampler.HostSample{CommittedBytes: 6 << 30, CommitLimitBytes: 8 << 30, Handles: 51000, Processes: 140, Threads: 2100}}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				var s Sample
				hostTotals(&s, tc.hs)
			}
		})
	}
}
