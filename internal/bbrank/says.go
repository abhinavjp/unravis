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
	ReasonUnfinished:     "The read stopped before it held the whole of this window and of the time it is compared with, so nothing was ranked. Choose a window that is shorter.",
	ReasonNothingJudged:  "No figure in this window could be judged: each had too few minutes with readings, or describes the recording rather than the server. Choose a window that is longer, or one in which the recorder was running throughout.",
}

// normalWords names, in the middle of a sentence, the time the normal level was taken from.
var normalWords = map[string]string{
	NormalBefore: "the same length of time just before this window",
	NormalChosen: "the comparison time you chose",
	NormalStart:  "the quiet start of this window",
}

// ruleSentence is basis.rule: how a figure is judged, in plain words.
func ruleSentence(normalIs string) string {
	where := "in this window"
	if normalIs == NormalStart {
		where = "after the quiet start"
	}
	return "The normal level of a figure is the median of its minute averages in " + normalWords[normalIs] + ". " +
		"A figure counts as changed when, for at least 3 minutes in a row " + where + ", its minute average was " +
		"at least twice its normal level and higher by at least the step for its unit, or at most half its normal level " +
		"and lower by at least that step. A minute without readings ends the run. " +
		"A percentile has no average, so the highest reading of each minute is used."
}

// noQuietElsewhere is the sentence of ReasonNoQuietStart when the normal level was not taken from the window's own start.
const noQuietElsewhere = "No figure had enough readings in the time this window is compared with to set a normal level. Choose a window, or a comparison time, in which the recorder was running."

// emptyNote is the note of an answer with no item.
func emptyNote(reason string) string {
	return emptySentences[reason] + " " + closingSentence
}

// emptyNoteFor is emptyNote for a normal level taken from normalIs, saying so when some readings could not be read.
func emptyNoteFor(reason, normalIs string, partlyRead bool) string {
	say := emptySentences[reason]
	if reason == ReasonNoQuietStart && normalIs != NormalStart {
		say = noQuietElsewhere
	}
	if partlyRead {
		say += " " + partlyReadSentence
	}
	return say + " " + closingSentence
}

// partlyReadSentence is added when some recorded readings could not be read.
const partlyReadSentence = "Some recorded readings could not be read, so a change in them may be missing here."

// listNote is the note of an answer with items.
func listNote(total int, b Basis, partlyRead bool) string {
	head := fmt.Sprintf("%d figures moved far from their normal level in this window.", total)
	if total == 1 {
		head = "1 figure moved far from its normal level in this window."
	}
	if partlyRead {
		head += " " + partlyReadSentence
	}
	return head + " " + normalSentence(b) + " " + closingSentence
}

// normalSentence says what "normal" means (REQ-020, decision D-2).
func normalSentence(b Basis) string {
	n := int(b.NormalTo.Sub(b.NormalFrom) / time.Minute)
	switch b.NormalIs {
	case NormalBefore:
		return fmt.Sprintf("Normal here means the %d minutes just before the window you chose. "+
			"If the problem was already under way, choose a window that starts earlier.", n)
	case NormalChosen:
		return fmt.Sprintf("Normal here means the comparison time you chose, %d minutes from %s.", n, clockText(b.NormalFrom, false))
	}
	return fmt.Sprintf("Too little was recorded just before this window to compare with. Normal here means the first %d minutes of the window you chose. "+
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
