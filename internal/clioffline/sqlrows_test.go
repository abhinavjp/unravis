package clioffline

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

var sqlRowsT0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func TestSQLFiguresKeepOnlyTheBusiestWaitTypesOfOneSample(t *testing.T) {
	var waits []bbsql.Waits
	for i := 0; i < 60; i++ {
		waits = append(waits, bbsql.Waits{WaitType: "W" + strconv.Itoa(i), DeltaMs: uint64(i + 1), DeltaTasks: 1})
	}
	f := SQLFigures(&blackbox.SQLSample{T: sqlRowsT0, Kind: "waits", Waits: waits})
	if len(f) != 2*sqlMaxWaitLines {
		t.Fatalf("%d figures, want %d", len(f), 2*sqlMaxWaitLines)
	}
	if _, ok := f["waits.W59.deltaMs"]; !ok {
		t.Error("the busiest wait type is missing")
	}
	if _, ok := f["waits.W0.deltaMs"]; ok {
		t.Error("the quietest wait type was kept")
	}
}

func TestSQLFiguresNeverInventAReading(t *testing.T) {
	for _, s := range []blackbox.SQLSample{
		{T: sqlRowsT0, Kind: "waits"},      // no rows: ambiguous, left missing
		{T: sqlRowsT0, Kind: "schedulers"}, // no payload
		{T: sqlRowsT0, Kind: "tempdb"},
		{T: sqlRowsT0, Kind: "filestats"},
		{T: sqlRowsT0, Kind: "ag"},
	} {
		if f := SQLFigures(&s); len(f) != 0 {
			t.Errorf("%s: %v", s.Kind, f)
		}
	}
	// A cut sample gives no blocked count and no not-granted count: the dropped rows are the small groups.
	f := SQLFigures(&blackbox.SQLSample{T: sqlRowsT0, Kind: "waiting", Truncated: true, Waiting: []bbsql.Waiting{{WaitType: "LCK_M_S", Tasks: 2, Blocked: 1}}})
	if _, ok := f["waiting.blocked"]; ok || f["waiting.tasks"] != 2 {
		t.Errorf("cut waiting sample: %v", f)
	}
	f = SQLFigures(&blackbox.SQLSample{T: sqlRowsT0, Kind: "locks", Truncated: true, Locks: []bbsql.LockCount{{DB: 1, Type: "KEY", Status: "WAIT", Count: 1}}})
	if _, ok := f["locks.notGranted"]; ok || f["locks.total"] != 1 {
		t.Errorf("cut locks sample: %v", f)
	}
}

// SQLFigures of a bb:blocking sample (BL-1172) gives the shared blackbox.SQLBlockingFigures keys under the sqlDmv group,
// the same way it already does for bb:waiting and bb:locks.
func TestSQLFiguresBlockingChain(t *testing.T) {
	f := SQLFigures(&blackbox.SQLSample{T: sqlRowsT0, Kind: "blocking", Blocking: []bbsql.ChainRow{
		{Blocking: bbsql.Blocking{SPID: 10, Blocker: 100, WaitType: "LCK_M_X", WaitMs: 900, Class: "KEY"}, Depth: 1, Head: 100},
		{Blocking: bbsql.Blocking{SPID: 20, Blocker: 100, WaitType: "LCK_M_S", WaitMs: 300, Class: "PAGE"}, Depth: 1, Head: 100},
	}})
	want := map[string]float64{
		"blocking.tasks": 2, "blocking.heads": 1, "blocking.maxWaitMs": 900, "blocking.maxDepth": 1, "blocking.cycles": 0,
		"blockingByClass.KEY.tasks": 1, "blockingByClass.PAGE.tasks": 1,
		"blockingByHead.s100.blocked": 2, "blockingByHead.s100.maxWaitMs": 900, "blockingByHead.s100.maxDepth": 1,
	}
	if len(f) != len(want) {
		t.Fatalf("figures = %v, want %v", f, want)
	}
	for k, v := range want {
		if f[k] != v {
			t.Errorf("%s = %v, want %v", k, f[k], v)
		}
	}
}

