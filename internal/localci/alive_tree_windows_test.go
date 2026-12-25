//go:build windows

package localci

import (
	"os/exec"
	"strconv"
	"testing"
	"time"
)

// A killed lock holder leaves no process of its own, but a program it started may still run with the dead holder's id as its parent.
func TestProcessTreeAliveSeesAnOrphanOfADeadParent(t *testing.T) {
	before := time.Now()
	// cmd starts ping in the background and exits at once: ping is the orphan of a dead parent
	parent := exec.Command("cmd", "/c", "start /b ping -n 8 127.0.0.1 >nul") //nolint:gosec // a fixed test command
	if err := parent.Run(); err != nil {
		t.Fatal(err)
	}
	pid := parent.Process.Pid
	if processAlive(pid) {
		t.Skip("the parent is still running")
	}
	if !processTreeAlive(pid, before) {
		t.Fatal("the orphaned ping, a child of the dead parent, was not found")
	}
	// the same id with a lock taken after the child started: the child began too early to belong to that holder
	if processTreeAlive(pid, time.Now().Add(time.Hour)) {
		t.Fatal("a process that began before the lock cannot be the holder's child")
	}
}

func TestProcessTreeAliveIsFalseForAHolderThatLeftNothing(t *testing.T) {
	before := time.Now()
	p := exec.Command("cmd", "/c", "exit 0") //nolint:gosec // a fixed test command
	if err := p.Run(); err != nil {
		t.Fatal(err)
	}
	if processTreeAlive(p.Process.Pid, before) {
		t.Fatal("a finished process with no children must report the tree gone")
	}
}

// A running program that was given a dead holder's id is not the holder, and neither is what it started.
func TestProcessTreeAliveIgnoresAProgramWithAReusedID(t *testing.T) {
	p := exec.Command("cmd", "/c", "ping -n 20 127.0.0.1 >nul") //nolint:gosec // a fixed test command
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec.Command("taskkill", "/PID", strconv.Itoa(p.Process.Pid), "/T", "/F").Run()
		_ = p.Wait()
	}) //nolint:gosec // this test's own process
	time.Sleep(time.Second) // ping has started
	if processTreeAlive(p.Process.Pid, time.Now().Add(-time.Hour)) {
		t.Fatal("a program that began an hour after the lock was taken for its holder")
	}
	if !processTreeAlive(p.Process.Pid, time.Now()) {
		t.Fatal("the real holder was called gone")
	}
}
