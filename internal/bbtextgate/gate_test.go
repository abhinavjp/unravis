package bbtextgate

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every door is off as shipped, and a door nobody knows is off too. Switching one on changes this test on purpose.
func TestEveryDoorIsOffAsShipped(t *testing.T) {
	if len(Doors) != 5 {
		t.Fatalf("doors: %v", Doors)
	}
	for _, d := range append([]Door{"", "ui", "APP"}, Doors...) {
		if Enabled(d) {
			t.Errorf("door %q is on; a door is switched on only with its recorded review (docs/blackbox/STATEMENT-TEXT-PROTECTION.md)", d)
		}
	}
}

// Only test files may call EnableForTest, and only this package writes the table.
func TestNoProgramCodeOpensADoor(t *testing.T) {
	for _, root := range []string{"../../internal", "../../cmd"} {
		err := filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || filepath.Base(filepath.Dir(p)) == "bbtextgate" {
				return err
			}
			b, err := os.ReadFile(p) //nolint:gosec // G304: a source file found under this repository.
			if err != nil {
				return err
			}
			if strings.Contains(string(b), "EnableForTest") {
				t.Errorf("%s calls bbtextgate.EnableForTest", p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
