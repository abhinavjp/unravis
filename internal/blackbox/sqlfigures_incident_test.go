package blackbox

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/bbsql"
)

// waitRows is one bb:waits reading as the recorder writes it since BL-1591: the types that waited, and the row over all types.
func waitRows() []bbsql.Waits {
	return []bbsql.Waits{{WaitType: "THREADPOOL", DeltaMs: 700, DeltaTasks: 2}, {WaitType: "WRITELOG", DeltaMs: 90, DeltaTasks: 9},
		{WaitType: bbsql.WaitTypeAll, DeltaMs: 1000, DeltaTasks: 40}}
}

func sampleOf(t *testing.T, kind string, rows any) SQLSample {
	t.Helper()
	s, res := decodeSQLLine([]byte(writerLineT(kind, rows)))
	if res != sqlLineOK {
		t.Fatalf("%s: decode = %v", kind, res)
	}
	return s
}

func TestSQLWaitTotals(t *testing.T) {
	s := sampleOf(t, "waits", waitRows())
	if len(s.Waits) != 2 || s.WaitsAll == nil {
		t.Fatalf("the row over all types must not pass for a wait type: %+v, all %+v", s.Waits, s.WaitsAll)
	}
	got := figMap(SQLExtraFigures(&s))
	want := map[string]float64{"waitTotals.cleared": 0, "waitTotals.waitMs": 1000, "waitTotals.waits": 40, "waitTotals.threadpoolMs": 700,
		"waitTotals.memoryGrantMs": 0, "waitTotals.compileMemoryMs": 0, "waitTotals.ioRetryMs": 0, "waitTotals.governorMs": 0, "waitTotals.debuggerMs": 0}
	if len(got) != len(want) {
		t.Errorf("figures = %v", got)
	}
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s = %v (present %v), want %v", k, g, ok, v)
		}
	}
	// Cleared statistics say so and hold no time.
	s = sampleOf(t, "waits", []bbsql.Waits{{WaitType: bbsql.WaitTypeAll, Cleared: 1}})
	if got = figMap(SQLExtraFigures(&s)); len(got) != 1 || got["waitTotals.cleared"] != 1 {
		t.Errorf("a cleared reading gives %v", got)
	}
	// An older recording, and a first reading, give nothing.
	for _, rows := range []any{[]bbsql.Waits{{WaitType: "WRITELOG", DeltaMs: 5, DeltaTasks: 1}}, nil} {
		s = sampleOf(t, "waits", rows)
		if f := SQLExtraFigures(&s); len(f) != 0 {
			t.Errorf("%v gives %v", rows, f)
		}
	}
	twice := append(waitRows(), bbsql.Waits{WaitType: bbsql.WaitTypeAll})
	if _, res := decodeSQLLine([]byte(writerLineT("waits", twice))); res != sqlLineBad {
		t.Error("two rows over all types were accepted")
	}
}

// A recording from before BL-1591 gives what it holds and no line for the rest, never a 0.
func TestSQLIncidentFiguresOfAnOldRecording(t *testing.T) {
	for kind, row := range map[string]any{
		"grants": bbsql.Grants{Total: 2, GrantedKb: 5}, "conns": bbsql.Conns{Total: 3, User: 2, Sleeping: 2, InTran: 1}, "trans": bbsql.Trans{Open: 1},
		"memclerks": []bbsql.MemClerk{{Type: "CACHESTORE_SQLCP", PagesKb: 5}},
	} {
		s := sampleOf(t, kind, row)
		got := figMap(SQLExtraFigures(&s))
		if len(got) == 0 {
			t.Errorf("%s: the old figures are gone", kind)
		}
		for _, absent := range []string{"grants.largestGrantedBytes", "grants.largestRequestedBytes", "conns.idleInTransaction", "trans.implicit", "memClerks.tokenPermBytes", "memClerks.inMemoryOltpBytes"} {
			if v, ok := got[absent]; ok {
				t.Errorf("%s: %s = %v from a recording that does not hold it", kind, absent, v)
			}
		}
	}
}

// Every group that carries the incident figures stays inside the 40 lines one command line or AI answer holds, with every thing that
// may get lines of its own having them, so no line is dropped.
func TestSQLIncidentGroupsStayInsideOneAnswer(t *testing.T) {
	fixed, perItem := map[string]map[string]bool{}, map[string]map[string]map[string]bool{}
	put := func(f SQLFig, sel string) {
		if f.Dim == "" {
			if fixed[sel] == nil {
				fixed[sel] = map[string]bool{}
			}
			fixed[sel][f.Key] = true
			return
		}
		if perItem[sel] == nil {
			perItem[sel] = map[string]map[string]bool{}
		}
		if perItem[sel][f.Dim] == nil {
			perItem[sel][f.Dim] = map[string]bool{}
		}
		perItem[sel][f.Dim][f.Key[strings.LastIndexByte(f.Key, '.'):]] = true // the fields of one thing
	}
	for _, s := range extraSamples() {
		for _, f := range SQLExtraFigures(&s) {
			put(f, SQLExtraSelectorOf(f.Key))
		}
	}
	for _, lane := range perfLanes {
		if lane.family != "perfDatabases" {
			put(SQLFig{Key: lane.family + "." + lane.name}, SQLExtraSelectorOf(lane.family))
		}
	}
	for _, sel := range []string{"sqlDmv.memory", "sqlDmv.pressure", "sqlDmv.blocking", "sqlDmv.perfBuffer", "sqlDmv.perfMemory", "sqlDmv.perfActivity", "sqlDmv.perfLocking"} {
		n := len(fixed[sel])
		for dim, fields := range perItem[sel] {
			n += SQLDimCap(dim) * len(fields)
		}
		t.Logf("%s: %d lines", sel, n)
		if n == 0 || n > 40 {
			t.Errorf("%s can give %d lines", sel, n)
		}
	}
}
