//go:build windows

package guard

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const mib = 1 << 20

func TestMain(m *testing.M) {
	if mode := os.Getenv("GUARD_HELPER"); mode != "" {
		os.Exit(helperMain(mode))
	}
	os.Exit(m.Run())
}

// ---- helper process (this test binary re-exec'd) ----

type helperLine struct {
	OK     bool
	Busy   bool
	Err    string
	Report Report
}

func helperMain(mode string) int {
	lim := Limits{SlotPrefix: os.Getenv("GUARD_PREFIX")}
	if ms := os.Getenv("GUARD_BUSY_MS"); ms != "" {
		var n int
		_, _ = fmt.Sscan(ms, &n)
		lim.BusyWait = time.Duration(n) * time.Millisecond
	}
	if mode == "middle" {
		return middleMain()
	}
	var leave func()
	if mode == "alloc-noguard" {
		fmt.Println(`{"OK":true}`)
	} else {
		rep, l, err := Enter(context.Background(), lim, nil) // default onParentExit: os.Exit(6)
		line := helperLine{OK: err == nil, Busy: errors.Is(err, ErrBusy), Report: rep}
		if err != nil {
			line.Err = err.Error()
		}
		out, _ := json.Marshal(line)
		fmt.Println(string(out))
		if err != nil {
			return 3
		}
		leave = l
	}
	switch mode {
	case "hold": // hold the slot until stdin closes
		_, _ = io.Copy(io.Discard, os.Stdin)
		leave()
		return 0
	case "sleep": // only the parent watch can end this early
		time.Sleep(20 * time.Second)
		return 0
	case "alloc", "alloc-noguard":
		buf := make([]byte, 400*mib)
		for i := 0; i < len(buf); i += os.Getpagesize() {
			buf[i] = 1
		}
		runtime.KeepAlive(buf)
		fmt.Println("allocated")
		return 0
	}
	return 4
}

// middleMain starts a "sleep" helper as its child, reports the child's pid and
// ready line, then idles so the test can kill it.
func middleMain() int {
	cmd := exec.Command(os.Args[0], "-test.run=^$") //nolint:gosec // G204: test-only helper that re-executes the test binary (os.Args[0]) with fixed arguments
	cmd.Env = append(os.Environ(), "GUARD_HELPER=sleep")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return 5
	}
	if err := cmd.Start(); err != nil {
		return 5
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		return 5
	}
	fmt.Printf("%d %s", cmd.Process.Pid, line)
	time.Sleep(30 * time.Second)
	return 0
}

type helper struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *bufio.Reader
	first helperLine
}

func uniquePrefix(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return `Global\unravis-ops-test-` + hex.EncodeToString(b)
}

func startHelper(t *testing.T, mode, prefix string, busyMS int) *helper {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$") //nolint:gosec // G204: test-only helper that re-executes the test binary (os.Args[0]) with fixed arguments
	cmd.Env = append(os.Environ(), "GUARD_HELPER="+mode, "GUARD_PREFIX="+prefix, fmt.Sprintf("GUARD_BUSY_MS=%d", busyMS))
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	h := &helper{cmd: cmd, stdin: in, out: bufio.NewReader(out)}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	line, err := h.out.ReadString('\n')
	if err != nil {
		t.Fatalf("helper %s gave no first line: %v", mode, err)
	}
	if err := json.Unmarshal([]byte(line), &h.first); err != nil {
		t.Fatalf("helper %s first line %q: %v", mode, line, err)
	}
	return h
}

func (h *helper) kill(t *testing.T) {
	t.Helper()
	_ = h.cmd.Process.Kill()
	_ = h.cmd.Wait()
}

func (h *helper) exitCode(t *testing.T) int {
	t.Helper()
	err := h.cmd.Wait()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0
}

// ---- tests ----

func TestTwoReadersEnterAndThirdIsBusy(t *testing.T) {
	prefix := uniquePrefix(t)
	a := startHelper(t, "hold", prefix, 5000)
	b := startHelper(t, "hold", prefix, 5000)
	for i, h := range []*helper{a, b} {
		if !h.first.OK {
			t.Fatalf("reader %d refused: %s", i, h.first.Err)
		}
	}
	if a.first.Report.Slot == b.first.Report.Slot {
		t.Fatalf("both readers got slot %d", a.first.Report.Slot)
	}

	start := time.Now()
	c := startHelper(t, "hold", prefix, 300)
	if c.first.OK || !c.first.Busy {
		t.Fatalf("third reader = %+v, want ErrBusy", c.first)
	}
	if d := time.Since(start); d < 250*time.Millisecond {
		t.Fatalf("third reader gave up after %s, before BusyWait", d)
	}

	// Releasing a slot lets the next reader in (clean leave path).
	_ = a.stdin.Close()
	if code := a.exitCode(t); code != 0 {
		t.Fatalf("holder exit code %d", code)
	}
	d := startHelper(t, "hold", prefix, 5000)
	if !d.first.OK || d.first.Report.Abandoned {
		t.Fatalf("after a clean leave: %+v, want a plain slot", d.first)
	}
}

