package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// SQL charts: the SQL service's samples drawn beside the host counters.

var sqlSeriesT0 = time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)

func sqlWin() bbWindow {
	return bbWindow{Start: sqlSeriesT0, End: sqlSeriesT0.Add(30 * time.Minute)}
}

func sqlAns(samples []blackbox.SQLSample, rep blackbox.SQLReadReport) bbSeriesAnswer {
	host := []blackbox.Sample{{V: 1, Run: "r", Seq: 1, T: sqlSeriesT0}}
	return buildBBSeriesWith(blackbox.Manifest{IntervalSeconds: 15}, host, blackbox.ReadReport{}, blackbox.StateInfo{}, sqlWin(), 30, false, false,
		&bbSQLRead{Samples: samples, Report: rep})
}

func lineOf(a bbSeriesAnswer, key string) *bbSeriesLine {
	for i := range a.Lines {
		if a.Lines[i].Key == key {
			return &a.Lines[i]
		}
	}
	return nil
}

func at(min int) time.Time { return sqlSeriesT0.Add(time.Duration(min) * time.Minute) }

func i32(v int32) *int32 { return &v }

func TestSQLSeriesEveryKindBecomesLines(t *testing.T) {
	s := []blackbox.SQLSample{
		{T: at(1), Kind: "requests", Requests: []bbsql.Requests{
			{WaitType: "RUNNING", Tasks: 5}, {WaitType: "LCK_M_X", Tasks: 3, MaxWaitMs: 900, Blocked: 3, HeadBlockers: 1, MaxBlockMs: 800}}},
		{T: at(1), Kind: "waits", Waits: []bbsql.Waits{{WaitType: "PAGEIOLATCH_SH", DeltaMs: 1200, DeltaTasks: 40}}},
		{T: at(1), Kind: "schedulers", Schedulers: &bbsql.Schedulers{CurrentTasks: 12, RunnableTasks: 2}},
		{T: at(1), Kind: "semaphores", Semaphores: []bbsql.Semaphores{
			{PoolID: i32(2), ResourceSemaphoreID: 1, Grantees: 3, Waiters: 4, Forced: i32(1), Timeouts: i32(0)}}},
		{T: at(1), Kind: "tempdb", Tempdb: &bbsql.Tempdb{InternalPages: 100, UserPages: 200}},
		{T: at(1), Kind: "filestats", FileStats: []bbsql.FileStats{
			{DatabaseID: 5, FileID: 1, ReadStallMs: 100, WriteStallMs: 30, Reads: 50, Writes: 10},
			{DatabaseID: 5, FileID: 2, ReadStallMs: 20, WriteStallMs: 10, Reads: 50, Writes: 10}}},
		{T: at(1), Kind: "ag", AG: []bbsql.AG{{DatabaseID: 5, SyncState: 2}, {DatabaseID: 6, SyncState: 0}, {DatabaseID: 7, SyncState: 4}}},
	}
	a := sqlAns(s, blackbox.SQLReadReport{Files: 1, Samples: len(s)})
	want := map[string]float64{
		"sqlDmv.requests.tasks": 8, "sqlDmv.requests.blocked": 3, "sqlDmv.requests.headBlockers": 1, "sqlDmv.requests.maxWaitMs": 900, "sqlDmv.requests.maxBlockMs": 800,
		"sqlDmv.requestsByWait.LCK_M_X.tasks": 3, "sqlDmv.requestsByWait.RUNNING.tasks": 5,
		"sqlDmv.waits.PAGEIOLATCH_SH.deltaMs": 1200, "sqlDmv.waits.PAGEIOLATCH_SH.deltaTasks": 40,
		"sqlDmv.schedulers.currentTasks": 12, "sqlDmv.schedulers.runnableTasks": 2,
		"sqlDmv.semaphores.pool2sem1.grantees": 3, "sqlDmv.semaphores.pool2sem1.waiters": 4, "sqlDmv.semaphores.pool2sem1.forced": 1, "sqlDmv.semaphores.pool2sem1.timeouts": 0,
		"sqlDmv.tempdb.internalBytes": 100 * 8192, "sqlDmv.tempdb.userBytes": 200 * 8192,
		"sqlDmv.fileStats.readLatencyMs": 1.2, "sqlDmv.fileStats.writeLatencyMs": 2, "sqlDmv.fileStats.reads": 100, "sqlDmv.fileStats.writes": 20,
		"sqlDmv.fileStats.db5.readLatencyMs": 1.2, "sqlDmv.fileStats.db5.writeLatencyMs": 2,
		"sqlDmv.ag.databases": 3, "sqlDmv.ag.notSynchronizing": 1, "sqlDmv.ag.synchronizing": 0, "sqlDmv.ag.synchronized": 1, "sqlDmv.ag.other": 1,
	}
	for k, v := range want {
		l := lineOf(a, k)
		if l == nil || len(l.Points) != 1 {
			t.Errorf("%s: %+v (have %v)", k, l, keysOf(a.Lines))
			continue
		}
		if got := l.Points[0][1]; got < v-0.0001 || got > v+0.0001 {
			t.Errorf("%s = %v, want %v", k, got, v)
		}
		if l.Group != "sqlDmv" {
			t.Errorf("%s group = %q", k, l.Group)
		}
	}
	for _, l := range a.Lines {
		if strings.HasPrefix(l.Key, "sqlDmv.") {
			if _, ok := want[l.Key]; !ok {
				t.Errorf("unexpected line %s", l.Key)
			}
		}
	}
}

