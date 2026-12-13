package blackbox

import (
	"strings"
	"testing"
	"time"
)

// BL-1130: one well-formed line of every Everything-tier kind, as the writer stores it.
var sqlExtraGoodRows = map[string]string{
	"latches":   `[{"latchClass":"ACCESS_METHODS_DATASET_PARENT","latchWaits":5,"latchWaitMs":40},{"latchClass":"BUFFER","latchWaits":1,"latchWaitMs":0}]`,
	"trans":     `{"transOpen":3,"transOldestSec":120,"transRollingBack":0}`,
	"grants":    `{"grantsTotal":4,"grantsWaiting":1,"grantsRequestedKb":2048,"grantsGrantedKb":1024,"grantsUsedKb":512,"grantsMaxWaitMs":300}`,
	"mem":       `{"memProcKb":8000,"memUtilPct":97,"memLockedKb":0,"memLargeKb":0,"memCommitAvailKb":4000,"memPageFaults":12,"memProcLow":0,"memVirtLow":0,"memSysTotalKb":16000,"memSysAvailKb":2000,"memPfTotalKb":20000,"memPfAvailKb":9000,"memCacheKb":300,"memPagedKb":100,"memNonpagedKb":80,"memSysHigh":1,"memSysLow":0}`,
	"memclerks": `[{"clerkType":"MEMORYCLERK_SQLBUFFERPOOL","clerkPagesKb":4000,"clerkVmKb":10},{"clerkType":"CACHESTORE_SQLCP","clerkPagesKb":300,"clerkVmKb":0}]`,
	"conns":     `{"connsTotal":40,"connsUser":30,"connsRunning":3,"connsSleeping":27,"connsInTran":2,"connsIdleTranSec":90}`,
	"workers":   `{"workersTotal":60,"workersRunning":4,"workersRunnable":1,"workersSuspended":50,"workersSick":0,"workersPreemptive":2}`,
	"rg":        `[{"poolId":1,"usedKb":100,"targetKb":200,"waiters":0,"activeGrants":0},{"poolId":2,"cpuMs":500,"grantTimeouts":0,"oomCount":0,"usedKb":3000,"targetKb":9000,"waiters":1,"activeGrants":2}]`,
	"perfctr":   `[{"k":"bm.ple","v":3000},{"k":"bm.hit","v":9950},{"k":"db.trans","v":40,"ms":20000},{"k":"db.trans","v":30,"db":5,"ms":20000},{"k":"db.datakb","v":1024,"db":5}]`,
	"pendingio": `{"pioTotal":3,"pioDisk":2,"pioInOs":1,"pioInSql":0}`,
	"agdetail":  `[{"databaseId":5,"agLocal":1,"agHealth":2,"agSuspended":0,"agSendQKb":10,"agSendRateKbs":5,"agRedoQKb":20,"agRedoRateKbs":7},{"databaseId":6,"agLocal":0,"agSuspended":1}]`,
	"facts":     `{"fVersion":"16.0.4135.4","fEngineEdition":3,"fClustered":0,"fHadr":1,"fCpus":8,"fHtRatio":8,"fSchedulers":8,"fMaxWorkers":576,"fPhysKb":16000000,"fTargetKb":12000000,"fVmType":1,"fUptimeSec":86400}`,
	"factsdb":   `[{"databaseId":1,"fdbCompat":160,"fdbRecovery":3,"fdbState":0,"fdbAccess":0,"fdbPageVerify":2,"fdbSnapshot":0,"fdbReadOnly":0,"fdbAutoClose":0,"fdbAutoShrink":0,"fdbAutoCreateStats":1,"fdbAutoUpdateStats":1,"fdbRcsi":0,"fdbQueryStore":0,"fdbEncrypted":0},{"databaseId":5,"fdbCompat":150,"fdbRecovery":1,"fdbState":0,"fdbAccess":0,"fdbPageVerify":2,"fdbSnapshot":1,"fdbReadOnly":0,"fdbAutoClose":0,"fdbAutoShrink":1,"fdbAutoCreateStats":1,"fdbAutoUpdateStats":1,"fdbRcsi":1,"fdbQueryStore":1,"fdbEncrypted":0}]`,
	"factscfg":  `[{"cfgId":1539,"cfgValue":8},{"cfgId":1544,"cfgValue":12288},{"cfgId":99999,"cfgValue":1}]`,
}

func sqlExtraLine(kind, rows string) string {
	return `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"` + kind + `","rows":` + rows + `}`
}

