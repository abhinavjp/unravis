package localci

import (
	"encoding/json"
	"os"
	"path/filepath"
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
}
