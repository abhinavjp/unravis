package server

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1002 P-04 (BL-AUD-076): the recorder counts the IIS sites it leaves out by reason (P-14); the series answer carries
// those counts as group lines, so the chart and the three doors can say why a website has no line. A reading with no
// LeftOut adds no point (an older recorder), never a zero, and a zero count adds no point either.
func TestIISLogSeriesLeftOutLines(t *testing.T) {
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(2 * time.Minute)}
	samples := []blackbox.Sample{
		// Every site on this host is left out: the group still answers, with group lines only.
		iisLogSample(start, 0, &blackbox.IISLogGroup{CoverSec: 30, LeftOut: &blackbox.IISLogLeftOut{NotDaily: 2, Off: 1}}),
		iisLogSample(start.Add(30*time.Second), 1, &blackbox.IISLogGroup{CoverSec: 30, LeftOut: &blackbox.IISLogLeftOut{NotDaily: 2, Off: 1, Central: 3}}),
		// An older recorder: no LeftOut field, so no point for any of the three lines.
		iisLogSample(start.Add(60*time.Second), 2, &blackbox.IISLogGroup{CoverSec: 30}),
	}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
	got := map[string]bbSeriesLine{}
	for _, l := range ans.Lines {
		if l.Group != "iisLog" {
			continue
		}
		if strings.HasPrefix(l.Key, "iisLog.W3SVC") {
			t.Errorf("site line %s on a host whose sites are all left out", l.Key)
		}
		got[l.Key] = l
	}
	want := map[string]struct {
		points int
		last   float64
		label  string
	}{
		"iisLog.leftOutNotDaily": {2, 2, "IIS sites left out: log not daily"},
		"iisLog.leftOutOff":      {2, 1, "IIS sites left out: logging off"},
		"iisLog.leftOutCentral":  {1, 3, "IIS sites left out: one central log"},
	}
	for key, w := range want {
		l, ok := got[key]
		if !ok {
			t.Errorf("no line %s; lines = %v", key, slices.Sorted(maps.Keys(got)))
			continue
		}
		if l.Unit != "count" || l.Label != w.label || len(l.Points) != w.points || l.Points[len(l.Points)-1][1] != w.last {
			t.Errorf("%s = %+v, want %d points ending at %v, label %q", key, l, w.points, w.last, w.label)
		}
	}
	raw, err := os.ReadFile("testdata/series-iislog-keys.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		GroupKeys []string `json:"groupKeys"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, k := range fixture.GroupKeys {
		if _, ok := got["iisLog."+k]; !ok && k != "omitted" {
			t.Errorf("fixture group key %s is not answered", k)
		}
	}
	if len(fixture.GroupKeys) != 5 || !slices.Contains(fixture.GroupKeys, "leftOutOff") {
		t.Errorf("fixture groupKeys = %v, want the three left-out keys beside coverSec and omitted", fixture.GroupKeys)
	}
}
