package server

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/mcp"
)

// BL-1008 P-04: the services group of the series answer (lines, change list, notes). Every sample here is synthetic.

var svcStart = time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)

// svcWindow is 15 minutes at the recorder's 15-second cadence: 60 points make one bucket per reading.
func svcWindow() bbWindow { return bbWindow{Start: svcStart, End: svcStart.Add(15 * time.Minute)} }

func svcAt(i int) time.Time { return svcStart.Add(time.Duration(i) * 15 * time.Second) }

func svcSample(i int, g *blackbox.ServicesGroup) blackbox.Sample {
	return blackbox.Sample{V: 1, Run: "r1", T: svcAt(i), Services: g}
}

func svcRow(name string, state uint8, restarts uint32, changedAt *time.Time) blackbox.ServiceRow {
	return blackbox.ServiceRow{Name: name, State: state, Restarts: restarts, ChangedAt: changedAt}
}

func svcTime(t time.Time) *time.Time { return &t }

func svcU32(v uint32) *uint32 { return &v }

func svcBuild(t *testing.T, samples []blackbox.Sample) bbSeriesAnswer {
	t.Helper()
	return buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, svcWindow(), 60)
}

func svcLine(ans bbSeriesAnswer, key string) (bbSeriesLine, bool) {
	for _, l := range ans.Lines {
		if l.Key == key {
			return l, true
		}
	}
	return bbSeriesLine{}, false
}

func svcCover(t *testing.T, ans bbSeriesAnswer) bbSeriesGroupCover {
	t.Helper()
	for _, g := range ans.Groups {
		if g.Group == "services" {
			return g
		}
	}
	t.Fatalf("no services cover in %+v", ans.Groups)
	return bbSeriesGroupCover{}
}

// svcThreeRounds is the packet's hand check: running, stopped, running.
func svcThreeRounds() []blackbox.Sample {
	return []blackbox.Sample{
		svcSample(0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, nil)}}),
		svcSample(1, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{{Name: "W3SVC", State: 1, ChangedAt: svcTime(svcAt(1)), ExitCode: svcU32(1067)}}}),
		svcSample(2, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 1, svcTime(svcAt(2)))}}),
	}
}

func TestBlackboxSeriesServices(t *testing.T) {
	samples := []blackbox.Sample{
		svcSample(0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, nil), svcRow("MSSQL$SQLEXPRESS", 4, 0, nil), svcRow("MyOwnSvc", 7, 0, nil)}}),
		svcSample(1, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 1, 0, svcTime(svcAt(1))), svcRow("MSSQL$SQLEXPRESS", 4, 0, nil), svcRow("MyOwnSvc", 7, 0, nil)}}),
		{V: 1, Run: "r1", Seq: 3, T: svcAt(2), Missing: []string{"services: slow"}},
	}
	ans := svcBuild(t, samples)
	for _, l := range ans.Lines {
		if strings.HasPrefix(l.Key, "services.") && (strings.HasSuffix(l.Key, ".exitCode") || strings.HasSuffix(l.Key, ".changedAt")) {
			t.Errorf("only state and restarts are lines, got %s", l.Key)
		}
	}
	st, ok := svcLine(ans, "services.W3SVC.state")
	if !ok {
		t.Fatalf("no state line; have %v", keysOf(ans.Lines))
	}
	if st.Group != "services" || st.Unit != "state" {
		t.Errorf("state line group %q unit %q", st.Group, st.Unit)
	}
	if !strings.HasPrefix(st.Label, "IIS web sites (W3SVC)") || !strings.Contains(st.Label, "1 stopped") || !strings.Contains(st.Label, "4 running") || !strings.Contains(st.Label, "0 not installed") {
		t.Errorf("state label = %q", st.Label)
	}
	if len(st.Points) != 2 || st.Points[0][1] != 4 || st.Points[1][1] != 1 {
		t.Errorf("state points = %v", st.Points)
	}
	rs, ok := svcLine(ans, "services.W3SVC.restarts")
	if !ok || rs.Unit != "count" || rs.Group != "services" || !strings.HasPrefix(rs.Label, "IIS web sites (W3SVC)") {
		t.Errorf("restarts line = %+v (found %v)", rs, ok)
	}
	if l, ok := svcLine(ans, "services.MSSQL$SQLEXPRESS.state"); !ok || !strings.HasPrefix(l.Label, "SQL Server instance SQLEXPRESS (MSSQL$SQLEXPRESS)") {
		t.Errorf("instance label = %q (found %v)", l.Label, ok)
	}
	if l, ok := svcLine(ans, "services.MyOwnSvc.state"); !ok || !strings.HasPrefix(l.Label, "MyOwnSvc: ") || l.Points[0][1] != 7 {
		t.Errorf("owner-added line = %+v (found %v)", l, ok)
	}
	c := svcCover(t, ans)
	if c.Read != 2 || c.Slow != 1 {
		t.Errorf("cover = %+v", c)
	}
	// A bucket that holds two readings shows the last state read, never an average of two states.
	wide := buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, samples[:2], blackbox.ReadReport{}, blackbox.StateInfo{}, svcWindow(), 2)
	if l, ok := svcLine(wide, "services.W3SVC.state"); !ok || len(l.Points) != 1 || l.Points[0][1] != 1 || l.Points[0][2] != 1 || l.Points[0][3] != 4 {
		t.Errorf("wide bucket state = %+v", l.Points)
	}
	m4 := buildBBSeriesShape(blackbox.Manifest{IntervalSeconds: 15}, samples[:2], blackbox.ReadReport{}, blackbox.StateInfo{}, svcWindow(), 2, true, true)
	if l, ok := svcLine(m4, "services.W3SVC.state"); !ok || len(l.M4) != 1 || l.M4[0][1] != 1 || l.M4[0][4] != 4 || l.M4[0][5] != 1 {
		t.Errorf("m4 state = %+v", l.M4)
	}
}

