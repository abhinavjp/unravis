package server

import (
	"encoding/json"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// C20: the start and exit counts of the hourly file lines become host lines (a baseline sample gives none, a quiet one a
// real 0), and the started image names come back as processStarts, most often first.
func TestSeriesProcessStartsAndExits(t *testing.T) {
	start := time.Unix(3600, 0).UTC()
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	lines := []string{
		`{"v":1,"run":"r","seq":1,"t":"1970-01-01T01:00:00Z","procBaseline":true}`,
		`{"v":1,"run":"r","seq":2,"t":"1970-01-01T01:00:15Z","procStarts":3,"procExits":1,"procStartNames":["TiWorker.exe","MsMpEng.exe"]}`,
		`{"v":1,"run":"r","seq":3,"t":"1970-01-01T01:00:30Z","procStarts":0,"procExits":0}`,
		`{"v":1,"run":"r","seq":4,"t":"1970-01-01T01:00:45Z","procStarts":1,"procExits":2,"procStartNames":["TiWorker.exe"],"procStartNamesMore":2}`,
	}
	var samples []blackbox.Sample
	for _, l := range lines {
		var s blackbox.Sample
		if err := json.Unmarshal([]byte(l), &s); err != nil {
			t.Fatal(err)
		}
		samples = append(samples, s)
	}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 15}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
	st := lineOf(ans, "procStarts")
	if st == nil || st.Group != "host" || st.Unit != "count" || len(st.Points) != 3 {
		t.Fatalf("procStarts line = %+v, want 3 points (the baseline gives none)", st)
	}
	if st.Points[1][1] != 0 {
		t.Errorf("the quiet sample must read 0, got %v", st.Points[1])
	}
	if ex := lineOf(ans, "procExits"); ex == nil || len(ex.Points) != 3 || ex.Points[2][1] != 2 {
		t.Errorf("procExits line = %+v", ex)
	}
	if more := lineOf(ans, "procStartNamesMore"); more != nil {
		t.Errorf("the left-out name count is not a measurement: %+v", more)
	}
	if len(ans.ProcessStarts) != 2 {
		t.Fatalf("processStarts = %+v", ans.ProcessStarts)
	}
	tw, mp := ans.ProcessStarts[0], ans.ProcessStarts[1]
	if tw.Name != "TiWorker.exe" || tw.Samples != 2 || !tw.First.Equal(start.Add(15*time.Second)) || !tw.Last.Equal(start.Add(45*time.Second)) {
		t.Errorf("TiWorker start = %+v", tw)
	}
	if mp.Name != "MsMpEng.exe" || mp.Samples != 1 {
		t.Errorf("MsMpEng start = %+v", mp)
	}
}
