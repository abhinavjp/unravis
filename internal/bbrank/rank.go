// Package bbrank orders the figures of one Blackbox window by when they started to move and by how far they moved
// (BL-1012, spec .forge/bl-1012-ranked-answers/spec.md). It is the one implementation every door calls: the series
// route, the offline ops reader and the MCP tools convert their minute bins to Input and hand the result on as the
// `ranked` field.
//
// The package is pure: it reads nothing, writes nothing and imports no server, reader or MCP code. The run rule is
// the one internal/investigate uses for a host onset (hostlane.go: a run of 3 busy minutes, a minute without readings
// ends the run, the reference level is the median of minute averages). It is restated here in words, not imported,
// so the Blackbox ranker has no dependency on the audit engine and the engine can change its own thresholds alone.
//
// The answer is order and size only. It never names a cause.
package bbrank

import (
	"math"
	"sort"
	"time"
)

// Minute is one UTC minute of one figure: how many readings it held and their sum. It is the part of blackbox.MinuteBin (BL-1009)
// that the rules use, without importing it; the doors convert, and hold two days of these for up to 1,200 figures, so it stays small.
// A minute with Count 0 holds no readings.
type Minute struct {
	T     time.Time `json:"t"`
	Count uint64    `json:"count"`
	Sum   float64   `json:"sum"`
}

// Figure is one measured number over the window. RecordID is the id a reader cites the figure by; the door builds
// it (the series route's line id, `<id>:line:<key>`).
type Figure struct {
	Key      string   `json:"key"`
	Group    string   `json:"group"`
	Unit     string   `json:"unit"`
	Label    string   `json:"label"`
	RecordID string   `json:"recordId"`
	Minutes  []Minute `json:"minutes"`
	// Before are the minutes of the comparison time (Input.NormalFrom to NormalTo); not read when that time is not set.
	Before []Minute `json:"before,omitempty"`
	// OwnClock: the figure is read by something with its own, slower clock (the SQL Server service). One that is read too rarely to give
	// 3 minutes in a row can never count as changed, so it is said to have too few minutes instead of passing for quiet.
	OwnClock bool `json:"ownClock,omitempty"`
	// FallsOnly: the figure climbs by itself on a quiet server (figures.FallsOnly), so only a fall counts as a change.
	FallsOnly bool `json:"fallsOnly,omitempty"`
}

// Input is the window and the candidate figures. The door chooses the candidates (decision D-3: every figure of the
// machine, and the figures of the SQL Server service only when the caller asked for a group of it). There is deliberately no chart field: the list is computed
// from minute bins, never from bucketed chart points (REQ-008).
type Input struct {
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Figures []Figure  `json:"figures"`
	// NormalFrom and NormalTo are the time the window is compared with (owner decision D-2, 2026-12-23): the same length of
	// time just before it, or a time the caller chose (Chosen). Both zero: too little was recorded before the window, and the
	// first quarter of the window itself is the normal level.
	NormalFrom time.Time `json:"normalFrom,omitzero"`
	NormalTo   time.Time `json:"normalTo,omitzero"`
	Chosen     bool      `json:"chosen,omitempty"`
	// Unfinished: the read stopped before it held both times in full, so nothing is ranked.
	Unfinished bool `json:"unfinished,omitempty"`
	// TooMany: the door stopped the read when it had met more than MaxFigures figures. Busy: other reads took every place there is.
	TooMany bool `json:"tooMany,omitempty"`
	Busy    bool `json:"busy,omitempty"`
	// PartlyRead: some hours hold readings that could not be read; the lists stand and the note says so.
	PartlyRead bool `json:"partlyRead,omitempty"`
	// NotLookedAt names, in plain words, what the candidates do not hold.
	NotLookedAt []string `json:"notLookedAt,omitempty"`
}

// What the normal level was taken from (Basis.NormalIs).
const (
	NormalBefore = "before-window"
	NormalChosen = "chosen-window"
	NormalStart  = "start-of-window"
)

