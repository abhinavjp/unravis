//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package auditlog

// osLock does nothing here: on Windows the named mutex of internal/sealedfile is the cross-process lock.
func osLock(string) (func(), error) { return func() {}, nil }
