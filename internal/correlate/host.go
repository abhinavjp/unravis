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
		return decide(s, false, "Processor time stayed busy in the incident window. The key is the busiest process over the busy minutes.", "", "")
	case investigate.No:
		return decide(s, everyMinute(c.sampled(func(x blackbox.Sample) bool { return x.CPU != nil && !x.HostSkipped() }), c.in.Incident), "",
			"Every minute of the incident window was well under the busy mark.",
			"The processor readings that exist were quiet, but some minutes of the incident window have none.")
	}
	why := c.host.Note
	if why == "" {
		why = "The processor readings are neither clearly busy nor clearly quiet in this window."
	}
	return decide(s, false, "", "", why)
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
func (c *ctx) spiky(value func(blackbox.Sample) (float64, bool), mark, quiet float64) (over []blackbox.Sample, loud int, through bool) {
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
	return over, loud, everyMinute(times, c.in.Incident)
}

func (c *ctx) hostMemory() Suspect {
	s := Suspect{ID: "hostMemory", Title: "The machine ran short of memory", Collections: []string{"host", "processes"}}
	value := func(x blackbox.Sample) (float64, bool) {
		if x.MemCommitPct == nil {
			return 0, false
		}
		return *x.MemCommitPct, true
	}
	over, loud, through := c.spiky(value, memHighPct, memQuietPct)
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
			s.Evidence = append(s.Evidence, Evidence{T: peak.T.UTC(), Collection: "host", Say: fmt.Sprintf("Highest committed memory: %.0f%%.", *peak.MemCommitPct)})
		}
	}
	return decide(s, through && loud == 0,
		"Committed memory came close to the limit. The key is the process whose private memory grew most in the incident window.",
		"Committed memory stayed well under the limit for the whole incident window.",
		"Committed memory was not read through the whole window, or was high without reaching the mark (this needs memCommitPct, which older recorders do not write).")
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

func (c *ctx) hostDisk() Suspect {
	s := Suspect{ID: "hostDisk", Title: "The disks answered slowly", Collections: []string{"host", "procIO"}}
	value := func(x blackbox.Sample) (float64, bool) {
		if x.DiskMs == nil {
			return 0, false
		}
		return *x.DiskMs, true
	}
	mark := c.mark(diskSlowMs, diskNetRise, value)
	over, loud, through := c.spiky(value, mark, diskQuietMs)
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
				s.Key, best = n, v
			}
		}
		for _, x := range over {
			s.Evidence = append(s.Evidence, Evidence{T: x.T.UTC(), Collection: "host", Key: s.Key, HostKey: true, Say: fmt.Sprintf("A disk transfer took %.0f ms on average.", *x.DiskMs)})
		}
	}
	return decide(s, through && loud == 0,
		"Disk transfers were slow several times in the incident window. The key, when there is one, is the watched program that moved the most bytes then.",
		"Disk transfers stayed quick for the whole incident window.",
		"Disk time was not read through the whole window, or was raised without reaching the mark.")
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
	over, loud, through := c.spiky(value, mark, netRetransmits)
	if len(over) >= repeatReadings {
		for _, x := range over {
			s.Evidence = append(s.Evidence, Evidence{T: x.T.UTC(), Collection: "tcp", Say: fmt.Sprintf("%.0f TCP segments were sent again per second.", *x.TCP.RetransmitsPerSec)})
		}
	}
	for _, e := range c.in.hostEvents() {
		if c.inIncident(e.T) && ((e.Provider == "Tcpip" && (e.ID == 4227 || e.ID == 4231)) || (e.Provider == "Microsoft-Windows-DNS-Client" && e.ID == 1014)) {
			s.Key = fmt.Sprintf("%s %d", e.Provider, e.ID)
			s.Evidence = append(s.Evidence, Evidence{T: e.T, Collection: "events", Key: s.Key, Say: "Windows logged that it ran short of ports, or that a name lookup timed out."})
		}
	}
	unread := "The TCP figures or the Windows event log were not read through the whole window, or the figures were raised without reaching the mark."
	if through && loud == 0 && !c.eventsSeen() {
		unread = "Few TCP segments were sent again." + eventsUnseen
	}
	return decide(s, through && loud == 0 && !c.eventsPartial() && c.eventsSeen(),
		"The network figures or the Windows event log show trouble in the incident window.",
		"Few segments were sent again for the whole incident window, and no port or name-lookup event was logged.",
		unread)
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
			s.Evidence = append(s.Evidence, Evidence{T: e.T, Collection: "events", Key: fmt.Sprintf("WAS %d", e.ID), Say: "Windows logged an application-pool recycle, failure or stop."})
		}
	}
	if s.Key == "" && len(s.Evidence) > 0 {
		s.Key = s.Evidence[0].Key
	}
	counted := covered(times, c.in.Incident, holeGroup)
	unread := "The application-pool counters were not read through the whole window (IIS may be absent, or the recorder is older)."
	if counted && !c.eventsSeen() {
		unread = "The pool counters did not go up." + eventsUnseen
	} else if counted {
		unread = "The pool counters did not go up, but the Windows event log was not read in full."
	}
	return decide(s, counted && !c.eventsPartial() && c.eventsSeen(),
		"An application pool recycled, lost a worker process or was stopped in the incident window.",
		"The pool counters were read through the whole incident window and none went up, and no pool event was logged.",
		unread)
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
		"The dump folders were not scanned in full through the window and just after it (the recorder writes nothing when it finds no dump file at all), so this cannot tell no dump from no scan.")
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
		if ch.T.Before(c.in.Incident.Start.Add(-FactsLead)) || ch.T.After(c.in.Incident.End.Add(FactsTail)) {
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
		"The facts are read once an hour: there is not a complete reading close on both sides of the incident window, or a question could not be answered.")
}
