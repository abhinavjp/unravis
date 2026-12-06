// Package ops is the portable core of the one-shot reader "unravis ops": the time window, the fixed caps and their budget, the marking
// of text that comes from outside Unravis, and the exit-code intents. Nothing here reads or writes a file.
package ops

import (
	"regexp"
	"strconv"
	"time"

	"api-audit-explorer/internal/clicore"
)

const (
	// MaxWindow is the longest window of a row query.
	MaxWindow = 24 * time.Hour
	// MaxSummaryWindow is the longest window of a summary (one figure set per group, no rows).
	MaxSummaryWindow = 7 * 24 * time.Hour

	// clockSkew is how far past "now" the end of a window may be (the caller's clock may run ahead a little).
	clockSkew = 5 * time.Minute
	// maxTimeText is the longest accepted time text. A full RFC 3339 time with nanoseconds and an offset is 35 bytes.
	maxTimeText = 40
	// minYear is the first year accepted: nothing recorded by Unravis is older, and it keeps year 0 and negative Unix times out.
	minYear = 1970
)

const timeAction = "Use a UTC time like 2026-12-06T10:00:00Z."

// Window is a half-open reading window in UTC.
type Window struct{ From, To time.Time }

// timeShape is the only text form accepted: RFC 3339 with an upper-case T, seconds, and a zone that is an upper-case Z or a numeric
// offset. Every other form (no zone, date only, a space for the T, lower case, white space around) is refused here, before the
// calendar is looked at. \d is ASCII only in this engine.
var timeShape = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$`)

// ParseWindow reads --from and --to. Both are required. The answer is always UTC. summary lifts the length limit from 24 hours to 7
// days. The error words are fixed: the input is never echoed back.
func ParseWindow(from, to string, summary bool) (Window, *clicore.Error) {
	return parseWindowAt(from, to, summary, time.Now())
}

func parseWindowAt(from, to string, summary bool, now time.Time) (Window, *clicore.Error) {
	f, ok := parseTime(from)
	if !ok {
		return Window{}, badWindow("The start time is missing or is not a valid UTC time.")
	}
	t, ok := parseTime(to)
	if !ok {
		return Window{}, badWindow("The end time is missing or is not a valid UTC time.")
	}
	if !f.Before(t) {
		return Window{}, badWindow("The start must be before the end.")
	}
	limit, words := MaxWindow, "The window is longer than 24 hours."
	if summary {
		limit, words = MaxSummaryWindow, "The summary window is longer than 7 days."
	}
	if t.Sub(f) > limit {
		return Window{}, badWindow(words)
	}
	if t.After(now.Add(clockSkew)) {
		return Window{}, badWindow("The end is in the future.")
	}
	return Window{From: f, To: t}, nil
}

func badWindow(words string) *clicore.Error {
	return clicore.NewError(clicore.CodeInvalidArgument, words, timeAction)
}

func parseTime(s string) (time.Time, bool) {
	if len(s) == 0 || len(s) > maxTimeText || !timeShape.MatchString(s) {
		return time.Time{}, false
	}
	// A leap second ("23:59:60") is not a time the rest of the program can hold: refuse it in words, not by the parser's mood.
	if s[17:19] == "60" {
		return time.Time{}, false
	}
	// An offset must be a real one: hours 00 to 23, minutes 00 to 59.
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