func TestBlackboxSeriesServicesGapIsNotStopped(t *testing.T) {
	samples := []blackbox.Sample{
		svcSample(0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, nil), svcRow("WAS", 4, 0, nil)}}),
		svcSample(1, nil), // no block: the round wrote nothing for the group
		svcSample(2, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("WAS", 4, 0, nil)}, Unreadable: []string{"W3SVC"}}),
		svcSample(3, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 0, 0, svcTime(svcAt(3))), svcRow("WAS", 4, 0, nil)}}),
	}
	ans := svcBuild(t, samples)
	st, ok := svcLine(ans, "services.W3SVC.state")
	if !ok {
		t.Fatalf("no state line; have %v", keysOf(ans.Lines))
	}
	want := [][2]float64{{float64(svcAt(0).UnixMilli()), 4}, {float64(svcAt(3).UnixMilli()), 0}}
	if len(st.Points) != len(want) {
		t.Fatalf("a missing reading was drawn as a value: %v", st.Points)
	}
	for i, w := range want {
		if st.Points[i][0] != w[0] || st.Points[i][1] != w[1] {
			t.Errorf("point %d = %v, want %v", i, st.Points[i], w)
		}
	}
	if was, _ := svcLine(ans, "services.WAS.state"); len(was.Points) != 3 {
		t.Errorf("WAS points = %v", was.Points)
	}
	c := svcCover(t, ans)
	if c.Read != 3 || len(c.Unread) != 1 || c.Unread[0] != "W3SVC" {
		t.Errorf("cover = %+v", c)
	}
}

