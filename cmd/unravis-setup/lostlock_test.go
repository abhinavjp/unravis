package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/setup"
	"api-audit-explorer/internal/update"
)

// BL-621 S3: an update the app started that finds another setup holding the setup lock changed nothing and closed nothing. That other
// setup owns the install now and ends with its own result, so this run writes no "failed" note (it would stand for a run that never
// started, or cover the other setup's own note) and starts no unravis.exe (it would run in the middle of the other setup's work).
func TestBL621_UnattendedUpdateThatLostTheLockWritesNoResultAndStartsNothing(t *testing.T) {
	// Busy needs the other setup to be preflight's only failed check; off Windows the program folder has no drive letter, so the
	// free-space check fails too and the run is (rightly) this run's own failure.
	requireWindows(t, "preflight finds the drive of the program folder by its drive letter")
	rg := newRig(t)
	installOldForUser(t, rg)
	var started []string
	rg.env.startBackground = func(exe string) error { started = append(started, exe); return nil }
	rg.env.startApp = func(exe string) error { started = append(started, exe); return nil }
	release, err := rg.sys.Lock() // the other setup
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	before := rg.f.Snapshot()
	rg.out.b.Reset()
	got := run(unattendedUpgradeArgs(t, rg), rg.env)
	if got != setup.OutcomePreflightFailed.ExitCode() {
		t.Fatalf("exit %d\n%s", got, rg.out)
	}
	if len(started) != 0 {
		t.Errorf("Unravis was started while another setup held the lock: %v", started)
	}
	if r, ok := update.ReadApplyResult(filepath.Join(rg.dirs.LocalAppData, "Unravis", "update-result")); ok {
		t.Errorf("a result was written for a run that never started: %+v", r)
	}
	if rg.f.Snapshot() != before {
		t.Error("the PC changed")
	}
	if !strings.Contains(rg.out.String(), "Another Unravis setup is already running") {
		t.Errorf("output %q", rg.out)
	}
}

// The same at the lock inside the run itself (Execute), where the result carries Busy and no failed check: an earlier note on disk
// (the other setup's, say) is left as it is.
func TestBL621_AfterUnattendedLeavesTheNoteAndTheAppAloneWhenBusy(t *testing.T) {
	rg := newRig(t)
	var started int
	rg.env.startBackground = func(string) error { started++; return nil }
	rg.env.startApp = func(string) error { started++; return nil }
	noteDir := filepath.Join(rg.dirs.LocalAppData, "Unravis", "update-result")
	theirs := update.ApplyResult{From: "1.0.0", To: "1.1.0", Outcome: "done", Message: "Updated to 1.1.0.", At: rg.env.now().UTC()}
	if err := update.WriteApplyResult(noteDir, theirs); err != nil {
		t.Fatal(err)
	}
	old := &setup.Installed{Location: filepath.Join(rg.dirs.LocalAppData, "Programs", "Unravis"), Version: "1.0.0"}
	l, _ := openLog(options{}, rg.env, rg.dirs.LocalAppData, false)
	afterUnattended(options{expectVersion: "1.1.0", reopen: true}, rg.env, rg.dirs, old,
		setup.Result{Outcome: setup.OutcomePreflightFailed, Busy: true, Message: "Another Unravis setup is already running. Finish or close it, then try again."},
		func(string, ...any) {}, l)
	closeLog(l)
	if started != 0 {
		t.Errorf("started %d times", started)
	}
	got, ok := update.ReadApplyResult(noteDir)
	if !ok || got.Outcome != theirs.Outcome || got.Message != theirs.Message {
		t.Errorf("the other setup's note was replaced: %+v %v", got, ok)
	}
}

// BL-621 review: only another setup holding the lock (setup.ErrAlreadyRunning) is Busy. A lock that could not be taken for any other
// reason (on Windows, CreateMutex failing for its own reasons) is this run's own failure, so the unattended update still leaves its
// "failed" note for the app to show.
func TestBL621_UnattendedUpdateWithABrokenLockStillWritesTheFailedResult(t *testing.T) {
	rg := newRig(t)
	installOldForUser(t, rg)
	rg.sys.Lock = func() (func(), error) { return nil, errors.New("The system cannot find the path specified.") }
	rg.out.b.Reset()
	got := run(unattendedUpgradeArgs(t, rg), rg.env)
	if got != setup.OutcomePreflightFailed.ExitCode() {
		t.Fatalf("exit %d\n%s", got, rg.out)
	}
	r, ok := update.ReadApplyResult(filepath.Join(rg.dirs.LocalAppData, "Unravis", "update-result"))
	if !ok || r.Outcome != "failed" || r.From != "0.9.0" || r.To != "1.0.0" {
		t.Fatalf("no failed result for a run that failed on its own: %+v %v\n%s", r, ok, rg.out)
	}
	if strings.Contains(rg.out.String(), "Another Unravis setup is already running") {
		t.Errorf("the output blames another setup: %q", rg.out)
	}
}

// installOldForUser records Unravis 0.9.0 as installed for this user (the registry entry is all an upgrade reads to find it).
func installOldForUser(t *testing.T, rg *testRig) {
	t.Helper()
	loc := setup.DefaultLocation(setup.ScopeUser, rg.dirs)
	if err := rg.sys.Reg.CreateKey(setup.HKCU, setup.ARPKey, ""); err != nil {
		t.Fatal(err)
	}
	if err := rg.sys.Reg.SetString(setup.HKCU, setup.ARPKey, "InstallLocation", loc); err != nil {
		t.Fatal(err)
	}
	if err := rg.sys.Reg.SetString(setup.HKCU, setup.ARPKey, "DisplayVersion", "0.9.0"); err != nil {
		t.Fatal(err)
	}
}

// unattendedUpgradeArgs are the arguments the app passes for an automatic update to 1.0.0 (LaunchSilent), with this rig's setup file.
func unattendedUpgradeArgs(t *testing.T, rg *testRig) []string {
	t.Helper()
	exe, _ := rg.env.setupExe()
	data, err := os.ReadFile(filepath.Clean(exe)) // the rig's own setup file in a temp folder
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return []string{"--silent", "--upgrade", "--close-app", "--expect-sha256", hex.EncodeToString(sum[:]), "--expect-version", "1.0.0"}
}
