//go:build windows

package auditlog

import (
	"errors"
	"os"
	"path/filepath"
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
