//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package auditlog

import (
	"os"
	"syscall"
)

// osLock takes an exclusive advisory lock on the folder itself (no file is created, so a read-only folder can still be verified). On
// Windows the named mutex of internal/sealedfile does this work; off Windows that lock only covers one process, so this one covers
// the others.
func osLock(dir string) (func(), error) {
	f, err := os.Open(dir) //nolint:gosec // the folder is fixed, not chosen by a request
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
