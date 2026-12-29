package update

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSetupRunsFromAFreshFolderWithNothingElseInIt(t *testing.T) {
	updates := t.TempDir()
	download := filepath.Join(updates, "unravis-setup-v1.0.0.exe")
	for _, f := range []string{download, download + ".manifest", filepath.Join(updates, "version.dll")} {
		if err := os.WriteFile(f, []byte(filepath.Base(f)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first, err := freshSetupDir(download)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(first) //nolint:gosec // G304: a test folder
	if string(b) != filepath.Base(download) || filepath.Dir(first) == updates {
		t.Fatalf("not a copy in its own folder: %s %q", first, b)
	}
	if err := aloneInFolder(first); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(first), "version.dll"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if aloneInFolder(first) == nil {
		t.Fatal("a planted file was accepted")
	}
	second, err := freshSetupDir(download)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(first)); !os.IsNotExist(err) || aloneInFolder(second) != nil {
		t.Fatalf("the earlier folder stayed, or the new one is not clean: %v", err)
	}
}