func TestDecodeSQLLineEveryExtraKind(t *testing.T) {
	for kind, rows := range sqlExtraGoodRows {
		s, res := decodeSQLLine([]byte(sqlExtraLine(kind, rows)))
		if res != sqlLineOK || s.Kind != kind {
			t.Errorf("%s: result %v", kind, res)
			continue
		}
		// An empty reading is a sample with nothing in it, never a damaged line.
		if _, res := decodeSQLLine([]byte(sqlExtraLine(kind, "null"))); res != sqlLineOK {
			t.Errorf("%s: null rows refused", kind)
		}
	}
	s, _ := decodeSQLLine([]byte(sqlExtraLine("mem", sqlExtraGoodRows["mem"])))
	if s.Mem == nil || s.Mem.ProcKb != 8000 || s.Mem.PageFaults == nil || *s.Mem.PageFaults != 12 {
		t.Errorf("mem = %+v", s.Mem)
	}
	s, _ = decodeSQLLine([]byte(sqlExtraLine("rg", sqlExtraGoodRows["rg"])))
	if len(s.Pools) != 2 || s.Pools[0].CPUMs != nil || s.Pools[1].CPUMs == nil || *s.Pools[1].CPUMs != 500 {
		t.Errorf("rg = %+v", s.Pools)
	}
	s, _ = decodeSQLLine([]byte(sqlExtraLine("perfctr", sqlExtraGoodRows["perfctr"])))
	if len(s.PerfCounters) != 5 || s.PerfCounters[3].DB == nil || *s.PerfCounters[3].DB != 5 {
		t.Errorf("perfctr = %+v", s.PerfCounters)
	}
	s, _ = decodeSQLLine([]byte(sqlExtraLine("facts", sqlExtraGoodRows["facts"])))
	if s.Facts == nil || s.Facts.Version != "16.0.4135.4" || s.Facts.CPUs != 8 {
		t.Errorf("facts = %+v", s.Facts)
	}
}

