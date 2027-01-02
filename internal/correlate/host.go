package correlate

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/investigate"
)

// Marks of the host suspects. The CPU marks are the host lane's own (internal/investigate).
const (
	memHighPct     = 90.0 // committed memory percent that names memory
	memQuietPct    = 85.0 // every reading under this rules it out
	diskSlowMs     = 25.0
	diskQuietMs    = 15.0
	netRetransmits = 10.0 // TCP segments sent again per second
	diskNetRise    = 2.0  // times the comparison median
	netRise        = 3.0
	// Web requests. A request queue is empty on a healthy server, so ten requests waiting in one pool's queue, reading after
	// reading, is a build-up; under five is quiet. Ten 503 answers in the window is more than a stray one, and the slowest twentieth
	// of the requests taking 5 seconds or more is slow by the recorder's own buckets (over 1 s, 5 s, 30 s); under 2 seconds is quiet.
	// Each mark also rises to twice the comparison window's level, like the disk mark, so a site that always runs so is not named.
	webQueueDepth  = 10.0
	webQueueQuiet  = 5.0
	webRefused     = 10.0
	webSlowP95Ms   = 5000.0
	webQuietP95Ms  = 2000.0
	webTimedFloor  = 20 // requests with a duration in one reading before its percentile counts
	webRise        = 2.0
	repeatReadings = 3 // readings over a mark before a spiky figure names a suspect
	dumpLead       = 15 * time.Minute
)

func (c *ctx) hostCPU() Suspect {
	s := Suspect{ID: "hostCpu", Title: "The machine ran out of processor time", Collections: []string{"host", "processes"}}
	switch c.host.Lanes["H1"] {
	case investigate.Yes:
		s.Key, s.HostKey = c.host.TopProcess, true
		var peak *blackbox.Sample
		for i := range c.in.Samples {
			x := &c.in.Samples[i]
			if x.CPU != nil && c.inIncident(x.T) && (peak == nil || *x.CPU > *peak.CPU) {
				peak = x
			}
		}
		if c.host.Onset != nil {
			s.Evidence = append(s.Evidence, Evidence{T: *c.host.Onset, Collection: "host", Key: s.Key, HostKey: true, Say: "Processor time became busy and stayed busy from here."})
		}
		if peak != nil {
			say := fmt.Sprintf("Highest processor reading: %.0f%% of the whole machine.", *peak.CPU)
			key := ""
			best := -1.0
			for _, p := range peak.Procs {
				if p.CPUPct != nil && *p.CPUPct > best {
					key, best = p.Name, *p.CPUPct
				}
			}
			if best >= 0 {
				say += fmt.Sprintf(" The busiest process then used %.0f%%.", best)
			}
			s.Evidence = append(s.Evidence, Evidence{T: peak.T.UTC(), Collection: "processes", Key: key, HostKey: true, Say: say})
		}
		return decide(s, false, "Processor time stayed busy in the incident window. The key is the busiest process over the busy minutes.", "", "", "")
	}
	times := c.sampled(func(x blackbox.Sample) bool { return x.CPU != nil && !x.HostSkipped() })
	through := everyMinute(times, c.in.Incident)
	if c.host.Lanes["H1"] == investigate.No {
		return decide(s, through, "",
			"Every minute of the incident window was well under the busy mark.",
			"The processor readings that exist were quiet, but some minutes of the incident window have none.", ReasonPartial)
	}
	why, reason := c.host.Note, ReasonInconclusive
	if why == "" {
		why = "The processor readings are neither clearly busy nor clearly quiet in this window."
	}
	if !through {
		reason = unreadReason(inWindow(times, c.in.Incident))
	}
	return decide(s, false, "", "", why, reason)
}

func median(v []float64) (float64, bool) {
	if len(v) == 0 {
		return 0, false
	}
	x := append([]float64(nil), v...)
	sort.Float64s(x)
	return (x[(len(x)-1)/2] + x[len(x)/2]) / 2, true
}

