package setup

import (
	"encoding/json"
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

// BL-1105 / BL-1114: compile-time assertion that bbEnv implements
// blackbox.SQLLaunchRevoker so the installer uninstall path cannot silently
// drop the SQL launch revoke.
var _ blackbox.SQLLaunchRevoker = (*bbEnv)(nil)

// BL-1105 / BL-1114: on a normal uninstall, the installer calls the SQL launch
// revoke hook with the installed exe path, settings path from sql-install.json,
// and the SQL service SID.
func TestUninstallRevokesSQLLaunchAccessBL1105(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)
	exe, cfgPath, _ := l.BlackboxPaths()
	e.f.SQLRevoked = nil

	res := e.mustRun(OpUninstall, Options{}, UninstallOptions{DeleteRecordings: false})
	if len(res.Left) != 0 {
		t.Fatalf("unexpected leftovers: %v", res.Left)
	}
	if len(e.f.SQLRevoked) != 1 {
		t.Fatalf("expected 1 SQL launch revoke call, got %v", e.f.SQLRevoked)
	}
	parts := strings.Split(e.f.SQLRevoked[0], " ")
	if len(parts) < 3 {
		t.Fatalf("unexpected revoke record %q", e.f.SQLRevoked[0])
	}
	got := e.f.SQLRevoked[0]
	if !strings.Contains(got, exe) || !strings.Contains(got, cfgPath) || !strings.Contains(got, "S-1-5-80-") {
		t.Fatalf("revoke args = %q, want exe %q, cfg %q, and SQL service SID S-1-5-80-...", got, exe, cfgPath)
	}
}

// BL-1105 / BL-1114: a failure from the SQL launch revoke hook produces its own
// warning naming the real cause and does not block uninstall (never the
// misleading sc.exe removal text).
func TestUninstallRevokeFailureWarnsAndCompletesBL1105(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)
	e.f.Faults.Set("sql.RevokeLaunchAccess", errors.New("access denied on exe"))

	res := e.run(OpUninstall, Options{}, UninstallOptions{DeleteRecordings: false})
	if res.Outcome != OutcomeLeftovers {
		t.Fatalf("outcome = %s, want done-with-leftovers", res.Outcome)
	}
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcNotInstalled {
		t.Fatalf("SQL service state = %s, want not installed", svcState(e, blackbox.SQLServiceName))
	}
	if len(res.Left) != 1 {
		t.Fatalf("expected 1 warning leftover, got %v", res.Left)
	}
	line := res.Left[0]
	if !strings.Contains(line, "launch permissions") || !strings.Contains(line, "does not block uninstall") {
		t.Fatalf("expected launch permissions warning, got %q", line)
	}
	if strings.Contains(line, "sc.exe") {
		t.Fatalf("launch revoke warning must not tell the user to run sc.exe: %q", line)
	}
}

// BL-1105 / BL-1114: on the !cfgValid branch, uninstall still revokes the SQL
// service's launch entries before deleting files, and warns and continues when
// the install record is unreadable.
func TestUninstallInvalidConfigRevokesSQLLaunchAccessBL1105(t *testing.T) {
	for _, tc := range []struct {
		name           string
		corruptMarker  bool
		wantCfgInCall  bool
		wantRecordWarn bool
	}{
		{name: "readable install record", corruptMarker: false, wantCfgInCall: true, wantRecordWarn: false},
		{name: "unreadable install record", corruptMarker: true, wantCfgInCall: false, wantRecordWarn: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, "1.0.0")
			o := e.machineOpts()
			e.mustRun(OpInstall, o, UninstallOptions{})
			l := NewLayout(o, e.dirs)

			e.f.Svc.Put(ServiceSpec{Name: blackbox.ServiceName}, blackbox.SvcRunning)
			e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
			exe, cfgPath, _ := l.BlackboxPaths()
			if err := os.MkdirAll(filepath.Dir(cfgPath), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(cfgPath, []byte("{not valid json"), 0o600); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(l.BlackboxDir, "sql-install.json")
			if tc.corruptMarker {
				if err := os.WriteFile(marker, []byte("{corrupt"), 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				raw, merr := json.Marshal(struct {
					Folder string `json:"folder"`
					Config string `json:"config"`
				}{Folder: filepath.Join(e.root, "rec"), Config: cfgPath})
				if merr != nil {
					t.Fatal(merr)
				}
				if err := os.WriteFile(marker, raw, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			e.f.SQLRevoked = nil

			res := e.run(OpUninstall, Options{}, UninstallOptions{})
			if svcState(e, blackbox.SQLServiceName) != blackbox.SvcNotInstalled {
				t.Fatalf("SQL service state = %s, want not installed", svcState(e, blackbox.SQLServiceName))
			}
			if len(e.f.SQLRevoked) != 1 {
				t.Fatalf("expected 1 SQL launch revoke call, got %v", e.f.SQLRevoked)
			}
			got := e.f.SQLRevoked[0]
			if !strings.Contains(got, exe) || !strings.Contains(got, "S-1-5-80-") {
				t.Fatalf("revoke args = %q, want exe %q and SQL service SID", got, exe)
			}
			if tc.wantCfgInCall && !strings.Contains(got, cfgPath) {
				t.Fatalf("revoke args = %q, want settings path %q from readable install record", got, cfgPath)
			}
			if !tc.wantCfgInCall && strings.Contains(got, cfgPath) {
				t.Fatalf("revoke args = %q, must not guess settings path when record is unreadable", got)
			}
			if tc.wantRecordWarn {
				if len(res.Left) != 1 || !strings.Contains(res.Left[0], "install record could not be read") {
					t.Fatalf("expected install record warning, got %v outcome=%s log=%v", res.Left, res.Outcome, e.log)
				}
			} else if len(res.Left) != 0 {
				t.Fatalf("expected no leftovers, got %v", res.Left)
			}
		})
	}
}
