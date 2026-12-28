package blackbox

import (
	"encoding/json"
	"maps"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// waitRows is one bb:waits reading as the recorder writes it since BL-1591: the types that waited, and the second line about every type.
func waitRows() bbsql.WithMore {
	return bbsql.WithMore{Payload: []bbsql.Waits{{WaitType: "WRITELOG", DeltaMs: 90, DeltaTasks: 9}},
		More: bbsql.WaitsMore{AllMs: 1000, AllTasks: 40, Watched: []bbsql.Waits{{WaitType: "THREADPOOL", DeltaMs: 700, DeltaTasks: 2}}}}
}

// readingText is the lines the recorder writes for one reading.
func readingText(t *testing.T, at time.Time, kind string, rows any) string {
	t.Helper()
	var b strings.Builder
	for _, doc := range bbsql.SampleDocs(at, kind, false, rows) {
		line, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.String()
}

var allExtras = map[string]bool{"grants": true, "conns": true, "trans": true, "memclerks": true, "perfctr": true}

func readLines(text string, extras map[string]bool) ([]SQLSample, sqlFileStatus) {
	bytesLeft, linesLeft := int64(1<<20), 1000
	return readSQLFileFor(strings.NewReader(text), sqlT0.Add(-time.Hour), sqlT0.Add(time.Hour), &bytesLeft, &linesLeft, extras)
}

// sampleOf reads back what the recorder writes for one reading.
func sampleOf(t *testing.T, kind string, rows any) SQLSample {
	t.Helper()
	got, st := readLines(readingText(t, sqlT0, kind, rows), allExtras)
	if len(got) != 1 || st.corrupt > 0 || st.newer || st.torn || st.lines != 1 || st.kinds[kind] != 1 {
		t.Fatalf("%s: %d samples, %+v", kind, len(got), st)
	}
	return got[0]
}

func TestSQLWaitTotals(t *testing.T) {
	s := sampleOf(t, "waits", waitRows())
	if len(s.Waits) != 1 {
		t.Fatalf("the second line added a wait type: %+v", s.Waits)
	}
	got := figMap(SQLExtraFigures(&s))
	want := map[string]float64{"waitTotals.cleared": 0, "waitTotals.waitMs": 1000, "waitTotals.waits": 40, "waitTotals.threadpoolMs": 700,
		"waitTotals.memoryGrantMs": 0, "waitTotals.compileMemoryMs": 0, "waitTotals.ioRetryMs": 0, "waitTotals.governorMs": 0, "waitTotals.debuggerMs": 0}
	if !maps.Equal(got, want) {
		t.Errorf("figures = %v, want %v", got, want)
	}
	// A type the server never returned is absent, not 0.
	s = sampleOf(t, "waits", bbsql.WithMore{More: bbsql.WaitsMore{AllMs: 5, Unread: []string{"PREEMPTIVE_DEBUG"}}})
	got = figMap(SQLExtraFigures(&s))
	if _, ok := got["waitTotals.debuggerMs"]; ok || len(got) != len(want)-1 {
		t.Errorf("a type that was not read gives %v", got)
	}
	// Cleared statistics say so and hold no time.
	s = sampleOf(t, "waits", bbsql.WithMore{More: bbsql.WaitsMore{Cleared: 1}})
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
}

// The second line is part of its reading: only a damaged one is ever counted, and it never lands on another reading.
func TestSQLSecondLineIsNotAReading(t *testing.T) {
	grants := bbsql.Grants{Total: 2, RequestedKb: 9, GrantedKb: 5}
	big := uint64(4)
	pair := func(at time.Time) string {
		return readingText(t, at, "grants", bbsql.WithMore{Payload: grants, More: bbsql.GrantsMore{MaxGrantedKb: &big}})
	}
	lines := strings.SplitAfter(pair(sqlT0), "\n")
	first, second := lines[0], lines[1]
	later := readingText(t, sqlT0.Add(15*time.Second), "grants", grants)
	bad := strings.Replace(second, `Kb":4`, `Kb":6`, 1) // larger than all grants together
	for _, c := range []struct {
		name                            string
		text                            string
		samples, lines, corrupt, filled int
		newer, torn                     bool
	}{
		{name: "two readings", text: pair(sqlT0) + pair(sqlT0.Add(15*time.Second)), samples: 2, lines: 2, filled: 2},
		{name: "first line damaged", text: "{oops\n" + second, lines: 1, corrupt: 1},
		{name: "of another time", text: later + second, samples: 1, lines: 2, corrupt: 1},
		{name: "impossible figure", text: first + bad, samples: 1, lines: 2, corrupt: 1},
		{name: "twice", text: first + second + second, samples: 1, lines: 1, filled: 1},
		{name: "unknown key", text: first + strings.Replace(second, "grantsMaxGrantedKb", "x", 1), samples: 1, lines: 2, corrupt: 1},
		{name: "half written", text: first + second[:len(second)-9], samples: 1, lines: 2, torn: true},
		{name: "a version after this one", text: first + strings.Replace(second, `"v":2`, `"v":3`, 1), samples: 1, lines: 2, newer: true},
		{name: "a kind with no second line yet", text: first + strings.Replace(second, `"grants"`, `"workers"`, 1), samples: 1, lines: 2, newer: true},
	} {
		got, st := readLines(c.text, allExtras)
		filled := 0
		for _, s := range got {
			if s.More.Grants != nil {
				filled++
			}
		}
		if len(got) != c.samples || st.lines != c.lines || st.corrupt != c.corrupt || filled != c.filled || st.newer != c.newer || st.torn != c.torn || st.kinds["grants"] != c.samples {
			t.Errorf("%s: %d samples, %d with more, %+v", c.name, len(got), filled, st)
		}
	}
	if got, st := readLines(pair(sqlT0), nil); len(got) != 0 || st.kinds["grants"] != 1 || st.corrupt != 0 { // a kind nobody asked for
		t.Errorf("held back: %d samples, %+v", len(got), st)
	}
}

// Where the first line leaves only one answer, the recorder writes no second line and the reader gives that answer.
func TestSQLIncidentFiguresThatNeedNoSecondLine(t *testing.T) {
	for kind, row := range map[string]any{"grants": bbsql.Grants{}, "conns": bbsql.Conns{Total: 3, User: 2, Sleeping: 2}, "trans": bbsql.Trans{}} {
		s := sampleOf(t, kind, row)
		got := figMap(SQLExtraFigures(&s))
		for _, key := range map[string][]string{"grants": {"grants.largestGrantedBytes", "grants.largestRequestedBytes"}, "conns": {"conns.idleInTransaction"}, "trans": {"trans.implicit"}}[kind] {
			if v, ok := got[key]; !ok || v != 0 {
				t.Errorf("%s = %v (present %v), want 0", key, v, ok)
			}
		}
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
	for _, sel := range []string{"sqlDmv.memory", "sqlDmv.pressure", "sqlDmv.blocking", "sqlDmv.perfBuffer", "sqlDmv.perfMemory", "sqlDmv.perfActivity", "sqlDmv.perfLocking", "sqlDmv.errors", "sqlDmv.internals", "sqlDmv.cluster", "sqlDmv.caches"} {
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
