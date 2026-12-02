//go:build windows

package keeper

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// growStack forces the calling goroutine's stack to grow (about 1 MB of frames), so Go copies the whole stack to a new place.
//
//go:noinline
func growStack(n int) byte {
	var pad [4096]byte
	pad[n%len(pad)] = byte(n)
	if n == 0 {
		return pad[0]
	}
	return growStack(n-1) + pad[n%len(pad)]
}

// stackMoveHook makes the accepting goroutine move its own stack while its ConnectNamedPipe is pending. Install it before Accept runs;
// the returned func waits until it has done so. Before the BL-873 fix this left the kernel holding the address of a dead stack copy
// (the Overlapped was on the stack).
func stackMoveHook(t *testing.T) (waitMoved func()) {
	t.Helper()
	moved := make(chan struct{}, 1)
	hook := func() {
		growStack(256)
		select {
		case moved <- struct{}{}:
		default: // a reused instance connects again; nobody waits for that signal
		}
	}
	connectPendingHook.Store(&hook)
	t.Cleanup(func() { connectPendingHook.Store(nil) })
	return func() {
		t.Helper()
		select {
		case <-moved:
		case <-time.After(10 * time.Second): // winok: a give-up limit, not a proof of ordering
			t.Fatal("Accept never reached the pending connect")
		}
	}
}

// failWithStacks ends the test with every goroutine's stack in the message, so a hang shows where it is stuck.
func failWithStacks(t *testing.T, what string) {
	t.Helper()
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	t.Fatalf("%s did not finish in 10 s (BL-873: a pending connect lost its Overlapped when the stack moved); goroutines:\n%s", what, buf)
}

func listenForStackTest(t *testing.T) (Listener, string) {
	t.Helper()
	name := testPipeName(t)
	tok := windows.GetCurrentProcessToken()
	u, err := tok.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	l, err := ListenPipe(name, personOwnedPipe(t, u))
	if err != nil {
		t.Fatal(err)
	}
	return l, name
}

type acceptResult struct {
	c   Conn
	err error
}

// TestCloseWithPendingConnectAfterStackMove: Close must stop an Accept that waits for a client even when the accepting goroutine's stack
// moved after the connect began (the CI hang of BL-745 in pipesec: CancelIoEx found nothing and GetOverlappedResult never returned).
func TestCloseWithPendingConnectAfterStackMove(t *testing.T) {
	waitMoved := stackMoveHook(t)
	l, _ := listenForStackTest(t)
	res := make(chan acceptResult, 1)
	go func() { c, err := l.Accept(); res <- acceptResult{c, err} }()
	waitMoved()
	closed := make(chan struct{})
	go func() { l.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(10 * time.Second): // winok: a give-up limit, not a proof of ordering
		failWithStacks(t, "Close")
	}
	select {
	case r := <-res:
		if !errors.Is(r.err, ErrListenerClosed) {
			t.Fatalf("Accept after Close: conn %v, err %v; want ErrListenerClosed", r.c, r.err)
		}
	case <-time.After(10 * time.Second): // winok: a give-up limit, not a proof of ordering
		failWithStacks(t, "Accept after Close")
	}
}

// TestClientServedAfterStackMove: a client that connects while the accepting goroutine's stack has moved is still accepted.
func TestClientServedAfterStackMove(t *testing.T) {
	waitMoved := stackMoveHook(t)
	l, name := listenForStackTest(t)
	defer l.Close()
	res := make(chan acceptResult, 1)
	go func() { c, err := l.Accept(); res <- acceptResult{c, err} }()
	waitMoved()
	dialed := make(chan error, 1)
	go func() {
		cc, err := PipeDialer{Name: name}.Dial(context.Background())
		if err == nil {
			cc.Close()
		}
		dialed <- err
	}()
	select {
	case r := <-res:
		if r.err != nil {
			t.Fatalf("Accept: %v", r.err)
		}
		r.c.Close()
	case <-time.After(15 * time.Second): // winok: a give-up limit, not a proof of ordering
		failWithStacks(t, "Accept")
	}
	select {
	case err := <-dialed:
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
	case <-time.After(15 * time.Second): // winok: a give-up limit, not a proof of ordering
		failWithStacks(t, "the dial")
	}
}
