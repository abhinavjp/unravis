// Package timewin is the one time-window contract every door shares (ops, MCP Blackbox, MCP cases, discover import): how a time is
// written, what makes a window valid, and what a window means. The rule, in one line for every description: the start is included, the
// end is not included, all times UTC ([from, to)). Each door keeps its own limits as parameters; the verdict on the shape of the times and
// the order of the bounds is the same everywhere.
package timewin

import (
	"regexp"
	"strconv"
	"time"
)

// Rule is the sentence every tool description carries.
const Rule = "The window is half open, in UTC: the start is included and the end is not included."

const (
	maxTimeText = 40
	minYear     = 1970
)

// shape is the only text form accepted: RFC 3339 with an upper-case T, seconds, and a zone that is an upper-case Z or a numeric offset.
// No zone, date only, a space for the T, lower case and white space around are all refused before the calendar is looked at.
var shape = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$`)

// Reason says why a window was refused. The doors turn it into their own fixed words; the input is never echoed.
type Reason int

const (
	OK Reason = iota
	BadStart
	BadEnd
	NotBefore // start is not before end (equal bounds included)
	TooShort
	TooLong
	InFuture
)

// Limits are one door's own bounds. Zero values mean no limit.
type Limits struct {
	Min, Max time.Duration
	// FutureSkew, when positive, refuses an end later than Now+FutureSkew. Zero allows any end.
	FutureSkew time.Duration
	Now        time.Time
}

// ParseStamp reads one time as text. The answer is UTC. A leap second, an impossible offset, a year before 1970 is refused.
func ParseStamp(s string) (time.Time, bool) {
	if len(s) == 0 || len(s) > maxTimeText || !shape.MatchString(s) {
		return time.Time{}, false
	}
	if s[17:19] == "60" {
		return time.Time{}, false
	}
	if z := s[len(s)-6:]; (z[0] == '+' || z[0] == '-') && z[3] == ':' {
		h, _ := strconv.Atoi(z[1:3])
		m, _ := strconv.Atoi(z[4:6])
		if h > 23 || m > 59 {
			return time.Time{}, false
		}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, false
	}
	t = t.UTC()
	if t.Year() < minYear {
		return time.Time{}, false
	}
	return t, true
}

// Parse reads both bounds as text and checks the window against lim.
func Parse(from, to string, lim Limits) (time.Time, time.Time, Reason) {
	f, ok := ParseStamp(from)
	if !ok {
		return time.Time{}, time.Time{}, BadStart
	}
	t, ok := ParseStamp(to)
	if !ok {
		return time.Time{}, time.Time{}, BadEnd
	}
	if r := Check(f, t, lim); r != OK {
		return time.Time{}, time.Time{}, r
	}
	return f, t, OK
}

// Check judges two times already read (a JSON body decoded them). The same range and order rules as Parse.
func Check(from, to time.Time, lim Limits) Reason {
	if from.IsZero() || from.UTC().Year() < minYear {
		return BadStart
	}
	if to.IsZero() || to.UTC().Year() < minYear {
		return BadEnd
	}
	if !from.Before(to) {
		return NotBefore
	}
	d := to.Sub(from)
	if lim.Min > 0 && d < lim.Min {
		return TooShort
	}
	if lim.Max > 0 && d > lim.Max {
		return TooLong
	}
	if lim.FutureSkew > 0 && to.After(lim.Now.Add(lim.FutureSkew)) {
		return InFuture
	}
	return OK
}

// Contains is the one membership test: from is in, to is out.
func Contains(from, to, t time.Time) bool { return !t.Before(from) && t.Before(to) }
