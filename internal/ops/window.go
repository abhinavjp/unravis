// Package ops is the portable core of the one-shot reader "unravis ops": the time window, the fixed caps and their budget, the marking
// of text that comes from outside Unravis, and the exit-code intents. Nothing here reads or writes a file.
package ops

import (
	"time"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/timewin"
)

const (
	// MaxWindow is the longest window of a row query.
	MaxWindow = 24 * time.Hour
	// MaxSummaryWindow is the longest window of a summary (one figure set per group, no rows).
	MaxSummaryWindow = 7 * 24 * time.Hour

	// clockSkew is how far past "now" the end of a window may be (the caller's clock may run ahead a little).
	clockSkew = 5 * time.Minute
)

const timeAction = "Use a UTC time like 2026-12-06T10:00:00Z."

// Window is a half-open reading window in UTC.
type Window struct{ From, To time.Time }

// ParseWindow reads --from and --to. Both are required. The answer is always UTC. summary lifts the length limit from 24 hours to 7
// days. The error words are fixed: the input is never echoed back.
func ParseWindow(from, to string, summary bool) (Window, *clicore.Error) {
	return parseWindowAt(from, to, summary, time.Now())
}

func parseWindowAt(from, to string, summary bool, now time.Time) (Window, *clicore.Error) {
	limit, words := MaxWindow, "The window is longer than 24 hours."
	if summary {
		limit, words = MaxSummaryWindow, "The summary window is longer than 7 days."
	}
	f, t, r := timewin.Parse(from, to, timewin.Limits{Max: limit, FutureSkew: clockSkew, Now: now})
	switch r {
	case timewin.BadStart:
		return Window{}, badWindow("The start time is missing or is not a valid UTC time.")
	case timewin.BadEnd:
		return Window{}, badWindow("The end time is missing or is not a valid UTC time.")
	case timewin.NotBefore:
		return Window{}, badWindow("The start must be before the end.")
	case timewin.TooLong:
		return Window{}, badWindow(words)
	case timewin.InFuture:
		return Window{}, badWindow("The end is in the future.")
	}
	return Window{From: f, To: t}, nil
}

func badWindow(words string) *clicore.Error {
	return clicore.NewError(clicore.CodeInvalidArgument, words, timeAction)
}
