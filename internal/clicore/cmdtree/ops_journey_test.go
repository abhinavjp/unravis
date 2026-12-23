package cmdtree

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// Consumer journeys (BL-1170, AUDIT section 12): the questions an investigator asks through the Salt-shaped ops reader, run through the
// real command tree over fixture recordings. They assert the content an investigator needs (the state word, the suspect), never only an
// exit code. The server-state journey is the one the RC Agent engineer could not do: "SQL is recorded, why can I not read it?".

func journeySQLRow(t *testing.T, d map[string]any) map[string]any {
	t.Helper()
	for _, dt := range d["dataTypes"].([]any) {
		if m := dt.(map[string]any); m["type"] == "sql" {
			return m
		}
	}
	t.Fatalf("no sql row in %v", d["dataTypes"])
	return nil
}

// Journey 1: version, then coverage, then what blocked whom, then the busiest query. The answer names the suspect.
func TestJourneyFromCoverageToTheSuspect(t *testing.T) {
	fx := opsRecordWithSQL(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	lastOK := opsFixT0.Add(time.Hour + 40*time.Second)
	writeJourneyPublic(t, fx.dir, blackbox.SQLPublic{V: 1, State: "on", LastOK: &lastOK, SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow})

	cov := journeySQLRow(t, bbData(t, e.bbRun("coverage", bbFrom, bbTo)))
	if cov["state"] != "observed" || cov["readable"] != true || cov["serviceState"] != "working" {
		t.Fatalf("coverage must say the SQL rows are observed and readable: %v", cov)
	}

	// Who is blocked and by what: the head blocker holds LCK_M_X for 800 ms with two tasks blocked.
	dmv := sqlRowsOf(t, bbData(t, e.blackbox("--group", "sqlDmv")), "sqlDmv")
	if len(dmv) == 0 {
		t.Fatal("sqlDmv returned no rows")
	}
	f := figuresOf(dmv[0], "sqlDmv")
	if f["requests.headBlockers"] != float64(1) || f["requests.blocked"] != float64(2) || f["requestsByWait.LCK_M_X.tasks"] != float64(3) || f["requests.maxBlockMs"] != float64(800) {
		t.Errorf("the blocking suspect is missing from the answer: %v", f)
	}

	// Which statement is the busiest: the query hash with its cumulative elapsed time, never its text.
	qh := sqlRowsOf(t, bbData(t, e.blackbox("--group", "sqlDmv.qhash")), "sqlDmv.qhash")
	if len(qh) == 0 {
		t.Fatal("sqlDmv.qhash returned no rows")
	}
	raw, _ := json.Marshal(qh)
	if !containsAll(string(raw), "0x0011223344556677", "qElapsedUs") {
		t.Errorf("the busiest query hash and its elapsed figure must be in the answer: %s", raw)
	}
}

// Journey 2: four server states, each with its own state word and reason, none of them an empty "all well".
func TestJourneyFourSQLServerStatesAnswerDifferently(t *testing.T) {
	failedAt := opsFixNow.Add(-2 * time.Minute)
	cases := []struct {
		name      string
		public    *blackbox.SQLPublic
		state     string
		reason    string
		serviceSt string
	}{
		{"SQL service not installed (the service says no sign-in)", &blackbox.SQLPublic{V: 1, State: "off", SignIn: blackbox.SQLSignInNone, WrittenAt: opsFixNow}, "service_unavailable", "not_installed", "not_installed"},
		{"SQL login needs a grant", &blackbox.SQLPublic{V: 1, State: "denied", Failures: 3, Code: "permission", FailedAt: &failedAt, SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow}, "insufficient_permissions", "", "needs_grant"},
		{"SQL collection turned off", &blackbox.SQLPublic{V: 1, State: "off", SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow}, "disabled", "", "turned_off"},
		{"SQL service stopped after failing", &blackbox.SQLPublic{V: 1, State: "backing-off", Failures: 5, FailedAt: &failedAt, SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow}, "stale_or_failed", "stale", "stopped"},
	}
	seen := map[string]string{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fx := opsRecord3h(t) // host recording, no SQL rows: the only thing that differs is the server state
			e := newOpsEnv(t)
			e.useRecording(fx.dir)
			if tc.public != nil {
				writeJourneyPublic(t, fx.dir, *tc.public)
			}
			row := journeySQLRow(t, bbData(t, e.bbRun("coverage", bbFrom, bbTo)))
			if row["state"] != tc.state || row["serviceState"] != tc.serviceSt || row["readable"] != false {
				t.Fatalf("got %v, want state %s serviceState %s readable false", row, tc.state, tc.serviceSt)
			}
			if tc.reason != "" && row["stateReason"] != tc.reason {
				t.Errorf("stateReason = %v, want %s", row["stateReason"], tc.reason)
			}
			if say, _ := row["say"].(string); say == "" {
				t.Errorf("the answer has no plain sentence: %v", row)
			}
			if row["state"] == "observed" || row["state"] == "no_incident" {
				t.Errorf("a SQL service that cannot be read must never read as healthy: %v", row)
			}
			key := row["state"].(string) + "/" + row["serviceState"].(string)
			if other, dup := seen[key]; dup {
				t.Errorf("%q and %q give the same answer %s", tc.name, other, key)
			}
			seen[key] = tc.name
		})
	}
}

