package server

// Container verification of the SQL collections (verification lane, 2026-12-23). Skipped unless UNRAVIS_VERIFY_SQL_PORT is set:
// it runs the recorder's real SQL runner against a disposable SQL Server on this machine, with the least-privilege grant the product
// prints, under generated load, then reads the files back through the reader and the chart route every door uses.
// Evidence from it is CONTAINER evidence (SQL Server on Linux, not the Windows service), never production.
// Run: tools/blackbox/container-verify/sql.sh

import (
	"bufio"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

type containerKind struct {
	Samples int `json:"samples"`
	Rows    int `json:"rows"` // rows over all samples; a single-object payload counts as one
}

type containerReport struct {
	Method        string                    `json:"method"`
	Started       time.Time                 `json:"started"`
	Ended         time.Time                 `json:"ended"`
	Version       string                    `json:"sqlVersion"`
	Kinds         map[string]*containerKind `json:"kinds"`
	Missing       []string                  `json:"kindsNeverSampled"`
	Empty         []string                  `json:"kindsSampledWithoutRows"`
	Reader        blackbox.SQLReadReport    `json:"reader"`
	ChartLines    map[string]int            `json:"chartLinesByPrefix"`
	TopStatements int                       `json:"topStatements"`
	Deadlocks     int                       `json:"deadlockMarkers"`
	RunnerLog     []string                  `json:"runnerLog"`
	LoadErrors    []string                  `json:"loadSetupErrors"`
}

func containerDB(t *testing.T, port, user, password, database string) *sql.DB {
	t.Helper()
	u := url.URL{Scheme: "sqlserver", User: url.UserPassword(user, password), Host: "localhost:" + port,
		RawQuery: url.Values{"database": {database}, "TrustServerCertificate": {"true"}, "encrypt": {"true"}}.Encode()}
	db, err := sql.Open("sqlserver", u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// containerLoad makes the states the samplers look for: blocking, waits, a deadlock, tempdb use, memory grants, open transactions,
// a clusterless availability group and repeated statements.
func containerLoad(ctx context.Context, t *testing.T, admin, db *sql.DB, rep *containerReport) func() {
	note := func(what string, err error) {
		if err != nil && ctx.Err() == nil {
			rep.LoadErrors = append(rep.LoadErrors, what+": "+err.Error())
		}
	}
	for _, s := range []string{
		`IF OBJECT_ID('dbo.a') IS NULL CREATE TABLE dbo.a(id int PRIMARY KEY, v int, pad char(2000))`,
		`IF OBJECT_ID('dbo.b') IS NULL CREATE TABLE dbo.b(id int PRIMARY KEY, v int)`,
		`IF NOT EXISTS (SELECT 1 FROM dbo.a) INSERT dbo.a SELECT TOP (20000) ROW_NUMBER() OVER (ORDER BY (SELECT 1)), 0, 'x' FROM sys.all_objects x CROSS JOIN sys.all_objects y`,
		`IF NOT EXISTS (SELECT 1 FROM dbo.b) INSERT dbo.b VALUES (1,0),(2,0)`,
	} {
		_, err := db.ExecContext(ctx, s)
		note("table", err)
	}
	var server string
	note("servername", admin.QueryRowContext(ctx, `SELECT @@SERVERNAME`).Scan(&server))
	secret := make([]byte, 12)
	_, _ = rand.Read(secret)
	for _, s := range []string{
		`IF NOT EXISTS (SELECT 1 FROM master.sys.symmetric_keys WHERE name='##MS_DatabaseMasterKey##') CREATE MASTER KEY ENCRYPTION BY PASSWORD='Mk!` + hex.EncodeToString(secret) + `'`,
		`IF NOT EXISTS (SELECT 1 FROM sys.certificates WHERE name='agc') CREATE CERTIFICATE agc WITH SUBJECT='ag'`,
		`IF NOT EXISTS (SELECT 1 FROM sys.database_mirroring_endpoints) CREATE ENDPOINT ep STATE=STARTED AS TCP (LISTENER_PORT=5022) FOR DATABASE_MIRRORING (AUTHENTICATION=CERTIFICATE agc, ROLE=ALL)`,
		`ALTER DATABASE verifydb SET RECOVERY FULL`,
		`BACKUP DATABASE verifydb TO DISK='/var/opt/mssql/data/verifydb.bak'`,
		`IF NOT EXISTS (SELECT 1 FROM sys.availability_groups) CREATE AVAILABILITY GROUP vag WITH (CLUSTER_TYPE=NONE) FOR DATABASE verifydb REPLICA ON N'` +
			server + `' WITH (ENDPOINT_URL='TCP://localhost:5022', AVAILABILITY_MODE=SYNCHRONOUS_COMMIT, FAILOVER_MODE=MANUAL, SEEDING_MODE=AUTOMATIC)`,
	} {
		_, err := admin.ExecContext(ctx, s)
		note("ag", err)
	}

	var wg sync.WaitGroup
	loop := func(pause time.Duration, step func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				step()
				select {
				case <-ctx.Done():
				case <-time.After(pause):
				}
			}
		}()
	}
	// A transaction that holds a row lock for 40 s, and two readers that wait on it.
	loop(2*time.Second, func() {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, `UPDATE dbo.a SET v=v+1 WHERE id=1; CREATE TABLE #t(p char(8000)); INSERT #t SELECT TOP (3000) 'x' FROM sys.all_objects`); err != nil {
			note("blocker", err)
			return
		}
		select {
		case <-ctx.Done():
		case <-time.After(40 * time.Second):
		}
	})
	for i := 0; i < 2; i++ {
		loop(time.Second, func() {
			var v int
			_ = db.QueryRowContext(ctx, `SELECT v FROM dbo.a WITH (UPDLOCK) WHERE id=1`).Scan(&v)
		})
	}
	// A deadlock every few seconds.
	loop(5*time.Second, func() {
		var pair sync.WaitGroup
		for _, q := range []string{
			`BEGIN TRAN; UPDATE dbo.b SET v=v+1 WHERE id=1; WAITFOR DELAY '00:00:01'; UPDATE dbo.b SET v=v+1 WHERE id=2; COMMIT`,
			`BEGIN TRAN; UPDATE dbo.b SET v=v+1 WHERE id=2; WAITFOR DELAY '00:00:01'; UPDATE dbo.b SET v=v+1 WHERE id=1; COMMIT`,
		} {
			pair.Add(1)
			go func(q string) {
				defer pair.Done()
				_, _ = db.ExecContext(ctx, q) //nolint:gosec // G701: fixed statements and a random password, against a throwaway container
			}(q)
		}
		pair.Wait()
	})
	// Sorts that need memory grants and CPU, so the plan cache holds repeated statements.
	for i := 0; i < 4; i++ {
		loop(200*time.Millisecond, func() {
			var n int
			_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT TOP (500000) x.pad, ROW_NUMBER() OVER (ORDER BY x.pad, y.pad DESC) r FROM dbo.a x CROSS JOIN dbo.a y) z`).Scan(&n)
		})
	}
	return wg.Wait
}

func TestContainerSQLRecording(t *testing.T) {
	port, adminPw := os.Getenv("UNRAVIS_VERIFY_SQL_PORT"), os.Getenv("UNRAVIS_VERIFY_SQL_SA_PASSWORD")
	if port == "" {
		t.Skip("needs a disposable SQL Server: tools/blackbox/container-verify/sql.sh")
	}
	dur := 7 * time.Minute
	if d, err := time.ParseDuration(os.Getenv("UNRAVIS_VERIFY_DURATION")); err == nil {
		dur = d
	}
	portN, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), dur)
	defer cancel()
	rep := &containerReport{Method: "container: SQL Server on Linux, recorder SQL runner run in-process, not the Windows service",
		Started: time.Now().UTC(), Kinds: map[string]*containerKind{}, ChartLines: map[string]int{}}

	admin := containerDB(t, port, "sa", adminPw, "master")
	if err := admin.QueryRowContext(ctx, `SELECT @@VERSION`).Scan(&rep.Version); err != nil {
		t.Fatal(err)
	}
	rep.Version, _, _ = strings.Cut(rep.Version, "\n")
	secret := make([]byte, 16)
	_, _ = rand.Read(secret)
	login := &bbsql.Login{User: "unravis_bb_verify", Password: "Bb!" + hex.EncodeToString(secret)}
	grant, ok := blackbox.SQLGrantScriptFor(login.User)
	if !ok {
		t.Fatal("no grant script for the verify login")
	}
	for _, s := range []string{
		`IF DB_ID('verifydb') IS NULL CREATE DATABASE verifydb`,
		`IF SUSER_ID('` + login.User + `') IS NOT NULL DROP LOGIN ` + login.User,
		`CREATE LOGIN ` + login.User + ` WITH PASSWORD='` + login.Password + `'`,
		grant,
		// The SQL Agent checks need the jobs grant, written for the service account: run it for the verify login.
		strings.ReplaceAll(blackbox.SQLJobsGrant, `NT SERVICE\UnravisBlackboxSql`, login.User) + "\nUSE master;",
		// One job that fails and one still running, so both checks have something to say.
		`USE msdb; EXEC sp_add_job @job_name=N'verify_fails'; EXEC sp_add_jobstep @job_name=N'verify_fails', @step_name=N's', @command=N'RAISERROR(''x'',16,1)';
		EXEC sp_add_jobserver @job_name=N'verify_fails'; EXEC sp_add_job @job_name=N'verify_long';
		EXEC sp_add_jobstep @job_name=N'verify_long', @step_name=N's', @command=N'WAITFOR DELAY ''00:20:00''';
		EXEC sp_add_jobserver @job_name=N'verify_long'; EXEC sp_start_job N'verify_fails'; EXEC sp_start_job N'verify_long'; USE master;`,
		// Query Store is off unless switched on: the database keeps one and the recorder has a user in it (the product's grant).
		// A database with accelerated database recovery and some updated rows, so bb:pvs has a version store to size.
		`IF DB_ID('verifyadr') IS NULL CREATE DATABASE verifyadr`, `ALTER DATABASE verifyadr SET ACCELERATED_DATABASE_RECOVERY = ON`,
		`USE verifyadr; CREATE TABLE dbo.t (a int, b char(500)); INSERT dbo.t SELECT TOP 5000 1, 'x' FROM sys.all_objects AS x CROSS JOIN sys.all_objects AS y;
		UPDATE dbo.t SET b = 'y'; USE master;`,
		"ALTER DATABASE verifydb SET QUERY_STORE = ON (OPERATION_MODE = READ_WRITE, QUERY_CAPTURE_MODE = ALL)",
		strings.ReplaceAll(strings.ReplaceAll(blackbox.SQLQueryStoreGrant, `NT SERVICE\UnravisBlackboxSql`, login.User), "[your database]", "verifydb") + "\nUSE master;",
	} {
		if _, err := admin.ExecContext(ctx, s); err != nil {
			t.Fatalf("setup: %v", err)
		}
	}
	// Engine errors and a refused sign-in every few seconds, so bb:exceptions and bb:connerrors have records to count.
	go func() {
		bad := containerDB(t, port, login.User, "wrong-"+login.Password, "master")
		for ctx.Err() == nil {
			_, _ = admin.ExecContext(ctx, `SELECT 1/0`)
			_ = bad.PingContext(ctx)
			time.Sleep(5 * time.Second)
		}
	}()
	wait := containerLoad(ctx, t, admin, containerDB(t, port, "sa", adminPw, "verifydb"), rep)

	folder := t.TempDir()
	if kept := os.Getenv("UNRAVIS_VERIFY_FOLDER"); kept != "" {
		folder = kept
	}
	sqlDir := filepath.Join(folder, "sql")
	if err := os.MkdirAll(sqlDir, 0o700); err != nil { //nolint:gosec // G703: under the folder the harness script names
		t.Fatal(err)
	}
	run := bbsql.NewRunner(sqlDir, bbsql.ConnConfig{Server: "localhost", Port: portN, Login: login, TrustServerCertificate: true})
	run.EnabledExtras = bbsql.ExtraKinds()
	run.QueryStore = true
	run.QueryTextMaxChars = 200
	var mu sync.Mutex
	seen := map[string]bool{}
	run.Log = func(f string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		if line := strings.TrimSpace(fmt.Sprintf(f, a...)); !seen[line] {
			seen[line] = true
			rep.RunnerLog = append(rep.RunnerLog, line)
		}
	}
	// The load runs for a moment first, so the hourly reads (deadlocks among them) find something on their one run.
	time.Sleep(20 * time.Second)
	// One tick at once, so the first reading does not wait a whole interval, then the service's own schedule.
	if err := run.Tick(time.Now()); err != nil {
		t.Fatalf("first tick: %v (%v)", err, rep.RunnerLog)
	}
	if err := run.Run(ctx); err != nil {
		t.Fatal(err)
	}
	wait()
	// The hourly reads (deadlocks) ran before SQL Server flushed any event to its file. One more pass, dated an hour on, reads them.
	later := time.Now().Add(61 * time.Minute)
	if err := run.Tick(later); err != nil {
		t.Fatalf("hourly tick: %v (%v)", err, rep.RunnerLog)
	}
	rep.Ended = later.UTC()

	files, _ := filepath.Glob(filepath.Join(sqlDir, bbsql.SamplePrefix+"*"+bbsql.SampleSuffix))
	texts, _ := filepath.Glob(filepath.Join(sqlDir, bbsql.TextSamplePrefix+"*"+bbsql.SampleSuffix))
	files = append(files, texts...)
	for _, name := range files {
		f, err := os.Open(name) //nolint:gosec // G304: the sample files this test itself had written, under its own temp folder
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 1<<20), 1<<24)
		for sc.Scan() {
			var line struct {
				Kind string          `json:"kind"`
				Rows json.RawMessage `json:"rows"`
			}
			if json.Unmarshal(sc.Bytes(), &line) != nil || line.Kind == "" {
				continue
			}
			k := rep.Kinds[line.Kind]
			if k == nil {
				k = &containerKind{}
				rep.Kinds[line.Kind] = k
			}
			k.Samples++
			var list []json.RawMessage
			switch {
			case json.Unmarshal(line.Rows, &list) == nil:
				k.Rows += len(list)
			case len(line.Rows) > 0 && string(line.Rows) != "null":
				k.Rows++
			}
		}
		_ = f.Close()
	}
	for _, kind := range append([]string{"requests", "waits", "schedulers", "semaphores", "tempdb", "filestats", "ag", "qtext", "querystore"}, bbsql.ExtraKinds()...) {
		if k := rep.Kinds[kind]; k == nil {
			rep.Missing = append(rep.Missing, kind)
		} else if k.Rows == 0 {
			rep.Empty = append(rep.Empty, kind)
		}
	}
	sort.Strings(rep.Missing)
	sort.Strings(rep.Empty)

	_, rep.Reader, err = blackbox.ReadSQLSamples(context.Background(), blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: folder}),
		rep.Started.Add(-time.Minute), rep.Ended.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	// The chart route over the same files (needs the folder the real recorder made: it holds the manifest).
	if _, err := os.Stat(filepath.Join(folder, "manifest.json")); err == nil { //nolint:gosec // G703: the folder the harness script names
		b := newBBEnv(t, func(d *BlackboxDeps) {
			d.Open = func(blackbox.Location, string) blackbox.Source {
				return blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: folder})
			}
		})
		b.setNow(rep.Ended.Add(time.Minute))
		it := b.mustAdd(share, "")
		body, _ := json.Marshal(map[string]any{"start": rep.Started.Add(-time.Minute), "end": rep.Ended.Add(time.Minute), "sqlGroups": blackbox.SQLExtraSelectors()})
		res := b.post("/api/blackbox/"+it.ID+"/series", string(body))
		if res.Code != http.StatusOK {
			t.Fatalf("series = %d %s", res.Code, res.Body)
		}
		var a bbSeriesAnswer
		decodeBody(t, res, &a)
		for _, l := range a.Lines {
			if !strings.HasPrefix(l.Key, "sqlDmv.") || len(l.Points) == 0 {
				continue
			}
			parts := strings.SplitN(l.Key, ".", 3)
			rep.ChartLines[parts[1]]++
		}
		if a.SQL != nil {
			rep.TopStatements, rep.Deadlocks = len(a.SQL.TopStatements), a.SQL.DeadlocksTotal
		}
	}
	out, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("UNRAVIS_VERIFY_OUT"); path != "" {
		if err := os.WriteFile(path, out, 0o600); err != nil { //nolint:gosec // G703: the report path the harness script names
			t.Fatal(err)
		}
	}
	t.Log(string(out))
	// A run that proved nothing must not pass.
	if rep.Reader.Corrupt != 0 || len(rep.Missing) != 0 || len(rep.LoadErrors) != 0 || len(rep.ChartLines) == 0 {
		t.Fatalf("corrupt %d, kinds never sampled %v, load errors %v, chart families %d", rep.Reader.Corrupt, rep.Missing, rep.LoadErrors, len(rep.ChartLines))
	}
}
