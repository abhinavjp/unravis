package localci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"api-audit-explorer/internal/winhide"
)

// Shared PCs run several jobs and other work at once, so GitHub's dedicated-runner
// limits need both headroom and a minimum local budget.
const (
	localTimeoutFactor = 4
	localTimeoutFloor  = 45 * time.Minute
)

func localDeadline(minutes int) time.Duration {
	if minutes <= 0 {
		return 360 * time.Minute
	}
	return max(time.Duration(minutes)*time.Minute*localTimeoutFactor, localTimeoutFloor)
}

func localDeadlineDescription(minutes int, kind string) string {
	if minutes <= 0 {
		return fmt.Sprintf("360 minutes (default %s limit)", kind)
	}
	floor := ""
	if time.Duration(minutes)*time.Minute*localTimeoutFactor < localTimeoutFloor {
		floor = fmt.Sprintf(", with a %d minute floor", int(localTimeoutFloor/time.Minute))
	}
	return fmt.Sprintf("%d minutes (%s limit: %d x the workflow's %d minute limit%s)",
		int(localDeadline(minutes)/time.Minute), kind, localTimeoutFactor, minutes, floor)
}

// RunOptions configures Run.
type RunOptions struct {
	// Untrusted is set for a run of someone else's code: its containers share nothing with the owner's runs and are limited.
	Untrusted bool
	// EngineCommand is the executable plus any engine subcommand prefix, e.g. homestretch ci.
	EngineCommand       []string
	ExclusiveCommandEnv string // environment key consumed by a package test runner; empty disables injection
	HoldFile            string
	HeldMarker          string
	HoldPoll            time.Duration
	Workflow            *Workflow
	Config              *LocalConfig // may be nil => defaults
	Workdir             string       // the checkout (already exists); every job runs here unless JobTree gives it a tree of its own
	// JobTree, when set and the workflow has more than one job, gives each job instance a checkout of its
	// own (as on GitHub, where every job has a fresh machine), so one job's npm ci or build cannot pull
	// files from under another job's tests. name is a short tag unique within the run. cleanup always runs.
	JobTree  func(ctx context.Context, name string) (path string, cleanup func(), err error)
	StateDir string // per-run folder: logs, run.json, artifacts
	// LockDir, when set, makes an "exclusive" resource hold across processes (every queue item runs in its own process) by a lock file in it.
	LockDir string
	GitHub  map[string]any
	Inputs  map[string]string
	Vars    map[string]string
	Env     []string // base process environment (KEY=VALUE), already scrubbed by the caller
	Only    []string // run only these job ids; empty => all
	Slots   int      // max jobs at once (default 2)
	Redact  func(string) string
	Log     io.Writer
	Now     func() time.Time
	// DryRun resolves and prints the plan and runs nothing.
	DryRun bool
	// Progress, when set, is told when the plan is known and when each job instance starts and ends. Calls are
	// serialised; the callback must return quickly.
	Progress func(RunEvent)

	// stepTimeoutOverride replaces every step timeout (test hook).
	stepTimeoutOverride time.Duration
	// jobTimeoutOverride replaces the job timeout-minutes (test hook).
	jobTimeoutOverride time.Duration
	// waitDelayOverride replaces how long a step's output pipes are drained after it exits (test hook).
	waitDelayOverride time.Duration
	// stepCmdHook may change the command of a step before it starts (test hook).
	stepCmdHook func(step string, attempt int, cmd *exec.Cmd)
}

// StepResult is the result of one step. Index is 1-based.
type StepResult struct {
	Index      int       `json:"index"`
	ID         string    `json:"id,omitempty"`
	Name       string    `json:"name"`
	Outcome    string    `json:"outcome"`
	Conclusion string    `json:"conclusion"`
	Start      time.Time `json:"start"`
	End        time.Time `json:"end"`
	LogFile    string    `json:"log_file,omitempty"`
	Err        string    `json:"err,omitempty"`
}

// JobResult is the result of one job instance (one matrix combination).
type JobResult struct {
	Key     string            `json:"key"`
	ID      string            `json:"id"`
	Label   string            `json:"label"`
	Matrix  map[string]any    `json:"matrix,omitempty"`
	Status  string            `json:"status"`
	Reason  string            `json:"reason,omitempty"`
	Steps   []StepResult      `json:"steps,omitempty"`
	Outputs map[string]string `json:"outputs,omitempty"`
	Start   time.Time         `json:"start"`
	Ran     time.Time         `json:"ran,omitempty"`
	End     time.Time         `json:"end"`
	// Pseudo marks a record of the runner itself (the stage a run stopped at), not a job of the workflow.
	Pseudo bool `json:"pseudo,omitempty"`

	coe bool // continue-on-error, evaluated for this instance
}

// RunResult is the result of a whole workflow run.
type RunResult struct {
	FailureReason string       `json:"failure_reason,omitempty"`
	Workflow      string       `json:"workflow"`
	Conclusion    string       `json:"conclusion"`
	Jobs          []*JobResult `json:"jobs"`
	Start         time.Time    `json:"start"`
	End           time.Time    `json:"end"`
	// ToolingPending are the pull request's own changes under the protected paths: the run used the base
	// branch's files instead (BL-1180).
	ToolingPending []string `json:"tooling_pending,omitempty"`
}

// PendingNote says which of the pull request's own tooling changes were not applied to the run, or "".
func (r *RunResult) PendingNote() string {
	if len(r.ToolingPending) == 0 {
		return ""
	}
	return toolingPendingNote + logNames(r.ToolingPending)
}

