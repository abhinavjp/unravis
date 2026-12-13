package bbsql

import (
	"testing"
	"time"
)

// WriteEveryKindForTest runs the REAL writer (Runner.Tick, the real Standard samplers and
// every registered extra of the deep profile, query text on) against fake SQL replies for
// a little over five minutes of 15 s ticks, so every sampler writes at least once and the
// delta samplers have a baseline. It returns the sql folder the hourly files are in. The
// external round-trip test (roundtrip_external_test.go) reads them back with the real
// reader. Counters grow every tick, so a delta sampler writes non-zero rows.
func WriteEveryKindForTest(t *testing.T, t0 time.Time) string {
	t.Helper()
	q := &recQuery{replies: map[string][]Row{}}
	var std []Sampler
	for _, s := range Samplers() {
		if realSampler(s) {
			std = append(std, s)
		}
	}
	r := newFakeRunner(t, q, runnerOpts{now: t0, samplers: std})
	for _, k := range ExtrasForProfile(ProfileDeep) {
		if ss := Extras([]string{k}); len(ss) == 1 && realSampler(ss[0]) {
			r.EnabledExtras = append(r.EnabledExtras, k)
		}
	}
	r.QueryTextMaxChars = 1000
	hashA, hashB := "0x0011223344556677", "0x8899AABBCCDDEEFF"
	for i := int64(1); i <= 22; i++ {
		now := t0.Add(time.Duration(i-1) * BaseInterval)
		r.Now = func() time.Time { return now }
		set := func(id string, rows []Row) { q.replies[stmtOf(id)] = rows }
		blocker := requestsSampleRow("LCK_M_X", 3, 9000, 2, 1, 8500)
		blocker["head_spid"], blocker["head_qhash"] = int64(61), hashA
		backup := requestsSampleRow("BACKUPIO", 1, 100, 0, 0, 0)
		backup["maint_ops"], backup["maint_pct"] = int64(1), float64(12.5)
		set("bb:requests", []Row{requestsSampleRow("", 4, 0, 0, 0, 0), blocker, backup})
		set("bb:waits", []Row{{"wait_type": "PAGEIOLATCH_SH", "wait_time_ms": 100 * i, "waiting_tasks_count": 10 * i}})
		set("bb:schedulers", []Row{schedulersRow(int64(12), int64(1))})
		set("bb:semaphores", []Row{semPoolRow(int64(2), int64(0), int64(1), int64(0), i, int64(0))})
		set("bb:tempdb", []Row{tempdbRow(int64(100), int64(200))})
		set("bb:filestats", fileStatsRows(FileStats{DatabaseID: 5, FileID: 1, Reads: uint64(50 * i), Writes: uint64(10 * i), ReadStallMs: uint64(100 * i), WriteStallMs: uint64(30 * i)}))
		set("bb:hadr", hadrRows(int64(1)))
		set("bb:ag", agRows(AG{DatabaseID: 5, SyncState: 2}))
		set("bb:waiting", []Row{xbRow("wait_type", "LCK_M_S", "wt_tasks", int64(2), "wt_max_ms", int64(700), "wt_blocked", int64(2), "wt_blockers", int64(1), "wt_max_block_ms", int64(650))})
		set("bb:locks", []Row{xbRow("lock_db", int64(5), "lock_type", "KEY", "lock_mode", "X", "lock_status", "GRANT", "lock_count", int64(9))})
		set("bb:latches", xsLatchRows(xsLatch{class: "BUFFER", waits: uint64(5 * i), ms: uint64(40 * i)}, xsLatch{class: "ACCESS_METHODS_DATASET_PARENT", waits: uint64(i), ms: uint64(3 * i)}))
		set("bb:trans", []Row{xbRow("trans_open", int64(2), "trans_oldest_sec", int64(60), "trans_rolling_back", int64(0))})
		for _, c := range xsGaugeCases() {
			set(c.id, []Row{c.goodRow()})
		}
		set("bb:mem", []Row{xbMemRow(1000 * i)})
		set("bb:memclerks", []Row{xbRow("clerk_type", "MEMORYCLERK_SQLBUFFERPOOL", "clerk_pages_kb", int64(4000), "clerk_vm_kb", int64(10))})
		set("bb:conns", []Row{xbRow("conns_total", int64(40), "conns_user", int64(30), "conns_running", int64(3),
			"conns_sleeping", int64(27), "conns_in_tran", int64(2), "conns_idle_tran_sec", int64(90))})
		set("bb:rg", []Row{xsRGRow(1, 10*i, 0, 0, 100, 200, 0, 0), xsRGRow(2, 500*i, 0, 0, 3000, 9000, 1, 2)})
		set("bb:perfctr", []Row{
			xbPC("Buffer Manager", "Page life expectancy", "", nil, 3000, pcTypeValue),
			xbPC("Buffer Manager", "Buffer cache hit ratio", "", nil, 995, pcTypeRatio),
			xbPC("Buffer Manager", "Buffer cache hit ratio base", "", nil, 1000, pcTypeBase),
			xbPC("SQL Statistics", "Batch Requests/sec", "", nil, 1000*i, pcTypeRate),
			xbPC("Locks", "Number of Deadlocks/sec", "_Total", nil, i, pcTypeRate),
			xbPC("Databases", "Transactions/sec", "_Total", nil, 400*i, pcTypeRate),
			xbPC("Databases", "Transactions/sec", "db", int64(5), 300*i, pcTypeRate),
			xbPC("Databases", "Data File(s) Size (KB)", "db", int64(5), 1024, pcTypeValue),
		})
		set("bb:agdetail", []Row{xbAGRow(5, 1, "ag_send_q_kb", int64(10), "ag_send_rate_kbs", int64(5), "ag_redo_q_kb", int64(20), "ag_redo_rate_kbs", int64(7))})
		set("bb:facts", []Row{xbRow("f_version", "16.0.4135.4", "f_engine_edition", int64(3), "f_clustered", int64(0), "f_hadr", int64(1),
			"f_cpus", int64(8), "f_ht_ratio", int64(8), "f_schedulers", int64(8), "f_max_workers", int64(576),
			"f_phys_kb", int64(16000000), "f_target_kb", int64(12000000), "f_vm_type", int64(1), "f_uptime_sec", int64(86400))})
		set("bb:factsdb", []Row{xbRow("database_id", int64(5), "fdb_compat", int64(150), "fdb_recovery", int64(1), "fdb_state", int64(0), "fdb_access", int64(0), "fdb_page_verify", int64(2), "fdb_snapshot", int64(0), "fdb_read_only", int64(0), "fdb_auto_close", int64(0), "fdb_auto_shrink", int64(1), "fdb_auto_create_stats", int64(1), "fdb_auto_update_stats", int64(1), "fdb_rcsi", int64(1), "fdb_query_store", int64(1), "fdb_encrypted", int64(0))})
		set("bb:factscfg", []Row{xbRow("cfg_id", int64(1539), "cfg_value", int64(8)), xbRow("cfg_id", int64(1544), "cfg_value", int64(12288))})
		set("bb:qhash", xqRows(xqEntry{hash: hashA, execs: uint64(4 * i), cpu: uint64(900 * i), elapsed: uint64(1500 * i), read: uint64(70 * i)}))
		set(lintDeadlocksID, []Row{xeDeadlockRow(t0.Add(-time.Minute))})
		set("bb:qtext", []Row{xtRow(hashB, "SELECT name FROM t WHERE id = 42")})
		if err := r.Tick(now); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
	}
	if off := r.ExtrasOff(); len(off) != 0 {
		t.Fatalf("extras switched off: %v", off)
	}
	return r.Dir
}

// TextSamplePathForTest is where the writer puts the scrubbed query text of an hour.
func TextSamplePathForTest(dir string, t time.Time) string { return TextSamplePath(dir, t) }

// realSampler tells a production sampler (statement id bb:<kind>) from the doubles other
// tests of this package register into the same global registries.
func realSampler(s Sampler) bool { return s.ID() == "bb:"+s.Kind() }

// RealWrittenKindsForTest is WrittenKinds without the test doubles other tests of this
// package register.
func RealWrittenKindsForTest() []string {
	real := map[string]bool{}
	for _, s := range Samplers() {
		real[s.Kind()] = realSampler(s)
	}
	for _, s := range ExtrasWithText(WrittenKinds(), 1) {
		real[s.Kind()] = realSampler(s)
	}
	var out []string
	for _, k := range WrittenKinds() {
		if real[k] {
			out = append(out, k)
		}
	}
	return out
}
