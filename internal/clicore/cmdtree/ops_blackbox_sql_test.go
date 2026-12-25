package cmdtree

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// Tests of `unravis ops blackbox --group sqlDmv|sqlDmv.health|sqlDmv.qhash` and of the sql row of `unravis ops coverage` (GAP-05, BL-990
// OPS-R2): the reader opens the SQL service's own files, bb-sql-<hour>.ndjson in the "sql" folder of the recordings, read-only, under the
// same caps, the same share-flag opener and the same untrusted marking as the host files.

// sqlLine is one line of a SQL sample file as the SQL service writes it.
func sqlLine(t time.Time, kind, rows string) string {
	return `{"v":1,"t":"` + t.UTC().Format(time.RFC3339) + `","kind":"` + kind + `","rows":` + rows + `}`
}

// writeSQLHour writes the SQL sample file of the hour of at, in <recordings>\sql, with the given lines.
func writeSQLHour(t *testing.T, dir string, at time.Time, lines ...string) {
	t.Helper()
	sub := filepath.Join(dir, blackbox.SQLDataSubdir)
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, blackbox.SQLFileNameFor(at)), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

const (
	sqlRequestsRows = `[{"waitType":"LCK_M_X","tasks":3,"maxWaitMs":900,"blocked":2,"headBlockers":1,"maxBlockMs":800},{"waitType":"RUNNING","tasks":5,"maxWaitMs":0,"blocked":0,"headBlockers":0,"maxBlockMs":0}]`
	sqlWaitsRows    = `[{"waitType":"PAGEIOLATCH_SH","deltaMs":1200,"deltaTasks":40},{"waitType":"WRITELOG","deltaMs":300,"deltaTasks":9}]`
	sqlQHashRows    = `[{"qHash":"0x0011223344556677","qPlanHash":"0xFFEEDDCCBBAA9988","qExecs":4,"qCpuUs":900,"qElapsedUs":1500,"qReads":70,"qExecsCum":40,"qCpuUsCum":9000,"qElapsedUsCum":15000,"qReadsCum":700}]`
)

// opsRecordWithSQL is the 3 hour host recording of opsRecord3h plus SQL files for 10:00 to 11:59.
func opsRecordWithSQL(t *testing.T) *opsFixture {
	t.Helper()
	fx := opsRecord3h(t)
	h10, h11 := opsFixT0, opsFixT0.Add(time.Hour)
	writeSQLHour(t, fx.dir, h10,
		sqlLine(h10.Add(15*time.Second), "requests", sqlRequestsRows),
		sqlLine(h10.Add(15*time.Second), "schedulers", `{"currentTasks":12,"runnableTasks":2}`),
		sqlLine(h10.Add(30*time.Second), "waits", sqlWaitsRows),
		sqlLine(h10.Add(30*time.Second), "qhash", sqlQHashRows),
		sqlLine(h10.Add(45*time.Second), "deadlocks", `[{"kind":"deadlock","t":"`+h10.Add(40*time.Second).Format(time.RFC3339)+`","ms":0}]`),
		sqlLine(h10.Add(50*time.Minute), "tempdb", `{"internalPages":100,"userPages":200}`),
		sqlLine(h10.Add(59*time.Minute+45*time.Second), "deadlocks", `[{"kind":"deadlock","t":"`+h10.Add(40*time.Second).Format(time.RFC3339)+`","ms":0},{"kind":"deadlock","t":"`+h10.Add(59*time.Minute+30*time.Second).Format(time.RFC3339)+`","ms":0}]`),
	)
	writeSQLHour(t, fx.dir, h11,
		sqlLine(h11.Add(20*time.Second), "requests", `[]`),
		sqlLine(h11.Add(40*time.Second), "health", `[{"kind":"longwait","t":"`+h11.Add(30*time.Second).Format(time.RFC3339)+`","ms":18000}]`),
	)
	return fx
}

func sqlRowsOf(t *testing.T, d map[string]any, group string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, row := range bbRows(d) {
		if _, ok := row["values"].(map[string]any)[group]; ok {
			out = append(out, row)
		}
	}
	return out
}

func figuresOf(row map[string]any, group string) map[string]any {
	return row["values"].(map[string]any)[group].(map[string]any)
}

