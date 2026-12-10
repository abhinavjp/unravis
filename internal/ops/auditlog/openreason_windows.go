package auditlog

import (
	"errors"
	"syscall"
)

func windowsAccessDenied(err error) bool {
	return errors.Is(err, syscall.Errno(5)) || errors.Is(err, syscall.Errno(1314))
}
