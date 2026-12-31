package blackbox

import (
	"runtime"
	"testing"
	"time"
)

var gcSink [][]byte // gives the collector something to do

// The over-budget line names the garbage collector time, which no phase of a round counts (BL-1676).
func TestGCCPUMoves(t *testing.T) {
	before := gcCPU()
	// One collection of a small heap can take less than the clock of a fast machine can see (Windows), so collect
	// until the figure moves. The minute is only a hang guard.
	for end := time.Now().Add(time.Minute); gcCPU() <= before; {
		if time.Now().After(end) {
			t.Fatalf("gcCPU did not move: %v then %v", before, gcCPU())
		}
		gcSink = make([][]byte, 1<<16)
		for i := range gcSink {
			gcSink[i] = make([]byte, 64)
		}
		runtime.GC()
	}
	gcSink = nil
}
