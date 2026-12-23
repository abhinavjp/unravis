//go:build !windows

package localci

import "time"

// processTreeAlive reports whether the process pid is still running. Off Windows an orphan is handed to init, so there is no parent
// link to follow: the holder alone decides.
func processTreeAlive(pid int, _ time.Time) bool { return processAlive(pid) }

// processStartTime is not looked up off Windows, so a reused id counts as the holder, the cautious answer.
func processStartTime(int) (time.Time, bool) { return time.Time{}, false }
