package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A rollback runs the kept setup where it is: on an install for everyone its folder cannot take a new one. A download gets a
// fresh folder. The wrong hash stops both before anything starts.
func TestOnlyADownloadedSetupIsCopiedToAFreshFolder(t *testing.T) {
	for name, c := range map[string]struct {
		launch  func(string, string, string) error
		folders int
	}{"rollback": {LaunchRollback, 0}, "download": {LaunchSetup, 1}} {
		dir := t.TempDir()
		setup := filepath.Join(dir, "unravis-setup-v1.0.0.exe")
		if err := os.WriteFile(setup, []byte("not a program"), 0o600); err != nil {
			t.Fatal(err)
		}
		err := c.launch(setup, strings.Repeat("0", 64), "1.0.0")
		if err == nil || !strings.Contains(err.Error(), "changed after it was checked") {
			t.Fatalf("%s: %v", name, err)
		}
		made, _ := filepath.Glob(filepath.Join(dir, runDirPrefix+"*"))
		if len(made) != c.folders {
			t.Errorf("%s: %d fresh folders, want %d", name, len(made), c.folders)
		}
	}
}
