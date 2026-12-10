package bbsource

import (
	"encoding/json"
	"flag"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/importer"
	"api-audit-explorer/internal/importer/redis"
)

func fp(v float64) *float64 { return &v }
func up(v uint64) *uint64   { return &v }
func u32(v uint32) *uint32  { return &v }

// TestTheReaderReadsWhatTheRecorderWrites marshals real blackbox.Sample values, with every group this reader knows, and
// reads them back. A tag that drifts between the recorder and this reader fails here, not on a server.
func TestTheReaderReadsWhatTheRecorderWrites(t *testing.T) {
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	mk := func(seq uint64, at time.Time) blackbox.Sample {
		return blackbox.Sample{
			V: blackbox.FormatVersion, Run: "run-1", Seq: seq, T: at,
			CPU: fp(12.5), MemAvail: up(4 << 30), MemCommit: up(9 << 30), DiskQueue: fp(0.5), DiskMs: fp(3.2), DiskFreePct: fp(55),
			HTTP: &blackbox.HTTPGroup{Queues: []blackbox.HTTPQueue{{Pool: "p", CurrentQueueSize: fp(3), MaxQueueItemAge: fp(1500), RejectedRequests: fp(0), ArrivalRate: fp(9)}}},
			IIS:  &blackbox.IISGroup{Workers: []blackbox.IISWorker{{Pool: "p", PID: 4321, ActiveRequests: fp(7), ActiveThreads: fp(12), PingLatencyMs: fp(11)}}},
			SQLHost: &blackbox.SQLHostGroup{Instances: []blackbox.SQLHostInstance{{Instance: "MSSQLSERVER", BatchRequestsPerSec: fp(120),
				UserConnections: fp(40), PageLifeExpectancy: fp(3000), DeadlocksPerSec: fp(0), LogFlushWaitTimeMs: fp(2)}}},
			TCP: &blackbox.TCPGroup{RetransmitsPerSec: fp(1.5), ResetsPerSec: fp(0.1), OutboundQueue: fp(2), ConnFailuresPerSec: fp(0), DiscardedPerSec: fp(0), OutErrorsPerSec: fp(0)},
			Redis: &blackbox.RedisGroup{State: blackbox.RedisOK,
				Numbers: map[string]float64{"used_memory": 1000, "connected_clients": 7, "uptime_in_seconds": 100 + float64(seq)*15, "used_cpu_user": float64(seq)},
				Words:   map[string]string{"role": "master"},
				Slow:    []bbredis.SlowEntry{{ID: 1, Unix: t0.Unix(), Usec: 250000, Cmd: "keys"}},
				Latency: []bbredis.LatencyEntry{{Event: "fork", Unix: t0.Unix(), Last: 120, Max: 300}}},
			Events: &blackbox.EventsGroup{Events: []blackbox.EventEntry{{Channel: 1, EventID: 7034, Level: 2, Count: 3, T: at}}},
			SQLLog: &blackbox.SQLLogGroup{Errors: []blackbox.SQLLogEvent{{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindError, Number: 823, Severity: 24, Count: 1, T: at}},
				Health: []blackbox.SQLHealthEvent{{Instance: "MSSQLSERVER", Kind: blackbox.SQLHealthDeadlock, Count: 1, T: at}}},
			Dumps:  &blackbox.DumpsGroup{Dumps: []blackbox.DumpEntry{{Name: "w3wp.dmp", Size: 123456, MTime: t0}}},
			ASPNET: &blackbox.ASPNETGroup{RequestsQueued: fp(2), RequestsCurrent: fp(9), RequestsRejected: fp(0), RequestWaitTimeMs: fp(40), ApplicationRestarts: fp(1)},
			MemPressure: &blackbox.MemPressureGroup{HardFaultsPerSec: fp(3), PoolPagedBytes: up(1000), PoolNonPagedBytes: up(500), PageFileUsagePct: fp(12),
				PagesPerSec: fp(7), PageFaultsPerSec: fp(90), StandbyBytes: up(4096), ModifiedBytes: up(64), FreeBytes: up(32)},
			VM: &blackbox.VMGroup{BalloonBytes: up(1 << 20)},
			DiskCPU: &blackbox.DiskCPUGroup{Total: &blackbox.DiskTotal{ReadMs: fp(4), WriteMs: fp(6)}, Disks: []blackbox.DiskSplit{{Name: "0 C:", ReadMs: fp(5), WriteMs: fp(8), ReadsPerSec: fp(2), WritesPerSec: fp(3), SplitIOPerSec: fp(1)}},
				CPU: &blackbox.CPUSplit{QueueLength: fp(3), PrivilegedPct: fp(10), DPCPct: fp(1), InterruptPct: fp(2), UtilityPct: fp(120), PerfPct: fp(137.5), ContextSwitchesPerSec: fp(5000)}},
			Procs: []blackbox.ProcRow{{PID: 4321, Name: "w3wp.exe", CPUPct: fp(12), WS: up(1 << 30), Private: up(1 << 29), Handles: u32(900), Threads: 40}},
		}
	}
	var b strings.Builder
	for i := 0; i < 4; i++ {
		raw, err := json.Marshal(mk(uint64(i+1), t0.Add(time.Duration(i)*15*time.Second)))
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteString("\n")
	}
	evs, rep, err := parse(t, b.String(), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rejected != 0 {
		t.Fatalf("the reader rejected %d rows the recorder wrote", rep.Rejected)
	}
	want := map[string]bool{
		"counter:% Processor Time": false, "counter:Batch Requests/sec": false, "counter:Page life expectancy": false,
		"counter:MaxQueueItemAge": false, "counter:Active Requests": false, "counter:Retransmits/sec": false,
		"counter:Requests Queued": false, "counter:Pool Paged Bytes": false, "counter:Memory Ballooned": false, "counter:% Privileged Time": false,
		"counter:Avg. Disk sec/Read": false, "metric:cpu": false, "metric:working-set": false, "metric:private-bytes": false, "metric:handles": false, "metric:threads": false,
		"metric:used_memory": false, "metric:used_cpu_user": false, "slow-command:": false, "latency-spike:": false,
		"win-event:": false, "error:": false, "deadlock:": false, "dump-file:": false, "recorder-start:": false,
	}
	for _, e := range evs {
		k := e.Kind + ":" + e.Attrs["counter"] + e.Attrs["metric"]
		if _, ok := want[k]; ok {
			want[k] = true
		}
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("no %q event from a recording the recorder wrote", k)
		}
	}
	// Each of the 4 samples carries the same slow entry, spike and dump: they are shown once.
	for kind, n := range map[string]int{KindSlowCommand: 1, KindLatencySpike: 1, KindDumpFile: 1} {
		if got := len(ofKind(evs, kind)); got != n {
			t.Errorf("%d %s events, want %d", got, kind, n)
		}
	}
}

