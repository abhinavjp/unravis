package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"api-audit-explorer/internal/correlate"
)

// blackbox_get_suspects (BL-1178): one Blackbox recording lined up by time and key for an incident window. The app route has done the
// reading and the judging (internal/correlate); this reader keeps only what it names, cleans every string again and caps every list.
// bbSuspectReasons says each reason code of a suspect that cannot be told, for the tool description. The codes are the engine's
// closed list (the state package's words where it has one).
var bbSuspectReasons = func() string {
	say := map[string]string{
		correlate.ReasonNotRecorded: "nothing of it was recorded in the window", correlate.ReasonDisabled: "the read is switched off",
		correlate.ReasonNoPermission: "the reader or the recorder is not allowed to read it", correlate.ReasonServiceUnavailable: "the server behind it is not installed or did not answer",
		correlate.ReasonStale: "the recording stops before the window ends", correlate.ReasonPartial: "recorded, but with holes or a part cut or unreadable",
		correlate.ReasonInconclusive: "read through, neither over the mark nor provably quiet", correlate.ReasonNoComparison: "the comparison window was not read",
		correlate.ReasonNoNewLines: "the recorder was reading and nothing new was written", correlate.ReasonLogMissing: "the log was not found or could not be opened",
	}
	var parts []string
	for _, code := range correlate.Reasons() {
		parts = append(parts, code+" ("+say[code]+")")
	}
	return strings.Join(parts, ", ")
}()

const (
	bbSuspectsMax         = 32
	bbSuspectsMaxEvidence = 8
)

// BlackboxSuspectEvidence is one reading behind a verdict.
type BlackboxSuspectEvidence struct {
	T          time.Time `json:"t"`
	Collection string    `json:"collection"`
	Key        string    `json:"key,omitempty"`
	Say        string    `json:"say"`
}

// BlackboxSuspect is one place to look and what the recording says about it.
type BlackboxSuspect struct {
	ID                string                    `json:"id"`
	Title             string                    `json:"title"`
	Verdict           string                    `json:"verdict"`
	Why               string                    `json:"why"`
	Reason            string                    `json:"reason,omitempty"`
	Key               string                    `json:"key,omitempty"`
	FirstSeen         *time.Time                `json:"firstSeen,omitempty"`
	AfterOnsetSeconds *int                      `json:"afterOnsetSeconds,omitempty"`
	Evidence          []BlackboxSuspectEvidence `json:"evidence"`
	EvidenceTotal     int                       `json:"evidenceTotal"`
	EvidenceCut       bool                      `json:"evidenceCut"`
	Collections       []string                  `json:"collections"`
}

// BlackboxSuspectLink says two named suspects were both seen in one minute of the incident window. Timing only, never a proven cause.
type BlackboxSuspectLink struct {
	A      string    `json:"a"`
	B      string    `json:"b"`
	Minute time.Time `json:"minute"`
	Say    string    `json:"say"`
}

type bbSuspectsBody struct {
	Start        time.Time  `json:"start"`
	End          time.Time  `json:"end"`
	CompareStart *time.Time `json:"compareStart,omitempty"`
	CompareEnd   *time.Time `json:"compareEnd,omitempty"`
}

type bbSuspectsIn struct {
	Start        time.Time     `json:"start"`
	End          time.Time     `json:"end"`
	CompareStart time.Time     `json:"compareStart"`
	CompareEnd   time.Time     `json:"compareEnd"`
	State        BlackboxState `json:"state"`
	Read         struct {
		Files   int               `json:"files"`
		Samples int               `json:"samples"`
		Torn    int               `json:"torn"`
		Dropped []json.RawMessage `json:"dropped"`
		Missing []json.RawMessage `json:"missing"`
	} `json:"read"`
	Onset    *time.Time            `json:"onset"`
	Suspects []BlackboxSuspect     `json:"suspects"`
	Links    []BlackboxSuspectLink `json:"links"`
	RuledOut []string              `json:"ruledOut"`
}

