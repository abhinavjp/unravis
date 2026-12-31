//go:build windows

package blackbox

import (
	"runtime"

	"golang.org/x/sys/windows"
)

// threadPriorityBelowNormal is THREAD_PRIORITY_BELOW_NORMAL.
const threadPriorityBelowNormal = -1

var procGetThreadPriority = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetThreadPriority")

// runBelowNormal runs f on a thread one step below normal priority. It is for work that takes the store's lock for a
// moment (the summary pass): at background priority (runLowPriority) a busy server can leave such a thread unscheduled
// while it holds the lock the sampler needs, and holding a Go P; one step below normal still yields to the server's work
// and is never starved. The goroutine is locked to its thread and never unlocks, so the priority cannot leak (as in
// runLowPriority).
func runBelowNormal(f func()) {
	runtime.LockOSThread()
	below := threadPriorityBelowNormal
	_, _, _ = procSetThreadPriority.Call(uintptr(windows.CurrentThread()), uintptr(below))
	f()
}

// currentThreadPriority is the priority of the calling thread (the caller holds the thread).
func currentThreadPriority() (int32, bool) {
	r, _, _ := procGetThreadPriority.Call(uintptr(windows.CurrentThread()))
	if r == 0x7fffffff { // THREAD_PRIORITY_ERROR_RETURN
		return 0, false
	}
	return int32(r), true //nolint:gosec // G115: a thread priority is a small signed number in the low 32 bits
}
