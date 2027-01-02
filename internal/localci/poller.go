package localci

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Defaults of the poller.
const (
	DefaultPollInterval = 30 * time.Second
	DefaultQuietPeriod  = 60 * time.Second
)

// Poller watches a repository through the Host and puts run requests in the Queue:
//
//   - a pull request into a tracked base branch with a head commit not seen before gets a pr request;
//   - a tracked branch whose tip moved gets a push request once it has stayed the same for the quiet period
//     (a series of pushes in a row becomes one run), if the workflow runs on push for that branch;
//   - every schedule entry gets a schedule request when it falls due. The entries come from the schedule map of
//     .github/local-ci.yml on the schedule branch, and for a configured workflow that the map does not name,
//     from its on.schedule. Both are read from the schedule branch only, in UTC. The time of the last firing
//     of each entry is kept in StatePath, so a restart neither fires an entry twice nor makes up for a long
//     absence with more than one run.
//
// The first look at a pull request or a branch (the start of the process) enqueues it only when Ran says no
// result is recorded for that head commit: that is the catch-up of what happened while the agent was off,
// newest pull request first.
type Poller struct {
	Host  Host
	Queue *Queue
	Repo  string // "owner/name"

	// PRWorkflows maps a base branch to the workflow that gates pull requests into it; its keys are the base
	// branches that are watched. PushWorkflows does the same for pushes (nil means PRWorkflows).
	PRWorkflows   map[string]string
	PushWorkflows map[string][]string
	// ScheduleWorkflows are the workflow files whose on.schedule entries run here, unless the schedule setting
	// names them. ScheduleBranch is where the setting and the files are read from (the default branch). Nothing
	// is scheduled when it is empty.
	ScheduleWorkflows []string
	ScheduleBranch    string
	// Labels go on every request the poller enqueues.
	Labels []string

	Interval time.Duration // between two looks, default 30 s
	Quiet    time.Duration // a push waits this long after the last change, default 60 s
	// Ran says whether a result is already recorded for the request (same kind, number or branch, commit and
	// workflow). nil means nothing ran before.
	Ran func(Request) bool
	// TextStale says whether the last result of the pull request request failed on a text that has since been edited.
	// nil means an edit starts nothing.
	TextStale func(Request) bool
	// StatePath keeps the firing times of schedule entries between runs; empty keeps them in memory only.
	StatePath string
	Now       func() time.Time
	Log       io.Writer

	mu        sync.Mutex
	started   bool
	prETag    string
	open      map[int]bool // pull requests seen open at the last full list
	closed    map[int]bool // pull requests this poller saw open and then gone from the list
	prSeen    map[int]string
	openReqs  []Request       // the gated pull requests of the last full list, with their text
	textAsked map[string]bool // number, commit and text already queued again, so one edit starts one run
	tipETag   map[string]string
	tipSeen   map[string]string // branch -> sha handled
	pending   map[string]pendingPush
	wfCache   map[string]scheduleCache
	fired     map[string]time.Time
	firedLoad bool
	lastErr   map[string]string
	pushNoted map[string]bool
	schedETag string
	schedTip  string
	setting   settingCache
	noSetting string // the commit at which a poll got 404 for local-ci.yml once
}

// settingCache is the schedule map of local-ci.yml at one commit.
type settingCache struct {
	sha   string
	crons map[string][]*Cron
	err   error
}

type pendingPush struct {
	sha   string
	since time.Time
}

type scheduleCache struct {
	sha   string
	crons []*Cron
	err   error
}

func (p *Poller) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Poller) interval() time.Duration {
	if p.Interval > 0 {
		return p.Interval
	}
	return DefaultPollInterval
}

func (p *Poller) quiet() time.Duration {
	if p.Quiet > 0 {
		return p.Quiet
	}
	return DefaultQuietPeriod
}

func (p *Poller) logf(format string, a ...any) {
	if p.Log != nil {
		_, _ = fmt.Fprintf(p.Log, "%s %s\n", p.now().Format("15:04:05"), fmt.Sprintf(format, a...))
	}
}

func (p *Poller) pushWorkflows() map[string][]string {
	if p.PushWorkflows != nil {
		return p.PushWorkflows
	}
	out := make(map[string][]string, len(p.PRWorkflows))
	for b, wf := range p.PRWorkflows {
		out[b] = []string{wf}
	}
	return out
}

