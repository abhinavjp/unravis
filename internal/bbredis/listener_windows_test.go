//go:build windows

package bbredis

import (
	"net"
	"net/netip"
	"os"
	"testing"
	"time"
	"unsafe"
)

// The owner of the server end of a connection is found from that connection's own row, not from whoever listens; the real
// tables are read for both families (SWP-1126-2).
func TestSWP11262RealTableNamesTheProcessThatAcceptedThisConnection(t *testing.T) {
	for _, family := range []struct{ network, addr string }{{"tcp4", "127.0.0.1:0"}, {"tcp6", "[::1]:0"}} {
		ln, err := net.Listen(family.network, family.addr)
		if err != nil {
			t.Logf("%s: no loopback listener: %v", family.network, err)
			continue
		}
		accepted := make(chan net.Conn, 1)
		go func() {
			if c, aerr := ln.Accept(); aerr == nil {
				accepted <- c
			}
		}()
		conn, err := net.DialTimeout(family.network, ln.Addr().String(), 2*time.Second)
		if err != nil {
			_ = ln.Close()
			t.Fatal(err)
		}
		srv := <-accepted
		server, client, ok := connEnds(conn)
		if !ok {
			t.Fatalf("%s: connection ends not readable", family.network)
		}
		rows, err := readTCPRows()
		if err != nil {
			t.Fatal(err)
		}
		ends := serverEndRows(rows, server, client)
		if len(ends) != 1 || int(ends[0].PID) != os.Getpid() {
			t.Fatalf("%s: owner of the accepted end = %v, want only this process (%d)", family.network, ends, os.Getpid())
		}
		// The module table gives the socket's creation time, and this process is at least as old as the socket it accepted.
		own, err := openOwnerProcess(uint32(os.Getpid())) //nolint:gosec // G115: the pid is a small positive number
		if err != nil {
			t.Fatal(err)
		}
		created, running, err := own.Times()
		_ = own.Close()
		if err != nil || !running || created == 0 {
			t.Fatalf("%s: own process times: %d %v %v", family.network, created, running, err)
		}
		if ends[0].Created == 0 || created > ends[0].Created || ends[0].Created > filetimeOf(time.Now().Add(time.Minute)) {
			t.Fatalf("%s: socket created %d, process created %d: the row's liCreateTimestamp is not read right", family.network, ends[0].Created, created)
		}
		other := netip.AddrPortFrom(client.Addr(), client.Port()+1)
		if got := serverEndRows(rows, server, other); len(got) != 0 {
			t.Fatalf("%s: a connection that does not exist has an owner: %v", family.network, got)
		}
		_ = srv.Close()
		_ = conn.Close()
		_ = ln.Close()
	}
}

// A program an ordinary user started (a test run is one) is not trusted, whatever folder its file is in.
func TestListenerTrustedRefusesAUserProcess(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback listener: " + err.Error())
	}
	defer func() { _ = ln.Close() }()
	go func() {
		if c, aerr := ln.Accept(); aerr == nil {
			defer func() { _ = c.Close() }()
			time.Sleep(2 * time.Second)
		}
	}()
	c, err := Dial(ln.Addr().(*net.TCPAddr).Port, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if pidTrustedBefore(uint32(os.Getpid()), filetimeOf(time.Now()), time.Now().Add(time.Second)) { //nolint:gosec // the pid is a small positive number
		t.Skip("running as a service: a user process cannot be tested here")
	}
	if err := listenerTrusted(c, ln.Addr().(*net.TCPAddr).Port); err != ErrUntrustedListener {
		t.Fatalf("listenerTrusted = %v, want ErrUntrustedListener", err)
	}
	if err := listenerTrusted(nil, 1); err != ErrUntrustedListener {
		t.Fatalf("a missing connection must not be trusted, got %v", err)
	}
}

// ConnTrustedSince takes both addresses from the connection: a port that is not the server's is refused, and a listener an
// ordinary user runs (this test) is refused on a real IPv4 connection.
func TestConnTrustedRefusesWrongPortAndUserListener(t *testing.T) {
	if err := ConnTrustedSince(nil, 1, time.Now()); err != ErrUntrustedListener {
		t.Fatalf("nil conn: %v", err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback listener: " + err.Error())
	}
	defer func() { _ = ln.Close() }()
	go func() {
		if c, aerr := ln.Accept(); aerr == nil {
			defer func() { _ = c.Close() }()
			time.Sleep(2 * time.Second)
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	start := time.Now()
	conn, err := net.DialTimeout("tcp4", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := ConnTrustedSince(conn, port+1, start); err != ErrUntrustedListener {
		t.Fatalf("wrong port: %v", err)
	}
	if !pidTrustedBefore(uint32(os.Getpid()), filetimeOf(time.Now()), time.Now().Add(time.Second)) { //nolint:gosec // the pid is a small positive number
		if err := ConnTrustedSince(conn, port, start); err != ErrUntrustedListener {
			t.Fatalf("user listener: %v", err)
		}
	}
	// A process cannot have accepted a connection dialed before it started: this test process, bounded by a time before
	// it was created, is refused whatever its account (a reused PID looks like this).
	if pidTrustedBefore(uint32(os.Getpid()), filetimeOf(time.Now()), time.Unix(0, 0)) { //nolint:gosec // the pid is a small positive number
		t.Fatal("a process that started after the bound was trusted")
	}
}

// The service manager lists running services read-only; this test process is not one of them.
func TestActiveServicePIDsListsServicesButNotThisProcess(t *testing.T) {
	pids, err := activeServicePIDs()
	if err != nil {
		t.Skip("service manager not readable here: " + err.Error())
	}
	if len(pids) == 0 {
		t.Fatal("no active service found on a Windows PC")
	}
	if pids[uint32(os.Getpid())] { //nolint:gosec // the pid is a small positive number
		t.Fatal("this test process was listed as a service")
	}
}

// A per-user service instance runs under the user's own token: its process is not trusted. A buffer shorter than its rows is refused.
func TestPidsOfRowsSkipsUserServicesAndRefusesAShortBuffer(t *testing.T) {
	rows := []enumServiceStatusProcess{
		{ServiceType: 0x10, ProcessID: 1000},        // own-process service
		{ServiceType: 0x20, ProcessID: 1001},        // shared-process service
		{ServiceType: 0x10 | 0x40, ProcessID: 1002}, // user service template
		{ServiceType: 0x20 | 0x80, ProcessID: 1003}, // user service instance
		{ServiceType: 0x10, ProcessID: 0},           // not running a process
	}
	size := int(unsafe.Sizeof(enumServiceStatusProcess{}))
	buf := make([]byte, size*len(rows))
	for i := range rows {
		*(*enumServiceStatusProcess)(unsafe.Pointer(&buf[i*size])) = rows[i] //nolint:gosec // the buffer holds exactly these rows
	}
	pids, err := pidsOfRows(buf, uint32(len(rows)))
	if err != nil || !pids[1000] || !pids[1001] || pids[1002] || pids[1003] || pids[0] || len(pids) != 2 {
		t.Fatalf("pids %v, err %v", pids, err)
	}
	if _, err := pidsOfRows(buf[:size*2], uint32(len(rows))); err != ErrUntrustedListener {
		t.Fatalf("a short buffer must fail closed: %v", err)
	}
	if _, err := pidsOfRows(nil, 1); err != ErrUntrustedListener {
		t.Fatalf("an empty buffer must fail closed: %v", err)
	}
}
