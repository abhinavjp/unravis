package localci

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/winhide"
)

// A step that names an image in local-ci.yml (step-docker: step name -> {image, build}) runs its script inside a Linux container
// instead of on this PC. The runner runs ubuntu-* jobs on the host through Git Bash, so a test that only fails on Linux (a Windows
// path, a file mode, a case-sensitive name) passes here and fails on GitHub. This is the real Linux leg: the same script, a real
// Linux kernel and file system, the checkout mounted at /work.
//
// The container runs as an ordinary user (uid 1001, like the GitHub runner), not root, because root hides permission errors.
// Only variables the workflow or local-ci.yml set go in: the host's own (PATH, profile folders, Go's cache locations) would
// point at paths that do not exist there. The Go build and module caches live in named volumes, so a shard does not start cold.

// DockerStep is the image a step runs in. Build, when set, is a folder (relative to the checkout) holding a Dockerfile; the image
// is built from it the first time it is missing.
type DockerStep struct {
	Image string `yaml:"image"`
	Build string `yaml:"build"`
}

// Names inside the container.
const (
	dockerWork = "/work"
	dockerTmp  = "/ci-tmp"
	dockerUser = "1001:1001"
	dockerHome = "/home/runner"
)

// dockerBuildMu makes one build at a time: four shards that find the image missing must not build it four times.
var dockerBuildMu sync.Mutex

// hostOnlyEnv are variables that describe this PC and mean nothing (or something wrong) inside a Linux container.
var hostOnlyEnv = map[string]bool{
	"PATH": true, "PATHEXT": true, "SYSTEMROOT": true, "SYSTEMDRIVE": true, "COMSPEC": true, "WINDIR": true, "OS": true,
	"USERPROFILE": true, "APPDATA": true, "LOCALAPPDATA": true, "HOME": true, "HOMEDRIVE": true, "HOMEPATH": true,
	"TEMP": true, "TMP": true, "TMPDIR": true, "PROGRAMFILES": true, "PROGRAMFILES(X86)": true, "PROGRAMDATA": true,
	"PROGRAMW6432": true, "COMMONPROGRAMFILES": true, "COMMONPROGRAMFILES(X86)": true, "COMMONPROGRAMW6432": true,
	"COMPUTERNAME": true, "USERNAME": true, "USERDOMAIN": true, "USERDOMAIN_ROAMINGPROFILE": true, "LOGONSERVER": true,
	"NUMBER_OF_PROCESSORS": true, "PROCESSOR_ARCHITECTURE": true, "PROCESSOR_IDENTIFIER": true, "PROCESSOR_LEVEL": true,
	"PROCESSOR_REVISION": true, "PSMODULEPATH": true, "SESSIONNAME": true, "DRIVERDATA": true, "ONEDRIVE": true,
	"GOCACHE": true, "GOMODCACHE": true, "GOPATH": true, "GOROOT": true, "GOENV": true, "GOTMPDIR": true, "GOBIN": true,
	"NPM_CONFIG_CACHE": true, "NPM_CONFIG_PREFIX": true, "NODE_PATH": true, "XDG_CACHE_HOME": true, "XDG_CONFIG_HOME": true,
	"RUNNER_TOOL_CACHE": true, "GIT_CONFIG_GLOBAL": true, "GIT_CONFIG_SYSTEM": true, "GIT_CONFIG_NOSYSTEM": true,
	"GIT_EXEC_PATH": true, "GIT_TEMPLATE_DIR": true, "SSH_AUTH_SOCK": true, "GPG_TTY": true,
}

var windowsPath = regexp.MustCompile(`^[A-Za-z]:[\\/]`)

