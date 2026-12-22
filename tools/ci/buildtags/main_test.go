package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// versionM is synthetic `go version -m` output in the shape Go prints (tab separated); tagsLine "" leaves the -tags line out.
func versionM(tagsLine string) string {
	lines := []string{
		`C:\dist\unravis-blackbox.exe: go1.27.5`,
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

// TestSWP12134AllowedTags is the list of build tags a shipped program may carry. A release build (build.ps1, build-blackbox.ps1)
// passes no -tags at all; tauri_sidecar is the desktop sidecar build (BL-422). Adding a tag here is a decision: no test-only or
// proof tag (blackboxproof, e2e, capture, fuzzseed) belongs on this list.
func TestSWP12134AllowedTags(t *testing.T) {
	if want := []string{"tauri_sidecar"}; !slices.Equal(allowedTags, want) {
		t.Fatalf("allowed tags = %v, want %v", allowedTags, want)
	}
	for _, tag := range allowedTags {
		if len(tagProblems([]string{tag}, allowedTags)) != 0 {
			t.Errorf("allowed tag %q is refused (a *proof tag can never be allowed)", tag)
		}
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
		{"an allowed tag", "-tags=tauri_sidecar", []string{"tauri_sidecar"}, nil},
		{"blackboxproof", "-tags=blackboxproof", []string{"blackboxproof"}, []string{"blackboxproof"}},
		{"another proof tag", "-tags=consentproof", []string{"consentproof"}, []string{"consentproof"}},
		{"a proof tag in capitals", "-tags=UACPROOF", []string{"UACPROOF"}, []string{"UACPROOF"}},
		{"a test-only tag not on the list", "-tags=e2e", []string{"e2e"}, []string{"e2e"}},
		{"capture", "-tags=capture", []string{"capture"}, []string{"capture"}},
		{"a word that only starts with proof", "-tags=proofing", []string{"proofing"}, []string{"proofing"}},
		{"several tags with one bad", "-tags=tauri_sidecar,blackboxproof", []string{"tauri_sidecar", "blackboxproof"}, []string{"blackboxproof"}},
		{"quoted, space separated", `-tags="tauri_sidecar blackboxproof"`, []string{"tauri_sidecar", "blackboxproof"}, []string{"blackboxproof"}},
		{"a tag twice", "-tags=tauri_sidecar,tauri_sidecar", []string{"tauri_sidecar", "tauri_sidecar"}, nil},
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
		"not a Go program":           `C:\dist\x.exe: could not read Go build info from C:\dist\x.exe: unrecognized file format` + "\n",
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

// TestSWP12134WorkflowsRunTheCheck keeps the check wired in: release.yml runs it on the dist folder it ships, and ci.yml runs it on
// its normal build.ps1 dist, so a release never meets the check for the first time.
func TestSWP12134WorkflowsRunTheCheck(t *testing.T) {
	for _, wf := range []string{"release.yml", "ci.yml"} {
		b, err := os.ReadFile(filepath.Clean(filepath.Join("..", "..", "..", ".github", "workflows", wf)))
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`(?m)^\s+run: go run \./tools/ci/buildtags dist\r?$`).Match(b) {
			t.Errorf("%s does not run `go run ./tools/ci/buildtags dist`", wf)
		}
	}
}
