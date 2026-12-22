package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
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
			row(1, "Default Web Site", &blackbox.IISLogCounts{Requests: 100, Status2xx: 90, Status3xx: 4, Status4xx: 2, Status5xx: 4, Status500: 1, Status502: 1, Status503: 1, Status504: 1},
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
		"iisLog.W3SVC1.status5xx":    {"count", "server error (5xx)", 4},
		"iisLog.W3SVC1.status4xx":    {"count", "client error (4xx)", 2},
		"iisLog.W3SVC1.p95Ms":        {"ms", "95th percentile", 1023},
		"iisLog.W3SVC1.p99Ms":        {"ms", "99th percentile", 4095},
		"iisLog.W3SVC1.maxMs":        {"ms", "Slowest request", 31000},
		"iisLog.W3SVC1.over1s":       {"count", "slower than 1 second", 5},
		"iisLog.W3SVC1.over5s":       {"count", "slower than 5 seconds", 2},
		"iisLog.W3SVC1.over30s":      {"count", "slower than 30 seconds", 1},
		"iisLog.W3SVC1.status2xx":    {"count", "succeeded (2xx)", 90},
		"iisLog.W3SVC1.status3xx":    {"count", "redirection response (3xx)", 4},
		"iisLog.W3SVC1.status500":    {"count", "internal server error (500)", 1},
		"iisLog.W3SVC1.status502":    {"count", "bad gateway error (502)", 1},
		"iisLog.W3SVC1.status503":    {"count", "service unavailable error (503)", 1},
		"iisLog.W3SVC1.status504":    {"count", "gateway timeout (504)", 1},
		"iisLog.W3SVC1.p50Ms":        {"ms", "at most", 7},
		"iisLog.W3SVC1.timed":        {"count", "recorded duration", 100},
		"iisLog.W3SVC1.skipped":      {"count", "Log lines that could not be read", 0},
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
	var siteKeys []string
	for _, l := range ans.Lines {
		if suffix, ok := strings.CutPrefix(l.Key, "iisLog.W3SVC1."); ok && !strings.HasPrefix(suffix, "flag") {
			siteKeys = append(siteKeys, suffix)
		}
	}
	wantOrder := []string{"requests", "status5xx", "p95Ms", "maxMs", "over1s", "over5s", "status4xx", "over30s", "p99Ms",
		"status2xx", "status3xx", "status500", "status502", "status503", "status504", "p50Ms", "timed", "skipped", "behindBytes"}
	if !slices.Equal(siteKeys, wantOrder) {
		t.Errorf("site keys = %v, want %v", siteKeys, wantOrder)
	}
	// A cut response keeps the most useful number of every site: all sites' requests come before any site's p99.
	order := map[string]int{}
	for i, l := range ans.Lines {
		order[l.Key] = i
	}
	if order["iisLog.W3SVC10.requests"] >= order["iisLog.W3SVC1.p95Ms"] || order["iisLog.W3SVC1.p95Ms"] >= order["iisLog.W3SVC1.p99Ms"] {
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

func TestIISLogSeriesFullKeyList(t *testing.T) {
	raw, err := os.ReadFile("testdata/series-iislog-keys.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		SiteKeys []string `json:"siteKeys"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	sample := iisLogSample(start, 0, &blackbox.IISLogGroup{Sites: []blackbox.IISLogSite{{
		Name: "W3SVC1", IISLogCounts: &blackbox.IISLogCounts{}, IISLogTimes: &blackbox.IISLogTimes{},
	}}})
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, []blackbox.Sample{sample}, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	var keys []string
	for _, l := range ans.Lines {
		if suffix, ok := strings.CutPrefix(l.Key, "iisLog.W3SVC1."); ok {
			keys = append(keys, suffix)
		}
	}
	if len(fixture.SiteKeys) != 19 || !slices.Equal(keys, fixture.SiteKeys) {
		t.Fatalf("site keys = %v, fixture = %v", keys, fixture.SiteKeys)
	}
}

