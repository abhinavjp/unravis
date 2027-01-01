package server

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// BL-1004 P-01: deadlock markers, top statements and "new plan seen" in the shared series answer. Synthetic rows only.

const bl1004Golden = "testdata/bl1004-series.golden.json"

func bl1004Hash(n int) string { return "0x" + leftPad16(strconv.FormatInt(int64(n), 16)) }

func leftPad16(s string) string {
	for len(s) < 16 {
		s = "0" + s
	}
	return s
}

func bl1004Counter(v float64) *float64 { return &v }

// bl1004Host is one host sample per minute from minute 0 to last; the deadlock counter of the default instance reads the
// value hot gives for that minute (0 when absent). With counter false the samples carry no SQL instance.
func bl1004Host(last int, counter bool, hot map[int]float64) []blackbox.Sample {
	out := make([]blackbox.Sample, 0, last+1)
	for m := 0; m <= last; m++ {
		s := blackbox.Sample{V: 1, Run: "r", Seq: uint64(m + 1), T: at(m)}
		if counter {
			s.SQLHost = &blackbox.SQLHostGroup{Instances: []blackbox.SQLHostInstance{{Instance: "MSSQLSERVER", DeadlocksPerSec: bl1004Counter(hot[m])}}}
		}
		out = append(out, s)
	}
	return out
}

func bl1004Answer(m blackbox.Manifest, host []blackbox.Sample, sql *bbSQLRead) bbSeriesAnswer {
	if m.IntervalSeconds == 0 {
		m.IntervalSeconds = 60
	}
	return buildBBSeriesWith(m, host, blackbox.ReadReport{}, blackbox.StateInfo{}, sqlWin(), 30, false, false, sql)
}

func bl1004Deadlocks(read time.Time, times ...time.Time) blackbox.SQLSample {
	s := blackbox.SQLSample{T: read, Kind: "deadlocks"}
	for _, t := range times {
		s.Health = append(s.Health, bbsql.HealthEvent{Kind: bbsql.HealthDeadlock, T: t})
	}
	return s
}

func bl1004Marks(a bbSeriesAnswer, kind string) []time.Time {
	var out []time.Time
	for _, m := range a.Markers {
		if m.Kind == kind {
			out = append(out, m.T)
		}
	}
	return out
}

func TestBL1004DeadlockMarkersFromFileTimes(t *testing.T) {
	// One deadlock read by two hourly reads (and once in another zone) is one marker; a time outside the window is none.
	other := at(2).In(time.FixedZone("x", 3600))
	sql := &bbSQLRead{Samples: []blackbox.SQLSample{
		bl1004Deadlocks(at(3), at(2), sqlSeriesT0.Add(-time.Hour)),
		bl1004Deadlocks(at(4), other, at(3)),
	}}
	a := bl1004Answer(blackbox.Manifest{}, bl1004Host(5, false, nil), sql)
	got := bl1004Marks(a, bbMarkDeadlock)
	if len(got) != 2 || !got[0].Equal(at(2)) || !got[1].Equal(at(3)) {
		t.Fatalf("deadlock markers = %v, want minutes 2 and 3", got)
	}
	if a.SQL.DeadlocksTotal != 2 || a.SQL.DeadlocksCut != 0 {
		t.Fatalf("total %d cut %d, want 2 and 0", a.SQL.DeadlocksTotal, a.SQL.DeadlocksCut)
	}
	// 51 distinct times: the newest 50 are kept and the answer says one was left out of 51.
	var many []time.Time
	for i := 0; i < 51; i++ {
		many = append(many, at(1).Add(time.Duration(i)*10*time.Second))
	}
	a = bl1004Answer(blackbox.Manifest{}, bl1004Host(12, false, nil), &bbSQLRead{Samples: []blackbox.SQLSample{bl1004Deadlocks(at(12), many...)}})
	got = bl1004Marks(a, bbMarkDeadlock)
	if len(got) != 50 || a.SQL.DeadlocksCut != 1 || a.SQL.DeadlocksTotal != 51 {
		t.Fatalf("markers %d cut %d total %d, want 50, 1 and 51", len(got), a.SQL.DeadlocksCut, a.SQL.DeadlocksTotal)
	}
	if !got[0].Equal(many[1]) || !got[49].Equal(many[50]) {
		t.Fatalf("kept %v..%v, want the newest 50 (%v..%v)", got[0], got[49], many[1], many[50])
	}
	for i := 1; i < len(a.Markers); i++ {
		if a.Markers[i].T.Before(a.Markers[i-1].T) {
			t.Fatalf("markers not in time order: %v", a.Markers)
		}
	}
}

