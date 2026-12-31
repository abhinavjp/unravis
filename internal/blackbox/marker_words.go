package blackbox

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"api-audit-explorer/internal/bbsql"
)

// Fixed words for a recorder note's detail, for the command line and the AI tools (BL-1060). They are the words the charts view
// shows (web/src/lib/blackboxHappened.ts and GROUP_TITLES in blackboxSeries.ts); marker_words_test.go fails when the two drift.
// The raw detail is text written on the monitored host and is never repeated: only known codes and whole numbers are read, and a
// detail that does not fit gives no words at all.

//go:embed marker_words.json
var markerWordsJSON []byte

var markerText = func() (w struct {
	Restart, Cause, Held, Parts, Text map[string]string
}) {
	if err := json.Unmarshal(markerWordsJSON, &w); err != nil {
		panic(err) // embedded file; TestMarkerWords reads it
	}
	return w
}()

var (
	markerFailingRe   = regexp.MustCompile(`^code=([a-z-]{1,30}) rounds=([0-9]{1,9})$`)
	markerRecoveredRe = regexp.MustCompile(`^rounds=([0-9]{1,9}) seconds=([0-9]{1,9})$`)
	markerCrashRe     = regexp.MustCompile(`^crashes=([0-9]{1,6}) at=`)
	markerHeldRe      = regexp.MustCompile(`^([a-z]{1,16}(?:-[a-z]{1,16})?):([A-Za-z0-9]{1,32})$`)
	// The housekeeping note when files went only because the drive was nearly full (ForSpaceDetail in housekeeping.go).
	markerForSpaceRe = regexp.MustCompile(`^removed [0-9]{1,9} file\(s\), ([0-9]{1,9}) of them to keep ([0-9]{1,3})% of the drive free, oldest first: [A-Za-z0-9.-]{1,64} to [A-Za-z0-9.-]{1,64}$`)
	markerEveryRe    = regexp.MustCompile(`^([A-Za-z0-9]{1,32}):([0-9]{1,5})$`)
)

func markerRounds(s string) string {
	n, _ := strconv.Atoi(s)
	if n == 1 {
		return "1 round"
	}
	return strconv.Itoa(n) + " rounds"
}

// markerLength mirrors lengthWords on the screen.
func markerLength(seconds string) string {
	s, _ := strconv.Atoi(seconds)
	switch {
	case s < 90:
		return strconv.Itoa(s) + " s"
	case s < 5400:
		return strconv.Itoa((s+30)/60) + " min"
	}
	digits := 1
	if s%3600 < 360 {
		digits = 0
	}
	return strconv.FormatFloat(float64(s)/3600, 'f', digits, 64) + " h"
}

// markerEvery mirrors everyWords on the screen.
func markerEvery(secs int) string {
	switch {
	case secs == 3600:
		return "once an hour"
	case secs == 60:
		return "once a minute"
	case secs == 1:
		return "every second"
	case secs%3600 == 0:
		return "every " + strconv.Itoa(secs/3600) + " hours"
	case secs%60 == 0:
		return "every " + strconv.Itoa(secs/60) + " minutes"
	}
	return "every " + strconv.Itoa(secs) + " seconds"
}

// MarkerWords gives the fixed words for the detail of a recorder note, or "" when there is none to give.
func MarkerWords(kind, detail string) string {
	// Go's $ is end of text, but a newline is refused outright so no pattern can accept a second line.
	if strings.ContainsAny(detail, "\r\n") {
		return ""
	}
	switch kind {
	case EventRestart:
		return markerText.Restart[detail]
	case "diag-log-stopped":
		if detail == "diag-log-stuck" {
			return markerText.Text["diagStopped"]
		}
	case "diag-log-resumed":
		if detail == "diag-log-ok" {
			return markerText.Text["diagResumed"]
		}
	case EventSQLWaiting:
		if detail == bbsql.ReasonConnect || detail == bbsql.ReasonTimeout {
			return markerText.Text["sqlWaiting"]
		}
	case EventSQLRecovered:
		if detail == sqlRecoveredDetail {
			return markerText.Text["sqlRecovered"]
		}
	case "collect-still-failing", "write-still-failing", "host-still-slow":
		m := markerFailingRe.FindStringSubmatch(detail)
		if m == nil {
			return ""
		}
		out := ""
		if c := markerText.Cause[m[1]]; c != "" {
			out = markerText.Text["latestCause"] + c + ". "
		}
		if kind == "host-still-slow" {
			return out + markerRounds(m[2]) + markerText.Text["noReading"]
		}
		return out + markerRounds(m[2]) + markerText.Text["failedSince"]
	case "collect-recovered", "write-recovered", "host-recovered":
		m := markerRecoveredRe.FindStringSubmatch(detail)
		if m == nil {
			return ""
		}
		if kind == "host-recovered" {
			return markerText.Text["slowFor"] + markerRounds(m[1]) + " over " + markerLength(m[2]) + markerText.Text["backToNormal"]
		}
		return markerText.Text["failedFor"] + markerRounds(m[1]) + " over " + markerLength(m[2]) + markerText.Text["workedAgain"]
	case "recorder-crashed":
		m := markerCrashRe.FindStringSubmatch(detail)
		if m == nil {
			return ""
		}
		saved := markerText.Text["crashOne"]
		if n, _ := strconv.Atoi(m[1]); n != 1 {
			saved = strconv.Itoa(n) + markerText.Text["crashMany"]
		}
		return saved + markerText.Text["crashWhere"]
	case EventHousekeeping:
		m := markerForSpaceRe.FindStringSubmatch(detail)
		if m == nil {
			return ""
		}
		n, _ := strconv.Atoi(m[1])
		if n == 0 {
			return ""
		}
		files := "1 recording file was"
		if n != 1 {
			files = strconv.Itoa(n) + " recording files were"
		}
		pct, _ := strconv.Atoi(m[2])
		return files + " deleted to keep " + strconv.Itoa(pct) + "% of the drive free. Free some space on that drive to keep a longer history."
	case EventThrottled:
		m := markerHeldRe.FindStringSubmatch(detail)
		if m == nil || markerText.Held[m[1]] == "" {
			return ""
		}
		if part := markerText.Parts[m[2]]; part != "" {
			return markerText.Text["heldBack"] + part + ". " + markerText.Held[m[1]]
		}
		return markerText.Held[m[1]]
	case EventScheduled:
		m := markerEveryRe.FindStringSubmatch(detail)
		if m == nil {
			return ""
		}
		secs, _ := strconv.Atoi(m[2])
		if part := markerText.Parts[m[1]]; part != "" && secs >= 1 && secs <= 86400 {
			return part + markerText.Text["scheduled"] + " (" + markerEvery(secs) + ")."
		}
	}
	return ""
}
