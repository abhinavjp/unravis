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

// BL-1105 / BL-1118: compile-time assertion that bbEnv implements
// blackbox.SQLLaunchRevoker so the installer uninstall path cannot silently
// drop the SQL launch revoke.
var _ blackbox.SQLLaunchRevoker = (*bbEnv)(nil)

// BL-1105 / BL-1118: on a normal uninstall, the installer calls the SQL launch
// revoke hook with the installed exe path, settings path from sql-install.json,
// and the SQL service SID.
func TestUninstallRevokesSQLLaunchAccessBL1118(t *testing.T) {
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

// BL-1105 / BL-1118: a failure from the SQL launch revoke hook produces its own
// fixed warning and does not block uninstall (never the misleading sc.exe
// removal text and never raw error text or paths).
func TestUninstallRevokeFailureWarnsAndCompletesBL1105(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)
	const leakyErr = `C:\secret\path access denied on exe`
	e.f.Faults.Set("sql.RevokeLaunchAccess", errors.New(leakyErr))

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
	const want = "SQL service " + blackbox.SQLServiceName + " launch permissions could not all be taken back (this does not block uninstall)"
	if res.Left[0] != want {
		t.Fatalf("leftover = %q, want %q", res.Left[0], want)
	}
	if strings.Contains(res.Left[0], "sc.exe") {
		t.Fatalf("launch revoke warning must not tell the user to run sc.exe: %q", res.Left[0])
	}
	assertNoRawErrorOrPath(t, res.Left, leakyErr)
}

// BL-1105 / BL-1118: on the !cfgValid branch, uninstall still revokes the SQL
// service's launch entries before deleting files, removes sql-install.json (and
// the empty BlackboxDir), and emits only a fixed warning when the install
// record is unreadable or missing a folder.
func TestUninstallInvalidConfigRevokesSQLLaunchAccessBL1105(t *testing.T) {
	for _, tc := range []struct {
		name           string
		markerMode     string // "valid", "corrupt", "no-folder", "missing"
		wantCfgInCall  bool
		wantRecordWarn bool
	}{
		{name: "readable install record", markerMode: "valid", wantCfgInCall: true, wantRecordWarn: false},
		{name: "unreadable install record", markerMode: "corrupt", wantCfgInCall: false, wantRecordWarn: true},
		{name: "record with config but no folder", markerMode: "no-folder", wantCfgInCall: false, wantRecordWarn: true},
		{name: "missing install record", markerMode: "missing", wantCfgInCall: false, wantRecordWarn: false},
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
			if err := os.WriteFile(exe, []byte("exe"), 0o700); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(l.BlackboxDir, "sql-install.json")
			switch tc.markerMode {
			case "corrupt":
				if err := os.WriteFile(marker, []byte("{corrupt"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "no-folder":
				raw, merr := json.Marshal(struct {
					Config string `json:"config"`
				}{Config: cfgPath})
				if merr != nil {
					t.Fatal(merr)
				}
				if err := os.WriteFile(marker, raw, 0o600); err != nil {
					t.Fatal(err)
				}
			case "valid":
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
			case "missing":
				_ = os.Remove(marker)
			}
			e.f.SQLRevoked = nil
			// BL-1105 order check: record whether program files still exist when the revoke hook runs.
			exeExistsAtRevoke := false
			cfgExistsAtRevoke := false
			e.f.OnSQLRevoke = func() {
				exeExistsAtRevoke = exists(l.BlackboxDir)
				cfgExistsAtRevoke = tc.name == "missing install record" || exists(marker)
			}

			res := e.run(OpUninstall, Options{}, UninstallOptions{})
			if svcState(e, blackbox.SQLServiceName) != blackbox.SvcNotInstalled {
				t.Fatalf("SQL service state = %s, want not installed", svcState(e, blackbox.SQLServiceName))
			}
			if len(e.f.SQLRevoked) != 1 {
				t.Fatalf("expected 1 SQL launch revoke call, got %v", e.f.SQLRevoked)
			}
			if !exeExistsAtRevoke || !cfgExistsAtRevoke {
				t.Fatalf("revoke must run before the program folder and the install record are removed: folder=%v record=%v", exeExistsAtRevoke, cfgExistsAtRevoke)
			}
			got := e.f.SQLRevoked[0]
			if !strings.Contains(got, exe) || !strings.Contains(got, "S-1-5-80-") {
				t.Fatalf("revoke args = %q, want exe %q and SQL service SID", got, exe)
			}
			if tc.wantCfgInCall && !strings.Contains(got, cfgPath) {
				t.Fatalf("revoke args = %q, want settings path %q from readable install record", got, cfgPath)
			}
			if !tc.wantCfgInCall && strings.Contains(got, cfgPath) {
				t.Fatalf("revoke args = %q, must not guess settings path when record is unusable", got)
			}
			if exists(marker) {
				t.Fatalf("sql-install.json survived !cfgValid uninstall at %s", marker)
			}
			if exists(l.BlackboxDir) {
				t.Fatalf("BlackboxDir %s should be removed when empty after !cfgValid uninstall", l.BlackboxDir)
			}
			if tc.wantRecordWarn {
				const want = "SQL service " + blackbox.SQLServiceName + " install record could not be read (continuing and revoking only the program launch entries)"
				if len(res.Left) != 1 || res.Left[0] != want {
					t.Fatalf("leftovers = %v, want [%q] outcome=%s log=%v", res.Left, want, res.Outcome, e.log)
				}
				assertNoRawErrorOrPath(t, res.Left, marker)
			} else if len(res.Left) != 0 {
				t.Fatalf("expected no leftovers, got %v", res.Left)
			}
		})
	}
}