func TestSQLSeriesUnitsAreRight(t *testing.T) {
	cases := map[string]string{
		"sqlDmv.requests.maxWaitMs": "ms", "sqlDmv.requests.tasks": "count", "sqlDmv.waits.X.deltaMs": "ms", "sqlDmv.waits.X.deltaTasks": "count",
		"sqlDmv.tempdb.internalBytes": "bytes", "sqlDmv.fileStats.readLatencyMs": "ms", "sqlDmv.fileStats.db3.writeLatencyMs": "ms",
		"sqlDmv.semaphores.pool1sem0.grantees": "count", "sqlDmv.ag.synchronized": "count",
	}
	for k, want := range cases {
		if got := bbSeriesUnit(k); got != want {
			t.Errorf("%s unit = %s, want %s", k, got, want)
		}
	}
}

func TestSQLSeriesNeverInventsAReading(t *testing.T) {
	s := []blackbox.SQLSample{
		{T: at(1), Kind: "requests"},   // nothing was running: no rows is a real zero (asserted below)
		{T: at(1), Kind: "waits"},      // first cycle: no baseline
		{T: at(1), Kind: "schedulers"}, // the sum was NULL
		{T: at(1), Kind: "tempdb"},
		{T: at(1), Kind: "filestats"},
		{T: at(1), Kind: "ag"},
		{T: at(2), Kind: "semaphores", Semaphores: []bbsql.Semaphores{{PoolID: nil, ResourceSemaphoreID: 0, Grantees: 1, Waiters: 1}}},    // unreadable pool
		{T: at(3), Kind: "semaphores", Semaphores: []bbsql.Semaphores{{PoolID: i32(1), ResourceSemaphoreID: 0, Grantees: 1, Waiters: 0}}}, // delta counters unreadable
		{T: at(4), Kind: "filestats", FileStats: []bbsql.FileStats{{DatabaseID: 5, FileID: 1, ReadStallMs: 5, Reads: 0, Writes: 0}}},      // no reads: no latency
	}
	a := sqlAns(s, blackbox.SQLReadReport{Files: 1})
	for _, l := range a.Lines {
		if !strings.HasPrefix(l.Key, "sqlDmv.") {
			continue
		}
		switch l.Key {
		case "sqlDmv.semaphores.pool1sem0.grantees", "sqlDmv.semaphores.pool1sem0.waiters", "sqlDmv.fileStats.reads", "sqlDmv.fileStats.writes",
			"sqlDmv.requests.tasks", "sqlDmv.requests.blocked", "sqlDmv.requests.headBlockers", "sqlDmv.requests.maxWaitMs", "sqlDmv.requests.maxBlockMs":
		default:
			t.Errorf("a reading appeared from nothing: %s %v", l.Key, l.Points)
		}
	}
	if l := lineOf(a, "sqlDmv.semaphores.pool1sem0.forced"); l != nil {
		t.Errorf("an unreadable counter was drawn: %+v", l)
	}
	if l := lineOf(a, "sqlDmv.fileStats.readLatencyMs"); l != nil {
		t.Errorf("a latency over zero reads was drawn: %+v", l)
	}
	for _, l := range a.Lines {
		if strings.Contains(l.Key, "pool0") || strings.Contains(l.Key, "poolnil") {
			t.Errorf("a missing pool id became a pool: %s", l.Key)
		}
	}
}

func TestSQLSeriesKeepsTheBusiestWaitsAndDatabasesOnly(t *testing.T) {
	var waits []bbsql.Waits
	var files []bbsql.FileStats
	for i := 0; i < bbsql.CapWaits; i++ {
		waits = append(waits, bbsql.Waits{WaitType: "W" + strconv.Itoa(i), DeltaMs: uint64(i + 1), DeltaTasks: 1})
	}
	for i := 0; i < 60; i++ {
		files = append(files, bbsql.FileStats{DatabaseID: uint32(i), FileID: 1, ReadStallMs: uint64(i + 1), Reads: 1, Writes: 1})
	}
	var s []blackbox.SQLSample
	for m := 0; m < 20; m++ {
		// A different set of wait types in each minute, so the window holds 20 x 20 distinct types.
		var ws []bbsql.Waits
		for i := 0; i < bbsql.CapWaits; i++ {
			ws = append(ws, bbsql.Waits{WaitType: "W" + strconv.Itoa(m*100+i), DeltaMs: uint64(m*100 + i + 1), DeltaTasks: 1})
		}
		s = append(s, blackbox.SQLSample{T: at(m), Kind: "waits", Waits: ws}, blackbox.SQLSample{T: at(m), Kind: "filestats", FileStats: files})
	}
	_ = waits
	a := sqlAns(s, blackbox.SQLReadReport{})
	nWait, nDB := map[string]bool{}, map[string]bool{}
	for _, l := range a.Lines {
		parts := strings.Split(l.Key, ".")
		if len(parts) == 4 && parts[1] == "waits" {
			nWait[parts[2]] = true
		}
		if len(parts) == 4 && parts[1] == "fileStats" {
			nDB[parts[2]] = true
		}
	}
	if len(nWait) != bbSQLMaxWaitLines || len(nDB) != bbSQLMaxDBLines {
		t.Fatalf("wait types %d (cap %d), databases %d (cap %d)", len(nWait), bbSQLMaxWaitLines, len(nDB), bbSQLMaxDBLines)
	}
	// The kept ones are the busiest: the biggest wait type of the window is there, the smallest is not.
	if !nWait["W1919"] || nWait["W0"] || !nDB["db59"] || nDB["db0"] {
		t.Fatalf("not the busiest: %v %v", sortedKeys(nWait), sortedKeys(nDB))
	}
	if a.Truncated {
		t.Error("a capped list is not a truncated answer")
	}
}

func sortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func TestSQLSeriesKeysAreNeverText(t *testing.T) {
	// Whatever the writer stored, a key is built from a validated wait type, a number or a fixed word: no space, quote or slash.
	re := regexp.MustCompile(`^sqlDmv(\.[A-Za-z0-9_]+)+$`)
	s := []blackbox.SQLSample{
		{T: at(1), Kind: "requests", Requests: []bbsql.Requests{{WaitType: "RUNNING", Tasks: 1}, {WaitType: "LCK_M_S", Tasks: 1}}},
		{T: at(1), Kind: "waits", Waits: []bbsql.Waits{{WaitType: "CXPACKET", DeltaMs: 1, DeltaTasks: 1}}},
		{T: at(1), Kind: "filestats", FileStats: []bbsql.FileStats{{DatabaseID: 4294967295, FileID: 1, Reads: 1, Writes: 1}}},
		{T: at(1), Kind: "semaphores", Semaphores: []bbsql.Semaphores{{PoolID: i32(2147483647), ResourceSemaphoreID: -1, Grantees: 1}}},
	}
	for _, l := range sqlAns(s, blackbox.SQLReadReport{}).Lines {
		if strings.HasPrefix(l.Key, "sqlDmv") && !re.MatchString(l.Key) {
			t.Errorf("key %q is not plain", l.Key)
		}
	}
}

func TestSQLSeriesCoverAndSummary(t *testing.T) {
	s := []blackbox.SQLSample{
		{T: at(1), Kind: "tempdb", Tempdb: &bbsql.Tempdb{InternalPages: 1}},
		{T: at(2), Kind: "requests", Truncated: true, Requests: []bbsql.Requests{{WaitType: "RUNNING", Tasks: 1}}},
	}
	a := sqlAns(s, blackbox.SQLReadReport{Files: 2, Missing: 1, Corrupt: 3, Locked: true})
	if a.SQL == nil || a.SQL.Samples != 2 || a.SQL.Truncated != 1 || a.SQL.Files != 2 || a.SQL.Missing != 1 || a.SQL.Corrupt != 3 || !a.SQL.Locked {
		t.Fatalf("summary = %+v", a.SQL)
	}
	var c *bbSeriesGroupCover
	for i := range a.Groups {
		if a.Groups[i].Group == "sqlDmv" {
			c = &a.Groups[i]
		}
	}
	if c == nil || c.Read != 2 || c.Partial != 1 {
		t.Fatalf("cover = %+v", c)
	}
	// Without a SQL read the answer carries no SQL part and no SQL cover: older answers keep their shape.
	b := buildBBSeriesShape(blackbox.Manifest{IntervalSeconds: 15}, nil, blackbox.ReadReport{}, blackbox.StateInfo{}, sqlWin(), 30, false, false)
	raw, _ := json.Marshal(b)
	if strings.Contains(string(raw), `"sql"`) || strings.Contains(string(raw), "sqlDmv") {
		t.Fatalf("an answer with no SQL read mentions SQL: %s", raw)
	}
}

func TestSQLSeriesHostLinesWinTheKeyBudget(t *testing.T) {
	var s []blackbox.SQLSample
	for i := 0; i < bbSeriesMaxKeys+50; i++ {
		s = append(s, blackbox.SQLSample{T: at(1), Kind: "semaphores", Semaphores: []bbsql.Semaphores{{PoolID: i32(int32(i)), ResourceSemaphoreID: 0, Grantees: 1}}})
	}
	host := []blackbox.Sample{{V: 1, Run: "r", Seq: 1, T: sqlSeriesT0, CPU: f64(10)}}
	a := buildBBSeriesWith(blackbox.Manifest{IntervalSeconds: 15}, host, blackbox.ReadReport{}, blackbox.StateInfo{}, sqlWin(), 30, false, false, &bbSQLRead{Samples: s})
	if lineOf(a, "cpu") == nil || !a.Truncated || len(a.Lines) > bbSeriesMaxKeys {
		t.Fatalf("lines %d truncated %v", len(a.Lines), a.Truncated)
	}
}

/* ------------------------------------------------- through the real route */

