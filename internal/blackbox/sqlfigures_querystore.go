package blackbox

import (
	"strconv"

	"api-audit-explorer/internal/bbsql"
)

// The figures of the Query Store reader (BL-1172). A database is its number and a plan "db<database>_p<plan id>_<query hash>": the hash
// is the one sqlDmv.qhash uses, so the two can be laid side by side. One sample is one visit to one database. A visit that read nothing
// says why as a line of its own, so a database without plans is never a silent gap.

// queryStoreOutcomeField names the line of each outcome the recorder can write.
var queryStoreOutcomeField = map[string]string{
	bbsql.QueryStoreRead: "read", bbsql.QueryStoreOff: "off", bbsql.QueryStoreError: "error", bbsql.QueryStoreTooMany: "tooManyRights",
	bbsql.QueryStoreNoPermission: "noPermission", bbsql.QueryStoreCannotOpen: "cannotOpen", bbsql.QueryStoreNotSupported: "notSupported",
	bbsql.QueryStoreTimeout: "timeout", bbsql.QueryStoreFailed: "failed",
}

const queryStoreReadOnly = 1 // sys.database_query_store_options.actual_state

func queryStoreFigures(s *SQLSample, addItem sqlAddItem) {
	q := s.QueryStore
	if q == nil {
		return
	}
	db, _ := userDB(q.DatabaseID)
	if field := queryStoreOutcomeField[q.Outcome]; field != "" {
		weight := 2.0 // a database that could not be read is the one to look at
		if q.Outcome == bbsql.QueryStoreRead {
			weight = 0
			if *q.State == queryStoreReadOnly {
				weight = 1
				addItem("storedb", db, "queryStore."+db+".readOnly", 1, weight)
			}
		}
		addItem("storedb", db, "queryStore."+db+"."+field, 1, weight)
	}
	for _, p := range q.Plans {
		item := db + "_p" + strconv.FormatInt(p.PlanID, 10) + "_" + p.QHash
		w := float64(p.MaxUs)
		line := func(field string, v float64) { addItem("storeplan", item, "queryStore."+item+"."+field, v, w) }
		line("maxMs", w/1000)
		line("avgMs", float64(p.AvgUs)/1000)
		line("cpuMaxMs", float64(p.CPUMaxUs)/1000)
		line("cpuAvgMs", float64(p.CPUAvgUs)/1000)
		line("executions", float64(p.Execs))
		line("plansOfQuery", float64(p.PlanCount))
		forced := float64(p.Forced)
		if p.Forced == 1 && p.ForceFail != 0 {
			forced = 2
		}
		line("forced", forced)
		line("lastRunAgeSec", max(float64(s.T.Unix()-p.LastExec), 0))
	}
}

var sqlQueryStoreItemWords = map[string]string{
	"queryStore.maxMs":         "Longest single run of this plan in about the last hour, in milliseconds, from the database's own Query Store. Only the plans with the longest runs are drawn.",
	"queryStore.avgMs":         "Average run time of this plan in about the last hour, in milliseconds.",
	"queryStore.cpuMaxMs":      "Most processor time one run of this plan used in about the last hour, in milliseconds.",
	"queryStore.cpuAvgMs":      "Average processor time of a run of this plan in about the last hour, in milliseconds. Far below the run time means it was waiting.",
	"queryStore.executions":    "Runs of this plan in about the last hour (Query Store counts in blocks, one hour long unless changed).",
	"queryStore.plansOfQuery":  "Different plans of the same query that ran in about the last hour. More than 1 means the plan changed: compare their run times.",
	"queryStore.forced":        "0 when this plan is not forced, 1 when someone forced it, 2 when it is forced but SQL Server last failed to use it.",
	"queryStore.lastRunAgeSec": "Seconds between the last run of this plan and the reading.",

	"queryStore.read":          "1 when the Query Store of this database was read. With no plan lines beside it, nothing ran in the last hour.",
	"queryStore.readOnly":      "1 when Query Store has stopped collecting in this database (often because it is full), so its figures are old.",
	"queryStore.off":           "1 when Query Store turned out to be off in this database.",
	"queryStore.error":         "1 when Query Store reports an error in this database, so it was not read.",
	"queryStore.tooManyRights": "1 when this database was left out because the recorder's login has more rights there than reading needs. Take the extra rights away.",
	"queryStore.noPermission":  "1 when the recorder's login may not read Query Store in this database.",
	"queryStore.cannotOpen":    "1 when the recorder's login could not open this database.",
	"queryStore.notSupported":  "1 when this SQL Server version lacks a column the reader needs.",
	"queryStore.timeout":       "1 when Query Store took too long to answer in this database. The recorder waits longer before it tries again.",
	"queryStore.failed":        "1 when reading Query Store failed in this database for another reason.",
}

func init() {
	for k, v := range sqlQueryStoreItemWords {
		sqlItemWords[k] = v
	}
}
