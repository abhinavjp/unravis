package server

import (
	"sort"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/casestore"
)

// The IIS request-log group ("iisLog", BL-798 and BL-800) has one row per site folder in every sample. The generic walk of
// buildBBSeriesWith would chart every number of every row under one shared key cap, and a busy host with many sites would
// push the lines of the other groups out of it. So this group is charted here, from the typed rows, into its own set of
// buckets with its own cap: at most bbIISLogMaxKeys lines, and the other groups never lose a line to it.
//
// Counts are per sample window, not per second: a row counts what IIS logged since the previous read of the group, which
// is normally one sample interval and longer when the recorder has slowed its optional groups. The iisLog.coverSec line
// says how many seconds each sample covered. Percentiles are the upper edge of a duration bucket (an upper bound). A row
// that counted nothing (the recorder had just attached, or the folder could not be read) adds no point, so a chart
// breaks there instead of showing a zero.

const (
	bbIISLogMaxKeys = 400
	bbIISLogPrefix  = "iisLog"
)

// bbIISLogField is one charted number of a site row.
type bbIISLogField struct {
	suffix string
	label  string
	get    func(blackbox.IISLogSite) (float64, bool)
}

func iisCount(f func(*blackbox.IISLogCounts) uint64) func(blackbox.IISLogSite) (float64, bool) {
	return func(s blackbox.IISLogSite) (float64, bool) {
		if s.IISLogCounts == nil {
			return 0, false
		}
		return float64(f(s.IISLogCounts)), true
	}
}

func iisTime(f func(*blackbox.IISLogTimes) float64) func(blackbox.IISLogSite) (float64, bool) {
	return func(s blackbox.IISLogSite) (float64, bool) {
		if s.IISLogTimes == nil {
			return 0, false
		}
		return f(s.IISLogTimes), true
	}
}

// bbIISLogFields are the charted numbers, most useful first: a response cut to a few lines keeps the first ones for
// every site. The label is completed with the site (see bbIISLogLabel). What is recorded but not charted here (2xx and
// 3xx counts, the exact 500, 502, 503 and 504 counts, the 50th percentile, the timed count) is in the recorded sample.
var bbIISLogFields = []bbIISLogField{
	{"requests", "Requests logged in the sample window", iisCount(func(c *blackbox.IISLogCounts) uint64 { return c.Requests })},
	{"status5xx", "Requests that got a server error (5xx)", iisCount(func(c *blackbox.IISLogCounts) uint64 { return c.Status5xx })},
	{"p95Ms", "95th percentile time taken (upper bound)", iisTime(func(t *blackbox.IISLogTimes) float64 { return float64(t.P95Ms) })},
	{"maxMs", "Slowest request time taken", iisTime(func(t *blackbox.IISLogTimes) float64 { return float64(t.MaxMs) })},
	{"over1s", "Requests slower than 1 second", iisTime(func(t *blackbox.IISLogTimes) float64 { return float64(t.Over1s) })},
	{"over5s", "Requests slower than 5 seconds", iisTime(func(t *blackbox.IISLogTimes) float64 { return float64(t.Over5s) })},
	{"status4xx", "Requests that got a client error (4xx)", iisCount(func(c *blackbox.IISLogCounts) uint64 { return c.Status4xx })},
	{"over30s", "Requests slower than 30 seconds", iisTime(func(t *blackbox.IISLogTimes) float64 { return float64(t.Over30s) })},
	{"p99Ms", "99th percentile time taken (upper bound)", iisTime(func(t *blackbox.IISLogTimes) float64 { return float64(t.P99Ms) })},
	{"skipped", "Log lines that could not be read", func(s blackbox.IISLogSite) (float64, bool) {
		if s.IISLogCounts == nil {
			return 0, false
		}
		return float64(s.Skipped), true
	}},
	{"behindBytes", "Log bytes not read yet (backlog or a line still being written)", func(s blackbox.IISLogSite) (float64, bool) {
		if s.IISLogCounts == nil {
			return 0, false
		}
		return float64(s.BehindBytes), true
	}},
}

