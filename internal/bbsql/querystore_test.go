package bbsql

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
	"github.com/microsoft/go-mssqldb/msdsn"
)

const qsHash = "0x00AB00CD00EF0011"

func qsDataRow(db, plan int64) Row {
	return Row{"database_id": db, "qhash": qsHash, "qs_plan_id": plan, "qs_forced": int64(1), "qs_force_fail": int64(0), "qs_plans": int64(2),
		"qs_execs": int64(9), "qs_avg_us": int64(1500), "qs_max_us": int64(9000), "qs_cpu_avg_us": int64(700), "qs_cpu_max_us": int64(800),
		"qs_last_exec": int64(1766500000)}
}

func qsCleanRights(db int64) Row {
	return Row{"qs_db": db, "qs_owner": int64(0), "qs_perm_empty": int64(0), "qs_perm_outside": int64(0)}
}

func qsStateRow(db, state int64) Row {
	return Row{"database_id": db, "actual_state": state, "readonly_reason": int64(0), "current_storage_size_mb": int64(3), "max_storage_size_mb": int64(1000)}
}

// qsDatabase answers a clean, readable database.
func qsDatabase(db int64, plans ...int64) *recQuery {
	rows := []Row{}
	for _, p := range plans {
		rows = append(rows, qsDataRow(db, p))
	}
	return &recQuery{replies: map[string][]Row{
		stmtQueryStoreCeiling: {qsCleanRights(db)}, stmtQueryStoreState: {qsStateRow(db, 2)}, stmtQueryStore: rows,
	}}
}

// qsRig is a runner with Query Store on, a main connection that discovers the given databases, and a connect seam that hands out dbs.
type qsRig struct {
	r      *Runner
	main   *recQuery
	dbs    map[string]*recQuery
	errs   map[string]error
	asked  []string
	open   int
	most   int
	logs   strings.Builder
	now    time.Time
	closes int
}

func newQSRig(t *testing.T, found ...Row) *qsRig {
	t.Helper()
	g := &qsRig{dbs: map[string]*recQuery{}, errs: map[string]error{}, now: time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)}
	g.main = &recQuery{replies: map[string][]Row{stmtQueryStoreDBs: found, stmtWaits: fakeWaitRows(2)}}
	g.r = extraTestRunner(t, g.main, g.now)
	g.r.closeConn = nil
	g.r.Connect = func(ConnConfig) (Queryer, func() error, error) {
		return g.main, func() error { g.closes++; return nil }, nil
	}
	g.r.Log = func(f string, a ...any) { g.logs.WriteString(fmt.Sprintf(f, a...) + "\n") }
	g.r.QueryStore = true
	g.r.ConnectDatabase = func(_ context.Context, _ ConnConfig, name string) (Queryer, func() error, error) {
		g.asked = append(g.asked, name)
		if err := g.errs[name]; err != nil {
			return nil, nil, err
		}
		g.open++
		g.most = max(g.most, g.open)
		return g.dbs[name], func() error { g.open--; return nil }, nil
	}
	return g
}

func (g *qsRig) tick(t *testing.T) {
	t.Helper()
	if err := g.r.Tick(g.now); err != nil {
		t.Fatalf("tick at %s: %v", g.now, err)
	}
	g.now = g.now.Add(BaseInterval)
}

func (g *qsRig) lines(t *testing.T) []QueryStore {
	t.Helper()
	var out []QueryStore
	for _, d := range readSampleLines(t, g.r.Dir) {
		if d.Kind != queryStoreKind {
			continue
		}
		b, _ := json.Marshal(d.Rows)
		var q QueryStore
		if err := json.Unmarshal(b, &q); err != nil {
			t.Fatal(err)
		}
		if !ValidQueryStore(q) {
			t.Errorf("the writer stored a line the reader refuses: %s", b)
		}
		out = append(out, q)
	}
	return out
}

func dbRow(id int64, name string) Row {
	return Row{"database_id": id, "name": name, "qs_access": int64(1)}
}

func TestQueryStoreIsOffByDefault(t *testing.T) {
	g := newQSRig(t, dbRow(5, "a"))
	g.r.QueryStore = false
	g.tick(t)
	if len(g.asked) != 0 || g.main.count(stmtQueryStoreDBs) != 0 {
		t.Fatalf("off, but asked=%v discovery=%d", g.asked, g.main.count(stmtQueryStoreDBs))
	}
	for _, p := range []string{ProfileStandard, ProfileEverything, ProfileDeep} {
		for _, k := range ExtrasForProfile(p) {
			if k == queryStoreKind {
				t.Errorf("profile %s turns Query Store on", p)
			}
		}
	}
	for _, s := range Extras([]string{queryStoreKind}) {
		t.Errorf("sql.extras can build %s", s.Kind())
	}
}

