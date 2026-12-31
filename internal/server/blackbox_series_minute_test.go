package server

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// bl1009Folder records three hours of fullSample (every group the recorder writes) at 15 s (at 30 s there are no summaries) into a real folder, with a hole of
// nine minutes, and returns the store.
func bl1009Folder(t *testing.T, summaries bool) (string, *blackbox.Store) {
	t.Helper()
	dir := t.TempDir()
	now := invT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "web-b", Version: "test", Host: "web-b", IntervalSeconds: 15, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close("test") })
	for i := 0; i < 3*240; i++ {
		at := invT0.Add(time.Duration(i) * 15 * time.Second)
		if off := at.Sub(invT0); off >= 40*time.Minute && off < 49*time.Minute {
			continue
		}
		now = at
		smp := bl1009Sample(at, i/2)
		smp.Seq, smp.NetIn, smp.NetOut = uint64(i+1), u64(uint64(500*(i+1))), u64(uint64(250*(i+1)))
		if err := st.Append(smp, ""); err != nil {
			t.Fatal(err)
		}
	}
	now = invT0.Add(3*time.Hour + 10*time.Second)
	if summaries {
		if res := st.SummarizePass(now, blackbox.SummaryOptions{NoRest: true}); res.Built != 2 || res.Marked != 0 {
			t.Fatalf("summaries = %+v", res)
		}
	}
	return dir, st
}

// bl1009Sample is fullSample plus what the raw series walk treats in its own way: a web garden (two workers of one pool),
// a pool the two HTTP counter objects spell with different letter case, SQL Server log rows, a target state and the counts
// that are not measurements.
func bl1009Sample(at time.Time, i int) blackbox.Sample {
	s := fullSample(at, i)
	x := float64(i % 7)
	s.IIS.Workers = append(s.IIS.Workers, blackbox.IISWorker{Pool: "API", PID: 10, ActiveRequests: f64(2 + x), PingLatencyMs: f64(30 + x)})
	s.HTTP.Queues = append(s.HTTP.Queues, blackbox.HTTPQueue{Pool: "Portal", CurrentQueueSize: f64(x), ArrivalRate: f64(5), Sites: []string{"Default Web Site"}, SitesMore: 2})
	s.HTTP.Pools = []blackbox.AppPoolWAS{{Pool: "portal", State: f64(3)}, {Pool: "API", State: f64(3)}}
	s.SQLLog = &blackbox.SQLLogGroup{Unreadable: 1, Errors: []blackbox.SQLLogEvent{{Instance: "MSSQLSERVER", Kind: blackbox.SQLLogKindStartup, Count: 2, T: at}}}
	s.TargetStates = []blackbox.TargetState{{Kind: "appPool", Name: "api", State: "stopped"}}
	s.ProcStartNames, s.ProcStartNamesMore = []string{"w3wp"}, 3
	return s
}

func bl1009Env(t *testing.T, dir string) (*bbEnv, string) {
	t.Helper()
	b := newBBEnv(t, func(d *BlackboxDeps) {
		d.Open = func(blackbox.Location, string) blackbox.Source {
			return blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
		}
	})
	it := b.mustAdd(share, "")
	return b, "/api/blackbox/" + it.ID + "/series"
}

type bl1009Answer struct {
	Start, End    time.Time
	CoveredFrom   *time.Time
	BucketSeconds int
	Samples       int
	Lines         []bbSeriesLine
	Gaps          []bbSeriesGap
	Processes     []json.RawMessage
	Resolution    string
	Summary       *bbSeriesSummary
}

