package coverage

import (
	"sort"
	"time"
)

// Span is a stretch of time, From included, To excluded, in UTC.
type Span struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	// Why says why the stretch has no record, in a closed word (Reason*). Empty when the evidence does not say.
	Why string `json:"why,omitempty"`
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
	// PulledThrough is set only for a saved copy pulled from a server: what happened later is not in it, so later minutes are not judged.
	PulledThrough *time.Time
	// Unread names the kinds that have their own files and could not be read (SQL: only an administrator may open them).
	Unread map[string]bool
	// SampleTimes holds the time in milliseconds of every sample the recorder wrote in the window, whatever it carried: proof the recorder
	// was running. Failed holds, per kind, the times of samples whose Missing words name that kind's group: proof it was tried and failed.
	// Removed is the ledger of hours housekeeping removed. They only choose the reason word of a missing stretch; they never change a state.
	SampleTimes []int64
	Failed      map[string][]int64
	// Absent holds, per kind, the times of samples whose absent list names that kind's group: the recorder said it does not apply on this PC.
	// A file written before the list existed gives none, so its stretches are judged as they always were.
	Absent  map[string][]int64
	Removed []Span
}

// Reasons a stretch or a kind has no record, in the closed words of history.v1.
const (
	ReasonNeverRecorded    = "never_recorded"
	ReasonExpired          = "expired"
	ReasonCollectorOff     = "collector_off"
	ReasonCollectionFailed = "collection_failed"
	// ReasonNotApplicable: the recorder said this kind does not apply on this PC (for example no IIS). Not a failure and not lost data.
	ReasonNotApplicable = "not_applicable"
)

// WindowKind is the answer for one kind of data in one window.
type WindowKind struct {
	Type            string      `json:"type"`
	State           WindowState `json:"state"`
	RecordedMinutes int         `json:"recordedMinutes"`
	TotalMinutes    int         `json:"totalMinutes"`
	Missing         []Span      `json:"missing,omitempty"`
	MissingMore     int         `json:"missingMore,omitempty"`
	// Reason is the one Reason* word that every missing stretch shares; empty when they differ or there is none.
	Reason string `json:"reason,omitempty"`
	Say    string `json:"say"`
}

// WindowResult is the answer for one window: the window actually judged and the kinds of WindowKinds.
type WindowResult struct {
	From         time.Time `json:"from"`
	To           time.Time `json:"to"`
	ClampedToNow bool      `json:"clampedToNow,omitempty"`
	// ClampedToPull: the recording is a saved copy and the window reached past its last pull; To is the pull.
	ClampedToPull   bool         `json:"clampedToPull,omitempty"`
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
	case TypeSQL, TypeIISLog, TypeQueue, TypeServices, TypeRedis, TypeMongo:
		limit = max(limit, minSlowLimit.Milliseconds())
	case TypeHostConfig, TypePaths:
		limit = factsHoleLimit.Milliseconds()
	}
	return limit
}

// HoleLimit is the longest stretch between two records of typ that still counts as recorded, for a recorder writing every
// intervalSeconds (the default interval when it is not above 0). It is the limit JudgeWindow uses; `unravis ops coverage` counts its gaps
// with it too, so the two cannot call the same stretch a hole in one place and not in the other (BL-1187).
func HoleLimit(typ string, intervalSeconds int) time.Duration {
	if intervalSeconds <= 0 {
		intervalSeconds = defaultIntervalSeconds
	}
	return time.Duration(holeLimit(typ, intervalSeconds)) * time.Millisecond
}

// factsHoleLimit is the longest hole tolerated for the facts and the files list: the recorder reads each once an hour (DefaultEverySec 3600),
// so 75 minutes is one hourly reading late (the same figure the suspect rules use).
// hourlyShortSay is the sentence for that case; the shared window sentences do not cover it.
const hourlyShortSay = "This data is read once an hour, so a window this short may hold no reading. Choose a window of at least 75 minutes to tell."

// afterPullSay is the sentence for a window that starts after a saved copy was last pulled: the server may well have recorded it.
const afterPullSay = "This window is later than the last pull, so this saved copy cannot tell."

