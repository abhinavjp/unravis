package investigate

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// The host lane: what a Blackbox recording says about the host in the two
// windows, and the gap rule (decision A35) applied to it. The engine stays pure:
// the server reads the recording and hands over HostInput, a plain list of
// samples. Nothing here reads a file, a share or a port.

// Host lane rules. They are local to this lane; the audit's own limits are in
// Thresholds.
const (
	// hostLateIntervals is the recorder's own rule for a gap: more than this many
	// intervals between two samples (blackbox.LateIntervals).
	hostLateIntervals = 3
	// hostDefaultInterval is used when the Blackbox did not say.
	hostDefaultInterval = 15
	// hostCPUHigh is the whole-machine CPU percent a minute must reach to count as
	// busy on its own; hostCPURise is how far above the reference median a minute
	// must be to count as busy against the reference.
	hostCPUHigh = 85.0
	hostCPURise = 25.0
	// hostCPUFlat is the percent every incident minute must stay under for the host
	// CPU to count as flat.
	hostCPUFlat = 60.0
	// hostOnsetRun is how many consecutive busy minutes make an onset.
	hostOnsetRun = 3
	// hostMinCoverage is the share of the incident window's minutes that must hold
	// a CPU reading before the lane reads at all.
	hostMinCoverage = 0.5

	// Disk latency marks for D9 (FETCHABILITY-AUDIT 6c), local to this lane.
	hostDiskSlowMs  = 15.0
	hostDiskRiseMs  = 5.0
	hostDiskRisePct = 0.3

	// hostCorePegged is the busiest single processor's percent (diskCpu maxCorePct) a minute must reach, while the machine
	// total stays under hostCPUFlat, to count as one core pegged under a low total (review R-08, H1).
	hostCorePegged = 95.0
)

// Event-log evidence for the host lanes (review R-08). The recorder writes a count per (provider, event id); only a count
// inside the incident window lights a lane. The events group is omitted when nothing was logged, so no count is never
// read as "clear": these lanes are Yes or left unanswered, never No.
const (
	hostProvWAS = "Microsoft-Windows-WAS"
	hostProvTCP = "Tcpip"
	hostProvDNS = "Microsoft-Windows-DNS-Client"
)

// hostWASIDs are the WAS events that mean a pool recycled, a worker failed or a pool stopped (H3): 5002 rapid-fail
// protection, 5011 worker ping failure, 5013 worker shutdown time limit, 5074 recycle, 5186 idle shutdown.
var hostWASIDs = map[uint32]bool{5002: true, 5011: true, 5013: true, 5074: true, 5186: true}

// HostProc is one process row of a sample: its name and its CPU share.
type HostProc struct {
	Name   string
	CPUPct *float64
}

// HostEvent is one event-log count of a recording: the provider (the name from the recorder's fixed table; "" when the
// line has no provider name), its fixed code, the event id, how often it was logged and when (the latest time).
type HostEvent struct {
	Provider string
	Code     uint8
	ID       uint32
	Count    float64
	T        time.Time
	// StorageDriver is true when the provider is a storage driver in the recorder's table, or a source the table does not
	// list (on System only event 129 is read from any source, so an unlisted 129 is usually a storage driver).
	StorageDriver bool
}

// HostSample is one Blackbox sample, reduced to what the lane reads. A value the
// recorder could not read is nil and is never treated as zero.
type HostSample struct {
	T   time.Time
	CPU *float64
	// DiskMs is the average ms per disk transfer; nil when not recorded.
	DiskMs *float64
	Procs  []HostProc
	// MaxCorePct is the busiest single processor's percent (diskCpu maxCorePct); nil when not recorded.
	MaxCorePct *float64
	// Events are the event-log counts of the sample by (provider, event id); empty when none was logged or the events
	// group was not recorded (the two cannot be told apart, so no event is never "clear").
	Events []HostEvent
	// PoolRecycles is each app pool's total recycles since WAS started (http poolRecycles), only for pools with a reading.
	PoolRecycles map[string]float64
}

// HostInput is a Blackbox recording as the engine sees it.
type HostInput struct {
	// Name is the Blackbox name, shown in the sources list.
	Name            string
	IntervalSeconds int
	// First and Last are the recording's first and last sample (zero when unknown).
	First, Last time.Time
	Samples     []HostSample
}

