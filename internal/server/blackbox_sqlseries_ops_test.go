package server

import (
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clioffline"
)

// The one-shot ops reader (`unravis ops blackbox --group sqlDmv`) and the chart series name the SQL figures alike, so one name means
// one thing on every door. This test feeds the same samples to both and compares the names and the values.
func TestOpsReaderSQLFiguresHaveTheNamesAndValuesOfTheChartLines(t *testing.T) {
	headHash := "0x0011223344556677"
	s := []blackbox.SQLSample{
		{T: at(1), Kind: "requests", Requests: []bbsql.Requests{
			{WaitType: "RUNNING", Tasks: 5}, {WaitType: "LCK_M_X", Tasks: 3, MaxWaitMs: 900, Blocked: 3, HeadBlockers: 1, MaxBlockMs: 800}}},
		{T: at(1), Kind: "waits", Waits: []bbsql.Waits{{WaitType: "PAGEIOLATCH_SH", DeltaMs: 1200, DeltaTasks: 40}, {WaitType: "WRITELOG", DeltaMs: 10, DeltaTasks: 2}}},
		{T: at(1), Kind: "schedulers", Schedulers: &bbsql.Schedulers{CurrentTasks: 12, RunnableTasks: 2}},
		{T: at(1), Kind: "semaphores", Semaphores: []bbsql.Semaphores{{PoolID: i32(2), ResourceSemaphoreID: 1, Grantees: 3, Waiters: 4, Forced: i32(1), Timeouts: i32(0)}}},
		{T: at(1), Kind: "tempdb", Tempdb: &bbsql.Tempdb{InternalPages: 100, UserPages: 200}},
		{T: at(1), Kind: "filestats", FileStats: []bbsql.FileStats{
			{DatabaseID: 5, FileID: 1, ReadStallMs: 100, WriteStallMs: 30, Reads: 50, Writes: 10},
			{DatabaseID: 6, FileID: 2, ReadStallMs: 20, WriteStallMs: 10, Reads: 50, Writes: 10}}},
		{T: at(1), Kind: "ag", AG: []bbsql.AG{{DatabaseID: 5, SyncState: 2}, {DatabaseID: 6, SyncState: 0}}},
		{T: at(1), Kind: "waiting", Waiting: []bbsql.Waiting{
			{WaitType: "LCK_M_S", Tasks: 4, MaxMs: 700, Blocked: 3, Blockers: 1, MaxBlockMs: 650}, {WaitType: "CXPACKET", Tasks: 1, MaxMs: 20}}},
		{T: at(1), Kind: "locks", Locks: []bbsql.LockCount{
			{DB: 5, Type: "KEY", Mode: "X", Status: "GRANT", Count: 10}, {DB: 5, Type: "KEY", Mode: "X", Status: "WAIT", Count: 2}, {DB: 7, Type: "PAGE", Mode: "S", Status: "GRANT", Count: 4}}},
		{T: at(1), Kind: "blocking", Blocking: bbsql.ChainDepth([]bbsql.Blocking{
			{SPID: 61, Blocker: 60, WaitType: "LCK_M_X", WaitMs: 800, Class: "KEY", BlockerQHash: &headHash},
			{SPID: 62, Blocker: 61, WaitType: "LCK_M_S", WaitMs: 300, Class: "PAGE"}})},
		{T: at(1), Kind: "qhash", QHashes: []bbsql.QHash{
			{Hash: "0x0011223344556677", PlanHash: "0xFFEEDDCCBBAA9988", Execs: 4, CPUUs: 900, ElapsedUs: 1500, Reads: 70, ExecsCum: 40, CPUUsCum: 9000, ElapsedUsCum: 15000, ReadsCum: 700,
				MaxElapsedUs: 41_000_000, MaxCPUUs: 39_000_000, PlanCreated: 1765900800, NewRecord: true},
			// Four busier pairs by CPU and one quiet pair that ran longest (blocked, almost no CPU): the cost lines go to the three busiest by
			// CPU and the longest-execution lines are picked on their own, so both doors must choose the same pairs for both sets.
			{Hash: "0x1111111111111111", Execs: 1, CPUUs: 90000, ElapsedUs: 91000, Reads: 7, ExecsCum: 5, CPUUsCum: 900000, ElapsedUsCum: 910000, ReadsCum: 70, MaxElapsedUs: 120000, MaxCPUUs: 90000, PlanCreated: 1765900800},
			{Hash: "0x2222222222222222", Execs: 1, CPUUs: 80000, ElapsedUs: 81000, Reads: 7, ExecsCum: 5, CPUUsCum: 800000, ElapsedUsCum: 810000, ReadsCum: 70, MaxElapsedUs: 110000, MaxCPUUs: 80000, PlanCreated: 1765900800},
			{Hash: "0x3333333333333333", Execs: 1, CPUUs: 70000, ElapsedUs: 71000, Reads: 7, ExecsCum: 5, CPUUsCum: 700000, ElapsedUsCum: 710000, ReadsCum: 70, MaxElapsedUs: 100000, MaxCPUUs: 70000, PlanCreated: 1765900800},
			{Hash: "0x4444444444444444", Execs: 1, CPUUs: 60000, ElapsedUs: 61000, Reads: 7, ExecsCum: 5, CPUUsCum: 600000, ElapsedUsCum: 610000, ReadsCum: 70, MaxElapsedUs: 90000, MaxCPUUs: 60000, PlanCreated: 1765900800},
			{Hash: "0x9999999999999999", Execs: 1, CPUUs: 100, ElapsedUs: 41_000_000, Reads: 1, ExecsCum: 5, CPUUsCum: 500, ElapsedUsCum: 41_000_500, ReadsCum: 3, MaxElapsedUs: 41_000_000, MaxCPUUs: 100, PlanCreated: 1765900800, NewRecord: true},
			// A quiet query hash with two plans, one of which just appeared (a flip): the plan lines are a third, separate selection.
			{Hash: "0x7777777777777777", PlanHash: "0x1111111111111111", Execs: 1, CPUUs: 10, ExecsCum: 5, CPUUsCum: 50, Plans: 2},
			{Hash: "0x7777777777777777", PlanHash: "0x2222222222222222", ExecsCum: 1, CPUUsCum: 5, PlanChange: true, Plans: 2}}},
	}
	series := map[string]float64{}
	for _, l := range sqlAns(s, blackbox.SQLReadReport{Files: 1, Samples: len(s)}).Lines {
		if strings.HasPrefix(l.Key, "sqlDmv.") && !strings.HasPrefix(l.Key, "sqlDmv.health.") && len(l.Points) == 1 {
			series[l.Key] = l.Points[0][1]
		}
	}
	rows := map[string]float64{}
	b := clioffline.NewSQLRowBuilder(sqlSeriesT0, sqlSeriesT0.Add(time.Hour), []string{clioffline.SQLGroup, clioffline.SQLQhashGroup})
	for _, r := range b.Add(s) {
		for k, v := range r.Figures {
			rows["sqlDmv."+k] = v
		}
	}
	var onlySeries, onlyRows, differ []string
	for k, v := range series {
		if rv, ok := rows[k]; !ok {
			onlySeries = append(onlySeries, k)
		} else if rv < v-0.0001 || rv > v+0.0001 {
			differ = append(differ, k)
		}
	}
	for k := range rows {
		if _, ok := series[k]; !ok {
			onlyRows = append(onlyRows, k)
		}
	}
	sort.Strings(onlySeries)
	sort.Strings(onlyRows)
	sort.Strings(differ)
	if len(onlySeries)+len(onlyRows)+len(differ) > 0 {
		t.Errorf("the chart lines and the ops figures differ.\nonly in the chart: %v\nonly in the ops reader: %v\nsame name, other value: %v", onlySeries, onlyRows, differ)
	}
	if len(rows) < 40 {
		t.Errorf("only %d figures compared: the fixture lost a kind", len(rows))
	}
	for k, want := range map[string]float64{
		"sqlDmv.qhash.0x7777777777777777.0x2222222222222222.qPlanChange": 1, "sqlDmv.qhash.0x7777777777777777.0x2222222222222222.qPlans": 2,
		"sqlDmv.qhash.0x7777777777777777.0x1111111111111111.qPlanChange": 0, "sqlDmv.qhash.0x7777777777777777.0x1111111111111111.qPlans": 2,
	} {
		if sv, ok := series[k]; !ok || sv != want {
			t.Errorf("chart line %s = %v (present %v), want %v", k, sv, ok, want)
		}
		if rv, ok := rows[k]; !ok || rv != want {
			t.Errorf("ops figure %s = %v (present %v), want %v", k, rv, ok, want)
		}
	}
}

