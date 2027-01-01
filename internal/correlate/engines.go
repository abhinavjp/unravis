package correlate

import (
	"fmt"
	"math"
	"slices"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// Marks of the suspects that read recorded figures no other suspect used (BL-1172): the .NET runtime, SQL Server's memory
// counters and the HTTP.sys error log.
const (
	gcPct            = 20.0 // percent of time a .NET process spent collecting garbage
	gcQuietPct       = 10.0
	grantsWaiting    = 1.0 // requests waiting for memory to run
	httpErrRefusedBy = "HTTP.sys"
)

// dotnetGC names a .NET process that spent much of its time collecting garbage.
func (c *ctx) dotnetGC() Suspect {
	s := Suspect{ID: "dotnetGC", Title: "A .NET application spent much of its time collecting garbage", Collections: []string{"clr"}}
	top := func(x blackbox.Sample) (float64, string, bool) {
		var v float64
		var key string
		ok := false
		if x.CLR != nil {
			for _, t := range x.CLR.Targets {
				if t.PctTimeInGC != nil && (!ok || *t.PctTimeInGC > v) {
					v, key, ok = *t.PctTimeInGC, t.Target, true
				}
			}
		}
		return v, key, ok
	}
	mark := c.mark(gcPct, 2, func(x blackbox.Sample) (float64, bool) { v, _, ok := top(x); return v, ok })
	var times []time.Time
	var hits []Evidence
	loud, worst := 0, 0.0
	for _, x := range c.in.Samples {
		v, key, ok := top(x)
		if !ok {
			continue
		}
		t := x.T.UTC()
		times = append(times, t)
		if !c.inIncident(t) {
			continue
		}
		if v >= gcQuietPct {
			loud++
		}
		if v >= mark {
			hits = append(hits, Evidence{T: t, Collection: "clr", Key: key, HostKey: true, Say: fmt.Sprintf("%.0f%% of its time went on garbage collection.", v), Weight: v})
			if v > worst {
				worst, s.Key, s.HostKey = v, key, true
			}
		}
	}
	if len(hits) >= repeatReadings {
		s.Evidence = hits
	}
	return c.figureVerdict(s, times, loud == 0, "clr",
		"The .NET runtime spent at least a fifth of its time, and twice the comparison window, collecting garbage in several readings. The key is the application pool or process.",
		"The .NET figures were read through the whole incident window and garbage collection stayed low.", "The .NET figures")
}

// sqlMemory names SQL Server requests that waited for memory.
func (c *ctx) sqlMemory() Suspect {
	s := Suspect{ID: "sqlMemory", Title: "SQL Server requests waited for memory", Collections: []string{"sqlHost"}}
	var times []time.Time
	var hits []Evidence
	loud, worst := 0, 0.0
	for _, x := range c.in.Samples {
		if x.SQLHost == nil {
			continue
		}
		t := x.T.UTC()
		for _, i := range x.SQLHost.Instances {
			if i.MemoryGrantsPending == nil {
				continue
			}
			times = append(times, t)
			v := *i.MemoryGrantsPending
			if !c.inIncident(t) || v < grantsWaiting {
				continue
			}
			loud++
			say := fmt.Sprintf("%.0f requests were waiting for memory.", math.Ceil(v))
			if i.PageLifeExpectancy != nil {
				say = fmt.Sprintf("%.0f requests were waiting for memory; data pages stayed in memory for %.0f s.", math.Ceil(v), *i.PageLifeExpectancy)
			}
			hits = append(hits, Evidence{T: t, Collection: "sqlHost", Key: i.Instance, HostKey: true, Say: say, Weight: v})
			if v > worst {
				worst, s.Key, s.HostKey = v, i.Instance, true
			}
		}
	}
	if len(hits) >= repeatReadings {
		s.Evidence = hits
	}
	return c.figureVerdict(s, slices.CompactFunc(times, time.Time.Equal), loud == 0, "sqlHost",
		"SQL Server counted requests waiting for memory in several readings of the incident window. The key is the instance.",
		"SQL Server's counters were read through the whole incident window and no request waited for memory.", "SQL Server's counters")
}

// figureVerdict decides a suspect that stands on one recorded figure: named with evidence, ruled out when the figure was read
// through the incident window and stayed quiet, and otherwise why it cannot be told.
func (c *ctx) figureVerdict(s Suspect, times []time.Time, quiet bool, group, named, ruled, what string) Suspect {
	read := covered(times, c.in.Incident, holeGroup)
	unread, reason := what+" were read, but a figure was raised without reaching its mark.", ReasonInconclusive
	switch {
	case inWindow(times, c.in.Incident) == 0 && c.off(group):
		unread, reason = what+" are switched off on the recorder.", ReasonDisabled
	case inWindow(times, c.in.Incident) == 0:
		unread, reason = what+" were not recorded in the incident window.", ReasonNotRecorded
	case !read:
		unread, reason = what+" were not read through the whole window.", ReasonPartial
	}
	return decide(s, read && quiet, named, ruled, unread, reason)
}

// httpSysRefusals are the readings in which HTTP.sys itself refused requests (503), which never reach the IIS request log: a full
// queue, a stopped application pool. Only the recorder's closed reason words are repeated.
func (c *ctx) httpSysRefusals() []Evidence {
	var out []Evidence
	var total int
	for _, x := range c.in.Samples {
		if x.HTTPErr == nil || x.HTTPErr.Status == 0 || !c.inIncident(x.T) {
			continue
		}
		pool, n := "", 0
		for p, v := range x.HTTPErr.Pools {
			if v > n || (v == n && p < pool) {
				pool, n = p, v
			}
		}
		total += x.HTTPErr.Status
		out = append(out, Evidence{T: x.T.UTC(), Collection: "httpErr", Key: pool, HostKey: true,
			Say: fmt.Sprintf("%s refused %d requests with 503 since the reading before; they never reached IIS.", httpErrRefusedBy, x.HTTPErr.Status), Weight: float64(x.HTTPErr.Status)})
	}
	if float64(total) < webRefused {
		return nil
	}
	return out
}
