// Tests for SWP-1213-4: a shipped exe must not carry a test-only build tag (blackboxproof or any *proof tag).
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// versionM is synthetic `go version -m` output in the shape Go prints (tab separated); tagsLine "" leaves the -tags line out.
func versionM(tagsLine string) string {
	lines := []string{
		`C:\dist\unravis-blackbox.exe: go1.27.5`, // winok: fixture text, never opened
		"\tpath\tapi-audit-explorer/cmd/unravis-blackbox",
		"\tmod\tapi-audit-explorer\t(devel)\t",
		"\tdep\tgolang.org/x/sys\tv0.30.0\th1:abc=",
		"\tbuild\t-buildmode=exe",
		"\tbuild\t-compiler=gc",
	}
	if tagsLine != "" {
		lines = append(lines, "\tbuild\t"+tagsLine)
	}
	lines = append(lines, "\tbuild\t-trimpath=true", "\tbuild\tCGO_ENABLED=0", "\tbuild\tGOARCH=amd64", "\tbuild\tGOOS=windows", "")
	return strings.Join(lines, "\n")
}

// TestSWP12134AllowedTags is the list of build tags a shipped program may carry: none. A release build (build.ps1,
// build-blackbox.ps1) passes no -tags at all, and no shipped program is built with tauri_sidecar (only CI's compile check and
// tools/desktop/exe-size.mjs use it). Adding a tag here is a decision: no test-only or proof tag (blackboxproof, e2e, capture,
// fuzzseed) belongs on this list.
func TestSWP12134AllowedTags(t *testing.T) {
	if len(allowedTags) != 0 {
		t.Fatalf("allowed tags = %v, want none (no shipped program is built with a tag)", allowedTags)
	}
	for _, tag := range []string{"tauri_sidecar", "blackboxproof", "e2e"} {
		if len(tagProblems([]string{tag}, allowedTags)) != 1 {
			t.Errorf("tag %q passed with the shipped allowed list", tag)
		}
	}
	// The allowed-list path still works for a list given by a caller, and a *proof tag is refused even there.
	if got := tagProblems([]string{"sometag"}, []string{"sometag"}); len(got) != 0 {
		t.Errorf("a tag on the given allowed list was refused: %q", got)
	}
}

func TestSWP12134TagRule(t *testing.T) {
	cases := []struct {
		name     string
		tagsLine string
		tags     []string
		bad      []string // each problem must name one of these tags, in order
	}{
		{"no tags", "", nil, nil},
		{"empty -tags value", "-tags=", nil, nil},
		{"tauri_sidecar (no shipped program carries it)", "-tags=tauri_sidecar", []string{"tauri_sidecar"}, []string{"tauri_sidecar"}},
		{"blackboxproof", "-tags=blackboxproof", []string{"blackboxproof"}, []string{"blackboxproof"}},
		{"another proof tag", "-tags=consentproof", []string{"consentproof"}, []string{"consentproof"}},
		{"a proof tag in capitals", "-tags=UACPROOF", []string{"UACPROOF"}, []string{"UACPROOF"}},
		{"a test-only tag not on the list", "-tags=e2e", []string{"e2e"}, []string{"e2e"}},
		{"capture", "-tags=capture", []string{"capture"}, []string{"capture"}},
		{"a word that only starts with proof", "-tags=proofing", []string{"proofing"}, []string{"proofing"}},
		{"several tags", "-tags=tauri_sidecar,blackboxproof", []string{"tauri_sidecar", "blackboxproof"}, []string{"tauri_sidecar", "blackboxproof"}},
		{"quoted, space separated", `-tags="tauri_sidecar blackboxproof"`, []string{"tauri_sidecar", "blackboxproof"}, []string{"tauri_sidecar", "blackboxproof"}},
		{"a tag twice is named once", "-tags=e2e,e2e", []string{"e2e", "e2e"}, []string{"e2e"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			info, err := parseVersionM(versionM(c.tagsLine))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			if info.Path != "api-audit-explorer/cmd/unravis-blackbox" || info.GoVersion != "go1.27.5" {
				t.Errorf("path %q go %q", info.Path, info.GoVersion)
			}
			if !slices.Equal(info.Tags, c.tags) {
				t.Errorf("tags = %q, want %q", info.Tags, c.tags)
			}
			got := tagProblems(info.Tags, allowedTags)
			if len(got) != len(c.bad) {
				t.Fatalf("problems = %q, want one each for %q", got, c.bad)
			}
			for i, tag := range c.bad {
				if !strings.Contains(got[i], tag) {
					t.Errorf("problem %q does not name %q", got[i], tag)
				}
			}
		})
	}
	// A *proof tag fails even if someone put it on the allowed list.
	if len(tagProblems([]string{"xproof"}, []string{"xproof"})) != 1 {
		t.Error("a *proof tag on the allowed list passed")
	}
}

