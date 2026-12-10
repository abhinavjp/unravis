package bbmongo

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync/atomic"

	"api-audit-explorer/internal/bbredis"
)

// ErrUntrustedListener means whatever listens on the Mongo port is not a program an administrator installed or a
// Windows service account. The login is then never sent: any user may open a port above 1024 on Windows.
var ErrUntrustedListener = errors.New("bbmongo: the program on the Mongo port is not trusted")

// ListenerCheck says whether the program that accepted conn to this PC's Mongo port may be given the login. It is a
// variable so tests run without Windows; it is the same check the Redis collector uses.
var ListenerCheck func(conn net.Conn, port int) error = bbredis.ConnTrusted

// IsUntrusted says whether err came from an untrusted listener.
func IsUntrusted(err error) bool { return errors.Is(err, ErrUntrustedListener) }

// ctxDialer is the driver's dialer. It checks who accepted the connection before returning it: the driver sends nothing
// (no hello, no SCRAM start) until the dialer returns, so the login never reaches an untrusted program.
type ctxDialer struct {
	d         net.Dialer
	untrusted atomic.Bool // the last dial was refused; every other dial clears it. Server selection hides the dial error, so the client asks this for connection failures only
}

func newDialer() *ctxDialer { return &ctxDialer{d: net.Dialer{Timeout: connectTimeout}} }

// DialContext dials IPv4 only and ignores the network the driver names. The host is checked as this machine's own and
// the first checked literal IP is dialled, so a name that changes between the check and the dial cannot redirect it.
func (c *ctxDialer) DialContext(ctx context.Context, _, address string) (net.Conn, error) {
	host, p, err := net.SplitHostPort(address)
	if err != nil {
		c.untrusted.Store(false)
		return nil, err
	}
	ips, ok := ThisMachine(ctx, host)
	if !ok {
		c.untrusted.Store(true) // the login is never sent: nothing was dialled
		return nil, fmt.Errorf("dial: %w", ErrUntrustedListener)
	}
	conn, err := c.d.DialContext(ctx, "tcp4", net.JoinHostPort(ips[0].String(), p))
	if err != nil {
		c.untrusted.Store(false)
		return nil, err
	}
	var port int
	if port, err = strconv.Atoi(p); err == nil {
		err = ListenerCheck(conn, port)
	}
	if err != nil {
		_ = conn.Close()
		c.untrusted.Store(true)
		return nil, fmt.Errorf("dial: %w", ErrUntrustedListener)
	}
	c.untrusted.Store(false)
	return conn, nil
}
