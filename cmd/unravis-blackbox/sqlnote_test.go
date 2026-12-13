package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// The rights note the SQL runner writes is shown by sql-status (text and JSON) and by status, only when it is one of the fixed sentences.
func TestSQLStatusShowsTheRightsNote(t *testing.T) {
	g := portableSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	if c, out, errs := g.do("enable-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	dir := blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		p := filepath.Join(dir, "status.json")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		now := g.d.now()
		if err := os.Chtimes(p, now, now); err != nil {
			t.Fatal(err)
		}
	}
	note := bbsql.RightsWarning(bbsql.ErrTooManyRights)

	write(`{"enabled":true,"state":"on","failures":0,"note":"` + note + `"}`)
	c, out, errs := g.do("sql-status")
	if c != 0 || !strings.Contains(out, "Note: "+note) {
		t.Fatalf("text: %d %s %s", c, out, errs)
	}
	c, out, _ = g.do("sql-status", "--json")
	sql, _ := jsonAnswer(t, out)["sql"].(map[string]any)
	if c != 0 || sql["note"] != note {
		t.Fatalf("json: %d %s", c, out)
	}
	if runner, _ := sql["runner"].(map[string]any); runner["note"] != nil {
		t.Fatalf("the note leaked into the runner status: %v", runner)
	}

	// Free text in the file is never shown; a file without a note shows none.
	for _, text := range []string{
		`{"enabled":true,"state":"on","failures":0,"note":"anything a person typed"}`,
		`{"enabled":true,"state":"on","failures":0}`,
	} {
		write(text)
		c, out, _ := g.do("sql-status")
		if c != 0 || strings.Contains(out, "Note:") {
			t.Fatalf("%s: %d %s", text, c, out)
		}
		if _, out, _ := g.do("sql-status", "--json"); strings.Contains(out, `"note"`) {
			t.Fatalf("%s: json carries a note: %s", text, out)
		}
	}
}

func TestStatusTextShowsTheSQLNote(t *testing.T) {
	note := bbsql.RightsWarning(bbsql.ErrTooManyRights)
	sql := blackbox.SQLWords{Say: "SQL is being recorded.", Note: note}
	text := statusText(map[string]any{"state": "running", "service": "running"}, blackbox.StatusDoc{LastSample: ptrTime(time.Now())}, sql)
	if !strings.Contains(text, "SQL note: "+note) {
		t.Fatalf("status text has no note:\n%s", text)
	}
	sql.Note = ""
	if text := statusText(map[string]any{"state": "running", "service": "running"}, blackbox.StatusDoc{}, sql); strings.Contains(text, "SQL note") {
		t.Fatalf("a status without a note prints one:\n%s", text)
	}
}

func ptrTime(t time.Time) *time.Time { return &t }

func TestBL1111EnableSQLNotInstalledMessage(t *testing.T) {
	const wantMsg = "The SQL service (UnravisBlackboxSql) is not installed here. Run install-sql first, from an administrator PowerShell."
	g := portableSQLRig(t)

	c, out, errs := g.do("enable-sql")
	if c == 0 {
		t.Fatalf("expected non-zero exit, got 0 out=%q err=%q", out, errs)
	}
	if strings.TrimSpace(errs) != wantMsg {
		t.Fatalf("text err = %q, want %q", strings.TrimSpace(errs), wantMsg)
	}

	c, out, errs = g.do("enable-sql", "--json")
	if c == 0 {
		t.Fatalf("expected non-zero exit for --json, got 0 out=%q err=%q", out, errs)
	}
	got := jsonAnswer(t, out)
	if got["ok"] != false || got["reason"] != "not-installed" || got["message"] != wantMsg {
		t.Fatalf("json = %v, want ok=false reason=not-installed message=%q", got, wantMsg)
	}
}
