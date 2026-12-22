//go:build windows

package setup

import (
	"runtime"
	"testing"

	"golang.org/x/sys/windows"
)

// BL-623: closeThreadWindows must not make a new callback per call. Windows allows a process only about 2000 callbacks
// (syscall.NewCallback panics past that), so 2500 calls would panic if each made its own. The thread asked about is this test's own
// locked thread, which owns no window, so nothing is closed and no window is ever shown.
func TestBL623CloseThreadWindowsManyTimesDoesNotRunOutOfCallbacks(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	tid := windows.GetCurrentThreadId()
	for i := 0; i < 2500; i++ {
		closeThreadWindows(tid)
	}
}
