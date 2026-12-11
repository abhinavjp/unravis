package mcp

import (
	"encoding/json"
	"sort"
	"time"
	"unicode/utf8"

	"api-audit-explorer/internal/audit"
)

// BL-1050: the first screens of the dashboard (Pulse, Where, the overview strip, the operation table, "Traffic and slowness" and "Request
// volume") read these fields of the /api/analyze answer. audit_compare used to drop them; it now returns them, capped, from the same
// audit.Analysis the screen route returns. Nothing is recomputed here: rows are filtered (small counts under suppression), projected (a load
// window keeps its quantiles, not its histogram) and cut to the caps below.
const (
	// MaxRollupRows is the most per-API rollup rows one comparison returns (the busiest by current events; the rest are counted in
	// answerCounts.rollups).
	MaxRollupRows = 100
	// MaxLoadWindows is the most time slots of the load curve (the busiest by request count, shown in time order).
	MaxLoadWindows = 120
	// MaxVolumeBuckets is the most request-volume buckets (the largest by count, shown in time order).
	MaxVolumeBuckets = 200
	// MaxWarnings is the most dashboard warnings returned, each cut to MaxWarningBytes.
	MaxWarnings     = 20
	MaxWarningBytes = 500
	// MaxAnswerFieldBytes bounds the six fields together, measured as JSON. Over it, the largest of the lists loses rows from its end until the
	// whole fits. The answer is sent twice (structured and text), so these bytes count about double against FrameBudget (256 KiB, itself far below the 1 MiB message limit); the cap keeps most of the frame for the ranked groups.
	MaxAnswerFieldBytes = 48 << 10
)

// LoadWindowRow is one time slot of the load curve: the request count and the slot's timing summary (the slot's histogram is not sent).
type LoadWindowRow struct {
	At     time.Time       `json:"at"`
	Count  int64           `json:"count"`
	MeanMs *float64        `json:"meanMs"`
	P50    *audit.Quantile `json:"p50"`
	P95    *audit.Quantile `json:"p95"`
	P99    *audit.Quantile `json:"p99,omitempty"`
}

// AnswerCounts is how many rows each list held before the caps (and, under suppression, after the rows with small counts were left out).
type AnswerCounts struct {
	Rollups       int `json:"rollups"`
	LoadWindows   int `json:"loadWindows"`
	RequestVolume int `json:"requestVolume"`
	Warnings      int `json:"warnings"`
}

// answerFields is what audit_compare adds to its page.
type answerFields struct {
	overview      []audit.OverviewRow
	rollups       []audit.Rollup
	loadWindows   []LoadWindowRow
	requestVolume []audit.VolumeBucket
	timings       []audit.SourceTiming
	warnings      []string
	counts        AnswerCounts
}

// smallAny reports whether any of the counts must not be shown.
func (b *Bridge) smallAny(counts ...int64) bool {
	for _, c := range counts {
		if b.small(c) {
			return true
		}
	}
	return false
}

func (b *Bridge) smallWindow(w audit.OverviewWindow) bool {
	return b.smallAny(w.Events, w.Completed, w.Incomplete, w.Invalid, w.UnknownOutcome, w.ClientErrors, w.ServerErrors)
}

