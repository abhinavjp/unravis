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

// Minute is one UTC minute of one figure: how many readings it held, their sum, lowest and highest. It mirrors
// blackbox.MinuteBin (BL-1009) without importing it; the doors convert. A minute with Count 0 holds no readings.
type Minute struct {
	T     time.Time `json:"t"`
	Count uint64    `json:"count"`
	Sum   float64   `json:"sum"`
	Min   float64   `json:"min"`
	Max   float64   `json:"max"`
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
}

// Input is the window and the candidate figures. The door chooses the candidates (decision D-3: every figure of the
// answer on the series route, the asked groups on ops). There is deliberately no chart field: the list is computed
// from minute bins, never from bucketed chart points (REQ-008).
type Input struct {
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Figures []Figure  `json:"figures"`
}

// Directions of a change.
const (
	DirUp   = "up"
	DirDown = "down"
)

// Empty reasons (REQ-012, a closed set of six) and unranked reasons (REQ-006). These codes are for programs; the note carries the plain
// sentence.
const (
	ReasonWindowTooShort = "window-too-short"
	ReasonWindowTooLong  = "window-too-long"
	ReasonNoReadings     = "no-readings"
	ReasonNothingChanged = "nothing-changed"
	ReasonNoQuietStart   = "no-quiet-start"
	// ReasonNothingJudged: no figure reached the change test (each had too few minutes, or describes the reading).
	ReasonNothingJudged = "nothing-judged"

	// ReasonNoBaseline is spelled with the answer's own words (REQ-003, REQ-006): the packet's word check (Eval 4)
	// forbids "baseline" anywhere in an answer, codes included.
	ReasonNoBaseline    = "no-normal-level"
	ReasonTooFewMinutes = "too-few-minutes"
	ReasonLowNormal     = "not-testable-low-normal"
)

// Limits of the rules (spec REQ-003 to REQ-006, REQ-018).
const (
	minWindowMinutes   = 20
	minQuietMinutes    = 10
	maxWindowMinutes   = 1440
	maxFigures         = 1200
	minQuietReadings   = 5
	minAfterReadings   = 3
	runLength          = 3
	listCap            = 10
	unrankedCap        = 20
	upFactor           = 2.0
	downFactor         = 0.5
	downTestableFactor = 2.0
)

// notRanked are figures that describe the reading, not the server (REQ-006).
var notRanked = map[string]bool{"iisLog.coverSec": true, "events.lost": true, "events.unreadable": true}

// Basis says what the list was measured against.
type Basis struct {
	NormalFrom time.Time `json:"normalFrom"`
	NormalTo   time.Time `json:"normalTo"`
	AfterFrom  time.Time `json:"afterFrom"`
	AfterTo    time.Time `json:"afterTo"`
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
	Total        int        `json:"total"`
	ChangedFirst List       `json:"changedFirst"`
	ChangedMost  List       `json:"changedMost"`
	Unranked     []Unranked `json:"unranked"`
	// UnrankedOmitted counts the unranked figures cut from Unranked by its cap of 20, as List.Omitted does for a list.
	UnrankedOmitted int    `json:"unrankedOmitted"`
	EmptyReason     string `json:"emptyReason,omitempty"`
	Note            string `json:"note"`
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
	from := ceilMinute(in.From.UTC())
	to := in.To.UTC().Truncate(time.Minute)
	n := 0
	if to.After(from) {
		n = int(to.Sub(from) / time.Minute)
	}
	quiet := n / 4
	if quiet < minQuietMinutes {
		quiet = minQuietMinutes
	}
	if quiet > n {
		quiet = n
	}
	normalTo := from.Add(time.Duration(quiet) * time.Minute)
	out := Ranked{
		Basis:        Basis{NormalFrom: from, NormalTo: normalTo, AfterFrom: normalTo, AfterTo: to, Rule: ruleSentence},
		LookedAt:     lookedAt(in.Figures),
		ChangedFirst: List{Items: []Item{}},
		ChangedMost:  List{Items: []Item{}},
		Unranked:     []Unranked{},
	}
	if n < minWindowMinutes {
		return empty(out, ReasonWindowTooShort)
	}
	if n > maxWindowMinutes || len(in.Figures) > maxFigures {
		return empty(out, ReasonWindowTooLong)
	}

	r := ranker{n: n, quiet: quiet, from: from, seen: make([]bool, n), buf: nil, avgs: make([]float64, 0, quiet)}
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
		anyBaseline = anyBaseline || res.hasNormal
		// A figure is judged when it reached the change test: it had a normal level and enough minutes after it.
		anyJudged = anyJudged || (res.hasNormal && res.reason != ReasonTooFewMinutes)
		anyNoBaseline = anyNoBaseline || res.reason == ReasonNoBaseline
	}
	for _, s := range r.seen {
		if !s {
			out.Basis.MinutesWithoutReadings++
		}
	}
	sort.SliceStable(out.Unranked, func(i, j int) bool { return out.Unranked[i].Key < out.Unranked[j].Key })
	if len(out.Unranked) > unrankedCap {
		out.UnrankedOmitted = len(out.Unranked) - unrankedCap
		out.Unranked = out.Unranked[:unrankedCap]
	}

	out.Total = len(moved)
	if len(moved) == 0 {
		switch {
		case out.Basis.MinutesWithoutReadings == n:
			return empty(out, ReasonNoReadings)
		case anyJudged:
			return empty(out, ReasonNothingChanged)
		case anyNoBaseline && !anyBaseline:
			return empty(out, ReasonNoQuietStart)
		default:
			// Every figure had too few minutes after the quiet start, or describes the reading (REQ-006): none was
			// tested, so "nothing changed" and "no quiet start" would both mislead.
			return empty(out, ReasonNothingJudged)
		}
	}
	out.ChangedFirst, out.ChangedMost = lists(moved, from.Format("2006-01-02") == to.Add(-time.Minute).Format("2006-01-02"))
	out.Note = listNote(len(moved), quiet)
	return out
}