// Journey 3 (BL-1172): a head blocking two sessions, one of which blocks a third, read back through `ops blackbox --group
// sqlDmv`. The answer must name the head, the busiest chain and the head's own query fingerprint, by number and fingerprint
// only: no statement text and no login field anywhere in the raw answer.
func TestJourneyBlockingChainNamesTheHeadAndItsQuery(t *testing.T) {
	fx := opsRecord3h(t)
	writeSQLHour(t, fx.dir, opsFixT0,
		sqlLine(opsFixT0.Add(15*time.Second), "blocking", `[`+
			`{"bkSpid":10,"bkBlocker":500,"bkWaitType":"LCK_M_X","bkWaitMs":900,"bkClass":"KEY","bkBlockerQHash":"0x00AABBCCDDEEFF11"},`+
			`{"bkSpid":20,"bkBlocker":500,"bkWaitType":"LCK_M_S","bkWaitMs":700,"bkClass":"PAGE","bkBlockerQHash":"0x00AABBCCDDEEFF11"},`+
			`{"bkSpid":30,"bkBlocker":20,"bkWaitType":"LCK_M_U","bkWaitMs":500,"bkClass":"KEY"}]`),
	)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	r := e.blackbox("--group", "sqlDmv")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	dmv := sqlRowsOf(t, bbData(t, r), "sqlDmv")
	if len(dmv) == 0 {
		t.Fatal("sqlDmv returned no rows")
	}
	f := figuresOf(dmv[0], "sqlDmv")
	if f["blocking.heads"] != float64(1) || f["blockingByHead.s500.blocked"] != float64(3) ||
		f["blockingByHeadQuery.0x00AABBCCDDEEFF11.blocked"] != float64(3) {
		t.Errorf("the head, its chain and its query fingerprint are missing from the answer: %v", f)
	}
	for _, leak := range []string{"queryText", "plan.xml", "select", "login", "password", "hunter2"} {
		if strings.Contains(r.out, leak) {
			t.Errorf("the answer holds %q: %.600s", leak, r.out)
		}
	}
}

