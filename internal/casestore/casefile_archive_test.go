package casestore_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/masterkey"
)

func arKey(t *testing.T) casestore.FileKey {
	t.Helper()
	salt := bytes.Repeat([]byte{7}, 16)
	key, err := masterkey.DeriveKey([]byte(cfPass), salt, fastParams)
	if err != nil {
		t.Fatal(err)
	}
	return casestore.FileKey{Key: key, Salt: salt, Params: fastParams}
}

func arSource(t *testing.T, e *cfEnv, info casestore.CaseInfo) casestore.CaseFileSource {
	t.Helper()
	dir := filepath.Join(e.root, string(info.ID))
	keys, _, err := casestore.ReadKeyFileAny(filepath.Join(dir, casestore.KeyFileName), e.lookup)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(keys.Zero)
	db := filepath.Join(dir, "case.db")
	return casestore.CaseFileSource{
		DBPath: db, CaseID: string(info.ID), Title: info.Title, Created: info.Created, Keys: keys,
		Hold: func() (func(), error) { return casestore.HoldCaseDB(context.Background(), db, keys.DB) },
	}
}

func TestArchivePartRoundTripChecksAndCounts(t *testing.T) {
	e := newCFEnv(t)
	info := cfSeed(t, e, "Round trip", 7)
	fk := arKey(t)
	out := t.TempDir()
	part := filepath.Join(out, "round-trip.unravis-case.part")

	var written int64
	w, err := casestore.WriteArchivePart(context.Background(), part, arSource(t, e, info), fk, func(n int64) { written += n })
	if err != nil {
		t.Fatalf("WriteArchivePart: %v", err)
	}
	if written == 0 {
		t.Error("no progress was reported")
	}
	size, sum, err := casestore.HashFile(context.Background(), part, nil)
	if err != nil || size != w.Bytes || sum != w.SHA256 {
		t.Fatalf("read back: %d %q %v, writer said %d %q", size, sum, err, w.Bytes, w.SHA256)
	}

	scratch := filepath.Join(out, ".verify")
	res, cleanup, err := casestore.CheckCaseFile(context.Background(), part, scratch, casestore.FixedKey(fk.Key), nil)
	if err != nil || cleanup != nil {
		t.Fatalf("CheckCaseFile: %v (cleanup %v)", err, cleanup)
	}
	if res.Counts.Imports != 1 || res.Counts.Events != 7 || res.Info.CaseID != string(info.ID) {
		t.Fatalf("counts %+v info %+v", res.Counts, res.Info)
	}
	if left, _ := os.ReadDir(scratch); len(left) != 0 {
		t.Fatalf("scratch folder left %d entries", len(left))
	}
	// The same file opens with the passphrase typed on another PC.
	if _, _, err := casestore.CheckCaseFile(context.Background(), part, scratch, casestore.PassphraseKey([]byte(cfPass)), nil); err != nil {
		t.Fatalf("typed passphrase: %v", err)
	}
	if _, _, err := casestore.CheckCaseFile(context.Background(), part, scratch, casestore.PassphraseKey([]byte("wrong wrong wrong")), nil); !errors.Is(err, casestore.ErrCaseFile) {
		t.Fatalf("wrong passphrase: %v, want ErrCaseFile", err)
	}
}

