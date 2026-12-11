package blackbox

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

func TestDescribeSQLTable(t *testing.T) {
	now := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	good := SQLStatus{Enabled: true, State: "on", LastOK: &now}
	cases := []struct {
		name  string
		svc   SvcState
		err   error
		run   SQLStatus
		state string
		next  string
		grant bool
	}{
		{"not installed", SvcNotInstalled, nil, SQLStatus{State: "off"}, SQLWordNotInstalled, "install-sql", false},
		{"stopped", SvcStopped, nil, SQLStatus{State: "off"}, SQLWordNeedsGrant, "enable-sql", true},
		{"starting", SvcStartPending, nil, SQLStatus{State: "off"}, SQLWordStarting, "", false},
		{"running and reading", SvcRunning, nil, good, SQLWordWorking, "", false},
		{"running, refused", SvcRunning, nil, SQLStatus{Enabled: true, State: "denied", Failures: 3}, SQLWordNeedsGrant, "enable-sql", true},
		{"running, turned itself off", SvcRunning, nil, SQLStatus{State: "auto-off", Failures: 9}, SQLWordTurnedOff, "enable-sql", false},
		{"running, no good read yet", SvcRunning, nil, SQLStatus{Enabled: true, State: "backing-off", Failures: 1}, SQLWordWaiting, "", false},
		{"running, status missing", SvcRunning, nil, SQLStatus{State: "off"}, SQLWordWaiting, "", false},
		{"cannot read the service", SvcStopped, errors.New("access is denied: secret detail"), SQLStatus{}, SQLWordUnknown, "", false},
	}
	for _, tc := range cases {
		w := DescribeSQL(tc.svc, tc.err, tc.run)
		if w.State != tc.state || w.Next != tc.next || w.ShowGrant != tc.grant {
			t.Errorf("%s: %+v", tc.name, w)
		}
		if w.Say == "" || strings.Contains(w.Say, "secret detail") {
			t.Errorf("%s: say %q", tc.name, w.Say)
		}
	}
	// A status word the runner did not write from the fixed list never reaches the text.
	w := DescribeSQL(SvcRunning, nil, SQLStatus{Enabled: true, State: "C:\\secret\\path"}) // winok: a string that is never opened as a path
	if strings.Contains(w.Say, "secret") {
		t.Errorf("a free-text state reached the sentence: %q", w.Say)
	}
}

// BL-811: the reason word travels into the plain-words answer and its JSON, and is empty (omitted) when there is none.
func TestDescribeSQLCarriesTheReason(t *testing.T) {
	w := DescribeSQL(SvcRunning, nil, SQLStatus{Enabled: true, State: "backing-off", Failures: 4, Reason: "tls"})
	if w.Reason != "tls" {
		t.Fatalf("%+v", w)
	}
	b, err := json.Marshal(w)
	if err != nil || !strings.Contains(string(b), `"reason":"tls"`) {
		t.Fatalf("%s %v", b, err)
	}
	b, _ = json.Marshal(DescribeSQL(SvcRunning, nil, SQLStatus{State: "off"}))
	if strings.Contains(string(b), "reason") {
		t.Errorf("an empty reason must be omitted: %s", b)
	}
}

func TestSQLReasonSayHasOneSentencePerClosedWord(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range bbsql.FailReasons {
		s := SQLReasonSay(r)
		if s == "" || seen[s] {
			t.Errorf("reason %q has no own sentence: %q", r, s)
		}
		seen[s] = true
	}
	for _, bad := range []string{"", "Login failed for user sa", "nonsense"} {
		if SQLReasonSay(bad) != "" {
			t.Errorf("%q must say nothing", bad)
		}
	}
}

// The denied latch says what it knows: login keeps the grant sentence, no reason says so, every other closed word names itself,
// and free text never reaches the sentence.
func TestDescribeSQLDeniedSaysTheReason(t *testing.T) {
	denied := func(reason string) SQLWords {
		return DescribeSQL(SvcRunning, nil, SQLStatus{State: "denied", Failures: 1, Reason: reason})
	}
	w := denied("login")
	if w.Say != "SQL refused the login. Run the grant in SSMS, then enable-sql." || !w.ShowGrant || w.Next != "enable-sql" {
		t.Errorf("login: %+v", w)
	}
	w = denied("")
	if !strings.Contains(w.Say, "no reason saved") || !w.ShowGrant || w.Next != "enable-sql" || w.State != SQLWordNeedsGrant {
		t.Errorf("empty: %+v", w)
	}
	for _, r := range bbsql.FailReasons {
		if r == bbsql.ReasonLogin {
			continue
		}
		w = denied(r)
		if !strings.Contains(w.Say, "(reason "+r+")") || !strings.Contains(w.Say, SQLReasonSay(r)) || w.ShowGrant != (r == bbsql.ReasonRights) || w.Next != "enable-sql" {
			t.Errorf("%s: %+v", r, w)
		}
	}
	w = denied("C:/secret/path")
	if strings.Contains(w.Say, "secret") || !strings.Contains(w.Say, "(reason other)") {
		t.Errorf("free text: %q", w.Say)
	}
	if !strings.Contains(SQLReasonSay("rights"), "more rights than it allows") {
		t.Errorf("rights say: %q", SQLReasonSay("rights"))
	}
	for _, r := range append([]string{"", "secret"}, bbsql.FailReasons...) {
		if n := len([]rune(denied(r).Say)); n >= 300 {
			t.Errorf("say for %q is %d runes", r, n)
		}
	}
}