func TestQueryStoreReadsOneDatabasePerTickInTurn(t *testing.T) {
	g := newQSRig(t, dbRow(5, "a"), dbRow(9, "b"))
	g.dbs["a"], g.dbs["b"] = qsDatabase(5, 11, 12), qsDatabase(9)
	g.tick(t)
	if len(g.asked) != 1 {
		t.Fatalf("first tick opened %v, want one database", g.asked)
	}
	seen := g.main.texts()
	if seen[len(seen)-1] != stmtQueryStoreDBs {
		t.Error("discovery must run after every other sample")
	}
	g.tick(t)
	g.tick(t) // the round is done: nothing until 5 minutes have passed
	if strings.Join(g.asked, ",") != "a,b" || g.main.count(stmtQueryStoreDBs) != 1 {
		t.Fatalf("asked %v, discoveries %d", g.asked, g.main.count(stmtQueryStoreDBs))
	}
	got := g.lines(t)
	if len(got) != 2 || got[0].DatabaseID != 5 || got[0].Outcome != QueryStoreRead || len(got[0].Plans) != 2 || got[1].DatabaseID != 9 || len(got[1].Plans) != 0 {
		t.Fatalf("lines = %+v", got)
	}
	if p := got[0].Plans[0]; p.PlanID != 11 || p.QHash != qsHash || p.Forced != 1 || p.PlanCount != 2 || p.MaxUs != 9000 || p.CPUAvgUs != 700 || p.LastExec != 1766500000 {
		t.Errorf("plan = %+v", p)
	}
	if g.most != 1 || g.open != 0 || g.closes != 0 {
		t.Errorf("second sessions at once=%d, left open=%d, main connection closed %d times", g.most, g.open, g.closes)
	}
	for range 20 {
		g.tick(t)
	}
	if strings.Join(g.asked, ",") != "a,b,a,b" {
		t.Errorf("after five minutes asked %v", g.asked)
	}
}

