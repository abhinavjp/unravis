package tracingview

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// The sentences below are the screen's (web/src/lib/tracing/lanes.ts, sourceStates.ts and copy/waitCopy.ts).
const (
	textNoFile        = "This case has no file for this source. Add files to see this lane."
	textNoAuditSource = "No API audit source was read for this window. Connect an audit source in the Unravis app, or name one, to see this lane."
	textTimeZone      = "The time zone rule of a file in this lane is not confirmed (a host-local file needs the host it came from), so its events are not placed on the timeline. Confirm the time zone rule of that file in the case's Sources in the Unravis app."
	textTimeout       = "Showing part of this lane: the read hit its time limit. Try a shorter window."
	textBroadScan     = "The live audit source would not read a window this long, so no API requests were read. This is not the same as no traffic. Choose a window of 24 hours or less."
	textRowCap        = "The audit read reached its row limit; nothing was shortened."
	textReadError     = "The audit read failed; nothing was shortened."
	textIncomplete    = "Read hit its limit; events may be missing"
	textNoneSeen      = "Files cover this time and nothing was seen"
	textOutOfRange    = "Files do not cover this time"
	textNoRange       = "Some files here have no time range, so the times they cover are not known."
)

// stamp writes a time the way the answers do, in UTC to the minute.
func stamp(t time.Time) string { return t.UTC().Format("2 Jan 2006 15:04") + " UTC" }

// cutShort is true for a lane the route cut short on purpose (it ran out of time, or the live source would not read the window).
func (l Lane) cutShort() bool {
	return l.Disabled == "" && (l.ReasonCode == "timeout" || l.ReasonCode == "broad-scan")
}

// NotFullyRead is true when the lane was not read in full: it was refused, cut short, capped or failed, or a read in chunks stopped before its
// last day. Such a lane must never be taken for "no events": what it did not read is unknown. A lane switched off for its time zone is not
// counted (it has its own sentence).
func (l Lane) NotFullyRead() bool {
	if l.Disabled != "" {
		return false
	}
	if l.State == StateIncomplete || l.ReasonCode == "timeout" || l.ReasonCode == "rowcap" || l.ReasonCode == "error" || l.ReasonCode == "broad-scan" {
		return true
	}
	if l.ChunksTotal > 0 && l.ChunksRead < l.ChunksTotal {
		return true
	}
	for _, b := range l.Buckets {
		if !b.Complete {
			return true
		}
	}
	return false
}

// importedLine is the sentence for a lane whose imported files all sit outside the window, or "" when it does not apply.
func importedLine(l Lane, w Window) string {
	if l.Disabled != "" || l.ImportedFrom == nil || l.ImportedTo == nil {
		return ""
	}
	outside := l.ImportedTo.Before(w.Start) || !l.ImportedFrom.Before(w.End)
	emptyEvents := l.State == StateEvents && l.Scanned == 0 && !anyCount(l.Buckets)
	if !outside || (l.State != StateOutOfRange && !emptyEvents) {
		return ""
	}
	if l.ImportedPartial {
		return fmt.Sprintf("Some imported files cover %s to %s; the other files have no recorded range.", stamp(*l.ImportedFrom), stamp(*l.ImportedTo))
	}
	return fmt.Sprintf("Imported files cover %s to %s; nothing falls inside this window.", stamp(*l.ImportedFrom), stamp(*l.ImportedTo))
}

func anyCount(bs []Bucket) bool {
	for _, b := range bs {
		if b.Count > 0 {
			return true
		}
	}
	return false
}

