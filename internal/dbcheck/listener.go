package dbcheck

import (
	"net"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// Any user of a Windows PC may open a port above 1024, so a Redis address on this PC does not say who answers. Before a
// password goes there the owner of the server end of the connection is proved (BL-1520), with the recorder's own rule
// and without administrator rights. A server elsewhere keeps the rules it had.

// ListenerCheck says whether the program that accepted conn may be given the password. It is a variable so tests run
// without Windows. Off Windows nothing is refused.
var ListenerCheck func(conn net.Conn, port int, dialStart time.Time) error = bbredis.ConnTrustedSinceNoAdmin

// ownerNotProvedPlain is the fixed sentence of the refusal, in the words of the recorder's "not-trusted" state.
const ownerNotProvedPlain = "Unravis could not confirm that the program on the Redis port is a Windows service on this machine, so it sent no password to it."

// ownAddrs lists this PC's interface addresses; a test fakes it.
var ownAddrs = net.InterfaceAddrs

// onThisPC says whether addr is this PC: loopback or one of its own addresses. What cannot be judged counts as this PC,
// so the owner check runs rather than being skipped.
func onThisPC(addr net.Addr) bool {
	a, ok := addr.(*net.TCPAddr)
	if !ok || a == nil || a.IP.IsLoopback() {
		return true
	}
	addrs, err := ownAddrs()
	if err != nil {
		return true
	}
	for _, own := range addrs {
		if n, ok := own.(*net.IPNet); ok && n.IP.Equal(a.IP) {
			return true
		}
		if n, ok := own.(*net.IPAddr); ok && n.IP.Equal(a.IP) {
			return true
		}
	}
	return false
}

// mayReceivePassword is the gate before AUTH.
func mayReceivePassword(conn net.Conn, port int, dialStart time.Time) bool {
	return !onThisPC(conn.RemoteAddr()) || ListenerCheck(conn, port, dialStart) == nil
}
