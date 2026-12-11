package auditlog

import (
	"errors"
	"syscall"
)

// windowsReason maps the Windows errors that os.Open and CreateFile give on the audit folder and its lock file and that the portable
// checks do not see: a disk that is full (39, 112), a file another program holds open (32 sharing violation, 33 lock violation: a backup or
// an antivirus scan, so the same as a lock) and a missing right (5 access denied, 1314 privilege not held).
func windowsReason(err error) string {
	for _, n := range []struct {
		no     syscall.Errno
		reason string
	}{{39, "full"}, {112, "full"}, {32, "locked"}, {33, "locked"}, {5, "access-denied"}, {1314, "access-denied"}} {
		if errors.Is(err, n.no) {
			return n.reason
		}
	}
	return ""
}
