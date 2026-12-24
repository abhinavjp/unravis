package localci

import (
	"context"
	"os"
	"regexp"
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
		text, err := os.ReadFile(file) //nolint:gosec // two fixed files of this repository, named just above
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
