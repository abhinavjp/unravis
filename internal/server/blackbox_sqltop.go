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
	bbSQLStateCut         = "cut"          // rows exist, but a sample was cut at the service's row cap: totals are low
	bbSQLStateCounterOnly = "counter-only" // deadlocks: no file read, only the deadlock counter of the host group
)

// bbTopPlan is one plan hash of a statement and the time of the first sample in the window that carried it.
type bbTopPlan struct {
	PlanHash  string    `json:"qPlanHash"`
	FirstSeen time.Time `json:"firstSeen"`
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
	// PlanSeen (decision D-6 A: "A new plan was seen", never "plan changed") is true when a plan hash of the statement was
	// first seen after an earlier sample of the statement that carried a different plan hash, or when the recorder itself
	// flagged a flip (qPlanChange, BL-1172 item 11) inside the window. PlanSeenAt is the newest such first-seen time.
	PlanSeen   bool       `json:"planSeen"`
	PlanSeenAt *time.Time `json:"planSeenAt,omitempty"`
}

type bbTopAcc struct {
	hash                       string
	cpu, elapsed, reads, execs uint64
	plans                      []bbTopPlan // every distinct plan hash, in first-seen order
	seenAt                     time.Time   // the newest "new plan seen" time; zero when none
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
	for _, i := range idx {
		s := &samples[i]
		t := s.T.UTC()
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
			if q.PlanHash == "" {
				continue // an older recording or a SQL NULL: it adds to the statement and names no plan
			}
			if q.PlanChange && t.After(a.seenAt) {
				a.seenAt = t // the recorder saw this plan replace another since its previous cycle
			}
			k := bbTopPair{q.Hash, q.PlanHash}
			if _, ok := seenPlan[k]; ok {
				continue
			}
			seenPlan[k] = struct{}{}
			// A later first sample than the statement's first plan means an earlier sample carried a different plan hash.
			if len(a.plans) > 0 && t.After(a.plans[0].FirstSeen) && t.After(a.seenAt) {
				a.seenAt = t
			}
			a.plans = append(a.plans, bbTopPlan{PlanHash: q.PlanHash, FirstSeen: t})
		}
	}
	if len(accs) == 0 {
		return []bbTopStatement{}, bbSQLStateNone
	}
	list := make([]*bbTopAcc, 0, len(accs))
	for _, a := range accs {
		list = append(list, a)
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
			// The newest plans are kept, so the plan behind a "new plan seen" and the one before it are both listed.
			row.Plans, row.PlansMore = a.plans[n-bbTopStatementPlans:], n-bbTopStatementPlans
		}
		if row.Plans == nil {
			row.Plans = []bbTopPlan{}
		}
		if !a.seenAt.IsZero() {
			at := a.seenAt
			row.PlanSeen, row.PlanSeenAt = true, &at
		}
		out = append(out, row)
	}
	state := bbSQLStateRows
	if cut {
		state = bbSQLStateCut
	}
	return out, state
}
