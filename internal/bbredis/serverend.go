package bbredis

import (
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"time"
)

// The server end of THIS connection (SWP-1126-2). A listener check alone is not enough: a local program can bind a more
// specific address on the Redis port, accept the recorder's connection and close its listener, and the table then shows
// only the real, trusted Redis listening. So the check reads the TCP table (both families), finds the row whose local
// end is the server address and port of this connection and whose remote end is this connection's own address and port,
// and asks the SWP-1126-1 rule about that row's owner. No row, an unreadable table or any untrusted owner: nothing is sent.
// The decision lives here, without Windows calls, so it is tested on every OS with a fake table in the real layout.

// tcpConnRow is one row of the TCP table with its owner. IPv4-mapped IPv6 addresses are stored unmapped, so the server
// end of an IPv4 connection accepted by a dual-stack socket (a row in the IPv6 table) is matched too.
type tcpConnRow struct {
	State         uint32
	Local, Remote netip.AddrPort
	PID           uint32
}

const (
	tcpStateListen      = 2  // MIB_TCP_STATE_LISTEN
	tcpStateEstablished = 5  // MIB_TCP_STATE_ESTAB
	tcpRow4Size         = 24 // MIB_TCPROW_OWNER_PID: state, local addr, local port, remote addr, remote port, pid
	tcpRow6Size         = 56 // MIB_TCP6ROW_OWNER_PID: local addr[16], scope, port, remote addr[16], scope, port, state, pid
	tcpTableMaxBytes    = 32 << 20
)

// errTCPTable means the table could not be read or does not hold the rows it claims. The caller trusts nothing.
var errTCPTable = errors.New("bbredis: the TCP table could not be read")

// tablePort reads a port as the table stores it: network byte order in the low two bytes of a DWORD.
func tablePort(b []byte) uint16 { return uint16(b[0])<<8 | uint16(b[1]) }

// tableRows checks the row count against the buffer and returns it.
func tableRows(buf []byte, rowSize int) (int, error) {
	if len(buf) < 4 {
		return 0, errTCPTable
	}
	n := uint64(binary.LittleEndian.Uint32(buf))
	if 4+n*uint64(rowSize) > uint64(len(buf)) { //nolint:gosec // rowSize is one of the two constants above
		return 0, errTCPTable
	}
	return int(n), nil //nolint:gosec // n fits: it is bounded by len(buf) just above
}

// rowsOfTable4 reads a MIB_TCPTABLE_OWNER_PID buffer.
func rowsOfTable4(buf []byte) ([]tcpConnRow, error) {
	n, err := tableRows(buf, tcpRow4Size)
	if err != nil {
		return nil, err
	}
	rows := make([]tcpConnRow, 0, n)
	for i := 0; i < n; i++ {
		var b [tcpRow4Size]byte
		copy(b[:], buf[4+i*tcpRow4Size:])
		rows = append(rows, tcpConnRow{
			State:  binary.LittleEndian.Uint32(b[0:4]),
			Local:  netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[4:8])), tablePort(b[8:12])),
			Remote: netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[12:16])), tablePort(b[16:20])),
			PID:    binary.LittleEndian.Uint32(b[20:24]),
		})
	}
	return rows, nil
}

// rowsOfTable6 reads a MIB_TCP6TABLE_OWNER_PID buffer. The scope ids are not compared: ignoring them can only make more
// rows match, and every matching row must pass.
func rowsOfTable6(buf []byte) ([]tcpConnRow, error) {
	n, err := tableRows(buf, tcpRow6Size)
	if err != nil {
		return nil, err
	}
	rows := make([]tcpConnRow, 0, n)
	for i := 0; i < n; i++ {
		var b [tcpRow6Size]byte
		copy(b[:], buf[4+i*tcpRow6Size:])
		rows = append(rows, tcpConnRow{
			Local:  netip.AddrPortFrom(netip.AddrFrom16([16]byte(b[0:16])).Unmap(), tablePort(b[20:24])),
			Remote: netip.AddrPortFrom(netip.AddrFrom16([16]byte(b[24:40])).Unmap(), tablePort(b[44:48])),
			State:  binary.LittleEndian.Uint32(b[48:52]),
			PID:    binary.LittleEndian.Uint32(b[52:56]),
		})
	}
	return rows, nil
}