// mark is the level a reading must reach: the fixed floor, and rise times the comparison median when there is one.
func (c *ctx) mark(floor, rise float64, value func(blackbox.Sample) (float64, bool)) float64 {
	var ref []float64
	for _, s := range c.in.Samples {
		if v, ok := value(s); ok && c.in.Reference.Valid() && c.in.Reference.Contains(s.T.UTC()) {
			ref = append(ref, v)
		}
	}
	if m, ok := median(ref); ok {
		return math.Max(floor, rise*m)
	}
	return floor
}

// spiky reads one figure: the incident readings at or over mark, how many reached quiet, and whether it was read all the way through.
// reason is the code for a figure that is not ruled out: not recorded, read with holes, or read through and raised.
func (c *ctx) spiky(value func(blackbox.Sample) (float64, bool), mark, quiet float64) (over []blackbox.Sample, loud int, through bool, reason string) {
	var times []time.Time
	for _, s := range c.in.Samples {
		v, ok := value(s)
		if !ok {
			continue
		}
		times = append(times, s.T.UTC())
		if !c.inIncident(s.T) {
			continue
		}
		if v >= mark {
			over = append(over, s)
		}
		if v >= quiet {
			loud++
		}
	}
	through = everyMinute(times, c.in.Incident)
	reason = ReasonInconclusive
	if !through {
		reason = unreadReason(inWindow(times, c.in.Incident))
	}
	return over, loud, through, reason
}

func (c *ctx) hostMemory() Suspect {
	s := Suspect{ID: "hostMemory", Title: "The machine ran short of memory", Collections: []string{"host", "processes"}}
	value := func(x blackbox.Sample) (float64, bool) {
		if x.MemCommitPct == nil {
			return 0, false
		}
		return *x.MemCommitPct, true
	}
	over, loud, through, reason := c.spiky(value, memHighPct, memQuietPct)
	if len(over) > 0 {
		s.Key, s.HostKey = c.grewMost(), true
		first, peak := over[0], over[0]
		for _, x := range over {
			if *x.MemCommitPct > *peak.MemCommitPct {
				peak = x
			}
		}
		s.Evidence = append(s.Evidence, Evidence{T: first.T.UTC(), Collection: "host", Key: s.Key, HostKey: true, Say: fmt.Sprintf("Committed memory reached %.0f%% of what the machine can promise.", *first.MemCommitPct)})
		if peak.T != first.T {
			s.Evidence = append(s.Evidence, Evidence{T: peak.T.UTC(), Collection: "host", Say: fmt.Sprintf("Highest committed memory: %.0f%%.", *peak.MemCommitPct), Weight: *peak.MemCommitPct})
		}
	}
	if taken := c.ballooned(); len(taken) > 0 {
		s.Collections = append(s.Collections, taken[0].Collection)
		s.Evidence = append(s.Evidence, taken...)
	}
	return decide(s, through && loud == 0,
		"Committed memory came close to the limit, or the virtual machine host took memory back. The key, when there is one, is the process whose private memory grew most in the incident window.",
		"Committed memory stayed well under the limit for the whole incident window.",
		"Committed memory was not read through the whole window, or was high without reaching the mark (this needs memCommitPct, which older recorders do not write).", reason)
}

// grewMost names the process whose private bytes grew most between the first and last process reading of the incident.
func (c *ctx) grewMost() string {
	first, last := map[string]uint64{}, map[string]uint64{}
	for _, x := range c.in.Samples {
		if !c.inIncident(x.T) || len(x.Procs) == 0 {
			continue
		}
		now := map[string]uint64{}
		for _, p := range x.Procs {
			if p.Private != nil {
				now[p.Name] += *p.Private
			}
		}
		for n, v := range now {
			if _, ok := first[n]; !ok {
				first[n] = v
			}
			last[n] = v
		}
	}
	best, grew := "", uint64(0)
	for n, v := range last {
		if f := first[n]; v > f && (v-f > grew || (v-f == grew && n < best)) {
			best, grew = n, v-f
		}
	}
	return best
}

