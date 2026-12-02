//go:build !windows

package bbredis

import "net"

// The recorder runs on Windows. Elsewhere (developer machines, tests) there is no service account to check, so
// nothing is refused here.
func listenerTrusted(*Client, int) error { return nil }

// ConnTrusted is the same: nothing is refused off Windows.
func ConnTrusted(net.Conn, int) error { return nil }
