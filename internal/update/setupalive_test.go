package update

import (
	"strings"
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

// BL-621 review: launchSetup hands the started process to awaitStart. The silent apply the updater's "launched" state waits on counts
// as running until it ends; a windowed setup or a rollback (nobody waits on those with a time limit) is not counted. A setup that ends
// within the grace is reported as closed right away and leaves nothing counted.
func TestBL621_LaunchCountsOnlyTheSilentApplyItStarted(t *testing.T) {
	windowEnd := make(chan struct{})
	if err := awaitStart(func() error { <-windowEnd; return nil }, false, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if SetupRunning() {
		t.Fatal("a windowed setup or a rollback counts as the silent apply")
	}
	close(windowEnd)

	end, done := make(chan struct{}), make(chan struct{})
	if err := awaitStart(func() error { <-end; defer close(done); return nil }, true, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if !SetupRunning() {
		t.Fatal("the silent apply that is still running is not counted")
	}
	close(end)
	waitClosed(t, done)
	waitNotRunning(t)

	if err := awaitStart(func() error { return nil }, true, 10*time.Second); err == nil || !strings.Contains(err.Error(), "closed right away") {
		t.Fatalf("a setup that ended at once: %v", err)
	}
	if SetupRunning() {
		t.Fatal("a setup that ended at once still counts")
	}
}

// BL-621 review: a setup process that never ends (hung, or a handle that never signals) does not hold the app in "launched" for good.
// After setupRunningLimit it no longer counts, and the app's own time limit can end the wait.
func TestBL621_SetupRunningEndsAfterTheHardLimit(t *testing.T) {
	now := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	old := setupClock
	setupClock = func() time.Time { return now }
	defer func() { setupClock = old }()
	if setupRunningLimit < 2*time.Hour {
		t.Fatalf("setupRunningLimit %v is shorter than the setup program's own waits allow", setupRunningLimit)
	}
	end := make(chan struct{})
	exited := WatchSetup(func() error { <-end; return nil })
	defer func() { close(end); waitClosed(t, exited) }()
	now = now.Add(setupRunningLimit - time.Minute)
	if !SetupRunning() {
		t.Fatal("not running before the limit")
	}
	now = now.Add(time.Minute)
	if SetupRunning() {
		t.Fatal("still running at the limit")
	}
}

// waitNotRunning waits for the count to go down: awaitStart's own wait returns before the watch has counted the setup out.
func waitNotRunning(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for SetupRunning() {
		if time.Now().After(deadline) {
			t.Fatal("still running after the setup ended")
		}
		time.Sleep(time.Millisecond)
	}
}
