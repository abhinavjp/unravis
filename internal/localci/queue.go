package localci

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Request kinds and states of the run queue.
const (
	KindPR       = "pr"
	KindPush     = "push"
	KindSchedule = "schedule"

	StateQueued     = "queued"
	StateRunning    = "running"
	StateDone       = "done"
	StateCancelled  = "cancelled"
	StateSuperseded = "superseded"
)

// Claim order: pull request gates first, then runs for pushes, then scheduled ones (until one is overdue, see
// urgency.go). Lower runs first.
const (
	PriorityPR       = 1
	PriorityPush     = 2
	PrioritySchedule = 3
)

// PriorityFor is the priority a kind gets when the caller leaves it empty.
func PriorityFor(kind string) int {
	switch kind {
	case KindPR:
		return PriorityPR
	case KindPush:
		return PriorityPush
	default:
		return PrioritySchedule
	}
}

// Request is one asked-for run. It is one JSON file in the queue folder; the folder it sits in
// (queued, running or done) is the truth about where it is, State is repeated inside for readers.
type Request struct {
	PRTitle  string    `json:"prTitle,omitempty"`
	PRBody   string    `json:"prBody,omitempty"`
	PRLabels []PRLabel `json:"prLabels,omitempty"`
	ID       string    `json:"id"`
	Kind     string    `json:"kind"` // pr, push or schedule
	Repo     string    `json:"repo"`
	Ref      string    `json:"ref,omitempty"`  // head branch of a pull request, or the branch of a push or schedule
	Base     string    `json:"base,omitempty"` // base branch of a pull request
	Number   int       `json:"number,omitempty"`
	SHA      string    `json:"sha"` // head commit the request was made for
	Title    string    `json:"title,omitempty"`
	Covers   []Covered `json:"covers,omitempty"` // earlier push requests this run will cover
	Workflow string    `json:"workflow"`
	Priority int       `json:"priority"`
	// Cron is the schedule entry that fired, for kind schedule.
	Cron       string    `json:"cron,omitempty"`
	EnqueuedAt time.Time `json:"enqueuedAt"`
	State      string    `json:"state"`
	ClaimedBy  string    `json:"claimedBy,omitempty"`
	ClaimedAt  time.Time `json:"claimedAt,omitempty"`
	FinishedAt time.Time `json:"finishedAt,omitempty"`
	// Turn orders requests of the same priority by how urgent their work is (urgency.go): lower first. Worked out
	// on every read of the queue, never stored.
	Turn int `json:"-"`
	// Overdue is a scheduled run that waited long enough to go before the next pull request (urgency.go). Never stored.
	Overdue bool `json:"-"`
	// AlreadyFirst says MoveToTop changed nothing because the request was already first in line. Never stored.
	AlreadyFirst bool `json:"-"`
	Attempts     int  `json:"attempts,omitempty"`
	// Labels the claiming agent must all have; empty means any agent.
	Labels []string `json:"labels,omitempty"`
	// RunID and Conclusion are filled when the run ended.
	RunID      string `json:"runId,omitempty"`
	Conclusion string `json:"conclusion,omitempty"`
	Reason     string `json:"reason,omitempty"`
	// SupersededBy is the id of the request that replaced this one.
	SupersededBy string `json:"supersededBy,omitempty"`
	// Slot is the time slot of a scheduled run (the day it fired for), so the same commit asked for again on the
	// next day is a new claim on the other PCs.
	Slot string `json:"slot,omitempty"`
	// Rerun is set when a person asked for the run again: a finished claim of the same commit does not stop it.
	Rerun bool `json:"rerun,omitempty"`
	// NewText is set when the pull request text was edited after a run of this commit failed on it. Like Rerun it
	// passes a finished claim, but nobody is waiting for it, so it makes room for other work as any run does.
	NewText bool `json:"newText,omitempty"`
	// DeferUntil keeps a request that another PC holds in the queue until then; DeferNote says why, in plain words.
	DeferUntil time.Time `json:"deferUntil,omitzero"`
	DeferNote  string    `json:"deferNote,omitempty"`
}

// Covered identifies an earlier push whose gate will receive the result of the replacing run.
type Covered struct {
	ID     string `json:"id"`
	SHA    string `json:"sha"`
	Number int    `json:"number,omitempty"`
	Title  string `json:"title,omitempty"`
}

