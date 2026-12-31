package server

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
)

func u64(v uint64) *uint64 { return &v }

func TestIISQueueCounterSeries(t *testing.T) {
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	samples := []blackbox.Sample{
		{T: start, HTTP: &blackbox.HTTPGroup{Queues: []blackbox.HTTPQueue{{Pool: "api", CurrentQueueSize: f64(2)}}}},
		{T: start.Add(30 * time.Second), HTTP: &blackbox.HTTPGroup{
			ApplicationQueueRequests: f64(0), BlockedAsyncIORequests: f64(5), BlockedAsyncIORequestsPerSec: f64(2.5),
		}},
	}
	for i := 0; i < 45; i++ {
		samples[0].HTTP.Queues = append(samples[0].HTTP.Queues, blackbox.HTTPQueue{Pool: fmt.Sprintf("A%02d", i), CurrentQueueSize: f64(1)})
	}
	m := blackbox.Manifest{IntervalSeconds: 30}
	before := buildBBSeries(m, samples[:1], blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	after := buildBBSeries(m, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	for i, tc := range []struct {
		key, unit, label string
		value            float64
	}{
		{"http.applicationQueueRequests", "count", "Requests waiting in ASP.NET application queues", 0},
		{"http.blockedAsyncIORequests", "count", "IIS requests currently blocked by bandwidth limits", 5},
		{"http.blockedAsyncIORequestsPerSec", "perSec", "IIS requests blocked by bandwidth limits per second", 2.5},
	} {
		if lineOf(before, tc.key) != nil {
			t.Errorf("old recording contains %s", tc.key)
		}
		line := lineOf(after, tc.key)
		if line == nil || line.Group != "http" || line.Unit != tc.unit || !strings.HasPrefix(line.Label, tc.label) || len(line.Points) != 1 || line.Points[0][1] != tc.value {
			t.Errorf("%s: unexpected series row %+v", tc.key, line)
		}
		if after.Lines[i].Key != tc.key {
			t.Errorf("line %d is %s, want aggregate %s before pool rows", i, after.Lines[i].Key, tc.key)
		}
	}
	// A zero here is normal in Integrated pipeline mode: the label must say so in plain words.
	if line := lineOf(after, "http.applicationQueueRequests"); line == nil || !strings.Contains(line.Label, "0 is normal in Integrated pipeline mode") {
		t.Errorf("application queue label does not explain zero: %+v", line)
	}
}

// The processor speed counter (% Processor Performance) is a percent line in the diskCpu group with a plain label for the MCP and the
// CLI, keeps a boost above 100, and is simply absent from a recording made before it existed or on a host without the counter.
func TestProcessorSpeedSeries(t *testing.T) {
	start := time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	m := blackbox.Manifest{IntervalSeconds: 30}
	old := []blackbox.Sample{{T: start, DiskCPU: &blackbox.DiskCPUGroup{CPU: &blackbox.CPUSplit{UtilityPct: f64(80)}}}}
	now := []blackbox.Sample{
		{T: start, DiskCPU: &blackbox.DiskCPUGroup{CPU: &blackbox.CPUSplit{UtilityPct: f64(80), PerfPct: f64(61.5)}}},
		{T: start.Add(30 * time.Second), DiskCPU: &blackbox.DiskCPUGroup{CPU: &blackbox.CPUSplit{UtilityPct: f64(80), PerfPct: f64(137.5)}}},
	}
	if l := lineOf(buildBBSeries(m, old, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2), "diskCpu.cpu.perfPct"); l != nil {
		t.Errorf("a recording without the counter has a line: %+v", l)
	}
	l := lineOf(buildBBSeries(m, now, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 1), "diskCpu.cpu.perfPct")
	if l == nil || l.Group != "diskCpu" || l.Unit != "pct" || !strings.Contains(l.Label, "% Processor Performance") ||
		!strings.Contains(l.Label, "slower than normal") || len(l.Points) != 1 {
		t.Fatalf("unexpected row %+v", l)
	}
	if hi := l.Points[0][3]; hi != 137.5 {
		t.Errorf("highest = %v, want 137.5: a boost is never capped at 100", hi)
	}
	if lo := l.Points[0][2]; lo != 61.5 {
		t.Errorf("lowest = %v, want 61.5", lo)
	}
}

// The all-disks-together latencies are their own lines next to the per-disk ones (never a disk named "_Total" or "total"), in
// milliseconds, with a plain label; a recording made before them, or a host without the aggregate, simply has no such line.
func TestAllDisksTotalSeries(t *testing.T) {
	start := time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	m := blackbox.Manifest{IntervalSeconds: 30}
	disks := []blackbox.DiskSplit{{Name: "0 C:", ReadMs: f64(1), WriteMs: f64(2)}, {Name: "1 D:", ReadMs: f64(30), WriteMs: f64(40)}}
	old := []blackbox.Sample{{T: start, DiskCPU: &blackbox.DiskCPUGroup{Disks: disks}}}
	now := []blackbox.Sample{{T: start, DiskCPU: &blackbox.DiskCPUGroup{Disks: disks, Total: &blackbox.DiskTotal{ReadMs: f64(15.5), WriteMs: f64(21)}}}}
	before := buildBBSeries(m, old, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 1)
	after := buildBBSeries(m, now, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 1)
	for _, k := range []string{"diskCpu.total.readMs", "diskCpu.total.writeMs"} {
		if l := lineOf(before, k); l != nil {
			t.Errorf("a recording without the total has %s", k)
		}
	}
	for _, tc := range []struct {
		key, label string
		v          float64
	}{{"diskCpu.total.readMs", "All disks together: average time to read", 15.5}, {"diskCpu.total.writeMs", "All disks together: average time to write", 21}} {
		l := lineOf(after, tc.key)
		if l == nil || l.Group != "diskCpu" || l.Unit != "ms" || !strings.HasPrefix(l.Label, tc.label) || len(l.Points) != 1 || l.Points[0][1] != tc.v {
			t.Errorf("%s: unexpected row %+v", tc.key, l)
		}
	}
	// The per-disk lines are unchanged, and the aggregate is not one of them.
	for _, k := range []string{"diskCpu.0 C:.readMs", "diskCpu.1 D:.readMs", "diskCpu.0 C:.writeMs", "diskCpu.1 D:.writeMs"} {
		if a, b := lineOf(before, k), lineOf(after, k); a == nil || b == nil || a.Points[0] != b.Points[0] {
			t.Errorf("per-disk line %s changed: %+v then %+v", k, a, b)
		}
	}
	for _, l := range after.Lines {
		if strings.Contains(l.Key, "_Total") {
			t.Errorf("a line is named after the aggregate: %s", l.Key)
		}
	}
}

// fullSample carries a reading in every group the recorder can write.
func fullSample(t time.Time, i int) blackbox.Sample {
	x := float64(i)
	return blackbox.Sample{
		V: 1, Run: "r1", Seq: uint64(i + 1), T: t,
		CPU: f64(10 + x), MemAvail: u64(1 << 30), MemCommit: u64(2 << 30), DiskQueue: f64(1), DiskMs: f64(5), DiskFreePct: f64(40),
		NetIn: u64(uint64(1000 * (i + 1))), NetOut: u64(uint64(500 * (i + 1))),
		Procs:       []blackbox.ProcRow{{PID: 4, Name: "sqlservr", CPUPct: f64(30 + x), WS: u64(1 << 29), Private: u64(1 << 28)}, {PID: 9, Name: "w3wp", CPUPct: f64(2)}},
		HTTP:        &blackbox.HTTPGroup{Queues: []blackbox.HTTPQueue{{Pool: "api", CurrentQueueSize: f64(3), ArrivalRate: f64(20)}}},
		IIS:         &blackbox.IISGroup{Workers: []blackbox.IISWorker{{Pool: "api", PID: 9, ActiveRequests: f64(4), PingLatencyMs: f64(12)}}},
		DiskCPU:     &blackbox.DiskCPUGroup{Total: &blackbox.DiskTotal{ReadMs: f64(2.5), WriteMs: f64(4)}, Disks: []blackbox.DiskSplit{{Name: "C:", ReadMs: f64(2), WriteMs: f64(3)}}, CPU: &blackbox.CPUSplit{QueueLength: f64(1), DPCPct: f64(0.5), UtilityPct: f64(83), PerfPct: f64(137.5)}},
		SQLHost:     &blackbox.SQLHostGroup{Instances: []blackbox.SQLHostInstance{{Instance: "SQLEXPRESS", BatchRequestsPerSec: f64(100), PageLifeExpectancy: f64(900)}}},
		CLR:         &blackbox.CLRGroup{Targets: []blackbox.CLRTarget{{Target: "w3wp", Gen0Bytes: u64(1000), PctTimeInGC: f64(2)}}},
		Proc10:      &blackbox.Proc10Group{Targets: []blackbox.Proc10Target{{Target: "w3wp", CPUPct: f64(3), WorkingSet: u64(5000)}}},
		ProcIO:      &blackbox.ProcIOGroup{Targets: []blackbox.ProcIOTarget{{Target: "w3wp", IOReadBytesPerSec: f64(10)}}},
		Events:      &blackbox.EventsGroup{Events: []blackbox.EventEntry{{Channel: 1, EventID: 41, Level: 1, Count: 2, T: t}}},
		TCP:         &blackbox.TCPGroup{RetransmitsPerSec: f64(1), States: []blackbox.TCPStateCount{{State: 5, Count: 12}, {State: 11, Count: 3}}},
		ASPNET:      &blackbox.ASPNETGroup{RequestsQueued: f64(0), RequestWaitTimeMs: f64(8)},
		MemPressure: &blackbox.MemPressureGroup{HardFaultsPerSec: f64(2), PoolPagedBytes: u64(4096)},
		VM:          &blackbox.VMGroup{StealPct: f64(0.1)},
		Volumes:     []blackbox.VolumeFree{{D: "C", P: 40, F: 50 << 30}},
		Dumps:       &blackbox.DumpsGroup{Dumps: []blackbox.DumpEntry{{Name: "w3wp.dmp", Size: 10, MTime: t}}},
		IISLog: &blackbox.IISLogGroup{CoverSec: 30, Sites: []blackbox.IISLogSite{{
			Name: "W3SVC1", SiteName: "Default Web Site",
			IISLogCounts: &blackbox.IISLogCounts{Requests: 120, Status5xx: 2},
			IISLogTimes:  &blackbox.IISLogTimes{Timed: 120, P95Ms: 90, MaxMs: 2500, Over1s: 3},
		}}},
		NetCore:       &blackbox.NetCoreGroup{Rows: []blackbox.NetCoreRow{{Name: "api", PID: 1, Threads: f64(4)}}},
		IISSites:      &blackbox.IISSitesGroup{Rows: []blackbox.IISSiteRow{{Name: "Default Web Site", CurrentConnections: f64(1)}}},
		HTTPErr:       &blackbox.HTTPErrGroup{Lines: 2, Status: 1, Reasons: map[string]int{"AppOffline": 1}},
		RedisLog:      &blackbox.DBLogGroup{Lines: 1},
		MongoLog:      &blackbox.DBLogGroup{Errors: 1},
		SaltLog:       &blackbox.SaltLogGroup{Lines: 1},
		Services:      &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{{Name: "W3SVC", State: 4, Restarts: 1}}},
		ExtraCounters: &blackbox.ExtraCountersGroup{Values: map[string]float64{"c1": 1}},
		Redis:         &blackbox.RedisGroup{State: "ok", Numbers: map[string]float64{"connected_clients": 3}},
		Mongo:         &blackbox.MongoGroup{State: "ok", Numbers: map[string]float64{"connCurrent": 4}},
		MongoOps:      &blackbox.MongoOpsGroup{State: "ok", SlowCount: 2, SlowMaxMs: 900},
		Missing:       []string{"clr: slow"},
	}
}

func TestSeriesChartsEveryGroupAndNeverInventsValues(t *testing.T) {
	start := time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC)
	var samples []blackbox.Sample
	for i := 0; i < 20; i++ {
		samples = append(samples, fullSample(start.Add(time.Duration(i)*30*time.Second), i))
	}
	win := bbWindow{Start: start, End: start.Add(15 * time.Minute)}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 60)
	have := map[string]bool{}
	for _, l := range ans.Lines {
		have[l.Key] = true
		if len(l.Points) == 0 {
			t.Fatalf("%s has no points", l.Key)
		}
	}
	for _, k := range []string{
		"cpu", "memAvail", "memCommit", "diskQueue", "diskMs", "diskFreePct", "netInBps", "netOutBps",
		"http.api.currentQueueSize", "iis.api.pingLatencyMs", "diskCpu.C:.readMs", "diskCpu.cpu.dpcPct", "diskCpu.cpu.utilityPct", "diskCpu.cpu.perfPct", "diskCpu.total.readMs", "diskCpu.total.writeMs",
		"sqlHost.SQLEXPRESS.batchRequestsPerSec", "clr.w3wp.gen0Bytes", "proc10.w3wp.workingSet", "procIO.w3wp.ioReadBytesPerSec",
		"volumes.C.p", "volumes.C.f", "tcp.retransmitsPerSec", "tcp.states.established", "tcp.states.time-wait", "aspnet.requestWaitTimeMs",
		"memPressure.hardFaultsPerSec", "vm.stealPct", "services.W3SVC.state", "httpErr.status503", "httpErr.reasons.AppOffline", "services.W3SVC.restarts", "events.level1", "extraCounters.values.c1",
		"redis.numbers.connected_clients", "mongo.numbers.connCurrent", "mongoOps.slowCount", "mongoOps.slowMaxMs",
		"iisLog.W3SVC1.requests", "iisLog.W3SVC1.status5xx", "iisLog.W3SVC1.p95Ms", "iisLog.W3SVC1.maxMs", "iisLog.coverSec",
	} {
		if !have[k] {
			t.Errorf("no series %q; have %v", k, keysOf(ans.Lines))
		}
	}
	for k := range have {
		if strings.HasPrefix(k, "netIn.") || k == "netIn" || k == "seq" || strings.HasSuffix(k, ".pid") {
			t.Errorf("identity or cumulative counter charted as a series: %s", k)
		}
	}
	if len(ans.Groups) != len(bbSeriesGroups) {
		t.Fatalf("groups = %d", len(ans.Groups))
	}
	for _, g := range ans.Groups {
		if g.Group == "clr" && g.Slow != 20 {
			t.Errorf("clr slow = %d", g.Slow)
		}
		if g.Read != 20 {
			t.Errorf("%s read = %d", g.Group, g.Read)
		}
	}
	if len(ans.Processes) != 2 || ans.Processes[0].Name != "sqlservr" || len(ans.Processes[0].WS) == 0 {
		t.Fatalf("processes = %+v", ans.Processes)
	}
	if len(ans.Dumps) != 1 || len(ans.EventIDs) != 1 || ans.EventIDs[0].Count != 40 {
		t.Fatalf("dumps %+v events %+v", ans.Dumps, ans.EventIDs)
	}
	// 1000 bytes more every 30 s is a rate of 33.3 bytes per second.
	for _, l := range ans.Lines {
		if l.Key == "netInBps" && (l.Points[0][1] < 33 || l.Points[0][1] > 34) {
			t.Fatalf("netIn rate = %v", l.Points[0])
		}
	}
}

