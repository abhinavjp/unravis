package blackbox

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

func figMap(figs []SQLFig) map[string]float64 {
	m := map[string]float64{}
	for _, f := range figs {
		m[f.Key] = f.Val
	}
	return m
}

func extraSamples() []SQLSample {
	var out []SQLSample
	for kind, payload := range extraPayloads() {
		if more, ok := extraMore()[kind]; ok {
			payload = bbsql.WithMore{Payload: payload, More: more}
		}
		out = append(out, readBack(kind, payload))
	}
	// bb:requests is a Standard kind; its head blockers and maintenance requests are the sqlDmv.blocking figures (BL-815, BL-819).
	// bb:waits is Standard too: its totals are lines of sqlDmv.perfLocking (BL-1591).
	out = append(out, readBack("requests", blockingRequests()), readBack("waits", waitRows()))
	sort.Slice(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out
}

// readBack reads what the recorder writes for one reading, its second line included.
func readBack(kind string, rows any) SQLSample {
	var out SQLSample
	for i, doc := range bbsql.SampleDocs(sqlT0, kind, false, rows) {
		b, err := json.Marshal(doc)
		if err != nil {
			panic(err)
		}
		s, res := decodeSQLLine(b)
		switch {
		case i == 0 && res == sqlLineOK:
			out = s
		case i == 1 && res == sqlLineMore && addSQLMore(&out, s):
		default:
			panic("fixture does not decode: " + kind)
		}
	}
	return out
}

func writerLineT(kind string, rows any) string {
	b, err := json.Marshal(bbsql.SampleDoc{V: 1, T: sqlT0, Kind: kind, Rows: rows})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// Every perfctr key the writer can store has a chart line, so a counter added to the recorder cannot be recorded and silently never read.
func TestPerfLanesCoverEveryWriterKey(t *testing.T) {
	if m := SQLPerfKeysHaveLanes(); len(m) > 0 {
		t.Errorf("counter keys with no chart line: %v", m)
	}
	known := map[string]bool{}
	for _, k := range bbsql.PerfKeys() {
		known[k] = true
	}
	for k, l := range perfLanes {
		if !known[k] {
			t.Errorf("lane %q is not a key the writer stores", k)
		}
		if SQLExtraSelectorOf(l.family+".x") == "" {
			t.Errorf("lane %q: family %q has no selector", k, l.family)
		}
		if per, _ := bbsql.PerfKeyScope(k); !per {
			if SQLLineLabel(l.family+"."+l.name) == "" {
				t.Errorf("lane %q has no plain words", k)
			}
		}
	}
}

// Every figure the extras can give has a name that is plain characters only, a sub-selector that reaches it and words that explain it.
func TestSQLExtraFiguresHaveNamesSelectorsAndWords(t *testing.T) {
	safe := regexp.MustCompile(`^[A-Za-z0-9_.]+$`)
	// One sample of every kind with everything present, so every figure shows up.
	n := 0
	for _, s := range extraSamples() {
		s := s
		for _, f := range SQLExtraFigures(&s) {
			n++
			if !safe.MatchString(f.Key) {
				t.Errorf("key %q holds a character that is not a plain one", f.Key)
			}
			if SQLExtraSelectorOf(f.Key) == "" {
				t.Errorf("key %q is reached by no sub-selector", f.Key)
			}
			if w := SQLLineLabel(f.Key); w == "" || !strings.HasSuffix(w, ".") && !strings.HasSuffix(w, ")") {
				t.Errorf("key %q has no plain words (%q)", f.Key, w)
			}
			if (f.Dim == "") != (f.Item == "") {
				t.Errorf("key %q: dim %q and item %q go together", f.Key, f.Dim, f.Item)
			}
		}
	}
	if n < 60 {
		t.Errorf("only %d figures: the fixture lost a kind", n)
	}
}

// Every fixed line of the words table is a line some sample can give (no words for a line that is never drawn).
func TestSQLFixedWordsAreAllUsed(t *testing.T) {
	used := map[string]bool{}
	pools := []bbsql.ResourcePool{{PoolID: 2, CPUMs: u64(1), GrantTimeouts: u64(0), OOMCount: u64(0)}} // every pool with its changes: the totals of them show
	samples := append(extraSamples(), SQLSample{Kind: "rg", RG: pools})
	for _, s := range samples {
		s := s
		for _, f := range SQLExtraFigures(&s) {
			if f.Dim == "" {
				used[f.Key] = true
			}
		}
	}
	for k := range perfLanes {
		l := perfLanes[k]
		if per, _ := bbsql.PerfKeyScope(k); true {
			_ = per
			used[l.family+"."+l.name] = true
		}
	}
	for k := range sqlFixedWords {
		if !used[k] {
			t.Errorf("words for %q, which no sample gives", k)
		}
	}
}

func TestSQLExtraFigureValues(t *testing.T) {
	by := map[string]map[string]float64{}
	for _, s := range extraSamples() {
		s := s
		by[s.Kind] = figMap(SQLExtraFigures(&s))
	}
	check := func(kind, key string, want float64) {
		t.Helper()
		if got, ok := by[kind][key]; !ok || got != want {
			t.Errorf("%s %s = %v (present %v), want %v", kind, key, got, ok, want)
		}
	}
	check("mem", "mem.processBytes", float64(8<<20)*1024) // kilobytes become bytes
	check("mem", "mem.utilizationPct", 97)
	check("mem", "mem.pageFaults", 1200)
	check("mem", "mem.systemMemoryLow", 1)
	check("grants", "grants.requestedBytes", 900000*1024)
	check("grants", "grants.maxWaitMs", 7000)
	check("workers", "workers.runnable", 2)
	check("conns", "conns.idleInTransactionSec", 900)
	check("trans", "trans.oldestSec", 420)
	check("pendingio", "pendingIo.inSql", 3)
	check("latches", "latches.waits", 42) // the two classes together
	check("latches", "latches.waitMs", 905)
	check("latches", "latches.BUFFER.waitMs", 900)
	check("memclerks", "memClerks.CACHESTORE_SQLCP.pagesBytes", 800000*1024)
	check("rg", "rg.pool2.cpuMs", 5000)
	check("rg", "rg.pool2.usedBytes", float64(7<<20)*1024)
	check("rg", "rg.waiters", 3)
	check("agdetail", "agDetail.db5.sendQueueBytes", 5000*1024)
	check("agdetail", "agDetail.db5.sendRateBytesPerSec", 200*1024)
	check("agdetail", "agDetail.notHealthy", 1)
	check("agdetail", "agDetail.sendQueueBytes", 5000*1024)
	check("perfctr", "perfBuffer.pageLifeExpectancy", 3600)
	check("perfctr", "perfActivity.batchRequests", 1500)
	check("perfctr", "perfDatabases.logUsedPct", 41)
	check("perfctr", "perfDatabases.db5.logUsedPct", 77)
	// BL-1590: the daily server facts, its databases and its settings.
	check("facts", "server.processors", 16)
	check("facts", "server.processorsUnused", 0)
	check("facts", "server.memoryModel", 2)
	check("facts", "server.instantFileInit", 1)
	check("facts", "server.newestDumpAgeMin", 90)
	check("factsdb", "factsDb.asyncStatsOn", 1)
	check("factsdb", "factsDb.delayedDurability", 1)
	check("factsdb", "factsDb.adrOn", 1)
	check("factsdb", "factsDb.tempdbDataFiles", 4)
	check("factsdb", "factsDb.tempdbNoGrowth", 1)
	check("factscfg", "settings.maxMemoryBytes", 1000<<20)
	check("factscfg", "settings.pending", 1) // the default of min server memory is no change
	check("factscfg", "settings.c1538.configured", 50)
	check("factscfg", "settings.c1538.inUse", 0)
}

// A recording from before BL-1590 draws what it holds and says nothing about the rest: no line, never a 0.
func TestSQLDailyFiguresOfAnOldRecording(t *testing.T) {
	for kind, row := range map[string]any{
		"facts":    bbsql.Facts{Version: "16.0.1", CPUs: 8, Schedulers: 4},
		"factsdb":  []bbsql.FactsDB{{DatabaseID: 2, AutoCreate: 1, AutoUpdate: 1}},
		"factscfg": []bbsql.FactsCfg{{ID: 1539, Value: 8}},
	} {
		s, res := decodeSQLLine([]byte(writerLineT(kind, row)))
		if res != sqlLineOK {
			t.Fatalf("%s: decode = %v", kind, res)
		}
		got := figMap(SQLExtraFigures(&s))
		for _, absent := range []string{"server.memoryModel", "server.instantFileInit", "server.memoryDumps", "factsDb.asyncStatsOn", "factsDb.adrOn", "factsDb.tempdbDataFiles", "settings.pending"} {
			if v, ok := got[absent]; ok {
				t.Errorf("%s: %s = %v from a recording that does not hold it", kind, absent, v)
			}
		}
		if kind == "facts" && got["server.processorsUnused"] != 4 {
			t.Errorf("processors not used = %v", got["server.processorsUnused"])
		}
	}
	// The daily answer stays inside the 40 lines one command line or AI answer holds.
	var dbs []bbsql.FactsDB
	for i := range uint32(9) {
		dbs = append(dbs, bbsql.FactsDB{DatabaseID: i + 1, AsyncStats: u8(0), ForcedParam: u8(0), IsSnapshot: u8(0), DelayedDur: u8(0), ADR: u8(0)})
	}
	dbs[1].TdFiles, dbs[1].TdUneven, dbs[1].TdPctGrow, dbs[1].TdNoGrow = u32(4), u8(0), u32(0), u32(0)
	fixed, perItem := 0, map[string]int{}
	for _, f := range SQLExtraFigures(&SQLSample{Kind: "factsdb", FactsDB: dbs}) {
		if f.Dim == "" {
			fixed++
		} else {
			perItem[f.Item]++
		}
	}
	if n := fixed + SQLMaxFactsDBLines*perItem["db5"]; n > 40 {
		t.Errorf("sqlDmv.dbOptions can give %d lines", n)
	}
}

// A reading the recorder did not take is absent, never a zero.
func TestSQLExtraFiguresNeverInventAReading(t *testing.T) {
	at := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	for _, kind := range []string{"mem", "memclerks", "grants", "workers", "conns", "trans", "pendingio", "latches", "rg", "agdetail", "perfctr"} {
		if figs := SQLExtraFigures(&SQLSample{T: at, Kind: kind}); len(figs) != 0 {
			t.Errorf("%s: an empty sample gave %v", kind, figs)
		}
	}
	// No page-fault count on a baseline reading.
	m := bbsql.Mem{ProcKb: 1, UtilPct: 1}
	if _, ok := figMap(SQLExtraFigures(&SQLSample{Kind: "mem", Mem: &m}))["mem.pageFaults"]; ok {
		t.Error("a baseline reading drew a page-fault count")
	}
	// A pool with no change figures draws its gauges only, and the totals over pools leave the changes out.
	rg := []bbsql.ResourcePool{{PoolID: 2, UsedKb: 4, TargetKb: 8, Waiters: 1, Active: 2}}
	f := figMap(SQLExtraFigures(&SQLSample{Kind: "rg", RG: rg}))
	for _, k := range []string{"rg.pool2.cpuMs", "rg.pool2.grantTimeouts", "rg.pool2.oomCount", "rg.grantTimeouts", "rg.oomCount"} {
		if _, ok := f[k]; ok {
			t.Errorf("%s drawn without an earlier reading", k)
		}
	}
	if f["rg.waiters"] != 1 || f["rg.pool2.waiters"] != 1 {
		t.Errorf("gauges missing: %v", f)
	}
	// A cut sample draws no total the dropped rows could change.
	cut := figMap(SQLExtraFigures(&SQLSample{Kind: "rg", RG: rg, Truncated: true}))
	if _, ok := cut["rg.waiters"]; ok {
		t.Error("a cut pool list drew a total")
	}
	ag := []bbsql.AGDetail{{DatabaseID: 5, Local: 1, Suspended: 0}}
	f = figMap(SQLExtraFigures(&SQLSample{Kind: "agdetail", AGDetail: ag}))
	if _, ok := f["agDetail.sendQueueBytes"]; ok {
		t.Error("a database with no queue figure drew a queue of 0")
	}
	if f["agDetail.notHealthy"] != 0 {
		t.Error("a database with no health figure counted as not healthy")
	}
	if _, ok := figMap(SQLExtraFigures(&SQLSample{Kind: "agdetail", AGDetail: ag, Truncated: true}))["agDetail.suspended"]; ok {
		t.Error("a cut availability list drew a total")
	}
}

func TestSQLTopItemsKeepsTheHeaviestAndBreaksTiesByName(t *testing.T) {
	got := SQLTopItems(map[string]float64{"b": 5, "a": 5, "c": 9, "d": 1}, 2)
	if len(got) != 2 || !got["c"] || !got["a"] {
		t.Errorf("kept %v, want c and a", got)
	}
}

func TestSQLExtraSelectors(t *testing.T) {
	seen := map[string]string{}
	for _, sel := range SQLExtraSelectors() {
		if !IsSQLExtraSelector(sel) || !strings.HasPrefix(sel, "sqlDmv.") || sel == "sqlDmv.health" || sel == "sqlDmv.qhash" {
			t.Errorf("selector %q", sel)
		}
		for _, fam := range SQLExtraFamilies(sel) {
			if prev, dup := seen[fam]; dup {
				t.Errorf("family %q is in %q and %q", fam, prev, sel)
			}
			seen[fam] = sel
		}
	}
	if IsSQLExtraSelector("sqlDmv") || IsSQLExtraSelector("sqlDmv.health") || SQLExtraSelectorOf("sqlDmv.requests.tasks") != "" ||
		SQLExtraSelectorOf("sqlDmv.ag.databases") != "" || SQLExtraSelectorOf("sqlDmv.waiting.tasks") != "" || SQLExtraSelectorOf("sqlDmv.locks.total") != "" {
		t.Error("a base line or a base selector was taken for an extra")
	}
	if SQLExtraSelectorOf("sqlDmv.agDetail.notHealthy") != "sqlDmv.agDetail" || SQLExtraSelectorOf("memClerks.X.pagesBytes") != "sqlDmv.memory" {
		t.Error("selector of a key is wrong")
	}
}

func f64p(v float64) *float64 { return &v }
func strp(v string) *string   { return &v }

// blockingRequests is one bb:requests reading with two wait-type groups headed by the same blocker, one headed by a blocker that ran no
// statement, one with nothing blocking, and backups or checks running in two groups.
func blockingRequests() bbsql.WithMore {
	return bbsql.WithMore{More: bbsql.RequestsMore{RollbackOps: 3, RollbackMinPct: f64p(12.5)}, Payload: []bbsql.Requests{
		{WaitType: "LCK_M_X", Tasks: 4, MaxWaitMs: 9000, Blocked: 4, HeadBlockers: 1, MaxBlockMs: 8000, HeadSessionID: u32(52), HeadQueryHash: strp("0x00AB00CD00EF0011")},
		{WaitType: "LCK_M_S", Tasks: 2, MaxWaitMs: 3000, Blocked: 2, HeadBlockers: 1, MaxBlockMs: 3000, HeadSessionID: u32(52), HeadQueryHash: strp("0x00AB00CD00EF0011")},
		{WaitType: "LCK_M_U", Tasks: 1, MaxWaitMs: 500, Blocked: 1, HeadBlockers: 1, MaxBlockMs: 500, HeadSessionID: u32(77)},
		{WaitType: "BACKUPIO", Tasks: 2, MaxWaitMs: 40, MaintOps: 1, MaintMaxPct: f64p(37.5)},
		{WaitType: "PAGEIOLATCH_SH", Tasks: 3, MaxWaitMs: 15, MaintOps: 1},
	}}
}

// BL-815 and BL-819: one bb:requests reading gives the head blockers by session and query hash, and the maintenance requests with their
// progress; a reading without them (nothing blocking, nothing running, a recording older than either) gives no line at all, never a 0.
func TestSQLBlockingFigures(t *testing.T) {
	s := readBack("requests", blockingRequests())
	got := figMap(SQLExtraFigures(&s))
	want := map[string]float64{
		"headBlocker.s52_0x00AB00CD00EF0011.maxBlockMs":   8000,
		"headBlocker.s52_0x00AB00CD00EF0011.blockedTasks": 6,
		"headBlocker.s77.maxBlockMs":                      500,
		"headBlocker.s77.blockedTasks":                    1,
		"maint.ops":                                       2,
		"maint.maxPct":                                    37.5,
		"maint.rollbacks":                                 3,
		"maint.rollbackPct":                               12.5,
	}
	if len(got) != len(want) {
		t.Errorf("figures = %v, want %v", got, want)
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s = %v (present %v), want %v", k, g, ok, v)
		}
	}
	if w := SQLLineLabel("sqlDmv.headBlocker.s52_0x00AB00CD00EF0011.maxBlockMs"); !strings.HasSuffix(w, "(session 52, query 0x00AB00CD00EF0011)") {
		t.Errorf("label = %q", w)
	}
	if w := SQLLineLabel("headBlocker.s77.blockedTasks"); !strings.HasSuffix(w, "(session 77, no running query)") {
		t.Errorf("label = %q", w)
	}
	if SQLExtraSelectorOf("sqlDmv.maint.ops") != "sqlDmv.blocking" || SQLExtraSelectorOf("headBlocker.s77.maxBlockMs") != "sqlDmv.blocking" {
		t.Error("the blocking figures are not reached by sqlDmv.blocking")
	}
	// A recording from before BL-815 and BL-819, and a reading with nothing running: no line, not a zero.
	for name, rows := range map[string]any{
		"older recording": []bbsql.Requests{{WaitType: "LCK_M_X", Tasks: 4, MaxWaitMs: 9000, Blocked: 4, HeadBlockers: 1, MaxBlockMs: 8000}},
		"nothing running": nil,
	} {
		s, res := decodeSQLLine([]byte(writerLineT("requests", rows)))
		if res != sqlLineOK {
			t.Fatalf("%s: decode = %v", name, res)
		}
		if f := SQLExtraFigures(&s); len(f) != 0 {
			t.Errorf("%s: figures %v, want none", name, figMap(f))
		}
	}
	// A reading cut at its row cap keeps each head blocker it saw but gives no maintenance total the dropped groups could have changed.
	s.Truncated = true
	cut := figMap(SQLExtraFigures(&s))
	if _, ok := cut["maint.ops"]; ok {
		t.Error("a cut reading gave a maintenance total")
	}
	if _, ok := cut["maint.maxPct"]; ok {
		t.Error("a cut reading gave a maintenance percentage")
	}
	if _, ok := cut["maint.rollbacks"]; ok {
		t.Error("a cut reading gave a count of rollbacks")
	}
	if cut["headBlocker.s77.maxBlockMs"] != 500 {
		t.Errorf("a cut reading lost its head blockers: %v", cut)
	}
}

// The Query Store state and the other daily database options (sqlDmv.dbOptions): counts over every database, the 0-or-1 options of each
// database by number, an unreadable option (255) never counted, and no count from a reading cut at its row cap.
func TestSQLDBOptionFigures(t *testing.T) {
	dbs := []bbsql.FactsDB{
		{DatabaseID: 1, Compat: 160, Recovery: 3, State: 0, PageVerify: 2, AutoCreate: 1, AutoUpdate: 1},
		{DatabaseID: 5, Compat: 160, Recovery: 1, State: 0, PageVerify: 2, RCSI: 1, QueryStore: 1, AutoCreate: 1, AutoUpdate: 1},
		{DatabaseID: 7, Compat: 150, Recovery: 255, State: 255, PageVerify: 255, Snapshot: 255, AutoShrink: 1, AutoCreate: 1},
		{DatabaseID: 9, Compat: 140, Recovery: 2, State: 6, PageVerify: 1, Snapshot: 1, AutoClose: 1, ReadOnly: 1, Encrypted: 1, QueryStore: 1, AutoCreate: 1, AutoUpdate: 1},
	}
	s, res := decodeSQLLine([]byte(writerLineT("factsdb", dbs)))
	if res != sqlLineOK {
		t.Fatalf("decode = %v", res)
	}
	got := figMap(SQLExtraFigures(&s))
	for k, v := range map[string]float64{
		"factsDb.databases": 4, "factsDb.queryStoreOn": 2, "factsDb.autoShrinkOn": 1, "factsDb.autoCloseOn": 1, "factsDb.rcsiOn": 1,
		"factsDb.snapshotIsolationOn": 1, "factsDb.readOnly": 1, "factsDb.encrypted": 1, "factsDb.notOnline": 1,
		"factsDb.pageVerifyNotChecksum": 1, "factsDb.autoCreateStatsOff": 0, "factsDb.autoUpdateStatsOff": 1,
		"factsDb.recoveryFull": 1, "factsDb.recoveryBulkLogged": 1, "factsDb.recoverySimple": 1,
		"factsDb.db5.queryStore": 1, "factsDb.db1.queryStore": 0, "factsDb.db7.autoShrink": 1, "factsDb.db9.autoClose": 1, "factsDb.db5.rcsi": 1,
	} {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s = %v (present %v), want %v", k, g, ok, v)
		}
	}
	if w := SQLLineLabel("sqlDmv.factsDb.db5.queryStore"); !strings.HasSuffix(w, "(database 5)") {
		t.Errorf("label = %q", w)
	}
	if SQLExtraSelectorOf("factsDb.queryStoreOn") != "sqlDmv.dbOptions" {
		t.Error("the Query Store count is not reached by sqlDmv.dbOptions")
	}
	if k := SQLExtraKindsOf("sqlDmv.dbOptions"); len(k) != 1 || k[0] != "factsdb" {
		t.Errorf("kinds of sqlDmv.dbOptions = %v", k)
	}
	// The riskiest databases come first: 9 is not online and closes itself, 7 shrinks itself.
	weights := map[string]float64{}
	for _, f := range SQLExtraFigures(&s) {
		if f.Dim == "factsdb" {
			weights[f.Item] = f.Weight
		}
	}
	if top := SQLTopItems(weights, 2); !top["db9"] || !top["db7"] {
		t.Errorf("riskiest databases = %v (weights %v)", top, weights)
	}
	s.Truncated = true
	for k := range figMap(SQLExtraFigures(&s)) {
		if strings.Count(k, ".") == 1 {
			t.Errorf("a cut reading gave the count %s", k)
		}
	}
	empty := SQLSample{Kind: "factsdb"}
	if f := SQLExtraFigures(&empty); len(f) != 0 {
		t.Errorf("a reading with no rows gave %v", figMap(f))
	}
}

