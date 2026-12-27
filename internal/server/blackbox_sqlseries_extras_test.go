package server

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// GAP-10 / BL-792: the SQL extras as chart lines, asked for by sub-selector.

func u8p(n uint8) *uint8    { return &n }
func u32p(n uint32) *uint32 { return &n }

func allFamilies() map[string]bool {
	m := map[string]bool{}
	for _, sel := range blackbox.SQLExtraSelectors() {
		for _, f := range blackbox.SQLExtraFamilies(sel) {
			m[f] = true
		}
	}
	return m
}

func extraSeries(samples []blackbox.SQLSample, families map[string]bool) bbSeriesAnswer {
	host := []blackbox.Sample{{V: 1, Run: "r", Seq: 1, T: sqlSeriesT0}}
	return buildBBSeriesWith(blackbox.Manifest{IntervalSeconds: 15}, host, blackbox.ReadReport{}, blackbox.StateInfo{}, sqlWin(), 30, false, false,
		&bbSQLRead{Samples: samples, Report: blackbox.SQLReadReport{Files: 1, Samples: len(samples)}, Families: families})
}

func extraFixture() []blackbox.SQLSample {
	return []blackbox.SQLSample{
		{T: at(1), Kind: "requests", Requests: []bbsql.Requests{{WaitType: "RUNNING", Tasks: 5}}},
		{T: at(1), Kind: "mem", Mem: &bbsql.Mem{ProcKb: 1000, UtilPct: 90, PageFaults: u64p(7), SysTotalKb: 4000, SysAvailKb: 100, SysLowState: 1}},
		{T: at(1), Kind: "memclerks", MemClerks: []bbsql.MemClerk{{Type: "MEMORYCLERK_SQLBUFFERPOOL", PagesKb: 900, VmKb: 1}, {Type: "CACHESTORE_SQLCP", PagesKb: 50}}},
		{T: at(1), Kind: "grants", Grants: &bbsql.Grants{Total: 3, Waiting: 2, RequestedKb: 10, GrantedKb: 5, UsedKb: 2, MaxWaitMs: 4000}},
		{T: at(1), Kind: "workers", Workers: &bbsql.Workers{Total: 100, Running: 3, Runnable: 9, Suspended: 80}},
		{T: at(1), Kind: "conns", Conns: &bbsql.Conns{Total: 50, User: 40, Running: 4, Sleeping: 30, InTran: 6, IdleTranMaxSec: 600}},
		{T: at(1), Kind: "trans", Trans: &bbsql.Trans{Open: 5, OldestSec: 300}},
		{T: at(1), Kind: "pendingio", PendingIO: &bbsql.PendingIO{Total: 8, Disk: 8, InOS: 6, InSQL: 2}},
		{T: at(1), Kind: "latches", Latches: []bbsql.Latches{{Class: "BUFFER", DeltaWaits: 30, DeltaMs: 800}}},
		{T: at(1), Kind: "rg", RG: []bbsql.ResourcePool{{PoolID: 2, UsedKb: 4000, TargetKb: 8000, Waiters: 2, Active: 3, CPUMs: u64p(10), GrantTimeouts: u64p(1), OOMCount: u64p(0)}}},
		{T: at(1), Kind: "agdetail", AGDetail: []bbsql.AGDetail{{DatabaseID: 5, Local: 0, Health: u8p(1), SendQKb: u64p(100), SendRate: u64p(5), RedoQKb: u64p(7), RedoRate: u64p(0)}}},
		{T: at(1), Kind: "perfctr", Perf: []bbsql.PerfCounter{{K: "bm.ple", V: 300}, {K: "bm.hit", V: 9950}, {K: "mm.total", V: 2048}, {K: "db.logpct", V: 40}, {K: "db.logpct", V: 80, DB: u32p(5)}}},
		{T: at(1), Kind: "facts", Facts: &bbsql.Facts{Version: "16.0.1"}},
	}
}