// Anything the writer would never store is a damaged line: a missing or extra key, a key
// spelled in another case, a null, a value outside the writer's domain, a repeated group
// key, an object for a list kind, a list for a single-row kind, more rows than the cap.
func TestDecodeSQLLineExtraKindsRefuseWhatTheWriterNeverWrites(t *testing.T) {
	bad := map[string]string{
		"latches missing key":   sqlExtraLine("latches", `[{"latchClass":"BUFFER","latchWaits":1}]`),
		"latches idle":          sqlExtraLine("latches", `[{"latchClass":"BUFFER","latchWaits":0,"latchWaitMs":0}]`),
		"latches bad class":     sqlExtraLine("latches", `[{"latchClass":"BUF FER","latchWaits":1,"latchWaitMs":1}]`),
		"latches repeated":      sqlExtraLine("latches", `[{"latchClass":"BUFFER","latchWaits":1,"latchWaitMs":1},{"latchClass":"BUFFER","latchWaits":2,"latchWaitMs":1}]`),
		"latches over cap":      sqlExtraLine("latches", "["+strings.TrimSuffix(strings.Repeat(`{"latchClass":"BUFFER","latchWaits":1,"latchWaitMs":1},`, 21), ",")+"]"),
		"trans as list":         sqlExtraLine("trans", "["+sqlExtraGoodRows["trans"]+"]"),
		"trans other case":      sqlExtraLine("trans", `{"transopen":3,"transOldestSec":120,"transRollingBack":0}`),
		"trans missing":         sqlExtraLine("trans", `{"transOpen":3,"transOldestSec":120}`),
		"trans null":            sqlExtraLine("trans", `{"transOpen":null,"transOldestSec":120,"transRollingBack":0}`),
		"grants extra key":      sqlExtraLine("grants", strings.Replace(sqlExtraGoodRows["grants"], `{`, `{"login":1,`, 1)),
		"mem util over 100":     sqlExtraLine("mem", strings.Replace(sqlExtraGoodRows["mem"], `"memUtilPct":97`, `"memUtilPct":101`, 1)),
		"mem flag 2":            sqlExtraLine("mem", strings.Replace(sqlExtraGoodRows["mem"], `"memSysHigh":1`, `"memSysHigh":2`, 1)),
		"memclerks bad type":    sqlExtraLine("memclerks", `[{"clerkType":"x;y","clerkPagesKb":1,"clerkVmKb":1}]`),
		"memclerks repeated":    sqlExtraLine("memclerks", `[{"clerkType":"A","clerkPagesKb":1,"clerkVmKb":1},{"clerkType":"A","clerkPagesKb":1,"clerkVmKb":1}]`),
		"conns negative":        sqlExtraLine("conns", strings.Replace(sqlExtraGoodRows["conns"], `"connsTotal":40`, `"connsTotal":-1`, 1)),
		"workers as list":       sqlExtraLine("workers", "["+sqlExtraGoodRows["workers"]+"]"),
		"rg repeated pool":      sqlExtraLine("rg", `[{"poolId":1,"usedKb":1,"targetKb":1,"waiters":0,"activeGrants":0},{"poolId":1,"usedKb":1,"targetKb":1,"waiters":0,"activeGrants":0}]`),
		"rg null delta":         sqlExtraLine("rg", `[{"poolId":1,"cpuMs":null,"usedKb":1,"targetKb":1,"waiters":0,"activeGrants":0}]`),
		"perfctr unknown key":   sqlExtraLine("perfctr", `[{"k":"xx.yy","v":1}]`),
		"perfctr db on server":  sqlExtraLine("perfctr", `[{"k":"bm.ple","v":1,"db":5}]`),
		"perfctr ratio > 100%":  sqlExtraLine("perfctr", `[{"k":"bm.hit","v":10001}]`),
		"perfctr ms on a gauge": sqlExtraLine("perfctr", `[{"k":"bm.ple","v":1,"ms":30000}]`),
		"perfctr ms of 0":       sqlExtraLine("perfctr", `[{"k":"ss.batches","v":1,"ms":0}]`),
		"perfctr ms null":       sqlExtraLine("perfctr", `[{"k":"ss.batches","v":1,"ms":null}]`),
		"perfctr repeated":      sqlExtraLine("perfctr", `[{"k":"db.trans","v":1,"db":5},{"k":"db.trans","v":2,"db":5}]`),
		"pendingio as list":     sqlExtraLine("pendingio", "["+sqlExtraGoodRows["pendingio"]+"]"),
		"agdetail health 3":     sqlExtraLine("agdetail", `[{"databaseId":5,"agLocal":1,"agHealth":3,"agSuspended":0}]`),
		"agdetail local 2":      sqlExtraLine("agdetail", `[{"databaseId":5,"agLocal":2,"agSuspended":0}]`),
		"facts bad version":     sqlExtraLine("facts", strings.Replace(sqlExtraGoodRows["facts"], `16.0.4135.4`, `SQL 2022`, 1)),
		"facts clustered 2":     sqlExtraLine("facts", strings.Replace(sqlExtraGoodRows["facts"], `"fClustered":0`, `"fClustered":2`, 1)),
		"factsdb flag 2":        sqlExtraLine("factsdb", `[{"databaseId":1,"fdbCompat":160,"fdbRecovery":3,"fdbState":0,"fdbAccess":0,"fdbPageVerify":2,"fdbSnapshot":0,"fdbReadOnly":0,"fdbAutoClose":2,"fdbAutoShrink":0,"fdbAutoCreateStats":1,"fdbAutoUpdateStats":1,"fdbRcsi":0,"fdbQueryStore":0,"fdbEncrypted":0}]`),
		"factscfg repeated id":  sqlExtraLine("factscfg", `[{"cfgId":1,"cfgValue":1},{"cfgId":1,"cfgValue":2}]`),
		"factscfg text value":   sqlExtraLine("factscfg", `[{"cfgId":1,"cfgValue":"on"}]`),
		"factscfg name present": sqlExtraLine("factscfg", `[{"cfgId":1,"cfgValue":1,"name":"x"}]`),
	}
	for name, line := range bad {
		if _, res := decodeSQLLine([]byte(line)); res != sqlLineBad {
			t.Errorf("%s: accepted (%v)", name, res)
		}
	}
}

// BL-1131: a qtext line is skipped and counted as not served, never as damaged, and its
// rows are never decoded (even rows that look like text).
func TestQtextLinesAreNotServedNotDamaged(t *testing.T) {
	in := sqlExtraLine("qtext", `[{"hash":"0x0011223344556677","text":"SELECT ?"}]`) + "\n" +
		sqlExtraLine("trans", sqlExtraGoodRows["trans"]) + "\n"
	left, lines := int64(1<<20), 100
	t0 := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	out, st := readSQLFile(strings.NewReader(in), t0, t0.Add(time.Hour), &left, &lines)
	if st.corrupt != 0 || st.notServed != 1 || len(out) != 1 || out[0].Kind != "trans" {
		t.Errorf("corrupt %d, notServed %d, samples %+v", st.corrupt, st.notServed, out)
	}
}