func TestDescribeSQLCarriesCodeAndTime(t *testing.T) {
	at := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	w := DescribeSQL(SvcRunning, nil, SQLStatus{State: "denied", Reason: "rights", Code: "too-many-rights", FailedAt: &at})
	b, _ := json.Marshal(w)
	if !strings.Contains(string(b), `"code":"too-many-rights"`) || !strings.Contains(string(b), `"failedAt":"2026-12-02T09:00:00Z"`) {
		t.Errorf("%s", b)
	}
	b, _ = json.Marshal(DescribeSQL(SvcRunning, nil, SQLStatus{State: "off"}))
	if strings.Contains(string(b), "code") || strings.Contains(string(b), "failedAt") {
		t.Errorf("empty code/time must be omitted: %s", b)
	}
}

func TestDescribeSQLLongTrouble(t *testing.T) {
	assertCleanSay := func(name, say string) {
		t.Helper()
		if strings.Contains(say, "\\") || strings.Contains(say, "Error") || strings.Contains(say, "/") {
			t.Errorf("%s: unexpected path/error text in %q", name, say)
		}
	}

	// Fewer than 10 failures keeps the existing waiting sentence.
	w9 := DescribeSQL(SvcRunning, nil, SQLStatus{Enabled: true, State: "backing-off", Failures: 9, Reason: bbsql.ReasonConnect})
	want9 := "The SQL service is running but has not had a good read yet (state backing-off)."
	if w9.State != SQLWordWaiting || w9.Next != "" || w9.Say != want9 {
		t.Errorf("9 failures: %+v", w9)
	}
	assertCleanSay("9 failures", w9.Say)

	// 10 and 50 failures give the long-trouble sentence with the count and retry cadence.
	for _, n := range []int{10, 50} {
		w := DescribeSQL(SvcRunning, nil, SQLStatus{Enabled: true, State: "backing-off", Failures: n})
		if w.State != SQLWordWaiting || w.Next != "" {
			t.Errorf("%d failures: %+v", n, w)
		}
		if !strings.Contains(w.Say, "every 15 minutes") || !strings.Contains(w.Say, "reads in a row") {
			t.Errorf("%d failures: %q", n, w.Say)
		}
		if n == 10 && !strings.Contains(w.Say, "10 reads in a row") {
			t.Errorf("10 failures missing count: %q", w.Say)
		}
		if n == 50 && !strings.Contains(w.Say, "50 reads in a row") {
			t.Errorf("50 failures missing count: %q", w.Say)
		}
		if strings.Contains(w.Say, "Last reason:") {
			t.Errorf("%d failures with empty reason must not append Last reason: %q", n, w.Say)
		}
		assertCleanSay("no reason", w.Say)

		withReason := DescribeSQL(SvcRunning, nil, SQLStatus{Enabled: true, State: "backing-off", Failures: n, Reason: bbsql.ReasonTLS})
		if !strings.Contains(withReason.Say, "Last reason: "+SQLReasonSay(bbsql.ReasonTLS)) {
			t.Errorf("%d failures with reason: %q", n, withReason.Say)
		}
		assertCleanSay("with reason", withReason.Say)

		badReason := DescribeSQL(SvcRunning, nil, SQLStatus{Enabled: true, State: "backing-off", Failures: n, Reason: "C:\\secret\\path"})
		if strings.Contains(badReason.Say, "secret") || strings.Contains(badReason.Say, "Last reason:") {
			t.Errorf("%d failures with unknown reason: %q", n, badReason.Say)
		}
		assertCleanSay("bad reason", badReason.Say)
	}

	off := DescribeSQL(SvcRunning, nil, SQLStatus{State: "auto-off", Failures: 9})
	if off.State != SQLWordTurnedOff || off.Say != "The SQL reader is switched off. Fix the cause shown, then run enable-sql." {
		t.Errorf("auto-off: %+v", off)
	}
	assertCleanSay("auto-off", off.Say)
}
