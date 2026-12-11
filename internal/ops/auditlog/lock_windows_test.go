//go:build windows

package auditlog

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestFolderLockExcludesOthersAndTimesOut(t *testing.T) {
	dir := auditDir(t)
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, lockName)); err != nil {
		t.Fatalf("the lock file is not inside the protected folder: %v", err)
	}
	old := lockTimeout
	lockTimeout = 300 * time.Millisecond
	defer func() { lockTimeout = old }()

	unlock, err := lockDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := lockDir(dir); !errors.Is(err, ErrLocked) {
		unlock()
		t.Fatalf("second lock = %v, want ErrLocked", err)
	}
	if d := time.Since(start); d < 250*time.Millisecond || d > 3*time.Second {
		unlock()
		t.Errorf("gave up after %v, want about the timeout", d)
	}
	unlock()
	unlock2, err := lockDir(dir)
	if err != nil {
		t.Fatalf("after the release: %v", err)
	}
	unlock2()
}

// A reader that waits for the lock gets it as soon as the holder lets go.
func TestFolderLockIsHandedOver(t *testing.T) {
	dir := auditDir(t)
	if _, err := Open(dir); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan error, 1)
	go func() {
		u, err := lockDir(dir)
		if err == nil {
			u()
		}
		got <- err
	}()
	time.Sleep(100 * time.Millisecond)
	unlock()
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("the waiting lock was not handed over")
	}
}

// Two writers appending in loops take turns. With the old poll ("fail at once" every 20 ms) one writer finished its 200 appends in a row
// while the other waited out the whole timeout and failed with ErrLocked (BL-1000: TestTwoProcessesGiveOneChain and
// TestTwoGoroutinesGiveOneChain). A queued lock request is granted in the order it was made, so the runs of one writer stay short.
func TestTwoWritersTakeTurnsAtTheFolderLock(t *testing.T) {
	clock(t, day1)
	dir := auditDir(t)
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		order []int
	)
	for g := 0; g < 2; g++ {
		l, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				if err := l.Append(rec(i)); err != nil {
					t.Errorf("writer %d, append %d: %v", g, i, err)
					return
				}
				mu.Lock()
				order = append(order, g)
				mu.Unlock()
			}
		}(g)
	}
	wg.Wait()
	run, longest, last := 0, 0, -1
	for _, g := range order {
		if g == last {
			run++
		} else {
			last, run = g, 1
		}
		longest = max(longest, run)
	}
	// Seen: 2 (queued lock, with and without CPU load); 134 to 200 with the poll. Fifty leaves room for a busy machine.
	if longest > 50 {
		t.Fatalf("one writer made %d appends in a row out of %d: the lock is not handed over in turn", longest, len(order))
	}
}