var (
	mergePRTitle  = regexp.MustCompile(`^Merge pull request #([0-9]+) from \S`)
	squashPRTitle = regexp.MustCompile(`\s+\(#([0-9]+)\)$`)
)

// PRNumberFromTitle recognizes the PR number in a GitHub merge or squash commit subject.
func PRNumberFromTitle(title string) int {
	title, _, _ = strings.Cut(title, "\n")
	title = strings.TrimSpace(title)
	for _, pattern := range []*regexp.Regexp{mergePRTitle, squashPRTitle} {
		if m := pattern.FindStringSubmatch(title); m != nil {
			n, err := strconv.Atoi(m[1])
			if err == nil {
				return n
			}
			break
		}
	}
	return 0
}

func commitTitle(message string) string {
	title, _, _ := strings.Cut(message, "\n")
	runes := []rune(strings.TrimSpace(title))
	return string(runes[:min(120, len(runes))])
}

// Key names what a request is about. A new head of the same key replaces the older request.
func (r Request) Key() string {
	switch r.Kind {
	case KindPR:
		return fmt.Sprintf("pr:%s:%d", r.Repo, r.Number)
	case KindPush:
		return fmt.Sprintf("push:%s:%s:%s", r.Repo, r.Ref, r.Workflow)
	default:
		return fmt.Sprintf("schedule:%s:%s:%s:%s", r.Repo, r.Ref, r.Workflow, r.Cron)
	}
}

// fullRunWorkflow is the workflow that runs every test on every platform. Its Windows test shards need most of a PC.
const fullRunWorkflow = "ci.yml"

// Full is true for a run of the full workflow. One PC runs one of these at a time: two at once made every shard up to
// three times slower, until shards that pass alone ran into their time limit (29 Dec, develop and master together).
func (r Request) Full() bool { return r.Workflow == fullRunWorkflow }

// Active is true while the request is queued or running.
func (r Request) Active() bool { return r.State == StateQueued || r.State == StateRunning }

// Label is a short text for consoles: "pr 278 into develop" and similar.
func (r Request) Label() string {
	switch r.Kind {
	case KindPR:
		return fmt.Sprintf("pr %d into %s", r.Number, r.Base)
	case KindPush:
		return "push " + r.Ref
	default:
		return fmt.Sprintf("schedule %s (%s)", r.Workflow, r.Cron)
	}
}

// ErrNotRunning is returned when a request is not in the running folder (finished, cancelled, taken back).
var ErrNotRunning = errors.New("the request is not running")

// ErrNoRequest is returned for an id the queue does not know.
var ErrNoRequest = errors.New("no such request")

// Queue is the on-disk run queue shared by the poller, the agents and the command line, in any number of
// processes. It uses no lock: a request is claimed by renaming its file from queued/ to running/, and a
// rename has exactly one winner. Content changes are a temp file renamed over the target.
type Queue struct {
	Dir string // <state dir>/queue
	Now func() time.Time
}

// QueueDir is the queue folder inside a state folder.
func QueueDir(stateDir string) string { return filepath.Join(stateDir, "queue") }

// OpenQueue creates the queue folders under dir.
func OpenQueue(dir string) (*Queue, error) {
	q := &Queue{Dir: dir}
	for _, s := range []string{"queued", "running", "done"} {
		if err := os.MkdirAll(filepath.Join(dir, s), 0o750); err != nil {
			return nil, err
		}
	}
	return q, nil
}

func (q *Queue) now() time.Time {
	if q.Now != nil {
		return q.Now()
	}
	return time.Now()
}

func (q *Queue) path(folder, id string) string { return filepath.Join(q.Dir, folder, id+".json") }

func (q *Queue) cancelMarker(id string) string { return filepath.Join(q.Dir, "running", id+".cancel") }

func validRequestID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// idSeq orders the ids made in one process within the same millisecond.
var idSeq atomic.Uint32

// newID is sortable by time: q-<yyyymmdd>-<hhmmss>-<millis>-<4 hex counter><2 random hex>. The counter keeps
// requests made in one process in the order they were made; the random part tells apart two processes.
func (q *Queue) newID(t time.Time) string {
	var b [1]byte
	_, _ = rand.Read(b[:])
	t = t.UTC()
	return fmt.Sprintf("q-%s-%03d-%04x%s", t.Format("20060102-150405"), t.Nanosecond()/1e6, idSeq.Add(1)&0xffff, hex.EncodeToString(b[:]))
}

