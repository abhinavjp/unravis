// Package blackboxwords says, in Go, what the Blackbox "What happened" and "Latest compared" views say on screen, from the same
// series answer. The command line, the MCP tool and Code mode use it. The view's own words are in
// web/src/lib/blackboxHappened.ts and copy/blackboxChartsCopy.ts, joined as BlackboxCharts.svelte joins them
// (web/tests/helpers/blackboxHappenedText.ts); testdata/happened_golden.json is checked
// by both sides, so a wording change on one side fails the other. It adds no sentence of its own. Times are UTC.
//
// Every text that came from the recorded PC goes through safeText (a file name only, one line, no control or direction-changing
// characters, cut short), and a note's detail is only read by fixed-format parsers, never repeated.
package blackboxwords

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	maxListed    = 60
	maxEventDots = 120
	maxLines     = 24
	maxAlignSpan = 7 * 24 * time.Hour
	// Points is the number of buckets the view asks for when its chart is 600 pixels wide or wider.
	Points = 600
)

// Request is the body the view sends to POST /api/blackbox/{id}/series.
type Request struct {
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Points int       `json:"points"`
	Width  int       `json:"width"`
	Shape  string    `json:"shape"`
	// ViewLines asks the app for only the lines the two views read (NeededLines), so a long answer stays inside the reply limit.
	// The screen never sets it: it reads the whole answer in a smaller binary form.
	ViewLines bool `json:"viewLines,omitempty"`
}

// NeededLines says which of an answer's line keys the two views read: the counters picked on first open (else the first line) and
// the Windows event count lines.
func NeededLines(keys []string) []bool {
	keep, picked := make([]bool, len(keys)), false
	for i, k := range keys {
		usual := slices.Contains(defaultKeys, k)
		picked = picked || usual
		keep[i] = usual || levelKeyRe.MatchString(k)
	}
	if !picked && len(keys) > 0 {
		keep[0] = true
	}
	return keep
}

// AlignedRequest is the view's request for a range: whole buckets of the recording interval, ending on a bucket edge
// (alignedRequest in web/src/lib/blackboxSeries.ts). It is one request, so it is also kept inside the server's 7 day limit; the screen
// reads long ranges in parts instead. An unknown interval counts as 15 seconds.
func AlignedRequest(start, end time.Time, intervalSeconds float64) Request {
	startMs, endMs := start.UnixMilli(), end.UnixMilli()
	if intervalSeconds == 0 {
		intervalSeconds = 15
	}
	iv := math.Max(1, jsRound(intervalSeconds))
	spanS := math.Max(1, float64(endMs-startMs)/1000)
	step := iv * math.Max(1, math.Ceil(spanS/Points/iv)) * 1000
	alignedEnd := math.Ceil(float64(endMs)/step) * step
	points := math.Min(Points, math.Min(math.Floor(float64(maxAlignSpan.Milliseconds())/step), math.Max(1, math.Ceil((alignedEnd-float64(startMs))/step))))
	return Request{Start: time.UnixMilli(int64(alignedEnd - points*step)).UTC(), End: time.UnixMilli(int64(alignedEnd)).UTC(),
		Points: int(points), Width: Points, Shape: "m4"}
}

// Answer is the part of the series answer the two views read. A point is [bucket start ms, average, lowest, highest, ...].
type Answer struct {
	Start           string  `json:"start"`
	End             string  `json:"end"`
	BucketSeconds   float64 `json:"bucketSeconds"`
	IntervalSeconds float64 `json:"intervalSeconds"`
	Samples         int     `json:"samples"`
	Lines           []Line  `json:"lines"`
	Groups          []struct {
		Read    int `json:"read"`
		Missing int `json:"missing"`
		Slow    int `json:"slow"`
		Busy    int `json:"busy"`
	} `json:"groups"`
	Gaps []struct {
		From    string  `json:"from"`
		To      string  `json:"to"`
		Seconds float64 `json:"seconds"`
		Cause   string  `json:"cause"`
	} `json:"gaps"`
	Markers  []Marker `json:"markers"`
	EventIDs []struct {
		Channel float64 `json:"channel"`
		EventID float64 `json:"eventId"`
		Level   float64 `json:"level"`
		Count   float64 `json:"count"`
	} `json:"eventIds"`
	Dumps []struct {
		Name   string  `json:"name"`
		Size   float64 `json:"size"`
		MTime  string  `json:"mtime"`
		Target string  `json:"target"`
	} `json:"dumps"`
	State *struct {
		State  string `json:"state"`
		Label  string `json:"label"`
		Detail string `json:"detail"`
		Tone   string `json:"tone"`
	} `json:"state"`
	Truncated bool `json:"truncated"`
	Read      struct {
		Files   int   `json:"files"`
		Torn    int   `json:"torn"`
		Dropped []any `json:"dropped"`
		Missing []any `json:"missing"`
	} `json:"read"`
}