func TestSQLExtraSeriesAreDrawnOnlyWhenAskedFor(t *testing.T) {
	plain := extraSeries(extraFixture(), nil)
	for _, l := range plain.Lines {
		if blackbox.SQLExtraSelectorOf(l.Key) != "" {
			t.Errorf("the plain answer drew the extra line %s", l.Key)
		}
	}
	if lineOf(plain, "sqlDmv.requests.tasks") == nil {
		t.Fatal("the plain lines went missing")
	}
	// One sub-selector draws its own families and no others.
	only := extraSeries(extraFixture(), map[string]bool{"grants": true})
	if lineOf(only, "sqlDmv.grants.waiting") == nil || lineOf(only, "sqlDmv.mem.processBytes") != nil || lineOf(only, "sqlDmv.perfBuffer.pageLifeExpectancy") != nil {
		t.Errorf("one family asked for, got %v", keysOf(only.Lines))
	}
	// A line equal in both answers where it exists in both.
	if p, o := lineOf(plain, "sqlDmv.requests.tasks"), lineOf(only, "sqlDmv.requests.tasks"); p == nil || o == nil || p.Points[0] != o.Points[0] {
		t.Error("asking for extras changed a plain line")
	}
}

func TestSQLExtraSeriesLinesHaveValuesUnitsAndWords(t *testing.T) {
	a := extraSeries(extraFixture(), allFamilies())
	check := func(key string, want float64, unit string) {
		t.Helper()
		l := lineOf(a, "sqlDmv."+key)
		if l == nil || len(l.Points) == 0 {
			t.Errorf("no line %s; have %v", key, keysOf(a.Lines))
			return
		}
		if got := l.Points[0][1]; got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
		if l.Unit != unit {
			t.Errorf("%s unit = %q, want %q", key, l.Unit, unit)
		}
		if l.Label == l.Key || len(l.Label) < 20 {
			t.Errorf("%s has no plain words: %q", key, l.Label)
		}
	}
	check("mem.processBytes", 1000*1024, "bytes")
	check("mem.utilizationPct", 90, "pct")
	check("mem.pageFaults", 7, "count")
	check("memClerks.MEMORYCLERK_SQLBUFFERPOOL.pagesBytes", 900*1024, "bytes")
	check("grants.waiting", 2, "count")
	check("grants.maxWaitMs", 4000, "ms")
	check("workers.runnable", 9, "count")
	check("conns.idleInTransactionSec", 600, "sec")
	check("trans.oldestSec", 300, "sec")
	check("pendingIo.inOs", 6, "count")
	check("latches.BUFFER.waitMs", 800, "ms")
	check("latches.waits", 30, "count")
	check("rg.pool2.usedBytes", 4000*1024, "bytes")
	check("rg.pool2.cpuMs", 10, "ms")
	check("rg.waiters", 2, "count")
	check("agDetail.db5.sendQueueBytes", 100*1024, "bytes")
	check("agDetail.db5.sendRateBytesPerSec", 5*1024, "bytesPerSec")
	check("agDetail.notHealthy", 1, "count")
	check("perfBuffer.pageLifeExpectancy", 300, "sec")
	check("perfBuffer.cacheHitPct", 99.5, "pct")
	check("perfMemory.totalServerBytes", 2048*1024, "bytes")
	check("perfDatabases.logUsedPct", 40, "pct")
	check("perfDatabases.db5.logUsedPct", 80, "pct")
	for _, l := range a.Lines {
		if strings.HasPrefix(l.Key, "sqlDmv.facts") {
			t.Errorf("the daily facts drew a line: %s", l.Key)
		}
	}
}

func TestSQLExtraSeriesKeysAreNeverText(t *testing.T) {
	safe := regexp.MustCompile(`^sqlDmv\.[A-Za-z0-9_.]+$`)
	for _, l := range extraSeries(extraFixture(), allFamilies()).Lines {
		if !safe.MatchString(l.Key) {
			t.Errorf("key %q holds more than plain characters", l.Key)
		}
	}
}

