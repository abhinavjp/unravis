package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

func iisLogSample(t time.Time, i int, g *blackbox.IISLogGroup) blackbox.Sample {
	s := fullSample(t, i)
	s.IISLog = g
	return s
}

func TestIISLogSeriesKeysLabelsUnitsAndOrder(t *testing.T) {
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(2 * time.Minute)}
	row := func(id int, name string, c *blackbox.IISLogCounts, tm *blackbox.IISLogTimes, behind uint64) blackbox.IISLogSite {
		return blackbox.IISLogSite{Name: fmt.Sprintf("W3SVC%d", id), SiteName: name, IISLogCounts: c, IISLogTimes: tm, BehindBytes: behind}
	}
	samples := []blackbox.Sample{
		// The first read after a restart attached: no counts, so nothing is charted for it.
		iisLogSample(start, 0, &blackbox.IISLogGroup{Sites: []blackbox.IISLogSite{{Name: "W3SVC1", SiteName: "Default Web Site", Flags: []string{blackbox.IISLogFlagReset}}}}),
		iisLogSample(start.Add(30*time.Second), 1, &blackbox.IISLogGroup{CoverSec: 30, Omitted: 3, Sites: []blackbox.IISLogSite{
			row(1, "Default Web Site", &blackbox.IISLogCounts{Requests: 100, Status4xx: 4, Status5xx: 2, Status500: 1, Status503: 1},
				&blackbox.IISLogTimes{Timed: 100, Over1s: 5, Over5s: 2, Over30s: 1, P50Ms: 7, P95Ms: 1023, P99Ms: 4095, MaxMs: 31000}, 0),
			// Counted, nothing logged: a real zero requests, but no durations, so no percentile.
			row(10, "", &blackbox.IISLogCounts{}, nil, 77),
		}}),
	}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)

	type want struct {
		unit, labelHas string
		value          float64
	}
	for key, w := range map[string]want{
		"iisLog.W3SVC1.requests":     {"count", "Requests logged in the sample window (IIS site Default Web Site, W3SVC1)", 100},
		"iisLog.W3SVC1.status5xx":    {"count", "server error (5xx)", 2},
		"iisLog.W3SVC1.status4xx":    {"count", "client error (4xx)", 4},
		"iisLog.W3SVC1.p95Ms":        {"ms", "95th percentile", 1023},
		"iisLog.W3SVC1.p99Ms":        {"ms", "99th percentile", 4095},
		"iisLog.W3SVC1.maxMs":        {"ms", "Slowest request", 31000},
		"iisLog.W3SVC1.over1s":       {"count", "slower than 1 second", 5},
		"iisLog.W3SVC1.over5s":       {"count", "slower than 5 seconds", 2},
		"iisLog.W3SVC1.over30s":      {"count", "slower than 30 seconds", 1},
		"iisLog.W3SVC1.behindBytes":  {"bytes", "not read yet", 0},
		"iisLog.W3SVC10.requests":    {"count", "(IIS W3SVC10)", 0},
		"iisLog.W3SVC10.behindBytes": {"bytes", "(IIS W3SVC10)", 77},
		"iisLog.coverSec":            {"sec", "Seconds each IIS request-log sample covers", 30},
		"iisLog.omitted":             {"count", "not read", 3},
	} {
		l := lineOf(ans, key)
		if l == nil || l.Group != "iisLog" || l.Unit != w.unit || !strings.Contains(l.Label, w.labelHas) || len(l.Points) != 1 || l.Points[0][1] != w.value {
			t.Errorf("%s: %+v (want %v)", key, l, w)
		}
	}
	// What was not measured is absent, never 0: the attach row, a quiet site's percentiles and durations.
	for _, key := range []string{"iisLog.W3SVC10.p95Ms", "iisLog.W3SVC10.maxMs", "iisLog.W3SVC10.over1s", "iisLog.W3SVC10.p99Ms"} {
		if l := lineOf(ans, key); l != nil {
			t.Errorf("%s was charted from a row that had no durations: %+v", key, l.Points)
		}
	}
	if l := lineOf(ans, "iisLog.W3SVC1.requests"); l != nil && len(l.Points) != 1 {
		t.Errorf("the attach round must not draw a point: %+v", l.Points)
	}
	// Recorded but not charted: the exact codes, the 2xx and 3xx counts, the median.
	for _, key := range []string{"iisLog.W3SVC1.status500", "iisLog.W3SVC1.status503", "iisLog.W3SVC1.status2xx", "iisLog.W3SVC1.p50Ms"} {
		if lineOf(ans, key) != nil {
			t.Errorf("%s is charted", key)
		}
	}
	// A cut response keeps the most useful number of every site: all sites' requests come before any site's p99.
	order := map[string]int{}
	for i, l := range ans.Lines {
		order[l.Key] = i
	}
	if !(order["iisLog.W3SVC10.requests"] < order["iisLog.W3SVC1.p95Ms"] && order["iisLog.W3SVC1.p95Ms"] < order["iisLog.W3SVC1.p99Ms"]) {
		t.Errorf("line order: %v", keysOf(ans.Lines))
	}
	// The group's cover counts the samples that carried it.
	for _, g := range ans.Groups {
		if g.Group == "iisLog" && g.Read != 2 {
			t.Errorf("iisLog read = %d", g.Read)
		}
	}
	// An old recording (no iisLog at all) has no such lines and still lists the group as unread.
	old := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, []blackbox.Sample{fullSampleWithout(start)}, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
	for _, l := range old.Lines {
		if l.Group == "iisLog" {
			t.Errorf("old recording has %s", l.Key)
		}
	}
	// The walk must not also chart the raw rows: no key under a site list's field names.
	for _, l := range ans.Lines {
		if strings.Contains(l.Key, ".sites.") || strings.HasPrefix(l.Key, "iisLog.siteName") {
			t.Errorf("raw walk key %s", l.Key)
		}
	}
}

