package blackbox

import (
	"regexp"
	"strconv"
	"strings"
)

// Fixed words for a recorder note's detail, for the command line and the AI tools (BL-1060). They are the words the charts view
// shows (web/src/lib/blackboxHappened.ts and GROUP_TITLES in blackboxSeries.ts); marker_words_test.go fails when the two drift.
// The raw detail is text written on the monitored host and is never repeated: only known codes and whole numbers are read, and a
// detail that does not fit gives no words at all.

var markerRestart = map[string]string{
	"after-stop":  "The earlier run had stopped cleanly. Nothing for you to do.",
	"after-crash": "The earlier run did not stop cleanly (power cut or forced close).",
}

var markerCause = map[string]string{
	"collect-failed":    "the Windows counters could not be read",
	"host-slow":         "reading this PC took too long",
	"host-busy":         "an earlier reading of this PC was still running",
	"write-failed":      "the sample could not be written",
	"permission-denied": "permission was denied",
	"disk-full":         "the drive is full",
}

const (
	markerMainReadings = "The main readings (processor, memory, disk, network) carried on."
	markerHeldLimit    = "The recorder held back this reading. It had reached its processor limit. "
	markerHeldReadCap  = "The recorder held back this reading. It had reached its limit for how much it reads at once. "
	markerHeldMemory   = "The recorder held back this reading. It had reached its memory limit. "
)

var markerHeld = map[string]string{
	"own-cpu":       markerHeldLimit + markerMainReadings + " Nothing for you to do.",
	"read-cap":      markerHeldReadCap + markerMainReadings + " Nothing for you to do.",
	"own-heap":      markerHeldMemory + markerMainReadings + " Nothing for you to do.",
	"own-private":   markerHeldMemory + markerMainReadings + " Nothing for you to do.",
	"still-running": "The recorder held back this reading while the previous one was still running. Nothing for you to do.",
	"failing":       "The recorder skipped this reading after three failures. It tries again by itself. " + markerMainReadings + " Nothing for you to do now.",
}

var markerParts = map[string]string{
	// GROUP_TITLES
	"host": "Machine", "diskCpu": "Disks and processor detail", "memPressure": "Memory pressure", "vm": "Virtual machine",
	"tcp": "Network (TCP)", "events": "Windows events", "redis": "Redis", "mongo": "MongoDB", "mongoOps": "MongoDB: slow work",
	"sqlHost": "SQL Server", "sqlDmv": "SQL Server: deeper checks",
	// PART_NAMES, which wins over GROUP_TITLES on the screen
	"facts": "Server details", "paths": "Log and settings file locations", "sqlLog": "SQL Server error log",
	"proc10": "Watched programs\u2019 processor and memory", "procIO": "Watched program activity", "aspnet": "Web app readings",
	"clr": "Windows program readings", "iis": "Web server processes", "http": "Waiting web requests", "extraCounters": "Extra Windows readings",
}

var (
	markerFailingRe   = regexp.MustCompile(`^code=([a-z-]{1,30}) rounds=([0-9]{1,9})$`)
	markerRecoveredRe = regexp.MustCompile(`^rounds=([0-9]{1,9}) seconds=([0-9]{1,9})$`)
	markerCrashRe     = regexp.MustCompile(`^crashes=([0-9]{1,6}) at=`)
	markerHeldRe      = regexp.MustCompile(`^([a-z]{1,16}(?:-[a-z]{1,16})?):([A-Za-z0-9]{1,32})$`)
	markerEveryRe     = regexp.MustCompile(`^([A-Za-z0-9]{1,32}):([0-9]{1,5})$`)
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
		return markerRestart[detail]
	case "diag-log-stopped":
		if detail == "diag-log-stuck" {
			return "Your recordings are not affected. Another program may be holding the file diagnostics.log in the recordings folder. The recorder checks again every minute and adds a note here when it is writing to the file again."
		}
	case "diag-log-resumed":
		if detail == "diag-log-ok" {
			return "The recorder can write to the file diagnostics.log in the recordings folder again."
		}
	case "collect-still-failing", "write-still-failing", "host-still-slow":
		m := markerFailingRe.FindStringSubmatch(detail)
		if m == nil {
			return ""
		}
		out := ""
		if c := markerCause[m[1]]; c != "" {
			out = "Latest cause: " + c + ". "
		}
		if kind == "host-still-slow" {
			return out + markerRounds(m[2]) + " had no reading of this PC since the last note."
		}
		return out + markerRounds(m[2]) + " failed since the last note."
	case "collect-recovered", "write-recovered", "host-recovered":
		m := markerRecoveredRe.FindStringSubmatch(detail)
		if m == nil {
			return ""
		}
		if kind == "host-recovered" {
			return "It was slow for " + markerRounds(m[1]) + " over " + markerLength(m[2]) + ", then was back to normal."
		}
		return "It failed for " + markerRounds(m[1]) + " over " + markerLength(m[2]) + ", then worked again."
	case "recorder-crashed":
		m := markerCrashRe.FindStringSubmatch(detail)
		if m == nil {
			return ""
		}
		saved := "A crash file was saved"
		if n, _ := strconv.Atoi(m[1]); n != 1 {
			saved = strconv.Itoa(n) + " crash files were saved"
		}
		return saved + ` in the "crash" folder inside the recordings folder. Keep it: it shows what the recorder was doing when it stopped.`
	case EventThrottled:
		m := markerHeldRe.FindStringSubmatch(detail)
		if m == nil || markerHeld[m[1]] == "" {
			return ""
		}
		if part := markerParts[m[2]]; part != "" {
			return "Held back: " + part + ". " + markerHeld[m[1]]
		}
		return markerHeld[m[1]]
	case EventScheduled:
		m := markerEveryRe.FindStringSubmatch(detail)
		if m == nil {
			return ""
		}
		secs, _ := strconv.Atoi(m[2])
		if part := markerParts[m[1]]; part != "" && secs >= 1 && secs <= 86400 {
			return part + " is read less often, by design (" + markerEvery(secs) + ")."
		}
	}
	return ""
}
