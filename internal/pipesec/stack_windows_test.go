//go:build windows

package pipesec

import (
	"runtime"
	"testing"
	"time"

	"api-audit-explorer/internal/pipesec/pipesectest"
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

// stackMoveHook makes every instance goroutine move its own stack while its ConnectNamedPipe is pending. Install it before Listen, so no
// instance can pass the hook point first; the returned func waits until `instances` of them have done it. Before the BL-745 fix this left
// the kernel holding the address of a dead stack copy (the Overlapped was on the stack).
func stackMoveHook(t *testing.T, instances int) (waitMoved func()) {
	t.Helper()
	moved := make(chan struct{}, instances)
	hook := func() {
		growStack(256)
		select {
		case moved <- struct{}{}:
		default: // a recycled instance connects again; nobody waits for that signal
		}
	}
	connectPendingHook.Store(&hook)
	t.Cleanup(func() { connectPendingHook.Store(nil) })
	return func() {
		t.Helper()
		for range instances {
			select {
			case <-moved:
			case <-time.After(10 * time.Second): // winok: a give-up limit, not a proof of ordering
				t.Fatal("an instance never reached the pending connect")
			}
		}
	}
}

// failWithStacks ends the test with every goroutine's stack in the message, so a hang shows where it is stuck.
func failWithStacks(t *testing.T, what string) {
	t.Helper()
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]
	t.Fatalf("%s did not finish in 10 s (BL-745: a pending connect lost its Overlapped when the stack moved); goroutines:\n%s", what, buf)
}

// closeWithin closes l and fails the test, with goroutine stacks, when Close does not return in time.
func closeWithin(t *testing.T, l interface{ Close() error }) {
	t.Helper()
	done := make(chan struct{})
	go func() { l.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second): // winok: a give-up limit, not a proof of ordering
		failWithStacks(t, "Close")
	}
}

// TestCloseWithPendingConnectAfterStackMove: Close must stop an instance that waits for a client even when its stack moved after the
// connect began (the CI hang of BL-745: CancelIoEx found nothing and GetOverlappedResult never returned).
func TestCloseWithPendingConnectAfterStackMove(t *testing.T) {
	name := pipesectest.Name(t)
	waitMoved := stackMoveHook(t, 2)
	l, err := Listen(ListenConfig{Name: name, Policy: selfPolicy(t), MaxInstances: 2})
	if err != nil {
		t.Fatal(err)
	}
	waitMoved()
	closeWithin(t, l)
}

// TestClientServedAfterStackMove: a client that connects to an instance whose stack moved while it waited is still accepted and served.
func TestClientServedAfterStackMove(t *testing.T) {
	name := pipesectest.Name(t)
	waitMoved := stackMoveHook(t, 1)
	l, err := Listen(ListenConfig{Name: name, Policy: selfPolicy(t), MaxInstances: 1})
	if err != nil {
		t.Fatal(err)
	}
	go echo(l)
	waitMoved()
	finished := make(chan struct{})
	go func() { defer close(finished); roundTrip(t, name, "hello") }()
	select {
	case <-finished:
	case <-time.After(15 * time.Second): // winok: a give-up limit, not a proof of ordering
		failWithStacks(t, "the round trip")
	}
	closeWithin(t, l)
}
