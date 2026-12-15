package cmdtree

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"api-audit-explorer/internal/clioffline"
)

// saltModulePath locates tools/salt/_modules/unravis.py by walking up from the working directory to go.mod.
func saltModulePath(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			p := filepath.Join(dir, "tools", "salt", "_modules", "unravis.py")
			if _, err := os.Stat(p); err != nil {
				t.Fatalf("salt module not found at %s: %v", p, err)
			}
			return p
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found walking up from working directory")
		}
		dir = parent
	}
}

var (
	saltBlackboxTupleRe = regexp.MustCompile(`(?s)_BLACKBOX_GROUPS\s*=\s*\((.*?)\)`)
	saltQuotedStringRe  = regexp.MustCompile(`"([^"]+)"`)
)

func parseSaltBlackboxGroups(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := saltBlackboxTupleRe.FindSubmatch(raw)
	if m == nil {
		t.Fatalf("_BLACKBOX_GROUPS tuple not found in %s", path)
	}
	matches := saltQuotedStringRe.FindAllSubmatch(m[1], -1)
	if len(matches) == 0 {
		t.Fatalf("no group names parsed from _BLACKBOX_GROUPS in %s", path)
	}
	out := make([]string, 0, len(matches))
	for _, sm := range matches {
		out = append(out, string(sm[1]))
	}
	return out
}

func TestOpsSaltBlackboxGroupsMatchReader(t *testing.T) {
	modPath := saltModulePath(t)
	saltGroups := parseSaltBlackboxGroups(t, modPath)

	saltSet := make(map[string]bool, len(saltGroups))
	for _, g := range saltGroups {
		if saltSet[g] {
			t.Errorf("duplicate group %q in _BLACKBOX_GROUPS; update _BLACKBOX_GROUPS in tools/salt/_modules/unravis.py", g)
		}
		saltSet[g] = true
	}

	readerGroups := clioffline.OpsGroupNames()
	readerSet := make(map[string]bool, len(readerGroups))
	for _, g := range readerGroups {
		readerSet[g] = true
	}

	var missing, extra []string
	for g := range readerSet {
		if !saltSet[g] {
			missing = append(missing, g)
		}
	}
	for g := range saltSet {
		if !readerSet[g] {
			extra = append(extra, g)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)

	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("Salt _BLACKBOX_GROUPS drifted from reader OpsGroupNames (missing=%v extra=%v); update _BLACKBOX_GROUPS in tools/salt/_modules/unravis.py", missing, extra)
	}
}