// CheckComparison says in plain words why a comparison time a caller gave cannot be used, or "" when it can. Both zero is
// no comparison time.
func CheckComparison(from, to, normalFrom, normalTo time.Time) string {
	switch {
	case normalFrom.IsZero() && normalTo.IsZero():
		return ""
	case normalFrom.IsZero() || normalTo.IsZero():
		return "Give both the start and the end of the comparison time."
	case normalTo.Sub(normalFrom) < minQuietMinutes*time.Minute:
		return "The comparison time must be at least 10 minutes long and end after it starts."
	case normalTo.Sub(normalFrom) > maxWindowMinutes*time.Minute:
		return "The comparison time must be at most 24 hours long."
	case normalFrom.Before(to) && normalTo.After(from):
		return "The comparison time must not overlap the window."
	}
	return ""
}

// CanRank says whether a window of this size is ranked at all, so a door reads nothing for one that is not.
func CanRank(from, to time.Time) bool {
	n := wholeMinutes(from, to)
	return n >= minWindowMinutes && n <= maxWindowMinutes
}

// Whole cuts a time range to the whole minutes inside it, the ones that are ranked.
func Whole(from, to time.Time) (time.Time, time.Time) {
	return ceilMinute(from.UTC()), to.UTC().Truncate(time.Minute)
}

func wholeMinutes(from, to time.Time) int {
	from, to = Whole(from, to)
	if !to.After(from) {
		return 0
	}
	return int(to.Sub(from) / time.Minute)
}

// EnoughBefore says whether this many minutes with a reading can carry a normal level.
func EnoughBefore(minutes int) bool { return minutes >= minQuietReadings }

// Directions of a change.
const (
	DirUp   = "up"
	DirDown = "down"
)

// Empty reasons (REQ-012, a closed set of nine) and unranked reasons (REQ-006). These codes are for programs; the note carries the plain
// sentence.
const (
	ReasonWindowTooShort = "window-too-short"
	ReasonWindowTooLong  = "window-too-long"
	ReasonNoReadings     = "no-readings"
	ReasonNothingChanged = "nothing-changed"
	ReasonNoQuietStart   = "no-quiet-start"
	// ReasonNothingJudged: no figure reached the change test (each had too few minutes, or describes the reading).
	ReasonNothingJudged = "nothing-judged"
	// ReasonUnfinished: a limit or a failed read stopped the read, and a part of a window is never ranked.
	ReasonUnfinished = "read-not-finished"

	// ReasonTooManyFigures: more figures than MaxFigures. ReasonBusy: the reader was serving as many reads as it allows.
	ReasonTooManyFigures = "too-many-figures"
	ReasonBusy           = "reader-busy"

	// ReasonNoBaseline is spelled with the answer's own words (REQ-003, REQ-006): the packet's word check (Eval 4)
	// forbids "baseline" anywhere in an answer, codes included.
	ReasonNoBaseline    = "no-normal-level"
	ReasonTooFewMinutes = "too-few-minutes"
	// The two reasons of a figure that did change, but that the rule of REQ-005 has no way to count: from a low normal level it cannot
	// fall by the step, and a percentage whose normal level is above 50 cannot double.
	ReasonLowNormal  = "not-testable-low-normal"
	ReasonHighNormal = "not-testable-high-normal"
)

// Limits of the rules (spec REQ-003 to REQ-006, REQ-018).
const (
	minWindowMinutes   = 20
	minQuietMinutes    = 10
	maxWindowMinutes   = 1440
	minQuietReadings   = 5
	minAfterReadings   = 3
	runLength          = 3
	listCap            = 10
	unrankedCap        = 20
	upFactor           = 2.0
	downFactor         = 0.5
	downTestableFactor = 2.0
)

// MaxFigures is the most figures one call ranks (REQ-018). A door that meets more stops reading.
const MaxFigures = 1200

// notRanked are figures that describe the reading, not the server (REQ-006).
var notRanked = map[string]bool{"iisLog.coverSec": true, "events.lost": true, "events.unreadable": true}

// Basis says what the list was measured against.
type Basis struct {
	// NormalIs is NormalBefore, NormalChosen or NormalStart.
	NormalIs   string    `json:"normalIs"`
	NormalFrom time.Time `json:"normalFrom"`
	NormalTo   time.Time `json:"normalTo"`
	// NormalMinutesWithReadings is how many of the minutes from NormalFrom to NormalTo hold a reading: the normal level rests on these.
	NormalMinutesWithReadings int `json:"normalMinutesWithReadings"`

	AfterFrom time.Time `json:"afterFrom"`
	AfterTo   time.Time `json:"afterTo"`
	// MinutesWithoutReadings counts the window minutes in which no figure had a reading (recorder gaps, REQ-007).
	MinutesWithoutReadings int    `json:"quietMinutesWithoutReadings"`
	Rule                   string `json:"rule"`
}

