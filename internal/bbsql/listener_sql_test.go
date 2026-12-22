package bbsql

import (
	"context"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"

	mssql "github.com/microsoft/go-mssqldb"
)

// SWP-1129-3: the SQL service sends nothing to a program on the local SQL port that is not a Windows service or a program running under a service account.

// defaultListenerCheck is the production check, kept before TestMain replaces it.
var defaultListenerCheck = listenerCheck

// TestMain lets the fake servers of this package (this test program, not a Windows service) pass the listener-owner check. The
// tests below that are about the check set their own fake and put this one back.
func TestMain(m *testing.M) {
	listenerCheck = func(net.Conn, int, time.Time) error { return nil }
	os.Exit(m.Run())
}

func fakeListenerCheck(t *testing.T, f func(net.Conn, int, time.Time) error) {
	t.Helper()
	old := listenerCheck
	listenerCheck = f
	t.Cleanup(func() { listenerCheck = old })
}

// byteSink accepts connections on 127.0.0.1 and counts every byte a client sends until the client closes.
type byteSink struct {
	ln    net.Listener
	mu    sync.Mutex
	bytes int
	got   []byte
	conns int
	done  chan struct{}
	// hangUp closes each connection after its first read, so a driver that did write fails at once instead of waiting for an answer.
	hangUp bool
}

func startByteSink(t *testing.T) *byteSink { return startSink(t, false) }

func startSink(t *testing.T, hangUp bool) *byteSink {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener: %v", err)
	}
	s := &byteSink{ln: ln, done: make(chan struct{}), hangUp: hangUp}
	var wg sync.WaitGroup
	go func() {
		defer close(s.done)
		for {
			c, err := ln.Accept()
			if err != nil {
				wg.Wait()
				return
			}
			s.mu.Lock()
			s.conns++
			s.mu.Unlock()
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { _ = c.Close() }()
				_ = c.SetReadDeadline(time.Now().Add(10 * time.Second)) // only a stuck test ends here
				var b []byte
				if s.hangUp {
					buf := make([]byte, 4096)
					k, _ := c.Read(buf)
					b = buf[:k]
				} else {
					b, _ = io.ReadAll(c)
				}
				s.mu.Lock()
				s.bytes += len(b)
				s.got = append(s.got, b...)
				s.mu.Unlock()
			}()
		}
	}()
	t.Cleanup(func() { _ = ln.Close(); <-s.done })
	return s
}

func (s *byteSink) port() int { return s.ln.Addr().(*net.TCPAddr).Port }

// stop waits until at least `dialed` connections were accepted (a listener closed with a connection still in its queue would drop
// it unread), then closes the listener and waits until every accepted connection was read to its end.
func (s *byteSink) stop(dialed int) (conns, bytes int, got []byte) {
	for wait := time.Now().Add(5 * time.Second); time.Now().Before(wait); time.Sleep(5 * time.Millisecond) {
		s.mu.Lock()
		n := s.conns
		s.mu.Unlock()
		if n >= dialed {
			break
		}
	}
	_ = s.ln.Close()
	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conns, s.bytes, append([]byte(nil), s.got...)
}

const sentinelPassword = "Sentinel-Pass-1129-3"

