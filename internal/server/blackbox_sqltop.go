package server

import (
	"sort"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// BL-1004 (R1c): the heaviest statements of the window, built once on the server from the bb:qhash samples the series route
// already read (the same samples the sqlDmv.qhash lines sum), so the web, the CLI, MCP and Code mode print one ranking and
// nobody recomputes it. Hashes and numbers only: a statement is its query hash, a plan its plan hash, never text (REQ-002); the
// one exception is the opt-in object name of BL-1175.
// Nothing is collected here and the walk is never cut to a shorter span than the window (REQ-050).

const (
	bbTopStatementsMax    = 20 // statements returned, ranked by CPU in the window
	bbTopStatementObjects = 4  // procedures or functions listed per statement; the rest are counted in objectsMore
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
	// LongestUs (BL-1175) is the longest single run among the statement's rows in the window, across its plans: SQL Server keeps
	// it since that plan was cached, so it can be from before the window. LongestInRange is true when a reading in the window
	// flagged that run as a new record, so it happened in the window. Absent for a recording without the figure.
	LongestUs      uint64 `json:"longestUs,omitempty"`
	LongestInRange bool   `json:"longestInRange,omitempty"`
	// Objects (BL-1175) are the procedures or functions the statement belongs to, only when the recorder reads them (sql.objectNames, off
	// by default). Absent: not read, or the statement is not inside one.
	Objects     []bbTopObject `json:"objects,omitempty"`
	ObjectsMore int           `json:"objectsMore,omitempty"`
}

// bbTopObject is one procedure or function. No name: the recorder's login may not see it, or it is not a plain identifier. Never guessed.
type bbTopObject struct {
	DatabaseID uint32 `json:"databaseId"`
	ObjectID   uint32 `json:"objectId"`
	Name       string `json:"name,omitempty"`
}

// bbTopObjects gives each statement the objects of the newest reading that knows it, so a procedure that was dropped and made again is not
// listed twice. readings are oldest first.
func bbTopObjects(rows []bbTopStatement, readings []blackbox.SQLSample) {
	for i := range rows {
		r := &rows[i]
		for k := len(readings) - 1; k >= 0 && len(r.Objects) == 0; k-- {
			for _, o := range readings[k].Objects {
				switch {
				case o.Hash != r.Hash:
				case len(r.Objects) == bbTopStatementObjects:
					r.ObjectsMore++
				default:
					r.Objects = append(r.Objects, bbTopObject{DatabaseID: o.DatabaseID, ObjectID: o.ObjectID, Name: o.Name})
				}
			}
		}
	}
}

type bbTopAcc struct {
	hash                       string
	cpu, elapsed, reads, execs uint64
	plans                      []bbTopPlan // every distinct plan hash, in first-seen order
	seenAt                     time.Time   // the newest "new plan seen" time; zero when none
	measured                   bool        // a row with interval figures was read (a flip row, qPlanChange, carries none)
	longest                    uint64      // the longest single run, microseconds; 0 when none was recorded
	longestNew                 bool        // a reading flagged it as a new record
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
			if q.MaxElapsedUs > a.longest {
				a.longest, a.longestNew = q.MaxElapsedUs, q.NewRecord
			} else if q.MaxElapsedUs == a.longest {
				a.longestNew = a.longestNew || q.NewRecord
			}
			a.measured = a.measured || !q.PlanChange || q.CPUUs != 0 || q.ElapsedUs != 0 || q.Reads != 0 || q.Execs != 0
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
			// A later first sample than the statement's first plan means an earlier sample carried a different plan hash. That alone
			// is not a new plan: the recorder drops a pair's row in any interval where it did not run, so a plan cached long ago that
			// runs again is only new to the window. It counts when SQL Server created it within the BL-1172 freshness window of the
			// previous sample (the recorder's own rule for qPlanChange, bbsql.FreshPlan); a flagged row is counted above.
			if len(a.plans) > 0 && t.After(a.plans[0].FirstSeen) && t.After(a.seenAt) && bbsql.FreshPlan(q.PlanCreated, prevT) {
				a.seenAt = t
			}
			a.plans = append(a.plans, bbTopPlan{PlanHash: q.PlanHash, FirstSeen: t})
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
		row := bbTopStatement{Rank: r + 1, Hash: a.hash, CPUUs: a.cpu, ElapsedUs: a.elapsed, Reads: a.reads, Execs: a.execs, Plans: a.plans,
			LongestUs: a.longest, LongestInRange: a.longest > 0 && a.longestNew}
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