// retryFS retries a file operation that failed because another process has the file open, which is how
// Windows reports a rename or open against a file that someone is reading. A missing file is final.
func retryFS(op func() error) error {
	delay := time.Millisecond
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := op()
		if err == nil || errors.Is(err, fs.ErrNotExist) || !transientFS(err) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(delay)
		if delay < 40*time.Millisecond {
			delay *= 2
		}
	}
}

func transientFS(err error) bool {
	if errors.Is(err, fs.ErrPermission) {
		return true
	}
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "used by another process") || strings.Contains(m, "sharing violation")
}

func (q *Queue) read(path string) (Request, error) {
	var b []byte
	if err := retryFS(func() (e error) { b, e = os.ReadFile(path); return e }); err != nil { //nolint:gosec // path inside the queue folder
		return Request{}, err
	}
	var r Request
	if err := json.Unmarshal(b, &r); err != nil {
		return Request{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	return r, nil
}

// writeAtomic writes r as path: a temp file in the same folder, renamed over the target.
func writeAtomic(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	var rb [4]byte
	_, _ = rand.Read(rb[:])
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+"."+hex.EncodeToString(rb[:])+".tmp")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	if err := retryFS(func() error { return os.Rename(tmp, path) }); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// folderOf reads the requests of one folder, skipping temp files and ones that vanished while listing.
func (q *Queue) folderOf(folder string) ([]Request, error) {
	return q.folderOfWith(folder, nil)
}

// folderOfWith is folderOf that can use the parsed-file cache (see readcache.go): seen, when not nil, gets the path of
// every request file the listing found, and those files are read through the cache.
func (q *Queue) folderOfWith(folder string, seen map[string]bool) ([]Request, error) {
	ents, err := os.ReadDir(filepath.Join(q.Dir, folder))
	if err != nil {
		return nil, err
	}
	var out []Request
	for _, e := range ents {
		n := e.Name()
		if e.IsDir() || strings.HasPrefix(n, ".") || !strings.HasSuffix(n, ".json") {
			continue
		}
		path := filepath.Join(q.Dir, folder, n)
		var r Request
		var err error
		if info, ierr := e.Info(); seen != nil && ierr == nil {
			seen[path] = true
			r, err = q.readCached(path, info)
		} else {
			r, err = q.read(path)
		}
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			continue // a half-written or foreign file is not a request
		}
		if folder != "done" {
			r.State = folder // the folder is the truth, the file may be a moment behind a rename
		} else if r.State == StateQueued || r.State == StateRunning || r.State == "" {
			r.State = StateCancelled
		}
		out = append(out, r)
	}
	if folder == StateQueued {
		q.setTurns(out)
	}
	return out, nil
}

// Depth counts the requests waiting and the ones running, without reading them.
func (q *Queue) Depth() (queued, running int) {
	count := func(folder string) int {
		ents, err := os.ReadDir(filepath.Join(q.Dir, folder))
		if err != nil {
			return 0
		}
		n := 0
		for _, e := range ents {
			if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") && strings.HasSuffix(e.Name(), ".json") {
				n++
			}
		}
		return n
	}
	return count("queued"), count("running")
}

// List returns every request: running first, then queued in claim order, then finished ones newest first.
func (q *Queue) List() ([]Request, error) {
	var all []Request
	for _, f := range []string{"running", "queued", "done"} {
		rs, err := q.folderOf(f)
		if err != nil {
			return nil, err
		}
		if f == "queued" {
			sortClaimOrder(rs)
		}
		if f == "done" {
			sort.SliceStable(rs, func(i, j int) bool { return rs[i].FinishedAt.After(rs[j].FinishedAt) })
		}
		all = append(all, rs...)
	}
	return all, nil
}

// claimPriority is Priority, but an overdue run stands with the pull requests; its Turn puts it before them.
func (r Request) claimPriority() int {
	if r.Overdue {
		return min(r.Priority, PriorityPR)
	}
	return r.Priority
}

