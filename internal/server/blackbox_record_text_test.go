package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// FID-10: the record route keeps query text when the person confirms it, on the base they picked, and says so in the audit log without
// any text.

// recordTextEnv is recordEnv with a logger, so the audit lines can be read. caps are the capability words the installed recorder reports.
func recordTextEnv(t *testing.T, caps []string) (*bbEnv, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	b := newBBEnvWith(t, nil, WithLogger(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	body, err := json.Marshal(map[string]any{"name": "web-a", "folder": filepath.Join(t.TempDir(), "UnravisBlackbox"), "logPaths": []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	if res := b.post("/api/blackbox/this-pc/install", string(body)); res.Code != http.StatusCreated {
		t.Fatalf("install = %d %s", res.Code, res.Body)
	}
	b.world.get(b.pc.loopback()).status.Capabilities = caps
	return b, &logs
}

const textTickBody = `{"area":"sql","tick":["qhash","qtext"],"confirmQueryText":true,"textSize":2000}`

func TestFID10TextNeedsConfirmationAndAListedSize(t *testing.T) {
	b, _ := recordTextEnv(t, blackbox.RecorderCapabilities())
	refused := map[string]struct{ body, words string }{
		"no confirmation":    {`{"area":"sql","tick":["qhash","qtext"]}`, "needs your confirmation"},
		"confirm said false": {`{"area":"sql","tick":["qhash","qtext"],"confirmQueryText":false}`, "needs your confirmation"},
		"size not offered":   {`{"area":"sql","tick":["qhash","qtext"],"confirmQueryText":true,"textSize":1500}`, "500, 1000, 2000 or 4000"},
		"size too small":     {`{"area":"sql","tick":["qhash","qtext"],"confirmQueryText":true,"textSize":50}`, "500, 1000, 2000 or 4000"},
		"size too large":     {`{"area":"sql","tick":["qhash","qtext"],"confirmQueryText":true,"textSize":8000}`, "500, 1000, 2000 or 4000"},
		"size for redis":     {`{"area":"redis","untick":["slowlog"],"textSize":1000}`, "SQL Server only"},
		"size, text is off":  {`{"area":"sql","tick":["locks"],"textSize":1000}`, "only when query text is kept"},
		"text without check": {`{"area":"sql","tick":["qtext"],"confirmQueryText":true}`, "needs"},
	}
	for name, c := range refused {
		for _, path := range []string{planPath, recordPath} {
			res := b.post(path, c.body)
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), c.words) {
				t.Errorf("%s (%s): %d %s, want 400 with %q", name, path, res.Code, res.Body, c.words)
			}
		}
	}
	if sql := b.pc.cfg.SQL; sql != nil && (sql.QueryText || sql.QueryTextMaxChars != 0 || sql.Checks != nil) {
		t.Fatalf("a refused request wrote: %+v", sql)
	}
}

func TestFID10StandardKeepsItsBaseAndKeepsText(t *testing.T) {
	b, _ := recordTextEnv(t, blackbox.RecorderCapabilities())
	code, plan := recordCall(t, b, planPath, textTickBody)
	if s, _ := plan["settings"].(map[string]any); code != http.StatusOK || s["queryText"] != true || s["queryTextMaxChars"] != float64(2000) || s["profile"] != "standard" {
		t.Fatalf("plan = %d %v", code, plan)
	}
	if b.pc.cfg.SQL != nil && b.pc.cfg.SQL.QueryText {
		t.Fatal("a plan wrote query text")
	}
	if code, got := recordCall(t, b, recordPath, textTickBody); code != http.StatusOK || got["wrote"] != true {
		t.Fatalf("save = %d %v", code, got)
	}
	sql := b.pc.cfg.SQL
	if sql == nil || sql.Profile != "standard" || len(sql.Checks) == 0 || !sql.QueryText || sql.QueryTextMaxChars != 2000 {
		t.Fatalf("saved sql = %+v", sql)
	}
	if on, n := b.pc.cfg.SQLQueryText(); !on || n != 2000 {
		t.Fatalf("SQLQueryText = %v, %d", on, n)
	}
	code, state := recordCall(t, b, recordPath+"?area=sql", "")
	if code != http.StatusOK || state["textSize"] != float64(2000) || !slices.Contains(idsIn(t, state["selected"]), "qtext") {
		t.Fatalf("get after save = %d %v", code, state)
	}
}

func TestFID10DeepKeepsTextOnAnOlderRecorderToo(t *testing.T) {
	b, _ := recordTextEnv(t, []string{blackbox.CapSQLPerItemChecks, blackbox.CapSQLSignInFacts})
	body := `{"area":"sql","startingPoint":"deep","tick":["qtext"],"confirmQueryText":true}`
	if code, got := recordCall(t, b, recordPath, body); code != http.StatusOK || got["wrote"] != true {
		t.Fatalf("deep + text on an older recorder = %d %v", code, got)
	}
	sql := b.pc.cfg.SQL
	if sql == nil || sql.Profile != "deep" || sql.Checks != nil || !sql.QueryText {
		t.Fatalf("saved sql = %+v", sql)
	}
	if on, n := b.pc.cfg.SQLQueryText(); !on || n != 1000 {
		t.Fatalf("SQLQueryText = %v, %d", on, n)
	}
}

func TestFID10OtherBaseNeedsARecorderThatKeepsTextOnAnyBase(t *testing.T) {
	// Reads custom ticks, but not text on any base.
	b, _ := recordTextEnv(t, []string{blackbox.CapSQLPerItemChecks, blackbox.CapSQLSignInFacts})
	for _, body := range []string{textTickBody} {
		for _, path := range []string{planPath, recordPath} {
			f := bbFail(t, b.post(path, body), http.StatusConflict, bbReasonTooOld)
			if f.Error != recordTextOld || f.What != recordTextOld || recordTextOld != "Update the Blackbox on this PC first. Older recorders keep query text only on the Deep base." {
				t.Fatalf("%s: words = %q / %q", path, f.Error, f.What)
			}
		}
	}
	if sql := b.pc.cfg.SQL; sql != nil && (sql.QueryText || sql.Checks != nil || (sql.Profile != "" && sql.Profile != "standard")) {
		t.Fatalf("a refused request wrote: %+v", sql)
	}
	// A recorder that cannot be asked counts as too old.
	b, _ = recordTextEnv(t, blackbox.RecorderCapabilities())
	b.world.get(b.pc.loopback()).status = nil
	bbFail(t, b.post(recordPath, textTickBody), http.StatusConflict, bbReasonTooOld)
}

func TestFID10UntickWritesTextOffAndKeepsTheBase(t *testing.T) {
	b, _ := recordTextEnv(t, blackbox.RecorderCapabilities())
	if res := b.post(recordPath, textTickBody); res.Code != http.StatusOK {
		t.Fatalf("save = %d %s", res.Code, res.Body)
	}
	code, plan := recordCall(t, b, planPath, `{"area":"sql","untick":["qtext"]}`)
	if s, _ := plan["settings"].(map[string]any); code != http.StatusOK || s["queryText"] != false || s["profile"] != "standard" || plan["changed"] != true {
		t.Fatalf("plan = %d %v", code, plan)
	}
	if code, got := recordCall(t, b, recordPath, `{"area":"sql","untick":["qtext"]}`); code != http.StatusOK || got["wrote"] != true {
		t.Fatalf("untick = %d %v", code, got)
	}
	sql := b.pc.cfg.SQL
	if sql == nil || sql.QueryText || sql.Profile != "standard" || len(sql.Checks) == 0 {
		t.Fatalf("saved sql = %+v", sql)
	}
	if on, _ := b.pc.cfg.SQLQueryText(); on {
		t.Fatal("text is still kept after the untick")
	}
	// Unticking is allowed on a recorder that cannot keep text on this base, too.
	b, _ = recordTextEnv(t, []string{blackbox.CapSQLPerItemChecks})
	if code, _ := recordCall(t, b, planPath, `{"area":"sql","untick":["qtext"]}`); code != http.StatusOK {
		t.Fatalf("untick on an older recorder = %d", code)
	}
}

func TestFID10UntickingTheCheckDropsTheText(t *testing.T) {
	b, _ := recordTextEnv(t, blackbox.RecorderCapabilities())
	if res := b.post(recordPath, textTickBody); res.Code != http.StatusOK {
		t.Fatalf("save = %d %s", res.Code, res.Body)
	}
	if code, got := recordCall(t, b, recordPath, `{"area":"sql","untick":["qhash"]}`); code != http.StatusOK || got["wrote"] != true {
		t.Fatalf("untick qhash = %d %v", code, got)
	}
	if sql := b.pc.cfg.SQL; sql == nil || sql.QueryText {
		t.Fatalf("saved sql = %+v", sql)
	}
}

// The audit line says on or off and the size. It holds no statement text and no other free text.
func TestFID10AuditEventHoldsNoText(t *testing.T) {
	b, logs := recordTextEnv(t, blackbox.RecorderCapabilities())
	// A request carrying text under unknown names is refused or ignored; none of it may reach the log.
	const planted = "SELECT secret FROM payroll WHERE password = 'PLANTED-STATEMENT-TEXT'"
	body := `{"area":"sql","tick":["qhash","qtext"],"confirmQueryText":true,"textSize":2000,"text":"` + planted + `"}`
	_ = b.post(recordPath, body)
	if res := b.post(recordPath, textTickBody); res.Code != http.StatusOK {
		t.Fatalf("save = %d %s", res.Code, res.Body)
	}
	if res := b.post(recordPath, `{"area":"sql","untick":["qtext"]}`); res.Code != http.StatusOK {
		t.Fatalf("untick = %d %s", res.Code, res.Body)
	}
	var lines []string
	for _, l := range strings.Split(logs.String(), "\n") {
		if strings.Contains(l, "blackbox_query_text") {
			lines = append(lines, l)
		}
	}
	if len(lines) != 2 || !strings.Contains(lines[0], "value=on") || !strings.Contains(lines[0], "size=2000") || !strings.Contains(lines[1], "value=off") || !strings.Contains(lines[1], "size=0") {
		t.Fatalf("audit lines = %q", lines)
	}
	for _, l := range lines {
		for _, leak := range []string{"SELECT", "PLANTED", "password", "FROM"} {
			if strings.Contains(l, leak) {
				t.Errorf("the audit line holds %q: %s", leak, l)
			}
		}
	}
	if out := logs.String(); strings.Contains(out, "PLANTED") {
		t.Errorf("the log holds request text: %s", out)
	}
}

// An old saved queryText:true that did nothing (no Heaviest queries check on that base) must not wake up when a later change adds the check
// without the person's confirmation: the save writes it off.
func TestFID10StaleSavedTextIsClearedNotWokenUp(t *testing.T) {
	b, _ := recordTextEnv(t, []string{blackbox.CapSQLPerItemChecks, blackbox.CapSQLTextAnyBase, blackbox.CapSQLTextPurge})
	b.pc.cfg.SQL = &blackbox.SQLSettings{Profile: blackbox.SQLProfileEverything, QueryText: true}
	body := `{"area":"sql","startingPoint":"deep"}`
	if code, got := recordCall(t, b, recordPath, body); code != http.StatusOK || got["wrote"] != true {
		t.Fatalf("deep = %d %v", code, got)
	}
	if on, _ := b.pc.cfg.SQLQueryText(); on || b.pc.cfg.SQL == nil || b.pc.cfg.SQL.QueryText {
		t.Fatalf("a stale saved queryText woke up without a confirmation: %+v", b.pc.cfg.SQL)
	}
}
