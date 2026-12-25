package server

import (
	"slices"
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
// that counted nothing (the recorder had just attached, or the folder could not be read) adds no numeric point, so
// the measurement line breaks there. Flag lines can still mark those readings.

// bbIISLogMaxKeys is the group's own line cap: every field and flag of the 32 sites the recorder reads at most (iisLogMaxSites in
// internal/blackbox), plus every group line (coverSec, omitted and the three left-out counts).
var bbIISLogMaxKeys = 32*(len(bbIISLogFields)+len(bbIISLogFlags)) + len(bbIISLogGroupLines)

const (
	bbIISLogByteBudget = 8 << 20
	bbIISLogFullSites  = 8
	bbIISLogPrefix     = "iisLog"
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

// bbIISLogFields are the charted numbers in priority order. The label is completed with the site (see bbIISLogLabel).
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
	{"status2xx", "Requests that succeeded (2xx)", iisCount(func(c *blackbox.IISLogCounts) uint64 { return c.Status2xx })},
	{"status3xx", "Requests that got a redirection response (3xx)", iisCount(func(c *blackbox.IISLogCounts) uint64 { return c.Status3xx })},
	{"status500", "Requests that got an internal server error (500)", iisCount(func(c *blackbox.IISLogCounts) uint64 { return c.Status500 })},
	{"status502", "Requests that got a bad gateway error (502)", iisCount(func(c *blackbox.IISLogCounts) uint64 { return c.Status502 })},
	{"status503", "Requests that got a service unavailable error (503)", iisCount(func(c *blackbox.IISLogCounts) uint64 { return c.Status503 })},
	{"status504", "Requests that got a gateway timeout (504)", iisCount(func(c *blackbox.IISLogCounts) uint64 { return c.Status504 })},
	{"p50Ms", "Half of timed requests took at most this long", iisTime(func(t *blackbox.IISLogTimes) float64 { return float64(t.P50Ms) })},
	{"timed", "Requests with a recorded duration", iisTime(func(t *blackbox.IISLogTimes) float64 { return float64(t.Timed) })},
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

var bbIISLogFlags = []struct{ flag, suffix, event string }{
	{blackbox.IISLogFlagReset, "flagReset", "the recorder started reading this log from a new position"},
	{blackbox.IISLogFlagRollover, "flagRollover", "the recorder moved to the next day's log file"},
	{blackbox.IISLogFlagNoTime, "flagNoTimeTaken", "the log had no column for request duration"},
	{blackbox.IISLogFlagUnverified, "flagLayoutUnverified", "the recorder could not confirm the log's column layout"},
	{blackbox.IISLogFlagBehind, "flagBehind", "the recorder still had log bytes to catch up on"},
	{blackbox.IISLogFlagUnreadable, "flagUnreadable", "the recorder could not read the log"},
}

// bbIISLogGroupLines are the numbers that belong to the group, not to a site.
var bbIISLogGroupLines = []struct{ suffix, label string }{
	{"coverSec", "Seconds each IIS request-log sample covers"},
	{"omitted", "IIS sites with logging on that were not read (over the site limit)"},
	{"leftOutNotDaily", "IIS sites left out: log not daily"},
	{"leftOutOff", "IIS sites left out: logging off"},
	{"leftOutCentral", "IIS sites left out: one central log"},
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
	// Why sites are left out (BL-1002 P-04): a point only for a count above zero, and none at all from a recorder that
	// does not write the field yet, so the screen shows no left-out sentence there.
	if lo := g.LeftOut; lo != nil {
		for _, c := range []struct {
			suffix string
			n      int
		}{{"leftOutNotDaily", lo.NotDaily}, {"leftOutOff", lo.Off}, {"leftOutCentral", lo.Central}} {
			if c.n > 0 {
				x.bk.add(bbJoin(bbIISLogPrefix, c.suffix), t, float64(c.n))
			}
		}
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
		prefix := bbJoin(bbIISLogPrefix, site.Name)
		for _, f := range bbIISLogFields {
			if v, ok := f.get(site); ok {
				x.bk.add(bbJoin(prefix, f.suffix), t, v)
			}
		}
		for _, f := range bbIISLogFlags {
			if slices.Contains(site.Flags, f.flag) {
				x.bk.add(bbJoin(prefix, f.suffix), t, 1)
			}
		}
	}
}

// bbIISLogLabel names a line in plain words, with the site when the configuration gave it a name.
func bbIISLogLabel(what, site, name string) string {
	if name = blackbox.IISShownName(site, name); name != "" {
		return what + " (IIS site " + name + ", " + site + ")"
	}
	return what + " (IIS " + site + ")"
}

// lines emits site numbers in field priority order, then group numbers, then site flags.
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
		if a == b {
			return sites[i] < sites[j]
		}
		return a < b
	})
	var out []bbSeriesLine
	var sizes []int
	var removable []int
	total := 0
	line := func(key, label string, canRemove bool) {
		if _, ok := x.bk.byKey[key]; !ok {
			return
		}
		l := bbSeriesLine{Key: key, Group: bbIISLogPrefix, Label: label, Unit: bbSeriesUnit(key)}
		if m4 {
			l.M4 = x.bk.pointsM4(key)
		} else {
			l.Points = x.bk.points(key)
		}
		size := bbIISLogLineBytes(l)
		total += size
		if canRemove {
			removable = append(removable, len(out))
		}
		sizes = append(sizes, size)
		out = append(out, l)
	}
	for _, f := range bbIISLogFields {
		for i, site := range sites {
			line(bbJoin(bbJoin(bbIISLogPrefix, site), f.suffix), bbIISLogLabel(f.label, site, x.names[site]), i >= bbIISLogFullSites)
		}
	}
	for _, g := range bbIISLogGroupLines {
		line(bbJoin(bbIISLogPrefix, g.suffix), g.label, false)
	}
	for _, f := range bbIISLogFlags {
		label := "A point means " + f.event + " in this reading. No point means it did not happen."
		for i, site := range sites {
			line(bbJoin(bbJoin(bbIISLogPrefix, site), f.suffix), bbIISLogLabel(label, site, x.names[site]), i >= bbIISLogFullSites)
		}
	}
	for i := len(removable) - 1; i >= 0 && total > bbIISLogByteBudget; i-- {
		index := removable[i]
		total -= sizes[index]
		out[index] = bbSeriesLine{}
		x.bk.over = true
	}
	return slices.DeleteFunc(out, func(l bbSeriesLine) bool { return l.Key == "" })
}

// Use the larger encoding for M4, which can be sent as either JSON or a binary frame.
// Include a comma per line so the estimate also accounts for array separators.
func bbIISLogLineBytes(l bbSeriesLine) int {
	encoded, _ := l.MarshalJSON() // Bucket values and labels are JSON-encodable.
	size := len(encoded) + 1
	if l.M4 != nil {
		l.Binary = true
		header, _ := l.MarshalJSON()
		size = max(size, len(header)+1+len(l.M4)*bbSeriesBinaryCell)
	}
	return size
}
