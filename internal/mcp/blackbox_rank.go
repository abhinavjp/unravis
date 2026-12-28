package mcp

import (
	"time"

	"api-audit-explorer/internal/bbrank"
)

// What the tools say about rank (BL-1012). One text for both doors.
const (
	bbRankDoc = "true also gives ranked, two short lists of at most 10 figures: changedFirst (which figures started to change earliest) and changedMost (which changed most against their own normal level), each with at (the minute it started), normal, peak, unit, recordId and says (one plain sentence). " +
		"They show order and size, not cause. The figures of the SQL Server service join only when a group sqlDmv or sqlDmv.* is asked for: figures of the whole instance or of a fixed kind such as a wait type, never of one query, session, database or job, and never deadlock events. A SQL Server wait type that was idle before the window cannot be ranked by its wait time (only the 20 longest are kept, so it has no normal level); look at the counts of waiting tasks. SQL Server figures that count, once a minute, what happened since the reading before have an empty minute about once an hour, when the service reconnects, so their start can be up to 3 minutes late. The window must be 20 minutes to 24 hours. ranked.basis.normalIs says what normal is: before-window (the same length of time just before the window), chosen-window (compareFrom and compareTo) or start-of-window (its first quarter, when too little was recorded before). " +
		"ranked.basis.normalMinutesWithReadings says how many minutes of that time hold readings. A figure changed when it reached twice or half its normal level; for a percentage, 10 percentage points above or below is enough. ranked.notTestable counts figures that changed but that the rule cannot judge (a small normal level cannot fall far enough; ranked.unranked names them). ranked.notLookedAt says what the lists leave out. If both are empty, ranked.emptyReason and ranked.note say why; a read that a cap stopped is never ranked in part."
	bbCompareFromDoc = "With rank: start of the time that counts as normal, for example a quiet hour or the same hour yesterday. RFC3339 with a zone, goes with compareTo. Left out: the same length of time just before the window."
	bbCompareToDoc   = "With rank: end of the time that counts as normal. RFC3339 with a zone, 10 minutes to 24 hours after compareFrom, and not inside the window."
)

// bbRankSentence caps a sentence of the ranked part: the app writes them and none is longer.
const bbRankSentence = 1000

// bbRankRange reads the comparison time of a rank call.
func bbRankRange(start, end time.Time, rank bool, from, to string) (time.Time, time.Time, error) {
	var none time.Time
	if from == "" && to == "" {
		return none, none, nil
	}
	if !rank {
		return none, none, coded(CodeInvalidArguments, "compareFrom and compareTo are for rank true only")
	}
	f, t, err := bbParseRange(from, to)
	if err != nil {
		return none, none, coded(CodeInvalidArguments, "compareFrom and compareTo go together: two RFC3339 times with a zone, the end after the start")
	}
	if words := bbrank.CheckComparison(start, end, f, t); words != "" {
		return none, none, coded(CodeInvalidArguments, words)
	}
	return f.UTC(), t.UTC(), nil
}

// bbRankedOut passes the app's ranked part on. Nothing is worked out again: texts are cleaned like the lines', and the record id is the
// one the line itself has in this answer.
func bbRankedOut(id string, in *bbrank.Ranked) *bbrank.Ranked {
	out := *in
	say := func(s string) string { return cleanTextTo(s, bbRankSentence) }
	words := func(in []string) []string {
		var out []string
		for _, s := range capSlice(in, 100) {
			out = append(out, cleanText(s))
		}
		return out
	}
	list := func(l bbrank.List) bbrank.List {
		items := make([]bbrank.Item, 0, len(l.Items))
		for _, it := range capSlice(l.Items, 10) {
			it.Key, it.Group, it.Label, it.Unit, it.Direction = cleanText(it.Key), cleanText(it.Group), cleanText(it.Label), cleanText(it.Unit), cleanText(it.Direction)
			it.At, it.PeakAt, it.Says = cleanText(it.At), cleanText(it.PeakAt), say(it.Says)
			it.RecordID = id + ":line:" + it.Key
			items = append(items, it)
		}
		l.Items = items
		return l
	}
	out.Basis.NormalIs, out.Basis.Rule, out.Note, out.EmptyReason = cleanText(in.Basis.NormalIs), say(in.Basis.Rule), say(in.Note), cleanText(in.EmptyReason)
	out.LookedAt, out.NotLookedAt = words(in.LookedAt), words(in.NotLookedAt)
	if out.LookedAt == nil {
		out.LookedAt = []string{}
	}
	out.ChangedFirst, out.ChangedMost = list(in.ChangedFirst), list(in.ChangedMost)
	out.Unranked = []bbrank.Unranked{}
	for _, u := range capSlice(in.Unranked, 20) {
		out.Unranked = append(out.Unranked, bbrank.Unranked{Key: cleanText(u.Key), Reason: cleanText(u.Reason)})
	}
	return &out
}
