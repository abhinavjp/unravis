//go:build windows && (amd64 || arm64)

package capture

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsStructSizes(t *testing.T) {
	if !structSizesOK() {
		t.Fatal("a Windows structure does not have the size evntrace.h gives it")
	}
}

func needElevated(t *testing.T) {
	t.Helper()
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("not elevated: an event session needs administrator rights")
	}
}

// A known transfer over the loopback interface, inside this test process, must show up under this test program's name with a
// plausible number of bytes: the real session, the real provider, the real name lookup.
func TestWindowsNetworkCaptureCountsAKnownTransfer(t *testing.T) {
	needElevated(t)
	const want = 8 << 20
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skipf("no loopback listener: %v", err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		_, _ = io.Copy(io.Discard, c)
		_ = c.Close()
	}()
	// The transfer starts a second after the session and ends well before it stops.
	go func() {
		time.Sleep(1500 * time.Millisecond)
		c, err := net.Dial("tcp4", ln.Addr().String())
		if err != nil {
			return
		}
		buf := make([]byte, 64<<10)
		for sent := 0; sent < want; sent += len(buf) {
			if _, err := c.Write(buf); err != nil {
				break
			}
		}
		_ = c.Close()
	}()

	start := time.Now()
	res := RunNetwork(context.Background(), NewSession(nil), NewIdentity(), MinSeconds, time.Now)
	if d := time.Since(start); d > (MinSeconds+20)*time.Second {
		t.Errorf("a %d s capture took %v", MinSeconds, d)
	}
	if res.State != StateOK && res.State != StateIncomplete {
		t.Fatalf("the capture did not run: state %s, reason %q, %s", res.State, res.Reason, res.Say)
	}
	n := res.Network
	t.Logf("state %s, layout %s, events %d, lost %d/%d, not counted %d, programs %d", res.State, n.Layout, n.Events, n.LostEvents, n.LostBuffers, n.NotCounted, len(n.Programs))
	exe, _ := os.Executable()
	me := program(n, filepath.Base(exe))
	t.Logf("this program: %+v", me)
	if n.Layout != "verified" {
		t.Errorf("the event layout was not read from the provider's manifest: %s", n.Layout)
	}
	if n.NotCounted != 0 {
		t.Errorf("%d events were not counted", n.NotCounted)
	}
	// This process is both ends, so it sent and received the transfer. Lost events only make the totals smaller.
	low := uint64(want * 9 / 10)
	if n.LostEvents > 0 || n.LostBuffers > 0 {
		low = 1
	}
	if me.SentBytes < low || me.SentBytes > 2*want || me.ReceivedBytes < low || me.ReceivedBytes > 2*want {
		t.Errorf("sent %d and received %d bytes for a transfer of %d", me.SentBytes, me.ReceivedBytes, want)
	}
	data, _ := json.Marshal(res)
	for _, bad := range []string{"127.0.0.1", `\\`, ln.Addr().String()} {
		if strings.Contains(string(data), bad) {
			t.Errorf("the result holds %q", bad)
		}
	}
	// Nothing is left running, and a second capture can start at once.
	if lockHeld() {
		t.Error("the capture lock is still held")
	}
	if found, _, err := stopByName(); err != nil || found {
		t.Errorf("a session was left behind: found %v, %v", found, err)
	}
}

// A session a crashed capture left behind is stopped by the next one, and a running capture refuses a second.
func TestWindowsOrphanAndBusy(t *testing.T) {
	needElevated(t)
	// Leave a session behind the way a killed process would: started, never stopped, no lock held.
	props := newProperties()
	var session uintptr
	if r, _, _ := procStartTrace.Call(uintptr(unsafePointer(&session)), uintptr(unsafePointer(sessionNamePtr)), uintptr(unsafePointer(props))); r != 0 {
		t.Fatalf("could not start the session to orphan: %d", r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	busy := make(chan error, 1)
	go func() {
		time.Sleep(700 * time.Millisecond)
		_, err := NewSession(nil).Run(context.Background(), func(uint16, []byte) {}, func(string) {})
		busy <- err
	}()
	stats, err := NewSession(nil).Run(ctx, func(uint16, []byte) {}, func(string) {})
	if err != nil || !stats.OrphanStopped {
		t.Errorf("the orphan was not taken over: %+v, %v", stats, err)
	}
	if err := <-busy; err != ErrBusy {
		t.Errorf("a second capture while one runs: %v", err)
	}
	if found, err := StopOrphan(); err != nil || found {
		t.Errorf("after the run: found %v, %v", found, err)
	}
}

// The Defender side on whatever this machine has: the state must be one of the known ones and nothing private may be in the result.
func TestWindowsDefenderCapture(t *testing.T) {
	needElevated(t)
	r := NewDefenderRunner()
	svc, err := r.Service()
	if err != nil {
		t.Fatalf("the WinDefend service state could not be read: %v", err)
	}
	t.Logf("WinDefend: %s", svc)
	if testing.Short() {
		t.Skip("short: the recording itself is skipped")
	}
	res := RunDefender(context.Background(), r, MinSeconds, time.Now)
	t.Logf("state %s, reason %q, incomplete %v: %s", res.State, res.Reason, res.Incomplete, res.Say)
	switch res.State {
	case StateOK, StateIncomplete:
		d := res.Defender
		t.Logf("mode %s, scans %d, %d programs, %d extensions, %d scan types", d.RunningMode, d.Scans, len(d.Processes), len(d.Extensions), len(d.ScanTypes))
	case StateAbsent, StateOff:
	case StateFailed:
		// A machine whose Defender is too old for a timed recording, or whose cmdlets do not answer, is a known state, not a pass:
		// the log line above says which.
		if res.Reason == "no-answer" || res.Reason == "other" {
			t.Errorf("the script gave no usable answer")
		}
	default:
		t.Errorf("unexpected state %s", res.State)
	}
	data, _ := json.Marshal(res)
	if strings.Contains(string(data), `\\`) || strings.Contains(string(data), ":/") {
		t.Errorf("the result holds a path: %s", data)
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "unravis-capture-*")); len(left) != 0 {
		t.Errorf("the temporary recording was left behind: %v", left)
	}
}

// unsafePointer is unsafe.Pointer for the tests of this package.
func unsafePointer[T any](p *T) unsafe.Pointer { return unsafe.Pointer(p) } //nolint:gosec // test helper
