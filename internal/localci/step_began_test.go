package localci

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const beganWorkflow = `
name: began
on: push
jobs:
  a:
    runs-on: ubuntu-24.04
    steps:
      - name: count
        run: |
          echo x >> "$RUNNER_TEMP/count"
          echo "n=$(wc -l < "$RUNNER_TEMP/count" | tr -d ' ')"
  silent:
    runs-on: ubuntu-24.04
    steps:
      - name: quiet failure
        run: |
          echo x >> "$RUNNER_TEMP/count"
          exit 1
      - name: how often
        if: always()
        run: echo "n=$(wc -l < "$RUNNER_TEMP/count" | tr -d ' ')"
`

// dieBeforeScript makes the shell end with exit code 1 and no output, without reading the step's script.
func dieBeforeScript(cmd *exec.Cmd) {
	cmd.Args = []string{cmd.Args[0], "--noprofile", "--norc", "-c", "exit 1"}
}

func TestStepWhoseShellDiedBeforeTheScriptIsStartedOnceMore(t *testing.T) {
	needBash(t)
	h := newHarness(t, beganWorkflow)
	h.opts.stepCmdHook = func(step string, attempt int, cmd *exec.Cmd) {
		if step == "count" && attempt == 1 {
			dieBeforeScript(cmd)
		}
	}
	res := h.run()
	j := job(t, res, "a")
	log := stepLog(t, j.Steps[0])
	if j.Status != "success" || !strings.Contains(log, "n=1") || !strings.Contains(log, "Starting it once more") {
		t.Fatalf("status %s, log %q", j.Status, log)
	}
	// A script that began and failed without a word is a real failure: it runs once and stays red.
	s := job(t, res, "silent")
	if s.Status != "failure" || !strings.Contains(stepLog(t, s.Steps[1]), "n=1") || strings.Contains(stepLog(t, s.Steps[0]), "once more") {
		t.Fatalf("a silent real failure was repeated or hidden: %+v", s)
	}
}

func TestStepThatNeverBeginsStaysRed(t *testing.T) {
	needBash(t)
	h := newHarness(t, beganWorkflow)
	starts := 0
	h.opts.stepCmdHook = func(step string, _ int, cmd *exec.Cmd) {
		if step == "count" {
			starts++
			dieBeforeScript(cmd)
		}
	}
	j := job(t, h.run(), "a")
	if j.Status != "failure" || starts != 2 || !strings.Contains(j.Steps[0].Err, "ended twice before") {
		t.Fatalf("starts %d, job %+v", starts, j)
	}
}

func TestShellThatDiedWithAMessageIsNotRepeated(t *testing.T) {
	needBash(t)
	h := newHarness(t, beganWorkflow)
	starts := 0
	h.opts.stepCmdHook = func(step string, _ int, cmd *exec.Cmd) {
		if step == "count" {
			starts++
			cmd.Args = []string{cmd.Args[0], "--noprofile", "--norc", "-c", "echo why; exit 1"}
		}
	}
	if j := job(t, h.run(), "a"); j.Status != "failure" || starts != 1 {
		t.Fatalf("starts %d, job %+v", starts, j)
	}
}

// The file named by BASH_ENV runs before the script's first line, so a step that has one is never repeated.
func TestStepWithItsOwnBashStartFileIsNotRepeated(t *testing.T) {
	needBash(t)
	h := newHarness(t, strings.Replace(beganWorkflow, "      - name: count\n", "      - name: count\n        env:\n          BASH_ENV: start.sh\n", 1))
	if err := os.WriteFile(filepath.Join(h.work, "start.sh"), []byte("exit 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	starts := 0
	h.opts.stepCmdHook = func(step string, _ int, _ *exec.Cmd) {
		if step == "count" {
			starts++
		}
	}
	if j := job(t, h.run(), "a"); j.Status != "failure" || starts != 1 {
		t.Fatalf("starts %d, job %+v", starts, j)
	}
}

func TestCancelledStepIsNotRepeated(t *testing.T) {
	needBash(t)
	h := newHarness(t, beganWorkflow)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	starts := 0
	h.opts.stepCmdHook = func(step string, _ int, cmd *exec.Cmd) {
		if step == "count" {
			starts++
			cmd.Args = []string{cmd.Args[0], "--noprofile", "--norc", "-c", "sleep 60"}
			time.AfterFunc(time.Second, cancel)
		}
	}
	if _, err := Run(ctx, h.opts); err != nil {
		t.Log(err)
	}
	if starts != 1 {
		t.Fatalf("a cancelled step was started %d times", starts)
	}
}

func TestNeverBeganNeedsAnUntouchedMarker(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if !neverBegan(write("untouched", notBegan)) {
		t.Error("an untouched marker means the script never began")
	}
	for name, p := range map[string]string{"emptied": write("emptied", ""), "missing": filepath.Join(dir, "missing"), "none": ""} {
		if neverBegan(p) {
			t.Errorf("%s marker: the script must count as begun", name)
		}
	}
}
