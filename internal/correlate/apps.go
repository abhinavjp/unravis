package correlate

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"api-audit-explorer/internal/blackbox"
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
	holeDeadlocks   = 15 * time.Minute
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
		s.Evidence = append(s.Evidence, Evidence{T: x.T, Collection: "blocking", Key: key, Say: say})
	}
	if s.Key != "" {
		sort.SliceStable(s.Evidence, func(i, j int) bool { return s.Evidence[i].T.Before(s.Evidence[j].T) })
		links := c.queryLinks(s.Key)
		// The links must survive the evidence cap.
		if keep := MaxEvidence - len(links); len(s.Evidence) > keep {
			s.Evidence = s.Evidence[:keep]
		}
		s.Evidence = append(s.Evidence, links...)
	}
	return decide(s, covered(c.sqlSampled("blocking"), c.in.Incident, holeSQL),
		"Sessions waited behind others for 5 seconds or more. The key, when there is one, is the fingerprint of the head blocker's query.",
		"The blocking chain was read through the whole incident window and no session waited 5 seconds or more.",
		"The blocking chain was not read through the whole window. It needs the SQL collector with the Everything profile.")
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
	return decide(s, covered(c.sqlSampled("qhash"), c.in.Incident, holeSQL),
		"A query that already had a plan got a new one in the incident window.",
		"The query statistics were read through the whole incident window and no plan change was seen.",
		"The query statistics were not read through the whole window. They need the SQL collector.")
}

// queryCPU sums each query's processor time in a window, per minute of the window.
func (c *ctx) queryCPU(w investigate.Window) map[string]float64 {
	out := map[string]float64{}
	mins := w.End.Sub(w.Start).Minutes()
	if mins <= 0 {
		return out
	}
	for _, x := range c.in.SQL {
		if x.Kind == "qhash" && w.Contains(x.T.UTC()) {
			for _, q := range x.QHashes {
				out[q.Hash] += float64(q.CPUUs) / mins
			}
		}
	}
	return out
}

func (c *ctx) sqlQueryCost() Suspect {
	s := Suspect{ID: "sqlQueryCost", Title: "One query used much more processor time", Collections: []string{"qhash"}}
	through := covered(c.sqlSampled("qhash"), c.in.Incident, holeSQL)
	inc := c.queryCPU(c.in.Incident)
	refRead := c.in.Reference.Valid() && covered(c.sqlSampled("qhash"), c.in.Reference, holeSQL)
	ref := c.queryCPU(c.in.Reference)
	best, top, heavy := "", 0.0, false
	for hash, v := range inc {
		if v < queryCPUPerMin {
			continue
		}
		heavy = true
		if refRead && v >= queryRise*ref[hash] && (v > top || (v == top && hash < best)) {
			best, top = hash, v
		}
	}
	if best != "" {
		s.Key = best
		for _, x := range c.in.SQL {
			if x.Kind != "qhash" || !c.inIncident(x.T) {
				continue
			}
			for _, q := range x.QHashes {
				if q.Hash == best && q.CPUUs > 0 {
					s.Evidence = append(s.Evidence, Evidence{T: x.T, Collection: "qhash", Key: best, Say: fmt.Sprintf("Used %s of processor in %d executions since the reading before.", seconds(q.CPUUs), q.Execs)})
					break
				}
			}
		}
	}
	unread := "The query statistics were not read through the whole window. They need the SQL collector."
	if through && heavy && !refRead {
		unread = "A query used a lot of processor time, but the comparison window was not read, so a rise cannot be told."
	}
	return decide(s, through && (!heavy || refRead),
		"A query used at least twice the processor time per minute it used in the comparison window.",
		"No query both used much processor time and rose against the comparison window.",
		unread)
}

// sqlLines returns the ERRORLOG lines of the incident and whether the log group covered the window.
func (c *ctx) sqlLines() (lines []blackbox.SQLLogEvent, through bool) {
	var times []time.Time
	for _, x := range c.in.Samples {
		if x.SQLLog == nil {
			continue
		}
		times = append(times, x.T.UTC())
		for _, e := range x.SQLLog.Errors {
			if c.inIncident(e.T) {
				lines = append(lines, e)
			}
		}
	}
	return lines, covered(times, c.in.Incident, holeGroup)
}

const sqlLogUnread = "The SQL error log lines were not read through the whole window. The recorder writes them only when the log has something new, so no line is not proof."

