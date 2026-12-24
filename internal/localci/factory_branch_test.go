package localci

import (
	"context"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestFactoryBranch(t *testing.T) {
	for ref, want := range map[string]bool{
		"claude/bl-1236-factory": true, "Claude/BL-1236-Factory": true, "refs/heads/claude/x-factory": true, " x-factory ": true,
		"claude/project-thread-qs5n41": false, "develop": false, "claude/factory-report": false, "": false,
	} {
		if got := FactoryBranch(ref); got != want {
			t.Errorf("FactoryBranch(%q) = %v, want %v", ref, got, want)
		}
	}
}

// The names are made in JavaScript and refused in Go. If either side changes alone, the worker's code would run here.
func TestFactoryBranchKnowsTheNamesTheFactoryUses(t *testing.T) {
	for file, want := range map[string]*regexp.Regexp{
		"../../tools/factory/conduct/replenish.mjs":  regexp.MustCompile("branchOf = \\(id\\) => `claude/\\$\\{id\\.toLowerCase\\(\\)\\}-factory`"),
		"../../tools/factory/isolation/launcher.mjs": regexp.MustCompile(`const BRANCH = /\^claude.*-factory\$/u;`),
	} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !want.Match(text) {
			t.Errorf("%s no longer names its branches *-factory: change FactoryBranch with it", file)
		}
	}
}

// The owner's own login, this repository, and the flag that waives the author check: still nothing is fetched.
func TestRunPRNeverRunsAFactoryBranch(t *testing.T) {
	o := newOrigin(t)
	for _, branch := range []string{"claude/bl-7-factory", "claude/BL-7-FACTORY"} {
		for _, waive := range []bool{false, true} {
			pr := okPR(o, 3, o.evil, "acme")
			pr.HeadRef = branch
			opts, _ := prOptions(t, o, &fakeHost{pr: pr})
			opts.TrustOwnerBranch = waive
			opts.TrustedBases = []string{pr.BaseRef, branch}
			res, err := RunPR(context.Background(), opts)
			if err != nil {
				t.Fatal(err)
			}
			if res.Run.Conclusion != "failure" || !IsTrustRefusal(res.Entry.Reason) || !strings.Contains(res.Entry.Reason, "factory branch") {
				t.Fatalf("%s: %+v", branch, res.Entry)
			}
			if exists(opts.Store.RepoPath()) {
				t.Fatalf("%s: nothing of a factory branch may be fetched", branch)
			}
			if entries, _ := os.ReadDir(opts.Store.WorkPath()); len(entries) != 0 {
				t.Fatalf("%s: got a worktree: %v", branch, entries)
			}
		}
	}
}

func TestRunRefNeverRunsAFactoryBranch(t *testing.T) {
	o := newOrigin(t)
	opts, _ := prOptions(t, o, &fakeHost{})
	for _, event := range []string{"push", "schedule"} {
		_, err := RunRef(context.Background(), RefOptions{Store: opts.Store, Host: opts.Host, Repo: opts.Repo, Ref: "claude/bl-7-factory", SHA: strings.Repeat("a", 40), Workflow: "fast-gate.yml", Event: event})
		if err == nil || !strings.Contains(err.Error(), "factory branch") {
			t.Fatalf("%s: %v", event, err)
		}
	}
}

func TestSnapshotSaysTheAgentRefusesFactoryBranches(t *testing.T) {
	if !(&Agent{Name: "a1", Dir: t.TempDir()}).Snapshot().RefusesFactoryBranches {
		t.Fatal("the heartbeat must say this program refuses factory branches")
	}
}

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