// diskStallIDs are the System-log events of the Windows disk driver that say a request to a disk stalled: it did not answer in
// time (9), the controller reported an error (11), the disk was not ready (15), a paging request failed (51), the device was reset
// (129) or a request timed out and was sent again (153). A reset is logged under the storage controller driver's own name, which
// the recorder marks (HostEvent.StorageDriver). Damage to a file system (Ntfs, volmgr, disk 7) is not a stall and is left out.
var diskStallIDs = map[uint32]bool{9: true, 11: true, 15: true, 51: true, 129: true, 153: true}

const diskProvider = "disk"

// diskStalls are the storage stall events Windows logged in the incident window, one reading for each source and event id: how
// often and when first.
func (c *ctx) diskStalls() []Evidence {
	type stall struct {
		source, meaning string
		id              uint32
		n               float64
		first           time.Time
	}
	var order []string
	found := map[string]*stall{}
	for _, e := range c.in.hostEvents() {
		stalled := e.ID == 129 && e.StorageDriver || e.Provider == diskProvider && diskStallIDs[e.ID]
		if !stalled || !c.inIncident(e.T) || !(e.Count > 0) {
			continue
		}
		source := e.Provider
		if source == "" {
			source = "storage driver" // a reset from a driver the recorder's table does not list
		}
		key := fmt.Sprintf("%s %d", source, e.ID)
		st := found[key]
		if st == nil {
			st = &stall{source: source, id: e.ID, first: e.T, meaning: blackbox.EventMeaning(e.Code, e.ID)}
			found[key] = st
			order = append(order, key)
		}
		st.n += e.Count
		if e.T.Before(st.first) {
			st.first = e.T
		}
	}
	var out []Evidence
	for _, key := range order {
		st := found[key]
		say := fmt.Sprintf("Windows logged event %d from %s %.0f time(s) in the incident window, first at %s UTC.", st.id, st.source, st.n, st.first.UTC().Format("15:04:05"))
		if st.meaning != "" {
			say += " It means: " + strings.ToLower(st.meaning[:1]) + st.meaning[1:] + "."
		}
		out = append(out, Evidence{T: st.first.UTC(), Collection: "events", Key: key, Say: say, Weight: st.n, Pin: true})
	}
	return out
}

func (c *ctx) hostDisk() Suspect {
	s := Suspect{ID: "hostDisk", Title: "The disks answered slowly", Collections: []string{"host", "procIO", "events"}}
	value := func(x blackbox.Sample) (float64, bool) {
		if x.DiskMs == nil {
			return 0, false
		}
		return *x.DiskMs, true
	}
	mark := c.mark(diskSlowMs, diskNetRise, value)
	over, loud, through, reason := c.spiky(value, mark, diskQuietMs)
	if len(over) >= repeatReadings {
		busy := map[string]float64{}
		for _, x := range over {
			if x.ProcIO == nil {
				continue
			}
			for _, t := range x.ProcIO.Targets {
				for _, v := range []*float64{t.IOReadBytesPerSec, t.IOWriteBytesPerSec} {
					if v != nil {
						busy[t.Target] += *v
					}
				}
			}
		}
		best := 0.0
		for n, v := range busy {
			if v > best || (v == best && v > 0 && n < s.Key) {
				s.Key, s.HostKey, best = n, true, v
			}
		}
		for _, x := range over {
			s.Evidence = append(s.Evidence, Evidence{T: x.T.UTC(), Collection: "host", Key: s.Key, HostKey: true, Say: fmt.Sprintf("A disk transfer took %.0f ms on average.", *x.DiskMs), Weight: *x.DiskMs})
		}
	}
	// A storage stall event names the disks by itself, as a pool event names the application pool and a dump file names a crash:
	// Windows logs one only after a request to a disk went unanswered for many seconds or the device was reset, and that is the
	// slowdown this suspect asks about. The transfer time is an average over the reading's interval and over every disk, so one
	// stalled device can leave it under the mark; quiet counters therefore never outweigh the event. Like the pool and network
	// suspects, the disks are ruled out only when the event log was read too: in full, and with at least one event on record.
	stalls := c.diskStalls()
	if s.Key == "" && len(stalls) > 0 {
		s.Key = stalls[0].Key
	}
	s.Evidence = append(s.Evidence, stalls...)
	unread := "Disk time was not read through the whole window, or was raised without reaching the mark."
	if quiet := through && loud == 0; quiet && !c.eventsSeen() {
		say, code := c.eventsUnread()
		unread, reason = "Disk transfers stayed quick."+say, code
	} else if quiet {
		unread, reason = "Disk transfers stayed quick, but the Windows event log was not read in full, so a storage stall event may be missing.", ReasonPartial
	}
	return decide(s, through && loud == 0 && !c.eventsPartial() && c.eventsSeen(),
		"Disk transfers were slow several times in the incident window, or Windows logged that a disk stalled or was reset. The key is the watched program that moved the most bytes then, or else the event.",
		"Disk transfers stayed quick for the whole incident window, and Windows logged no disk stall or reset.",
		unread, reason)
}

