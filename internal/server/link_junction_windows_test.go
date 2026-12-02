//go:build windows

package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// makeTestJunction makes link point at target (mklink /J needs no privilege). It skips the test when a junction
// cannot be made here.
func makeTestJunction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil { //nolint:gosec // G204: a fixed mklink call on paths this test made in its own temp dir
		t.Skipf("could not make a junction here: %v %s", err, out)
	}
}

// SWP-1123-2: a junction is not a plain folder. Go reports it as ModeIrregular (with ModeDir), not ModeSymlink, so
// a ModeSymlink-only test let it through and Explorer opened the junction's target.
func TestOpenFolderRefusesAJunction(t *testing.T) {
	root := longTempDir(t)
	target := filepath.Join(longTempDir(t), "elsewhere")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "alias")
	makeTestJunction(t, link, target)
	if _, why := checkFolder(link); why != openFolderUnsafe {
		t.Fatalf("a junction was accepted: reason %q", why)
	}
	// The parent of a file is checked the same way: a file reached through the folder is refused only when the folder
	// itself is the link, and a plain folder next to it is still fine.
	plain := filepath.Join(root, "plain")
	if err := os.MkdirAll(plain, 0o700); err != nil {
		t.Fatal(err)
	}
	if dir, why := checkFolder(plain); why != "" || dir != plain {
		t.Fatalf("a plain folder was refused: %q %q", dir, why)
	}
}

// SWP-1123-2: the "find my Blackbox folders" search never lists a junction named like a Blackbox folder, at either level.
func TestScanBlackboxFoldersSkipsJunctions(t *testing.T) {
	root := t.TempDir()
	elsewhere := t.TempDir()
	writeRec(t, filepath.Join(elsewhere, "real"), "bb-20250301-09.ndjson")
	makeTestJunction(t, filepath.Join(root, "SneakyBlackbox"), filepath.Join(elsewhere, "real"))
	// Level two: a plain Blackbox-named folder that holds no recordings itself, with a junction inside it.
	if err := os.MkdirAll(filepath.Join(root, "OuterBlackbox"), 0o700); err != nil {
		t.Fatal(err)
	}
	makeTestJunction(t, filepath.Join(root, "OuterBlackbox", "inner"), filepath.Join(elsewhere, "real"))
	writeRec(t, filepath.Join(root, "GoodBlackbox"), "bb-20250101-10.ndjson")

	got, complete := scanBlackboxFolders(context.Background(), []string{root}, "")
	if !complete || len(got) != 1 || filepath.Base(got[0].Path) != "GoodBlackbox" {
		t.Fatalf("a junction was followed: complete=%v folders=%+v", complete, got)
	}
}
