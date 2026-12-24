package blackbox

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// BL-1172 on a real SQL Server: the recorder's own Runner reads Query Store with a least-privilege SQL login, the reader takes the file
// back, and the figures come out. Off unless UNRAVIS_QS_LIVE_PORT (a throwaway SQL Server on this PC, 2016 or later),
// UNRAVIS_QS_LIVE_SA_PASSWORD, UNRAVIS_QS_LIVE_LOGIN and UNRAVIS_QS_LIVE_PASSWORD are set. It creates databases named unravis_qs_* and
// drops them again; the login must exist, with VIEW ANY DATABASE and VIEW SERVER PERFORMANCE STATE (2019 and older: VIEW SERVER STATE).
func TestQueryStoreOnARealSQLServer(t *testing.T) {
	port, err := strconv.Atoi(os.Getenv("UNRAVIS_QS_LIVE_PORT"))
	if err != nil {
		t.Skip("set UNRAVIS_QS_LIVE_PORT and the logins to read a real Query Store")
	}
	login := os.Getenv("UNRAVIS_QS_LIVE_LOGIN")
	pool, err := sql.Open("sqlserver", (&url.URL{Scheme: "sqlserver", Host: "localhost:" + strconv.Itoa(port), User: url.UserPassword("sa", os.Getenv("UNRAVIS_QS_LIVE_SA_PASSWORD")),
		RawQuery: "encrypt=true&trustservercertificate=true"}).String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = pool.Close() }()
	admin, err := pool.Conn(context.Background()) // one session: USE must last
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = admin.Close() }()
	run := func(q string) {
		t.Helper()
		if _, err := admin.ExecContext(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	ident := func(s string) string { return "[" + strings.ReplaceAll(s, "]", "]]") + "]" }
	const (
		plain  = "unravis_qs_plain"
		odd    = "unravis_qs_;Server=evil;database=master]'\"данные"
		ro     = "unravis_qs_readonly"
		owned  = "unravis_qs_owned"
		closed = "unravis_qs_autoclose"
		noUser = "unravis_qs_nouser"
		off    = "unravis_qs_off"
	)
	const marker = "unravis_secret_marker"
	names := []string{plain, odd, ro, owned, closed, noUser, off}
	drop := func() {
		_, _ = admin.ExecContext(context.Background(), "USE master")
		for _, n := range names {
			_, _ = admin.ExecContext(context.Background(), "IF DB_ID(N'"+strings.ReplaceAll(n, "'", "''")+"') IS NOT NULL BEGIN ALTER DATABASE "+ident(n)+" SET SINGLE_USER WITH ROLLBACK IMMEDIATE; DROP DATABASE "+ident(n)+"; END")
		}
	}
	drop()
	defer drop() // before the session closes
	ids := map[string]uint32{}
	for _, n := range names {
		run("CREATE DATABASE " + ident(n))
		if n != off {
			run("ALTER DATABASE " + ident(n) + " SET QUERY_STORE = ON (OPERATION_MODE = READ_WRITE, QUERY_CAPTURE_MODE = ALL)")
		} else {
			run("ALTER DATABASE " + ident(n) + " SET QUERY_STORE = OFF")
		}
		run("USE " + ident(n))
		if n != noUser {
			run("CREATE USER " + ident(login) + " FOR LOGIN " + ident(login))
		}
		run("CREATE TABLE dbo.t (id int NOT NULL, note nvarchar(50) NULL)")
		run("INSERT dbo.t SELECT TOP 3000 ROW_NUMBER() OVER (ORDER BY (SELECT NULL)), N'x' FROM sys.all_columns AS a CROSS JOIN sys.all_columns AS b")
		var x int
		q := "SELECT COUNT(*) FROM dbo.t AS a JOIN dbo.t AS b ON a.id = b.id WHERE a.id BETWEEN 5 AND 6 AND a.note = N'x' AND a.note <> N'" + marker + "'"
		for range 5 {
			if err := admin.QueryRowContext(context.Background(), q).Scan(&x); err != nil {
				t.Fatal(err)
			}
		}
		run("CREATE INDEX ix ON dbo.t (id) INCLUDE (note)") // a second plan for the same query
		for range 3 {
			if err := admin.QueryRowContext(context.Background(), q).Scan(&x); err != nil {
				t.Fatal(err)
			}
		}
		if n == plain { // force one of its plans
			run("EXEC sp_query_store_flush_db")
			run("DECLARE @q bigint, @p bigint; SELECT TOP 1 @q = p.query_id, @p = p.plan_id FROM sys.query_store_plan AS p JOIN sys.query_store_query AS q ON q.query_id = p.query_id JOIN sys.query_store_query_text AS x ON x.query_text_id = q.query_text_id WHERE x.query_sql_text LIKE N'%" + marker + "%' AND x.query_sql_text NOT LIKE N'%query_store%' ORDER BY p.plan_id; EXEC sp_query_store_force_plan @q, @p")
		}
		var id uint32
		if err := admin.QueryRowContext(context.Background(), "SELECT DB_ID()").Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids[n] = id
		run("USE master")
	}
	run("ALTER DATABASE " + ident(ro) + " SET QUERY_STORE (OPERATION_MODE = READ_ONLY)")
	run("ALTER DATABASE " + ident(closed) + " SET AUTO_CLOSE ON")
	run("USE " + ident(owned) + "; ALTER ROLE db_owner ADD MEMBER " + ident(login) + "; USE master")

	dir := filepath.Join(t.TempDir(), SQLDataSubdir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	r := bbsql.NewRunner(dir, bbsql.ConnConfig{Server: "localhost", Port: port, TrustServerCertificate: true,
		Login: &bbsql.Login{User: login, Password: os.Getenv("UNRAVIS_QS_LIVE_PASSWORD")}})
	r.Log = func(f string, a ...any) { fmt.Fprintf(&logs, f+"\n", a...) }
	r.QueryStore = true
	start := time.Now().UTC()
	now := start
	most, stop, watched := 0, make(chan struct{}), make(chan struct{})
	watch, err := pool.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	go func() { // the recorder's sessions, counted from outside while it works
		defer close(watched)
		for {
			select {
			case <-stop:
				return
			default:
			}
			var n int
			if watch.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM sys.dm_exec_sessions WHERE program_name = N'Unravis Blackbox SQL'").Scan(&n) == nil {
				most = max(most, n)
			}
		}
	}()
	for i := range 15 {
		began := time.Now()
		if err := r.Tick(now); err != nil {
			t.Errorf("tick %d: %v", i, err)
		}
		t.Logf("tick %d took %s", i, time.Since(began).Round(time.Millisecond))
		now = now.Add(bbsql.BaseInterval)
	}
	close(stop)
	<-watched
	_ = watch.Close()
	if most < 1 || most > 2 {
		t.Errorf("the recorder held %d sessions at once, want at most 2", most)
	}
	if st := r.CurrentState(); st.Failures != 0 || st.AutoOff {
		t.Errorf("state after the run: %+v", st)
	}

	src := &FolderSource{Access: DirAccess{Dir: filepath.Dir(dir), Trusted: true}}
	samples, rep, err := ReadSQLSamplesFor(context.Background(), src, start.Add(-time.Minute), now.Add(time.Minute), map[string]bool{"querystore": true})
	if err != nil || rep.Corrupt != 0 || rep.Torn != 0 {
		t.Fatalf("read back: %+v %v", rep, err)
	}
	seen := map[uint32]*bbsql.QueryStore{}
	figures := map[string]float64{}
	for i := range samples {
		if samples[i].Kind != "querystore" {
			continue
		}
		q := samples[i].QueryStore
		if seen[q.DatabaseID] != nil {
			t.Errorf("database %d was visited twice in one round", q.DatabaseID)
		}
		seen[q.DatabaseID] = q
		b, _ := json.Marshal(q)
		t.Logf("%s", b)
		for _, f := range SQLExtraFigures(&samples[i]) {
			figures[f.Key] = f.Val
		}
	}
	for n, want := range map[string]string{plain: bbsql.QueryStoreRead, odd: bbsql.QueryStoreRead, ro: bbsql.QueryStoreRead, owned: bbsql.QueryStoreTooMany} {
		if q := seen[ids[n]]; q == nil || q.Outcome != want {
			t.Errorf("%s (%d): %+v, want %s", n, ids[n], q, want)
		}
	}
	for _, n := range []string{closed, noUser, off} {
		if q := seen[ids[n]]; q != nil {
			t.Errorf("%s must not be opened: %+v", n, q)
		}
	}
	forced, two := false, false
	for _, n := range []string{plain, odd, ro} {
		if q := seen[ids[n]]; q != nil {
			if len(q.Plans) == 0 {
				t.Errorf("%s: no plans", n)
			}
			for _, p := range q.Plans {
				forced = forced || p.Forced == 1
				two = two || p.PlanCount >= 2
			}
		}
	}
	if q := seen[ids[ro]]; q != nil && *q.State != 1 {
		t.Errorf("read-only database state = %d", *q.State)
	}
	if !forced || !two {
		t.Errorf("forced plan seen=%v, query with two plans seen=%v", forced, two)
	}
	if figures["queryStore.db"+strconv.Itoa(int(ids[owned]))+".tooManyRights"] != 1 || figures["queryStore.db"+strconv.Itoa(int(ids[ro]))+".readOnly"] != 1 {
		t.Errorf("figures = %v", figures)
	}
	all := logs.String()
	files, _ := filepath.Glob(filepath.Join(dir, "*"))
	for _, f := range files {
		b, _ := os.ReadFile(f) //nolint:gosec // a test reading and copying files it made in its own temp dirs
		all += string(b)
	}
	for _, leak := range []string{"unravis_qs_", "evil", marker, "SELECT", "dbo."} {
		if strings.Contains(all, leak) {
			t.Errorf("%q reached a file or the log", leak)
		}
	}
	t.Logf("log:\n%s", logs.String())
	if keep := os.Getenv("UNRAVIS_QS_LIVE_KEEP"); keep != "" { // a recording for the CLI doors
		for _, f := range files {
			b, _ := os.ReadFile(f)                                            //nolint:gosec // a test reading and copying files it made in its own temp dirs
			_ = os.WriteFile(filepath.Join(keep, filepath.Base(f)), b, 0o600) //nolint:gosec // a test reading and copying files it made in its own temp dirs
		}
	}
}
