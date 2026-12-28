package testcpu

import (
	"testing"
	"time"
)

// Waiting is not work, and work is seen.
func TestOfCountsWorkNotWaiting(t *testing.T) {
	const wait = 400 * time.Millisecond
	if got := Of(t, func() { time.Sleep(wait) }); got > wait/2 {
		t.Errorf("a wait of %v was counted as %v of work", wait, got)
	}
	// Works until the count has risen, however long this process waits for a core. A count that never rises ends at the test timeout.
	if got := Of(t, func() {
		for from := Process(t); Process(t) == from; {
		}
	}); got <= 0 {
		t.Errorf("work was counted as %v", got)
	}
}
