package capabilities

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "rewrite capabilities.json, llms.txt (both in internal/capdata) and docs/llms.txt from the live code")

// repoRoot is the module root: this package sits in internal/capabilities.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func build(t *testing.T) Manifest {
	t.Helper()
	m, err := Build()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestMain-free update hook: run `go test ./internal/capabilities -run TestUpdateGolden -update` after a change to a tool, a command or the table.
func TestUpdateGolden(t *testing.T) {
	if !*update {
		t.Skip("run with -update to rewrite the generated files")
	}
	m := build(t)
	js, err := JSON(m)
	if err != nil {
		t.Fatal(err)
	}
	root := repoRoot(t)
	for path, data := range map[string][]byte{
		filepath.Join(root, "internal", "capdata", "capabilities.json"): js,
		filepath.Join(root, "internal", "capdata", "llms.txt"):          []byte(LLMS(m)),
		filepath.Join(root, "docs", "llms.txt"):                         []byte(LLMS(m)),
	} {
		if err := os.WriteFile(path, data, 0o644); err != nil { //nolint:gosec // generated docs are meant to be world-readable
			t.Fatal(err)
		}
	}
}
