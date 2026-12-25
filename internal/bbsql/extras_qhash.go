// extras_qhash.go: bb:qhash, per-query-fingerprint cost (deep profile).
//
// Source: sys.dm_exec_query_stats. Columns checked on
// https://learn.microsoft.com/en-us/sql/relational-databases/system-dynamic-management-views/sys-dm-exec-query-stats-transact-sql
// (query_hash binary(8); execution_count, total_worker_time and
// total_elapsed_time (microseconds) and total_logical_reads are cumulative
// bigint while the plan stays cached; max_elapsed_time and max_worker_time,
// also microseconds, are the longest SINGLE execution since the plan was
// cached, and creation_time is when that plan entered the cache). Permission:
// VIEW SERVER STATE (VIEW SERVER PERFORMANCE STATE on SQL Server 2022 and
// later), inside the C8 ceiling.
//
// The payload carries query and plan fingerprints (binary(8), each sent as 0x
// plus 16 hex digits), four per-interval deltas and the two running maxima
// (BL-1172): the longest single execution since the plan was cached. A plan
// recompile resets both maxima, which PlanCreated (unix seconds) exposes so a
// drop in the maximum is never mistaken for a record being "forgotten". Grouping
// and baselines use the pair, so a query with two plans has independent
// counters. No text, plan XML or handle leaves the server.
//
// Known limits, stated on purpose (live proof owed, BACKLOG BL-575):
//   - The hash is SQL Server's own query_hash, not salted: it holds no literal value, but it is the same on every server and in every case, so
//     two recordings can be matched by it, and anyone with a SQL Server can confirm a guessed query shape. A per-install salt is a later choice.
//   - Which 50 pairs it keeps (BL-816, owner decision BL-1004 D-5 of 2026-12-23, the split list): the first 25
//     places go to the pairs with the most CUMULATIVE CPU, the rest to the pairs with the most CPU per minute
//     since their plan was cached (each cached row's total_worker_time over its minutes since creation_time, at
//     least 5 minutes so a brand-new plan is not overrated, summed over the pair). Pairs that tie exactly on
//     cumulative CPU at place 25 all stay in the first part (RANK). A plan cached long ago that only now
//     becomes busy is diluted by its age and can still be missed for a while; a new pair needs one more cycle
//     to get a baseline. Rows also carry the cumulative totals (BL-816). The cost of the extra window sort that
//     the split needs is not measured; it is measured in the UK-01 read-only checks before use (decision D-3 A).
//     The fallback is a code change, not a runtime switch: if the UK-01 measurement shows a real cost, the
//     statement is switched back to today's list (a one-line change and a new release candidate), without
//     asking the owner again; Deep is not turned on with the split list until the measurement passes (see
//     stmtQHash and stmtQHashTotalCPU).
//   - A plan that leaves the cache takes its counters with it, so a hash total
//     can go DOWN. That hash is re-baselined, never reported as a negative.
//   - Plan changes (BL-1172 item 11) are read from the same 50 rows, so
//     only pairs inside those 50 are seen: a flip to a new
//     plan is seen only once the new plan climbs into those 50, and the
//     interval in which a plan appears is the first sample that holds it. A
//     flip needs the new plan's creation_time to be later than the previous
//     cycle (a plan only now entering those 50 is not a plan change); a plan
//     evicted from the cache and recompiled looks like a flip.
package bbsql

import (
	"errors"
	"reflect"
	"regexp"
	"sort"
	"time"
)

const CapQHash = 50 // bb:qhash fetches TOP 51, keeps 50

// Only these complete fragments are exempt from the query_plan substring ban,
// only for bb:qhash. The comma and newline delimit the approved identifiers.
const qPlanProjection = "CONVERT(varchar(18), query_plan_hash, 1) AS qplanhash,"
const qPlanGroup = "GROUP BY query_hash, query_plan_hash\n"

