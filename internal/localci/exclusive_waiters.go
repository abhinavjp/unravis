package localci

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Fair turns between processes. The lock file is taken by whoever looks first, and a process that has just released it (the agent
// going on to its next step or its next matrix leg) looks at once, while a waiter in another process looks only every poll. So the
// agent's own jobs could pass the lock to each other for many minutes while a person's pre-push waited. A process that stands in
// line therefore leaves a small file with its pid in <lock>.waiters, and a process about to take the lock first lets such a foreign
// waiter have one poll to take it. A waiter that crashed leaves a file whose pid is gone or whose time is old, which is ignored.

// waitersDir is the folder of the waiters' files for the lock file at path.
func waitersDir(path string) string { return path + ".waiters" }

// registerWaiter writes (or refreshes) this process's waiter file. The returned function removes it.
func registerWaiter(path string) (remove func()) {
	dir := waitersDir(path)
	file := filepath.Join(dir, strconv.Itoa(os.Getpid()))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return func() {}
	}
	_ = os.WriteFile(file, []byte(strconv.FormatInt(exclusiveNow().Unix(), 10)), 0o640) //nolint:gosec // under the store's lock folder
	return func() { _ = os.Remove(file) }
}

// foreignWaiting reports whether another live process is standing in line for the lock at path. A waiter refreshes its file on every
// poll, so a file older than a few polls is a left-behind one.
func foreignWaiting(path string, poll time.Duration) bool {
	entries, err := os.ReadDir(waitersDir(path))
	if err != nil {
		return false
	}
	fresh := 5 * poll
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == os.Getpid() {
			continue
		}
		info, err := e.Info()
		if err != nil || exclusiveNow().Sub(info.ModTime()) > fresh || !processAlive(pid) {
			continue
		}
		return true
	}
	return false
}

// yieldToForeignWaiter gives a process that is standing in line one poll (and a half) to take a lock this process is about to take.
func yieldToForeignWaiter(ctx context.Context, path string, poll time.Duration) error {
	if !foreignWaiting(path, poll) {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-exclusiveAfter(poll + poll/2):
		return nil
	}
}
