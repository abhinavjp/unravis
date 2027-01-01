package server

import (
	"sort"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// BL-1004 (R1c): the heaviest statements of the window, built once on the server from the bb:qhash samples the series route
// already read (the same samples the sqlDmv.qhash lines sum), so the web, the CLI, MCP and Code mode print one ranking and
// nobody recomputes it. Hashes and numbers only: a statement is its query hash, a plan its plan hash, never text (REQ-002).
// Nothing is collected here and the walk is never cut to a shorter span than the window (REQ-050).

const (
	bbTopStatementsMax    = 20 // statements returned, ranked by CPU in the window
	bbTopStatementPlans   = 8  // plan hashes listed per statement; the rest are counted in plansMore
	bbSQLStateRows        = "rows"
	bbSQLStateNone        = "none"         // read, and nothing in the window: a real zero
	bbSQLStateNotRecord   = "not-recorded" // nothing of that kind was read for the window
	bbSQLStateCut         = "cut"          // rows exist, but a sample was cut at the service's row cap, or the read stopped early: totals are low
	bbSQLStateCounterOnly = "counter-only" // deadlocks: no file read, only the deadlock counter of the host group
)

// bbTopPlan is one plan hash of a statement and the time of the first sample in the window that carried it.
type bbTopPlan struct {
	PlanHash  string    `json:"qPlanHash"`
	FirstSeen time.Time `json:"firstSeen"`
	lastUsed  time.Time // the newest row of the window that ran with this plan (not sent)
	prevUsed  time.Time // lastUsed before its latest change, so rows of one sample are read the same in any order
}

// bbTopStatement is one statement's sums over the window: deltas only (each sample's own interval), never cumulative
// totals, so a statement that was busy before the window and quiet in it ranks low.
type bbTopStatement struct {
	Rank      int         `json:"rank"`
	Hash      string      `json:"qHash"`
	CPUUs     uint64      `json:"cpuUs"`
	ElapsedUs uint64      `json:"elapsedUs"`
	Reads     uint64      `json:"reads"`
	Execs     uint64      `json:"execs"`
	Plans     []bbTopPlan `json:"plans"`
	PlansMore int         `json:"plansMore,omitempty"`
	// PlanSeen (decision D-6 A: "A new plan was seen", never "plan changed") is true when the recorder itself flagged a flip
	// (qPlanChange, BL-1172 item 11) inside the window, or when a plan hash of the statement was first seen after an earlier
	// sample of the statement that carried a different plan hash AND SQL Server created that plan within the BL-1172 freshness
	// window of the previous sample (bbsql.FreshPlan): an old cached plan that only runs again is not a new plan. PlanSeenAt is
	// the newest such first-seen time.
	PlanSeen   bool       `json:"planSeen"`
	PlanSeenAt *time.Time `json:"planSeenAt,omitempty"`
	// NewPlan is the plan hash seen at PlanSeenAt and PlanBefore the one the statement ran with just before it (the plan of its
	// latest earlier row in the window), so every door can show both codes (decision D-6 A). PlanBefore is absent when no earlier
	// row of the statement is in the window; both are absent when no new plan was seen.
	NewPlan    string `json:"newPlan,omitempty"`
	PlanBefore string `json:"planBefore,omitempty"`
}

type bbTopAcc struct {
	hash                       string
	cpu, elapsed, reads, execs uint64
	plans                      []bbTopPlan // every distinct plan hash, in first-seen order
	seenAt                     time.Time   // the newest "new plan seen" time; zero when none
	measured                   bool        // a row with interval figures was read (a flip row, qPlanChange, carries none)
	newPlan, planBefore        string      // the plan seen at seenAt, and the one the statement ran with just before it
}

// noteNewPlan records plan as the new plan seen at t, and as the plan before it the other plan the statement ran with last before t.
func (a *bbTopAcc) noteNewPlan(plan string, t time.Time) {
	a.seenAt, a.newPlan, a.planBefore = t, plan, ""
	var last time.Time
	for _, p := range a.plans {
		used := p.lastUsed
		if !used.Before(t) {
			used = p.prevUsed // a row of this same sample: the plan's use before it counts
		}
		if p.PlanHash != plan && !used.IsZero() && used.Before(t) && (used.After(last) || (used.Equal(last) && p.PlanHash < a.planBefore)) {
			last, a.planBefore = used, p.PlanHash
		}
	}
}

type bbTopPair struct{ query, plan string }

// bbTopStatements ranks the statements of the qhash samples (in any order) and says what the ranking rests on: rows,
// none (samples read, nothing in them), not-recorded (no qhash sample) or cut (rows, and a sample was cut at its cap).
func bbTopStatements(samples []blackbox.SQLSample) ([]bbTopStatement, string) {
	idx := make([]int, 0, len(samples))
	cut := false
	for i := range samples {
		if samples[i].Kind == "qhash" {
			idx = append(idx, i)
			cut = cut || samples[i].Truncated
		}
	}
	if len(idx) == 0 {
		return []bbTopStatement{}, bbSQLStateNotRecord
	}
	// First seen needs time order; the read hands samples back file by file, so order them without touching the caller's slice.
	sort.SliceStable(idx, func(a, b int) bool { return samples[idx[a]].T.Before(samples[idx[b]].T) })
	accs := map[string]*bbTopAcc{}
	seenPlan := map[bbTopPair]struct{}{}
	var prevT, curT time.Time // the time of the qhash sample before this one (the recorder's previous cycle), and of this one
	for _, i := range idx {
		s := &samples[i]
		t := s.T.UTC()
		if t.After(curT) {
			prevT, curT = curT, t
		}
		for _, q := range s.QHashes {
			if !bbsql.ValidQHash(q) {
				continue
			}
			a := accs[q.Hash]
			if a == nil {
				a = &bbTopAcc{hash: q.Hash}
				accs[q.Hash] = a
			}
			a.cpu += q.CPUUs
			a.elapsed += q.ElapsedUs
			a.reads += q.Reads
			a.execs += q.Execs
			a.measured = a.measured || !q.PlanChange || q.CPUUs != 0 || q.ElapsedUs != 0 || q.Reads != 0 || q.Execs != 0
			if q.PlanHash == "" {
				continue // an older recording or a SQL NULL: it adds to the statement and names no plan
			}
			// Two new plans of one statement at the same time: the smaller code is kept, whatever the order of the rows.
			later := t.After(a.seenAt) || (t.Equal(a.seenAt) && q.PlanHash < a.newPlan)
			if q.PlanChange && later {
				a.noteNewPlan(q.PlanHash, t) // the recorder saw this plan replace another since its previous cycle
			}
			for j := range a.plans {
				if a.plans[j].PlanHash == q.PlanHash && t.After(a.plans[j].lastUsed) {
					a.plans[j].prevUsed, a.plans[j].lastUsed = a.plans[j].lastUsed, t
				}
			}
			k := bbTopPair{q.Hash, q.PlanHash}
			if _, ok := seenPlan[k]; ok {
				continue
			}
			seenPlan[k] = struct{}{}
			// A later first sample than the statement's first plan means an earlier sample carried a different plan hash. That alone
			// is not a new plan: the recorder drops a pair's row in any interval where it did not run, so a plan cached long ago that
			// runs again is only new to the window. It counts when SQL Server created it within the BL-1172 freshness window of the
			// previous sample (the recorder's own rule for qPlanChange, bbsql.FreshPlan); a flagged row is counted above.
			if len(a.plans) > 0 && t.After(a.plans[0].FirstSeen) && later && bbsql.FreshPlan(q.PlanCreated, prevT) {
				a.noteNewPlan(q.PlanHash, t)
			}
			a.plans = append(a.plans, bbTopPlan{PlanHash: q.PlanHash, FirstSeen: t, lastUsed: t})
		}
	}
	// A statement whose only rows are flip rows (qPlanChange: the recorder had no baseline for the new plan, so the row carries no
	// interval figures) has no measured time in the window. It is left out of the ranking rather than shown as a CPU of 0, which
	// would read as a real zero; its flip shows on the next sample's row, which has figures.
	list := make([]*bbTopAcc, 0, len(accs))
	for _, a := range accs {
		if a.measured {
			list = append(list, a)
		}
	}
	if len(list) == 0 {
		return []bbTopStatement{}, bbSQLStateNone
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].cpu != list[j].cpu {
			return list[i].cpu > list[j].cpu
		}
		return list[i].hash < list[j].hash
	})
	if len(list) > bbTopStatementsMax {
		list = list[:bbTopStatementsMax]
	}
	out := make([]bbTopStatement, 0, len(list))
	for r, a := range list {
		row := bbTopStatement{Rank: r + 1, Hash: a.hash, CPUUs: a.cpu, ElapsedUs: a.elapsed, Reads: a.reads, Execs: a.execs, Plans: a.plans}
		if n := len(a.plans); n > bbTopStatementPlans {
			// The newest plans by first sight are kept. The plan behind a "new plan seen" is among them; the one before it (planBefore,
			// the plan used last) may have been first seen earlier and be counted in plansMore instead.
			row.Plans, row.PlansMore = a.plans[n-bbTopStatementPlans:], n-bbTopStatementPlans
		}
		if row.Plans == nil {
			row.Plans = []bbTopPlan{}
		}
		if !a.seenAt.IsZero() {
			at := a.seenAt
			row.PlanSeen, row.PlanSeenAt = true, &at
			row.NewPlan, row.PlanBefore = a.newPlan, a.planBefore
		}
		out = append(out, row)
	}
	state := bbSQLStateRows
	if cut {
		state = bbSQLStateCut
	}
	return out, state
}
