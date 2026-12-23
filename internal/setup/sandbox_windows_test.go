//go:build windows

package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// With real Windows permissions: the entry is on the sandbox folder and on a worker that was moved in before it was set, once, and on
// nothing next to it.
func TestSandboxFolderPermissionsOnRealFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, SandboxDirName)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	made, worker := filepath.Join(root, "staged.exe"), filepath.Join(dir, SandboxExeName)
	if err := os.WriteFile(made, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(made, worker); err != nil {
		t.Fatal(err)
	}
	var sec osSecurity
	for range 2 {
		now, err := sec.SDDL(dir)
		if err != nil {
			t.Fatal(err)
		}
		want, err := SandboxFolderSDDL(now)
		if err != nil {
			t.Fatal(err)
		}
		if err := sec.SetSDDL(dir, want); err != nil {
			t.Fatalf("%s: %v", want, err)
		}
		for path, entries := range map[string]int{root: 0, dir: 1, worker: 1} {
			got, err := sec.SDDL(path)
			if err != nil {
				t.Fatal(err)
			}
			if n := strings.Count(got, ";;;S-1-15-2-2)"); n != entries {
				t.Errorf("%s: %d entries for restricted app packages, want %d: %s", path, n, entries, got)
			}
		}
	}
}
