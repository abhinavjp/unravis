// The Coverage window read (BL-1005): which minutes of a chosen window hold a record of each kind of data. It reads the same
// recording files as the charts, a few hours at a time so only record times are ever held, and judges them with the shared
// rules of internal/blackbox/coverage. The MCP tool blackbox_get_coverage asks this route, so the screen, the command line and
// the AI tool cannot disagree. Read only; nothing is collected for it.
package server

import (
	"context"
	"net/http"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	"api-audit-explorer/internal/stall"
)

// bbCoverageChunk is how much of a window is read at once, so a month of samples is never held in memory.
const bbCoverageChunk = 6 * time.Hour

type bbCoverageWindowBody struct {
	From        time.Time  `json:"from"`
	To          time.Time  `json:"to"`
	CompareFrom *time.Time `json:"compareFrom,omitempty"`
	CompareTo   *time.Time `json:"compareTo,omitempty"`
}

type bbCoverageProblem struct {
	Code string `json:"code"`
	Say  string `json:"say"`
}

type bbCoverageWindowAnswer struct {
	Earliest          *time.Time             `json:"earliest,omitempty"`
	MaxWindowDays     int                    `json:"maxWindowDays"`
	Investigation     *coverage.WindowResult `json:"investigation,omitempty"`
	Comparison        *coverage.WindowResult `json:"comparison,omitempty"`
	ComparisonMissing string                 `json:"comparisonMissing,omitempty"`
	Problem           *bbCoverageProblem     `json:"problem,omitempty"`
	// Copy is set only for a saved copy pulled from a server.
	Copy *coverage.Copy `json:"copy,omitempty"`
}

func (h *handler) bbCoverageWindow(w http.ResponseWriter, r *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	w = lateAnswer{w}
	b := h.bb
	var body bbCoverageWindowBody
	if !decodeJSON(w, r, &body) {
		writeError(w, http.StatusBadRequest, "Request validation failed.")
		return
	}
	if (body.CompareFrom == nil) != (body.CompareTo == nil) {
		writeError(w, http.StatusBadRequest, "Request validation failed.")
		return
	}
	e, err := b.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	ctx, cancel := stall.With(r.Context(), bbReadTimeout)
	defer cancel()
	src, err := b.source(e)
	var rd blackbox.Reading
	if err == nil {
		rd, err = blackbox.ProbeSource(ctx, src, b.now)
	}
	if err != nil {
		failFromLook(w, bbLook{Err: err, State: blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: err})})
		return
	}
	now := b.now().UTC()
	var keep *int
	if rd.Status != nil && rd.Status.KeepDays > 0 {
		keep = &rd.Status.KeepDays
	}
	earliest := rd.Manifest.FirstSample
	ans := bbCoverageWindowAnswer{Earliest: earliest, MaxWindowDays: coverage.MaxWindowDays(keep, earliest, now), Copy: b.copyOf(e, rd.Manifest.LastSample)}
	spans := []coverage.Span{{From: body.From.UTC(), To: body.To.UTC()}}
	if body.CompareFrom != nil {
		spans = append(spans, coverage.Span{From: body.CompareFrom.UTC(), To: body.CompareTo.UTC()})
	}
	for _, s := range spans {
		if code, say := coverage.CheckWindow(s.From, s.To, keep, earliest, now); code != "" {
			ans.Problem = &bbCoverageProblem{Code: code, Say: say}
			writeJSON(w, http.StatusOK, ans, maxResponseBytes)
			return
		}
	}
	clockAhead := rd.Manifest.LastSample != nil && coverage.ClockAhead(*rd.Manifest.LastSample, now)
	for i, s := range spans {
		res := bbJudgeCoverageSpan(ctx, src, rd.Manifest, s, now, clockAhead, ans.Copy)
		if i == 0 {
			ans.Investigation = &res
			continue
		}
		ans.Comparison = &res
		if coverage.ComparisonMissing(s, earliest) {
			ans.ComparisonMissing = coverage.ComparisonMissingSentence(*earliest)
		}
	}
	writeJSON(w, http.StatusOK, ans, maxResponseBytes)
}

