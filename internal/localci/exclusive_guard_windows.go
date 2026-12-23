//go:build windows

package localci

import (
	"os"

	"golang.org/x/sys/windows"
)

// tryGuard takes the operating system's own lock on the file at path without waiting. The system frees it when the process ends, however
// it ends, so unlike the lock file it can never be left behind. ok is false when another process or goroutine has it.
func tryGuard(path string) (release func(), ok bool) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o640) //nolint:gosec // path is under the store
	if err != nil {
		return nil, false
	}
	h := windows.Handle(f.Fd())
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped)); err != nil {
		_ = f.Close()
		return nil, false
	}
	return func() {
		_ = windows.UnlockFileEx(h, 0, 1, 0, new(windows.Overlapped))
		_ = f.Close()
	}, true
}