func bl1009Read(t *testing.T, b *bbEnv, path string, body map[string]any) (bl1009Answer, []byte) {
	t.Helper()
	res := b.post(path, jb(body))
	if res.Code != http.StatusOK {
		t.Fatalf("series %v = %d %s", body, res.Code, res.Body)
	}
	var ans bl1009Answer
	if err := json.Unmarshal(res.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	return ans, res.Body.Bytes()
}

// TestBL1009SeriesMinuteResolution: the series route at minute resolution, from stored summaries, from raw samples when
// there are none, and from a mix: the same lines every time, the answer says which, a hole stays a hole, and a call
// that does not ask for it gets the answer it always got.
func TestBL1009SeriesMinuteResolution(t *testing.T) {
	dir, _ := bl1009Folder(t, true)
	b, path := bl1009Env(t, dir)
	win := map[string]any{"start": invT0, "end": invT0.Add(3 * time.Hour)}
	with := func(extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range win {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}

	// The default answer is byte for byte what "raw" answers, and carries neither new field.
	_, plain := bl1009Read(t, b, path, with(map[string]any{"points": 180}))
	rawAns, raw := bl1009Read(t, b, path, with(map[string]any{"points": 180, "resolution": "raw"}))
	if string(plain) != string(raw) {
		t.Fatal(`"resolution": "raw" does not answer what no resolution answers`)
	}
	if strings.Contains(string(plain), `"resolution"`) || strings.Contains(string(plain), `"summary"`) {
		t.Fatal("the default answer carries the minute fields")
	}
	for _, bad := range []string{"hour", "0", "61", "5m", "1.5"} {
		if res := b.post(path, jb(with(map[string]any{"resolution": bad}))); res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), blackbox.ResolutionRefusal) {
			t.Fatalf("resolution %q = %d %s", bad, res.Code, res.Body.String())
		}
	}
	for _, extra := range []map[string]any{{"rows": true}, {"shape": "m4"}, {"sqlGroups": []string{"sqlDmv.memory"}}, {"sqlChecks": true}, {"viewLines": true}} {
		extra["resolution"] = "minute"
		if res := b.post(path, jb(with(extra))); res.Code != http.StatusBadRequest {
			t.Fatalf("minute with %v = %d, want refused (never silently left out)", extra, res.Code)
		}
	}

	// From the stored summaries: one-minute buckets, the two finished hours from summaries, the open hour from raw.
	min, _ := bl1009Read(t, b, path, with(map[string]any{"points": 180, "resolution": "minute"}))
	if min.Resolution != "minute" || min.BucketSeconds != 60 || min.Summary == nil || min.Summary.Source != "mixed" || min.Summary.SummaryHours != 2 ||
		len(min.Summary.RawHours) != 1 || min.Summary.RawHours[0].Reason != blackbox.SummaryNotFinished || !min.Summary.RawHours[0].Hour.Equal(invT0.Add(2*time.Hour)) {
		t.Fatalf("minute answer rests on %+v (bucket %d)", min.Summary, min.BucketSeconds)
	}
	if !strings.Contains(min.Summary.Say, "rawHours") || !slices.Contains(min.Summary.NotIncluded, "processes") || len(min.Processes) != 0 ||
		!slices.Contains(min.Summary.NotIncluded, "lines events.level*") || !slices.Contains(min.Summary.NotIncluded, "lines sqlLog.*.count") {
		t.Fatalf("the answer does not say what it leaves out: %+v", min.Summary)
	}
	if min.Samples != rawAns.Samples || min.Samples != 3*240-36 {
		t.Fatalf("samples: minute %d, raw %d", min.Samples, rawAns.Samples)
	}
	// Every line of the minute answer is a line of the raw answer with the same points (both at one-minute buckets here).
	// The keys only one of them has are pinned below: a figure the fold does not derive is absent, never a different number.
	rawLines := map[string]bbSeriesLine{}
	for _, l := range rawAns.Lines {
		rawLines[l.Key] = l
	}
	var onlyMinute, differ, labels []string
	minKeys := map[string]bool{}
	for _, l := range min.Lines {
		minKeys[l.Key] = true
		r, ok := rawLines[l.Key]
		if !ok {
			onlyMinute = append(onlyMinute, l.Key)
			continue
		}
		if l.Group != r.Group || l.Unit != r.Unit {
			t.Errorf("%s: group %q unit %q, raw %q %q", l.Key, l.Group, l.Unit, r.Group, r.Unit)
		}
		// A label may differ only where the raw answer adds a name the summary does not hold: the IIS site's display name, and
		// the sites of an HTTP queue.
		if l.Label != r.Label && !strings.HasPrefix(l.Key, "iisLog.W3SVC1.") {
			labels = append(labels, l.Key)
		}
		same := len(l.Points) == len(r.Points)
		for i := 0; same && i < len(l.Points); i++ {
			for j := range 4 {
				same = same && math.Abs(l.Points[i][j]-r.Points[i][j]) <= 1e-9*math.Max(1, math.Abs(r.Points[i][j]))
			}
		}
		if !same {
			differ = append(differ, l.Key)
		}
	}
	var onlyRaw []string
	for k := range rawLines {
		if !minKeys[k] {
			onlyRaw = append(onlyRaw, k)
		}
	}
	slices.Sort(onlyRaw)
	slices.Sort(onlyMinute)
	slices.Sort(differ)
	t.Logf("%d minute lines, %d raw lines; only raw %v; only minute %v; differ %v", len(min.Lines), len(rawAns.Lines), onlyRaw, onlyMinute, differ)
	if got, want := strings.Join(onlyRaw, " "), strings.Join(bl1009OnlyRaw, " "); got != want {
		t.Errorf("lines only the raw answer has:\n got %s\nwant %s", got, want)
	}
	if got, want := strings.Join(onlyMinute, " "), strings.Join(bl1009OnlyMinute, " "); got != want {
		t.Errorf("lines only the minute answer has:\n got %s\nwant %s", got, want)
	}
	if got, want := strings.Join(labels, " "), strings.Join(bl1009Labels, " "); got != want {
		t.Errorf("lines whose label differs:\n got %s\nwant %s", got, want)
	}
	if got, want := strings.Join(differ, " "), strings.Join(bl1009Differ, " "); got != want {
		t.Errorf("lines whose points differ:\n got %s\nwant %s", got, want)
	}
	// Gaps stay gaps: no line has a point in the hole, and the hole is listed.
	holeFrom, holeTo := invT0.Add(40*time.Minute).UnixMilli(), invT0.Add(49*time.Minute).UnixMilli()
	for _, l := range min.Lines {
		for _, p := range l.Points {
			if int64(p[0]) >= holeFrom && int64(p[0]) < holeTo {
				t.Fatalf("%s has a point at %v inside the hole", l.Key, time.UnixMilli(int64(p[0])).UTC())
			}
		}
	}
	listed := false
	for _, g := range min.Gaps {
		listed = listed || (!g.From.After(invT0.Add(40*time.Minute)) && !g.To.Before(invT0.Add(49*time.Minute)))
	}
	if !listed {
		t.Fatalf("the hole is not in the gaps: %+v", min.Gaps)
	}

	// Fewer points than minutes: whole-minute buckets that fit, still from the summaries.
	wide, _ := bl1009Read(t, b, path, with(map[string]any{"points": 60, "resolution": "minute"}))
	if wide.BucketSeconds != 180 {
		t.Fatalf("60 points over 3 hours = %d s buckets, want 180", wide.BucketSeconds)
	}
	for _, l := range wide.Lines {
		if len(l.Points) > 61 {
			t.Fatalf("%s has %d points", l.Key, len(l.Points))
		}
	}

	// No summary at all (an older recorder, or summaries off): the same lines, and the answer says every hour came from raw.
	sums, _ := filepath.Glob(filepath.Join(dir, "*.minute"))
	if len(sums) != 2 {
		t.Fatalf("%d summary files", len(sums))
	}
	saved, _ := os.ReadFile(sums[0])
	for _, p := range sums {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	none, _ := bl1009Read(t, b, path, with(map[string]any{"points": 180, "resolution": "minute"}))
	if none.Summary.Source != "raw" || none.Summary.SummaryHours != 0 || len(none.Summary.RawHours) != 3 || none.Summary.RawHours[0].Reason != blackbox.SummaryMissing {
		t.Fatalf("with no summary: %+v", none.Summary)
	}
	bl1009SameLines(t, "no summary", none.Lines, min.Lines)
	// A damaged summary is not used and the answer says so.
	if err := os.WriteFile(sums[0], saved[:len(saved)-40], 0o600); err != nil { //nolint:gosec // test data in a temp folder made by this test
		t.Fatal(err)
	}
	bad, _ := bl1009Read(t, b, path, with(map[string]any{"points": 180, "resolution": "minute"}))
	if bad.Summary.Source != "raw" || bad.Summary.RawHours[0].Reason != blackbox.SummaryDamaged {
		t.Fatalf("with a damaged summary: %+v", bad.Summary)
	}
	bl1009SameLines(t, "damaged summary", bad.Lines, min.Lines)
}

func bl1009SameLines(t *testing.T, what string, got, want []bbSeriesLine) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: %d lines, want %d", what, len(got), len(want))
	}
	for i := range want {
		if got[i].Key != want[i].Key || !slices.Equal(got[i].Points, want[i].Points) {
			t.Fatalf("%s: line %s differs from the answer built from summaries", what, want[i].Key)
		}
	}
}

