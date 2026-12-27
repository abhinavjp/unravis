package bbsql

import (
	"math"
	"strings"
	"testing"
)

// BL-1591: the incident figures added to existing readings. A figure the server does not give, or gives outside its range, is absent
// and never costs the figures beside it.

func waitsCycle(allMs, allTasks any, entries ...waitsFixture) []Row {
	rows := waitsRows(entries...)
	for _, r := range rows {
		r["wait_all_ms"], r["wait_all_tasks"] = allMs, allTasks
	}
	return rows
}

func TestWaitsTotalOverAllTypes(t *testing.T) {
	s := &waitsSampler{}
	step := func(name string, rows []Row, want ...Waits) {
		t.Helper()
		payload, _, err := s.Decode(rows)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got []Waits
		if payload != nil {
			got = payload.([]Waits)
		}
		if !waitsDeltasEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
		for _, w := range got {
			if !ValidWaits(w) {
				t.Errorf("%s: the reader refuses %+v", name, w)
			}
		}
	}
	step("baseline", waitsCycle(int64(1000), int64(100), waitsFixture{"THREADPOOL", 0, 0}, waitsFixture{"WRITELOG", 500, 5}))
	step("a watched type waits for the first time", waitsCycle(int64(1900), int64(130), waitsFixture{"THREADPOOL", 700, 2}, waitsFixture{"WRITELOG", 500, 5}),
		Waits{WaitType: "THREADPOOL", DeltaMs: 700, DeltaTasks: 2}, Waits{WaitType: WaitTypeAll, DeltaMs: 900, DeltaTasks: 30})
	step("nothing waited is a real zero", waitsCycle(int64(1900), int64(130), waitsFixture{"THREADPOOL", 700, 2}, waitsFixture{"WRITELOG", 500, 5}),
		Waits{WaitType: WaitTypeAll})
	step("cleared", waitsCycle(int64(20), int64(1), waitsFixture{"THREADPOOL", 0, 0}, waitsFixture{"WRITELOG", 20, 1}), Waits{WaitType: WaitTypeAll, Cleared: 1})
	step("after it", waitsCycle(int64(50), int64(3), waitsFixture{"THREADPOOL", 0, 0}, waitsFixture{"WRITELOG", 40, 2}),
		Waits{WaitType: "WRITELOG", DeltaMs: 20, DeltaTasks: 1}, Waits{WaitType: WaitTypeAll, DeltaMs: 30, DeltaTasks: 2})
	step("cleared, and more waits since than there were before", waitsCycle(int64(90), int64(9), waitsFixture{"THREADPOOL", 0, 0}, waitsFixture{"WRITELOG", 10, 1}),
		Waits{WaitType: WaitTypeAll, Cleared: 1})
	step("a total out of range costs only itself", waitsCycle(int64(-1), int64(10), waitsFixture{"WRITELOG", 15, 2}), Waits{WaitType: "WRITELOG", DeltaMs: 5, DeltaTasks: 1})
	step("no total to subtract from", waitsCycle(int64(200), int64(20), waitsFixture{"WRITELOG", 16, 3}), Waits{WaitType: "WRITELOG", DeltaMs: 1, DeltaTasks: 1})
	s.Observe(Observation{Epoch: 9}) // a restart or a gap is not a clear
	step("another epoch", waitsCycle(int64(1), int64(1), waitsFixture{"WRITELOG", 1, 1}))

	for _, bad := range []Waits{{WaitType: "WRITELOG", Cleared: 1}, {WaitType: WaitTypeAll, Cleared: 2}, {WaitType: WaitTypeAll, Cleared: 1, DeltaMs: 4}} {
		if ValidWaits(bad) {
			t.Errorf("the reader accepts %+v", bad)
		}
	}
}

func TestWatchedWaitsComeFirstWhateverTheirSize(t *testing.T) {
	if strings.Count(stmtWaits, watchedWaitList) != 2 || strings.Count(watchedWaitList, "N'") != CapWaits-20 {
		t.Errorf("the watched types must pass the filter and sort first, and leave 20 rows for the others: %s", stmtWaits)
	}
	if !strings.Contains(stmtMemClerks, "ORDER BY CASE WHEN type IN (N'USERSTORE_TOKENPERM', N'MEMORYCLERK_XTP') THEN 0") || CapMemClerks != 12 {
		t.Errorf("the two watched clerks must sort first and leave 10 rows for the others: %s", stmtMemClerks)
	}
}

