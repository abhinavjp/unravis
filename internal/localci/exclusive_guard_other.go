//go:build !windows

package localci

import (
	"os"
	"syscall"
)

// tryGuard takes the operating system's own lock on the file at path without waiting. The system frees it when the process ends, however
// it ends, so unlike the lock file it can never be left behind. ok is false when another process or goroutine has it.
func tryGuard(path string) (release func(), ok bool) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o640) //nolint:gosec // path is under the store
	if err != nil {
		return nil, false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	return func() { _ = f.Close() }, true
}
