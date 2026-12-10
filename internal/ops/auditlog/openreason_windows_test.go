package auditlog

import (
	"fmt"
	"syscall"
	"testing"
)

func TestOpenReasonWindowsAccess(t *testing.T) {
	for _, n := range []syscall.Errno{5, 1314} {
		if got := OpenReason(fmt.Errorf("wrapped: %w", n)); got != "access-denied" {
			t.Errorf("%d: %s", n, got)
		}
	}
}
