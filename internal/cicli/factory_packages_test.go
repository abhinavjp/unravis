package cicli

import (
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The unattended worker may only change packages that no program on the owner's PC loads by itself: the product's
// own programs (the app, its command line and Lite) use them, and none of the programs that release, sign, update or run CI does.
func TestFactoryPackagesReachOnlyTheProduct(t *testing.T) {
	policy, err := os.ReadFile("../../tools/factory/isolation/policy.mjs")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)ALLOWED_PACKAGES = .*?\[(.*?)\]`).FindSubmatch(policy)
	if block == nil {
		t.Fatal("ALLOWED_PACKAGES not found in policy.mjs")
	}
	var allowed []string
	for _, m := range regexp.MustCompile(`'([a-z0-9_/]+)'`).FindAllSubmatch(block[1], -1) {
		allowed = append(allowed, "/internal/"+string(m[1]))
	}
	if len(allowed) == 0 {
		t.Fatal("no allowed package read from policy.mjs")
	}
	out, err := exec.Command("go", "list", "-f", `{{.ImportPath}} {{join .Deps " "}}`, "../../cmd/...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	product := []string{"audit-explorer", "unravis", "unravis-lite"}
	seen := 0
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if slices.Contains(product, path.Base(fields[0])) {
			seen++
			continue
		}
		for _, dep := range fields[1:] {
			for _, a := range allowed {
				if strings.HasSuffix(dep, a) || strings.Contains(dep, a+"/") {
					t.Errorf("%s uses %s: take it off ALLOWED_PACKAGES in policy.mjs", fields[0], dep)
				}
			}
		}
	}
	if seen != len(product) {
		t.Fatalf("found %d of the product programs %v", seen, product)
	}
}
