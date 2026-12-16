package coverage

import (
	"sort"
	"time"
)

// Span is a stretch of time, From included, To excluded, in UTC.
type Span struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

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
	// Unread names the kinds that have their own files and could not be read (SQL: only an administrator may open them).
	Unread map[string]bool
}

// WindowKind is the answer for one kind of data in one window.
type WindowKind struct {
	Type            string      `json:"type"`
	State           WindowState `json:"state"`
	RecordedMinutes int         `json:"recordedMinutes"`
	TotalMinutes    int         `json:"totalMinutes"`
	Missing         []Span      `json:"missing,omitempty"`
	MissingMore     int         `json:"missingMore,omitempty"`
	Say             string      `json:"say"`
}

// WindowResult is the answer for one window: the window actually judged and the seven kinds of Order.
type WindowResult struct {
	From            time.Time    `json:"from"`
	To              time.Time    `json:"to"`
	ClampedToNow    bool         `json:"clampedToNow,omitempty"`
	BeforeRecording bool         `json:"beforeRecording,omitempty"`
	TotalMinutes    int          `json:"totalMinutes"`
	Kinds           []WindowKind `json:"kinds"`
}

// minSlowLimit is the longest hole tolerated for a kind the recorder does not write every round: the queue counters
// were measured on a real recorder every 60 to 75 seconds against a 15 second interval. It is the same five minutes
// after which the status column says Behind.
const minSlowLimit = 5 * time.Minute

// holeLimit is the longest distance, in milliseconds, between two records of typ that still counts as recorded.
func holeLimit(typ string, interval int) int64 {
	limit := 2 * int64(interval) * 1000
	switch typ {
	case TypeSQL, TypeIISLog, TypeQueue, TypeServices:
		limit = max(limit, minSlowLimit.Milliseconds())
	}
	return limit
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
	if !in.Now.IsZero() && to.After(in.Now) {
		to = in.Now.UTC()
		res.ClampedToNow = true
	}
	// Minutes before the recording began stay in the window: they are missing minutes, counted like any other, so a window
	// that reaches back past the recording never reads "recorded".
	res.BeforeRecording = in.Earliest != nil && from.Before(*in.Earliest)
	res.From, res.To = from, to
	if !to.After(from) {
		res.From, res.To = from, from
		res.TotalMinutes = 0
		for _, typ := range Order {
			res.Kinds = append(res.Kinds, WindowKind{Type: typ, State: WindowNotRecorded, Say: sentences.States[WindowNotRecorded]})
		}
		return res
	}
	fromMs, toMs := from.UnixMilli(), to.UnixMilli()
	res.TotalMinutes = int((toMs - fromMs) / 60000)
	step := int64(interval) * 1000
	for _, typ := range Order {
		k := judgeKind(typ, in.Times[typ], fromMs, toMs, step, holeLimit(typ, interval), in.Truncated || in.Unread[typ], in.ClockAhead)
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