// Journey 4 (BL-1173): a recording with blocking rows, read under a Standard-profile settings file that does not
// tick blocking. The sql row's per-kind breakdown must say blocking is disabled by this server's profile, naming
// the setting and the plain kind name, never silently empty; a kind the profile does tick (requests) still
// reads observed.
func TestJourneyBlockingDisabledByProfileNamesTheSetting(t *testing.T) {
	fx := opsRecordWithSQL(t)
	writeSQLHour(t, fx.dir, opsFixT0,
		sqlLine(opsFixT0.Add(15*time.Second), "blocking",
			`[{"bkSpid":10,"bkBlocker":500,"bkWaitType":"LCK_M_X","bkWaitMs":900,"bkClass":"KEY","bkBlockerQHash":"0x00AABBCCDDEEFF11"}]`),
	)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)

	oldCfg := opsConfigPath
	t.Cleanup(func() { opsConfigPath = oldCfg })
	cfgDir := filepath.ToSlash(t.TempDir())
	cfgPath := filepath.Join(t.TempDir(), "blackbox.json")
	body := `{"name":"box","folder":"` + cfgDir + `","logPaths":["` + cfgDir + `"],"sql":{"profile":"standard"}}`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	opsConfigPath = func() string { return cfgPath }

	lastOK := opsFixT0.Add(time.Hour + 40*time.Second)
	writeJourneyPublic(t, fx.dir, blackbox.SQLPublic{V: 1, State: "on", LastOK: &lastOK, SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow})

	row := journeySQLRow(t, bbData(t, e.bbRun("coverage", bbFrom, bbTo)))
	kinds, _ := row["kinds"].([]any)
	if kinds == nil {
		t.Fatalf("sql row has no kinds: %v", row)
	}
	var blocking, requests map[string]any
	for _, raw := range kinds {
		k, _ := raw.(map[string]any)
		switch k["kind"] {
		case "blocking":
			blocking = k
		case "requests":
			requests = k
		}
	}
	if blocking == nil || blocking["state"] != "disabled" {
		t.Fatalf("blocking kind = %v, want disabled", blocking)
	}
	if say, _ := blocking["say"].(string); !strings.Contains(say, "standard") || !strings.Contains(say, "Full blocking chain") {
		t.Errorf("blocking say must name the profile and the plain kind name: %q", say)
	}
	if requests == nil || requests["state"] != "observed" {
		t.Fatalf("requests kind = %v, want observed", requests)
	}
}

