package localci

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// The Factory decides which backlog items come first and writes the tier of every open pull request to urgency.json in
// the state folder (tools/factory/conduct/pr-urgency.mjs). The queue only reads it. It orders requests of the same
// priority: a pull request before a push stays as it was, and a run moved to the top by a person stays on top.
const (
	urgencyFile = "urgency.json"
	// urgencyMaxAge: an older file says nothing about today's work, so the order is first in, first out again.
	urgencyMaxAge = 2 * time.Hour
	// urgencyStep: every full step a request has waited raises it one tier, so less urgent work is late but never stuck.
	urgencyStep     = 30 * time.Minute
	urgencyTopTier  = 1
	urgencyLastTier = 3
	urgencyMaxBytes = 1 << 20
	// scheduleMaxWait: with pull requests arriving all day a scheduled run would never start. After this wait it goes
	// before the next pull request, one at a time, so that a pile of scheduled work never holds every slot.
	scheduleMaxWait = 30 * time.Minute
	// scheduleGap: pull requests get at least this long between two overdue runs.
	scheduleGap = 10 * time.Minute
)

type urgency struct {
	Version int         `json:"version"`
	Repo    string      `json:"repo"`
	At      time.Time   `json:"at"`
	Pulls   map[int]int `json:"pulls"`
}

// loadUrgency gives nil when there is no usable file: missing, unreadable, of another version, too old or from the future.
func loadUrgency(stateDir string, now time.Time) *urgency {
	path := filepath.Join(stateDir, urgencyFile)
	st, err := os.Stat(path)
	if err != nil || st.Size() > urgencyMaxBytes {
		return nil
	}
	b, err := os.ReadFile(path) // #nosec G304 -- fixed name in the CI state folder
	if err != nil {
		return nil
	}
	var u urgency
	if json.Unmarshal(b, &u) != nil || u.Version != 1 {
		return nil
	}
	if age := now.Sub(u.At); age > urgencyMaxAge || age < -5*time.Minute {
		return nil
	}
	return &u
}

// turn is where a request stands among those of its priority: 1 first. 0 for everything when there is no order.
func (u *urgency) turn(r Request, now time.Time) int {
	if u == nil || r.Kind != KindPR {
		return 0
	}
	want, ok := ProjectKey(u.Repo)
	if got, gok := ProjectKey(r.Repo); !ok || !gok || got != want {
		return 0
	}
	tier, ok := u.Pulls[r.Number]
	if !ok || tier < urgencyTopTier || tier > urgencyLastTier {
		tier = urgencyLastTier
	}
	if waited := now.Sub(r.EnqueuedAt); waited > 0 {
		tier -= int(min(waited/urgencyStep, urgencyLastTier))
	}
	return max(tier, urgencyTopTier)
}

// setTurns fills Turn of queued requests, so every reader sorts them the same way.
func (q *Queue) setTurns(rs []Request) {
	if len(rs) < 2 {
		return
	}
	now := q.now()
	u := loadUrgency(filepath.Dir(q.Dir), now)
	for i := range rs {
		rs[i].Turn = u.turn(rs[i], now)
	}
	q.setOverdue(rs, now, func(Request) bool { return true })
}

// overdueTurn is when the last overdue run started, kept beside the queue folders.
type overdueTurn struct {
	At time.Time `json:"at"`
}

func (q *Queue) overdueFile() string { return filepath.Join(q.Dir, "overdue.json") }

// setOverdue marks the scheduled run that waited longest, when it waited too long, no scheduled run is going and the
// last overdue one did not start just now. Only one is marked, so two alike claimers never start two
// (two with different labels that claim at the same instant can). When the running ones or
// the last turn cannot be read the mark stays: a late pull request is a smaller harm than a run that never starts.
// can says which requests count: a claimer passes the ones it may take, so a run no agent here can take does not hold
// back the others. It replaces any earlier mark.
func (q *Queue) setOverdue(rs []Request, now time.Time, can func(Request) bool) {
	late := -1
	for i, r := range rs {
		if r.Overdue {
			rs[i].Overdue, rs[i].Turn = false, 0
		}
		if r.Kind == KindSchedule && can(r) && now.Sub(r.EnqueuedAt) >= scheduleMaxWait && !r.DeferUntil.After(now) &&
			(late < 0 || r.EnqueuedAt.Before(rs[late].EnqueuedAt)) {
			late = i
		}
	}
	if late < 0 {
		return
	}
	var last overdueTurn
	if b, err := os.ReadFile(q.overdueFile()); err == nil && json.Unmarshal(b, &last) == nil {
		if d := now.Sub(last.At); d >= 0 && d < scheduleGap {
			return
		}
	}
	running, _ := q.folderOf("running")
	if slices.ContainsFunc(running, func(r Request) bool { return r.Kind == KindSchedule }) {
		return
	}
	rs[late].Overdue, rs[late].Turn = true, -1
}
