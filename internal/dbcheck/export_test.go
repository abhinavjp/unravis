package dbcheck

import (
	"net"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// tryClient sends one command through the same client CheckRedis uses.
func tryClient(conn net.Conn, args ...string) error {
	_, err := bbredis.NewClient(conn, 0).Do(args...)
	return err
}

// The fake servers are this test process, which the real Windows check refuses (BL-1520). A test that is about the check
// sets its own.
func init() {
	ListenerCheck = func(net.Conn, int, time.Time) error { return nil }
}
