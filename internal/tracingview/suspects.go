package tracingview

import (
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
)

// The Suspects rail of the Investigation timeline, worked out from the one answer the tracing route gives (GAP-09). The rules are the
// screen's (web/src/lib/tracing/suspects.ts): a suspect names the readings it MUST have and the ones it should EXPECT. A reading is yes,
// no or unknown. A "no" on a must-reading rules the suspect out (green); an unknown one means it cannot be tested yet (grey); every
// must-reading present is "consistent" (orange). No suspect is called a cause and nothing is scored. The screen still holds its own copy of
// these rules; internal/tracingview/testdata holds the cases both run (see suspects_parity_test.go and web/tests/timelineE.suspectsParity.test.cjs).

// Suspect colours. Red is reserved for a tier clearly seen to move first, which a two-halves reading cannot say, so it is never given here.
const (
	ColourRed    = "red"
	ColourOrange = "orange"
	ColourGreen  = "green"
	ColourGrey   = "grey"
)

// The three values a reading can take.
const (
	SignalYes     = "yes"
	SignalNo      = "no"
	SignalUnknown = "unknown"
)

// SuspectRules are the numbers behind every reading, in one place (the timeline's own placeholders, CHARTS-DECISIONS.md R1 and R4).
var SuspectRules = struct {
	RiseRatio float64
	MinEvents float64
	MinBars   int
	DipShare  float64
	Top       int
}{1.5, 30, 4, 0.3, 5}

// PinnedIDs are the data-quality checks that stay above the list while they are not green.
var PinnedIDs = []string{"Q1", "Q2"}

// CatalogueTotal is how many checks the full Unravis catalogue holds; the rail lists the 26 it can show.
const CatalogueTotal = 44

// EvidenceRow is one reading a suspect names.
type EvidenceRow struct {
	Signal string `json:"signal"`
	Role   string `json:"role"`
	Value  string `json:"value"`
	Why    string `json:"why"`
}

// Suspect is one place to look, with the readings that put it there.
type Suspect struct {
	ID       string        `json:"id"`
	Group    string        `json:"group"`
	Title    string        `json:"title"`
	Colour   string        `json:"colour"`
	Result   string        `json:"result"`
	Why      string        `json:"why"`
	Evidence []EvidenceRow `json:"evidence"`
	Check    string        `json:"check"`
	Overturn string        `json:"overturn"`
	Needs    string        `json:"needs"`
	// MomentSlot is the absolute slot of the chart where a rising reading of this suspect begins, or null when none could be dated.
	MomentSlot *int `json:"momentSlot"`
	// MomentLane is the lane whose reading that moment belongs to.
	MomentLane *string `json:"momentLane"`
	// MomentWhat says whether that moment is a rise in event count or in call time.
	MomentWhat string `json:"momentWhat"`
	Order      int    `json:"order"`
}

type catalogueEntry struct {
	id, group    string
	must, expect []string
}

// suspectCatalogue is the 26 suspects the rail can show, in catalogue order.
var suspectCatalogue = []catalogueEntry{
	{"Q1", "Q", []string{"clockSkew"}, nil},
	{"Q2", "Q", []string{"auditDip"}, nil},
	{"L1", "L", []string{"arrivalsUp"}, nil},
	{"L2", "L", []string{"auditUp", "scopeNarrow"}, []string{"p50Flat"}},
	{"S1", "S", []string{"queueBurst"}, []string{"outsideLarge"}},
	{"S2", "S", []string{"dotnetQueue"}, []string{"outsideLarge"}},
	{"S5", "S", []string{"auditUp", "mongoSlow", "insertUp"}, []string{"scopeAll"}},
	{"S8", "S", []string{"payloadUp"}, nil},
	{"S9", "S", []string{"filterReject"}, nil},
	{"S10", "S", []string{"appPoolFail"}, nil},
	{"S11", "S", []string{"recvTimeout"}, nil},
	{"S12", "S", []string{"drain"}, nil},
	{"D1", "D", []string{"sqlUp", "blocking"}, []string{"lockWait"}},
	{"D2", "D", []string{"sqlUp", "deadlocks"}, nil},
	{"D6", "D", []string{"sqlUp", "memGrant"}, nil},
	{"D9", "D", []string{"sqlUp", "diskSlow"}, nil},
	{"D10", "D", []string{"sqlUp", "runQueue"}, nil},
	{"D16", "D", []string{"attention"}, nil},
	{"D17", "D", []string{"loginStorm", "sqlUp"}, nil},
	{"M5", "M", []string{"auditUp", "mongoQueue"}, nil},
	{"M10", "M", []string{"auditUp", "otherShare"}, nil},
	{"M11", "M", []string{"spill", "mongoOpUp"}, nil},
	{"M12", "M", []string{"connRejected"}, nil},
	{"H1", "H", []string{"cpuHigh"}, []string{"cpuUp"}},
	{"H6", "H", []string{"sharedHost"}, []string{"allSlow", "sameMoment"}},
	{"C1", "C", []string{"changesLead"}, nil},
}

// The words of a result.
const (
	resultConsistent  = "Consistent"
	resultPartly      = "Partly consistent"
	resultContradicts = "Contradicted"
	resultCannot      = "Cannot test yet"
)