func TestSQLRowBuilderCollapsesRepeatedEventsAndTheLargerDurationWins(t *testing.T) {
	ev := func(ms uint64) blackbox.SQLSample {
		return blackbox.SQLSample{T: sqlRowsT0.Add(time.Minute), Kind: "health", Health: []bbsql.HealthEvent{{Kind: bbsql.HealthLongWait, T: sqlRowsT0.Add(30 * time.Second), Ms: ms}}}
	}
	b := NewSQLRowBuilder(sqlRowsT0, sqlRowsT0.Add(time.Hour), []string{SQLHealthGroup})
	b.Add([]blackbox.SQLSample{ev(18000)})
	b.Add([]blackbox.SQLSample{ev(21000), ev(5000)})
	rows := b.Health()
	if len(rows) != 1 || rows[0].Figures["longWaitMaxMs"] != 21000 || rows[0].Figures["longWaits"] != 1 {
		t.Fatalf("rows %+v", rows)
	}
}

func TestSQLGroupNamesAreTheThreeOfTheChart(t *testing.T) {
	for _, g := range []string{"sqlDmv", "sqlDmv.health", "sqlDmv.qhash"} {
		if !IsSQLGroup(g) {
			t.Errorf("%s", g)
		}
	}
	for _, g := range blackbox.SQLExtraSelectors() { // the sub-selectors of the SQL extras (GAP-10)
		if !IsSQLGroup(g) || !strings.Contains(strings.Join(OpsGroupNames(), ","), g) {
			t.Errorf("%s is not a SQL group", g)
		}
	}
	for _, g := range []string{"", "sqlHost", "sqlDmv.", "sqlDmv.other", "SQLDMV", "sqlDmv.mem", "memory"} {
		if IsSQLGroup(g) {
			t.Errorf("%q must not be a SQL group", g)
		}
	}
	if all := strings.Join(OpsGroupNames(), ","); !strings.Contains(all, "sqlDmv.health") || !strings.Contains(all, "cpu") {
		t.Errorf("%s", all)
	}
}

// The ops reader gives the head blockers and maintenance requests of bb:requests as the sqlDmv.blocking row and the database options of
// bb:factsdb as the sqlDmv.dbOptions row, only when those groups are asked for; the plain sqlDmv row keeps its own figures only.
func TestSQLRowsBlockingAndDBOptions(t *testing.T) {
	sid, hash, pct := uint32(52), "0x00AB00CD00EF0011", 10.0
	samples := []blackbox.SQLSample{
		{T: sqlRowsT0, Kind: "requests", Requests: []bbsql.Requests{
			{WaitType: "LCK_M_X", Tasks: 2, Blocked: 2, HeadBlockers: 1, MaxBlockMs: 700, HeadSessionID: &sid, HeadQueryHash: &hash},
			{WaitType: "BACKUPIO", Tasks: 1, MaintOps: 1, MaintMaxPct: &pct},
		}},
		{T: sqlRowsT0, Kind: "factsdb", FactsDB: []bbsql.FactsDB{{DatabaseID: 5, Recovery: 1, PageVerify: 2, QueryStore: 1, AutoCreate: 1, AutoUpdate: 1}}},
	}
	rows := NewSQLRowBuilder(sqlRowsT0, sqlRowsT0.Add(time.Hour), []string{SQLGroup, "sqlDmv.blocking", "sqlDmv.dbOptions"}).Add(samples)
	by := map[string]map[string]float64{}
	for _, r := range rows {
		by[r.Group] = r.Figures
	}
	if by["sqlDmv.blocking"]["headBlocker.s52_"+hash+".maxBlockMs"] != 700 || by["sqlDmv.blocking"]["maint.ops"] != 1 || by["sqlDmv.blocking"]["maint.maxPct"] != 10 {
		t.Errorf("blocking row = %v", by["sqlDmv.blocking"])
	}
	if by["sqlDmv.dbOptions"]["factsDb.queryStoreOn"] != 1 || by["sqlDmv.dbOptions"]["factsDb.db5.queryStore"] != 1 {
		t.Errorf("dbOptions row = %v", by["sqlDmv.dbOptions"])
	}
	for k := range by[SQLGroup] {
		if blackbox.SQLExtraSelectorOf(k) != "" {
			t.Errorf("the plain row holds the extra figure %s", k)
		}
	}
	if by[SQLGroup]["requests.tasks"] != 3 {
		t.Errorf("plain row = %v", by[SQLGroup])
	}
	plain := NewSQLRowBuilder(sqlRowsT0, sqlRowsT0.Add(time.Hour), []string{SQLGroup}).Add(samples)
	for _, r := range plain {
		if r.Group != SQLGroup {
			t.Errorf("a plain read gave the row %s", r.Group)
		}
	}
}

