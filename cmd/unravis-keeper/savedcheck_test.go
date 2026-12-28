package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/sealedfile"
)

// failingSealer opens nothing, for the reason given.
type failingSealer struct {
	xorProtector
	err error
}

func (f failingSealer) Unprotect([]byte) ([]byte, error) { return nil, f.err }

// startLog runs the keeper over dir until it has checked its saved files, and returns what it logged.
func startLog(t *testing.T, dir string, p sealedfile.Protector) string {
	t.Helper()
	var mu sync.Mutex
	var lines []string
	d := testDeps(keeper.NewMemoryListener())
	d.protector = func() (sealedfile.Protector, error) { return p, nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready, done := make(chan struct{}), make(chan error, 1)
	go func() {
		done <- serve(ctx, d, dir, "p", func(f string, a ...any) {
			mu.Lock()
			defer mu.Unlock()
			lines = append(lines, fmt.Sprintf(f, a...))
		}, func() { close(ready) })
	}()
	select {
	case <-ready: // a damaged file never keeps the keeper from answering: the other saved files still work
	case err := <-done:
		t.Fatalf("the keeper did not start: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("never ready")
	}
	cancel()
	if err := <-done; err != nil { // serve ends only after its check
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	return strings.Join(lines, "\n")
}

// BL-1561: a damaged saved file is told when the keeper starts, not when somebody first needs the password.
func TestBL1561KeeperNamesDamagedSavedFilesAtStart(t *testing.T) {
	names := []string{"SQL Server", "MongoDB", "Blackbox", "Redis", "database access"}
	dir := t.TempDir()
	if got := startLog(t, dir, xorProtector{}); strings.Contains(got, "saved-file") {
		t.Fatalf("no saved files is not damage: %s", got)
	}
	f := filesIn(dir)
	paths := []string{f.SQL, f.Mongo, f.BB, f.Redis, f.Policy}
	for _, p := range paths {
		if err := os.WriteFile(p, []byte("SECRET-not-sealed"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	bad := failingSealer{err: fmt.Errorf("%w: test", sealedfile.ErrBadData)}
	got := startLog(t, dir, bad)
	for _, n := range names {
		if !strings.Contains(got, n) {
			t.Errorf("%s is not named: %s", n, got)
		}
	}
	if strings.Count(got, "saved-file-damaged") != 4 || strings.Contains(got, "SECRET") || strings.Contains(got, dir) {
		t.Errorf("log: %s", got)
	}
	for _, p := range paths {
		if b, err := os.ReadFile(p); err != nil || string(b) != "SECRET-not-sealed" { //nolint:gosec // test reads its own temp file
			t.Errorf("%s was changed: %v", p, err)
		}
	}
	// Windows' sealing service that does not answer yet says nothing about the files.
	if got := startLog(t, dir, failingSealer{err: errors.New("the RPC server is unavailable")}); strings.Contains(got, "saved-file-damaged") {
		t.Errorf("called damaged: %s", got)
	}
}