const signalUnknownText = "The timeline holds nothing for this reading yet."

// signal is one reading: its value, the sentence for it, and where it begins to rise when it does.
type signal struct {
	v       string
	why     string
	slot    int
	hasSlot bool
	isTime  bool // the moment is a rise in call time, not in count
}

func unknownSignal(why string) signal { return signal{v: SignalUnknown, why: why} }

// ---- number words as the screen writes them ----

// jsRound is JavaScript's Math.round for the non-negative numbers read here: halves go up.
func jsRound(x float64) float64 { return math.Floor(x + 0.5) }

// toFixed is JavaScript's Number.prototype.toFixed: the exact value of the number is rounded, and a tie goes to the larger digit.
func toFixed(x float64, digits int) string {
	switch {
	case math.IsNaN(x):
		return "NaN"
	case math.IsInf(x, 1):
		return "Infinity"
	case math.IsInf(x, -1):
		return "-Infinity"
	}
	neg := x < 0
	if neg {
		x = -x
	}
	r := new(big.Rat).SetFloat64(x)
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	r.Mul(r, new(big.Rat).SetInt(scale))
	r.Add(r, big.NewRat(1, 2))
	n := new(big.Int).Div(r.Num(), r.Denom())
	s := n.String()
	if digits > 0 {
		for len(s) <= digits {
			s = "0" + s
		}
		s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	}
	if neg && n.Sign() != 0 {
		s = "-" + s
	}
	return s
}

func one(n float64) string { return toFixed(jsRound(n*10)/10, 1) }
func two(n float64) string { return toFixed(jsRound(n*100)/100, 2) }

func sum(values []float64) float64 {
	t := 0.0
	for _, v := range values {
		t += v
	}
	return t
}

// axisDuration is the chart axis's own duration: whole milliseconds below a second, then seconds with as few decimals as read well.
func axisDuration(ms float64) string {
	if math.IsNaN(ms) || math.IsInf(ms, 0) {
		return ""
	}
	if math.Abs(ms) < 1000 {
		return strconv.FormatFloat(jsRound(ms), 'f', 0, 64) + " ms"
	}
	seconds := ms / 1000
	digits := 1
	if seconds < 10 {
		digits = 2
	}
	s := toFixed(seconds, digits)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	intPart, frac := s, ""
	if i := strings.Index(s, "."); i >= 0 {
		intPart, frac = s[:i], s[i:]
	}
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")
	var b strings.Builder
	for i, c := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	out := b.String() + frac
	if neg {
		out = "-" + out
	}
	return out + " s"
}

// ---- the slot grid, built only from the server's axis ----

type slotGrid struct {
	firstMs, widthMs, windowStartMs, windowEndMs float64
	n                                            int
}

const seriesCap = 2000

func ms(t interface{ UnixMilli() int64 }) float64 { return float64(t.UnixMilli()) }

func newSlotGrid(w Window) *slotGrid {
	if w.AxisStart.IsZero() || w.AxisEnd.IsZero() || w.Start.IsZero() || w.End.IsZero() {
		return nil
	}
	first, axisEnd := ms(w.AxisStart), ms(w.AxisEnd)
	width := float64(w.BucketSeconds) * 1000
	if w.BucketSeconds <= 0 || axisEnd <= first {
		return nil
	}
	n := math.Ceil((axisEnd - first) / width)
	if n < 1 || n > seriesCap {
		return nil
	}
	return &slotGrid{firstMs: first, widthMs: width, n: int(n), windowStartMs: ms(w.Start), windowEndMs: ms(w.End)}
}

func (g *slotGrid) startMs(i int) float64 { return g.firstMs + float64(i)*g.widthMs }

// outside is true when the slot starts before the request window or ends after it: it only fills out the server's axis.
func (g *slotGrid) outside(i int) bool {
	start := g.startMs(i)
	return start < g.windowStartMs || start+g.widthMs > g.windowEndMs
}

func (g *slotGrid) indexOf(startMs float64) int {
	return int(math.Floor((startMs - g.firstMs) / g.widthMs))
}

// ---- the lane words the readings embed ----

// laneState is the state the screen reads: a state it does not know is "incomplete".
func laneState(l Lane) string {
	switch l.State {
	case StateEvents, StateNoData, StateClockUnchecked, StateOutOfRange, StateNoneSeen, StateIncomplete:
		return l.State
	}
	return StateIncomplete
}

// incompleteReason is the reason code the screen keeps: only the four it has a sentence for.
func incompleteReason(l Lane) string {
	switch l.ReasonCode {
	case "timeout", "rowcap", "error", "broad-scan":
		return l.ReasonCode
	}
	return ""
}

func chunks(l Lane) (total, read int, ok bool) {
	if l.ChunksTotal <= 0 {
		return 0, 0, false
	}
	read = l.ChunksRead
	if read < 0 {
		read = 0
	}
	if read > l.ChunksTotal {
		read = l.ChunksTotal
	}
	return l.ChunksTotal, read, true
}

