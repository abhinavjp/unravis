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

// fakeRow is one table row as the test writes it. created is the row's liCreateTimestamp (FILETIME units, 0 = none).
type fakeRow struct {
	state         uint32
	local, remote string
	pid           uint32
	created       uint64
}

// sockStamp is the socket creation time the fake rows carry: 2026-12-22 09:00 UTC in FILETIME units.
var sockStamp = filetimeOf(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))

// putPort writes a port as the table stores it: network byte order in the low two bytes of the DWORD. The upper two bytes are
// not part of the port; Windows does not promise they are zero, so the fake fills them with junk the parser must ignore.
func putPort(b []byte, p uint16) {
	binary.BigEndian.PutUint16(b, p)
	b[2], b[3] = 0xA5, 0x5A
}

// fillJunk fills a buffer with a pattern, so padding and OwningModuleInfo are never zero by accident.
func fillJunk(b []byte) {
	for i := range b {
		b[i] = 0xC3 ^ byte(i%256)
	}
}

// encodeTable4 writes a MIB_TCPTABLE_OWNER_MODULE: dwNumEntries, 4 bytes of padding (the rows hold a LARGE_INTEGER, so they are
// 8-byte aligned), then MIB_TCPROW_OWNER_MODULE rows of 160 bytes (state, local addr, local port, remote addr, remote port,
// pid, liCreateTimestamp at 24, OwningModuleInfo[16] at 32).
func encodeTable4(t *testing.T, rows []fakeRow) []byte {
	t.Helper()
	buf := make([]byte, tcpTableHeader+len(rows)*tcpRow4Size)
	fillJunk(buf)
	binary.LittleEndian.PutUint32(buf, uint32(len(rows))) //nolint:gosec // a handful of test rows
	for i, r := range rows {
		b := buf[tcpTableHeader+i*tcpRow4Size:]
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
		binary.LittleEndian.PutUint64(b[24:], r.created)
	}
	return buf
}