func TestBlackboxSeriesRouteAddsTheSQLLines(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-sql", func(r *simRec) { r.SQL = true }))
	it := b.mustAdd(share, "")
	win := `{"start":"` + invT0.Add(-30*time.Minute).Format(time.RFC3339) + `","end":"` + invT0.Add(3*time.Hour).Format(time.RFC3339) + `"}`
	res := b.post("/api/blackbox/"+it.ID+"/series", win)
	if res.Code != http.StatusOK {
		t.Fatalf("series = %d %s", res.Code, res.Body)
	}
	var a bbSeriesAnswer
	decodeBody(t, res, &a)
	for _, k := range []string{
		"sqlDmv.requests.tasks", "sqlDmv.requests.blocked", "sqlDmv.requests.headBlockers", "sqlDmv.waits.PAGEIOLATCH_SH.deltaMs", "sqlDmv.schedulers.runnableTasks",
		"sqlDmv.semaphores.pool2sem0.waiters", "sqlDmv.tempdb.internalBytes", "sqlDmv.fileStats.readLatencyMs", "sqlDmv.fileStats.db5.readLatencyMs", "sqlDmv.ag.databases",
	} {
		if l := lineOf(a, k); l == nil || len(l.Points) == 0 {
			t.Errorf("no line %s; have %v", k, keysOf(a.Lines))
		}
	}
	// The busy stretch (10:20 to 11:00 on the test day) is where blocking shows; before it nothing is blocked.
	blocked := lineOf(a, "sqlDmv.requests.blocked")
	var busy, calm float64
	for _, p := range blocked.Points {
		ts := time.UnixMilli(int64(p[0])).UTC()
		switch {
		case !ts.Before(invT0.Add(80*time.Minute)) && ts.Before(invT0.Add(120*time.Minute)):
			busy = maxF(busy, p[3])
		case ts.Before(invT0.Add(78*time.Minute)) || !ts.Before(invT0.Add(122*time.Minute)): // a bucket on the edge holds both
			calm = maxF(calm, p[3])
		}
	}
	if busy < 4 || calm != 0 {
		t.Fatalf("blocked: busy %v calm %v", busy, calm)
	}
	// Calm minutes carry no LCK_M_X rows, so the line has points only where requests were in that wait.
	if a.SQL == nil || a.SQL.Samples == 0 || a.SQL.Locked || a.SQL.Corrupt != 0 {
		t.Fatalf("sql summary = %+v", a.SQL)
	}
	// Host lines are unchanged beside them.
	if lineOf(a, "cpu") == nil {
		t.Fatal("host lines went missing")
	}
	// The deep reads reach the answer through the same route: deadlock times and the query and plan pairs.
	for _, k := range []string{
		"sqlDmv.health.deadlocks", "sqlDmv.qhash.0x0011223344556677.0xFFEEDDCCBBAA9988.qCpuUs", "sqlDmv.qhash.0x0011223344556677.qCpuUs",
	} {
		if l := lineOf(a, k); l == nil || len(l.Points) == 0 {
			t.Errorf("no line %s; have %v", k, keysOf(a.Lines))
		}
	}
	// No query text, login or name anywhere in the answer.
	raw := res.Body.String()
	for _, banned := range []string{"sql_text", "login", "program", "select ", "SELECT"} {
		if strings.Contains(raw, banned) {
			t.Errorf("answer mentions %q", banned)
		}
	}
}

func TestBlackboxSeriesRouteWithoutSQLServiceStaysAsBefore(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-nosql", nil))
	it := b.mustAdd(share, "")
	res := b.post("/api/blackbox/"+it.ID+"/series", `{"start":"`+invT0.Add(-30*time.Minute).Format(time.RFC3339)+`","end":"`+invT0.Add(3*time.Hour).Format(time.RFC3339)+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("series = %d %s", res.Code, res.Body)
	}
	var a bbSeriesAnswer
	decodeBody(t, res, &a)
	for _, l := range a.Lines {
		if strings.HasPrefix(l.Key, "sqlDmv") {
			t.Errorf("SQL line without a SQL service: %s", l.Key)
		}
	}
	// Every hour is simply missing: nothing to report, so the view says nothing.
	if a.SQL == nil || a.SQL.Samples != 0 || a.SQL.Files != 0 || a.SQL.Locked || a.SQL.Dropped != 0 || a.SQL.Missing == 0 {
		t.Fatalf("sql summary = %+v", a.SQL)
	}
}

func TestBlackboxSeriesRouteSaysWhenTheSQLFolderIsLocked(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-locked", func(r *simRec) { r.SQL, r.SQLLocked = true, true }))
	it := b.mustAdd(share, "")
	res := b.post("/api/blackbox/"+it.ID+"/series", `{"start":"`+invT0.Add(-30*time.Minute).Format(time.RFC3339)+`","end":"`+invT0.Add(3*time.Hour).Format(time.RFC3339)+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("series = %d %s", res.Code, res.Body)
	}
	var a bbSeriesAnswer
	decodeBody(t, res, &a)
	if a.SQL == nil || !a.SQL.Locked || a.SQL.Samples != 0 {
		t.Fatalf("sql summary = %+v", a.SQL)
	}
	if lineOf(a, "cpu") == nil {
		t.Fatal("a locked SQL folder must not take the host lines with it")
	}
}

func TestSQLSeriesNothingRunningIsZeroAndAnIdleWaitTypeInAReadSampleIsZero(t *testing.T) {
	s := []blackbox.SQLSample{
		{T: at(1), Kind: "requests"}, // no rows: nothing was running
		{T: at(2), Kind: "requests", Requests: []bbsql.Requests{{WaitType: "LCK_M_X", Tasks: 3, Blocked: 3}}},
		{T: at(3), Kind: "requests"}, // blocking cleared: must show as 0, not a gap
		{T: at(2), Kind: "waits", Waits: []bbsql.Waits{{WaitType: "PAGEIOLATCH_SH", DeltaMs: 100, DeltaTasks: 2}}},
		{T: at(3), Kind: "waits", Waits: []bbsql.Waits{{WaitType: "WRITELOG", DeltaMs: 50, DeltaTasks: 1}}}, // PAGEIOLATCH_SH idle here
		{T: at(4), Kind: "waits"}, // no rows: no baseline, counter reset or all idle: left missing
	}
	a := sqlAns(s, blackbox.SQLReadReport{Files: 1})
	if l := lineOf(a, "sqlDmv.requests.blocked"); l == nil || len(l.Points) == 0 {
		t.Fatal("no blocked line")
	}
	l := lineOf(a, "sqlDmv.waits.PAGEIOLATCH_SH.deltaMs")
	if l == nil {
		t.Fatal("no wait line")
	}
	// The idle sample counts as 0, so the average over the two read samples is not the single busy value.
	var sum, n float64
	for _, p := range l.Points {
		sum += p[1]
		n++
	}
	if n == 0 || sum/n >= 100 {
		t.Fatalf("an idle sample was left out of the average: %v", l.Points)
	}
}

