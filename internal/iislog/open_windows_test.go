//go:build windows

package iislog

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// Go's os.Open leaves out FILE_SHARE_DELETE, so while a round held a log open
// IIS could not roll it over and an administrator could not delete it. These
// tests hold the handles the reader opens and do what IIS and administrators do.

func TestSharedOpenLetsAnotherHandleRenameAndDelete(t *testing.T) {
	folder := t.TempDir()
	path := putLog(t, folder, dayOne, header+goodRow)
	f, err := openShared(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	moved := filepath.Join(folder, "moved.log")
	if err := os.Rename(path, moved); err != nil {
		t.Fatalf("rename while open: %v", err)
	}
	if err := os.Remove(moved); err != nil {
		t.Fatalf("delete while open: %v", err)
	}
	buf := make([]byte, len(header))
	if n, err := f.ReadAt(buf, 0); err != nil || string(buf[:n]) != header {
		t.Fatalf("the open handle still reads: %d %v", n, err)
	}
	// What it opens is a plain file only.
	if _, err := openShared(folder); err == nil {
		t.Fatal("a folder opened as a log")
	}
	if _, err := openShared(filepath.Join(folder, "missing.log")); !os.IsNotExist(err) {
		t.Fatalf("missing file: %v", err)
	}
	dir, err := openDirShared(folder)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dir.Close() }()
	renamed := folder + "-renamed"
	if err := os.Rename(folder, renamed); err != nil {
		t.Fatalf("rename of a folder that is open for listing: %v", err)
	}
	if err := os.Rename(renamed, folder); err != nil {
		t.Fatal(err)
	}
}

func TestLogCanBeRenamedAndDeletedWhileARoundReadsIt(t *testing.T) {
	folder := t.TempDir()
	path := putLog(t, folder, dayOne, header)
	r := newTestReader(t, folder)
	round(t, r)
	appendLog(t, path, goodRow+goodRow)
	var renameErr, deleteErr error
	r.midRead = func() {
		r.midRead = nil
		moved := filepath.Join(folder, "rolled.log")
		renameErr = os.Rename(path, moved)
		if renameErr == nil {
			deleteErr = os.Remove(moved)
		}
	}
	got := round(t, r)
	if renameErr != nil || deleteErr != nil {
		t.Fatalf("while the round had the log open: rename %v, delete %v", renameErr, deleteErr)
	}
	if got.Requests != 2 {
		t.Fatalf("the round still reads through its handle: %+v", got)
	}
	// The next round sees the file gone.
	if got := round(t, r); got.Markers != Reset || r.Attached() {
		t.Fatalf("after the delete: %+v attached=%v", got, r.Attached())
	}
}

func TestFolderBeingListedAcrossRoundsCanBeRenamedBetweenRounds(t *testing.T) {
	parent := t.TempDir()
	folder := filepath.Join(parent, "W3SVC1")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 300; i++ {
		putLog(t, folder, fmt.Sprintf("unrelated-%04d.log", i), "")
	}
	putLog(t, folder, dayOne, header+goodRow)
	r := newTestReader(t, folder)
	if got := round(t, r); got.Markers != DiscoveryPending {
		t.Fatalf("first round: %+v", got)
	}
	// An administrator moves the folder aside between rounds (no handle of ours may block that).
	aside := filepath.Join(parent, "W3SVC1.old")
	if err := os.Rename(folder, aside); err != nil {
		t.Fatalf("rename between rounds: %v", err)
	}
	if _, err := r.ReadRound(); !os.IsNotExist(err) {
		t.Fatalf("a folder that is gone: %v", err)
	}
	if err := os.Rename(aside, folder); err != nil {
		t.Fatal(err)
	}
	// The listing starts again from the top and finishes.
	for i := 0; i < 4 && !r.Attached(); i++ {
		round(t, r)
	}
	if !r.Attached() {
		t.Fatalf("no file found after the folder came back (scanning=%v)", r.scanning)
	}
}

