package blackbox

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// GAP-10 / BL-792: the readers of the rest of the Everything tier (pendingio, grants, workers, trans, conns, mem, memclerks, latches,
// rg, agdetail, perfctr) and the daily facts. Every line below is written the way the recorder writes it: the payload struct of the
// writer inside a bbsql.SampleDoc, marshalled. So these tests fail if the reader and the writer ever disagree on a key.

func u64(n uint64) *uint64 { return &n }
func u8(n uint8) *uint8    { return &n }
func u32(n uint32) *uint32 { return &n }

// extraPayloads is one realistic payload per kind, as the writer's Decode returns it.
func extraPayloads() map[string]any {
	return map[string]any{
		"pendingio": bbsql.PendingIO{Total: 6, Disk: 5, InOS: 2, InSQL: 3},
		"grants":    bbsql.Grants{Total: 4, Waiting: 1, RequestedKb: 900000, GrantedKb: 600000, UsedKb: 200000, MaxWaitMs: 7000},
		"workers":   bbsql.Workers{Total: 220, Running: 4, Runnable: 2, Suspended: 150, Sick: 0, Preemptive: 3},
		"trans":     bbsql.Trans{Open: 9, OldestSec: 420, RollingBack: 1},
		"conns":     bbsql.Conns{Total: 80, User: 70, Running: 6, Sleeping: 60, InTran: 5, IdleTranMaxSec: 900},
		"mem": bbsql.Mem{ProcKb: 8 << 20, UtilPct: 97, LockedKb: 0, LargeKb: 0, CommitAvail: 1 << 20, PageFaults: u64(1200), ProcLow: 0, VirtLow: 0,
			SysTotalKb: 16 << 20, SysAvailKb: 1 << 20, PfTotalKb: 20 << 20, PfAvailKb: 9 << 20, CacheKb: 400000, PagedKb: 90000, NonpagedKb: 60000, SysHighState: 0, SysLowState: 1},
		"memclerks": []bbsql.MemClerk{{Type: "MEMORYCLERK_SQLBUFFERPOOL", PagesKb: 6 << 20, VmKb: 0}, {Type: "CACHESTORE_SQLCP", PagesKb: 800000, VmKb: 0}},
		"latches":   []bbsql.Latches{{Class: "BUFFER", DeltaWaits: 40, DeltaMs: 900}, {Class: "ACCESS_METHODS_DATASET_PARENT", DeltaWaits: 2, DeltaMs: 5}},
		"rg": []bbsql.ResourcePool{
			{PoolID: 1, UsedKb: 100000, TargetKb: 200000, Waiters: 0, Active: 1},
			{PoolID: 2, CPUMs: u64(5000), GrantTimeouts: u64(0), OOMCount: u64(0), UsedKb: 7 << 20, TargetKb: 8 << 20, Waiters: 3, Active: 6}},
		"agdetail": []bbsql.AGDetail{
			{DatabaseID: 5, Local: 1, Health: u8(2), Suspended: 0},
			{DatabaseID: 5, Local: 0, Health: u8(1), Suspended: 0, SendQKb: u64(5000), SendRate: u64(200), RedoQKb: u64(0), RedoRate: u64(0)}},
		"perfctr": []bbsql.PerfCounter{{K: "bm.ple", V: 3600}, {K: "ss.batches", V: 1500}, {K: "db.logpct", V: 41}, {K: "db.logpct", V: 77, DB: u32(5)}},
		"facts": bbsql.Facts{Version: "16.0.4135.4", EngineEdition: 3, Clustered: 0, Hadr: 1, CPUs: 16, HTRatio: 2, Schedulers: 16, MaxWorkers: 960,
			PhysKb: 64 << 20, TargetKb: 60 << 20, VMType: 0, UptimeSec: 86400, MemModel: u8(2), Sockets: u32(2), NumaNodes: u32(2), IFI: u8(1), Dumps: u32(3), DumpAgeMin: i64(90)},
		"factsdb": []bbsql.FactsDB{
			{DatabaseID: 2, Compat: 160, Recovery: 3, PageVerify: 2, AutoCreate: 1, AutoUpdate: 1, AsyncStats: u8(0), DelayedDur: u8(0), TdFiles: u32(4), TdUneven: u8(1), TdPctGrow: u32(2), TdNoGrow: u32(1)},
			{DatabaseID: 5, Compat: 160, Recovery: 1, State: 0, Access: 0, PageVerify: 2, Snapshot: 0, RCSI: 1, QueryStore: 1, AsyncStats: u8(1), ForcedParam: u8(1), IsSnapshot: u8(1), DelayedDur: u8(2), ADR: u8(1)}},
		"factscfg": []bbsql.FactsCfg{{ID: 1544, Value: 1000, Set: i64(1000)}, {ID: 1538, Value: 0, Set: i64(50)}, {ID: 1539, Value: 8, Set: i64(8)}, {ID: 1581, Value: 1, Set: i64(1)}, {ID: 1543, Value: 16, Set: i64(0)}},
		"cpusplit": bbsql.CPUSplit{SQLPct: 35, IdlePct: u8(20), OtherPct: u8(45)},
		"backups": []bbsql.Backup{
			{DatabaseID: 1, Model: 3},
			{DatabaseID: 5, Model: 1, FullMin: i64(3000), DiffMin: i64(600), LogMin: i64(15)},
			{DatabaseID: 6, Model: 1}},
		"checkdb":      []bbsql.CheckDB{{DatabaseID: 5, AgeHours: i64(48)}, {DatabaseID: 6, Never: 1}},
		"suspect":      []bbsql.SuspectPages{{DatabaseID: 5, Type: 2, Pages: 3, AgeMin: 12}, {DatabaseID: 5, Type: 4, Pages: 1, AgeMin: 900}},
		"jobfails":     []bbsql.JobFailure{{Job: "7d2904ad", Status: 0, StartAgo: 100, Duration: 5}, {Job: "7d2904ad", Status: 3, StartAgo: 4000, Duration: 60}},
		"traceflags":   []bbsql.TraceFlag{{Flag: 1222, Status: 1, Global: 1}},
		"jobsrunning":  []bbsql.JobRunning{{Job: "cb6f0406", Seconds: 900}},
		"querystore":   queryStorePayload(),
		"qobject":      []bbsql.QObject{{Hash: "0x0011223344556677", DatabaseID: 5, ObjectID: 1205579333, Name: "GetPrice"}, {Hash: "0x0011223344556677", DatabaseID: 6, ObjectID: 99}},
		"logreuse":     []bbsql.LogReuse{{DatabaseID: 5, Wait: 4}},
		"connerrors":   []bbsql.ConnError{{Type: "Error", Error: 17830, Count: 14}, {Type: "ConnectionClose", Count: 3}},
		"exceptions":   []bbsql.ExceptionCount{{Error: 1205, Count: 6}},
		"vlf":          []bbsql.VLF{{DatabaseID: 6, Count: 1840, Active: 12}},
		"memnodes":     []bbsql.MemNode{{Node: 0, State: "ONLINE", Schedulers: 8}, {Node: 1, State: "OFFLINE"}, {Node: 64, State: "ONLINE DAC", Schedulers: 1, MemoryNode: 64}},
		"versionstore": []bbsql.VersionStore{{DatabaseID: 5, ReservedKb: 81920}, {DatabaseID: 6}},
		"replica": []bbsql.Replica{{Local: 1, Role: u8(1), Operational: u8(2), Connected: u8(1), Health: u8(2), LastError: i64(0)},
			{Role: u8(2), Connected: u8(0), Health: u8(0), LastError: i64(10060)}},
		"spinlocks":    []bbsql.Spinlock{{Name: "LOCK_HASH", Collisions: 900, Spins: 240000, Backoffs: 30}},
		"plancache":    []bbsql.PlanCache{{Type: "Adhoc", Plans: 4200, Bytes: 310 << 20, Single: 3600, SingleBytes: 250 << 20}},
		"quorum":       []bbsql.Quorum{{Type: 2, State: 1, MemberType: u8(0), MemberState: u8(0), Votes: u32(1)}, {Type: 2, State: 1}},
		"clusternodes": []bbsql.ClusterNode{{Status: 0, Owner: 1}, {Status: -1}},
		"pvs":          []bbsql.PVS{{DatabaseID: 5, Kb: 614400, Aborted: 3}, {DatabaseID: 6}},
		"membrokers":   []bbsql.MemBroker{{Pool: 1, Type: "MEMORYBROKER_FOR_CACHE", Kb: 900, TargetKb: 950, Note: "SHRINK"}},
		"clockhands":   []bbsql.ClockHand{{Type: "CACHESTORE_SQLCP", Hand: "HAND_EXTERNAL", Rounds: 2, Removed: 640}},
		"mirroring":    []bbsql.Mirroring{{DatabaseID: 6, State: u8(4), Role: u8(1), Safety: u8(2)}, {DatabaseID: 7, State: u8(0)}},
	}
}

