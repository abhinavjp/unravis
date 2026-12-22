package setup

import (
	"errors"
	"strings"
	"testing"
)

// BL-621 S3: a run that found the one-setup-at-a-time lock held says so in Result.Busy, so the unattended update can tell "another
// setup is working on this install" from a run of its own that failed. Both places that take the lock set it.
func TestBL621_ExecuteMarksALostLockBusy(t *testing.T) {
	e := newEnv(t, "1.0.0")
	release, err := e.sys.Lock()
	if err != nil {
		t.Fatal(err)
	}
	before := e.f.Snapshot()
	res := e.run(OpInstall, e.userOpts(), UninstallOptions{})
	release()
	if res.Outcome != OutcomePreflightFailed || !res.Busy {
		t.Fatalf("lock held: %+v", res)
	}
	if e.f.Snapshot() != before {
		t.Fatal("a run that lost the lock changed the PC")
	}
	if res := e.run(OpInstall, e.userOpts(), UninstallOptions{}); res.Outcome != OutcomeDone || res.Busy {
		t.Fatalf("lock free: %+v", res)
	}
}

func TestBL621_PerformMarksTheOtherSetupPreflightBusy(t *testing.T) {
	// Busy needs the other setup to be the only failed check; off Windows the program folder has no drive letter, so "disk-app"
	// fails too (TestBL621_OtherSetupRunningOnlyWhenItIsTheOnlyFailedCheck covers the rule everywhere).
	requireWindows(t, "preflight finds the drive of the program folder by its drive letter")
	e := newEnv(t, "1.0.0")
	release, err := e.sys.Lock()
	if err != nil {
		t.Fatal(err)
	}
	res := e.r.Perform(t0ctx(), WorkRequest{Op: OpInstall, Options: e.userOpts()})
	release()
	if res.Outcome != OutcomePreflightFailed || !res.Busy {
		t.Fatalf("lock held: %+v", res)
	}
	// A preflight that stops for any other reason is this run's own failure, not a busy one.
	e.r.Payload = nil
	if res := e.r.Perform(t0ctx(), WorkRequest{Op: OpInstall, Options: e.userOpts()}); res.Outcome != OutcomePreflightFailed || res.Busy {
		t.Fatalf("no payload: %+v", res)
	}
}

// BL-621 review: only ErrAlreadyRunning means another setup holds the lock. Any other lock error (on Windows, CreateMutex can fail for
// its own reasons) is this run's own failure: not Busy, so the unattended update still leaves its failed note, and preflight does not
// call it "another setup is running".
func TestBL621_ALockErrorThatIsNotAnotherSetupIsNotBusy(t *testing.T) {
	e := newEnv(t, "1.0.0")
	e.sys.Lock = func() (func(), error) { return nil, errors.New("The system cannot find the path specified.") }
	before := e.f.Snapshot()
	res := e.run(OpInstall, e.userOpts(), UninstallOptions{})
	if res.Outcome != OutcomePreflightFailed || res.Busy {
		t.Fatalf("Execute: %+v", res)
	}
	if strings.Contains(res.Message, "Another Unravis setup") {
		t.Errorf("Execute says another setup runs: %q", res.Message)
	}
	if e.f.Snapshot() != before {
		t.Fatal("a run that could not take the lock changed the PC")
	}
	res = e.r.Perform(t0ctx(), WorkRequest{Op: OpInstall, Options: e.userOpts()})
	if res.Outcome != OutcomePreflightFailed || res.Busy {
		t.Fatalf("Perform: %+v", res)
	}
	var lockCheck *Check
	for i, c := range res.Checks {
		if c.ID == "other-setup" && c.Status == CheckFailed {
			t.Errorf("preflight says another setup runs: %+v", c)
		}
		if c.ID == "setup-lock" {
			lockCheck = &res.Checks[i]
		}
	}
	if lockCheck == nil || lockCheck.Status != CheckFailed {
		t.Fatalf("no failed setup-lock check: %+v", res.Checks)
	}
}

// BL-621 review: Busy means the other setup is the one reason this run stopped. When preflight also found something of this run's
// own to fix, the run failed for itself as well, and that failure is reported (not Busy).
func TestBL621_PerformIsBusyOnlyWhenTheOtherSetupIsTheOnlyFailedCheck(t *testing.T) {
	e := newEnv(t, "1.0.0")
	release, err := e.sys.Lock()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	e.r.Payload = nil // a second failed check: "payload"
	res := e.r.Perform(t0ctx(), WorkRequest{Op: OpInstall, Options: e.userOpts()})
	if res.Outcome != OutcomePreflightFailed || res.Busy {
		t.Fatalf("other setup and no payload: %+v", res)
	}
	if !hasFailed(res.Checks, "other-setup") {
		t.Fatalf("the other-setup check did not fail: %+v", res.Checks)
	}
}

func hasFailed(checks []Check, id string) bool {
	for _, c := range checks {
		if c.ID == id && c.Status == CheckFailed {
			return true
		}
	}
	return false
}

func TestBL621_OtherSetupRunningOnlyWhenItIsTheOnlyFailedCheck(t *testing.T) {
	other := Check{ID: "other-setup", Status: CheckFailed}
	for _, tc := range []struct {
		name   string
		checks []Check
		want   bool
	}{
		{"only the other setup", []Check{{ID: "windows", Status: CheckReady}, other, {ID: "browser", Status: CheckPartly}}, true},
		{"the other setup and a full disk", []Check{other, {ID: "disk-app", Status: CheckFailed}}, false},
		{"a full disk first", []Check{{ID: "disk-app", Status: CheckFailed}, other}, false},
		{"the lock could not be taken", []Check{{ID: "setup-lock", Status: CheckFailed}}, false},
		{"nothing failed", []Check{{ID: "other-setup", Status: CheckReady}}, false},
	} {
		if got := otherSetupRunning(tc.checks); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