// Every failure stays with its database: State is untouched, the main connection stays open, the other database is read, and neither
// the name nor driver text reaches a file or the log.
func TestQueryStoreFailuresStayWithTheDatabase(t *testing.T) {
	const secret = "PayrollSecret"
	driverErr := func(n int32) error {
		return fixedQueryError(context.Background(), mssql.Error{Number: n, Message: "Cannot open database \"" + secret + "\" requested by the login."})
	}
	owner, noPerms, nullFlag, otherDB := qsCleanRights(5), qsCleanRights(5), qsCleanRights(5), qsCleanRights(6)
	owner["qs_owner"] = int64(1)
	noPerms["qs_perm_empty"], noPerms["qs_perm_outside"] = int64(1), nil
	nullFlag["qs_owner"] = nil
	outside := qsCleanRights(5)
	outside["qs_perm_outside"] = int64(2)
	cases := []struct {
		name string
		prep func(g *qsRig)
		want string
	}{
		{"login refused", func(g *qsRig) { g.errs[secret] = driverErr(18456) }, QueryStoreCannotOpen},
		{"cannot open", func(g *qsRig) { g.errs[secret] = driverErr(4060) }, QueryStoreCannotOpen},
		{"network", func(g *qsRig) { g.errs[secret] = classified(CodeNetwork) }, QueryStoreFailed},
		{"server ceiling", func(g *qsRig) { g.errs[secret] = &ceilingError{ErrTooManyRights} }, QueryStoreTooMany},
		{"db_owner", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStoreCeiling] = []Row{owner} }, QueryStoreTooMany},
		{"extra right", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStoreCeiling] = []Row{outside} }, QueryStoreTooMany},
		{"no rights listed", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStoreCeiling] = []Row{noPerms} }, QueryStoreTooMany},
		{"NULL flag", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStoreCeiling] = []Row{nullFlag} }, QueryStoreTooMany},
		{"no row", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStoreCeiling] = nil }, QueryStoreTooMany},
		{"another database answered", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStoreCeiling] = []Row{otherDB} }, QueryStoreCannotOpen},
		{"no state right", func(g *qsRig) { g.dbs[secret].errFor = qsErrOn(stmtQueryStoreState, driverErr(262)) }, QueryStoreNoPermission},
		{"slow", func(g *qsRig) { g.dbs[secret].errFor = qsErrOn(stmtQueryStore, &Error{CodeTimeout, "x"}) }, QueryStoreTimeout},
		{"off", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStoreState] = []Row{qsStateRow(5, 0)} }, QueryStoreOff},
		{"error state", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStoreState] = []Row{qsStateRow(5, 3)} }, QueryStoreError},
		{"unknown state", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStoreState] = []Row{qsStateRow(5, 9)} }, QueryStoreFailed},
		{"rows of another database", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStore] = []Row{qsDataRow(6, 1)} }, QueryStoreFailed},
		{"negative duration", func(g *qsRig) {
			bad := qsDataRow(5, 1)
			bad["qs_max_us"] = int64(-1)
			g.dbs[secret].replies[stmtQueryStore] = []Row{bad}
		}, QueryStoreFailed},
		{"plan named twice", func(g *qsRig) { g.dbs[secret].replies[stmtQueryStore] = []Row{qsDataRow(5, 1), qsDataRow(5, 1)} }, QueryStoreFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g := newQSRig(t, dbRow(5, secret), dbRow(6, "ok"))
			g.dbs[secret], g.dbs["ok"] = qsDatabase(5, 1), qsDatabase(6, 1)
			tc.prep(g)
			g.tick(t)
			g.tick(t)
			got := g.lines(t)
			if len(got) != 2 || got[0].DatabaseID != 5 || got[0].Outcome != tc.want || len(got[0].Plans) != 0 || got[1].Outcome != QueryStoreRead {
				t.Fatalf("lines = %+v, want 5 %s then 6 read", got, tc.want)
			}
			if st := g.r.CurrentState(); st.Failures != 0 || st.AutoOff || g.closes != 0 || g.open != 0 {
				t.Errorf("state %+v, main closed %d, left open %d", st, g.closes, g.open)
			}
			g.now = g.now.Add(queryStoreRound) // the next round leaves the failed database alone
			g.tick(t)
			g.tick(t)
			if want := secret + ",ok,ok"; strings.Join(g.asked, ",") != want {
				t.Errorf("asked %v, want %s", g.asked, want)
			}
			g.now = g.now.Add(queryStoreRightsBackoff + queryStoreRound)
			g.tick(t)
			if g.asked[len(g.asked)-1] != secret {
				t.Errorf("the database was not tried again: %v", g.asked)
			}
			files, _ := filepath.Glob(filepath.Join(g.r.Dir, "*"))
			all := g.logs.String()
			for _, f := range files {
				b, _ := os.ReadFile(f) //nolint:gosec // a test reading and copying files it made in its own temp dirs
				all += string(b)
			}
			if strings.Contains(all, secret) || strings.Contains(all, "requested by") {
				t.Errorf("a database name or driver text left memory:\n%s", all)
			}
		})
	}
}

func qsErrOn(text string, err error) func(string) error {
	return func(got string) error {
		if got == text {
			return err
		}
		return nil
	}
}

func TestQueryStoreReadOnlyStateIsStillRead(t *testing.T) {
	g := newQSRig(t, dbRow(5, "a"))
	g.dbs["a"] = qsDatabase(5, 1)
	ro := qsStateRow(5, 1)
	ro["readonly_reason"] = int64(65536)
	g.dbs["a"].replies[stmtQueryStoreState] = []Row{ro}
	g.tick(t)
	got := g.lines(t)
	if len(got) != 1 || got[0].Outcome != QueryStoreRead || *got[0].State != 1 || *got[0].ReadOnlyReason != 65536 || len(got[0].Plans) != 1 {
		t.Fatalf("lines = %+v", got)
	}
}

func TestQueryStoreKeepsTwentyPlansAndSaysCut(t *testing.T) {
	g := newQSRig(t, dbRow(5, "a"))
	var plans []int64
	for i := range int64(21) {
		plans = append(plans, i+1)
	}
	g.dbs["a"] = qsDatabase(5, plans...)
	g.tick(t)
	docs := readSampleLines(t, g.r.Dir)
	if last := docs[len(docs)-1]; last.Kind != queryStoreKind || !last.Truncated || len(g.lines(t)[0].Plans) != 20 {
		t.Fatalf("last = %+v", last)
	}
}