// The busiest few clerks, latch classes, pools and databases get lines of their own, chosen over the window.
func TestSQLExtraSeriesKeepsOnlyTheBusiestThings(t *testing.T) {
	var s []blackbox.SQLSample
	for i := 0; i < 20; i++ {
		clerk := "CLERK_" + string(rune('A'+i))
		s = append(s, blackbox.SQLSample{T: at(1), Kind: "memclerks", MemClerks: []bbsql.MemClerk{{Type: clerk, PagesKb: uint64(100 + i)}}})
		s = append(s, blackbox.SQLSample{T: at(2), Kind: "latches", Latches: []bbsql.Latches{{Class: "LATCH_" + string(rune('A'+i)), DeltaWaits: 1, DeltaMs: uint64(10 + i)}}})
		s = append(s, blackbox.SQLSample{T: at(3), Kind: "rg", RG: []bbsql.ResourcePool{{PoolID: uint32(256 + i), UsedKb: uint64(1 + i)}}})
		s = append(s, blackbox.SQLSample{T: at(4), Kind: "agdetail", AGDetail: []bbsql.AGDetail{{DatabaseID: uint32(10 + i), Local: 0, SendQKb: u64p(uint64(i))}}})
		s = append(s, blackbox.SQLSample{T: at(5), Kind: "perfctr", Perf: []bbsql.PerfCounter{{K: "db.trans", V: int64(1 + i), DB: u32p(uint32(10 + i))}}})
	}
	a := extraSeries(s, allFamilies())
	count := func(prefix string) int {
		n := map[string]bool{}
		for _, l := range a.Lines {
			if strings.HasPrefix(l.Key, prefix) {
				n[strings.Split(l.Key, ".")[2]] = true
			}
		}
		return len(n)
	}
	if n := count("sqlDmv.memClerks."); n != blackbox.SQLMaxClerkLines {
		t.Errorf("%d clerks drawn", n)
	}
	// latches.waits and latches.waitMs are the totals of all classes; only a class has three segments after the prefix.
	if n := count("sqlDmv.latches.LATCH_"); n != blackbox.SQLMaxLatchLines {
		t.Errorf("%d latch classes drawn", n)
	}
	if n := count("sqlDmv.rg.pool"); n != blackbox.SQLMaxPoolLines {
		t.Errorf("%d pools drawn", n)
	}
	if n := count("sqlDmv.agDetail.db"); n != blackbox.SQLMaxAGDBLines {
		t.Errorf("%d availability databases drawn", n)
	}
	if n := count("sqlDmv.perfDatabases.db"); n != blackbox.SQLMaxPerfDBLines {
		t.Errorf("%d databases of counters drawn", n)
	}
	// The biggest are the ones kept, and the kept ones are the same on every run.
	if lineOf(a, "sqlDmv.memClerks.CLERK_T.pagesBytes") == nil || lineOf(a, "sqlDmv.memClerks.CLERK_A.pagesBytes") != nil {
		t.Errorf("the wrong clerks were kept: %v", keysOf(a.Lines))
	}
}

