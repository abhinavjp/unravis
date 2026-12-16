package bbsql

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// SWP-1129-3: the SQL service sends nothing to a program on the local SQL port that is not the SQL Server service.

// defaultListenerCheck is the production check, kept before TestMain replaces it.
var defaultListenerCheck = listenerCheck

// TestMain lets the fake servers of this package (this test program, not a Windows service) pass the listener-owner check. The
// tests below that are about the check set their own fake and put this one back.
func TestMain(m *testing.M) {
	listenerCheck = func(net.Conn, int) error { return nil }
	os.Exit(m.Run())
}

func fakeListenerCheck(t *testing.T, f func(net.Conn, int) error) {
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
			fakeListenerCheck(t, func(c net.Conn, port int) error {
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
	fakeListenerCheck(t, func(net.Conn, int) error {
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
	fakeListenerCheck(t, func(net.Conn, int) error { return nil })
	for _, p := range []string{"", "x", "0", "65536", "-1"} {
		if err := checkListener(nil, p); !errors.Is(err, errListenerNotTrusted) {
			t.Errorf("checkListener(port %q) = %v; want the fixed refusal", p, err)
		}
	}
	if err := checkListener(nil, "1433"); err != nil {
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
	if reflect.ValueOf(defaultListenerCheck).Pointer() != reflect.ValueOf(bbredis.ConnTrusted).Pointer() {
		t.Fatal("the SQL listener check must be bbredis.ConnTrusted (one implementation for Redis, Mongo and SQL)")
	}
	if CodeListenerNotTrusted != "listener-not-trusted" || !ValidCode(CodeListenerNotTrusted) {
		t.Fatal("the fixed code changed or is not registered")
	}
}