// HostResult is what the host lane concludes.
type HostResult struct {
	// Lanes holds H1, and D9 and D10 when the recording is on the SQL Server machine.
	// H3 (app pool recycle or failure), H4 (port exhaustion, DNS timeouts) and H6
	// (storage resets) are Yes when the recording holds their evidence in the
	// incident window and are left out otherwise (cannot test, never No: an event
	// that was not logged leaves no line). H2 and H5 have no Blackbox evidence.
	Lanes map[string]Tri
	// Onset is when host CPU first stayed busy in the incident window (nil if never,
	// or not readable).
	Onset *time.Time
	// Gaps are the stretches without a sample inside the windows (A35).
	Gaps []Span
	// TopProcess names the busiest process over the busy minutes, when processes
	// were recorded.
	TopProcess string
	// Covered is the number of incident minutes that hold a CPU reading.
	Covered int
	Note    string
	// Unread is true when a recording was attached and read but gave no answer
	// for the host (H1 unknown). Step 9 then carries Note as the reason.
	Unread bool
}

// HostGaps finds the gaps of a recording inside one window. A gap is a stretch of
// more than three intervals without a sample, including the stretch between the
// window's edge and the nearest sample (a recording that began late, or ended
// early, leaves the rest of the window without data). Missing minutes are never
// counted as zero. A gap of GapWarnMinutes or fewer is "short" (warns); a longer
// one is "long" (those minutes cannot be tested).
func HostGaps(h HostInput, w Window, label string, warnMinutes int) []Span {
	if !w.Valid() {
		return nil
	}
	interval := h.IntervalSeconds
	if interval <= 0 {
		interval = hostDefaultInterval
	}
	limit := time.Duration(hostLateIntervals*interval) * time.Second
	times := hostTimes(h.Samples)

	var out []Span
	add := func(from, to time.Time) {
		if from.Before(w.Start) {
			from = w.Start
		}
		if to.After(w.End) {
			to = w.End
		}
		d := to.Sub(from)
		if d <= limit {
			return
		}
		kind := "long"
		if d <= time.Duration(warnMinutes)*time.Minute {
			kind = "short"
		}
		out = append(out, Span{
			Window: label, Start: from.UTC(), End: to.UTC(),
			Minutes: int((d + time.Minute - 1) / time.Minute), Kind: kind,
		})
	}

	// Nothing recorded at all: the whole window is one gap.
	if len(times) == 0 {
		add(w.Start, w.End)
		return out
	}
	// Edges. The sample before the window starts the stretch that opens it.
	i := sort.Search(len(times), func(i int) bool { return !times[i].Before(w.Start) })
	switch {
	case i == len(times):
		// Every sample is before the window.
		add(times[len(times)-1], w.End)
		return out
	case i == 0:
		add(w.Start, times[0])
	default:
		add(times[i-1], times[i])
	}
	// Between samples inside the window.
	for k := i; k+1 < len(times) && times[k].Before(w.End); k++ {
		add(times[k], times[k+1])
	}
	// The stretch that closes the window.
	j := sort.Search(len(times), func(j int) bool { return !times[j].Before(w.End) })
	if j == len(times) {
		add(times[len(times)-1], w.End)
	}
	return out
}

func hostTimes(ss []HostSample) []time.Time {
	ts := make([]time.Time, 0, len(ss))
	for _, s := range ss {
		if !s.T.IsZero() {
			ts = append(ts, s.T.UTC())
		}
	}
	sort.Slice(ts, func(i, j int) bool { return ts[i].Before(ts[j]) })
	out := ts[:0]
	for i, t := range ts {
		if i == 0 || !t.Equal(ts[i-1]) {
			out = append(out, t)
		}
	}
	return out
}

type minuteStat struct {
	sum   float64
	n     int
	procs map[string]float64
	// coreSum and coreN average the busiest-core readings of the minute (coreN 0: none recorded).
	coreSum float64
	coreN   int
}

// hostMinutes averages the CPU readings of each minute. A minute with no reading
// is absent from the map, never zero.
func hostMinutes(ss []HostSample, w Window) map[time.Time]*minuteStat {
	out := map[time.Time]*minuteStat{}
	for _, s := range ss {
		if s.CPU == nil || !w.Contains(s.T.UTC()) {
			continue
		}
		m := minuteOf(s.T)
		st := out[m]
		if st == nil {
			st = &minuteStat{procs: map[string]float64{}}
			out[m] = st
		}
		st.sum += *s.CPU
		st.n++
		if c := s.MaxCorePct; c != nil && !math.IsNaN(*c) && !math.IsInf(*c, 0) && *c >= 0 {
			st.coreSum += *c
			st.coreN++
		}
		for _, p := range s.Procs {
			if p.CPUPct != nil && p.Name != "" {
				st.procs[p.Name] += *p.CPUPct
			}
		}
	}
	return out
}