func (c *ctx) network() Suspect {
	s := Suspect{ID: "network", Title: "The network lost or resent data", Collections: []string{"tcp", "events"}}
	value := func(x blackbox.Sample) (float64, bool) {
		if x.TCP == nil || x.TCP.RetransmitsPerSec == nil {
			return 0, false
		}
		return *x.TCP.RetransmitsPerSec, true
	}
	mark := c.mark(netRetransmits, netRise, value)
	over, loud, through, reason := c.spiky(value, mark, netRetransmits)
	if len(over) >= repeatReadings {
		for _, x := range over {
			s.Evidence = append(s.Evidence, Evidence{T: x.T.UTC(), Collection: "tcp", Say: fmt.Sprintf("%.0f TCP segments were sent again per second.", *x.TCP.RetransmitsPerSec), Weight: *x.TCP.RetransmitsPerSec})
		}
	}
	for _, e := range c.in.hostEvents() {
		if c.inIncident(e.T) && ((e.Provider == "Tcpip" && (e.ID == 4227 || e.ID == 4231)) || (e.Provider == "Microsoft-Windows-DNS-Client" && e.ID == 1014)) {
			s.Key = fmt.Sprintf("%s %d", e.Provider, e.ID)
			s.Evidence = append(s.Evidence, Evidence{T: e.T, Collection: "events", Key: s.Key, Say: "Windows logged that it ran short of ports, or that a name lookup timed out.", Weight: e.Count})
		}
	}
	unread := "The TCP figures or the Windows event log were not read through the whole window, or the figures were raised without reaching the mark."
	if quiet := through && loud == 0; quiet && !c.eventsSeen() {
		say, code := c.eventsUnread()
		unread, reason = "Few TCP segments were sent again."+say, code
	} else if quiet {
		reason = ReasonPartial
	}
	return decide(s, through && loud == 0 && !c.eventsPartial() && c.eventsSeen(),
		"The network figures or the Windows event log show trouble in the incident window.",
		"Few segments were sent again for the whole incident window, and no port or name-lookup event was logged.",
		unread, reason)
}

func (in Input) hostEvents() []investigate.HostEvent {
	var out []investigate.HostEvent
	for _, s := range in.Host.Samples {
		out = append(out, s.Events...)
	}
	return out
}

// appPoolEvents are the WAS events that mean a worker failed or recycled or a pool was stopped (idle shutdown is normal and left out).
var appPoolEvents = map[uint32]bool{5002: true, 5011: true, 5013: true, 5074: true}

