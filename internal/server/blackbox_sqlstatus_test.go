package server

import (
	"context"
	"errors"
	"strings"
	"testing"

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