func TestImpostorOnTheLocalSQLPortIsSentNothing(t *testing.T) {
	cases := []struct {
		name string
		cfg  func(port int) ConnConfig
	}{
		{"stored login with TrustServerCertificate", func(port int) ConnConfig {
			return ConnConfig{Server: "127.0.0.1", Port: port, Login: &Login{User: "blackbox_reader", Password: sentinelPassword}, TrustServerCertificate: true}
		}},
		{"integrated auth", func(port int) ConnConfig { return ConnConfig{Server: "127.0.0.1", Port: port} }},
		// A server typed as name,port is a "remote" target to the dial rules, but it names this PC: it is checked too.
		{"this PC typed as name,port", func(port int) ConnConfig {
			return ConnConfig{Server: "127.0.0.1," + strconv.Itoa(port), Login: &Login{User: "blackbox_reader", Password: sentinelPassword}, TrustServerCertificate: true}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := startByteSink(t)
			var checked []int
			var mu sync.Mutex
			fakeListenerCheck(t, func(c net.Conn, port int, _ time.Time) error {
				mu.Lock()
				defer mu.Unlock()
				if ra, ok := c.RemoteAddr().(*net.TCPAddr); !ok || ra.Port != port {
					t.Errorf("the check was not given this very connection: remote %v, port %d", c.RemoteAddr(), port)
				}
				checked = append(checked, port)
				return bbredis.ErrUntrustedListener
			})
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			db, err := OpenContext(ctx, tc.cfg(s.port()))
			if err == nil {
				_ = db.Close()
				t.Fatal("OpenContext connected to a program the check refused")
			}
			if e := Classify(err); e.Code != CodeListenerNotTrusted || e.Message != ListenerNotTrustedText {
				t.Fatalf("error = %q (%v); want the fixed %q", e.Code, err, CodeListenerNotTrusted)
			}
			if r := ReasonOf(err, true); r != ReasonConnect {
				t.Fatalf("reason = %q; want %q (no new reason word)", r, ReasonConnect)
			}
			mu.Lock()
			dialed := len(checked)
			mu.Unlock()
			conns, n, _ := s.stop(dialed)
			mu.Lock()
			defer mu.Unlock()
			if conns == 0 || len(checked) == 0 {
				t.Fatalf("the dial did not reach the fake (%d connections, %d checks): the test proves nothing", conns, len(checked))
			}
			if n != 0 {
				t.Fatalf("%d bytes reached the untrusted program; want none (no PRELOGIN, no TLS, no login)", n)
			}
			for _, p := range checked {
				if p != s.port() {
					t.Fatalf("checked port %d; want %d", p, s.port())
				}
			}
		})
	}
}

func TestTrustedListenerStillGetsPreloginAfterTheCheck(t *testing.T) {
	s := startSink(t, true)
	var order []string
	var mu sync.Mutex
	fakeListenerCheck(t, func(net.Conn, int, time.Time) error {
		mu.Lock()
		defer mu.Unlock()
		order = append(order, "check")
		return nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	db, err := OpenContext(ctx, ConnConfig{Server: "127.0.0.1", Port: s.port()})
	if err == nil {
		_ = db.Close()
		t.Fatal("the fake does not speak TDS; want a failed connect")
	}
	_, n, got := s.stop(1)
	mu.Lock()
	defer mu.Unlock()
	if len(order) == 0 || n == 0 || got[0] != 0x12 {
		t.Fatalf("a trusted listener must get the driver's PRELOGIN (checks %v, %d bytes)", order, n)
	}
}

func TestCheckListenerRefusesWhatItCannotRead(t *testing.T) {
	fakeListenerCheck(t, func(net.Conn, int, time.Time) error { return nil })
	for _, p := range []string{"", "x", "0", "65536", "-1"} {
		if err := checkListener(nil, p, time.Time{}); !errors.Is(err, errListenerNotTrusted) {
			t.Errorf("checkListener(port %q) = %v; want the fixed refusal", p, err)
		}
	}
	if err := checkListener(nil, "1433", time.Time{}); err != nil {
		t.Fatalf("a passing check on a valid port = %v", err)
	}
}

func TestThisPCAddress(t *testing.T) {
	old := ownAddrs
	t.Cleanup(func() { ownAddrs = old })
	own := []net.Addr{&net.IPNet{IP: net.ParseIP("10.1.2.3"), Mask: net.CIDRMask(24, 32)}, &net.IPAddr{IP: net.ParseIP("fe80::1")}}
	ownAddrs = func() ([]net.Addr, error) { return own, nil }
	for ip, want := range map[string]bool{
		"127.0.0.1": true, "127.5.5.5": true, "::1": true, "10.1.2.3": true, "fe80::1": true, "::ffff:10.1.2.3": true,
		"10.1.2.4": false, "192.168.1.9": false, "2001:db8::1": false,
	} {
		if got := thisPCAddress(net.ParseIP(ip)); got != want {
			t.Errorf("thisPCAddress(%s) = %v; want %v", ip, got, want)
		}
	}
	// Addresses that cannot be listed: check rather than skip.
	ownAddrs = func() ([]net.Addr, error) { return nil, errors.New("no list") }
	if !thisPCAddress(net.ParseIP("192.168.1.9")) {
		t.Fatal("an unlisted address must be checked when this PC's addresses cannot be read")
	}
}

func TestListenerCheckIsTheSharedRedisCheck(t *testing.T) {
	if reflect.ValueOf(defaultListenerCheck).Pointer() != reflect.ValueOf(bbredis.ConnTrustedSince).Pointer() {
		t.Fatal("the SQL listener check must be bbredis.ConnTrustedSince (one implementation for Redis, Mongo and SQL)")
	}
	if CodeListenerNotTrusted != "listener-not-trusted" || !ValidCode(CodeListenerNotTrusted) {
		t.Fatal("the fixed code changed or is not registered")
	}
}

// fakeSQLBrowser answers SQL Browser (UDP 1434 on loopback) with one instance INST on tcpPort, and counts the requests it got.
// It skips the test when 1434 cannot be bound (a real SQL Browser runs on this PC, or no rights).
func fakeSQLBrowser(t *testing.T, tcpPort int) *atomic.Int32 {
	t.Helper()
	pc, err := net.ListenPacket("udp4", "127.0.0.1:1434")
	if err != nil {
		t.Skipf("cannot listen on UDP 127.0.0.1:1434 (a SQL Browser may be running here): %v", err)
	}
	got := &atomic.Int32{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 1024)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if n == 0 {
				continue
			}
			got.Add(1)
			body := "ServerName;THISPC;InstanceName;INST;IsClustered;No;Version;16.0.1000.6;tcp;" + strconv.Itoa(tcpPort) + ";;"
			resp := binary.LittleEndian.AppendUint16([]byte{0x05}, uint16(len(body))) //nolint:gosec // a fixed reply of under 100 bytes
			resp = append(resp, body...)
			_, _ = pc.WriteTo(resp, from)
		}
	}()
	t.Cleanup(func() { _ = pc.Close(); <-done })
	return got
}

