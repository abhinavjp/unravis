package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newMoveTxn is a Txn with a real journal and backup folder in a temporary folder, for the move tests.
func newMoveTxn(t *testing.T) (*Txn, string) {
	t.Helper()
	dir := t.TempDir()
	j, err := NewJournal(filepath.Join(dir, JournalName), OpInstall, "1.0.0", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var keep []string
	return &Txn{j: j, keep: &keep, backups: filepath.Join(dir, "backup")}, dir
}

// crossDrive makes renameFile refuse a direct move of src (as Windows does between two drives) and passes every other rename to
// onOther.
func crossDrive(t *testing.T, src string, onOther func(from, to string) error) {
	t.Helper()
	old := renameFile
	t.Cleanup(func() { renameFile = old })
	renameFile = func(from, to string) error {
		if from == src {
			return errors.New("not the same device")
		}
		return onOther(from, to)
	}
}

// WO20-F01: between two drives a file moved into the backup folder is copied under a ".part" name and renamed only when whole, so the
// backup name never holds a cut-off copy.
func TestRemoveFileBetweenDrivesRenamesAWholeCopyIntoTheBackup(t *testing.T) {
	tx, dir := newMoveTxn(t)
	src := filepath.Join(dir, "blackbox.json")
	body := strings.Repeat("settings ", 100000) // larger than one copy chunk
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var renames []string
	crossDrive(t, src, func(from, to string) error {
		if _, err := os.Stat(to); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the backup %s was there before the rename (err %v)", to, err)
		}
		if got, err := os.ReadFile(from); err != nil || string(got) != body { //nolint:gosec // test reads its own temp file
			t.Errorf("the copy renamed into the backup is not whole (%d bytes, err %v)", len(got), err)
		}
		renames = append(renames, filepath.Base(from)+" -> "+filepath.Base(to))
		return os.Rename(from, to)
	})
	if err := tx.RemoveFile(src, "test file"); err != nil {
		t.Fatal(err)
	}
	if len(renames) != 1 || renames[0] != "1-blackbox.json.part -> 1-blackbox.json" {
		t.Fatalf("renames = %q, want the whole copy renamed into the backup", renames)
	}
	if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the moved file is still there (err %v)", err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "backup", "1-blackbox.json")); err != nil || string(got) != body { //nolint:gosec // test reads its own temp file
		t.Fatalf("backup: %d bytes, err %v", len(got), err)
	}
}

// A copy that never became whole (here the last rename fails, as when the run is stopped) leaves no backup, so the rollback keeps the
// original instead of putting a cut-off copy over it.
func TestRollbackKeepsTheOriginalWhenTheBackupCopyWasCutOff(t *testing.T) {
	tx, dir := newMoveTxn(t)
	src := filepath.Join(dir, "unravis-blackbox.exe")
	if err := os.WriteFile(src, []byte("the old program"), 0o600); err != nil {
		t.Fatal(err)
	}
	crossDrive(t, src, func(string, string) error { return errors.New("stopped") })
	if err := tx.keepOld(src, "Blackbox program"); err == nil {
		t.Fatal("keepOld must report the failed move")
	}
	if _, err := os.Stat(filepath.Join(dir, "backup", "1-unravis-blackbox.exe")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a backup stands under its name although the copy never finished (err %v)", err)
	}
	if left := Rollback(nil, tx.j.Undos(), nil); len(left) != 0 {
		t.Fatalf("left = %q", left)
	}
	if got, err := os.ReadFile(src); err != nil || string(got) != "the old program" { //nolint:gosec // test reads its own temp file
		t.Fatalf("original after the rollback = %q, %v", got, err)
	}
}

// WO20 fix review: a run killed in the middle of the copy leaves only "<n>-<name>.part" in the backup folder, with the restore already
// journalled. The rollback must keep the original as it is and never take the cut-off ".part" for the backup.
func TestRollbackIgnoresAPartLeftByAKilledRun(t *testing.T) {
	tx, dir := newMoveTxn(t)
	src := filepath.Join(dir, StateFileName)
	if err := os.WriteFile(src, []byte("the whole state"), 0o600); err != nil {
		t.Fatal(err)
	}
	b, err := tx.backupPath(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.record(Undo{Kind: UndoRestoreFile, Path: src, Backup: b, Note: "state replaced: restore from backup " + b}); err != nil {
		t.Fatal(err)
	}
	part := b + ".part"
	if filepath.Base(part) != "1-"+StateFileName+".part" || !backupEntry(filepath.Base(part)) {
		t.Fatalf("the hand-made leftover %q does not follow the backup folder's name rules", filepath.Base(part))
	}
	if err := os.WriteFile(part, []byte("the who"), 0o600); err != nil { // cut off mid-copy
		t.Fatal(err)
	}
	if left := Rollback(nil, tx.j.Undos(), nil); len(left) != 0 {
		t.Fatalf("left = %q", left)
	}
	if got, err := os.ReadFile(src); err != nil || string(got) != "the whole state" { //nolint:gosec // test reads its own temp file
		t.Fatalf("original after the rollback = %q, %v", got, err)
	}
	if _, err := os.Stat(b); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the .part was turned into the backup (err %v)", err)
	}
	// The rollback may clear the backup folder it made (the .part counts as ours there), but never moves the .part anywhere else.
	if got, err := os.ReadFile(part); err == nil && string(got) != "the who" { //nolint:gosec // test reads its own temp file
		t.Fatalf("the .part was changed: %q", got)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

// copyFile flushes the copy to disk before it reports it whole; a failed flush is a failed copy and leaves nothing under dst.
func TestCopyFileSyncsBeforeClose(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a"), filepath.Join(dir, "b.part")
	if err := os.WriteFile(src, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := syncFile
	t.Cleanup(func() { syncFile = old })
	synced := 0
	syncFile = func(f *os.File) error { synced++; return f.Sync() }
	if err := copyFile(context.Background(), src, dst); err != nil || synced != 1 {
		t.Fatalf("copy: err %v, synced %d times", err, synced)
	}
	dst2 := filepath.Join(dir, "c.part")
	syncFile = func(*os.File) error { return errors.New("disk gone") }
	if err := copyFile(context.Background(), src, dst2); err == nil || err.Error() != "disk gone" {
		t.Fatalf("a failed flush must fail the copy: %v", err)
	}
	if _, err := os.Stat(dst2); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a copy that was not flushed stays under its name (err %v)", err)
	}
}
