package releasedash

import (
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"api-audit-explorer/internal/localci"
)

// The run rows of one CI store, built once and kept while the store does not change (SWP-1125-6).
//
// The Releases page asks for the run list, the overview and the machines every few seconds, and each ask used to read
// every request file and every index line, build a row from each and run about ten texts of each row through the
// redaction. The rows are now built from the files only when one of them changed, and they are kept WITHOUT redaction.
// A text is redacted when it is returned (out), so a page of 30 rows costs the redaction of 30 rows, not of every row
// the store has ever recorded.

// ciRow is a row as it is kept: the text fields of the CIRun are raw until out hides them.
type ciRow struct {
	CIRun
	running   bool      // a request that is running: its time so far and its stale note depend on the moment of the ask, so out works them out
	claimedAt time.Time // for a running request
}

// ciRowsRacy is how recent a modified time must be to be trusted: a file or folder changed within this window could change
// again with the same coarse time stamp, so rows built while one is that young are built again on the next ask.
// A variable so a test can set it to 0.
var ciRowsRacy = 2 * time.Second

// ciRowsMaxAge is the longest rows are kept without a look at the files, whatever the time stamps say.
var ciRowsMaxAge = 30 * time.Second

const ciRowsCacheMax = 16 // stores kept at once

// ciRowsBuilds, ciRedactions count how often rows were built from the files and how many texts were redacted (tests read them).
var (
	ciRowsBuilds atomic.Int64
	ciRedactions atomic.Int64
)

type stamp struct {
	ok        bool
	size, mod int64
}

func stampOf(p string) stamp {
	st, err := os.Stat(p)
	if err != nil {
		return stamp{}
	}
	return stamp{ok: true, size: st.Size(), mod: st.ModTime().UnixNano()}
}

func (s stamp) young(now time.Time) bool {
	return s.ok && now.Sub(time.Unix(0, s.mod)) < ciRowsRacy
}

// ciRowsKey is every file the rows are built from: the index (the runs that ended), the three queue folders, and the folder of
// the runs (a run folder that appears turns a running request into a run).
type ciRowsKey struct{ index, runs, queued, running, done stamp }

func (v *ciView) rowsKey() ciRowsKey {
	q := localci.QueueDir(v.dir)
	return ciRowsKey{
		index:   stampOf(v.st.IndexPath()),
		runs:    stampOf(v.st.RunsPath()),
		queued:  stampOf(filepath.Join(q, localci.StateQueued)),
		running: stampOf(filepath.Join(q, localci.StateRunning)),
		done:    stampOf(filepath.Join(q, "done")),
	}
}

func (k ciRowsKey) young(now time.Time) bool {
	return k.index.young(now) || k.runs.young(now) || k.queued.young(now) || k.running.young(now) || k.done.young(now)
}

type ciRowsEntry struct {
	key   ciRowsKey
	built time.Time
	rows  []ciRow  // newest first; shared, never changed
	live  []string // the ids of the run folders that were going when the rows were built
}

var (
	ciRowsMu    sync.Mutex
	ciRowsCache = map[string]*ciRowsEntry{}
)

// rawRows returns every row the store knows about, newest first, text not redacted. The slice is shared: a caller must not
// change it, and must pass a row through out before it leaves the package.
func (v *ciView) rawRows() []ciRow {
	if !v.found {
		return nil
	}
	key := v.rowsKey()
	ciRowsMu.Lock()
	e := ciRowsCache[v.dir]
	ciRowsMu.Unlock()
	if e != nil && e.key == key && v.now.Sub(e.built) < ciRowsMaxAge && !v.now.Before(e.built) && !v.liveEnded(e.live) {
		return e.rows
	}
	rows, live, ok := v.buildRows()
	if ok && !key.young(v.now) {
		ciRowsMu.Lock()
		if len(ciRowsCache) >= ciRowsCacheMax {
			clear(ciRowsCache)
		}
		ciRowsCache[v.dir] = &ciRowsEntry{key: key, built: v.now, rows: rows, live: live}
		ciRowsMu.Unlock()
	} else {
		ciRowsMu.Lock()
		delete(ciRowsCache, v.dir)
		ciRowsMu.Unlock()
	}
	return rows
}

// liveEnded says whether a run folder that was going when the rows were built has its run.json now. That write changes
// neither the index nor a queue folder (the index line comes after it), so it is looked at directly.
func (v *ciView) liveEnded(ids []string) bool {
	for _, id := range ids {
		if dir, err := v.st.RunDir(id); err == nil && fileExists(filepath.Join(dir, "run.json")) {
			return true
		}
	}
	return false
}

// rawFromIndex is the row of one index line. ok is false for a line whose run id is not valid.
func rawFromIndex(e localci.IndexEntry) (ciRow, bool) {
	if !localci.ValidRunID(e.RunID) {
		return ciRow{}, false
	}
	r := CIRun{ID: e.RunID, Kind: "run", Workflow: e.Workflow, Event: e.Event, Repo: e.Repo, PR: e.PR, Author: e.Author,
		Base: e.BaseRef, Branch: e.HeadRef, SHA: shaOnly(e.CommitSHA), HeadSHA: shaOnly(e.HeadSHA), Reason: e.Reason,
		Start: tstr(e.Start), End: tstr(e.End), Ms: dur(e.Start, e.End), at: e.Start}
	if r.SHA == "" {
		r.SHA = r.HeadSHA
	}
	setStatus(&r, conclusionStatus(e.Conclusion))
	return ciRow{CIRun: r}, true
}