// Run polls until ctx ends: once at once, then every Interval. A failing look is logged and tried again at the
// next interval (the network may be down); the loop only ends with the context.
func (p *Poller) Run(ctx context.Context) {
	for {
		if err := p.Poll(ctx); err != nil && ctx.Err() == nil {
			p.logf("poll: %v", err)
		}
		t := time.NewTimer(p.interval())
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// Poll makes one look at the host and enqueues what is new. The error joins the problems of the single parts
// (one part failing does not stop the others); a repeated identical problem is logged once.
func (p *Poller) Poll(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started {
		p.started = true
		p.open, p.closed, p.prSeen = map[int]bool{}, map[int]bool{}, map[int]string{}
		p.textAsked = map[string]bool{}
		p.tipETag, p.tipSeen, p.pending = map[string]string{}, map[string]string{}, map[string]pendingPush{}
		p.wfCache, p.fired, p.lastErr, p.pushNoted = map[string]scheduleCache{}, map[string]time.Time{}, map[string]string{}, map[string]bool{}
	}
	var errs []error
	for _, step := range []struct {
		name string
		do   func(context.Context) error
	}{{"pull requests", p.pollPRs}, {"edited pull request text", p.pollText}, {"finished pull requests", p.yieldFinished}, {"pushes", p.pollPushes}, {"schedule", p.pollSchedule}} {
		if err := step.do(ctx); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			errs = append(errs, fmt.Errorf("%s: %w", step.name, err))
		}
	}
	return p.dedupeErrors(errs)
}

func (p *Poller) dedupeErrors(errs []error) error {
	var out []error
	cur := map[string]string{}
	for _, e := range errs {
		k := strings.SplitN(e.Error(), ":", 2)[0]
		cur[k] = e.Error()
		if p.lastErr[k] != e.Error() {
			out = append(out, e)
		}
	}
	p.lastErr = cur
	return errors.Join(out...)
}

func (p *Poller) enqueue(r Request) {
	r.Repo, r.Labels = p.Repo, p.Labels
	got, added, err := p.Queue.Enqueue(r)
	switch {
	case err != nil:
		p.logf("cannot queue %s: %v", r.Label(), err)
	case added:
		p.logf("queued %s at %s as %s", r.Label(), shortSHA(r.SHA), got.ID)
	}
}

func (p *Poller) pollPRs(ctx context.Context) error {
	if len(p.PRWorkflows) == 0 {
		return nil
	}
	list, err := p.Host.OpenPullRequests(ctx, p.Repo, p.prETag)
	if err != nil {
		return err
	}
	if list.NotModified {
		return nil
	}
	p.prETag = list.ETag
	prs := append([]PullRequest(nil), list.PRs...)
	sort.Slice(prs, func(i, j int) bool { return prs[i].Number > prs[j].Number }) // newest (highest number) first
	now, listed := map[int]bool{}, map[int]bool{}
	p.openReqs = p.openReqs[:0]
	for _, pr := range prs {
		if pr.State != "" && !strings.EqualFold(pr.State, "OPEN") {
			continue
		}
		listed[pr.Number] = true
		wf := p.PRWorkflows[pr.BaseRef]
		if wf == "" {
			continue
		}
		now[pr.Number] = true
		delete(p.closed, pr.Number)
		req := Request{Kind: KindPR, Repo: p.Repo, Ref: pr.HeadRef, Base: pr.BaseRef, Number: pr.Number, SHA: pr.HeadSHA, Workflow: wf, PRTitle: pr.Title, PRBody: pr.Body, PRLabels: pr.Labels}
		p.openReqs = append(p.openReqs, req)
		seen, known := p.prSeen[pr.Number]
		if known && seen == pr.HeadSHA+"@"+pr.BaseRef {
			continue
		}
		p.prSeen[pr.Number] = pr.HeadSHA + "@" + pr.BaseRef
		if !known && p.Ran != nil && p.Ran(req) {
			continue // the catch-up has nothing to do for this one
		}
		p.enqueue(req)
	}
	// a pull request that is no longer open: a waiting request is of no use, but a run already
	// started is left to finish so the comparison with GitHub still gets its result, unless other work waits
	// for the machine (yieldFinished)
	for n := range p.open {
		if now[n] {
			continue
		}
		delete(p.prSeen, n)
		p.cancelPR(n)
		if !listed[n] { // still open when it only moved to a base without a local gate
			p.closed[n] = true
		}
	}
	p.open = now
	return nil
}

// pollText queues a commit again when its run failed on the pull request text and the text was edited since, as a
// person re-runs the failed job on GitHub (BL-1370). It looks at every poll, also when the list did not change: the
// edit often arrives while the run that read the old text is still going, and then the queue does not take a second one.
func (p *Poller) pollText(context.Context) error {
	if p.TextStale == nil {
		return nil
	}
	for _, r := range p.openReqs {
		key := fmt.Sprintf("%d@%s@%s", r.Number, r.SHA, prTextHash(r.PRTitle, r.PRBody, r.PRLabels))
		if p.textAsked[key] || !p.TextStale(r) {
			continue
		}
		r.Repo, r.Labels, r.NewText = p.Repo, p.Labels, true
		got, added, err := p.Queue.Enqueue(r)
		if err != nil {
			return err
		}
		if added { // not while the older run is still queued or running: look again at the next poll
			p.textAsked[key] = true
			p.logf("queued %s again as %s: its text was edited after the run failed on it", r.Label(), got.ID)
		}
	}
	return nil
}

// yieldAfter is how long a request must have waited before a run of a finished pull request makes room for it.
// A free slot takes a request within seconds, so a longer wait means that the machine is full.
const yieldAfter = 2 * time.Minute

// keepFor is how long the run of a finished pull request may go on before it makes room for waiting work. A merge is the
// usual way a pull request closes, and its result is what the comparison with GitHub counts, so a merge does not cancel a
// run; only one that is past the slowest full run seen (72 minutes, BL-1370) stops. It counts from the start of the run
// and not from the request: a newer push replaces the waiting one, so its wait may never get long.
const keepFor = 90 * time.Minute

// yieldFinished stops the run of a pull request that is no longer open when a request of something still wanted
// has waited long enough (BL-1270). It runs at every look, not only when the list of pull requests changed: the work that
// waits may arrive long after the pull request was merged. It stops one run at a time and looks again only when
// that one is gone. A run a person asked for again is never stopped.
func (p *Poller) yieldFinished(context.Context) error {
	if len(p.closed) == 0 {
		return nil
	}
	rs, err := p.Queue.List()
	if err != nil {
		return err
	}
	now := p.now()
	busy, full := map[string]bool{}, false
	for _, r := range rs {
		if r.State == StateRunning {
			busy[r.Key()] = true
			// a full run that can itself be stopped below does not hold a waiting one back
			full = full || r.Full() && (r.Kind != KindPR || !p.closed[r.Number] || r.Rerun)
		}
	}
	var waiting, urgent *Request
	var stoppable []*Request // runs of finished pull requests, in no order
	for i := range rs {
		r := &rs[i]
		finished := r.Kind == KindPR && r.Repo == p.Repo && p.closed[r.Number]
		switch {
		case r.State == StateRunning && finished && !r.Rerun:
			if _, _, asked := p.Queue.CancelRequested(r.ID); asked {
				return nil // one is already stopping
			}
			stoppable = append(stoppable, r)
		case r.State == StateQueued && !finished && !busy[r.Key()] && (!full || !r.Full()) && now.Sub(later(r.EnqueuedAt, r.DeferUntil)) >= yieldAfter:
			// a request behind a run of the same key or behind a full run, or one that was put off, could not take the free slot yet
			if r.Rerun {
				if urgent == nil {
					urgent = r
				}
			} else if waiting == nil || waiting.Kind != KindPR && r.Kind == KindPR {
				waiting = r
			}
		}
	}
	least := keepFor // how long a run must have had
	if urgent != nil {
		waiting, least = urgent, 0 // a person asked for this one, so it does not wait for the old result
	}
	if waiting == nil {
		return nil
	}
	// A waiting full run can only take the place of the full run it waits for, when there is one.
	onlyFull := waiting.Full() && slices.ContainsFunc(stoppable, func(r *Request) bool { return r.Full() })
	var victim *Request
	for _, r := range stoppable {
		if now.Sub(r.ClaimedAt) < least || onlyFull && !r.Full() {
			continue
		}
		if victim == nil || r.ClaimedAt.After(victim.ClaimedAt) {
			victim = r // the one that started last has the least to lose
		}
	}
	if victim == nil {
		return nil
	}
	reason := "the pull request is no longer open and " + waiting.Label() + " is waiting"
	if _, err := p.Queue.Cancel(victim.ID, reason); err != nil {
		return err
	}
	p.logf("stopping %s: %s", victim.Label(), reason)
	return nil
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (p *Poller) cancelPR(n int) {
	rs, err := p.Queue.List()
	if err != nil {
		return
	}
	for _, r := range rs {
		if r.State == StateQueued && r.Kind == KindPR && r.Number == n && r.Repo == p.Repo {
			if _, err := p.Queue.Cancel(r.ID, "the pull request is no longer open"); err == nil {
				p.logf("cancelled %s: the pull request is no longer open", r.Label())
			}
		}
	}
}

func (p *Poller) pollPushes(ctx context.Context) error {
	branches := make([]string, 0, len(p.pushWorkflows()))
	for b := range p.pushWorkflows() {
		branches = append(branches, b)
	}
	sort.Strings(branches)
	var errs []error
	for _, b := range branches {
		wfs := p.pushWorkflows()[b]
		info, err := p.Host.BranchTip(ctx, p.Repo, b, p.tipETag[b])
		if err != nil {
			errs = append(errs, fmt.Errorf("branch %s: %w", b, err))
			continue
		}
		if !info.NotModified {
			p.tipETag[b] = info.ETag
			tip, seen := info.SHA, p.tipSeen[b]
			switch {
			case seen == "":
				// first look at this branch since the start: enqueue at once unless a result exists
				p.tipSeen[b] = tip
				delete(p.pending, b)
				for _, wf := range wfs {
					p.maybePush(ctx, b, wf, tip, true)
				}
			case tip != seen:
				if pe, ok := p.pending[b]; !ok || pe.sha != tip {
					p.pending[b] = pendingPush{sha: tip, since: p.now()}
					p.logf("push to %s: now %s, waiting %s for more", b, shortSHA(tip), p.quiet())
				}
			default:
				delete(p.pending, b) // moved and moved back
			}
		}
		if pe, ok := p.pending[b]; ok && p.now().Sub(pe.since) >= p.quiet() {
			delete(p.pending, b)
			p.tipSeen[b] = pe.sha
			for _, wf := range wfs {
				p.maybePush(ctx, b, wf, pe.sha, false)
			}
		}
	}
	return errors.Join(errs...)
}

// maybePush queues the push run of a branch tip when the workflow runs on push for that branch.
func (p *Poller) maybePush(ctx context.Context, branch, wf, sha string, catchUp bool) {
	req := Request{Kind: KindPush, Repo: p.Repo, Ref: branch, SHA: sha, Workflow: wf}
	if catchUp && p.Ran != nil && p.Ran(req) {
		return
	}
	data, err := p.Host.FileAt(ctx, p.Repo, sha, ".github/workflows/"+wf)
	if err != nil {
		p.logf("push to %s: cannot read %s at %s: %v", branch, wf, shortSHA(sha), err)
		return
	}
	w, _, perr := ParseWorkflow(".github/workflows/"+wf, data)
	if perr != nil {
		p.logf("push to %s: %s: %v", branch, wf, perr)
		return
	}
	// The push map names this workflow for this branch, so a workflow without a push trigger (a gate that is
	// on: workflow_dispatch only since the cutover, BL-586d) is still run. Only a workflow that has a push
	// trigger can narrow it further with its own branches filter.
	trig, hasPush := w.On["push"]
	if !hasPush && !p.pushNoted[branch+wf] {
		p.pushNoted[branch+wf] = true
		p.logf("push to %s: %s has no push trigger; it is named for pushes to this branch, so it runs", branch, wf)
	}
	if hasPush && len(trig.Branches) > 0 {
		match := false
		for _, g := range trig.Branches {
			if matchGlob(g, branch) {
				match = true
			}
		}
		if !match {
			p.logf("push to %s: %s runs on push only for %s, nothing queued", branch, wf, strings.Join(trig.Branches, ", "))
			return
		}
	}
	if len(trig.Paths) > 0 && !p.pushNoted[branch+wf+"paths"] {
		p.pushNoted[branch+wf+"paths"] = true
		p.logf("push to %s: %s has a paths filter; it is not evaluated here, every push runs", branch, wf)
	}
	p.enqueue(req)
}

type pollerState struct {
	Fired map[string]time.Time `json:"fired"`
}

func (p *Poller) loadFired() {
	if p.firedLoad {
		return
	}
	p.firedLoad = true
	if p.StatePath == "" {
		return
	}
	b, err := os.ReadFile(p.StatePath)
	if err != nil {
		return
	}
	var st pollerState
	if json.Unmarshal(b, &st) == nil && st.Fired != nil {
		p.fired = st.Fired
	}
}

func (p *Poller) saveFired() {
	if p.StatePath == "" {
		return
	}
	if err := writeAtomic(p.StatePath, pollerState{Fired: p.fired}); err != nil {
		p.logf("cannot save %s: %v", p.StatePath, err)
	}
}

// ErrScheduleSetting marks a problem with the schedule setting of the repository (not with a workflow named to the poller).
var ErrScheduleSetting = errors.New("schedule setting")

// ScheduleEntry is one on.schedule entry of a workflow, with its next firing time.
type ScheduleEntry struct {
	Workflow string
	Cron     string
	Next     time.Time
}

// loadSetting reads the schedule map of local-ci.yml at a commit. known is false when what the commit holds could
// not be learned: a failed read, a broken file, or a first 404. What is learned is cached for the commit, so it is
// read and reported once; a failed read and a first 404 are not, so the next look tries again.
func (p *Poller) loadSetting(ctx context.Context, sha string, polling bool) (crons map[string][]*Cron, known bool, err error) {
	if p.setting.sha == sha {
		return p.setting.crons, p.setting.err == nil, p.setting.err
	}
	c := settingCache{sha: sha}
	data, ferr := p.Host.FileAt(ctx, p.Repo, sha, ".github/local-ci.yml")
	switch {
	// GitHub can answer 404 for a commit just pushed: only a later poll's second 404 means there is no file.
	case errors.Is(ferr, ErrNoFile) && p.noSetting != sha:
		if polling {
			p.noSetting = sha
			p.logf("no local-ci.yml found at %s; looking again before scheduling", shortSHA(sha))
		}
		return nil, false, nil
	case errors.Is(ferr, ErrNoFile):
	case ferr != nil:
		return nil, false, fmt.Errorf("%w at %s: %w", ErrScheduleSetting, shortSHA(sha), ferr)
	default:
		cfg, perr := ParseLocalConfig(data)
		if perr != nil {
			c.err = fmt.Errorf("%w at %s: %w", ErrScheduleSetting, shortSHA(sha), perr)
		} else {
			c.crons = cfg.Schedule
			p.reportNoWorkflow(ctx, sha, c.crons)
		}
	}
	p.setting = c
	return c.crons, c.err == nil, c.err
}

// reportNoWorkflow logs the entries of the setting that name no workflow of the commit.
func (p *Poller) reportNoWorkflow(ctx context.Context, sha string, crons map[string][]*Cron) {
	if len(crons) == 0 {
		return
	}
	files, err := p.Host.ListDir(ctx, p.Repo, sha, ".github/workflows")
	if err != nil {
		p.logf("schedule setting at %s: cannot list the workflows: %v", shortSHA(sha), err)
		return
	}
	for _, wf := range slices.Sorted(maps.Keys(crons)) {
		if !slices.Contains(files, wf) {
			p.logf("schedule setting at %s: there is no workflow %s", shortSHA(sha), wf)
		}
	}
}

// scheduled is what the schedule branch says at one commit: files are in a fixed order, each once.
type scheduled struct {
	tip     string
	unknown bool // the setting could not be learned: nothing fires and nothing is forgotten
	files   []string
	entries map[string][]*Cron
}

// loadSchedules reads the cron entries at the schedule branch tip: those of the schedule setting, and the
// on.schedule entries of every other schedule workflow. The results are cached for a tip commit. An entry that
// cannot be understood is an error (it is never skipped quietly); a bad on.schedule leaves the other entries in
// force. Only a failure to read the branch leaves tip empty.
func (p *Poller) loadSchedules(ctx context.Context, polling bool) (scheduled, error) {
	info, terr := p.Host.BranchTip(ctx, p.Repo, p.ScheduleBranch, p.schedETag)
	if terr != nil {
		return scheduled{}, terr
	}
	if info.NotModified && p.schedTip != "" {
		info.SHA = p.schedTip
	} else {
		p.schedETag, p.schedTip = info.ETag, info.SHA
	}
	out := scheduled{tip: info.SHA, entries: map[string][]*Cron{}}
	setting, known, serr := p.loadSetting(ctx, info.SHA, polling)
	out.unknown = !known
	errs := []error{serr}
	named := make([]string, 0, len(setting))
	for wf := range setting {
		named = append(named, wf)
	}
	sort.Strings(named)
	seen := map[string]bool{}
	for _, wf := range append(append([]string{}, p.ScheduleWorkflows...), named...) {
		if seen[wf] {
			continue
		}
		seen[wf] = true
		if crons, ok := setting[wf]; ok {
			out.files, out.entries[wf] = append(out.files, wf), crons
			continue
		}
		c, ok := p.wfCache[wf]
		if !ok || c.sha != info.SHA {
			c = scheduleCache{sha: info.SHA}
			data, ferr := p.Host.FileAt(ctx, p.Repo, info.SHA, ".github/workflows/"+wf)
			if ferr != nil {
				c.err = fmt.Errorf("%s: %w", wf, ferr)
			} else if c.crons, c.err = cronsOf(wf, data); c.err != nil {
				c.err = fmt.Errorf("%s: %w", wf, c.err)
			}
			p.wfCache[wf] = c
		}
		if c.err != nil {
			errs = append(errs, c.err)
			continue
		}
		out.files, out.entries[wf] = append(out.files, wf), c.crons
	}
	return out, errors.Join(errs...)
}

func cronsOf(file string, data []byte) ([]*Cron, error) {
	w, _, err := ParseWorkflow(".github/workflows/"+file, data)
	if err != nil {
		return nil, err
	}
	trig, ok := w.On["schedule"]
	if !ok || len(trig.Cron) == 0 {
		return nil, errors.New("has no on.schedule entry")
	}
	var out []*Cron
	for _, spec := range trig.Cron {
		c, err := ParseCron(spec)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// Schedules reads the schedule entries and when each is next due, for status output. A problem with the
// schedule setting matches ErrScheduleSetting.
func (p *Poller) Schedules(ctx context.Context) ([]ScheduleEntry, error) {
	if p.ScheduleBranch == "" {
		return nil, nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.wfCache == nil {
		p.wfCache = map[string]scheduleCache{}
	}
	sc, err := p.loadSchedules(ctx, false)
	var out []ScheduleEntry
	for _, wf := range sc.files {
		for _, c := range sc.entries[wf] {
			out = append(out, ScheduleEntry{Workflow: wf, Cron: c.Spec, Next: c.Next(p.now())})
		}
	}
	return out, err
}

func (p *Poller) pollSchedule(ctx context.Context) error {
	if p.ScheduleBranch == "" {
		return nil
	}
	sc, err := p.loadSchedules(ctx, true)
	if sc.tip == "" || sc.unknown {
		return err
	}
	p.loadFired()
	now := p.now().UTC()
	changed := false
	current := map[string]bool{}
	for _, wf := range sc.files {
		for _, c := range sc.entries[wf] {
			key := wf + "|" + c.Spec
			current[key] = true
			last, ok := p.fired[key]
			if !ok {
				p.fired[key] = now // first time seen: from now on, no catch-up of the past
				changed = true
				continue
			}
			due := c.LastBetween(last, now)
			if due.IsZero() {
				continue
			}
			p.fired[key] = due
			changed = true
			p.logf("schedule %s (%s) fell due at %s", wf, c.Spec, due.Format("2006-01-02 15:04 UTC"))
			p.enqueue(Request{Kind: KindSchedule, Ref: p.ScheduleBranch, SHA: sc.tip, Workflow: wf, Cron: c.Spec, Slot: due.UTC().Format("20060102T1504")})
		}
	}
	// A removed entry is forgotten, so that one added again later is new. Only after a complete read: an entry
	// that could not be read is not a removed one.
	if err == nil {
		for key := range p.fired {
			if !current[key] {
				delete(p.fired, key)
				changed = true
			}
		}
	}
	if changed {
		p.saveFired()
	}
	return err
}