const factsHoleLimit = 75 * time.Minute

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
	if in.PulledThrough != nil && to.After(*in.PulledThrough) {
		to = in.PulledThrough.UTC()
		res.ClampedToPull = true
	}
	// Minutes before the recording began stay in the window: they are missing minutes, counted like any other, so a window
	// that reaches back past the recording never reads "recorded".
	res.BeforeRecording = in.Earliest != nil && from.Before(*in.Earliest)
	res.From, res.To = from, to
	if !to.After(from) {
		res.From, res.To = from, from
		res.TotalMinutes = 0
		state, say := WindowNotRecorded, sentences.States[WindowNotRecorded]
		if res.ClampedToPull {
			state, say = WindowCannotTell, afterPullSay
		}
		for _, typ := range WindowKinds {
			res.Kinds = append(res.Kinds, WindowKind{Type: typ, State: state, Say: say})
		}
		return res
	}
	fromMs, toMs := from.UnixMilli(), to.UnixMilli()
	res.TotalMinutes = int((toMs - fromMs) / 60000)
	step := int64(interval) * 1000
	for _, typ := range WindowKinds {
		limit := holeLimit(typ, interval)
		k := judgeKind(typ, in.Times[typ], fromMs, toMs, step, limit, in.Truncated || in.Unread[typ], in.ClockAhead)
		// The facts and the files list are read once an hour: a window shorter than that, with no reading, proves nothing either way.
		if (typ == TypeHostConfig || typ == TypePaths) && k.State == WindowNotRecorded && toMs-fromMs < limit {
			k.State, k.Say = WindowCannotTell, hourlyShortSay
		}
		annotate(&k, in, fromMs, toMs)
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
			missing = append(missing, Span{From: time.UnixMilli(a).UTC(), To: time.UnixMilli(b).UTC()})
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

// annotate gives each missing stretch of k its reason word and k the word they share. It never changes a state or a count. The first proof
// wins: a stretch ending before the recording began was never recorded; one over a removed hour has expired; one where the recorder wrote
// samples and none named the kind failed, or was off when no sample ever named it; a stretch with no sample at all is a failure to record.
func annotate(k *WindowKind, in WindowInput, fromMs, toMs int64) {
	if len(k.Missing) == 0 || k.State == WindowCannotTell {
		return
	}
	samples := sortedIn(in.SampleTimes, fromMs, toMs)
	failed := sortedIn(in.Failed[k.Type], fromMs, toMs)
	absent := sortedIn(in.Absent[k.Type], fromMs, toMs)
	same := ""
	for i := range k.Missing {
		m := &k.Missing[i]
		m.Why = reasonOf(*m, in, samples, failed, absent)
		if i == 0 {
			same = m.Why
		} else if m.Why != same {
			same = ""
		}
	}
	k.Reason = same
}

func reasonOf(m Span, in WindowInput, samples, failed, absent []int64) string {
	from, to := m.From, m.To
	if in.Earliest != nil {
		if !to.After(*in.Earliest) {
			return ReasonNeverRecorded
		}
		if from.Before(*in.Earliest) {
			from = *in.Earliest // only the part inside the recording is judged here
		}
	}
	for _, r := range in.Removed {
		if from.Before(r.To) && to.After(r.From) {
			return ReasonExpired
		}
	}
	if in.SampleTimes == nil {
		return "" // the caller gave no proof the recorder was running: say nothing more
	}
	fm, tm := from.UnixMilli(), to.UnixMilli()
	if !anyIn(failed, fm, tm) {
		if anyIn(absent, fm, tm) {
			return ReasonNotApplicable // the recorder said it does not apply here: never a failure
		}
		if anyIn(samples, fm, tm) {
			return ReasonCollectorOff
		}
		if in.Earliest == nil {
			return ""
		}
		return ReasonCollectionFailed
	}
	return ReasonCollectionFailed
}

func sortedIn(times []int64, fromMs, toMs int64) []int64 {
	out := make([]int64, 0, len(times))
	for _, t := range times {
		if t >= fromMs && t < toMs {
			out = append(out, t)
		}
	}
	return out
}
