package setup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// Test 5: Uninstall with the SQL service present: it is removed and nothing of it remains in the fake;
// a failure becomes a leftover line.
func TestUninstallRemovesSQLServiceAndMarker(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)

	sqlDataDir := blackbox.SQLDataDir(o.Blackbox.Folder)
	if err := os.MkdirAll(sqlDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	loginFile := filepath.Join(sqlDataDir, bbsql.LoginFile)
	if err := os.WriteFile(loginFile, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(sqlDataDir, "samples.jsonl")
	if err := os.WriteFile(sampleFile, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := e.mustRun(OpUninstall, Options{}, UninstallOptions{DeleteRecordings: false})
	if len(res.Left) != 0 {
		t.Fatalf("unexpected leftovers: %v", res.Left)
	}
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcNotInstalled {
		t.Fatalf("SQL service state = %s, want not installed", svcState(e, blackbox.SQLServiceName))
	}
	if exists(filepath.Join(l.BlackboxDir, "sql-install.json")) {
		t.Fatal("sql-install.json survived uninstall")
	}
	if exists(loginFile) {
		t.Fatal("saved SQL login survived uninstall")
	}
	if !exists(sampleFile) {
		t.Fatal("SQL samples should be kept when DeleteRecordings is false")
	}
}

func TestUninstallDeletesSQLDataWhenDeleteRecordingsIsTrue(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcStopped)
	writeFakeSQLInstallMarker(t, l, o)

	sqlDataDir := blackbox.SQLDataDir(o.Blackbox.Folder)
	if err := os.MkdirAll(sqlDataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(sqlDataDir, "samples.jsonl")
	if err := os.WriteFile(sampleFile, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res := e.mustRun(OpUninstall, Options{}, UninstallOptions{DeleteRecordings: true, ConfirmRecordings: o.Blackbox.Name})
	if len(res.Left) != 0 {
		t.Fatalf("unexpected leftovers: %v", res.Left)
	}
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcNotInstalled {
		t.Fatalf("SQL service state = %s, want not installed", svcState(e, blackbox.SQLServiceName))
	}
	if exists(sqlDataDir) {
		t.Fatal("SQL data folder should be deleted when DeleteRecordings is true")
	}
}

func TestUninstallReportsSQLRemovalFailureAsLeftover(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)
	e.f.Faults.Set("svc.Delete:"+blackbox.SQLServiceName, errors.New("service locked"))

	res := e.run(OpUninstall, Options{}, UninstallOptions{DeleteRecordings: false})
	found := false
	for _, line := range res.Left {
		if strings.Contains(line, blackbox.ServiceName) && strings.Contains(line, "SQL") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected SQL removal failure in leftovers, got %v", res.Left)
	}
}