func TestSQLExtraSeriesNeverInventAReading(t *testing.T) {
	a := extraSeries([]blackbox.SQLSample{
		{T: at(1), Kind: "mem", Mem: &bbsql.Mem{ProcKb: 1}}, // a first reading: no page-fault count
		{T: at(2), Kind: "latches", Latches: []bbsql.Latches{{Class: "BUFFER", DeltaWaits: 5, DeltaMs: 50}}},
		{T: at(3), Kind: "latches", Latches: nil},                                                                   // a first or idle reading: no rows
		{T: at(4), Kind: "latches", Latches: []bbsql.Latches{{Class: "ACCESS_METHODS", DeltaWaits: 1, DeltaMs: 1}}}, // BUFFER did not wait here: 0
		{T: at(5), Kind: "latches", Latches: []bbsql.Latches{{Class: "ACCESS_METHODS", DeltaWaits: 1, DeltaMs: 1}}, Truncated: true},
		{T: at(6), Kind: "grants"}, // nothing to say
	}, allFamilies())
	if l := lineOf(a, "sqlDmv.mem.pageFaults"); l != nil {
		t.Error("a baseline reading drew a page-fault count")
	}
	buffer := lineOf(a, "sqlDmv.latches.BUFFER.waitMs")
	if buffer == nil {
		t.Fatalf("no BUFFER line: %v", keysOf(a.Lines))
	}
	got := map[int]float64{}
	for _, p := range buffer.Points {
		got[int(time.UnixMilli(int64(p[0])).UTC().Sub(sqlSeriesT0)/time.Minute)] = p[1]
	}
	if got[2] != 50 || got[4] != 0 {
		t.Errorf("BUFFER wait points = %v: a class missing from a reading that had rows waited 0", got)
	}
	if _, ok := got[3]; ok {
		t.Error("a reading with no rows drew a made-up zero")
	}
	if _, ok := got[5]; ok {
		t.Error("a cut reading drew a made-up zero for a class it may have dropped")
	}
	if lineOf(a, "sqlDmv.grants.total") != nil {
		t.Error("a sample with nothing to say drew a line")
	}
}

// With every kind at its full size the plain lines and the host lines keep their place: the extras are added last and never push them out.
func TestSQLExtraSeriesNeverPushOutThePlainLines(t *testing.T) {
	var s []blackbox.SQLSample
	s = append(s, blackbox.SQLSample{T: at(1), Kind: "requests", Requests: []bbsql.Requests{{WaitType: "RUNNING", Tasks: 5}}})
	s = append(s, blackbox.SQLSample{T: at(1), Kind: "tempdb", Tempdb: &bbsql.Tempdb{InternalPages: 1, UserPages: 1}})
	for i := 0; i < 300; i++ {
		s = append(s, blackbox.SQLSample{T: at(2), Kind: "memclerks", MemClerks: []bbsql.MemClerk{{Type: "C" + strings.Repeat("X", i%50) + string(rune('A'+i%26)) + strings.Repeat("Y", i/26), PagesKb: 1}}})
	}
	host := []blackbox.Sample{{V: 1, Run: "r", Seq: 1, T: sqlSeriesT0, CPU: f64(10)}}
	a := buildBBSeriesWith(blackbox.Manifest{IntervalSeconds: 15}, host, blackbox.ReadReport{}, blackbox.StateInfo{}, sqlWin(), 30, false, false,
		&bbSQLRead{Samples: s, Families: allFamilies()})
	if lineOf(a, "cpu") == nil || lineOf(a, "sqlDmv.requests.tasks") == nil || lineOf(a, "sqlDmv.tempdb.internalBytes") == nil {
		t.Fatalf("plain lines went missing: %v", keysOf(a.Lines))
	}
	if len(a.Lines) > bbSeriesMaxKeys {
		t.Errorf("%d lines, over the budget", len(a.Lines))
	}
}

func TestSQLExtraSeriesUnitsOfTheWriterKeys(t *testing.T) {
	for _, k := range bbsql.PerfKeys() {
		per, _ := bbsql.PerfKeyScope(k)
		_ = per
	}
	cases := map[string]string{
		"sqlDmv.mem.pageFaults": "count", "sqlDmv.conns.idleInTransactionSec": "sec", "sqlDmv.perfLocking.longestTransactionSec": "sec",
		"sqlDmv.perfBuffer.pageLifeExpectancy": "sec", "sqlDmv.agDetail.db5.redoRateBytesPerSec": "bytesPerSec", "sqlDmv.perfMemory.optimizerBytes": "bytes",
		"sqlDmv.perfLocking.lockWaitMs": "ms", "sqlDmv.perfDatabases.logUsedPct": "pct", "sqlDmv.perfBuffer.cacheHitPct": "pct",
	}
	for k, want := range cases {
		if got := bbSeriesUnit(k); got != want {
			t.Errorf("%s unit = %s, want %s", k, got, want)
		}
	}
}

