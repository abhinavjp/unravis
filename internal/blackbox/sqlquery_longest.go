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
