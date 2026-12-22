//go:build windows

package setup

import (
	"runtime"
	"testing"

	"golang.org/x/sys/windows"
)

// BL-623 smoke check, not a regression test: many closeThreadWindows calls stay fine. The old code did not fail this either (its
// callback captured nothing, so the runtime reused one slot); the test keeps the package-level callback honest if it ever changes.
// The Go runtime allows 2000 callbacks per process, hence 2500 calls. The thread asked about is this test's own locked thread,
// which owns no window, so nothing is closed and no window is ever shown.
func TestBL623CloseThreadWindowsManyCallsStayFine(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tid := windows.GetCurrentThreadId()
	for i := 0; i < 2500; i++ {
		closeThreadWindows(tid)
	}
}