/* ------------------------------------------------- through the real route */

func TestBlackboxSeriesRouteDrawsTheSQLExtrasOnlyWhenAsked(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-sql-x", func(r *simRec) { r.SQL, r.SQLExtras = true, true }))
	it := b.mustAdd(share, "")
	win := `"start":"` + invT0.Add(-30*time.Minute).Format(time.RFC3339) + `","end":"` + invT0.Add(3*time.Hour).Format(time.RFC3339) + `"`

	res := b.post("/api/blackbox/"+it.ID+"/series", `{`+win+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("plain series = %d %s", res.Code, res.Body)
	}
	var plain bbSeriesAnswer
	decodeBody(t, res, &plain)
	for _, l := range plain.Lines {
		if blackbox.SQLExtraSelectorOf(l.Key) != "" {
			t.Fatalf("the plain answer holds the extra line %s", l.Key)
		}
	}
	// The recorded extras lines are read and checked, none called damaged, and none counted as samples of the plain answer.
	if plain.SQL == nil || plain.SQL.Corrupt != 0 || plain.SQL.Samples == 0 {
		t.Fatalf("plain sql summary = %+v", plain.SQL)
	}

	res = b.post("/api/blackbox/"+it.ID+"/series", `{`+win+`,"sqlGroups":["sqlDmv.memory","sqlDmv.pressure","sqlDmv.pools","sqlDmv.agDetail","sqlDmv.perfBuffer","sqlDmv.perfDatabases"]}`)
	if res.Code != http.StatusOK {
		t.Fatalf("series with extras = %d %s", res.Code, res.Body)
	}
	var a bbSeriesAnswer
	decodeBody(t, res, &a)
	for _, k := range []string{
		"sqlDmv.mem.processBytes", "sqlDmv.memClerks.MEMORYCLERK_SQLBUFFERPOOL.pagesBytes", "sqlDmv.grants.waiting", "sqlDmv.workers.runnable", "sqlDmv.conns.inTransaction",
		"sqlDmv.trans.oldestSec", "sqlDmv.pendingIo.total", "sqlDmv.latches.BUFFER.waitMs", "sqlDmv.rg.pool2.usedBytes", "sqlDmv.agDetail.db5.sendQueueBytes",
		"sqlDmv.perfBuffer.pageLifeExpectancy", "sqlDmv.perfDatabases.db5.logUsedPct", "sqlDmv.requests.tasks",
	} {
		if l := lineOf(a, k); l == nil || len(l.Points) == 0 {
			t.Errorf("no line %s; have %v", k, keysOf(a.Lines))
		}
	}
	if lineOf(a, "sqlDmv.perfMemory.totalServerBytes") != nil {
		t.Error("a family that was not asked for was drawn")
	}
	// A busy stretch queues memory grants: the waiting line rises there.
	var busy, calm float64
	for _, p := range lineOf(a, "sqlDmv.grants.waiting").Points {
		ts := time.UnixMilli(int64(p[0])).UTC()
		if !ts.Before(invT0.Add(80*time.Minute)) && ts.Before(invT0.Add(120*time.Minute)) {
			busy = maxF(busy, p[3])
		} else if ts.Before(invT0.Add(78 * time.Minute)) {
			calm = maxF(calm, p[3])
		}
	}
	if busy < 3 || calm != 0 {
		t.Errorf("waiting grants: busy %v calm %v", busy, calm)
	}
	if a.SQL == nil || a.SQL.Corrupt != 0 {
		t.Errorf("sql summary = %+v", a.SQL)
	}
	// Nothing but numbers and engine names anywhere in the answer.
	for _, banned := range []string{"sql_text", "login", "select ", "SELECT", "path"} {
		if strings.Contains(res.Body.String(), banned) {
			t.Errorf("answer mentions %q", banned)
		}
	}
}