func TestBL1004DeadlockSeenFromCounter(t *testing.T) {
	// The counter counted one deadlock in the readings of minutes 5 and 8; the file holds a time inside minute 8's interval only.
	host := bl1004Host(10, true, map[int]float64{5: 0.02, 8: 1.0 / 60})
	sql := &bbSQLRead{Samples: []blackbox.SQLSample{bl1004Deadlocks(at(10), at(7).Add(30*time.Second))}}
	a := bl1004Answer(blackbox.Manifest{}, host, sql)
	seen := bl1004Marks(a, bbMarkDeadlockSeen)
	if len(seen) != 1 || !seen[0].Equal(at(5)) {
		t.Fatalf("deadlock-seen = %v, want only minute 5 (minute 8 already has its file time)", seen)
	}
	if exact := bl1004Marks(a, bbMarkDeadlock); len(exact) != 1 || !exact[0].Equal(at(7).Add(30*time.Second)) {
		t.Fatalf("deadlock = %v", exact)
	}
	if a.SQL.DeadlocksTotal != 2 {
		t.Fatalf("total = %d, want 2", a.SQL.DeadlocksTotal)
	}
	// Without any SQL service read the counter still marks the timeline.
	a = bl1004Answer(blackbox.Manifest{}, host, nil)
	if seen := bl1004Marks(a, bbMarkDeadlockSeen); len(seen) != 2 {
		t.Fatalf("counter only: deadlock-seen = %v, want minutes 5 and 8", seen)
	}
	// The first reading of the window has no previous reading in hand: its interval is one cadence long.
	host = bl1004Host(3, true, map[int]float64{0: 1.0 / 60})
	a = bl1004Answer(blackbox.Manifest{}, host, &bbSQLRead{Samples: []blackbox.SQLSample{bl1004Deadlocks(at(3), sqlSeriesT0.Add(-30*time.Second))}})
	if seen := bl1004Marks(a, bbMarkDeadlockSeen); len(seen) != 0 {
		t.Fatalf("first reading with a file time in its interval: deadlock-seen = %v, want none", seen)
	}
}

// Owner decision D-2 (23 Dec 2026): a counter marker says roughly how many deadlocks it stands for, and is left out only when the
// exact times in its reading account for all of them.
func TestBL1004DeadlockSeenSaysAbout(t *testing.T) {
	// Minute 8's reading counted about 3 (0.05 a second over 60 s); one has an exact time in that interval, so the marker stands
	// for about 2. Minute 5 counted about 1 with no exact time.
	host := bl1004Host(10, true, map[int]float64{5: 0.02, 8: 0.05})
	sql := &bbSQLRead{Samples: []blackbox.SQLSample{bl1004Deadlocks(at(10), at(7).Add(30*time.Second))}}
	a := bl1004Answer(blackbox.Manifest{}, host, sql)
	about := map[time.Time]int{}
	for _, m := range a.Markers {
		if m.Kind == bbMarkDeadlockSeen {
			about[m.T] = m.About
		} else if m.About != 0 {
			t.Fatalf("marker %+v of another kind carries about", m)
		}
	}
	if len(about) != 2 || about[at(5)] != 1 || about[at(8)] != 2 {
		t.Fatalf("deadlock-seen about = %v, want minute 5: 1 and minute 8: 2", about)
	}
	// Three exact times in minute 8's interval account for all three: no counter marker there.
	sql = &bbSQLRead{Samples: []blackbox.SQLSample{bl1004Deadlocks(at(10), at(7).Add(10*time.Second), at(7).Add(20*time.Second), at(7).Add(30*time.Second))}}
	a = bl1004Answer(blackbox.Manifest{}, host, sql)
	if seen := bl1004Marks(a, bbMarkDeadlockSeen); len(seen) != 1 || !seen[0].Equal(at(5)) {
		t.Fatalf("all accounted for: deadlock-seen = %v, want only minute 5", seen)
	}
	// A tiny rate above 0 still stands for at least one deadlock.
	if n := bbDeadlocksInReading(0.001, time.Minute); n != 1 {
		t.Fatalf("bbDeadlocksInReading(0.001, 1m) = %d, want 1", n)
	}
	if n := bbDeadlocksInReading(0, time.Minute); n != 0 {
		t.Fatalf("bbDeadlocksInReading(0, 1m) = %d, want 0", n)
	}
}

