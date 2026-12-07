package server

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

const bbRefusedDoc = `{"ok":true,"sql":{"state":"needs-grant","say":"SQL refused the login.","next":"Run the script.","showGrant":true,"service":"running","runner":{"enabled":true,"state":"denied","failures":3},"reason":"login"},"grantScript":"GRANT VIEW SERVER STATE TO [NT SERVICE\\UnravisBlackboxSql];"}`

func fakeSQLStatus(doc string, err error) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) { return []byte(doc), err }
}

// The this-PC answer carries the recorder's own SQL state, reason, whether to show the grant, and the script. The older fields stay.
func TestBlackboxThisPcCarriesRecorderSQLState(t *testing.T) {
	b := newBBEnv(t, func(d *BlackboxDeps) {
		scan := d.Scan
		d.Scan = func() (blackbox.LocalFound, error) {
			f, err := scan()
			f.Installed, f.SQLInstalled, f.SQLRunning = true, true, true
			return f, err
		}
		d.SQLStatus = fakeSQLStatus(bbRefusedDoc, nil)
	})
	var pc bbThisPC
	decodeBody(t, b.e.get("/api/blackbox/this-pc"), &pc)
	if pc.SQLState != "needs-grant" || pc.SQLReason != "login" || !pc.SQLShowGrant || !strings.Contains(pc.SQLGrantScript, "GRANT VIEW SERVER STATE") {
		t.Fatalf("sql state not carried: %+v", pc)
	}
	if !pc.Available || !pc.Scanned || !pc.Installed || !pc.SQLInstalled || !pc.SQLRunning {
		t.Fatalf("old fields changed: %+v", pc)
	}
	// The list carries the same block.
	if l := b.list(); l.ThisPC.SQLState != "needs-grant" || l.ThisPC.SQLReason != "login" {
		t.Fatalf("list this-pc = %+v", l.ThisPC)
	}
}

func TestBlackboxFillSQLRules(t *testing.T) {
	ready := func() *bbThisPC { return &bbThisPC{Available: true, Installed: true} }
	hub := func(f func(context.Context) ([]byte, error)) *blackboxHub {
		return &blackboxHub{deps: BlackboxDeps{SQLStatus: f}}
	}

	ok := ready()
	hub(fakeSQLStatus(`{"ok":true,"sql":{"state":"ok","showGrant":true,"lastOK":"2026-11-30T09:15:00Z"},"grantScript":"X"}`, nil)).fillSQL(context.Background(), ok)
	if ok.SQLState != "ok" || ok.SQLLastOK == nil || ok.SQLShowGrant || ok.SQLGrantScript != "" {
		t.Fatalf("ok state must carry the time and no script: %+v", ok)
	}

	query := ready()
	hub(fakeSQLStatus(strings.Replace(bbRefusedDoc, `"reason":"login"`, `"reason":"query"`, 1), nil)).fillSQL(context.Background(), query)
	if query.SQLReason != "query" {
		t.Fatalf("reason = %q", query.SQLReason)
	}

	rights := ready()
	hub(fakeSQLStatus(strings.Replace(bbRefusedDoc, `"reason":"login"`, `"reason":"rights"`, 1), nil)).fillSQL(context.Background(), rights)
	if rights.SQLReason != "rights" {
		t.Fatalf("rights reason = %q", rights.SQLReason)
	}

	for name, h := range map[string]*blackboxHub{
		"error":         hub(fakeSQLStatus("", errors.New("exec failed"))),
		"not json":      hub(fakeSQLStatus("nope", nil)),
		"not ok":        hub(fakeSQLStatus(`{"ok":false,"sql":{"state":"ok"}}`, nil)),
		"unknown state": hub(fakeSQLStatus(`{"ok":true,"sql":{"state":"weird"}}`, nil)),
		"not asked":     hub(nil),
	} {
		pc := ready()
		h.fillSQL(context.Background(), pc)
		if pc.SQLState != "" || pc.SQLGrantScript != "" {
			t.Errorf("%s: must leave the fields out, got %+v", name, pc)
		}
	}

	// Nothing is asked when the recorder is not installed on this PC.
	off := &bbThisPC{Available: true}
	hub(fakeSQLStatus(bbRefusedDoc, nil)).fillSQL(context.Background(), off)
	if off.SQLState != "" {
		t.Fatalf("asked a recorder that is not installed: %+v", off)
	}
	// An unknown reason is dropped, not passed on.
	odd := ready()
	hub(fakeSQLStatus(strings.Replace(bbRefusedDoc, `"reason":"login"`, `"reason":"<b>x</b>"`, 1), nil)).fillSQL(context.Background(), odd)
	if odd.SQLReason != "" || odd.SQLState != "needs-grant" {
		t.Fatalf("odd reason: %+v", odd)
	}
}

func TestFillSQLPassesTheTurnedOffStateAndNoScript(t *testing.T) {
	doc := `{"ok":true,"sql":{"state":"turned-off","say":"off","showGrant":true,"service":"running","reason":"timeout"},"grantScript":"GRANT X;"}`
	pc := &bbThisPC{Available: true, Installed: true}
	(&blackboxHub{deps: BlackboxDeps{SQLStatus: fakeSQLStatus(doc, nil)}}).fillSQL(context.Background(), pc)
	if pc.SQLState != "turned-off" || pc.SQLReason != "timeout" || pc.SQLGrantScript != "" {
		t.Fatalf("turned-off must pass through with no script: %+v", pc)
	}
}

// sqlDocWith builds a recorder answer in the given state with a failure code and time.
func sqlDocWith(state, code, failedAt string) string {
	doc, _ := json.Marshal(map[string]any{"ok": true, "sql": map[string]any{"state": state, "reason": "login", "code": code, "failedAt": failedAt}})
	return string(doc)
}

