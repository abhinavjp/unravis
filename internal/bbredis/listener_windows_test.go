//go:build windows

package bbredis

import (
	"net"
	"os"
	"testing"
	"time"
	"unsafe"
)

// The owner of the server end of a connection is found from that connection's own row, not from whoever listens.
func TestPeerPIDsNamesTheProcessThatAcceptedThisConnection(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback listener: " + err.Error())
	}
	defer func() { _ = ln.Close() }()
	accepted := make(chan net.Conn, 1)
	go func() {
		if c, aerr := ln.Accept(); aerr == nil {
			accepted <- c
		}
	}()
	conn, err := net.DialTimeout("tcp4", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	srv := <-accepted
	defer func() { _ = srv.Close() }()

	port := ln.Addr().(*net.TCPAddr).Port
	local := conn.LocalAddr().(*net.TCPAddr).Port
	pids, err := peerPIDs(0x0100007f, 0x0100007f, port, local)
	if err != nil {
		t.Fatal(err)
	}
	if len(pids) != 1 || int(pids[0]) != os.Getpid() {
		t.Fatalf("owner of the accepted end = %v, want only this process (%d)", pids, os.Getpid())
	}
	if other, _ := peerPIDs(0x0100007f, 0x0100007f, port, local+1); len(other) != 0 {
		t.Fatalf("a connection that does not exist has an owner: %v", other)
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
	if pidTrusted(uint32(os.Getpid())) { //nolint:gosec // the pid is a small positive number
		t.Skip("running as a service: a user process cannot be tested here")
	}
	if err := listenerTrusted(c, ln.Addr().(*net.TCPAddr).Port); err != ErrUntrustedListener {
		t.Fatalf("listenerTrusted = %v, want ErrUntrustedListener", err)
	}
	if err := listenerTrusted(nil, 1); err != ErrUntrustedListener {
		t.Fatalf("a missing connection must not be trusted, got %v", err)
	}
}

// ConnTrusted takes both addresses from the connection: IPv6 and a port that is not the server's are refused, and a
// listener an ordinary user runs (this test) is refused on a real IPv4 connection.
func TestConnTrustedRefusesIPv6WrongPortAndUserListener(t *testing.T) {
	if err := ConnTrusted(nil, 1); err != ErrUntrustedListener {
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
	conn, err := net.DialTimeout("tcp4", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := ConnTrusted(conn, port+1); err != ErrUntrustedListener {
		t.Fatalf("wrong port: %v", err)
	}
	if !pidTrusted(uint32(os.Getpid())) { //nolint:gosec // the pid is a small positive number
		if err := ConnTrusted(conn, port); err != ErrUntrustedListener {
			t.Fatalf("user listener: %v", err)
		}
	}
	if _, ok := tableAddr(net.ParseIP("::1")); ok {
		t.Fatal("an IPv6 address was matched against the IPv4 table")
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
