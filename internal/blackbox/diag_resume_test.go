package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// openFailingDiagFS is failingDiagFS with two more switches: failOpen refuses to
// open the current file, and failRestore refuses to put the old copy back from
// its side name.
type openFailingDiagFS struct {
	failingDiagFS
	failOpen, failRestore bool
}

func (f *openFailingDiagFS) OpenFile(name string, flag int, perm os.FileMode) (*os.File, error) {
	if f.failOpen {
		return nil, errors.New("open refused")
	}
	return f.failingDiagFS.OpenFile(name, flag, perm)
}

func (f *openFailingDiagFS) Rename(a, b string) error {
	if f.failRestore && strings.HasSuffix(a, ".tmp") {
		return errors.New("restore refused")
	}
	return f.failingDiagFS.Rename(a, b)
}

// BL-713: a stuck log whose rotation works but whose file cannot be opened is
// not "growing again". The resumed event comes once, after a line is written.
func TestBL713ResumedOnlyAfterTheFileIsOpenAndWritten(t *testing.T) {
	dir := t.TempDir()
	c := &clock{t: t0}
	d := OpenDiagLog(dir, c.now)
	defer d.Close()
	fs := &openFailingDiagFS{failingDiagFS: failingDiagFS{failRename: true, failTruncate: true}}
	d.fsys = fs
	stuck, resumed := 0, 0
	d.SetOnStuck(func() { stuck++ })
	d.SetOnResumed(func() { resumed++ })
	fillDiagNearCap(t, d, c, dir)
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(time.Millisecond)
		d.Line("round", "pad", strings.Repeat("x", 150))
	}
	if stuck != 1 {
		t.Fatalf("stuck raised %d times, want once", stuck)
	}
	// The rotation can work now, but the file cannot be opened.
	fs.failRename, fs.failTruncate, fs.failOpen = false, false, true
	c.t = c.t.Add(2 * time.Minute)
	d.Line("round", "seq", "not-yet")
	if resumed != 0 {
		t.Fatalf("resumed raised %d times while the file is not open", resumed)
	}
	c.t = c.t.Add(2 * time.Minute)
	d.Line("round", "seq", "still-not")
	if resumed != 0 || stuck != 1 {
		t.Fatalf("stuck %d resumed %d while the file still cannot be opened, want 1 and 0", stuck, resumed)
	}
	// The file opens again: the next line is written, and that is when the log
	// says it is growing again, once.
	fs.failOpen = false
	c.t = c.t.Add(2 * time.Minute)
	d.Line("round", "seq", "back")
	if !strings.Contains(string(d.Tail(DiagTailBytes)), "seq=back") {
		t.Fatal("the line after the file opened again is missing")
	}
	if resumed != 1 || stuck != 1 {
		t.Fatalf("stuck %d resumed %d after the file opened, want 1 and 1", stuck, resumed)
	}
	c.t = c.t.Add(time.Millisecond)
	d.Line("round", "seq", "more")
	if resumed != 1 {
		t.Fatalf("resumed raised %d times in all, want once", resumed)
	}
}

// BL-713: when the old ".1" was moved aside and cannot be put back, the log says
// so in a line, the tail still reads it from its side name, and the next
// rotation puts it back first instead of deleting it as a leftover (that
// rotation then replaces it with the newer log, as any rotation does).
func TestBL713FailedRestoreOfTheOldCopyIsWrittenAndKept(t *testing.T) {
	dir := t.TempDir()
	const oldText = "2020-01-01T00:00:00.000Z round old=kept\n"
	oldPath := filepath.Join(dir, diagOldName)
	if err := os.WriteFile(oldPath, []byte(oldText), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: t0}
	d := OpenDiagLog(dir, c.now)
	defer d.Close()
	fs := &openFailingDiagFS{failingDiagFS: failingDiagFS{failRename: true, noReplace: true}, failRestore: true}
	d.fsys = fs
	fillDiagNearCap(t, d, c, dir)
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(time.Millisecond)
		d.Line("round", "pad", strings.Repeat("x", 150))
	}
	if !strings.Contains(string(d.Tail(DiagTailBytes)), "kind=diag-old-copy-aside") {
		t.Fatal("a failed restore of the old copy must be written in the log")
	}
	aside := oldPath + ".tmp"
	if got, err := os.ReadFile(aside); err != nil || string(got) != oldText { //nolint:gosec // G304: a test temp file
		t.Fatalf("the old copy must still be at its side name: %q, %v", got, err)
	}
	if !strings.Contains(string(d.Tail(DiagTailBytes)), "old=kept") {
		t.Fatal("the tail must still read the old copy from its side name")
	}
	// The way clears: the next rotation puts the old copy back first, then
	// rotates as usual. Nothing removes the side file before that.
	fs.failRename, fs.noReplace, fs.failRestore = false, false, false
	fs.removed = nil
	fillDiagNearCap(t, d, c, dir)
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(time.Millisecond)
		d.Line("round", "pad", strings.Repeat("z", 150))
	}
	for _, n := range fs.removed {
		if n == diagOldName+".tmp" {
			t.Fatal("the side file holding the old copy was removed")
		}
	}
	if _, err := os.Stat(aside); err == nil {
		t.Fatal("the old copy was not put back from its side name")
	}
	if got, err := os.ReadFile(oldPath); err != nil || len(got) < diagMaxBytes-1000 { //nolint:gosec // G304: a test temp file
		t.Fatalf("after the rotation the old file is %d bytes (%v), want the full previous log", len(got), err)
	}
}