func (c *ctx) appPool() Suspect {
	s := Suspect{ID: "appPool", Title: "An application pool recycled or its worker failed", Collections: []string{"http", "events"}}
	type count struct {
		v float64
		t time.Time
	}
	recycles, failures := map[string]count{}, map[string]count{}
	var times []time.Time
	rose := func(m map[string]count, pool string, v *float64, t time.Time, say string) {
		if v == nil {
			return
		}
		// A step up across a hole in the readings may have happened at any time in the hole, so it is not named.
		if prev, ok := m[pool]; ok && *v > prev.v && t.Sub(prev.t) <= holeGroup && c.inIncident(t) {
			s.Key, s.HostKey = pool, true
			s.Evidence = append(s.Evidence, Evidence{T: t, Collection: "http", Key: pool, HostKey: true, Say: say})
		}
		m[pool] = count{*v, t}
	}
	for _, x := range c.in.Samples {
		if x.HTTP == nil || len(x.HTTP.Pools) == 0 {
			continue
		}
		whole := true
		for _, p := range x.HTTP.Pools {
			whole = whole && p.Pool != "" && p.Recycles != nil && p.WorkerFailures != nil
		}
		if whole {
			times = append(times, x.T.UTC())
		}
		for _, p := range x.HTTP.Pools {
			if p.Pool == "" {
				continue
			}
			key := strings.ToLower(p.Pool)
			rose(recycles, key, p.Recycles, x.T.UTC(), "The pool's count of recycles went up.")
			rose(failures, key, p.WorkerFailures, x.T.UTC(), "The pool's count of failed worker processes went up.")
		}
	}
	for _, e := range c.in.hostEvents() {
		if e.Provider == "Microsoft-Windows-WAS" && appPoolEvents[e.ID] && c.inIncident(e.T) {
			s.Evidence = append(s.Evidence, Evidence{T: e.T, Collection: "events", Key: fmt.Sprintf("WAS %d", e.ID), Say: "Windows logged an application-pool recycle, failure or stop.", Weight: e.Count})
		}
	}
	if s.Key == "" && len(s.Evidence) > 0 {
		s.Key = s.Evidence[0].Key
	}
	counted := covered(times, c.in.Incident, holeGroup)
	unread, reason := "The application-pool counters were not read through the whole window (IIS may be absent, or the recorder is older).", unreadReason(inWindow(times, c.in.Incident))
	if counted && !c.eventsSeen() {
		say, code := c.eventsUnread()
		unread, reason = "The pool counters did not go up."+say, code
	} else if counted {
		unread, reason = "The pool counters did not go up, but the Windows event log was not read in full.", ReasonPartial
	}
	return decide(s, counted && !c.eventsPartial() && c.eventsSeen(),
		"An application pool recycled, lost a worker process or was stopped in the incident window.",
		"The pool counters were read through the whole incident window and none went up, and no pool event was logged.",
		unread, reason)
}

func (c *ctx) crashDump() Suspect {
	s := Suspect{ID: "crashDump", Title: "A program crashed and left a memory dump", Collections: []string{"dumps"}}
	seen := map[string]bool{}
	var times []time.Time
	for _, x := range c.in.Samples {
		if x.Dumps == nil {
			continue
		}
		times = append(times, x.T.UTC())
		for _, d := range x.Dumps.Dumps {
			t := d.MTime.UTC()
			if seen[d.Name] || t.Before(c.in.Incident.Start.Add(-dumpLead)) || !t.Before(c.in.Incident.End) {
				continue
			}
			seen[d.Name] = true
			key := d.Target
			if key == "" {
				key = d.Name
			}
			s.Key, s.HostKey = key, true
			s.Evidence = append(s.Evidence, Evidence{T: t, Collection: "dumps", Key: key, HostKey: true, Say: "A memory dump file was written."})
		}
	}
	// A scan runs every five minutes, so one must also follow the incident; a capped or partly unreadable scan is not "no dump".
	scannedAfter := false
	for _, t := range times {
		scannedAfter = scannedAfter || (!t.Before(c.in.Incident.End) && !t.After(c.in.Incident.End.Add(holeGroup)))
	}
	partial := c.flagged(holeGroup, func(x blackbox.Sample) bool { return x.Dumps != nil && (x.Dumps.Truncated || x.Dumps.Unreadable > 0) })
	return decide(s, covered(times, c.in.Incident, holeGroup) && scannedAfter && !partial,
		"A memory dump was written in the incident window or just before it.",
		"The dump folders were read through the whole incident window and no new dump appeared.",
		"The dump folders were not scanned in full through the window and just after it (the recorder writes nothing when it finds no dump file at all), so this cannot tell no dump from no scan.",
		unreadReason(inWindow(times, investigate.Window{Start: c.in.Incident.Start, End: c.in.Incident.End.Add(holeGroup)})))
}

