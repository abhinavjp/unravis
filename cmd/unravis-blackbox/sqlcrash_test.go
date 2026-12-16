package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func TestSQLCrashReportReachableFromLocalCLI(t *testing.T) {
	g := portableSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	dir := blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "status.json")
	if err := os.WriteFile(path, []byte(`{"enabled":false,"state":"off","failures":0,"crashReport":{"count":2,"newestUTC":"2026-12-01T12:00:00Z"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, g.d.now(), g.d.now()); err != nil {
		t.Fatal(err)
	}
	c, out, errs := g.do("sql-status", "--json")
	if c != 0 || !strings.Contains(out, `"crashReport"`) {
		t.Fatalf("local CLI lost crash report: %d %s %s", c, out, errs)
	}
	c, out, errs = g.do("sql-status")
	if c != 0 || !strings.Contains(out, "Previous SQL crashes: 2; newest UTC: 2026-12-01T12:00:00Z.") {
		t.Fatalf("local CLI text lost crash report: %d %s %s", c, out, errs)
	}
}