// laneNotFullyRead is true when the route did not read the lane in full. What it did not read is unknown, never "no events".
func laneNotFullyRead(l Lane) bool {
	if l.Disabled != "" {
		return false
	}
	if laneState(l) == StateIncomplete || incompleteReason(l) != "" {
		return true
	}
	if total, read, ok := chunks(l); ok && read < total {
		return true
	}
	for _, b := range l.Buckets {
		if !b.Complete {
			return true
		}
	}
	return false
}

func laneCutShort(l Lane) bool {
	r := incompleteReason(l)
	return l.Disabled == "" && (r == "timeout" || r == "broad-scan")
}

func incompleteText(reason string) string {
	switch reason {
	case "timeout":
		return textTimeout
	case "rowcap":
		return textRowCap
	case "error":
		return textReadError
	}
	return textBroadScan
}

// laneNote is the screen's one sentence for a lane that is missing or partial.
func laneNote(l Lane) string {
	state := laneState(l)
	if l.Disabled != "" {
		if l.Reason != "" {
			return l.Reason
		}
		return "Time zone not checked, so nothing is drawn"
	}
	if state == StateNoData && (l.ReasonCode == "not-imported" || l.ReasonCode == "import-skipped") && l.Reason != "" {
		return l.Reason
	}
	if state == StateNoData && l.Key != LaneAudit {
		return textNoFile
	}
	if laneCutShort(l) && (state == StateIncomplete || state == StateEvents || state == StateNoneSeen) {
		return incompleteText(incompleteReason(l))
	}
	if state == StateEvents {
		return ""
	}
	if state == StateIncomplete {
		if l.Reason != "" {
			return l.Reason
		}
		if r := incompleteReason(l); r != "" {
			return incompleteText(r)
		}
		return textIncomplete
	}
	if l.Reason != "" {
		return l.Reason
	}
	switch state {
	case StateNoData:
		return "This case has no file for this source"
	case StateNoneSeen:
		return textNoneSeen
	case StateClockUnchecked:
		return "Time zone not checked, so nothing is drawn"
	case StateOutOfRange:
		return textOutOfRange
	}
	return ""
}

// unreadSlots are the slots the lane did not read: a cell the route marked incomplete, any cell ending after readThrough, and every cell
// when a chunked read finished no day at all.
func unreadSlots(g *slotGrid, l Lane) map[int]bool {
	out := map[int]bool{}
	if l.Disabled != "" {
		return out
	}
	for _, b := range l.Buckets {
		if b.Complete {
			continue
		}
		i := g.indexOf(ms(b.Start))
		if i >= 0 && i < g.n {
			out[i] = true
		}
	}
	through, hasThrough := 0.0, false
	if l.ReadThrough != nil && !l.ReadThrough.IsZero() {
		through, hasThrough = ms(*l.ReadThrough), true
	}
	total, read, ok := chunks(l)
	none := ok && read == 0 && total >= 2
	for i := 0; i < g.n && (hasThrough || none); i++ {
		if none || (hasThrough && g.startMs(i)+g.widthMs > through) {
			out[i] = true
		}
	}
	return out
}

func findLane(r Response, key string) *Lane {
	for i := range r.Lanes {
		if r.Lanes[i].Key == key {
			return &r.Lanes[i]
		}
	}
	return nil
}

// ---- readings from the lanes ----

type series struct {
	idx    []int
	counts []float64
}

func laneUsable(name string, l *Lane) (signal, bool) {
	switch {
	case l == nil:
		return unknownSignal(name + " is not in this timeline."), false
	case l.Disabled != "":
		return unknownSignal(name + " is switched off until its time zone is checked."), false
	case laneState(*l) == StateNoData:
		return unknownSignal(name + " has no file in this case."), false
	case laneState(*l) != StateEvents:
		note := laneNote(*l)
		if note == "" {
			note = "not read in full"
		}
		return unknownSignal(name + ": " + note), false
	case laneNotFullyRead(*l):
		return unknownSignal(name + " was not read in full, so its counts are not complete."), false
	}
	return signal{}, true
}

