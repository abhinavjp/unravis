package spiketest

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func UniqueName() string {
	return fmt.Sprintf("UnravisOpsR0-%x", rand.Text())
}

// BuildHelper puts the same small executable in a fresh test directory.
func BuildHelper(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "probe.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "-o", exe, "api-audit-explorer/tools/ops-spike/probe") //nolint:gosec // G204: test-only go build of the spike probe with a fixed package path
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build probe: %v\n%s", err, out)
	}
	return exe
}

// StartTask registers a local one-shot task with a time in the past, then runs
// it on demand. Cleanup ends and deletes only the uniquely named test task.
func StartTask(t *testing.T, account string, interactive bool, exe string, args ...string) {
	t.Helper()
	name := UniqueName()
	action := windows.ComposeCommandLine(append([]string{exe}, args...))
	create := []string{"/Create", "/TN", name, "/TR", action, "/SC", "ONCE", "/ST", "00:00", "/RU", account}
	if interactive {
		create = append(create, "/IT")
	}
	if out, err := schtasks(create...); err != nil {
		if interactive {
			t.Skipf("current-user schtasks /Create /IT unavailable: %v (%s)", err, strings.TrimSpace(out))
		}
		t.Fatalf("schtasks /Create /RU SYSTEM: %v (%s)", err, out)
	}
	t.Cleanup(func() {
		_, _ = schtasks("/End", "/TN", name) // A one-shot that already exited needs no end.
		if out, err := schtasks("/Delete", "/TN", name, "/F"); err != nil {
			t.Errorf("delete test task %s: %v (%s)", name, err, out)
		}
	})
	if out, err := schtasks("/Run", "/TN", name); err != nil {
		if interactive {
			t.Skipf("current-user schtasks /Run /IT unavailable: %v (%s)", err, strings.TrimSpace(out))
		}
		t.Fatalf("schtasks /Run /RU SYSTEM: %v (%s)", err, out)
	}
}

func schtasks(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	exe := filepath.Join(os.Getenv("SystemRoot"), "System32", "schtasks.exe")
	out, err := exec.CommandContext(ctx, exe, args...).CombinedOutput() //nolint:gosec // G204: test-only helper runs a fixed command or a binary the test built itself
	return string(out), err
}
