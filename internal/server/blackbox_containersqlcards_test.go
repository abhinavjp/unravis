package server

// The five SQL Server cards of the Charts screen on a real SQL Server (BL-1330). Skipped unless UNRAVIS_VERIFY_SQL_PORT is set. The
// recorder's own SQL runner reads a disposable container with the least-privilege grant the product prints; each phase makes one state of
// the approved prototype happen for real, and the cards are read back through the chart route. Container evidence, never production.
// Run: tools/blackbox/container-verify/sql.sh cards.json 13m TestContainerSQLCards

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

func TestContainerSQLCards(t *testing.T) {
	port, adminPw, folder := os.Getenv("UNRAVIS_VERIFY_SQL_PORT"), os.Getenv("UNRAVIS_VERIFY_SQL_SA_PASSWORD"), os.Getenv("UNRAVIS_VERIFY_FOLDER")
	if port == "" || folder == "" {
		t.Skip("needs a disposable SQL Server: tools/blackbox/container-verify/sql.sh")
	}
	load := 13 * time.Minute // rule D-3 needs 10 minutes of a busy SQL Server
	if d, err := time.ParseDuration(os.Getenv("UNRAVIS_VERIFY_DURATION")); err == nil {
		load = d
	}
	portN, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	admin := containerDB(t, port, "sa", adminPw, "master")
	admin.SetMaxOpenConns(1) // USE lasts
	sql := func(q string) {
		t.Helper()
		if _, err := admin.ExecContext(ctx, q); err != nil { //nolint:gosec // G701: fixed statements of this test, no input
			t.Fatalf("%.120s: %v", q, err)
		}
	}
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	login := &bbsql.Login{User: "unravis_bb_cards", Password: "Bb!" + hex.EncodeToString(secret)}
	grant, _ := blackbox.SQLGrantScriptFor(login.User)
	fix := func(s string) string { return strings.ReplaceAll(s, `NT SERVICE\UnravisBlackboxSql`, login.User) }

	names := []string{"cards_nofull", "cards_loglate", "cards_fine", "cards_plans"}
	for _, n := range names {
		sql("CREATE DATABASE " + n)
	}
	sql("CREATE LOGIN " + login.User + " WITH PASSWORD='" + login.Password + "'")
	sql(grant)
	backup := func(n, what, with string) {
		sql("BACKUP " + what + " " + n + " TO DISK='/var/opt/mssql/data/" + n + ".bak' " + with)
	}
	for _, n := range names[1:] {
		backup(n, "DATABASE", "")
		backup(n, "LOG", "")
	}
	backup("cards_fine", "DATABASE", "WITH DIFFERENTIAL")
	sql("UPDATE msdb.dbo.backupset SET backup_finish_date=DATEADD(hour,-26,GETDATE()) WHERE database_name='cards_loglate' AND type='L'")
	for _, n := range names[2:] {
		sql("DBCC CHECKDB(" + n + ") WITH NO_INFOMSGS")
	}
	sql("INSERT msdb.dbo.suspect_pages(database_id,file_id,page_id,event_type,error_count,last_update_date) SELECT DB_ID('cards_fine'),1,p,2,1,DATEADD(hour,-3,GETDATE()) FROM (VALUES(100),(101)) v(p)")
	job := func(name, step string) {
		sql("USE msdb; EXEC sp_add_job @job_name='" + name + "'; EXEC sp_add_jobstep @job_name='" + name + "',@step_name='s',@subsystem='TSQL',@command='" + step + "'; EXEC sp_add_jobserver @job_name='" + name + "'; EXEC sp_start_job @job_name='" + name + "'; USE master")
	}
	job("cards_fails", "RAISERROR(''secret_marker'',16,1)")
	job("cards_long", "WAITFOR DELAY ''03:00:00''")
	// One query, two plans: a scan of a big table, then a seek once the index is there.
	sql("ALTER DATABASE cards_plans SET QUERY_STORE=ON (OPERATION_MODE=READ_WRITE, QUERY_CAPTURE_MODE=ALL)")
	sql("USE cards_plans; CREATE TABLE dbo.t(id int NOT NULL, pad char(400) NOT NULL DEFAULT 'x'); INSERT dbo.t(id) SELECT TOP(400000) ROW_NUMBER() OVER(ORDER BY (SELECT 1)) FROM sys.all_columns a CROSS JOIN sys.all_columns b; USE master")
	const twoPlans = "USE cards_plans; EXEC sp_executesql N'SELECT COUNT(*) FROM dbo.t WHERE id=5 OPTION(MAXDOP 1)'; USE master"
	sql(twoPlans)
	sql("USE cards_plans; CREATE INDEX ix ON dbo.t(id); USE master")
	sql(twoPlans)
	sql("USE cards_plans; EXEC sp_query_store_flush_db; USE master")
	time.Sleep(5 * time.Second)

	sqlDir := filepath.Join(folder, "sql")
	if err := os.MkdirAll(sqlDir, 0o700); err != nil { //nolint:gosec // G703: under the folder the harness script names
		t.Fatal(err)
	}
	var mu sync.Mutex
	var logs []string
	start := func(extras []string, store bool) *bbsql.Runner {
		_ = os.Remove(filepath.Join(sqlDir, "state.json")) // what enable-sql does after the owner's grant //nolint:gosec // G703: under the folder the harness script names
		r := bbsql.NewRunner(sqlDir, bbsql.ConnConfig{Server: "localhost", Port: portN, Login: login, TrustServerCertificate: true})
		r.EnabledExtras, r.QueryStore = extras, store
		r.Log = func(f string, a ...any) {
			mu.Lock()
			defer mu.Unlock()
			logs = append(logs, fmt.Sprintf(f, a...))
		}
		return r
	}
	// Two ticks a base interval apart: the second one reads what the first had no time for.
	ticks := func(r *bbsql.Runner, n int) {
		for range n {
			_ = r.Tick(time.Now())
			time.Sleep(2 * time.Second)
		}
	}

	b := newBBEnv(t, func(d *BlackboxDeps) {
		d.Open = func(blackbox.Location, string) blackbox.Source {
			return blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: folder})
		}
	})
	it := b.mustAdd(share, "")
	report := map[string]any{}
	cards := func(phase string, from time.Time) map[string]blackbox.SQLCheckCard {
		t.Helper()
		end := time.Now().Add(time.Second)
		b.setNow(end)
		body, _ := json.Marshal(map[string]any{"start": from, "end": end, "sqlChecks": true})
		res := b.post("/api/blackbox/"+it.ID+"/series", string(body))
		if res.Code != http.StatusOK {
			t.Fatalf("%s: series = %d %s", phase, res.Code, res.Body)
		}
		var a bbSeriesAnswer
		decodeBody(t, res, &a)
		if a.SQL == nil || len(a.SQL.Checks) != 5 || a.SQL.Corrupt != 0 || a.SQL.Newer {
			t.Fatalf("%s: sql = %+v", phase, a.SQL)
		}
		out := map[string]blackbox.SQLCheckCard{}
		say := map[string]string{}
		for _, c := range a.SQL.Checks {
			out[c.ID] = c
			say[c.ID] = c.State + "/" + c.Tone + ": " + blackbox.SQLCardSay(c)
		}
		report[phase] = map[string]any{"from": from.UTC(), "to": end.UTC(), "say": say, "cards": a.SQL.Checks}
		return out
	}
	want := func(phase string, got map[string]blackbox.SQLCheckCard, states map[string]string) {
		t.Helper()
		for id, w := range states {
			if g := got[id].State + "/" + got[id].Tone; g != w {
				t.Errorf("%s: %s = %s, want %s (%s)", phase, id, g, w, blackbox.SQLCardSay(got[id]))
			}
		}
	}

	from := time.Now()
	ticks(start(nil, false), 1)
	want("off", cards("off", from), map[string]string{"cpu": "notTicked/idle", "backups": "notTicked/idle", "checks": "notTicked/idle", "jobs": "notTicked/idle", "queryStore": "notTicked/idle"})

	// The grant script as printed, without its optional lines: jobs and Query Store may not be read, the rest may.
	from = time.Now()
	ticks(start(bbsql.ExtraKinds(), true), 3)
	got := cards("rights", from)
	want("rights", got, map[string]string{"backups": "reading/bad", "checks": "reading/bad", "jobs": "noPermission/warn", "queryStore": "noPermission/warn"})
	if !strings.Contains(got["jobs"].Fix, "sysjobactivity") || !strings.Contains(got["queryStore"].Fix, "CREATE USER") {
		t.Errorf("fix scripts: %q %q", got["jobs"].Fix, got["queryStore"].Fix)
	}

	// The server right itself taken away.
	from = time.Now()
	sql("REVOKE VIEW SERVER PERFORMANCE STATE FROM " + login.User)
	ticks(start(bbsql.ExtraKinds(), true), 2)
	want("denied", cards("denied", from), map[string]string{"cpu": "noPermission/warn", "backups": "noPermission/warn", "checks": "noPermission/warn", "jobs": "noPermission/warn", "queryStore": "noPermission/warn"})
	sql(grant)

	// The scripts the cards show, run as they are, then the problems with a busy SQL Server.
	sql(fix(got["jobs"].Fix))
	sql("USE master")
	sql(strings.ReplaceAll(fix(got["queryStore"].Fix), "[your database]", "cards_plans"))
	sql("USE master")
	busy, stop := context.WithTimeout(ctx, load)
	var wg sync.WaitGroup
	for range 2 * runtime.NumCPU() { // more loops than schedulers, so SQL Server holds the machine
		wg.Add(1)
		conn := containerDB(t, port, "sa", adminPw, "tempdb")
		go func() {
			defer wg.Done()
			for busy.Err() == nil {
				if _, err := conn.ExecContext(busy, "SET NOCOUNT ON; DECLARE @e datetime2=DATEADD(second,20,SYSDATETIME()), @x bigint=0; WHILE SYSDATETIME()<@e SELECT @x=SUM(CAST(a.object_id AS bigint)%7*b.column_id) FROM sys.all_columns a CROSS JOIN (SELECT TOP 200 column_id FROM sys.all_columns) b OPTION (MAXDOP 1)"); err != nil && busy.Err() == nil {
					t.Errorf("load: %v", err)
					return
				}
			}
		}()
	}
	from = time.Now()
	r := start(bbsql.ExtraKinds(), true)
	_ = r.Tick(time.Now())
	if err := r.Run(busy); err != nil {
		t.Fatal(err)
	}
	stop()
	wg.Wait()
	got = cards("problems", from)
	want("problems", got, map[string]string{"backups": "reading/bad", "checks": "reading/bad", "jobs": "reading/warn", "queryStore": "reading/warn"})
	if load >= 12*time.Minute {
		want("problems", got, map[string]string{"cpu": "reading/warn"})
	}
	if f := got["backups"].Backups; f != nil && (f.Databases != 4 || f.NoFull != 1 || f.LogLate != 2) { // no full backup, no log backup either
		t.Errorf("backups: %+v", f)
	}
	if f := got["checks"].Checks; f != nil && (f.Damaged != 2 || f.Never != 2) {
		t.Errorf("checks: %+v", f)
	}
	if f := got["jobs"].Jobs; f != nil && (f.Failed == nil || *f.Failed != 1 || f.Running == nil || *f.Running != 1) {
		t.Errorf("jobs: %+v", f)
	}

	// Everything repaired: a full backup of each, a clean check, no damaged page, no failed job, one plan per query.
	for _, n := range names {
		backup(n, "DATABASE", "WITH INIT")
		backup(n, "LOG", "")
		sql("DBCC CHECKDB(" + n + ") WITH NO_INFOMSGS")
	}
	sql("DELETE msdb.dbo.suspect_pages")
	sql("USE msdb; EXEC sp_stop_job @job_name='cards_long'; EXEC sp_purge_jobhistory; USE master")
	sql("USE cards_plans; ALTER DATABASE cards_plans SET QUERY_STORE CLEAR; USE master")
	time.Sleep(90 * time.Second) // the processor history holds one reading a minute
	sql(twoPlans)
	sql("USE msdb; EXEC sp_purge_jobhistory; USE cards_plans; EXEC sp_query_store_flush_db; USE master")
	from = time.Now()
	ticks(start(bbsql.ExtraKinds(), true), 3)
	want("fine", cards("fine", from), map[string]string{"cpu": "reading/good", "backups": "reading/good", "checks": "reading/good", "jobs": "reading/good", "queryStore": "reading/good"})

	report["runnerLog"] = logs
	out, _ := json.MarshalIndent(report, "", "  ")
	if path := os.Getenv("UNRAVIS_VERIFY_OUT"); path != "" {
		if err := os.WriteFile(path, out, 0o600); err != nil { //nolint:gosec // G703: the report path the harness script names
			t.Fatal(err)
		}
	}
	// Nothing the recorder wrote or logged, and nothing the route answered, may hold a name or statement text.
	all := string(out)
	files, _ := filepath.Glob(filepath.Join(sqlDir, "*.ndjson"))
	for _, f := range files {
		if strings.HasPrefix(filepath.Base(f), bbsql.TextSamplePrefix) {
			continue
		}
		data, _ := os.ReadFile(f) //nolint:gosec // G304: the sample files this test itself had written
		all += string(data)
	}
	for _, leak := range []string{"cards_", "secret_marker", login.User, "dbo.t"} {
		if strings.Contains(all, leak) {
			t.Errorf("%q reached a file, the log or the answer", leak)
		}
	}
}
