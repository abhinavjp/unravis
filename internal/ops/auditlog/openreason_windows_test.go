package auditlog

import (
	"fmt"
	"syscall"
	"testing"
)

func TestOpenReasonWindowsErrors(t *testing.T) {
	for n, want := range map[syscall.Errno]string{5: "access-denied", 1314: "access-denied", 32: "locked", 33: "locked", 39: "full", 112: "full"} {
		if got := OpenReason(fmt.Errorf("wrapped: %w", n)); got != want {
			t.Errorf("%d: %s, want %s", n, got, want)
		}
		if got := windowsReason(n); got != want { // the new code, not os.ErrPermission, makes the answer
			t.Errorf("windowsReason(%d) = %q, want %q", n, got, want)
		}
	}
}
