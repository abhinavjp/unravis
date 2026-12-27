package sealedfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMarkTellsSavesApart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.sealed")
	save := func(text string, when time.Time) {
		t.Helper()
		if err := WriteAtomic(path, "x-*.tmp", []byte(text)); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	var never Mark
	none := MarkOf(path)
	if !never.Changed() || none.Changed() || !none.ModTime().IsZero() {
		t.Fatal("a mark never taken must read changed, a file still missing must not")
	}
	save("aaaa", now)
	a := MarkOf(path)
	if !none.Changed() || a.Changed() || a.ModTime().IsZero() {
		t.Fatal("a first save must read changed, an untouched file must not")
	}
	save("bbbb", now)
	if !a.Changed() {
		t.Error("another text with the same length and time reads unchanged")
	}
	b := MarkOf(path)
	save("bbbb", now.Add(time.Second))
	if !b.Changed() {
		t.Error("the same text saved later reads unchanged")
	}
	c := MarkOf(path)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if !c.Changed() {
		t.Error("a removed file reads unchanged")
	}
}

// Once the file is older than a tick of the file clock its bytes are not opened again: an open handle could make the
// save of a new password fail on Windows.
func TestMarkOfASettledFileIsNotReadAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.sealed")
	if err := os.WriteFile(path, []byte("aaaa"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	m := MarkOf(path)
	seen := m.seen
	if m.Changed() || !m.seen.Equal(seen) {
		t.Error("a settled file was read again")
	}
}
