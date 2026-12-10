package localci

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopWorkflowYAML(t *testing.T) {
	for _, file := range []string{"fast-gate.yml", "ci.yml"} {
		data, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", file)) //nolint:gosec // a test reading the repo's own workflow files
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := ParseWorkflow(file, data); err != nil {
			t.Fatal(err)
		}
		t.Logf("YAML parsed: %s", file)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "local-ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseLocalConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"fast-gate.yml", "ci.yml"} {
		override := cfg.Override(file, "go-tests")
		if len(override.StepExclusive) != 0 || len(override.StepWatch) != 1 {
			t.Fatalf("%s: lock or watcher regression: %+v", file, override)
		}
	}
	// The sidecar job holds the name only around the steps that start the app (a job-wide hold made a person's pre-push wait for a whole leg).
	sidecar := cfg.Override("ci.yml", "desktop-sidecar")
	if sidecar.Exclusive != "" || len(sidecar.StepExclusive) < 10 {
		t.Fatalf("sidecar must lock its app-starting steps, not the whole job: %+v", sidecar)
	}
	wf, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml")) //nolint:gosec // the repository's own file
	if err != nil {
		t.Fatal(err)
	}
	for step, res := range sidecar.StepExclusive {
		if res != "desktop-first-instance" {
			t.Fatalf("step %q locks %q", step, res)
		}
		if !strings.Contains(string(wf), "- name: "+step) {
			t.Fatalf("local-ci.yml locks a step that ci.yml does not have: %q", step)
		}
	}
	t.Log("YAML parsed: local-ci.yml")
}

func TestDesktopExclusiveEnvHostDockerAndDisabled(t *testing.T) {
	for _, tc := range []struct {
		name            string
		docker, enabled bool
	}{
		{"host", false, true}, {"docker", true, true}, {"disabled", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &runState{file: "wf.yml"}
			if tc.enabled {
				r.o.ExclusiveCommandEnv = "CI_EXCLUSIVE_CMD"
				r.o.EngineCommand = []string{`C:\Program Files\CI's tools\homestretch.exe`, "ci"}
			}
			if tc.docker {
				r.o.Config = &LocalConfig{Jobs: map[string]map[string]JobOverride{"wf.yml": {"j": {StepDocker: map[string]DockerStep{"test": {Image: "linux"}}}}}}
			}
			in := &instance{r: r, job: &Job{ID: "j"}}
			env := newEnvList([]string{"EXISTING=value"})
			in.addDesktopExclusiveEnv(&Step{Name: "test"}, "bash", env)
			got, ok := env.get("CI_EXCLUSIVE_CMD")
			if ok != (tc.enabled && !tc.docker) {
				t.Fatalf("env presence %v, value %q", ok, got)
			}
			if ok && got != `'C:\Program Files\CI'"'"'s tools\homestretch.exe' 'ci' 'exclusive' 'desktop-first-instance' '--'` {
				t.Fatalf("command = %q", got)
			}
			if old, _ := env.get("EXISTING"); old != "value" {
				t.Fatal("existing environment changed")
			}
		})
	}
	// Even inherited host commands must not reach Docker (including Unix host paths).
	r := &runState{file: "wf.yml", o: RunOptions{ExclusiveCommandEnv: "CI_EXCLUSIVE_CMD", Config: &LocalConfig{Jobs: map[string]map[string]JobOverride{"wf.yml": {"j": {StepDocker: map[string]DockerStep{"test": {Image: "linux"}}}}}}}}
	in := &instance{r: r, job: &Job{ID: "j"}}
	env := newEnvList([]string{"CI_EXCLUSIVE_CMD='/host/helper' exclusive --", "KEEP=yes"})
	in.addDesktopExclusiveEnv(&Step{Name: "test"}, "bash", env)
	if got := containerEnv(env.items, "/work", "/tmp/job"); len(got) != 1 || got[0] != "KEEP=yes" {
		t.Fatalf("container env = %v", got)
	}
}

func TestDesktopExclusiveCommandUsesTheRunStore(t *testing.T) {
	state := filepath.Join(t.TempDir(), "store")
	got := desktopExclusiveCommand([]string{"engine"}, filepath.Join(state, "locks"), "bash")
	if !strings.Contains(got, "'--state' '"+state+"' '--'") {
		t.Fatalf("wrong lock store: %s", got)
	}
	got = desktopExclusiveCommand([]string{"CI's.exe", "ci"}, "", "pwsh")
	if !strings.HasPrefix(got, "'CI''s.exe' 'ci'") {
		t.Fatalf("PowerShell quoting: %s", got)
	}
}

func TestDesktopExclusiveEnvReachesHostScript(t *testing.T) {
	needBash(t)
	h := newHarness(t, `name: desktop-env
on: push
jobs:
  j:
    runs-on: ubuntu-24.04
    steps:
      - shell: bash
        run: printf '%s\n' "$CI_EXCLUSIVE_CMD"
`)
	h.opts.ExclusiveCommandEnv = "CI_EXCLUSIVE_CMD"
	h.opts.EngineCommand = []string{`C:\Program Files\homestretch.exe`, "ci"}
	res := h.run()
	if res.Conclusion != "success" {
		t.Fatalf("%+v: %s", res, h.logText())
	}
	if got := stepLog(t, job(t, res, "j").Steps[0]); !strings.Contains(got, `'C:\Program Files\homestretch.exe' 'ci' 'exclusive' 'desktop-first-instance' '--'`) {
		t.Fatalf("host environment missing: %s", got)
	}
}