func sortClaimOrder(rs []Request) {
	sort.SliceStable(rs, func(i, j int) bool {
		a, b := rs[i], rs[j]
		if x, y := a.claimPriority(), b.claimPriority(); x != y {
			return x < y
		}
		if a.Turn != b.Turn {
			return a.Turn < b.Turn
		}
		if !a.EnqueuedAt.Equal(b.EnqueuedAt) {
			return a.EnqueuedAt.Before(b.EnqueuedAt)
		}
		return a.ID < b.ID
	})
}

// Get finds one request in any folder.
func (q *Queue) Get(id string) (Request, error) {
	if !validRequestID(id) {
		return Request{}, fmt.Errorf("%q is not a request id", id)
	}
	// A request moves queued -> running -> done and is written in its new folder before it is removed from the old
	// one. Looking in the same order therefore never misses one that moves while we look; a second pass covers a
	// request that was put back (running -> queued) in the meantime. On Windows a file that is being rewritten can be
	// gone until the rename succeeds: while a temp file shows that, look again.
	deadline := time.Now().Add(replaceTime)
	for last := false; ; {
		for pass := 0; pass < 2; pass++ {
			for _, f := range []string{"queued", "running", "done"} {
				r, err := q.read(q.path(f, id))
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				if err != nil {
					return Request{}, err
				}
				if f != "done" {
					r.State = f
				}
				return r, nil
			}
		}
		if last {
			return Request{}, fmt.Errorf("%w: %s", ErrNoRequest, id)
		}
		// The rename may have ended since the passes above, so a "no" is followed by one more look.
		if last = time.Now().After(deadline) || !q.rewriting(id); !last {
			time.Sleep(5 * time.Millisecond)
		}
	}
}

// rewriting says whether writeAtomic is replacing the file of the request in one of the folders.
func (q *Queue) rewriting(id string) bool {
	for _, f := range []string{"queued", "running", "done"} {
		if replaceInFlight(q.path(f, id)) {
			return true
		}
	}
	return false
}

// Enqueue adds a request. The second result is false when an identical request (same key and head commit) is
// already queued or running: that one is returned and nothing is added. Queued requests of the same key with
// another head commit are superseded by the new one. Running requests finish normally. A scheduled run keeps the
// waiting time of the one it replaces, and its place when a person moved it to the top: a run that is
// replaced every hour must still become overdue and start.
func (q *Queue) Enqueue(r Request) (Request, bool, error) {
	switch r.Kind {
	case KindPR:
		if r.Number <= 0 {
			return Request{}, false, errors.New("enqueue: a pull request needs a number")
		}
	case KindPush, KindSchedule:
		if r.Ref == "" {
			return Request{}, false, errors.New("enqueue: a push or schedule needs a branch")
		}
	default:
		return Request{}, false, fmt.Errorf("enqueue: unknown kind %q", r.Kind)
	}
	if r.Repo == "" || r.Workflow == "" {
		return Request{}, false, errors.New("enqueue: a request needs a repository and a workflow")
	}
	now := q.now()
	if r.Priority == 0 {
		r.Priority = PriorityFor(r.Kind)
	}
	r.ID, r.State, r.EnqueuedAt = q.newID(now), StateQueued, now
	r.ClaimedBy, r.ClaimedAt, r.FinishedAt = "", time.Time{}, time.Time{}
	r.Title = commitTitle(r.Title)
	r.Covers = nil
	key := r.Key()
	var stale []Request
	for _, f := range []string{"queued", "running"} {
		rs, err := q.folderOf(f)
		if err != nil {
			return Request{}, false, err
		}
		for _, o := range rs {
			if o.Key() != key {
				continue
			}
			if o.SHA == r.SHA && o.Workflow == r.Workflow {
				return o, false, nil
			}
			if f == "queued" {
				stale = append(stale, o)
			}
		}
	}
	// Reserve the older queued requests before publishing their replacement, so a request taken by
	// a concurrent claimer cannot also be recorded as covered.
	var reserved []Request
	for _, o := range stale {
		held, err := q.takeMarker(o.ID, "supersede")
		if err != nil {
			return Request{}, false, err
		}
		if !held {
			continue
		}
		defer q.dropMarker(o.ID)
		current, err := q.read(q.path("queued", o.ID))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Request{}, false, err
		}
		reserved = append(reserved, current)
	}
	if r.Kind == KindSchedule {
		for _, o := range reserved {
			if o.EnqueuedAt.Before(r.EnqueuedAt) {
				r.EnqueuedAt = o.EnqueuedAt
			}
			r.Priority = min(r.Priority, o.Priority)
		}
	}
	if r.Kind == KindPush {
		r.Covers = coversOf(reserved)
	}
	if err := writeAtomic(q.path("queued", r.ID), r); err != nil {
		return Request{}, false, err
	}
	for _, o := range reserved {
		if err := q.supersedeQueued(o, r); err != nil {
			return r, true, err
		}
	}
	return r, true, nil
}