// bbJudgeCoverageSpan reads one span of the recording and judges it, as the Coverage window answers it: the record times of each kind
// (bbCoverageTimes, by coverage.SampleKinds) judged by coverage.JudgeWindow.
func bbJudgeCoverageSpan(ctx context.Context, src blackbox.Source, m blackbox.Manifest, s coverage.Span, now time.Time, clockAhead bool, saved *coverage.Copy) coverage.WindowResult {
	var pulled *time.Time
	if saved != nil {
		pulled = &saved.PulledThrough
	}
	times, truncated, unread := bbCoverageTimes(ctx, src, m, s.From, s.To)
	return coverage.JudgeWindow(coverage.WindowInput{
		From: s.From, To: s.To, Now: now, Earliest: m.FirstSample, IntervalSeconds: m.CadenceSeconds(),
		Times: times.Kinds, Truncated: truncated, Unread: unread, ClockAhead: clockAhead, PulledThrough: pulled,
		SampleTimes: times.Samples, Failed: times.Failed, Absent: times.Absent, Removed: bbRemovedSpans(m),
	})
}

// bbCoverageTimes collects, for [from, to), the record times of each kind of data. truncated is true when any part of the
// sample files could not be read and unread names a kind whose own files could not be, so a missing minute there reads
// "cannot tell" and never "not recorded".
// bbCoverageRecorded is what one read of [from, to) found: the record times per kind, the time of every sample (the recorder was running), and
// per kind the times of samples that named its group in Missing (it was tried and failed).
type bbCoverageRecorded struct {
	Kinds   map[string][]int64
	Samples []int64
	Failed  map[string][]int64
	// Absent is, per kind, the times of samples whose absent list names its group (not applicable on this PC).
	Absent map[string][]int64
}

// bbRemovedSpans is the manifest's ledger of removed hours as coverage spans.
func bbRemovedSpans(m blackbox.Manifest) []coverage.Span {
	out := make([]coverage.Span, 0, len(m.Removed))
	for _, r := range m.Removed {
		out = append(out, coverage.Span{From: r.From.UTC(), To: r.To.UTC()})
	}
	return out
}

func bbCoverageTimes(ctx context.Context, src blackbox.Source, m blackbox.Manifest, from, to time.Time) (rec bbCoverageRecorded, truncated bool, unread map[string]bool) {
	times, unread := map[string][]int64{}, map[string]bool{}
	rec.Kinds, rec.Failed, rec.Absent = times, map[string][]int64{}, map[string][]int64{}
	rec.Samples = []int64{}
	add := func(kind string, t time.Time) { times[kind] = append(times[kind], t.UnixMilli()) }
	for start := from; start.Before(to); start = start.Add(bbCoverageChunk) {
		end := start.Add(bbCoverageChunk)
		if end.After(to) {
			end = to
		}
		samples, rep, err := blackbox.ReadSamples(ctx, src, m, start, end)
		if err != nil || rep.Limited || rep.Capped || len(rep.Dropped) > 0 || len(rep.Corrupt) > 0 || rep.Newer {
			truncated = true
		}
		for _, s := range samples {
			rec.Samples = append(rec.Samples, s.T.UnixMilli())
			for _, w := range s.Missing {
				if kind, ok := coverage.MissingKind(w); ok {
					rec.Failed[kind] = append(rec.Failed[kind], s.T.UnixMilli())
				}
			}
			for _, w := range s.Absent {
				if kind, ok := coverage.AbsentKind(w); ok {
					rec.Absent[kind] = append(rec.Absent[kind], s.T.UnixMilli())
				}
			}
			for _, kind := range coverage.FailedKinds(&s) {
				rec.Failed[kind] = append(rec.Failed[kind], s.T.UnixMilli())
			}
			for _, kind := range coverage.SampleKinds(&s) {
				add(kind, s.T)
			}
		}
		// SQL is what the SQL service read from the server itself. The host's own SQL counters are not a record that SQL was read.
		sql, sr, err := blackbox.ReadSQLSamplesFor(ctx, src, start, end, nil)
		if err != nil || sr.Unsupported || sr.Locked || sr.Limited || sr.Dropped > 0 || sr.Corrupt > 0 || sr.Newer {
			unread[coverage.TypeSQL] = true
		}
		for _, s := range sql {
			add(coverage.TypeSQL, s.T)
		}
		if ctx.Err() != nil {
			return rec, true, unread
		}
	}
	return rec, truncated, unread
}