// qhashSelect is everything of bb:qhash but its order: one SELECT, TOP 51, the nine columns, the one view, the grouping. The split list
// and the fallback share it, so they can differ only in ORDER BY.
const qhashSelect = setPrefix + `SELECT TOP 51 CONVERT(varchar(18), query_hash, 1) AS qhash,
  ` + qPlanProjection + `
  SUM(execution_count) AS q_execs,
  SUM(total_worker_time) AS q_cpu_us,
  SUM(total_elapsed_time) AS q_elapsed_us,
  SUM(total_logical_reads) AS q_reads,
  MAX(max_elapsed_time) AS q_max_elapsed_us,
  MAX(max_worker_time) AS q_max_cpu_us,
  DATEDIFF_BIG(SECOND, N'19700101', DATEADD(MINUTE, DATEDIFF(MINUTE, SYSDATETIME(), SYSUTCDATETIME()), MAX(creation_time))) AS q_plan_created
FROM sys.dm_exec_query_stats
WHERE query_hash IS NOT NULL
` + qPlanGroup

// qhashOrderSplit is the D-5 split list (owner message cmsg_01DwkXosespyiK2P96Piv7XHVR4Cu1v4sHBBMNM1NSnRDp): the pairs ranked 1 to 25
// by cumulative CPU first, then the rest by CPU per minute since cached with a 300-second floor, ties by the hashes. One SELECT: the
// rank is a window function in ORDER BY (no derived table, no UNION, no projected column), and query_plan_hash is named only through
// its reviewed fragments, so the plan tie-break uses the alias qplanhash.
const qhashOrderSplit = `ORDER BY CASE WHEN RANK() OVER (ORDER BY SUM(total_worker_time) DESC) <= 25 THEN 0 ELSE 1 END,
  CASE WHEN RANK() OVER (ORDER BY SUM(total_worker_time) DESC) <= 25 THEN SUM(total_worker_time) ELSE 0 END DESC,
  SUM(CAST(total_worker_time AS float) * 60 / CASE WHEN DATEDIFF(SECOND, creation_time, SYSDATETIME()) < 300 THEN 300 ELSE DATEDIFF(SECOND, creation_time, SYSDATETIME()) END) DESC,
  query_hash, qplanhash /* unravis:bb:qhash */`

// stmtQHash is the statement sent for bb:qhash: the split list. Fallback (D-5), a code change and not a runtime switch: if the UK-01
// measurement shows a real cost (the rule is in docs/blackbox/BL-810-822-footprint.md), the statement is switched back to today's list
// (a one-line change and a new release candidate), without asking the owner again; Deep is not turned on with the split list until
// the measurement passes. The one line becomes qhashSelect + qhashOrderTotalCPU, the pinned order in
// TestXQCandidateOrderIsPinnedBL1004 follows, and the panel sentence of spec REQ-025 is reworded.
const stmtQHash = qhashSelect + qhashOrderSplit

// qhashOrderTotalCPU is the order before D-5: the 50 pairs with the most cumulative CPU. stmtQHashTotalCPU is that statement, kept
// ready (linted by TestXQSplitFallbackIsTodaysListBL1004) but not in the send policy while stmtQHash is the split list.
const (
	qhashOrderTotalCPU = `ORDER BY SUM(total_worker_time) DESC, query_hash, qplanhash /* unravis:bb:qhash */`
	stmtQHashTotalCPU  = qhashSelect + qhashOrderTotalCPU
)

// qHashRe is the accepted shape of a query hash: 0x and 16 hex digits.
var qHashRe = regexp.MustCompile(`^0x[0-9A-Fa-f]{16}$`)

var (
	errQHash     = errors.New("bbsql: invalid query hash")
	errQPlanHash = errors.New("bbsql: invalid query plan hash")
	errQHashPair = errors.New("bbsql: duplicate query and plan hash pair")
)

