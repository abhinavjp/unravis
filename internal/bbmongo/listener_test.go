package bbmongo

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/x/mongo/driver/auth"
)

// countingServer listens on 127.0.0.1 and counts the bytes clients send; it never answers.
func countingServer(t *testing.T) (port int, received *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback listener: " + err.Error())
	}
	received = new(atomic.Int64)
	go func() {
		for {
			c, aerr := ln.Accept()
			if aerr != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				buf := make([]byte, 4096)
				for {
					n, rerr := c.Read(buf)
					received.Add(int64(n))
					if rerr != nil {
						return
					}
				}
			}()
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().(*net.TCPAddr).Port, received
}

func withListenerCheck(t *testing.T, f func(net.Conn, int, time.Time) error) {
	t.Helper()
	old := ListenerCheck
	ListenerCheck = f
	t.Cleanup(func() { ListenerCheck = old })
}

func runHello(t *testing.T, port int, mech string) error {
	t.Helper()
	cl, err := NewClient(Credential{User: plantedUser, Password: plantedPass, Host: "127.0.0.1", Port: port, Mech: mech})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	defer cl.Close(context.Background())
	_, err = cl.Run(ctx, CmdHello)
	return err
}

func TestUntrustedListenerGetsNoBytesAndIsReported(t *testing.T) {
	port, got := countingServer(t)
	withListenerCheck(t, func(net.Conn, int, time.Time) error { return errors.New("not a service") })
	err := runHello(t, port, "SCRAM-SHA-256")
	if !IsUntrusted(err) {
		t.Fatalf("err = %v, want an untrusted listener", err)
	}
	time.Sleep(100 * time.Millisecond) // winok: proving that nothing arrives, so a short wait is the only way; a slow runner can only make it pass later, never fail
	if n := got.Load(); n != 0 {
		t.Fatalf("an untrusted listener received %d bytes", n)
	}
}

func TestTrustedListenerIsSentTheLogin(t *testing.T) {
	port, got := countingServer(t)
	var checkedPort int
	withListenerCheck(t, func(_ net.Conn, p int, _ time.Time) error { checkedPort = p; return nil })
	err := runHello(t, port, "SCRAM-SHA-256")
	if IsUntrusted(err) {
		t.Fatalf("a trusted listener was reported untrusted: %v", err)
	}
	if checkedPort != port {
		t.Fatalf("the check saw port %d, want %d", checkedPort, port)
	}
	if got.Load() == 0 {
		t.Fatal("nothing was sent to a trusted listener")
	}
}

// A refusal, then a good dial, then a login failure reads as a refused login, not as an untrusted program.
func TestRefusalDoesNotColourALaterAuthError(t *testing.T) {
	port, _ := countingServer(t)
	d := newDialer()
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	withListenerCheck(t, func(net.Conn, int, time.Time) error { return errors.New("not a service") })
	if _, err := d.DialContext(context.Background(), "tcp", addr); !IsUntrusted(err) || !d.untrusted.Load() {
		t.Fatalf("refused dial: err=%v flag=%v", err, d.untrusted.Load())
	}
	ListenerCheck = func(net.Conn, int, time.Time) error { return nil }
	conn, err := d.DialContext(context.Background(), "tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if d.untrusted.Load() {
		t.Fatal("the flag survived a good dial")
	}
	d.untrusted.Store(true) // even a stale flag must not hide an answer from the server
	cl := &Client{ceiling: 64, dialer: d}
	cl.exec = func(context.Context, string, bson.D) (bson.Raw, error) { return nil, &auth.Error{} }
	if _, err := cl.Run(context.Background(), CmdPing); !errors.Is(err, ErrAuthRefused) {
		t.Fatalf("err = %v, want a refused login", err)
	}
	cl.exec = func(context.Context, string, bson.D) (bson.Raw, error) { return nil, errors.New("selection timeout") }
	if _, err := cl.Run(context.Background(), CmdPing); !IsUntrusted(err) {
		t.Fatalf("err = %v, want not trusted for a connection failure with the flag set", err)
	}
}