// coversOf keeps the newest entry for each SHA and preserves chronological order.
func coversOf(older []Request) []Covered {
	const limit = 50
	sort.Slice(older, func(i, j int) bool {
		if !older[i].EnqueuedAt.Equal(older[j].EnqueuedAt) {
			return older[i].EnqueuedAt.Before(older[j].EnqueuedAt)
		}
		return older[i].ID < older[j].ID
	})
	var all []Covered
	for _, o := range older {
		number := o.Number
		if number == 0 {
			number = PRNumberFromTitle(o.Title)
		}
		all = append(all, o.Covers...)
		all = append(all, Covered{ID: o.ID, SHA: o.SHA, Number: number, Title: commitTitle(o.Title)})
	}
	seen := make(map[string]bool)
	var covers []Covered
	for i := len(all) - 1; i >= 0 && len(covers) < limit; i-- {
		c := all[i]
		if seen[c.SHA] {
			continue
		}
		seen[c.SHA] = true
		covers = append(covers, c)
	}
	slices.Reverse(covers)
	return covers
}

// supersedeQueued retires a queued request while Enqueue holds its claim marker.
func (q *Queue) supersedeQueued(r, by Request) error {
	done := q.path("done", r.ID)
	err := retryFS(func() error { return os.Rename(q.path("queued", r.ID), done) })
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	r.State, r.FinishedAt, r.SupersededBy = StateSuperseded, q.now(), by.ID
	r.Reason = fmt.Sprintf("a newer head %s arrived", shortSHA(by.SHA))
	if r.Conclusion == "" {
		r.Conclusion = StateSuperseded
	}
	return writeAtomic(done, r)
}

// claimMarker is the exclusive lock of one request: whoever creates it (O_EXCL, one winner) may move the
// request out of queued/. It stays while the request runs and goes when the request ends or is taken back.
func (q *Queue) claimMarker(id string) string { return filepath.Join(q.Dir, "running", id+".claim") }

// takeMarker tries to create the claim marker; false means someone else holds it (or Windows is still deleting it).
func (q *Queue) takeMarker(id, who string) (bool, error) {
	f, err := os.OpenFile(q.claimMarker(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrPermission) {
			return false, nil
		}
		return false, err
	}
	_, _ = f.WriteString(who)
	return true, f.Close()
}

func (q *Queue) dropMarker(id string) {
	_ = retryFS(func() error { return os.Remove(q.claimMarker(id)) })
}

// staleMarker removes a claim marker whose owner died before it moved the request (older than a minute, the
// request still in queued/), so the request can be claimed again.
func (q *Queue) staleMarker(id string) {
	st, err := os.Stat(q.claimMarker(id))
	if err != nil || q.now().Sub(st.ModTime()) < time.Minute {
		return
	}
	if _, err := os.Stat(q.path("queued", id)); err == nil {
		q.dropMarker(id)
	}
}