// extraMore is the second line (BL-1591) of the kinds that have one.
func extraMore() map[string]any {
	return map[string]any{
		"grants": bbsql.GrantsMore{MaxGrantedKb: u64(500000), MaxRequestedKb: u64(700000)}, "trans": bbsql.TransMore{Implicit: 2}, "conns": bbsql.ConnsMore{IdleTran: 3},
		"memclerks": []bbsql.MemClerk{{Type: bbsql.ClerkTokenPerm, PagesKb: 600}, {Type: bbsql.ClerkXTP, PagesKb: 4000, VmKb: 96}},
		"perfctr":   []bbsql.PerfCounter{{K: "mm.free", V: 900}, {K: "wg.suboptimal", V: 2}},
	}
}

func writerLine(t *testing.T, kind string, rows any, truncated bool) string {
	t.Helper()
	b, err := json.Marshal(bbsql.SampleDoc{V: 1, T: sqlT0.Add(15 * time.Second), Kind: kind, Rows: rows, Truncated: truncated})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Every kind the writer's registry holds reads back to the value the writer wrote.
func TestDecodeSQLLineExtrasRoundTripTheWriter(t *testing.T) {
	field := map[string]string{"pendingio": "PendingIO", "grants": "Grants", "workers": "Workers", "trans": "Trans", "conns": "Conns", "mem": "Mem",
		"memclerks": "MemClerks", "latches": "Latches", "rg": "RG", "agdetail": "AGDetail", "perfctr": "Perf", "facts": "Facts",
		"factsdb": "FactsDB", "factscfg": "FactsCfg", "cpusplit": "CPU", "backups": "Backups", "checkdb": "CheckDB", "suspect": "Suspect",
		"jobfails": "JobFails", "jobsrunning": "JobsRunning", "querystore": "QueryStore", "qobject": "Objects", "traceflags": "TraceFlags",
		"logreuse": "LogReuse", "connerrors": "ConnErrors", "exceptions": "Exceptions", "vlf": "VLF", "memnodes": "MemNodes",
		"versionstore": "VersionStore", "replica": "Replicas", "spinlocks": "Spinlocks", "plancache": "PlanCache", "mirroring": "Mirroring",
		"quorum": "Quorum", "clusternodes": "ClusterNodes", "pvs": "PVS", "membrokers": "MemBrokers", "clockhands": "ClockHands"}
	for kind, payload := range extraPayloads() {
		s, res := decodeSQLLine([]byte(writerLine(t, kind, payload, false)))
		if res != sqlLineOK || s.Kind != kind {
			t.Errorf("%s: %v %+v", kind, res, s)
			continue
		}
		got := reflect.ValueOf(s).FieldByName(field[kind])
		if !got.IsValid() || got.IsZero() {
			t.Errorf("%s: SQLSample.%s is empty", kind, field[kind])
			continue
		}
		g := got.Interface()
		if got.Kind() == reflect.Pointer {
			g = got.Elem().Interface()
		}
		if !reflect.DeepEqual(g, payload) {
			t.Errorf("%s: read %+v, wrote %+v", kind, g, payload)
		}
	}
	for kind := range bbsql.SampleKinds {
		if _, ok := extraPayloads()[kind]; !ok {
			switch kind {
			case "requests", "waits", "schedulers", "semaphores", "tempdb", "filestats", "ag", "health", "deadlocks", "qhash", "waiting", "locks", "blocking":
			default:
				t.Errorf("kind %q has no round-trip payload in this test", kind)
			}
		}
	}
}

// A line cut at the row cap says so, and a nil reading (nothing to say that tick) is a sample with nothing in it, never a damaged line.
func TestDecodeSQLLineExtrasTruncatedAndEmpty(t *testing.T) {
	s, res := decodeSQLLine([]byte(writerLine(t, "latches", extraPayloads()["latches"], true)))
	if res != sqlLineOK || !s.Truncated {
		t.Errorf("truncated latches = %v %+v", res, s)
	}
	for kind := range extraPayloads() {
		s, res := decodeSQLLine([]byte(writerLine(t, kind, nil, false)))
		if res != sqlLineOK || s.Kind != kind {
			t.Errorf("%s: empty reading = %v %+v", kind, res, s)
		}
	}
}

// An hour of recorded lines, one of each extra kind, is read with no damaged line: the "some lines were damaged" note stays honest. A plain
// read checks every line and hands none of them back; a read that asks for the kinds gets them.
func TestReadSQLSamplesExtrasAreNotCountedCorruptAndAreHeldBackUnlessAsked(t *testing.T) {
	var body strings.Builder
	n := 0
	asked := map[string]bool{}
	for kind, payload := range extraPayloads() {
		body.WriteString(writerLine(t, kind, payload, false) + "\n")
		n++
		asked[kind] = true
	}
	body.WriteString(sqlLineAt(sqlT0.Add(time.Minute), "tempdb", `{"internalPages":1,"userPages":1}`))
	f := &fakeSQLSource{files: map[string]string{SQLFileNameFor(sqlT0): body.String()}}
	got, rep, err := ReadSQLSamples(context.Background(), f, sqlT0, sqlT0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Kind != "tempdb" || rep.Corrupt != 0 || rep.Torn != 0 || rep.Lines != n+1 {
		t.Fatalf("plain read: %d samples, report %+v", len(got), rep)
	}
	got, rep, err = ReadSQLSamplesFor(context.Background(), f, sqlT0, sqlT0.Add(time.Hour), asked)
	if err != nil {
		t.Fatal(err)
	}
	// BL-1175: qobject comes back as the report's table, not as a sample.
	if len(got) != n || len(rep.Objects) != 1 || rep.Corrupt != 0 || rep.Samples != n {
		t.Fatalf("asked read: %d samples of %d, report %+v", len(got), n, rep)
	}
	// Asking for one kind hands back that kind only.
	got, _, _ = ReadSQLSamplesFor(context.Background(), f, sqlT0, sqlT0.Add(time.Hour), map[string]bool{"mem": true})
	if len(got) != 2 {
		t.Errorf("one kind asked for: %d samples", len(got))
	}
}

func TestDecodeSQLLineExtrasRefuseWhatTheWriterNeverWrites(t *testing.T) {
	head := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":`
	many := func(row string, n int) string { return "[" + strings.TrimSuffix(strings.Repeat(row+",", n), ",") + "]" }
	const (
		pio    = `{"pioTotal":6,"pioDisk":5,"pioInOs":2,"pioInSql":3}`
		clerk  = `{"clerkType":"MEMORYCLERK_SQLBUFFERPOOL","clerkPagesKb":10,"clerkVmKb":0}`
		latch  = `{"latchClass":"BUFFER","latchWaits":4,"latchWaitMs":9}`
		pool   = `{"poolId":2,"usedKb":1,"targetKb":2,"waiters":0,"activeGrants":0}`
		agrow  = `{"databaseId":5,"agLocal":1,"agSuspended":0}`
		perf   = `{"k":"bm.ple","v":10}`
		fdb    = `{"databaseId":5,"fdbCompat":160,"fdbRecovery":1,"fdbState":0,"fdbAccess":0,"fdbPageVerify":2,"fdbSnapshot":0,"fdbReadOnly":0,"fdbAutoClose":0,"fdbAutoShrink":0,"fdbAutoCreateStats":1,"fdbAutoUpdateStats":1,"fdbRcsi":0,"fdbQueryStore":0,"fdbEncrypted":0}`
		fcfg   = `{"cfgId":1,"cfgValue":2}`
		grants = `{"grantsTotal":4,"grantsWaiting":1,"grantsRequestedKb":1,"grantsGrantedKb":1,"grantsUsedKb":1,"grantsMaxWaitMs":1}`
	)
	bad := map[string]string{
		// shape
		"object kind given a list":      head + `"pendingio","rows":[` + pio + `]}`,
		"list kind given an object":     head + `"latches","rows":` + latch + `}`,
		"unknown field in a single row": head + `"pendingio","rows":{"pioTotal":6,"pioDisk":5,"pioInOs":2,"pioInSql":3,"path":"c:/x.mdf"}}`,
		"unknown field in a list row":   head + `"memclerks","rows":[{"clerkType":"X","clerkPagesKb":1,"clerkVmKb":1,"name":"x"}]}`,
		"missing field is not a zero":   head + `"pendingio","rows":{"pioTotal":6,"pioDisk":5,"pioInOs":2}}`,
		"missing field in a list row":   head + `"latches","rows":[{"latchClass":"BUFFER","latchWaits":4}]}`,
		"key in another case":           head + `"pendingio","rows":{"PIOTOTAL":6,"pioDisk":5,"pioInOs":2,"pioInSql":3}}`,
		"null field":                    head + `"pendingio","rows":{"pioTotal":null,"pioDisk":5,"pioInOs":2,"pioInSql":3}}`,
		"null row":                      head + `"latches","rows":[null]}`,
		"null optional":                 head + `"rg","rows":[{"poolId":2,"cpuMs":null,"grantTimeouts":null,"oomCount":null,"usedKb":1,"targetKb":2,"waiters":0,"activeGrants":0}]}`,
		"text for a number":             head + `"pendingio","rows":{"pioTotal":"6","pioDisk":5,"pioInOs":2,"pioInSql":3}}`,
		"negative count":                head + `"pendingio","rows":{"pioTotal":-6,"pioDisk":5,"pioInOs":2,"pioInSql":3}}`,
		"trailing value":                head + `"pendingio","rows":` + pio + ` ` + pio + `}`,
		// over the writer's row cap
		"too many clerks":    head + `"memclerks","rows":` + many(clerk, bbsql.CapMemClerks+1) + `}`,
		"too many latches":   head + `"latches","rows":` + many(latch, bbsql.CapLatches+1) + `}`,
		"too many pools":     head + `"rg","rows":` + many(pool, bbsql.CapRG+1) + `}`,
		"too many ag rows":   head + `"agdetail","rows":` + many(agrow, bbsql.CapAGDetail+1) + `}`,
		"too many counters":  head + `"perfctr","rows":` + many(perf, bbsql.CapPerfctr+1) + `}`,
		"too many databases": head + `"factsdb","rows":` + many(fdb, bbsql.CapFactsDB+1) + `}`,
		"too many settings":  head + `"factscfg","rows":` + many(fcfg, bbsql.CapFactsCfg+1) + `}`,
		// an engine name is never text
		"clerk type is text":  head + `"memclerks","rows":[{"clerkType":"select * from t","clerkPagesKb":1,"clerkVmKb":1}]}`,
		"clerk type too long": head + `"memclerks","rows":[{"clerkType":"` + strings.Repeat("A", 61) + `","clerkPagesKb":1,"clerkVmKb":1}]}`,
		"latch class is text": head + `"latches","rows":[{"latchClass":"a b","latchWaits":1,"latchWaitMs":1}]}`,
		"empty latch class":   head + `"latches","rows":[{"latchClass":"","latchWaits":1,"latchWaitMs":1}]}`,
		"version is text":     head + `"facts","rows":{"fVersion":"16.0 RTM","fEngineEdition":3,"fClustered":0,"fHadr":0,"fCpus":1,"fHtRatio":1,"fSchedulers":1,"fMaxWorkers":1,"fPhysKb":1,"fTargetKb":1,"fVmType":0,"fUptimeSec":1}}`,
		// a value the engine's own statement cannot give
		"unknown counter key":        head + `"perfctr","rows":[{"k":"bm.nothing","v":1}]}`,
		"empty counter key":          head + `"perfctr","rows":[{"k":"","v":1}]}`,
		"database on a server one":   head + `"perfctr","rows":[{"k":"bm.ple","v":1,"db":5}]}`,
		"database id zero":           head + `"perfctr","rows":[{"k":"db.logpct","v":1,"db":0}]}`,
		"flag above one":             head + `"mem","rows":{"memProcKb":1,"memUtilPct":5,"memLockedKb":0,"memLargeKb":0,"memCommitAvailKb":1,"memProcLow":2,"memVirtLow":0,"memSysTotalKb":1,"memSysAvailKb":1,"memPfTotalKb":1,"memPfAvailKb":1,"memCacheKb":1,"memPagedKb":1,"memNonpagedKb":1,"memSysHigh":0,"memSysLow":0}}`,
		"percent above 100":          head + `"mem","rows":{"memProcKb":1,"memUtilPct":101,"memLockedKb":0,"memLargeKb":0,"memCommitAvailKb":1,"memProcLow":0,"memVirtLow":0,"memSysTotalKb":1,"memSysAvailKb":1,"memPfTotalKb":1,"memPfAvailKb":1,"memCacheKb":1,"memPagedKb":1,"memNonpagedKb":1,"memSysHigh":0,"memSysLow":0}}`,
		"waiting grants above total": head + `"grants","rows":` + strings.Replace(grants, `"grantsWaiting":1`, `"grantsWaiting":9`, 1) + `}`,
		"disk above total":           head + `"pendingio","rows":{"pioTotal":1,"pioDisk":5,"pioInOs":0,"pioInSql":0}}`,
		"os plus sql above total":    head + `"pendingio","rows":{"pioTotal":4,"pioDisk":4,"pioInOs":3,"pioInSql":3}}`,
		"workers above total":        head + `"workers","rows":{"workersTotal":3,"workersRunning":2,"workersRunnable":2,"workersSuspended":0,"workersSick":0,"workersPreemptive":0}}`,
		"rolling back above open":    head + `"trans","rows":{"transOpen":1,"transOldestSec":5,"transRollingBack":2}}`,
		"user sessions above all":    head + `"conns","rows":{"connsTotal":1,"connsUser":2,"connsRunning":0,"connsSleeping":0,"connsInTran":0,"connsIdleTranSec":0}}`,
		"one pool delta alone":       head + `"rg","rows":[{"poolId":2,"cpuMs":5,"usedKb":1,"targetKb":2,"waiters":0,"activeGrants":0}]}`,
		"ag flag above one":          head + `"agdetail","rows":[{"databaseId":5,"agLocal":2,"agSuspended":0}]}`,
		"ag health above two":        head + `"agdetail","rows":[{"databaseId":5,"agLocal":1,"agHealth":3,"agSuspended":0}]}`,
		"database flag above one":    head + `"factsdb","rows":[` + strings.Replace(fdb, `"fdbRcsi":0`, `"fdbRcsi":2`, 1) + `]}`,
	}
	for name, line := range bad {
		if _, res := decodeSQLLine([]byte(line)); res != sqlLineBad {
			t.Errorf("%s: accepted (%v)", name, res)
		}
	}
	// The good rows of the same shapes pass, so the refusals above are about the one thing each names.
	good := map[string]string{
		"pendingio": head + `"pendingio","rows":` + pio + `}`, "memclerks": head + `"memclerks","rows":[` + clerk + `]}`,
		"latches": head + `"latches","rows":[` + latch + `]}`, "rg": head + `"rg","rows":[` + pool + `]}`,
		"agdetail": head + `"agdetail","rows":[` + agrow + `]}`, "perfctr": head + `"perfctr","rows":[` + perf + `]}`,
		"factsdb": head + `"factsdb","rows":[` + fdb + `]}`, "factscfg": head + `"factscfg","rows":[` + fcfg + `]}`, "grants": head + `"grants","rows":` + grants + `}`,
		"at the cap": head + `"latches","rows":` + many(latch, bbsql.CapLatches) + `}`,
	}
	for name, line := range good {
		if _, res := decodeSQLLine([]byte(line)); res != sqlLineOK {
			t.Errorf("%s: refused (%v)", name, res)
		}
	}
}

// Every counter key the writer can store is accepted, with a database id only when the counter is per database.
func TestDecodeSQLLinePerfctrAcceptsEveryWriterKey(t *testing.T) {
	keys := bbsql.PerfKeys()
	if len(keys) < 50 {
		t.Fatalf("only %d counter keys", len(keys))
	}
	for _, k := range keys {
		_, perDB := bbsql.PerfKeyScope(k)
		rows := []bbsql.PerfCounter{{K: k, V: 1}}
		if perDB {
			rows = append(rows, bbsql.PerfCounter{K: k, V: 2, DB: u32(7)})
		}
		if s := readBack("perfctr", bbsql.PerfPayload(rows)); len(s.Perf)+len(s.More.Perf) != len(rows) {
			t.Errorf("key %q refused", k)
		}
	}
}

func i64(n int64) *int64 { return &n }
