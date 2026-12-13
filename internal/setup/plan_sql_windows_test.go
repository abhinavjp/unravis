package setup

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/keeper"
)

func setupInstalledWithBlackbox(t *testing.T, ver string) (*testEnv, Options, Layout) {
	t.Helper()
	e := newEnv(t, ver)
	o := e.withBlackbox(e.machineOpts(), false)
	e.mustRun(OpInstall, o, UninstallOptions{})
	l := NewLayout(o, e.dirs)
	return e, o, l
}

func writeFakeSQLInstallMarker(t *testing.T, l Layout, o Options) {
	t.Helper()
	_, cfgPath, _ := l.BlackboxPaths()
	raw, err := json.Marshal(struct {
		Folder string `json:"folder"`
		Config string `json:"config,omitempty"`
	}{
		Folder: o.Blackbox.Folder,
		Config: cfgPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l.BlackboxDir, "sql-install.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func svcLogContains(log []string, entry string) bool {
	for _, l := range log {
		if l == entry {
			return true
		}
	}
	return false
}

func svcLogIndex(log []string, entry string) int {
	for i, l := range log {
		if l == entry {
			return i
		}
	}
	return -1
}

// Test 1: Upgrade with the SQL service present and running: it is stopped before the program is replaced,
// the launch access is restored after, and it is started again.
func TestUpgradeRestoresAndRestartsRunningSQLService(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)

	exePath, cfgPath, _ := l.BlackboxPaths()
	origGrant := e.sys.GrantSQLLaunchAccess
	replacedBeforeGrant := false
	e.sys.GrantSQLLaunchAccess = func(exe, cfg, sid string) error {
		if raw, err := os.ReadFile(exe); err == nil && strings.Contains(string(raw), "1.1.0") { //nolint:gosec // test reads its own temp-dir path
			replacedBeforeGrant = true
		}
		e.f.Svc.Log = append(e.f.Svc.Log, "Grant "+exe+" "+cfg+" "+sid)
		return origGrant(exe, cfg, sid)
	}

	e.f.Svc.Log = nil
	e.f.SQLGranted = nil
	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

	res := e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
	for _, n := range res.Notes {
		if strings.Contains(n, blackbox.SQLServiceName) {
			t.Fatalf("unexpected SQL note: %v", res.Notes)
		}
	}
	if !replacedBeforeGrant {
		t.Fatal("expected Blackbox program to be replaced before GrantSQLLaunchAccess")
	}
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcRunning {
		t.Fatalf("SQL service state = %s, want running", svcState(e, blackbox.SQLServiceName))
	}
	stopIdx := svcLogIndex(e.f.Svc.Log, "Stop "+blackbox.SQLServiceName)
	grantIdx := -1
	for i, entry := range e.f.Svc.Log {
		if strings.HasPrefix(entry, "Grant ") {
			grantIdx = i
			break
		}
	}
	startIdx := svcLogIndex(e.f.Svc.Log, "Start "+blackbox.SQLServiceName)
	if stopIdx < 0 || grantIdx <= stopIdx || startIdx <= grantIdx {
		t.Fatalf("expected Stop -> Grant -> Start for SQL service, log = %v", e.f.Svc.Log)
	}
	if len(e.f.SQLGranted) != 1 {
		t.Fatalf("expected 1 GrantSQLLaunchAccess call, got %v", e.f.SQLGranted)
	}
	if !strings.Contains(e.f.SQLGranted[0], exePath) || !strings.Contains(e.f.SQLGranted[0], cfgPath) || !strings.Contains(e.f.SQLGranted[0], "S-1-5-80-") {
		t.Fatalf("unexpected GrantSQLLaunchAccess args %q (want exe %q, cfg %q, and SQL SID)", e.f.SQLGranted[0], exePath, cfgPath)
	}
}

// Test 2: Upgrade with the SQL service present and STOPPED: it stays stopped; nothing started.
func TestUpgradeLeavesStoppedSQLServiceStopped(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcStopped)
	writeFakeSQLInstallMarker(t, l, o)

	e.f.Svc.Log = nil
	e.f.SQLGranted = nil
	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

	e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcStopped {
		t.Fatalf("SQL service state = %s, want stopped", svcState(e, blackbox.SQLServiceName))
	}
	if svcLogContains(e.f.Svc.Log, "Stop "+blackbox.SQLServiceName) {
		t.Fatalf("did not expect Stop for already-stopped SQL service, log = %v", e.f.Svc.Log)
	}
	if svcLogContains(e.f.Svc.Log, "Start "+blackbox.SQLServiceName) {
		t.Fatalf("did not expect Start for stopped SQL service, log = %v", e.f.Svc.Log)
	}
	if len(e.f.SQLGranted) != 1 {
		t.Fatalf("expected 1 GrantSQLLaunchAccess call to update ACLs on new exe, got %v", e.f.SQLGranted)
	}
}