func TestBlackboxSeriesServicesLineCap(t *testing.T) {
	var before, rows []blackbox.ServiceRow
	for i := 0; i < 20; i++ {
		before = append(before, svcRow("Svc"+strconv.Itoa(100+i), 4, 0, nil))
		rows = append(rows, svcRow("Svc"+strconv.Itoa(100+i), 4, uint32(i%2), nil)) // the odd ones restart in the window
	}
	ans := svcBuild(t, []blackbox.Sample{svcSample(0, &blackbox.ServicesGroup{Items: before}), svcSample(1, &blackbox.ServicesGroup{Items: rows})})
	state, restarts := 0, 0
	for _, l := range ans.Lines {
		switch {
		case strings.HasPrefix(l.Key, "services.") && strings.HasSuffix(l.Key, ".state"):
			state++
		case strings.HasPrefix(l.Key, "services.") && strings.HasSuffix(l.Key, ".restarts"):
			restarts++
		}
	}
	if state != 20 || restarts != bbServicesMaxLines-20 {
		t.Errorf("state lines %d restarts lines %d, want 20 and %d", state, restarts, bbServicesMaxLines-20)
	}
	if !ans.Truncated {
		t.Error("truncated not set when restarts lines were cut")
	}
	// A service that restarted keeps its restarts line before one that did not.
	for i := 1; i < 20; i += 2 {
		if _, ok := svcLine(ans, "services.Svc"+strconv.Itoa(100+i)+".restarts"); !ok {
			t.Errorf("restarts line of a restarted service Svc%d was cut", 100+i)
		}
	}
	dropped := 0
	for _, d := range ans.Dropped {
		if d.Group == "services" {
			dropped = d.Lines
		}
	}
	if dropped != 40-bbServicesMaxLines {
		t.Errorf("dropped services lines = %d", dropped)
	}
	// Under the cap nothing is cut.
	small := svcBuild(t, []blackbox.Sample{svcSample(0, &blackbox.ServicesGroup{Items: rows[:16]})})
	if small.Truncated {
		t.Error("16 services set truncated")
	}
}