// qhashRaw is the cumulative input row, kept apart from the delta payload. It
// also doubles as the baseline: the longest-execution maxima and the plan
// creation time (BL-1172) need no delta, only last cycle's value to compare
// against, so Decode keeps qhashRaw itself in its baseline map.
type qhashRaw struct {
	Hash         string  `json:"qHash"`
	PlanHash     *string `json:"qPlanHash"`
	ExecsCum     uint64  `json:"qExecsCum"`
	CPUCum       uint64  `json:"qCpuUsCum"`
	ElapCum      uint64  `json:"qElapsedUsCum"`
	ReadsCum     uint64  `json:"qReadsCum"`
	MaxElapsedUs uint64  `json:"qMaxElapsedUs"`
	MaxCPUUs     uint64  `json:"qMaxCpuUs"`
	PlanCreated  int64   `json:"qPlanCreated"`
}

// QHash is the bb:qhash payload: per-interval deltas for one hash pair, with
// their cumulative totals. Older recordings and SQL NULL omit the plan hash.
//
// MaxElapsedUs and MaxCPUUs (BL-1172, microseconds) are the longest SINGLE
// execution of the pair since its plan was cached (sys.dm_exec_query_stats
// max_elapsed_time / max_worker_time), not a total or an average: they can
// show a single 40-second run that a cumulative figure would hide inside
// thousands of fast ones. PlanCreated (unix seconds) is when the plan now
// cached was created; it changing between two cycles means the plan was
// recompiled, which resets both maxima, so a drop in MaxElapsedUs is never
// reported as a record. NewRecord is true exactly when MaxElapsedUs rose
// since the previous cycle AND PlanCreated stayed the same: this interval's
// execution is the longest the cached plan has ever run. Older recordings
// carry none of these fields, which decode as zero/false.
//
// PlanChange and Plans (BL-1172 item 11) are numbers about plan hashes, never
// plan text. PlanChange is true on a pair whose plan hash has no baseline from
// the previous sample while the previous sample held a different plan hash of
// the same query hash (a flip); its interval deltas are zero (there is no
// baseline), its totals and maxima are the cumulative figures as read. It is
// never set on the first cycle, after an epoch change, or on a pair that has a
// baseline. Plans is how many distinct plan hashes the query hash has in this
// sample, set on every emitted row of that hash and only when it is 2 or more.
// Both are seen only for pairs inside the 50 the statement keeps (the split
// list: 25 by cumulative CPU, the rest by CPU per minute since cached), so a
// flip shows once the new plan is in that set; a plan evicted and recompiled looks
// like a flip. Older recordings carry neither, which decode as false/zero.
type QHash struct {
	Hash         string `json:"qHash"`
	PlanHash     string `json:"qPlanHash,omitempty"`
	Execs        uint64 `json:"qExecs"`
	CPUUs        uint64 `json:"qCpuUs"`
	ElapsedUs    uint64 `json:"qElapsedUs"`
	Reads        uint64 `json:"qReads"`
	ExecsCum     uint64 `json:"qExecsCum"`
	CPUUsCum     uint64 `json:"qCpuUsCum"`
	ElapsedUsCum uint64 `json:"qElapsedUsCum"`
	ReadsCum     uint64 `json:"qReadsCum"`
	MaxElapsedUs uint64 `json:"qMaxElapsedUs,omitempty"`
	MaxCPUUs     uint64 `json:"qMaxCpuUs,omitempty"`
	PlanCreated  int64  `json:"qPlanCreated,omitempty"`
	NewRecord    bool   `json:"qNewRecord,omitempty"`
	PlanChange   bool   `json:"qPlanChange,omitempty"`
	Plans        int    `json:"qPlans,omitempty"`
}

type qhashPair struct{ query, plan string }

type qhashSampler struct {
	prev          map[qhashPair]qhashRaw
	obs           Observation
	baselineEpoch uint64
	// prevTime is the observation time of the previous cycle: a plan counts as a new plan only when it was created since then.
	prevTime time.Time
}