func TestIncidentFiguresOutOfRangeAreAbsent(t *testing.T) {
	type figure struct {
		kind, col string
		base      Row
		ok        int64
		key       string
	}
	grants := func() Row {
		return xbRow("grants_total", int64(3), "grants_waiting", int64(1), "grants_requested_kb", int64(900), "grants_granted_kb", int64(500), "grants_used_kb", int64(10), "grants_max_wait_ms", int64(7))
	}
	for _, f := range []figure{
		{"grants", "grants_max_granted_kb", grants(), 400, "grantsMaxGrantedKb"},
		{"grants", "grants_max_requested_kb", grants(), 600, "grantsMaxRequestedKb"},
		{"trans", "trans_implicit", xbRow("trans_open", int64(3), "trans_oldest_sec", int64(9), "trans_rolling_back", int64(0)), 2, "transImplicit"},
		{"conns", "conns_idle_tran", xbRow("conns_total", int64(9), "conns_user", int64(8), "conns_running", int64(1), "conns_sleeping", int64(7),
			"conns_in_tran", int64(3), "conns_idle_tran_sec", int64(60)), 2, "connsIdleTran"},
	} {
		for _, c := range []struct {
			v    any
			kept bool
		}{{f.ok, true}, {int64(0), true}, {nil, false}, {int64(-1), false}, {int64(math.MinInt64), false}} {
			row := Row{}
			for k, v := range f.base {
				row[k] = v
			}
			row[f.col] = c.v
			got, _, err := xbSampler(t, f.kind).Decode([]Row{row})
			if err != nil {
				t.Errorf("%s = %v cost the reading: %v", f.col, c.v, err)
				continue
			}
			if s := xbMarshal(t, got); strings.Contains(s, `"`+f.key+`":`) != c.kept {
				t.Errorf("%s = %v: %s", f.col, c.v, s)
			}
		}
	}
	for name, valid := range map[string]bool{
		"grant":    ValidGrants(Grants{GrantedKb: 5, MaxGrantedKb: ptr(uint64(6))}),
		"implicit": ValidTrans(Trans{Open: 1, Implicit: ptr(uint32(2))}),
		"idle":     ValidConns(Conns{Total: 5, User: 5, Sleeping: 1, InTran: 4, IdleTran: ptr(uint32(2))}),
	} {
		if valid {
			t.Errorf("the reader accepts a part larger than its whole: %s", name)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestRequestsRollback(t *testing.T) {
	row := func(ops, pct any) Row {
		r := requestsSampleRow("RUNNING", 3, 900, 0, 0, 0)
		r["rollback_ops"], r["rollback_pct"] = ops, pct
		return r
	}
	got, err := decodeBlocker(t, row(int64(2), 54.9))
	if err != nil || got[0].RollbackOps != 2 || *got[0].RollbackMinPct != 54.9 {
		t.Fatalf("rollback = %+v (%v)", got, err)
	}
	for name, r := range map[string]Row{"none": row(int64(0), nil), "older statement": requestsSampleRow("RUNNING", 3, 900, 0, 0, 0),
		"more than the group": row(int64(4), nil), "percent out of range": row(int64(1), 101.0), "a percent of nothing": row(int64(0), 5.0)} {
		got, err := decodeBlocker(t, r)
		if err != nil {
			t.Errorf("%s cost the reading: %v", name, err)
		} else if s := xbMarshal(t, got[0]); strings.Contains(s, "rollback") {
			t.Errorf("%s: %s", name, s)
		}
	}
	// A killed session reports no progress: the count stays, with no made-up 0%.
	if got, err = decodeBlocker(t, row(int64(1), nil)); err != nil || got[0].RollbackOps != 1 || got[0].RollbackMinPct != nil {
		t.Errorf("killed session = %+v (%v)", got, err)
	}
}

func TestPerfctrAddsUpTheWorkloadGroups(t *testing.T) {
	s := xbSampler(t, "perfctr")
	group := func(v int64, db any) Row {
		return xbRow("pc_object", "Workload Group Stats", "pc_counter", "Suboptimal plans/sec", "pc_inst", "db", "pc_db", db, "pc_value", v, "pc_type", pcTypeRate)
	}
	if _, _, err := s.Decode([]Row{group(10, nil), group(5, nil)}); err != nil {
		t.Fatal(err)
	}
	// A group that shares its name with a database has that database's number: still one of the groups.
	got, _, err := s.Decode([]Row{group(14, nil), group(8, int64(5))})
	if err != nil {
		t.Fatal(err)
	}
	if c := got.([]PerfCounter); len(c) != 1 || c[0] != (PerfCounter{K: "wg.suboptimal", V: 7}) {
		t.Errorf("suboptimal plans = %+v", c)
	}
}