func (m *minuteStat) mean() float64 { return m.sum / float64(m.n) }

// pegged is true when the minute's busiest core reached hostCorePegged while the machine total stayed under hostCPUFlat.
func (m *minuteStat) pegged() bool {
	return m.coreN > 0 && m.coreSum/float64(m.coreN) >= hostCorePegged && m.mean() < hostCPUFlat
}

func medianOf(v []float64) (float64, bool) {
	if len(v) == 0 {
		return 0, false
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	if len(s)%2 == 1 {
		return s[len(s)/2], true
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2, true
}

// HostLane reads a recording against the two windows of in. H1 (host CPU
// contention) is Yes when host CPU stayed busy for a run of minutes in the
// incident window, No when every incident minute was well under the busy mark
// and no long gap hides a minute, and Unknown otherwise. A window the recording
// does not cover well enough reads Unknown: unknown is never "did not move".
func HostLane(in Input, h HostInput) HostResult {
	res := hostCPULane(in, h)
	// The event-log lanes do not depend on CPU coverage: a storage reset in the window is evidence even when the CPU
	// readings are too few to read H1.
	hostEventLanes(&res, in.Incident, h.Samples)
	return res
}

// hostCPULane is H1, the gaps, and D9 and D10 on the SQL Server machine.
func hostCPULane(in Input, h HostInput) HostResult {
	res := HostResult{Lanes: map[string]Tri{}}
	warn := Current().GapWarnMinutes
	res.Gaps = append(res.Gaps, HostGaps(h, in.Reference, "reference", warn)...)
	res.Gaps = append(res.Gaps, HostGaps(h, in.Incident, "incident", warn)...)
	sort.SliceStable(res.Gaps, func(i, j int) bool { return res.Gaps[i].Start.Before(res.Gaps[j].Start) })

	if !in.Incident.Valid() {
		res.Lanes["H1"] = Unknown
		return res
	}
	inc := hostMinutes(h.Samples, in.Incident)
	res.Covered = len(inc)
	total := in.Incident.minutes()
	if total == 0 || float64(len(inc))/float64(total) < hostMinCoverage {
		res.Lanes["H1"] = Unknown
		res.Note = fmt.Sprintf("The recording covers %d of %d minutes of the incident window, which is too few to read the host. Pick an incident window the Blackbox was recording, or let it record longer.", len(inc), total)
		return res
	}

	base, haveBase := 0.0, false
	baseNote := ""
	if in.Reference.Valid() {
		ref := hostMinutes(h.Samples, in.Reference)
		var means []float64
		for _, st := range ref {
			means = append(means, st.mean())
		}
		if len(means) >= hostOnsetRun {
			base, haveBase = medianOf(means)
		} else {
			baseNote = referenceNote(h, in.Reference, len(means))
		}
	}
	busy := func(v float64) bool { return v >= hostCPUHigh || (haveBase && v >= base+hostCPURise) }

	// Walk the incident minutes in order. A missing minute breaks a run: it is not
	// a quiet minute, so it neither extends nor ends the count as zero.
	minutes := make([]time.Time, 0, len(inc))
	for m := range inc {
		minutes = append(minutes, m)
	}
	sort.Slice(minutes, func(i, j int) bool { return minutes[i].Before(minutes[j]) })
	var onset, coreOnset *time.Time
	run, coreRun, peggedMinutes := 0, 0, 0
	maxMean, maxCore := 0.0, 0.0
	for k, m := range minutes {
		v := inc[m].mean()
		if v > maxMean {
			maxMean = v
		}
		if k > 0 && m.Sub(minutes[k-1]) > time.Minute {
			run, coreRun = 0, 0
		}
		if busy(v) {
			run++
			if run == hostOnsetRun && onset == nil {
				t := minutes[k-hostOnsetRun+1]
				onset = &t
			}
		} else {
			run = 0
		}
		// One core pegged under a low total (R-08): a run of such minutes is contention the machine total hides.
		if inc[m].pegged() {
			peggedMinutes++
			if c := inc[m].coreSum / float64(inc[m].coreN); c > maxCore {
				maxCore = c
			}
			coreRun++
			if coreRun == hostOnsetRun && coreOnset == nil {
				t := minutes[k-hostOnsetRun+1]
				coreOnset = &t
			}
		} else {
			coreRun = 0
		}
	}
	longInIncident := false
	for _, g := range res.Gaps {
		if g.Window == "incident" && g.Kind == "long" {
			longInIncident = true
		}
	}
	switch {
	case onset != nil:
		res.Lanes["H1"] = Yes
		res.Onset = onset
		res.TopProcess = topProcess(inc, minutes, func(m time.Time) bool { return busy(inc[m].mean()) })
		res.Note = "Host CPU stayed busy from " + fmtT(*onset) + "."
		if res.TopProcess != "" {
			res.Note += " The busiest process was " + res.TopProcess + "."
		}
	case coreOnset != nil:
		// Unknown, not Yes: one busy core under a low total is often an ordinary single-threaded job (a backup, a scan), so it
		// rules out "the host was idle" without proving contention (fresh review of R-08).
		res.Lanes["H1"] = Unknown
		res.TopProcess = topProcess(inc, minutes, func(m time.Time) bool { return inc[m].pegged() })
		res.Note = fmt.Sprintf("One processor stayed at about %.0f%% from %s while the machine total stayed under %.0f%%: a single-threaded program, or interrupts landing on one core, so the host cannot be read as idle.", maxCore, fmtT(*coreOnset), hostCPUFlat)
		if res.TopProcess != "" {
			res.Note += " The busiest process was " + res.TopProcess + "."
		}
	case peggedMinutes > 0:
		res.Lanes["H1"] = Unknown
		res.Note = fmt.Sprintf("One processor reached about %.0f%% in %d incident minute(s) under a low machine total, too few in a row to call contention, so the host cannot be read as flat.", maxCore, peggedMinutes)
	case maxMean < hostCPUFlat && !longInIncident:
		res.Lanes["H1"] = No
		res.Note = fmt.Sprintf("Host CPU stayed under %.0f%% in every minute that was recorded.", hostCPUFlat)
	default:
		res.Lanes["H1"] = Unknown
		if longInIncident {
			res.Note = "A long gap in the recording hides minutes of the incident window, so the host cannot be read as flat."
		} else {
			res.Note = "Host CPU was neither clearly busy nor clearly flat."
		}
	}
	if baseNote != "" {
		res.Note += " " + baseNote
	}
	if onSQLHost(h.Samples, in.Incident) {
		hostSQLLanes(&res, in, h, total)
	}
	return res
}

// hostEventLanes lights H3, H4 and H6 from the recording's own evidence in the incident window (review R-08): WAS
// recycle and failure events or a rise in a pool's recycle total (H3), Tcpip port exhaustion or DNS lookup timeouts (H4),
// and storage resets, event 129 from a storage driver (H6). A lane with no evidence is left out: unknown, never No.
func hostEventLanes(res *HostResult, w Window, ss []HostSample) {
	if !w.Valid() {
		return
	}
	type tally struct {
		n    float64
		what string
	}
	var h3, h4, h6 tally
	unlisted := 0.0 // storage resets whose source the recorder does not list (an inference, said in the note)
	for _, s := range ss {
		for _, e := range s.Events {
			at := e.T.UTC()
			if at.IsZero() {
				at = s.T.UTC()
			}
			if !w.Contains(at) || !(e.Count > 0) {
				continue
			}
			switch {
			case e.ID == 129 && e.StorageDriver:
				h6.n += e.Count
				if e.Provider == "" {
					unlisted += e.Count
				}
			case e.Provider == hostProvWAS && hostWASIDs[e.ID]:
				h3.n += e.Count
			case e.Provider == hostProvTCP && (e.ID == 4227 || e.ID == 4231), e.Provider == hostProvDNS && e.ID == 1014:
				h4.n += e.Count
			}
		}
	}
	recycles := poolRecycleRise(ss, w)
	// H3 is grey in Release 1 (decision A26, catalog.go): this lane shows the evidence, but evaluateOne keeps the verdict grey.
	if h3.n > 0 || recycles > 0 {
		res.Lanes["H3"] = Yes
		switch {
		case h3.n > 0 && recycles > 0:
			h3.what = fmt.Sprintf("Application pools recycled or failed in the incident window: %.0f WAS event(s) and %.0f recycle(s) counted by WAS.", h3.n, recycles)
		case h3.n > 0:
			h3.what = fmt.Sprintf("Application pools recycled or failed in the incident window: %.0f WAS event(s) (recycle, rapid-fail, ping or shutdown).", h3.n)
		default:
			h3.what = fmt.Sprintf("Application pools recycled in the incident window: %.0f recycle(s) counted by WAS.", recycles)
		}
	}
	if h4.n > 0 {
		res.Lanes["H4"] = Yes
		h4.what = fmt.Sprintf("Windows logged %.0f port-exhaustion or DNS-timeout event(s) in the incident window.", h4.n)
	}
	if h6.n > 0 {
		res.Lanes["H6"] = Yes
		h6.what = fmt.Sprintf("A storage driver reset a disk %.0f time(s) in the incident window (event 129): disk reads and writes stalled.", h6.n)
		if unlisted > 0 {
			h6.what += fmt.Sprintf(" %.0f of them came from a source the recorder does not list, read as a storage driver.", unlisted)
		}
	}
	for _, t := range []tally{h3, h4, h6} {
		if t.what != "" {
			res.Note = strings.TrimSpace(res.Note + " " + t.what)
		}
	}
}

// poolRecycleRise is how many recycles the pools' WAS totals rose by between consecutive readings whose later reading is in
// w. A total that falls (WAS restarted) is a new start, not a recycle count.
func poolRecycleRise(ss []HostSample, w Window) float64 {
	sorted := make([]HostSample, 0, len(ss))
	for _, s := range ss {
		if len(s.PoolRecycles) > 0 {
			sorted = append(sorted, s)
		}
	}
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].T.Before(sorted[j].T) })
	prev := map[string]float64{}
	rise := 0.0
	for _, s := range sorted {
		for pool, v := range s.PoolRecycles {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
				continue
			}
			if p, ok := prev[pool]; ok && v > p && w.Contains(s.T.UTC()) {
				rise += v - p
			}
			prev[pool] = v
		}
	}
	return rise
}