func empty(r Ranked, reason string) Ranked {
	r.EmptyReason = reason
	r.Note = emptyNote(reason)
	return r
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
	n, quiet int
	from     time.Time
	seen     []bool // window minutes with at least one reading of any figure
	buf      []minuteAvg
	avgs     []float64
}

type verdict struct {
	item      *Item
	reason    string
	hasNormal bool
}

// minutes returns the figure's window minutes with readings, in time order, one entry per minute.
func (r *ranker) minutes(f *Figure) []minuteAvg {
	r.buf = r.buf[:0]
	for _, b := range f.Minutes {
		if b.Count == 0 || math.IsNaN(b.Sum) || math.IsInf(b.Sum, 0) {
			continue
		}
		t := b.T.UTC()
		if t.Before(r.from) {
			continue
		}
		m := int64(t.Sub(r.from) / time.Minute)
		if m >= int64(r.n) {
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
	for _, x := range r.buf {
		r.seen[x.m] = true
	}
	return r.buf
}

func (x minuteAvg) avg() float64 { return x.sum / float64(x.count) }

// judge applies REQ-003, REQ-005 and REQ-006 to one figure.
func (r *ranker) judge(f *Figure) verdict {
	mins := r.minutes(f)
	if notRanked[f.Key] {
		return verdict{}
	}
	if len(mins) == 0 {
		return verdict{}
	}
	split := sort.Search(len(mins), func(i int) bool { return mins[i].m >= int64(r.quiet) })
	quietMins, after := mins[:split], mins[split:]
	if len(quietMins) < minQuietReadings {
		return verdict{reason: ReasonNoBaseline}
	}
	r.avgs = r.avgs[:0]
	for _, x := range quietMins {
		r.avgs = append(r.avgs, x.avg())
	}
	normal := median(r.avgs)
	if len(after) < minAfterReadings {
		return verdict{reason: ReasonTooFewMinutes, hasNormal: true}
	}

	step := stepFor(f.Unit)
	upAt := math.Max(upFactor*normal, normal+step)
	downTestable := normal >= downTestableFactor*step
	downAt := math.Min(downFactor*normal, normal-step)
	isUp := func(v float64) bool { return v >= upAt }
	isDown := func(v float64) bool { return downTestable && v <= downAt }
	isLow := func(v float64) bool { return !downTestable && normal > 0 && v <= downFactor*normal }

	// Walk the minutes after the quiet start. A missing minute ends every run: it is neither quiet nor moved.
	var upRun, downRun, lowRun int
	startIdx, dir, lowSeen := -1, "", false
	for k, x := range after {
		if k > 0 && x.m != after[k-1].m+1 {
			upRun, downRun, lowRun = 0, 0, 0
		}
		v := x.avg()
		upRun, downRun, lowRun = next(upRun, isUp(v)), next(downRun, isDown(v)), next(lowRun, isLow(v))
		if startIdx < 0 && upRun == runLength {
			startIdx, dir = k-runLength+1, DirUp
		}
		if startIdx < 0 && downRun == runLength {
			startIdx, dir = k-runLength+1, DirDown
		}
		if lowRun >= runLength {
			lowSeen = true
		}
	}
	if startIdx < 0 {
		if lowSeen {
			return verdict{reason: ReasonLowNormal, hasNormal: true}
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