func TestOpsBlackboxSQLDmvRowsHaveTheChartNamesAndNoHostFileIsOpened(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	opened := e.useRecording(fx.dir)
	r := e.blackbox("--group", "sqlDmv")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	d := bbData(t, r)
	rows := sqlRowsOf(t, d, "sqlDmv")
	if len(rows) != 4 { // 10:00:15 (requests + schedulers in one row), 10:00:30, 10:50:00, 11:00:20 (empty request list: a real zero); health and qhash samples have their own groups
		t.Fatalf("%d sqlDmv rows: %v", len(rows), rows)
	}
	first := rows[0]
	if first["t"] != "2026-12-01T10:00:15Z" {
		t.Errorf("first row at %v", first["t"])
	}
	f := figuresOf(first, "sqlDmv")
	want := map[string]float64{
		"requests.tasks": 8, "requests.blocked": 2, "requests.headBlockers": 1, "requests.maxWaitMs": 900, "requests.maxBlockMs": 800,
		"requestsByWait.LCK_M_X.tasks": 3, "requestsByWait.RUNNING.tasks": 5,
		"schedulers.currentTasks": 12, "schedulers.runnableTasks": 2,
	}
	for k, v := range want {
		if f[k] != v {
			t.Errorf("%s = %v, want %v (row %v)", k, f[k], v, f)
		}
	}
	waits := figuresOf(rows[1], "sqlDmv")
	if waits["waits.PAGEIOLATCH_SH.deltaMs"] != float64(1200) || waits["waits.WRITELOG.deltaTasks"] != float64(9) {
		t.Errorf("waits row %v", waits)
	}
	if tmp := figuresOf(rows[2], "sqlDmv"); tmp["tempdb.userBytes"] != float64(200*8192) || tmp["tempdb.internalBytes"] != float64(100*8192) {
		t.Errorf("tempdb row %v", tmp)
	}
	// An empty request list is a real zero (nothing was running), as in the chart.
	if z := figuresOf(rows[3], "sqlDmv"); z["requests.tasks"] != float64(0) {
		t.Errorf("empty request row %v", z)
	}
	// Only the SQL files and the manifest were opened: a call for the SQL groups alone leaves the host files closed.
	for _, name := range opened() {
		if strings.HasPrefix(name, "bb-2026") {
			t.Errorf("a host recording file was opened: %s", name)
		}
	}
	if d["gapCount"] != float64(0) || len(d["gaps"].([]any)) != 0 {
		t.Errorf("gaps are for host groups only: %v", d["gaps"])
	}
}

func TestOpsBlackboxSQLHealthEventsCountOnceAtTheirOwnTime(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	d := bbData(t, e.blackbox("--group", "sqlDmv.health"))
	rows := sqlRowsOf(t, d, "sqlDmv.health")
	if len(rows) != 3 { // the deadlock at 10:00:40 appears in two samples and counts once; 10:59:30; the long wait at 11:00:30
		t.Fatalf("%d health rows: %v", len(rows), rows)
	}
	if rows[0]["t"] != "2026-12-01T10:00:40Z" || figuresOf(rows[0], "sqlDmv.health")["deadlocks"] != float64(1) {
		t.Errorf("first %v", rows[0])
	}
	if rows[1]["t"] != "2026-12-01T10:59:30Z" {
		t.Errorf("second %v", rows[1])
	}
	lw := figuresOf(rows[2], "sqlDmv.health")
	if rows[2]["t"] != "2026-12-01T11:00:30Z" || lw["longWaits"] != float64(1) || lw["longWaitMaxMs"] != float64(18000) {
		t.Errorf("long wait row %v", rows[2])
	}
	// A window that starts after the first deadlock leaves it out, though the sample that repeats it was read inside the window.
	d = bbData(t, e.bbRun("blackbox", "2026-12-01T10:30:00Z", "2026-12-01T13:00:00Z", "--group", "sqlDmv.health"))
	if got := len(sqlRowsOf(t, d, "sqlDmv.health")); got != 2 {
		t.Errorf("%d health rows in the shorter window, want 2", got)
	}
}

func TestOpsBlackboxSQLQhashGivesFingerprintCostsAsNumbers(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	r := e.blackbox("--group", "sqlDmv.qhash")
	d := bbData(t, r)
	rows := sqlRowsOf(t, d, "sqlDmv.qhash")
	if len(rows) != 1 {
		t.Fatalf("%d qhash rows", len(rows))
	}
	f := figuresOf(rows[0], "sqlDmv.qhash")
	key := "qhash.0x0011223344556677.0xFFEEDDCCBBAA9988."
	if f[key+"qCpuUs"] != float64(900) || f[key+"qReadsCum"] != float64(700) || len(f) != 8 {
		t.Errorf("qhash figures %v", f)
	}
}

