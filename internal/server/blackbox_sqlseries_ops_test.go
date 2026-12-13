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
		{T: at(1), Kind: "qhash", QHashes: []bbsql.QHash{
			{Hash: "0x0011223344556677", PlanHash: "0xFFEEDDCCBBAA9988", Execs: 4, CPUUs: 900, ElapsedUs: 1500, Reads: 70, ExecsCum: 40, CPUUsCum: 9000, ElapsedUsCum: 15000, ReadsCum: 700}}},
	}
	// BL-1130/1133: every Everything-tier kind and the head-blocker and maintenance parts of
	// bb:requests, on both doors under the same names.
	// The fixture's own bb:requests sample (head blocker, backup running) replaces the one above:
	// two requests samples at one time would be averaged by the chart and merged by the rows.
	s = append(s[1:], sqlEverythingFixture(at(1))...)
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
	if len(rows) < 150 {
		t.Errorf("only %d figures compared: the fixture lost a kind", len(rows))
	}
}

// sqlEverythingFixture is one sample of every Everything-tier kind plus a bb:requests
// sample with a head blocker and a backup running, all at t.
func sqlEverythingFixture(t time.Time) []blackbox.SQLSample {
	u32 := func(v uint32) *uint32 { return &v }
	u64 := func(v uint64) *uint64 { return &v }
	i64 := func(v int64) *int64 { return &v }
	u8 := func(v uint8) *uint8 { return &v }
	hash, pct := "0x0011223344556677", 37.0
	return []blackbox.SQLSample{
		{T: t, Kind: "requests", Requests: []bbsql.Requests{
			{WaitType: "LCK_M_X", Tasks: 2, Blocked: 2, HeadBlockers: 1, MaxBlockMs: 7000, HeadSessionID: u32(61), HeadQueryHash: &hash},
			{WaitType: "BACKUPIO", Tasks: 1, MaintOps: 1, MaintMaxPct: &pct}}},
		{T: t, Kind: "latches", Latches: []bbsql.Latches{{Class: "BUFFER", DeltaWaits: 4, DeltaMs: 30}}},
		{T: t, Kind: "trans", Trans: &bbsql.Trans{Open: 2, OldestSec: 60, RollingBack: 1}},
		{T: t, Kind: "grants", Grants: &bbsql.Grants{Total: 2, Waiting: 1, RequestedKb: 10, GrantedKb: 8, UsedKb: 4, MaxWaitMs: 90}},
		{T: t, Kind: "mem", Mem: &bbsql.Mem{ProcKb: 100, UtilPct: 90, PageFaults: u64(5), SysTotalKb: 1000, SysAvailKb: 200}},
		{T: t, Kind: "memclerks", MemClerks: []bbsql.MemClerk{{Type: "MEMORYCLERK_SQLBUFFERPOOL", PagesKb: 50, VmKb: 1}}},
		{T: t, Kind: "conns", Conns: &bbsql.Conns{Total: 9, User: 7, Running: 1, Sleeping: 6, InTran: 1, IdleTranMaxSec: 30}},
		{T: t, Kind: "workers", Workers: &bbsql.Workers{Total: 20, Running: 2, Runnable: 1, Suspended: 15}},
		{T: t, Kind: "rg", Pools: []bbsql.ResourcePool{{PoolID: 2, CPUMs: u64(40), UsedKb: 64, TargetKb: 128, Waiters: 1, Active: 2}}},
		{T: t, Kind: "perfctr", PerfCounters: []bbsql.PerfCounter{{K: "bm.ple", V: 900}, {K: "bm.hit", V: 9990}, {K: "ss.batches", V: 99}, {K: "tx.vgen", V: 30, Ms: i64(30000)},
			{K: "lk.waitms", V: 600, Ms: i64(30000)}, {K: "db.trans", V: 12, Ms: i64(30000)}, {K: "db.trans", V: 7, DB: u32(5), Ms: i64(28000)}}},
		{T: t, Kind: "pendingio", PendingIO: &bbsql.PendingIO{Total: 2, Disk: 1, InOS: 1}},
		{T: t, Kind: "agdetail", AGDetail: []bbsql.AGDetail{{DatabaseID: 5, Local: 1, Health: u8(1), SendQKb: u64(3), RedoQKb: u64(4), SendRate: u64(1), RedoRate: u64(2)}}},
		{T: t, Kind: "facts", Facts: &bbsql.Facts{Version: "15.0.4345.5", EngineEdition: 2, CPUs: 4, HTRatio: 4, Schedulers: 4, MaxWorkers: 512, PhysKb: 8000, TargetKb: 6000, UptimeSec: 600}},
		{T: t, Kind: "factsdb", FactsDB: []bbsql.FactsDB{{DatabaseID: 5, Compat: 150, Recovery: 1, PageVerify: 2, AutoShrink: 1, AutoCreate: 1, AutoUpdate: 1}}},
		{T: t, Kind: "factscfg", FactsCfg: []bbsql.FactsCfg{{ID: 1539, Value: 4}, {ID: 1538, Value: 50}, {ID: 1544, Value: 6144}}},
	}
}