func fullSampleWithout(t time.Time) blackbox.Sample {
	s := fullSample(t, 0)
	s.IISLog = nil
	return s
}

// A host with many sites must not push the other groups' lines out of the shared key cap.
func TestIISLogSeriesCannotCrowdOutOtherGroups(t *testing.T) {
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(2 * time.Minute)}
	var sites []blackbox.IISLogSite
	for id := 1; id <= 32; id++ {
		sites = append(sites, blackbox.IISLogSite{
			Name: fmt.Sprintf("W3SVC%d", id), SiteName: fmt.Sprintf("Site number %d", id),
			IISLogCounts: &blackbox.IISLogCounts{Requests: 10, Status4xx: 1, Status5xx: 1},
			IISLogTimes:  &blackbox.IISLogTimes{Timed: 10, Over1s: 1, Over5s: 1, Over30s: 1, P50Ms: 1, P95Ms: 2, P99Ms: 3, MaxMs: 4},
			Skipped:      1, BehindBytes: 1,
		})
	}
	var without, with []blackbox.Sample
	for i := 0; i < 4; i++ {
		ts := start.Add(time.Duration(i) * 30 * time.Second)
		without = append(without, fullSampleWithout(ts))
		with = append(with, iisLogSample(ts, i, &blackbox.IISLogGroup{CoverSec: 30, Sites: sites}))
	}
	m := blackbox.Manifest{IntervalSeconds: 30}
	base := buildBBSeries(m, without, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
	full := buildBBSeries(m, with, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
	if full.Truncated {
		t.Fatal("32 sites truncated the answer")
	}
	have := map[string]bool{}
	n := 0
	for _, l := range full.Lines {
		have[l.Key] = true
		if l.Group == "iisLog" {
			n++
		}
	}
	for _, l := range base.Lines {
		if !have[l.Key] {
			t.Errorf("%s was lost when 32 sites were added", l.Key)
		}
	}
	if want := 32*len(bbIISLogFields) + 1; n != want {
		t.Errorf("%d iisLog lines, want %d", n, want)
	}
	if n > bbIISLogMaxKeys {
		t.Errorf("%d lines is over the group's own cap %d", n, bbIISLogMaxKeys)
	}
}

func TestIISLogSeriesAdversarialRows(t *testing.T) {
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	hostile := &blackbox.IISLogGroup{Sites: []blackbox.IISLogSite{
		{Name: "../../etc/passwd", IISLogCounts: &blackbox.IISLogCounts{Requests: 1}},
		{Name: "W3SVC", IISLogCounts: &blackbox.IISLogCounts{Requests: 2}},
		{Name: "W3SVC1.p95Ms", IISLogCounts: &blackbox.IISLogCounts{Requests: 3}},
		{Name: "W3SVC7", SiteName: "<script>alert(1)</script>", IISLogCounts: &blackbox.IISLogCounts{Requests: 4}},
	}}
	s := iisLogSample(start, 0, hostile)
	// Through JSON, as a recording is read from disk.
	raw, _ := json.Marshal(s)
	var back blackbox.Sample
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, []blackbox.Sample{back}, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	var keys []string
	for _, l := range ans.Lines {
		if l.Group == "iisLog" {
			keys = append(keys, l.Key)
		}
	}
	if len(keys) == 0 {
		t.Fatal("the one valid row was not charted")
	}
	for _, k := range keys {
		if !strings.HasPrefix(k, "iisLog.W3SVC7.") {
			t.Fatalf("only a folder name W3SVC<id> becomes a key, got %v", keys)
		}
	}
	// The site name is data for a label, never part of a key.
	if l := lineOf(ans, "iisLog.W3SVC7.requests"); l == nil || !strings.Contains(l.Label, "<script>") {
		t.Fatalf("label %+v", l)
	}
}