// rawFromRequest is the row of one queue request.
func rawFromRequest(q localci.Request) ciRow {
	r := CIRun{ID: q.ID, Kind: "request", Workflow: q.Workflow, Event: eventOf(q.Kind), Repo: q.Repo, PR: q.Number, Base: q.Base, Branch: q.Ref,
		SHA: shaOnly(q.SHA), HeadSHA: shaOnly(q.SHA), Request: q.ID, Agent: q.ClaimedBy, Reason: q.Reason}
	row := ciRow{}
	switch q.State {
	case localci.StateQueued:
		setStatus(&r, stWaiting)
		r.Start, r.at = tstr(q.EnqueuedAt), q.EnqueuedAt
	case localci.StateRunning:
		setStatus(&r, stRunning)
		r.Start, r.at = tstr(q.ClaimedAt), q.ClaimedAt
		row.running, row.claimedAt = true, q.ClaimedAt
	default:
		setStatus(&r, conclusionStatus(q.Conclusion))
		if q.Conclusion == "" || q.State == localci.StateCancelled || q.State == localci.StateSuperseded {
			setStatus(&r, stStopped)
		}
		r.Start, r.End, r.at = tstr(q.EnqueuedAt), tstr(q.FinishedAt), q.FinishedAt
		if r.at.IsZero() {
			r.at = q.EnqueuedAt
		}
		r.Ms = dur(q.ClaimedAt, q.FinishedAt)
	}
	row.CIRun = r
	return row
}

// out is the row as it goes to the browser: every text hidden by the redaction, the release found, and, for a request that
// is running, the time so far and whether its agent has gone quiet. agents may be nil (they are read when needed).
func (v *ciView) out(row ciRow, agents map[string]localci.Heartbeat) CIRun {
	r := row.CIRun
	r.Workflow, r.Event, r.Repo, r.Author = v.rd(r.Workflow), v.rd(r.Event), v.rd(r.Repo), v.rd(r.Author)
	r.Base, r.Branch, r.Reason = v.rd(r.Base), v.rd(r.Branch), v.rd(r.Reason)
	if row.running {
		r.Ms = dur(row.claimedAt, v.now)
		if agents == nil {
			agents = v.agentMemo()
		}
		if n := v.staleNote(row.Agent, agents); n != "" {
			r.Stale, r.Note = true, n
		} else if !row.claimedAt.IsZero() && v.now.Sub(row.claimedAt) > stuckRunAfter {
			// No workflow here runs this long: the record says running, but nothing has closed it. It is not work in progress.
			r.Stuck, r.Note = true, "Stuck record: it has said running for "+ago(v.now.Sub(row.claimedAt))+" with no end recorded. No check runs this long, so this is not work in progress."
		}
	}
	r.Agent = v.rd(r.Agent)
	r.Release = v.releaseOf(r.SHA, r.HeadSHA)
	return r
}

// agentMemo reads the agents' heartbeats once for this view.
func (v *ciView) agentMemo() map[string]localci.Heartbeat {
	if v.agents == nil {
		v.agents = v.agentMap()
	}
	return v.agents
}

// rdm is rd for a text that is only compared (a branch filter), remembered per text so a filter over many rows redacts
// each different text once.
func (v *ciView) rdm(s string) string {
	if s == "" {
		return ""
	}
	if r, ok := v.rdMemo[s]; ok {
		return r
	}
	if v.rdMemo == nil {
		v.rdMemo = map[string]string{}
	}
	r := v.rd(s)
	v.rdMemo[s] = r
	return r
}

func (v *ciView) fromIndex(e localci.IndexEntry) (CIRun, bool) {
	row, ok := rawFromIndex(e)
	if !ok {
		return CIRun{}, false
	}
	return v.out(row, nil), true
}

func (v *ciView) fromRequest(q localci.Request, agents map[string]localci.Heartbeat) CIRun {
	return v.out(rawFromRequest(q), agents)
}

// buildRows builds every row from the files, newest first: runs that ended, runs that are going, requests that wait,
// and requests that ended without a run of their own. live names the run folders that were going. ok is false when a read
// failed, and the rows are then not kept.
func (v *ciView) buildRows() (rows []ciRow, live []string, ok bool) {
	ciRowsBuilds.Add(1)
	ok = true
	reqs, err := localci.ListRequests(v.dir)
	if err != nil {
		ok = false
	}
	entries, err := v.st.ReadIndexShared()
	if err != nil {
		ok = false
	}
	byRun := map[string]localci.Request{}
	for _, q := range reqs {
		if q.RunID != "" {
			byRun[q.RunID] = q
		}
	}
	liveMap := v.liveRuns(reqs)
	seen := map[string]bool{}
	var out []ciRow
	for i := len(entries) - 1; i >= 0; i-- {
		r, valid := rawFromIndex(entries[i])
		if !valid || seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		if q, found := byRun[r.ID]; found {
			r.Agent, r.Request = q.ClaimedBy, q.ID
		}
		out = append(out, r)
	}
	usedReq := map[string]bool{}
	for runID, q := range liveMap {
		if seen[runID] {
			continue
		}
		seen[runID] = true
		usedReq[q.ID] = true
		r := rawFromRequest(q)
		r.ID, r.Kind = runID, "run"
		out = append(out, r)
		live = append(live, runID)
	}
	for _, q := range reqs {
		if usedReq[q.ID] || (q.RunID != "" && seen[q.RunID]) {
			continue
		}
		r := rawFromRequest(q)
		if q.State != localci.StateQueued && q.State != localci.StateRunning && q.RunID != "" {
			// It ran, but this store has no record of the run.
			setStatus(&r.CIRun, stNotRecorded)
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].at.Equal(out[j].at) {
			return out[i].at.After(out[j].at)
		}
		return out[i].ID > out[j].ID
	})
	return out, live, ok
}