// BL-790: bb:health events are drawn where they happened, counted per bucket, and an
// event seen by two reads counts once.
func TestSQLSeriesHealthLanes(t *testing.T) {
	dl := at(3)
	lw := at(4)
	s := []blackbox.SQLSample{
		{T: at(5), Kind: "health", Health: []bbsql.HealthEvent{
			{Kind: bbsql.HealthDeadlock, T: dl},
			{Kind: bbsql.HealthLongWait, T: lw, Ms: 20000},
			{Kind: bbsql.HealthLongWait, T: lw.Add(time.Second), Ms: 45000}}},
		// A restart read the same ring buffer again: the same events must not double.
		{T: at(10), Kind: "health", Health: []bbsql.HealthEvent{{Kind: bbsql.HealthDeadlock, T: dl}}},
		// A read that found nothing is a real zero.
		{T: at(20), Kind: "health"},
	}
	a := sqlAns(s, blackbox.SQLReadReport{Files: 1, Samples: len(s)})
	sum := func(key string) (total float64, pts int) {
		l := lineOf(a, key)
		if l == nil {
			t.Fatalf("%s missing (have %v)", key, keysOf(a.Lines))
		}
		for _, p := range l.Points {
			total += p[1]
		}
		return total, len(l.Points)
	}
	if tot, _ := sum("sqlDmv.health.deadlocks"); tot != 1 {
		t.Errorf("deadlocks = %v, want 1 (repeat read must not double)", tot)
	}
	if tot, _ := sum("sqlDmv.health.longWaits"); tot != 2 {
		t.Errorf("longWaits = %v, want 2", tot)
	}
	l := lineOf(a, "sqlDmv.health.longWaitMaxMs")
	if l == nil || len(l.Points) != 1 || l.Points[0][1] != 45000 {
		t.Errorf("longWaitMaxMs = %+v, want one point of 45000", l)
	}
	// The zero read (minute 20) is drawn as 0, not skipped.
	// Alone, so no other read can supply the zero point.
	only := sqlAns([]blackbox.SQLSample{{T: at(20), Kind: "health"}}, blackbox.SQLReadReport{Files: 1, Samples: 1})
	if l := lineOf(only, "sqlDmv.health.deadlocks"); l == nil || len(l.Points) != 1 || l.Points[0][1] != 0 {
		t.Errorf("a health read with no events must draw exactly one real zero: %+v", l)
	}
}

// An event outside the window leaves no point, and no health sample means no health lane.
func TestSQLSeriesHealthNeverInventsAReading(t *testing.T) {
	old := []blackbox.SQLSample{{T: at(5), Kind: "health", Health: []bbsql.HealthEvent{{Kind: bbsql.HealthDeadlock, T: at(-90)}}}}
	a := sqlAns(old, blackbox.SQLReadReport{})
	if l := lineOf(a, "sqlDmv.health.longWaitMaxMs"); l != nil {
		t.Errorf("longWaitMaxMs drawn without a long wait: %+v", l)
	}
	if l := lineOf(a, "sqlDmv.health.deadlocks"); l == nil || len(l.Points) != 1 || l.Points[0][1] != 0 {
		t.Errorf("an out-of-window event must not be counted: %+v", l)
	}
	none := sqlAns([]blackbox.SQLSample{{T: at(1), Kind: "waits", Waits: []bbsql.Waits{{WaitType: "CXPACKET", DeltaMs: 1, DeltaTasks: 1}}}}, blackbox.SQLReadReport{})
	for _, l := range none.Lines {
		if strings.Contains(l.Key, ".health.") {
			t.Errorf("health lane %q with no health sample", l.Key)
		}
	}
}

// BL-792: bb:waiting and bb:locks lanes. The samples are decoded from recorded NDJSON lines by
// the real reader, so the lanes rest on exactly what the reader accepts.

// sqlLineSource serves one hourly SQL file; the embedded Source is never used.
type sqlLineSource struct {
	blackbox.Source
	data string
}

func (s sqlLineSource) OpenSQLFile(_ context.Context, _ string) (io.ReadCloser, error) {
	return io.NopCloser(strings.NewReader(s.data)), nil
}

// recordedSQL reads NDJSON lines (each "kind|minute|truncated|rows" is built by recLine) back through ReadSQLSamples.
func recordedSQL(t *testing.T, lines ...string) []blackbox.SQLSample {
	t.Helper()
	ss, rep, err := blackbox.ReadSQLSamples(context.Background(), sqlLineSource{data: strings.Join(lines, "\n") + "\n"}, sqlSeriesT0, sqlSeriesT0.Add(time.Hour))
	if err != nil || rep.Corrupt != 0 || rep.Torn != 0 || len(ss) != len(lines) {
		t.Fatalf("recorded lines did not read back: err=%v report=%+v samples=%d want %d", err, rep, len(ss), len(lines))
	}
	return ss
}

func recLine(minute int, kind string, truncated bool, rows string) string {
	return `{"v":1,"t":"` + at(minute).Format(time.RFC3339) + `","kind":"` + kind + `","truncated":` + strconv.FormatBool(truncated) + `,"rows":` + rows + `}`
}