func TestIISLogSeriesFlagLines(t *testing.T) {
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	flaggedAt := start.Add(30 * time.Second)
	win := bbWindow{Start: start, End: start.Add(time.Minute)}
	samples := []blackbox.Sample{
		iisLogSample(start, 0, &blackbox.IISLogGroup{Sites: []blackbox.IISLogSite{
			{Name: "W3SVC1", IISLogCounts: &blackbox.IISLogCounts{}, Flags: []string{"unknown"}},
			{Name: "W3SVC2", IISLogCounts: &blackbox.IISLogCounts{}},
		}}),
		iisLogSample(flaggedAt, 1, &blackbox.IISLogGroup{CoverSec: 30, Sites: []blackbox.IISLogSite{
			{Name: "W3SVC1", Flags: []string{"reset", "rollover", "noTimeTaken", "layoutUnverified", "behind", "unreadable"}},
		}}),
	}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 2)
	var flags []string
	seenFlag := false
	for _, l := range ans.Lines {
		if l.Group != "iisLog" {
			continue
		}
		if suffix, ok := strings.CutPrefix(l.Key, "iisLog.W3SVC1.flag"); ok {
			seenFlag = true
			flags = append(flags, suffix)
			want := bbSeriesPoint{float64(flaggedAt.UnixMilli()), 1, 1, 1}
			if l.Unit != "count" || !slices.Equal(l.Points, []bbSeriesPoint{want}) ||
				!strings.Contains(l.Label, "A point means") || !strings.Contains(l.Label, "No point means it did not happen") {
				t.Errorf("flag line = %+v, want a single point %v with an explanatory label", l, want)
			}
		} else if strings.Contains(l.Key, ".flag") || seenFlag {
			t.Errorf("unexpected line %s", l.Key)
		}
	}
	if want := []string{"Reset", "Rollover", "NoTimeTaken", "LayoutUnverified", "Behind", "Unreadable"}; !slices.Equal(flags, want) {
		t.Errorf("flags = %v, want %v", flags, want)
	}
}

