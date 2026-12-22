package bbredis

import (
	"errors"
	"net"
	"time"
)

// ErrUntrustedListener means the process that accepted this connection to the Redis port could not be confirmed as a
// Windows service or a process running under a service account (or the TCP table, the process or the service list could
// not be read). The password is then NOT sent: any user may open a port above 1024 on Windows, so a loopback address
// alone does not say who is on the other end.
var ErrUntrustedListener = errors.New("bbredis: the program on the Redis port is not trusted")

// ListenerCheck says whether the program that accepted this connection to 127.0.0.1:port may be given the password. It
// is a variable so tests run without Windows. On Windows it reads the owner of the server end of this very connection.
var ListenerCheck func(c *Client, port int) error = listenerTrusted

// trustDecision is the whole rule for one process: a service account token passes; otherwise the PID must be the process
// of an active Windows service. activeServicePIDs is only asked when the token did not decide, and a failure to list the
// services (err != nil) means not trusted. No image path, folder or session number counts.
func trustDecision(tokenIsServiceAccount bool, pid uint32, activeServicePIDs func() (map[uint32]bool, error)) bool {
	if tokenIsServiceAccount {
		return true
	}
	pids, err := activeServicePIDs()
	if err != nil {
		return false
	}
	return pids[pid]
}

// TLSPeerCheck is the listener-owner check of DialTLS: it runs on the plain TCP connection, before the TLS handshake, bounded
// by the time the dial began. It is a variable so tests run without Windows (and can prove that nothing is sent when it fails).
var TLSPeerCheck func(conn net.Conn, port int, dialStart time.Time) error = ConnTrustedSince