func (c *ctx) sqlDeadlock() Suspect {
	s := Suspect{ID: "sqlDeadlock", Title: "SQL Server deadlocks", Collections: []string{"deadlocks", "sqlLog"}}
	seen := map[time.Time]bool{}
	for _, x := range c.in.SQL {
		for _, h := range x.Health {
			t := h.T.UTC()
			if h.Kind == "deadlock" && c.inIncident(t) && !seen[t] {
				seen[t] = true
				s.Evidence = append(s.Evidence, Evidence{T: t, Collection: "deadlocks", Say: "SQL Server ended a deadlock."})
			}
		}
	}
	lines, _ := c.sqlLines()
	for _, e := range lines {
		if e.Number == 1205 {
			s.Key = "1205"
			s.Evidence = append(s.Evidence, Evidence{T: e.T.UTC(), Collection: "sqlLog", Key: "1205", Say: fmt.Sprintf("Error 1205 was written %d times.", e.Count)})
		}
	}
	return decide(s, covered(c.sqlSampled("deadlocks"), c.in.Incident, holeDeadlocks),
		"Deadlocks happened in the incident window.",
		"The deadlock events were read through the whole incident window and there were none.",
		"The deadlock events were not read through the whole window. They need the SQL collector.")
}

func (c *ctx) sqlLogin() Suspect {
	s := Suspect{ID: "sqlLogin", Title: "Many failed sign-ins to SQL Server", Collections: []string{"sqlLog"}}
	lines, through := c.sqlLines()
	var total uint32
	var found []Evidence
	for _, e := range lines {
		if e.Kind == "error" && e.Number == 18456 {
			total += e.Count
			found = append(found, Evidence{T: e.T.UTC(), Collection: "sqlLog", Key: "18456", Say: fmt.Sprintf("Error 18456 (sign-in failed, state %d) was written %d times.", e.State, e.Count)})
		}
	}
	if total >= loginStormCount {
		s.Key, s.Evidence = "18456", found
	}
	return decide(s, through,
		"Sign-ins to SQL Server failed many times in the incident window.",
		"The SQL error log was read through the whole incident window and sign-ins did not fail in numbers.",
		sqlLogUnread)
}

func (c *ctx) sqlErrors() Suspect {
	s := Suspect{ID: "sqlErrors", Title: "SQL Server logged serious errors or slow disk requests", Collections: []string{"sqlLog"}}
	lines, through := c.sqlLines()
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
		s.Evidence = append(s.Evidence, Evidence{T: e.T.UTC(), Collection: "sqlLog", Key: key, Say: say})
	}
	return decide(s, through,
		"The SQL error log holds a serious error or a slow disk warning in the incident window.",
		"The SQL error log was read through the whole incident window and holds no serious error or slow disk warning.",
		sqlLogUnread)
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
		s.Evidence = append(s.Evidence, Evidence{T: r.T.UTC(), Collection: s.Collections[0], Key: r.Key, Say: fmt.Sprintf(say, seconds(uint64(max(r.Ms, 0))*1000))})
	}
}

func (c *ctx) redis() Suspect {
	s := Suspect{ID: "redis", Title: "Redis was slow", Collections: []string{"redis"}}
	c.rowEvidence(&s, "redisSlow", redisSlowMs, "A Redis command took %s.")
	c.rowEvidence(&s, "redisLatency", redisSlowMs, "Redis noted a delay of up to %s.")
	read := c.sampled(func(x blackbox.Sample) bool { return x.Redis != nil && x.Redis.State == blackbox.RedisOK })
	return decide(s, covered(read, c.in.Incident, holeGroup),
		"Redis recorded slow commands or delays in the incident window. The key is the command or delay that took longest.",
		"Redis was read through the whole incident window and recorded no slow command or delay of 0.1 seconds or more.",
		"Redis was not read through the whole window (absent, not reachable, or not set up in the recorder).")
}

func (c *ctx) mongo() Suspect {
	s := Suspect{ID: "mongo", Title: "MongoDB operations ran long", Collections: []string{"mongoOps"}}
	c.rowEvidence(&s, "mongoOp", mongoSlowMs, "A MongoDB operation had been running for %s.")
	read := c.sampled(func(x blackbox.Sample) bool { return x.MongoOps != nil && x.MongoOps.State == blackbox.MongoOK })
	return decide(s, covered(read, c.in.Incident, holeGroup),
		"MongoDB operations ran for 5 seconds or more in the incident window. The key is the kind of the longest one.",
		"The running MongoDB operations were read through the whole incident window and none ran 5 seconds or more.",
		"The running MongoDB operations were not read through the whole window.")
}