// SWP-1129-3 review MUST 1: a named instance asks SQL Browser over UDP before it dials TCP. The listener check (which reads the TCP
// table and refuses anything else) must not be run on that datagram, or no named instance could ever connect; the TCP connection
// to the port the browser named is still checked before any byte.
func TestNamedInstanceBrowserQueryIsNotRefusedAndItsTCPDialIsChecked(t *testing.T) {
	// The driver turns `.` into "localhost", and on a machine whose hosts file lists ::1 first the dial goes to [::1], where neither
	// fake listens. Both fakes are on 127.0.0.1, so "localhost" resolves there for this test (IPv6 loopback is not what it checks).
	oldLookup := lookupIP
	t.Cleanup(func() { lookupIP = oldLookup })
	lookupIP = func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.IPv4(127, 0, 0, 1)}}, nil
	}
	s := startSink(t, true)
	asked := fakeSQLBrowser(t, s.port())
	var mu sync.Mutex
	var checks []string
	fakeListenerCheck(t, func(c net.Conn, port int, _ time.Time) error {
		mu.Lock()
		defer mu.Unlock()
		checks = append(checks, c.LocalAddr().Network()+":"+strconv.Itoa(port))
		if _, ok := c.LocalAddr().(*net.TCPAddr); !ok { // what bbredis.ConnTrustedSince does with a non-TCP connection
			return bbredis.ErrUntrustedListener
		}
		return nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	db, err := OpenContext(ctx, ConnConfig{Server: `.\INST`})
	if err == nil {
		_ = db.Close()
		t.Fatal("the fake does not speak TDS; want a failed connect")
	}
	_, n, got := s.stop(1)
	mu.Lock()
	defer mu.Unlock()
	if asked.Load() == 0 {
		t.Fatalf("SQL Browser was never asked (checks %v, error %v): the UDP lookup was refused", checks, err)
	}
	want := "tcp:" + strconv.Itoa(s.port())
	if len(checks) == 0 || checks[0] != want {
		t.Fatalf("checks = %v; want only the TCP dial to the browser's port (%s)", checks, want)
	}
	for _, c := range checks {
		if c != want {
			t.Fatalf("the check ran on %s; want TCP connections only", c)
		}
	}
	if n == 0 || got[0] != 0x12 {
		t.Fatalf("the trusted TCP listener the browser named must get PRELOGIN (%d bytes)", n)
	}
}

// SWP-1129-3 review MUST 2: go-mssqldb answers a failed Connect with a typed-nil *mssql.Conn inside driver.Conn. When the connect
// budget ran out first, the abandoned attempt's cleanup called Close on that typed nil and the nil dereference killed the whole
// recorder process. This runs the REAL driver connector against a server that accepts and never answers.
func TestStalledConnectPastItsBudgetDoesNotCrashTheRecorder(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener: %v", err)
	}
	var held []net.Conn
	var hmu sync.Mutex
	acceptDone := make(chan struct{})
	go func() {
		defer close(acceptDone)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			hmu.Lock()
			held = append(held, c) // accepted, never answered
			hmu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-acceptDone
		hmu.Lock()
		for _, c := range held {
			_ = c.Close()
		}
		hmu.Unlock()
	})
	finished := make(chan struct{}, 64)
	old := orphanDone
	orphanDone = func() { finished <- struct{}{} }
	t.Cleanup(func() { orphanDone = old })

	// The driver also watches the context, so an attempt can end at the deadline on either side of the watchdog's select.
	// Only the abandoned side reaches the orphan closer, and which side wins is up to the scheduler. This is a smoke test: it tries a
	// few times and passes when no attempt went that way. The deterministic proof is
	// TestAbandonedConnectAnsweringWithTheDriversTypedNilIsNotClosed.
	port := ln.Addr().(*net.TCPAddr).Port
	for attempt := 0; attempt < 5; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		db, err := OpenContext(ctx, ConnConfig{Server: "127.0.0.1", Port: port})
		cancel()
		if err == nil {
			_ = db.Close()
			t.Fatal("a server that never answers cannot be connected to")
		}
		select {
		case <-finished: // an abandoned attempt ended and was cleaned up without a panic
			return
		case <-time.After(2 * time.Second): // this attempt ended on the caller's side; try again
		}
	}
	t.Log("no connect attempt was abandoned to the orphan closer on this run (scheduling); nothing crashed")
}

