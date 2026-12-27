package bbsql

import (
	"math"
	"reflect"
	"strconv"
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

// parts is the two lines of a decoded reading.
func parts(payload any) (first, more any) {
	if two, ok := payload.(WithMore); ok {
		return two.Payload, two.More
	}
	return payload, nil
}

func TestWaitsTotalOverAllTypes(t *testing.T) {
	s := &waitsSampler{}
	never := []string{"RESOURCE_SEMAPHORE", "RESOURCE_SEMAPHORE_QUERY_COMPILE", "IO_RETRY", "RESMGR_THROTTLED", "PREEMPTIVE_DEBUG"} // this server gives only one of the six
	step := func(name string, rows []Row, more any, want ...Waits) {
		t.Helper()
		payload, _, err := s.Decode(rows)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		first, gotMore := parts(payload)
		got, _ := first.([]Waits)
		if !waitsDeltasEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
		if !reflect.DeepEqual(gotMore, more) {
			t.Errorf("%s: second line %+v, want %+v", name, gotMore, more)
		}
		if m, ok := gotMore.(WaitsMore); ok && !ValidWaitsMore(m) {
			t.Errorf("%s: the reader refuses %+v", name, m)
		}
	}
	step("baseline", waitsCycle(int64(1000), int64(100), waitsFixture{"THREADPOOL", 0, 0}, waitsFixture{"WRITELOG", 500, 5}), nil)
	threads := Waits{WaitType: "THREADPOOL", DeltaMs: 700, DeltaTasks: 2}
	step("a watched type waits for the first time", waitsCycle(int64(1900), int64(130), waitsFixture{"THREADPOOL", 700, 2}, waitsFixture{"WRITELOG", 500, 5}),
		WaitsMore{AllMs: 900, AllTasks: 30, Watched: []Waits{threads}, Unread: never}, threads)
	step("nothing waited is a real zero", waitsCycle(int64(1900), int64(130), waitsFixture{"THREADPOOL", 700, 2}, waitsFixture{"WRITELOG", 500, 5}), WaitsMore{Unread: never})
	step("cleared", waitsCycle(int64(20), int64(1), waitsFixture{"THREADPOOL", 0, 0}, waitsFixture{"WRITELOG", 20, 1}), WaitsMore{Cleared: 1})
	step("after it", waitsCycle(int64(50), int64(3), waitsFixture{"THREADPOOL", 0, 0}, waitsFixture{"WRITELOG", 40, 2}),
		WaitsMore{AllMs: 30, AllTasks: 2, Unread: never}, Waits{WaitType: "WRITELOG", DeltaMs: 20, DeltaTasks: 1})
	step("cleared, and more waits since than there were before", waitsCycle(int64(90), int64(9), waitsFixture{"THREADPOOL", 0, 0}, waitsFixture{"WRITELOG", 10, 1}), WaitsMore{Cleared: 1})
	step("a total out of range costs only itself", waitsCycle(int64(-1), int64(10), waitsFixture{"WRITELOG", 15, 2}), nil, Waits{WaitType: "WRITELOG", DeltaMs: 5, DeltaTasks: 1})
	step("no total to subtract from", waitsCycle(int64(200), int64(20), waitsFixture{"WRITELOG", 16, 3}), nil, Waits{WaitType: "WRITELOG", DeltaMs: 1, DeltaTasks: 1})
	s.Observe(Observation{Epoch: 9}) // a restart or a gap is not a clear
	step("another epoch", waitsCycle(int64(1), int64(1), waitsFixture{"WRITELOG", 1, 1}), nil)

	for _, bad := range []WaitsMore{{Cleared: 2}, {Cleared: 1, AllMs: 4}, {AllMs: 9, Watched: []Waits{{WaitType: "WRITELOG", DeltaMs: 1}}},
		{Watched: []Waits{{WaitType: "THREADPOOL", DeltaMs: 1}}}, {Unread: []string{"IO_RETRY", "IO_RETRY"}}} {
		if ValidWaitsMore(bad) {
			t.Errorf("the reader accepts %+v", bad)
		}
	}
}

// A watched type outside the 20 longest is only on the second line, and the first line holds the 20 longest in their old order.
func TestWatchedWaitsLeaveTheFirstLineAsItWas(t *testing.T) {
	s := &waitsSampler{}
	reply := func(add uint64, allMs, allTasks int64) []Row {
		entries := []waitsFixture{{"RESOURCE_SEMAPHORE", 5000 + add, 9}, {"IO_RETRY", 3 + add, 1 + add}, {"RESMGR_THROTTLED", 0, 0}} // first, as SQL Server sorts them
		for i := range uint64(20) {
			entries = append(entries, waitsFixture{"W" + strconv.FormatUint(i, 10), 10000 - 100*i + add, 50 + add})
		}
		return waitsCycle(allMs, allTasks, entries...)
	}
	_, _, _ = s.Decode(reply(0, 900000, 9000))
	payload, truncated, err := s.Decode(reply(7, 900700, 9700))
	if err != nil {
		t.Fatal(err)
	}
	first, more := parts(payload)
	rows := first.([]Waits)
	if len(rows) != CapWaits || !truncated || rows[0].WaitType != "W0" {
		t.Errorf("first line: %d rows, cut %v, %+v", len(rows), truncated, rows[0])
	}
	for _, w := range rows {
		if w.WaitType == "IO_RETRY" || w.WaitType == "RESMGR_THROTTLED" {
			t.Errorf("%s is not among the 20 longest", w.WaitType)
		}
	}
	want := WaitsMore{AllMs: 700, AllTasks: 700, Watched: []Waits{{WaitType: "RESOURCE_SEMAPHORE", DeltaMs: 7}, {WaitType: "IO_RETRY", DeltaMs: 7, DeltaTasks: 7}},
		Unread: []string{"THREADPOOL", "RESOURCE_SEMAPHORE_QUERY_COMPILE", "PREEMPTIVE_DEBUG"}}
	if !reflect.DeepEqual(more, want) {
		t.Errorf("second line %+v, want %+v", more, want)
	}
	if strings.Count(stmtWaits, watchedWaitList) != 2 || "N'"+strings.Join(WatchedWaits, "', N'")+"'" != watchedWaitList || readWaits != len(WatchedWaits)+CapWaits {
		t.Errorf("the watched types must pass the filter and sort first, and leave 20 rows for the others: %s", stmtWaits)
	}
}

// The waits that are idle by design must stay out of the total, and a type that never reached a whole millisecond must be in it.
func TestWaitsFilter(t *testing.T) {
	for _, idle := range []string{"PWAIT_EXTENSIBILITY_CLEANUP_TASK", "CLR_AUTO_EVENT", "CLR_MANUAL_EVENT", "DBMIRROR_DBM_MUTEX", "DBMIRROR_WORKER_QUEUE",
		"PARALLEL_REDO_LOG_CACHE", "PARALLEL_REDO_TRAN_LIST", "POPULATE_LOCK_ORDINALS", "PREEMPTIVE_HADR_LEASE_MECHANISM", "PREEMPTIVE_SP_SERVER_DIAGNOSTICS",
		"PREEMPTIVE_XE_DISPATCHER", "UCS_SESSION_REGISTRATION", "KSOURCE_WAKEUP", "PWAIT_DIRECTLOGCONSUMER_GETNEXT", "SERVER_IDLE_CHECK", "VDI_CLIENT_OTHER"} {
		if !strings.Contains(stmtWaits, "N'"+idle+"'") {
			t.Errorf("%s is counted as a wait", idle)
		}
	}
	// Commits wait here for a slow mirror or a slow replica.
	if strings.Contains(stmtWaits, "N'DBMIRROR_DBM_EVENT'") || !strings.Contains(stmtWaits, "OR wait_type = N'HADR_SYNC_COMMIT')") {
		t.Error("a commit that waits for a mirror or a replica is left out")
	}
	if !strings.Contains(stmtWaits, "WHERE (wait_time_ms > 0 OR waiting_tasks_count > 0 OR ") {
		t.Error("a type joins the total only at its first millisecond, with all its earlier waits")
	}
}

func TestMemClerksKeepTheTenBiggestFirst(t *testing.T) {
	clerk := func(name string, kb int64) Row {
		return xbRow("clerk_type", name, "clerk_pages_kb", kb, "clerk_vm_kb", int64(0))
	}
	reply := func(token int64, others int) []Row {
		rows := []Row{clerk(ClerkTokenPerm, token), clerk(ClerkXTP, 1)}
		for i := range others {
			rows = append(rows, clerk("C"+strconv.Itoa(i), int64(1000-i)))
		}
		return rows
	}
	for _, c := range []struct {
		name   string
		rows   []Row
		cut    bool
		first  int
		second []MemClerk
	}{
		{"both small", reply(2, 11), true, 10, []MemClerk{{Type: ClerkTokenPerm, PagesKb: 2}, {Type: ClerkXTP, PagesKb: 1}}},
		{"one among the ten biggest", reply(5000, 11), true, 10, []MemClerk{{Type: ClerkXTP, PagesKb: 1}}},
		{"all fit", reply(2, 8), false, 10, nil},
	} {
		payload, cut, err := xbSampler(t, "memclerks").Decode(c.rows)
		if err != nil {
			t.Fatal(err)
		}
		first, more := parts(payload)
		second, _ := more.([]MemClerk)
		if len(first.([]MemClerk)) != c.first || cut != c.cut || !reflect.DeepEqual(second, c.second) {
			t.Errorf("%s: %d clerks, cut %v, second line %+v", c.name, len(first.([]MemClerk)), cut, second)
		}
	}
	if !strings.Contains(stmtMemClerks, "ORDER BY CASE WHEN type IN (N'USERSTORE_TOKENPERM', N'MEMORYCLERK_XTP') THEN 0") || CapMemClerks != 10 {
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
		"grant":    GrantsMore{MaxGrantedKb: ptr(uint64(6))}.Of(Grants{GrantedKb: 5}),
		"implicit": TransMore{Implicit: 2}.Of(Trans{Open: 1}),
		"idle":     ConnsMore{IdleTran: 2}.Of(Conns{Total: 5, User: 5, Sleeping: 1, InTran: 4}),
	} {
		if valid {
			t.Errorf("the reader accepts a part larger than its whole: %s", name)
		}
	}
}

func ptr[T any](v T) *T { return &v }

func TestRequestsRollback(t *testing.T) {
	row := func(waitType string, ops, pct any) Row {
		r := requestsSampleRow(waitType, 3, 900, 0, 0, 0)
		r["rollback_ops"], r["rollback_pct"] = ops, pct
		return r
	}
	for _, c := range []struct {
		name string
		rows []Row
		want any
	}{
		{"the one with the most left", []Row{row("A", int64(2), 54.5), row("B", int64(1), 12.5)}, RequestsMore{RollbackOps: 3, RollbackMinPct: ptr(12.5)}},
		{"a killed session reports no progress", []Row{row("A", int64(1), nil)}, RequestsMore{RollbackOps: 1}},
		{"none", []Row{row("A", int64(0), nil)}, nil},
		{"older statement", []Row{requestsSampleRow("A", 3, 900, 0, 0, 0)}, nil},
		{"more than the group", []Row{row("A", int64(4), nil)}, nil},
		{"percent out of range", []Row{row("A", int64(1), 101.0)}, RequestsMore{RollbackOps: 1}},
		{"a percent of nothing", []Row{row("A", int64(0), 5.0)}, nil},
	} {
		payload, _, err := (&requestsSampler{}).Decode(c.rows)
		if err != nil {
			t.Fatalf("%s cost the reading: %v", c.name, err)
		}
		first, more := parts(payload)
		if len(first.([]Requests)) != len(c.rows) || !reflect.DeepEqual(more, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, more, c.want)
		}
	}
	// A rollback that XACT_ABORT began has the status, and AWAITING COMMAND as its command.
	if strings.Count(stmtRequests, "r.status = N'rollback' OR r.command IN (N'ROLLBACK TRANSACTION', N'KILLED/ROLLBACK')") != 2 {
		t.Error("the count and the progress must both go by the status or the command")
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
	if _, more := parts(got); !reflect.DeepEqual(more, []PerfCounter{{K: "wg.suboptimal", V: 7}}) {
		t.Errorf("suboptimal plans = %+v", more)
	}
}

// A server with more databases than the cap loses the new counters first, and none it gave before.
func TestPerfctrAtTheCapLosesTheNewCountersFirst(t *testing.T) {
	db := func(i int) Row {
		return xbRow("pc_object", "Databases", "pc_counter", "Active Transactions", "pc_inst", "db", "pc_db", int64(i+1), "pc_value", int64(i), "pc_type", pcTypeValue)
	}
	free := func() Row {
		return xbRow("pc_object", "Memory Manager", "pc_counter", "Free Memory (KB)", "pc_inst", "", "pc_db", nil, "pc_value", int64(9), "pc_type", pcTypeValue)
	}
	group := func() Row {
		return xbRow("pc_object", "Workload Group Stats", "pc_counter", "Suboptimal plans/sec", "pc_inst", "db", "pc_db", nil, "pc_value", int64(9), "pc_type", pcTypeRate)
	}
	for _, c := range []struct {
		name         string
		databases    int
		first        int
		cut, hasFree bool
	}{{"room for some", CapPerfctr - 2, CapPerfctr - 2, false, true}, {"no room", CapPerfctr, CapPerfctr, false, false}, {"over the cap", CapPerfctr + 5, CapPerfctr, true, false}} {
		var rows []Row
		for i := range c.databases {
			rows = append(rows, db(i))
		}
		s := xbSampler(t, "perfctr").(*perfctrSampler)
		payload, cut, err := s.Decode(append(rows, free(), group(), group()))
		if err != nil {
			t.Fatal(err)
		}
		first, more := parts(payload)
		if len(first.([]PerfCounter)) != c.first || cut != c.cut || (more != nil) != c.hasFree {
			t.Errorf("%s: %d counters, cut %v, second line %v", c.name, len(first.([]PerfCounter)), cut, more)
		}
		for k := range s.prev {
			if perfDefs[k.def].key == "wg.suboptimal" {
				t.Errorf("%s: a sum over some of the groups was kept", c.name)
			}
		}
	}
	if !strings.Contains(stmtPerfctr, "DB_ID(RTRIM(instance_name)) <= 32760") {
		t.Error("the engine's hidden databases take rows from the real ones")
	}
}
