package iislog

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// makeFolderLink puts a link to target at link: a junction on Windows (mklink
// /J needs no privilege), a symbolic link elsewhere.
func makeFolderLink(t *testing.T, link, target string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil { //nolint:gosec // G204: test temp paths
			t.Fatalf("mklink /J: %v: %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

// SWP-1206-4: a site log folder that is a link (a junction on Windows) is
// refused like a linked log file: nothing behind it is listed or read.
func TestSWP12064ReaderRefusesALinkedLogFolder(t *testing.T) {
	base := t.TempDir()
	elsewhere := filepath.Join(base, "elsewhere")
	if err := os.Mkdir(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	putLog(t, elsewhere, dayOne, header+goodRow)
	link := filepath.Join(base, "W3SVC1")
	makeFolderLink(t, link, elsewhere)
	r := newTestReader(t, link)
	for i := 0; i < 3; i++ {
		got, err := r.ReadRound()
		if !errors.Is(err, errFolderIsLink) {
			t.Fatalf("round %d: err = %v, want the folder refused as a link", i, err)
		}
		if got.Requests != 0 || got.BytesRead != 0 {
			t.Fatalf("round %d read through the link: %+v", i, got)
		}
	}
	if r.Attached() {
		t.Fatal("the reader attached to a log behind a linked folder")
	}
}

// SWP-1206-4: a folder swapped for a link after the reader attached is refused
// from the next round on, and the open log is not read through the link.
func TestSWP12064AFolderSwappedForALinkIsNotReadThrough(t *testing.T) {
	base := t.TempDir()
	folder := filepath.Join(base, "W3SVC1")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	putLog(t, folder, dayOne, header)
	r := newTestReader(t, folder)
	round(t, r)
	if !r.Attached() {
		t.Fatal("not attached to the real folder")
	}
	// The real folder moves away; a link to a folder holding a log of the same
	// name, with rows in it, takes its place.
	if err := os.Rename(folder, filepath.Join(base, "moved")); err != nil {
		t.Fatal(err)
	}
	elsewhere := filepath.Join(base, "elsewhere")
	if err := os.Mkdir(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	putLog(t, elsewhere, dayOne, header+goodRow+goodRow+goodRow)
	makeFolderLink(t, folder, elsewhere)
	got, err := r.ReadRound()
	if !errors.Is(err, errFolderIsLink) {
		t.Fatalf("err = %v, want the folder refused as a link", err)
	}
	if got.Requests != 0 || got.BytesRead != 0 {
		t.Fatalf("the round read the log through the link: %+v", got)
	}
}

// A real folder is still read: the check refuses links, not folders.
func TestSWP12064ARealFolderIsStillRead(t *testing.T) {
	folder := t.TempDir()
	path := putLog(t, folder, dayOne, header)
	r := newTestReader(t, folder)
	round(t, r)
	appendLog(t, path, goodRow+goodRow)
	if got := round(t, r); got.Requests != 2 {
		t.Fatalf("a real folder: %+v, want 2 requests", got)
	}
}
