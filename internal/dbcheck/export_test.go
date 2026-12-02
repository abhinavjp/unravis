package dbcheck

import (
	"net"

	"api-audit-explorer/internal/bbredis"
)

// tryClient sends one command through the same client CheckRedis uses.
func tryClient(conn net.Conn, args ...string) error {
	_, err := bbredis.NewClient(conn, 0).Do(args...)
	return err
}
