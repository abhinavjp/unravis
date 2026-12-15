package cmdtree

import (
	"encoding/json"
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