func (c *ctx) serverChange() Suspect {
	s := Suspect{ID: "serverChange", Title: "Something changed on the server", Collections: []string{"facts"}}
	// A reading is needed close before and close after the incident, none far apart between them, and each answered every question.
	lo, hi := c.in.Incident.Start.Add(-holeFacts), c.in.Incident.End.Add(holeFacts)
	before, after, unread := false, false, false
	var times []time.Time
	for _, x := range c.in.Samples {
		if x.Facts == nil || x.T.Before(lo) || x.T.After(hi) {
			continue
		}
		times = append(times, x.T.UTC())
		before = before || !x.T.After(c.in.Incident.Start)
		after = after || !x.T.Before(c.in.Incident.End)
		unread = unread || len(x.Facts.Unread) > 0
	}
	through := before && after && !unread && covered(times, investigate.Window{Start: lo, End: hi}, 2*holeFacts)
	for i := 1; i < len(times); i++ {
		through = through && times[i].Sub(times[i-1]) <= holeFacts
	}
	for _, ch := range blackbox.BuildFactsView(c.in.Samples).Changes {
		// A clock step repeats on virtual machines and has its own readings, and a restart read from the events is
		// not a change to the server (a new boot time between readings still is): neither names this suspect.
		if ch.What == "clock-step" || ch.What == "restart-requested" || ch.What == "restart-unexpected" || ch.T.Before(c.in.Incident.Start.Add(-FactsLead)) || ch.T.After(c.in.Incident.End.Add(FactsTail)) {
			continue
		}
		key := strings.TrimSpace(ch.What + " " + ch.Name)
		s.Key, s.HostKey = key, true
		say := "Seen changed at this hourly reading; it happened some time since the reading before."
		if ch.From != "" || ch.To != "" {
			say += fmt.Sprintf(" From %q to %q.", ch.From, ch.To)
		}
		s.Evidence = append(s.Evidence, Evidence{T: ch.T.UTC(), Collection: "facts", Key: key, HostKey: true, HostSay: true, Say: say})
	}
	return decide(s, through,
		"A restart, service, certificate, version or time-zone change was seen around the incident window. The facts are read once an hour, so the order against the slowdown is approximate.",
		"The server facts were read before and after the incident window and nothing changed.",
		"The facts are read once an hour: there is not a complete reading close on both sides of the incident window, or a question could not be answered.",
		unreadReason(len(times)))
}

// webQueue is the deepest request queue of one reading and the pool that has it.
func webQueue(x blackbox.Sample) (depth float64, pool string, ok bool) {
	if x.HTTP == nil {
		return 0, "", false
	}
	for _, q := range x.HTTP.Queues {
		if q.CurrentQueueSize != nil && (!ok || *q.CurrentQueueSize > depth) {
			depth, pool, ok = *q.CurrentQueueSize, q.Pool, true
		}
	}
	return depth, pool, ok
}

// webLogReading is what the IIS request logs say in one reading: the site with the most 503 answers and the site whose slowest twentieth
// took longest. counted is false when no site counted anything; whole is false when a site's log was not read in full or has no
// durations, so quiet cannot be said from it.
type webLogReading struct {
	refused, requests float64
	refusedSite       string
	p95               float64
	slowSite          string
	timed, counted    bool
	whole             bool
}

