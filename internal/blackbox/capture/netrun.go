package capture

import (
	"context"
	"errors"
	"sort"
	"time"
)

// Identity names the process behind a process id. start is its creation time in Windows ticks, which tells a new process that got an
// old id from the one that had it before. ok is false when the process is gone or may not be opened.
type Identity interface {
	Lookup(pid uint32) (name string, start int64, ok bool)
}

// Bounds of the memory an aggregation may take.
const (
	maxPrograms   = 256  // distinct program names; further ones go to NameOther
	maxPIDs       = 8192 // remembered process ids; the memory is dropped and rebuilt past this
	maxResultRows = 50   // rows in a saved result; the rest are folded into NameOther
	recheckEvery  = time.Second
)

type pidEntry struct {
	name    string
	start   int64
	checked time.Time
}

// Aggregator adds byte events up by program name. Not safe for use from more than one goroutine: the one event reader calls it.
type Aggregator struct {
	id         Identity
	now        func() time.Time
	pids       map[uint32]*pidEntry
	progs      map[string]*ProgramBytes
	reuses     uint64
	events     uint64
	notCounted uint64
	why        []string
}

// NewAggregator returns an empty aggregation. now is the clock (time.Now outside tests).
func NewAggregator(id Identity, now func() time.Time) *Aggregator {
	return &Aggregator{id: id, now: now, pids: map[uint32]*pidEntry{}, progs: map[string]*ProgramBytes{}}
}

// nameOf returns the program name of pid. A process id is asked about once and then again at most once a second, so a new process
// that reuses the id is noticed within a second (its first bytes in that second count for the old name). A process that has ended
// keeps its name for the events still on their way.
func (a *Aggregator) nameOf(pid uint32) string {
	now := a.now()
	e := a.pids[pid]
	if e != nil && now.Sub(e.checked) < recheckEvery {
		return e.name
	}
	name, start, ok := a.id.Lookup(pid)
	name = ProgramName(name)
	switch {
	case !ok || name == "":
		if e != nil {
			e.checked = now
			return e.name
		}
		name, start = NameExited, 0
	case e != nil && e.start != start && e.name != NameExited:
		a.reuses++
	}
	if e == nil {
		if len(a.pids) >= maxPIDs {
			a.pids = map[uint32]*pidEntry{}
		}
		e = &pidEntry{}
		a.pids[pid] = e
	}
	e.name, e.start, e.checked = name, start, now
	return name
}

// Add counts one event.
func (a *Aggregator) Add(ev NetEvent) {
	name := a.nameOf(ev.PID)
	p := a.progs[name]
	if p == nil {
		if len(a.progs) >= maxPrograms {
			name = NameOther
			a.why = addWhy(a.why, WhyProgramCap)
			p = a.progs[name]
		}
		if p == nil {
			p = &ProgramBytes{Name: name}
			a.progs[name] = p
		}
	}
	n := uint64(ev.Size)
	if ev.Sent {
		p.SentBytes += n
	} else {
		p.ReceivedBytes += n
	}
	if ev.UDP {
		p.UDPBytes += n
	} else {
		p.TCPBytes += n
	}
	if ev.IPv6 {
		p.IPv6Bytes += n
	}
	p.Events++
	a.events++
}

// Skip notes an event that was not counted, and why (WhyUnknownLayout or WhyMalformed).
func (a *Aggregator) Skip(why string) {
	a.notCounted++
	a.why = addWhy(a.why, why)
}

// Feed decodes one event and counts it. Events that carry no bytes are ignored.
func (a *Aggregator) Feed(id uint16, payload []byte) {
	ev, err := DecodeNetEvent(id, payload)
	switch {
	case err == nil:
		a.Add(ev)
	case errors.Is(err, ErrShort):
		a.Skip(WhyMalformed)
	}
}

// Network returns the totals, largest first, with at most maxResultRows rows.
func (a *Aggregator) Network() (*NetworkBytes, []string) {
	n := &NetworkBytes{Events: a.events, NotCounted: a.notCounted, PidReuses: a.reuses, Programs: []ProgramBytes{}}
	rows := make([]ProgramBytes, 0, len(a.progs))
	var other *ProgramBytes
	for _, p := range a.progs {
		n.SentBytes += p.SentBytes
		n.ReceivedBytes += p.ReceivedBytes
		if p.Name == NameOther {
			cp := *p
			other = &cp
			continue
		}
		rows = append(rows, *p)
	}
	sort.Slice(rows, func(i, j int) bool {
		ti, tj := rows[i].SentBytes+rows[i].ReceivedBytes, rows[j].SentBytes+rows[j].ReceivedBytes
		if ti != tj {
			return ti > tj
		}
		return rows[i].Name < rows[j].Name
	})
	if len(rows) > maxResultRows {
		if other == nil {
			other = &ProgramBytes{Name: NameOther}
		}
		for _, p := range rows[maxResultRows:] {
			other.SentBytes += p.SentBytes
			other.ReceivedBytes += p.ReceivedBytes
			other.TCPBytes += p.TCPBytes
			other.UDPBytes += p.UDPBytes
			other.IPv6Bytes += p.IPv6Bytes
			other.Events += p.Events
		}
		rows = rows[:maxResultRows]
	}
	if other != nil {
		rows = append(rows, *other)
	}
	n.Programs = rows
	return n, append([]string(nil), a.why...)
}

