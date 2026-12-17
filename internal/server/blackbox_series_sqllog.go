package server

import (
	"strconv"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// The SQL error log rows of the series (review R-03). The recorder writes sqlLog.errors[] and sqlLog.health[] as rows of
// one instance each: a kind, an error or message number and a count. The generic walk keyed those rows by instance alone
// and averaged every numeric field per bucket, so an error 823 and a backup message 18264 in one bucket came out as
// "number 9543.5" with a count of 1. Here the number is an identity: it goes into the line key, never into a value, and
// the count is SUMMED per bucket (bbBuckets.addSum), so two entries in one bucket read 2.
//
// Lines (unit count, summed per bucket):
//
//	sqlLog.<instance>.error.<number>.count    "Error: N, Severity: S, State: T" lines of error N
//	sqlLog.<instance>.message.<number>.count  allowlisted informational messages (blackbox.SQLLogKindMessage)
//	sqlLog.<instance>.startup.count, .shutdown.count, .slowio.count
//	sqlLog.<instance>.health.<kind>.count     system_health events of one kind
//
// and sqlLog.<instance>.health.<kind>.maxMs, the longest wait or stall named (a measurement: averaged, its highest is the
// longest). Severity, state, database id and the slow I/O limit are identities or details, not measurements: they are not
// lines. Kind words come from a fixed set (anything else reads "other"), so a hostile file cannot invent a key shape.

// bbSQLLogKinds are the ERRORLOG kinds the recorder writes, and whether their rows carry a number.
var bbSQLLogKinds = map[string]bool{
	blackbox.SQLLogKindError: true, blackbox.SQLLogKindMessage: true,
	blackbox.SQLLogKindStartup: false, blackbox.SQLLogKindShutdown: false, blackbox.SQLLogKindSlowIO: false,
}

var bbSQLHealthKinds = map[string]string{
	blackbox.SQLHealthDeadlock: "deadlocks", blackbox.SQLHealthLongWait: "long waits", blackbox.SQLHealthNonYield: "non-yielding schedulers",
	blackbox.SQLHealthSlowIO: "slow I/O reports", blackbox.SQLHealthError: "errors",
}

// bbSQLLogMessageWords say in plain words what each allowlisted message number means (sqllog_errorlog.go, sqlLogMessages).
var bbSQLLogMessageWords = map[uint32]string{
	17890: "SQL Server memory paged out",
	3197:  "I/O frozen for a snapshot backup",
	3198:  "I/O resumed after a snapshot backup",
	17883: "non-yielding worker",
	17884: "new queries not picked up by a worker",
	17887: "non-yielding I/O completion listener",
	17888: "all schedulers appear deadlocked",
	17891: "non-yielding resource monitor",
	844:   "buffer latch wait timed out",
	5144:  "file autogrow cancelled or timed out",
	5145:  "file autogrow completed",
	18264: "database backed up",
	18265: "log backed up",
}

// addSQLLogSeries adds the error log and system_health rows of one sample at time t, and the plain label of each line.
func addSQLLogSeries(bk *bbBuckets, labels map[string]string, t time.Time, g *blackbox.SQLLogGroup) {
	if g == nil {
		return
	}
	for _, e := range g.Errors {
		if e.Instance == "" {
			continue
		}
		kind := e.Kind
		numbered, known := bbSQLLogKinds[kind]
		if !known {
			kind = "other"
		}
		key := "sqlLog." + e.Instance + "." + kind
		label := ""
		switch {
		case numbered && e.Number != 0:
			n := strconv.FormatUint(uint64(e.Number), 10)
			key += "." + n
			if kind == blackbox.SQLLogKindError {
				label = "SQL Server error " + n + " in the error log"
			} else if w, ok := bbSQLLogMessageWords[e.Number]; ok {
				label = "SQL Server message " + n + " (" + w + ") in the error log"
			} else {
				label = "SQL Server message " + n + " in the error log"
			}
		case kind == blackbox.SQLLogKindStartup:
			label = "SQL Server starts in the error log"
		case kind == blackbox.SQLLogKindShutdown:
			label = "SQL Server shutdowns in the error log"
		case kind == blackbox.SQLLogKindSlowIO:
			label = "Slow I/O occurrences (message 833) in the error log"
		default:
			label = "Other SQL Server error log entries"
		}
		key += ".count"
		bk.addSum(key, t, float64(e.Count))
		labels[key] = label + ", entries per bucket (summed): " + e.Instance
	}
	for _, h := range g.Health {
		if h.Instance == "" {
			continue
		}
		kind, words := h.Kind, bbSQLHealthKinds[h.Kind]
		if words == "" {
			kind, words = "other", "other events"
		}
		base := "sqlLog." + h.Instance + ".health." + kind
		bk.addSum(base+".count", t, float64(h.Count))
		labels[base+".count"] = "SQL Server system_health " + words + ", events per bucket (summed): " + h.Instance
		if h.MaxMs > 0 {
			bk.add(base+".maxMs", t, float64(h.MaxMs))
			labels[base+".maxMs"] = "SQL Server system_health " + words + ", longest named: " + h.Instance
		}
	}
}