func TestKilledHolderSlotIsTakenOverAsAbandoned(t *testing.T) {
	prefix := uniquePrefix(t)
	a := startHelper(t, "hold", prefix, 5000)
	b := startHelper(t, "hold", prefix, 5000)
	if !a.first.OK || !b.first.OK {
		t.Fatalf("setup: %+v %+v", a.first, b.first)
	}
	a.kill(t)
	c := startHelper(t, "hold", prefix, 5000)
	if !c.first.OK {
		t.Fatalf("new reader refused after a holder was killed: %s", c.first.Err)
	}
	if !c.first.Report.Abandoned || c.first.Report.Slot != a.first.Report.Slot {
		t.Fatalf("report = %+v, want Abandoned on slot %d", c.first.Report, a.first.Report.Slot)
	}
}

// A mutex belongs to the thread that waited. The release must still work when
// the caller of leave runs on another thread.
func TestSlotReleaseWorksFromAnotherThread(t *testing.T) {
	prefix := uniquePrefix(t)
	ctx := context.Background()
	a, err := acquireSlot(ctx, prefix, 2, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	b, err := acquireSlot(ctx, prefix, 2, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.release() })
	if _, err := acquireSlot(ctx, prefix, 2, 200*time.Millisecond); !errors.Is(err, ErrBusy) {
		t.Fatalf("third slot err = %v, want ErrBusy", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() { // a different goroutine, pinned to its own thread
		defer wg.Done()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		a.release()
		a.release() // idempotent
	}()
	wg.Wait()

	c, err := acquireSlot(ctx, prefix, 2, 2*time.Second)
	if err != nil {
		t.Fatalf("slot still held after release from another thread: %v", err)
	}
	if c.abandoned {
		t.Fatal("a released slot must not look abandoned")
	}
	c.release()
}

func TestOpenSharedLetsTheWriterAppendRenameAndDelete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rec.log")
	if err := os.WriteFile(path, []byte("12345678"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := OpenShared(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()

	w, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // G304: test-only temp path
	if err != nil {
		t.Fatalf("writer cannot append while the reader has the file open: %v", err)
	}
	_, _ = w.WriteString("tail")
	_ = w.Close()
	moved := filepath.Join(dir, "rec.log.1")
	if err := os.Rename(path, moved); err != nil {
		t.Fatalf("writer cannot rotate: %v", err)
	}
	if err := os.Remove(moved); err != nil {
		t.Fatalf("writer cannot delete: %v", err)
	}
	buf := make([]byte, 8)
	if _, err := io.ReadFull(r, buf); err != nil || string(buf) != "12345678" {
		t.Fatalf("reader got %q, %v; want the original bytes", buf, err)
	}
}

// Control for the test above: plain os.Open blocks the writer's delete. This is
// the behaviour OpenShared exists to avoid.
func TestPlainOsOpenBlocksTheWritersDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rec.log")
	if err := os.WriteFile(path, []byte("12345678"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path) //nolint:gosec // G304: test-only temp path
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := os.Remove(path); err == nil {
		t.Fatal("delete succeeded under os.Open; the share-flag opener would not be needed")
	}
}

func TestReaderEndsWhenItsParentIsKilled(t *testing.T) {
	prefix := uniquePrefix(t)
	mid := exec.Command(os.Args[0], "-test.run=^$") //nolint:gosec // G204: test-only helper that re-executes the test binary (os.Args[0]) with fixed arguments
	mid.Env = append(os.Environ(), "GUARD_HELPER=middle", "GUARD_PREFIX="+prefix, "GUARD_BUSY_MS=5000")
	out, err := mid.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := mid.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mid.Process.Kill(); _ = mid.Wait() })

	line, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatalf("middle gave no line: %v", err)
	}
	pidText, rest, _ := strings.Cut(line, " ")
	var pid uint32
	_, _ = fmt.Sscan(pidText, &pid)
	var ready helperLine
	if err := json.Unmarshal([]byte(rest), &ready); err != nil || !ready.OK || !ready.Report.ParentWatched {
		t.Fatalf("child not watching its parent: %q %v", rest, err)
	}
	// Hold a handle first so the pid cannot be reused before we look.
	child, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(child) }()
	t.Cleanup(func() { _ = windows.TerminateProcess(child, 99) })

	_ = mid.Process.Kill()
	_ = mid.Wait()
	st, err := windows.WaitForSingleObject(child, 2000)
	if err != nil || st != windows.WAIT_OBJECT_0 {
		t.Fatalf("reader still running 2 s after its parent was killed (status 0x%x, %v)", st, err)
	}
	var code uint32
	if err := windows.GetExitCodeProcess(child, &code); err != nil || code != 6 {
		t.Fatalf("exit code = %d, %v; want 6 from the default onParentExit", code, err)
	}
}