// serverEndPIDs returns the owners of every established row whose local end is server and whose remote end is client:
// the socket that accepted this connection. Our own client-end row (local = client) never matches.
func serverEndPIDs(rows []tcpConnRow, server, client netip.AddrPort) []uint32 {
	var pids []uint32
	for _, r := range rows {
		if r.State == tcpStateEstablished && r.Local == server && r.Remote == client {
			pids = append(pids, r.PID)
		}
	}
	return pids
}

// connEnds reads both ends of a TCP connection, unmapped.
func connEnds(conn net.Conn) (server, client netip.AddrPort, ok bool) {
	if conn == nil {
		return server, client, false
	}
	la, lok := conn.LocalAddr().(*net.TCPAddr)
	ra, rok := conn.RemoteAddr().(*net.TCPAddr)
	if !lok || !rok || la == nil || ra == nil {
		return server, client, false
	}
	c, s := la.AddrPort(), ra.AddrPort()
	client = netip.AddrPortFrom(c.Addr().Unmap(), c.Port())
	server = netip.AddrPortFrom(s.Addr().Unmap(), s.Port())
	return server, client, client.Addr().IsValid() && server.Addr().IsValid()
}

// connTrustedBy is the whole check with its two seams: rows reads the TCP table (both families) and trusted is the
// SWP-1126-1 rule for one process, which must also have started before notAfter (the connection could not have been
// accepted by a process that did not exist yet: a stale, reused PID is refused).
func connTrustedBy(conn net.Conn, port int, notAfter time.Time, rows func() ([]tcpConnRow, error), trusted func(pid uint32, notAfter time.Time) bool) error {
	server, client, ok := connEnds(conn)
	if !ok || int(server.Port()) != port {
		return ErrUntrustedListener
	}
	table, err := rows()
	if err != nil {
		return ErrUntrustedListener // the table could not be read: send nothing
	}
	pids := serverEndPIDs(table, server, client)
	if len(pids) == 0 {
		return ErrUntrustedListener // no row for the server end of this connection
	}
	for _, pid := range pids {
		if !trusted(pid, notAfter) {
			return ErrUntrustedListener
		}
	}
	return nil
}

// redisConnTrustedBy is the Redis door (the check before AUTH in connect and set-redis-password): the client's server
// address must be loopback, as Dial and DialTLS make it, and the owner must have started before the dial.
func redisConnTrustedBy(c *Client, port int, rows func() ([]tcpConnRow, error), trusted func(uint32, time.Time) bool) error {
	if c == nil || c.conn == nil {
		return ErrUntrustedListener
	}
	server, _, ok := connEnds(c.conn)
	if !ok || !server.Addr().IsLoopback() {
		return ErrUntrustedListener
	}
	notAfter := c.dialed
	if notAfter.IsZero() {
		notAfter = time.Now()
	}
	return connTrustedBy(c.conn, port, notAfter, rows, trusted)
}

// ownerDecision is the SWP-1126-1 rule (trustDecision) for a process whose handle is held open, so its PID cannot be
// reused meanwhile: it must still be running and must have started before notAfter (the start of the dial).
func ownerDecision(created time.Time, running bool, notAfter time.Time, tokenIsServiceAccount bool, pid uint32, activeServicePIDs func() (map[uint32]bool, error)) bool {
	if !running || created.IsZero() || !created.Before(notAfter) {
		return false
	}
	return trustDecision(tokenIsServiceAccount, pid, activeServicePIDs)
}