func TestSQLSeriesDeadlockFileAndQueryPlanKeys(t *testing.T) {
	event := `{"kind":"deadlock","t":"` + at(1).Format(time.RFC3339) + `","ms":0}`
	s := recordedSQL(t,
		recLine(3, "deadlocks", false, `[`+event+`]`),
		recLine(4, "deadlocks", false, `[`+event+`]`),
		recLine(5, "qhash", false, `[{"qHash":"0x0011223344556677","qPlanHash":"0xFFEEDDCCBBAA9988","qCpuUs":250,"qReadsCum":77}]`),
		recLine(6, "qhash", false, `[{"qHash":"0x0011223344556677","qCpuUs":50}]`),
	)
	a := sqlAns(s, blackbox.SQLReadReport{})
	wantValues(t, a, "sqlDmv.health.deadlocks", 1, 0, 0)
	if l := lineOf(a, "sqlDmv.health.deadlocks"); l.Points[0][0] != float64(at(1).UnixMilli()) {
		t.Fatalf("deadlock point represents poll time: %+v", l.Points)
	}
	if lineOf(a, "sqlDmv.health.longWaits") != nil {
		t.Fatal("deadlock-only reads produced a long-wait lane")
	}
	const paired = "sqlDmv.qhash.0x0011223344556677.0xFFEEDDCCBBAA9988"
	wantValues(t, a, paired+".qCpuUs", 250)
	wantValues(t, a, paired+".qReadsCum", 77)
	wantValues(t, a, "sqlDmv.qhash.0x0011223344556677.qCpuUs", 50)
	if unit := lineOf(a, paired+".qCpuUs").Unit; unit != "us" {
		t.Fatalf("CPU unit = %q", unit)
	}
}

// laneValues returns the drawn values of one lane in time order, or fails when the lane is absent.
func laneValues(t *testing.T, a bbSeriesAnswer, key string) []float64 {
	t.Helper()
	l := lineOf(a, key)
	if l == nil {
		t.Fatalf("%s missing (have %v)", key, keysOf(a.Lines))
	}
	if l.Group != "sqlDmv" {
		t.Errorf("%s group = %q", key, l.Group)
	}
	out := make([]float64, 0, len(l.Points))
	for _, p := range l.Points {
		out = append(out, p[1])
	}
	return out
}

func wantValues(t *testing.T, a bbSeriesAnswer, key string, want ...float64) {
	t.Helper()
	got := laneValues(t, a, key)
	if len(got) != len(want) {
		t.Errorf("%s = %v, want %v", key, got, want)
		return
	}
	for i := range want {
		if got[i] < want[i]-0.0001 || got[i] > want[i]+0.0001 {
			t.Errorf("%s = %v, want %v", key, got, want)
			return
		}
	}
}

func TestSQLSeriesWaitingLanes(t *testing.T) {
	s := recordedSQL(t,
		recLine(1, "waiting", false, `[`+
			`{"waitType":"LCK_M_X","wtTasks":4,"wtMaxMs":9000,"wtBlocked":4,"wtBlockers":1,"wtMaxBlockMs":8000},`+
			`{"waitType":"PAGEIOLATCH_SH","wtTasks":2,"wtMaxMs":15,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]`),
		// Nothing was waiting: a real zero on every lane, the kept wait types included.
		recLine(2, "waiting", false, `null`),
		// A sample cut at its row cap: the task total is drawn (a lower bound), but not the blocked count or the longest waits, and no zero is invented for a kept type that is merely absent.
		recLine(3, "waiting", true, `[{"waitType":"LCK_M_X","wtTasks":1,"wtMaxMs":5,"wtBlocked":1,"wtBlockers":1,"wtMaxBlockMs":5}]`),
	)
	a := sqlAns(s, blackbox.SQLReadReport{Files: 1, Samples: len(s)})
	wantValues(t, a, "sqlDmv.waiting.tasks", 6, 0, 1)
	wantValues(t, a, "sqlDmv.waiting.blocked", 4, 0) // none for the cut sample
	wantValues(t, a, "sqlDmv.waiting.maxWaitMs", 9000, 0)
	wantValues(t, a, "sqlDmv.waiting.maxBlockMs", 8000, 0)
	wantValues(t, a, "sqlDmv.waitingByType.LCK_M_X.tasks", 4, 0, 1)
	wantValues(t, a, "sqlDmv.waitingByType.PAGEIOLATCH_SH.tasks", 2, 0) // none for the cut sample
	for key, unit := range map[string]string{"sqlDmv.waiting.maxWaitMs": "ms", "sqlDmv.waiting.maxBlockMs": "ms", "sqlDmv.waiting.tasks": "count",
		"sqlDmv.waitingByType.LCK_M_X.tasks": "count"} {
		if l := lineOf(a, key); l == nil || l.Unit != unit {
			t.Errorf("%s unit = %+v, want %s", key, l, unit)
		}
	}
	// The blocker count is never summed across wait types (one blocker can sit under several).
	if l := lineOf(a, "sqlDmv.waiting.blockers"); l != nil {
		t.Errorf("a summed blocker count was drawn: %+v", l)
	}
}

func TestSQLSeriesWaitingKeepsOnlyTheBusiestTypes(t *testing.T) {
	var rows []string
	for i := 0; i < bbSQLMaxWaitingLine+5; i++ {
		rows = append(rows, `{"waitType":"W`+strconv.Itoa(1000+i)+`","wtTasks":`+strconv.Itoa(1+i)+`,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}`)
	}
	a := sqlAns(recordedSQL(t, recLine(1, "waiting", false, `[`+strings.Join(rows, ",")+`]`)), blackbox.SQLReadReport{Files: 1, Samples: 1})
	n := 0
	for _, l := range a.Lines {
		if strings.HasPrefix(l.Key, "sqlDmv.waitingByType.") {
			n++
		}
	}
	if n != bbSQLMaxWaitingLine {
		t.Errorf("%d per-type waiting lanes, want %d", n, bbSQLMaxWaitingLine)
	}
	if lineOf(a, "sqlDmv.waitingByType.W1000.tasks") != nil {
		t.Error("the quietest wait type got a lane of its own")
	}
	if lineOf(a, "sqlDmv.waitingByType.W"+strconv.Itoa(1000+bbSQLMaxWaitingLine+4)+".tasks") == nil {
		t.Error("the busiest wait type has no lane")
	}
}

