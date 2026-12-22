package bbredis

import (
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

// SWP-1126-2: the password goes only to the process that owns the SERVER END of this very connection, found in the TCP
// table (both families) and checked with the SWP-1126-1 rule. These tests run on every OS: the table is a fake buffer in
// the exact MIB_TCPTABLE_OWNER_PID / MIB_TCP6TABLE_OWNER_PID layout, read by the same parser the Windows code uses.

// addrConn is a net.Conn that only knows its two addresses (the check reads nothing else).
type addrConn struct {
	net.Conn
	local, remote net.Addr
}

func (c addrConn) LocalAddr() net.Addr  { return c.local }
func (c addrConn) RemoteAddr() net.Addr { return c.remote }

func tcpConnTo(client, server string) addrConn {
	l := net.TCPAddrFromAddrPort(netip.MustParseAddrPort(client))
	r := net.TCPAddrFromAddrPort(netip.MustParseAddrPort(server))
	return addrConn{local: l, remote: r}
}

// row4 / row6 are one table row as the test writes it.
type fakeRow struct {
	state         uint32
	local, remote string
	pid           uint32
}

// putPort writes a port as the table stores it: network byte order in the low two bytes of the DWORD.
func putPort(b []byte, p uint16) { binary.BigEndian.PutUint16(b, p) }

func encodeTable4(t *testing.T, rows []fakeRow) []byte {
	t.Helper()
	buf := make([]byte, 4+len(rows)*tcpRow4Size)
	binary.LittleEndian.PutUint32(buf, uint32(len(rows))) //nolint:gosec // a handful of test rows
	for i, r := range rows {
		b := buf[4+i*tcpRow4Size:]
		l, rm := netip.MustParseAddrPort(r.local), netip.MustParseAddrPort(r.remote)
		if !l.Addr().Is4() || !rm.Addr().Is4() {
			t.Fatalf("an IPv4 row needs IPv4 addresses: %v", r)
		}
		binary.LittleEndian.PutUint32(b[0:], r.state)
		la, ra := l.Addr().As4(), rm.Addr().As4()
		copy(b[4:8], la[:])
		putPort(b[8:12], l.Port())
		copy(b[12:16], ra[:])
		putPort(b[16:20], rm.Port())
		binary.LittleEndian.PutUint32(b[20:], r.pid)
	}
	return buf
}

func encodeTable6(t *testing.T, rows []fakeRow) []byte {
	t.Helper()
	buf := make([]byte, 4+len(rows)*tcpRow6Size)
	binary.LittleEndian.PutUint32(buf, uint32(len(rows))) //nolint:gosec // a handful of test rows
	for i, r := range rows {
		b := buf[4+i*tcpRow6Size:]
		l, rm := netip.MustParseAddrPort(r.local), netip.MustParseAddrPort(r.remote)
		la, ra := l.Addr().As16(), rm.Addr().As16()
		copy(b[0:16], la[:])
		putPort(b[20:24], l.Port())
		copy(b[24:40], ra[:])
		putPort(b[44:48], rm.Port())
		binary.LittleEndian.PutUint32(b[48:], r.state)
		binary.LittleEndian.PutUint32(b[52:], r.pid)
	}
	return buf
}

// fakeTable is the table seam: both buffers go through the real parsers.
func fakeTable(t *testing.T, v4, v6 []fakeRow) func() ([]tcpConnRow, error) {
	b4, b6 := encodeTable4(t, v4), encodeTable6(t, v6)
	return func() ([]tcpConnRow, error) {
		r4, err := rowsOfTable4(b4)
		if err != nil {
			return nil, err
		}
		r6, err := rowsOfTable6(b6)
		if err != nil {
			return nil, err
		}
		return append(r4, r6...), nil
	}
}

const (
	redisSvcPID  = 900  // the Redis or Memurai service: trusted
	recorderPID  = 800  // the recorder itself (SYSTEM): trusted, and it owns the CLIENT end
	foreignPID   = 4242 // a program an ordinary user started
	ourLocalPort = 51000
)

// trustOnly is the SWP-1126-1 rule as a fake: only the listed PIDs pass. It records what it was asked.
func trustOnly(asked *[]uint32, pids ...uint32) func(uint32, time.Time) bool {
	return func(pid uint32, _ time.Time) bool {
		*asked = append(*asked, pid)
		for _, p := range pids {
			if p == pid {
				return true
			}
		}
		return false
	}
}

func listenRow() fakeRow {
	return fakeRow{tcpStateListen, "0.0.0.0:6379", "0.0.0.0:0", redisSvcPID}
}

func clientRow() fakeRow {
	return fakeRow{tcpStateEstablished, "127.0.0.1:51000", "127.0.0.1:6379", recorderPID}
}

// The backlog scenario: Redis (trusted) listens, but the socket that accepted OUR connection belongs to another process
// (it bound 127.0.0.1:6379, accepted, and may have closed its listener). The listener's trust must not vouch for it.
func TestSWP11262ForeignConnectionRowIsRefused(t *testing.T) {
	var asked []uint32
	rows := fakeTable(t, []fakeRow{
		listenRow(),
		clientRow(),
		{tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51000", foreignPID}, // the server end of THIS connection
	}, nil)
	conn := tcpConnTo("127.0.0.1:51000", "127.0.0.1:6379")
	err := connTrustedBy(conn, 6379, time.Now(), rows, trustOnly(&asked, redisSvcPID, recorderPID))
	if !errors.Is(err, ErrUntrustedListener) {
		t.Fatalf("a foreign process owns the accepted socket: got %v, want ErrUntrustedListener", err)
	}
	if len(asked) != 1 || asked[0] != foreignPID {
		t.Fatalf("the rule must be asked about the server end's owner only, asked %v", asked)
	}

	// The same through the Redis door, as connect and set-redis-password call it before AUTH.
	asked = nil
	c := NewClient(conn, time.Second)
	if err := redisConnTrustedBy(c, 6379, rows, trustOnly(&asked, redisSvcPID, recorderPID)); !errors.Is(err, ErrUntrustedListener) {
		t.Fatalf("Redis door: got %v, want ErrUntrustedListener", err)
	}
}

// No row for the server end (the table does not show this connection, only the listener and our own client end, both
// trusted): nothing is sent. Near misses (wrong state, a port off by one, another address) do not count as the row.
func TestSWP11262MissingServerRowIsRefused(t *testing.T) {
	conn := tcpConnTo("127.0.0.1:51000", "127.0.0.1:6379")
	for name, extra := range map[string][]fakeRow{
		"only listener and client end": nil,
		"server end not established":   {{tcpStateListen, "127.0.0.1:6379", "127.0.0.1:51000", redisSvcPID}},
		"another client port":          {{tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51001", redisSvcPID}},
		"another server port":          {{tcpStateEstablished, "127.0.0.1:6380", "127.0.0.1:51000", redisSvcPID}},
		"another server address":       {{tcpStateEstablished, "127.0.0.2:6379", "127.0.0.1:51000", redisSvcPID}},
	} {
		var asked []uint32
		rows := fakeTable(t, append([]fakeRow{listenRow(), clientRow()}, extra...), nil)
		if err := connTrustedBy(conn, 6379, time.Now(), rows, trustOnly(&asked, redisSvcPID, recorderPID)); !errors.Is(err, ErrUntrustedListener) {
			t.Errorf("%s: got %v, want ErrUntrustedListener", name, err)
		}
		if len(asked) != 0 {
			t.Errorf("%s: no row matched, yet the rule was asked about %v", name, asked)
		}
	}
	var asked []uint32
	unreadable := func() ([]tcpConnRow, error) { return nil, errTCPTable }
	if err := connTrustedBy(conn, 6379, time.Now(), unreadable, trustOnly(&asked, redisSvcPID)); !errors.Is(err, ErrUntrustedListener) {
		t.Errorf("unreadable table: got %v, want ErrUntrustedListener", err)
	}
}

// The good case: the trusted service owns the server end of this connection. IPv4 rows, a dual-stack service whose
// row is in the IPv6 table with IPv4-mapped addresses, and a real IPv6 connection all pass.
func TestSWP11262TrustedServerEndPasses(t *testing.T) {
	notAfter := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var asked []uint32
	trusted := trustOnly(&asked, redisSvcPID)
	conn4 := tcpConnTo("127.0.0.1:51000", "127.0.0.1:6379")

	rows := fakeTable(t, []fakeRow{listenRow(), clientRow(), {tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51000", redisSvcPID}}, nil)
	if err := connTrustedBy(conn4, 6379, notAfter, rows, trusted); err != nil {
		t.Fatalf("IPv4 server end owned by the service: %v", err)
	}
	c := NewClient(conn4, time.Second)
	c.dialed = notAfter
	var seen time.Time
	if err := redisConnTrustedBy(c, 6379, rows, func(pid uint32, na time.Time) bool { seen = na; return pid == redisSvcPID }); err != nil {
		t.Fatalf("Redis door, IPv4: %v", err)
	}
	if !seen.Equal(notAfter) {
		t.Fatalf("the Redis door must bound the owner's start by the dial time, got %v", seen)
	}

	mapped := fakeTable(t, []fakeRow{clientRow()}, []fakeRow{
		{tcpStateListen, "[::]:6379", "[::]:0", redisSvcPID},
		{tcpStateEstablished, "[::ffff:127.0.0.1]:6379", "[::ffff:127.0.0.1]:51000", redisSvcPID},
	})
	if err := connTrustedBy(conn4, 6379, notAfter, mapped, trusted); err != nil {
		t.Fatalf("dual-stack service, row in the IPv6 table: %v", err)
	}

	conn6 := tcpConnTo("[::1]:51000", "[::1]:6379")
	v6 := fakeTable(t, nil, []fakeRow{
		{tcpStateEstablished, "[::1]:51000", "[::1]:6379", recorderPID},
		{tcpStateEstablished, "[::1]:6379", "[::1]:51000", redisSvcPID},
	})
	if err := connTrustedBy(conn6, 6379, notAfter, v6, trusted); err != nil {
		t.Fatalf("IPv6 server end owned by the service: %v", err)
	}
	foreign6 := fakeTable(t, nil, []fakeRow{{tcpStateEstablished, "[::1]:6379", "[::1]:51000", foreignPID}})
	if err := connTrustedBy(conn6, 6379, notAfter, foreign6, trusted); !errors.Is(err, ErrUntrustedListener) {
		t.Fatalf("IPv6 server end owned by a foreign process: %v", err)
	}
}

// Every row that matches must pass: one trusted row does not hide a second, foreign one (the IPv4 and the IPv6 table
// read at different moments, or a row seen twice).
func TestSWP11262EveryMatchingRowMustBeTrusted(t *testing.T) {
	var asked []uint32
	rows := fakeTable(t,
		[]fakeRow{{tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51000", redisSvcPID}},
		[]fakeRow{{tcpStateEstablished, "[::ffff:127.0.0.1]:6379", "[::ffff:127.0.0.1]:51000", foreignPID}})
	conn := tcpConnTo("127.0.0.1:51000", "127.0.0.1:6379")
	if err := connTrustedBy(conn, 6379, time.Now(), rows, trustOnly(&asked, redisSvcPID)); !errors.Is(err, ErrUntrustedListener) {
		t.Fatalf("a second, foreign row for the same connection: got %v", err)
	}
}

// What the connection itself says decides which row is looked for: a remote port that is not the Redis port, an address
// that is not TCP, a missing client or connection, and (Redis door only) a server that is not loopback are refused
// without reading the table.
func TestSWP11262ConnectionShapeIsChecked(t *testing.T) {
	read := 0
	rows := func() ([]tcpConnRow, error) { read++; return nil, nil }
	yes := func(uint32, time.Time) bool { return true }
	if err := connTrustedBy(tcpConnTo("127.0.0.1:51000", "127.0.0.1:6380"), 6379, time.Now(), rows, yes); !errors.Is(err, ErrUntrustedListener) {
		t.Errorf("remote port is not the Redis port: %v", err)
	}
	if err := connTrustedBy(addrConn{local: &net.UnixAddr{}, remote: &net.UnixAddr{}}, 6379, time.Now(), rows, yes); !errors.Is(err, ErrUntrustedListener) {
		t.Errorf("not a TCP connection: %v", err)
	}
	if err := connTrustedBy(nil, 6379, time.Now(), rows, yes); !errors.Is(err, ErrUntrustedListener) {
		t.Errorf("nil connection: %v", err)
	}
	if err := redisConnTrustedBy(nil, 6379, rows, yes); !errors.Is(err, ErrUntrustedListener) {
		t.Errorf("nil client: %v", err)
	}
	if err := redisConnTrustedBy(NewClient(tcpConnTo("10.0.0.5:51000", "10.0.0.9:6379"), time.Second), 6379, rows, yes); !errors.Is(err, ErrUntrustedListener) {
		t.Errorf("the Redis door is loopback only: %v", err)
	}
	if read != 0 {
		t.Fatalf("the table was read %d times for connections that cannot match", read)
	}
}

// The owner's process must have started before the connection was made: a PID that was freed and taken by another
// process after the accept (so the table's PID is stale) is refused even when that new process is a service.
func TestSWP11262OwnerMustPredateTheConnection(t *testing.T) {
	dial := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	yesList := func() (map[uint32]bool, error) { return map[uint32]bool{redisSvcPID: true}, nil }
	if !ownerDecision(dial.Add(-time.Hour), true, dial, false, redisSvcPID, yesList) {
		t.Error("a service started before the dial must pass")
	}
	if ownerDecision(dial.Add(time.Millisecond), true, dial, true, redisSvcPID, yesList) {
		t.Error("a process started after the dial cannot have accepted it (reused PID): must be refused")
	}
	if ownerDecision(dial.Add(-time.Hour), false, dial, true, redisSvcPID, yesList) {
		t.Error("an owner that has already exited must be refused")
	}
	if ownerDecision(time.Time{}, true, dial, true, redisSvcPID, yesList) {
		t.Error("an unknown start time must be refused")
	}
	if ownerDecision(dial.Add(-time.Hour), true, dial, false, foreignPID, yesList) {
		t.Error("the SWP-1126-1 rule still decides: a user process is refused")
	}
}

// The parsers fail closed on a table that is shorter than the rows it claims.
func TestSWP11262TableParsersFailClosed(t *testing.T) {
	b4 := encodeTable4(t, []fakeRow{clientRow()})
	if _, err := rowsOfTable4(b4[:len(b4)-1]); !errors.Is(err, errTCPTable) {
		t.Errorf("short IPv4 table: %v", err)
	}
	b6 := encodeTable6(t, []fakeRow{{tcpStateEstablished, "[::1]:6379", "[::1]:51000", 1}})
	if _, err := rowsOfTable6(b6[:len(b6)-1]); !errors.Is(err, errTCPTable) {
		t.Errorf("short IPv6 table: %v", err)
	}
	for _, short := range [][]byte{nil, {1, 0}} {
		if _, err := rowsOfTable4(short); !errors.Is(err, errTCPTable) {
			t.Errorf("IPv4 table %v: %v", short, err)
		}
		if _, err := rowsOfTable6(short); !errors.Is(err, errTCPTable) {
			t.Errorf("IPv6 table %v: %v", short, err)
		}
	}
	huge := []byte{0xff, 0xff, 0xff, 0xff}
	if _, err := rowsOfTable4(huge); !errors.Is(err, errTCPTable) {
		t.Errorf("a count far past the buffer: %v", err)
	}
	r, err := rowsOfTable4(encodeTable4(t, []fakeRow{{tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51000", 77}}))
	want := tcpConnRow{State: tcpStateEstablished, Local: netip.MustParseAddrPort("127.0.0.1:6379"), Remote: netip.MustParseAddrPort("127.0.0.1:51000"), PID: 77}
	if err != nil || len(r) != 1 || r[0] != want {
		t.Fatalf("parsed %v, %v; want %v", r, err, want)
	}
}
