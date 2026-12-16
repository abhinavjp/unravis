package localci

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const baseImpact = `{
 "version": 1,
 "wide": ["go.mod", "tools/ci/**"],
 "wideExcept": ["tools/ci/prepush.sh"],
 "reads": [],
 "e2e": {
  "areas": {"blackbox": {"paths": ["web/src/blackbox/**"]}},
  "specs": {"old.spec.ts": ["blackbox"], "gone.spec.ts": ["blackbox"]}
 }
}
`

const newSpecEntry = `"new.spec.ts": ["blackbox"], "old.spec.ts"`

// impactCase commits the base map and specs to develop, one pull request on top of it, and returns the
// protected-overlay checkout of that pull request and its job tree.
func impactCase(t *testing.T, pr func(work string)) (wts []*Worktree, log string) {
	t.Helper()
	o := newOrigin(t)
	writeT(t, o.work, impactMapPath, baseImpact)
	writeT(t, o.work, "tools/ci/test-impact.mjs", "// base assertion\n")
	writeT(t, o.work, e2eSpecDir+"old.spec.ts", "old\n")
	writeT(t, o.work, e2eSpecDir+"gone.spec.ts", "gone\n")
	commitT(t, o.work, "impact base")
	gitT(t, o.work, "checkout", "-q", "-b", "impact")
	writeT(t, o.work, e2eSpecDir+"new.spec.ts", "new\n")
	pr(o.work)
	head := commitT(t, o.work, "impact pr")
	gitT(t, o.work, "push", "-q", "origin", "develop", "impact")

	c, _ := mirrored(t, o)
	var buf bytes.Buffer
	c.Log = &buf
	ctx := context.Background()
	protect := []string{"tools/ci"}
	wt, err := c.PullRequest(ctx, PRSpec{RunID: "impact", BaseRef: "develop", HeadSHA: head, FromBase: true, Protect: protect})
	if err != nil {
		t.Fatal(err)
	}
	jt, err := c.JobTree(ctx, wt, "j1", true, protect)
	if err != nil {
		t.Fatal(err)
	}
	return []*Worktree{wt, jt}, buf.String()
}

func withSpecs(entry string) string {
	return strings.Replace(baseImpact, `"old.spec.ts"`, entry, 1)
}

// wantImpact fails unless the map of every tree is the base map with exactly these e2e.specs keys.
func wantImpact(t *testing.T, wts []*Worktree, keys ...string) {
	t.Helper()
	var base map[string]any
	if err := json.Unmarshal([]byte(baseImpact), &base); err != nil {
		t.Fatal(err)
	}
	specs := map[string]any{}
	for _, k := range keys {
		specs[k] = []any{"blackbox"}
	}
	base["e2e"].(map[string]any)["specs"] = specs
	for _, wt := range wts {
		var got map[string]any
		if err := json.Unmarshal([]byte(readT(t, filepath.Join(wt.Path, filepath.FromSlash(impactMapPath)))), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, base) {
			t.Fatalf("%s: map is\n%v\nwant\n%v", wt.Path, got, base)
		}
		if got := readT(t, filepath.Join(wt.Path, "tools", "ci", "test-impact.mjs")); got != "// base assertion\n" {
			t.Fatalf("the checking script must be the base one: %q", got)
		}
	}
}

func TestOverlayTakesANewSpecEntry(t *testing.T) {
	wts, log := impactCase(t, func(w string) {
		writeT(t, w, impactMapPath, withSpecs(newSpecEntry))
	})
	wantImpact(t, wts, "new.spec.ts", "old.spec.ts", "gone.spec.ts")
	if !strings.Contains(log, `added ["new.spec.ts"]`) || !strings.Contains(log, "tooling change pending") {
		t.Fatalf("the log must say what was taken:\n%s", log)
	}
}

func TestOverlayDropsTheEntryOfADeletedSpec(t *testing.T) {
	wts, _ := impactCase(t, func(w string) {
		gitT(t, w, "rm", "-q", e2eSpecDir+"gone.spec.ts")
		writeT(t, w, impactMapPath, strings.Replace(withSpecs(newSpecEntry), `, "gone.spec.ts": ["blackbox"]`, "", 1))
	})
	wantImpact(t, wts, "new.spec.ts", "old.spec.ts")
}

