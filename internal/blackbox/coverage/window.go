package coverage

import (
	"sort"
	"time"
)

// Span is a stretch of time, From included, To excluded, in UTC.
type Span struct{ From, To time.Time }

// WindowState is what a window says about one kind of data.
type WindowState string

const (
	WindowRecorded    WindowState = "recorded"
	WindowPartly      WindowState = "partly"
	WindowNotRecorded WindowState = "not-recorded"
	WindowCannotTell  WindowState = "cannot-tell"
)

// MaxMissingListed is how many missing stretches one kind lists; the rest are counted in MissingMore.
const MaxMissingListed = 100

// WindowInput is everything JudgeWindow needs. Times holds record times in milliseconds per kind of Order, in any
// order; a time outside the window is ignored.
type WindowInput struct {
	From, To, Now         time.Time
	Earliest              *time.Time
	IntervalSeconds       int
	Times                 map[string][]int64
	Truncated, ClockAhead bool
}

// WindowKind is the answer for one kind of data in one window.
type WindowKind struct {
	Type            string
	State           WindowState
	RecordedMinutes int
	TotalMinutes    int
	Missing         []Span
	MissingMore     int
	Say             string
}

// WindowResult is the answer for one window: the window actually judged and the seven kinds of Order.
type WindowResult struct {
	From, To          time.Time
	ClampedToNow      bool
	ClampedToEarliest bool
	TotalMinutes      int
	Kinds             []WindowKind
}

const defaultIntervalSeconds = 15

// JudgeWindow judges one window for the seven kinds. It reads nothing and never says a window is healthy.
func JudgeWindow(in WindowInput) WindowResult {
	interval := in.IntervalSeconds
	if interval <= 0 {
		interval = defaultIntervalSeconds
	}
	from, to := in.From.UTC(), in.To.UTC()
	res := WindowResult{From: from, To: to}
	var before *Span
	if !in.Now.IsZero() && to.After(in.Now) {
		to = in.Now.UTC()
		res.ClampedToNow = true
	}
	if in.Earliest != nil && from.Before(*in.Earliest) {
		e := in.Earliest.UTC()
		end := e
		if to.Before(end) {
			end = to
		}
		if from.Before(end) {
			before = &Span{from, end}
		}
		from = e
		res.ClampedToEarliest = true
	}
	res.From, res.To = from, to
	if !to.After(from) {
		res.From, res.To = from, from
		res.TotalMinutes = 0
		for _, typ := range Order {
			k := WindowKind{Type: typ, State: WindowNotRecorded, Say: sentences.States[WindowNotRecorded]}
			if before != nil {
				k.Missing = []Span{*before}
			}
			res.Kinds = append(res.Kinds, k)
		}
		return res
	}
	fromMs, toMs := from.UnixMilli(), to.UnixMilli()
	res.TotalMinutes = int((toMs - fromMs) / 60000)
	limit := 2 * int64(interval) * 1000
	step := int64(interval) * 1000
	for _, typ := range Order {
		k := judgeKind(typ, in.Times[typ], fromMs, toMs, step, limit, in.Truncated, in.ClockAhead)
		k.TotalMinutes = res.TotalMinutes
		res.Kinds = append(res.Kinds, k)
	}
	// events is sparse: the recorder writes it only when something happened, so it follows the host's minutes.
	host := res.Kinds[0]
	hasEvent := anyIn(in.Times[TypeEvents], fromMs, toMs)
	for i := range res.Kinds {
		if res.Kinds[i].Type != TypeEvents {
			continue
		}
		ev := host
		ev.Type = TypeEvents
		ev.State = eventsWindowState(host, hasEvent)
		ev.Say = sentences.States[ev.State]
		if host.State == WindowRecorded && !hasEvent {
			ev.Say = sentences.EventsCannotTell
		}
		res.Kinds[i] = ev
	}
	if before != nil {
		for i := range res.Kinds {
			res.Kinds[i] = withBefore(res.Kinds[i], *before)
		}
	}
	return res
}

// eventsWindowState is the one place the sparse-kind rule lives (PROPOSAL, REQ-020): the words may change here only.
func eventsWindowState(host WindowKind, hasEvent bool) WindowState {
	switch host.State {
	case WindowRecorded:
		if hasEvent {
			return WindowRecorded
		}
		return WindowCannotTell
	case WindowPartly:
		return WindowPartly
	case WindowNotRecorded:
		return WindowNotRecorded
	}
	return WindowCannotTell
}

func anyIn(times []int64, fromMs, toMs int64) bool {
	for _, t := range times {
		if t >= fromMs && t < toMs {
			return true
		}
	}
	return false
}

// judgeKind covers one kind. A run of records at most `limit` apart covers from its first record to its last plus one
// interval; the window start and end are covered only when a record lies within `limit` of them (the opsGapTracker rule).
func judgeKind(typ string, times []int64, fromMs, toMs, step, limit int64, truncated, clockAhead bool) WindowKind {
	in := make([]int64, 0, len(times))
	for _, t := range times {
		if t >= fromMs && t < toMs {
			in = append(in, t)
		}
	}
	sort.Slice(in, func(i, j int) bool { return in[i] < in[j] })
	var missing []Span
	add := func(a, b int64) {
		if b > a {
			missing = append(missing, Span{time.UnixMilli(a).UTC(), time.UnixMilli(b).UTC()})
		}
	}
	if len(in) == 0 {
		add(fromMs, toMs)
	} else {
		cursor := fromMs // everything before cursor is covered or already listed
		runStart, prev := in[0], in[0]
		closeRun := func(last bool) {
			start, end := runStart, prev+step
			if runStart == in[0] && runStart-fromMs <= limit {
				start = fromMs
			}
			if last && toMs-prev <= limit {
				end = toMs
			}
			if end > toMs {
				end = toMs
			}
			add(cursor, start)
			cursor = end
		}
		for _, t := range in[1:] {
			if t-prev <= limit {
				prev = t
				continue
			}
			closeRun(false)
			runStart, prev = t, t
		}
		closeRun(true)
		add(cursor, toMs)
	}
	var missingMs int64
	for _, m := range missing {
		missingMs += m.To.Sub(m.From).Milliseconds()
	}
	total := int((toMs - fromMs) / 60000)
	k := WindowKind{Type: typ, TotalMinutes: total, RecordedMinutes: int((toMs - fromMs - missingMs) / 60000)}
	switch {
	case len(missing) == 0:
		k.State = WindowRecorded
		k.RecordedMinutes = total
	case len(in) == 0:
		k.State = WindowNotRecorded
		k.RecordedMinutes = 0
	default:
		k.State = WindowPartly
		if k.RecordedMinutes >= total && total > 0 {
			k.RecordedMinutes = total - 1 // a hole is left, so never "x of x"
		}
	}
	if clockAhead || (truncated && k.State != WindowRecorded) {
		k.State = WindowCannotTell
	}
	k.Missing, k.MissingMore = capMissing(missing)
	k.Say = sentences.States[k.State]
	return k
}

func capMissing(m []Span) ([]Span, int) {
	if len(m) <= MaxMissingListed {
		return m, 0
	}
	return m[:MaxMissingListed], len(m) - MaxMissingListed
}

// withBefore puts the stretch before the recording began first in the list ("before the recording began").
func withBefore(k WindowKind, before Span) WindowKind {
	all := append([]Span{before}, k.Missing...)
	if k.MissingMore > 0 {
		// the capped tail is not available any more; keep the count and drop the last listed stretch
		all = all[:MaxMissingListed]
		k.MissingMore++
	}
	k.Missing, _ = capMissing(all)
	return k
}
