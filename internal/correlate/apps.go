package correlate

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	"api-audit-explorer/internal/investigate"
)

// Marks of the SQL Server, Redis and MongoDB suspects.
const (
	blockedWaitMs   = 5000
	queryCPUPerMin  = 6_000_000.0 // microseconds of processor per minute: a tenth of one core
	queryRise       = 2.0
	loginStormCount = 10
	severeSeverity  = 17
	redisSlowMs     = 100
	mongoSlowMs     = 5000
)

func seconds(us uint64) string { return fmt.Sprintf("%.1f s", float64(us)/1e6) }

// queryLinks is what the query statistics say about one query fingerprint in the incident: its longest execution and a plan change.
func (c *ctx) queryLinks(hash string) []Evidence {
	var longest *Evidence
	var max uint64
	var out []Evidence
	changed := false
	for _, x := range c.in.SQL {
		if x.Kind != "qhash" || !c.inIncident(x.T) {
			continue
		}
		for _, q := range x.QHashes {
			if q.Hash != hash {
				continue
			}
			if q.MaxElapsedUs > max {
				max = q.MaxElapsedUs
				longest = &Evidence{T: x.T, Collection: "qhash", Key: hash, Say: "The same query's longest single execution on record took " + seconds(max) + "."}
			}
			if q.PlanChange && !changed {
				changed = true
				out = append(out, Evidence{T: x.T, Collection: "qhash", Key: hash, Say: "The same query got a new execution plan."})
			}
		}
	}
	if longest != nil {
		out = append(out, *longest)
	}
	return out
}

// objectOf is the evidence that says which procedure or function the statement with this fingerprint belongs to, from the newest
// reading that knows it. at is the time of a reading the suspect already stands on, so that a name adds no moment of its own. The
// name was written by the monitored server.
func (c *ctx) objectOf(hash string, at time.Time) []Evidence {
	for i := len(c.in.Objects) - 1; i >= 0; i-- {
		for _, o := range c.in.Objects[i].Objects {
			if o.Hash == hash && o.Name != "" {
				return []Evidence{{T: at, Collection: "qhash", Key: hash, Say: "The same query belongs to " + o.Name + ".", HostSay: true, Pin: true}}
			}
		}
	}
	return nil
}

func (c *ctx) sqlBlocking() Suspect {
	s := Suspect{ID: "sqlBlocking", Title: "SQL Server sessions blocked one another", Collections: []string{"blocking", "qhash"}}
	var worst uint64
	for _, x := range c.in.SQL {
		if x.Kind != "blocking" || !c.inIncident(x.T) {
			continue
		}
		var top uint64
		var say, key string
		heads := map[uint32]string{}
		for _, r := range x.Blocking {
			if r.Depth == 1 && r.BlockerQHash != nil {
				heads[r.Head] = *r.BlockerQHash
			}
		}
		for _, r := range x.Blocking {
			if r.WaitMs < blockedWaitMs || r.WaitMs < top {
				continue
			}
			top, key = r.WaitMs, heads[r.Head]
			if r.Cycle {
				say = fmt.Sprintf("Session %d had waited %s in a loop of sessions blocking each other.", r.SPID, seconds(r.WaitMs*1000))
			} else {
				say = fmt.Sprintf("Session %d had waited %s behind session %d at the head of the chain.", r.SPID, seconds(r.WaitMs*1000), r.Head)
			}
		}
		if top == 0 {
			continue
		}
		if top > worst && key != "" {
			worst, s.Key = top, key
		}
		s.Evidence = append(s.Evidence, Evidence{T: x.T, Collection: "blocking", Key: key, Say: say, Weight: float64(top)})
	}
	if s.Key != "" {
		// The links must survive the evidence cap.
		for _, l := range c.queryLinks(s.Key) {
			l.Pin = true
			s.Evidence = append(s.Evidence, l)
		}
		for _, e := range s.Evidence {
			if e.Collection == "blocking" && e.Key == s.Key {
				s.Evidence = append(s.Evidence, c.objectOf(s.Key, e.T)...)
				break
			}
		}
	}
	return decide(s, c.sqlThrough("blocking"),
		"Sessions waited behind others for 5 seconds or more. The key, when there is one, is the fingerprint of the head blocker's query.",
		"The blocking chain was read through the whole incident window and no session waited 5 seconds or more.",
		"The blocking chain was not read through the whole window. It needs the SQL collector with the Everything profile."+coverageHint, c.sqlReason("blocking"))
}

