package blackbox

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// SQLMaxHeadBlockers is how many head blockers the window's table lists.
const SQLMaxHeadBlockers = 10

// The closed words of what the head-blocker table rests on (BL-1175). SQLHeadsNoHead: tasks were blocked but no reading
// could name who holds them up (it was cut, or the waits form a loop). SQLHeadsCut: rows, and a reading was cut.
const (
	SQLHeadsRows        = "rows"
	SQLHeadsNone        = "none"
	SQLHeadsNoHead      = "no-head"
	SQLHeadsCut         = "cut"
	SQLHeadsNotRecorded = "not-recorded"
)

// SQLHeadBlocker is one head blocker session over the readings of a window: the most it held up at one reading, the deepest
// chain, the longest wait, and when it was seen. Numbers and times only. SQL Server reuses session numbers, so one row can
// cover two connections that had the same number at different times.
type SQLHeadBlocker struct {
	Session   uint64    `json:"session"`
	Blocked   uint64    `json:"blocked"`
	MaxDepth  uint64    `json:"maxDepth"`
	MaxWaitMs uint64    `json:"maxWaitMs"`
	Readings  int       `json:"readings"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
}

// SQLHeadBlockers builds the table from the bb:blocking samples (in any order), taking every figure from SQLBlockingFigures,
// so a cut reading names no head here either. Ordered by tasks held up, then longest wait, then session number.
func SQLHeadBlockers(samples []SQLSample) ([]SQLHeadBlocker, string) {
	by := map[uint64]*SQLHeadBlocker{}
	var read, blocked, cut bool
	for i := range samples {
		s := &samples[i]
		if s.Kind != "blocking" {
			continue
		}
		read = true
		cut = cut || s.Truncated
		figs := SQLBlockingFigures(s)
		blocked = blocked || len(figs) > 0
		for k, v := range figs {
			name, ok := strings.CutPrefix(k, "blockingByHead.s")
			if !ok {
				continue
			}
			name, ok = strings.CutSuffix(name, ".blocked")
			if !ok {
				continue
			}
			id, err := strconv.ParseUint(name, 10, 32)
			if err != nil {
				continue
			}
			t := s.T.UTC()
			h := by[id]
			if h == nil {
				h = &SQLHeadBlocker{Session: id, FirstSeen: t, LastSeen: t}
				by[id] = h
			}
			p := "blockingByHead.s" + name
			h.Readings++
			h.Blocked = max(h.Blocked, uint64(v))
			h.MaxDepth = max(h.MaxDepth, uint64(figs[p+".maxDepth"]))
			h.MaxWaitMs = max(h.MaxWaitMs, uint64(figs[p+".maxWaitMs"]))
			if t.Before(h.FirstSeen) {
				h.FirstSeen = t
			}
			if t.After(h.LastSeen) {
				h.LastSeen = t
			}
		}
	}
	out := make([]SQLHeadBlocker, 0, len(by))
	for _, h := range by {
		out = append(out, *h)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Blocked != b.Blocked {
			return a.Blocked > b.Blocked
		}
		if a.MaxWaitMs != b.MaxWaitMs {
			return a.MaxWaitMs > b.MaxWaitMs
		}
		return a.Session < b.Session
	})
	if len(out) > SQLMaxHeadBlockers {
		out = out[:SQLMaxHeadBlockers]
	}
	switch {
	case !read:
		return out, SQLHeadsNotRecorded
	case len(out) > 0 && cut:
		return out, SQLHeadsCut
	case len(out) > 0:
		return out, SQLHeadsRows
	case blocked:
		return out, SQLHeadsNoHead
	}
	return out, SQLHeadsNone
}
