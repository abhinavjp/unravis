//go:build !windows

package bbredis

import (
	"net"
	"time"
)

// The recorder runs on Windows. Elsewhere (developer machines, tests) there is no service account to check, so
// nothing is refused here.
func listenerTrusted(*Client, int) error { return nil }

// ConnTrustedSince is the same: nothing is refused off Windows.
func ConnTrustedSince(net.Conn, int, time.Time) error { return nil }

// ConnTrustedSinceNoAdmin is the same too (BL-1520).
func ConnTrustedSinceNoAdmin(net.Conn, int, time.Time) error { return nil }
