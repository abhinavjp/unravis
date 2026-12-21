package pull

import (
	"regexp"
	"strconv"
	"time"
)

// WindowRule is the one sentence every surface repeats: what an absolute window keeps, and what it does not do.
const WindowRule = "From is included, to is not included, both UTC. A file is kept when it was last written at or after from, " +
	"and it is left out when its name carries a date or hour that starts at or after to. Whole files are copied: lines inside a kept file outside the window are not removed here."

// MaxWindowSpan is the longest absolute window, the same 366 days the hours form allows.
const MaxWindowSpan = 366 * 24 * time.Hour

// futureSlack is how far past now an end may sit (clock drift); a later end is refused rather than guessed.
const futureSlack = 5 * time.Minute

var windowShape = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})$`)

func parseInstant(s string) (time.Time, bool) {
	if !windowShape.MatchString(s) {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, false
	}
	return t.UTC(), true
}

// ParseWindow reads an absolute window. Both ends are required, each must be RFC 3339 with an explicit zone (a time with no zone is refused,
// never guessed), to must be after from, the span is at most MaxWindowSpan, from may not be older than 366 days and to may not be in the future.
// The result is in UTC. A non-empty string is the plain sentence to show.
// Follow-up: swap for the shared parser (BL-NEW-A, internal/timewin) when it merges.
func ParseWindow(from, to string, now time.Time) (f, t time.Time, problem string) {
	if from == "" || to == "" {
		return f, t, "Give both from and to, or neither."
	}
	var ok bool
	if f, ok = parseInstant(from); !ok {
		return time.Time{}, time.Time{}, "From must be a UTC time with its zone, like 2026-12-06T10:00:00Z."
	}
	if t, ok = parseInstant(to); !ok {
		return time.Time{}, time.Time{}, "To must be a UTC time with its zone, like 2026-12-06T12:00:00Z."
	}
	switch {
	case !t.After(f):
		return time.Time{}, time.Time{}, "To must be after from (to is not included)."
	case t.Sub(f) > MaxWindowSpan:
		return time.Time{}, time.Time{}, "That window is longer than 366 days."
	case t.After(now.Add(futureSlack)):
		return time.Time{}, time.Time{}, "To is in the future; nothing is there to pull yet."
	case f.Before(now.Add(-MaxWindowSpan)):
		return time.Time{}, time.Time{}, "From is more than 366 days ago."
	}
	return f, t, ""
}

var (
	nameIIS  = regexp.MustCompile(`(?i)u_ex(\d{2})(\d{2})(\d{2})(\d{2})?(?:\D|$)`)
	nameISO  = regexp.MustCompile(`(?:^|\D)(\d{4})-(\d{2})-(\d{2})(?:[T_ ](\d{2}))?(?:\D|$)`)
	nameFlat = regexp.MustCompile(`(?:^|\D)(20\d{2})(\d{2})(\d{2})(\d{2})?(?:\D|$)`)
)

// NameStart is the start (UTC) of the day or hour a file name carries, for a name written by the recorder or IIS (u_exYYMMDD, YYYY-MM-DD, YYYYMMDD, optional hour).
// ok is false when the name carries no date: such a file is never left out by the end of the window.
func NameStart(name string) (time.Time, bool) {
	if m := nameIIS.FindStringSubmatch(name); m != nil {
		return ymdh("20"+m[1], m[2], m[3], m[4])
	}
	if m := nameISO.FindStringSubmatch(name); m != nil {
		return ymdh(m[1], m[2], m[3], m[4])
	}
	if m := nameFlat.FindStringSubmatch(name); m != nil {
		return ymdh(m[1], m[2], m[3], m[4])
	}
	return time.Time{}, false
}

func ymdh(y, mo, d, h string) (time.Time, bool) {
	yy, _ := strconv.Atoi(y)
	mm, _ := strconv.Atoi(mo)
	dd, _ := strconv.Atoi(d)
	hh := 0
	if h != "" {
		hh, _ = strconv.Atoi(h)
		if hh > 23 {
			return time.Time{}, false
		}
	}
	t := time.Date(yy, time.Month(mm), dd, hh, 0, 0, 0, time.UTC)
	if t.Year() != yy || int(t.Month()) != mm || t.Day() != dd {
		return time.Time{}, false
	}
	return t, true
}