// referenceNote says why the reference window gave no baseline, so the reader
// knows the host was judged against the fixed marks only (never a silent
// fallback). It names the real cause: a window before the recording began, one
// after it ended (a window in the future reads this way), or too few readings.
func referenceNote(h HostInput, ref Window, minutes int) string {
	first, last := h.First, h.Last
	if ts := hostTimes(h.Samples); len(ts) > 0 {
		if first.IsZero() || ts[0].Before(first) {
			first = ts[0]
		}
		if last.IsZero() || ts[len(ts)-1].After(last) {
			last = ts[len(ts)-1]
		}
	}
	const tail = " The host is judged against the fixed busy mark only, not against a normal baseline."
	switch {
	case !last.IsZero() && !ref.Start.Before(last):
		return "The reference window is after the end of the recording (or has not happened yet), so there is no baseline." + tail
	case !first.IsZero() && !ref.End.After(first):
		return "The reference window is before the recording began, so there is no baseline." + tail
	}
	return fmt.Sprintf("The reference window holds only %d minute(s) with a reading, which is too few for a baseline.", minutes) + tail
}

// hostSQLLanes answers D9 and D10 for a recording made on the SQL Server machine.
// D9 is Yes when the incident mean disk latency is slow and rose against the
// reference (or there is no reference); with enough disk coverage anything else
// is No. A steady slow disk, for example 20 ms in both windows, therefore reads
// No: it did not start the slowdown. D10 follows H1 when sqlservr is the busiest
// process.
func hostSQLLanes(res *HostResult, in Input, h HostInput, total int) {
	if m, n, ok := diskMean(h.Samples, in.Incident); ok {
		r, _, rok := diskMean(h.Samples, in.Reference)
		rose := !rok || (m >= r*(1+hostDiskRisePct) && m-r >= hostDiskRiseMs)
		switch {
		case m >= hostDiskSlowMs && rose:
			res.Lanes["D9"] = Yes
		case total > 0 && float64(n)/float64(total) >= hostMinCoverage:
			res.Lanes["D9"] = No
		}
	}
	switch res.Lanes["H1"] {
	case Yes:
		if isSQLProc(res.TopProcess) {
			res.Lanes["D10"] = Yes
		}
	case No:
		res.Lanes["D10"] = No
	}
}

