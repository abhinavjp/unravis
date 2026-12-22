package update

import "sync/atomic"

// setupsRunning counts the setup programs this app started that have not ended yet.
var setupsRunning atomic.Int64

// WatchSetup follows a setup program this app started; wait is its process's Wait. SetupRunning is true until wait returns, and the
// returned channel closes then (after the count went down).
func WatchSetup(wait func() error) <-chan struct{} {
	exited := make(chan struct{})
	setupsRunning.Add(1)
	go func() {
		defer close(exited)
		defer setupsRunning.Add(-1)
		_ = wait()
	}()
	return exited
}

// SetupRunning says whether a setup program this app started is still running (BL-621). It knows only this run's own launches: after
// the app was restarted it says false, and the time limit alone decides.
func SetupRunning() bool { return setupsRunning.Load() > 0 }
