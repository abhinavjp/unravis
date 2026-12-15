package cmdtree

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"testing"

	"api-audit-explorer/internal/clioffline"
	"api-audit-explorer/internal/ops"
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
	raw, err := os.ReadFile(path) //nolint:gosec // test: the repo's own module file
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

// saltValuesHelper prints the values the module really builds (not its source text), so quoting style, comments or a changed
// validator cannot hide a drift.
const saltValuesHelper = `
import importlib.util, json, sys
spec = importlib.util.spec_from_file_location("unravis", sys.argv[1])
mod = importlib.util.module_from_spec(spec)
spec.loader.exec_module(mod)
print(json.dumps({"groups": list(mod._BLACKBOX_GROUPS), "maxGroups": mod._MAX_GROUPS}))
`

// saltModuleValues returns the module's group list and group cap, read from the running module when Python exists, else from the
// source text (the fallback understands only the double-quoted tuple and says so when it is used).
func saltModuleValues(t *testing.T, path string) (groups []string, maxGroups int) {
	t.Helper()
	for _, name := range []string{"python", "py", "python3"} {
		py, err := exec.LookPath(name)
		if err != nil {
			continue
		}
		out, err := exec.Command(py, "-I", "-c", saltValuesHelper, path).CombinedOutput() //nolint:gosec // test: fixed helper script
		if err != nil {
			continue
		}
		var v struct {
			Groups    []string `json:"groups"`
			MaxGroups int      `json:"maxGroups"`
		}
		if json.Unmarshal(out, &v) == nil && len(v.Groups) > 0 {
			return v.Groups, v.MaxGroups
		}
	}
	t.Log("python not available: reading _BLACKBOX_GROUPS from the source text; _MAX_GROUPS is not checked")
	return parseSaltBlackboxGroups(t, path), 0
}

func TestOpsSaltBlackboxGroupsMatchReader(t *testing.T) {
	modPath := saltModulePath(t)
	saltGroups, saltMax := saltModuleValues(t, modPath)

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
	if saltMax != 0 && saltMax != ops.MaxGroups {
		t.Errorf("Salt _MAX_GROUPS is %d but the reader takes at most %d groups (ops.MaxGroups); update _MAX_GROUPS in tools/salt/_modules/unravis.py", saltMax, ops.MaxGroups)
	}
	// Every name the module sends must be one the reader's own check accepts, not only one the list function reports.
	for _, g := range saltGroups {
		if !clioffline.ValidGroup(g) && !clioffline.IsSQLGroup(g) {
			t.Errorf("the module sends group %q but the reader refuses it", g)
		}
	}
}
