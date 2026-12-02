package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/dbcheck"
)

// BBFLOW-14: "Check connection" for SQL Server on this PC asks the recorder for its own sql-status, the same read the wizard's
// Windows sign-in step uses. It never needs a saved connection, and a typed password is never read.
func thisPCSQLEnv(t *testing.T, installed bool, doc string) *bbEnv {
	t.Helper()
	return newBBEnv(t, func(d *BlackboxDeps) {
		scan := d.Scan
		d.Scan = func() (blackbox.LocalFound, error) {
			f, err := scan()
			f.Installed, f.SQLInstalled, f.SQLRunning = installed, installed, installed
			return f, err
		}
		if doc != "" {
			d.SQLStatus = fakeSQLStatus(doc, nil)
		}
	})
}

func thisPCSQLCheck(t *testing.T, b *bbEnv, body string) dbcheck.Result {
	t.Helper()
	res := b.post("/api/blackbox/check-connection", body)
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	var out dbcheck.Result
	if err := json.Unmarshal(res.Body.Bytes(), &out); err != nil {
		t.Fatalf("answer is not a result: %v", err)
	}
	return out
}

func TestCheckSQLThisPCReadsTheRecordersOwnWindowsLogin(t *testing.T) {
	const body = `{"kind":"sql","thisPc":true}`
	cases := map[string]struct {
		doc  string
		want string
	}{
		"works":        {`{"ok":true,"sql":{"state":"ok","lastOK":"2026-11-30T09:15:00Z"}}`, dbcheck.ReasonOK},
		"needs grant":  {bbRefusedDoc, dbcheck.ReasonPermissionMissing},
		"cannot reach": {`{"ok":true,"sql":{"state":"waiting","reason":"connect"}}`, dbcheck.ReasonCannotReach},
		"tls":          {`{"ok":true,"sql":{"state":"waiting","reason":"tls"}}`, dbcheck.ReasonTLS},
		"login":        {`{"ok":true,"sql":{"state":"waiting","reason":"login"}}`, dbcheck.ReasonWindowsAuth},
		"timeout":      {`{"ok":true,"sql":{"state":"waiting","reason":"timeout"}}`, dbcheck.ReasonTimeout},
		"query":        {`{"ok":true,"sql":{"state":"waiting","reason":"query"}}`, dbcheck.ReasonPermissionMissing},
		"other":        {`{"ok":true,"sql":{"state":"waiting","reason":"other"}}`, dbcheck.ReasonFailed},
		"turned off":   {`{"ok":true,"sql":{"state":"turned-off"}}`, dbcheck.ReasonNotSetUp},
	}
	for name, c := range cases {
		res := thisPCSQLCheck(t, thisPCSQLEnv(t, true, c.doc), body)
		if res.ReasonCode != c.want || res.OK != (c.want == dbcheck.ReasonOK) || res.Kind != dbcheck.KindSQL {
			t.Fatalf("%s: %+v, want %s", name, res, c.want)
		}
		// Nothing of the recorder's text or script reaches the answer: only the fixed sentence.
		raw, _ := json.Marshal(res)
		if strings.Contains(string(raw), "GRANT") || strings.Contains(string(raw), "refused the login") {
			t.Fatalf("%s: recorder text reached the answer: %s", name, raw)
		}
	}
}

func TestCheckSQLThisPCNotSetUpWhenThereIsNothingToAsk(t *testing.T) {
	const body = `{"kind":"sql","thisPc":true}`
	// No SQL service installed on this PC.
	if res := thisPCSQLCheck(t, thisPCSQLEnv(t, false, bbRefusedDoc), body); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("no SQL service = %+v", res)
	}
	// The recorder cannot be asked (no sql-status), or says something unreadable.
	if res := thisPCSQLCheck(t, thisPCSQLEnv(t, true, ""), body); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("no way to ask = %+v", res)
	}
	if res := thisPCSQLCheck(t, thisPCSQLEnv(t, true, "nope"), body); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("unreadable answer = %+v", res)
	}
	// No Blackbox support in this build.
	plain := New(&fakeRepository{}, nil, testToken, false)
	if _, res, _ := bbCheckCall(t, plain, body); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("no blackbox = %+v", res)
	}
	// Without thisPc and without a saved id it stays "not set up", as before.
	if res := thisPCSQLCheck(t, thisPCSQLEnv(t, true, bbRefusedDoc), `{"kind":"sql"}`); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("no target = %+v", res)
	}
}

