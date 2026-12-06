//go:build !windows && !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package auditlog

// osLock does nothing here: a platform with neither LockFileEx nor flock has no cross-process lock (the product targets Windows).
func osLock(string) (func(), error) { return func() {}, nil }