// bl1004About is the about of the deadlock-seen marker at t (0 when there is none).
func bl1004About(a bbSeriesAnswer, t time.Time) int {
	for _, m := range a.Markers {
		if m.Kind == bbMarkDeadlockSeen && m.T.Equal(t) {
			return m.About
		}
	}
	return 0
}

// The rate covers the recorder's own last interval: after a gap, a new recorder run or a clock that went back, a reading stands
// for one cadence, never the whole gap. Two instances at one reading add up. A rate from the recording that is not a number, or
// huge, is not believed.
func TestBL1004DeadlockSeenEdges(t *testing.T) {
	one := 1.0 / 60
	var seq uint64
	reading := func(m int, run string, rates ...float64) blackbox.Sample {
		seq++
		s := blackbox.Sample{V: 1, Run: run, Seq: seq, T: at(m), SQLHost: &blackbox.SQLHostGroup{}}
		for i, r := range rates {
			s.SQLHost.Instances = append(s.SQLHost.Instances, blackbox.SQLHostInstance{Instance: []string{"MSSQLSERVER", "SQL2022"}[i], DeadlocksPerSec: bl1004Counter(r)})
		}
		return s
	}
	cases := []struct {
		name string
		host []blackbox.Sample
		want int
	}{
		{"gap of 9 minutes", []blackbox.Sample{reading(0, "r", 0), reading(9, "r", one)}, 1},
		{"new recorder run", []blackbox.Sample{reading(0, "a", 0), reading(1, "b", one)}, 1},
		{"two instances add up", []blackbox.Sample{reading(0, "r", 0, 0), reading(9, "r", one, 2*one)}, 3},
		{"huge rate", []blackbox.Sample{reading(0, "r", 0), reading(9, "r", 1e300)}, bbMaxDeadlocksAbout},
	}
	for _, c := range cases {
		a := bl1004Answer(blackbox.Manifest{}, c.host, nil)
		if got := bl1004About(a, at(9)) + bl1004About(a, at(1)); got != c.want {
			t.Errorf("%s: about = %d, want %d (%v)", c.name, got, c.want, a.Markers)
		}
	}
	// The clock went back: the reading at minute 4 follows one at minute 5. It stands for one cadence (about 1), and the two exact
	// times in (3, 4] account for it: no marker, and the exact times never raise the count.
	host := []blackbox.Sample{reading(5, "r", 0), reading(4, "r", one)}
	host[1].Seq = 7
	sql := &bbSQLRead{Samples: []blackbox.SQLSample{bl1004Deadlocks(at(10), at(3).Add(20*time.Second), at(3).Add(40*time.Second))}}
	if got := bl1004About(bl1004Answer(blackbox.Manifest{}, host, sql), at(4)); got != 0 {
		t.Errorf("clock back: about = %d, want no marker", got)
	}
	if n := bbDeadlocksInReading(math.NaN(), time.Minute); n != 0 {
		t.Errorf("NaN rate: %d, want 0", n)
	}
}

func TestBL1004DeadlocksState(t *testing.T) {
	cases := []struct {
		name string
		host []blackbox.Sample
		sql  []blackbox.SQLSample
		want string
	}{
		{"rows", bl1004Host(3, false, nil), []blackbox.SQLSample{bl1004Deadlocks(at(3), at(1))}, bbSQLStateRows},
		{"rows from the counter", bl1004Host(3, true, map[int]float64{2: 1}), nil, bbSQLStateRows},
		{"none", bl1004Host(3, true, nil), []blackbox.SQLSample{bl1004Deadlocks(at(3))}, bbSQLStateNone},
		{"counter-only", bl1004Host(3, true, nil), nil, bbSQLStateCounterOnly},
		{"not-recorded", bl1004Host(3, false, nil), nil, bbSQLStateNotRecord},
	}
	for _, c := range cases {
		a := bl1004Answer(blackbox.Manifest{}, c.host, &bbSQLRead{Samples: c.sql})
		if a.SQL == nil || a.SQL.DeadlocksState != c.want {
			t.Errorf("%s: deadlocksState = %+v, want %s", c.name, a.SQL, c.want)
		}
	}
}