// BL-1172 item 11: a quiet pair that flipped plan is served by its plan lines though it is only seventh by CPU, and the three
// selections (cost, longest, plan) are chosen apart and fit the 40-line cap.
func TestSQLQueryFiguresServeAQuietPlanFlipApart(t *testing.T) {
	var qs []bbsql.QHash
	for i := 1; i <= 5; i++ {
		qs = append(qs, bbsql.QHash{Hash: "0x" + strings.Repeat(strconv.Itoa(i), 16), Execs: 1, CPUUs: uint64(100000 - i*1000), ElapsedUs: 5, Reads: 1,
			ExecsCum: 5, CPUUsCum: 5, ElapsedUsCum: 5, ReadsCum: 5, MaxElapsedUs: uint64(1000 * i), MaxCPUUs: 7, PlanCreated: 1765900800})
	}
	const h, planA, planB = "0x7777777777777777", "0x1111111111111111", "0x2222222222222222"
	qs = append(qs,
		bbsql.QHash{Hash: h, PlanHash: planA, Execs: 1, CPUUs: 10, ExecsCum: 5, Plans: 2},
		bbsql.QHash{Hash: h, PlanHash: planB, ExecsCum: 1, PlanChange: true, Plans: 2})
	f := sqlQueryFigures(&blackbox.SQLSample{T: sqlRowsT0, Kind: "qhash", QHashes: qs})
	for name, want := range map[string]float64{
		"qhash." + h + "." + planB + ".qPlanChange": 1, "qhash." + h + "." + planB + ".qPlans": 2,
		"qhash." + h + "." + planA + ".qPlanChange": 0, "qhash." + h + "." + planA + ".qPlans": 2,
	} {
		if got, ok := f[name]; !ok || got != want {
			t.Errorf("%s = %v (present %v), want %v", name, got, ok, want)
		}
	}
	if _, ok := f["qhash."+h+"."+planB+".qCpuUs"]; ok {
		t.Error("the quiet flipping pair got cost lines")
	}
	if len(f) != 40 {
		t.Errorf("%d lines, want exactly the 40 of 3 cost x 8, 3 longest x 4 and 2 plan x 2", len(f))
	}
}

