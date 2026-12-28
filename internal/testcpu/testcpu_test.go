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
	n := 0
	worked := Of(t, func() {
		for from := time.Now(); time.Since(from) < wait || Process(t) == 0; {
			n++
		}
	})
	if worked <= 0 {
		t.Errorf("%d rounds of work were counted as %v", n, worked)
	}
}
