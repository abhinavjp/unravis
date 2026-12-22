package cicli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/localci"
)

func TestExclusiveRunsTheCommandAndReturnsItsExitCode(t *testing.T) {
	state := t.TempDir()
	var out, errb bytes.Buffer
	self := os.Args[0]
	if code := realMain(context.Background(), []string{"exclusive", "res", "--state", state, "--", self, "-test.run=^$"}, &out, &errb, os.Environ()); code != 0 {
		t.Fatalf("exit %d, want 0: %s", code, errb.String())
	}
	// An unknown flag makes the test binary exit 2: the wrapper must hand that code back.
	if code := realMain(context.Background(), []string{"exclusive", "res", "--state", state, "--", self, "-test.nosuchflag"}, &out, &errb, os.Environ()); code != 2 {
		t.Fatalf("exit %d, want the command's own 2", code)
	}
}

func TestExclusiveWaitsForAHolderOfTheSameResource(t *testing.T) {
	state := t.TempDir()
	release, err := localci.HoldExclusive(context.Background(), "res", state+string(os.PathSeparator)+"locks", nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan int, 1)
	var out, errb bytes.Buffer
	go func() {
		done <- realMain(context.Background(), []string{"exclusive", "res", "--state", state, "--", os.Args[0], "-test.run=^$"}, &out, &errb, os.Environ())
	}()
	select {
	case code := <-done:
		t.Fatalf("ran while the resource was held (exit %d)", code)
	case <-time.After(1500 * time.Millisecond): // winok: waiting to show the other side stays blocked
	}
	release()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d after release: %s", code, errb.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatal("still waiting after the holder released")
	}
}

func TestExclusiveNeedsAResourceAndACommand(t *testing.T) {
	var out, errb bytes.Buffer
	for _, args := range [][]string{{"exclusive"}, {"exclusive", "res"}, {"exclusive", "res", "--"}, {"exclusive", "--", "x"}, {"exclusive", "a", "b", "--", "x"}} {
		if code := realMain(context.Background(), args, &out, &errb, os.Environ()); code != exitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

// With --max-wait the command gives up with exit 75, names the holder from the lock file, says how long it waited, repeats the
// wait line with --progress-every, never runs the command and never touches the lock file.
func TestExclusiveMaxWaitGivesUpAndNamesTheHolder(t *testing.T) {
	now := time.Now()
	t.Cleanup(localci.SetExclusiveClockForTest(
		func() time.Time { return now },
		func(d time.Duration) <-chan time.Time {
			now = now.Add(d)
			ch := make(chan time.Time, 1)
			ch <- now
			return ch
		},
	))
	state := t.TempDir()
	locks := filepath.Join(state, "locks")
	if err := os.MkdirAll(locks, 0o750); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(locks, "res.lock")
	t.Cleanup(localci.SetHolderStartForTest(now.Add(-time.Hour)))
	if err := os.WriteFile(lock, []byte(fmt.Sprintf("%d %d", os.Getpid(), now.Add(-5*time.Minute).Unix())), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(state, "ran")
	var out, errb bytes.Buffer
	code := realMain(context.Background(), []string{"exclusive", "res", "--state", state, "--max-wait", "400ms", "--progress-every", "100ms", "--", os.Args[0], "-test.run=^$", "-test.coverprofile=" + marker}, &out, &errb, os.Environ())
	if code != exitLockBusy {
		t.Fatalf("exit %d, want %d: %s", code, exitLockBusy, errb.String())
	}
	text := errb.String()
	for _, want := range []string{"waiting for \"res\"", "waited ", fmt.Sprintf("pid %d", os.Getpid()), "still running", "since 5m", "GAVE UP", "Nothing was removed"} {
		if !strings.Contains(text, want) {
			t.Errorf("stderr lacks %q:\n%s", want, text)
		}
	}
	if n := strings.Count(text, "waiting for \"res\""); n < 3 {
		t.Errorf("%d wait lines, want at least 3 (once, then every 100 ms):\n%s", n, text)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("the command ran although the lock was never taken")
	}
	if _, err := os.Stat(lock); err != nil {
		t.Errorf("the lock file must stay: %v", err)
	}
}

// With --no-steal a lock whose holder was killed and left nothing running is released (a dead pid must not stop a run), and the
// command runs.
func TestExclusiveNoStealReleasesAKilledHoldersLock(t *testing.T) {
	state := t.TempDir()
	locks := filepath.Join(state, "locks")
	if err := os.MkdirAll(locks, 0o750); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(locks, "res.lock")
	if err := os.WriteFile(lock, []byte(fmt.Sprintf("%d %d", 0x7FFFFFF0, time.Now().Unix())), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := realMain(context.Background(), []string{"exclusive", "res", "--state", state, "--no-steal", "--", os.Args[0], "-test.run=^$"}, &out, &errb, os.Environ())
	if code != exitOK {
		t.Fatalf("exit %d, want %d: %s", code, exitOK, errb.String())
	}
	if !strings.Contains(errb.String(), "was killed") || !strings.Contains(errb.String(), "released") {
		t.Errorf("the release is not reported:\n%s", errb.String())
	}
	if _, err := os.Stat(lock); err == nil {
		t.Error("the lock stayed after the command ended")
	}
}

// With --no-steal a lock that a live process has held for longer than the hold limit is reported as stale with the one command
// that removes it, and stays.
func TestExclusiveNoStealReportsAnOldLiveLockAndKeepsIt(t *testing.T) {
	state := t.TempDir()
	locks := filepath.Join(state, "locks")
	if err := os.MkdirAll(locks, 0o750); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(locks, "res.lock")
	old := time.Now().Add(-72 * time.Hour).Unix()
	t.Cleanup(localci.SetHolderStartForTest(time.Unix(old, 0)))
	if err := os.WriteFile(lock, []byte(fmt.Sprintf("%d %d", os.Getpid(), old)), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := realMain(context.Background(), []string{"exclusive", "res", "--state", state, "--no-steal", "--", os.Args[0], "-test.run=^$"}, &out, &errb, os.Environ())
	if code != exitLockBusy {
		t.Fatalf("exit %d, want %d: %s", code, exitLockBusy, errb.String())
	}
	text := errb.String()
	if !strings.Contains(text, "STALE") || !strings.Contains(text, "rm -f \""+filepath.ToSlash(lock)+"\"") {
		t.Errorf("stderr:\n%s", text)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Errorf("--no-steal removed the file: %v", err)
	}
}
