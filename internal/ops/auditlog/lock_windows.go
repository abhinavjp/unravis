//go:build windows

package auditlog

import (
	"errors"
	"path/filepath"
	"runtime"
	"time"

	"golang.org/x/sys/windows"
)

const (
	lockExclusive = 0x2   // LOCKFILE_EXCLUSIVE_LOCK
	waitTimeout   = 0x102 // WAIT_TIMEOUT, the result of WaitForSingleObject when the time ran out
)

// lockTimeout is how long osLock waits before it gives up with ErrLocked. A variable so that a test can shorten it.
var lockTimeout = 5 * time.Second

// osLock takes an exclusive LockFileEx lock on ops-audit.lock inside the folder and waits for it for up to lockTimeout. The folder ACL
// decides who can open that file: another account cannot wait on it or hold it, and there is no machine-wide named object to pre-create.
// The lock is held by the open handle, so two Logs in one process exclude each other too. The returned function releases it.
//
// The wait is a queued request to the file system, not a poll. A poll that fails at once (LOCKFILE_FAIL_IMMEDIATELY every 20 ms) is unfair:
// a writer that appends in a loop frees and takes the lock again within microseconds, so the poller almost never sees it free and one
// writer could finish 200 appends in a row while the other waited the whole timeout and failed with ErrLocked (BL-1000). A queued request
// is granted in the order it was made, so a writer that asked first is served first. The handle is opened for overlapped I/O so that the
// request can be waited on with a timeout and then cancelled.
func osLock(dir string) (func(), error) {
	name, err := windows.UTF16PtrFromString(filepath.Join(dir, lockName))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil,
		windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, err
	}
	defer func() { _ = windows.CloseHandle(ev) }()
	// The kernel keeps the address of the OVERLAPPED while the request is pending and writes the result there. A Go stack can move, so the
	// struct must sit at a fixed heap address until the request has ended (every pending path below ends in GetOverlappedResult with wait).
	ol := &windows.Overlapped{HEvent: ev}
	var pin runtime.Pinner
	pin.Pin(ol)
	defer pin.Unpin()
	err = windows.LockFileEx(h, lockExclusive, 0, 1, 0, ol)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		err = waitForLock(h, ev, ol)
	}
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, err
	}
	return func() {
		_ = windows.UnlockFileEx(h, 0, 1, 0, new(windows.Overlapped))
		_ = windows.CloseHandle(h)
	}, nil
}

// waitForLock waits for the queued request to be granted, for at most lockTimeout. On a timeout it cancels the request; if the lock was
// granted in the instant before the cancel took effect, it counts as granted.
func waitForLock(h, ev windows.Handle, ol *windows.Overlapped) error {
	ms := uint32(lockTimeout / time.Millisecond) //nolint:gosec // G115: a few seconds, far below the 32-bit limit
	r, err := windows.WaitForSingleObject(ev, ms)
	if err != nil {
		_ = windows.CancelIoEx(h, ol)
		_, _ = finish(h, ol)
		return err
	}
	if r == waitTimeout {
		_ = windows.CancelIoEx(h, ol)
		if granted, _ := finish(h, ol); granted {
			return nil
		}
		return ErrLocked
	}
	if granted, err := finish(h, ol); !granted {
		return err
	}
	return nil
}

// finish collects the result of the request once the event is set or the request was cancelled (it waits for it to end).
func finish(h windows.Handle, ol *windows.Overlapped) (bool, error) {
	var n uint32
	err := windows.GetOverlappedResult(h, ol, &n, true)
	return err == nil, err
}