// SessionStats is what Windows says about a finished event session.
type SessionStats struct {
	LostEvents, LostBuffers uint64
	OrphanStopped           bool
	// LayoutVerified is true when every counted event id had its layout read from the provider's manifest.
	LayoutVerified bool
	// Recorded is the time from the moment the provider was on to the stop. Zero when not known.
	Recorded time.Duration
	// Why holds reasons the totals are a lower bound that only the session knows (WhyLossUnknown, WhyReaderCut).
	Why []string
}

// Session is one real-time event session of the network provider. Run blocks until ctx ends, then stops the session and returns.
// It calls event from one goroutine at a time, and skip for an event whose layout is not the expected one. The session must stop by
// itself at the deadline of ctx even when nothing reads its return value. started is called once, when recording begins: never before
// a refusal.
type Session interface {
	Run(ctx context.Context, started func(), event func(id uint16, payload []byte), skip func(why string)) (SessionStats, error)
}

// setupTime is how long the steps before the recording may take on a slow server. They do not eat into the asked time.
const setupTime = 45 * time.Second

// RunNetwork runs one network capture of the given length, counted from the moment recording begins, and returns its
// result. stop ends it early (a person pressed Ctrl+C). started (may be nil) is called when recording begins.
func RunNetwork(stop context.Context, s Session, id Identity, seconds int, now func() time.Time, started func()) SavedCapture {
	start := now()
	res := SavedCapture{Schema: 1, Kind: KindNetwork, ID: NewID(KindNetwork, start), StartedUTC: start.UTC().Format(time.RFC3339), Seconds: seconds}
	length := time.Duration(seconds) * time.Second
	ctx, cancel := context.WithTimeout(stop, length+setupTime) // the end whatever happens; the watchdog waits a little longer
	defer cancel()
	agg := NewAggregator(id, now)
	begin := func() {
		time.AfterFunc(length, cancel)
		if started != nil {
			started()
		}
	}
	stats, err := s.Run(ctx, begin, agg.Feed, agg.Skip)
	if err != nil {
		return refused(res, err)
	}
	res.MeasuredMs = stats.Recorded.Milliseconds()
	net, why := agg.Network()
	net.OrphanStopped = stats.OrphanStopped
	net.LostEvents, net.LostBuffers = &stats.LostEvents, &stats.LostBuffers
	for _, w := range stats.Why {
		why = addWhy(why, w)
		if w == WhyLossUnknown {
			net.LostEvents, net.LostBuffers = nil, nil
		}
	}
	net.Layout = "documented"
	if stats.LayoutVerified {
		net.Layout = "verified"
	}
	if stats.LostEvents > 0 || stats.LostBuffers > 0 {
		why = addWhy(why, WhyLostEvents)
	}
	short := stats.Recorded > 0 && stats.Recorded < length-time.Second
	if stop.Err() != nil || short || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		why = addWhy(why, WhyStoppedEarly)
	}
	res.Network, res.Incomplete = net, why
	res.State, res.Say = StateOK, "The capture ran for its time and Windows reported no lost events."
	if len(why) > 0 {
		res.State, res.Say = StateIncomplete, "The capture ran, but the totals are a lower bound: "+sayWhy(why)+"."
	}
	return res
}

// refused turns an error of a capture that did not run into its state and sentence.
func refused(res SavedCapture, err error) SavedCapture {
	switch {
	case errors.Is(err, ErrNoAdmin):
		res.State, res.Say = StateNoAdmin, "A capture needs administrator rights. Open PowerShell as administrator and run the command again."
	case errors.Is(err, ErrBusy):
		res.State, res.Say = StateBusy, "Another capture is running on this PC. Wait for it to end (at most 5 minutes) and run the command again."
	case errors.Is(err, ErrUnsupported):
		res.State, res.Say = StateUnsupported, "Captures run on 64-bit Windows only."
	default:
		var r *ReasonError
		res.State, res.Reason = StateFailed, reasonWord(err)
		res.Say = failedSay(res.Reason, errors.As(err, &r) && r.MayRemain)
	}
	return res
}

// ReasonError is a failure with a one-word reason that is safe to save and show. The wrapped error is for the console only.
type ReasonError struct {
	Word string
	Err  error
	// MayRemain is true when a session or a recording may still be running.
	MayRemain bool
}

func (e *ReasonError) Error() string { return e.Word + ": " + e.Err.Error() }
func (e *ReasonError) Unwrap() error { return e.Err }

func reasonWord(err error) string {
	var r *ReasonError
	if errors.As(err, &r) && wordPattern.MatchString(r.Word) {
		return r.Word
	}
	return "other"
}

var whyWords = map[string]string{
	WhyLostEvents:    "Windows dropped events",
	WhyUnknownLayout: "some events had a layout this version does not read",
	WhyMalformed:     "some events were cut short",
	WhyStoppedEarly:  "it was stopped before its time",
	WhyProgramCap:    "there were more programs than a result holds",
	WhyScanCap:       "there were more scans than the report lists",
	WhyScansUnread:   "the list of scans could not be read, so there are no totals by scan type",
	WhyRowsCut:       "a list had more than 50 rows and shows only the most costly ones",
	WhyLossUnknown:   "Windows did not say whether it dropped events",
	WhyReaderCut:     "the last events were not read in time",
	WhyDurationUnit:  "this Defender version gave durations with no known unit, so they are left out",
	WhyPassive:       "Defender runs in passive mode, so another antivirus product is the active one and its cost is not in this result",
	WhyRealtimeOff:   "Defender's real-time protection is off",
}

func sayWhy(why []string) string {
	out := ""
	for i, w := range why {
		if i > 0 {
			out += "; "
		}
		if s, ok := whyWords[w]; ok {
			out += s
		} else {
			out += w
		}
	}
	return out
}
