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
// Windows names the process that CREATED a socket, and a socket handed to a child process keeps that PID after its creator
// exits, so the PID can be stale and reused. The table is read with its socket creation time (TCP_TABLE_OWNER_MODULE_ALL,
// liCreateTimestamp) and the owner must be at least as old as the socket and older than the dial.
// The decision lives here, without Windows calls, so it is tested on every OS with a fake table in the real layout.

// tcpConnRow is one row of the TCP table with its owner. IPv4-mapped IPv6 addresses are stored unmapped, so the server
// end of an IPv4 connection accepted by a dual-stack socket (a row in the IPv6 table) is matched too.
type tcpConnRow struct {
	State         uint32
	Local, Remote netip.AddrPort
	PID           uint32
	Created       uint64 // liCreateTimestamp: when the socket was created, FILETIME units (100 ns since 1601 UTC); 0 = unknown
}

const (
	tcpStateListen      = 2 // MIB_TCP_STATE_LISTEN
	tcpStateEstablished = 5 // MIB_TCP_STATE_ESTAB
	// MIB_TCPTABLE_OWNER_MODULE / MIB_TCP6TABLE_OWNER_MODULE: dwNumEntries, then the rows. A row holds a LARGE_INTEGER and
	// ULONGLONGs, so it is 8-byte aligned and the first row starts at offset 8 (4 bytes of padding after the count).
	tcpTableHeader = 8
	// MIB_TCPROW_OWNER_MODULE: dwState 0, dwLocalAddr 4, dwLocalPort 8, dwRemoteAddr 12, dwRemotePort 16, dwOwningPid 20,
	// liCreateTimestamp 24, OwningModuleInfo[16] (ULONGLONG) 32..160.
	tcpRow4Size = 160
	// MIB_TCP6ROW_OWNER_MODULE: ucLocalAddr[16] 0, dwLocalScopeId 16, dwLocalPort 20, ucRemoteAddr[16] 24, dwRemoteScopeId 40,
	// dwRemotePort 44, dwState 48, dwOwningPid 52, liCreateTimestamp 56, OwningModuleInfo[16] (ULONGLONG) 64..192.
	tcpRow6Size      = 192
	tcpTableMaxBytes = 32 << 20
)

// errTCPTable means the table could not be read or does not hold the rows it claims. The caller trusts nothing.
var errTCPTable = errors.New("bbredis: the TCP table could not be read")

// tablePort reads a port as the table stores it: network byte order in the low two bytes of a DWORD. The upper two bytes
// are not part of the port and are ignored (Windows does not promise they are zero).
func tablePort(b []byte) uint16 { return uint16(b[0])<<8 | uint16(b[1]) }

// tableRows checks the row count against the buffer and returns it.
func tableRows(buf []byte, rowSize int) (int, error) {
	if len(buf) < tcpTableHeader {
		return 0, errTCPTable
	}
	n := uint64(binary.LittleEndian.Uint32(buf))
	if tcpTableHeader+n*uint64(rowSize) > uint64(len(buf)) { //nolint:gosec // rowSize is one of the two constants above
		return 0, errTCPTable
	}
	return int(n), nil //nolint:gosec // n fits: it is bounded by len(buf) just above
}

// rowsOfTable4 reads a MIB_TCPTABLE_OWNER_MODULE buffer.
func rowsOfTable4(buf []byte) ([]tcpConnRow, error) {
	n, err := tableRows(buf, tcpRow4Size)
	if err != nil {
		return nil, err
	}
	rows := make([]tcpConnRow, 0, n)
	for i := 0; i < n; i++ {
		var b [tcpRow4Size]byte
		copy(b[:], buf[tcpTableHeader+i*tcpRow4Size:])
		rows = append(rows, tcpConnRow{
			State:   binary.LittleEndian.Uint32(b[0:4]),
			Local:   netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[4:8])), tablePort(b[8:12])),
			Remote:  netip.AddrPortFrom(netip.AddrFrom4([4]byte(b[12:16])), tablePort(b[16:20])),
			PID:     binary.LittleEndian.Uint32(b[20:24]),
			Created: binary.LittleEndian.Uint64(b[24:32]),
		})
	}
	return rows, nil
}

// rowsOfTable6 reads a MIB_TCP6TABLE_OWNER_MODULE buffer. The scope ids are not compared: ignoring them can only make more
// rows match, and every matching row must pass.
func rowsOfTable6(buf []byte) ([]tcpConnRow, error) {
	n, err := tableRows(buf, tcpRow6Size)
	if err != nil {
		return nil, err
	}
	rows := make([]tcpConnRow, 0, n)
	for i := 0; i < n; i++ {
		var b [tcpRow6Size]byte
		copy(b[:], buf[tcpTableHeader+i*tcpRow6Size:])
		rows = append(rows, tcpConnRow{
			Local:   netip.AddrPortFrom(netip.AddrFrom16([16]byte(b[0:16])).Unmap(), tablePort(b[20:24])),
			Remote:  netip.AddrPortFrom(netip.AddrFrom16([16]byte(b[24:40])).Unmap(), tablePort(b[44:48])),
			State:   binary.LittleEndian.Uint32(b[48:52]),
			PID:     binary.LittleEndian.Uint32(b[52:56]),
			Created: binary.LittleEndian.Uint64(b[56:64]),
		})
	}
	return rows, nil
}