// onSQLHost is true when any incident sample lists a process named sqlservr.
func onSQLHost(ss []HostSample, w Window) bool {
	for _, s := range ss {
		if !w.Contains(s.T.UTC()) {
			continue
		}
		for _, p := range s.Procs {
			if isSQLProc(p.Name) {
				return true
			}
		}
	}
	return false
}

// isSQLProc folds case and drops ".exe": "SQLSERVR.EXE" → true.
func isSQLProc(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.TrimSuffix(n, ".exe")
	return n == "sqlservr"
}

// diskMean is the mean DiskMs of samples in w and the number of distinct
// minutes that hold a reading.
func diskMean(ss []HostSample, w Window) (mean float64, minutes int, ok bool) {
	var sum float64
	var n int
	seen := map[time.Time]bool{}
	for _, s := range ss {
		if s.DiskMs == nil || !w.Contains(s.T.UTC()) {
			continue
		}
		// A latency that is NaN, infinite or negative is not a reading; it must not read as a fast or slow disk.
		if v := *s.DiskMs; math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			continue
		}
		sum += *s.DiskMs
		n++
		seen[minuteOf(s.T)] = true
	}
	if n == 0 {
		return 0, 0, false
	}
	return sum / float64(n), len(seen), true
}

func topProcess(inc map[time.Time]*minuteStat, minutes []time.Time, busy func(time.Time) bool) string {
	total := map[string]float64{}
	for _, m := range minutes {
		if !busy(m) {
			continue
		}
		for name, v := range inc[m].procs {
			total[name] += v
		}
	}
	best, bestV := "", 0.0
	for name, v := range total {
		if v > bestV || (v == bestV && best != "" && name < best) {
			best, bestV = name, v
		}
	}
	return best
}

