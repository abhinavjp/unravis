package localci

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

// A process about to take the lock lets a live foreign waiter have one poll first; a stale or own waiter file changes nothing.

func writeWaiter(t *testing.T, path string, pid int, age time.Duration) {
	t.Helper()
	dir := waitersDir(path)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, strconv.Itoa(pid))
	if err := os.WriteFile(f, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	if err := os.Chtimes(f, when, when); err != nil {
		t.Fatal(err)
	}
}

// recordWaits replaces the wait seam so a yield is seen, not slept.
func recordWaits(t *testing.T) (waits func() []time.Duration) {
	t.Helper()
	var mu sync.Mutex
	var got []time.Duration
	restore := SetExclusiveClockForTest(nil, func(d time.Duration) <-chan time.Time {
		mu.Lock()
		got = append(got, d)
		mu.Unlock()
		c := make(chan time.Time, 1)
		c <- time.Now()
		return c
	})
	t.Cleanup(restore)
	return func() []time.Duration {
		mu.Lock()
		defer mu.Unlock()
		return append([]time.Duration(nil), got...)
	}
}

func TestLockYieldsOnePollToALiveForeignWaiter(t *testing.T) {
	parent := os.Getppid()
	if parent <= 1 || !processAlive(parent) {
		t.Skip("no live foreign process to stand in as a waiter")
	}
	path := filepath.Join(t.TempDir(), "res.lock")
	writeWaiter(t, path, parent, 0)
	waits := recordWaits(t)
	unlock, err := lockFile(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if got := waits(); len(got) != 1 || got[0] != exclusivePoll+exclusivePoll/2 {
		t.Fatalf("want one yield of one and a half polls, got %v", got)
	}
}

func TestLockDoesNotYieldToAStaleOrOwnWaiter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "res.lock")
	writeWaiter(t, path, os.Getpid(), 0) // this process itself
	if parent := os.Getppid(); parent > 1 {
		writeWaiter(t, path, parent, time.Hour) // a left-behind file
	}
	writeWaiter(t, path, 2147483000, 0) // a pid nobody runs
	waits := recordWaits(t)
	unlock, err := lockFile(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if got := waits(); len(got) != 0 {
		t.Fatalf("no live foreign waiter, yet the lock waited %v", got)
	}
}

func TestLockWaiterFileIsRemovedOnceTheLockIsTaken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "res.lock")
	first, err := lockFile(context.Background(), path, nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan func(), 1)
	go func() {
		u, e := lockFile(context.Background(), path, nil)
		if e != nil {
			t.Error(e)
		}
		done <- u
	}()
	own := filepath.Join(waitersDir(path), strconv.Itoa(os.Getpid()))
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(own); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a waiter left no file while it stood in line")
		}
		time.Sleep(20 * time.Millisecond)
	}
	first()
	second := <-done
	second()
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Fatalf("the waiter file must go once the lock is taken: %v", err)
	}
}
