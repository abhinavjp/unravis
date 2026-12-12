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
	const leakyErr = `C:\secret\path service locked`
	e.f.Faults.Set("svc.Delete:"+blackbox.SQLServiceName, errors.New(leakyErr))
	e.f.Svc.Log = nil

	res := e.run(OpUninstall, Options{}, UninstallOptions{DeleteRecordings: false})
	if len(res.Left) != 1 {
		t.Fatalf("expected exactly 1 leftover line, got %v", res.Left)
	}
	line := res.Left[0]
	if !strings.Contains(line, blackbox.SQLServiceName) || !strings.Contains(line, "sc.exe delete "+blackbox.SQLServiceName) {
		t.Fatalf("expected sc.exe SQL removal failure in leftovers, got %v", res.Left)
	}
	if strings.Contains(line, "unravis-blackbox") {
		t.Fatalf("leftover must not name deleted unravis-blackbox exe: %q", line)
	}
	assertNoRawErrorOrPath(t, res.Left, leakyErr)

	deleteCalls := 0
	for _, entry := range e.f.Svc.Log {
		if entry == "Delete "+blackbox.SQLServiceName {
			deleteCalls++
		}
	}
	if deleteCalls != 1 {
		t.Fatalf("expected 1 SQL Delete attempt (no second RemoveSQL), got %d in %v", deleteCalls, e.f.Svc.Log)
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

func TestUninstallWithInvalidConfigStillRemovesHostAndSQLService(t *testing.T) {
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

	res := e.mustRun(OpUninstall, Options{}, UninstallOptions{})
	if svcState(e, blackbox.ServiceName) != blackbox.SvcNotInstalled {
		t.Fatalf("host service state = %s, want not installed", svcState(e, blackbox.ServiceName))
	}
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcNotInstalled {
		t.Fatalf("SQL service state = %s, want not installed", svcState(e, blackbox.SQLServiceName))
	}
	if len(res.Left) != 0 {
		t.Fatalf("expected no leftovers, got %v", res.Left)
	}
}

func TestUninstallHostGoneMissingConfigStopsAndDeletesSQL(t *testing.T) {
	for _, tc := range []struct {
		name       string
		deleteFail bool
	}{
		{name: "succeeds", deleteFail: false},
		{name: "delete fails", deleteFail: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, l := setupInstalledWithBlackbox(t, "1.0.0")
			if err := e.f.Svc.Delete(blackbox.ServiceName); err != nil {
				t.Fatal(err)
			}
			e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
			_, cfgPath, _ := l.BlackboxPaths()
			if err := os.Remove(cfgPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}

			const leakyErr = `C:\secret\path delete refused`
			if tc.deleteFail {
				e.f.Faults.Set("svc.Delete:"+blackbox.SQLServiceName, errors.New(leakyErr))
			}

			res := e.run(OpUninstall, Options{}, UninstallOptions{})
			if tc.deleteFail {
				if len(res.Left) != 1 {
					t.Fatalf("expected 1 leftover, got %v", res.Left)
				}
				if !strings.Contains(res.Left[0], "sc.exe delete "+blackbox.SQLServiceName) {
					t.Fatalf("expected sc.exe delete in leftover %q", res.Left[0])
				}
				if strings.Contains(res.Left[0], "unravis-blackbox") {
					t.Fatalf("leftover must not name deleted unravis-blackbox exe: %q", res.Left[0])
				}
				assertNoRawErrorOrPath(t, res.Left, leakyErr)
			} else {
				if svcState(e, blackbox.SQLServiceName) != blackbox.SvcNotInstalled {
					t.Fatalf("SQL service state = %s, want not installed", svcState(e, blackbox.SQLServiceName))
				}
				if len(res.Left) != 0 {
					t.Fatalf("unexpected leftovers: %v", res.Left)
				}
			}
		})
	}
}

func TestUninstallWhenRemoveFailsAtHostStopKeepsSQLDataAndHostFiles(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)

	sqlDataDir := blackbox.SQLDataDir(o.Blackbox.Folder)
	if err := os.MkdirAll(sqlDataDir, 0o750); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(sqlDataDir, "samples.jsonl")
	if err := os.WriteFile(sampleFile, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	const leakyErr = `C:\secret\path host stop refused`
	e.f.Faults.Set("svc.Stop:"+blackbox.ServiceName, errors.New(leakyErr))
	e.f.Svc.Log = nil

	res := e.run(OpUninstall, Options{}, UninstallOptions{DeleteRecordings: true, ConfirmRecordings: o.Blackbox.Name})
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcRunning {
		t.Fatalf("SQL service state = %s, want running (RemoveSQL must not be called)", svcState(e, blackbox.SQLServiceName))
	}
	if svcLogContains(e.f.Svc.Log, "Stop "+blackbox.SQLServiceName) || svcLogContains(e.f.Svc.Log, "Delete "+blackbox.SQLServiceName) {
		t.Fatalf("RemoveSQL must not be called when host Remove fails, log = %v", e.f.Svc.Log)
	}
	if !exists(sampleFile) {
		t.Fatal("<folder>\\sql must be untouched when host Remove fails")
	}
	_, cfgPath, _ := l.BlackboxPaths()
	if !exists(cfgPath) {
		t.Fatal("host settings file must be kept while host service is still installed")
	}
	if len(res.Left) != 1 || !strings.Contains(res.Left[0], blackbox.ServiceName) {
		t.Fatalf("expected 1 leftover for host service, got %v", res.Left)
	}
	assertNoRawErrorOrPath(t, res.Left, leakyErr)
}