// Item is one moved figure as one list shows it. FirstRank and MostRank are its places in the two orders, counted
// over every moved figure, so an item shown in one list tells where it stands in the other even when that list cut
// it.
type Item struct {
	FirstRank    int      `json:"firstRank"`
	MostRank     int      `json:"mostRank"`
	Key          string   `json:"key"`
	Group        string   `json:"group"`
	Label        string   `json:"label"`
	Unit         string   `json:"unit"`
	Direction    string   `json:"direction"`
	At           string   `json:"at"`
	PeakAt       string   `json:"peakAt"`
	Normal       float64  `json:"normal"`
	Peak         float64  `json:"peak"`
	Change       float64  `json:"change"`
	Ratio        *float64 `json:"ratio,omitempty"`
	Score        float64  `json:"score"`
	MovedMinutes int      `json:"movedMinutes"`
	RecordID     string   `json:"recordId"`
	Says         string   `json:"says"`

	at    time.Time
	score float64 // rounded score, the order key
}

// List is one of the two ordered lists.
type List struct {
	Shown   int    `json:"shown"`
	Omitted int    `json:"omitted"`
	Items   []Item `json:"items"`
}

// Unranked is a figure that could not be judged, with the reason.
type Unranked struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
}

// Ranked is the `ranked` object of the answer (REQ-011).
type Ranked struct {
	Basis        Basis      `json:"basis"`
	LookedAt     []string   `json:"lookedAt"`
	NotLookedAt  []string   `json:"notLookedAt,omitempty"`
	Total        int        `json:"total"`
	ChangedFirst List       `json:"changedFirst"`
	ChangedMost  List       `json:"changedMost"`
	Unranked     []Unranked `json:"unranked"`
	// UnrankedOmitted counts the unranked figures cut from Unranked by its cap of 20, as List.Omitted does for a list.
	UnrankedOmitted int `json:"unrankedOmitted"`
	// NotTestable counts the figures that changed but that the rule has no way to count (ReasonLowNormal, ReasonHighNormal).
	NotTestable int    `json:"notTestable"`
	EmptyReason string `json:"emptyReason,omitempty"`
	Note        string `json:"note"`
}

// minuteAvg is one minute with readings, as a minute number from the window start and its average.
type minuteAvg struct {
	m     int64
	sum   float64
	count uint64
}