func webLog(x blackbox.Sample) webLogReading {
	r := webLogReading{whole: true}
	if x.IISLog == nil {
		return r
	}
	r.whole = !x.IISLog.ReadCapped && x.IISLog.Omitted == 0
	for _, site := range x.IISLog.Sites {
		name := site.SiteName
		if name == "" {
			name = site.Name
		}
		r.whole = r.whole && len(site.Flags) == 0 && site.Skipped == 0
		if site.IISLogCounts == nil {
			continue
		}
		r.counted = true
		r.requests += float64(site.Requests)
		if n := float64(site.Status503); n > r.refused || r.refusedSite == "" {
			r.refused, r.refusedSite = n, name
		}
		if t := site.IISLogTimes; t != nil && t.Timed >= webTimedFloor {
			if v := float64(t.P95Ms); !r.timed || v > r.p95 {
				r.p95, r.slowSite, r.timed = v, name, true
			}
		}
	}
	return r
}

// webRequests names a build-up of web requests from what IIS, HTTP.sys and the application counted: requests waiting in a pool's queue (the http group),
// and 503 answers and slow answers in the request logs (the iisLog group). Either group names it; it is ruled out only when both
// were read through the incident window and both were quiet.
func (c *ctx) webRequests() Suspect {
	s := Suspect{ID: "webRequests", Title: "Web requests queued up, were refused or were answered slowly", Collections: []string{"http", "iisLog"}}
	depth := func(x blackbox.Sample) (float64, bool) {
		v, _, ok := webQueue(x)
		return v, ok
	}
	slow := func(x blackbox.Sample) (float64, bool) {
		r := webLog(x)
		return r.p95, r.timed
	}
	queueMark, slowMark := c.mark(webQueueDepth, webRise, depth), c.mark(webSlowP95Ms, webRise, slow)
	var queueTimes, logTimes []time.Time
	var queued, slowed, refusedAt []Evidence
	queueLoud, slowLoud, logWhole := 0, 0, true
	refused, refRefused, deepest, deepPool := 0.0, 0.0, -1.0, ""
	for _, x := range c.in.Samples {
		t := x.T.UTC()
		if v, pool, ok := webQueue(x); ok {
			queueTimes = append(queueTimes, t)
			if c.inIncident(t) && v >= webQueueQuiet {
				queueLoud++
			}
			if c.inIncident(t) && v >= queueMark {
				if v > deepest {
					deepest, deepPool = v, pool
				}
				queued = append(queued, Evidence{T: t, Collection: "http", Key: pool, HostKey: true, Say: fmt.Sprintf("%.0f requests were waiting in the pool's queue.", v), Weight: v})
			}
		}
		r := webLog(x)
		if !r.counted {
			logWhole = logWhole && (r.whole || !c.inIncident(t))
			continue
		}
		logTimes = append(logTimes, t)
		if c.in.Reference.Valid() && c.in.Reference.Contains(t) {
			refRefused += r.refused
		}
		if !c.inIncident(t) {
			continue
		}
		logWhole = logWhole && r.whole
		if r.refused > 0 {
			refused += r.refused
			refusedAt = append(refusedAt, Evidence{T: t, Collection: "iisLog", Key: r.refusedSite, HostKey: true,
				Say: fmt.Sprintf("%.0f of %.0f requests since the reading before were answered 503 (service unavailable).", r.refused, r.requests), Weight: r.refused})
		}
		if r.timed && r.p95 >= webQuietP95Ms {
			slowLoud++
		}
		if r.timed && r.p95 >= slowMark {
			slowed = append(slowed, Evidence{T: t, Collection: "iisLog", Key: r.slowSite, HostKey: true,
				Say: fmt.Sprintf("The slowest twentieth of the site's requests took up to %.1f s or longer.", r.p95/1000), Weight: r.p95 / 1000})
		}
	}
	// One raised reading is a blip; a figure names the suspect when it repeats. The 503 answers are counted over the whole window.
	// The three figures have different units, so the highest reading of each is pinned: the cut list shows the peak of every one.
	add := func(list []Evidence) {
		top := 0
		for i := range list {
			if list[i].Weight > list[top].Weight {
				top = i
			}
		}
		if len(list) > 0 {
			list[top].Pin = true
		}
		s.Evidence = append(s.Evidence, list...)
	}
	if len(queued) >= repeatReadings {
		add(queued)
	}
	refusedMark := webRefused
	if c.in.Reference.Valid() && inWindow(logTimes, c.in.Reference) > 0 {
		scale := c.in.Incident.End.Sub(c.in.Incident.Start).Minutes() / c.in.Reference.End.Sub(c.in.Reference.Start).Minutes()
		refusedMark = math.Max(webRefused, webRise*refRefused*scale)
	}
	if refused >= refusedMark {
		add(refusedAt)
	}
	if len(slowed) >= repeatReadings {
		add(slowed)
	}
	if refusals := c.httpSysRefusals(); len(refusals) > 0 {
		// The verdict stands on the HTTP.sys log only where it holds refusals.
		s.Collections = append(s.Collections, refusals[0].Collection)
		add(refusals)
	}
	if app := c.appQueues(); len(app) > 0 {
		s.Collections = append(s.Collections, app[0].Collection)
		add(app)
	}
	if len(queued) >= repeatReadings {
		s.Key, s.HostKey = deepPool, true
	} else if len(s.Evidence) > 0 {
		s.Key, s.HostKey = s.Evidence[0].Key, true
	}
	queueRead, logRead := covered(queueTimes, c.in.Incident, holeGroup), covered(logTimes, c.in.Incident, holeGroup)
	queueSeen, logSeen := inWindow(queueTimes, c.in.Incident), inWindow(logTimes, c.in.Incident)
	unread, reason := "The request queues and the IIS request logs were both read through the window; a figure was raised without reaching its mark.", ReasonInconclusive
	switch {
	case queueSeen == 0 && logSeen == 0:
		unread, reason = "Neither the request queues nor the IIS request logs were recorded in the incident window: IIS may be absent, or the readings are switched off. Blackbox coverage says which.", ReasonNotRecorded
	case queueSeen == 0:
		unread, reason = "The request queues were not recorded in the incident window, so a build-up cannot be told from the request logs alone. Blackbox coverage says why.", ReasonNotRecorded
		if c.off("http") {
			unread, reason = "The recorder is running with the request queues switched off, so a build-up cannot be told from the request logs alone.", ReasonDisabled
		}
	case logSeen == 0:
		unread, reason = "The request queues stayed short, but the IIS request logs were not recorded in the incident window, so refused or slow requests cannot be told. Blackbox coverage says why.", ReasonNotRecorded
		switch {
		case c.off("iisLog"):
			unread, reason = "The request queues stayed short. The recorder is running with the IIS request logs switched off, so refused or slow requests cannot be told.", ReasonDisabled
		case c.absent("iisLog"):
			unread, reason = "The request queues stayed short, but no IIS request log was found on this server, so refused or slow requests cannot be told.", ReasonLogMissing
		}
	case !queueRead || !logRead:
		unread, reason = "The request queues or the IIS request logs were not read through the whole window.", ReasonPartial
	case !logWhole:
		unread, reason = "The IIS request logs were not read in full (a backlog, unreadable lines or no time-taken column), so slow or refused requests cannot be ruled out.", ReasonPartial
	}
	return decide(s, queueRead && logRead && logWhole && queueLoud == 0 && slowLoud == 0 && refused < webRefused,
		"IIS, HTTP.sys or the application itself counted requests waiting in a queue, refused or answered slowly in the incident window. The key is the pool with the deepest queue, or else the first thing counted.",
		"The request queues and the IIS request logs were read through the whole incident window: no queue built up, few requests were refused and answers stayed quick.",
		unread, reason)
}
