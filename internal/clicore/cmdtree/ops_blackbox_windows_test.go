//go:build windows

package cmdtree

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// The live recorder appends to the current hourly file, rotates it and deletes old ones. A reader that opens with os.Open leaves out
// FILE_SHARE_DELETE, so on Windows the recorder's rename or delete fails ("used by another process"). The reader opens through
// guard.OpenShared (opsOpenFile). The test does what the recorder does while a file is open in the reader: it appends, renames and
// deletes, and the reader still reads the file to its end. The control opens one file the plain way and shows that the rename then
// fails: if the reader used os.Open, the first half of the test would fail.
func TestOpsReaderOpenFileLetsTheRecorderAppendRenameAndDelete(t *testing.T) {
	fx := opsRecord3h(t)
	newOpsEnv(t)
	ctx := context.Background()
	src := opsFolderSource(fx.dir)

	name := "bb-20261201-11.ndjson"
	path := filepath.Join(fx.dir, name)
	before, err := os.ReadFile(path) //nolint:gosec // G304: test-only path under a temp directory
	if err != nil {
		t.Fatal(err)
	}
	rc, err := src.OpenFile(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0) //nolint:gosec // G304: test-only path under a temp directory
	if err != nil {
		t.Fatalf("the recorder cannot append while the reader has the file open: %v", err)
	}
	if _, err := f.WriteString(`{"v":1,"run":"r1","seq":9999,"t":"2026-12-01T11:59:59Z"}` + "\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if err := os.Rename(path, path+".rotated"); err != nil {
		t.Fatalf("the recorder cannot rename while the reader has the file open: %v", err)
	}
	if err := os.Remove(path + ".rotated"); err != nil {
		t.Fatalf("the recorder cannot delete while the reader has the file open: %v", err)
	}
	got, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("the reader failed after the file was rotated and deleted: %v", err)
	}
	if !bytes.HasPrefix(got, before) {
		t.Errorf("the reader lost the bytes it had opened: %d bytes, the file held %d", len(got), len(before))
	}

	// Control: an open without FILE_SHARE_DELETE blocks the rename.
	plain := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: fx.dir})
	other := "bb-20261201-12.ndjson"
	rc2, err := plain.OpenFile(ctx, other)
	if err != nil {
		t.Fatal(err)
	}
	renameErr := os.Rename(filepath.Join(fx.dir, other), filepath.Join(fx.dir, other+".rotated"))
	_ = rc2.Close()
	if renameErr == nil {
		t.Error("control: a file opened with os.Open could be renamed, so this test would not notice os.Open")
	}
}

func TestOpsBlackboxRefusesAJunctionAsTheFolderAndOnTheWay(t *testing.T) {
	fx := opsRecord3h(t)
	link := filepath.Join(t.TempDir(), "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, fx.dir).CombinedOutput(); err != nil { //nolint:gosec // G204: test-only helper runs a fixed command or a binary the test built itself
		t.Skipf("no junction here: %v: %s", err, out)
	}
	t.Cleanup(func() { _ = os.Remove(link) }) // removes the junction only, never what it points at

	e := newOpsEnv(t)
	e.useRecording(link)
	r := e.blackbox("--group", "cpu")
	if r.code != 4 || errCode(t, r) != "PERMISSION_DENIED" || strings.Contains(r.err, "junction") {
		t.Fatalf("the folder is a junction: %+v", r)
	}

	inner := filepath.Join(fx.dir, "inner")
	if err := os.Mkdir(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(fx.dir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "manifest.json"), b, 0o600); err != nil { //nolint:gosec // G703: test-only temp directory built from fixture paths
		t.Fatal(err)
	}
	e = newOpsEnv(t)
	e.useRecording(filepath.Join(link, "inner"))
	r = e.blackbox("--group", "cpu")
	if r.code != 4 || errCode(t, r) != "PERMISSION_DENIED" {
		t.Fatalf("a junction on the way to the folder: %+v", r)
	}
}
