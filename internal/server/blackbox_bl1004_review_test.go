package server

import (
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// BL-1004 P-01 review fixes (2026-12-22): "new plan seen" needs a fresh plan, a file time covers only its own instance's counter, a
// statement with only flip rows is not ranked, and a SQL read that stopped early says cut. Synthetic rows only.

// The recorder drops a pair's row in any interval where it did not run (bbsql qhashSampler.Decode), so a plan that was cached long
// ago and runs again later is new to the window, not new to SQL Server. Only a plan created inside the BL-1172 freshness window of the
// previous sample (bbsql.FreshPlan), or one the recorder flagged (qPlanChange), counts as a new plan seen.
func TestBL1004PlanSeenNeedsAFreshPlan(t *testing.T) {
	old, fresh := bl1004Hash(1), bl1004Hash(2)
	p1, p2 := bl1004Hash(0x101), bl1004Hash(0x102)
	samples := []blackbox.SQLSample{
		{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{
			{Hash: old, PlanHash: p1, CPUUs: 10, Plans: 2},
			{Hash: fresh, PlanHash: p1, CPUUs: 10}}},
		{T: at(30), Kind: "qhash", QHashes: []bbsql.QHash{
			// Cached 72 hours ago, quiet until now: not a new plan.
			{Hash: old, PlanHash: p2, CPUUs: 10, PlanCreated: at(30).Add(-72 * time.Hour).Unix(), Plans: 2},
			// Created between the two samples: a new plan.
			{Hash: fresh, PlanHash: p2, CPUUs: 10, PlanCreated: at(28).Unix(), Plans: 2}}},
	}
	rows, _ := bbTopStatements(samples)
	by := map[string]bbTopStatement{}
	for _, r := range rows {
		by[r.Hash] = r
	}
	if o := by[old]; o.PlanSeen || o.PlanSeenAt != nil || len(o.Plans) != 2 {
		t.Fatalf("an old cached plan that ran again = %+v, want both plans listed and no new plan seen", o)
	}
	if f := by[fresh]; !f.PlanSeen || f.PlanSeenAt == nil || !f.PlanSeenAt.Equal(at(30)) {
		t.Fatalf("a plan created inside the window = %+v, want a new plan seen at minute 30", f)
	}
}

// The hourly deadlock file is read from the one instance the SQL service watches (probe.instance; the default instance when no
// instance or port is set). Its time suppresses the counter marker of that instance only: another instance's counter that counted a
// deadlock in the same interval is a different deadlock and keeps its deadlock-seen marker.
func TestBL1004FileTimeSuppressesOnlyTheSameInstance(t *testing.T) {
	host := make([]blackbox.Sample, 0, 11)
	for m := 0; m <= 10; m++ {
		var def, named float64
		if m == 8 {
			def, named = 1.0/60, 1.0/60 // one deadlock each in the minute's reading
		}
		host = append(host, blackbox.Sample{V: 1, Run: "r", Seq: uint64(m + 1), T: at(m), SQLHost: &blackbox.SQLHostGroup{Instances: []blackbox.SQLHostInstance{
			{Instance: "MSSQLSERVER", DeadlocksPerSec: bl1004Counter(def)}, {Instance: "SQL2022", DeadlocksPerSec: bl1004Counter(named)}}}})
	}
	sql := &bbSQLRead{Samples: []blackbox.SQLSample{bl1004Deadlocks(at(10), at(7).Add(30*time.Second))}}
	// The service watches the default instance: the file time covers its counter; SQL2022's counter gives a marker of its own.
	a := bl1004Answer(blackbox.Manifest{}, host, sql)
	if seen := bl1004Marks(a, bbMarkDeadlockSeen); len(seen) != 1 || !seen[0].Equal(at(8)) {
		t.Fatalf("default instance watched: deadlock-seen = %v, want minute 8 for the other instance", seen)
	}
	// The service watches SQL2022 (named the other case): the same holds the other way round.
	a = bl1004Answer(blackbox.Manifest{Probe: blackbox.Probe{Instance: "sql2022"}}, host, sql)
	if seen := bl1004Marks(a, bbMarkDeadlockSeen); len(seen) != 1 {
		t.Fatalf("SQL2022 watched: deadlock-seen = %v, want minute 8 for the default instance", seen)
	}
	// Only one instance counted: its file time covers it, no counter marker.
	one := bl1004Host(10, true, map[int]float64{8: 1.0 / 60})
	if seen := bl1004Marks(bl1004Answer(blackbox.Manifest{}, one, sql), bbMarkDeadlockSeen); len(seen) != 0 {
		t.Fatalf("same instance: deadlock-seen = %v, want none", seen)
	}
	// A service reached by port only: its instance is not known, so the file time may be either instance's deadlock. It is taken
	// off the reading's total once (BL-1004 D-2): two counted, one exact, so the reading stands for about 1 more.
	pa := bl1004Answer(blackbox.Manifest{Probe: blackbox.Probe{Port: 1533}}, host, sql)
	if seen := bl1004Marks(pa, bbMarkDeadlockSeen); len(seen) != 1 || !seen[0].Equal(at(8)) || bl1004About(pa, at(8)) != 1 {
		t.Fatalf("port only: deadlock-seen = %v (about %d), want minute 8 with about 1", seen, bl1004About(pa, at(8)))
	}
}

// A statement whose only rows in the window are flip rows (qPlanChange, which carry no interval figures) has no measured time
// here: it is not ranked as a CPU of 0 under state rows.
func TestBL1004FlipOnlyStatementIsNotRanked(t *testing.T) {
	busy, flipOnly := bl1004Hash(1), bl1004Hash(2)
	p1 := bl1004Hash(0x101)
	samples := []blackbox.SQLSample{
		{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{
			{Hash: busy, PlanHash: p1, CPUUs: 500, Execs: 2},
			{Hash: flipOnly, PlanHash: p1, PlanChange: true, PlanCreated: at(4).Unix(), Plans: 2, CPUUsCum: 9000}}},
	}
	rows, state := bbTopStatements(samples)
	if state != bbSQLStateRows || len(rows) != 1 || rows[0].Hash != busy {
		t.Fatalf("state %s rows %+v, want only the measured statement", state, rows)
	}
	only := []blackbox.SQLSample{{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{
		{Hash: flipOnly, PlanHash: p1, PlanChange: true, PlanCreated: at(4).Unix(), Plans: 2}}}}
	if rows, state = bbTopStatements(only); state != bbSQLStateNone || len(rows) != 0 {
		t.Fatalf("flip rows only: state %s rows %+v, want none", state, rows)
	}
}

// A SQL read stopped by its byte, line or hour limit holds a shorter span than the window: the totals are low, so the state is
// cut (REQ-043: "Some readings were cut, so these totals are lower than the real ones"), not rows.
func TestBL1004LimitedReadSaysCut(t *testing.T) {
	row := []bbsql.QHash{{Hash: bl1004Hash(1), CPUUs: 1}}
	for _, c := range []struct {
		name string
		in   *bbSQLRead
	}{
		{"limited", &bbSQLRead{Samples: []blackbox.SQLSample{{T: at(1), Kind: "qhash", QHashes: row}}, Report: blackbox.SQLReadReport{Limited: true}}},
		{"failed part way", &bbSQLRead{Samples: []blackbox.SQLSample{{T: at(1), Kind: "qhash", QHashes: row}}, Failed: true}},
	} {
		a := bl1004Answer(blackbox.Manifest{}, bl1004Host(1, false, nil), c.in)
		if a.SQL.TopStatementsState != bbSQLStateCut || len(a.SQL.TopStatements) != 1 {
			t.Errorf("%s: state %q rows %d, want cut and the row", c.name, a.SQL.TopStatementsState, len(a.SQL.TopStatements))
		}
	}
}
