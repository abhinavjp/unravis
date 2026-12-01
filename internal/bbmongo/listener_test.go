package bbmongo

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"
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

func withListenerCheck(t *testing.T, f func(net.Conn, int) error) {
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
	withListenerCheck(t, func(net.Conn, int) error { return errors.New("not a service") })
	err := runHello(t, port, "SCRAM-SHA-256")
	if !IsUntrusted(err) {
		t.Fatalf("err = %v, want an untrusted listener", err)
	}
	time.Sleep(100 * time.Millisecond)
	if n := got.Load(); n != 0 {
		t.Fatalf("an untrusted listener received %d bytes", n)
	}
}

func TestTrustedListenerIsSentTheLogin(t *testing.T) {
	port, got := countingServer(t)
	var checkedPort int
	withListenerCheck(t, func(_ net.Conn, p int) error { checkedPort = p; return nil })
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

func TestIsUntrustedSeesAWrappedError(t *testing.T) {
	if !IsUntrusted(errors.Join(errors.New("driver"), ErrUntrustedListener)) || IsUntrusted(ErrUnreachable) || IsUntrusted(nil) {
		t.Fatal("IsUntrusted does not follow errors.Is")
	}
	if classify(ErrUntrustedListener) != ErrUntrustedListener {
		t.Fatal("classify lost the untrusted listener")
	}
}
