package server

import (
	"strings"

	"api-audit-explorer/internal/blackbox"
)

// The SQL extras as chart lines (GAP-10, BL-792): memory, memory grants, worker, session and transaction pressure, pending disk I/O,
// latches, Resource Governor pools, availability-group queues and the SQL Server performance counters. They are drawn only when the
// request names their sub-selector (sqlGroups), so the answer of the screen is the same as before and a window of counters is not decoded
// into memory for nobody. The figures are made by blackbox.SQLExtraFigures, the same code the one-shot ops reader uses, so one name means one
// thing on every door. Numbers only: no query text, login, host, program or database name.
//
// Keys are "sqlDmv.<family>[.<item>].<field>". The things that get lines of their own (the busiest memory clerks, latch classes, pools and
// availability databases) are chosen over the whole window and capped, so a long window cannot make a thousand lines. A reading the service
// did not take is absent, never 0.

// addSQLExtraSeries adds the extras that were asked for. in.Families says which; none adds nothing.
func addSQLExtraSeries(bk *bbBuckets, in *bbSQLRead) {
	if in == nil || len(in.Families) == 0 {
		return
	}
	figs := make([][]blackbox.SQLFig, len(in.Samples))
	weights := map[string]map[string]float64{}
	for i := range in.Samples {
		s := &in.Samples[i]
		if !blackbox.SQLExtraFigureKind(s.Kind) || (s.Kind == "requests" && !in.Families["headBlocker"] && !in.Families["maint"]) ||
			(s.Kind == "waits" && !in.Families["waitTotals"]) {
			continue // these samples only feed the named families; do not decode them for the other extras
		}
		for _, f := range blackbox.SQLExtraFigures(s) {
			fam, _, _ := strings.Cut(f.Key, ".")
			if !in.Families[fam] {
				continue
			}
			figs[i] = append(figs[i], f)
			if f.Dim != "" {
				if weights[f.Dim] == nil {
					weights[f.Dim] = map[string]float64{}
				}
				// Query Store readings are overlapping windows of the same hour: adding them up would rank a plan by how often it was
				// read, not by how long it ran.
				if f.Dim == "storeplan" || f.Dim == "storedb" {
					weights[f.Dim][f.Item] = max(weights[f.Dim][f.Item], f.Weight)
				} else {
					weights[f.Dim][f.Item] += f.Weight
				}
			}
		}
	}
	keep := map[string]map[string]bool{}
	for dim, w := range weights {
		keep[dim] = blackbox.SQLTopItems(w, blackbox.SQLDimCap(dim))
	}
	for i := range in.Samples {
		s := in.Samples[i]
		seen := map[string]bool{}
		for _, f := range figs[i] {
			if f.Dim != "" && !keep[f.Dim][f.Item] {
				continue
			}
			seen[f.Key] = true
			bk.add(bbDmvGroup+"."+f.Key, s.T, f.Val)
		}
		// A latch class that waited in some other reading and is not in this one, which has rows and was not cut, waited 0 here: the
		// service writes no row for a class with no new wait. A reading with no rows is a first or idle one and stays missing.
		if s.Kind == "latches" && in.Families["latches"] && len(s.Latches) > 0 && !s.Truncated {
			for class := range keep["latch"] {
				for _, field := range []string{"waits", "waitMs"} {
					if key := "latches." + class + "." + field; !seen[key] {
						bk.add(bbDmvGroup+"."+key, s.T, 0)
					}
				}
			}
		}
	}
}