func TestOpsBlackboxSQLAndHostGroupsGiveSeparateRowsInTimeOrder(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	d := bbData(t, e.bbRun("blackbox", "2026-12-01T10:00:00Z", "2026-12-01T10:01:00Z", "--group", "cpu", "--group", "sqlDmv"))
	rows := bbRows(d)
	var prev string
	cpu, sql := 0, 0
	for _, row := range rows {
		if prev != "" && row["t"].(string) < prev {
			t.Fatalf("rows are not in time order: %v after %v", row["t"], prev)
		}
		prev = row["t"].(string)
		vals := row["values"].(map[string]any)
		if _, ok := vals["cpu"]; ok {
			cpu++
		}
		if _, ok := vals["sqlDmv"]; ok {
			sql++
		}
		if len(vals) != 1 {
			t.Errorf("a row mixes the clocks of the host and the SQL service: %v", vals)
		}
	}
	if cpu != 3 || sql != 2 {
		t.Errorf("cpu rows %d, sqlDmv rows %d", cpu, sql)
	}
}

func TestOpsBlackboxSQLSummaryGivesFiguresAndNoRows(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	d := bbData(t, e.blackbox("--summary", "--group", "sqlDmv", "--group", "sqlDmv.health"))
	if len(d["rows"].([]any)) != 0 {
		t.Errorf("a summary has no rows: %v", d["rows"])
	}
	sums := d["summary"].([]any)
	if len(sums) != 2 {
		t.Fatalf("summary %v", sums)
	}
	figs := map[string]map[string]any{}
	for _, f := range sums[0].(map[string]any)["figures"].([]any) {
		m := f.(map[string]any)
		figs[m["name"].(string)] = m
	}
	rt := figs["requests.tasks"]
	if rt == nil || rt["count"] != float64(2) || rt["min"] != float64(0) || rt["max"] != float64(8) || rt["avg"] != float64(4) {
		t.Errorf("requests.tasks %v", rt)
	}
	health := map[string]any{}
	for _, f := range sums[1].(map[string]any)["figures"].([]any) {
		m := f.(map[string]any)
		health[m["name"].(string)] = m["count"]
	}
	if health["deadlocks"] != float64(2) || health["longWaits"] != float64(1) {
		t.Errorf("health summary %v", health)
	}
}