// BL-1105: the SQL service was deleted by hand (sc.exe), so uninstall itself takes its launch entries back from the install record.
func TestUninstallRevokesSQLLaunchAccessWhenServiceAlreadyGoneBL1105(t *testing.T) {
	e := newEnv(t, "1.0.0")
	o := e.machineOpts()
	e.mustRun(OpInstall, o, UninstallOptions{})
	l := NewLayout(o, e.dirs)
	e.f.Svc.Put(ServiceSpec{Name: blackbox.ServiceName}, blackbox.SvcRunning)
	exe, cfgPath, _ := l.BlackboxPaths()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("exe"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]string{"folder": filepath.Join(e.root, "rec"), "config": cfgPath})
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(l.BlackboxDir, "sql-install.json")
	if err := os.WriteFile(marker, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	e.f.SQLRevoked = nil

	e.run(OpUninstall, Options{}, UninstallOptions{})
	if len(e.f.SQLRevoked) != 1 || !strings.Contains(e.f.SQLRevoked[0], cfgPath) {
		t.Fatalf("expected 1 SQL launch revoke call for %s, got %v", cfgPath, e.f.SQLRevoked)
	}
	if exists(marker) {
		t.Fatal("sql-install.json survived uninstall")
	}
}

// BL-1105: sqlCleanupLeftover maps each post-delete cleanup stage to its own
// fixed sentence without sc.exe text or leaked error details.
func TestSQLCleanupLeftoverSentencesBL1105(t *testing.T) {
	cases := []struct {
		name  string
		stage string
		note  string
		want  string
	}{
		{
			name:  "launch-cleanup stage",
			stage: "launch-cleanup",
			want:  "SQL service " + blackbox.SQLServiceName + " launch permissions could not all be taken back (this does not block uninstall)",
		},
		{
			name:  "login-cleanup stage",
			stage: "login-cleanup",
			want:  "SQL service " + blackbox.SQLServiceName + " was removed, but its saved SQL sign-in could not be deleted (this does not block uninstall)",
		},
		{
			name:  "text-cleanup stage",
			stage: "text-cleanup",
			want:  "SQL service " + blackbox.SQLServiceName + " was removed, but its kept query text could not all be deleted (this does not block uninstall)",
		},
		{
			name:  "note fallback for login",
			stage: "",
			note:  "The SQL service was removed, but its saved SQL login could not be deleted.",
			want:  "SQL service " + blackbox.SQLServiceName + " was removed, but its saved SQL sign-in could not be deleted (this does not block uninstall)",
		},
		{
			name:  "note fallback for text",
			stage: "",
			note:  "The SQL service was removed, but the query text it kept could not all be deleted.",
			want:  "SQL service " + blackbox.SQLServiceName + " was removed, but its kept query text could not all be deleted (this does not block uninstall)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sqlCleanupLeftover(tc.stage, tc.note)
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if strings.Contains(got, "sc.exe") {
				t.Fatalf("cleanup stage leftover must not tell the user to run sc.exe: %q", got)
			}
			assertNoRawErrorOrPath(t, []string{got}, `C:\secret\path`)
		})
	}
}