func itoa(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func readSeries(g *slotGrid, l *Lane, key string) (series, signal, bool) {
	name := LaneName(key)
	if sig, ok := laneUsable(name, l); !ok {
		return series{}, sig, false
	}
	unread := unreadSlots(g, *l)
	byIndex := map[int]float64{}
	for _, b := range l.Buckets {
		i := g.indexOf(ms(b.Start))
		if i < 0 || i >= g.n {
			continue
		}
		byIndex[i] += float64(b.Count)
	}
	var s series
	for i := 0; i < g.n; i++ {
		if g.outside(i) || unread[i] {
			continue
		}
		s.idx = append(s.idx, i)
		s.counts = append(s.counts, byIndex[i])
	}
	if len(s.idx) < SuspectRules.MinBars {
		return series{}, unknownSignal(name + " has too few bars in this window to compare two halves."), false
	}
	if total := sum(s.counts); total < SuspectRules.MinEvents {
		return series{}, unknownSignal(name + " has only " + itoa(total) + " events in the window. A rise needs at least 30."), false
	}
	return s, signal{}, true
}

// halves splits the bars in two: the first half and the second half (the second takes the odd bar).
func halves(counts []float64) (early, late []float64, mid int) {
	mid = len(counts) / 2
	return counts[:mid], counts[mid:], mid
}

// onset is the first bar that is up and followed by another that is up (or that is the last bar); the first up bar when none is; -1 when
// no bar is up.
func onset(n int, up func(j int) bool) int {
	at := -1
	for j := 0; j < n; j++ {
		if !up(j) {
			continue
		}
		if at < 0 {
			at = j
		}
		if j+1 >= n || up(j+1) {
			at = j
			break
		}
	}
	return at
}

func riseOf(s series, laneName string) signal {
	early, late, mid := halves(s.counts)
	before := sum(early) / float64(len(early))
	after := sum(late) / float64(len(late))
	fromNone := before == 0
	ratio := math.Inf(1)
	if !fromNone {
		ratio = after / before
	}
	if !(ratio >= SuspectRules.RiseRatio) {
		return signal{v: SignalNo, why: laneName + ": events per bar went from " + one(before) + " in the first half to " + one(after) + " in the second half (x" + two(ratio) + "). A rise counts at x1.5."}
	}
	up := func(j int) bool {
		if fromNone {
			return s.counts[j] > 0
		}
		return s.counts[j] >= before*SuspectRules.RiseRatio
	}
	at := onset(len(s.counts), up)
	slot := mid
	if at >= 0 {
		slot = at
	}
	why := laneName + ": events per bar went from " + one(before) + " in the first half to " + one(after) + " in the second half (x" + two(ratio) + "). A rise counts at x1.5."
	if fromNone {
		why = laneName + ": no events in the first half, " + one(after) + " per bar in the second half."
	}
	return signal{v: SignalYes, why: why, slot: s.idx[slot], hasSlot: true}
}

func laneRise(g *slotGrid, r Response, key string) signal {
	s, sig, ok := readSeries(g, findLane(r, key), key)
	if !ok {
		return sig
	}
	return riseOf(s, LaneName(key))
}

// ---- call times ----

type timeKind string

const (
	timeAvg timeKind = "avg"
	timeP50 timeKind = "p50"
	timeP95 timeKind = "p95"
)

func timeWord(k timeKind) string {
	switch k {
	case timeAvg:
		return "average time per statement"
	case timeP50:
		return "median time"
	}
	return "slow-end time (P95)"
}

type timeSeries struct {
	idx            []int
	values, weight []float64
}

func timeOf(b Bucket, k timeKind) (float64, bool) {
	var v *float64
	switch k {
	case timeAvg:
		v = b.AvgMs
	case timeP50:
		v = b.P50Ms
	default:
		v = b.P95Ms
	}
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) || *v < 0 {
		return 0, false
	}
	return *v, true
}