func TestCheckSQLThisPCDemoNeverAsksTheRecorder(t *testing.T) {
	demo := New(&fakeRepository{}, nil, testToken, true)
	if code, res, _ := bbCheckCall(t, demo, `{"kind":"sql","thisPc":true}`); code != http.StatusOK || !res.OK {
		t.Fatalf("demo = %d %+v", code, res)
	}
}

// BBFLOW-14 (MongoDB): "Check connection" for MongoDB on this PC asks the recorder for its own mongo-status. No saved connection is needed.
func thisPCMongoEnv(t *testing.T, installed bool, doc string) *bbEnv {
	t.Helper()
	return newBBEnv(t, func(d *BlackboxDeps) {
		scan := d.Scan
		d.Scan = func() (blackbox.LocalFound, error) {
			f, err := scan()
			f.Installed = installed
			return f, err
		}
		if doc != "" {
			d.MongoStatus = fakeMongoStatus(doc, nil)
		}
	})
}

func TestCheckMongoThisPCReadsTheRecordersOwnState(t *testing.T) {
	const body = `{"kind":"mongo","thisPc":true}`
	for state, want := range map[string]string{
		"ok": dbcheck.ReasonOK, "no-credential-needed": dbcheck.ReasonOK,
		"credential-needed": dbcheck.ReasonLoginRefused, "auth-refused": dbcheck.ReasonLoginRefused,
		"wide": dbcheck.ReasonTooManyRights, "denied": dbcheck.ReasonPermissionMissing,
		"down": dbcheck.ReasonCannotReach, "not-trusted": dbcheck.ReasonFailed,
	} {
		res := thisPCSQLCheck(t, thisPCMongoEnv(t, true, mongoDoc(state, false, 7, "")), body)
		if res.ReasonCode != want || res.OK != (want == dbcheck.ReasonOK) || res.Kind != dbcheck.KindMongo {
			t.Fatalf("%s: %+v, want %s", state, res, want)
		}
		// The recorder's own sentence never reaches the answer: only the fixed one.
		raw, _ := json.Marshal(res)
		if strings.Contains(string(raw), "MARKER-SAY") {
			t.Fatalf("%s: recorder text reached the answer: %s", state, raw)
		}
	}
}

func TestCheckMongoThisPCNotSetUpWhenThereIsNothingToAsk(t *testing.T) {
	const body = `{"kind":"mongo","thisPc":true}`
	if res := thisPCSQLCheck(t, thisPCMongoEnv(t, false, mongoDoc("ok", false, 7, "")), body); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("no recorder installed = %+v", res)
	}
	if res := thisPCSQLCheck(t, thisPCMongoEnv(t, true, ""), body); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("no way to ask = %+v", res)
	}
	if res := thisPCSQLCheck(t, thisPCMongoEnv(t, true, "nope"), body); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("unreadable answer = %+v", res)
	}
	if res := thisPCSQLCheck(t, thisPCMongoEnv(t, true, mongoDoc("not-installed", false, 0, "")), body); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("not installed = %+v", res)
	}
	if res := thisPCSQLCheck(t, thisPCMongoEnv(t, true, mongoDoc("ok", false, 7, "")), `{"kind":"mongo"}`); res.ReasonCode != dbcheck.ReasonNotSetUp {
		t.Fatalf("no target = %+v", res)
	}
	demo := New(&fakeRepository{}, nil, testToken, true)
	if code, res, _ := bbCheckCall(t, demo, body); code != http.StatusOK || !res.OK {
		t.Fatalf("demo = %d %+v", code, res)
	}
}
