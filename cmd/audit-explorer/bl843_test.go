package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/server"
)

func TestBL843LooksLessOftenWhileNobodyIsThere(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := newBBCache(func(context.Context) []server.BlackboxGlance { return nil }, func() time.Time { return now })
	away := false
	c.away = func() bool { return away }
	c.refresh(context.Background())
	now = now.Add(bbRefreshEvery)
	if !c.due() {
		t.Fatal("someone is here: every tick looks")
	}
	away = true
	if c.due() {
		t.Fatal("nobody here and the last look is a minute old")
	}
	now = now.Add(bbAwayEvery)
	if !c.due() {
		t.Fatal("nobody here: still looks every bbAwayEvery")
	}
}

func TestBL843MemoryIsTrimmedToWhatIsReadBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.json")
	m := openBBMemory(path)
	for i := range bbToldKeep {
		m.addTold(strings.Repeat("x", 400) + string(rune('A'+i)))
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > toldMaxBytes {
		t.Fatalf("file %v, %v: over the %d bytes that are read", info, err, toldMaxBytes)
	}
	if again := openBBMemory(path); !again.hasTold(strings.Repeat("x", 400) + string(rune('A'+bbToldKeep-1))) {
		t.Fatal("the newest told key was lost")
	}
}

func TestBL843OldMemoryMovesOnce(t *testing.T) {
	dir := t.TempDir()
	old, path := filepath.Join(dir, "old.json"), filepath.Join(dir, "new", "m.json")
	if err := os.WriteFile(old, []byte(`{"told":["a"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	moveOnce(old, path)
	if !openBBMemory(path).hasTold("a") {
		t.Fatal("not moved")
	}
	if err := os.WriteFile(old, []byte(`{"told":["b"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	moveOnce(old, path)
	if openBBMemory(path).hasTold("b") {
		t.Fatal("an existing file was replaced")
	}
}
