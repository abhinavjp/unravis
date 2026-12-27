package jobspike

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"api-audit-explorer/tools/ops-spike/spiketest"
	"api-audit-explorer/tools/ops-spike/winprobe"
	"golang.org/x/sys/windows"
)

func TestWindowsReader(t *testing.T) {
	exe := spiketest.BuildHelper(t)

	t.Run("commit-limit", func(t *testing.T) {
		out, err := probeCommand(t, exe, "allocate").CombinedOutput()
		t.Logf("400 MiB child error=%v\n%.700s", err, out)
		var exit *exec.ExitError
		// The child must die under the limit. Its exit code is 2 (Go "out of memory") or, when the runtime's own crash handler
		// also hits the limit, 0xc00000fd: both are the limit working, so only "failed, not exit 0" is asserted.
		if !errors.As(err, &exit) || exit.ExitCode() == 0 ||
			!strings.Contains(string(out), "job process commit limit=256 MiB") ||
			!strings.Contains(string(out), "out of memory") {
			t.Fatal("expected a Go allocation failure under the configured commit limit")
		}
	})

	t.Run("go-stream-under-limit", func(t *testing.T) {
		out, err := probeCommand(t, exe, "stream").CombinedOutput()
		t.Logf("stream error=%v\n%s", err, out)
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("parent-death", func(t *testing.T) {
		for _, mode := range []string{"self-job", "watch", "parent-job"} {
			t.Run(mode, func(t *testing.T) { parentDeath(t, exe, mode) })
		}
	})

	t.Run("priority", func(t *testing.T) { priority(t, exe, false) })
	t.Run("detached", func(t *testing.T) { priority(t, exe, true) })
	t.Run("scheduled-interactive", func(t *testing.T) {
		tokenUser, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			t.Fatal(err)
		}
		user, domain, _, err := tokenUser.User.Sid.LookupAccount("")
		if err != nil {
			t.Skipf("current-user task account lookup unavailable: %v", err)
		}
		if domain != "" {
			user = domain + `\` + user
		}
		scheduledPriority(t, exe, user, true)
	})
	t.Run("scheduled-SYSTEM", func(t *testing.T) {
		if !windows.GetCurrentProcessToken().IsElevated() {
			t.Skip("needs elevation for schtasks /Create /RU SYSTEM")
		}
		scheduledPriority(t, exe, "SYSTEM", false)
	})

	t.Run("host-concurrency", func(t *testing.T) {
		t.Run("semaphore-timeout-and-termination", func(t *testing.T) { semaphore(t, exe) })
		t.Run("mutex-abandonment", func(t *testing.T) { mutexSlots(t, exe) })
	})
	t.Run("share-delete", shareDelete)
}

func probeCommand(t *testing.T, exe string, args ...string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	t.Cleanup(cancel)
	return exec.CommandContext(ctx, exe, args...) //nolint:gosec // G204: test-only helper runs a fixed command or a binary the test built itself
}

// startProbe exposes the stdout protocol and always reaps the direct child.
func startProbe(t *testing.T, cmd *exec.Cmd) *bufio.Scanner {
	t.Helper()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return bufio.NewScanner(out)
}

func nextLine(t *testing.T, scan *bufio.Scanner) string {
	t.Helper()
	if !scan.Scan() {
		t.Fatalf("probe ended before reporting: %v", scan.Err())
	}
	return scan.Text()
}

func parentDeath(t *testing.T, exe, mode string) {
	parent := probeCommand(t, exe, "start-child", mode)
	out := startProbe(t, parent)
	pid, err := strconv.ParseUint(nextLine(t, out), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	child, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(child) }()
	defer func() {
		if status, err := windows.WaitForSingleObject(child, 0); err == nil && status == uint32(windows.WAIT_TIMEOUT) {
			if err := windows.TerminateProcess(child, 1); err != nil {
				t.Error(err)
			}
			if status, err := windows.WaitForSingleObject(child, 5000); status != windows.WAIT_OBJECT_0 || err != nil {
				t.Errorf("child cleanup wait: status=0x%x err=%v", status, err)
			}
		}
	}()
	if got := nextLine(t, out); got != "ready" {
		t.Fatalf("unexpected readiness: %q", got)
	}
	start := time.Now()
	if err := parent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := parent.Wait(); err == nil {
		t.Fatal("parent exited successfully after Kill")
	}
	if mode == "self-job" {
		status, err := windows.WaitForSingleObject(child, 500)
		t.Logf("wait after parent kill: status=0x%x elapsed=%s error=%v", status, time.Since(start), err)
		if err != nil || status != uint32(windows.WAIT_TIMEOUT) {
			t.Fatal("self-owned job did not leave the child running")
		}
		return
	}
	status, err := windows.WaitForSingleObject(child, 5000)
	if err != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatalf("reader did not exit: status=0x%x err=%v", status, err)
	}
	var code uint32
	if err := windows.GetExitCodeProcess(child, &code); err != nil {
		t.Fatal(err)
	}
	t.Logf("reader exit=%d (0x%x) elapsed=%s", code, code, time.Since(start))
	if (mode == "watch" && code != 91) || (mode == "parent-job" && code == 93) {
		t.Fatalf("unexpected child exit code %d", code)
	}
}

func priority(t *testing.T, exe string, detached bool) {
	t.Helper()
	cmd := probeCommand(t, exe, "priority")
	cmd.Stdin = strings.NewReader("probe\n")
	if detached {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: winprobe.DetachedFlags}
	}
	out, err := cmd.CombinedOutput()
	t.Logf("priority error=%v %s", err, out)
	if err != nil || (detached && !strings.Contains(string(out), "consoleProcesses=0")) {
		t.Fatal("priority or console assertion failed")
	}
}

func scheduledPriority(t *testing.T, exe, account string, interactive bool) {
	t.Helper()
	report := filepath.Join(filepath.Dir(exe), "priority.txt")
	t.Cleanup(func() {
		if err := os.Remove(report); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Error(err)
		}
	})
	spiketest.StartTask(t, account, interactive, exe, "scheduled-priority")
	deadline := time.Now().Add(15 * time.Second)
	for {
		out, err := os.ReadFile(report) //nolint:gosec // G304: test-only path under a temp directory
		if err == nil {
			t.Logf("scheduled detached child: %s", out)
			if !strings.Contains(string(out), "consoleProcesses=0") ||
				!strings.Contains(string(out), "job=assigned") ||
				strings.Contains(string(out), "priority child:") ||
				(!interactive && !strings.Contains(string(out), "session=0 ")) {
				t.Fatal("scheduled child did not pass the detached priority check")
			}
			return
		}
		// The probe renames its finished report into place; a scanner can hold the new name for a moment.
		if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			if interactive {
				t.Skip("current-user schtasks /IT did not launch the probe in an interactive logon")
			}
			t.Fatal("SYSTEM scheduled child did not report")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func take(t *testing.T, exe, mode, name, ms, want string, inherit []windows.Handle) (*exec.Cmd, io.WriteCloser) {
	t.Helper()
	var inherited []syscall.Handle
	args := []string{mode, name, ms}
	for _, h := range inherit {
		var duplicate windows.Handle
		self := windows.CurrentProcess()
		if err := windows.DuplicateHandle(self, h, self, &duplicate, 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = windows.CloseHandle(duplicate) }()
		inherited = append(inherited, syscall.Handle(duplicate))
		args = append(args, strconv.FormatUint(uint64(duplicate), 10))
	}
	cmd := probeCommand(t, exe, args...)
	if len(inherited) != 0 {
		cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: inherited}
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out := startProbe(t, cmd)
	line := nextLine(t, out)
	t.Log(line)
	if !strings.HasPrefix(line, want) {
		t.Fatalf("got %q, want prefix %q", line, want)
	}
	return cmd, stdin
}

func release(t *testing.T, cmd *exec.Cmd, stdin io.WriteCloser) {
	t.Helper()
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}

func killHolder(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("holder exited successfully after Kill")
	}
}

func semaphore(t *testing.T, exe string) {
	name := `Global\` + spiketest.UniqueName()
	anchor, err := winprobe.OpenSemaphore(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(anchor) }()
	reopened, openErr := winprobe.OpenSemaphore(name)
	if reopened != 0 {
		_ = windows.CloseHandle(reopened)
	}
	inherit := slotTestHandles(t, []windows.Handle{anchor}, openErr)
	first, _ := take(t, exe, "semaphore", name, "0", "acquired", inherit)
	second, secondInput := take(t, exe, "semaphore", name, "0", "acquired", inherit)
	start := time.Now()
	third, thirdInput := take(t, exe, "semaphore", name, "10000", "busy", inherit)
	release(t, third, thirdInput)
	if time.Since(start) < 10*time.Second {
		t.Fatal("third caller did not wait 10 seconds")
	}
	killHolder(t, first)
	t.Log("after killing one holder")
	third, thirdInput = take(t, exe, "semaphore", name, "250", "busy", inherit)
	release(t, third, thirdInput)
	release(t, second, secondInput)
	// The surviving holder's normal release returns one slot. The killed
	// holder's slot is still gone as long as the named object exists.
	third, thirdInput = take(t, exe, "semaphore", name, "0", "acquired", inherit)
	fourth, fourthInput := take(t, exe, "semaphore", name, "0", "busy", inherit)
	release(t, fourth, fourthInput)
	release(t, third, thirdInput)
}

func slotTestHandles(t *testing.T, anchors []windows.Handle, openErr error) []windows.Handle {
	t.Helper()
	restricted := false
	if errors.Is(openErr, windows.ERROR_ACCESS_DENIED) {
		token := windows.GetCurrentProcessToken()
		var n uint32
		_ = windows.GetTokenInformation(token, windows.TokenRestrictedSids, nil, 0, &n)
		if n > 0 {
			buf := make([]byte, n)
			if err := windows.GetTokenInformation(token, windows.TokenRestrictedSids, &buf[0], n, &n); err == nil {
				restricted = (*windows.Tokengroups)(unsafe.Pointer(&buf[0])).GroupCount > 0 //nolint:gosec // G103: reads the Win32 token group structure, which needs unsafe
			}
		}
	}
	t.Run("reopen-by-name", func(t *testing.T) {
		if restricted {
			t.Skipf("restricted token cannot reopen Global object by name: %v", openErr)
		}
		if openErr != nil {
			t.Fatal(openErr)
		}
	})
	if restricted {
		t.Log("testing wait and termination with handles inherited from the creator of the same Global object")
		return anchors
	}
	if openErr != nil {
		t.FailNow()
	}
	return nil
}

func mutexSlots(t *testing.T, exe string) {
	name := `Global\` + spiketest.UniqueName() + "-slot"
	anchors, err := winprobe.OpenSlots(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range anchors {
		defer func() { _ = windows.CloseHandle(h) }()
	}
	reopened, openErr := winprobe.OpenSlots(name)
	for _, h := range reopened {
		_ = windows.CloseHandle(h)
	}
	inherit := slotTestHandles(t, anchors, openErr)
	first, _ := take(t, exe, "slots", name, "0", "acquired status=0x0 ", inherit)
	second, secondInput := take(t, exe, "slots", name, "0", "acquired status=0x1 ", inherit)
	third, thirdInput := take(t, exe, "slots", name, "250", "busy", inherit)
	release(t, third, thirdInput)
	killHolder(t, first)
	t.Log("after killing the slot-0 holder")
	third, thirdInput = take(t, exe, "slots", name, "0", "acquired status=0x80 ", inherit)
	release(t, third, thirdInput)
	release(t, second, secondInput)
}

func shareDelete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recording")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	ordinary, err := os.Open(path) //nolint:gosec // G304: test-only path under a temp directory
	if err != nil {
		t.Fatal(err)
	}
	deleteErr := os.Remove(path)
	_ = ordinary.Close()
	t.Logf("os.Open delete=%v", deleteErr)
	if !errors.Is(deleteErr, windows.ERROR_SHARING_VIOLATION) {
		t.Fatalf("expected sharing violation, got %v", deleteErr)
	}
	reader, err := winprobe.OpenShared(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	initial, err := reader.Stat()
	if err != nil {
		t.Fatal(err)
	}
	writer, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0) //nolint:gosec // G304: test-only path under a temp directory
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := writer.WriteString("+append")
	if err := errors.Join(writeErr, writer.Close()); err != nil {
		t.Fatal(err)
	}
	rotated := filepath.Join(dir, "rotated")
	if err := os.Rename(path, rotated); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(rotated); err != nil {
		t.Fatal(err)
	}
	snapshot, err := io.ReadAll(io.LimitReader(reader, initial.Size()))
	if err != nil || string(snapshot) != "original" {
		t.Fatalf("bounded read after rotation and deletion: %q, %v", snapshot, err)
	}
	t.Logf("OpenShared append, rename and delete succeeded, original %d bytes still readable", initial.Size())
}