// WriteRunRecord writes StateDir/run.json.
func WriteRunRecord(stateDir string, r *RunResult) error {
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(stateDir, "run.json.tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(stateDir, "run.json"))
}

// ---------------------------------------------------------------- run state

type jobAgg struct {
	result   string // success|failure|cancelled|skipped|not_run_locally
	accepted bool
	advisory bool // a failure is reported (needs.<id>.result is still failure) but does not fail the run
	outputs  map[string]string
}

// needsResult is the value of needs.<id>.result.
func (a *jobAgg) needsResult() string {
	if a.result == "not_run_locally" {
		if a.accepted {
			return "success"
		}
		return "failure"
	}
	return a.result
}

type runState struct {
	stopMu       sync.Mutex
	stoppedBy    string
	failure      string
	cancel       context.CancelFunc
	priority     sync.WaitGroup
	holdMu       sync.Mutex
	active, held int
	progMu       sync.Mutex
	o            RunOptions
	wf           *Workflow
	file         string // workflow base name (for config overrides)
	masks        masker
	sem          chan struct{}
	logMu        sync.Mutex
	sumMu        sync.Mutex
	tblMu        sync.Mutex
	table        map[string]*jobAgg
	inputs       map[string]any
	trees        atomic.Int32 // job trees made so far, for their names
}

func (r *runState) now() time.Time {
	if r.o.Now != nil {
		return r.o.Now()
	}
	return time.Now()
}

// mask is the one redactor every sink goes through: the ::add-mask:: values and the caller's Redact (which
// the command line fills with the values of the environment variables it scrubbed).
func (r *runState) mask(s string) string {
	s = r.masks.apply(s)
	if r.o.Redact != nil {
		s = r.o.Redact(s)
	}
	return s
}

// maskResult masks everything in the result that is written to run.json or printed.
func (r *runState) maskResult(res *RunResult) {
	for _, j := range res.Jobs {
		j.Reason = r.mask(j.Reason)
		for k, v := range j.Outputs {
			j.Outputs[k] = r.mask(v)
		}
		for i := range j.Steps {
			j.Steps[i].Name = r.mask(j.Steps[i].Name)
			j.Steps[i].Err = r.mask(j.Steps[i].Err)
		}
	}
}

func (r *runState) logf(format string, a ...any) {
	if r.o.Log == nil {
		return
	}
	line := r.mask(fmt.Sprintf(format, a...))
	r.logMu.Lock()
	defer r.logMu.Unlock()
	_, _ = fmt.Fprintln(r.o.Log, line)
}

func fmtDur(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return d.Round(time.Second).String()
}

var slugRe = regexp.MustCompile(`[^a-z0-9._-]+`)

func slug(s string) string {
	s = strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "-"), "-.")
	if len(s) > 60 {
		s = strings.TrimRight(s[:60], "-.")
	}
	if s == "" {
		s = "x"
	}
	return s
}

