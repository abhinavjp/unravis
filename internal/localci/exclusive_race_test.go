package localci

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Several waiters find the same dead holder at the same moment. Only one may have the lock at a time: a waiter that judged the old file
// must not remove the file of the waiter that already replaced it.
func TestExclusiveManyWaitersOnOneDeadLock(t *testing.T) {
	const waiters = 6
	old := holderTreeAlive
	t.Cleanup(func() { holderTreeAlive = old })
	for _, keepStale := range []bool{true, false} {
		for round := range 5 {
			path := filepath.Join(t.TempDir(), "res.lock")
			if err := os.WriteFile(path, []byte(fmt.Sprintf("%d %d", 0x7FFFFFF0, time.Now().Unix())), 0o600); err != nil {
				t.Fatal(err)
			}
			// every waiter has judged the old file before any of them acts on it
			var judged sync.WaitGroup
			judged.Add(waiters)
			var calls atomic.Int32
			holderTreeAlive = func(int, time.Time) bool {
				if n := calls.Add(1); n <= waiters {
					judged.Done()
					judged.Wait()
					time.Sleep(time.Duration(n) * 3 * time.Millisecond) // one after the other, so each finds the file of the one before
				}
				return false
			}
			var holding, most, had atomic.Int32
			var all sync.WaitGroup
			for range waiters {
				all.Go(func() {
					o := ExclusiveOptions{KeepStale: keepStale, Poll: 20 * time.Millisecond, MaxWait: 30 * time.Second}
					release, err := lockFileOpts(context.Background(), "res", path, o, &waitReporter{o: o, start: time.Now()})
					if err != nil {
						t.Errorf("round %d: %v", round, err)
						return
					}
					n := holding.Add(1)
					for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
					}
					time.Sleep(30 * time.Millisecond)
					holding.Add(-1)
					had.Add(1)
					release()
				})
			}
			all.Wait()
			if most.Load() != 1 || had.Load() != waiters {
				t.Fatalf("KeepStale %v, round %d: %d held the lock at once and %d of %d got it", keepStale, round, most.Load(), had.Load(), waiters)
			}
		}
	}
}

// Many waiters on one dead lock without any forced order: none may be told that the lock is stale, because the one that replaced it is alive.
func TestExclusiveWaitersNeverCallAReplacedLockStale(t *testing.T) {
	const waiters = 16
	for round := range 60 {
		path := filepath.Join(t.TempDir(), "res.lock")
		if err := os.WriteFile(path, []byte(fmt.Sprintf("%d %d", 0x7FFFFFF0, time.Now().Unix())), 0o600); err != nil {
			t.Fatal(err)
		}
		var all sync.WaitGroup
		for range waiters {
			all.Go(func() {
				o := ExclusiveOptions{KeepStale: true, Poll: time.Millisecond, MaxWait: 30 * time.Second}
				release, err := lockFileOpts(context.Background(), "res", path, o, &waitReporter{o: o, start: time.Now()})
				if err != nil {
					t.Errorf("round %d: %v", round, err)
					return
				}
				release()
			})
		}
		all.Wait()
	}
}

// A lock file that was replaced after it was judged stays, however often the removal is tried.
func TestRemoveLockLeavesAReplacedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "res.lock")
	if err := os.WriteFile(path, []byte("2 200"), 0o600); err != nil {
		t.Fatal(err)
	}
	if removeLock(path, "1 100") {
		t.Fatal("a file with another holder was reported as removed")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "2 200" { //nolint:gosec // a test file
		t.Fatalf("the new holder's file changed: %q, %v", b, err)
	}
	if !removeLock(path, "2 200") {
		t.Fatal("the judged file was not removed")
	}
}