// With 32 sites and 600 points, the full responses measured 9,043,963 bytes for
// default JSON, 7,866,713 bytes for M4 JSON, and 9,388,842 bytes for M4 binary.
func TestIISLogSeriesWorstCaseSize(t *testing.T) {
	const points = 600
	const cadence = 30 * time.Second
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(points*cadence - time.Second)}
	group := &blackbox.IISLogGroup{CoverSec: 30, Omitted: 1, ReadCapped: true}
	for id := 1; id <= 32; id++ {
		group.Sites = append(group.Sites, blackbox.IISLogSite{
			Name: fmt.Sprintf("W3SVC%d", id), SiteName: strings.Repeat("a", 120),
			IISLogCounts: &blackbox.IISLogCounts{Requests: 100000, Status2xx: 80000, Status3xx: 10000, Status4xx: 5000, Status5xx: 5000,
				Status500: 2000, Status502: 1000, Status503: 1000, Status504: 1000},
			IISLogTimes: &blackbox.IISLogTimes{Timed: 99999, Over1s: 5000, Over5s: 2000, Over30s: 1000, P50Ms: 255, P95Ms: 1023, P99Ms: 32767, MaxMs: 65000},
			Skipped:     100, BehindBytes: 100000,
			Flags: []string{"reset", "rollover", "noTimeTaken", "layoutUnverified", "behind", "unreadable"},
		})
	}
	samples := make([]blackbox.Sample, 0, points)
	for i := range points {
		samples = append(samples, iisLogSample(start.Add(time.Duration(i)*cadence), i, group))
	}
	manifest := blackbox.Manifest{IntervalSeconds: 30}
	for _, m4 := range []bool{false, true} {
		ans := buildBBSeriesShape(manifest, samples, blackbox.ReadReport{}, blackbox.StateInfo{}, win, points, m4, true)
		if !ans.Truncated {
			t.Fatalf("m4=%t: expected the IIS lines to be trimmed", m4)
		}
		siteKeys := make([]int, bbIISLogFullSites)
		optionalCut := false
		groupBytes := 0
		for _, field := range bbIISLogFields {
			for id := bbIISLogFullSites + 1; id <= 32; id++ {
				kept := lineOf(ans, fmt.Sprintf("iisLog.W3SVC%d.%s", id, field.suffix)) != nil
				if kept && optionalCut {
					t.Errorf("m4=%t: kept optional site %d field %s after a higher-priority line was cut", m4, id, field.suffix)
				}
				optionalCut = optionalCut || !kept
			}
		}
		for _, l := range ans.Lines {
			if l.Group != "iisLog" {
				continue
			}
			groupBytes += bbIISLogLineBytes(l)
			site, _, _ := strings.Cut(strings.TrimPrefix(l.Key, "iisLog."), ".")
			if id, ok := blackbox.IISLogSiteNumber(site); ok && id >= 1 && id <= bbIISLogFullSites {
				siteKeys[id-1]++
			}
			if l.Key == "iisLog.readCapped" || len(l.Points)+len(l.M4) != points {
				t.Errorf("m4=%t: unexpected line or point count for %s", m4, l.Key)
			}
		}
		for i, n := range siteKeys {
			if n != 25 {
				t.Errorf("m4=%t: site %d kept %d lines, want 25", m4, i+1, n)
			}
		}
		if groupBytes > bbIISLogByteBudget || lineOf(ans, "iisLog.coverSec") == nil || lineOf(ans, "iisLog.omitted") == nil {
			t.Errorf("m4=%t: group bytes = %d or group lines are missing", m4, groupBytes)
		}

		jsonResponse := httptest.NewRecorder()
		writeJSON(jsonResponse, http.StatusOK, ans, maxResponseBytes)
		t.Logf("JSON (m4=%t): HTTP %d, %d bytes", m4, jsonResponse.Code, jsonResponse.Body.Len())
		if jsonResponse.Code != http.StatusOK || jsonResponse.Body.Len() >= maxResponseBytes {
			t.Errorf("JSON (m4=%t) exceeded the response limit or failed to encode", m4)
		}
		if m4 {
			binaryResponse := httptest.NewRecorder()
			writeBBSeriesBinary(binaryResponse, ans)
			t.Logf("M4 binary: HTTP %d, %d bytes", binaryResponse.Code, binaryResponse.Body.Len())
			if binaryResponse.Code != http.StatusOK || binaryResponse.Body.Len() >= maxResponseBytes {
				t.Error("M4 binary exceeded the response limit or failed to encode")
			}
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

// The group's own cap holds the worst case: 32 sites with every field and every flag, plus every group line (cover, omitted and
// the three left-out counts). A cap that forgot a group line would truncate the answer and drop a left-out count.
func TestIISLogSeriesCapHoldsEverySiteLineAndEveryGroupLine(t *testing.T) {
	start := time.Date(2026, 12, 6, 6, 0, 0, 0, time.UTC)
	win := bbWindow{Start: start, End: start.Add(2 * time.Minute)}
	flags := []string{blackbox.IISLogFlagReset, blackbox.IISLogFlagRollover, blackbox.IISLogFlagNoTime, blackbox.IISLogFlagUnverified, blackbox.IISLogFlagBehind, blackbox.IISLogFlagUnreadable}
	var sites []blackbox.IISLogSite
	for id := 1; id <= 32; id++ {
		sites = append(sites, blackbox.IISLogSite{
			Name:         fmt.Sprintf("W3SVC%d", id),
			IISLogCounts: &blackbox.IISLogCounts{Requests: 10, Status2xx: 1, Status3xx: 1, Status4xx: 1, Status5xx: 1, Status500: 1, Status502: 1, Status503: 1, Status504: 1},
			IISLogTimes:  &blackbox.IISLogTimes{Timed: 10, Over1s: 1, Over5s: 1, Over30s: 1, P50Ms: 1, P95Ms: 2, P99Ms: 3, MaxMs: 4},
			Skipped:      1, BehindBytes: 1, Flags: flags,
		})
	}
	var with []blackbox.Sample
	for i := 0; i < 4; i++ {
		ts := start.Add(time.Duration(i) * 30 * time.Second)
		with = append(with, iisLogSample(ts, i, &blackbox.IISLogGroup{CoverSec: 30, Omitted: 3, LeftOut: &blackbox.IISLogLeftOut{NotDaily: 1, Off: 1, Central: 1}, Sites: sites}))
	}
	ans := buildBBSeries(blackbox.Manifest{IntervalSeconds: 30}, with, blackbox.ReadReport{}, blackbox.StateInfo{}, win, 4)
	n, have := 0, map[string]bool{}
	for _, l := range ans.Lines {
		if l.Group == "iisLog" {
			n++
			have[l.Key] = true
		}
	}
	if ans.Truncated {
		t.Errorf("the worst case truncated the answer (%d iisLog lines, cap %d)", n, bbIISLogMaxKeys)
	}
	for _, g := range bbIISLogGroupLines {
		if !have["iisLog."+g.suffix] {
			t.Errorf("group line iisLog.%s was lost", g.suffix)
		}
	}
	if n != bbIISLogMaxKeys {
		t.Errorf("%d iisLog lines, the cap is %d", n, bbIISLogMaxKeys)
	}
}