// Rank orders the figures of the window (REQ-003 to REQ-007). It never fails: a window it cannot judge returns empty
// lists with an emptyReason and a note that says what to do.
func Rank(in Input) Ranked {
	from, to := Whole(in.From, in.To)
	n := wholeMinutes(in.From, in.To)
	quiet := min(max(n/4, minQuietMinutes), n)
	basis := Basis{NormalIs: NormalStart, NormalFrom: from, NormalTo: from.Add(time.Duration(quiet) * time.Minute), AfterTo: to}
	basis.AfterFrom = basis.NormalTo
	before := 0 // the minutes of the comparison time; 0 when the window's own start is the normal level
	if !in.NormalFrom.IsZero() {
		quiet, before = 0, wholeMinutes(in.NormalFrom, in.NormalTo)
		basis.NormalIs, basis.AfterFrom = NormalBefore, from
		if in.Chosen {
			basis.NormalIs = NormalChosen
		}
		basis.NormalFrom, basis.NormalTo = Whole(in.NormalFrom, in.NormalTo)
	}
	basis.Rule = ruleSentence(basis.NormalIs)
	out := Ranked{
		Basis:        basis,
		LookedAt:     lookedAt(in.Figures),
		NotLookedAt:  in.NotLookedAt,
		ChangedFirst: List{Items: []Item{}},
		ChangedMost:  List{Items: []Item{}},
		Unranked:     []Unranked{},
	}
	if n < minWindowMinutes {
		return empty(out, ReasonWindowTooShort, in.PartlyRead)
	}
	if n > maxWindowMinutes {
		return empty(out, ReasonWindowTooLong, in.PartlyRead)
	}
	if in.TooMany || len(in.Figures) > MaxFigures {
		return empty(out, ReasonTooManyFigures, in.PartlyRead)
	}
	if in.Busy {
		return empty(out, ReasonBusy, in.PartlyRead)
	}
	if in.Unfinished {
		return empty(out, ReasonUnfinished, in.PartlyRead)
	}

	r := ranker{n: n, quiet: quiet, from: from, before: before, beforeFrom: basis.NormalFrom, seen: make([]bool, n), seenBefore: make([]bool, before)}
	var moved []Item
	anyBaseline, anyJudged, anyNoBaseline := false, false, false
	for i := range in.Figures {
		f := &in.Figures[i]
		res := r.judge(f)
		switch {
		case res.reason != "":
			out.Unranked = append(out.Unranked, Unranked{Key: f.Key, Reason: res.reason})
		case res.item != nil:
			moved = append(moved, *res.item)
		}
		if res.reason == ReasonLowNormal || res.reason == ReasonHighNormal {
			out.NotTestable++
		}
		anyBaseline = anyBaseline || res.hasNormal
		// A figure is judged when it reached the change test: it had a normal level and enough minutes after it.
		anyJudged = anyJudged || (res.hasNormal && res.reason != ReasonTooFewMinutes)
		anyNoBaseline = anyNoBaseline || res.reason == ReasonNoBaseline
	}
	out.Basis.MinutesWithoutReadings = n - held(r.seen)
	out.Basis.NormalMinutesWithReadings = held(r.seen[:quiet]) + held(r.seenBefore)
	sort.SliceStable(out.Unranked, func(i, j int) bool { return out.Unranked[i].Key < out.Unranked[j].Key })
	if len(out.Unranked) > unrankedCap {
		out.UnrankedOmitted = len(out.Unranked) - unrankedCap
		out.Unranked = out.Unranked[:unrankedCap]
	}

	out.Total = len(moved)
	if len(moved) == 0 {
		switch {
		case out.Basis.MinutesWithoutReadings == n:
			return empty(out, ReasonNoReadings, in.PartlyRead)
		case anyJudged:
			return empty(out, ReasonNothingChanged, in.PartlyRead)
		case anyNoBaseline && !anyBaseline:
			return empty(out, ReasonNoQuietStart, in.PartlyRead)
		default:
			// Every figure had too few minutes after the quiet start, or describes the reading (REQ-006): none was
			// tested, so "nothing changed" and "no quiet start" would both mislead.
			return empty(out, ReasonNothingJudged, in.PartlyRead)
		}
	}
	out.ChangedFirst, out.ChangedMost = lists(moved, from.Format("2006-01-02") == to.Add(-time.Minute).Format("2006-01-02"))
	out.Note = listNote(len(moved), out.NotTestable, out.Basis, in.PartlyRead)
	return out
}

func empty(r Ranked, reason string, partlyRead bool) Ranked {
	r.EmptyReason = reason
	r.Note = emptyNoteFor(reason, r.Basis.NormalIs, r.NotTestable, partlyRead)
	return r
}

func held(minutes []bool) int {
	n := 0
	for _, h := range minutes {
		if h {
			n++
		}
	}
	return n
}

func ceilMinute(t time.Time) time.Time {
	if c := t.Truncate(time.Minute); !c.Equal(t) {
		return c.Add(time.Minute)
	}
	return t
}

func lookedAt(figs []Figure) []string {
	set := map[string]bool{}
	out := []string{}
	for _, f := range figs {
		if f.Group != "" && !set[f.Group] {
			set[f.Group] = true
			out = append(out, f.Group)
		}
	}
	sort.Strings(out)
	return out
}