func TestReaderDoesNotCountARoundWhoseLogCannotBeOpened(t *testing.T) {
	folder := t.TempDir()
	path := putLog(t, folder, dayOne, header)
	r := newTestReader(t, folder)
	round(t, r)
	appendLog(t, path, goodRow)
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ReadRound()
	if err == nil || r.Opened() || got.Requests != 0 || !r.Attached() {
		t.Fatalf("locked log: %+v, %v, opened=%v", got, err, r.Opened())
	}
	if err := windows.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	if got := round(t, r); got.Requests != 1 || !r.Opened() {
		t.Fatalf("the row written while it was locked is counted once it opens: %+v", got)
	}
}

// SWP-1206-4: the folder is opened as itself, never through a junction.
func TestSWP12064OpenDirSharedRefusesAJunction(t *testing.T) {
	base := t.TempDir()
	elsewhere := filepath.Join(base, "elsewhere")
	if err := os.Mkdir(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "W3SVC1")
	makeFolderLink(t, link, elsewhere)
	if f, err := openDirShared(link); err == nil {
		_ = f.Close()
		t.Fatal("a junction was opened as the log folder")
	} else if !errors.Is(err, errFolderIsLink) {
		t.Fatalf("err = %v, want the folder refused as a link", err)
	}
	f, err := openDirShared(elsewhere)
	if err != nil {
		t.Fatalf("a real folder: %v", err)
	}
	_ = f.Close()
}

// SWP-1206-4: a log opened by a path that goes through a junction at its folder
// is refused even though the file itself is a plain file: this closes the gap
// between the round's folder check and the file open.
func TestSWP12064OpenSharedRefusesAFileReachedThroughAFolderJunction(t *testing.T) {
	base := t.TempDir()
	elsewhere := filepath.Join(base, "elsewhere")
	if err := os.Mkdir(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	putLog(t, elsewhere, dayOne, header+goodRow)
	link := filepath.Join(base, "W3SVC1")
	makeFolderLink(t, link, elsewhere)
	if f, err := openShared(filepath.Join(link, dayOne)); err == nil {
		_ = f.Close()
		t.Fatal("a log was opened through a folder junction")
	} else if !errors.Is(err, errFolderIsLink) {
		t.Fatalf("err = %v, want the folder refused as a link", err)
	}
	f, err := openShared(filepath.Join(elsewhere, dayOne))
	if err != nil {
		t.Fatalf("the same log in its real folder: %v", err)
	}
	_ = f.Close()
	// A short (8.3) folder name is the same folder: not refused.
	short, err := shortName(elsewhere)
	if err != nil || short == elsewhere {
		t.Logf("no short name on this volume (%v): the 8.3 case is not checked here", err)
		return
	}
	f, err = openShared(filepath.Join(short, dayOne))
	if err != nil {
		t.Fatalf("the log by the folder's short name %q: %v", short, err)
	}
	_ = f.Close()
}

// SWP-1206-4: a log opened through a junction that is then swapped back for a
// real folder is refused: its real parent is the junction's target, not the
// folder now at that name.
func TestSWP12064AFileOpenedThroughAJunctionSwappedBackIsRefused(t *testing.T) {
	base := t.TempDir()
	elsewhere := filepath.Join(base, "elsewhere")
	if err := os.Mkdir(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	putLog(t, elsewhere, dayOne, header+goodRow)
	link := filepath.Join(base, "W3SVC1")
	makeFolderLink(t, link, elsewhere)
	p, err := windows.UTF16PtrFromString(filepath.Join(link, dayOne))
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ, shareAll, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	if err := os.Remove(link); err != nil { // removes the junction, not its target
		t.Fatal(err)
	}
	if err := os.Mkdir(link, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := fileIsInFolder(h, link); !errors.Is(err, errFolderIsLink) {
		t.Fatalf("err = %v, want the file refused as not in the folder", err)
	}
	// The same check passes for the folder the file really is in.
	if err := fileIsInFolder(h, elsewhere); err != nil {
		t.Fatalf("the file's real folder: %v", err)
	}
}

func shortName(path string) (string, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, windows.MAX_PATH)
	n, err := windows.GetShortPathName(p, &buf[0], uint32(len(buf)))
	if err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:n]), nil
}
