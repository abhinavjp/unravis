//go:build !windows

package blackbox

import "errors"

// The SQL virtual-account private ACL cannot be proved on another platform.
func SecureSQLCrashDir(string) error  { return errors.New("SQL crash storage requires Windows") }
func SecureSQLCrashFile(string) error { return errors.New("SQL crash storage requires Windows") }