// containerEnv turns the step's environment into the one the container gets: host paths of the checkout and the job's temp folder
// are mapped to their mount points, and anything else that is host-only is dropped.
func containerEnv(items []string, workdir, tmpDir string) []string {
	rep := strings.NewReplacer(
		tmpDir, dockerTmp, filepath.ToSlash(tmpDir), dockerTmp,
		workdir, dockerWork, filepath.ToSlash(workdir), dockerWork,
	)
	var out []string
	for _, kv := range items {
		k, v, ok := splitKV(kv)
		if !ok || hostOnlyEnv[strings.ToUpper(k)] {
			continue
		}
		v = rep.Replace(v)
		if strings.ContainsRune(v, '\\') && windowsPath.MatchString(v) {
			continue // still a path on this PC
		}
		// the part after the mount point was written with this PC's separators
		if strings.HasPrefix(v, dockerTmp) || strings.HasPrefix(v, dockerWork) {
			v = strings.ReplaceAll(v, `\`, "/")
		}
		out = append(out, k+"="+v)
	}
	return out
}

// cacheMounts are the Go caches of a step's container. An owner run keeps them in two named volumes between runs. An untrusted run
// (someone else's code) gets fresh unnamed volumes, which --rm deletes with the container: the Go build cache does not re-check an entry
// it finds, so anything written into a shared volume would be linked into the owner's next run (SWP-1206-1). It also gets limits, so a
// runaway step cannot starve this PC: no capabilities, no new privileges, a process and memory cap and half the usual processor share.
func cacheMounts(untrusted bool) []string {
	goCache, goMod := dockerHome+"/.cache/go-build", "/go/pkg/mod"
	if !untrusted {
		return []string{"-v", "localci-gocache:" + goCache, "-v", "localci-gomod:" + goMod}
	}
	return []string{"-v", goCache, "-v", goMod,
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--pids-limit", "4096", "--memory", "8g", "--cpu-shares", "512"}
}

// dockerArgs builds the `docker run` command line for one step.
func dockerArgs(ds DockerStep, name, workdir, tmpDir, relDir, scriptName string, env []string, untrusted bool) []string {
	gitArgs := gitMountArgs(workdir, tmpDir)
	args := []string{
		"run", "--rm", "--name", name, "--init", "--user", dockerUser,
		"-v", workdir + ":" + dockerWork,
		"-v", tmpDir + ":" + dockerTmp,
		"-w", dockerWork + relDir,
		"-e", "HOME=" + dockerHome,
		"-e", "GOCACHE=" + dockerHome + "/.cache/go-build",
		"-e", "GOMODCACHE=/go/pkg/mod",
	}
	args = append(args, cacheMounts(untrusted)...)
	args = append(args, gitArgs...)
	for _, kv := range env {
		args = append(args, "-e", kv)
	}
	return append(args, ds.Image, "bash", "--noprofile", "--norc", "-eo", "pipefail", dockerTmp+"/"+scriptName)
}

// gitMountArgs makes git work inside the container when the checkout is a git worktree. A worktree's .git is a file that names a folder on
// this PC (C:/.../repo.git/worktrees/name), which does not exist there, so a test that runs git on the repository would fail on Linux here
// and pass on GitHub. The shared repository is mounted read-only at /gitdir/common, the worktree's own folder writable inside it (HEAD and
// the index live there; its commondir "../.." then resolves), and a replacement .git file is mounted over the checkout's. No GIT_DIR or
// GIT_WORK_TREE is set: a step's own `git init` in a temporary folder would inherit them and fail, which it does not on GitHub.
// A checkout that is not a worktree needs nothing.
func gitMountArgs(workdir, tmpDir string) []string {
	data, err := os.ReadFile(filepath.Join(workdir, ".git")) //nolint:gosec // the checkout's own .git file
	if err != nil {
		return nil
	}
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir:")
	if !ok {
		return nil
	}
	gitdir = filepath.FromSlash(strings.TrimSpace(gitdir))
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(workdir, gitdir)
	}
	common := filepath.Clean(filepath.Join(gitdir, "..", ".."))
	if _, err := os.Stat(filepath.Join(common, "objects")); err != nil { //nolint:gosec // the path comes from the checkout's own .git file
		return nil
	}
	inside := "/gitdir/common/worktrees/" + filepath.Base(gitdir)
	dotGit := filepath.Join(tmpDir, "container.git")
	if err := os.WriteFile(dotGit, []byte("gitdir: "+inside+"\n"), 0o600); err != nil {
		return nil
	}
	return []string{
		"-v", common + ":/gitdir/common:ro",
		"-v", gitdir + ":" + inside,
		"-v", dotGit + ":" + dockerWork + "/.git:ro",
	}
}

// ensureImage builds the step's image when it is not there yet.
func ensureImage(ctx context.Context, ds DockerStep, workdir string, lw *lineWriter) error {
	if ds.Image == "" {
		return errors.New("step-docker: no image named")
	}
	inspect := exec.CommandContext(ctx, "docker", "image", "inspect", ds.Image) //nolint:gosec // the image name is the project's own local-ci.yml
	winhide.Hide(inspect)
	if inspect.Run() == nil {
		return nil
	}
	if ds.Build == "" {
		return fmt.Errorf("docker image %s is not on this PC and local-ci.yml gives no build folder", ds.Image)
	}
	dockerBuildMu.Lock()
	defer dockerBuildMu.Unlock()
	inspect = exec.CommandContext(ctx, "docker", "image", "inspect", ds.Image) //nolint:gosec // as above
	winhide.Hide(inspect)
	if inspect.Run() == nil {
		return nil
	}
	dir := filepath.Join(workdir, filepath.FromSlash(ds.Build))
	_, _ = fmt.Fprintf(lw, "[ci] building the Linux image %s from %s (first use, a few minutes)\n", ds.Image, ds.Build)
	cmd := exec.CommandContext(ctx, "docker", "build", "-t", ds.Image, dir) //nolint:gosec // as above
	winhide.Hide(cmd)
	cmd.Stdout, cmd.Stderr = lw, lw
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker build of %s failed: %w", ds.Image, err)
	}
	return nil
}

// runScriptInDocker runs the step's script in a container and streams its output to lw.
func (in *instance) runScriptInDocker(ctx context.Context, ds DockerStep, script, dir string, env *envList, n int, lw *lineWriter) error {
	if _, err := exec.LookPath("docker"); err != nil {
		return errors.New("this step runs in Docker (local-ci.yml step-docker) and docker is not on this PC's PATH")
	}
	info := exec.CommandContext(ctx, "docker", "info", "--format", "{{.ServerVersion}}")
	winhide.Hide(info)
	if err := info.Run(); err != nil {
		return errors.New("this step runs in Docker (local-ci.yml step-docker) and Docker is not running")
	}
	if err := checkDockerServer(ctx); err != nil {
		return fmt.Errorf("this step runs in Docker (local-ci.yml step-docker), and this Docker is not trusted: %w", err)
	}
	if err := ensureImage(ctx, ds, in.workdir, lw); err != nil {
		return err
	}
	rel, err := filepath.Rel(in.workdir, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("working directory %s is outside the checkout, so it cannot be mounted", dir)
	}
	relDir := ""
	if rel != "." {
		relDir = "/" + filepath.ToSlash(rel)
	}
	scriptName := fmt.Sprintf("step-%02d.sh", n)
	if err := os.WriteFile(filepath.Join(in.tmpDir, scriptName), []byte(strings.ReplaceAll(script, "\r\n", "\n")+"\n"), 0o600); err != nil {
		return err
	}
	// RUNNER_TEMP is a folder under the job's temp; make sure it exists on the mounted side
	_ = os.MkdirAll(filepath.Join(in.tmpDir, "temp"), 0o750)
	name := fmt.Sprintf("localci-%s-%02d-%d", slug(in.key), n, time.Now().UnixNano()%1_000_000)
	args := dockerArgs(ds, name, in.workdir, in.tmpDir, relDir, scriptName, containerEnv(env.items, in.workdir, in.tmpDir), in.r.o.Untrusted)
	cmd := exec.Command("docker", args...) //nolint:gosec // running the workflow command is the point of the runner
	winhide.Hide(cmd)
	cmd.Stdout, cmd.Stderr = lw, lw
	cmd.WaitDelay = 3 * time.Second
	if in.r.o.waitDelayOverride > 0 {
		cmd.WaitDelay = in.r.o.waitDelayOverride
	}
	defer func() {
		// the container may outlive a killed client; remove it whatever happened
		rm := exec.Command("docker", "rm", "-f", name) //nolint:gosec // the name was made above
		winhide.Hide(rm)
		_ = rm.Run()
	}()
	started, werr := runTree(ctx, cmd, "")
	if !started {
		return fmt.Errorf("cannot start docker: %w", werr)
	}
	if werr != nil {
		var ee *exec.ExitError
		if errors.As(werr, &ee) {
			return fmt.Errorf("process completed with exit code %d", ee.ExitCode())
		}
		return werr
	}
	return nil
}