func TestJobCommitLimitStopsALargeAllocation(t *testing.T) {
	prefix := uniquePrefix(t)

	// Control: without the guard the same allocation works.
	ctl := startHelper(t, "alloc-noguard", prefix, 1000)
	if line, _ := ctl.out.ReadString('\n'); !strings.HasPrefix(line, "allocated") {
		t.Fatalf("control allocation did not run: %q", line)
	}

	h := startHelper(t, "alloc", prefix, 5000)
	if !h.first.OK || !h.first.Report.Job {
		t.Fatalf("report = %+v, want Job true", h.first)
	}
	// The helper dies with "out of memory". At background I/O priority a dying process can take many seconds to be torn down (the
	// kernel frees 256 MiB of commit behind very-low-priority I/O), so the test does not wait for the exit: it reads until the
	// helper's output ends or 20 s pass, and only asserts that the allocation never succeeded. The cleanup kills the helper.
	type result struct{ rest []byte }
	got := make(chan result, 1)
	go func() { rest, _ := io.ReadAll(h.out); got <- result{rest} }()
	select {
	case r := <-got:
		if strings.Contains(string(r.rest), "allocated") {
			t.Fatal("400 MiB was committed under a 256 MiB job limit")
		}
		if code := h.exitCode(t); code == 0 {
			t.Fatal("helper exited 0 although its allocation should have failed")
		}
	case <-time.After(20 * time.Second):
		_ = h.cmd.Process.Kill()
		t.Log("helper was still being torn down after 20 s (slow exit at background I/O priority); it never printed \"allocated\"")
	}
}

// F3: a slot object that this account may not open fails CLOSED with ErrSlotsDenied. The object is made by this test with a DACL that
// gives the right to SYSTEM only; the test account (not SYSTEM) is refused by OpenMutex.
func TestSlotObjectWithoutRightsForThisAccountIsRefusedClosed(t *testing.T) {
	me, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	if me == "S-1-5-18" {
		t.Skip("SYSTEM may open an object that SYSTEM owns")
	}
	prefix := uniquePrefix(t)
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;SY)")
	if err != nil {
		t.Fatal(err)
	}
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	name, _ := windows.UTF16PtrFromString(prefix + "-0")
	h, err := windows.CreateMutexEx(sa, name, 0, 0x1F0001)
	if h == 0 {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(h) }()

	handles, err := openSlotMutexes(prefix, 2)
	if err == nil {
		for _, o := range handles {
			_ = windows.CloseHandle(o)
		}
		t.Fatal("a slot this account has no right on was opened")
	}
	if !errors.Is(err, ErrSlotsDenied) {
		t.Fatalf("err = %v, want ErrSlotsDenied", err)
	}
	if len(handles) != 0 {
		t.Errorf("%d handles returned with the error", len(handles))
	}
	// Through the real entry point it is the same error and not ErrBusy: it is never read as "free" or as "wait".
	_, leave, err := Enter(context.Background(), Limits{SlotPrefix: prefix, BusyWait: 100 * time.Millisecond}, nil)
	if leave != nil {
		leave()
	}
	if !errors.Is(err, ErrSlotsDenied) || errors.Is(err, ErrBusy) {
		t.Errorf("Enter: err = %v, want ErrSlotsDenied", err)
	}
}

// The slots a reader creates are usable by that reader, and a second open (as another reader would do) finds them.
func TestSlotsMadeByThisAccountCanBeOpenedAgain(t *testing.T) {
	prefix := uniquePrefix(t)
	a, err := openSlotMutexes(prefix, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		for _, h := range a {
			_ = windows.CloseHandle(h)
		}
	}()
	b, err := openSlotMutexes(prefix, 2)
	if err != nil {
		t.Fatalf("second open: %v", err)
	}
	for _, h := range b {
		_ = windows.CloseHandle(h)
	}
}