// The known differences between the minute fold (blackbox.FoldRollup) and the raw series walk for bl1009Sample, pinned so a
// change is seen. Until the two walks are one (BL-1009 P-11) a minute answer has no line for the event counts per level
// (placed at each event's own time) and the summed SQL Server log counts; summary.notIncluded names both.
var (
	bl1009OnlyRaw    = []string{"events.level1", "sqlLog.MSSQLSERVER.startup.count"}
	bl1009OnlyMinute = []string{}
	bl1009Differ     = []string{}
	bl1009Labels     = []string{"http.Portal.currentQueueSize"}
)

const bl1009Golden = "testdata/bl1009-series-minute.golden.json"

// TestBL1009GoldenAnswer pins one minute-resolution answer (half an hour across the end of a summarized hour, the host lines
// only) in a file the MCP and CLI tests read too, so the three doors are compared with one set of numbers.
func TestBL1009GoldenAnswer(t *testing.T) {
	dir, _ := bl1009Folder(t, true)
	b, path := bl1009Env(t, dir)
	res := b.post(path, jb(map[string]any{"start": invT0.Add(105 * time.Minute), "end": invT0.Add(135 * time.Minute), "points": 30, "resolution": "minute"}))
	if res.Code != http.StatusOK {
		t.Fatalf("%d %s", res.Code, res.Body)
	}
	var ans map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	var host []any
	for _, l := range ans["lines"].([]any) {
		if l.(map[string]any)["group"] == "host" {
			host = append(host, l)
		}
	}
	if len(host) < 6 {
		t.Fatalf("%d host lines", len(host))
	}
	ans["lines"] = host
	if sum := ans["summary"].(map[string]any); sum["source"] != "mixed" || sum["summaryHours"] != float64(1) {
		t.Fatalf("summary = %v", sum)
	}
	got, err := json.MarshalIndent(ans, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(bl1009Golden, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(filepath.Clean(bl1009Golden))
	if err != nil {
		t.Fatalf("%v (regenerate with UPDATE_GOLDEN=1)", err)
	}
	if !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), got) {
		t.Fatalf("answer differs from %s (regenerate with UPDATE_GOLDEN=1 and read the diff)", bl1009Golden)
	}
}