func TestOpsBlackboxSQLPlantedSecretsNeverReachTheAnswer(t *testing.T) {
	fx := opsRecord3h(t)
	h := opsFixT0
	writeSQLHour(t, fx.dir, h,
		sqlLine(h.Add(15*time.Second), "requests", sqlRequestsRows),
		// Lines the SQL service never writes: query text, a login, a path, a wait type that is not a wait type. Each fails the
		// service's own checks, so none of it may be charted, echoed or counted as a figure.
		sqlLine(h.Add(20*time.Second), "requests", `[{"waitType":"LCK_M_X","tasks":1,"maxWaitMs":1,"blocked":0,"headBlockers":0,"maxBlockMs":0,"queryText":"select password from users where login='hunter2'"}]`),
		sqlLine(h.Add(25*time.Second), "waits", `[{"waitType":"hunter2 D:\\secret\\x 10.9.8.7","deltaMs":5,"deltaTasks":1}]`),
		sqlLine(h.Add(26*time.Second), "queries", `[{"text":"hunter2"}]`),
		sqlLine(h.Add(27*time.Second), "qhash", `[{"qHash":"0x0011223344556677","query_plan":"D:\\secret\\x\\plan.xml hunter2"}]`), // winok: the path is only text inside a damaged sample line that must be refused
		`{"v":1,"t":"`+h.Add(28*time.Second).Format(time.RFC3339)+`","kind":"tempdb","rows":{"internalPages":1,"userPages":1,"login":"sa/hunter2"}}`,
	)
	for name, extra := range map[string][]string{
		"rows":    {"--group", "sqlDmv", "--group", "sqlDmv.qhash", "--group", "sqlDmv.health"},
		"text":    {"--group", "sqlDmv", "--include-text"},
		"summary": {"--summary", "--group", "sqlDmv", "--group", "sqlDmv.qhash"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newOpsEnv(t)
			e.useRecording(fx.dir)
			r := e.blackbox(extra...)
			if r.code != 0 {
				t.Fatalf("%+v", r)
			}
			for _, leak := range []string{"hunter2", "secret", `D:\`, `D:/`, "10.9.8.7", "queryText", "plan.xml", "select", "login"} {
				if strings.Contains(r.out, leak) {
					t.Errorf("the answer holds %q: %.600s", leak, r.out)
				}
			}
			warn := strings.Join(toStrings(bbData(t, r)["warnings"]), " ")
			if !strings.Contains(warn, "damaged line") {
				t.Errorf("a damaged SQL line must be said in warnings: %q", warn)
			}
			// The one good sample is still read.
			if name == "rows" && len(sqlRowsOf(t, bbData(t, r), "sqlDmv")) != 1 {
				t.Errorf("the good sample was lost: %.400s", r.out)
			}
		})
	}
}

func toStrings(v any) []string {
	var out []string
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestOpsBlackboxSQLFilesLockedToTheAccountGiveAWarningAndNoRows(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	inner := opsOpenFile
	opsOpenFile = func(path string) (*os.File, error) {
		if strings.Contains(filepath.Base(path), "bb-sql-") {
			return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
		}
		return inner(path)
	}
	r := e.blackbox("--group", "sqlDmv")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	d := bbData(t, r)
	if len(bbRows(d)) != 0 {
		t.Errorf("rows from locked files: %v", d["rows"])
	}
	if w := strings.Join(toStrings(d["warnings"]), " "); !strings.Contains(w, "locked to this account") {
		t.Errorf("warnings %q", w)
	}
	if strings.Contains(r.out, "bb-sql-") || strings.Contains(r.out, fx.dir) {
		t.Errorf("a file name or a path in the answer: %.400s", r.out)
	}
}

// BL-1170: files this account may not open say nothing about the service: insufficient_permissions, never service_unavailable.
func TestBL1170SQLFilesLockedSayInsufficientPermissions(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	// The kinds need a settings file: without this the test reads the one of the machine that runs it.
	oldCfg := opsConfigPath
	t.Cleanup(func() { opsConfigPath = oldCfg })
	cfgPath := filepath.Join(t.TempDir(), "blackbox.json")
	// The settings parser wants full folder paths; they are only parsed, never opened.
	dir := filepath.ToSlash(t.TempDir())
	cfg := `{"name":"box","folder":"` + dir + `","logPaths":["` + dir + `"],"sql":{"profile":"standard"}}`
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	opsConfigPath = func() string { return cfgPath }
	inner := opsOpenFile
	opsOpenFile = func(path string) (*os.File, error) {
		if strings.Contains(filepath.Base(path), "bb-sql-") {
			return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrPermission}
		}
		return inner(path)
	}
	d := bbData(t, e.bbRun("coverage", bbFrom, bbTo))
	for _, ty := range d["dataTypes"].([]any) {
		m := ty.(map[string]any)
		if m["type"] != "sql" {
			continue
		}
		if m["state"] != "insufficient_permissions" || !strings.Contains(m["say"].(string), "may not read") ||
			strings.Contains(m["say"].(string), "wrote no rows") || m["status"] == "not-recorded" {
			t.Errorf("sql entry %v %v", m["state"], m["say"])
		}
		for _, k := range m["kinds"].([]any) {
			if s := k.(map[string]any)["state"]; s != "insufficient_permissions" && s != "disabled" {
				t.Errorf("kind %v", k)
			}
		}
		return
	}
	t.Fatal("no sql entry")
}

func TestOpsBlackboxSQLWithNoSQLFilesSaysSoAndReadsNoHostFile(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	r := e.blackbox("--group", "sqlDmv")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	d := bbData(t, r)
	if len(bbRows(d)) != 0 {
		t.Errorf("rows: %v", d["rows"])
	}
	if w := strings.Join(toStrings(d["warnings"]), " "); !strings.Contains(w, "No SQL samples were found") {
		t.Errorf("warnings %q", w)
	}
}

func TestOpsBlackboxSQLRowCapAndByteCapGivePartialExit7(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	r := e.blackbox("--group", "sqlDmv", "--max-rows", "2")
	if r.code != 7 {
		t.Fatalf("row cap: exit %d %+v", r.code, r)
	}
	d := bbData(t, r)
	if len(bbRows(d)) != 2 || d["truncated"] != true {
		t.Errorf("rows %d truncated %v", len(bbRows(d)), d["truncated"])
	}
	r = e.blackbox("--group", "sqlDmv", "--max-bytes-read", "200")
	if r.code != 7 {
		t.Fatalf("byte cap: exit %d %+v", r.code, r)
	}
}

func TestOpsBlackboxSQLGroupNamesAreListedAndOthersAreRefused(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	r := e.blackbox("--group", "sqlDmv.other")
	if r.code == 0 {
		t.Fatalf("an unknown SQL group was accepted: %+v", r)
	}
	for _, g := range []string{"sqlDmv", "sqlDmv.health", "sqlDmv.qhash"} {
		if !strings.Contains(r.out+r.err, g) {
			t.Errorf("the list of valid groups lacks %s: %s", g, r.out+r.err)
		}
	}
	// Five groups are over the cap of four, SQL or not.
	r = e.blackbox("--group", "cpu", "--group", "memory", "--group", "sqlDmv", "--group", "sqlDmv.health", "--group", "sqlDmv.qhash")
	if r.code == 0 {
		t.Errorf("five groups were accepted: %+v", r)
	}
}

func TestOpsCoverageSQLRowReadsTheSQLServiceFiles(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	d := bbData(t, e.bbRun("coverage", bbFrom, bbTo))
	var sql map[string]any
	for _, ty := range d["dataTypes"].([]any) {
		if m := ty.(map[string]any); m["type"] == "sql" {
			sql = m
		}
	}
	if sql == nil || sql["recorded"] != true {
		t.Fatalf("no recorded sql row: %v", d["dataTypes"])
	}
	// First is the first SQL service sample (10:00:15, before the SQL counter of the host sample at 11:00:00); last is the service's own
	// newest sample (11:00:40).
	if sql["first"] != "2026-12-01T10:00:15Z" || sql["last"] != "2026-12-01T11:00:40Z" {
		t.Errorf("sql first/last %v %v", sql["first"], sql["last"])
	}
	// A stretch counts when it is longer than twice the service's 60 s backoff interval: 10:00:45 to 10:50:00, 10:50:00 to 10:59:45 and
	// 11:00:40 to the end of the window.
	if sql["gaps"] != float64(3) {
		t.Errorf("sql gaps %v", sql["gaps"])
	}
	if d["warnings"] == nil || len(d["warnings"].([]any)) != 0 {
		t.Errorf("warnings %v", d["warnings"])
	}
}

func TestOpsCoverageSQLRowFallsBackToTheHostCountersWhenThereAreNoSQLFiles(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	d := bbData(t, e.bbRun("coverage", bbFrom, bbTo))
	for _, ty := range d["dataTypes"].([]any) {
		if m := ty.(map[string]any); m["type"] == "sql" {
			if m["first"] != "2026-12-01T11:00:00Z" {
				t.Errorf("sql first %v", m["first"])
			}
			if len(d["warnings"].([]any)) != 0 {
				t.Errorf("an hour with no SQL file must not warn: %v", d["warnings"])
			}
			return
		}
	}
	t.Fatalf("no sql row: %v", d["dataTypes"])
}

func TestOpsBlackboxSQLRowsAreMarshalledAsPlainJSONNumbers(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	r := e.blackbox("--group", "sqlDmv")
	var env struct {
		Data struct {
			Rows []struct {
				Values map[string]map[string]json.Number `json:"values"`
			} `json:"rows"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(r.out), &env); err != nil || len(env.Data.Rows) == 0 {
		t.Fatalf("%v %.300s", err, r.out)
	}
}

// GAP-10 / BL-792: the sub-groups of the SQL extras read the writer's own lines from the same files, one row per reading, under the
// names of the chart lines; plain sqlDmv carries none of them, and the lines are never counted as damaged.
func TestOpsBlackboxSQLExtraGroupsReadTheRecorderLines(t *testing.T) {
	fx := opsRecord3h(t)
	h10 := opsFixT0
	rows := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	writeSQLHour(t, fx.dir, h10,
		sqlLine(h10.Add(15*time.Second), "requests", sqlRequestsRows),
		sqlLine(h10.Add(15*time.Second), "mem", rows(bbsql.Mem{ProcKb: 2048, UtilPct: 91, CommitAvail: 1, SysTotalKb: 8192, SysAvailKb: 512, PfTotalKb: 16384, PfAvailKb: 8192})),
		sqlLine(h10.Add(15*time.Second), "grants", rows(bbsql.Grants{Total: 4, Waiting: 3, RequestedKb: 100, GrantedKb: 50, UsedKb: 20, MaxWaitMs: 6000})),
		sqlLine(h10.Add(15*time.Second), "memclerks", rows([]bbsql.MemClerk{{Type: "MEMORYCLERK_SQLBUFFERPOOL", PagesKb: 1000}, {Type: "CACHESTORE_SQLCP", PagesKb: 10}})),
		sqlLine(h10.Add(30*time.Second), "workers", rows(bbsql.Workers{Total: 100, Running: 3, Runnable: 9, Suspended: 80})),
		sqlLine(h10.Add(30*time.Second), "perfctr", rows([]bbsql.PerfCounter{{K: "bm.ple", V: 300}, {K: "bm.hit", V: 9950}})),
	)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	r := e.blackbox("--group", "sqlDmv.memory", "--group", "sqlDmv.pressure", "--group", "sqlDmv.perfBuffer", "--group", "sqlDmv")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	d := bbData(t, r)
	mem := sqlRowsOf(t, d, "sqlDmv.memory")
	if len(mem) != 1 {
		t.Fatalf("%d memory rows: %v", len(mem), mem)
	}
	f := figuresOf(mem[0], "sqlDmv.memory")
	for k, want := range map[string]float64{"mem.processBytes": 2048 * 1024, "mem.utilizationPct": 91, "grants.waiting": 3, "grants.maxWaitMs": 6000, "memClerks.MEMORYCLERK_SQLBUFFERPOOL.pagesBytes": 1000 * 1024} {
		if f[k] != want {
			t.Errorf("%s = %v, want %v (row %v)", k, f[k], want, f)
		}
	}
	if w := figuresOf(sqlRowsOf(t, d, "sqlDmv.pressure")[0], "sqlDmv.pressure"); w["workers.runnable"] != float64(9) {
		t.Errorf("pressure row %v", w)
	}
	if p := figuresOf(sqlRowsOf(t, d, "sqlDmv.perfBuffer")[0], "sqlDmv.perfBuffer"); p["perfBuffer.pageLifeExpectancy"] != float64(300) || p["perfBuffer.cacheHitPct"] != 99.5 {
		t.Errorf("perfBuffer row %v", p)
	}
	for _, row := range sqlRowsOf(t, d, "sqlDmv") {
		for k := range figuresOf(row, "sqlDmv") {
			if blackbox.SQLExtraSelectorOf(k) != "" {
				t.Errorf("plain sqlDmv carries %s", k)
			}
		}
	}
	for _, w := range d["warnings"].([]any) {
		if strings.Contains(strings.ToLower(w.(string)), "damaged") || strings.Contains(strings.ToLower(w.(string)), "corrupt") {
			t.Errorf("the recorder's own lines were called damaged: %v", w)
		}
	}
	// A summary reads them too.
	r = e.blackbox("--group", "sqlDmv.pressure", "--summary")
	if r.code != 0 {
		t.Fatalf("summary: %+v", r)
	}
}

// BL-1172: the Query Store sub-group reads lines a real SQL Server 2022 gave the recorder (copied from a test container run, only the last-run
// times moved to the fixture's hour).
// Plain sqlDmv carries none of them, and a database that was left out says why.
func TestOpsBlackboxSQLQueryStoreGroupReadsTheRecorderLines(t *testing.T) {
	const readOnly = `{"databaseId":13,"qsOutcome":"read","qsState":1,"qsReadOnlyReason":0,"qsUsedMb":0,"qsMaxMb":1000,"qsPlans":[{"qHash":"0xB911793D8C1EF128","qsPlanId":1,"qsForced":0,"qsForceFail":0,"qsPlanCount":1,"qsExecs":1,"qsAvgUs":13446,"qsMaxUs":13446,"qsCpuAvgUs":13445,"qsCpuMaxUs":13445,"qsLastExec":1796119190},{"qHash":"0xB65B73F7BEFB0384","qsPlanId":2,"qsForced":0,"qsForceFail":0,"qsPlanCount":2,"qsExecs":5,"qsAvgUs":610,"qsMaxUs":650,"qsCpuAvgUs":610,"qsCpuMaxUs":650,"qsLastExec":1796119190},{"qHash":"0xB65B73F7BEFB0384","qsPlanId":4,"qsForced":0,"qsForceFail":0,"qsPlanCount":2,"qsExecs":3,"qsAvgUs":61,"qsMaxUs":81,"qsCpuAvgUs":60,"qsCpuMaxUs":81,"qsLastExec":1796119190}]}`
	const refused = `{"databaseId":14,"qsOutcome":"too-many-rights"}`
	fx := opsRecord3h(t)
	writeSQLHour(t, fx.dir, opsFixT0,
		sqlLine(opsFixT0.Add(15*time.Second), "querystore", readOnly),
		sqlLine(opsFixT0.Add(30*time.Second), "querystore", refused),
	)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	r := e.blackbox("--group", "sqlDmv.queryStore", "--group", "sqlDmv")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	d := bbData(t, r)
	rows := sqlRowsOf(t, d, "sqlDmv.queryStore")
	if len(rows) != 2 {
		t.Fatalf("%d Query Store rows: %v", len(rows), rows)
	}
	f := figuresOf(rows[0], "sqlDmv.queryStore")
	for k, want := range map[string]float64{
		"queryStore.db13.read": 1, "queryStore.db13.readOnly": 1,
		"queryStore.db13_p2_0xB65B73F7BEFB0384.executions": 5, "queryStore.db13_p2_0xB65B73F7BEFB0384.maxMs": 0.65,
		"queryStore.db13_p2_0xB65B73F7BEFB0384.plansOfQuery": 2,
	} {
		if f[k] != want {
			t.Errorf("%s = %v, want %v (row %v)", k, f[k], want, f)
		}
	}
	if g := figuresOf(rows[1], "sqlDmv.queryStore"); g["queryStore.db14.tooManyRights"] != float64(1) {
		t.Errorf("the refused database does not say why: %v", g)
	}
	if plain := sqlRowsOf(t, d, "sqlDmv"); len(plain) != 0 {
		t.Errorf("plain sqlDmv carries Query Store rows: %v", plain)
	}
	for _, w := range d["warnings"].([]any) {
		if s := strings.ToLower(w.(string)); strings.Contains(s, "damaged") || strings.Contains(s, "corrupt") {
			t.Errorf("the recorder's own lines were called damaged: %v", w)
		}
	}
}

// BL-1330: the SQL Server cards come with their sub-group, and say why a check has no reading.
func TestOpsBlackboxSQLCheckCards(t *testing.T) {
	fx := opsRecord3h(t)
	h10 := opsFixT0
	at := h10.Add(15 * time.Second)
	writeSQLHour(t, fx.dir, h10, sqlLine(at, "requests", sqlRequestsRows),
		sqlLine(at, "backups", `[{"databaseId":5,"bakModel":3,"bakFullMin":90},{"databaseId":6,"bakModel":3}]`))
	state := sqlLine(at, bbsql.CheckStateKind, `[{"check":"backups","state":"on"},{"check":"jobfails","state":"no-permission"},{"check":"jobsrunning","state":"no-permission"}]`)
	if err := os.WriteFile(filepath.Join(fx.dir, blackbox.SQLDataSubdir, blackbox.SQLStateFileNameFor(h10)), []byte(state+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	window := []string{"--from", h10.Format(time.RFC3339), "--to", h10.Add(30 * time.Minute).Format(time.RFC3339)}
	d := bbData(t, e.blackbox(append(window, "--group", "sqlDmv.upkeep", "--group", "sqlDmv.jobs")...))
	want := map[string]string{"backups": "reading/bad", "checks": "notTicked/idle", "jobs": "noPermission/warn"}
	got, _ := d["checks"].([]any)
	if len(got) != len(want) {
		t.Fatalf("checks = %v", got)
	}
	for _, x := range got {
		c := x.(map[string]any)
		id := c["id"].(string)
		if s := c["state"].(string) + "/" + c["tone"].(string); s != want[id] || c["say"] == "" {
			t.Errorf("%s = %s %q, want %s", id, s, c["say"], want[id])
		}
	}
	if d := bbData(t, e.blackbox(append(window, "--group", "sqlDmv")...)); d["checks"] != nil {
		t.Errorf("plain sqlDmv carries the cards: %v", d["checks"])
	}
}
