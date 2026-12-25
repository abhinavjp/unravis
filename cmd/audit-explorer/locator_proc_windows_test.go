//go:build windows

package main

import (
	"context"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"api-audit-explorer/internal/instance"
	"api-audit-explorer/internal/locator"
)

// buildExe builds the real unravis.exe once per test into dir.
func buildExe(t *testing.T, dir string) string {
	t.Helper()
	exe := filepath.Join(dir, "unravis.exe")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return exe
}

// sidecar is one started copy of the exe. done is closed, with err set, when the process has exited and been reaped.
type sidecar struct {
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

// startSidecar starts one copy. Its cleanup kills the process and waits for the exit, so the per-user mutex of this copy is gone before
// the next test starts (all tests share the per-user demo mutex).
func startSidecar(t *testing.T, exe, data string) *sidecar {
	t.Helper()
	cmd := exec.Command(exe, "--pipe-server", "--demo")
	cmd.Env = append(os.Environ(), "AUDIT_CONFIG_DIR="+data)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s := &sidecar{cmd: cmd, done: make(chan struct{})}
	go func() { s.err = cmd.Wait(); close(s.done) }()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		select {
		case <-s.done:
		case <-time.After(15 * time.Second):
			t.Errorf("pid %d did not exit after Kill", cmd.Process.Pid)
		}
	})
	return s
}

func waitLive(t *testing.T, path string) locator.Record {
	t.Helper()
	r, ok := locator.Wait(path, locator.SystemProber(), 120, 250*time.Millisecond, time.Sleep)
	if !ok {
		t.Fatalf("no live locator at %s", path)
	}
	return r
}

// TestPipeInstanceChild runs the real pipe server with the test's private instance name.
func TestPipeInstanceChild(t *testing.T) {
	args := flag.Args()
	if len(args) != 3 || args[0] != "pipe-instance-child" {
		t.Skip("subprocess entry point")
	}
	usePipeTestApp(t, args[1])
	afterServing = func(cancel context.CancelFunc) {
		// EOF on the parent-owned pipe lets the owner leave through normal shutdown.
		go func() {
			var buf [1]byte
			_, _ = os.Stdin.Read(buf[:])
			cancel()
		}()
	}
	getenv := envOf(map[string]string{"AUDIT_CONFIG_DIR": args[2]})
	if err := run([]string{"--pipe-server", "--demo"}, getenv); err != nil {
		stderrUnusable = func() bool { return false }
		reportFatal(err)
	}
}

func startScopedSidecar(t *testing.T, exe, app, data string) *sidecar {
	t.Helper()
	cmd := exec.Command(exe, "-test.run=^TestPipeInstanceChild$", "-test.timeout=90s", "--", "pipe-instance-child", app, data)
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		t.Fatal(err)
	}
	s := &sidecar{cmd: cmd, done: make(chan struct{})}
	go func() { s.err = cmd.Wait(); close(s.done) }()
	t.Cleanup(func() {
		_ = stdin.Close()
		select {
		case <-s.done:
		case <-time.After(15 * time.Second):
			t.Errorf("pid %d did not exit after stdin closed", cmd.Process.Pid)
		}
	})
	return s
}

// TestTenConcurrentStartsOneOwner runs ten pipe-server subprocesses in one private scope.
// Exactly one stays running, the other nine exit 12, and the locator names the owner.
func TestTenConcurrentStartsOneOwner(t *testing.T) {
	if testing.Short() {
		t.Skip("starts ten pipe servers")
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	app := newPipeTestApp()
	data := filepath.Join(dir, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	var procs []*sidecar
	for range 10 {
		procs = append(procs, startScopedSidecar(t, exe, app, data))
	}
	rec := waitLive(t, locator.FilePath(filepath.Join(data, "run"), true))
	names, err := instance.CurrentNames(app)
	if err != nil {
		t.Fatal(err)
	}
	release, first, err := instance.Acquire(names)
	if err != nil {
		t.Fatal(err)
	}
	release()
	if first {
		t.Fatal("the subprocess owner did not hold the test mutex")
	}
	var owner *sidecar
	deadline := time.After(30 * time.Second)
	for _, p := range procs {
		if p.cmd.Process.Pid == rec.PID {
			owner = p
			continue
		}
		select {
		case <-p.done:
			if ee, ok := p.err.(*exec.ExitError); !ok || ee.ExitCode() != exitAttached {
				t.Errorf("pid %d exited with %v, want exit %d", p.cmd.Process.Pid, p.err, exitAttached)
			}
		case <-deadline:
			t.Fatal("copies did not settle")
		}
	}
	if owner == nil {
		t.Fatalf("locator pid %d is outside the test group", rec.PID)
	}
	select {
	case <-owner.done:
		t.Fatalf("owner pid %d exited early with %v", rec.PID, owner.err)
	default:
	}
}

func TestPipeInstanceScopesWithAnotherOwner(t *testing.T) {
	names, err := instance.CurrentNames(newPipeTestApp())
	if err != nil {
		t.Fatal(err)
	}
	release, first, err := instance.Acquire(names)
	if err != nil || !first {
		t.Fatalf("create unrelated instance owner: first=%t, err=%v", first, err)
	}
	t.Cleanup(release)
	t.Run("server cycles", TestServerStartStopLeavesNoGoroutines)
	t.Run("concurrent starts", TestTenConcurrentStartsOneOwner)
}

// TestStaleLocatorReplacedAfterKill kills the owner hard (as taskkill /f does), checks the old locator is stale, starts again and
// expects a new pid in a live locator.
// Both copies use a private instance name, so another demo Unravis on this PC cannot take the start.
func TestStaleLocatorReplacedAfterKill(t *testing.T) {
	if testing.Short() {
		t.Skip("starts two pipe servers")
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	app := newPipeTestApp()
	data := filepath.Join(dir, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	path := locator.FilePath(filepath.Join(data, "run"), true)
	first := startScopedSidecar(t, exe, app, data)
	r1 := waitLive(t, path)
	if r1.PID != first.cmd.Process.Pid {
		t.Fatalf("locator pid %d, started %d", r1.PID, first.cmd.Process.Pid)
	}
	if err := first.cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	<-first.done
	stale, err := locator.Read(path)
	if err != nil || stale.PID != r1.PID {
		t.Fatalf("the killed owner's file should still be there: %+v, %v", stale, err)
	}
	if locator.Alive(stale, locator.SystemProber()) {
		t.Fatal("the locator of a killed owner is reported alive")
	}
	second := startScopedSidecar(t, exe, app, data)
	deadline := time.Now().Add(30 * time.Second)
	for {
		r2, err := locator.Read(path)
		if err == nil && r2.PID == second.cmd.Process.Pid && locator.Alive(r2, locator.SystemProber()) {
			if r2.PID == r1.PID {
				t.Fatal("pid did not change")
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("locator never replaced: %+v, %v", r2, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}
