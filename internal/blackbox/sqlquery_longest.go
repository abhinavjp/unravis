package blackbox

import "api-audit-explorer/internal/bbsql"

// SQLQueryLongestFigures turns the longest-single-execution fields of one bb:qhash pair (BL-1172) into named numbers, so the chart
// series (internal/server) and the one-shot ops reader (internal/clioffline) name and compute them alike. qMaxElapsedUs and
// qMaxCpuUs are the longest single execution of the pair since its plan was cached (sys.dm_exec_query_stats max_elapsed_time /
// max_worker_time, microseconds); a plan recompile resets them, and qPlanCreated (unix seconds) says when the plan now cached was
// created. qNewRecord is 1 when this interval's execution beat every earlier one since that same plan was cached, 0 when the pair
// carries the longest-execution fields but this interval did not set a new record, and absent entirely for a recording from before
// these fields existed. Every value is omitted when the pair carries no longest-execution data at all (an old recording).
func SQLQueryLongestFigures(q bbsql.QHash) map[string]float64 {
	f := map[string]float64{}
	if q.MaxElapsedUs != 0 {
		f["qMaxElapsedUs"] = float64(q.MaxElapsedUs)
		if q.NewRecord {
			f["qNewRecord"] = 1
		} else {
			f["qNewRecord"] = 0
		}
	}
	// A zero longest CPU time is a real reading (a sub-millisecond natively compiled query), so it is kept whenever the pair
	// carries any longest-execution data at all.
	if q.MaxCPUUs != 0 || q.MaxElapsedUs != 0 || q.PlanCreated != 0 {
		f["qMaxCpuUs"] = float64(q.MaxCPUUs)
	}
	if q.PlanCreated != 0 {
		f["qPlanCreated"] = float64(q.PlanCreated)
	}
	return f
}

// How many pairs of the sqlDmv.qhash group carry which lines. A pair has 8 cost lines, up to 4 longest-execution lines and up to 2
// plan lines, and the CLI and MCP cap is 40 lines, so the group serves the cost of the SQLQueryCostPairs busiest pairs by CPU (3 x 8 =
// 24 lines), picked on their own the longest-execution lines of the SQLQueryLongestPairs pairs with the longest single execution
// (3 x up to 4 = 12) and the plan lines of the SQLQueryPlanPairs pairs with a plan change or several plans (2 x up to 2 = 4): 40 in
// all. The three sets are chosen apart on purpose: a query that ran long because it was blocked or waiting uses little CPU and would
// never be among the busiest by CPU, yet it is the one the investigator needs; the same holds for a quiet pair that flipped plan.
const (
	SQLQueryCostPairs    = 3
	SQLQueryLongestPairs = 3
	SQLQueryPlanPairs    = 2
)

// SQLQueryPlanFigures turns the plan fields of one bb:qhash pair (BL-1172 item 11) into named numbers, for both doors. qPlanChange is
// 1 when this plan hash appeared since the last sample for a query hash that had a different plan, 0 when the pair is only listed
// because its query has several plans; qPlans is how many plan hashes the query hash has cached in the sample, only when 2 or more.
// Numbers only, never plan text. The map is empty when the pair carries neither.
func SQLQueryPlanFigures(q bbsql.QHash) map[string]float64 {
	f := map[string]float64{}
	if q.PlanChange || q.Plans >= 2 {
		if q.PlanChange {
			f["qPlanChange"] = 1
		} else {
			f["qPlanChange"] = 0
		}
	}
	if q.Plans >= 2 {
		f["qPlans"] = float64(q.Plans)
	}
	return f
}

// SQLQueryPlanRank orders pairs for the plan lines: a pair with a plan change comes before one that merely has several plans, then
// the larger number of plans. A pair with neither ranks 0 and is never picked. Both doors rank with this one function.
func SQLQueryPlanRank(q bbsql.QHash) float64 {
	if !q.PlanChange && q.Plans < 2 {
		return 0
	}
	r := 0.0
	if q.Plans >= 2 {
		r = float64(q.Plans)
	}
	if q.PlanChange {
		r += 1e6
	}
	return r
}

// SQLQueryLongestRank orders pairs for the longest-execution lines: a pair that set a new record in the sample comes first, then the
// longest maximum. A pair with no longest-execution data ranks 0 and is never picked. Both doors rank with this one function.
func SQLQueryLongestRank(q bbsql.QHash) float64 {
	if q.MaxElapsedUs == 0 {
		return 0
	}
	r := float64(q.MaxElapsedUs)
	if q.NewRecord {
		r += 1e15 // above any real maximum (1e15 microseconds is about 31 years)
	}
	return r
}

// SQLQueryCostFigures turns one bb:qhash pair into its interval and cumulative cost lines, for both doors. A plan-change row has no
// baseline, so it has no interval figures: those lines are left out (a reading not taken is absent, never 0) and only the cumulative
// totals as read are given.
func SQLQueryCostFigures(q bbsql.QHash) map[string]float64 {
	f := map[string]float64{
		"qExecsCum":     float64(q.ExecsCum),
		"qCpuUsCum":     float64(q.CPUUsCum),
		"qElapsedUsCum": float64(q.ElapsedUsCum),
		"qReadsCum":     float64(q.ReadsCum),
	}
	if !q.PlanChange {
		f["qExecs"] = float64(q.Execs)
		f["qCpuUs"] = float64(q.CPUUs)
		f["qElapsedUs"] = float64(q.ElapsedUs)
		f["qReads"] = float64(q.Reads)
	}
	return f
}