func fillFrom(doc string) *bbThisPC {
	pc := &bbThisPC{Available: true, Installed: true}
	(&blackboxHub{deps: BlackboxDeps{SQLStatus: fakeSQLStatus(doc, nil)}}).fillSQL(context.Background(), pc)
	return pc
}

// BBSQL-PT: the last failure's fixed code and time pass through; anything outside the closed list or the time window is dropped.
func TestFillSQLPassesFailureCodeAndTime(t *testing.T) {
	at := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	pc := fillFrom(sqlDocWith("needs-grant", "login-failed", at.Format(time.RFC3339)))
	if pc.SQLCode != "login-failed" || pc.SQLFailedAt == nil || !pc.SQLFailedAt.Equal(at) {
		t.Fatalf("known code and valid time must pass: %+v", pc)
	}
	out, _ := json.Marshal(pc)
	if !strings.Contains(string(out), `"sqlCode":"login-failed"`) || !strings.Contains(string(out), `"sqlFailedAt":"`) {
		t.Fatalf("json names: %s", out)
	}
}

func TestFillSQLDropsUnknownCodes(t *testing.T) {
	at := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	for _, code := range []string{`C:\Users\bob\secret.txt`, "/etc/passwd", "Password=hunter2;", "login failed for user sa", "LOGIN-FAILED", "<b>x</b>", ""} {
		pc := fillFrom(sqlDocWith("needs-grant", code, at))
		if pc.SQLCode != "" {
			t.Errorf("code %q was echoed as %q", code, pc.SQLCode)
		}
		if pc.SQLFailedAt != nil { // R5: a time with no valid code is dropped with it
			t.Errorf("code %q: its time must be dropped too", code)
		}
	}
}

func TestFillSQLDropsTimesOutsideTheWindow(t *testing.T) {
	now := time.Now().UTC()
	for name, at := range map[string]string{
		"future":       now.Add(10 * time.Minute).Format(time.RFC3339),
		"too old":      now.Add(-31 * 24 * time.Hour).Format(time.RFC3339),
		"zero":         "0001-01-01T00:00:00Z",
		"not a time":   "yesterday",
		"free text":    `C:\secret\path`,
		"empty":        "",
		"date only":    "2026-12-01",
		"epoch number": "1700000000",
	} {
		if pc := fillFrom(sqlDocWith("needs-grant", "permission", at)); pc.SQLFailedAt != nil || pc.SQLCode != "permission" {
			t.Errorf("%s: time must be dropped and the code kept, got %+v", name, pc)
		}
	}
	// Inside the window on both edges.
	for name, at := range map[string]string{
		"clock skew":  now.Add(30 * time.Second).Format(time.RFC3339),
		"29 days old": now.Add(-29 * 24 * time.Hour).Format(time.RFC3339),
	} {
		if pc := fillFrom(sqlDocWith("waiting", "permission", at)); pc.SQLFailedAt == nil {
			t.Errorf("%s: time must pass", name)
		}
	}
}

func TestFillSQLOkStateClearsFailureFields(t *testing.T) {
	at := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	pc := fillFrom(sqlDocWith("ok", "login-failed", at))
	if pc.SQLState != "ok" || pc.SQLCode != "" || pc.SQLFailedAt != nil {
		t.Fatalf("ok must carry no failure code or time: %+v", pc)
	}
}

func TestFillSQLOlderRecorderLeavesFailureFieldsEmpty(t *testing.T) {
	pc := fillFrom(bbRefusedDoc)
	if pc.SQLState != "needs-grant" || pc.SQLCode != "" || pc.SQLFailedAt != nil {
		t.Fatalf("an older recorder prints no code or time: %+v", pc)
	}
	out, _ := json.Marshal(pc)
	if strings.Contains(string(out), "sqlCode") || strings.Contains(string(out), "sqlFailedAt") {
		t.Fatalf("empty fields must be left out of the json: %s", out)
	}
}

// R5: the fixed public code of the last failure and its UTC time reach the this-PC block (the coverage tool shows too-many-rights); a code that
// is not on the fixed list, and a time with no valid code, are dropped, and no free text comes through.
func TestFillSQLCarriesOnlyAFixedPublicCode(t *testing.T) {
	hub := func(doc string) *blackboxHub {
		return &blackboxHub{deps: BlackboxDeps{SQLStatus: fakeSQLStatus(doc, nil)}}
	}
	withCode := func(code, at string) string {
		return `{"ok":true,"sql":{"state":"turned-off","reason":"rights","code":"` + code + `","failedAt":"` + at + `"}}`
	}
	good := &bbThisPC{Available: true, Installed: true}
	hub(withCode("too-many-rights", "2026-12-06T09:15:00+02:00")).fillSQL(context.Background(), good)
	if good.SQLCode != "too-many-rights" || good.SQLFailedAt == nil || good.SQLFailedAt.Format("2006-01-02T15:04:05Z07:00") != "2026-12-06T07:15:00Z" {
		t.Fatalf("code and UTC time not carried: %+v", good)
	}
	for _, bad := range []string{`C:\secret\x`, "sa", "too-many-rights ", ""} { // winok: text only, never opened as a path
		pc := &bbThisPC{Available: true, Installed: true}
		hub(withCode(bad, "2026-12-06T09:15:00Z")).fillSQL(context.Background(), pc)
		if pc.SQLCode != "" || pc.SQLFailedAt != nil {
			t.Fatalf("code %q must be dropped with its time: %+v", bad, pc)
		}
	}
}
