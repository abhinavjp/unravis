package setup

import "testing"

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