// serverEndRows returns every established row whose local end is server and whose remote end is client: the socket that
// accepted this connection. Our own client-end row (local = client) never matches.
func serverEndRows(rows []tcpConnRow, server, client netip.AddrPort) []tcpConnRow {
	var out []tcpConnRow
	for _, r := range rows {
		if r.State == tcpStateEstablished && r.Local == server && r.Remote == client {
			out = append(out, r)
		}
	}
	return out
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
// SWP-1126-1 rule for one process, which must also be at least as old as the socket (sockCreated, the row's
// liCreateTimestamp) and have started before notAfter (the dial): a stale, reused PID is refused.
func connTrustedBy(conn net.Conn, port int, notAfter time.Time, rows func() ([]tcpConnRow, error), trusted func(pid uint32, sockCreated uint64, notAfter time.Time) bool) error {
	server, client, ok := connEnds(conn)
	if !ok || int(server.Port()) != port {
		return ErrUntrustedListener
	}
	table, err := rows()
	if err != nil {
		return ErrUntrustedListener // the table could not be read: send nothing
	}
	ends := serverEndRows(table, server, client)
	if len(ends) == 0 {
		return ErrUntrustedListener // no row for the server end of this connection
	}
	for _, r := range ends {
		if !trusted(r.PID, r.Created, notAfter) {
			return ErrUntrustedListener
		}
	}
	return nil
}

// redisConnTrustedBy is the Redis door (the check before AUTH in connect and set-redis-password): the client's server
// address must be loopback, as Dial and DialTLS make it, and the owner must have started before the dial. A client with
// no dial time (made by NewClient, not by Dial or DialTLS) gives the rule a zero time, which ownerTrusted refuses.
func redisConnTrustedBy(c *Client, port int, rows func() ([]tcpConnRow, error), trusted func(uint32, uint64, time.Time) bool) error {
	if c == nil || c.conn == nil {
		return ErrUntrustedListener
	}
	server, _, ok := connEnds(c.conn)
	if !ok || !server.Addr().IsLoopback() {
		return ErrUntrustedListener
	}
	return connTrustedBy(c.conn, port, c.dialed, rows, trusted)
}

// ownerProcess is an open handle to the process a row names (OpenProcess on Windows). It is the seam over the Windows calls,
// so the decision below is tested on every OS.
type ownerProcess interface {
	// Times says when the process was created (FILETIME units, 0 when Windows gives none) and whether it still runs.
	Times() (created uint64, running bool, err error)
	// ServiceAccount says whether the process token is SYSTEM, LocalService or NetworkService.
	ServiceAccount() bool
	Close() error
}

// ownerTrusted is the SWP-1126-1 rule (trustDecision) for the owner of one server-end row. The handle is held open over the
// whole decision, so the PID cannot be freed and reused meanwhile. Refused: System Idle and System (PID 0 and 4); a row
// with no socket timestamp; a process that cannot be opened (no time check is possible, so the service list alone does not
// vouch for the PID); times that cannot be read; a process that has exited, has no creation time, was created after the
// socket (the socket's creator was another process that held this PID before) or started at or after the dial.
func ownerTrusted(pid uint32, sockCreated uint64, notAfter time.Time, open func(uint32) (ownerProcess, error), activeServicePIDs func() (map[uint32]bool, error)) bool {
	if pid <= 4 || sockCreated == 0 {
		return false
	}
	p, err := open(pid)
	if err != nil || p == nil {
		return false
	}
	defer func() { _ = p.Close() }()
	created, running, err := p.Times()
	if err != nil || !running || created == 0 || created > sockCreated || created >= filetimeOf(notAfter) {
		return false
	}
	return trustDecision(p.ServiceAccount(), pid, activeServicePIDs)
}

// filetimeUnixEpoch is 1970-01-01 in FILETIME units (100 ns since 1601-01-01 UTC).
const filetimeUnixEpoch = 116444736000000000

// filetimeOf turns t into FILETIME units. A zero time or one before 1970 gives 0, which no creation time is before, so the
// owner is refused.
func filetimeOf(t time.Time) uint64 {
	if t.IsZero() || t.Before(time.Unix(0, 0)) {
		return 0
	}
	return uint64(t.UnixNano()/100) + filetimeUnixEpoch
}
