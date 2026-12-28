package localci

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// BL-889: a step that names an image in local-ci.yml runs in a Linux container, with only the variables that make sense there.

func TestContainerEnvMapsPathsAndDropsHostOnlyVariables(t *testing.T) {
	work := `D:\runs\r1\work`
	tmp := `C:\Users\x\AppData\Local\ci\tmp\job1`
	in := []string{
		"PATH=C:\\Windows;C:\\Go\\bin",
		"USERPROFILE=C:\\Users\\x",
		"GOCACHE=C:\\cache",
		"CGO_ENABLED=0",
		"GITHUB_WORKSPACE=" + work,
		"GITHUB_OUTPUT=" + tmp + `\GITHUB_OUTPUT`,
		"RUNNER_TEMP=" + tmp + `\temp`,
		"SELECTED_PACKAGES=all",
		"STRAY=C:\\Program Files\\thing",
	}
	got := strings.Join(containerEnv(in, work, tmp), "\n")
	for _, want := range []string{
		"CGO_ENABLED=0", "GITHUB_WORKSPACE=/work", "GITHUB_OUTPUT=/ci-tmp/GITHUB_OUTPUT", "RUNNER_TEMP=/ci-tmp/temp", "SELECTED_PACKAGES=all",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("container env lacks %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"PATH=", "USERPROFILE=", "GOCACHE=", "STRAY="} {
		if strings.Contains(got, bad) {
			t.Errorf("container env must not carry %q:\n%s", bad, got)
		}
	}
}

func TestDockerArgsRunAsAnOrdinaryUserWithTheCheckoutMounted(t *testing.T) {
	args := dockerArgs(DockerStep{Image: "img:1"}, "n1", `D:\w`, `C:\t`, "/web", "step-03.sh", []string{"A=b"}, false)
	line := strings.Join(args, " ")
	for _, want := range []string{"run --rm --name n1", "--user 1001:1001", `-v D:\w:/work`, `-v C:\t:/ci-tmp`, "-w /work/web", "-e A=b", "img:1 bash"} {
		if !strings.Contains(line, want) {
			t.Errorf("docker run line lacks %q:\n%s", want, line)
		}
	}
	if !strings.HasSuffix(line, "/ci-tmp/step-03.sh") {
		t.Errorf("the script must be the last argument:\n%s", line)
	}
	if strings.Contains(line, "--user 0") || strings.Contains(line, "--user root") {
		t.Errorf("a step must not run as root, which hides permission errors: %s", line)
	}
}

func TestParseLocalConfigReadsStepDocker(t *testing.T) {
	c, err := ParseLocalConfig([]byte("jobs:\n  ci.yml:\n    linux-tests:\n      step-docker:\n        \"Go - tests\":\n          image: localci-linux:go1\n          build: tools/ci/linux-leg\n"))
	if err != nil {
		t.Fatal(err)
	}
	ds := c.Override("ci.yml", "linux-tests").StepDocker["Go - tests"]
	if ds.Image != "localci-linux:go1" || ds.Build != "tools/ci/linux-leg" {
		t.Fatalf("step-docker not read: %+v", ds)
	}
	if _, err := ParseLocalConfig([]byte("jobs:\n  ci.yml:\n    j:\n      step-docker:\n        s:\n          imag: x\n")); err == nil {
		t.Fatal("an unknown key under step-docker must be an error")
	}
}

// The image tag in local-ci.yml, the Dockerfile and go.mod name the same Go version, so the Linux leg tests with the toolchain the build uses.
func TestLinuxImageGoVersionMatchesGoMod(t *testing.T) {
	root := filepath.Join("..", "..")
	gomod, err := os.ReadFile(filepath.Join(root, "go.mod")) //nolint:gosec // the repository's own file
	if err != nil {
		t.Skip("go.mod not found")
	}
	m := regexp.MustCompile(`(?m)^go (\d+\.\d+(?:\.\d+)?)\s*$`).FindSubmatch(gomod)
	if m == nil {
		t.Fatal("no go directive in go.mod")
	}
	want := string(m[1])
	docker, err := os.ReadFile(filepath.Join(root, "tools", "ci", "linux-leg", "Dockerfile")) //nolint:gosec // the repository's own file
	if err != nil {
		t.Fatal(err)
	}
	pins := regexp.MustCompile(`(?m)^ARG GO_VERSION=(\S*)\s*$`).FindAllStringSubmatch(string(docker), -1)
	if len(pins) == 0 {
		t.Error("tools/ci/linux-leg/Dockerfile pins no ARG GO_VERSION")
	}
	for _, pin := range pins {
		if pin[1] != want {
			t.Errorf("tools/ci/linux-leg/Dockerfile pins ARG GO_VERSION=%s but go.mod says %s", pin[1], want)
		}
	}
	// Both versions are in the tag, so that a change of either builds a new image. A pull request run takes the Dockerfile and local-ci.yml
	// from the base branch, which may be older than PowerShell in the image: then the tag must not name it either.
	if ps := regexp.MustCompile(`(?m)^ARG PWSH_VERSION=(\S+)\s*$`).FindStringSubmatch(string(docker)); ps != nil {
		want += "-pwsh" + ps[1]
	}
	cfg, err := os.ReadFile(filepath.Join(root, ".github", "local-ci.yml")) //nolint:gosec // the repository's own file
	if err != nil {
		t.Fatal(err)
	}
	tags := regexp.MustCompile(`localci-linux:go(\S+)`).FindAllStringSubmatch(string(cfg), -1)
	if len(tags) == 0 {
		t.Error(".github/local-ci.yml names no localci-linux image")
	}
	for _, tag := range tags {
		if tag[1] != want {
			t.Errorf(".github/local-ci.yml names image tag go%s but go.mod and the Dockerfile say go%s", tag[1], want)
		}
	}
}

// BL-889: a git worktree's .git file names a folder on this PC; the container gets the worktree folder and the shared repository mounted,
// and git is pointed at them, so git commands on the repository work there.
func TestGitMountArgsMapAWorktreeIntoTheContainer(t *testing.T) {
	root := t.TempDir()
	common := filepath.Join(root, "repo.git")
	wt := filepath.Join(common, "worktrees", "j1")
	for _, d := range []string{filepath.Join(common, "objects"), wt, filepath.Join(root, "work")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	work := filepath.Join(root, "work")
	if err := os.WriteFile(filepath.Join(work, ".git"), []byte("gitdir: "+filepath.ToSlash(wt)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	line := strings.Join(gitMountArgs(work, tmp), " ")
	dotGit := filepath.Join(tmp, "container.git")
	if b, err := os.ReadFile(dotGit); err != nil || string(b) != "gitdir: /gitdir/common/worktrees/j1\n" { //nolint:gosec // the test's own file
		t.Errorf("replacement .git file: %q, %v", b, err)
	}
	if strings.Contains(line, "GIT_DIR") || strings.Contains(line, "GIT_WORK_TREE") {
		t.Errorf("git variables would leak into a step's own git init: %s", line)
	}
	for _, want := range []string{"-v " + common + ":/gitdir/common:ro", "-v " + wt + ":/gitdir/common/worktrees/j1", "-v " + dotGit + ":/work/.git:ro"} {
		if !strings.Contains(line, want) {
			t.Errorf("git mount args lack %q:\n%s", want, line)
		}
	}
	// a checkout with a real .git folder, or none, needs nothing
	plain := t.TempDir()
	if err := os.MkdirAll(filepath.Join(plain, ".git"), 0o750); err != nil {
		t.Fatal(err)
	}
	if got := gitMountArgs(plain, tmp); got != nil {
		t.Errorf("a plain checkout needs no git mounts, got %v", got)
	}
}

// SWP-1206-1: an untrusted run never mounts the owner's persistent caches and runs limited; an owner run is unchanged.
func TestUntrustedDockerStepSharesNoCacheAndIsLimited(t *testing.T) {
	line := func(untrusted bool) string {
		return strings.Join(dockerArgs(DockerStep{Image: "img:1"}, "n1", `D:\w`, `C:\t`, "", "s.sh", nil, untrusted), " ")
	}
	owner, other := line(false), line(true)
	for _, want := range []string{"localci-gocache:", "localci-gomod:"} {
		if !strings.Contains(owner, want) || strings.Contains(other, want) {
			t.Errorf("%s belongs to the owner's run only\nowner: %s\nuntrusted: %s", want, owner, other)
		}
	}
	for _, want := range []string{"--cap-drop ALL", "no-new-privileges", "--pids-limit", "--memory", "-v /go/pkg/mod "} {
		if !strings.Contains(other, want) {
			t.Errorf("untrusted run lacks %q: %s", want, other)
		}
	}
}