func readTimes(g *slotGrid, l *Lane, key string, k timeKind) (timeSeries, signal, bool) {
	name := LaneName(key)
	if sig, ok := laneUsable(name, l); !ok {
		return timeSeries{}, sig, false
	}
	unread := unreadSlots(g, *l)
	type cell struct{ sum, weight float64 }
	slots := map[int]*cell{}
	timed := 0.0
	for _, b := range l.Buckets {
		i := g.indexOf(ms(b.Start))
		if i < 0 || i >= g.n || g.outside(i) || unread[i] {
			continue
		}
		v, ok := timeOf(b, k)
		w := float64(b.Count)
		if b.TimedCount != nil {
			w = float64(*b.TimedCount)
		}
		if !ok || !(w > 0) {
			continue
		}
		c := slots[i]
		if c == nil {
			c = &cell{}
			slots[i] = c
		}
		c.sum += v * w
		c.weight += w
		timed += w
	}
	idx := make([]int, 0, len(slots))
	for i := range slots {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	if timed < SuspectRules.MinEvents {
		return timeSeries{}, unknownSignal(name + " has call times for only " + itoa(timed) + " requests in the window. A " + timeWord(k) + " reading needs at least 30."), false
	}
	if len(idx) < SuspectRules.MinBars {
		return timeSeries{}, unknownSignal(name + " has call times in too few bars to compare two halves."), false
	}
	ts := timeSeries{idx: idx}
	for _, i := range idx {
		c := slots[i]
		ts.values = append(ts.values, c.sum/c.weight)
		ts.weight = append(ts.weight, c.weight)
	}
	return ts, signal{}, true
}

func weightedMean(values, weights []float64) float64 {
	total := sum(weights)
	if !(total > 0) {
		return 0
	}
	acc := 0.0
	for k, v := range values {
		acc += v * weights[k]
	}
	return acc / total
}

func timeRiseOf(s timeSeries, laneName string, k timeKind) signal {
	mid := len(s.values) / 2
	before := weightedMean(s.values[:mid], s.weight[:mid])
	after := weightedMean(s.values[mid:], s.weight[mid:])
	var ratio float64
	switch {
	case before > 0:
		ratio = after / before
	case after > 0:
		ratio = math.Inf(1)
	default:
		ratio = 1
	}
	beforeText, afterText := axisDuration(before), axisDuration(after)
	ratioText := "more than any"
	if !math.IsInf(ratio, 0) && !math.IsNaN(ratio) {
		ratioText = two(ratio)
	}
	line := laneName + ": " + timeWord(k) + " went from " + beforeText + " in the first half to " + afterText + " in the second half (x" + ratioText + "). A rise counts at x1.5."
	if !(ratio >= SuspectRules.RiseRatio) {
		return signal{v: SignalNo, isTime: true, why: line}
	}
	up := func(j int) bool {
		if before > 0 {
			return s.values[j] >= before*SuspectRules.RiseRatio
		}
		return s.values[j] > 0
	}
	at := onset(len(s.values), up)
	slot := mid
	if at >= 0 {
		slot = at
	}
	return signal{v: SignalYes, isTime: true, slot: s.idx[slot], hasSlot: true, why: line}
}

func timeRise(g *slotGrid, r Response, key string, k timeKind) signal {
	s, sig, ok := readTimes(g, findLane(r, key), key, k)
	if !ok {
		return sig
	}
	return timeRiseOf(s, LaneName(key), k)
}

// sqlReading: the saved SQL day carries an average time per bar, so read that; imported slow-call events carry counts only.
func sqlReading(g *slotGrid, r Response) signal {
	l := findLane(r, LaneSQL)
	timed := false
	if l != nil {
		for _, b := range l.Buckets {
			if b.AvgMs != nil {
				timed = true
				break
			}
		}
	}
	if timed {
		return timeRise(g, r, LaneSQL, timeAvg)
	}
	return laneRise(g, r, LaneSQL)
}

// medianFlat is "yes" when the typical call did NOT slow. A median that moved says the whole mix slowed, not only the slow end.
func medianFlat(g *slotGrid, r Response) signal {
	s, sig, ok := readTimes(g, findLane(r, LaneAudit), LaneAudit, timeP50)
	if !ok {
		return sig
	}
	moved := timeRiseOf(s, LaneName(LaneAudit), timeP50)
	mid := len(s.values) / 2
	before := axisDuration(weightedMean(s.values[:mid], s.weight[:mid]))
	after := axisDuration(weightedMean(s.values[mid:], s.weight[mid:]))
	if moved.v == SignalNo {
		return signal{v: SignalYes, why: "The typical API call took " + before + " in the first half and " + after + " in the second half. It did not slow."}
	}
	return signal{v: SignalNo, why: "The typical API call took " + before + " in the first half and " + after + " in the second half. It slowed."}
}

// allSlowReading: yes when the API, the web server and the database each rose; no when any of them held.
func allSlowReading(audit, iis, sql signal) signal {
	tiers := []struct {
		name string
		s    signal
	}{{LaneName(LaneAudit), audit}, {LaneName(LaneIIS), iis}, {LaneName(LaneSQL), sql}}
	for _, t := range tiers {
		if t.s.v == SignalNo {
			return signal{v: SignalNo, why: t.name + " did not slow, so the three did not slow together."}
		}
	}
	for _, t := range tiers {
		if t.s.v == SignalUnknown {
			return unknownSignal(t.s.why)
		}
	}
	return signal{v: SignalYes, why: "The API, the web server and the database each slowed in the second half."}
}

func clockReading(r Response) signal {
	var off []string
	for _, l := range r.Lanes {
		if l.Disabled != "" || laneState(l) == StateClockUnchecked {
			off = append(off, LaneName(l.Key))
		}
	}
	if len(off) > 0 {
		return signal{v: SignalYes, why: "Switched off until the time zone is checked: " + strings.Join(off, ", ") + "."}
	}
	for _, l := range r.Lanes {
		if s := laneState(l); s == StateEvents || s == StateNoneSeen || s == StateIncomplete {
			return signal{v: SignalNo, why: "No lane was switched off for its time zone. Calls that end before they start are not checked here."}
		}
	}
	return unknownSignal("No lane could be read, so the time zones were not checked.")
}

func dipReading(g *slotGrid, r Response) signal {
	a, sig, ok := readSeries(g, findLane(r, LaneAudit), LaneAudit)
	if !ok {
		return sig
	}
	w, sig, ok := readSeries(g, findLane(r, LaneIIS), LaneIIS)
	if !ok {
		return sig
	}
	need := "Both the API audit and the web server (IIS) are needed to compare their counts."
	// Both lanes draw on the same axis, so the bars inside the window line up one for one.
	if len(a.idx) != len(w.idx) {
		return unknownSignal(need)
	}
	ae, _, _ := halves(a.counts)
	we, wl, _ := halves(w.counts)
	_, al, _ := halves(a.counts)
	iisEarly, iisLate := sum(we), sum(wl)
	if iisEarly == 0 || iisLate == 0 {
		return unknownSignal(need)
	}
	before := sum(ae) / iisEarly
	after := sum(al) / iisLate
	line := "The audit holds " + two(before) + " audit calls per IIS request in the first half and " + two(after) + " in the second half."
	if before > 0 && after <= before*(1-SuspectRules.DipShare) {
		return signal{v: SignalYes, why: line}
	}
	return signal{v: SignalNo, why: line + " The share held."}
}

// readSignals makes every reading the timeline can make; any other reading a suspect names is unknown, with the one honest reason.
func readSignals(r Response) map[string]signal {
	g := newSlotGrid(r.Window)
	out := map[string]signal{"clockSkew": clockReading(r)}
	if g == nil {
		for _, name := range []string{"arrivalsUp", "sqlUp", "auditUp", "p50Flat", "allSlow", "auditDip"} {
			out[name] = unknownSignal(signalUnknownText)
		}
		return out
	}
	out["arrivalsUp"] = laneRise(g, r, LaneAudit)
	out["sqlUp"] = sqlReading(g, r)
	out["auditUp"] = timeRise(g, r, LaneAudit, timeP95)
	out["p50Flat"] = medianFlat(g, r)
	out["allSlow"] = allSlowReading(out["auditUp"], timeRise(g, r, LaneIIS, timeP95), out["sqlUp"])
	out["auditDip"] = dipReading(g, r)
	return out
}

var momentLane = map[string]string{"arrivalsUp": LaneAudit, "auditUp": LaneAudit, "sqlUp": LaneSQL}

// EvaluateSuspects gives the verdict for each of the 26 suspects, in catalogue order.
func EvaluateSuspects(r Response) []Suspect {
	signals := readSignals(r)
	read := func(name string) signal {
		if s, ok := signals[name]; ok {
			return s
		}
		return unknownSignal(signalUnknownText)
	}
	out := make([]Suspect, 0, len(suspectCatalogue))
	for order, e := range suspectCatalogue {
		text := entryText[e.id]
		sp := Suspect{ID: e.id, Group: e.group, Title: text.title, Check: text.check, Overturn: text.overturn, Needs: text.needs, MomentWhat: "count", Order: order, Evidence: []EvidenceRow{}}
		take := func(name, role string) signal {
			s := read(name)
			sp.Evidence = append(sp.Evidence, EvidenceRow{Signal: signalText[name], Role: role, Value: s.v, Why: s.why})
			if sp.MomentSlot == nil && s.v == SignalYes && s.hasSlot {
				slot := s.slot
				sp.MomentSlot = &slot
				if lane, ok := momentLane[name]; ok {
					l := lane
					sp.MomentLane = &l
				}
				if s.isTime {
					sp.MomentWhat = "time"
				}
			}
			return s
		}
		var must, expect []signal
		for _, n := range e.must {
			must = append(must, take(n, "must"))
		}
		for _, n := range e.expect {
			expect = append(expect, take(n, "expect"))
		}
		var no, missing, expectNo *signal
		for i := range must {
			if no == nil && must[i].v == SignalNo {
				no = &must[i]
			}
			if missing == nil && must[i].v == SignalUnknown {
				missing = &must[i]
			}
		}
		for i := range expect {
			if expectNo == nil && expect[i].v == SignalNo {
				expectNo = &expect[i]
			}
		}
		switch {
		case no != nil:
			sp.Colour, sp.Result, sp.Why = ColourGreen, resultContradicts, "A reading it needs is absent. "+no.why
		case missing != nil:
			sp.Colour, sp.Result, sp.Why = ColourGrey, resultCannot, "Missing data. "+missing.why
		case expectNo != nil:
			sp.Colour, sp.Result, sp.Why = ColourOrange, resultPartly, "The main reading fits. One that goes with it does not. "+expectNo.why
		default:
			sp.Colour, sp.Result, sp.Why = ColourOrange, resultConsistent, "Every reading it needs is present. "+must[len(must)-1].why
		}
		out = append(out, sp)
	}
	return out
}

// ---- what the rail lists ----

// View is what the rail lists: the pinned data checks, then the top of the list, then the rest on request; the ruled-out ones fold away.
type View struct {
	Total  int            `json:"total"`
	Counts map[string]int `json:"counts"`
	Pinned []Suspect      `json:"pinned"`
	Shown  []Suspect      `json:"shown"`
	Green  []Suspect      `json:"green"`
	// More is true when "See all" has anything more to show.
	More bool `json:"more"`
	// AnyRanked is false when no suspect rose to orange or red, so the rail says nothing is ranked.
	AnyRanked bool `json:"anyRanked"`
}

var colourRank = map[string]int{ColourRed: 0, ColourOrange: 1, ColourGrey: 2, ColourGreen: 3}

// SuspectsView ranks the verdicts as the rail does.
func SuspectsView(list []Suspect, all bool) View {
	counts := map[string]int{ColourRed: 0, ColourOrange: 0, ColourGrey: 0, ColourGreen: 0}
	for _, s := range list {
		counts[s.Colour]++
	}
	var sorted []Suspect
	for _, s := range list {
		if s.Colour != ColourGreen {
			sorted = append(sorted, s)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		if colourRank[sorted[i].Colour] != colourRank[sorted[j].Colour] {
			return colourRank[sorted[i].Colour] < colourRank[sorted[j].Colour]
		}
		return sorted[i].Order < sorted[j].Order
	})
	pinned := []Suspect{}
	isPinned := map[string]bool{}
	for _, id := range PinnedIDs {
		isPinned[id] = true
		for _, s := range sorted {
			if s.ID == id {
				pinned = append(pinned, s)
				break
			}
		}
	}
	var rest []Suspect
	reds := 0
	for _, s := range sorted {
		if !isPinned[s.ID] {
			rest = append(rest, s)
			if s.Colour == ColourRed {
				reds++
			}
		}
	}
	topN := SuspectRules.Top
	if reds > topN {
		topN = reds
	}
	if topN > len(rest) {
		topN = len(rest)
	}
	green := []Suspect{}
	for _, s := range list {
		if s.Colour == ColourGreen {
			green = append(green, s)
		}
	}
	sort.SliceStable(green, func(i, j int) bool { return green[i].Order < green[j].Order })
	v := View{Total: len(list), Counts: counts, Pinned: pinned, Shown: rest[:topN], Green: []Suspect{},
		More: len(rest) > topN || len(green) > 0, AnyRanked: counts[ColourRed]+counts[ColourOrange] > 0}
	if all {
		v.Shown = rest
		v.Green = green
	}
	if v.Shown == nil {
		v.Shown = []Suspect{}
	}
	return v
}

// AnyLaneRead is true when at least one lane holds events, so the rail has something to test.
func AnyLaneRead(r Response) bool {
	for _, l := range r.Lanes {
		if l.Disabled == "" && laneState(l) == StateEvents {
			return true
		}
	}
	return false
}

type entryTexts struct{ title, check, overturn, needs string }

var signalText = map[string]string{
	"arrivalsUp":   "Calls per minute up 50% or more",
	"auditUp":      "API slow-request time up meaningfully",
	"scopeNarrow":  "The rise sits on a few routes (3 or fewer)",
	"scopeAll":     "The rise is on nearly every route (80% or more)",
	"p50Flat":      "The typical call (median) did not slow",
	"outsideLarge": "Time outside the application, between the web server and the audit, is large and up",
	"queueBurst":   "HTTP.sys queue rejections (QueueFull, Timer_AppPool) in a burst",
	"dotnetQueue":  ".NET or ASP.NET request queue stays above zero",
	"mongoSlow":    "Slow audit writes (MongoDB slow operations up)",
	"insertUp":     "Audit-collection insert time up meaningfully",
	"payloadUp":    "Payload recording time up meaningfully",
	"filterReject": "Request-filtering rejections (sub-status) up",
	"appPoolFail":  "Application-pool unavailable or worker failure rows",
	"recvTimeout":  "Header or body receive timeouts (HTTP.sys)",
	"drain":        "Slow clients drop off, or outside time is up while the app is flat",
	"sqlUp":        "Database calls up 50% or more (average time, or slow-call count)",
	"blocking":     "Blocked-process reports rose",
	"lockWait":     "The top server wait is a lock wait",
	"deadlocks":    "Deadlock storm (5 or more reports, and twice the earlier rate)",
	"memGrant":     "Queries held up for a memory grant",
	"diskSlow":     "Disk latency at or over the bottleneck line (15 ms)",
	"runQueue":     "Runnable queue on half the schedulers or more, 5 samples in a row",
	"attention":    "Command timeouts or cancels (attention events) come in a burst",
	"loginStorm":   "Login failures (error 18456) and login attempts in a burst, well above the earlier rate",
	"mongoQueue":   "MongoDB operations queued",
	"otherShare":   "Other databases’ share of file I/O up",
	"spill":        "Operations that spilled to disk (usedDisk)",
	"mongoOpUp":    "MongoDB operation time up meaningfully",
	"connRejected": "Incoming connections rejected",
	"cpuHigh":      "CPU at 80% or more",
	"cpuUp":        "CPU up 30% or more from the earlier part of the window",
	"sharedHost":   "A second workload on the same host degrades too",
	"allSlow":      "The API, the web server and the database all slowed",
	"sameMoment":   "All three moved at the same moment",
	"changesLead":  "A listed change sits just before the start",
	"clockSkew":    "A lane is switched off until its time zone is checked",
	"auditDip":     "The audit share of web requests fell",
}

var entryText = map[string]entryTexts{
	"Q1":  {title: "Clock, time-zone or daylight-saving error", check: "Compare the time-zone rule of each import, and count calls that end before they start.", overturn: "No call ends before it starts, and every import uses the same time-zone rule.", needs: "Start and end times of the audit, IIS and SQL rows, with the time-zone rule of each import."},
	"Q2":  {title: "Audit calls missing from the record", check: "Audit calls per minute divided by the IIS request count for the same paths.", overturn: "Audit and IIS counts agree.", needs: "IIS log rows with enough requests in the window."},
	"L1":  {title: "Traffic surge", check: "Calls per minute against the earlier part of the window. A call time that did not move early points to a surge, not a slowdown.", overturn: "Calls per second flat or down.", needs: "API audit rows with enough calls in the window."},
	"L2":  {title: "Mix shift: one route or client dominates", check: "Group the slow calls by route, client and body size.", overturn: "The rise is spread across routes.", needs: "Call times per route from the API audit."},
	"S1":  {title: "HTTP.sys or IIS queue backup", check: "Count HTTPERR rows with QueueFull, Timer_AppPool or AppPoolTimer per 5 minutes. Then compare the queue-length counters with the audit time.", overturn: "No such HTTPERR rows, and the queue length stays at zero.", needs: "HTTPERR log files for the window."},
	"S2":  {title: "Thread-pool queue backup in the .NET host", check: "Thread-pool queue length and thread count, and the time of a trivial route.", overturn: "Thread-pool queue length flat at zero.", needs: "IIS log rows, and .NET counters for a direct reading."},
	"S5":  {title: "Audit-write coupling", check: "Server-side time of inserts on the audit collection only. Confirm the write is awaited inside the request.", overturn: "Audit-collection inserts did not slow.", needs: "MongoDB profiler switched on, so the insert on the audit collection can be timed on its own."},
	"S8":  {title: "Payload capture or response-body slowdown", check: "Payload recording time by route against the earlier part of the window. Then body size on the slowest routes.", overturn: "Payload recording time flat while the audit time rose.", needs: "The API audit with payload recording time."},
	"S9":  {title: "IIS request-filtering rejection", check: "Count W3C rows by sc-status.substatus (404.5 to 404.8, 404.11, 404.12, 404.14, 404.15, 404.18, 404.19, 413.1, 431).", overturn: "Those sub-status counts are unchanged.", needs: "IIS logs that record sc-substatus."},
	"S10": {title: "Application pool unavailable or worker failure", check: "Count HTTPERR rows with AppOffline, AppShutdown or AppPoolTimer. Compare them with the pool events of the host.", overturn: "None of those reasons appear in a complete HTTPERR log.", needs: "HTTPERR log files for the window."},
	"S11": {title: "HTTP.sys header or body receive timeout", check: "Count HTTPERR rows with Timer_HeaderWait or Timer_EntityBody per 5 minutes. Group them by client.", overturn: "Those rows are rare, or no higher than earlier in the window.", needs: "HTTPERR log files for the window."},
	"S12": {title: "Slow client or proxy: response drain or disconnect", check: "Count HTTPERR rows with Timer_MinBytesPerSecond or Connection_Dropped per 5 minutes. Or take IIS time minus the audit time.", overturn: "No such rows, and time outside the application did not rise.", needs: "HTTPERR log files and IIS log rows for the window."},
	"D1":  {title: "Blocking chain (head blocker or open transaction)", check: "Head blocker in the blocking snapshot or blocked-process report.", overturn: "No lock waits.", needs: "SQL Server wait, blocking or Query Store snapshots for the window."},
	"D2":  {title: "Deadlock storm and retries", check: "The deadlock events kept by system_health.", overturn: "No deadlocks logged.", needs: "SQL Server wait, blocking or Query Store snapshots for the window."},
	"D6":  {title: "Memory pressure or grant waits", check: "Memory grants with a null grant time.", overturn: "No grant waits.", needs: "SQL Server wait, blocking or Query Store snapshots for the window."},
	"D9":  {title: "Disk IO latency", check: "Per-file IO stall changes.", overturn: "Normal IO latency.", needs: "SQL Server wait, blocking or Query Store snapshots for the window."},
	"D10": {title: "SQL scheduler pressure", check: "Runnable queue per scheduler, then SQL CPU against OS CPU.", overturn: "No runnable queue.", needs: "SQL Server wait, blocking or Query Store snapshots for the window."},
	"D16": {title: "SQL command timeout or cancellation burst", check: "Count attention events per 5 minutes. List the statements they cancelled.", overturn: "Fewer than 3 attention events in any 5 minutes, and under 2% of calls.", needs: "Stored SQL Server events that include attention events for the window."},
	"D17": {title: "SQL login or authentication storm", check: "Error 18456 and login attempts per 5 minutes, by client and state.", overturn: "Login attempts are near the earlier rate.", needs: "Stored SQL Server events that include login events for the window."},
	"M5":  {title: "Ticket or lock queue", check: "Duration minus working time, and the global lock queue.", overturn: "Both equal.", needs: "Slow lines from the MongoDB log, or its status."},
	"M10": {title: "Shared mongod: another tenant or maintenance job", check: "Group slow lines by database. Group current operations by namespace.", overturn: "Other databases flat while this one is slow.", needs: "Slow lines from the MongoDB log, or its status."},
	"M11": {title: "MongoDB spill to disk", check: "Profiler entries with usedDisk set, by query shape.", overturn: "Fewer than 3 operations used disk, or operation time is flat.", needs: "MongoDB profiler switched on, so usedDisk is kept."},
	"M12": {title: "MongoDB incoming-connection rejection", check: "Compare connections.rejected between samples. Note the limit.", overturn: "connections.rejected did not move.", needs: "MongoDB 6.3 or later with server status kept (connections.rejected)."},
	"H1":  {title: "Host CPU contention", check: "CPU by process.", overturn: "Process CPU accounts for it.", needs: "Host performance counters for the window."},
	"H6":  {title: "Shared effect on every tier (VM, storage, network)", check: "Do small, unrelated tasks slow at the same moment on every tier?", overturn: "Only one tier is slow.", needs: "Host performance counters for the window."},
	"C1":  {title: "Deploy, configuration or infrastructure change", check: "Change calendar against the start of the rise: a lead, not an overlap.", overturn: "No change listed within 30 minutes before the start.", needs: "The list of releases and changes, typed in."},
}