func TestBL1004TopStatementsRanksByRangeDelta(t *testing.T) {
	small, big, tie := bl1004Hash(0xA), bl1004Hash(0xB), bl1004Hash(0x9)
	samples := []blackbox.SQLSample{
		{T: at(10), Kind: "qhash", QHashes: []bbsql.QHash{
			{Hash: big, CPUUs: 10, ElapsedUs: 20, Reads: 3, Execs: 1, CPUUsCum: 9_000_000},
			{Hash: small, CPUUs: 4000, ElapsedUs: 5000, Reads: 30, Execs: 7, CPUUsCum: 4100},
			{Hash: tie, CPUUs: 10, CPUUsCum: 50}}},
		// Samples come back file by file; the order of the slice does not matter.
		{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: small, CPUUs: 100, Execs: 1, CPUUsCum: 100}}},
	}
	rows, state := bbTopStatements(samples)
	if state != bbSQLStateRows || len(rows) != 3 {
		t.Fatalf("state %s rows %+v", state, rows)
	}
	if rows[0].Hash != small || rows[0].CPUUs != 4100 || rows[0].ElapsedUs != 5000 || rows[0].Reads != 30 || rows[0].Execs != 8 || rows[0].Rank != 1 {
		t.Fatalf("first row = %+v, want the statement with the big delta, summed", rows[0])
	}
	// Equal CPU in the range: the lower hash first, never by the cumulative total.
	if rows[1].Hash != tie || rows[2].Hash != big || rows[1].Rank != 2 || rows[2].Rank != 3 {
		t.Fatalf("tie order = %s, %s", rows[1].Hash, rows[2].Hash)
	}
}

func TestBL1004PlanSeen(t *testing.T) {
	flip, plain, both, flagged := bl1004Hash(1), bl1004Hash(2), bl1004Hash(3), bl1004Hash(4)
	p1, p2, p3 := bl1004Hash(0x101), bl1004Hash(0x102), bl1004Hash(0x103)
	samples := []blackbox.SQLSample{
		{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{
			{Hash: flip, PlanHash: p1, CPUUs: 10},
			{Hash: plain, CPUUs: 5},
			{Hash: both, PlanHash: p1, CPUUs: 3}, {Hash: both, PlanHash: p2, CPUUs: 3},
			// The recorder flagged a flip: the plan it replaced was read before the window.
			{Hash: flagged, PlanHash: p3, PlanChange: true, PlanCreated: at(4).Unix(), Plans: 2}}},
		{T: at(10), Kind: "qhash", QHashes: []bbsql.QHash{
			{Hash: flip, PlanHash: p1, CPUUs: 10}, {Hash: flip, PlanHash: p2, CPUUs: 10, PlanCreated: at(8).Unix(), Plans: 2},
			{Hash: plain, CPUUs: 5},
			{Hash: both, PlanHash: p1, CPUUs: 3},
			// The next cycle has a baseline for the flagged plan, so its row has figures (a flip row alone is not ranked).
			{Hash: flagged, PlanHash: p3, CPUUs: 4, Execs: 1}}},
	}
	rows, _ := bbTopStatements(samples)
	by := map[string]bbTopStatement{}
	for _, r := range rows {
		by[r.Hash] = r
	}
	f := by[flip]
	if !f.PlanSeen || f.PlanSeenAt == nil || !f.PlanSeenAt.Equal(at(10)) || len(f.Plans) != 2 || f.Plans[0].PlanHash != p1 || f.Plans[1].PlanHash != p2 ||
		!f.Plans[1].FirstSeen.Equal(at(10)) {
		t.Fatalf("flip = %+v, want a new plan seen at minute 10 with both plan codes", f)
	}
	if p := by[plain]; p.PlanSeen || p.PlanSeenAt != nil || len(p.Plans) != 0 || p.Plans == nil {
		t.Fatalf("rows with no fingerprint = %+v, want planSeen false and an empty plan list", p)
	}
	if b := by[both]; b.PlanSeen || len(b.Plans) != 2 {
		t.Fatalf("two plans from the first sample on = %+v, want no new plan seen", b)
	}
	if g := by[flagged]; !g.PlanSeen || g.PlanSeenAt == nil || !g.PlanSeenAt.Equal(at(5)) {
		t.Fatalf("recorder-flagged flip = %+v, want a new plan seen at minute 5", g)
	}
}

