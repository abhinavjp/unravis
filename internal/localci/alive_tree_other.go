//go:build !windows

package localci

import "time"

// processTreeAlive reports whether the process pid is still running. Off Windows an orphan is handed to init, so there is no parent
// link to follow: the holder alone decides.
func processTreeAlive(pid int, _ time.Time) bool { return processAlive(pid) }