func (qhashSampler) ID() string              { return "bb:qhash" }
func (qhashSampler) Kind() string            { return "qhash" }
func (qhashSampler) Interval() time.Duration { return ExtraEvery5m }

func (s *qhashSampler) Observe(o Observation) { s.obs = o }

// Decode follows the bb:latches rules: the first cycle after startup or an
// epoch change only baselines; a hash with no baseline, or whose counters went
// backwards (a plan left the cache, so the interval is unknown), baselines
// without emitting; an idle hash is dropped; an empty reply clears every
// baseline. The map is rebuilt from this cycle's cap-limited rows, so it cannot
// grow. Output is ordered by CPU this interval, largest first; each row also
// carries the cumulative totals it was computed from.
//
// NewRecord (BL-1172) is computed only for a row that is emitted at all: a
// pair skipped by the rules above (first cycle, no baseline, counters
// backwards) carries no record flag, though it is still baselined for its
// maxima like every other field. A pair whose plan was recompiled (PlanCreated
// changed) is simply re-baselined at its new maxima; the engine reset them, so
// a lower maximum is never reported as a regression.
//
// PlanChange and Plans (BL-1172 item 11) need no new column: a pair with a
// plan hash and no baseline, on a cycle that is not the first, whose query hash
// had another non-empty plan hash in the previous sample, is emitted with zero
// deltas and PlanChange instead of being skipped. Plans counts the pairs with a
// non-empty plan hash per query hash in this cycle's rows.
func (s *qhashSampler) Decode(rows []Row) (any, bool, error) {
	var cur []qhashRaw
	truncated, err := decodeRows(rows, &cur, CapQHash)
	if err != nil {
		return nil, false, err
	}
	next := make(map[qhashPair]qhashRaw, len(cur))
	first := s.prev == nil || s.baselineEpoch != s.obs.Epoch
	out := make([]QHash, 0, len(cur))
	// Query hashes that had a non-empty plan hash in the previous sample, and how many plan hashes each has in this one.
	var hadPlan map[string]bool
	if !first {
		hadPlan = make(map[string]bool, len(s.prev))
		for k := range s.prev {
			if k.plan != "" {
				hadPlan[k.query] = true
			}
		}
	}
	plans := make(map[string]int, len(cur))
	for _, r := range cur {
		if !qHashRe.MatchString(r.Hash) {
			return nil, false, errQHash
		}
		var plan string
		if r.PlanHash != nil {
			plan = *r.PlanHash
			if !qHashRe.MatchString(plan) {
				return nil, false, errQPlanHash
			}
		}
		key := qhashPair{query: r.Hash, plan: plan}
		if _, dup := next[key]; dup {
			return nil, false, errQHashPair
		}
		next[key] = r
		if plan != "" {
			plans[r.Hash]++
		}
		if first {
			continue
		}
		p, ok := s.prev[key]
		// A plan that is only now climbing into those 50 was not "changed to": it must have been created since the previous cycle
		// (creation_time within planFreshWindow of the previous cycle), else the query did not change plan, the row is only new to this list.
		if !ok && plan != "" && hadPlan[r.Hash] && FreshPlan(r.PlanCreated, s.prevTime) {
			// A flip: the query hash ran a different plan last sample. No baseline, so no interval figures.
			out = append(out, QHash{
				Hash: r.Hash, PlanHash: plan,
				ExecsCum: r.ExecsCum, CPUUsCum: r.CPUCum, ElapsedUsCum: r.ElapCum, ReadsCum: r.ReadsCum,
				MaxElapsedUs: r.MaxElapsedUs, MaxCPUUs: r.MaxCPUUs, PlanCreated: r.PlanCreated,
				PlanChange: true,
			})
			continue
		}
		if !ok || r.ExecsCum < p.ExecsCum || r.CPUCum < p.CPUCum || r.ElapCum < p.ElapCum || r.ReadsCum < p.ReadsCum {
			continue
		}
		d := QHash{
			Hash: r.Hash, PlanHash: plan, Execs: r.ExecsCum - p.ExecsCum, CPUUs: r.CPUCum - p.CPUCum,
			ElapsedUs: r.ElapCum - p.ElapCum, Reads: r.ReadsCum - p.ReadsCum,
			ExecsCum: r.ExecsCum, CPUUsCum: r.CPUCum, ElapsedUsCum: r.ElapCum, ReadsCum: r.ReadsCum,
			MaxElapsedUs: r.MaxElapsedUs, MaxCPUUs: r.MaxCPUUs, PlanCreated: r.PlanCreated,
		}
		if r.PlanCreated == p.PlanCreated && r.MaxElapsedUs > p.MaxElapsedUs {
			d.NewRecord = true
		}
		if !d.NewRecord && d.Execs == 0 && d.CPUUs == 0 && d.ElapsedUs == 0 && d.Reads == 0 {
			continue
		}
		out = append(out, d)
	}
	s.prev = next
	s.baselineEpoch = s.obs.Epoch
	s.prevTime = s.obs.Time
	for i := range out {
		if n := plans[out[i].Hash]; n >= 2 {
			out[i].Plans = n
		}
	}
	if len(out) == 0 {
		return nil, truncated, nil
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CPUUs > out[j].CPUUs })
	return out, truncated, nil
}