// Test 3: Upgrade with no SQL service: no SQL calls at all.
func TestUpgradeWithNoSQLServiceMakesNoSQLCalls(t *testing.T) {
	e, _, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Log = nil
	e.f.SQLGranted = nil
	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

	e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcNotInstalled {
		t.Fatalf("SQL service state = %s, want not installed", svcState(e, blackbox.SQLServiceName))
	}
	for _, entry := range e.f.Svc.Log {
		if strings.Contains(entry, blackbox.SQLServiceName) {
			t.Fatalf("unexpected SQL service call in log: %v", e.f.Svc.Log)
		}
	}
	if len(e.f.SQLGranted) != 0 {
		t.Fatalf("expected no GrantSQLLaunchAccess calls, got %v", e.f.SQLGranted)
	}
}

// Test 4: Upgrade where restoring fails: the SQL service stays stopped, the upgrade completes,
// the result names the SQL service and the fix.
func TestUpgradeWhenSQLRestoreFailsCompletesAndSurfacesFix(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)

	e.f.Svc.Log = nil
	e.f.SQLGranted = nil
	e.f.Faults.Set("sql.GrantLaunchAccess", errors.New("access denied"))
	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

	res := e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcStopped {
		t.Fatalf("SQL service state = %s, want stopped", svcState(e, blackbox.SQLServiceName))
	}
	if svcLogContains(e.f.Svc.Log, "Start "+blackbox.SQLServiceName) {
		t.Fatalf("SQL service must not be started when restore failed, log = %v", e.f.Svc.Log)
	}
	if len(res.Notes) == 0 {
		t.Fatal("expected a note in Result.Notes")
	}
	if !strings.Contains(res.Message, blackbox.SQLServiceName) {
		t.Fatalf("result message %q does not name SQL service %q", res.Message, blackbox.SQLServiceName)
	}
	if !strings.Contains(res.Message, "not recording") {
		t.Fatalf("result message %q does not say SQL service is not recording", res.Message)
	}
	if !strings.Contains(res.Message, sqlRepairFix(o.Blackbox.Name, false)) {
		t.Fatalf("result message %q does not name fix %q", res.Message, sqlRepairFix(o.Blackbox.Name, false))
	}
	assertNoRawErrorOrPath(t, res.Notes, `C:\secret\path`)
}

func TestUpgradeRollbackRestartsSQLServiceAndRestoresOldExe(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)

	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"
	e.f.Faults.Once("svc.Start:"+blackbox.ServiceName, errors.New("start failed"))

	res := e.run(OpUpgrade, Options{}, UninstallOptions{})
	if res.Outcome != OutcomeRolledBack {
		t.Fatalf("outcome = %s, want rolled-back", res.Outcome)
	}
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcRunning {
		t.Fatalf("SQL service state = %s, want running after rollback", svcState(e, blackbox.SQLServiceName))
	}
	exe, _, _ := l.BlackboxPaths()
	raw, err := os.ReadFile(exe) //nolint:gosec // test reads its own temp-dir path
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "1.0.0") || strings.Contains(string(raw), "1.1.0") {
		t.Fatalf("expected old 1.0.0 exe after rollback, got %q", string(raw[:min(len(raw), 64)]))
	}
}