// Why says in plain words what the lane holds: "" when it was read in full and shows events, otherwise the reason it is empty or partial.
// The text is the screen's wording where the screen has one. The second return value is a short code for a program to branch on: "read" for a
// lane that shows events, "partial" for one read in part, and otherwise the route's own reason code, or the lane state when it sent none.
func Why(l Lane, w Window) (code, text string) {
	var parts []string
	add := func(s string) {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	switch {
	case l.Disabled != "" || l.State == StateClockUnchecked:
		code = "time-zone-unchecked"
		add(textTimeZone)
	case l.State == StateNoData:
		code = l.ReasonCode
		if code == "" {
			code = StateNoData
		}
		switch {
		case l.Reason != "" && (l.ReasonCode == "not-imported" || l.ReasonCode == "import-skipped" || l.ReasonCode == "capped"):
			add(l.Reason)
		case l.Key == LaneAudit && l.Reason != "":
			add(l.Reason)
		case l.Key == LaneAudit:
			add(textNoAuditSource)
		default:
			add(textNoFile)
		}
	case l.cutShort():
		code = l.ReasonCode
		if l.ReasonCode == "broad-scan" {
			add(textBroadScan)
		} else {
			add(textTimeout)
		}
	case l.State == StateIncomplete:
		code = l.ReasonCode
		if code == "" {
			code = StateIncomplete
		}
		switch {
		case l.Reason != "":
			add(l.Reason)
		case l.ReasonCode == "rowcap":
			add(textRowCap)
		case l.ReasonCode == "error":
			add(textReadError)
		default:
			add(textIncomplete)
		}
	case l.State == StateOutOfRange:
		code = StateOutOfRange
		if s := importedLine(l, w); s != "" {
			add(s)
		} else {
			add(orText(l.Reason, textOutOfRange))
		}
	case l.State == StateNoneSeen:
		code = StateNoneSeen
		add(orText(l.Reason, textNoneSeen))
		add(importedLine(l, w))
	case l.State == StateEvents:
		code = "read"
		if s := importedLine(l, w); s != "" {
			add(s)
			code = "outside-files"
		}
		if l.NotFullyRead() {
			code = "partial"
			add(readLine(l))
		}
	default:
		code = l.State
		add(orText(l.Reason, l.State))
	}
	if l.Disabled == "" && l.ImportedPartial && importedLine(l, w) == "" && l.State != StateNoData && l.ImportedFrom == nil {
		add(textNoRange)
	}
	add(l.Note)
	return code, strings.Join(parts, " ")
}

func orText(s, fallback string) string {
	if strings.TrimSpace(s) != "" {
		return s
	}
	return fallback
}

// readLine says what a lane that was read in part did and did not read.
func readLine(l Lane) string {
	if l.ChunksTotal >= 2 && l.ChunksRead < l.ChunksTotal {
		if l.ChunksRead == 0 {
			return fmt.Sprintf("None of the %d days were read. That is not the same as no traffic.", l.ChunksTotal)
		}
		s := fmt.Sprintf("Read %d of %d days", l.ChunksRead, l.ChunksTotal)
		if l.ReadThrough != nil {
			s += ", through " + stamp(*l.ReadThrough)
		}
		return s + ". The days after that were not read. That is not the same as no traffic."
	}
	return "Read in part: some bars were not read in full. That is not the same as no traffic."
}

// SourceNote is one sentence about a listed source that shows nothing, in the screen's words (the "Why some sources show nothing" list).
type SourceNote struct {
	SourceID string `json:"sourceId"`
	Label    string `json:"label"`
	State    string `json:"state"`
	Text     string `json:"text"`
}

var failureWords = map[string]string{
	"field-count":           "A row had the wrong number of fields.",
	"bad-time":              "A time value could not be read.",
	"needs-year":            "This log does not say which year it was written in.",
	"tz-unlabelled":         "A time had no time zone. Pick the host so its zone can be used.",
	"dst-ambiguous":         "A local time fell in a clock change and could mean two moments.",
	"dst-nonexistent":       "A local time fell in a clock change gap, so it never happened.",
	"bad-number":            "A number could not be read.",
	"line-too-long":         "A line was longer than the limit.",
	"encoding":              "The text encoding could not be read.",
	"unknown-host":          "This file needs a computer. Add it to the list, then try again.",
	"unscrubbed-column":     "The file has a column that may hold private text, so it was refused.",
	"unsupported-format":    "This file format is not supported.",
	"archive-extract-first": "This is a compressed file. Extract it first, then choose the extracted file.",
	"tz-mismatch":           "The time zone in the file does not match the host that was picked.",
	"reject-fraction":       "Too many rows were rejected, so the whole file was refused.",
	"limit":                 "The file is over the size limit for its type.",
}

var reasonID = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)

func words(reason string) string {
	if w, ok := failureWords[reason]; ok {
		return w
	}
	if strings.HasPrefix(reason, "binary-") {
		return "This is a binary export that is not read. Export it as text first."
	}
	if strings.HasPrefix(reason, "limit-") {
		return failureWords["limit"]
	}
	return "It did not go through."
}

// SourceNotes writes one line for every listed source that shows nothing (a source with events in the window needs none), failures first.
func SourceNotes(r Response) []SourceNote {
	labels := map[string]string{}
	for _, ref := range append(append([]Ref{}, r.AuditSources...), r.Sources...) {
		labels[ref.SourceID] = ref.Label
	}
	order := map[string]int{"failed": 0, "outside": 1, "not-imported": 2, "unmatched": 3, "not-read": 4, "imported": 5, "connection": 6}
	var out []SourceNote
	for _, st := range r.SourceStates {
		var text string
		switch st.State {
		case "failed":
			file := "the file was not added. "
			if st.FileName != "" {
				file = "the file " + st.FileName + " was not added. "
			}
			text = file + words(st.Reason)
			if st.Reason != "" && reasonID.MatchString(st.Reason) {
				text += " (reason: " + st.Reason + ")"
			}
		case "outside":
			n := "imported"
			if st.Files > 0 {
				n = fmt.Sprintf("%d file(s) imported", st.Files)
			}
			text = n + ", but none inside this window."
			if st.From != nil && st.To != nil {
				text += " The files cover " + stamp(*st.From) + " to " + stamp(*st.To) + ". Ask again with --from and --to inside that range."
			}
		case "not-imported":
			text = "no file for this source has been added to this case, so the timeline has nothing from it."
		case "unmatched":
			text = "this case holds files, but Unravis cannot tell which one belongs to this source."
		case "imported":
			text = "its files are in the case, but they carry no times. Unravis cannot say if any of it falls in this window."
		case "not-read":
			text = "its files are in the case, but at most 8 sources are read at once, so this one was left out. Name fewer sources."
		case "connection":
			text = "a live connection. The timeline shows only data saved from it, and never connects by itself."
		default:
			continue
		}
		label := labels[st.SourceID]
		out = append(out, SourceNote{SourceID: st.SourceID, Label: label, State: st.State, Text: text})
	}
	sort.SliceStable(out, func(i, j int) bool { return order[out[i].State] < order[out[j].State] })
	return out
}
