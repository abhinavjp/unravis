package bbmongo

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// ErrUntrustedListener means the process that accepted this connection to the Mongo port could not be confirmed as a
// Windows service or a process running under a service account. The login is then never sent: any user may open a port
// above 1024 on Windows.
var ErrUntrustedListener = errors.New("bbmongo: the program on the Mongo port is not trusted")

// ListenerCheck says whether the program that accepted conn to this PC's Mongo port may be given the login. It is a
// variable so tests run without Windows; it is the same check the Redis collector uses, bounded by the time the dial began.
var ListenerCheck func(conn net.Conn, port int, dialStart time.Time) error = bbredis.ConnTrustedSince

// IsUntrusted says whether err came from an untrusted listener.
func IsUntrusted(err error) bool { return errors.Is(err, ErrUntrustedListener) }

// ctxDialer is the driver's dialer. It checks who accepted the connection before returning it: the driver sends nothing
// (no hello, no SCRAM start) until the dialer returns, so the login never reaches an untrusted program.
type ctxDialer struct {
	dial      func(context.Context, string, string) (net.Conn, error)
	pin       string
	pinIP     netip.Addr
	untrusted atomic.Bool // the last dial was refused; every other dial clears it. Server selection hides the dial error, so the client asks this for connection failures only
}

func newDialer() *ctxDialer {
	d := &net.Dialer{Timeout: connectTimeout}
	return &ctxDialer{dial: d.DialContext}
}

// DialContext dials IPv4 only and ignores the network the driver names. It dials a literal from the lookup
// used to classify the host. A remote login is confined to its single accepted endpoint.
func (c *ctxDialer) DialContext(ctx context.Context, _, address string) (net.Conn, error) {
	pinned := c.pin != ""
	if pinned && !strings.EqualFold(c.pin, address) {
		return c.refuse()
	}
	host, p, err := net.SplitHostPort(address)
	if err != nil {
		c.untrusted.Store(false)
		return nil, err
	}
	ips, own, local, err := machineTarget(ctx, host, pinned)
	if err != nil || (!pinned && !local) {
		return c.refuse()
	}
	var ip netip.Addr
	switch {
	case c.pinIP.IsValid():
		if !slices.Contains(ips, c.pinIP) || !pinnableIPv4(c.pinIP) {
			return c.refuse()
		}
		ip = c.pinIP
	case len(ips) == 0:
		c.untrusted.Store(false)
		return nil, ErrUnreachable
	default:
		ip = ips[0]
		if !pinnableIPv4(ip) {
			return c.refuse()
		}
	}
	start := time.Now()
	conn, err := c.dial(ctx, "tcp4", net.JoinHostPort(ip.String(), p))
	if err != nil {
		c.untrusted.Store(false)
		return nil, err
	}
	var port int
	if localV4(ip, own) {
		if port, err = strconv.Atoi(p); err == nil {
			err = ListenerCheck(conn, port, start)
		}
	}
	if err != nil {
		_ = conn.Close()
		return c.refuse()
	}
	c.untrusted.Store(false)
	return conn, nil
}

func (c *ctxDialer) refuse() (net.Conn, error) {
	c.untrusted.Store(true)
	return nil, ErrUntrustedListener
}