func TestSWP12134OddOutputNeverPasses(t *testing.T) {
	var noBuild []string
	for _, l := range strings.Split(versionM(""), "\n") {
		if !strings.HasPrefix(l, "\tbuild") {
			noBuild = append(noBuild, l)
		}
	}
	odd := map[string]string{
		"empty":                      "",
		"not a Go program":           `C:\dist\x.exe: could not read Go build info from C:\dist\x.exe: unrecognized file format` + "\n", // winok: fixture text, never opened
		"no path line":               strings.Replace(versionM(""), "\tpath\tapi-audit-explorer/cmd/unravis-blackbox\n", "", 1),
		"no build lines":             strings.Join(noBuild, "\n"),
		"two -tags lines":            strings.Replace(versionM("-tags=tauri_sidecar"), "\tbuild\t-trimpath=true", "\tbuild\t-tags=blackboxproof", 1),
		"an unreadable quoted value": versionM(`-tags="unterminated`),
		"two programs in one output": versionM("") + versionM("-tags=blackboxproof"),
	}
	for name, text := range odd {
		if info, err := parseVersionM(text); err == nil {
			t.Errorf("%s: parsed as %+v, want an error", name, info)
		}
	}
	// CRLF output reads the same as LF.
	info, err := parseVersionM(strings.ReplaceAll(versionM("-tags=blackboxproof"), "\n", "\r\n"))
	if err != nil || !slices.Equal(info.Tags, []string{"blackboxproof"}) {
		t.Errorf("CRLF: %+v %v", info, err)
	}
}

