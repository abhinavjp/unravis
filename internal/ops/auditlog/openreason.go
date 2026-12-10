package auditlog

import (
	"errors"
	"os"
)

// OpenReason classifies an open error without revealing its details.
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
	case errors.Is(err, os.ErrPermission) || windowsAccessDenied(err):
		return "access-denied"
	case errors.Is(err, os.ErrNotExist):
		return "missing"
	default:
		return "other"
	}
}
