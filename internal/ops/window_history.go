package ops

import (
	"time"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/timewin"
)

// MaxHistoryWindow is the longest window of `unravis ops history`: 7 days. History pages its rows (a cursor, at most 5000 rows a page) and
// counts the bytes it reads against the same Budget, so a longer window costs more pages, never more memory or a larger answer.
const MaxHistoryWindow = 7 * 24 * time.Hour

// ParseHistoryWindow reads --from and --to for the history verb: the same rules as ParseWindow (from included, to excluded, UTC, not in
// the future) with the longer limit MaxHistoryWindow.
func ParseHistoryWindow(from, to string) (Window, *clicore.Error) {
	return parseHistoryWindowAt(from, to, time.Now())
}

func parseHistoryWindowAt(from, to string, now time.Time) (Window, *clicore.Error) {
	f, t, r := timewin.Parse(from, to, timewin.Limits{Max: MaxHistoryWindow, FutureSkew: clockSkew, Now: now})
	switch r {
	case timewin.BadStart:
		return Window{}, badWindow("The start time is missing or is not a valid UTC time.")
	case timewin.BadEnd:
		return Window{}, badWindow("The end time is missing or is not a valid UTC time.")
	case timewin.NotBefore:
		return Window{}, badWindow("The start must be before the end.")
	case timewin.TooLong:
		return Window{}, badWindow("The history window is longer than 7 days.")
	case timewin.InFuture:
		return Window{}, badWindow("The end is in the future.")
	}
	return Window{From: f, To: t}, nil
}