func TestUpgradeWithoutBlackboxContinuesWhenSQLStopFails(t *testing.T) {
	e := newEnv(t, "1.0.0")
	o := e.machineOpts()
	e.mustRun(OpInstall, o, UninstallOptions{})
	l := NewLayout(o, e.dirs)

	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	e.f.Faults.Set("svc.Stop:"+blackbox.SQLServiceName, errors.New("stop refused"))
	e.f.SQLGranted = nil
	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

	res := e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
	if res.Outcome != OutcomeDone {
		t.Fatalf("outcome = %s, want done", res.Outcome)
	}
	if len(e.f.SQLGranted) != 0 {
		t.Fatalf("expected no GrantSQLLaunchAccess calls, got %v", e.f.SQLGranted)
	}
}

func TestUpgradeWhenSQLRestoreReturnsNotGranted(t *testing.T) {
	for _, tc := range []struct {
		name     string
		initial  blackbox.SvcState
		wantNote bool
	}{
		{name: "was running", initial: blackbox.SvcRunning, wantNote: true},
		{name: "was stopped", initial: blackbox.SvcStopped, wantNote: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _, l := setupInstalledWithBlackbox(t, "1.0.0")
			e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, tc.initial)
			// No sql-install.json marker: RestoreSQLLaunchAfterReplace returns (false, nil).

			e.f.Svc.Log = nil
			e.r.Payload = testPayload(t, "1.1.0", true)
			e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

			res := e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
			if svcState(e, blackbox.SQLServiceName) != blackbox.SvcStopped {
				t.Fatalf("SQL service state = %s, want stopped", svcState(e, blackbox.SQLServiceName))
			}
			if svcLogContains(e.f.Svc.Log, "Start "+blackbox.SQLServiceName) {
				t.Fatalf("SQL service must not be started when restore returned (false, nil), log = %v", e.f.Svc.Log)
			}
			hasSQLNote := false
			for _, n := range res.Notes {
				if strings.Contains(n, blackbox.SQLServiceName) {
					hasSQLNote = true
					break
				}
			}
			if hasSQLNote != tc.wantNote {
				t.Fatalf("hasSQLNote = %v, want %v (notes = %v)", hasSQLNote, tc.wantNote, res.Notes)
			}
		})
	}
}

func TestUpgradeWhenSQLStartFailsAfterGrantSurfacesFix(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)

	e.f.SQLGranted = nil
	e.f.Faults.Set("svc.Start:"+blackbox.SQLServiceName, errors.New("start denied"))
	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

	res := e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
	if len(e.f.SQLGranted) != 1 {
		t.Fatalf("expected 1 GrantSQLLaunchAccess call, got %v", e.f.SQLGranted)
	}
	if len(res.Notes) == 0 {
		t.Fatal("expected a note in Result.Notes")
	}
	if !strings.Contains(res.Message, blackbox.SQLServiceName) {
		t.Fatalf("result message %q does not name SQL service %q", res.Message, blackbox.SQLServiceName)
	}
	if !strings.Contains(res.Message, "not recording") {
		t.Fatalf("result message %q does not say SQL service is not recording", res.Message)
	}
	if !strings.Contains(res.Message, sqlRepairFix(o.Blackbox.Name, false)) {
		t.Fatalf("result message %q does not name fix %q", res.Message, sqlRepairFix(o.Blackbox.Name, false))
	}
	assertNoRawErrorOrPath(t, res.Notes, `C:\secret\path`)
}

func TestCreateLogsRecoveryFailureThroughTxn(t *testing.T) {
	e := newEnv(t, "1.0.0")
	e.f.Svc.RecoveryErr = map[string]error{
		strings.ToLower(keeper.ServiceName): errors.New("recovery denied"),
	}
	o := e.machineOpts()
	e.mustRun(OpInstall, o, UninstallOptions{})
	found := false
	for _, line := range e.log {
		if strings.Contains(line, keeper.ServiceName) && strings.Contains(line, "recovery denied") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected recovery failure to be logged through txn, log:\n%s", strings.Join(e.log, "\n"))
	}
}