func TestBL1004TopStatementsStates(t *testing.T) {
	row := []bbsql.QHash{{Hash: bl1004Hash(1), CPUUs: 1}}
	cases := []struct {
		name    string
		samples []blackbox.SQLSample
		want    string
		rows    int
	}{
		{"rows", []blackbox.SQLSample{{T: at(1), Kind: "qhash", QHashes: row}}, bbSQLStateRows, 1},
		{"none", []blackbox.SQLSample{{T: at(1), Kind: "qhash"}, {T: at(6), Kind: "qhash"}}, bbSQLStateNone, 0},
		{"not-recorded", []blackbox.SQLSample{{T: at(1), Kind: "waits"}}, bbSQLStateNotRecord, 0},
		{"cut", []blackbox.SQLSample{{T: at(1), Kind: "qhash", QHashes: row}, {T: at(6), Kind: "qhash", Truncated: true, QHashes: row}}, bbSQLStateCut, 1},
	}
	for _, c := range cases {
		a := bl1004Answer(blackbox.Manifest{}, bl1004Host(1, false, nil), &bbSQLRead{Samples: c.samples})
		if a.SQL.TopStatementsState != c.want || len(a.SQL.TopStatements) != c.rows || a.SQL.TopStatements == nil {
			t.Errorf("%s: state %q rows %d, want %q and %d", c.name, a.SQL.TopStatementsState, len(a.SQL.TopStatements), c.want, c.rows)
		}
	}
}

var (
	bl1004HashShape = regexp.MustCompile(`^0x[0-9A-Fa-f]{16}$`)
	bl1004Words     = map[string]bool{bbSQLStateRows: true, bbSQLStateNone: true, bbSQLStateNotRecord: true, bbSQLStateCut: true, bbSQLStateCounterOnly: true,
		bbMarkDeadlock: true, bbMarkDeadlockSeen: true}
)

// bl1004Strings calls f on every string under v, with its JSON path.
func bl1004Strings(path string, v any, f func(path, s string)) {
	switch x := v.(type) {
	case string:
		f(path, x)
	case map[string]any:
		for k, c := range x {
			bl1004Strings(path+"."+k, c, f)
		}
	case []any:
		for i, c := range x {
			bl1004Strings(path+"["+strconv.Itoa(i)+"]", c, f)
		}
	}
}

func TestBL1004NoTextFields(t *testing.T) {
	a := bl1004Answer(bl1004Manifest(), bl1004FixtureHost(), &bbSQLRead{Samples: bl1004Fixture()})
	fields := map[string]any{"topStatements": a.SQL.TopStatements, "topStatementsState": a.SQL.TopStatementsState, "deadlocksState": a.SQL.DeadlocksState}
	var marks []bbSeriesMarker
	for _, m := range a.Markers {
		if m.Kind == bbMarkDeadlock || m.Kind == bbMarkDeadlockSeen {
			marks = append(marks, m)
		}
	}
	fields["markers"] = marks
	raw, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		t.Fatal(err)
	}
	n := 0
	bl1004Strings("", tree, func(path, s string) {
		n++
		if bl1004HashShape.MatchString(s) || bl1004Words[s] {
			return
		}
		if _, err := time.Parse(time.RFC3339, s); err == nil {
			return
		}
		t.Errorf("%s = %q: not a hash, a time or a fixed word", path, s)
	})
	if n < 10 {
		t.Fatalf("only %d strings checked: the fixture lost its rows", n)
	}
}

// bl1004BudgetSamples is count qhash samples 5 minutes apart with 50 rows each: 60 statements whose plan changes every 30
// samples, so the row and plan caps are both reached.
func bl1004BudgetSamples(count int) []blackbox.SQLSample {
	out := make([]blackbox.SQLSample, 0, count)
	for k := 0; k < count; k++ {
		rows := make([]bbsql.QHash, 0, 50)
		for j := 0; j < 50; j++ {
			rows = append(rows, bbsql.QHash{Hash: bl1004Hash(0x1000 + (j+k)%60), PlanHash: bl1004Hash(0x2000 + (k/30)%12), CPUUs: uint64(j*7 + k), ElapsedUs: 9, Reads: 2, Execs: 1})
		}
		out = append(out, blackbox.SQLSample{T: sqlSeriesT0.Add(time.Duration(k) * 5 * time.Minute), Kind: "qhash", QHashes: rows})
	}
	return out
}