// ApplyHost reads the recording and puts the answer on in: H1 in Lanes, the host
// onset in LaneOnsets, the Blackbox in LaneSources and the gaps in LaneGaps.
func (in *Input) ApplyHost(h HostInput) HostResult {
	res := HostLane(*in, h)
	if in.Lanes == nil {
		in.Lanes = map[string]Tri{}
	}
	for id, v := range res.Lanes {
		if id != "H1" && (v == Unknown || in.Lanes[id] == Yes) {
			continue
		}
		in.Lanes[id] = v
	}
	if res.Onset != nil {
		if in.LaneOnsets == nil {
			in.LaneOnsets = map[string]time.Time{}
		}
		in.LaneOnsets["host"] = *res.Onset
	}
	name := h.Name
	if name == "" {
		name = "Blackbox"
	} else {
		name = "Blackbox " + name
	}
	in.LaneSources = append(in.LaneSources, name)
	if res.Lanes["H1"] == Unknown && res.Note != "" {
		res.Unread = true
		if in.LaneNotes == nil {
			in.LaneNotes = map[string]string{}
		}
		in.LaneNotes["host"] = res.Note
	}
	if len(res.Gaps) > 0 {
		if in.LaneGaps == nil {
			in.LaneGaps = map[string][]Span{}
		}
		in.LaneGaps["host"] = res.Gaps
	}
	return res
}

// laneGapStep applies the gap rule (A35) to a lane step. Any gap makes the step
// at most Partly ready. The minutes of a long gap cannot be tested and are listed
// on the step; they are never counted as zero.
func laneGapStep(st *Step, src string, gaps []Span) {
	if len(gaps) == 0 {
		return
	}
	short, long := 0, 0
	var longSpans []Span
	for _, g := range gaps {
		if g.Kind == "long" {
			long++
			longSpans = append(longSpans, g)
		} else {
			short++
		}
	}
	var note string
	switch {
	case long > 0 && short > 0:
		note = fmt.Sprintf("The %s data has %d long gap(s), which cannot be tested, and %d short gap(s), which are left out of the readings.", src, long, short)
	case long > 0:
		note = fmt.Sprintf("The %s data has %d long gap(s); those minutes cannot be tested and are never counted as zero.", src, long)
	default:
		note = fmt.Sprintf("The %s data has %d short gap(s); the minutes that exist are used and the missing ones are left out, never counted as zero.", src, short)
	}
	st.degrade(PartlyReady, note)
	st.UntestedSpans = append(st.UntestedSpans, longSpans...)
}