func TestSeriesLeavesAHoleWhereNothingWasRead(t *testing.T) {
	start := time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC)
	a, b := fullSample(start, 0), fullSample(start.Add(10*time.Minute), 1)
	a.Run, b.Run = "r1", "r2"
	b.CPU = nil
	win := bbWindow{Start: start, End: start.Add(15 * time.Minute)}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, []blackbox.Sample{a, b}, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 15)
	for _, l := range ans.Lines {
		if l.Key == "cpu" && len(l.Points) != 1 {
			t.Fatalf("a missing reading was drawn as a value: %+v", l.Points)
		}
		if l.Key == "netInBps" {
			t.Fatalf("a rate was made across a restart: %+v", l.Points)
		}
	}
	if len(ans.Gaps) != 1 || ans.Gaps[0].Seconds != 600 {
		t.Fatalf("gaps = %+v", ans.Gaps)
	}
}

func keysOf(ls []bbSeriesLine) []string {
	out := make([]string, 0, len(ls))
	for _, l := range ls {
		out = append(out, l.Key)
	}
	return out
}

func TestBBSeriesUnitMsNeedsCapitalMs(t *testing.T) {
	for key, want := range map[string]string{"host.diskMs": "ms", "sqlHost.lockWaitTimeMs": "ms", "iis.items": "count", "mongo.repl.lagSec": "sec", "mongo.uptimeSec": "sec", "x.queueItems": "count"} {
		if got := bbSeriesUnit(key); got != want {
			t.Errorf("bbSeriesUnit(%q) = %q, want %q", key, got, want)
		}
	}
}

