package server

import (
	"math"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
)

// BL-1004 (R1b, decision D-2 as recommended): deadlock markers on the timeline from both sources, never counting one
// deadlock twice. The hourly file read (bb:deadlocks, Deep) gives the exact time of each deadlock: a "deadlock" marker.
// The host counter sqlHost.<instance>.deadlocksPerSec above 0 gives a softer "deadlock-seen" marker at the reading's time (exact
// only to the reading) that says roughly how many deadlocks it stands for (about: the rate times the reading's interval). File
// times of the same instance inside that interval are taken off that number, and the marker is left out only when they account
// for all of them (owner decision D-2 of 23 Dec 2026). Both are built from samples already recorded; nothing is collected here.

const (
	bbMarkDeadlock     = "deadlock"
	bbMarkDeadlockSeen = "deadlock-seen"
	// bbMaxDeadlockMarkers is how many deadlock markers of both kinds an answer carries, newest kept, so the recorder's own
	// notes keep room under the MCP marker cap of 100. deadlocksCut and deadlocksTotal say how many were left out.
	bbMaxDeadlockMarkers = 50
)

// bbDeadlockCounter collects, sample by sample, the host readings of the deadlock counter: how many there were, and each
// reading above 0 with the time of the previous reading of the same instance (the start of its interval).
type bbDeadlockCounter struct {
	readings int
	hot      []bbDeadlockReading
	prev     map[string]time.Time
	run      string // the recorder run of the previous sample: a new run starts the counter's baseline again
}

type bbDeadlockReading struct {
	from, t  time.Time
	instance string  // the counter's instance label (MSSQLSERVER for the default instance)
	rate     float64 // deadlocks per second over the reading's interval
}

// observe takes one host sample's SQL instances. A missing counter is not a reading.
func (c *bbDeadlockCounter) observe(t time.Time, run string, g *blackbox.SQLHostGroup) {
	if run != c.run {
		c.run, c.prev = run, nil // the rate after a restart covers only the new run's first interval
	}
	if g == nil {
		return
	}
	t = t.UTC()
	for _, in := range g.Instances {
		if in.DeadlocksPerSec == nil {
			continue
		}
		c.readings++
		if c.prev == nil {
			c.prev = map[string]time.Time{}
		}
		from, ok := c.prev[in.Instance]
		c.prev[in.Instance] = t
		if *in.DeadlocksPerSec > 0 {
			if !ok {
				from = time.Time{} // the first reading of the window: its interval is set from the cadence by marks
			}
			c.hot = append(c.hot, bbDeadlockReading{from: from, t: t, instance: in.Instance, rate: *in.DeadlocksPerSec})
		}
	}
}

// bbDeadlockResult is what the window's deadlock sources add up to.
type bbDeadlockResult struct {
	marks        []bbSeriesMarker
	state        string
	cut, total   int
	fileRead     bool
	counterTaken bool
}

// bbSQLFileInstance is the counter label of the instance whose deadlock file the SQL service reads (probe.instance, BL-811): the
// named instance, the default instance (MSSQLSERVER) when neither an instance nor a port is set, and "" (not known) for a port alone.
func bbSQLFileInstance(p blackbox.Probe) string {
	switch {
	case p.Instance != "":
		return p.Instance
	case p.Port != 0:
		return ""
	default:
		return "MSSQLSERVER"
	}
}