// encodeTable6 writes a MIB_TCP6TABLE_OWNER_MODULE: dwNumEntries, 4 bytes of padding, then MIB_TCP6ROW_OWNER_MODULE rows of
// 192 bytes (local addr[16], scope, port, remote addr[16], scope, port, state, pid, liCreateTimestamp at 56,
// OwningModuleInfo[16] at 64).
func encodeTable6(t *testing.T, rows []fakeRow) []byte {
	t.Helper()
	buf := make([]byte, tcpTableHeader+len(rows)*tcpRow6Size)
	fillJunk(buf)
	binary.LittleEndian.PutUint32(buf, uint32(len(rows))) //nolint:gosec // a handful of test rows
	for i, r := range rows {
		b := buf[tcpTableHeader+i*tcpRow6Size:]
		l, rm := netip.MustParseAddrPort(r.local), netip.MustParseAddrPort(r.remote)
		la, ra := l.Addr().As16(), rm.Addr().As16()
		copy(b[0:16], la[:])
		putPort(b[20:24], l.Port())
		copy(b[24:40], ra[:])
		putPort(b[44:48], rm.Port())
		binary.LittleEndian.PutUint32(b[48:], r.state)
		binary.LittleEndian.PutUint32(b[52:], r.pid)
		binary.LittleEndian.PutUint64(b[56:], r.created)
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
func trustOnly(asked *[]uint32, pids ...uint32) func(uint32, uint64, time.Time) bool {
	return func(pid uint32, _ uint64, _ time.Time) bool {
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
	return fakeRow{tcpStateListen, "0.0.0.0:6379", "0.0.0.0:0", redisSvcPID, sockStamp}
}

func clientRow() fakeRow {
	return fakeRow{tcpStateEstablished, "127.0.0.1:51000", "127.0.0.1:6379", recorderPID, sockStamp}
}

// The backlog scenario: Redis (trusted) listens, but the socket that accepted OUR connection belongs to another process
// (it bound 127.0.0.1:6379, accepted, and may have closed its listener). The listener's trust must not vouch for it.
func TestSWP11262ForeignConnectionRowIsRefused(t *testing.T) {
	var asked []uint32
	rows := fakeTable(t, []fakeRow{
		listenRow(),
		clientRow(),
		{tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51000", foreignPID, sockStamp}, // the server end of THIS connection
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
		"server end not established":   {{tcpStateListen, "127.0.0.1:6379", "127.0.0.1:51000", redisSvcPID, sockStamp}},
		"another client port":          {{tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51001", redisSvcPID, sockStamp}},
		"another server port":          {{tcpStateEstablished, "127.0.0.1:6380", "127.0.0.1:51000", redisSvcPID, sockStamp}},
		"another server address":       {{tcpStateEstablished, "127.0.0.2:6379", "127.0.0.1:51000", redisSvcPID, sockStamp}},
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

	rows := fakeTable(t, []fakeRow{listenRow(), clientRow(), {tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51000", redisSvcPID, sockStamp}}, nil)
	if err := connTrustedBy(conn4, 6379, notAfter, rows, trusted); err != nil {
		t.Fatalf("IPv4 server end owned by the service: %v", err)
	}
	c := NewClient(conn4, time.Second)
	c.dialed = notAfter
	var seen time.Time
	var seenStamp uint64
	if err := redisConnTrustedBy(c, 6379, rows, func(pid uint32, created uint64, na time.Time) bool {
		seen, seenStamp = na, created
		return pid == redisSvcPID
	}); err != nil {
		t.Fatalf("Redis door, IPv4: %v", err)
	}
	if !seen.Equal(notAfter) {
		t.Fatalf("the Redis door must bound the owner's start by the dial time, got %v", seen)
	}
	if seenStamp != sockStamp {
		t.Fatalf("the rule must be given the row's socket creation time, got %d want %d", seenStamp, sockStamp)
	}
	// A client with no dial time (NewClient) hands the rule a zero time, which the real rule refuses (see
	// TestSWP11262OwnerMustPredateTheSocketAndFailClosed); it is not replaced by the time of the check.
	c.dialed = time.Time{}
	if err := redisConnTrustedBy(c, 6379, rows, func(_ uint32, _ uint64, na time.Time) bool { seen = na; return true }); err != nil || !seen.IsZero() {
		t.Fatalf("Redis door with no dial time: %v, rule saw %v", err, seen)
	}

	mapped := fakeTable(t, []fakeRow{clientRow()}, []fakeRow{
		{tcpStateListen, "[::]:6379", "[::]:0", redisSvcPID, sockStamp},
		{tcpStateEstablished, "[::ffff:127.0.0.1]:6379", "[::ffff:127.0.0.1]:51000", redisSvcPID, sockStamp},
	})
	if err := connTrustedBy(conn4, 6379, notAfter, mapped, trusted); err != nil {
		t.Fatalf("dual-stack service, row in the IPv6 table: %v", err)
	}

	conn6 := tcpConnTo("[::1]:51000", "[::1]:6379")
	v6 := fakeTable(t, nil, []fakeRow{
		{tcpStateEstablished, "[::1]:51000", "[::1]:6379", recorderPID, sockStamp},
		{tcpStateEstablished, "[::1]:6379", "[::1]:51000", redisSvcPID, sockStamp},
	})
	if err := connTrustedBy(conn6, 6379, notAfter, v6, trusted); err != nil {
		t.Fatalf("IPv6 server end owned by the service: %v", err)
	}
	foreign6 := fakeTable(t, nil, []fakeRow{{tcpStateEstablished, "[::1]:6379", "[::1]:51000", foreignPID, sockStamp}})
	if err := connTrustedBy(conn6, 6379, notAfter, foreign6, trusted); !errors.Is(err, ErrUntrustedListener) {
		t.Fatalf("IPv6 server end owned by a foreign process: %v", err)
	}
}

// Every row that matches must pass: one trusted row does not hide a second, foreign one (the IPv4 and the IPv6 table
// read at different moments, or a row seen twice).
func TestSWP11262EveryMatchingRowMustBeTrusted(t *testing.T) {
	var asked []uint32
	rows := fakeTable(t,
		[]fakeRow{{tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51000", redisSvcPID, sockStamp}},
		[]fakeRow{{tcpStateEstablished, "[::ffff:127.0.0.1]:6379", "[::ffff:127.0.0.1]:51000", foreignPID, sockStamp}})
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
	yes := func(uint32, uint64, time.Time) bool { return true }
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

// fakeOwner is the process seam: what OpenProcess, GetProcessTimes, GetExitCodeProcess and the token check would say. It
// writes every call to a shared log, so a test sees that the handle is closed only after the whole decision.
type fakeOwner struct {
	created  uint64
	running  bool
	timesErr error
	service  bool
	log      *[]string
}

func (o *fakeOwner) Times() (uint64, bool, error) {
	*o.log = append(*o.log, "times")
	return o.created, o.running, o.timesErr
}

func (o *fakeOwner) ServiceAccount() bool { *o.log = append(*o.log, "token"); return o.service }

func (o *fakeOwner) Close() error { *o.log = append(*o.log, "close"); return nil }

// ownerCase runs ownerTrusted with a fake process and service list and returns the verdict and the call log.
func ownerCase(o *fakeOwner, openErr error, pid uint32, stamp uint64, dial time.Time, services map[uint32]bool) (bool, []string) {
	var log []string
	o.log = &log
	open := func(p uint32) (ownerProcess, error) {
		log = append(log, "open")
		if openErr != nil {
			return nil, openErr
		}
		return o, nil
	}
	list := func() (map[uint32]bool, error) { log = append(log, "services"); return services, nil }
	return ownerTrusted(pid, stamp, dial, open, list), log
}

// The owner's process must have started before the connection was made: a PID that was freed and taken by another
// process after the accept (so the table's PID is stale) is refused even when that new process is a service.
func TestSWP11262OwnerMustPredateTheConnection(t *testing.T) {
	dial := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	stamp := filetimeOf(dial.Add(time.Second)) // the server end was created by the accept, after the dial began
	svc := map[uint32]bool{redisSvcPID: true}
	before := filetimeOf(dial.Add(-time.Hour))
	if ok, _ := ownerCase(&fakeOwner{created: before, running: true}, nil, redisSvcPID, stamp, dial, svc); !ok {
		t.Error("a service started before the dial must pass")
	}
	if ok, _ := ownerCase(&fakeOwner{created: filetimeOf(dial.Add(time.Millisecond)), running: true, service: true}, nil, redisSvcPID, filetimeOf(dial.Add(time.Hour)), dial, svc); ok {
		t.Error("a process started after the dial cannot have accepted it (reused PID): must be refused")
	}
	if ok, _ := ownerCase(&fakeOwner{created: before, running: false, service: true}, nil, redisSvcPID, stamp, dial, svc); ok {
		t.Error("an owner that has already exited must be refused")
	}
	if ok, _ := ownerCase(&fakeOwner{created: before, running: true}, nil, foreignPID, stamp, dial, svc); ok {
		t.Error("the SWP-1126-1 rule still decides: a user process is refused")
	}
}

// SWP-1126-2 review: Windows names the process that CREATED a socket. A socket handed to a child keeps a dead creator's PID,
// which a service that started later (but before the dial) may have taken. So the owner must be at least as old as the
// socket row (liCreateTimestamp), the handle is held over the whole decision, and anything unknown refuses.
func TestSWP11262OwnerMustPredateTheSocketAndFailClosed(t *testing.T) {
	dial := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	svc := map[uint32]bool{redisSvcPID: true}
	sock := filetimeOf(dial.Add(-10 * time.Minute)) // a socket made before the dial (a listener's accept queue, or inherited)

	// The stale-PID case: the real creator died, its PID went to a service that started after the socket and before the dial.
	ok, log := ownerCase(&fakeOwner{created: sock + 1, running: true, service: true}, nil, redisSvcPID, sock, dial, svc)
	if ok {
		t.Error("an owner created after the socket did not create it (reused PID): must be refused")
	}
	if len(log) == 0 || log[len(log)-1] != "close" {
		t.Errorf("an opened handle must be closed: %v", log)
	}

	// Created at the very same tick as the socket is allowed (the process made it at once); one tick later is not.
	if ok, _ := ownerCase(&fakeOwner{created: sock, running: true}, nil, redisSvcPID, sock, dial, svc); !ok {
		t.Error("an owner created at the socket's own timestamp must pass")
	}

	// A zero socket timestamp, or an owner with no creation time (FILETIME{}), proves nothing: refused.
	if ok, log := ownerCase(&fakeOwner{created: sock - 1, running: true, service: true}, nil, redisSvcPID, 0, dial, svc); ok || len(log) != 0 {
		t.Errorf("a row with no socket timestamp must be refused before anything is opened: %v %v", ok, log)
	}
	if ok, _ := ownerCase(&fakeOwner{created: 0, running: true, service: true}, nil, redisSvcPID, sock, dial, svc); ok {
		t.Error("an owner with a zero creation time must be refused")
	}
	if ok, _ := ownerCase(&fakeOwner{timesErr: errors.New("access denied"), running: true, service: true}, nil, redisSvcPID, sock, dial, svc); ok {
		t.Error("an owner whose times cannot be read must be refused")
	}

	// The process cannot be opened: refused, even when the service list names the PID (no time check is possible then).
	if ok, log := ownerCase(&fakeOwner{}, errors.New("access denied"), redisSvcPID, sock, dial, svc); ok || len(log) != 1 || log[0] != "open" {
		t.Errorf("an owner that cannot be opened must be refused without asking the service list: %v %v", ok, log)
	}

	// The pass case holds the handle across the whole decision: the service list is read while it is open.
	ok, log = ownerCase(&fakeOwner{created: sock - 1, running: true}, nil, redisSvcPID, sock, dial, svc)
	want := []string{"open", "times", "token", "services", "close"}
	if !ok || len(log) != len(want) {
		t.Fatalf("a service older than its socket must pass with the handle held: %v %v", ok, log)
	}
	for i := range want {
		if log[i] != want[i] {
			t.Fatalf("call order %v, want %v", log, want)
		}
	}

	// System Idle (0) and System (4) are never asked about.
	for _, pid := range []uint32{0, 4} {
		if ok, log := ownerCase(&fakeOwner{created: sock - 1, running: true, service: true}, nil, pid, sock, dial, svc); ok || len(log) != 0 {
			t.Errorf("pid %d: %v %v", pid, ok, log)
		}
	}
	// A dial time that cannot be a real dial (zero) refuses.
	if ok, _ := ownerCase(&fakeOwner{created: sock - 1, running: true, service: true}, nil, redisSvcPID, sock, time.Time{}, svc); ok {
		t.Error("a zero dial time must be refused")
	}
}

// The FILETIME conversion is exact at the Unix epoch and keeps 100 ns steps; before 1970 (or zero) it gives 0, which refuses.
func TestSWP11262FiletimeOf(t *testing.T) {
	if got := filetimeOf(time.Unix(0, 0)); got != 116444736000000000 {
		t.Fatalf("epoch = %d", got)
	}
	if got := filetimeOf(time.Unix(1, 0)) - filetimeOf(time.Unix(0, 0)); got != 10_000_000 {
		t.Fatalf("one second = %d ticks", got)
	}
	if filetimeOf(time.Time{}) != 0 || filetimeOf(time.Unix(-1, 0)) != 0 {
		t.Fatal("a zero or pre-1970 time must map to 0")
	}
}

// The parsers fail closed on a table that is shorter than the rows it claims.
func TestSWP11262TableParsersFailClosed(t *testing.T) {
	b4 := encodeTable4(t, []fakeRow{clientRow()})
	if _, err := rowsOfTable4(b4[:len(b4)-1]); !errors.Is(err, errTCPTable) {
		t.Errorf("short IPv4 table: %v", err)
	}
	b6 := encodeTable6(t, []fakeRow{{tcpStateEstablished, "[::1]:6379", "[::1]:51000", 1, sockStamp}})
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
	// Two rows, so the second row's offset proves the row size and the 8-byte header; the ports carry junk in their upper bytes.
	r, err := rowsOfTable4(encodeTable4(t, []fakeRow{
		{tcpStateListen, "0.0.0.0:6379", "0.0.0.0:0", 5, 1},
		{tcpStateEstablished, "127.0.0.1:6379", "127.0.0.1:51000", 77, sockStamp},
	}))
	want := tcpConnRow{State: tcpStateEstablished, Local: netip.MustParseAddrPort("127.0.0.1:6379"), Remote: netip.MustParseAddrPort("127.0.0.1:51000"), PID: 77, Created: sockStamp}
	if err != nil || len(r) != 2 || r[1] != want || r[0].Created != 1 || r[0].Local.Port() != 6379 {
		t.Fatalf("parsed %v, %v; want %v", r, err, want)
	}
	r6, err := rowsOfTable6(encodeTable6(t, []fakeRow{
		{tcpStateListen, "[::]:6379", "[::]:0", 5, 1},
		{tcpStateEstablished, "[::1]:6379", "[::1]:51000", 78, sockStamp},
	}))
	want6 := tcpConnRow{State: tcpStateEstablished, Local: netip.MustParseAddrPort("[::1]:6379"), Remote: netip.MustParseAddrPort("[::1]:51000"), PID: 78, Created: sockStamp}
	if err != nil || len(r6) != 2 || r6[1] != want6 || r6[0].Created != 1 {
		t.Fatalf("parsed IPv6 %v, %v; want %v", r6, err, want6)
	}
	// A header with the count but not its padding is short too.
	if _, err := rowsOfTable4([]byte{0, 0, 0, 0, 0}); !errors.Is(err, errTCPTable) {
		t.Errorf("a header shorter than 8 bytes: %v", err)
	}
}

// SWP-1126-2 review: DialTLS gives the owner check the time its dial began, not the time of the check, so a process that
// started while the connection was being made is refused.
func TestSWP11262DialTLSGivesTheCheckItsDialStart(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback listener: " + err.Error())
	}
	defer func() { _ = ln.Close() }()
	go func() {
		if c, aerr := ln.Accept(); aerr == nil {
			_ = c.Close()
		}
	}()
	old := TLSPeerCheck
	t.Cleanup(func() { TLSPeerCheck = old })
	var since, checkAt time.Time
	TLSPeerCheck = func(_ net.Conn, _ int, dialStart time.Time) error {
		since, checkAt = dialStart, time.Now()
		return ErrUntrustedListener
	}
	before := time.Now()
	c, derr := DialTLS(ln.Addr().(*net.TCPAddr).Port, 3*time.Second, TLSSettings{Mode: TLSModeSystem, ServerName: "redis.example.test"})
	if c != nil {
		_ = c.Close()
	}
	if !errors.Is(derr, ErrUntrustedListener) {
		t.Fatalf("got %v", derr)
	}
	if since.IsZero() || since.Before(before) || since.After(checkAt) {
		t.Fatalf("dial start %v must lie between the call (%v) and the check (%v)", since, before, checkAt)
	}
}