// A weakening edit made together with a legitimate entry, and a script edit, do not reach the run.
func TestOverlayKeepsBaseEnforcementAgainstWeakeningEdits(t *testing.T) {
	wts, _ := impactCase(t, func(w string) {
		m := withSpecs(`"new.spec.ts": ["blackbox"], "old.spec.ts"`)
		m = strings.Replace(m, `"tools/ci/**"`, `"nothing"`, 1)
		m = strings.Replace(m, `"tools/ci/prepush.sh"`, `"tools/ci/**"`, 1)
		m = strings.Replace(m, `"reads": []`, `"reads": [{"paths": ["**"], "dirs": []}]`, 1)
		m = strings.Replace(m, `"areas": {`, `"areas": {"none": {"paths": ["**"]}, `, 1)
		m = strings.Replace(m, `"gone.spec.ts": ["blackbox"]`, `"gone.spec.ts": ["none"]`, 1)
		writeT(t, w, impactMapPath, m)
		writeT(t, w, "tools/ci/test-impact.mjs", "// assertion removed\n")
	})
	wantImpact(t, wts, "new.spec.ts", "old.spec.ts", "gone.spec.ts")
}

func TestOverlayRefusesBadEntries(t *testing.T) {
	for name, m := range map[string]string{
		"spec file missing":        withSpecs(`"absent.spec.ts": ["blackbox"], "old.spec.ts"`),
		"unknown area":             withSpecs(`"new.spec.ts": ["none"], "old.spec.ts"`),
		"no area":                  withSpecs(`"new.spec.ts": [], "old.spec.ts"`),
		"area is not a string":     withSpecs(`"new.spec.ts": [1], "old.spec.ts"`),
		"path in name":             withSpecs(`"../specs/new.spec.ts": ["blackbox"], "old.spec.ts"`),
		"removed, file still here": strings.Replace(baseImpact, `, "gone.spec.ts": ["blackbox"]`, "", 1),
		"not JSON":                 "{",
		"trailing text":            withSpecs(newSpecEntry) + "x",
		"byte order mark":          string(rune(0xFEFF)) + withSpecs(newSpecEntry),
	} {
		t.Run(name, func(t *testing.T) {
			wts, _ := impactCase(t, func(w string) { writeT(t, w, impactMapPath, m) })
			wantImpact(t, wts, "old.spec.ts", "gone.spec.ts")
		})
	}
}

func TestOverlayLimits(t *testing.T) {
	var many strings.Builder
	for i := range maxNewSpecs + 1 {
		fmt.Fprintf(&many, `"n%d.spec.ts": ["blackbox"], `, i)
	}
	for name, tc := range map[string]struct{ m, want string }{
		"too many new entries": {withSpecs(many.String() + newSpecEntry), "more than 200"},
		"map too large":        {withSpecs(newSpecEntry) + strings.Repeat(" ", maxImpactMapBytes), "larger than"},
	} {
		t.Run(name, func(t *testing.T) {
			wts, log := impactCase(t, func(w string) { writeT(t, w, impactMapPath, tc.m) })
			wantImpact(t, wts, "old.spec.ts", "gone.spec.ts")
			if !strings.Contains(log, tc.want) {
				t.Fatalf("the log must say why (%q):\n%s", tc.want, log)
			}
		})
	}
}

func TestLogNamesQuotesCutsAndCaps(t *testing.T) {
	names := []string{"a\n# forged\x1b[2J", strings.Repeat("x", 500)}
	for range maxLoggedNames {
		names = append(names, "b")
	}
	got := logNames(names)
	if strings.ContainsAny(got, "\n\x1b") || strings.Contains(got, strings.Repeat("x", maxLoggedNameLen+1)) || !strings.HasSuffix(got, "and 2 more") {
		t.Fatalf("%s", got)
	}
}
