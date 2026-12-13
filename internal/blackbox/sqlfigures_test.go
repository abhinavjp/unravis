package blackbox

import (
	"sort"
	"strconv"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
)

func figsOfLine(t *testing.T, kind string) map[string]float64 {
	t.Helper()
	s, res := decodeSQLLine([]byte(sqlExtraLine(kind, sqlExtraGoodRows[kind])))
	if res != sqlLineOK {
		t.Fatalf("%s: %v", kind, res)
	}
	return SQLExtraFigures(&s, nil)
}

// BL-1130: every Everything-tier kind gives figures under its own kind prefix, with the
// stored units turned into bytes, and identities only in the names.
func TestSQLExtraFiguresOfEveryKind(t *testing.T) {
	want := map[string]map[string]float64{
		"latches":   {"latches.waits": 6, "latches.waitMs": 40, "latches.byClass.BUFFER.waits": 1, "latches.byClass.ACCESS_METHODS_DATASET_PARENT.waitMs": 40},
		"trans":     {"trans.open": 3, "trans.oldestSec": 120, "trans.rollingBack": 0},
		"grants":    {"grants.total": 4, "grants.requestedBytes": 2048 * 1024, "grants.maxWaitMs": 300},
		"mem":       {"mem.processBytes": 8000 * 1024, "mem.utilizationPct": 97, "mem.pageFaults": 12, "mem.systemHighSignal": 1},
		"memclerks": {"memclerks.byType.MEMORYCLERK_SQLBUFFERPOOL.pagesBytes": 4000 * 1024, "memclerks.topTotalBytes": 4310 * 1024},
		"conns":     {"conns.total": 40, "conns.idleInTransactionSec": 90},
		"workers":   {"workers.total": 60, "workers.preemptive": 2},
		"rg":        {"rg.pools": 2, "rg.pool2.usedBytes": 3000 * 1024, "rg.pool2.cpuMs": 500, "rg.pool1.targetBytes": 200 * 1024},
		"perfctr":   {"perfctr.bm.pleSec": 3000, "perfctr.bm.hitPct": 99.5, "perfctr.db.transactionsPerSec": 2, "perfctr.byDb.db5.transactionsPerSec": 1.5, "perfctr.byDb.db5.dataFileBytes": 1024 * 1024},
		"pendingio": {"pendingio.total": 3, "pendingio.inOs": 1},
		"agdetail":  {"agdetail.replicas": 2, "agdetail.suspended": 1, "agdetail.sendQueueBytes": 10 * 1024, "agdetail.byDb.db5.redoRateBytesPerSec": 7 * 1024, "agdetail.byDb.db5.health": 2, "agdetail.byDb.db6.suspended": 1},
		"facts":     {"facts.versionMajor": 16, "facts.versionBuild": 4135, "facts.cpus": 8, "facts.physicalMemoryBytes": 16000000 * 1024, "facts.uptimeSec": 86400},
		"factsdb":   {"factsdb.databases": 2, "factsdb.autoShrinkOn": 1, "factsdb.recoveryFull": 1, "factsdb.recoverySimple": 1, "factsdb.byDb.db5.compatLevel": 150, "factsdb.byDb.db1.recoveryModel": 3},
		"factscfg":  {"factscfg.maxDegreeOfParallelism": 8, "factscfg.maxServerMemoryBytes": 12288 << 20, "factscfg.settings": 3, "factscfg.unnamed": 1},
	}
	if len(want) != len(SQLExtraFigureKinds) {
		t.Fatalf("test covers %d kinds, SQLExtraFigureKinds has %d", len(want), len(SQLExtraFigureKinds))
	}
	for _, kind := range SQLExtraFigureKinds {
		got := figsOfLine(t, kind)
		for k, v := range want[kind] {
			if g, ok := got[k]; !ok || g != v {
				t.Errorf("%s: %s = %v (present %v), want %v", kind, k, g, ok, v)
			}
		}
		for k := range got {
			if !strings.HasPrefix(k, kind+".") {
				t.Errorf("%s: figure %s is not under the kind prefix", kind, k)
			}
		}
	}
	// A delta the writer left out (first reading) is absent, never 0.
	if _, ok := figsOfLine(t, "rg")["rg.pool1.cpuMs"]; ok {
		t.Errorf("rg pool1 has no delta yet, but a cpuMs line was drawn")
	}
	if _, ok := figsOfLine(t, "agdetail")["agdetail.byDb.db6.health"]; ok {
		t.Errorf("an unread health became a value")
	}
}

