// Package testcpu measures the CPU time of the running test process. A test that asks "does this cost too much work?" must
// not use the clock on the wall: on a busy machine the test waits for a core, and the wait counts as if it were work.
// For tests only.
package testcpu

import (
	"testing"
	"time"
)

// Of runs f and returns the CPU time (kernel and user) this process used meanwhile. It is process-wide, so no other work
// may run in the process at the same time (no t.Parallel). Windows counts in steps of about 16 ms.
func Of(t testing.TB, f func()) time.Duration {
	t.Helper()
	start := Process(t)
	f()
	return Process(t) - start
}
