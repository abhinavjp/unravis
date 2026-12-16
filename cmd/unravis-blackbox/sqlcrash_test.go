package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-630: the local `sql-status` door shows the one bounded crash report. The report's newest-UTC time is taken from the rig's own
// injected clock (never a hard-coded date), because bbsql.ValidCrashReport refuses a time in the reader's future and the rig's clock
// is fixed at 2026-10-27: a report dated after it can never be carried by any status file, and the test would be asserting a state
// the product refuses by design.
func TestSQLCrashReportReachableFromLocalCLI(t *testing.T) {
	g := portableSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	newest := g.d.now().UTC().Add(-time.Hour).Truncate(time.Second).Format(time.RFC3339)
	dir := blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "status.json")
	body := `{"enabled":false,"state":"off","failures":0,"crashReport":{"count":2,"newestUTC":"` + newest + `"}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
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
	if c != 0 || !strings.Contains(out, "Previous SQL crashes: 2; newest UTC: "+newest+".") {
		t.Fatalf("local CLI text lost crash report: %d %s %s", c, out, errs)
	}
}

// BL-630: a crash report the validator refuses (here one dated in the reader's future, as a clock that stepped back would leave) is
// dropped from the answer and never printed; the SQL status itself is NOT blanked by it, and no text of the report survives.
func TestSQLCrashReportInvalidIsDroppedNotPrinted(t *testing.T) {
	g := portableSQLRig(t)
	if c, out, errs := g.do("install-sql"); c != 0 {
		t.Fatalf("%d %s %s", c, out, errs)
	}
	dir := blackbox.SQLDataDir(filepath.Join(g.dir, "rec"))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "status.json")
	future := g.d.now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	body := `{"enabled":true,"state":"on","failures":0,"crashReport":{"count":2,"newestUTC":"` + future + `"}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, g.d.now(), g.d.now()); err != nil {
		t.Fatal(err)
	}
	c, out, errs := g.do("sql-status", "--json")
	if c != 0 || strings.Contains(out, `"crashReport"`) || strings.Contains(out, "Previous SQL crashes") {
		t.Fatalf("an invalid report was printed: %d %s %s", c, out, errs)
	}
	// The SQL status is still read: the local diagnostic never blanks it.
	if !strings.Contains(out, `"state":"on"`) {
		t.Fatalf("an invalid report blanked the SQL status: %d %s %s", c, out, errs)
	}
}