// R-07: a per-second perfctr counter is its difference over the elapsed seconds between
// the two reads, in a figure named ...PerSec; KB rates become bytes per second; a rate row
// from a line written before the elapsed time existed has no figure (never the raw
// difference, never 0); a running count stays a count since the previous reading.
func TestSQLPerfctrRatesArePerSecond(t *testing.T) {
	ms := func(v int64) *int64 { return &v }
	db := uint32(7)
	s := SQLSample{Kind: "perfctr", PerfCounters: []bbsql.PerfCounter{
		{K: "ss.batches", V: 900, Ms: ms(30000)},
		{K: "lk.deadlocks", V: 0, Ms: ms(29500)},
		{K: "tx.vgen", V: 60, Ms: ms(30000)},
		{K: "db.logbytes", V: 3000, DB: &db, Ms: ms(15000)},
		{K: "lk.waits", V: 120},
		{K: "db.loggrow", V: 2, DB: &db},
	}}
	keep := SQLExtraKeep([]SQLSample{s})
	f := SQLExtraFigures(&s, &keep)
	want := map[string]float64{
		"perfctr.ss.batchRequestsPerSec":         30,
		"perfctr.lk.deadlocksPerSec":             0, // a real quiet interval reads 0
		"perfctr.tx.versionGeneratedBytesPerSec": 2 * 1024,
		"perfctr.byDb.db7.logFlushedBytesPerSec": 200,
		"perfctr.byDb.db7.logGrowths":            2,
	}
	for k, v := range want {
		if g, ok := f[k]; !ok || g != v {
			t.Errorf("%s = %v (present %v), want %v", k, g, ok, v)
		}
	}
	for k := range f {
		if strings.HasPrefix(k, "perfctr.lk.waits") {
			t.Errorf("a rate with no elapsed time was drawn: %s", k)
		}
	}
	if len(f) != len(want) {
		t.Errorf("figures = %v", f)
	}
}

// An option SQL Server reported as NULL (stored 255) is unreadable: no line, not counted.
func TestSQLFactsDBUnreadableIsAbsent(t *testing.T) {
	s := SQLSample{Kind: "factsdb", FactsDB: []bbsql.FactsDB{{DatabaseID: 9, Compat: 255, Recovery: 255, State: 255, PageVerify: 255, Snapshot: 255, Access: 255, AutoCreate: 1, AutoUpdate: 1}}}
	f := SQLExtraFigures(&s, nil)
	for _, k := range []string{"factsdb.byDb.db9.compatLevel", "factsdb.byDb.db9.recoveryModel", "factsdb.byDb.db9.state", "factsdb.byDb.db9.pageVerify"} {
		if _, ok := f[k]; ok {
			t.Errorf("%s drawn from an unreadable option", k)
		}
	}
	if f["factsdb.notOnline"] != 0 || f["factsdb.pageVerifyNotChecksum"] != 0 {
		t.Errorf("unreadable options were counted: %v", f)
	}
}

