package correlate

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// dbLogTrouble says in words what a Redis or MongoDB log reading counted that stops or stalls work. Warnings, errors and slow
// operations are left out: a healthy server logs them too.
func dbLogTrouble(g *blackbox.DBLogGroup) (say string, n int) {
	var out []string
	for _, k := range []struct {
		n    int
		what string
	}{{g.Fatal, "fatal error"}, {g.OutOfMem, "out of memory line"}, {g.SaveFailed, "failed save"}, {g.Restarts, "restart"}, {g.Elections, "election"}, {g.SlowDisk, "slow disk line"}} {
		if k.n > 0 {
			word := k.what
			if k.n > 1 {
				word += "s"
			}
			out = append(out, fmt.Sprintf("%d %s", k.n, word))
			n += k.n
		}
	}
	return strings.Join(out, ", "), n
}

// dbLogs names trouble the Redis or MongoDB log itself reported. Counts only: the recorder keeps no line.
func (c *ctx) dbLogs() Suspect {
	s := Suspect{ID: "dbLogs", Title: "The Redis or MongoDB log reported trouble", Collections: []string{}}
	var times []time.Time
	behind := false
	for _, x := range c.in.Samples {
		for _, l := range []struct {
			name, collection string
			g                *blackbox.DBLogGroup
		}{{"Redis", "redisLog", x.RedisLog}, {"MongoDB", "mongoLog", x.MongoLog}} {
			if l.g == nil {
				continue
			}
			if !slices.Contains(s.Collections, l.collection) {
				s.Collections = append(s.Collections, l.collection)
			}
			times = append(times, x.T.UTC())
			if !c.inIncident(x.T) {
				continue
			}
			behind = behind || l.g.Behind
			if say, n := dbLogTrouble(l.g); n > 0 {
				s.Evidence = append(s.Evidence, Evidence{T: x.T.UTC(), Collection: l.collection, Key: l.name, Say: "The " + l.name + " log counted " + say + ".", Weight: float64(n)})
				s.Key = l.name
			}
		}
	}
	times = slices.CompactFunc(times, time.Time.Equal)
	read := covered(times, c.in.Incident, holeGroup) && !behind
	unread, reason := "The Redis or MongoDB log was not read through the whole window.", ReasonPartial
	if inWindow(times, c.in.Incident) == 0 {
		unread, reason = "No Redis or MongoDB log was read in the incident window: the server may not have either, or the reading is switched off.", ReasonNotRecorded
	}
	return decide(s, read,
		"The Redis or MongoDB log counted a fatal error, running out of memory, a failed save, a restart, an election or a slow disk in the incident window.",
		"The logs that were found were read through the whole incident window and counted none of that.", unread, reason)
}