// Allocation limits: measured at the first run (411 allocations for 24 hours and for 7 days: the work grows with the
// statements and plans, not the samples) plus 25%, rounded up.
const (
	bl1004AllocsDay  = 515
	bl1004AllocsWeek = 515
)

func bl1004Budget(t *testing.T, count int, limit float64) {
	t.Helper()
	samples := bl1004BudgetSamples(count)
	var rows []bbTopStatement
	if raceEnabled {
		// The race detector changes allocation counts (BL-1004 P-01 measured 7,616 here
		// against 411 without it), so only the row and plan caps are checked there.
		rows, _ = bbTopStatements(samples)
	} else {
		allocs := testing.AllocsPerRun(5, func() { rows, _ = bbTopStatements(samples) })
		t.Logf("%d samples x 50 rows: %.0f allocations (limit %.0f)", count, allocs, limit)
		if allocs > limit {
			t.Fatalf("%d samples: %.0f allocations, limit %.0f", count, allocs, limit)
		}
	}
	if len(rows) != bbTopStatementsMax {
		t.Fatalf("%d rows, want %d", len(rows), bbTopStatementsMax)
	}
	more := false
	for _, r := range rows {
		if len(r.Plans) > bbTopStatementPlans {
			t.Fatalf("%s: %d plans, at most %d", r.Hash, len(r.Plans), bbTopStatementPlans)
		}
		more = more || r.PlansMore > 0
	}
	if !more {
		t.Fatal("no row reached the plan cap: the fixture does not test it")
	}
}

func TestBL1004TopStatementsBudget(t *testing.T) { bl1004Budget(t, 288, bl1004AllocsDay) }

func TestBL1004TopStatementsSevenDayBudget(t *testing.T) { bl1004Budget(t, 2016, bl1004AllocsWeek) }

func bl1004Manifest() blackbox.Manifest {
	return blackbox.Manifest{IntervalSeconds: 60, Events: []blackbox.Event{{T: at(6), Kind: "restart"}}}
}

// bl1004FixtureHost: one host reading a minute; the deadlock counter is above 0 at minute 9 only, with no file time near it.
func bl1004FixtureHost() []blackbox.Sample { return bl1004Host(20, true, map[int]float64{9: 0.0167}) }

// bl1004Fixture: two statements, the second gets a second plan after the first sample; two deadlock times, one read twice;
// one qhash sample cut at the service's row cap.
func bl1004Fixture() []blackbox.SQLSample {
	s1, s2 := "0x1A2B3C4D5E6F7081", "0x00000000DEADBEEF"
	pa, pb, pc := "0xAAAA000000000001", "0xBBBB000000000002", "0xCCCC000000000003"
	return []blackbox.SQLSample{
		bl1004Deadlocks(at(3), at(1).Add(12*time.Second)),
		{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{
			{Hash: s1, PlanHash: pa, CPUUs: 900, ElapsedUs: 1500, Reads: 40, Execs: 3, CPUUsCum: 900},
			{Hash: s2, PlanHash: pb, CPUUs: 400, ElapsedUs: 800, Reads: 10, Execs: 2, CPUUsCum: 9_000_000}}},
		{T: at(10), Kind: "qhash", QHashes: []bbsql.QHash{
			{Hash: s1, PlanHash: pa, CPUUs: 1100, ElapsedUs: 1700, Reads: 50, Execs: 4, CPUUsCum: 2000},
			{Hash: s2, PlanHash: pc, PlanChange: true, PlanCreated: at(8).Unix(), Plans: 2, CPUUsCum: 9_000_400}}},
		{T: at(15), Kind: "qhash", Truncated: true, QHashes: []bbsql.QHash{
			{Hash: s2, PlanHash: pc, CPUUs: 700, ElapsedUs: 900, Reads: 5, Execs: 1, CPUUsCum: 9_001_100}}},
		bl1004Deadlocks(at(16), at(1).Add(12*time.Second), at(14).Add(3*time.Second)),
	}
}

func TestBL1004GoldenAnswer(t *testing.T) {
	a := bl1004Answer(bl1004Manifest(), bl1004FixtureHost(), &bbSQLRead{Samples: bl1004Fixture(), Report: blackbox.SQLReadReport{Files: 1}})
	got, err := json.MarshalIndent(map[string]any{"markers": a.Markers, "sql": a.SQL}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(bl1004Golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(filepath.Clean(bl1004Golden))
	if err != nil {
		t.Fatalf("%v (regenerate with UPDATE_GOLDEN=1)", err)
	}
	// The file is compared without carriage returns, so a Windows checkout that turned LF into CRLF still matches.
	if !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), got) {
		t.Fatalf("answer differs from %s (regenerate with UPDATE_GOLDEN=1 and read the diff):\n%s", bl1004Golden, got)
	}
}