func TestBlackboxSeriesRouteRefusesAnUnknownSQLGroup(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-sql-y", func(r *simRec) { r.SQL = true }))
	it := b.mustAdd(share, "")
	win := `"start":"` + invT0.Format(time.RFC3339) + `","end":"` + invT0.Add(time.Hour).Format(time.RFC3339) + `"`
	for name, groups := range map[string]string{
		"a made-up group":     `["sqlDmv.nothing"]`,
		"a host group":        `["cpu"]`,
		"the plain group":     `["sqlDmv"]`,
		"a twice-named group": `["sqlDmv.memory","sqlDmv.memory"]`,
		"text":                `["select 1"]`,
	} {
		if res := b.post("/api/blackbox/"+it.ID+"/series", `{`+win+`,"sqlGroups":`+groups+`}`); res.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", name, res.Code)
		}
	}
}

// BL-815, BL-819 and the Query Store state: sqlDmv.blocking draws the head blockers and the maintenance requests of bb:requests, and
// sqlDmv.dbOptions the daily database options, only when asked for; a reading without them draws no line, never a 0.
func TestSQLBlockingAndDBOptionSeries(t *testing.T) {
	hash := "0x00AB00CD00EF0011"
	pct := 42.0
	samples := []blackbox.SQLSample{
		{T: at(1), Kind: "requests", Requests: []bbsql.Requests{
			{WaitType: "LCK_M_X", Tasks: 3, Blocked: 3, HeadBlockers: 1, MaxBlockMs: 9000, HeadSessionID: u32p(52), HeadQueryHash: &hash},
			{WaitType: "BACKUPIO", Tasks: 1, MaintOps: 1, MaintMaxPct: &pct},
		}},
		{T: at(2), Kind: "requests", Requests: []bbsql.Requests{{WaitType: "RUNNING", Tasks: 5}}}, // nothing blocking, nothing maintaining
		{T: at(1), Kind: "factsdb", FactsDB: []bbsql.FactsDB{
			{DatabaseID: 5, Recovery: 1, PageVerify: 2, QueryStore: 1, AutoCreate: 1, AutoUpdate: 1},
			{DatabaseID: 6, Recovery: 3, PageVerify: 2, AutoShrink: 1, AutoCreate: 1, AutoUpdate: 1},
		}},
	}
	plain := extraSeries(samples, nil)
	for _, l := range plain.Lines {
		if blackbox.SQLExtraSelectorOf(l.Key) != "" {
			t.Errorf("the plain answer drew the extra line %s", l.Key)
		}
	}
	asked := extraSeries(samples, map[string]bool{"headBlocker": true, "maint": true, "factsDb": true})
	for key, want := range map[string]float64{
		"sqlDmv.headBlocker.s52_" + hash + ".maxBlockMs":   9000,
		"sqlDmv.headBlocker.s52_" + hash + ".blockedTasks": 3,
		"sqlDmv.maint.ops":              1,
		"sqlDmv.maint.maxPct":           42,
		"sqlDmv.factsDb.queryStoreOn":   1,
		"sqlDmv.factsDb.autoShrinkOn":   1,
		"sqlDmv.factsDb.db5.queryStore": 1,
		"sqlDmv.factsDb.db6.queryStore": 0,
	} {
		l := lineOf(asked, key)
		if l == nil {
			t.Errorf("no line %s", key)
			continue
		}
		var got []float64
		for _, p := range l.Points {
			got = append(got, p[1], p[2], p[3]) // average, lowest, highest: a 0 from the empty reading would pull them down
		}
		if len(l.Points) != 1 || got[0] != want || got[1] != want || got[2] != want {
			t.Errorf("%s = %v, want one point of %v throughout (the reading with nothing blocking gives none, not a 0)", key, got, want)
		}
	}
}