func writeJourneyPublic(t *testing.T, dir string, p blackbox.SQLPublic) {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, blackbox.SQLPublicFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func containsAll(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}

// Journey (BL-1172, packet item 9a): "which query ran longest, and was it a new record?" A cumulative total or an average hides a
// single 41-second execution inside thousands of fast ones; sqlDmv.qhash must carry the longest single execution since the plan was
// cached, when that plan was created, and whether this interval set a new record, with no statement text anywhere in the answer.
func TestJourneyLongestSingleExecutionIsARecord(t *testing.T) {
	fx := opsRecord3h(t)
	h10 := opsFixT0
	writeSQLHour(t, fx.dir, h10,
		sqlLine(h10.Add(30*time.Second), "qhash",
			`[{"qHash":"0x0011223344556677","qPlanHash":"0xFFEEDDCCBBAA9988","qExecs":1,"qCpuUs":900,"qElapsedUs":1500,"qReads":70,`+
				`"qExecsCum":40,"qCpuUsCum":9000,"qElapsedUsCum":15000,"qReadsCum":700,`+
				`"qMaxElapsedUs":41000000,"qMaxCpuUs":39000000,"qPlanCreated":1765900800,"qNewRecord":true}]`),
	)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	qh := sqlRowsOf(t, bbData(t, e.blackbox("--group", "sqlDmv.qhash")), "sqlDmv.qhash")
	if len(qh) == 0 {
		t.Fatal("sqlDmv.qhash returned no rows")
	}
	f := figuresOf(qh[0], "sqlDmv.qhash")
	key := "qhash.0x0011223344556677.0xFFEEDDCCBBAA9988."
	if f[key+"qMaxElapsedUs"] != float64(41_000_000) || f[key+"qPlanCreated"] != float64(1765900800) || f[key+"qNewRecord"] != float64(1) {
		t.Fatalf("the longest single execution, its plan's creation time and the record flag must be in the answer: %v", f)
	}
	raw, _ := json.Marshal(qh)
	for _, banned := range []string{"SELECT", "FROM sys.", "query_plan_hash", "dm_exec"} {
		if strings.Contains(string(raw), banned) {
			t.Errorf("statement text leaked into the answer: %s", raw)
		}
	}
}

// Journey (BL-1172, review round): the query that ran longest because it was BLOCKED uses almost no CPU, so it is not among the busiest
// pairs by CPU. The longest-execution lines are picked on their own, so a 41-second blocked query that is only fifth by CPU, among
// five busier ones, must still come back with its longest execution and its new-record flag.
func TestJourneyLongestExecutionOfAQuietBlockedQueryIsStillServed(t *testing.T) {
	fx := opsRecord3h(t)
	h10 := opsFixT0
	row := func(h string, cpu, maxElapsed int, newRecord bool) string {
		return fmt.Sprintf(`{"qHash":"0x%s","qPlanHash":"0xFFEEDDCCBBAA9988","qExecs":1,"qCpuUs":%d,"qElapsedUs":%d,"qReads":7,`+
			`"qExecsCum":40,"qCpuUsCum":%d,"qElapsedUsCum":%d,"qReadsCum":70,`+
			`"qMaxElapsedUs":%d,"qMaxCpuUs":%d,"qPlanCreated":1765900800,"qNewRecord":%t}`,
			h, cpu, cpu+10, cpu*10, cpu*10, maxElapsed, cpu, newRecord)
	}
	rows := []string{
		row("1111111111111111", 90000, 120000, false), row("2222222222222222", 80000, 110000, false),
		row("3333333333333333", 70000, 100000, false), row("4444444444444444", 60000, 90000, false),
		row("5555555555555555", 50000, 80000, false),
		row("9999999999999999", 120, 41_000_000, true), // the blocked one: almost no CPU, the longest run, a new record
	}
	writeSQLHour(t, fx.dir, h10, sqlLine(h10.Add(30*time.Second), "qhash", "["+strings.Join(rows, ",")+"]"))
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	qh := sqlRowsOf(t, bbData(t, e.blackbox("--group", "sqlDmv.qhash")), "sqlDmv.qhash")
	if len(qh) == 0 {
		t.Fatal("sqlDmv.qhash returned no rows")
	}
	f := figuresOf(qh[0], "sqlDmv.qhash")
	key := "qhash.0x9999999999999999.0xFFEEDDCCBBAA9988."
	if f[key+"qMaxElapsedUs"] != float64(41_000_000) || f[key+"qNewRecord"] != float64(1) {
		t.Fatalf("the quiet blocked query that ran 41 s must be served by its longest execution: %v", f)
	}
	if _, ok := f[key+"qCpuUs"]; ok {
		t.Errorf("a pair outside the busiest three by CPU must not get cost lines (it would break the 40-line cap): %v", f)
	}
	if len(f) > 40 {
		t.Errorf("the sqlDmv.qhash group must fit the 40-line cap of the CLI and MCP, got %d lines", len(f))
	}
}

// BL-1173: an optional check the server records counts its rows too, so it reads observed, not no_data. Its samples are
// held back from the row reader, and the count used to come from the handed-back samples only.
func TestJourneyARecordedOptionalKindWithRowsIsObserved(t *testing.T) {
	fx := opsRecordWithSQL(t)
	writeSQLHour(t, fx.dir, opsFixT0, sqlLine(opsFixT0.Add(15*time.Second), "waiting", `[{"waitType":"LCK_M_X","wtTasks":2,"wtMaxMs":900,"wtBlocked":1,"wtBlockers":1,"wtMaxBlockMs":900}]`))
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	oldCfg := opsConfigPath
	t.Cleanup(func() { opsConfigPath = oldCfg })
	cfgDir := filepath.ToSlash(t.TempDir())
	cfgPath := filepath.Join(t.TempDir(), "blackbox.json")
	body := `{"name":"box","folder":"` + cfgDir + `","logPaths":["` + cfgDir + `"],"sql":{"profile":"everything"}}`
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	opsConfigPath = func() string { return cfgPath }
	lastOK := opsFixT0.Add(time.Hour + 40*time.Second)
	writeJourneyPublic(t, fx.dir, blackbox.SQLPublic{V: 1, State: "on", LastOK: &lastOK, SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow})

	kinds, _ := journeySQLRow(t, bbData(t, e.bbRun("coverage", bbFrom, bbTo)))["kinds"].([]any)
	for _, raw := range kinds {
		if k, _ := raw.(map[string]any); k["kind"] == "waiting" {
			if k["state"] != "observed" {
				t.Fatalf("waiting kind = %v, want observed", k)
			}
			return
		}
	}
	t.Fatalf("no waiting kind: %v", kinds)
}
