//go:build !windows

package main

import "time"

// userIdleFor is 0 here: there is no tray to slow down.
func userIdleFor() time.Duration { return 0 }
