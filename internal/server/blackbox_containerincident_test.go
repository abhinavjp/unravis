package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// TestContainerSQLIncident makes each incident figure of BL-1591 happen on a real SQL Server and compares what the recorder, with the
// product's own grant, writes down with the administrator's own query. Container evidence only.
// tools/blackbox/container-verify/sql.sh <report> 5m TestContainerSQLIncident (it takes about 8 minutes, most of it the idle window)
func TestContainerSQLIncident(t *testing.T) {
	port, adminPw := os.Getenv("UNRAVIS_VERIFY_SQL_PORT"), os.Getenv("UNRAVIS_VERIFY_SQL_SA_PASSWORD")
	if port == "" {
		t.Skip("needs a disposable SQL Server: tools/blackbox/container-verify/sql.sh")
	}
	portN, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Minute)
	defer cancel()
	admin := containerDB(t, port, "sa", adminPw, "master")
	exec := func(stmts ...string) {
		t.Helper()
		for _, s := range stmts {
			if _, err := admin.ExecContext(ctx, s); err != nil {
				t.Fatalf("%.60s: %v", s, err)
			}
		}
	}
	number := func(q string) float64 {
		t.Helper()
		var n sql.NullFloat64
		if err := admin.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%.80s: %v", q, err)
		}
		return n.Float64
	}
	major := number(`SELECT CAST(PARSENAME(CAST(SERVERPROPERTY('ProductVersion') AS nvarchar(32)), 4) AS int)`)
	login := containerLogin(t, exec, "unravis_bb_incident", major)
	exec(`CREATE DATABASE incidentdb`, `ALTER DATABASE incidentdb SET RECOVERY SIMPLE`)
	db := containerDB(t, port, "sa", adminPw, "incidentdb")
	db.SetMaxOpenConns(400)
	inDB := func(q string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q); err != nil { //nolint:gosec // G701: fixed statements of this test, no input
			t.Fatalf("%.60s: %v", q, err)
		}
	}
	inDB(`CREATE TABLE dbo.t(id int NOT NULL PRIMARY KEY, n int NOT NULL); INSERT dbo.t VALUES (1, 0), (2, 0), (3, 0)`)
	inDB(`CREATE TABLE dbo.big(id int IDENTITY PRIMARY KEY, p char(400) NOT NULL)`)

	folder := t.TempDir()
	dir := filepath.Join(folder, "sql")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	run := bbsql.NewRunner(dir, bbsql.ConnConfig{Server: "localhost", Port: portN, Login: login, TrustServerCertificate: true})
	run.EnabledExtras = []string{"grants", "conns", "trans", "memclerks", "perfctr"}
	run.Log = func(f string, a ...any) { t.Logf(f, a...) }
	base := time.Now().Truncate(time.Hour).Add(-3 * time.Hour) // the clock of the readings runs a minute a tick, so every kind is due
	ticks := 0
	tick := func() map[string]float64 {
		t.Helper()
		at := base.Add(time.Duration(ticks) * time.Minute)
		ticks++
		if err := run.Tick(at); err != nil {
			t.Fatal(err)
		}
		if off := run.ExtrasOff(); len(off) > 0 {
			t.Fatalf("switched off: %v", off)
		}
		samples, rep, err := blackbox.ReadSQLSamplesFor(ctx, blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: folder}),
			at, at.Add(time.Second), map[string]bool{"grants": true, "conns": true, "trans": true, "memclerks": true, "perfctr": true})
		if err != nil || rep.Corrupt > 0 {
			t.Fatalf("read back: %v, %+v", err, rep)
		}
		got := map[string]float64{}
		for i := range samples {
			for _, f := range blackbox.SQLExtraFigures(&samples[i]) {
				got[f.Key] = f.Val
			}
		}
		return got
	}
	report := map[string]map[string]float64{}
	want := func(phase string, got map[string]float64, key string, low, high float64) {
		t.Helper()
		if report[phase] == nil {
			report[phase] = map[string]float64{}
		}
		g, ok := got[key]
		report[phase][key] = g
		if !ok || g < low || g > high {
			t.Errorf("%s: %s = %v (present %v), the server says %v to %v", phase, key, g, ok, low, high)
		}
	}

	// Waits: the administrator reads the same counters just before and just after each reading, so the change the recorder writes down must
	// lie between the smallest and the largest change those allow.
	const ignored = `wait_type NOT LIKE 'SLEEP%' AND wait_type NOT LIKE 'XE%' AND wait_type NOT LIKE 'BROKER%' AND (wait_type NOT LIKE 'HADR%' OR wait_type = 'HADR_SYNC_COMMIT') AND wait_type NOT LIKE 'QDS%'
		AND wait_type NOT LIKE 'SQLTRACE%' AND wait_type NOT LIKE 'FT_%' AND wait_type NOT LIKE 'WAIT_XTP%' AND wait_type NOT IN ('CLR_SEMAPHORE', 'LAZYWRITER_SLEEP',
		'RESOURCE_QUEUE', 'WAITFOR', 'CHECKPOINT_QUEUE', 'REQUEST_FOR_DEADLOCK_SEARCH', 'LOGMGR_QUEUE', 'DIRTY_PAGE_POLL', 'ONDEMAND_TASK_QUEUE', 'SP_SERVER_DIAGNOSTICS_SLEEP',
		'DISPATCHER_QUEUE_SEMAPHORE', 'PWAIT_ALL_COMPONENTS_INITIALIZED', 'SOS_WORK_DISPATCHER', 'REDO_THREAD_PENDING_WORK', 'WAIT_FOR_RESULTS', 'SLEEP_BPOOL_FLUSH',
		'MEMORY_ALLOCATION_EXT', 'PARALLEL_REDO_DRAIN_WORKER', 'PARALLEL_REDO_TRAN_TURN', 'PARALLEL_REDO_WORKER_SYNC', 'PARALLEL_REDO_WORKER_WAIT_WORK',
		'PREEMPTIVE_XE_GETTARGETSTATE', 'PVS_PREALLOCATE', 'CXCONSUMER', 'DBMIRROR_EVENTS_QUEUE', 'DBMIRRORING_CMD', 'PREEMPTIVE_OS_FLUSHFILEBUFFERS',
		'PWAIT_EXTENSIBILITY_CLEANUP_TASK', 'CLR_AUTO_EVENT', 'CLR_MANUAL_EVENT', 'DBMIRROR_DBM_MUTEX', 'DBMIRROR_WORKER_QUEUE',
		'PARALLEL_REDO_LOG_CACHE', 'PARALLEL_REDO_TRAN_LIST', 'POPULATE_LOCK_ORDINALS', 'PREEMPTIVE_HADR_LEASE_MECHANISM', 'PREEMPTIVE_SP_SERVER_DIAGNOSTICS',
		'PREEMPTIVE_XE_DISPATCHER', 'UCS_SESSION_REGISTRATION', 'CHKPT', 'FSAGENT', 'KSOURCE_WAKEUP', 'PWAIT_DIRECTLOGCONSUMER_GETNEXT', 'SERVER_IDLE_CHECK',
		'SNI_HTTP_ACCEPT', 'VDI_CLIENT_OTHER', 'WAITFOR_TASKSHUTDOWN')`
	waitTruth := map[string]string{
		"waitTotals.waitMs":            `SELECT SUM(wait_time_ms) FROM sys.dm_os_wait_stats WHERE ` + ignored,
		"waitTotals.threadpoolMs":      `SELECT wait_time_ms FROM sys.dm_os_wait_stats WHERE wait_type = 'THREADPOOL'`,
		"waitTotals.memoryGrantMs":     `SELECT wait_time_ms FROM sys.dm_os_wait_stats WHERE wait_type = 'RESOURCE_SEMAPHORE'`,
		"waitTotals.compileMemoryMs":   `SELECT wait_time_ms FROM sys.dm_os_wait_stats WHERE wait_type = 'RESOURCE_SEMAPHORE_QUERY_COMPILE'`,
		"waitTotals.ioRetryMs":         `SELECT wait_time_ms FROM sys.dm_os_wait_stats WHERE wait_type = 'IO_RETRY'`,
		"waitTotals.governorMs":        `SELECT wait_time_ms FROM sys.dm_os_wait_stats WHERE wait_type = 'RESMGR_THROTTLED'`,
		"waitTotals.debuggerMs":        `SELECT wait_time_ms FROM sys.dm_os_wait_stats WHERE wait_type = 'PREEMPTIVE_DEBUG'`,
		"perfActivity.suboptimalPlans": `SELECT SUM(cntr_value) FROM sys.dm_os_performance_counters WHERE counter_name = 'Suboptimal plans/sec'`,
		"perfBuffer.backgroundWriterPages": `SELECT cntr_value FROM sys.dm_os_performance_counters WHERE counter_name = 'Background writer pages/sec'
			AND object_name LIKE '%Buffer Manager%'`,
	}
	gauges := map[string]string{ //nolint:gosec // G101: queries, no credential
		"perfMemory.freeBytes":         `SELECT 1024 * cntr_value FROM sys.dm_os_performance_counters WHERE counter_name = 'Free Memory (KB)' AND object_name LIKE '%Memory Manager%'`,
		"perfMemory.maxWorkspaceBytes": `SELECT 1024 * cntr_value FROM sys.dm_os_performance_counters WHERE counter_name = 'Maximum Workspace Memory (KB)'`,
		"perfMemory.stolenBytes":       `SELECT 1024 * cntr_value FROM sys.dm_os_performance_counters WHERE counter_name = 'Stolen Server Memory (KB)' AND object_name LIKE '%Memory Manager%'`,
		"memClerks.tokenPermBytes":     `SELECT 1024 * SUM(pages_kb + virtual_memory_committed_kb) FROM sys.dm_os_memory_clerks WHERE type = 'USERSTORE_TOKENPERM'`,
		"memClerks.inMemoryOltpBytes":  `SELECT 1024 * SUM(pages_kb + virtual_memory_committed_kb) FROM sys.dm_os_memory_clerks WHERE type = 'MEMORYCLERK_XTP'`,
	}
	readTruth := func(q map[string]string) map[string]float64 {
		out := map[string]float64{}
		for k, text := range q {
			out[k] = number(text)
		}
		return out
	}
	var lastBefore, lastAfter map[string]float64
	observe := func(phase string) map[string]float64 {
		t.Helper()
		g0, before := readTruth(gauges), readTruth(waitTruth)
		got := tick()
		after, g1 := readTruth(waitTruth), readTruth(gauges)
		if lastAfter != nil {
			for k := range waitTruth {
				want(phase, got, k, before[k]-lastAfter[k], after[k]-lastBefore[k])
			}
			want(phase, got, "waitTotals.cleared", 0, 0)
		}
		for k := range gauges { // memory moves by itself between two reads: 32 MB or a tenth
			slack := math.Max(32<<20, 0.1*g1[k])
			want(phase, got, k, math.Min(g0[k], g1[k])-slack, math.Max(g0[k], g1[k])+slack)
		}
		lastBefore, lastAfter = before, after
		return got
	}

	first := tick()
	if _, ok := first["waitTotals.waitMs"]; ok {
		t.Error("the first reading has nothing to subtract from: it must hold no total")
	}
	observe("start")
	quiet := observe("quiet")
	for _, k := range []string{"conns.idleInTransaction", "trans.implicit", "grants.largestGrantedBytes", "grants.largestRequestedBytes"} {
		want("quiet", quiet, k, 0, 0)
	}

	for key := range quiet {
		if strings.HasPrefix(key, "perfDatabases.db3276") {
			t.Errorf("%s is one of the engine's own hidden databases", key)
		}
	}

	// A server with nothing to do waits for next to nothing: any wait that is idle by design and got into the total adds a whole window or
	// more, and one tenth of a window is far above what the server's own small jobs waited (well under a second when this was written).
	const idleWindow = 5*time.Minute + 30*time.Second
	idleTypes := `SELECT SUM(wait_time_ms) FROM sys.dm_os_wait_stats WHERE wait_type IN ('PWAIT_EXTENSIBILITY_CLEANUP_TASK', 'CLR_AUTO_EVENT')`
	idleBefore := number(idleTypes)
	time.Sleep(idleWindow)
	alone := observe("nothing to do")
	want("nothing to do", alone, "waitTotals.waitMs", 0, float64(idleWindow.Milliseconds())/10)
	report["nothing to do"]["left out: extensibility cleanup and CLR event, ms"] = number(idleTypes) - idleBefore

	// Two sessions leave a transaction open and sit idle, one of them because implicit transactions are on.
	open := func(stmts ...string) *sql.Conn {
		t.Helper()
		c, err := db.Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range stmts {
			if _, err := c.ExecContext(ctx, s); err != nil {
				t.Fatalf("%.60s: %v", s, err)
			}
		}
		return c
	}
	forgotten := open(`BEGIN TRANSACTION; UPDATE dbo.t SET n = n + 1 WHERE id = 1`)
	implicit := open(`SET IMPLICIT_TRANSACTIONS ON`, `UPDATE dbo.t SET n = n + 1 WHERE id = 2`)
	time.Sleep(2 * time.Second)
	idle := observe("idle transactions")
	idleTruth := number(`SELECT COUNT(DISTINCT s.session_id) FROM sys.dm_exec_sessions s JOIN sys.dm_tran_session_transactions x ON x.session_id = s.session_id
		WHERE s.is_user_process = 1 AND s.status = 'sleeping'`)
	implicitTruth := number(`SELECT COUNT(*) FROM sys.dm_tran_active_transactions a JOIN sys.dm_tran_session_transactions x ON x.transaction_id = a.transaction_id WHERE a.name = 'implicit_transaction'`)
	if idleTruth != 2 || implicitTruth != 1 {
		t.Errorf("the server shows %v idle and %v implicit, want 2 and 1", idleTruth, implicitTruth)
	}
	want("idle transactions", idle, "conns.idleInTransaction", idleTruth, idleTruth)
	want("idle transactions", idle, "trans.implicit", implicitTruth, implicitTruth)
	want("idle transactions", idle, "conns.idleInTransactionSec", 1, 60)

	// Worker threads run out: more blocked sessions than threads, which give up by themselves after a few seconds.
	exec(`EXEC sp_configure 'show advanced options', 1; RECONFIGURE; EXEC sp_configure 'max worker threads', 128; RECONFIGURE`)
	var wg sync.WaitGroup
	for range 220 {
		wg.Go(func() { _, _ = db.ExecContext(ctx, `SET LOCK_TIMEOUT 3000; UPDATE dbo.t SET n = n + 1 WHERE id = 1`) })
	}
	wg.Wait()
	exec(`EXEC sp_configure 'max worker threads', 0; RECONFIGURE`)
	if got := observe("no free worker"); got["waitTotals.threadpoolMs"] <= 0 {
		t.Error("no THREADPOOL wait happened")
	}
	for _, c := range []*sql.Conn{forgotten, implicit} {
		if _, err := c.ExecContext(ctx, `IF @@TRANCOUNT > 0 ROLLBACK; SET IMPLICIT_TRANSACTIONS OFF`); err != nil {
			t.Fatal(err)
		}
		_ = c.Close()
	}

	// Memory grants: two sorts of different size hold theirs while nobody reads their rows, then more are asked for than there is.
	sortQuery := func(top, percent string) string {
		return `SELECT CAST(a.name AS nchar(2000)) AS x FROM (SELECT TOP (` + top + `) c.name FROM sys.all_columns c CROSS JOIN sys.all_columns d) a ORDER BY NEWID() OPTION (MIN_GRANT_PERCENT = ` + percent + `, MAXDOP 1, RECOMPILE)`
	}
	hold := func(q string) *sql.Rows {
		t.Helper()
		rows, err := db.QueryContext(ctx, `SET ROWCOUNT 0; `+q) //nolint:sqlclosecheck // closed below, when the reading is done
		if err != nil {
			t.Fatal(err)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if !rows.Next() { // the first row comes out when the sort is done, and the query keeps its memory until the last one is read
			t.Fatalf("no row: %v", rows.Err())
		}
		return rows
	}
	small, large := hold(sortQuery("20000", "5")), hold(sortQuery("20000", "20")) //nolint:rowserrcheck // hold checks Err after the first row; the rest is never read
	granted := number(`SELECT 1024 * MAX(granted_memory_kb) FROM sys.dm_exec_query_memory_grants`)
	requested := number(`SELECT 1024 * MAX(requested_memory_kb) FROM sys.dm_exec_query_memory_grants`)
	if n := number(`SELECT COUNT(*) FROM sys.dm_exec_query_memory_grants`); n != 2 || granted <= 0 {
		t.Errorf("%v grants, the largest %v", n, granted)
	}
	held := observe("two grants")
	want("two grants", held, "grants.largestGrantedBytes", granted, granted)
	want("two grants", held, "grants.largestRequestedBytes", requested, requested)
	want("two grants", held, "grants.grantedBytes", granted+1, math.MaxFloat64)
	_, _ = small.Close(), large.Close()

	release := make(chan struct{})
	for range 8 { // each asks for the most one query may have, a quarter of the memory for grants, and keeps what it gets, so the later ones wait
		wg.Go(func() {
			rows, err := db.QueryContext(ctx, sortQuery("20000", "100"))
			if err != nil {
				t.Error(err)
				return
			}
			_ = rows.Next()
			<-release
			_ = rows.Err()
			_ = rows.Close()
		})
	}
	for range 40 {
		if number(`SELECT COUNT(*) FROM sys.dm_exec_query_memory_grants WHERE grant_time IS NULL`) > 0 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	time.Sleep(time.Second)
	waiting := observe("a grant waits")
	want("a grant waits", waiting, "grants.waiting", 1, 7)
	close(release)
	wg.Wait()
	if got := observe("the waits for memory are over"); got["waitTotals.memoryGrantMs"] <= 0 {
		t.Error("no RESOURCE_SEMAPHORE wait happened")
	}

	// Rollbacks that take a while: one asked for, and one that XACT_ABORT begins after an error, whose command is not one of a rollback.
	const rolling = `FROM sys.dm_exec_requests WHERE status = 'rollback' OR command IN ('ROLLBACK TRANSACTION', 'KILLED/ROLLBACK')`
	fill := `BEGIN TRANSACTION; INSERT dbo.big(p) SELECT TOP (4000000) 'x' FROM sys.all_columns a CROSS JOIN sys.all_columns b`
	for _, c := range []struct{ phase, begin, end string }{
		{"rollback", fill, `ROLLBACK`},
		{"rollback by XACT_ABORT", `SET XACT_ABORT ON; ` + fill, `DECLARE @zero int = 0; SELECT 1 / @zero`},
	} {
		undo := open(c.begin)
		done := make(chan struct{})
		go func() { _, _ = undo.ExecContext(ctx, c.end); close(done) }()
		seen := 0
		for over := false; !over; {
			select {
			case <-done:
				over = true
			default:
				low := number(`SELECT ISNULL(MIN(percent_complete), -1) ` + rolling)
				otherCommand := number(`SELECT COUNT(*) FROM sys.dm_exec_requests WHERE status = 'rollback' AND command NOT IN ('ROLLBACK TRANSACTION', 'KILLED/ROLLBACK')`)
				got := tick()
				high := number(`SELECT ISNULL(NULLIF(MIN(percent_complete), 0), 100) ` + rolling)
				if _, ok := got["maint.rollbacks"]; low >= 0 && high < 100 && !ok {
					t.Errorf("%s: the reading in the middle of it did not see it", c.phase)
				} else if ok && low >= 0 {
					seen++
					want(c.phase, got, "maint.rollbacks", 1, 1)
					if _, ok := got["maint.rollbackPct"]; ok {
						want(c.phase, got, "maint.rollbackPct", low-0.01, high+0.01)
					}
					report[c.phase]["readings with another command"] += otherCommand
				}
			}
		}
		_ = undo.Close()
		if report[c.phase]["maint.rollbackPct"] <= 0 {
			t.Errorf("%s: no reading had its progress (%d saw it)", c.phase, seen)
		}
		if n := number(`SELECT COUNT(*) FROM sys.dm_exec_sessions WHERE open_transaction_count > 0 AND is_user_process = 1`); n != 0 {
			t.Errorf("%s: %v transactions are still open", c.phase, n)
		}
		if got := tick(); got["maint.rollbacks"] != 0 {
			t.Errorf("%s: a rollback is still drawn: %v", c.phase, got["maint.rollbacks"])
		}
	}

	// Somebody clears the wait statistics.
	exec(`DBCC SQLPERF('sys.dm_os_wait_stats', CLEAR) WITH NO_INFOMSGS`)
	cleared := tick()
	want("cleared", cleared, "waitTotals.cleared", 1, 1)
	if v, ok := cleared["waitTotals.waitMs"]; ok {
		t.Errorf("a cleared reading holds a wait time: %v", v)
	}
	lastAfter = nil
	observe("after the clear")
	want("the next one", observe("the next one"), "waitTotals.cleared", 0, 0)

	if out := os.Getenv("UNRAVIS_VERIFY_OUT"); out != "" {
		b, _ := json.MarshalIndent(map[string]any{"major": major, "phases": report}, "", " ")
		if err := os.WriteFile(out, b, 0o600); err != nil { //nolint:gosec // G703: the report file the harness script names
			t.Fatal(err)
		}
	}
}