// The same crash without depending on which side of the select wins: the connector answers only after the budget is gone,
// with the driver's typed nil and an error.
func TestAbandonedConnectAnsweringWithTheDriversTypedNilIsNotClosed(t *testing.T) {
	finished := make(chan struct{}, 1)
	old := orphanDone
	orphanDone = func() { finished <- struct{}{} }
	t.Cleanup(func() { orphanDone = old })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	inner := lateTypedNilConnector{release: make(chan struct{})}
	if conn, err := connectGuarded(ctx, inner); err == nil || conn != nil {
		t.Fatalf("connectGuarded = %v, %v; want no connection and the budget's error", conn, err)
	}
	close(inner.release) // the watchdog has given up: only now does the connector answer
	select {
	case <-finished:
	case <-time.After(30 * time.Second):
		t.Fatal("the abandoned connect attempt never finished")
	}
}

type lateTypedNilConnector struct{ release chan struct{} }

func (c lateTypedNilConnector) Connect(context.Context) (driver.Conn, error) {
	<-c.release
	var typed *mssql.Conn
	return typed, errors.New("login failed")
}

func (lateTypedNilConnector) Driver() driver.Driver { return nil }

func TestIsNilConnSeesTheDriversTypedNil(t *testing.T) {
	var typed *guardedConn
	if !isNilConn(nil) || !isNilConn(typed) {
		t.Fatal("isNilConn must see nil and a typed nil pointer")
	}
	if isNilConn(&guardedConn{}) {
		t.Fatal("isNilConn called a real connection nil")
	}
}