// bbDeadlockMarks builds the markers of the window, oldest first, at most bbMaxDeadlockMarkers. cadence is the recorder's
// reading interval: the interval of an instance's first reading in the window, whose previous reading is not in hand.
// fileInstance is the instance the file times come from (bbSQLFileInstance): a file time covers the counter of that instance
// only, and of every instance when it is not known ("").
func bbDeadlockMarks(in *bbSQLRead, c *bbDeadlockCounter, win bbWindow, cadence time.Duration, fileInstance string) bbDeadlockResult {
	var r bbDeadlockResult
	// Every distinct file time read (the addHealthSeries rule: the same instant read twice, or in two zones, is one deadlock).
	seen := map[time.Time]bool{}
	var times []time.Time
	if in != nil {
		for _, s := range in.Samples {
			if s.Kind != "deadlocks" && s.Kind != "health" {
				continue
			}
			r.fileRead = true // the hourly file read, or the legacy ring-buffer read: both give exact times
			for _, e := range s.Health {
				if e.Kind != bbsql.HealthDeadlock {
					continue
				}
				t := e.T.UTC()
				if !seen[t] {
					seen[t] = true
					times = append(times, t)
				}
			}
		}
	}
	sort.Slice(times, func(i, j int) bool { return times[i].Before(times[j]) })
	var marks []bbSeriesMarker
	for _, t := range times {
		if !t.Before(win.Start) && !t.After(win.End) {
			marks = append(marks, bbSeriesMarker{T: t, Kind: bbMarkDeadlock})
		}
	}
	if c != nil {
		r.counterTaken = c.readings > 0
		// One marker per reading time: two instances counted at the same reading add up.
		about := map[time.Time]int{}
		anyFrom := map[time.Time]time.Time{} // the earliest start of the readings at a time, for file times of an unknown instance
		var order []time.Time
		for _, h := range c.hot {
			if h.t.Before(win.Start) || h.t.After(win.End) {
				continue
			}
			// The rate covers the recorder's own last interval. A reading with no previous one in hand, after a gap (the recorder
			// was stopped, a reading is missing) or after the clock went back stands for one cadence, never the whole gap.
			from := h.from
			if from.IsZero() || !from.Before(h.t) || h.t.Sub(from) > 2*cadence {
				from = h.t.Add(-cadence)
			}
			n := bbDeadlocksInReading(h.rate, h.t.Sub(from))
			if n <= 0 {
				continue
			}
			// A file time in (from, t] of the same instance is one of those deadlocks, already marked exactly: it is taken off.
			// Another instance's counter is other deadlocks.
			if fileInstance != "" && strings.EqualFold(h.instance, fileInstance) {
				n -= bbTimesIn(times, from, h.t)
			}
			if _, ok := about[h.t]; !ok {
				order = append(order, h.t)
				anyFrom[h.t] = from
			} else if from.Before(anyFrom[h.t]) {
				anyFrom[h.t] = from
			}
			about[h.t] = min(about[h.t]+max(n, 0), bbMaxDeadlocksAbout)
		}
		// When the file's instance is not known, a file time may be any instance's: it is taken off the reading's total once.
		if fileInstance == "" {
			for _, t := range order {
				about[t] = max(about[t]-bbTimesIn(times, anyFrom[t], t), 0)
			}
		}
		for _, t := range order {
			if about[t] > 0 {
				marks = append(marks, bbSeriesMarker{T: t, Kind: bbMarkDeadlockSeen, About: about[t]})
			}
		}
	}
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].T.Before(marks[j].T) })
	r.total = len(marks)
	if r.total > bbMaxDeadlockMarkers {
		r.cut = r.total - bbMaxDeadlockMarkers
		marks = marks[r.cut:]
	}
	r.marks = marks
	switch {
	case r.total > 0:
		r.state = bbSQLStateRows
	case r.fileRead:
		r.state = bbSQLStateNone
	case r.counterTaken:
		r.state = bbSQLStateCounterOnly
	default:
		r.state = bbSQLStateNotRecord
	}
	return r
}

// bbDeadlocksInReading is roughly how many deadlocks a reading of the counter stands for: its rate (deadlocks per second over the
// reading's interval) times that interval, rounded, and at least 1 for a reading above 0.
func bbDeadlocksInReading(rate float64, interval time.Duration) int {
	if !(rate > 0) || math.IsInf(rate, 0) {
		return 0 // the rate comes from the recording: a NaN or an infinity is no reading
	}
	x := math.Round(rate * interval.Seconds())
	if x >= bbMaxDeadlocksAbout {
		return bbMaxDeadlocksAbout
	}
	return max(int(x), 1)
}

// bbMaxDeadlocksAbout bounds how many deadlocks one reading is said to stand for (the MCP door and the web use the same bound).
const bbMaxDeadlocksAbout = 1_000_000

// bbTimesIn counts the sorted times in (from, t].
func bbTimesIn(times []time.Time, from, t time.Time) int {
	lo := sort.Search(len(times), func(i int) bool { return times[i].After(from) })
	hi := sort.Search(len(times), func(i int) bool { return times[i].After(t) })
	return max(hi-lo, 0)
}

// fill writes the deadlock state and counts into the SQL part of the answer (absent when the SQL service was not read).
func (r bbDeadlockResult) fill(sql *bbSeriesSQL) {
	if sql == nil {
		return
	}
	sql.DeadlocksState, sql.DeadlocksCut, sql.DeadlocksTotal = r.state, r.cut, r.total
}