// lists orders the moved figures both ways, sets both ranks on every figure and cuts each list at listCap.
func lists(moved []Item, sameDay bool) (List, List) {
	first := make([]int, len(moved))
	most := make([]int, len(moved))
	for i := range moved {
		first[i], most[i] = i, i
	}
	sort.SliceStable(first, func(a, b int) bool {
		x, y := &moved[first[a]], &moved[first[b]]
		if !x.at.Equal(y.at) {
			return x.at.Before(y.at)
		}
		if x.score != y.score {
			return x.score > y.score
		}
		return x.Key < y.Key
	})
	sort.SliceStable(most, func(a, b int) bool {
		x, y := &moved[most[a]], &moved[most[b]]
		if x.score != y.score {
			return x.score > y.score
		}
		if !x.at.Equal(y.at) {
			return x.at.Before(y.at)
		}
		return x.Key < y.Key
	})
	for place, i := range first {
		moved[i].FirstRank = place + 1
	}
	for place, i := range most {
		moved[i].MostRank = place + 1
	}
	build := func(order []int, top string) List {
		l := List{Items: []Item{}}
		for place, i := range order {
			if place == listCap {
				break
			}
			it := moved[i]
			words := "also changed"
			if place == 0 {
				words = top
			}
			it.Says = saysText(it, words, sameDay)
			l.Items = append(l.Items, it)
		}
		l.Shown = len(l.Items)
		l.Omitted = len(order) - l.Shown
		return l
	}
	return build(first, "changed first"), build(most, "changed most")
}

// ranker holds the scratch space reused across the figures of one call, so memory stays bounded by one figure's
// minutes rather than growing with figures times minutes (REQ-018).
type ranker struct {
	n, quiet   int
	from       time.Time
	before     int // minutes of the comparison time, which starts at beforeFrom; 0 when there is none
	beforeFrom time.Time
	seen       []bool // window minutes with at least one reading of any figure
	seenBefore []bool // the same for the comparison time
	buf        []minuteAvg
	avgs       []float64
}

type verdict struct {
	item      *Item
	reason    string
	hasNormal bool
}

// minutes returns the minutes with readings of the n minutes that start at from, in time order, one entry per minute. The
// result is valid until the next call.
func (r *ranker) minutes(bins []Minute, from time.Time, n int) []minuteAvg {
	r.buf = r.buf[:0]
	for _, b := range bins {
		if b.Count == 0 || math.IsNaN(b.Sum) || math.IsInf(b.Sum, 0) {
			continue
		}
		t := b.T.UTC()
		if t.Before(from) {
			continue
		}
		m := int64(t.Sub(from) / time.Minute)
		if m >= int64(n) {
			continue
		}
		r.buf = append(r.buf, minuteAvg{m: m, sum: b.Sum, count: b.Count})
	}
	if !sort.SliceIsSorted(r.buf, func(i, j int) bool { return r.buf[i].m < r.buf[j].m }) {
		sort.SliceStable(r.buf, func(i, j int) bool { return r.buf[i].m < r.buf[j].m })
	}
	// Merge two bins of the same minute into one. Two finite sums can add up to infinity; a merged minute whose sum or
	// average is not finite is dropped like a minute without readings, so no number of the answer is infinite and the
	// answer always marshals to JSON.
	w := 0
	for i := range r.buf {
		if w > 0 && r.buf[w-1].m == r.buf[i].m {
			r.buf[w-1].sum += r.buf[i].sum
			r.buf[w-1].count += r.buf[i].count
			continue
		}
		r.buf[w] = r.buf[i]
		w++
	}
	k := 0
	for _, x := range r.buf[:w] {
		if a := x.avg(); math.IsNaN(x.sum) || math.IsInf(x.sum, 0) || math.IsNaN(a) || math.IsInf(a, 0) {
			continue
		}
		r.buf[k] = x
		k++
	}
	r.buf = r.buf[:k]
	return r.buf
}

func (x minuteAvg) avg() float64 { return x.sum / float64(x.count) }