// BL-1009: the Blackbox page does not send the summaries key. Saving its settings keeps a saved opt-in; only an explicit false turns it off.
func TestBL1009ApplyingWholeSettingsKeepsTheSummariesChoice(t *testing.T) {
	b := recordEnv(t, true, nil)
	cfg := b.pc.cfg
	cfg.Summaries = blackbox.SummariesOnOff(true)
	on, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if res := b.post("/api/blackbox/this-pc/apply", string(on)); res.Code != http.StatusOK || !b.pc.cfg.MinuteSummaries() {
		t.Fatalf("turn on = %d %s", res.Code, res.Body)
	}
	cfg = b.pc.cfg
	cfg.Summaries = nil
	cfg.IntervalSeconds = 30
	page, _ := cfg.Marshal()
	if strings.Contains(string(page), "summaries") {
		t.Fatalf("a body without the key still names it: %s", page)
	}
	if res := b.post("/api/blackbox/this-pc/apply", string(page)); res.Code != http.StatusOK || !b.pc.cfg.MinuteSummaries() || b.pc.cfg.IntervalSeconds != 30 {
		t.Fatalf("page save = %d, summaries %v, interval %d", res.Code, b.pc.cfg.MinuteSummaries(), b.pc.cfg.IntervalSeconds)
	}
	cfg = b.pc.cfg
	cfg.Summaries = blackbox.SummariesOnOff(false)
	off, _ := cfg.Marshal()
	if res := b.post("/api/blackbox/this-pc/apply", string(off)); res.Code != http.StatusOK || b.pc.cfg.MinuteSummaries() {
		t.Fatalf("turn off = %d, summaries %v", res.Code, b.pc.cfg.MinuteSummaries())
	}
}

