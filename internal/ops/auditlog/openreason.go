package auditlog

import (
	"errors"
	"os"
	"syscall"
)

// OpenReason classifies an open error without revealing its details. The order matters: a sentinel of this package wins over a bare OS
// error, because the sentinel says what the log itself found (a lock, a full folder, a broken chain).
func OpenReason(err error) string {
	switch {
	case errors.Is(err, ErrLocked):
		return "locked"
	case errors.Is(err, ErrFull):
		return "full"
	case errors.Is(err, ErrChainBroken):
		return "chain-broken"
	case errors.Is(err, ErrNoAudit):
		return "unavailable"
	}
	if r := windowsReason(err); r != "" {
		return r
	}
	switch {
	case errors.Is(err, syscall.ENOSPC):
		return "full"
	case errors.Is(err, os.ErrPermission):
		return "access-denied"
	case errors.Is(err, os.ErrNotExist):
		return "missing"
	}
	return "other"
}
