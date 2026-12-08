package coverage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBL1005PulledThroughReadsRecord(t *testing.T) {
	for _, kind := range []string{"good", "missing", "damaged", "oversized", "link", "zero", "future"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, recordName)
			data := fmt.Sprintf(`{"finished":%q}`, time.Now().UTC().Add(-time.Minute).Format(time.RFC3339))
			switch kind {
			case "missing":
			case "damaged":
				data = "{"
			case "oversized":
				data = strings.Repeat("x", maxRecord+1)
			case "zero":
				data = `{"finished":"0001-01-01T00:00:00Z"}`
			case "future":
				data = fmt.Sprintf(`{"finished":%q}`, time.Now().UTC().Add(10*time.Minute).Format(time.RFC3339))
			case "link":
				target := filepath.Join(dir, "target")
				if err := os.WriteFile(target, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, path); err != nil {
					t.Skipf("cannot create symlink: %v", err)
				}
			}
			if kind != "missing" && kind != "link" {
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			got, ok := PulledThrough(dir)
			if ok != (kind == "good") || ok && got.Location() != time.UTC {
				t.Fatalf("%v %v", got, ok)
			}
		})
	}
}
