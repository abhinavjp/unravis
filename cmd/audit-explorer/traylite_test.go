package main

import (
	"os"
	"path/filepath"
	"testing"
)

// BL-617: the tray offers "Open Unravis Lite".
func TestBL617FindLiteTakesOnlyAPlainFile(t *testing.T) {
	empty, asDir, ok := t.TempDir(), t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(asDir, liteExe), 0o700); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(ok, liteExe)
	if err := os.WriteFile(want, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := findLite([]string{empty, asDir, ok}); got != want {
		t.Fatalf("findLite = %q, want %q", got, want)
	}
	if got := findLite([]string{empty, asDir}); got != "" {
		t.Fatalf("findLite = %q, want nothing", got)
	}
}

func TestBL617TrayOffersLiteOnlyWhenItIsThere(t *testing.T) {
	path := ""
	opened := make(chan string, 1)
	d := trayDeps{
		reopen: func() {}, quit: func() {}, openLogs: func() {},
		autostartAllowed: func() bool { return false },
		litePath:         func() string { return path },
		openLite:         func(p string) error { opened <- p; return nil },
	}
	has := func() bool {
		for _, it := range trayMenu(d) {
			if it.ID == idLite {
				return it.Text == "Open Unravis Lite"
			}
		}
		return false
	}
	if has() {
		t.Fatal("Lite offered with no Lite on this PC")
	}
	path = "somewhere"
	if !has() {
		t.Fatal("Lite not offered although it is there")
	}
	trayOnSelect(d)(idLite)
	if got := <-opened; got != path {
		t.Fatalf("opened %q", got)
	}
}