// TestBL1009SeriesAutoAndMinutes (owner decision D-2 C): the route reads resolution with the one parser. auto answers from
// the per-minute summaries on a window over 2 hours and with every reading on a shorter one or when the call asks for what
// a summary cannot hold; a number of minutes gives steps of that width, equal to the one-minute answer merged; the
// answer names the step it used, and its summary carries the busiest-processes list (D-6).
func TestBL1009SeriesAutoAndMinutes(t *testing.T) {
	dir, _ := bl1009Folder(t, true)
	b, path := bl1009Env(t, dir)
	ask := func(start, end time.Time, extra map[string]any) (bl1009Answer, []byte) {
		t.Helper()
		body := map[string]any{"start": start, "end": end, "points": 180}
		for k, v := range extra {
			body[k] = v
		}
		return bl1009Read(t, b, path, body)
	}
	long, short := invT0.Add(3*time.Hour), invT0.Add(2*time.Hour)
	// auto over 3 hours is the minute answer, byte for byte.
	_, auto := ask(invT0, long, map[string]any{"resolution": "auto"})
	minAns, min := ask(invT0, long, map[string]any{"resolution": "minute"})
	if !bytes.Equal(auto, min) || minAns.Resolution != "minute" {
		t.Fatal("auto on a window over 2 hours does not answer what minute answers")
	}
	if _, one := ask(invT0, long, map[string]any{"resolution": "1"}); !bytes.Equal(one, min) {
		t.Fatal(`"1" does not answer what "minute" answers`)
	}
	if !strings.Contains(string(min), `"resolutionMinutes":1`) || !strings.Contains(string(min), `"busiestProcesses":[`) {
		t.Fatal("the minute answer does not name its step or carry the busiest-processes list")
	}
	// auto over exactly 2 hours, and auto with rows asked, are the raw answer.
	_, autoShort := ask(invT0, short, map[string]any{"resolution": "auto"})
	_, rawShort := ask(invT0, short, nil)
	if !bytes.Equal(autoShort, rawShort) {
		t.Fatal("auto on a window of 2 hours does not answer what raw answers")
	}
	_, autoRows := ask(invT0, long, map[string]any{"resolution": "auto", "viewLines": true})
	_, rawRows := ask(invT0, long, map[string]any{"viewLines": true})
	if !bytes.Equal(autoRows, rawRows) {
		t.Fatal("auto with what a summary cannot hold does not answer what raw answers")
	}
	// 5 minutes: buckets of 300 seconds; 60 points over 3 hours do not fit 1 minute, so the step widens and is named.
	five, fiveRaw := ask(invT0, long, map[string]any{"resolution": "5"})
	if five.Resolution != "minute" || five.BucketSeconds != 300 || !strings.Contains(string(fiveRaw), `"resolutionMinutes":5`) {
		t.Fatalf("5 minutes: resolution %q, bucket %d s", five.Resolution, five.BucketSeconds)
	}
	sixty, sixtyRaw := ask(invT0, long, map[string]any{"resolution": "60"})
	if sixty.BucketSeconds != 3600 || !strings.Contains(string(sixtyRaw), `"resolutionMinutes":60`) {
		t.Fatalf("60 minutes: bucket %d s", sixty.BucketSeconds)
	}
	wide, wideRaw := ask(invT0, long, map[string]any{"resolution": "1", "points": 60})
	if wide.BucketSeconds != 180 || !strings.Contains(string(wideRaw), `"resolutionMinutes":3`) {
		t.Fatalf("1 minute at 60 points over 3 hours: bucket %d s", wide.BucketSeconds)
	}
}