func (b *Bridge) blackboxSuspects(ctx context.Context, raw json.RawMessage) (any, error) {
	var args struct {
		ID           *string `json:"id"`
		Host         *string `json:"host"`
		Start        string  `json:"start"`
		End          string  `json:"end"`
		CompareStart string  `json:"compareStart"`
		CompareEnd   string  `json:"compareEnd"`
	}
	if err := b.bbArgs(raw, &args); err != nil {
		return nil, err
	}
	start, end, err := bbParseWindow(args.Start, args.End)
	if err != nil {
		return nil, err
	}
	body := bbSuspectsBody{Start: start.UTC(), End: end.UTC()}
	if args.CompareStart != "" || args.CompareEnd != "" {
		from, to, err := bbParseWindow(args.CompareStart, args.CompareEnd)
		if err != nil || (from.Before(end) && start.Before(to)) {
			return nil, coded(CodeInvalidArguments, "compareStart and compareEnd go together: RFC3339 times, at most 24 hours, not overlapping start to end")
		}
		f, t := from.UTC(), to.UTC()
		body.CompareStart, body.CompareEnd = &f, &t
	}
	target, err := b.bbResolve(ctx, args.ID, args.Host, true)
	if err != nil {
		return nil, err
	}
	var in bbSuspectsIn
	if err := b.bbRequest(ctx, opSuspects, target.ID, body, &in); err != nil {
		return nil, err
	}
	out := append([]BlackboxSuspect{}, capSlice(in.Suspects, bbSuspectsMax)...)
	for i := range out {
		s := &out[i]
		s.ID, s.Title, s.Verdict, s.Why, s.Key, s.Reason = cleanText(s.ID), cleanText(s.Title), cleanText(s.Verdict), cleanText(s.Why), cleanText(s.Key), cleanText(s.Reason)
		// An older app sends no count; a list this reader cuts is said to be cut.
		s.EvidenceTotal = max(s.EvidenceTotal, len(s.Evidence))
		s.EvidenceCut = s.EvidenceCut || len(s.Evidence) > bbSuspectsMaxEvidence
		s.Evidence = append([]BlackboxSuspectEvidence{}, capSlice(s.Evidence, bbSuspectsMaxEvidence)...)
		for j := range s.Evidence {
			e := &s.Evidence[j]
			e.T, e.Collection, e.Key, e.Say = e.T.UTC(), cleanText(e.Collection), cleanText(e.Key), cleanText(e.Say)
		}
		s.Collections = append([]string{}, capSlice(s.Collections, bbSuspectsMaxEvidence)...)
	}
	links := append([]BlackboxSuspectLink{}, capSlice(in.Links, bbSuspectsMax)...)
	for i := range links {
		l := &links[i]
		l.A, l.B, l.Minute, l.Say = cleanText(l.A), cleanText(l.B), l.Minute.UTC(), cleanText(l.Say)
	}
	ruledOut := []string{}
	for _, id := range capSlice(in.RuledOut, bbSuspectsMax) {
		ruledOut = append(ruledOut, cleanText(id))
	}
	res := map[string]any{
		"links": links, "ruledOut": ruledOut,
		"id": target.ID, "start": in.Start.UTC(), "end": in.End.UTC(), "compareStart": in.CompareStart.UTC(), "compareEnd": in.CompareEnd.UTC(), "timeZone": "UTC",
		"onset": utcPtr(in.Onset), "suspects": out, "state": bbCleanState(in.State),
		"read": BlackboxRead{Files: in.Read.Files, Samples: in.Read.Samples, Torn: in.Read.Torn, DroppedCount: len(in.Read.Dropped), MissingCount: len(in.Read.Missing)},
		"note": "Times are RFC3339 UTC. A named suspect is a place to look, never a proven cause: the order in time and the shared key are what the recording shows. ruled_out means what the suspect needs was read in full and showed nothing (missing or partial data is never a rule-out); cannot_tell is never quiet. Keys and sentences hold names written by the monitored host.",
	}
	if name := b.bbNameOf(target); name != "" {
		res["hostName"] = name
	}
	return res, nil
}