// Fresh review: a wait-type group with two head blockers mixes their victims, so the session named for it gets its longest block but no
// blocked-task count of its own.
func TestSQLBlockingTwoHeadBlockersGiveNoTaskCount(t *testing.T) {
	rows := []bbsql.Requests{{WaitType: "LCK_M_X", Tasks: 5, MaxWaitMs: 9000, Blocked: 5, HeadBlockers: 2, MaxBlockMs: 8000, HeadSessionID: u32(52), HeadQueryHash: strp("0x00AB00CD00EF0011")}}
	s, res := decodeSQLLine([]byte(writerLineT("requests", rows)))
	if res != sqlLineOK {
		t.Fatalf("decode = %v", res)
	}
	got := figMap(SQLExtraFigures(&s))
	if got["headBlocker.s52_0x00AB00CD00EF0011.maxBlockMs"] != 8000 {
		t.Errorf("maxBlockMs missing: %v", got)
	}
	if _, ok := got["headBlocker.s52_0x00AB00CD00EF0011.blockedTasks"]; ok {
		t.Errorf("blockedTasks drawn for a shared group: %v", got)
	}
}

// A clerk or latch class named like a database or a pool keeps the word of its own family; db and pool wording applies only to databases and pools.
func TestSQLLineLabelItemNameFollowsFamily(t *testing.T) {
	cases := map[string]string{
		"sqlDmv.memClerks.db5.pagesBytes":       "(clerk db5)",
		"sqlDmv.memClerks.pool2.virtualBytes":   "(clerk pool2)",
		"sqlDmv.latches.db7.waits":              "(latch class db7)",
		"sqlDmv.latches.pool1.waitMs":           "(latch class pool1)",
		"sqlDmv.agDetail.db5.sendQueueBytes":    "(database 5)",
		"sqlDmv.rg.pool256.usedBytes":           "(pool 256)",
		"sqlDmv.perfDatabases.db9.transactions": "(database 9)",
	}
	for key, want := range cases {
		got := SQLLineLabel(key)
		if got == "" || !strings.HasSuffix(got, want) {
			t.Errorf("%s: label %q does not end with %q", key, got, want)
		}
	}
}
