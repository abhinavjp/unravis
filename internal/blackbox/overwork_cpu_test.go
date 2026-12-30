package blackbox

import (
	"runtime"
	"testing"
)

// The over-budget line names the garbage collector time, which no phase of a round counts (BL-1676).
func TestGCCPUMoves(t *testing.T) {
	before := gcCPU()
	for range 3 {
		runtime.GC()
	}
	if got := gcCPU(); got <= before {
		t.Fatalf("gcCPU did not move: %v then %v", before, got)
	}
}
