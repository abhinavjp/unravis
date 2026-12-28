package localci

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// LocalConfig is the content of .github/local-ci.yml: how this PC runs GitHub runner labels and
// per-job overrides.
type LocalConfig struct {
	RunsOn   map[string]string
	Jobs     map[string]map[string]JobOverride // workflow file base name -> job id -> override
	Schedule map[string][]*Cron                // workflow file base name -> when it runs here
}

// JobOverride is a per-job local override.
type JobOverride struct {
	Skip     string // reason; non-empty means the job is skipped locally
	Accepted bool   // a skipped job counts as passed for the gate
	// Advisory is why a failure of this job is reported but does not fail the run: the workflow's own gate job does not wait for it, so GitHub's
	// required status passes when it fails, and the local one must say the same. needs.<id>.result is still failure for the jobs after it.
	Advisory string
	FailFast string                       // reason; a final non-advisory failure stops unfinished siblings
	First    bool                         // admit this job before ordinary jobs when slots are available
	StepEnv  map[string]map[string]string // step name -> local-only environment for that step (wins over the workflow's)
	// Exclusive names a resource of this PC that only one job instance may use at a time, across the jobs of every run
	// this program has going (for example a per-user named object that two parallel copies would fight over).
	Exclusive string
	// StepExclusive is the same for single steps: step name -> resource. Only that step holds the resource (the steps of other jobs
	// that name it wait), so a job can keep its other steps running side by side.
	StepExclusive map[string]string
	// StepWatch starts a watcher command beside a step: step name -> command line (see stepwatch.go). The step fails when the
	// watcher logged anything.
	StepWatch map[string]string
	// StepDocker runs a step's script inside a Linux container: step name -> image (see docker.go). This is the Linux leg, because the
	// host runs ubuntu-* jobs on Windows and cannot see a failure that only happens on Linux.
	StepDocker map[string]DockerStep
}

type rawLocalConfig struct {
	RunsOn map[string]string                `yaml:"runs-on"`
	Jobs   map[string]map[string]rawJobOver `yaml:"jobs"`
	// values stay nodes until each is decoded on its own, so that a wrong one is reported with its key
	Schedule map[string]yaml.Node `yaml:"schedule"`
}

type rawJobOver struct {
	Skip          string                       `yaml:"skip"`
	Accepted      bool                         `yaml:"accepted"`
	Advisory      string                       `yaml:"advisory"`
	FailFast      string                       `yaml:"fail-fast"`
	First         bool                         `yaml:"first"`
	StepEnv       map[string]map[string]string `yaml:"step-env"`
	Exclusive     string                       `yaml:"exclusive"`
	StepExclusive map[string]string            `yaml:"step-exclusive"`
	StepWatch     map[string]string            `yaml:"step-watch"`
	StepDocker    map[string]DockerStep        `yaml:"step-docker"`
}

func parseSchedule(raw map[string]yaml.Node) (map[string][]*Cron, error) {
	out := map[string][]*Cron{}
	files := make([]string, 0, len(raw))
	for f := range raw {
		files = append(files, f)
	}
	slices.Sort(files)
	for _, file := range files {
		if !validWorkflowName(file) || (!strings.HasSuffix(file, ".yml") && !strings.HasSuffix(file, ".yaml")) {
			return nil, fmt.Errorf("schedule %q: want a workflow file name (.yml or .yaml) with no path: letters, digits and . _ - only", file)
		}
		node := raw[file]
		var specs []string
		if err := node.Decode(&specs); err != nil || len(specs) == 0 {
			return nil, fmt.Errorf("schedule %q: want a list of at least one cron entry", file)
		}
		for _, spec := range specs {
			c, err := ParseCron(spec)
			if err != nil {
				return nil, fmt.Errorf("schedule %q: %w", file, err)
			}
			out[file] = append(out[file], c)
		}
	}
	return out, nil
}

// ParseLocalConfig parses the overrides file strictly: unknown keys are an error, and runs-on
// values must be host, host-bash or skip. Empty data returns the defaults.
func ParseLocalConfig(data []byte) (*LocalConfig, error) {
	c := &LocalConfig{RunsOn: map[string]string{}, Jobs: map[string]map[string]JobOverride{}}
	if len(bytes.TrimSpace(data)) == 0 {
		return c, nil
	}
	var raw rawLocalConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&raw); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("local-ci.yml: %w", err)
	}
	schedule, err := parseSchedule(raw.Schedule)
	if err != nil {
		return nil, fmt.Errorf("local-ci.yml: %w", err)
	}
	c.Schedule = schedule
	for label, mode := range raw.RunsOn {
		switch mode {
		case "host", "host-bash", "skip":
			c.RunsOn[label] = mode
		default:
			return nil, fmt.Errorf("local-ci.yml: runs-on %q: invalid value %q (want host, host-bash or skip)", label, mode)
		}
	}
	for file, jobs := range raw.Jobs {
		c.Jobs[file] = map[string]JobOverride{}
		for id, o := range jobs {
			c.Jobs[file][id] = JobOverride(o)
		}
	}
	return c, nil
}

// Resolve maps a runner label to a local mode (host, host-bash or skip). A configured label wins;
// otherwise ubuntu-* is host-bash and windows-* is host. ok is false when the label is neither
// configured nor covered by those defaults; the mode is then "skip".
func (c *LocalConfig) Resolve(label string) (mode string, ok bool) {
	if c != nil {
		if m, found := c.RunsOn[label]; found {
			return m, true
		}
	}
	switch {
	case strings.HasPrefix(label, "ubuntu-"):
		return "host-bash", true
	case strings.HasPrefix(label, "windows-"):
		return "host", true
	}
	return "skip", false
}

// Override returns the override for a job of a workflow file (base name), or the zero value.
func (c *LocalConfig) Override(file, job string) JobOverride {
	if c == nil {
		return JobOverride{}
	}
	return c.Jobs[file][job]
}