func (c *ctx) sqlPlanChange() Suspect {
	s := Suspect{ID: "sqlPlanChange", Title: "A query got a new execution plan", Collections: []string{"qhash"}}
	seen := map[string]bool{}
	for _, x := range c.in.SQL {
		if x.Kind != "qhash" || !c.inIncident(x.T) {
			continue
		}
		for _, q := range x.QHashes {
			if !q.PlanChange || seen[q.Hash] {
				continue
			}
			seen[q.Hash] = true
			if s.Key == "" {
				s.Key = q.Hash
			}
			s.Evidence = append(s.Evidence, Evidence{T: x.T, Collection: "qhash", Key: q.Hash, Say: fmt.Sprintf("A new plan appeared for this query, which has %d plans cached.", q.Plans)})
		}
	}
	if s.Key != "" {
		for _, e := range s.Evidence {
			if e.Key == s.Key {
				s.Evidence = append(s.Evidence, c.objectOf(s.Key, e.T)...)
				break
			}
		}
	}
	return decide(s, c.sqlThrough("qhash"),
		"A query that already had a plan got a new one in the incident window.",
		"The query statistics were read through the whole incident window and no plan change was seen.",
		"The query statistics were not read through the whole window. They need the SQL collector."+coverageHint, c.sqlReason("qhash"))
}

// sqlReason is the reason code of a SQL kind that was not read through the incident window.
func (c *ctx) sqlReason(kind string) string {
	n := 0
	for _, list := range [][]blackbox.SQLSample{c.in.SQL, c.in.SQLAfter} {
		for _, x := range list {
			if x.Kind == kind && !x.T.Before(c.in.Incident.Start) && !x.T.After(c.in.Incident.End) {
				n++
			}
		}
	}
	return unreadReason(n)
}

// queryInterval is one query's processor time in one reading of the query statistics, as a rate over the time that reading covers.
type queryInterval struct {
	t      time.Time
	perMin float64
	q      bbsql.QHash
}