// The same holds for the SQL extras: every selector of the ops reader gives the figures of the chart lines of its families, under the
// same names and with the same values, and plain sqlDmv gives none of them.
func TestOpsReaderSQLExtraFiguresHaveTheNamesAndValuesOfTheChartLines(t *testing.T) {
	s := extraFixture()
	a := extraSeries(s, allFamilies())
	series := map[string]float64{}
	for _, l := range a.Lines {
		if blackbox.SQLExtraSelectorOf(l.Key) != "" && len(l.Points) == 1 {
			series[l.Key] = l.Points[0][1]
		}
	}
	rows := map[string]float64{}
	b := clioffline.NewSQLRowBuilder(sqlSeriesT0, sqlSeriesT0.Add(time.Hour), blackbox.SQLExtraSelectors())
	for _, r := range b.Add(s) {
		if !blackbox.IsSQLExtraSelector(r.Group) {
			t.Errorf("a row of group %q", r.Group)
		}
		for k, v := range r.Figures {
			if blackbox.SQLExtraSelectorOf(k) != r.Group {
				t.Errorf("figure %s is in the rows of %s", k, r.Group)
			}
			rows["sqlDmv."+k] = v
		}
	}
	for k, v := range series {
		if rv, ok := rows[k]; !ok || rv < v-0.0001 || rv > v+0.0001 {
			t.Errorf("%s: chart %v, ops %v (present %v)", k, v, rv, ok)
		}
	}
	for k := range rows {
		if _, ok := series[k]; !ok {
			t.Errorf("%s only in the ops reader", k)
		}
	}
	if len(rows) < 50 {
		t.Errorf("only %d figures compared: the fixture lost a kind", len(rows))
	}
	// Plain sqlDmv never carries them.
	plain := clioffline.NewSQLRowBuilder(sqlSeriesT0, sqlSeriesT0.Add(time.Hour), []string{clioffline.SQLGroup})
	for _, r := range plain.Add(s) {
		for k := range r.Figures {
			if blackbox.SQLExtraSelectorOf(k) != "" {
				t.Errorf("plain sqlDmv carries %s", k)
			}
		}
	}
}