func TestSQLSeriesLocksLanes(t *testing.T) {
	s := recordedSQL(t,
		recLine(1, "locks", false, `[`+
			`{"lockDb":5,"lockType":"KEY","lockMode":"X","lockStatus":"GRANT","lockCount":120},`+
			`{"lockDb":5,"lockType":"OBJECT","lockMode":"Sch-S","lockStatus":"WAIT","lockCount":3},`+
			`{"lockDb":7,"lockType":"KEY","lockMode":"RangeS_U","lockStatus":"CONVERT","lockCount":2}]`),
		// No locks held at all is a real zero.
		recLine(2, "locks", false, `null`),
		// A cut sample: the count totals drawn as lower bounds, nothing the cut could hide, no zero invented for an absent key.
		recLine(3, "locks", true, `[{"lockDb":5,"lockType":"KEY","lockMode":"X","lockStatus":"GRANT","lockCount":9}]`),
	)
	a := sqlAns(s, blackbox.SQLReadReport{Files: 1, Samples: len(s)})
	wantValues(t, a, "sqlDmv.locks.total", 125, 0, 9)
	wantValues(t, a, "sqlDmv.locks.notGranted", 5, 0) // none for the cut sample
	wantValues(t, a, "sqlDmv.locksByType.KEY.count", 122, 0, 9)
	wantValues(t, a, "sqlDmv.locksByType.OBJECT.count", 3, 0)
	wantValues(t, a, "sqlDmv.locksByDb.db5.count", 123, 0, 9)
	wantValues(t, a, "sqlDmv.locksByDb.db7.count", 2, 0)
	if l := lineOf(a, "sqlDmv.locks.total"); l == nil || l.Unit != "count" {
		t.Errorf("locks unit = %+v", l)
	}
}

// BL-1172: one bb:blocking sample with a head blocking two sessions directly, one of which chains three hops deep, and a
// two-session cycle; then a sample cut at its row cap. Proves the chart draws exactly what SQLBlockingFigures gives: the
// deepest chain and cycle count follow the head, not the row count; the cycle's own wait still counts toward the longest
// wait; a cut sample keeps the task total, the longest wait and the class counts but drops heads, depth and cycles, plain and per head.
func TestSQLSeriesBlockingLanes(t *testing.T) {
	s := recordedSQL(t,
		recLine(1, "blocking", false, `[`+
			`{"bkSpid":10,"bkBlocker":100,"bkWaitType":"LCK_M_X","bkWaitMs":900,"bkClass":"KEY"},`+
			`{"bkSpid":20,"bkBlocker":100,"bkWaitType":"LCK_M_S","bkWaitMs":700,"bkClass":"PAGE"},`+
			`{"bkSpid":30,"bkBlocker":20,"bkWaitType":"LCK_M_U","bkWaitMs":500,"bkClass":"KEY"},`+
			`{"bkSpid":40,"bkBlocker":30,"bkWaitType":"LCK_M_X","bkWaitMs":300,"bkClass":"PAGE"},`+
			`{"bkSpid":60,"bkBlocker":70,"bkWaitType":"LCK_M_X","bkWaitMs":1000,"bkClass":"KEY"},`+
			`{"bkSpid":70,"bkBlocker":60,"bkWaitType":"LCK_M_X","bkWaitMs":950,"bkClass":"PAGE"}]`),
		// A sample cut at its row cap: the task total and longest wait are lower bounds, kept; the deepest chain and the
		// cycle count are left out, plain and per head, because the dropped rows could have changed either.
		recLine(2, "blocking", true, `[{"bkSpid":50,"bkBlocker":200,"bkWaitType":"LCK_M_X","bkWaitMs":400,"bkClass":"KEY"}]`),
	)
	a := sqlAns(s, blackbox.SQLReadReport{Files: 1, Samples: len(s)})
	wantValues(t, a, "sqlDmv.blocking.tasks", 6, 1)
	wantValues(t, a, "sqlDmv.blocking.heads", 1)             // none for the cut sample: its retained row's "head" could be a blocked session
	wantValues(t, a, "sqlDmv.blocking.maxWaitMs", 1000, 400) // the cycle's own wait (1000) still counts
	wantValues(t, a, "sqlDmv.blocking.maxDepth", 3)          // none for the cut sample
	wantValues(t, a, "sqlDmv.blocking.cycles", 2)            // none for the cut sample
	wantValues(t, a, "sqlDmv.blockingByClass.KEY.tasks", 3, 1)
	wantValues(t, a, "sqlDmv.blockingByClass.PAGE.tasks", 3)
	wantValues(t, a, "sqlDmv.blockingByHead.s100.blocked", 4)
	wantValues(t, a, "sqlDmv.blockingByHead.s100.maxWaitMs", 900)
	wantValues(t, a, "sqlDmv.blockingByHead.s100.maxDepth", 3)
	for _, k := range []string{"blocked", "maxWaitMs", "maxDepth"} {
		if l := lineOf(a, "sqlDmv.blockingByHead.s200."+k); l != nil {
			t.Errorf("a cut sample's head got a %s line (it could be invented): %+v", k, l)
		}
	}
	if l := lineOf(a, "sqlDmv.blockingByHead.s60.blocked"); l != nil {
		t.Errorf("a cycle session became a head: %+v", l)
	}
	for key, unit := range map[string]string{"sqlDmv.blocking.maxWaitMs": "ms", "sqlDmv.blocking.tasks": "count",
		"sqlDmv.blockingByHead.s100.maxWaitMs": "ms", "sqlDmv.blockingByHead.s100.blocked": "count"} {
		if l := lineOf(a, key); l == nil || l.Unit != unit {
			t.Errorf("%s unit = %+v, want %s", key, l, unit)
		}
	}
}

