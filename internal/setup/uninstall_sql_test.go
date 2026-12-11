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
	if err := os.MkdirAll(sqlDataDir, 0o750); err != nil {
		t.Fatal(err)
	}
	loginFile := filepath.Join(sqlDataDir, bbsql.LoginFile)
	if err := os.WriteFile(loginFile, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(sqlDataDir, "samples.jsonl")
	if err := os.WriteFile(sampleFile, []byte("{}\n"), 0o600); err != nil {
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
	if err := os.MkdirAll(sqlDataDir, 0o750); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(sqlDataDir, "samples.jsonl")
	if err := os.WriteFile(sampleFile, []byte("{}\n"), 0o600); err != nil {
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
		if strings.Contains(line, blackbox.SQLServiceName) && strings.Contains(line, "unravis-blackbox remove-sql") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected SQL removal failure in leftovers, got %v", res.Left)
	}
}

func TestUninstallRemovesOrphanSQLService(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	if err := e.f.Svc.Delete(blackbox.ServiceName); err != nil {
		t.Fatal(err)
	}
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)

	res := e.mustRun(OpUninstall, Options{}, UninstallOptions{DeleteRecordings: false})
	if len(res.Left) != 0 {
		t.Fatalf("unexpected leftovers: %v", res.Left)
	}
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcNotInstalled {
		t.Fatalf("SQL service state = %s, want not installed", svcState(e, blackbox.SQLServiceName))
	}
}

func TestUninstallWithInvalidConfigStillRemovesHostAndListsSQLLeftover(t *testing.T) {
	e := newEnv(t, "1.0.0")
	o := e.machineOpts()
	e.mustRun(OpInstall, o, UninstallOptions{})
	l := NewLayout(o, e.dirs)

	e.f.Svc.Put(ServiceSpec{Name: blackbox.ServiceName}, blackbox.SvcRunning)
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	_, cfgPath, _ := l.BlackboxPaths()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatal(err)
	}

	res := e.run(OpUninstall, Options{}, UninstallOptions{})
	if svcState(e, blackbox.ServiceName) != blackbox.SvcNotInstalled {
		t.Fatalf("host service state = %s, want not installed", svcState(e, blackbox.ServiceName))
	}
	if svcState(e, blackbox.SQLServiceName) == blackbox.SvcNotInstalled {
		t.Fatal("expected SQL service to remain when config is invalid")
	}
	found := false
	for _, line := range res.Left {
		if strings.Contains(line, blackbox.SQLServiceName) && strings.Contains(line, "unravis-blackbox remove-sql") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected SQL leftover line in %v", res.Left)
	}
}