// judge applies REQ-003, REQ-005 and REQ-006 to one figure.
func (r *ranker) judge(f *Figure) verdict {
	// The averages of the comparison time are taken out first: the window's minutes reuse the same scratch space.
	r.avgs = r.avgs[:0]
	if r.before > 0 {
		for _, x := range r.minutes(f.Before, r.beforeFrom, r.before) {
			r.avgs = append(r.avgs, x.avg())
			r.seenBefore[x.m] = true
		}
	}
	mins := r.minutes(f.Minutes, r.from, r.n)
	for _, x := range mins {
		r.seen[x.m] = true
	}
	if notRanked[f.Key] {
		return verdict{}
	}
	if len(mins) == 0 {
		return verdict{}
	}
	split := sort.Search(len(mins), func(i int) bool { return mins[i].m >= int64(r.quiet) })
	quietMins, after := mins[:split], mins[split:] // quietMins is empty when a comparison time is given
	for _, x := range quietMins {
		r.avgs = append(r.avgs, x.avg())
	}
	if len(r.avgs) < minQuietReadings {
		return verdict{reason: ReasonNoBaseline}
	}
	normal := median(r.avgs)
	if len(after) < minAfterReadings || f.OwnClock && !hasRun(after) {
		return verdict{reason: ReasonTooFewMinutes, hasNormal: true}
	}

	step := stepFor(f.Unit)
	upAt := math.Max(upFactor*normal, normal+step)
	downTestable := normal >= downTestableFactor*step
	downAt := math.Min(downFactor*normal, normal-step)
	isUp := func(v float64) bool { return !f.FallsOnly && v >= upAt }
	isDown := func(v float64) bool { return downTestable && v <= downAt }
	isLow := func(v float64) bool { return !downTestable && normal > 0 && v <= downFactor*normal }

	// A percentage that stays within 100 cannot double from a normal level above 50: a clear rise is then reported as not testable.
	isHigh := func(v float64) bool {
		return !f.FallsOnly && f.Unit == "pct" && upAt > 100 && v >= normal+step && v <= 100
	}

	// Walk the minutes after the quiet start. A missing minute ends every run: it is neither quiet nor moved.
	var upRun, downRun, lowRun, highRun int
	startIdx, dir, lowSeen, highSeen := -1, "", false, false
	for k, x := range after {
		if k > 0 && x.m != after[k-1].m+1 {
			upRun, downRun, lowRun, highRun = 0, 0, 0, 0
		}
		v := x.avg()
		upRun, downRun, lowRun, highRun = next(upRun, isUp(v)), next(downRun, isDown(v)), next(lowRun, isLow(v)), next(highRun, isHigh(v))
		if startIdx < 0 && upRun == runLength {
			startIdx, dir = k-runLength+1, DirUp
		}
		if startIdx < 0 && downRun == runLength {
			startIdx, dir = k-runLength+1, DirDown
		}
		if lowRun >= runLength {
			lowSeen = true
		}
		if highRun >= runLength {
			highSeen = true
		}
	}
	if startIdx < 0 {
		if lowSeen {
			return verdict{reason: ReasonLowNormal, hasNormal: true}
		}
		if highSeen {
			return verdict{reason: ReasonHighNormal, hasNormal: true}
		}
		return verdict{hasNormal: true}
	}

	moved := isUp
	if dir == DirDown {
		moved = isDown
	}
	peakK, count := 0, 0
	for k, x := range after {
		v := x.avg()
		if moved(v) {
			count++
		}
		p := after[peakK].avg()
		if (dir == DirUp && v > p) || (dir == DirDown && v < p) {
			peakK = k
		}
	}
	peak := after[peakK].avg()
	label := f.Label
	if label == "" {
		label = f.Key
	}
	at := r.from.Add(time.Duration(after[startIdx].m) * time.Minute)
	score := round4(math.Abs(peak-normal) / math.Max(math.Abs(normal), step))
	it := Item{
		Key: f.Key, Group: f.Group, Label: label, Unit: f.Unit, Direction: dir,
		At:     at.Format(time.RFC3339),
		PeakAt: r.from.Add(time.Duration(after[peakK].m) * time.Minute).Format(time.RFC3339),
		Normal: round4(normal), Peak: round4(peak), Change: round4(peak - normal),
		Score: score, MovedMinutes: count, RecordID: f.RecordID,
		at: at, score: score,
	}
	if normal >= step {
		ratio := round4(peak / normal)
		it.Ratio = &ratio
	}
	return verdict{item: &it, hasNormal: true}
}

// hasRun says whether the minutes hold the shortest run that can count as a change.
func hasRun(mins []minuteAvg) bool {
	for i := runLength - 1; i < len(mins); i++ {
		if mins[i].m-mins[i-runLength+1].m == runLength-1 {
			return true
		}
	}
	return false
}

func next(run int, hit bool) int {
	if hit {
		return run + 1
	}
	return 0
}

// median sorts v in place and returns its median; v is never empty here.
func median(v []float64) float64 {
	sort.Float64s(v)
	if len(v)%2 == 1 {
		return v[len(v)/2]
	}
	// Halve before adding, so two very large levels do not add up to infinity (the same result otherwise).
	return v[len(v)/2-1]/2 + v[len(v)/2]/2
}