// A Mongo block as the recorder writes it, with its typed figures, reads back as the same numbers under the same names.
func TestTheReaderReadsTheMongoBlocksTheRecorderWrites(t *testing.T) {
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	var b strings.Builder
	for i := 0; i < 2; i++ {
		s := blackbox.Sample{
			V: blackbox.FormatVersion, Run: "run-1", Seq: uint64(i + 1), T: t0.Add(time.Duration(i) * 15 * time.Second),
			Mongo: &blackbox.MongoGroup{State: blackbox.MongoOK, ServerStatusMs: 30,
				Status: &bbmongo.Status{UptimeSec: fp(500), ConnCurrent: fp(90), ConnAvailable: fp(700), QueryPerSec: fp(4), NetInBytesPerSec: fp(2048)},
				Cache:  &bbmongo.Cache{CacheUsedPct: fp(64), CacheBytes: fp(1 << 20), TicketsWriteAvail: fp(100)},
				Repl:   &bbmongo.Repl{MyState: fp(1), Members: []bbmongo.Member{{Name: "db1:27017", State: fp(1), LagSec: fp(0)}, {Name: "db2:27017", State: fp(2), LagSec: fp(12)}}}},
			MongoOps: &blackbox.MongoOpsGroup{State: blackbox.MongoOK, Ops: 3, LongestMs: 5000, ProfileLevel: 1, SlowCount: 2, SlowMaxMs: 900},
		}
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteString("\n")
	}
	evs, rep, err := parse(t, b.String(), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rejected != 0 {
		t.Fatalf("the reader rejected %d rows the recorder wrote", rep.Rejected)
	}
	for key, want := range map[string]int{
		"connCurrent": 2, "connAvailable": 2, "queryPerSec": 2, "netInBytesPerSec": 2, "cacheUsedPct": 2, "cacheBytes": 2,
		"ticketsWriteAvail": 2, "myState": 2, "memberState": 4, "replLagSec": 4, "serverStatusMs": 2, "ops": 2, "slowMaxMs": 2, "profileLevel": 2,
	} {
		if got := len(mongoMetric(evs, key)); got != want {
			t.Errorf("%s: %d events, want %d", key, got, want)
		}
	}
	if contains(rep.KnownGaps, GapGroupDamaged) {
		t.Errorf("known gaps %v", rep.KnownGaps)
	}
}

var updateLaneNames = flag.Bool("update", false, "rewrite testdata/lane-names.json")

const laneNamesFile = "testdata/lane-names.json"

type laneName struct {
	Metric string `json:"metric"`
	Unit   string `json:"unit"`
}

// laneNumbers fills every key of a list with the same number; the second sample of a pair adds to it so the rates show.
func laneNumbers(keys []string, n float64) map[string]float64 {
	m := make(map[string]float64, len(keys))
	for _, k := range keys {
		m[k] = n
	}
	return m
}

// laneNamesOfTheImporter reads a recording that carries every Redis and Mongo figure the importer knows, in two samples
// (a rate needs two), and returns each (metric, unit) it wrote, sorted.
func laneNamesOfTheImporter(t *testing.T) []laneName {
	t.Helper()
	var redisKeys, mongoKeys []string
	for _, m := range redis.InfoMetrics() {
		redisKeys = append(redisKeys, m.Key)
	}
	for _, f := range append(append([]mongoFigure{}, mongoFigures...), mongoOpsFigures...) {
		mongoKeys = append(mongoKeys, f.key)
	}
	var b strings.Builder
	for i := 0; i < 2; i++ {
		n := float64(100 + i*100)
		rg, _ := json.Marshal(map[string]any{"state": "ok", "numbers": laneNumbers(redisKeys, n)})
		mg, _ := json.Marshal(map[string]any{"state": "ok", "status": laneNumbers(mongoKeys, n), "serverStatusMs": 30,
			"repl": map[string]any{"myState": 1, "electionCount": 2,
				"members": []map[string]any{{"name": "db1", "state": 1, "health": 1, "lagSec": 0, "pingMs": 2}}}})
		og, _ := json.Marshal(laneNumbers(mongoKeys, n))
		ogm := map[string]json.RawMessage{}
		_ = json.Unmarshal(og, &ogm)
		ogm["state"] = json.RawMessage(`"ok"`)
		ogb, _ := json.Marshal(ogm)
		b.WriteString(`{"v":1,"run":"r","seq":` + itoa(int64(i+1)) + `,"t":"2001-09-09T01:47:` + []string{"00", "15"}[i] + `Z","redis":` + string(rg) +
			`,"mongo":` + string(mg) + `,"mongoOps":` + string(ogb) + "}\n")
	}
	evs, rep, err := parse(t, b.String(), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Rejected != 0 {
		t.Fatalf("the reader rejected %d rows", rep.Rejected)
	}
	seen := map[laneName]bool{}
	for _, e := range ofKind(evs, KindRedisMetric) {
		if e.Value != nil && e.Attrs["metric"] != "" {
			seen[laneName{e.Attrs["metric"], e.Unit}] = true
		}
	}
	units := map[string]string{}
	var out []laneName
	for n := range seen {
		if u, dup := units[n.Metric]; dup && u != n.Unit {
			t.Errorf("metric %q is written in two units: %q and %q", n.Metric, u, n.Unit)
		}
		units[n.Metric] = n.Unit
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Metric < out[j].Metric || out[i].Metric == out[j].Metric && out[i].Unit < out[j].Unit
	})
	return out
}

// The (metric, unit) pairs the importer writes for Redis and Mongo are kept in testdata/lane-names.json; the web lane test
// reads that file, so a lane that names a metric the importer does not write, or in another unit, fails there. Run with
// -update to rewrite the file after a deliberate change.
func TestLaneNamesFileHoldsWhatTheImporterWrites(t *testing.T) {
	got := laneNamesOfTheImporter(t)
	have := map[string]bool{}
	for _, n := range got {
		have[n.Metric] = true
	}
	for _, m := range redis.InfoMetrics() {
		if !have[m.Key] {
			t.Errorf("redis figure %q was not written from a recording that holds it", m.Key)
		}
		if m.Total && !have[m.Key+redis.RateSuffix] {
			t.Errorf("running total %q has no %s figure", m.Key, redis.RateSuffix)
		}
	}
	for _, key := range mongoTotals {
		if !have["mongo."+key+mongoRateSuffix] {
			t.Errorf("mongo total %q has no %s figure", key, mongoRateSuffix)
		}
	}
	raw, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if *updateLaneNames {
		if err := os.WriteFile(laneNamesFile, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(laneNamesFile)
	if err != nil {
		t.Fatalf("%v (run the test with -update to write it)", err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != string(raw) {
		t.Errorf("%s is out of date with the importer; run: go test ./internal/importer/bbsource -run TestLaneNames -update", laneNamesFile)
	}
}

// The metric names of the process list and of the Redis figures must never meet: the resource rules choose by name.
func TestProcessMetricNamesDoNotMeetRedisNames(t *testing.T) {
	for _, m := range redis.InfoMetrics() {
		switch m.Key {
		case "cpu", "working-set", "private-bytes", "handles", "threads":
			t.Errorf("redis metric %q is also a process metric", m.Key)
		}
	}
}

func TestAProcessKeepsItsStoredLabelAndNeverItsName(t *testing.T) {
	line := `{"v":1,"run":"r","seq":1,"t":"2001-09-09T01:47:00Z","procs":[` +
		`{"pid":4321,"name":"w3wp.exe","cpuPct":12,"ws":1000,"priv":500,"handles":9,"threads":4},` +
		`{"pid":77,"name":"AcmePayroll.exe","cpuPct":1,"threads":0},{"pid":0,"name":"x.exe"}]}` + "\n"
	pseudo := func(kind, v string) string { return "instance-" + strings.Repeat("a", 6) }
	evs, rep, err := parse(t, line, importer.Options{Limits: importer.Limits{MaxRejectFraction: 1}, Pseudonymize: pseudo})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range evs {
		if e.Attrs["pid"] == "" {
			continue
		}
		seen[e.Attrs["process"]+"/"+e.Attrs["pid"]+"/"+e.Attrs["metric"]]++
		for _, v := range e.Attrs {
			if strings.Contains(v, "Acme") {
				t.Errorf("a process name reached the timeline: %v", e.Attrs)
			}
		}
	}
	for _, k := range []string{"w3wp/4321/cpu", "w3wp/4321/working-set", "w3wp/4321/private-bytes", "w3wp/4321/handles", "w3wp/4321/threads", "instance-aaaaaa/77/cpu"} {
		if seen[k] != 1 {
			t.Errorf("%s: %d events (%v)", k, seen[k], seen)
		}
	}
	if seen["instance-aaaaaa/77/threads"] != 0 || seen["instance-aaaaaa/77/working-set"] != 0 {
		t.Errorf("a figure that was not read became an event: %v", seen)
	}
	if !contains(rep.KnownGaps, GapProcs) || !contains(rep.KnownGaps, GapGroupDamaged) {
		t.Errorf("known gaps %v", rep.KnownGaps)
	}
}