// Run executes the workflow. The error is only for setup problems; job and step failures are in the result.
func Run(ctx context.Context, o RunOptions) (*RunResult, error) {
	w := o.Workflow
	if w == nil {
		return nil, errors.New("run: no workflow")
	}
	var problems []string
	for _, j := range w.Jobs {
		for i, st := range j.Steps {
			where := fmt.Sprintf("%s:%d (job %s step %d)", w.File, st.Line, j.ID, i+1)
			if st.Uses != "" {
				if _, ok := shims[shimName(st.Uses)]; !ok {
					problems = append(problems, fmt.Sprintf("unsupported: uses %s at %s", shimName(st.Uses), where))
				}
			}
			if st.Run != "" {
				for _, sh := range []string{st.Shell, j.Defaults.Shell, w.Defaults.Shell} {
					if sh != "" && !knownShell(sh) {
						problems = append(problems, fmt.Sprintf("unsupported: shell %s at %s", sh, where))
					}
				}
			}
		}
	}
	levels, err := TopoLevels(w)
	if err != nil {
		problems = append(problems, err.Error())
	}
	only := map[string]bool{}
	for _, id := range o.Only {
		if w.JobByID(id) == nil {
			problems = append(problems, fmt.Sprintf("--job %s: no such job", id))
		}
		only[id] = true
	}
	if !o.DryRun {
		if o.Workdir == "" {
			problems = append(problems, "no workdir")
		} else if st, err := os.Stat(o.Workdir); err != nil || !st.IsDir() {
			problems = append(problems, fmt.Sprintf("workdir %s does not exist", o.Workdir))
		}
		if o.StateDir == "" {
			problems = append(problems, "no state dir")
		}
	}
	r := &runState{o: o, wf: w, file: filepath.Base(w.File), table: map[string]*jobAgg{}}
	ctx, r.cancel = context.WithCancel(ctx)
	defer r.cancel()
	if o.HeldMarker != "" {
		defer func() { _ = os.Remove(o.HeldMarker) }()
	}
	if o.Slots <= 0 {
		r.o.Slots = 2
	}
	r.sem = make(chan struct{}, r.o.Slots)
	if r.o.GitHub == nil {
		r.o.GitHub = map[string]any{}
	}
	r.inputs = map[string]any{}
	for name, spec := range w.Inputs {
		v, given := o.Inputs[name]
		if !given {
			v = spec.Default
		}
		if spec.Required && !given && spec.Default == "" && fmt.Sprint(r.o.GitHub["event_name"]) == "workflow_dispatch" && !o.DryRun {
			problems = append(problems, fmt.Sprintf("input %s is required", name))
		}
		if spec.Type == "boolean" {
			r.inputs[name] = v == "true"
		} else {
			r.inputs[name] = v
		}
	}
	for k, v := range o.Inputs {
		if _, ok := r.inputs[k]; !ok {
			r.inputs[k] = v
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("cannot run %s:\n  %s", w.File, strings.Join(problems, "\n  "))
	}
	if o.Workdir != "" {
		if abs, err := filepath.Abs(o.Workdir); err == nil {
			r.o.Workdir = abs
		}
	}
	if o.StateDir != "" {
		if abs, err := filepath.Abs(o.StateDir); err == nil {
			r.o.StateDir = abs
		}
		if !o.DryRun {
			if err := os.MkdirAll(r.o.StateDir, 0o750); err != nil {
				return nil, err
			}
		}
	}
	res := &RunResult{Workflow: w.Name, Start: r.now()}
	if o.DryRun {
		r.plan(levels, only, res)
		res.Conclusion = "success"
		res.End = r.now()
		return res, nil
	}
	if o.Progress != nil {
		total := 0
		for _, j := range w.Jobs {
			if len(only) == 0 || only[j.ID] {
				total += len(r.comboList(j))
			}
		}
		r.emit(RunEvent{Kind: EventPlan, Total: total})
	}
	for _, level := range levels {
		var wg sync.WaitGroup
		perJob := make([][]*JobResult, len(level))
		for _, id := range level {
			ov := r.o.Config.Override(r.file, id)
			if (len(only) == 0 || only[id]) && (ov.First || ov.FailFast != "") {
				r.priority.Add(len(r.comboList(w.JobByID(id))))
			}
		}
		for i, id := range level {
			if len(only) > 0 && !only[id] {
				continue
			}
			wg.Add(1)
			go func(i int, job *Job) {
				defer wg.Done()
				perJob[i] = r.runJob(ctx, job)
			}(i, w.JobByID(id))
		}
		wg.Wait()
		for _, jrs := range perJob {
			res.Jobs = append(res.Jobs, jrs...)
		}
	}
	res.End = r.now()
	res.FailureReason = r.mask(r.failure)
	r.maskResult(res)
	res.Conclusion = "success"
	for _, a := range r.table {
		if (a.result == "failure" && !a.advisory) || (a.result == "not_run_locally" && !a.accepted) {
			res.Conclusion = "failure"
		}
	}
	if res.Conclusion == "success" && ctx.Err() != nil {
		res.Conclusion = "cancelled"
	}
	return res, nil
}

// ---------------------------------------------------------------- contexts

func copyAnyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func strMapToAny(m map[string]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func runnerOSFor(label string) string {
	switch {
	case strings.HasPrefix(label, "windows-"):
		return "Windows"
	case strings.HasPrefix(label, "ubuntu-"):
		return "Linux"
	case strings.HasPrefix(label, "macos-"):
		return "macOS"
	}
	if runtime.GOOS == "windows" {
		return "Windows"
	}
	return "Linux"
}

func (r *runState) githubCtx(jobID string) map[string]any {
	g := copyAnyMap(r.o.GitHub)
	g["workspace"] = r.o.Workdir
	g["token"] = ""
	g["job"] = jobID
	if _, ok := g["workflow"]; !ok {
		g["workflow"] = r.wf.Name
	}
	return g
}

// baseVars are the contexts shared by every expression of a job instance.
func (r *runState) baseVars(job *Job, combo map[string]any) map[string]any {
	needs := map[string]any{}
	r.tblMu.Lock()
	for _, n := range job.Needs {
		if a := r.table[n]; a != nil {
			needs[n] = map[string]any{"result": a.needsResult(), "outputs": strMapToAny(a.outputs)}
		}
	}
	r.tblMu.Unlock()
	return map[string]any{
		"github":  r.githubCtx(job.ID),
		"vars":    strMapToAny(r.o.Vars),
		"secrets": map[string]any{},
		"inputs":  copyAnyMap(r.inputs),
		"matrix":  copyAnyMap(combo),
		"needs":   needs,
		"steps":   map[string]any{},
		"env":     map[string]any{},
	}
}

// needStatus is the job-level status function value derived from the needed jobs.
func (r *runState) needStatus(job *Job) string {
	r.tblMu.Lock()
	defer r.tblMu.Unlock()
	st := "success"
	for _, n := range job.Needs {
		a := r.table[n]
		if a == nil {
			continue
		}
		switch a.needsResult() {
		case "failure":
			return "failure"
		case "cancelled":
			if st != "failure" {
				st = "cancelled"
			}
		case "skipped":
			if st == "success" {
				st = "skipped"
			}
		}
	}
	return st
}

func interpEnv(m map[string]string, c *ExprContext) (map[string]string, error) {
	out := make(map[string]string, len(m))
	for k, v := range m {
		s, err := Interpolate(v, c)
		if err != nil {
			return nil, fmt.Errorf("env %s: %w", k, err)
		}
		out[k] = s
	}
	return out, nil
}

// ---------------------------------------------------------------- jobs

func aggregate(jrs []*JobResult, override JobOverride) *jobAgg {
	a := &jobAgg{outputs: map[string]string{}}
	var failed, cancelled, notRun, skipped, ok int
	for _, jr := range jrs {
		switch jr.Status {
		case "failure":
			if jr.coe {
				ok++ // continue-on-error: the failure does not fail the job
			} else {
				failed++
			}
		case "cancelled":
			cancelled++
		case "not_run_locally":
			notRun++
		case "skipped":
			skipped++
		default:
			ok++
		}
		for k, v := range jr.Outputs {
			if v != "" || a.outputs[k] == "" {
				a.outputs[k] = v
			}
		}
	}
	a.advisory = override.Advisory != ""
	switch {
	case failed > 0:
		a.result = "failure"
	case cancelled > 0:
		a.result = "cancelled"
	case notRun == len(jrs):
		a.result = "not_run_locally"
		a.accepted = override.Accepted
	case skipped+notRun == len(jrs):
		a.result = "skipped"
	default:
		a.result = "success"
	}
	return a
}

func (r *runState) comboList(job *Job) []map[string]any {
	if job.Strategy == nil {
		return []map[string]any{{}}
	}
	return ExpandMatrix(job.Strategy.Matrix)
}

func (r *runState) instanceKeys(job *Job, combos []map[string]any) (keys, labels []string) {
	seen := map[string]bool{}
	for _, c := range combos {
		label := MatrixLabel(job, c)
		key := slug(job.ID)
		if len(combos) > 1 || len(c) > 0 {
			key = slug(label)
		}
		base := key
		for n := 2; seen[key]; n++ {
			key = base + "-" + strconv.Itoa(n)
		}
		seen[key] = true
		keys = append(keys, key)
		labels = append(labels, label)
	}
	return
}

func (r *runState) runJob(ctx context.Context, job *Job) []*JobResult {
	combos := r.comboList(job)
	keys, labels := r.instanceKeys(job, combos)
	needStatus := r.needStatus(job)
	jobCtx, cancelJob := context.WithCancel(ctx)
	defer cancelJob()
	failFast := job.Strategy != nil && job.Strategy.FailFast && len(combos) > 1
	out := make([]*JobResult, len(combos))
	var wg sync.WaitGroup
	for i := range combos {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			jr := r.runInstance(jobCtx, job, combos[i], keys[i], labels[i], needStatus)
			out[i] = jr
			if jr.Status == "failure" && failFast && !jr.coe {
				cancelJob()
			}
		}(i)
	}
	wg.Wait()
	ov := r.o.Config.Override(r.file, job.ID)
	agg := aggregate(out, ov)
	r.tblMu.Lock()
	r.table[job.ID] = agg
	r.tblMu.Unlock()
	if agg.result == "failure" && !agg.advisory && ov.FailFast != "" {
		r.stopRun(job.ID)
	}
	return out
}

func (r *runState) runInstance(ctx context.Context, job *Job, combo map[string]any, key, label, needStatus string) *JobResult {
	ov := r.o.Config.Override(r.file, job.ID)
	var admitted sync.Once
	admit := func() {}
	if ov.First || ov.FailFast != "" {
		admit = func() { admitted.Do(r.priority.Done) }
		defer admit()
	} else {
		r.priority.Wait()
	}
	jr := &JobResult{Key: key, ID: job.ID, Label: label, Start: r.now()}
	if len(combo) > 0 {
		jr.Matrix = combo
	}
	fin := func(status, reason string) *JobResult {
		if why := r.stopReason(); why != "" {
			status, reason = "cancelled", why
		}
		jr.Status, jr.Reason, jr.End = status, reason, r.now()
		r.finalInstance(job, jr, ov)
		r.logf("[%s] job %s%s", key, status, map[bool]string{true: ": " + reason}[reason != ""])
		r.emitEnd(jr)
		return jr
	}
	if why := r.stopReason(); why != "" {
		return fin("cancelled", why)
	}
	vars := r.baseVars(job, combo)
	ec := &ExprContext{Vars: vars, JobStatus: needStatus, Workdir: r.o.Workdir}
	wfEnv, err := interpEnv(r.wf.Env, ec)
	if err != nil {
		return fin("failure", err.Error())
	}
	vars["env"] = strMapToAny(wfEnv)
	ok, err := EvalCond(job.If, ec)
	if err != nil {
		return fin("failure", "if: "+err.Error())
	}
	if !ok {
		reason := "condition is false"
		if job.If == "" {
			reason = "a needed job did not succeed"
		}
		return fin("skipped", reason)
	}
	if job.ContinueOnError != "" {
		v, err := Interpolate(job.ContinueOnError, ec)
		if err != nil {
			return fin("failure", "continue-on-error: "+err.Error())
		}
		jr.coe = strings.TrimSpace(v) == "true"
	}
	runsOn, err := Interpolate(job.RunsOn, ec)
	if err != nil {
		return fin("failure", "runs-on: "+err.Error())
	}
	runsOn = strings.TrimSpace(runsOn)
	if ov.Skip != "" {
		return fin("not_run_locally", ov.Skip)
	}
	mode, known := r.o.Config.Resolve(runsOn)
	if mode == "skip" {
		if !known {
			return fin("not_run_locally", fmt.Sprintf("runs-on %q is not configured in local-ci.yml", runsOn))
		}
		return fin("not_run_locally", fmt.Sprintf("runs-on %q is set to skip in local-ci.yml", runsOn))
	}
	select {
	case r.sem <- struct{}{}:
		defer func() { <-r.sem }()
		admit()
	case <-ctx.Done():
		return fin("cancelled", "cancelled before it started")
	}
	if ov.Exclusive != "" {
		release, err := acquireExclusive(ctx, ov.Exclusive, r.o.LockDir, func() { r.logf("[%s] waiting for the exclusive resource %q", key, ov.Exclusive) })
		if err != nil {
			return fin("cancelled", "cancelled before it started")
		}
		defer release()
	}
	if ctx.Err() != nil {
		return fin("cancelled", "cancelled before it started")
	}
	in := &instance{r: r, job: job, jr: jr, combo: combo, key: key, label: label, runsOn: runsOn,
		runnerOS: runnerOSFor(runsOn), vars: vars, wfEnv: wfEnv, ghEnv: map[string]string{}, status: "success"}
	r.emit(RunEvent{Kind: EventJobStart, Key: key, JobID: job.ID, Label: label, Start: r.now()})
	jr.Ran = r.now()
	in.run(ctx)
	if why := r.stopReason(); why != "" && ctx.Err() != nil {
		jr.Status, jr.Reason = "cancelled", why
	}
	jr.End = r.now()
	r.finalInstance(job, jr, ov)
	r.logf("[%s] job %s (%s)", key, jr.Status, fmtDur(jr.End.Sub(jr.Start)))
	r.emitEnd(jr)
	return jr
}

// Record the first final failure before releasing its slot. For a matrix job,
// runJob waits for its complete aggregate before stopping other jobs.
func (r *runState) finalInstance(job *Job, jr *JobResult, ov JobOverride) {
	if jr.Status != "failure" || jr.coe || ov.Advisory != "" {
		return
	}
	r.stopMu.Lock()
	if r.failure == "" {
		r.failure = failureReason(&RunResult{Jobs: []*JobResult{jr}})
	}
	r.stopMu.Unlock()
	if ov.FailFast != "" && len(r.comboList(job)) == 1 {
		r.stopRun(job.ID)
	}
}

func (r *runState) stopRun(id string) {
	r.stopMu.Lock()
	defer r.stopMu.Unlock()
	if r.stoppedBy == "" {
		r.stoppedBy = id
		if r.cancel != nil {
			r.cancel()
		}
	}
}

func (r *runState) stopReason() string {
	r.stopMu.Lock()
	defer r.stopMu.Unlock()
	if r.stoppedBy == "" {
		return ""
	}
	return "not run: stopped because " + r.stoppedBy + " failed"
}

// ---------------------------------------------------------------- one job instance

type instance struct {
	r        *runState
	job      *Job
	jr       *JobResult
	combo    map[string]any
	key      string
	label    string
	runsOn   string
	runnerOS string
	vars     map[string]any
	wfEnv    map[string]string
	jobEnv   map[string]string
	ghEnv    map[string]string // appended to GITHUB_ENV by earlier steps
	pathAdd  []string          // GITHUB_PATH entries, first = highest priority
	steps    map[string]any
	status   string // success|failure|cancelled
	tmpDir   string
	workdir  string // the checkout this job runs in (the run's own, or a tree made for the job)
	summed   bool

	deadline     time.Time // the job-wide timeout-minutes deadline
	deadlineDesc string
}

func (in *instance) envCtx(extra map[string]string) map[string]any {
	m := map[string]any{}
	for k, v := range in.wfEnv {
		m[k] = v
	}
	for k, v := range in.jobEnv {
		m[k] = v
	}
	for k, v := range in.ghEnv {
		m[k] = v
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func (in *instance) exprCtx(status string, env map[string]string) *ExprContext {
	v := make(map[string]any, len(in.vars)+3)
	for k, x := range in.vars {
		v[k] = x
	}
	v["env"] = in.envCtx(env)
	v["steps"] = in.steps
	v["job"] = map[string]any{"status": status}
	v["runner"] = map[string]any{
		"os": in.runnerOS, "arch": "X64", "name": "local", "temp": filepath.Join(in.tmpDir, "temp"),
		"tool_cache": filepath.Join(in.tmpDir, "toolcache"),
	}
	return &ExprContext{Vars: v, JobStatus: status, Workdir: in.workdir}
}

func (in *instance) fail(reason string) {
	in.jr.Status, in.jr.Reason = "failure", reason
}

func (in *instance) run(ctx context.Context) {
	r, job := in.r, in.job
	r.changeHold(1, 0)
	defer r.changeHold(-1, 0)
	in.tmpDir = filepath.Join(r.o.StateDir, "tmp", in.key)
	in.steps = map[string]any{}
	in.workdir = r.o.Workdir
	if r.o.JobTree != nil && len(r.wf.Jobs) > 1 {
		path, cleanup, err := r.o.JobTree(ctx, fmt.Sprintf("j%d", r.trees.Add(1)))
		if cleanup != nil {
			defer cleanup()
		}
		if err != nil {
			// A run cancelled mid-checkout (the pull request was merged, a newer head came) kills git, which on Windows looks
			// like any failed command. That is not a verdict on the code.
			if ctx.Err() != nil {
				in.jr.Status, in.jr.Reason = "cancelled", "cancelled while the job's checkout was being made"
				return
			}
			in.fail("could not make a checkout for this job: " + err.Error())
			return
		}
		in.workdir = path
		if g, ok := in.vars["github"].(map[string]any); ok {
			g = copyAnyMap(g)
			g["workspace"] = path
			in.vars["github"] = g
		}
	}
	jobTimeout := localDeadline(job.TimeoutMinutes)
	jobDesc := localDeadlineDescription(job.TimeoutMinutes, "job")
	if r.o.jobTimeoutOverride > 0 {
		jobTimeout, jobDesc = r.o.jobTimeoutOverride, r.o.jobTimeoutOverride.String()+" (job limit)"
	}
	in.deadline, in.deadlineDesc = time.Now().Add(jobTimeout), jobDesc
	if err := os.MkdirAll(filepath.Join(in.tmpDir, "temp"), 0o750); err != nil {
		in.fail(err.Error())
		return
	}
	var err error
	in.jobEnv, err = interpEnv(job.Env, in.exprCtx("success", nil))
	if err != nil {
		in.fail("job " + err.Error())
		return
	}
	for i, st := range job.Steps {
		start := time.Now()
		in.waitWhileHeld(ctx)
		in.deadline = in.deadline.Add(time.Since(start))
		in.step(ctx, i+1, st)
	}
	switch {
	case in.status == "failure":
		in.jr.Status = "failure"
	case in.status == "cancelled" || ctx.Err() != nil:
		in.jr.Status = "cancelled"
	default:
		in.jr.Status = "success"
	}
	// job outputs are published whatever the job status, so an if: always() job can read needs.x.outputs
	if len(job.Outputs) > 0 {
		in.jr.Outputs = map[string]string{}
		ec := in.exprCtx(in.jr.Status, nil)
		for name, expr := range job.Outputs {
			v, err := Interpolate(expr, ec)
			if err != nil {
				msg := "outputs." + name + ": " + err.Error()
				if in.jr.Status == "success" {
					in.fail(msg)
				} else if in.jr.Reason == "" {
					in.jr.Reason = msg
				}
				break
			}
			in.jr.Outputs[name] = v
		}
	}
}

func (in *instance) defaultShell() string {
	if in.runnerOS == "Windows" {
		return "pwsh"
	}
	return "bash"
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func (in *instance) step(ctx context.Context, n int, st *Step) {
	r := in.r
	total := len(in.job.Steps)
	sr := StepResult{Index: n, ID: st.ID, Start: r.now()}
	status := in.status
	if ctx.Err() != nil {
		status = "cancelled"
	}
	finish := func() {
		sr.End = r.now()
		in.jr.Steps = append(in.jr.Steps, sr)
		if st.ID != "" {
			entry, _ := in.steps[st.ID].(map[string]any)
			if entry == nil {
				entry = map[string]any{"outputs": map[string]any{}}
			}
			entry["outcome"], entry["conclusion"] = sr.Outcome, sr.Conclusion
			in.steps[st.ID] = entry
		}
		verdict := sr.Conclusion
		switch {
		case sr.Conclusion == "skipped":
			verdict = "skipped"
		case sr.Outcome == "failure" && sr.Conclusion == "success":
			verdict = "failed (continue-on-error)"
		case sr.Conclusion == "success":
			verdict = "ok"
		case sr.Conclusion == "failure":
			verdict = "FAILED"
		}
		msg := ""
		if sr.Err != "" {
			msg = ": " + firstLine(sr.Err)
		}
		r.logf("[%s] step %d/%d %s ... %s (%s)%s", in.key, n, total, sr.Name, verdict, fmtDur(sr.End.Sub(sr.Start)), msg)
	}
	ec := in.exprCtx(status, nil)
	name, nerr := Interpolate(st.Name, ec)
	if nerr != nil || strings.TrimSpace(name) == "" {
		switch {
		case st.Name != "" && nerr == nil:
			name = st.Uses + st.Run
		case st.Name != "":
			name = st.Name
		case st.Run != "":
			name = "Run " + firstLine(st.Run)
		default:
			name = st.Uses
		}
	}
	sr.Name = name
	stepFail := func(msg string) {
		sr.Err = r.mask(msg)
		sr.Outcome, sr.Conclusion = "failure", "failure"
		in.status = "failure"
	}
	ok, err := EvalCond(st.If, ec)
	if err != nil {
		stepFail("if: " + err.Error())
		finish()
		return
	}
	if !ok {
		sr.Outcome, sr.Conclusion = "skipped", "skipped"
		finish()
		return
	}
	// A step that names an exclusive resource in local-ci.yml waits for it first and holds it for the step only.
	if res := r.o.Config.Override(r.file, in.job.ID).StepExclusive[st.Name]; res != "" {
		waitStart := time.Now()
		release, lerr := acquireExclusive(ctx, res, r.o.LockDir, func() {
			r.logf("[%s] step %d/%d %s: waiting for the exclusive resource %q", in.key, n, total, name, res)
		})
		if lerr != nil {
			if ctx.Err() != nil {
				// The run was cancelled (the pull request closed, or a newer head came): that is not a verdict on the code.
				sr.Err = "cancelled while waiting for the exclusive resource " + res
				sr.Outcome, sr.Conclusion = "cancelled", "cancelled"
				in.status = "cancelled"
			} else {
				stepFail("could not get the exclusive resource " + res + ": " + lerr.Error())
			}
			finish()
			return
		}
		defer release()
		// Time spent queueing for the resource is not the job's time: GitHub gives every job its own runner, so a
		// job-wide timeout-minutes must not run out while this job stands in line behind another run.
		in.deadline = in.deadline.Add(time.Since(waitStart))
	}
	// step environment and the other interpolated fields
	stepEnv, err := interpEnv(st.Env, ec)
	if extra := r.o.Config.Override(r.file, in.job.ID).StepEnv[st.Name]; len(extra) > 0 && err == nil {
		if stepEnv == nil {
			stepEnv = map[string]string{}
		}
		for k, v := range extra {
			stepEnv[k] = v
		}
	}
	if err != nil {
		stepFail(err.Error())
		finish()
		return
	}
	ec = in.exprCtx(status, stepEnv)
	coe := false
	if st.ContinueOnError != "" {
		v, err := Interpolate(st.ContinueOnError, ec)
		coe = err == nil && strings.TrimSpace(v) == "true"
	}
	runCtx := ctx
	if ctx.Err() != nil {
		runCtx = context.WithoutCancel(ctx) // an always()/cancelled() step still runs
	}
	timeout := localDeadline(st.TimeoutMinutes)
	desc := localDeadlineDescription(st.TimeoutMinutes, "step")
	if r.o.stepTimeoutOverride > 0 {
		timeout, desc = r.o.stepTimeoutOverride, r.o.stepTimeoutOverride.String()+" (step limit)"
	}
	// the job timeout is one deadline for the whole job; a step gets the smaller of its own limit and what is left
	if rem := time.Until(in.deadline); rem <= 0 {
		if in.status == "success" {
			stepFail("timed out after " + in.deadlineDesc)
			finish()
			return
		}
		// a cleanup step (always(), failure()) still runs after the deadline, bounded by its own limit
	} else if rem < timeout {
		timeout, desc = rem, in.deadlineDesc
	}
	stepCtx, cancel := context.WithTimeout(runCtx, timeout)
	defer cancel()

	logDir := filepath.Join(r.o.StateDir, "logs", in.key)
	_ = os.MkdirAll(logDir, 0o750)
	sr.LogFile = filepath.Join(logDir, fmt.Sprintf("%02d-%s.log", n, slug(name)))
	lf, ferr := os.Create(sr.LogFile)
	if ferr != nil {
		stepFail(ferr.Error())
		finish()
		return
	}
	var lfMu sync.Mutex
	emit := func(line string) {
		if rest, ok := strings.CutPrefix(line, "::add-mask::"); ok {
			r.masks.add(rest)
			return
		}
		line = r.mask(line)
		lfMu.Lock()
		_, _ = fmt.Fprintln(lf, line)
		lfMu.Unlock()
	}
	lw := &lineWriter{emit: emit}

	// special files, truncated for every step
	files := map[string]string{}
	for _, f := range []string{"GITHUB_OUTPUT", "GITHUB_ENV", "GITHUB_PATH", "GITHUB_STEP_SUMMARY"} {
		p := filepath.Join(in.tmpDir, f)
		_ = os.WriteFile(p, nil, 0o600)
		files[f] = p
	}
	env := in.processEnv(stepEnv, files)

	var outputs map[string]string
	var runErr error
	var watch *stepWatch
	if line := r.o.Config.Override(r.file, in.job.ID).StepWatch[st.Name]; line != "" {
		watch = in.startStepWatch(runCtx, line, n, env, func(m string) { emit("[ci] " + m) })
	}
	if st.Uses != "" {
		with, werr := interpEnv(st.With, ec)
		if werr != nil {
			runErr = fmt.Errorf("with: %w", werr)
		} else {
			se := &shimEnv{With: with, Workdir: in.workdir, StateDir: r.o.StateDir, TmpDir: in.tmpDir, RunnerOS: in.runnerOS,
				Env: env.items, GitHub: in.r.githubCtx(in.job.ID), Logf: func(f string, a ...any) { emit(fmt.Sprintf(f, a...)) }}
			outputs, runErr = shims[shimName(st.Uses)](stepCtx, se)
		}
	} else {
		runErr = in.runScript(stepCtx, st, ec, n, env, lw)
	}
	lw.Flush()
	if seen := watch.stop(); len(seen) > 0 {
		for _, l := range seen {
			emit("[ci] watcher: " + l)
		}
		if runErr == nil {
			runErr = fmt.Errorf("the step watcher saw %d problem(s), first: %s", len(seen), seen[0])
		}
	}
	_ = lf.Close()
	// special files
	if perr := in.applyFiles(files, st, &outputs, emit); perr != nil && runErr == nil {
		runErr = perr
	}
	if st.ID != "" {
		o := map[string]any{}
		for k, v := range outputs {
			o[k] = v
		}
		in.steps[st.ID] = map[string]any{"outputs": o}
	}
	switch {
	case stepCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil:
		sr.Err = "timed out after " + desc
		sr.Outcome, sr.Conclusion = "failure", "failure"
	case runErr == nil:
		sr.Outcome, sr.Conclusion = "success", "success"
	case ctx.Err() != nil:
		sr.Err = r.mask(runErr.Error())
		sr.Outcome, sr.Conclusion = "cancelled", "cancelled"
		in.status = "cancelled"
	default:
		sr.Err = r.mask(runErr.Error())
		sr.Outcome, sr.Conclusion = "failure", "failure"
	}
	if sr.Outcome == "failure" {
		if coe {
			sr.Conclusion = "success"
		} else {
			in.status = "failure"
		}
	}
	if sr.Err != "" {
		// Preserve the command's actionable final line. For an empty log, retain
		// the runner error (it is also recorded in StepResult.Err).
		if info, err := os.Stat(sr.LogFile); err == nil && info.Size() == 0 {
			if f, err := os.OpenFile(sr.LogFile, os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
				_, _ = fmt.Fprintln(f, "[ci] "+sr.Err)
				_ = f.Close()
			}
		}
	}
	finish()
}

func (in *instance) processEnv(stepEnv map[string]string, files map[string]string) *envList {
	r := in.r
	g := r.o.GitHub
	e := newEnvList(r.o.Env)
	str := func(k string) string {
		if v, ok := g[k]; ok && v != nil {
			return fmt.Sprint(v)
		}
		return ""
	}
	kv := [][2]string{
		{"CI", "true"}, {"GITHUB_ACTIONS", "true"}, {"GITHUB_WORKSPACE", in.workdir}, {"LOCAL_CI_RUNNER", "true"},
		{"GITHUB_REF", str("ref")}, {"GITHUB_REF_NAME", str("ref_name")}, {"GITHUB_SHA", str("sha")},
		{"GITHUB_EVENT_NAME", str("event_name")}, {"GITHUB_BASE_REF", str("base_ref")}, {"GITHUB_HEAD_REF", str("head_ref")},
		{"GITHUB_RUN_ID", str("run_id")}, {"GITHUB_RUN_NUMBER", str("run_number")}, {"GITHUB_RUN_ATTEMPT", str("run_attempt")},
		{"GITHUB_REPOSITORY", str("repository")}, {"GITHUB_WORKFLOW", r.wf.Name}, {"GITHUB_ACTOR", str("actor")},
		{"GITHUB_JOB", in.job.ID}, {"RUNNER_OS", in.runnerOS}, {"RUNNER_TEMP", filepath.Join(in.tmpDir, "temp")},
		{"RUNNER_ARCH", "X64"},
	}
	for _, p := range kv {
		e.set(p[0], p[1])
	}
	for _, m := range []map[string]string{in.wfEnv, in.jobEnv, in.ghEnv, stepEnv} {
		for k, v := range m {
			e.set(k, v)
		}
	}
	if len(in.pathAdd) > 0 {
		cur, _ := e.get("PATH")
		parts := append(append([]string{}, in.pathAdd...), cur)
		e.set("PATH", strings.Join(parts, string(os.PathListSeparator)))
	}
	for k, v := range files {
		e.set(k, v)
	}
	// never a token (NoTokenPlaceholder, which StepEnv sets, is not one: it only keeps gh from using the owner's login)
	var items []string
	for _, kv := range e.items {
		if k, v, ok := splitKV(kv); ok && v != NoTokenPlaceholder && (strings.EqualFold(k, "GITHUB_TOKEN") || strings.EqualFold(k, "GH_TOKEN")) {
			continue
		}
		items = append(items, kv)
	}
	e.items = items
	return e
}

// applyFiles reads the special files after a step.
func (in *instance) applyFiles(files map[string]string, st *Step, outputs *map[string]string, emit func(string)) error {
	var firstErr error
	note := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if data, err := os.ReadFile(files["GITHUB_OUTPUT"]); err == nil && len(data) > 0 {
		pairs, perr := parseCommandFile(string(data))
		note(wrapFile("GITHUB_OUTPUT", perr))
		if *outputs == nil {
			*outputs = map[string]string{}
		}
		for _, p := range pairs {
			(*outputs)[p.Key] = p.Value
		}
	}
	if data, err := os.ReadFile(files["GITHUB_ENV"]); err == nil && len(data) > 0 {
		pairs, perr := parseCommandFile(string(data))
		note(wrapFile("GITHUB_ENV", perr))
		for _, p := range pairs {
			in.ghEnv[p.Key] = p.Value
		}
	}
	if data, err := os.ReadFile(files["GITHUB_PATH"]); err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				in.pathAdd = append([]string{l}, in.pathAdd...)
			}
		}
	}
	if data, err := os.ReadFile(files["GITHUB_STEP_SUMMARY"]); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		in.r.sumMu.Lock()
		defer in.r.sumMu.Unlock()
		f, err := os.OpenFile(filepath.Join(in.r.o.StateDir, "summary.md"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			note(err)
		} else {
			if !in.summed {
				_, _ = fmt.Fprintf(f, "## %s\n\n", in.label)
				in.summed = true
			}
			text := in.r.mask(string(data))
			if !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			_, _ = fmt.Fprintln(f, text)
			if cerr := f.Close(); cerr != nil {
				note(cerr)
			}
		}
	}
	return firstErr
}

func wrapFile(name string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("unable to process %s: %w", name, err)
}

// runScript interpolates and runs a `run:` step.
func (in *instance) runScript(ctx context.Context, st *Step, ec *ExprContext, n int, env *envList, lw *lineWriter) error {
	r := in.r
	script, err := Interpolate(st.Run, ec)
	if err != nil {
		return fmt.Errorf("run: %w", err)
	}
	shell := firstNonEmpty(st.Shell, in.job.Defaults.Shell, r.wf.Defaults.Shell, in.defaultShell())
	wdRaw := firstNonEmpty(st.WorkingDirectory, in.job.Defaults.WorkingDirectory, r.wf.Defaults.WorkingDirectory)
	wd, err := Interpolate(wdRaw, ec)
	if err != nil {
		return fmt.Errorf("working-directory: %w", err)
	}
	dir := in.workdir
	if wd != "" {
		dir = wd
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(in.workdir, filepath.FromSlash(wd))
		}
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return fmt.Errorf("working-directory %s does not exist", dir)
	}
	in.addDesktopExclusiveEnv(st, shell, env)
	if ds, ok := r.o.Config.Override(r.file, in.job.ID).StepDocker[st.Name]; ok {
		if shell != "bash" && shell != "sh" {
			return fmt.Errorf("step-docker: a %s step cannot run in a Linux container", shell)
		}
		return in.runScriptInDocker(ctx, ds, script, dir, env, n, lw)
	}
	marker := ""
	// Bash runs the file named by BASH_ENV before the script's first line. That is the change's own code, so such a
	// step is never repeated.
	if startup, _ := env.get("BASH_ENV"); shell == "bash" && startup == "" {
		if marker = newBeganMarker(in.tmpDir, n); marker != "" {
			script = beganPrefix(marker) + script
		}
	}
	sc, err := writeScript(shell, script, in.tmpDir, fmt.Sprintf("step-%02d", n))
	if err != nil {
		return err
	}
	var werr error
	for attempt := 1; ; attempt++ {
		cmd := exec.Command(sc.Path, sc.Args...) //nolint:gosec // running the workflow command is the point of the runner
		if r.o.stepCmdHook != nil {
			r.o.stepCmdHook(st.Name, attempt, cmd)
		}
		winhide.Hide(cmd)
		cmd.Dir = dir
		cmd.Env = env.items
		cmd.Stdout, cmd.Stderr = lw, lw
		cmd.WaitDelay = 3 * time.Second
		if r.o.waitDelayOverride > 0 {
			cmd.WaitDelay = r.o.waitDelayOverride
		}
		var started bool
		started, werr = runTree(ctx, cmd, sc.RawLine)
		if !started {
			return fmt.Errorf("cannot start %s: %w", shell, werr)
		}
		if werr == nil || ctx.Err() != nil || lw.Wrote() || !neverBegan(marker) {
			break
		}
		if attempt == 2 {
			return fmt.Errorf("%s ended twice before the step's script began (%w): a fault of this PC, not of the change", shell, werr)
		}
		_, _ = fmt.Fprintf(lw, "[ci] %s ended before the step's script began (%v): a fault of this PC, not of the change. Starting it once more\n", shell, werr)
		lw.ForgetWrites()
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

// notBegan is what the marker file of a step holds until the step's script runs.
const notBegan = "not begun"

// newBeganMarker writes the marker file of a step, under a name the step cannot guess. It returns "" when that
// fails: then nothing can be proven, so the step is never repeated.
func newBeganMarker(dir string, n int) string {
	f, err := os.CreateTemp(dir, fmt.Sprintf("step-%02d-*.began", n))
	if err != nil {
		return ""
	}
	_, werr := f.WriteString(notBegan)
	if cerr := f.Close(); werr != nil || cerr != nil {
		return ""
	}
	return f.Name()
}

// beganPrefix is put in front of a bash step's script, on its first line so that line numbers in messages stay
// right. It empties the marker file as the very first thing the script does. If that fails, bash says so, and a
// step with output is never repeated.
func beganPrefix(marker string) string {
	return "true > '" + strings.ReplaceAll(filepath.ToSlash(marker), "'", `'\''`) + "' || true; "
}

// neverBegan is true only when the marker is still untouched. A missing or unreadable marker counts as begun: the
// script may have cleaned its temp folder.
func neverBegan(marker string) bool {
	if marker == "" {
		return false
	}
	b, err := os.ReadFile(marker) //nolint:gosec // the runner made this file itself, in its own temp folder
	return err == nil && string(b) == notBegan
}

func (in *instance) addDesktopExclusiveEnv(st *Step, shell string, env *envList) {
	key := in.r.o.ExclusiveCommandEnv
	if key == "" {
		return
	}
	if _, docker := in.r.o.Config.Override(in.r.file, in.job.ID).StepDocker[st.Name]; docker {
		items := env.items[:0]
		for _, kv := range env.items {
			k, _, _ := splitKV(kv)
			if !sameKey(k, key) {
				items = append(items, kv)
			}
		}
		env.items = items
		return
	}
	if len(in.r.o.EngineCommand) > 0 {
		env.set(key, desktopExclusiveCommand(in.r.o.EngineCommand, in.r.o.LockDir, shell))
	}
}

// The consumer reads shell words without expansion. Single quotes preserve Windows paths,
// spaces and dollar signs in Git Bash; PowerShell's literal quote escape is different.
func desktopExclusiveCommand(engine []string, lockDir, shell string) string {
	args := append(append([]string{}, engine...), "exclusive", "desktop-first-instance")
	if lockDir != "" {
		args = append(args, "--state", filepath.Dir(lockDir))
	}
	args = append(args, "--")
	for i, arg := range args {
		if shell == "pwsh" || shell == "powershell" {
			args[i] = "'" + strings.ReplaceAll(arg, "'", "''") + "'"
		} else {
			args[i] = "'" + strings.ReplaceAll(arg, "'", "'\"'\"'") + "'"
		}
	}
	return strings.Join(args, " ")
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// ---------------------------------------------------------------- dry run

func (r *runState) plan(levels [][]string, only map[string]bool, res *RunResult) {
	r.logf("plan for %s (%s)", r.wf.Name, r.wf.File)
	for li, level := range levels {
		for _, id := range level {
			if len(only) > 0 && !only[id] {
				continue
			}
			job := r.wf.JobByID(id)
			combos := r.comboList(job)
			keys, labels := r.instanceKeys(job, combos)
			for i, combo := range combos {
				jr := &JobResult{Key: keys[i], ID: id, Label: labels[i], Status: "planned"}
				if len(combo) > 0 {
					jr.Matrix = combo
				}
				vars := r.baseVars(job, combo)
				ec := &ExprContext{Vars: vars, Workdir: r.o.Workdir}
				runsOn, err := Interpolate(job.RunsOn, ec)
				if err != nil {
					runsOn = job.RunsOn
				}
				mode, _ := r.o.Config.Resolve(runsOn)
				if ov := r.o.Config.Override(r.file, id); ov.Skip != "" {
					mode = "skip: " + ov.Skip
					jr.Status, jr.Reason = "not_run_locally", ov.Skip
				} else if mode == "skip" {
					jr.Status, jr.Reason = "not_run_locally", "runs-on "+runsOn+" is skipped"
				}
				needs := ""
				if len(job.Needs) > 0 {
					needs = " needs " + strings.Join(job.Needs, ",")
				}
				r.logf("level %d job %s: %s runs-on %s (%s)%s", li, id, labels[i], runsOn, mode, needs)
				for si, st := range job.Steps {
					name, err := Interpolate(st.Name, ec)
					if err != nil || name == "" {
						name = st.Name
					}
					kind := ""
					switch {
					case st.Uses != "":
						kind = "uses " + shimName(st.Uses)
						name = firstNonEmpty(name, shimName(st.Uses))
					default:
						sh := firstNonEmpty(st.Shell, job.Defaults.Shell, r.wf.Defaults.Shell, map[bool]string{true: "pwsh", false: "bash"}[runnerOSFor(runsOn) == "Windows"])
						kind = "run " + sh
						name = firstNonEmpty(name, "Run "+firstLine(st.Run))
					}
					r.logf("    step %d: %s [%s]", si+1, name, kind)
					jr.Steps = append(jr.Steps, StepResult{Index: si + 1, ID: st.ID, Name: name + " [" + kind + "]"})
				}
				res.Jobs = append(res.Jobs, jr)
			}
		}
	}
}

func (r *runState) changeHold(active, held int) {
	r.holdMu.Lock()
	defer r.holdMu.Unlock()
	r.active += active
	r.held += held
	if r.o.HeldMarker == "" {
		return
	}
	if r.held > 0 && r.held == r.active {
		_ = os.WriteFile(r.o.HeldMarker, nil, 0600)
	} else {
		_ = os.Remove(r.o.HeldMarker)
	}
}

func (in *instance) waitWhileHeld(ctx context.Context) bool {
	o := in.r.o
	if o.HoldFile == "" {
		return ctx.Err() == nil
	}
	waiting := false
	defer func() {
		if waiting {
			in.r.changeHold(0, -1)
		}
	}()
	delay := o.HoldPoll
	if delay <= 0 {
		delay = time.Second
	}
	for {
		b, err := os.ReadFile(o.HoldFile)
		var p Pause
		if err != nil || json.Unmarshal(b, &p) != nil || !p.HoldRunning {
			return ctx.Err() == nil
		}
		if !waiting {
			in.r.changeHold(0, 1)
			waiting = true
		} else {
			in.r.changeHold(0, 0)
		}
		t := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			t.Stop()
			return false
		case <-t.C:
		}
	}
}