// bbIISLogGroupLines are the numbers that belong to the group, not to a site.
var bbIISLogGroupLines = []struct{ suffix, label string }{
	{"coverSec", "Seconds each IIS request-log sample covers"},
	{"omitted", "IIS sites with logging on that were not read (over the site limit)"},
}

// bbIISLogSeries collects the charted numbers of the iisLog group over a window.
type bbIISLogSeries struct {
	bk    *bbBuckets
	names map[string]string // W3SVC<id> to the site's name in the configuration
	seen  bool
}

func newBBIISLogSeries(start time.Time, width time.Duration, n int, m4 bool) *bbIISLogSeries {
	return &bbIISLogSeries{
		bk:    &bbBuckets{start: start, width: width, n: n, byKey: map[string][]bbAcc{}, maxKey: bbIISLogMaxKeys, m4: m4, edges: map[string][]casestore.M4Edges{}},
		names: map[string]string{},
	}
}

// add takes one sample's group reading.
func (x *bbIISLogSeries) add(t time.Time, g *blackbox.IISLogGroup) {
	if g == nil {
		return
	}
	x.seen = true
	if g.CoverSec > 0 {
		x.bk.add(bbJoin(bbIISLogPrefix, "coverSec"), t, float64(g.CoverSec))
	}
	if g.Omitted > 0 {
		x.bk.add(bbJoin(bbIISLogPrefix, "omitted"), t, float64(g.Omitted))
	}
	for _, site := range g.Sites {
		if _, ok := blackbox.IISLogSiteNumber(site.Name); !ok {
			continue // only a folder name W3SVC<id> is a key
		}
		if site.SiteName != "" {
			x.names[site.Name] = site.SiteName
		} else if _, known := x.names[site.Name]; !known {
			x.names[site.Name] = ""
		}
		for _, f := range bbIISLogFields {
			if v, ok := f.get(site); ok {
				x.bk.add(bbJoin(bbJoin(bbIISLogPrefix, site.Name), f.suffix), t, v)
			}
		}
	}
}

// bbIISLogLabel names a line in plain words, with the site when the configuration gave it a name.
func bbIISLogLabel(what, site, name string) string {
	if name != "" {
		return what + " (IIS site " + name + ", " + site + ")"
	}
	return what + " (IIS " + site + ")"
}

// lines are the group's lines: first the numbers of every site in the order of bbIISLogFields (so a cut response keeps the
// most useful numbers of all sites), then the group's own lines.
func (x *bbIISLogSeries) lines(m4 bool) []bbSeriesLine {
	if !x.seen {
		return nil
	}
	sites := make([]string, 0, len(x.names))
	for s := range x.names {
		sites = append(sites, s)
	}
	sort.Slice(sites, func(i, j int) bool {
		a, _ := blackbox.IISLogSiteNumber(sites[i])
		b, _ := blackbox.IISLogSiteNumber(sites[j])
		return a < b
	})
	var out []bbSeriesLine
	line := func(key, label string) {
		if _, ok := x.bk.byKey[key]; !ok {
			return
		}
		l := bbSeriesLine{Key: key, Group: bbIISLogPrefix, Label: label, Unit: bbSeriesUnit(key)}
		if m4 {
			l.M4 = x.bk.pointsM4(key)
		} else {
			l.Points = x.bk.points(key)
		}
		out = append(out, l)
	}
	for _, f := range bbIISLogFields {
		for _, site := range sites {
			line(bbJoin(bbJoin(bbIISLogPrefix, site), f.suffix), bbIISLogLabel(f.label, site, x.names[site]))
		}
	}
	for _, g := range bbIISLogGroupLines {
		line(bbJoin(bbIISLogPrefix, g.suffix), g.label)
	}
	return out
}
