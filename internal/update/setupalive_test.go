package update

import (
	"testing"
	"time"
)

// BL-621 S4: a setup program this app started counts as running until its process ends, so the app does not give up on it (and
// start a second one that would only find the setup lock held) while it is still working.
func TestBL621_SetupRunningUntilTheStartedSetupEnds(t *testing.T) {
	if SetupRunning() {
		t.Fatal("running before anything was started")
	}
	end1, end2 := make(chan struct{}), make(chan struct{})
	exited1 := WatchSetup(func() error { <-end1; return nil })
	exited2 := WatchSetup(func() error { <-end2; return nil })
	if !SetupRunning() {
		t.Fatal("not running while two setups run")
	}
	close(end1)
	waitClosed(t, exited1)
	if !SetupRunning() {
		t.Fatal("not running while the second setup still runs")
	}
	close(end2)
	waitClosed(t, exited2)
	if SetupRunning() {
		t.Fatal("still running after both setups ended")
	}
}

func waitClosed(t *testing.T, c <-chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(10 * time.Second):
		t.Fatal("the watch did not end")
	}
}