func TestQueryStoreDiscoveryFailures(t *testing.T) {
	old := newQSRig(t)
	old.main.errFor = qsErrOn(stmtQueryStoreDBs, fixedStatementQueryError(context.Background(), stmtQueryStoreDBs, mssql.Error{Number: 207, Message: "Invalid column name"}))
	old.tick(t)
	old.now = old.now.Add(24 * time.Hour)
	old.tick(t)
	if n := old.main.count(stmtQueryStoreDBs); n != 1 {
		t.Errorf("a server without Query Store was asked %d times", n)
	}
	login := newQSRig(t)
	login.main.errFor = qsErrOn(stmtQueryStoreDBs, classified(CodeLoginFailed))
	login.tick(t)
	login.tick(t)
	if st := login.r.CurrentState(); st.AutoOff || st.Failures != 0 || login.closes != 0 || login.main.count(stmtQueryStoreDBs) != 1 {
		t.Errorf("discovery failure reached the recorder: %+v closes %d asks %d", st, login.closes, login.main.count(stmtQueryStoreDBs))
	}
	sys := newQSRig(t, dbRow(4, "msdb"))
	sys.tick(t)
	if len(sys.asked) != 0 {
		t.Errorf("a system database was opened: %v", sys.asked)
	}
}

func TestQueryStoreWaitsWhenTheTickRanOutOfTime(t *testing.T) {
	g := newQSRig(t, dbRow(5, "a"))
	g.dbs["a"] = qsDatabase(5)
	g.r.samplers = append(g.r.samplers, baseSampler("bb:tempdb", "zz"))
	g.main.onQuery = func(text string) {
		if text == stmtWaits {
			time.Sleep(tickBudget + 50*time.Millisecond)
		}
	}
	if testing.Short() {
		t.Skip("sleeps for a whole tick budget")
	}
	_ = g.r.Tick(g.now)
	if g.main.count(stmtQueryStoreDBs) != 0 {
		t.Error("a slow tick must not add the Query Store pass")
	}
}

func TestUsableDatabaseName(t *testing.T) {
	for name, want := range map[string]bool{
		"app": true, "x;Server=evil": true, "a]b'\"{}=": true, "данные": true, " lead": true, strings.Repeat("я", 128): true,
		"": false, strings.Repeat("a", 129): false, "a\x00b": false, "a\nb": false, "a\u0085b": false, "bad\xff": false, "a\U0001F600": false, "a\uFFFDb": false,
	} {
		if got := usableDatabaseName(name); got != want {
			t.Errorf("%q = %v, want %v", name, got, want)
		}
	}
	for _, name := range []string{"", "a\nb", "a\U0001F600"} {
		if _, _, err := DefaultConnectDatabase(context.Background(), ConnConfig{Server: "localhost"}, name); Classify(err).Code != CodeDatabase {
			t.Errorf("%q reached the connect: %v", name, err)
		}
	}
}

// The real connect path over a fake driver: the driver is asked for exactly the discovered name, as the typed field, and nothing else of
// the connection differs from the main one, whatever the name looks like.
func TestQueryStoreConnectAsksTheDriverForExactlyThatDatabase(t *testing.T) {
	gc := &residConnector{}
	var got []msdsn.Config
	old := connectInner
	connectInner = func(cfg msdsn.Config, _ mssql.Dialer) driver.Connector { got = append(got, cfg); return gc }
	t.Cleanup(func() { connectInner = old })
	cfg := ConnConfig{Server: "localhost", Port: 14330, Login: &Login{User: "bb", Password: "p;database=x"}, TrustServerCertificate: true}
	names := []string{"", "x;Server=evil;encrypt=disable", "a]b'\"?database=master&encrypt=disable#", "данные"}
	for _, name := range names {
		var closeConn func() error
		var err error
		if name == "" {
			_, closeConn, err = DefaultConnectContext(context.Background(), cfg)
		} else {
			_, closeConn, err = DefaultConnectDatabase(context.Background(), cfg, name)
		}
		if err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		_ = closeConn()
	}
	if len(got) != len(names) {
		t.Fatalf("%d connects, want %d", len(got), len(names))
	}
	main := got[0]
	for i, c := range got {
		if c.Database != names[i] {
			t.Errorf("connect %d asked for %q, want %q", i, c.Database, names[i])
		}
		if i > 0 && (c.TLSConfig == nil || c.TLSConfig == main.TLSConfig || reflect.ValueOf(c.Parameters).Pointer() == reflect.ValueOf(main.Parameters).Pointer()) {
			t.Errorf("connect %d shares TLS settings or a map with the main connection", i)
		}
		if c.Host != main.Host || c.Port != main.Port || c.User != main.User || c.Password != main.Password || c.Encryption != main.Encryption ||
			!reflect.DeepEqual(c.Parameters, main.Parameters) || c.ConnTimeout != main.ConnTimeout {
			t.Errorf("connect %d differs from the main connection in more than the database", i)
		}
	}
	for _, g := range gc.generations() {
		assertResidCeilingFirst(t, g)
		if !g.isClosed() {
			t.Error("a second connection was left open")
		}
	}
}

