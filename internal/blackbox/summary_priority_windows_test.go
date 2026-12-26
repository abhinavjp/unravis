//go:build windows

package blackbox

import "testing"

// M2: the summary pass takes the store's lock, so it must not run in background mode (where a busy server can leave the
// thread unscheduled while it holds the lock): one step below normal, and not the thread mode of runLowPriority.
func TestBL1009TheSummaryPassRunsOneStepBelowNormalNotInBackgroundMode(t *testing.T) {
	realSummaryRunner(t)
	done := make(chan struct{})
	var got int32
	var ok bool
	go func() {
		defer close(done)
		summaryRunner(func() { got, ok = currentThreadPriority() })
	}()
	<-done
	if !ok {
		t.Skip("GetThreadPriority gave no answer here")
	}
	if got != threadPriorityBelowNormal {
		t.Fatalf("thread priority of the summary pass = %d, want %d (below normal)", got, threadPriorityBelowNormal)
	}
}