// Decision D-6 A: a new plan names both codes, the plan seen and the one the statement ran with just before it.
func TestBL1004NewPlanNamesBothCodes(t *testing.T) {
	s1 := "0x1A2B3C4D5E6F7081"
	pa, pb, pc := "0xAAAA000000000001", "0xBBBB000000000002", "0xCCCC000000000003"
	// pa at minute 5, pb at minute 10, pa again at minute 15, then a fresh pc at minute 20: the plan before pc is pa (ran last).
	samples := []blackbox.SQLSample{
		{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: s1, PlanHash: pa, CPUUs: 10, Execs: 1}}},
		{T: at(10), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: s1, PlanHash: pb, CPUUs: 10, Execs: 1}}},
		{T: at(15), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: s1, PlanHash: pa, CPUUs: 10, Execs: 1}}},
		{T: at(20), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: s1, PlanHash: pc, PlanCreated: at(19).Unix(), CPUUs: 10, Execs: 1}}},
	}
	rows, _ := bbTopStatements(samples)
	if len(rows) != 1 || !rows[0].PlanSeen || rows[0].NewPlan != pc || rows[0].PlanBefore != pa {
		t.Fatalf("row %+v, want new plan %s after %s", rows, pc, pa)
	}
	// A flip flagged by the recorder in the statement's first row of the window: the plan before it is not in the window.
	rows, _ = bbTopStatements([]blackbox.SQLSample{
		{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: s1, PlanHash: pc, PlanChange: true, PlanCreated: at(4).Unix(), Plans: 2}}},
		{T: at(10), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: s1, PlanHash: pc, CPUUs: 10, Execs: 1}}}})
	if len(rows) != 1 || rows[0].NewPlan != pc || rows[0].PlanBefore != "" {
		t.Fatalf("row %+v, want new plan %s with no plan before", rows, pc)
	}
	// Rows of one sample in either order: plan pa ran at minutes 5 and 10, and a fresh pb appeared at minute 10. pb's plan before is
	// pa whatever the order of the minute-10 rows.
	for _, order := range [][2]string{{pa, pb}, {pb, pa}} {
		row := func(p string) bbsql.QHash {
			q := bbsql.QHash{Hash: s1, PlanHash: p, CPUUs: 10, Execs: 1}
			if p == pb {
				q.PlanCreated = at(9).Unix()
			}
			return q
		}
		rows, _ := bbTopStatements([]blackbox.SQLSample{
			{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{row(pa)}},
			{T: at(10), Kind: "qhash", QHashes: []bbsql.QHash{row(order[0]), row(order[1])}}})
		if len(rows) != 1 || rows[0].NewPlan != pb || rows[0].PlanBefore != pa {
			t.Errorf("rows in order %v: %+v, want new plan %s after %s", order, rows, pb, pa)
		}
	}
	// Two flagged new plans of one statement at the same time: the smaller code, whatever the order.
	for _, order := range [][2]string{{pb, pc}, {pc, pb}} {
		flip := func(p string) bbsql.QHash {
			return bbsql.QHash{Hash: s1, PlanHash: p, PlanChange: true, PlanCreated: at(4).Unix(), Plans: 2}
		}
		rows, _ := bbTopStatements([]blackbox.SQLSample{
			{T: at(5), Kind: "qhash", QHashes: []bbsql.QHash{flip(order[0]), flip(order[1])}},
			{T: at(10), Kind: "qhash", QHashes: []bbsql.QHash{{Hash: s1, PlanHash: pc, CPUUs: 10, Execs: 1}}}})
		if len(rows) != 1 || rows[0].NewPlan != pb {
			t.Errorf("flips in order %v: %+v, want new plan %s", order, rows, pb)
		}
	}
	// No new plan: neither code.
	rows, _ = bbTopStatements(samples[:1])
	if len(rows) != 1 || rows[0].PlanSeen || rows[0].NewPlan != "" || rows[0].PlanBefore != "" {
		t.Fatalf("row %+v, want no new plan", rows)
	}
}