func TestQueryStoreStatementsReadNoText(t *testing.T) {
	want := map[string]string{
		"bb:querystore": "database_id,qhash,qs_plan_id,qs_forced,qs_force_fail,qs_plans,qs_execs,qs_avg_us,qs_max_us,qs_cpu_avg_us,qs_cpu_max_us,qs_last_exec",
		"bb:qsdbs":      "database_id,name,qs_access",
		"bb:qsceiling":  "qs_db,qs_owner,qs_perm_empty,qs_perm_outside",
		"bb:qsstate":    "database_id,actual_state,readonly_reason,current_storage_size_mb,max_storage_size_mb",
	}
	for id, cols := range want {
		text := statements[id]
		if got := strings.Join(outputColumns(t, text), ","); got != cols {
			t.Errorf("%s columns = %s, want %s", id, got, cols)
		}
		if tok := bannedToken(text); tok != "" || strings.Contains(text, "query_text") {
			t.Errorf("%s names %q", id, tok)
		}
	}
	if _, ok := columnKeys["name"]; ok || extraColumnKeys["name"] != "" {
		t.Error("a database name has a place in an output struct")
	}
	bad := strings.Replace(stmtQueryStore, "JOIN sys.query_store_query AS q", "JOIN sys.query_store_query_text AS t ON t.query_text_id = 1 JOIN sys.query_store_query AS q", 1)
	if err := lintStatement("bb:querystore", bad); err == nil || !strings.Contains(err.Error(), "query_store_query_text") {
		t.Errorf("the lint let the text view through: %v", err)
	}
}

func TestQueryStoreUnsupportedColumn(t *testing.T) {
	missing := mssql.Error{Number: 207, Message: "Invalid column name 'is_query_store_on'."}
	for _, text := range []string{stmtQueryStoreDBs, stmtQueryStoreState, stmtQueryStore} {
		if e := Classify(fixedStatementQueryError(context.Background(), text, missing)); e.Code != CodeNotSupported || strings.Contains(e.Message, "column") {
			t.Errorf("207 = %+v", e)
		}
	}
	if e := Classify(fixedStatementQueryError(context.Background(), stmtWaits, missing)); e.Code == CodeNotSupported {
		t.Error("207 on another statement must stay a failure")
	}
}

func TestValidQueryStore(t *testing.T) {
	st := func(n uint8) *uint8 { return &n }
	plan := QueryStorePlan{QHash: qsHash, PlanID: 1, PlanCount: 1, Execs: 1, LastExec: 1766500000}
	ok := QueryStore{DatabaseID: 5, Outcome: QueryStoreRead, State: st(2), Plans: []QueryStorePlan{plan}}
	if !ValidQueryStore(ok) || !ValidQueryStore(QueryStore{DatabaseID: 5, Outcome: QueryStoreTimeout, State: st(2)}) {
		t.Fatal("a good line was refused")
	}
	for name, change := range map[string]func(*QueryStore){
		"system database": func(q *QueryStore) { q.DatabaseID = 4 }, "id too big": func(q *QueryStore) { q.DatabaseID = 40000 },
		"outcome": func(q *QueryStore) { q.Outcome = "Payroll" }, "no state": func(q *QueryStore) { q.State = nil },
		"off but read": func(q *QueryStore) { q.State = st(0) }, "plans beside a failure": func(q *QueryStore) { q.Outcome = QueryStoreFailed },
		"hash": func(q *QueryStore) { q.Plans[0].QHash = "SELECT 1" }, "plan id": func(q *QueryStore) { q.Plans[0].PlanID = 0 },
		"forced": func(q *QueryStore) { q.Plans[0].Forced = 2 }, "execs": func(q *QueryStore) { q.Plans[0].Execs = 0 },
		"cpu": func(q *QueryStore) { q.Plans[0].CPUMaxUs = -1 }, "far future": func(q *QueryStore) { q.Plans[0].LastExec = queryStoreMaxEpoch },
		"twice": func(q *QueryStore) { q.Plans = append(q.Plans, q.Plans[0]) }, "too many": func(q *QueryStore) { q.Plans = make([]QueryStorePlan, 21) },
	} {
		q := ok
		q.Plans = []QueryStorePlan{plan}
		change(&q)
		if ValidQueryStore(q) {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, bad := queryStoreOutcome(errors.New("x")), queryStoreOutcome(errQueryStoreRow); bad != QueryStoreFailed {
		t.Error("an unknown failure must be the fixed word")
	}
}
