package server

import (
	"testing"

	"api-audit-explorer/internal/update"
)

// BL-621 S4: the probe is wired in production. An Updater from NewUpdater asks the update package whether a setup program it
// started is still running, so a slow setup is not taken for a lost one after launchedLimit and no second setup is started over it.
// (Not parallel: the count of running setups is the whole program's.)
func TestBL621_NewUpdaterWaitsForTheSetupProgramItStarted(t *testing.T) {
	lr := newLaunchRig(t)
	if lr.u.setupAlive == nil {
		t.Fatal("NewUpdater left the setup probe unwired")
	}
	if err := lr.u.Install(); err != nil {
		t.Fatal(err)
	}
	end := make(chan struct{})
	exited := update.WatchSetup(func() error { <-end; return nil }) // what launchSetup does with the process it started
	defer func() {
		select {
		case <-end:
		default:
			close(end)
		}
		<-exited
	}()
	lr.advance(3 * launchedLimit)
	wantInstallState(t, lr.status(t), "launched")
	lr.u.autoStep()
	if lr.applied.Load() != 1 {
		t.Fatalf("a second setup was started while the first ran: %d", lr.applied.Load())
	}
	close(end)
	<-exited
	wantInstallState(t, lr.status(t), "ready") // ended with no result: the time limit decides again
}