func TestArchivePartNeverReplacesAndCleansUp(t *testing.T) {
	e := newCFEnv(t)
	info := cfSeed(t, e, "No replace", 3)
	fk := arKey(t)
	dir := t.TempDir()

	part := filepath.Join(dir, "a.part")
	if err := os.WriteFile(part, []byte("someone else's"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := casestore.WriteArchivePart(context.Background(), part, arSource(t, e, info), fk, nil); !errors.Is(err, casestore.ErrCaseFileExists) {
		t.Fatalf("existing part: %v, want ErrCaseFileExists", err)
	}
	if b, _ := os.ReadFile(part); string(b) != "someone else's" {
		t.Fatal("an existing file was changed")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	gone := filepath.Join(dir, "b.part")
	if _, err := casestore.WriteArchivePart(ctx, gone, arSource(t, e, info), fk, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled: %v", err)
	}
	if _, err := os.Stat(gone); !os.IsNotExist(err) {
		t.Fatalf("cancelled write left %v", err)
	}

	// A step that cancels at the end of the first pass leaves nothing either.
	ctx2, cancel2 := context.WithCancel(context.Background())
	var seen int64
	gone2 := filepath.Join(dir, "c.part")
	_, err := casestore.WriteArchivePart(ctx2, gone2, arSource(t, e, info), fk, func(n int64) {
		seen += n
		cancel2()
	})
	if !errors.Is(err, context.Canceled) || seen == 0 {
		t.Fatalf("cancel mid-write: %v (seen %d)", err, seen)
	}
	if _, err := os.Stat(gone2); !os.IsNotExist(err) {
		t.Fatalf("cancel mid-write left %v", err)
	}
}

func TestCheckCaseFileFindsAFlippedByteAndCleansScratch(t *testing.T) {
	e := newCFEnv(t)
	info := cfSeed(t, e, "Flip", 4)
	fk := arKey(t)
	dir := t.TempDir()
	part := filepath.Join(dir, "flip.unravis-case")
	if _, err := casestore.WriteArchivePart(context.Background(), part, arSource(t, e, info), fk, nil); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(part)
	b[len(b)-100] ^= 0xff
	if err := os.WriteFile(part, b, 0o600); err != nil {
		t.Fatal(err)
	}
	scratch := filepath.Join(dir, ".verify")
	if _, _, err := casestore.CheckCaseFile(context.Background(), part, scratch, casestore.FixedKey(fk.Key), nil); !errors.Is(err, casestore.ErrCaseFile) {
		t.Fatalf("flipped byte: %v, want ErrCaseFile", err)
	}
	if left, _ := os.ReadDir(scratch); len(left) != 0 {
		t.Fatalf("scratch folder left %d entries", len(left))
	}
}

func TestRestoreCaseFileWithAHeldKeyMakesANewCase(t *testing.T) {
	e := newCFEnv(t)
	info := cfSeed(t, e, "Held key", 5)
	fk := arKey(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "held.unravis-case")
	if _, err := casestore.WriteArchivePart(context.Background(), file, arSource(t, e, info), fk, nil); err != nil {
		t.Fatal(err)
	}
	got, err := casestore.RestoreCaseFileWith(context.Background(), e.st, e.lookup, file, casestore.FixedKey(fk.Key))
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got.ID == info.ID || len(cfEvents2(t, e, got.ID)) != 5 {
		t.Fatalf("restored %v (original %v)", got.ID, info.ID)
	}
	if _, err := casestore.RestoreCaseFileWith(context.Background(), e.st, e.lookup, file, casestore.FixedKey(bytes.Repeat([]byte{9}, 32))); !errors.Is(err, casestore.ErrCaseFile) {
		t.Fatalf("wrong key: %v, want ErrCaseFile", err)
	}
}

func TestExistingExportStillOpensWithThePassphrase(t *testing.T) {
	// Files made before P3 (WriteCaseFile) keep opening through the new reader.
	e := newCFEnv(t)
	info := cfSeed(t, e, "Old export", 3)
	file := filepath.Join(t.TempDir(), "old.unravis-case")
	if _, err := cfExport(t, e, info, file, cfPass); err != nil {
		t.Fatal(err)
	}
	res, _, err := casestore.CheckCaseFile(context.Background(), file, filepath.Join(filepath.Dir(file), ".verify"), casestore.PassphraseKey([]byte(cfPass)), nil)
	if err != nil || res.Counts.Events != 3 {
		t.Fatalf("%+v %v", res, err)
	}
}

// The hold on a case file is a read transaction: a writer on another handle must
// still commit while it is held (an import's closing checkpoint does wait for the
// hold, so a plain write is used; go-sqlite3 0.37 began plain transactions IMMEDIATE,
// which would have blocked every import for the whole copy).
func TestHoldCaseDBDoesNotBlockWriters(t *testing.T) {
	e := newCFEnv(t)
	info := cfSeed(t, e, "Hold", 3)
	c, err := e.st.Open(context.Background(), info.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	release, err := arSource(t, e, info).Hold()
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	done := make(chan struct{})
	var werr error
	go func() {
		defer close(done)
		werr = c.(interface {
			SetEnvs(context.Context, []string) error
		}).SetEnvs(context.Background(), []string{"prod"})
	}()
	select {
	case <-done:
		if werr != nil {
			t.Fatalf("write while the case file was held: %v", werr)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a write did not commit while the case file was held: the hold blocks writers")
	}
}

// BL-650 / BL-660: a crash right after the .part was created leaves an empty file. A later job for the same name clears it (only it) and
// writes the file; anything with content, a fresh empty file (a job that may still be running) and a name another job of this process holds are
// never touched.
func TestArchivePartRecoversFromACrashedEmptyLeftover(t *testing.T) {
	e := newCFEnv(t)
	info := cfSeed(t, e, "Crashed", 3)
	fk := arKey(t)
	dir := t.TempDir()
	age := func(p string, d time.Duration) {
		t.Helper()
		past := time.Now().Add(-d)
		if err := os.Chtimes(p, past, past); err != nil {
			t.Fatal(err)
		}
	}

	// the crash: O_EXCL made the file, the process died before the first byte
	crashed := filepath.Join(dir, "crashed.part")
	if err := os.WriteFile(crashed, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	age(crashed, 5*time.Minute)
	w, err := casestore.WriteArchivePart(context.Background(), crashed, arSource(t, e, info), fk, nil)
	if err != nil {
		t.Fatalf("a crashed empty leftover blocked the retry: %v", err)
	}
	size, sum, err := casestore.HashFile(context.Background(), crashed, nil)
	if err != nil || size != w.Bytes || sum != w.SHA256 || size == 0 {
		t.Fatalf("the retried file: %d %q %v (writer said %d %q)", size, sum, err, w.Bytes, w.SHA256)
	}
	cf, err := casestore.OpenCaseFileWith(crashed, casestore.FixedKey(fk.Key))
	if err != nil {
		t.Fatalf("the retried file does not open: %v", err)
	}
	_ = cf.Close()

	// a fresh empty file may belong to a job that is running now (here or on another PC): not ours to clear
	fresh := filepath.Join(dir, "fresh.part")
	if err := os.WriteFile(fresh, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := casestore.WriteArchivePart(context.Background(), fresh, arSource(t, e, info), fk, nil); !errors.Is(err, casestore.ErrCaseFileExists) {
		t.Fatalf("fresh empty file: %v, want ErrCaseFileExists", err)
	}
	if fi, err := os.Lstat(fresh); err != nil || fi.Size() != 0 {
		t.Fatalf("a fresh empty file was changed: %v", err)
	}

	// a file with content is never replaced, however old: a partial or a complete part is not a placeholder
	for name, content := range map[string][]byte{"partial.part": []byte("UNRAVIS-partial-bytes"), "complete.part": bytes.Repeat([]byte("x"), 4096)} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, content, 0o600); err != nil {
			t.Fatal(err)
		}
		age(p, 72*time.Hour)
		if _, err := casestore.WriteArchivePart(context.Background(), p, arSource(t, e, info), fk, nil); !errors.Is(err, casestore.ErrCaseFileExists) {
			t.Fatalf("%s: %v, want ErrCaseFileExists", name, err)
		}
		b, _ := os.ReadFile(p) //nolint:gosec // a path the test made
		if !bytes.Equal(b, content) {
			t.Fatalf("%s was changed", name)
		}
	}

	// a directory is not a leftover either
	d := filepath.Join(dir, "dir.part")
	if err := os.Mkdir(d, 0o700); err != nil {
		t.Fatal(err)
	}
	age(d, 5*time.Minute)
	if _, err := casestore.WriteArchivePart(context.Background(), d, arSource(t, e, info), fk, nil); err == nil {
		t.Fatal("a directory was replaced")
	}
	if fi, err := os.Lstat(d); err != nil || !fi.IsDir() {
		t.Fatal("the directory is gone")
	}
}

// A write refused before it starts leaves no file.
func TestArchivePartRefusedWriteLeavesNoFile(t *testing.T) {
	e := newCFEnv(t)
	info := cfSeed(t, e, "Fails", 3)
	fk := arKey(t)
	fk.Key = fk.Key[:5] // not a key: the writer refuses before it creates anything
	part := filepath.Join(t.TempDir(), "f.part")
	if _, err := casestore.WriteArchivePart(context.Background(), part, arSource(t, e, info), fk, nil); err == nil {
		t.Fatal("a short key was accepted")
	}
	if _, err := os.Lstat(part); err == nil {
		t.Fatal("a refused write left a file")
	}
}
