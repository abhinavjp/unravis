package coverage

import (
	_ "embed" // the fixed window sentences live in one JSON file that the web tests also read
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

//go:embed testdata/window-sentences.json
var windowSentencesJSON []byte

// windowSentences is the parsed form of testdata/window-sentences.json: the one copy of the words.
type windowSentences struct {
	Empty             string                 `json:"empty"`
	Order             string                 `json:"order"`
	TooLong           string                 `json:"tooLong"`
	ComparisonMissing string                 `json:"comparisonMissing"`
	States            map[WindowState]string `json:"states"`
	EventsCannotTell  string                 `json:"eventsCannotTell"`
}

var sentences = loadWindowSentences()

func loadWindowSentences() windowSentences {
	var s windowSentences
	if err := json.Unmarshal(windowSentencesJSON, &s); err != nil {
		panic("coverage: window-sentences.json is not valid: " + err.Error())
	}
	return s
}

// Codes CheckWindow returns for a window that cannot be used.
const (
	WindowEmpty   = "empty"
	WindowOrder   = "order"
	WindowTooLong = "too-long"
)

const (
	defaultKeepDays = 7
	maxKeepDays     = 365
	day             = 24 * time.Hour
)

// MaxWindowDays is the longest window allowed: the recorder's keep days when it reports them (1 to 365); otherwise the
// whole days from its earliest record to now, at least 1 and at most 7; otherwise 7.
func MaxWindowDays(keepDays *int, earliest *time.Time, now time.Time) int {
	if keepDays != nil && *keepDays >= 1 && *keepDays <= maxKeepDays {
		return *keepDays
	}
	if earliest != nil {
		n := int(now.Sub(*earliest) / day)
		if n < 1 {
			n = 1
		}
		if n > defaultKeepDays {
			n = defaultKeepDays
		}
		return n
	}
	return defaultKeepDays
}

// CheckWindow returns "" when the window is usable, else a code (empty, order, too-long) and its fixed sentence.
func CheckWindow(from, to time.Time, keepDays *int, earliest *time.Time, now time.Time) (code, sentence string) {
	if from.IsZero() || to.IsZero() {
		return WindowEmpty, sentences.Empty
	}
	if !to.After(from) {
		return WindowOrder, sentences.Order
	}
	days := MaxWindowDays(keepDays, earliest, now)
	if to.Sub(from) > time.Duration(days)*day {
		unit := strconv.Itoa(days) + " days"
		if days == 1 {
			unit = "1 day"
		}
		return WindowTooLong, strings.Replace(sentences.TooLong, "N days", unit, 1)
	}
	return "", ""
}

// ComparisonMissing is true when the comparison period starts before the earliest record.
func ComparisonMissing(cmp Span, earliest *time.Time) bool {
	return earliest != nil && cmp.From.Before(*earliest)
}

// ComparisonMissingSentence fills the fixed sentence with the UTC time the recording began.
func ComparisonMissingSentence(earliest time.Time) string {
	return strings.Replace(sentences.ComparisonMissing, "<date>", earliest.UTC().Format("2006-01-02 15:04")+" UTC", 1)
}
