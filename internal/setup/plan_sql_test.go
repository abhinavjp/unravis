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
	if svcState(e, blackbox.SQLServiceName) != blackbox.SvcRunning {
		t.Fatalf("SQL service state = %s, want running", svcState(e, blackbox.SQLServiceName))
	}
	stopIdx := svcLogIndex(e.f.Svc.Log, "Stop "+blackbox.SQLServiceName)
	startIdx := svcLogIndex(e.f.Svc.Log, "Start "+blackbox.SQLServiceName)
	if stopIdx < 0 || startIdx < 0 || stopIdx >= startIdx {
		t.Fatalf("expected Stop before Start for SQL service, log = %v", e.f.Svc.Log)
	}
	if len(e.f.SQLGranted) != 1 {
		t.Fatalf("expected 1 GrantSQLLaunchAccess call, got %v", e.f.SQLGranted)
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
	if !strings.Contains(res.Message, "unravis-blackbox enable-sql") {
		t.Fatalf("result message %q does not name fix 'unravis-blackbox enable-sql'", res.Message)
	}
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