// The charts view's log scale hides a 0 and says how many it hid, so the server must keep a real 0 as a point
// (a 0 is a reading) and leave out only what was not read.
func TestSeriesKeepsARealZeroAndLeavesOutWhatWasNotRead(t *testing.T) {
	start := time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC)
	samples := []blackbox.Sample{
		{V: 1, Run: "r1", Seq: 1, T: start, CPU: f64(0), DiskQueue: f64(0)},
		{V: 1, Run: "r1", Seq: 2, T: start.Add(30 * time.Second), CPU: f64(5)},
	}
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	byKey := map[string]bbSeriesLine{}
	for _, l := range ans.Lines {
		byKey[l.Key] = l
	}
	if cpu := byKey["cpu"]; len(cpu.Points) != 2 || cpu.Points[0][1] != 0 {
		t.Fatalf("cpu points = %v, want a 0 then a 5", cpu.Points)
	}
	if dq := byKey["diskQueue"]; len(dq.Points) != 1 || dq.Points[0][1] != 0 {
		t.Fatalf("diskQueue points = %v, want one 0 and no point where it was not read", dq.Points)
	}
}

// BL-146: a count of what a sum covered is not drawn as a line, and the fields whose name hides their unit get the right one.
// A sample whose group covered only part of what it sums is counted as partial for that group.
func TestSeriesUnitsSkipsAndPartialCover(t *testing.T) {
	start := time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC)
	s := fullSample(start, 0)
	s.TCP.OutboundQueue = f64(2)
	s.TCP.OutboundQueueInterfaces = 3
	s.TCP.DiscardedPerSec, s.TCP.DiscardedInterfaces = f64(1), 3
	s.TCP.OutErrorsPerSec, s.TCP.OutErrorsInterfaces = f64(0), 3
	s.TCP.OutboundQueuePartial = true
	s.Events.Truncated = true
	s.Dumps.Truncated = true
	s.SQLHost.Instances[0].PageLifeExpectancy = f64(900)
	s2 := fullSample(start.Add(30*time.Second), 1)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, []blackbox.Sample{s, s2}, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	units := map[string]string{}
	for _, l := range ans.Lines {
		units[l.Key] = l.Unit
	}
	for _, k := range []string{"tcp.outboundQueueInterfaces", "tcp.discardedInterfaces", "tcp.outErrorsInterfaces"} {
		if _, ok := units[k]; ok {
			t.Fatalf("%s, an adapter count, is charted as a measurement", k)
		}
	}
	for k, want := range map[string]string{
		"clr.w3wp.pctTimeInGC": "pct", "sqlHost.SQLEXPRESS.pageLifeExpectancy": "sec", "tcp.outboundQueue": "count", "cpu": "pct",
	} {
		if units[k] != want {
			t.Errorf("%s unit = %q, want %q", k, units[k], want)
		}
	}
	for _, c := range ans.Groups {
		// a truncated events list (delayed) and a truncated dump list are not partial totals
		if (c.Group == "events" || c.Group == "dumps") && c.Partial != 0 {
			t.Fatalf("%s cover = %+v, want none partial", c.Group, c)
		}
		if c.Group == "tcp" && (c.Read != 2 || c.Partial != 1) {
			t.Fatalf("tcp cover = %+v, want 2 read and 1 partial", c)
		}
		if c.Group == "sqlHost" && c.Partial != 0 {
			t.Fatalf("sqlHost cover = %+v, want none partial", c)
		}
	}
	if bbSeriesUnit("http.api.maxQueueItemAge") != "ms" || bbSeriesUnit("proc10.w3wp.elapsedSec") != "sec" {
		t.Fatal("maxQueueItemAge or elapsedSec unit is wrong")
	}
}