// Line is one recorded counter.
type Line struct {
	Key    string      `json:"key"`
	Group  string      `json:"group"`
	Label  string      `json:"label"`
	Unit   string      `json:"unit"`
	Points [][]float64 `json:"points"`
}

// Marker is one recorder note.
type Marker struct {
	T      string `json:"t"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// Text is both views as text, in the order the screen shows them. An empty string or list means the screen shows nothing there.
type Text struct {
	RecordedSpan   string   `json:"recordedSpan"`
	Chips          []Chip   `json:"chips"`
	NoSamples      string   `json:"noSamples"`
	Verdict        string   `json:"verdict"`
	VerdictScope   string   `json:"verdictScope"`
	RangeBefore    string   `json:"rangeBefore"`
	About          []string `json:"about"`
	HeldCount      string   `json:"heldCount"`
	HeldSplit      []string `json:"heldSplit"`
	NormalGaps     []string `json:"normalGaps"`
	NormalGapsMore string   `json:"normalGapsMore"`
	Items          []Item   `json:"items"`
	Empty          string   `json:"empty"`
	More           string   `json:"more"`
	NamesNote      string   `json:"namesNote"`
	Events         []Event  `json:"events"`
	EventsEmpty    string   `json:"eventsEmpty"`
	EventsMore     string   `json:"eventsMore"`
	DrawnMore      string   `json:"drawnMore"`
	EventTimes     []string `json:"eventTimes"`
	Health         []Health `json:"health"`
	Latest         Latest   `json:"latest"`
}

// Chip is one of the status chips at the top of both views, with its hint.
type Chip struct {
	Text string `json:"text"`
	Hint string `json:"hint"`
}

// Item is one row of the recorder's notes, newest first.
type Item struct {
	When   string `json:"when"`
	Title  string `json:"title"`
	Tag    string `json:"tag"`
	Detail string `json:"detail"`
	Near   string `json:"near"`
}

// Event is one row of the Windows events table.
type Event struct {
	Log     string `json:"log"`
	Level   string `json:"level"`
	EventID int64  `json:"eventId"`
	Count   int64  `json:"count"`
	Meaning string `json:"meaning"`
}

// Health is one row of the recording health table.
type Health struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Latest is the "Latest compared" view for the counters picked when the screen first opens.
type Latest struct {
	Help     string    `json:"help"`
	Empty    string    `json:"empty"`
	Counters []Counter `json:"counters"`
}

// Counter compares a counter's latest value with its own range.
type Counter struct {
	Title    string `json:"title"`
	Sentence string `json:"sentence"`
	Lowest   string `json:"lowest"`
	Now      string `json:"now"`
	Highest  string `json:"highest"`
}

// stampMs reads a time as JavaScript's Date.parse does for the recorder's RFC3339 times: whole milliseconds.
func stampMs(s string) (int64, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0, false
	}
	return t.UnixMilli(), true
}

// shownTime is the header's form of a time (shownTime in web/src/lib/blackbox.ts).
func shownTime(t time.Time) string { return t.UTC().Format("2006-01-02 15:04") + " UTC" }

func when(ms int64) string  { return time.UnixMilli(ms).UTC().Format("2 Jan 15:04") + " UTC" }
func clock(ms int64) string { return time.UnixMilli(ms).UTC().Format("15:04") }

type row struct {
	kind, title, detail, chip, group, every string
	t, end                                  int64
	hasEnd, clean                           bool
}

func (r row) last() int64 {
	if r.hasEnd {
		return r.end
	}
	return r.t
}

// Say composes both views from a series answer. firstSample and lastSample are the first and last reading of the whole recording,
// from the Blackbox list.
func Say(a Answer, firstSample, lastSample *time.Time) Text {
	out := Text{Chips: statusChips(a), About: []string{textShows + " · " + textShowsText}, HeldSplit: []string{}, NormalGaps: []string{}, Items: []Item{},
		Events: []Event{}, EventTimes: []string{}}
	if a.Samples == 0 {
		out.NoSamples = textNoSamples
	}
	if ok, problem := verdict(a); ok {
		out.Verdict, out.VerdictScope = textVerdictOk, textVerdictScope
	} else if problem != "" {
		out.Verdict, out.VerdictScope = problem, textVerdictScope
	}
	if firstSample != nil {
		out.RangeBefore = "Nothing is recorded before " + clock(firstSample.UnixMilli()) + " UTC, so earlier hours, such as overnight, cannot be checked here."
	}

	if firstSample != nil && lastSample != nil {
		out.RecordedSpan = "Recorded from " + shownTime(*firstSample) + " to " + shownTime(*lastSample) + "."
	}

	lo, loOk := stampMs(a.Start)
	hi, hiOk := stampMs(a.End)
	inRange := func(r row) bool { return (!loOk || r.last() >= lo) && (!hiOk || r.t <= hi) }
	gaps, noted, dumps := gapRows(a, inRange), noteRows(a, inRange), dumpRows(a, inRange)
	// A restart that shows both as a note and as a gap is listed once: the gap carries the length.
	covered := func(t int64) bool {
		for _, g := range gaps {
			if (g.kind == "restart" || g.kind == "crash" || g.kind == "disk") && t >= g.t-60_000 && t <= g.last()+60_000 {
				return true
			}
		}
		return false
	}
	all := append(append([]row{}, dumps...), gaps...)
	for _, n := range noted {
		if n.kind != "scheduled" && (n.kind != "restart" || !covered(n.t)) {
			all = append(all, n)
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].t > all[j].t })

	held, chips := 0, map[string]int{}
	for _, r := range all {
		if r.kind == "held" {
			held++
			chip := r.chip
			if chip == "" {
				chip = heldUnknownChip
			}
			chips[chip]++
		}
	}
	if held > 0 {
		out.HeldCount = plural(held, "1 reading was held back.", " readings were held back.")
		out.About = append(out.About, textHeldDefinition)
	}
	if len(chips) > 1 {
		for _, chip := range append(append([]string{}, chipOrder...), heldUnknownChip) {
			if n := chips[chip]; n > 0 {
				out.HeldSplit = append(out.HeldSplit, chip+": "+strconv.Itoa(n))
			}
		}
	}
	out.NormalGaps, out.NormalGapsMore = byDesign(noted)

	dots, undrawn := eventDots(a.Lines)
	if undrawn > 0 {
		out.DrawnMore = strconv.Itoa(undrawn) + " more are not drawn."
	}
	slack := int64(math.Max(60_000, a.BucketSeconds*1000))
	for i, r := range all {
		if i == maxListed {
			break
		}
		it := Item{When: when(r.t), Title: r.title, Detail: r.detail}
		switch {
		case r.kind == "held":
			it.Tag = r.chip
			if it.Detail == "" {
				it.Detail = textHeldUnknownHelp
			}
		case (r.kind == "restart" || r.kind == "crash") && r.hasEnd:
			it.Detail = "The recorder stopped at " + clock(r.t) + " and started again at " + clock(r.end) + " (" + lengthWords(float64(r.end-r.t)/1000) + ")."
			if r.clean {
				it.Detail += " " + textGapClean
			}
			if near := nearby(r, dots, slack); len(near) > 0 {
				it.Near = "Show Windows events near " + andList(near)
			}
		}
		out.Items = append(out.Items, it)
	}
	if len(out.Items) == 0 {
		out.Empty = textHappenedEmpty
	} else {
		out.NamesNote = textUntrustedHint
	}
	if more := len(all) - maxListed; more > 0 {
		out.More = happenedMore(more)
	}

	events, moreEvents := eventRows(a)
	out.Events = events
	if len(events) == 0 {
		out.EventsEmpty = textHappenedEmpty
	}
	if moreEvents > 0 {
		out.EventsMore = happenedMore(moreEvents)
	}
	for _, d := range dots {
		out.EventTimes = append(out.EventTimes, when(d.t)+" · "+levelWord(d.level)+", "+eventCount(d.count))
	}
	out.Health = healthRows(a)
	out.Latest = latest(a.Lines)
	return out
}

func eventCount(n float64) string {
	if n == 1 {
		return "1 event"
	}
	return strconv.FormatFloat(n, 'f', -1, 64) + " events"
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return strconv.Itoa(n) + many
}

func happenedMore(n int) string {
	return strconv.Itoa(n) + " more are not listed. Choose a shorter time range to see them."
}

func andList(parts []string) string {
	if len(parts) < 2 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

func gapRows(a Answer, inRange func(row) bool) []row {
	var stops []int64
	for _, m := range a.Markers {
		if m.Kind == "restart" && m.Detail == "after-stop" {
			if t, ok := stampMs(m.T); ok {
				stops = append(stops, t)
			}
		}
	}
	var out []row
	for _, g := range a.Gaps {
		t, ok := stampMs(g.From)
		end, endOk := stampMs(g.To)
		if !ok || !endOk {
			continue
		}
		c, known := causeTitles[g.Cause]
		if !known {
			c = titled{"No samples for a while", "late"}
		}
		r := row{kind: c.kind, title: c.title, t: t, end: end, hasEnd: true, detail: "No samples for " + lengthWords(g.Seconds) + "."}
		if !inRange(r) {
			continue
		}
		if r.kind == "restart" {
			for _, s := range stops {
				if s >= r.t-60_000 && s <= r.end+60_000 {
					r.clean, r.title = true, "Clean stop and restart"
				}
			}
		}
		out = append(out, r)
	}
	return out
}

func noteRows(a Answer, inRange func(row) bool) []row {
	var out []row
	for _, m := range a.Markers {
		t, ok := stampMs(m.T)
		if !ok {
			continue
		}
		r := noteRow(m)
		r.t = t
		if inRange(r) {
			out = append(out, r)
		}
	}
	return out
}

func noteRow(m Marker) row {
	switch m.Kind {
	case "throttled":
		reason, group, ok := parseHeldDetail(m.Detail)
		r := row{kind: "held", title: "Reading held back", detail: "This copy of Unravis cannot show which reading was held back, or why."}
		if ok {
			r.chip, r.detail = heldReasons[reason].chip, heldReasons[reason].why
			if part := partName(group); part != "" {
				r.title = "Held back: " + part
			}
		}
		return r
	case "scheduled":
		group, seconds, ok := parseScheduledDetail(m.Detail)
		r := row{kind: "scheduled", title: "Some readings are read less often, by design"}
		if !ok {
			return r
		}
		r.detail = textByDesignSub
		if part := partName(group); part != "" {
			r.title, r.group, r.every = part+" is read less often, by design", group, everyWords(seconds)
		}
		return r
	}
	if m.Kind == "restart" {
		r := row{kind: "restart", title: noteTitles["restart"], detail: restartDetail[m.Detail]}
		if m.Detail == "after-stop" {
			r.title = "Clean stop and restart"
		}
		return r
	}
	title, known := noteTitles[m.Kind]
	if !known {
		kind := safeText(m.Kind, 40)
		if kind == "" {
			kind = "unknown"
		}
		title = "Recorder note: " + kind
	}
	return row{kind: "note", title: title, detail: failureDetail(m.Kind, m.Detail)}
}

// failureDetail words a note's detail when it has one of the recorder's fixed forms; anything else gives no text.
func failureDetail(kind, detail string) string {
	switch kind {
	case "diag-log-stopped":
		if detail == "diag-log-stuck" {
			return textDiagStopped
		}
	case "diag-log-resumed":
		if detail == "diag-log-ok" {
			return textDiagResumed
		}
	case "collect-still-failing", "write-still-failing", "host-still-slow":
		if m := stillRe.FindStringSubmatch(detail); m != nil {
			out := ""
			if cause := failureCause[m[1]]; cause != "" {
				out = "Latest cause: " + cause + ". "
			}
			out += roundsWords(m[2])
			if kind == "host-still-slow" {
				return out + " had no reading of this PC since the last note."
			}
			return out + " failed since the last note."
		}
	case "housekeeping":
		if m := spaceRe.FindStringSubmatch(detail); m != nil {
			files, _ := strconv.Atoi(m[1])
			pct, _ := strconv.Atoi(m[2])
			return fmt.Sprintf("Some went early because the drive was nearly full (%d files, to keep %d%% free), so the history is shorter than the keep setting. Free some space on the recordings drive.", files, pct)
		}
	case "recorder-crashed":
		if m := crashesRe.FindStringSubmatch(detail); m != nil {
			n, _ := strconv.Atoi(m[1])
			return plural(n, "A crash file was saved", " crash files were saved") + " in the \"crash\" folder inside the recordings folder. Keep it: it shows what the recorder was doing when it stopped."
		}
	case "collect-recovered", "write-recovered", "host-recovered":
		if m := recoveredRe.FindStringSubmatch(detail); m != nil {
			seconds, _ := strconv.ParseFloat(m[2], 64)
			if kind == "host-recovered" {
				return "It was slow for " + roundsWords(m[1]) + " over " + lengthWords(seconds) + ", then was back to normal."
			}
			return "It failed for " + roundsWords(m[1]) + " over " + lengthWords(seconds) + ", then worked again."
		}
	}
	return ""
}

// spaceRe is the recorder's note that files went only to keep free space (blackbox.ForSpaceDetail).
var spaceRe = regexp.MustCompile(`^removed \d{1,9} file\(s\), (\d{1,9}) of them to keep (\d{1,2})% of the drive free, `)

func roundsWords(digits string) string {
	n, _ := strconv.Atoi(digits)
	return plural(n, "1 round", " rounds")
}

func parseHeldDetail(detail string) (reason, group string, ok bool) {
	m := heldRe.FindStringSubmatch(detail)
	if m == nil {
		return "", "", false
	}
	if _, known := heldReasons[m[1]]; !known {
		return "", "", false
	}
	return m[1], m[2], true
}

func parseScheduledDetail(detail string) (string, int, bool) {
	m := scheduledRe.FindStringSubmatch(detail)
	if m == nil {
		return "", 0, false
	}
	seconds, _ := strconv.Atoi(m[2])
	return m[1], seconds, seconds >= 1 && seconds <= 86400
}

func partName(group string) string {
	if p, ok := partNames[group]; ok {
		return p
	}
	return groupTitles[group]
}

func everyWords(secs int) string {
	switch {
	case secs == 3600:
		return "once an hour"
	case secs == 60:
		return "once a minute"
	case secs == 1:
		return "every second"
	case secs%3600 == 0:
		return "every " + strconv.Itoa(secs/3600) + " hours"
	case secs%60 == 0:
		return "every " + strconv.Itoa(secs/60) + " minutes"
	}
	return "every " + strconv.Itoa(secs) + " seconds"
}

// byDesign lists the parts read less often by design, one line each (the newest note of a part wins), in the order of their names.
func byDesign(noted []row) ([]string, string) {
	seen := map[string]row{}
	ignored := 0
	for _, r := range noted {
		if r.kind != "scheduled" {
			continue
		}
		if r.every == "" {
			ignored++
			continue
		}
		if old, ok := seen[r.group]; !ok || r.t >= old.t {
			seen[r.group] = r
		}
	}
	out, more := []string{}, ""
	if len(seen) > 0 {
		groups := make([]string, 0, len(seen))
		for g := range seen {
			groups = append(groups, g)
		}
		// Lower case byte order is the screen's order for these fixed names (the golden file has every one of them).
		sort.Slice(groups, func(i, j int) bool {
			return strings.ToLower(partName(groups[i])) < strings.ToLower(partName(groups[j]))
		})
		out = append(out, "Normal gaps, by design · on purpose", textByDesignSub)
		for _, g := range groups {
			out = append(out, partName(g)+" "+seen[g].every)
		}
	}
	if ignored > 0 {
		more = plural(ignored, "1 more normal gap is not shown here.", " more normal gaps are not shown here.")
	}
	return out, more
}

func dumpRows(a Answer, inRange func(row) bool) []row {
	var out []row
	for _, d := range a.Dumps {
		t, ok := stampMs(d.MTime)
		if !ok {
			continue
		}
		name := safeText(d.Name, maxText)
		if name == "" {
			name = "unnamed file"
		}
		var parts []string
		if target := safeText(d.Target, maxText); target != "" {
			parts = append(parts, "Program: "+target+".")
		}
		if size := bytesWords(d.Size); size != "" {
			parts = append(parts, "Size "+size+".")
		}
		r := row{kind: "dump", t: t, title: "Crash dump: " + name, detail: strings.Join(parts, " ")}
		if inRange(r) {
			out = append(out, r)
		}
	}
	return out
}

// statusChips come from this answer only: the recorder's state, and what could not be read in this range.
func statusChips(a Answer) []Chip {
	chips := []Chip{}
	if a.State != nil && a.State.State == "stopped" {
		chips = append(chips, chipSaved)
	}
	if a.State != nil && a.State.State == "running-late" {
		chips = append(chips, chipLate)
	}
	partly := len(a.Read.Dropped)+len(a.Read.Missing) > 0 || a.Truncated
	for _, g := range a.Groups {
		partly = partly || (a.Samples > 0 && g.Read == 0 && (g.Slow > 0 || g.Busy > 0 || g.Missing > 0))
	}
	if partly {
		chips = append(chips, chipPartly)
	}
	return chips
}

func stateWords(a Answer) string {
	out := safeText(a.State.Label, 40)
	if a.State.Detail != "" {
		out += ": " + safeText(a.State.Detail, 140)
	}
	return out
}

func verdict(a Answer) (bool, string) {
	if a.State == nil {
		return false, ""
	}
	if a.State.State == "running" && len(statusChips(a)) == 0 {
		return true, ""
	}
	return false, stateWords(a)
}

func nearby(gap row, dots []dot, slack int64) []string {
	seen := map[int64]bool{}
	var times []int64
	for _, d := range dots {
		if !seen[d.t] && (abs(d.t-gap.t) <= slack || abs(d.t-gap.end) <= slack) {
			seen[d.t] = true
			times = append(times, d.t)
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i] < times[j] })
	var out []string
	for i := 0; i < len(times) && i < 4; i++ {
		out = append(out, clock(times[i]))
	}
	return out
}

func abs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

type dot struct {
	t     int64
	level int
	count float64 // a bucket's average, so it can be a fraction, as on the screen
}

// eventDots are the times Windows wrote events at each level, newest kept when capped, oldest first, and how many were left out.
func eventDots(lines []Line) ([]dot, int) {
	var all []dot
	for _, l := range lines {
		m := levelKeyRe.FindStringSubmatch(l.Key)
		if m == nil {
			continue
		}
		level, _ := strconv.Atoi(m[1])
		for _, p := range l.Points {
			if len(p) >= 4 && p[1] > 0 {
				all = append(all, dot{t: int64(p[0]), level: level, count: p[1]})
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].level != all[j].level {
			return all[i].level < all[j].level
		}
		return all[i].t > all[j].t
	})
	more := max(0, len(all)-maxEventDots)
	all = all[:len(all)-more]
	sort.SliceStable(all, func(i, j int) bool { return all[i].t < all[j].t })
	return all, more
}

func levelWord(l int) string {
	switch l {
	case 1:
		return "Critical"
	case 2:
		return "Error"
	case 3:
		return "Warning"
	}
	return "Information"
}

func eventRows(a Answer) ([]Event, int) {
	ids := append(a.EventIDs[:0:0], a.EventIDs...)
	sort.SliceStable(ids, func(i, j int) bool {
		x, y := ids[i], ids[j]
		if x.Level != y.Level {
			return x.Level < y.Level
		}
		if int64(x.Count) != int64(y.Count) {
			return x.Count > y.Count
		}
		return x.EventID < y.EventID
	})
	out := []Event{}
	for _, e := range ids {
		if len(out) == maxListed {
			break
		}
		r := Event{Log: channelNames[number(e.Channel)], Level: levelNames[number(e.Level)], EventID: int64(e.EventID), Count: int64(e.Count)}
		if r.Log == "" {
			r.Log = "Log " + strconv.FormatInt(int64(e.Channel), 10)
		}
		if r.Level == "" {
			r.Level = "Level " + strconv.FormatInt(int64(e.Level), 10)
		}
		if known := knownEvents[number(e.Channel)+":"+number(e.EventID)]; known != "" {
			r.Meaning = "Usually means: " + known
		}
		out = append(out, r)
	}
	return out, len(ids) - len(out)
}

func healthRows(a Answer) []Health {
	rows := []Health{}
	if a.State != nil {
		rows = append(rows, Health{"Blackbox state", stateWords(a)})
	}
	lo, loOk := stampMs(a.Start)
	hi, hiOk := stampMs(a.End)
	want := 0.0
	if loOk && hiOk && a.IntervalSeconds > 0 && hi > lo {
		want = math.Floor(float64(hi-lo) / 1000 / a.IntervalSeconds)
	}
	samples := strconv.Itoa(a.Samples)
	if want > 0 {
		pct := math.Min(100, jsRound(float64(a.Samples)/want*100))
		samples += " of about " + number(want) + " (" + number(pct) + " %)"
	}
	rows = append(rows, Health{"Samples in this range", samples})
	lost := 0.0
	for _, g := range a.Gaps {
		lost += g.Seconds
	}
	gaps := "None"
	if n := len(a.Gaps); n > 0 {
		gaps = lengthWords(lost) + " in " + plural(n, "1 gap", " gaps")
	}
	rows = append(rows, Health{"Time with no recording", gaps})
	files := strconv.Itoa(a.Read.Files) + " read"
	if unread := len(a.Read.Dropped) + len(a.Read.Missing); unread > 0 {
		files = strconv.Itoa(unread) + " of " + strconv.Itoa(a.Read.Files) + " could not be read to the end"
	}
	rows = append(rows, Health{"Recording files", files})
	if a.Read.Torn > 0 {
		rows = append(rows, Health{"Damaged lines", strconv.Itoa(a.Read.Torn) + " skipped"})
	}
	return rows
}

// latest compares the counters picked when the screen first opens (processor, free memory, disk time and disk queue; else the
// first line). The request log lines have their own cards and are left out, as on screen.
func latest(lines []Line) Latest {
	out := Latest{Help: textLatestHelp, Counters: []Counter{}}
	byKey := map[string]Line{}
	for _, l := range lines {
		byKey[l.Key] = l
	}
	var picked []Line
	for _, k := range defaultKeys {
		if l, ok := byKey[k]; ok {
			picked = append(picked, l)
		}
	}
	if len(picked) == 0 && len(lines) > 0 {
		picked = []Line{byKey[lines[0].Key]}
	}
	n := 0
	for _, l := range picked {
		if l.Group == "iisLog" || strings.HasPrefix(l.Key, "iisLog.") || n == maxLines {
			continue
		}
		n++
		out.Counters = append(out.Counters, compare(l))
	}
	if len(out.Counters) == 0 {
		out.Empty = textLatestEmpty
	}
	return out
}

func compare(l Line) Counter {
	title, known := defaultTitles[l.Key]
	if m := levelKeyRe.FindStringSubmatch(l.Key); m != nil {
		title, known = levelNames[m[1]], true
		if title == "" {
			title = "Level " + m[1]
		}
		title += " events"
	}
	if !known {
		// Without the four usual counters the screen looks the name up in its own tables; here the recorder's label stands.
		if title = safeText(l.Label, 120); title == "" {
			title = safeText(l.Key, 120)
		}
	}
	lowest, highest, last, seen := math.Inf(1), math.Inf(-1), 0.0, false
	for _, p := range l.Points {
		if len(p) < 4 {
			continue
		}
		lowest, highest, last, seen = math.Min(lowest, p[2]), math.Max(highest, p[3]), p[1], true
	}
	if !seen {
		return Counter{Title: title, Sentence: textNotRead}
	}
	span, at := highest-lowest, 0.5
	if span > 0 {
		at = math.Min(1, math.Max(0, (last-lowest)/span))
	}
	position := "In its usual range"
	switch {
	case span <= 0:
		position = "Did not change"
	case at >= 0.8:
		position = "Near its highest"
	case at <= 0.2:
		position = "Near its lowest"
	}
	now, low, high := formatValue(l.Unit, last), formatValue(l.Unit, lowest), formatValue(l.Unit, highest)
	return Counter{Title: title, Sentence: title + ": " + position + ". " + now + " now. Lowest " + low + ", highest " + high + ".",
		Lowest: low, Now: now + " · " + position, Highest: high}
}