// BL-1172: the Query Store lines reach the chart route (which the CLI series, MCP and Code mode read) only when asked for.
func TestSQLQueryStoreSeriesOnlyWhenAskedFor(t *testing.T) {
	state, zero, used, full := uint8(2), int64(0), int64(1), int64(1000)
	samples := []blackbox.SQLSample{{T: at(1), Kind: "querystore", QueryStore: &bbsql.QueryStore{DatabaseID: 7, Outcome: bbsql.QueryStoreRead,
		State: &state, ReadOnlyReason: &zero, UsedMB: &used, MaxMB: &full,
		Plans: []bbsql.QueryStorePlan{{QHash: "0x0011223344556677", PlanID: 9, PlanCount: 2, Execs: 4, AvgUs: 1000, MaxUs: 5000, CPUAvgUs: 900, CPUMaxUs: 1000, LastExec: at(0).Unix()}}}}}
	const key = "sqlDmv.queryStore.db7_p9_0x0011223344556677.maxMs"
	if l := lineOf(extraSeries(samples, nil), key); l != nil {
		t.Errorf("the plain answer drew %s", key)
	}
	l := lineOf(extraSeries(samples, map[string]bool{"queryStore": true}), key)
	if l == nil || len(l.Points) != 1 || l.Points[0][1] != 5 {
		t.Errorf("%s = %+v, want one point of 5", key, l)
	}
}

// Readings of Query Store overlap, so a plan is ranked by its longest run, not by how many readings saw it.
func TestSQLQueryStoreKeepsTheSlowestPlanHoweverOftenOthersWereRead(t *testing.T) {
	state, zero, used, full := uint8(2), int64(0), int64(1), int64(1000)
	plan := func(id int64, maxUs int64) bbsql.QueryStorePlan {
		return bbsql.QueryStorePlan{QHash: "0x0011223344556677", PlanID: id, PlanCount: 1, Execs: 1, AvgUs: maxUs, MaxUs: maxUs, CPUAvgUs: 1, CPUMaxUs: 1}
	}
	var samples []blackbox.SQLSample
	for i := 1; i <= 10; i++ {
		plans := []bbsql.QueryStorePlan{plan(1, 6000000), plan(2, 6000000), plan(3, 6000000), plan(4, 6000000)}
		if i == 10 {
			plans = append(plans, plan(5, 30000000))
		}
		samples = append(samples, blackbox.SQLSample{T: at(i), Kind: "querystore", QueryStore: &bbsql.QueryStore{DatabaseID: 7, Outcome: bbsql.QueryStoreRead,
			State: &state, ReadOnlyReason: &zero, UsedMB: &used, MaxMB: &full, Plans: plans}})
	}
	if lineOf(extraSeries(samples, map[string]bool{"queryStore": true}), "sqlDmv.queryStore.db7_p5_0x0011223344556677.maxMs") == nil {
		t.Error("the slowest plan, read once, was left out")
	}
}

func TestSQLWaitTotalSeriesOnlyWhenAskedFor(t *testing.T) {
	samples := []blackbox.SQLSample{{T: at(1), Kind: "waits",
		Waits:    []bbsql.Waits{{WaitType: "THREADPOOL", DeltaMs: 700, DeltaTasks: 2}},
		WaitsAll: &bbsql.Waits{WaitType: bbsql.WaitTypeAll, DeltaMs: 9000, DeltaTasks: 40}}}
	for _, l := range extraSeries(samples, nil).Lines {
		if strings.Contains(l.Key, "waitTotals") || strings.Contains(l.Key, bbsql.WaitTypeAll) {
			t.Errorf("the plain answer drew %s", l.Key)
		}
	}
	asked := extraSeries(samples, map[string]bool{"waitTotals": true})
	for _, key := range []string{"sqlDmv.waitTotals.waitMs", "sqlDmv.waitTotals.threadpoolMs"} {
		if lineOf(asked, key) == nil {
			t.Errorf("%s was not drawn", key)
		}
	}
}