// retire ends a request as cancelled or superseded. A queued one moves to done at once; a running one gets a
// marker file, and its agent ends it (Complete) after it has stopped the work.
func (q *Queue) retire(id, state, by, reason string) (Request, error) {
	if !validRequestID(id) {
		return Request{}, fmt.Errorf("%q is not a request id", id)
	}
	for attempt := 0; attempt < 100; attempt++ {
		held, err := q.takeMarker(id, "retire")
		if err != nil {
			return Request{}, err
		}
		if held {
			err := retryFS(func() error { return os.Rename(q.path("queued", id), q.path("done", id)) })
			if err == nil {
				defer q.dropMarker(id)
				r, rerr := q.read(q.path("done", id))
				if rerr != nil {
					return Request{}, rerr
				}
				r.State, r.FinishedAt, r.SupersededBy, r.Reason = state, q.now(), by, reason
				if r.Conclusion == "" {
					r.Conclusion = state
				}
				return r, writeAtomic(q.path("done", id), r)
			}
			q.dropMarker(id)
			if !errors.Is(err, fs.ErrNotExist) {
				return Request{}, err
			}
		}
		// not queued: running (leave a marker), already over, or being claimed this very moment
		r, rerr := q.read(q.path("running", id))
		if rerr == nil {
			r.State = StateRunning
			return r, writeAtomic(q.cancelMarker(id), cancelNote{State: state, By: by, Reason: reason})
		}
		if !errors.Is(rerr, fs.ErrNotExist) {
			return Request{}, rerr
		}
		if d, derr := q.read(q.path("done", id)); derr == nil {
			if d.State == StateQueued || d.State == StateRunning || d.State == "" {
				d.State = StateCancelled
			}
			return d, nil // already over: nothing to do
		}
		if held {
			return Request{}, fmt.Errorf("%w: %s", ErrNoRequest, id)
		}
		time.Sleep(20 * time.Millisecond) // a claimer holds the marker and is moving the file
	}
	return Request{}, fmt.Errorf("%w: %s", ErrNoRequest, id)
}