// The demo recording can carry crash dumps, Windows events and recorder notes, so the "What happened" view has
// something to show. The series answer must carry them as the view expects: dumps by file name only, events as
// counts per ID, notes with their kind.
func TestDemoRecordingCarriesWhatHappened(t *testing.T) {
	start := time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC)
	end := start.Add(30 * time.Minute)
	mt := start.Add(10 * time.Minute)
	bb := simRec{
		Name: "x", Start: start, End: end, Now: end,
		Dumps:     []blackbox.DumpEntry{{Name: "old.dmp", Size: 10, MTime: start.Add(-30 * 24 * time.Hour), Target: "w3wp.exe"}, {Name: "w3wp.dmp", Size: 10, MTime: mt, Target: "w3wp.exe"}},
		WinEvents: []blackbox.EventEntry{{Channel: 1, EventID: 41, Level: 1, Count: 1, T: mt}, {Channel: 2, EventID: 1000, Level: 2, Count: 2, T: mt.Add(time.Minute)}},
		Markers:   []blackbox.Event{{T: mt, Kind: blackbox.EventRestart, Detail: "after-crash"}},
	}.build()
	var samples []blackbox.Sample
	for _, data := range bb.files {
		for _, line := range strings.Split(string(data), "\n") {
			if line == "" {
				continue
			}
			var s blackbox.Sample
			if err := json.Unmarshal([]byte(line), &s); err != nil {
				t.Fatal(err)
			}
			samples = append(samples, s)
		}
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i].T.Before(samples[j].T) })
	ans := buildBBSeries(bb.man, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, bbWindow{Start: start, End: end}, 60)
	// the folder list rides on every sample, the old dump too; only the one written inside the window is answered
	if len(ans.Dumps) != 1 || ans.Dumps[0].Name != "w3wp.dmp" || ans.Dumps[0].Target != "w3wp.exe" {
		t.Fatalf("dumps = %+v", ans.Dumps)
	}
	if len(ans.EventIDs) != 2 || ans.EventIDs[0].EventID+ans.EventIDs[1].EventID != 1041 {
		t.Fatalf("eventIds = %+v", ans.EventIDs)
	}
	if len(ans.Markers) != 1 || ans.Markers[0].Kind != "restart" || ans.Markers[0].Detail != "after-crash" {
		t.Fatalf("markers = %+v", ans.Markers)
	}
	// the per-level count lines the view draws as dots
	have := map[string]bool{}
	for _, l := range ans.Lines {
		have[l.Key] = true
	}
	if !have["events.level1"] || !have["events.level2"] {
		t.Fatalf("event level lines missing: %v", have)
	}
	// nothing a person's folder could leak: the dump list carries a file name and a program name, never a path
	b, _ := json.Marshal(ans.Dumps)
	if strings.ContainsAny(string(b), `\/`) {
		t.Fatalf("a dump entry carries a path: %s", b)
	}
}