// TestSWP12134RealBuild builds a tiny throwaway program twice, normally and with GOFLAGS=-tags=blackboxproof (the backlog scenario:
// a proof run's GOFLAGS left set in the shell), and runs the check on both, as release.yml does on dist.
func TestSWP12134RealBuild(t *testing.T) {
	goExe, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go is not on PATH")
	}
	work := t.TempDir()
	src := filepath.Join(work, "src")
	if err := os.MkdirAll(src, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module tagprobe\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	build := func(out, goflags string) {
		t.Helper()
		cmd := exec.Command(goExe, "build", "-trimpath", "-o", out, ".") //nolint:gosec // G204: the go found on PATH builds a program this test wrote in its own temp dir
		cmd.Dir = src
		cmd.Env = append(os.Environ(), "GOFLAGS="+goflags, "GOWORK=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go build (GOFLAGS=%q): %v\n%s", goflags, err, b)
		}
	}
	check := func(args ...string) (int, string, string) {
		var out, errOut bytes.Buffer
		code := run(args, &out, &errOut)
		return code, out.String(), errOut.String()
	}

	normal := filepath.Join(work, "normal")
	build(filepath.Join(normal, "probe.exe"), "")
	if code, out, errOut := check(normal); code != 0 || !strings.Contains(out, "1 program") {
		t.Errorf("normal build: exit %d\n%s%s", code, out, errOut)
	}

	proof := filepath.Join(work, "proof")
	build(filepath.Join(proof, "sub", "unravis-blackbox.exe"), "-tags=blackboxproof")
	code, out, errOut := check(proof)
	if code != 1 || !strings.Contains(errOut, "unravis-blackbox.exe") || !strings.Contains(errOut, "blackboxproof") {
		t.Errorf("proof build: exit %d, want 1 naming the file and the tag\n%s%s", code, out, errOut)
	}

	notGo := filepath.Join(work, "notgo.exe")
	if err := os.WriteFile(notGo, []byte("MZ this is not a Go program"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := check(notGo); code != 1 || !regexp.MustCompile(`notgo\.exe`).MatchString(errOut) {
		t.Errorf("not a Go program: exit %d\n%s", code, errOut)
	}
	if code, _, _ := check(filepath.Join(work, "missing.exe")); code != 1 {
		t.Errorf("missing file: exit %d, want 1", code)
	}
	empty := filepath.Join(work, "empty")
	if err := os.MkdirAll(empty, 0o750); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := check(empty); code != 2 {
		t.Errorf("empty folder: exit %d, want 2 (a check that looked at nothing is not a pass)", code)
	}
	if code, _, _ := check(); code != 2 {
		t.Errorf("no arguments: exit %d, want 2", code)
	}
}

// wfStep and wfJob are the parts of a GitHub workflow the wiring check reads. If and ContinueOnError stay raw nodes (Kind 0 when
// the key is absent) so that any value, a literal or a ${{ }} expression, is seen.
type wfStep struct {
	Name            string    `yaml:"name"`
	Run             string    `yaml:"run"`
	If              yaml.Node `yaml:"if"`
	ContinueOnError yaml.Node `yaml:"continue-on-error"`
}

type wfJob struct {
	ContinueOnError yaml.Node `yaml:"continue-on-error"`
	Steps           []wfStep  `yaml:"steps"`
}

const checkRun = "go run ./tools/ci/buildtags dist"

// checkWiring returns why a workflow does not run the check for real: exactly one step runs it, with no `if:` (a condition could
// turn it off) and no continue-on-error other than a literal false (on the step or its job), after a build.ps1 step of the same
// job, so it reads the dist that build made.
func checkWiring(text []byte) []string {
	var wf struct {
		Jobs map[string]wfJob `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(text, &wf); err != nil {
		return []string{"not valid YAML: " + err.Error()}
	}
	isFalse := func(n yaml.Node) bool { return n.Kind == 0 || (n.Kind == yaml.ScalarNode && n.Value == "false") }
	var problems []string
	found := 0
	for name, job := range wf.Jobs {
		built := false
		for _, st := range job.Steps {
			run := strings.TrimSpace(st.Run)
			if strings.Contains(run, "./build.ps1") {
				built = true
			}
			if run != checkRun {
				continue
			}
			found++
			if st.If.Kind != 0 {
				problems = append(problems, fmt.Sprintf("job %s: the step %q has an if: (%s), which can skip it", name, st.Name, st.If.Value))
			}
			if !isFalse(st.ContinueOnError) {
				problems = append(problems, fmt.Sprintf("job %s: the step %q has continue-on-error: %s, so a failure would not fail the run", name, st.Name, st.ContinueOnError.Value))
			}
			if !isFalse(job.ContinueOnError) {
				problems = append(problems, fmt.Sprintf("job %s has continue-on-error: %s, so the check's failure would not fail the run", name, job.ContinueOnError.Value))
			}
			if !built {
				problems = append(problems, fmt.Sprintf("job %s: the step %q does not come after a build.ps1 step of the same job", name, st.Name))
			}
		}
	}
	if found != 1 {
		problems = append(problems, fmt.Sprintf("%d steps run exactly `%s`, want 1", found, checkRun))
	}
	return problems
}

// TestSWP12134WorkflowsRunTheCheck keeps the check wired in: release.yml runs it on the dist folder it ships, and ci.yml runs it on
// its normal build.ps1 dist, so a release never meets the check for the first time. The step must not be skippable or allowed to
// fail, and must follow the build.ps1 step in the same job.
func TestSWP12134WorkflowsRunTheCheck(t *testing.T) {
	for _, wf := range []string{"release.yml", "ci.yml"} {
		b, err := os.ReadFile(filepath.Clean(filepath.Join("..", "..", "..", ".github", "workflows", wf)))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range checkWiring(b) {
			t.Errorf("%s: %s", wf, p)
		}
	}
}

// TestSWP12134WiringCheckRefuses shows checkWiring catches each way the step could be present but not really run.
func TestSWP12134WiringCheckRefuses(t *testing.T) {
	build := "      - name: Build\n        run: ./build.ps1 -SkipWeb\n"
	step := "      - name: Tags\n        shell: bash\n        run: " + checkRun + "\n"
	wf := func(jobs string) []byte { return []byte("on: push\njobs:\n" + jobs) }
	good := wf("  a:\n    steps:\n" + build + step)
	if p := checkWiring(good); len(p) != 0 {
		t.Fatalf("a correct workflow was refused: %q", p)
	}
	if p := checkWiring(wf("  a:\n    steps:\n" + build + step + "        continue-on-error: false\n")); len(p) != 0 {
		t.Errorf("continue-on-error: false was refused: %q", p)
	}
	bad := map[string]struct {
		text []byte
		want string
	}{
		"step if false":                     {wf("  a:\n    steps:\n" + build + step + "        if: false\n"), "has an if:"},
		"step if expression":                {wf("  a:\n    steps:\n" + build + step + "        if: ${{ github.event_name == 'never' }}\n"), "has an if:"},
		"step continue-on-error":            {wf("  a:\n    steps:\n" + build + step + "        continue-on-error: true\n"), "continue-on-error: true"},
		"step continue-on-error expression": {wf("  a:\n    steps:\n" + build + step + "        continue-on-error: ${{ always() }}\n"), "continue-on-error"},
		"job continue-on-error":             {wf("  a:\n    continue-on-error: true\n    steps:\n" + build + step), "job a has continue-on-error"},
		"before build.ps1":                  {wf("  a:\n    steps:\n" + step + build), "does not come after a build.ps1"},
		"build.ps1 in another job":          {wf("  a:\n    steps:\n" + build + "  b:\n    steps:\n" + step), "does not come after a build.ps1"},
		"no step":                           {wf("  a:\n    steps:\n" + build), "0 steps run"},
		"two steps":                         {wf("  a:\n    steps:\n" + build + step + step), "2 steps run"},
		"run with more on the line":         {wf("  a:\n    steps:\n" + build + "      - run: " + checkRun + " || true\n"), "0 steps run"},
	}
	for name, c := range bad {
		got := strings.Join(checkWiring(c.text), "\n")
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: problems %q, want one containing %q", name, got, c.want)
		}
	}
}
