package sidspike

import (
	"context"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/tools/ops-spike/spiketest"
	"golang.org/x/sys/windows"
)

func TestKeeperCaller(t *testing.T) {
	exe := spiketest.BuildHelper(t)
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("current-user", func(t *testing.T) {
		checkCaller(t, exe, user.User.Sid.String(), false)
	})
	t.Run("SYSTEM", func(t *testing.T) {
		if !windows.GetCurrentProcessToken().IsElevated() {
			t.Skip("needs elevation")
		}
		checkCaller(t, exe, "S-1-5-18", true)
	})
}

func checkCaller(t *testing.T, exe, sid string, system bool) {
	t.Helper()
	name := `\\.\pipe\` + spiketest.UniqueName()
	listener, err := keeper.ListenPipe(name, keeper.PipeListenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()
	var child *exec.Cmd
	if system {
		spiketest.StartTask(t, "SYSTEM", false, exe, "pipe", name)
	} else {
		child = exec.CommandContext(ctx, exe, "pipe", name) //nolint:gosec // G204: test-only helper runs a fixed command or a binary the test built itself
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if child.ProcessState == nil {
				_ = child.Process.Kill()
				_ = child.Wait()
			}
		}()
	}

	// Closing the listener unblocks an Accept if the child cannot connect.
	stop := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stop()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept spike connection: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(conn, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	caller, err := conn.Identify()
	if err != nil {
		t.Fatal(err)
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, caller.PID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(proc) }()
	var image [windows.MAX_LONG_PATH]uint16
	n := uint32(len(image))
	if err := windows.QueryFullProcessImageName(proc, 0, &image[0], &n); err != nil {
		t.Fatal(err)
	}
	path := windows.UTF16ToString(image[:n])
	t.Logf("Identify SID match=%t PID=%d session=%d elevated=%t image=%s", caller.SID == sid, caller.PID, caller.Session, caller.Elevated, path)
	if caller.SID != sid || !strings.EqualFold(path, exe) {
		t.Fatalf("wrong caller SID or image")
	}
	if system && caller.Session != 0 {
		t.Fatalf("SYSTEM task session=%d, want 0", caller.Session)
	}
	if child != nil && int(caller.PID) != child.Process.Pid {
		t.Fatalf("PID=%d, want %d", caller.PID, child.Process.Pid)
	}
	if _, err := conn.Write([]byte{1}); err != nil {
		t.Fatal(err)
	}
	if child != nil {
		if err := child.Wait(); err != nil {
			t.Fatal(err)
		}
	}
}
