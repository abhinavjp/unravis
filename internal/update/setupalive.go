package update

import (
	"errors"
	"sync"
	"time"
)

// setupRunningLimit is the longest a started setup program counts as running (BL-621). A silent apply takes well under a minute, the
// setup program's own waits are minutes (10 for the app to quit, 5 for the administrator prompt), and the app gives a launch 20
// minutes; past this a process that has still not ended is taken as hung, so the app's own time limit can end the wait for it.
const setupRunningLimit = 2 * time.Hour

// setupClock is the clock of the count; a test moves it.
var setupClock = time.Now

var (
	setupsMu      sync.Mutex
	setupsStarted = map[uint64]time.Time{} // the counted setup programs that have not ended yet, by watch, with their start
	setupsNext    uint64
)

// WatchSetup follows a setup program this app started; wait is its process's Wait. SetupRunning counts it until wait returns (or
// setupRunningLimit passes), and the returned channel closes when wait returns (after it was counted out).
func WatchSetup(wait func() error) <-chan struct{} { return watchSetup(wait, true) }

// watchSetup is WatchSetup, counting the setup program only when count is set.
func watchSetup(wait func() error, count bool) <-chan struct{} {
	exited := make(chan struct{})
	var id uint64
	if count {
		setupsMu.Lock()
		setupsNext++
		id = setupsNext
		setupsStarted[id] = setupClock()
		setupsMu.Unlock()
	}
	go func() {
		defer close(exited)
		_ = wait()
		if count {
			setupsMu.Lock()
			delete(setupsStarted, id)
			setupsMu.Unlock()
		}
	}()
	return exited
}

// SetupRunning says whether the silent apply this app started (LaunchSilent, LaunchSilentReopen: what the updater's "launched" state
// waits on) is still running (BL-621). A windowed setup or a rollback is not counted. It knows only this run's own launches: after the
// app was restarted it says false, and the time limit alone decides. A process older than setupRunningLimit no longer counts.
func SetupRunning() bool {
	setupsMu.Lock()
	defer setupsMu.Unlock()
	now := setupClock()
	for _, at := range setupsStarted {
		if now.Sub(at) < setupRunningLimit {
			return true
		}
	}
	return false
}

// errClosedRightAway is a setup program that ended within the launch grace.
var errClosedRightAway = errors.New("the setup program closed right away; its log is in the setup-logs folder under Unravis in your local app data")

// awaitStart is what launchSetup does once the setup process has started; wait is its Wait. The setup has no console, so if it
// refuses to run (its own file or version check) nobody would see why: a setup still running after grace is up, one that stopped
// sooner is reported. count says the process is the silent apply SetupRunning reports on.
func awaitStart(wait func() error, count bool, grace time.Duration) error {
	exited := watchSetup(wait, count)
	select {
	case <-exited:
		return errClosedRightAway
	case <-time.After(grace):
		return nil
	}
}