func TestIsUntrustedSeesAWrappedError(t *testing.T) {
	if !IsUntrusted(errors.Join(errors.New("driver"), ErrUntrustedListener)) || IsUntrusted(ErrUnreachable) || IsUntrusted(nil) {
		t.Fatal("IsUntrusted does not follow errors.Is")
	}
	if classify(ErrUntrustedListener) != ErrUntrustedListener {
		t.Fatal("classify lost the untrusted listener")
	}
}

// BL-1040: exercise the dialer handed to the driver, including an attempted dial to a different local member.
func TestBL1040DriverDialerAllowsOnlyPinnedEndpoint(t *testing.T) {
	fakeMachine(t, map[string][]string{
		"db.example.test":    {"2001:db8::1", "203.0.113.9", "203.0.113.8"},
		"mixed.example.test": {"127.0.0.1", "203.0.113.9"},
	}, nil)
	checks := 0
	withListenerCheck(t, func(net.Conn, int, time.Time) error {
		checks++
		return ErrUntrustedListener
	})
	var dials []string
	d := newDialer()
	d.dial = func(_ context.Context, network, address string) (net.Conn, error) {
		dials = append(dials, network+" "+address)
		conn, peer := net.Pipe()
		_ = peer.Close()
		return conn, nil
	}
	c := goodCredential()
	c.AcceptedRemote = Address(c.Host, c.Port)
	opts := clientOptionsWith(c, d)
	if opts.Direct == nil || !*opts.Direct || opts.TLSConfig == nil || opts.TLSConfig.InsecureSkipVerify || opts.TLSConfig.ServerName != c.Host {
		t.Fatal("the pinned client changed direct mode or certificate verification")
	}
	conn, err := opts.Dialer.DialContext(t.Context(), "tcp", c.AcceptedRemote)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	for _, target := range []string{"other.example.test:27017", "db.example.test:27018", "127.0.0.1:27017", "mongodb+srv://db.example.test"} {
		if conn, err := opts.Dialer.DialContext(t.Context(), "tcp", target); conn != nil || !IsUntrusted(err) {
			t.Errorf("%s: want refusal, got %v", target, err)
		}
	}
	if checks != 0 || len(dials) != 1 || dials[0] != "tcp4 203.0.113.9:27017" {
		t.Fatalf("listener checks %d, dials %v", checks, dials)
	}
	c.AcceptedRemote = "other.example.test:27017"
	if client, err := NewClient(c); client != nil || !IsUntrusted(err) {
		t.Fatalf("a pin for another host was accepted: %v", err)
	}
	c.Host, c.AcceptedRemote = "mixed.example.test", "mixed.example.test:27017"
	if conn, err := clientOptionsWith(c, d).Dialer.DialContext(t.Context(), "tcp", c.AcceptedRemote); conn != nil || !IsUntrusted(err) || checks != 1 {
		t.Fatalf("the selected local listener did not get checked: checks=%d err=%v", checks, err)
	}
}

// BL-1040: a different endpoint requested by the real driver cannot get a socket.
func TestBL1040DriverRequestedDifferentMemberIsRefused(t *testing.T) {
	c := goodCredential()
	c.AcceptedRemote = Address(c.Host, c.Port)
	d := newDialer()
	var dialed atomic.Bool
	d.dial = func(context.Context, string, string) (net.Conn, error) {
		dialed.Store(true)
		return nil, ErrUnreachable
	}
	// Simulate the driver requesting a different member by substituting its seed.
	client, err := mongo.Connect(clientOptionsWith(c, d).SetHosts([]string{"localhost:27018"}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Disconnect(context.Background()) }()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := client.Ping(ctx, nil); err == nil || !d.untrusted.Load() || dialed.Load() {
		t.Fatalf("driver dial did not fail closed: err=%v, refused=%v, opened socket=%v", err, d.untrusted.Load(), dialed.Load())
	}
}
