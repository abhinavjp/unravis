package bbsql

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// SWP-1126-2 review: the SQL dialer gives the listener-owner check the time its dial began, not the time of the check, so a
// process that started while the connection was being made is refused.
func TestSWP11262SQLDialerGivesTheCheckItsDialStart(t *testing.T) {
	s := startByteSink(t)
	var since, checkAt time.Time
	fakeListenerCheck(t, func(_ net.Conn, _ int, dialStart time.Time) error {
		since, checkAt = dialStart, time.Now()
		return bbredis.ErrUntrustedListener
	})
	before := time.Now()
	_, err := loopbackDialer{}.DialContext(context.Background(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(s.port())))
	if !errors.Is(err, errListenerNotTrusted) {
		t.Fatalf("err = %v, want the fixed refusal", err)
	}
	s.stop(1)
	if since.IsZero() || since.Before(before) || since.After(checkAt) {
		t.Fatalf("dial start %v must lie between the call (%v) and the check (%v)", since, before, checkAt)
	}
}

// SWP-1126-2 review: a typed ::1 is still refused before any connection (errIPv6ThisPC, unchanged). But "localhost" may
// resolve to ::1, and that connection reaches the listener-owner check over IPv6: the check's verdict alone decides, with
// nothing sent when it refuses.
func TestSWP11262IPv6LoopbackConnectionIsJudgedByTheTrustRule(t *testing.T) {
	if CheckLocalTarget("::1") != errIPv6ThisPC {
		t.Fatal("a typed ::1 must stay refused before any connection")
	}
	if err := CheckLocalTarget("localhost"); err != nil {
		t.Fatalf("localhost: %v", err)
	}

	// The check is given the [::1] connection itself and its verdict alone decides (no IPv6 socket needed for this part).
	v6 := v6Conn{local: &net.TCPAddr{IP: net.IPv6loopback, Port: 51000}, remote: &net.TCPAddr{IP: net.IPv6loopback, Port: 1433}}
	for _, trusted := range []bool{true, false} {
		var seen net.Addr
		fakeListenerCheck(t, func(c net.Conn, p int, _ time.Time) error {
			seen = c.RemoteAddr()
			if p != 1433 || !trusted {
				return bbredis.ErrUntrustedListener
			}
			return nil
		})
		err := checkListener(v6, "1433", time.Now())
		if seen == nil || seen.String() != "[::1]:1433" {
			t.Fatalf("trusted=%v: the check saw %v, want the [::1] connection", trusted, seen)
		}
		if trusted && err != nil {
			t.Fatalf("a trusted owner over ::1 must pass: %v", err)
		}
		if !trusted && !errors.Is(err, errListenerNotTrusted) {
			t.Fatalf("an untrusted owner over ::1 must be refused: %v", err)
		}
	}

}

// The same through the real dialer, where this machine has an IPv6 loopback: "localhost" resolving to ::1 is dialed and
// checked over IPv6, and nothing is sent when the check refuses.
func TestSWP11262LocalhostOverIPv6IsDialedAndChecked(t *testing.T) {
	ln, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("no IPv6 loopback here: %v", err)
	}
	var got atomic.Int64
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
				n, _ := io.Copy(io.Discard, c)
				got.Add(n)
			}()
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	port := ln.Addr().(*net.TCPAddr).Port

	oldLookup := lookupIP
	t.Cleanup(func() { lookupIP = oldLookup })
	lookupIP = func(context.Context, string) ([]net.IPAddr, error) { return []net.IPAddr{{IP: net.IPv6loopback}}, nil }

	for _, trusted := range []bool{true, false} {
		var seen string
		fakeListenerCheck(t, func(c net.Conn, p int, _ time.Time) error {
			seen = c.RemoteAddr().String()
			if p != port {
				t.Errorf("checked port %d, want %d", p, port)
			}
			if !trusted {
				return bbredis.ErrUntrustedListener
			}
			return nil
		})
		conn, derr := loopbackDialer{}.DialContext(context.Background(), "tcp", net.JoinHostPort("localhost", strconv.Itoa(port)))
		if seen != net.JoinHostPort("::1", strconv.Itoa(port)) {
			t.Fatalf("trusted=%v: the check saw %q, want the [::1] connection", trusted, seen)
		}
		if trusted {
			if derr != nil {
				t.Fatalf("a trusted owner over ::1 must pass: %v", derr)
			}
			_ = conn.Close()
			continue
		}
		if !errors.Is(derr, errListenerNotTrusted) || conn != nil {
			t.Fatalf("an untrusted owner over ::1 must be refused: %v", derr)
		}
	}
	time.Sleep(100 * time.Millisecond) // winok: proving nothing arrives; a slow runner can only make it pass later
	if n := got.Load(); n != 0 {
		t.Fatalf("%d bytes reached the [::1] listener; the dialer itself sends nothing", n)
	}
}

// v6Conn is a net.Conn that only knows its two addresses (the check reads nothing else).
type v6Conn struct {
	net.Conn
	local, remote net.Addr
}

func (c v6Conn) LocalAddr() net.Addr  { return c.local }
func (c v6Conn) RemoteAddr() net.Addr { return c.remote }