// BL-713: if the file cannot be opened right after a failed restore, the note
// is written once the file opens again, not dropped.
func TestBL713AsideNoteWaitsForTheFileToOpen(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, diagOldName)
	if err := os.WriteFile(oldPath, []byte("2020-01-01T00:00:00.000Z round old=kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: t0}
	d := OpenDiagLog(dir, c.now)
	defer d.Close()
	fs := &openFailingDiagFS{failingDiagFS: failingDiagFS{failRename: true, noReplace: true}, failRestore: true}
	d.fsys = fs
	fillDiagNearCap(t, d, c, dir)
	fs.failOpen = true
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(time.Millisecond)
		d.Line("round", "pad", strings.Repeat("x", 150))
	}
	if strings.Contains(string(d.Tail(DiagTailBytes)), "kind=diag-old-copy-aside") {
		t.Fatal("the note cannot be in a file that did not open")
	}
	fs.failOpen = false
	c.t = c.t.Add(2 * time.Minute)
	d.Line("round", "seq", "back")
	tail := string(d.Tail(DiagTailBytes))
	if strings.Count(tail, "kind=diag-old-copy-aside") != 1 || !strings.Contains(tail, "seq=back") {
		t.Fatalf("want the note once and the new line after the file opened:\n%s", tail)
	}
}

// BL-713: a side file that could not be put back and is still there after a
// rotation that worked is older than the new ".1": it is dropped, so the log
// stays two files.
func TestBL713LeftoverSideFileIsDroppedAfterARotationThatWorked(t *testing.T) {
	dir := t.TempDir()
	aside := filepath.Join(dir, diagOldName+".tmp")
	if err := os.WriteFile(aside, []byte("older\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: t0}
	d := OpenDiagLog(dir, c.now)
	defer d.Close()
	d.fsys = &openFailingDiagFS{failRestore: true}
	fillDiagNearCap(t, d, c, dir)
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(time.Millisecond)
		d.Line("round", "pad", strings.Repeat("x", 150))
	}
	if _, err := os.Stat(aside); err == nil {
		t.Fatal("the side file was left beside the new .1")
	}
	if got, err := os.ReadFile(filepath.Join(dir, diagOldName)); err != nil || len(got) < diagMaxBytes-1000 { //nolint:gosec // G304: a test temp file
		t.Fatalf("the new .1 is %d bytes (%v)", len(got), err)
	}
}

// BL-713: a copy that is put back before any note was written leaves no note:
// the note would say the copy is aside when it is in place.
func TestBL713NoNoteOnceTheOldCopyIsBackInPlace(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, diagOldName)
	if err := os.WriteFile(oldPath, []byte("2020-01-01T00:00:00.000Z round old=kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: t0}
	d := OpenDiagLog(dir, c.now)
	defer d.Close()
	// The put-back fails and the emptying fails too: stuck, nothing written.
	fs := &openFailingDiagFS{failingDiagFS: failingDiagFS{failRename: true, noReplace: true, failTruncate: true}, failRestore: true}
	d.fsys = fs
	fillDiagNearCap(t, d, c, dir)
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(time.Millisecond)
		d.Line("round", "pad", strings.Repeat("x", 150))
	}
	// Next try: the put-back works, the rename still fails, the emptying works.
	fs.failRestore, fs.failTruncate = false, false
	c.t = c.t.Add(2 * time.Minute)
	d.Line("round", "seq", "back")
	tail := string(d.Tail(DiagTailBytes))
	if strings.Contains(tail, "kind=diag-old-copy-aside") {
		t.Fatalf("a note says the copy is aside while it is in place:\n%s", tail)
	}
	if got, err := os.ReadFile(oldPath); err != nil || !strings.Contains(string(got), "old=kept") { //nolint:gosec // G304: a test temp file
		t.Fatalf("the old copy is not back in place: %q, %v", got, err)
	}
}

// BL-713: where a rename cannot overwrite, the rotation after a failed put-back
// still works: the copy goes back, is moved aside again, and the new ".1" takes
// its place with no side file left.
func TestBL713RotationAfterAFailedPutBackWhereRenameCannotOverwrite(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, diagOldName)
	if err := os.WriteFile(oldPath, []byte("2020-01-01T00:00:00.000Z round old=kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := &clock{t: t0}
	d := OpenDiagLog(dir, c.now)
	defer d.Close()
	fs := &openFailingDiagFS{failingDiagFS: failingDiagFS{failRename: true, noReplace: true}, failRestore: true}
	d.fsys = fs
	fillDiagNearCap(t, d, c, dir)
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(time.Millisecond)
		d.Line("round", "pad", strings.Repeat("x", 150))
	}
	fs.failRename, fs.failRestore = false, false // noReplace stays
	fillDiagNearCap(t, d, c, dir)
	for i := 0; i < 5; i++ {
		c.t = c.t.Add(time.Millisecond)
		d.Line("round", "pad", strings.Repeat("z", 150))
	}
	if _, err := os.Stat(oldPath + ".tmp"); err == nil {
		t.Fatal("a side file was left behind")
	}
	got, err := os.ReadFile(oldPath) //nolint:gosec // G304: a test temp file
	if err != nil || strings.Contains(string(got), "old=kept") || len(got) < diagMaxBytes-1000 {
		t.Fatalf("the new .1 did not replace the old copy (%d bytes, %v)", len(got), err)
	}
}
