//go:build !windows

package auditlog

import "os"

// secureDir keeps the folder to its owner (mode 0700).
func secureDir(dir string) error { return os.Chmod(dir, 0o700) }