// A kind the SQL extras can draw must become rows here too: the builder once kept its own list of kinds, so sqlDmv.cpu, sqlDmv.upkeep and
// sqlDmv.jobs answered with no rows on `ops blackbox` while the recorder wrote them (found while proving BL-1172's Query Store lines).
func TestSQLRowBuilderGivesRowsForEveryExtraKind(t *testing.T) {
	age, idle, state := int64(48), uint8(20), uint8(2)
	samples := map[string]blackbox.SQLSample{
		"mem":         {Mem: &bbsql.Mem{ProcKb: 1}},
		"memclerks":   {MemClerks: []bbsql.MemClerk{{Type: "CACHESTORE_SQLCP", PagesKb: 1}}},
		"grants":      {Grants: &bbsql.Grants{Total: 1}},
		"workers":     {Workers: &bbsql.Workers{Total: 1}},
		"perfctr":     {Perf: []bbsql.PerfCounter{{K: "bm.ple", V: 300}}},
		"cpusplit":    {CPU: &bbsql.CPUSplit{SQLPct: 35, IdlePct: &idle}},
		"backups":     {Backups: []bbsql.Backup{{DatabaseID: 5, Model: 3, FullMin: &age}}},
		"checkdb":     {CheckDB: []bbsql.CheckDB{{DatabaseID: 5, AgeHours: &age}}},
		"suspect":     {Suspect: []bbsql.SuspectPages{{DatabaseID: 5, Type: 2, Pages: 3, AgeMin: 12}}},
		"jobfails":    {JobFails: []bbsql.JobFailure{{Job: "7d2904ad", StartAgo: 100, Duration: 5}}},
		"jobsrunning": {JobsRunning: []bbsql.JobRunning{{Job: "cb6f0406", Seconds: 900}}},
		"querystore":  {QueryStore: &bbsql.QueryStore{DatabaseID: 5, Outcome: bbsql.QueryStoreRead, State: &state}},
	}
	for _, sel := range blackbox.SQLExtraSelectors() {
		for _, kind := range blackbox.SQLExtraKindsOf(sel) {
			s, ok := samples[kind]
			if !ok {
				continue
			}
			s.Kind, s.T = kind, sqlRowsT0
			if len(blackbox.SQLExtraFigures(&s)) == 0 {
				t.Errorf("the %s sample of this test draws nothing", kind)
			}
			rows := NewSQLRowBuilder(sqlRowsT0, sqlRowsT0.Add(time.Hour), []string{sel}).Add([]blackbox.SQLSample{s})
			if kind == "perfctr" && sel != "sqlDmv.perfBuffer" {
				continue // one counter, one family
			}
			if len(rows) != 1 || rows[0].Group != sel {
				t.Errorf("%s of %s gave rows %+v, want one row", kind, sel, rows)
			}
		}
	}
}

// BL-1590: the daily server facts and settings are the sqlDmv.cpu row, beside the processor split.
func TestSQLRowsDailyServerFacts(t *testing.T) {
	model, set := uint8(2), int64(50)
	samples := []blackbox.SQLSample{
		{T: sqlRowsT0.Add(time.Minute), Kind: "facts", Facts: &bbsql.Facts{Version: "16.0.1", CPUs: 8, Schedulers: 4, MemModel: &model}},
		{T: sqlRowsT0.Add(time.Minute), Kind: "factscfg", FactsCfg: []bbsql.FactsCfg{{ID: 1538, Value: 5, Set: &set}}},
	}
	rows := NewSQLRowBuilder(sqlRowsT0, sqlRowsT0.Add(time.Hour), []string{"sqlDmv.cpu"}).Add(samples)
	if len(rows) != 1 || rows[0].Group != "sqlDmv.cpu" {
		t.Fatalf("rows = %+v", rows)
	}
	for key, want := range map[string]float64{"server.processorsUnused": 4, "server.memoryModel": 2, "settings.pending": 1, "settings.c1538.configured": 50} {
		if got := rows[0].Figures[key]; got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	if rows := NewSQLRowBuilder(sqlRowsT0, sqlRowsT0.Add(time.Hour), []string{SQLGroup}).Add(samples); len(rows) != 0 {
		t.Errorf("the plain group gave %+v", rows)
	}
}

func TestSQLRowsWaitTotalsOnlyWhenAskedFor(t *testing.T) {
	samples := []blackbox.SQLSample{{T: sqlRowsT0.Add(time.Minute), Kind: "waits",
		Waits:    []bbsql.Waits{{WaitType: "THREADPOOL", DeltaMs: 700, DeltaTasks: 2}},
		WaitsAll: &bbsql.Waits{WaitType: bbsql.WaitTypeAll, DeltaMs: 9000, DeltaTasks: 40}}}
	build := func(group string) []SQLRow {
		return NewSQLRowBuilder(sqlRowsT0, sqlRowsT0.Add(time.Hour), []string{group}).Add(samples)
	}
	rows := build("sqlDmv.perfLocking")
	if len(rows) != 1 || rows[0].Group != "sqlDmv.perfLocking" || rows[0].Figures["waitTotals.waitMs"] != 9000 || rows[0].Figures["waitTotals.threadpoolMs"] != 700 {
		t.Fatalf("rows = %+v", rows)
	}
	for _, r := range build(SQLGroup) {
		for key := range r.Figures {
			if strings.HasPrefix(key, "waitTotals.") || strings.Contains(key, bbsql.WaitTypeAll) {
				t.Errorf("the plain group gave %s", key)
			}
		}
	}
}