// Keyed lists are cut to their busiest members; the window-wide choice is the chart's.
func TestSQLExtraKeepCutsKeyedLists(t *testing.T) {
	var ls []bbsql.Latches
	for i := 0; i < 20; i++ {
		ls = append(ls, bbsql.Latches{Class: "C" + strconv.Itoa(i), DeltaWaits: uint64(i + 1), DeltaMs: uint64(i * 10)})
	}
	var dbs []bbsql.FactsDB
	for i := 1; i <= 30; i++ {
		dbs = append(dbs, bbsql.FactsDB{DatabaseID: uint32(i), PageVerify: 2, AutoCreate: 1, AutoUpdate: 1})
	}
	dbs[19].AutoShrink = 1 // db20 is the riskiest
	samples := []SQLSample{{Kind: "latches", Latches: ls}, {Kind: "factsdb", FactsDB: dbs}}
	keep := SQLExtraKeep(samples)
	count := func(f map[string]float64, prefix string) []string {
		var out []string
		for k := range f {
			if strings.HasPrefix(k, prefix) {
				out = append(out, k)
			}
		}
		sort.Strings(out)
		return out
	}
	if got := count(SQLExtraFigures(&samples[0], &keep), "latches.byClass."); len(got) != 2*sqlKeepLatches || got[0] != "latches.byClass.C15.waitMs" {
		t.Errorf("latch lines = %v", got)
	}
	f := SQLExtraFigures(&samples[1], &keep)
	got := count(f, "factsdb.byDb.")
	if len(got) != 8*sqlKeepFactsDBs {
		t.Errorf("factsdb lines = %d: %v", len(got), got)
	}
	for _, db := range []string{"db20", "db1", "db2", "db3", "db4"} { // riskiest first, then the lowest ids
		if _, ok := f["factsdb.byDb."+db+".autoShrink"]; !ok {
			t.Errorf("%s not kept: %v", db, got)
		}
	}
}

// BL-815 and BL-819: the head blocker is the NAME of a line (session and query hash), its
// values are the longest block and the blocked tasks; backups, restores and DBCC running
// now are a count and the highest percent complete. None of them is drawn at zero.
func TestSQLRequestsHeadBlockerAndMaintenance(t *testing.T) {
	sid, sid2 := uint32(57), uint32(88)
	hash := "0x00AABBCCDDEEFF11"
	pct := 42.5
	s := SQLSample{Kind: "requests", Requests: []bbsql.Requests{
		{WaitType: "LCK_M_X", Tasks: 3, Blocked: 3, HeadBlockers: 1, MaxBlockMs: 9000, HeadSessionID: &sid, HeadQueryHash: &hash},
		{WaitType: "LCK_M_S", Tasks: 2, Blocked: 2, HeadBlockers: 1, MaxBlockMs: 4000, HeadSessionID: &sid, HeadQueryHash: &hash},
		{WaitType: "PAGELATCH_EX", Tasks: 1, Blocked: 1, HeadBlockers: 1, MaxBlockMs: 100, HeadSessionID: &sid2},
		{WaitType: "BACKUPIO", Tasks: 2, MaintOps: 2, MaintMaxPct: &pct},
	}}
	f := SQLExtraFigures(&s, nil)
	want := map[string]float64{
		"requests.headBlocker.s57." + hash + ".maxBlockMs": 9000, "requests.headBlocker.s57." + hash + ".blockedTasks": 5,
		"requests.headBlocker.s88.maxBlockMs": 100, "requests.headBlocker.s88.blockedTasks": 1,
		"requests.maintOps": 2, "requests.maintMaxPct": 42.5,
	}
	for k, v := range want {
		if f[k] != v {
			t.Errorf("%s = %v, want %v", k, f[k], v)
		}
	}
	if len(f) != len(want) {
		t.Errorf("figures = %v", f)
	}
	quiet := SQLSample{Kind: "requests", Requests: []bbsql.Requests{{WaitType: "RUNNING", Tasks: 4}}}
	if f := SQLExtraFigures(&quiet, nil); len(f) != 0 {
		t.Errorf("no blocker and no maintenance drew %v", f)
	}
}

// Every configuration figure name says its unit the way the chart reads it, and no two ids
// share a name.
func TestSQLConfigFigureTable(t *testing.T) {
	seen := map[string]uint32{}
	for id, fig := range sqlConfigFigures {
		if other, dup := seen[fig.name]; dup {
			t.Errorf("ids %d and %d share %s", id, other, fig.name)
		}
		seen[fig.name] = id
		if fig.scale != 1 && !strings.HasSuffix(fig.name, "Bytes") {
			t.Errorf("%d %s is scaled but is not a Bytes figure", id, fig.name)
		}
	}
	for _, id := range []uint32{1538, 1539, 1544, 1543, 1581, 503} {
		if _, ok := sqlConfigFigures[id]; !ok {
			t.Errorf("id %d is not named", id)
		}
	}
}
