//go:build windows

package auditlog

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	lockExclusive     = 0x2 // LOCKFILE_EXCLUSIVE_LOCK
	lockFailImmediate = 0x1 // LOCKFILE_FAIL_IMMEDIATELY
	errLockViolation  = syscall.Errno(33)
	lockPoll          = 20 * time.Millisecond
)

// lockTimeout is how long osLock polls before it gives up with ErrLocked. A variable so that a test can shorten it.
var lockTimeout = 5 * time.Second

// osLock takes an exclusive LockFileEx lock on ops-audit.lock inside the folder, polling for up to lockTimeout. The folder ACL decides
// who can open that file: another account cannot wait on it or hold it, and there is no machine-wide named object to pre-create. The
// lock is held by the open handle, so two Logs in one process exclude each other too. The returned function releases it.
func osLock(dir string) (func(), error) {
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // fixed name in the fixed folder
	if err != nil {
		return nil, err
	}
	h := windows.Handle(f.Fd())
	deadline := time.Now().Add(lockTimeout)
	for {
		err = windows.LockFileEx(h, lockExclusive|lockFailImmediate, 0, 1, 0, new(windows.Overlapped))
		if err == nil {
			break
		}
		if !errors.Is(err, errLockViolation) {
			_ = f.Close()
			return nil, err
		}
		if !time.Now().Before(deadline) {
			_ = f.Close()
			return nil, ErrLocked
		}
		time.Sleep(lockPoll)
	}
	return func() {
		_ = windows.UnlockFileEx(h, 0, 1, 0, new(windows.Overlapped))
		_ = f.Close()
	}, nil
}