// A leftover recorder SQL service alone still needs administrator approval up front: setup stops and removes it as an administrator.
func assertNoRawErrorOrPath(t *testing.T, items []string, injected string) {
	t.Helper()
	for _, item := range items {
		if strings.Contains(item, `\\`) || strings.Contains(item, `:\`) || (injected != "" && strings.Contains(item, injected)) {
			t.Fatalf("user-facing message leaked raw error or path: %q", item)
		}
	}
}

type stateErrOnReplaceSvc struct {
	Services
	target    string
	err       error
	seenStop  bool
	failAfter int
	calls     int
}

func (s *stateErrOnReplaceSvc) Stop(name string) error {
	if name == s.target {
		s.seenStop = true
	}
	return s.Services.Stop(name)
}

func (s *stateErrOnReplaceSvc) State(name string) (blackbox.SvcState, error) {
	if name == s.target && s.seenStop {
		s.calls++
		if s.calls >= s.failAfter {
			return 0, s.err
		}
	}
	return s.Services.State(name)
}

func TestUpgradeRestartsSQLWhenStopErroredWithWasTrue(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)

	const leakyErr = `C:\secret\path stop timeout`
	e.f.Faults.Once("svc.Stop:"+blackbox.SQLServiceName, errors.New(leakyErr))
	origGrant := e.sys.GrantSQLLaunchAccess
	e.sys.GrantSQLLaunchAccess = func(exe, cfg, sid string) error {
		// Simulate the service finishing its stop after stopServices timed out.
		e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcStopped)
		return origGrant(exe, cfg, sid)
	}

	e.f.Svc.Log = nil
	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

	res := e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcRunning {
		t.Fatalf("SQL service state = %s, want running after upgrade", svcState(e, blackbox.SQLServiceName))
	}
	if !svcLogContains(e.f.Svc.Log, "Start "+blackbox.SQLServiceName) {
		t.Fatalf("expected Start for SQL service after stop error with was=true, log = %v", e.f.Svc.Log)
	}
	if len(res.Notes) == 0 {
		t.Fatal("expected visible note when SQL stop failed")
	}
	assertNoRawErrorOrPath(t, res.Notes, leakyErr)
}

func TestUpgradeWhenSQLStateErrorsAfterReplaceAddsFixedNote(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)
	writeFakeSQLInstallMarker(t, l, o)

	const leakyErr = `C:\secret\path state failed`
	e.sys.Svc = &stateErrOnReplaceSvc{
		Services:  e.sys.Svc,
		target:    blackbox.SQLServiceName,
		err:       errors.New(leakyErr),
		failAfter: 2,
	}
	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

	res := e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
	if len(res.Notes) == 0 {
		t.Fatal("expected a note when State(SQL) errored after replace")
	}
	if !strings.Contains(res.Message, "--confirm-name "+o.Blackbox.Name) {
		t.Fatalf("expected --confirm-name %s in message %q", o.Blackbox.Name, res.Message)
	}
	assertNoRawErrorOrPath(t, res.Notes, leakyErr)
}

func TestUpgradeWhenSQLRestoreReturnsNotGrantedUsesInstallSQLFix(t *testing.T) {
	e, o, l := setupInstalledWithBlackbox(t, "1.0.0")
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcRunning)

	e.r.Payload = testPayload(t, "1.1.0", true)
	e.f.Versions[strings.ToLower(l.AppExe)] = "unravis 1.1.0"

	res := e.mustRun(OpUpgrade, Options{}, UninstallOptions{})
	if !strings.Contains(res.Message, "install-sql again") {
		t.Fatalf("expected install-sql again in message %q", res.Message)
	}
	if !strings.Contains(res.Message, "--confirm-name "+o.Blackbox.Name) {
		t.Fatalf("expected --confirm-name %s in message %q", o.Blackbox.Name, res.Message)
	}
	assertNoRawErrorOrPath(t, res.Notes, "")
}

func TestNeedsAdminForALeftoverSQLServiceAlone(t *testing.T) {
	e := newEnv(t, "1.0.0")
	o := e.userOpts()
	if NeedsAdminFor(e.sys.Svc, o) {
		t.Fatal("a clean PC should not need admin for a just-for-me install")
	}
	e.f.Svc.Put(ServiceSpec{Name: blackbox.SQLServiceName}, blackbox.SvcStopped)
	if !NeedsAdminFor(e.sys.Svc, o) {
		t.Fatal("a leftover SQL service must ask for administrator approval up front")
	}
}