// The lock lanes keep only the busiest types and databases, ranked by how many locks, not by how many groups.
func TestSQLSeriesLocksKeepOnlyTheBusiest(t *testing.T) {
	var rows []string
	row := func(db int, typ string, n int) string {
		return `{"lockDb":` + strconv.Itoa(db) + `,"lockType":"` + typ + `","lockMode":"X","lockStatus":"GRANT","lockCount":` + strconv.Itoa(n) + `}`
	}
	// Databases 1..bbSQLMaxLockDB+3 each hold one group; the highest id holds the most locks.
	for i := 0; i < bbSQLMaxLockDB+3; i++ {
		rows = append(rows, row(1+i, "KEY", 10+i))
	}
	// One database spread over many small groups must still rank by its summed count (db 99: 5 groups of 1 = 5, below all of them).
	for i := 0; i < 5; i++ {
		rows = append(rows, row(99, "PAGE", 1))
	}
	// Many distinct lock types, the last the busiest.
	for i := 0; i < bbSQLMaxLockType+3; i++ {
		rows = append(rows, row(1, "T"+string(rune('A'+i)), 1000+i))
	}
	a := sqlAns(recordedSQL(t, recLine(1, "locks", false, `[`+strings.Join(rows, ",")+`]`)), blackbox.SQLReadReport{Files: 1, Samples: 1})
	nType, nDB := 0, 0
	for _, l := range a.Lines {
		if strings.HasPrefix(l.Key, "sqlDmv.locksByType.") {
			nType++
		}
		if strings.HasPrefix(l.Key, "sqlDmv.locksByDb.") {
			nDB++
		}
	}
	if nType != bbSQLMaxLockType || nDB != bbSQLMaxLockDB {
		t.Errorf("lock lanes: %d types (want %d), %d databases (want %d)", nType, bbSQLMaxLockType, nDB, bbSQLMaxLockDB)
	}
	if lineOf(a, "sqlDmv.locksByDb.db99.count") != nil {
		t.Error("a database of five locks outranked busier ones")
	}
	if lineOf(a, "sqlDmv.locksByType.T"+string(rune('A'+bbSQLMaxLockType+2))+".count") == nil {
		t.Error("the busiest lock type has no lane")
	}
}

// A read with no waiting or locks sample draws no lane for them: nothing is invented.
func TestSQLSeriesWaitingAndLocksNeverInventAReading(t *testing.T) {
	none := sqlAns([]blackbox.SQLSample{
		{T: at(1), Kind: "waits", Waits: []bbsql.Waits{{WaitType: "CXPACKET", DeltaMs: 1, DeltaTasks: 1}}},
		{T: at(1), Kind: "requests"},
	}, blackbox.SQLReadReport{})
	for _, l := range none.Lines {
		for _, p := range []string{".waiting.", ".waitingByType.", ".locks.", ".locksByType.", ".locksByDb."} {
			if strings.Contains(l.Key, p) {
				t.Errorf("lane %q drawn with no waiting or locks sample", l.Key)
			}
		}
	}
	// A sample outside the window draws nothing.
	out := sqlAns([]blackbox.SQLSample{{T: at(-90), Kind: "locks", Locks: []bbsql.LockCount{{DB: 5, Type: "KEY", Mode: "X", Status: "GRANT", Count: 1}}}}, blackbox.SQLReadReport{})
	if l := lineOf(out, "sqlDmv.locks.total"); l != nil {
		t.Errorf("an out-of-window locks sample was drawn: %+v", l)
	}
}

// The lanes carry only numbers, wait types, lock enums and blocking-chain fingerprints: no text of any other kind can be a lane key.
func TestSQLSeriesWaitingAndLocksKeysAreSafe(t *testing.T) {
	s := recordedSQL(t,
		recLine(1, "waiting", false, `[{"waitType":"LCK_M_X","wtTasks":1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]`),
		recLine(2, "locks", false, `[{"lockDb":5,"lockType":"KEY","lockMode":"X","lockStatus":"GRANT","lockCount":1}]`),
		recLine(3, "blocking", false, `[`+
			`{"bkSpid":10,"bkBlocker":100,"bkWaitType":"LCK_M_X","bkWaitMs":500,"bkClass":"KEY","bkBlockerQHash":"0x0011223344556677"},`+
			`{"bkSpid":20,"bkBlocker":100,"bkWaitType":"LCK_M_S","bkWaitMs":300,"bkClass":"PAGE","bkBlockerQHash":"0x0011223344556677"}]`),
	)
	a := sqlAns(s, blackbox.SQLReadReport{Files: 1, Samples: 3})
	re := regexp.MustCompile(`^sqlDmv\.(waiting|waitingByType\.[A-Z0-9_]{1,60}|locks|locksByType\.[A-Z_]{1,30}|locksByDb\.db[0-9]+|` +
		`blocking|blockingByHead\.s[0-9]+|blockingByHeadQuery\.0x[0-9A-Fa-f]{16}|blockingByClass\.[A-Z_]{1,30})\.[A-Za-z]+$`)
	n := 0
	for _, l := range a.Lines {
		if strings.HasPrefix(l.Key, "sqlDmv.") {
			n++
			if !re.MatchString(l.Key) {
				t.Errorf("unexpected lane key %q", l.Key)
			}
		}
	}
	if n == 0 {
		t.Fatal("no SQL lanes")
	}
	if l := lineOf(a, "sqlDmv.blockingByHeadQuery.0x0011223344556677.blocked"); l == nil || l.Points[0][1] != 2 {
		t.Errorf("shared head fingerprint line = %+v", l)
	}
}