type cancelNote struct {
	State  string `json:"state"` // cancelled or superseded
	By     string `json:"by,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Cancel stops a request: a queued one is ended at once, a running one is marked and its agent stops it.
func (q *Queue) Cancel(id, reason string) (Request, error) {
	return q.retire(id, StateCancelled, "", reason)
}

// Supersede ends a request because the request `by` replaced it.
func (q *Queue) Supersede(id, by string) (Request, error) {
	return q.retire(id, StateSuperseded, by, "replaced by "+by)
}

// CancelRequested reports whether a running request was cancelled or superseded, and how.
func (q *Queue) CancelRequested(id string) (state, reason string, ok bool) {
	n, ok := q.cancelNoteOf(id)
	return n.State, n.Reason, ok
}

func (q *Queue) cancelNoteOf(id string) (cancelNote, bool) {
	if !validRequestID(id) {
		return cancelNote{}, false
	}
	b, err := os.ReadFile(q.cancelMarker(id))
	if err != nil {
		return cancelNote{}, false
	}
	var n cancelNote
	if json.Unmarshal(b, &n) != nil || n.State == "" {
		n.State = StateCancelled
	}
	return n, true
}

// Claim hands the next request to an agent, or nil when there is nothing it may take. Order is priority, then
// how urgent the work is (urgency.go), then first in first out. A request with labels only goes to an agent that has all of them, and only to an agent
// the machine policy of its project allows (policy.json beside the queue folder; deny wins, and a policy that
// cannot be read lets the agent take nothing). Two claimers never get the same request: the rename of its file
// from queued/ to running/ succeeds for one of them only.
func (q *Queue) Claim(agent string, labels []string) (*Request, error) {
	if agent == "" {
		return nil, errors.New("claim: no agent name")
	}
	pol, err := LoadPolicy(filepath.Dir(q.Dir))
	if err != nil {
		return nil, err
	}
	rs, err := q.folderOf("queued")
	if err != nil {
		return nil, err
	}
	running, err := q.folderOf("running")
	if err != nil {
		return nil, err
	}
	busy, full := map[string]bool{}, false
	for _, r := range running {
		busy[r.Key()] = true
		full = full || r.Full()
	}
	have := map[string]bool{}
	for _, l := range labels {
		have[l] = true
	}
	now := q.now()
	mayTake := func(r Request) bool {
		return !busy[r.Key()] &&
			(!full || !r.Full()) && // one full run at a time; smaller work may still go beside it
			!r.DeferUntil.After(now) && // another PC is running it; look again when the time is up
			!slices.ContainsFunc(r.Labels, func(l string) bool { return !have[l] }) &&
			pol.Allows(r.Repo, agent) // the project's machine policy
	}
	q.setOverdue(rs, now, mayTake)
	sortClaimOrder(rs)
	for _, r := range rs {
		if !mayTake(r) {
			continue
		}
		held, err := q.takeMarker(r.ID, agent)
		if err != nil {
			return nil, err
		}
		if !held {
			q.staleMarker(r.ID)
			continue // another claimer has it
		}
		err = retryFS(func() error { return os.Rename(q.path("queued", r.ID), q.path("running", r.ID)) })
		if errors.Is(err, fs.ErrNotExist) {
			q.dropMarker(r.ID)
			continue // it was cancelled or taken before this claimer got the marker
		}
		if err != nil {
			q.dropMarker(r.ID)
			return nil, err
		}
		r.State, r.ClaimedBy, r.ClaimedAt = StateRunning, agent, q.now()
		r.DeferUntil, r.DeferNote = time.Time{}, ""
		r.Attempts++
		if err := writeAtomic(q.path("running", r.ID), r); err != nil {
			return nil, err
		}
		if r.Overdue {
			_ = writeAtomic(q.overdueFile(), overdueTurn{At: q.now()}) // without it the next overdue run only comes sooner
		}
		return &r, nil
	}
	return nil, nil
}

// Complete ends a running request. A cancel or supersede marker decides the final state; otherwise it is done
// with the given conclusion. The returned request is the finished record.
func (q *Queue) Complete(id, runID, conclusion, reason string) (Request, error) {
	if !validRequestID(id) {
		return Request{}, fmt.Errorf("%q is not a request id", id)
	}
	r, err := q.read(q.path("running", id))
	if errors.Is(err, fs.ErrNotExist) {
		return Request{}, fmt.Errorf("%w: %s", ErrNotRunning, id)
	}
	if err != nil {
		return Request{}, err
	}
	r.State, r.RunID, r.Conclusion, r.Reason, r.FinishedAt = StateDone, runID, conclusion, reason, q.now()
	if n, ok := q.cancelNoteOf(id); ok {
		st := n.State
		r.State, r.SupersededBy = st, n.By
		if n.Reason != "" {
			r.Reason = n.Reason
		}
		if st == StateCancelled || st == StateSuperseded {
			r.Conclusion = st
		}
	} else if conclusion == StateCancelled || conclusion == StateSuperseded {
		r.State = conclusion // the runner found the request moot (the head moved, the pull request closed)
	}
	// write the final content to done/ first, then drop the running file: a crash in between leaves a
	// finished record, never a lost one.
	if err := writeAtomic(q.path("done", id), r); err != nil {
		return Request{}, err
	}
	if err := retryFS(func() error { return os.Remove(q.path("running", id)) }); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return r, err
	}
	_ = os.Remove(q.cancelMarker(id))
	q.dropMarker(id)
	return r, nil
}

// Requeue takes a running request back into the queue, for a request whose agent is gone.
func (q *Queue) Requeue(id string) error {
	if !validRequestID(id) {
		return fmt.Errorf("%q is not a request id", id)
	}
	r, err := q.read(q.path("running", id))
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNotRunning, id)
	}
	if err != nil {
		return err
	}
	if _, _, marked := q.CancelRequested(id); marked {
		_, err := q.Complete(id, "", StateCancelled, "the agent stopped before it could end the run")
		return err
	}
	r.State, r.ClaimedBy, r.ClaimedAt = StateQueued, "", time.Time{}
	r.DeferUntil, r.DeferNote = time.Time{}, ""
	if err := writeAtomic(q.path("queued", id), r); err != nil {
		return err
	}
	if err := retryFS(func() error { return os.Remove(q.path("running", id)) }); err != nil {
		return err
	}
	q.dropMarker(id)
	return nil
}

// Defer puts a running request back in the queue, not to be claimed before until. It is for a request another PC
// is running: this PC looks again later. The claim does not count as an attempt.
func (q *Queue) Defer(id string, until time.Time, note string) error {
	if !validRequestID(id) {
		return fmt.Errorf("%q is not a request id", id)
	}
	r, err := q.read(q.path("running", id))
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %s", ErrNotRunning, id)
	}
	if err != nil {
		return err
	}
	if _, _, marked := q.CancelRequested(id); marked {
		_, err := q.Complete(id, "", StateCancelled, "cancelled while it waited for another PC")
		return err
	}
	r.State, r.ClaimedBy, r.ClaimedAt = StateQueued, "", time.Time{}
	r.DeferUntil, r.DeferNote = until, note
	r.Attempts = max(r.Attempts-1, 0)
	if err := writeAtomic(q.path("queued", id), r); err != nil {
		return err
	}
	if err := retryFS(func() error { return os.Remove(q.path("running", id)) }); err != nil {
		return err
	}
	q.dropMarker(id)
	return nil
}

// RequeueStale takes back running requests whose agent is not alive. After three attempts a request is ended
// as an error instead, so one request that kills its agent does not loop forever. It returns what it moved.
func (q *Queue) RequeueStale(alive func(agent string) bool) ([]Request, error) {
	rs, err := q.folderOf("running")
	if err != nil {
		return nil, err
	}
	var moved []Request
	for _, r := range rs {
		if r.ClaimedBy != "" && alive(r.ClaimedBy) {
			continue
		}
		if r.Attempts >= 3 {
			if _, err := q.Complete(r.ID, "", "error", "the agent stopped three times while running it"); err != nil && !errors.Is(err, ErrNotRunning) {
				return moved, err
			}
			continue
		}
		if err := q.Requeue(r.ID); err != nil {
			if errors.Is(err, ErrNotRunning) {
				continue
			}
			return moved, err
		}
		moved = append(moved, r)
	}
	return moved, nil
}

// Prune deletes finished requests that ended before the cutoff.
func (q *Queue) Prune(before time.Time) (int, error) {
	rs, err := q.folderOf("done")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, r := range rs {
		if r.FinishedAt.IsZero() || r.FinishedAt.After(before) {
			continue
		}
		if err := os.Remove(q.path("done", r.ID)); err == nil {
			n++
		}
	}
	return n, nil
}

// ErrNotQueued is returned when a request cannot be changed because it is not waiting in the queue any more
// (running, finished) or is being claimed this very moment.
var ErrNotQueued = errors.New("the request is not waiting in the queue")

// MoveToTop gives a queued request a priority below every other queued one, so the next claim takes it. The
// request keeps its kind, key and enqueue time; only Priority changes (PR 1, push 2 and schedule 3 are the
// defaults, so the result can be 0 or negative). A request that is already strictly first is left as it is.
// A running or finished request is refused with ErrNotQueued, and an unknown id with ErrNoRequest.
// The change is a temp file renamed over the request, taken under the same claim marker a claimer needs, so
// a claim and a move never write the same file at once.
func (q *Queue) MoveToTop(id string) (Request, error) {
	if !validRequestID(id) {
		return Request{}, fmt.Errorf("%q is not a request id", id)
	}
	held, err := q.takeMarker(id, "move-to-top")
	if err != nil {
		return Request{}, err
	}
	if !held {
		// the marker stays while a request runs, so a held one is a running one, or one a claimer is moving
		return Request{}, q.notQueuedError(id)
	}
	defer q.dropMarker(id)
	r, err := q.read(q.path("queued", id))
	if errors.Is(err, fs.ErrNotExist) {
		return Request{}, q.notQueuedError(id)
	}
	if err != nil {
		return Request{}, err
	}
	r.State = StateQueued
	others, err := q.folderOf("queued")
	if err != nil {
		return Request{}, err
	}
	first, any := 0, false
	for _, o := range others {
		if o.ID == id {
			continue
		}
		if p := o.claimPriority(); !any || p < first {
			first, any = p, true
		}
	}
	r.AlreadyFirst = !any || r.Priority < first // alone, or already ahead of every other request
	if r.AlreadyFirst && r.Priority < PriorityPR {
		return r, nil
	}
	// Always below PriorityPR, where an overdue scheduled run stands: a move also holds for the ones that turn overdue later.
	if !any || first > PriorityPR {
		first = PriorityPR
	}
	r.Priority, r.AlreadyFirst = first-1, false
	if err := writeAtomic(q.path("queued", id), r); err != nil {
		return Request{}, err
	}
	return r, nil
}

// notQueuedError says where a request that is not queued is.
func (q *Queue) notQueuedError(id string) error {
	r, err := q.Get(id)
	if err != nil {
		return err // ErrNoRequest for an id nobody knows
	}
	switch r.State {
	case StateRunning:
		return fmt.Errorf("%w: %s is running; only a waiting request can be moved", ErrNotQueued, id)
	case StateQueued:
		return fmt.Errorf("%w: %s is being claimed right now", ErrNotQueued, id)
	default:
		return fmt.Errorf("%w: %s already ended (%s)", ErrNotQueued, id, r.State)
	}
}
