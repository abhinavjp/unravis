package bbrank

import (
	"fmt"
	"strings"
	"time"
)

// The plain words of the answer (spec REQ-013, REQ-020, REQ-021). They reach a first-time reader through the agent and
// the CLI, so they use "normal level" and "quiet start of this window" and never claim a cause.

// closingSentence ends every note (REQ-013). It holds no cause word, which the packet's word check (Eval 4,
// TestBL1012Words) forbids in every answer.
const closingSentence = "This is the order in which figures changed, not proof of what started the problem."

// forbiddenWords never appear in a sentence of the answer: cause words, and the jargon of
// docs/prototypes/KNOWN-CONFUSIONS.md.
var forbiddenWords = []string{"caused", "because", "root cause", "onset", "baseline", "deviation", "anomaly"}

// hedgeWords never end a sentence of the answer.
var hedgeWords = []string{"maybe", "might", "possibly", "probably", "perhaps", "likely", "seems"}

// emptySentences holds the one fixed sentence of each empty reason (REQ-021): what happened and what to do.
var emptySentences = map[string]string{
	ReasonWindowTooShort: "This window is shorter than 20 minutes, so there is no quiet start to compare with. Choose a window of at least 20 minutes.",
	ReasonWindowTooLong:  "This window is longer than 24 hours or holds more than 1,200 figures, so nothing was ranked. Choose a window of 24 hours or less.",
	ReasonNoReadings:     "No readings were recorded in this window. Choose a window in which the recorder was running.",
	ReasonNothingChanged: "No figure moved far from its normal level in this window. If you expected a change, choose a window that includes it.",
	ReasonNoQuietStart:   "No figure had enough readings at the start of this window to set a normal level. Choose a window that starts earlier, while the recorder was running.",
	ReasonNothingJudged:  "No figure in this window could be judged: each had too few minutes with readings, or describes the recording rather than the server. Choose a window that is longer, or one in which the recorder was running throughout.",
}

// ruleSentence is basis.rule: how a figure is judged, in plain words.
const ruleSentence = "The normal level of a figure is the median of its minute averages in the quiet start of this window. " +
	"A figure counts as changed when, for at least 3 minutes in a row after the quiet start, its minute average was " +
	"at least twice its normal level and higher by at least the step for its unit, or at most half its normal level " +
	"and lower by at least that step. A minute without readings ends the run."

// emptyNote is the note of an answer with no item.
func emptyNote(reason string) string {
	return emptySentences[reason] + " " + closingSentence
}

// listNote is the note of an answer with items.
func listNote(total int, normalMinutes int) string {
	head := fmt.Sprintf("%d figures moved far from their normal level in this window.", total)
	if total == 1 {
		head = "1 figure moved far from its normal level in this window."
	}
	return head + " " + normalSentence(normalMinutes) + " " + closingSentence
}

// normalSentence says what "normal" means (REQ-020).
func normalSentence(n int) string {
	return fmt.Sprintf("Normal here means the first %d minutes of the window you chose. "+
		"If the problem was already under way, choose a window that starts earlier.", n)
}

// saysText is the sentence of one list entry. place is "changed first", "changed most" or "also changed".
func saysText(it Item, place string, sameDay bool) string {
	var b strings.Builder
	b.WriteString(it.Label)
	b.WriteString(unitNote(it.Unit))
	b.WriteString(" ")
	b.WriteString(place)
	b.WriteString(": ")
	if it.Direction == DirUp {
		b.WriteString("rose to ")
	} else {
		b.WriteString("fell to ")
	}
	b.WriteString(valueText(it.Peak, it.Unit))
	b.WriteString(" from a normal level of ")
	b.WriteString(valueText(it.Normal, it.Unit))
	if it.Ratio != nil {
		if it.Direction == DirUp {
			b.WriteString(", " + num(*it.Ratio) + " times its normal level")
		} else {
			b.WriteString(", " + num(*it.Ratio*100) + "% of its normal level")
		}
	}
	b.WriteString(", from ")
	b.WriteString(clockText(it.at, sameDay))
	b.WriteString(".")
	return b.String()
}

// clockText prints a minute in UTC, with the date when the window spans more than one UTC day.
func clockText(t time.Time, sameDay bool) string {
	t = t.UTC()
	if sameDay {
		return t.Format("15:04") + " UTC"
	}
	return t.Format("15:04") + " UTC on " + t.Format("2 Jan")
}