// answerFieldsOf picks the fields of an analysis a host may see. Without suppression every row stays (up to the caps). Under suppression a
// row that rests on a count of 1 to minCohort-1 is left out, and a selection that is small as a whole shows none of the four count lists.
func (b *Bridge) answerFieldsOf(result *audit.Analysis) answerFields {
	out := answerFields{overview: []audit.OverviewRow{}, rollups: []audit.Rollup{}, loadWindows: []LoadWindowRow{}, requestVolume: []audit.VolumeBucket{}, timings: []audit.SourceTiming{}, warnings: []string{}}
	hideCounts := b.suppressing() && b.narrow(result)
	if !hideCounts {
		for _, row := range result.Overview {
			if b.suppressing() && (b.smallWindow(row.OverviewWindow) || b.smallWindow(row.Reference)) {
				continue
			}
			out.overview = append(out.overview, row)
		}
		rollups := make([]audit.Rollup, 0, len(result.Rollups))
		for _, r := range result.Rollups {
			if b.suppressing() && b.smallAny(r.Events, r.Completed, r.Requests, r.Failures, r.Incomplete, r.Pending, r.Invalid,
				r.ReferenceEvents, r.ReferenceCompleted, r.ReferenceRequests, r.ReferenceFailures) {
				continue
			}
			rollups = append(rollups, r)
		}
		out.counts.Rollups = len(rollups)
		sort.SliceStable(rollups, func(i, j int) bool { return rollups[i].Events > rollups[j].Events })
		out.rollups = rollups[:min(len(rollups), MaxRollupRows)]

		windows := make([]LoadWindowRow, 0, len(result.LoadWindows))
		for _, w := range result.LoadWindows {
			if b.suppressing() && b.smallAny(w.Count, w.Timing.Count) {
				continue
			}
			windows = append(windows, LoadWindowRow{At: w.At, Count: w.Count, MeanMs: w.Timing.MeanMs, P50: w.Timing.P50, P95: w.Timing.P95, P99: w.Timing.P99})
		}
		out.counts.LoadWindows = len(windows)
		out.loadWindows = busiest(windows, MaxLoadWindows, func(w LoadWindowRow) int64 { return w.Count }, func(a, c LoadWindowRow) bool { return a.At.Before(c.At) })

		volume := make([]audit.VolumeBucket, 0, len(result.RequestVolume))
		for _, v := range result.RequestVolume {
			if b.suppressing() && b.small(v.Count) {
				continue
			}
			volume = append(volume, v)
		}
		out.counts.RequestVolume = len(volume)
		out.requestVolume = busiest(volume, MaxVolumeBuckets, func(v audit.VolumeBucket) int64 { return v.Count }, func(a, c audit.VolumeBucket) bool {
			if !a.At.Equal(c.At) {
				return a.At.Before(c.At)
			}
			if a.Controller != c.Controller {
				return a.Controller < c.Controller
			}
			return a.Action < c.Action
		})
	}
	out.timings = append(out.timings, result.Timings...)
	out.counts.Warnings = len(result.Warnings)
	for _, w := range result.Warnings[:min(len(result.Warnings), MaxWarnings)] {
		out.warnings = append(out.warnings, cutBytes(w, MaxWarningBytes))
	}
	out.fit(MaxAnswerFieldBytes)
	return out
}

// busiest keeps the n rows with the largest weight (earlier rows win a tie) and returns them in the order less gives.
func busiest[T any](rows []T, n int, weight func(T) int64, less func(a, b T) bool) []T {
	if len(rows) <= n {
		sort.SliceStable(rows, func(i, j int) bool { return less(rows[i], rows[j]) })
		return rows
	}
	kept := append([]T(nil), rows...)
	sort.SliceStable(kept, func(i, j int) bool { return weight(kept[i]) > weight(kept[j]) })
	kept = kept[:n]
	sort.SliceStable(kept, func(i, j int) bool { return less(kept[i], kept[j]) })
	return kept
}

// cutBytes cuts s to at most n bytes without splitting a character.
func cutBytes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// size is the JSON size of the six fields.
func (a *answerFields) size() int {
	raw, err := json.Marshal(map[string]any{"overview": a.overview, "rollups": a.rollups, "loadWindows": a.loadWindows, "requestVolume": a.requestVolume, "timings": a.timings, "warnings": a.warnings, "answerCounts": a.counts})
	if err != nil {
		return 1 << 30
	}
	return len(raw)
}

// fit drops rows from the end of the largest list until the fields are within limit bytes. The rollups are ranked by events, so what is lost
// is their quietest end; the other lists lose their latest rows; answerCounts still says how many rows there were.
func (a *answerFields) fit(limit int) {
	for a.size() > limit {
		type list struct {
			size int
			cut  func()
		}
		measure := func(v any) int { raw, _ := json.Marshal(v); return len(raw) }
		lists := []list{
			{measure(a.rollups), func() { a.rollups = a.rollups[:len(a.rollups)/2] }},
			{measure(a.loadWindows), func() { a.loadWindows = a.loadWindows[:len(a.loadWindows)/2] }},
			{measure(a.requestVolume), func() { a.requestVolume = a.requestVolume[:len(a.requestVolume)/2] }},
			{measure(a.timings), func() { a.timings = a.timings[:len(a.timings)/2] }},
			{measure(a.warnings), func() { a.warnings = a.warnings[:len(a.warnings)/2] }},
			{measure(a.overview), func() { a.overview = a.overview[:len(a.overview)/2] }},
		}
		best := 0
		for i, l := range lists {
			if l.size > lists[best].size {
				best = i
			}
		}
		lists[best].cut()
	}
}

// addTo puts the fields on an audit_compare page.
func (a answerFields) addTo(page map[string]any) {
	page["overview"] = a.overview
	page["rollups"] = a.rollups
	page["loadWindows"] = a.loadWindows
	page["requestVolume"] = a.requestVolume
	page["timings"] = a.timings
	page["warnings"] = a.warnings
	page["answerCounts"] = a.counts
}