// queryRates turns each query-statistics reading in w into rates. A reading holds what each query used since the reading before, so
// its figures are divided by the time since that reading; the first reading of a window that does not follow another one closely
// (the comparison window can lie days before the incident) is divided by the usual time between readings.
func (c *ctx) queryRates(w investigate.Window) map[string][]queryInterval {
	var times []time.Time
	for _, x := range c.in.SQL {
		if x.Kind == "qhash" {
			times = append(times, x.T.UTC())
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	var gaps []float64
	for i := 1; i < len(times); i++ {
		if g := times[i].Sub(times[i-1]); g > 0 && g <= holeSQL {
			gaps = append(gaps, g.Minutes())
		}
	}
	usual, ok := median(gaps)
	if !ok {
		usual = 1
	}
	out := map[string][]queryInterval{}
	for _, x := range c.in.SQL {
		t := x.T.UTC()
		if x.Kind != "qhash" || !w.Contains(t) {
			continue
		}
		mins := usual
		if i := sort.Search(len(times), func(i int) bool { return !times[i].Before(t) }); i > 0 {
			// A longer gap inside the window is a hole in the readings: the figures then cover the hole, so they are spread over it.
			if g := t.Sub(times[i-1]); g > 0 && (g <= holeSQL || w.Contains(times[i-1])) {
				mins = g.Minutes()
			}
		}
		for _, q := range x.QHashes {
			out[q.Hash] = append(out[q.Hash], queryInterval{t: x.T, perMin: float64(q.CPUUs) / mins, q: q})
		}
	}
	return out
}

func worst(list []queryInterval) float64 {
	top := 0.0
	for _, i := range list {
		top = math.Max(top, i.perMin)
	}
	return top
}

// sqlQueryCost judges each query by its worst reading, never by its average over the window: an average falls as the window grows,
// so a query named over one hour would be ruled out over a day. The worst reading of the incident window is set against the worst
// reading of the comparison window, so a query that is as heavy every day at this time is not named, and the answer for one spike is
// the same whatever the length of the window around it.
func (c *ctx) sqlQueryCost() Suspect {
	s := Suspect{ID: "sqlQueryCost", Title: "One query used much more processor time", Collections: []string{"qhash"}}
	through := c.sqlThrough("qhash")
	refRead := c.in.Reference.Valid() && covered(c.sqlSampled("qhash"), c.in.Reference, holeSQL)
	inc, ref := c.queryRates(c.in.Incident), c.queryRates(c.in.Reference)
	best, top, heavy := "", 0.0, false
	for hash, list := range inc {
		v := worst(list)
		if v < queryCPUPerMin {
			continue
		}
		heavy = true
		if refRead && v >= queryRise*worst(ref[hash]) && (v > top || (v == top && hash < best)) {
			best, top = hash, v
		}
	}
	if best != "" {
		s.Key = best
		mark := math.Max(queryCPUPerMin, queryRise*worst(ref[best]))
		for _, i := range inc[best] {
			if i.perMin >= mark {
				s.Evidence = append(s.Evidence, Evidence{T: i.t, Collection: "qhash", Key: best, Weight: i.perMin,
					Say: fmt.Sprintf("Used %s of processor in %d executions since the reading before.", seconds(i.q.CPUUs), i.q.Execs)})
			}
		}
		if len(s.Evidence) > 0 {
			s.Evidence = append(s.Evidence, c.objectOf(best, s.Evidence[0].T)...)
		}
	}
	unread, reason := "The query statistics were not read through the whole window. They need the SQL collector."+coverageHint, c.sqlReason("qhash")
	if through && heavy && !refRead {
		unread, reason = "A query used a lot of processor time, but the comparison window was not read, so a rise cannot be told.", ReasonNoComparison
	}
	return decide(s, through && (!heavy || refRead),
		"In at least one reading a query used a tenth of a processor or more, and at least twice its busiest reading of the comparison window.",
		"No query both used much processor time in any reading and rose against the comparison window.",
		unread, reason)
}

// sqlLines returns the ERRORLOG lines of the incident, whether the log was read through it and, when it was not, the reason code. Only a group that holds lines
// shows the error log was being read; a group that says it was cut, lost lines or could not open a file is not a whole read.
func (c *ctx) sqlLines() (lines []blackbox.SQLLogEvent, through bool, reason string) {
	var times []time.Time
	for _, x := range c.in.Samples {
		if x.SQLLog == nil {
			continue
		}
		if len(x.SQLLog.Errors) > 0 {
			times = append(times, x.T.UTC())
		}
		for _, e := range x.SQLLog.Errors {
			if c.inIncident(e.T) {
				lines = append(lines, e)
			}
		}
	}
	partial := c.flagged(FactsTail, func(x blackbox.Sample) bool {
		return x.SQLLog != nil && (x.SQLLog.Truncated || x.SQLLog.Unreadable > 0 || x.SQLLog.Lost > 0)
	})
	reason = unreadReason(inWindow(times, c.in.Incident))
	if reason == ReasonNotRecorded {
		reason = c.sqlLogSilent(partial)
	}
	return lines, covered(times, c.in.Incident, holeGroup) && !partial, reason
}

// sqlLogSilent is why the incident window holds no error log line. "No new line" is said only when something shows the log was being
// read: the recorder's settings, or an error log block elsewhere in what was read.
func (c *ctx) sqlLogSilent(partial bool) string {
	switch {
	case c.off("sqlLog"):
		return ReasonDisabled
	case c.absent("sqlLog") || c.incidentHas(func(x blackbox.Sample) bool { return x.SQLLog != nil && x.SQLLog.Unreadable > 0 }):
		return ReasonLogMissing
	case partial:
		return ReasonPartial
	case c.incidentHas(func(blackbox.Sample) bool { return true }) &&
		(c.in.Config != nil || slices.ContainsFunc(c.in.Samples, func(x blackbox.Sample) bool { return x.SQLLog != nil })):
		return ReasonNoNewLines
	}
	return ReasonNotRecorded
}

// sqlLogSay is the sentence for an error log that was not read through.
func sqlLogSay(reason string) string {
	switch reason {
	case ReasonDisabled:
		return "The recorder is running with the SQL Server error log switched off."
	case ReasonLogMissing:
		return "The SQL Server error log was not found or could not be opened in the incident window."
	case ReasonNoNewLines:
		return "The SQL Server error log had no new line in the incident window. That is not proof that nothing happened."
	}
	return sqlLogUnread
}

// sqlHealth returns the system_health events of the incident that the recorder read from the files on disk.
func (c *ctx) sqlHealth(kinds ...string) []blackbox.SQLHealthEvent {
	var out []blackbox.SQLHealthEvent
	for _, x := range c.in.Samples {
		if x.SQLLog == nil {
			continue
		}
		for _, h := range x.SQLLog.Health {
			if c.inIncident(h.T) && slices.Contains(kinds, h.Kind) {
				out = append(out, h)
			}
		}
	}
	return out
}

const sqlLogUnread = "The SQL error log lines were not read through the whole window. The recorder writes them only when the log has something new, so no line is not proof."

// deadlocksThrough says the hourly deadlock reader ran from the incident start to a reading after its end, with none cut short.
func (c *ctx) deadlocksThrough() bool {
	var times []time.Time
	for _, list := range [][]blackbox.SQLSample{c.in.SQL, c.in.SQLAfter} {
		for _, s := range list {
			if s.Kind == "deadlocks" && !s.Truncated {
				times = append(times, s.T.UTC())
			}
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	for _, t := range times {
		if !t.Before(c.in.Incident.End) {
			return t.Sub(c.in.Incident.End) <= holeDeadlocks && covered(times, investigate.Window{Start: c.in.Incident.Start, End: t}, holeDeadlocks) &&
				!c.sqlCut("deadlocks", c.in.Incident.Start, t)
		}
	}
	return false
}

func (c *ctx) sqlDeadlock() Suspect {
	s := Suspect{ID: "sqlDeadlock", Title: "SQL Server deadlocks", Collections: []string{"deadlocks", "sqlLog"}}
	seen := map[time.Time]bool{}
	add := func(t time.Time, collection string) {
		if t = t.UTC(); c.inIncident(t) && !seen[t] {
			seen[t] = true
			s.Evidence = append(s.Evidence, Evidence{T: t, Collection: collection, Say: "SQL Server ended a deadlock."})
		}
	}
	for _, list := range [][]blackbox.SQLSample{c.in.SQL, c.in.SQLAfter} {
		for _, x := range list {
			for _, h := range x.Health {
				if h.Kind == "deadlock" {
					add(h.T, "deadlocks")
				}
			}
		}
	}
	for _, h := range c.sqlHealth(blackbox.SQLHealthDeadlock) {
		add(h.T, "sqlLog")
	}
	lines, _, _ := c.sqlLines()
	for _, e := range lines {
		if e.Number == 1205 {
			s.Key = "1205"
			s.Evidence = append(s.Evidence, Evidence{T: e.T.UTC(), Collection: "sqlLog", Key: "1205", Say: fmt.Sprintf("Error 1205 was written %d times.", e.Count)})
		}
	}
	return decide(s, c.deadlocksThrough(),
		"Deadlocks happened in the incident window.",
		"The deadlock events were read from the start of the incident window to after its end and there were none.",
		"The deadlock events were not read up to a reading after the incident window. They are read once an hour and need the SQL collector."+coverageHint, c.sqlReason("deadlocks"))
}

func (c *ctx) sqlLogin() Suspect {
	s := Suspect{ID: "sqlLogin", Title: "Many failed sign-ins to SQL Server", Collections: []string{"sqlLog"}}
	lines, through, reason := c.sqlLines()
	var total uint32
	var found []Evidence
	for _, e := range lines {
		if e.Kind == "error" && e.Number == 18456 {
			total += e.Count
			found = append(found, Evidence{T: e.T.UTC(), Collection: "sqlLog", Key: "18456", Say: fmt.Sprintf("Error 18456 (sign-in failed, state %d) was written %d times.", e.State, e.Count), Weight: float64(e.Count)})
		}
	}
	if total >= loginStormCount {
		s.Key, s.Evidence = "18456", found
	}
	return decide(s, through,
		"Sign-ins to SQL Server failed many times in the incident window.",
		"The SQL error log was read through the whole incident window and sign-ins did not fail in numbers.",
		sqlLogSay(reason), reason)
}

// healthWords says each system_health event kind in plain words.
var healthWords = map[string]string{blackbox.SQLHealthNonYield: "a task that did not give up the processor", blackbox.SQLHealthSlowIO: "slow disk requests", blackbox.SQLHealthError: "a serious error"}

func (c *ctx) sqlErrors() Suspect {
	s := Suspect{ID: "sqlErrors", Title: "SQL Server logged serious errors or slow disk requests", Collections: []string{"sqlLog"}}
	lines, through, reason := c.sqlLines()
	for _, e := range lines {
		slow := e.Kind == "slowio"
		if !slow && (e.Kind != "error" || e.Severity < severeSeverity) {
			continue
		}
		key, say := strconv.FormatUint(uint64(e.Number), 10), fmt.Sprintf("Error %d, severity %d, was written %d times.", e.Number, e.Severity, e.Count)
		if slow {
			key, say = "slowio", fmt.Sprintf("SQL Server said %d disk requests took longer than %d seconds.", e.Count, e.Seconds)
		}
		s.Key = key
		s.Evidence = append(s.Evidence, Evidence{T: e.T.UTC(), Collection: "sqlLog", Key: key, Say: say, Weight: float64(e.Count)})
	}
	for _, h := range c.sqlHealth(blackbox.SQLHealthNonYield, blackbox.SQLHealthSlowIO, blackbox.SQLHealthError) {
		s.Key = h.Kind
		s.Evidence = append(s.Evidence, Evidence{T: h.T.UTC(), Collection: "sqlLog", Key: h.Kind, Say: fmt.Sprintf("SQL Server's own health record noted %s %d times.", healthWords[h.Kind], h.Count), Weight: float64(h.Count)})
	}
	if through && c.flagged(FactsTail, func(x blackbox.Sample) bool { return x.SQLLog != nil && x.SQLLog.HealthUnavailable }) {
		through, reason = false, ReasonPartial
	}
	return decide(s, through,
		"The SQL error log holds a serious error or a slow disk warning in the incident window.",
		"The SQL error log was read through the whole incident window and holds no serious error or slow disk warning.",
		sqlLogSay(reason), reason)
}

func (c *ctx) rowEvidence(s *Suspect, kind string, minMs int64, say string) {
	var worst int64
	for _, r := range c.in.Rows {
		if r.Kind != kind || r.Ms < minMs || !c.inIncident(r.T) {
			continue
		}
		if r.Ms > worst {
			worst, s.Key = r.Ms, r.Key
		}
		s.Evidence = append(s.Evidence, Evidence{T: r.T.UTC(), Collection: s.Collections[0], Key: r.Key, Say: fmt.Sprintf(say, seconds(uint64(max(r.Ms, 0))*1000)), Weight: float64(r.Ms)})
	}
}

func (c *ctx) redis() Suspect {
	s := Suspect{ID: "redis", Title: "Redis was slow", Collections: []string{"redis"}}
	c.rowEvidence(&s, "redisSlow", redisSlowMs, "A Redis command took %s.")
	c.rowEvidence(&s, "redisLatency", redisSlowMs, "Redis noted a delay of up to %s.")
	unread, reason := c.serverUnread(coverage.TypeRedis, "Redis")
	if unread == "" {
		reason = ReasonInconclusive
		unread = "No slow command or delay was recorded, which is not proof: the recording does not say that both of those reads ran (the delay read is off unless set up)."
	}
	// The recording does not say which slow-command and delay reads ran (the delay read is off unless set up, and a reading
	// without them looks the same), so quiet is never proven.
	return decide(s, false,
		"Redis recorded slow commands or delays in the incident window. The key is the command or delay that took longest.", "", unread, reason)
}

func (c *ctx) mongo() Suspect {
	s := Suspect{ID: "mongo", Title: "MongoDB operations ran long", Collections: []string{"mongoOps"}}
	c.rowEvidence(&s, "mongoOp", mongoSlowMs, "A MongoDB operation had been running for %s.")
	unread, reason := c.serverUnread(coverage.TypeMongo, "MongoDB")
	if unread == "" {
		reason = ReasonInconclusive
		unread = "No long operation was recorded, which is not proof: the running-operations read can be off or refused, and the recording does not say that it ran."
	}
	return decide(s, false,
		"MongoDB operations ran for 5 seconds or more in the incident window. The key is the kind of the longest one.", "", unread, reason)
}