func TestBlackboxSeriesServicesNotes(t *testing.T) {
	samples := []blackbox.Sample{
		svcSample(0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, nil)}, NotFound: []string{"OldName"}}),
		svcSample(1, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, nil)}, NotFound: []string{"MyAdded", `bad\name`}, LeftOut: []string{"MSSQL$SEVENTEEN", "no space allowed"}, Truncated: true}),
		svcSample(2, nil),
	}
	ans := svcBuild(t, samples)
	if ans.ServiceNotes == nil {
		t.Fatal("no serviceNotes")
	}
	if got := ans.ServiceNotes.NotFound; len(got) != 1 || got[0] != "MyAdded" {
		t.Errorf("notFound = %v", got)
	}
	if got := ans.ServiceNotes.LeftOut; len(got) != 1 || got[0] != "MSSQL$SEVENTEEN" {
		t.Errorf("leftOut = %v", got)
	}
	if c := svcCover(t, ans); c.Unreadable != 2 {
		t.Errorf("unsafe names counted = %d, want 2", c.Unreadable)
	}
	raw, err := json.Marshal(ans)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"serviceNotes":{"notFound":["MyAdded"],"leftOut":["MSSQL$SEVENTEEN"]}`) {
		t.Errorf("serviceNotes JSON not found in %s", raw)
	}
	// The newest block with nothing to note gives no notes.
	quiet := svcBuild(t, append(samples[:2:2], svcSample(2, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, nil)}})))
	if quiet.ServiceNotes != nil {
		t.Errorf("notes from an older block: %+v", quiet.ServiceNotes)
	}
	if none := svcBuild(t, []blackbox.Sample{svcSample(0, nil)}); none.ServiceNotes != nil || none.ServiceChanges != nil {
		t.Errorf("no block, yet notes %+v changes %+v", none.ServiceNotes, none.ServiceChanges)
	}
}

func TestBlackboxServiceChanges(t *testing.T) {
	ans := svcBuild(t, svcThreeRounds())
	ch := ans.ServiceChanges
	if len(ch) != 2 || ans.ServiceChangesTruncated {
		t.Fatalf("changes = %+v (cut %v)", ch, ans.ServiceChangesTruncated)
	}
	stop, start := ch[0], ch[1]
	if !stop.T.Equal(svcAt(1)) || stop.Service != "W3SVC" || stop.State != 1 || stop.From == nil || *stop.From != 4 || stop.Restart == nil || *stop.Restart || stop.ExitCode == nil || *stop.ExitCode != 1067 {
		t.Errorf("stop = %+v", stop)
	}
	if !start.T.Equal(svcAt(2)) || start.State != 4 || start.From == nil || *start.From != 1 || start.Restart == nil || !*start.Restart || start.ExitCode != nil {
		t.Errorf("start = %+v", start)
	}
	// The record id has the shape of every other Blackbox record id and is the same on a second read.
	const id = "bb-0123456789abcdef01234567"
	bbStampServiceChanges(id, ch)
	again := svcBuild(t, svcThreeRounds()).ServiceChanges
	bbStampServiceChanges(id, again)
	for i := range ch {
		if want := mcp.BlackboxRecordID(id, "servicechange", ch[i].T, ch[i].Service); ch[i].RecordID != want || again[i].RecordID != want {
			t.Errorf("recordId %d = %q / %q, want %q", i, ch[i].RecordID, again[i].RecordID, want)
		}
	}
	if ch[0].RecordID == ch[1].RecordID {
		t.Error("two changes share a record id")
	}
	// A change seen again later (same changedAt) is one entry; a change before the window is none.
	early := svcStart.Add(-time.Hour)
	ans = svcBuild(t, []blackbox.Sample{
		svcSample(0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("WAS", 1, 0, &early)}}),
		svcSample(1, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("WAS", 4, 1, svcTime(svcAt(1)))}}),
		svcSample(2, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("WAS", 4, 1, svcTime(svcAt(1)))}}),
		svcSample(4, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("WAS", 4, 1, svcTime(svcAt(1)))}}),
	})
	if len(ans.ServiceChanges) != 1 || !ans.ServiceChanges[0].T.Equal(svcAt(1)) {
		t.Errorf("changes = %+v", ans.ServiceChanges)
	}
	// Changes are never manifest markers (REQ-010).
	for _, m := range ans.Markers {
		if strings.Contains(m.Kind, "service") {
			t.Errorf("marker for a service change: %+v", m)
		}
	}
	// More than 100 changes: the newest 100 are kept, oldest first, and the cut is said.
	var many []blackbox.Sample
	for i := 0; i < 59; i++ {
		var rows []blackbox.ServiceRow
		for s := 0; s < 2; s++ {
			rows = append(rows, svcRow("Flap"+strconv.Itoa(s), uint8(1+3*(i%2)), uint32(i/2), svcTime(svcAt(i))))
		}
		many = append(many, svcSample(i, &blackbox.ServicesGroup{Items: rows}))
	}
	ans = svcBuild(t, many)
	if len(ans.ServiceChanges) != bbServiceChangesMax || !ans.ServiceChangesTruncated {
		t.Fatalf("changes %d cut %v", len(ans.ServiceChanges), ans.ServiceChangesTruncated)
	}
	if last := ans.ServiceChanges[len(ans.ServiceChanges)-1]; !last.T.Equal(svcAt(58)) {
		t.Errorf("newest change dropped: last = %+v", last)
	}
	for i := 1; i < len(ans.ServiceChanges); i++ {
		if ans.ServiceChanges[i].T.Before(ans.ServiceChanges[i-1].T) {
			t.Fatalf("not oldest first at %d", i)
		}
	}
}

func TestBlackboxSeriesServicesPrivacy(t *testing.T) {
	markers := []string{"PLANTED_BINARY_PATH", "PLANTED_CMDLINE", "PLANTED_ACCOUNT", "PLANTED_SID", "PLANTED_DISPLAY", "PLANTED_DESCRIPTION"}
	at := svcAt(1).Format(time.RFC3339)
	// A tampered recording: extra fields beside every row, and the markers inside names, as a reader would decode them.
	raw := `{"v":1,"run":"r1","seq":2,"t":"` + at + `","services":{"items":[` +
		`{"name":"W3SVC","state":1,"restarts":0,"changedAt":"` + at + `","exitCode":5,"binaryPath":"C:\\PLANTED_BINARY_PATH\\w3.exe","commandLine":"PLANTED_CMDLINE -k","account":"PLANTED_ACCOUNT","sid":"S-1-5-PLANTED_SID","displayName":"PLANTED_DISPLAY","description":"PLANTED_DESCRIPTION"},` + // winok: JSON string, not a path
		`{"name":"C:\\PLANTED_BINARY_PATH\\svc.exe","state":4,"restarts":0},` + // winok: JSON string, not a path
		`{"name":"PLANTED_CMDLINE --run","state":4,"restarts":0,"changedAt":"` + at + `"},` +
		`{"name":"NT AUTHORITY\\PLANTED_ACCOUNT","state":1,"restarts":0}],` +
		`"unreadable":["S-1-5 PLANTED_SID"],"notFound":["PLANTED_DISPLAY name"],"leftOut":["PLANTED_DESCRIPTION: a service"],` +
		`"displayName":"PLANTED_DISPLAY","description":"PLANTED_DESCRIPTION"}}`
	var planted blackbox.Sample
	if err := json.Unmarshal([]byte(raw), &planted); err != nil {
		t.Fatal(err)
	}
	ans := svcBuild(t, []blackbox.Sample{svcSample(0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, nil)}}), planted})
	bbStampServiceChanges("bb-0123456789abcdef01234567", ans.ServiceChanges)
	out, err := json.Marshal(ans)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range markers {
		if strings.Contains(string(out), m) {
			t.Errorf("%s reached the series answer", m)
		}
	}
	if len(ans.ServiceChanges) != 1 || ans.ServiceChanges[0].Service != "W3SVC" {
		t.Errorf("changes = %+v", ans.ServiceChanges)
	}
	if c := svcCover(t, ans); c.Unreadable != 6 {
		t.Errorf("dropped names counted = %d, want 6 (3 rows, 1 unreadable, 1 not found, 1 left out)", c.Unreadable)
	}
}

// TestBL1008ServicesThreeRoundsByHand is the packet's cross-check: three rounds (running, stopped, running) give two changes,
// a restarts line that reaches 1, and gaps where no sample exists.
func TestBL1008ServicesThreeRoundsByHand(t *testing.T) {
	rounds := svcThreeRounds()
	rounds[2].T = svcAt(5) // two rounds missing between the stop and the start
	rounds[2].Services.Items[0].ChangedAt = svcTime(svcAt(5))
	ans := svcBuild(t, rounds)
	if len(ans.ServiceChanges) != 2 {
		t.Fatalf("changes = %+v", ans.ServiceChanges)
	}
	rs, _ := svcLine(ans, "services.W3SVC.restarts")
	if len(rs.Points) != 3 || rs.Points[2][1] != 1 {
		t.Errorf("restarts = %v", rs.Points)
	}
	st, _ := svcLine(ans, "services.W3SVC.state")
	if len(st.Points) != 3 || st.Points[2][0] != float64(svcAt(5).UnixMilli()) {
		t.Errorf("state = %v (want a gap between the second and the third round)", st.Points)
	}
}

func svcRunSample(run string, i int, g *blackbox.ServicesGroup) blackbox.Sample {
	return blackbox.Sample{V: 1, Run: run, T: svcAt(i), Services: g}
}

// TestBL1008ServicesRestartLeftOutWithoutEarlierReading: the first reading of a service in the window cannot say whether its
// change was a restart, so `restart` (like `from`) is left out of that entry, and given (false too) once an earlier reading of
// the same run is there.
func TestBL1008ServicesRestartLeftOutWithoutEarlierReading(t *testing.T) {
	ans := svcBuild(t, []blackbox.Sample{
		svcSample(0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 1, svcTime(svcAt(0)))}}),
		svcSample(1, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{{Name: "W3SVC", State: 1, Restarts: 1, ChangedAt: svcTime(svcAt(1)), ExitCode: svcU32(0)}}}),
	})
	if len(ans.ServiceChanges) != 2 {
		t.Fatalf("changes = %+v", ans.ServiceChanges)
	}
	first, second := ans.ServiceChanges[0], ans.ServiceChanges[1]
	if first.Restart != nil || first.From != nil {
		t.Errorf("first reading of the window: restart %v from %v, want both left out", first.Restart, first.From)
	}
	raw, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"restart"`) || strings.Contains(string(raw), `"from"`) {
		t.Errorf("first entry JSON = %s", raw)
	}
	if second.Restart == nil || *second.Restart || second.From == nil || *second.From != 4 {
		t.Errorf("second entry = %+v", second)
	}
	if raw, err = json.Marshal(second); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"restart":false`) {
		t.Errorf("second entry JSON = %s", raw)
	}
}

// TestBL1008ServicesRunReset: counts and change times start again at every recorder start, so a reading of a new run is never
// compared with the last reading of the run before (its first rows can be missing from the window).
func TestBL1008ServicesRunReset(t *testing.T) {
	ans := svcBuild(t, []blackbox.Sample{
		svcRunSample("r1", 0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 1, 0, svcTime(svcAt(0))), svcRow("WAS", 4, 0, nil)}}),
		// r2's first rounds are not in the window; by now W3SVC came up once and WAS restarted once by a new process.
		svcRunSample("r2", 3, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 1, svcTime(svcAt(2))), svcRow("WAS", 4, 1, nil)}}),
	})
	if len(ans.ServiceChanges) != 2 {
		t.Fatalf("changes = %+v (a restart of the new run was read against the old run)", ans.ServiceChanges)
	}
	if up := ans.ServiceChanges[1]; up.Service != "W3SVC" || !up.T.Equal(svcAt(2)) || up.From != nil || up.Restart != nil {
		t.Errorf("first change seen in a new run = %+v, want no from and no restart", up)
	}
}

// TestBL1008ServicesRestartedMeansRoseInWindow: with the line cap full, a restarts line is kept first for a service whose count
// rose inside the window, not for one whose count was above 0 already when the window began.
func TestBL1008ServicesRestartedMeansRoseInWindow(t *testing.T) {
	var a, b []blackbox.ServiceRow
	for i := 0; i < 20; i++ {
		name := "Svc" + strconv.Itoa(100+i)
		before, after := uint32(5), uint32(5) // restarted before the window, not in it
		if i == 19 {
			before, after = 0, 1
		}
		a = append(a, svcRow(name, 4, before, nil))
		b = append(b, svcRow(name, 4, after, nil))
	}
	ans := svcBuild(t, []blackbox.Sample{
		svcSample(0, &blackbox.ServicesGroup{Items: a}),
		svcSample(1, &blackbox.ServicesGroup{Items: b}),
	})
	if _, ok := svcLine(ans, "services.Svc119.restarts"); !ok {
		t.Errorf("the restarts line of the only service that restarted in the window was cut; have %v", keysOf(ans.Lines))
	}
}

// TestBL1008ServicesPidRestartIsAChange: a restart the recorder counts by a new process id (running to running) moves no change
// time, so the series gives it its own entry at the reading where the count rose.
func TestBL1008ServicesPidRestartIsAChange(t *testing.T) {
	ans := svcBuild(t, []blackbox.Sample{
		svcSample(0, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, svcTime(svcAt(0))), svcRow("WAS", 4, 2, nil)}}),
		svcSample(1, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 0, svcTime(svcAt(0))), svcRow("WAS", 4, 2, nil)}}),
		svcSample(3, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 1, svcTime(svcAt(0))), svcRow("WAS", 4, 3, nil)}}),
		svcSample(4, &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{svcRow("W3SVC", 4, 1, svcTime(svcAt(0))), svcRow("WAS", 4, 3, nil)}}),
	})
	var got []string
	for _, c := range ans.ServiceChanges {
		from, restart := "-", "-"
		if c.From != nil {
			from = strconv.Itoa(int(*c.From))
		}
		if c.Restart != nil {
			restart = strconv.FormatBool(*c.Restart)
		}
		got = append(got, c.Service+"@"+strconv.Itoa(int(c.T.Sub(svcStart)/time.Second))+" "+strconv.Itoa(int(c.State))+" from "+from+" restart "+restart)
	}
	want := []string{"W3SVC@0 4 from - restart -", "W3SVC@45 4 from 4 restart true", "WAS@45 4 from 4 restart true"}
	if strings.Join(got, "; ") != strings.Join(want, "; ") {
		t.Errorf("changes = %q, want %q", got, want)
	}
	bbStampServiceChanges("bb-0123456789abcdef01234567", ans.ServiceChanges)
	if len(ans.ServiceChanges) == 3 && ans.ServiceChanges[0].RecordID == ans.ServiceChanges[1].RecordID {
		t.Error("the restart shares the record id of the earlier change")
	}
}

// TestBL1008ServicesNoCoverNoPanic: if the group ever leaves the group list, the answer still carries the lines and changes.
func TestBL1008ServicesNoCoverNoPanic(t *testing.T) {
	saved := bbSeriesGroups
	t.Cleanup(func() { bbSeriesGroups = saved })
	bbSeriesGroups = slices.DeleteFunc(slices.Clone(saved), func(g string) bool { return g == "services" })
	ans := svcBuild(t, svcThreeRounds())
	if _, ok := svcLine(ans, "services.W3SVC.state"); !ok || len(ans.ServiceChanges) != 2 {
		t.Errorf("lines %v changes %+v", keysOf(ans.Lines), ans.ServiceChanges)
	}
}
