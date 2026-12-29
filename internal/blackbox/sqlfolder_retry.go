package blackbox

import (
	"errors"
	"syscall"
	"time"
)

// BL-1106: install-sql failed once on a clean machine at the data-folder step and passed on the next runs. A virus scanner holding a
// new folder, or Windows not yet resolving an account, clears within seconds, so only those answers are tried again. Every try runs
// the whole proof and write again: nothing is skipped or accepted that one try would have refused.
const sqlFolderTries = 4

// The Windows error numbers that can clear by themselves. The step only ever runs on Windows; the numbers are written out so that
// the rule can be tested everywhere.
const (
	winAccessDenied     syscall.Errno = 5
	winSharingViolation syscall.Errno = 32
	winLockViolation    syscall.Errno = 33
	winNoneMapped       syscall.Errno = 1332
)

// sqlFolderTransientStage names the stage for an error worth another try; ok is false for every other error.
func sqlFolderTransientStage(err error) (stage string, ok bool) {
	var n syscall.Errno
	if !errors.As(err, &n) {
		return "", false
	}
	switch n {
	case winAccessDenied:
		return "data-folder-denied", true
	case winSharingViolation, winLockViolation:
		return "data-folder-busy", true
	case winNoneMapped:
		return "data-folder-account", true
	}
	return "", false
}

// retrySQLFolder runs step until it succeeds, fails for a reason that will not clear, or has had its tries (waits: 0.5, 1 and 2 s).
func retrySQLFolder(sleep func(time.Duration), step func() error) error {
	wait := 500 * time.Millisecond
	for try := 1; ; try++ {
		err := step()
		if err == nil || try == sqlFolderTries {
			return err
		}
		if _, ok := sqlFolderTransientStage(err); !ok {
			return err
		}
		sleep(wait)
		wait *= 2
	}
}