// BL-113: the VMware balloon is charted in bytes, and a host that is not a VMware
// guest (no vm group, nothing in Missing) leaves no cover for the chart note.
func TestSeriesVMBalloon(t *testing.T) {
	start := time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	man := blackbox.Manifest{IntervalSeconds: 30}
	cover := func(ans bbSeriesAnswer) bbSeriesGroupCover {
		for _, g := range ans.Groups {
			if g.Group == "vm" {
				return g
			}
		}
		t.Fatal("no vm group cover")
		return bbSeriesGroupCover{}
	}

	withVM := []blackbox.Sample{
		{V: 1, Run: "r1", Seq: 1, T: start, CPU: f64(1), VM: &blackbox.VMGroup{BalloonBytes: u64(536870912)}},
		{V: 1, Run: "r1", Seq: 2, T: start.Add(30 * time.Second), CPU: f64(1), VM: &blackbox.VMGroup{BalloonBytes: u64(0)}},
	}
	ans := buildBBSeries(man, withVM, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	var line *bbSeriesLine
	for i := range ans.Lines {
		if ans.Lines[i].Key == "vm.balloonBytes" {
			line = &ans.Lines[i]
		}
	}
	if line == nil {
		t.Fatalf("no vm.balloonBytes series; have %v", keysOf(ans.Lines))
	}
	if line.Unit != "bytes" {
		t.Errorf("unit = %q, want bytes", line.Unit)
	}
	if len(line.Points) != 2 || line.Points[0][1] != 536870912 || line.Points[1][1] != 0 {
		t.Errorf("points = %v, want 536870912 then a real 0", line.Points)
	}
	if c := cover(ans); c.Read != 2 || c.Missing != 0 {
		t.Errorf("vm cover = %+v, want read 2 missing 0", c)
	}

	// Not a VMware guest: no vm in the sample and no Missing entry.
	without := []blackbox.Sample{
		{V: 1, Run: "r1", Seq: 1, T: start, CPU: f64(1)},
		{V: 1, Run: "r1", Seq: 2, T: start.Add(30 * time.Second), CPU: f64(1)},
	}
	ans = buildBBSeries(man, without, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	if c := cover(ans); c.Read != 0 || c.Missing != 0 || c.Slow != 0 || c.Busy != 0 || c.Partial != 0 {
		t.Errorf("vm cover = %+v, want read 0, missing 0 (no chart note)", c)
	}
	for _, l := range ans.Lines {
		if strings.HasPrefix(l.Key, "vm.") {
			t.Errorf("series %s drawn without a reading", l.Key)
		}
	}
}

// hostMissing is fullSample as the recorder writes it when the host read ran over its budget (RV-BB-1): the group readings are
// there, every host reading (CPU, memory, disk, network, processes) is absent, and Missing says why.
func hostMissing(t time.Time, i int, why string) blackbox.Sample {
	s := fullSample(t, i)
	s.CPU, s.MemAvail, s.MemCommit, s.DiskQueue, s.DiskMs, s.DiskFreePct, s.NetIn, s.NetOut, s.Procs = nil, nil, nil, nil, nil, nil, nil, nil, nil
	s.Missing = []string{"host: " + why}
	return s
}

// W-04 / RV-BB-1: a sample whose host read was slow still carries the group readings, but its CPU is not read, so it is not a
// zero. The host lines must break across the run (the chart joins two points of one line unless the answer says there is a hole),
// the group lines must carry on, and nothing is drawn as 0.
func TestSeriesPartialHostSampleIsAGapNotZeroCPU(t *testing.T) {
	start := time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC)
	at := func(i int) time.Time { return start.Add(time.Duration(i) * 30 * time.Second) }
	samples := []blackbox.Sample{fullSample(at(0), 0), hostMissing(at(1), 1, "slow"), hostMissing(at(2), 2, "busy"), fullSample(at(3), 3)}
	win := bbWindow{Start: start, End: start.Add(2 * time.Minute)}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
	byKey := map[string]bbSeriesLine{}
	for _, l := range ans.Lines {
		byKey[l.Key] = l
	}
	cpu := byKey["cpu"]
	if len(cpu.Points) != 2 {
		t.Fatalf("cpu has %d points, want 2 (only the two samples that read the host): %v", len(cpu.Points), cpu.Points)
	}
	for _, p := range cpu.Points {
		if p[1] == 0 {
			t.Fatalf("a missing host reading was drawn as 0 CPU: %v", cpu.Points)
		}
	}
	if got := len(byKey["tcp.retransmitsPerSec"].Points); got != 4 {
		t.Fatalf("a group line lost points because the host read was slow: %d of 4", got)
	}
	if len(ans.HostBreaks) != 1 || !ans.HostBreaks[0].From.Equal(at(0)) || !ans.HostBreaks[0].To.Equal(at(3)) {
		t.Fatalf("hostBreaks = %+v, want one from the last host reading to the next", ans.HostBreaks)
	}
	if len(ans.Gaps) != 0 {
		t.Fatalf("a slow host read must not make the whole sample a gap: %+v", ans.Gaps)
	}
}

func TestBlackboxSeriesReturnsStoredThrottleMarkersAndBusyCoverage(t *testing.T) {
	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	store, err := blackbox.OpenStore(dir, blackbox.StoreOptions{
		Name: "box", RunID: "r1", IntervalSeconds: 15, Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Append(blackbox.Sample{Run: "r1", Seq: 1, T: now, Missing: []string{"events: busy"}}, ""); err != nil {
		t.Fatal(err)
	}
	details := map[string]bool{"still-running:events": false, "read-cap:events": false}
	for detail := range details {
		store.Event(blackbox.EventThrottled, detail)
	}
	if err := store.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	m, err := blackbox.ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	win := bbWindow{Start: now.Add(-time.Second), End: now.Add(time.Second)}
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
	samples, report, err := blackbox.ReadSamples(t.Context(), src, m, win.Start, win.End)
	if err != nil || len(samples) != 1 {
		t.Fatalf("read %d samples: %v, report %+v, files %+v", len(samples), err, report, m.Files)
	}
	ans := buildBBSeries(m, samples, report, blackbox.StateInfo{}, win, 15)
	for _, mark := range ans.Markers {
		if mark.Kind == blackbox.EventThrottled {
			if found, want := details[mark.Detail]; !want || found || !mark.T.Equal(now) {
				t.Fatalf("unexpected throttled marker %+v", mark)
			}
			details[mark.Detail] = true
		}
	}
	for detail, found := range details {
		if !found {
			t.Fatalf("throttled marker %q absent from series: %+v", detail, ans.Markers)
		}
	}
	for _, group := range ans.Groups {
		if group.Group == "events" && group.Busy == 1 && group.Read == 0 {
			return
		}
	}
	t.Fatalf("events busy sample absent from group coverage: %+v", ans.Groups)
}

// A recorded line with provider codes reaches the series answer's eventProviders with the provider's name and meaning, and the same event
// id from two providers stays two rows there. An older line without a provider reads as not recorded.
func TestSeriesEventIDsCarryProviderAndMeaning(t *testing.T) {
	ans := seriesWithProviders(t)
	if len(ans.EventProviders) != 4 {
		t.Fatalf("eventProviders = %+v", ans.EventProviders)
	}
	storvsc := uint8(64)
	reset := ans.EventProviders[0]
	if reset.Provider != storvsc || reset.ProviderName != "storvsc" || reset.Count != 5 || !strings.Contains(reset.Meaning, "reset") {
		t.Fatalf("storvsc row = %+v", reset)
	}
	var timeSvc, old *bbSeriesEventID
	for i := range ans.EventProviders {
		switch e := &ans.EventProviders[i]; {
		case e.Provider == 17:
			timeSvc = e
		case e.Provider == 0 && e.EventID == 41:
			old = e
		}
	}
	if timeSvc == nil || timeSvc.ProviderName != "Microsoft-Windows-Time-Service" || timeSvc.Meaning == reset.Meaning {
		t.Fatalf("time service row = %+v", timeSvc)
	}
	if old == nil || old.ProviderName != "" || old.Meaning != "" {
		t.Fatalf("older row = %+v", old)
	}
	b, _ := json.Marshal(old)
	if strings.Contains(string(b), "provider") {
		t.Fatalf("an older row carries a provider: %s", b)
	}
}

// R-01: the web table keys a row on channel, event id and level (web/src/lib/blackboxHappened.ts). eventIds must keep those three unique
// even when two providers log one id (storvsc 129 and Time-Service 129) and when an older line without a provider meets a newer one with
// it, and the merged row keeps the whole count, so the storage-reset row is never lost.
func TestSeriesEventIDsKeepTheWebKeyUnique(t *testing.T) {
	ans := seriesWithProviders(t)
	seen := map[string]bool{}
	for _, e := range ans.EventIDs {
		key := fmt.Sprintf("%d:%d:%d", e.Channel, e.EventID, e.Level)
		if seen[key] {
			t.Fatalf("eventIds repeats the web key %s: %+v", key, ans.EventIDs)
		}
		seen[key] = true
		if e.Provider != 0 || e.ProviderName != "" || e.Meaning != "" {
			t.Fatalf("a merged row carries a provider: %+v", e)
		}
	}
	want := map[string]uint32{"1:129:3": 6, "1:41:1": 3}
	if len(ans.EventIDs) != len(want) {
		t.Fatalf("eventIds = %+v", ans.EventIDs)
	}
	for _, e := range ans.EventIDs {
		if k := fmt.Sprintf("%d:%d:%d", e.Channel, e.EventID, e.Level); want[k] != e.Count {
			t.Fatalf("%s count = %d, want %d", k, e.Count, want[k])
		}
	}
}

// Each event row says when it was first and last seen in the window, from the pass that counts it. The merged row of the web table
// spans its providers; the row key (channel, event id, level) is unchanged. A row with no recorded time carries no times.
func TestSeriesEventRowsCarryTheirFirstAndLastTime(t *testing.T) {
	ans := seriesWithProviders(t)
	at := func(sec int) time.Time { return time.Date(2026, 12, 1, 8, 0, sec, 0, time.UTC) }
	times := func(e bbSeriesEventID, first, last time.Time) {
		t.Helper()
		if e.FirstAt == nil || e.LastAt == nil || !e.FirstAt.Equal(first) || !e.LastAt.Equal(last) {
			t.Errorf("event %d (provider %d): first %v last %v, want %s to %s", e.EventID, e.Provider, e.FirstAt, e.LastAt, first.Format(time.TimeOnly), last.Format(time.TimeOnly))
		}
	}
	found := 0
	for _, e := range ans.EventIDs {
		if e.EventID == 41 { // an older line at 08:00:20 and a newer one at 08:00:50, merged
			times(e, at(20), at(50))
			found++
		}
	}
	for _, e := range ans.EventProviders {
		switch {
		case e.EventID == 41 && e.Provider == 0:
			times(e, at(20), at(20))
			found++
		case e.EventID == 41:
			times(e, at(50), at(50))
			found++
		case e.Provider == 64:
			times(e, at(10), at(10))
			found++
		}
	}
	if found != 4 {
		t.Fatalf("%d of 4 rows found: %+v %+v", found, ans.EventIDs, ans.EventProviders)
	}
	b, err := json.Marshal(ans.EventIDs)
	if err != nil || !strings.Contains(string(b), `"firstAt":"2026-12-01T08:00:20Z"`) || !strings.Contains(string(b), `"lastAt":"2026-12-01T08:00:50Z"`) {
		t.Fatalf("eventIds JSON = %s (%v)", b, err)
	}
	// A count the recorder wrote with no time: the row stays, with no times.
	none := buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, []blackbox.Sample{{T: at(15), Events: &blackbox.EventsGroup{Events: []blackbox.EventEntry{{Channel: 1, EventID: 7, Level: 2, Count: 3}}}}},
		blackbox.ReadReport{}, blackbox.StateInfo{}, bbWindow{Start: at(0), End: at(0).Add(10 * time.Minute)}, 60)
	if len(none.EventIDs) != 1 || none.EventIDs[0].Count != 3 || none.EventIDs[0].FirstAt != nil || none.EventIDs[0].LastAt != nil {
		t.Fatalf("a row with no time = %+v", none.EventIDs)
	}
}

// seriesWithProviders reads storvsc 129 and Time-Service 129 in one sample, and Kernel-Power 41 once without a provider (an older
// line) and once with it (a newer line), all inside one window.
func seriesWithProviders(t *testing.T) bbSeriesAnswer {
	t.Helper()
	start := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	kp := blackbox.EventProviderCode("Microsoft-Windows-Kernel-Power")
	if kp == 0 {
		t.Fatal("Kernel-Power has no provider code")
	}
	lines := []string{
		`{"v":1,"run":"r1","seq":1,"t":"2026-12-01T08:00:15Z","events":{"events":[{"channel":1,"provider":64,"eventId":129,"level":3,"count":5,"t":"2026-12-01T08:00:10Z"},{"channel":1,"provider":17,"eventId":129,"level":3,"count":1,"t":"2026-12-01T08:00:11Z"}]}}`,
		`{"v":1,"run":"r1","seq":2,"t":"2026-12-01T08:00:30Z","events":{"events":[{"channel":1,"eventId":41,"level":1,"count":1,"t":"2026-12-01T08:00:20Z"}]}}`,
		fmt.Sprintf(`{"v":1,"run":"r2","seq":1,"t":"2026-12-01T08:01:00Z","events":{"events":[{"channel":1,"provider":%d,"eventId":41,"level":1,"count":2,"t":"2026-12-01T08:00:50Z"}]}}`, kp),
	}
	var samples []blackbox.Sample
	for _, l := range lines {
		var s blackbox.Sample
		if err := json.Unmarshal([]byte(l), &s); err != nil {
			t.Fatal(err)
		}
		samples = append(samples, s)
	}
	return buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, bbWindow{Start: start, End: start.Add(10 * time.Minute)}, 60)
}

// BL-1173: a window whose only Redis blocks say the server could not be read names redis in notRead; one good block clears it.
func TestBL1173SeriesNamesAServerThatCouldNotBeRead(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	bad := blackbox.Sample{T: at.Add(time.Minute), Redis: &blackbox.RedisGroup{State: blackbox.RedisPasswordRefused}}
	good := blackbox.Sample{T: at.Add(2 * time.Minute), Redis: &blackbox.RedisGroup{State: blackbox.RedisOK}}
	build := func(s ...blackbox.Sample) []string {
		return buildBBSeriesShape(blackbox.Manifest{}, s, blackbox.ReadReport{}, blackbox.StateInfo{}, bbWindow{Start: at, End: at.Add(time.Hour)}, 100, false, false).NotRead
	}
	if got := build(bad); len(got) != 1 || got[0] != "redis" {
		t.Fatalf("notRead = %v, want redis", got)
	}
	if got := build(bad, good); len(got) != 0 {
		t.Fatalf("notRead = %v after a good read, want none", got)
	}
}

// BL-1647: the MongoDB time per operation is served as lines, in milliseconds, and only for the kinds that ran.
func TestSeriesCarriesMongoOperationTime(t *testing.T) {
	start := time.Date(2026, 11, 18, 6, 0, 0, 0, time.UTC)
	var samples []blackbox.Sample
	for i := 0; i < 4; i++ {
		s := fullSample(start.Add(time.Duration(i)*30*time.Second), i)
		s.Mongo = &blackbox.MongoGroup{Status: &bbmongo.Status{ReadLatencyMs: f64(2 + float64(i)), CommandLatencyMs: f64(0.2)}}
		samples = append(samples, s)
	}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, bbWindow{Start: start, End: start.Add(2 * time.Minute)}, 60)
	have := map[string]bool{}
	for _, l := range ans.Lines {
		have[l.Key] = true
	}
	for key, want := range map[string]bool{"mongo.status.readLatencyMs": true, "mongo.status.commandLatencyMs": true, "mongo.status.writeLatencyMs": false} {
		if have[key] != want {
			t.Errorf("line %s present = %v, want %v", key, have[key], want)
		}
	}
}

// BL-1173: what the newest sample says does not apply on this server is named in notHere.
func TestBL1173SeriesNamesWhatDoesNotApplyHere(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	gone := blackbox.Sample{T: at.Add(time.Minute), Absent: []string{"iisLog"}}
	got := buildBBSeriesShape(blackbox.Manifest{}, []blackbox.Sample{gone}, blackbox.ReadReport{}, blackbox.StateInfo{}, bbWindow{Start: at, End: at.Add(time.Hour)}, 100, false, false).NotHere
	if len(got) != 1 || got[0] != coverage.TypeIISLog {
		t.Fatalf("notHere = %v, want iis_log", got)
	}
}
