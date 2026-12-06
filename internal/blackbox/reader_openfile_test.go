package blackbox

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// DirAccess.OpenFile is optional: a caller that gives one has EVERY open of the folder go through it (the ops reader opens with
// FILE_SHARE_DELETE this way), and a zero value is os.Open as before.

func writeHourFile(t *testing.T, dir string) string {
	t.Helper()
	name := "bb-20261027-10.ndjson"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(`{"v":1}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestDirAccessOpenFileIsUsedForEveryOpenOfTheFolder(t *testing.T) {
	dir := t.TempDir()
	name := writeHourFile(t, dir)
	var mu sync.Mutex
	var opened []string
	acc := DirAccess{Dir: dir, OpenFile: func(path string) (*os.File, error) {
		mu.Lock()
		opened = append(opened, filepath.Base(path))
		mu.Unlock()
		return os.Open(path) //nolint:gosec // G304: test opens its own temp file
	}}
	b, err := acc.ReadFile(name)
	if err != nil || string(b) != "{\"v\":1}\n" {
		t.Fatalf("ReadFile: %q %v", b, err)
	}
	rc, err := acc.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(rc); string(got) != "{\"v\":1}\n" {
		t.Errorf("Open read %q", got)
	}
	_ = rc.Close()
	if tail, err := acc.Tail(name, 4); err != nil || len(tail) == 0 {
		t.Fatalf("Tail: %q %v", tail, err)
	}
	if len(opened) != 3 || opened[0] != name || opened[1] != name || opened[2] != name {
		t.Errorf("OpenFile was called for %v, want one call for each of the three reads", opened)
	}
	// The trusted-root path goes through it too.
	opened = nil
	trusted := DirAccess{Dir: dir, Trusted: true, OpenFile: acc.OpenFile}
	if _, err := trusted.ReadFile(name); err != nil || len(opened) != 1 {
		t.Errorf("trusted read: %v, calls %v", err, opened)
	}
}

func TestDirAccessOpenFileErrorIsReturnedAndKeepsContainment(t *testing.T) {
	dir := t.TempDir()
	name := writeHourFile(t, dir)
	boom := errors.New("opener failed")
	acc := DirAccess{Dir: dir, OpenFile: func(string) (*os.File, error) { return nil, boom }}
	if _, err := acc.Open(name); !errors.Is(err, boom) {
		t.Errorf("err = %v, want the opener's error", err)
	}
	// A name with a separator is refused before the opener is ever asked.
	called := false
	acc = DirAccess{Dir: dir, OpenFile: func(p string) (*os.File, error) { called = true; return os.Open(p) }} //nolint:gosec // G304: test opens its own temp file
	if _, err := acc.Open(`..\x.ndjson`); !errors.Is(err, errLinkRefused) || called {
		t.Errorf("a traversal name reached the opener: err %v, called %v", err, called)
	}
}

func TestDirAccessZeroOpenFileChangesNothing(t *testing.T) {
	dir := t.TempDir()
	name := writeHourFile(t, dir)
	b, err := (DirAccess{Dir: dir}).ReadFile(name)
	if err != nil || string(b) != "{\"v\":1}\n" {
		t.Fatalf("%q %v", b, err)
	}
	if _, err := (DirAccess{Dir: dir}).Open("bb-20261027-11.ndjson"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a missing file is not-exist as before: %v", err)
	}
}
