//go:build windows && (amd64 || arm64)

package capture

// Backlog: BL-823, BL-824.

import (
	"context"
	"encoding/json"
	"errors"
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

// testHost is a host whose private folder is the test's own and that has no watchdog.
func testHost(t *testing.T) Host {
	dir := t.TempDir()
	return Host{Private: func() (string, error) { return dir, nil }}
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
	h := testHost(t)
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
	res := RunNetwork(context.Background(), NewSession(h), NewIdentity(), MinSeconds, time.Now, nil)
	if d := time.Since(start); d > (MinSeconds+20)*time.Second {
		t.Errorf("a %d s capture took %v", MinSeconds, d)
	}
	if res.State != StateOK && res.State != StateIncomplete {
		t.Fatalf("the capture did not run: state %s, reason %q, %s", res.State, res.Reason, res.Say)
	}
	n := res.Network
	t.Logf("state %s, layout %s, events %d, lost %s/%s, not counted %d, programs %d", res.State, n.Layout, n.Events, known(n.LostEvents), known(n.LostBuffers), n.NotCounted, len(n.Programs))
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
	if n.LostEvents == nil || *n.LostEvents > 0 || *n.LostBuffers > 0 {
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
	if _, unlock, err := lockCapture(h); err != nil {
		t.Errorf("the capture lock is still held: %v", err)
	} else {
		unlock()
	}
	if res.MeasuredMs < (MinSeconds-2)*1000 || res.MeasuredMs > (MinSeconds+1)*1000 {
		t.Errorf("recorded for %d ms", res.MeasuredMs)
	}
	if found, _, err := stopByName(); err != nil || found {
		t.Errorf("a session was left behind: found %v, %v", found, err)
	}
}

// A session a crashed capture left behind is stopped by the next one, and a running capture refuses a second.
func TestWindowsOrphanAndBusy(t *testing.T) {
	needElevated(t)
	h := testHost(t)
	// Leave a session behind the way a killed process would: started, never stopped, no lock held.
	props := newProperties()
	var session uintptr
	if r, _, _ := procStartTrace.Call(uintptr(unsafePointer(&session)), uintptr(unsafePointer(sessionNamePtr)), uintptr(unsafePointer(props))); r != 0 {
		t.Fatalf("could not start the session to orphan: %d", r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	busy := make(chan error, 1)
	go func() {
		time.Sleep(700 * time.Millisecond)
		_, err := NewSession(h).Run(context.Background(), func() {}, func(uint16, []byte) {}, func(string) {})
		busy <- err
	}()
	stats, err := NewSession(h).Run(ctx, func() {}, func(uint16, []byte) {}, func(string) {})
	if err != nil || !stats.OrphanStopped {
		t.Errorf("the orphan was not taken over: %+v, %v", stats, err)
	}
	if err := <-busy; err != ErrBusy {
		t.Errorf("a second capture while one runs: %v", err)
	}
	if found, err := StopOrphan(h); err != nil || found {
		t.Errorf("after the run: found %v, %v", found, err)
	}
}

// The Defender side on whatever this machine has: the state must be one of the known ones and nothing private may be in the result.
func TestWindowsDefenderCapture(t *testing.T) {
	needElevated(t)
	h := testHost(t)
	r := NewDefenderRunner(h)
	svc, err := r.Service()
	if err != nil {
		t.Fatalf("the WinDefend service state could not be read: %v", err)
	}
	t.Logf("WinDefend: %s", svc)
	if testing.Short() {
		t.Skip("short: the recording itself is skipped")
	}
	res := RunDefender(context.Background(), r, MinSeconds, time.Now, nil)
	t.Logf("state %s, reason %q, incomplete %v: %s", res.State, res.Reason, res.Incomplete, res.Say)
	switch res.State {
	case StateOK, StateIncomplete:
		d := res.Defender
		t.Logf("mode %s, scans %s, %d programs, %d extensions, %d scan types", d.RunningMode, known(d.Scans), len(d.Processes), len(d.Extensions), len(d.ScanTypes))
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
	base, _ := h.Private()
	if left, _ := filepath.Glob(filepath.Join(base, runPrefix+"*")); len(left) != 0 {
		t.Errorf("the temporary recording was left behind: %v", left)
	}
}

// unsafePointer is unsafe.Pointer for the tests of this package.
func unsafePointer[T any](p *T) unsafe.Pointer { return unsafe.Pointer(p) } //nolint:gosec // test helper

// The lock is a file: one holder at a time, its process id is readable, and it is free again after a close. No rights needed.
func TestWindowsLockFile(t *testing.T) {
	h := testHost(t)
	base, unlock, err := lockCapture(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := lockCapture(h); !errors.Is(err, ErrBusy) {
		t.Errorf("a second holder: %v", err)
	}
	if got := lockHolder(base); got != uint32(os.Getpid()) { //nolint:gosec // a process id
		t.Errorf("holder %d, want %d", got, os.Getpid())
	}
	unlock()
	if _, unlock, err := lockCapture(h); err != nil {
		t.Errorf("after the close: %v", err)
	} else {
		unlock()
	}
	// Nobody outside the folder can hold the lock: the old named event has no meaning any more.
	name, _ := windows.UTF16PtrFromString(`Global\UnravisBlackboxCapture`)
	if ev, err := windows.CreateEvent(nil, 1, 0, name); err == nil {
		defer func() { _ = windows.CloseHandle(ev) }()
	}
	if _, unlock, err := lockCapture(h); err != nil {
		t.Errorf("a named event blocks a capture: %v", err)
	} else {
		unlock()
	}
}

// The real process start: cmd.exe of the system folder sees only the environment of recorderEnv, and a run that is stopped comes back
// quickly with what it started killed. No rights needed.
func TestWindowsRunInJob(t *testing.T) {
	f, err := readSystemFolders()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", `C:\planted;`+os.Getenv("PATH"))
	t.Setenv("PSModulePath", `C:\planted`)
	t.Setenv("UNRAVIS_PLANTED", "planted")
	dir := t.TempDir()
	out := &scriptOutput{limit: 1 << 16}
	cmd := filepath.Join(f.System, "cmd.exe")
	if err := runInJob(context.Background(), f, dir, 7, out, cmd, "/d", "/c", "set"); err != nil {
		t.Fatal(err)
	}
	text := string(out.bytes())
	if strings.Contains(strings.ToLower(text), "planted") || !strings.Contains(text, "UNRAVIS_CAPTURE_SECONDS=7") {
		t.Errorf("environment: %s", text)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	// cmd starts ping, which holds the output open: only the job ends both.
	err = runInJob(ctx, f, dir, 7, out, cmd, "/d", "/c", "ping -n 60 127.0.0.1")
	if d := time.Since(start); err == nil || d > 9*time.Second {
		t.Errorf("a stopped run came back after %v with %v", d, err)
	}
}

// The real Windows PowerShell loads the modules by full path in the environment of a capture. The script then records nothing: without
// rights or without Defender it answers with a failure or an off state, and either is an answer.
func TestWindowsScriptLoadsItsModules(t *testing.T) {
	f, err := readSystemFolders()
	if err != nil {
		t.Fatal(err)
	}
	ps := filepath.Join(f.System, "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(ps); err != nil {
		t.Skip("no Windows PowerShell")
	}
	text := DefenderScript[:strings.Index(DefenderScript, "  Import-Module ($modules + '\\Defender")] +
		"  $out.path = $env:PSModulePath\n  $out.wpr = @(Get-Command -All wpr.exe -ErrorAction SilentlyContinue | ForEach-Object { $_.Path })\n} catch { $out.failed = $true }\n$out | ConvertTo-Json -Compress\n"
	out := &scriptOutput{limit: 1 << 16}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := runInJob(ctx, f, t.TempDir(), 5, out, ps, "-NoLogo", "-NoProfile", "-NonInteractive", "-EncodedCommand", encodeScript(text)); err != nil {
		t.Fatalf("%v: %s", err, out.bytes())
	}
	var got struct {
		Failed bool     `json:"failed"`
		Path   string   `json:"path"`
		WPR    []string `json:"wpr"`
	}
	raw := string(out.bytes())
	if i := strings.Index(raw, "{"); i < 0 || json.Unmarshal([]byte(raw[i:]), &got) != nil || got.Failed {
		t.Fatalf("the modules did not load: %s", raw)
	}
	if !strings.EqualFold(got.Path, f.System+`\WindowsPowerShell\v1.0\Modules`) {
		t.Errorf("module path: %s", got.Path)
	}
	for _, p := range got.WPR {
		if !strings.HasPrefix(strings.ToLower(p), strings.ToLower(f.System)) {
			t.Errorf("wpr.exe found outside the system folder: %s", p)
		}
	}
}

// The real recorder answers a cancel when nothing records with the code this capture expects.
func TestWindowsCancelWithNothingRecording(t *testing.T) {
	needElevated(t)
	f, err := readSystemFolders()
	if err != nil {
		t.Fatal(err)
	}
	if !recorderPresent(f) {
		t.Skip("no wpr.exe on this machine")
	}
	if got := cancelRecorder(t.TempDir()); got == leftUnknown {
		t.Error("wpr -cancel gave an exit code this capture does not know")
	}
}