// planFreshWindow is how long before the previous cycle a plan may have been created and still count as a change. The sampler only
// sees the 50 pairs of its split list (25 by cumulative CPU, the rest by CPU per minute since cached), and a new plan can take several
// cycles to enter it (a new plan's total starts at zero); 30 minutes covers that climb and also absorbs a clock difference between this
// host and the SQL Server. The answer's row time is when the sampler first saw the plan, never earlier than the real change; the plan's
// creation time is carried in the row.
const planFreshWindow = 30 * time.Minute

// FreshPlan reports whether a plan created at planCreated (unix seconds) was created within planFreshWindow of prev, the previous
// cycle's time (or later). Unknown on either side (no creation time, no previous cycle time) is not fresh: a flip is never claimed
// without the evidence. The recorder uses it for qPlanChange; the series answer's "new plan seen" (BL-1004) uses the same rule.
func FreshPlan(planCreated int64, prev time.Time) bool {
	return planCreated > 0 && !prev.IsZero() && planCreated >= prev.Add(-planFreshWindow).Unix()
}

func init() {
	// BL-1172 item 11: qPlanChange and qPlans are computed by Decode from the baseline map, not read from SQL, so no column is added
	// below and the statement is unchanged. The reader (internal/blackbox decodeSQLLine, strictJSON into QHash) accepts them because
	// they are QHash fields; an OLDER reader refuses a line carrying them as sqlLineBad, the same cross-version limit the BL-1172
	// longest-execution fields had.
	registerExtraStatementFrags("bb:qhash", stmtQHash, CapQHash, "sys.dm_exec_query_stats", []string{qPlanProjection, qPlanGroup})
	registerExtraColumns(map[string]string{
		"qhash": "qHash", "qplanhash": "qPlanHash", "q_execs": "qExecsCum", "q_cpu_us": "qCpuUsCum",
		"q_elapsed_us": "qElapsedUsCum", "q_reads": "qReadsCum",
		"q_max_elapsed_us": "qMaxElapsedUs", "q_max_cpu_us": "qMaxCpuUs", "q_plan_created": "qPlanCreated",
	})
	registerExtraRowSpec(reflect.TypeOf(qhashRaw{}), rowSpec{cols: map[string]colRule{
		"qHash": req(), "qPlanHash": {nullable: true}, "qExecsCum": req(), "qCpuUsCum": req(), "qElapsedUsCum": req(), "qReadsCum": req(),
		"qMaxElapsedUs": req(), "qMaxCpuUs": req(), "qPlanCreated": req(),
	}})
	RegisterExtraFactory(TierDeep, func() Sampler { return &qhashSampler{} })
}
