package server

import (
	"maps"
	"math"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/figures"
	"api-audit-explorer/internal/stall"
)

// Minute resolution of the series route (BL-1009). Asked with "resolution": "minute" or a number of minutes 1 to 60, or with
// "auto" on a window over 2 hours (blackbox.ParseResolution, the one parser of every door), the lines are built from the
// per-minute summaries the recorder keeps beside its hourly recordings (blackbox.ReadMinuteRollup), merged to buckets of the
// asked number of minutes, or wider when the asked points do not fit the window (the answer says the step it used).
// There is no "still running" answer (decision D-3): the read answers with what fits and says in coveredFrom how far it got. An hour with no usable summary is folded from its raw samples by the same fold, and the
// answer names it with the reason: the numbers are the same either way, only the cost differs. Without "resolution" (or with
// "raw") the route answers exactly as before; this file is not reached.
//
// A minute answer carries the lines, the gaps and the recorder's markers. It carries no process list, event counts, crash
// dumps, group cover or SQL service part: those are read from the raw samples (ask with resolution raw). The answer says so
// in summary.notIncluded, so an empty list here is never read as "nothing happened".

const (
	bbResolutionRaw    = "raw"
	bbResolutionMinute = "minute"
)

// bbMinuteNotIncluded is what a minute answer does not carry (see above). Fixed words.
// The three "lines" entries are the lines only the raw answer has: the event counts per level (each is placed at its event's
// own time), the summed SQL Server log counts, and the SQL service's own lines.
var bbMinuteNotIncluded = []string{"groups", "processes", "processStarts", "targetStates", "eventIds", "dumps", "hostBreaks", "sql", "rows", "serviceChanges", "first", "last",
	"lines events.level*", "lines sqlLog.*.count", "lines sqlLog.*.health.*", "lines sqlDmv.*"}

// bbSeriesSummary says what a minute-resolution answer rests on.
type bbSeriesSummary struct {
	// Source is "summary" (every hour came from a stored summary), "raw" (none did), "mixed", or "none" (no recording in the window).
	Source       string `json:"source"`
	SummaryHours int    `json:"summaryHours"`
	// RawHours are the hours folded from the raw samples, oldest first, each with why its stored summary was not used:
	// missing, not-finished (the hour is still being written), damaged, stale, unordered, too-many-figures, too-large,
	// source-damaged, source-newer, unreadable, slow-sampling (sampled every 30 s or slower: no summary is kept) or
	// over-quarter (the summary would take more than a quarter of the recording).
	RawHours []blackbox.MinuteHour `json:"rawHours"`
	// Limited is true when the oldest hours were left out (too many hours had to be folded from raw samples): the answer is
	// complete from coveredFrom, and a call with end = coveredFrom reads the rest.
	Limited bool `json:"limited,omitempty"`
	// StoredOnly is true when the call asked for the stored summaries only: with Limited, the hours before coveredFrom were
	// not looked at (the first of them has no usable summary), and the same call without storedOnly works them out.
	StoredOnly  bool     `json:"storedOnly,omitempty"`
	NotIncluded []string `json:"notIncluded"`
	// BusiestProcesses is the small list the hourly summaries keep in place of per-process lines (decision D-6): the
	// programs with the highest CPU reading (at most 8) and the most memory (at most 5) of the whole hours the window
	// touches, by image name, with peaks only. Empty when those hours hold no process rows.
	BusiestProcesses []blackbox.BusyProcess `json:"busiestProcesses"`
	Say              string                 `json:"say"`
}

// Stored only (BL-1009 P-18): a call with "storedOnly": true wants the quick answer the stored summaries give, as the first
// thing a chart draws while the full read runs. At most bbStoredOnlyRawHours hours with no usable summary are worked out from
// their raw samples (the hour being written never has one, and the hour before it may still be inside its grace time); at
// the next such hour the read stops, and the answer is complete from coveredFrom and says so (summary.limited,
// summary.storedOnly). On a recorder that keeps no summaries the call so costs two hours of samples, never a day of them.
const (
	bbStoredOnlyRawHours = 2
	bbStoredOnlyRefusal  = "Request validation failed. storedOnly goes with a per-minute summary answer: ask with resolution auto on a window over 2 hours, or with 1 to 60 minutes, and without rows, sqlGroups, sqlChecks, shape and viewLines."
)

// bbMinuteCannotHold says whether a call asks for something a minute answer does not carry.
func bbMinuteCannotHold(body bbSeriesBody) bool {
	return body.Rows || len(body.SQLGroups) > 0 || body.SQLChecks || body.Shape != "" || body.ViewLines
}

// bbSeriesMinute answers the series route at minute resolution, in steps of at least minutes.
func (h *handler) bbSeriesMinute(w http.ResponseWriter, r *http.Request, id string, body bbSeriesBody, win bbWindow, minutes int) {
	b := h.bb
	// What a minute answer cannot hold is refused, not silently left out of a call that asked for it.
	if bbMinuteCannotHold(body) {
		writeError(w, http.StatusBadRequest, "Minute resolution answers lines and gaps only: ask without rows, sqlGroups, sqlChecks, shape and viewLines, or with resolution raw.")
		return
	}
	e, err := b.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	ctx, cancel := stall.With(r.Context(), bbReadTimeout)
	defer cancel()
	fail := func(err error) {
		failFromLook(w, bbLook{Err: err, State: blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: err})})
	}
	src, err := b.source(e)
	if err != nil {
		fail(err)
		return
	}
	rd, err := blackbox.ProbeSource(ctx, src, b.now)
	if err != nil {
		fail(err)
		return
	}
	// The end is cut to now as the raw read does it (a recorder whose clock runs ahead still counts).
	end := b.now().UTC()
	if newest := bbNewestSaved(rd.Manifest); newest != nil && newest.After(end) {
		end = newest.Add(time.Second)
	}
	if win.End.After(end) && end.After(win.Start) {
		win.End = end
	}
	var opt blackbox.MinuteReadOptions
	if body.StoredOnly {
		opt.RawHours = bbStoredOnlyRawHours
	}
	// The width the answer is drawn at, so a long window is held at it and not cut short (BL-1540).
	points := bbSeriesPointCount(body.Points, body.Width)
	opt.StepMinutes = bbMinuteStep(int(win.End.Sub(win.Start)/time.Minute), points, minutes)
	rollup, rep, err := blackbox.ReadMinuteRollupWith(ctx, src, rd.Manifest, win.Start, win.End, b.now().UTC(), opt)
	if err != nil {
		fail(err)
		return
	}
	ans := buildBBSeriesMinute(rd.Manifest, rollup, rep, points, max(minutes, rep.StepMinutes))
	if !body.StoredOnly { // BL-821; the stored-only first paint reads no raw files
		b.addLinkPercent(ctx, e, &ans, 0, win.End)
	}
	if body.StoredOnly {
		ans.Summary.StoredOnly = true
		if rep.Limited {
			ans.Summary.Say = bbMinuteSayStoredOnly(ans.Summary)
		}
	}
	ans.State = b.savedState(e, blackbox.DeriveState(blackbox.StateInput{Placed: true, Reading: &rd, Report: &rep.Raw}), rd.Manifest.LastSample)
	covered := rep.CoveredFrom.UTC()
	ans.CoveredFrom, ans.OldestSaved = &covered, bbOldestSaved(rd.Manifest)
	if rd.Status != nil {
		ans.KeepDays = rd.Status.KeepDays
	}
	if body.Rank {
		ans.Ranked = b.bbRank(r.Context(), src, rd.Manifest, id, body, win)
	}
	writeJSON(w, http.StatusOK, ans, maxResponseBytes)
}

// bbMinuteStep is the bucket width in minutes: at least asked, and at most points buckets over the minutes.
func bbMinuteStep(minutes, points, asked int) int {
	step := max(asked, 1)
	if points > 0 && minutes > points*step {
		step = (minutes + points - 1) / points
	}
	return step
}

// buildBBSeriesMinute turns a minute rollup into the series answer: buckets of a whole number of minutes, at least asked
// (1 to 60) and at most points of them over the window, a bucket with no reading absent.
func buildBBSeriesMinute(m blackbox.Manifest, rollup blackbox.Rollup, rep blackbox.MinuteReport, points, asked int) bbSeriesAnswer {
	from := rep.CoveredFrom
	if from.Before(rep.From) {
		from = rep.From
	}
	step := bbMinuteStep(int(rep.To.Sub(from)/time.Minute), points, asked)
	if step > 1 {
		rollup = blackbox.MergeRollup(rollup, step)
	}
	keys := make([]string, 0, len(rollup))
	for k := range rollup {
		keys = append(keys, k)
	}
	dropped := map[string]int{}
	over := func(k string) { dropped[bbSeriesGroupOf(k)]++ }
	keys = bbMinuteKeep(keys, rollup, over)
	// The host's own figures first, then by name.
	sort.Slice(keys, func(i, j int) bool {
		a, c := keys[i], keys[j]
		if ha, hc := !strings.Contains(a, "."), !strings.Contains(c, "."); ha != hc {
			return ha
		}
		if strings.HasPrefix(a, "http.") && strings.HasPrefix(c, "http.") {
			return bbHTTPLess(a, c)
		}
		return a < c
	})
	poolNames := bbHTTPPoolNames(keys)
	lines := make([]bbSeriesLine, 0, len(keys))
	for _, k := range keys {
		fig := rollup[k]
		line := bbSeriesLine{Key: k, Group: bbSeriesGroupOf(k), Label: bbMinuteLabel(k, poolNames), Unit: bbSeriesUnit(k), Points: make([]bbSeriesPoint, 0, len(fig.Bins))}
		if fig.Percentile {
			line.Label += ", highest in the bucket (a percentile is not averaged)"
		}
		state := line.Group == bbServicesGroup && strings.HasSuffix(k, ".state")
		if state {
			// A service state is a code, not a size: the point shows the last one read, as the raw answer does.
			name := strings.TrimSuffix(strings.TrimPrefix(k, bbServicesGroup+"."), ".state")
			line.Unit = "state"
			line.Label = bbServiceLabel(name) + ": state, the last one read in each point (" + bbServiceStateWords() + "); no point means no reading, never stopped"
		}
		for _, bin := range fig.Bins {
			mid := bin.Max // a percentile has no sum: the bucket shows its highest
			switch {
			case state:
				mid = bin.Last
			case !fig.Percentile:
				mid = bin.Sum / float64(bin.Count)
			}
			if math.IsNaN(mid) || math.IsInf(mid, 0) {
				continue
			}
			line.Points = append(line.Points, bbSeriesPoint{float64(bin.T.UnixMilli()), mid, bin.Min, bin.Max})
		}
		lines = append(lines, line)
	}
	lines = bbMinuteIISLogBudget(lines, over)
	ans := bbSeriesAnswer{
		Start: rep.From, End: rep.To, BucketSeconds: step * 60, IntervalSeconds: m.CadenceSeconds(),
		Lines: lines, Groups: []bbSeriesGroupCover{}, Processes: []bbSeriesProc{}, EventIDs: []bbSeriesEventID{}, EventProviders: []bbSeriesEventID{},
		Dumps: []bbSeriesDump{}, Gaps: bbMinuteGaps(m, rep), Markers: []bbSeriesMarker{}, Read: summarize(rep.Raw), Truncated: len(dropped) > 0,
		Resolution: bbResolutionMinute, ResolutionMinutes: step,
	}
	for _, s := range rep.Samples {
		ans.Samples += int(s.Count) //nolint:gosec // a count of samples in one minute
	}
	for g, n := range dropped {
		ans.Dropped = append(ans.Dropped, bbSeriesDropped{Group: g, Lines: n})
	}
	sort.Slice(ans.Dropped, func(i, j int) bool { return ans.Dropped[i].Group < ans.Dropped[j].Group })
	for _, ev := range m.Events {
		if ev.T.Before(rep.From) || ev.T.After(rep.To) {
			continue
		}
		ans.Markers = append(ans.Markers, bbSeriesMarker{T: ev.T.UTC(), Kind: ev.Kind, Detail: ev.Detail})
	}
	sum := &bbSeriesSummary{SummaryHours: rep.SummaryHours, RawHours: rep.RawHours, Limited: rep.Limited, NotIncluded: bbMinuteNotIncluded, BusiestProcesses: rep.Busy}
	if sum.BusiestProcesses == nil {
		sum.BusiestProcesses = []blackbox.BusyProcess{}
	}
	if sum.RawHours == nil {
		sum.RawHours = []blackbox.MinuteHour{}
	}
	switch {
	case rep.SummaryHours > 0 && len(rep.RawHours) > 0:
		sum.Source = "mixed"
	case rep.SummaryHours > 0:
		sum.Source = "summary"
	case len(rep.RawHours) > 0:
		sum.Source = "raw"
	default:
		sum.Source = "none"
	}
	sum.Say = bbMinuteSay(sum)
	ans.Summary = sum
	return ans
}

// bbMinuteKeep picks the lines that fit, as the raw answer does: the ranking of blackbox_series_cap.go fills the
// bbSeriesMaxKeys lines, and the IIS request log and the services have their own limits, so neither takes a line from the
// other groups. over is told each key that does not fit.
func bbMinuteKeep(keys []string, rollup blackbox.Rollup, over func(string)) []string {
	var shared, iisLog, services []bbKeyRank
	for _, k := range keys {
		r := bbKeyRank{tier: bbKeyTier(k, rollup[k].Entity), key: k}
		switch bbSeriesGroupOf(k) {
		case bbIISLogPrefix:
			iisLog = append(iisLog, r)
		case bbServicesGroup:
			services = append(services, r)
		default:
			shared = append(shared, r)
		}
	}
	out := make([]string, 0, len(keys))
	for _, part := range []struct {
		ranks []bbKeyRank
		limit int
	}{{shared, bbSeriesMaxKeys}, {iisLog, bbIISLogMaxKeys}, {services, 2 * bbServicesMaxLines}} {
		sort.Slice(part.ranks, func(i, j int) bool { return part.ranks[i].before(part.ranks[j]) })
		for i, r := range part.ranks {
			if i < part.limit {
				out = append(out, r.key)
			} else {
				over(r.key)
			}
		}
	}
	return out
}

// bbMinuteIISLogBudget keeps the IIS request-log lines under the size the raw answer gives them (bbIISLogByteBudget): the
// least important field of the last sites goes first, and the first bbIISLogFullSites sites keep every line.
func bbMinuteIISLogBudget(lines []bbSeriesLine, over func(string)) []bbSeriesLine {
	field := map[string]int{}
	for i, f := range bbIISLogFields {
		field[f.suffix] = i
	}
	type siteLine struct {
		index, field, size int
		site               uint64
	}
	var own []siteLine
	numbers := map[uint64]bool{}
	total := 0
	for i, l := range lines {
		if l.Group != bbIISLogPrefix {
			continue
		}
		size := bbIISLogLineBytes(l)
		total += size
		site, suffix, perSite := strings.Cut(strings.TrimPrefix(l.Key, bbIISLogPrefix+"."), ".")
		if n, ok := blackbox.IISLogSiteNumber(site); ok && perSite {
			numbers[n] = true
			own = append(own, siteLine{index: i, field: field[suffix], site: n, size: size})
		}
	}
	if total <= bbIISLogByteBudget {
		return lines
	}
	sites := slices.Sorted(maps.Keys(numbers))
	sort.Slice(own, func(i, j int) bool {
		if own[i].field != own[j].field {
			return own[i].field > own[j].field
		}
		return own[i].site > own[j].site
	})
	gone := map[int]bool{}
	for _, l := range own {
		if total <= bbIISLogByteBudget {
			break
		}
		if slices.Index(sites, l.site) < bbIISLogFullSites {
			continue
		}
		total -= l.size
		gone[l.index] = true
		over(lines[l.index].Key)
	}
	out := make([]bbSeriesLine, 0, len(lines))
	for i, l := range lines {
		if !gone[i] {
			out = append(out, l)
		}
	}
	return out
}

// bbMinuteSay is the one sentence a door prints about where the numbers came from.
func bbMinuteSay(s *bbSeriesSummary) string {
	var say string
	switch s.Source {
	case "summary":
		say = "Per-minute summary: every hour was read from the stored summaries."
	case "mixed":
		say = "Per-minute summary: some hours had no usable stored summary and were worked out from the raw samples (same numbers, slower); rawHours lists them with the reason."
	case "raw":
		say = "Per-minute summary: no stored summary could be used, so every hour was worked out from the raw samples (same numbers, slower); rawHours lists them with the reason."
	default:
		say = "Per-minute summary: the recording holds nothing in this window."
	}
	if s.Limited {
		say += " The oldest hours were left out: the answer is complete from coveredFrom."
	}
	return say
}

// bbMinuteSayStoredOnly is the sentence of a stored-only answer that stopped at an hour with no usable summary.
func bbMinuteSayStoredOnly(s *bbSeriesSummary) string {
	if s.SummaryHours == 0 {
		return "Per-minute summary, stored summaries only: none could be used, so only the newest hours were worked out from the raw samples; the answer is complete from coveredFrom. Ask without storedOnly for the rest."
	}
	return "Per-minute summary, stored summaries only: the read stopped at an hour with no usable stored summary; the answer is complete from coveredFrom. Ask without storedOnly for the rest."
}

// bbMinuteLabel is the plain label of a line, from the same tables the raw answer uses.
func bbMinuteLabel(k string, poolNames map[string]string) string {
	if l, ok := bbSeriesLabels[k]; ok {
		return l
	}
	if pool, field, isPool := bbHTTPPoolKey(k); isPool {
		if l, ok := bbHTTPPoolLabel(field, poolNames[pool], nil); ok {
			return l
		}
		return k
	}
	if v, ok := bbVolumeLabel(k); ok {
		return v
	}
	if rest, ok := strings.CutPrefix(k, bbIISLogPrefix+"."); ok {
		// The summary holds the site's number (W3SVC1), not the name the configuration gave it, so the label has only that.
		site, field, perSite := strings.Cut(rest, ".")
		if !perSite {
			for _, g := range bbIISLogGroupLines {
				if g.suffix == rest {
					return g.label
				}
			}
			return k
		}
		for _, f := range bbIISLogFields {
			if f.suffix == field {
				return bbIISLogLabel(f.label, site, "")
			}
		}
		return k
	}
	if rest, ok := strings.CutPrefix(k, bbServicesGroup+"."); ok {
		if name, isRestarts := strings.CutSuffix(rest, ".restarts"); isRestarts {
			return bbServiceLabel(name) + ": times it came up again since the recorder started (a pause and resume is not one; the count starts again at every recorder start)"
		}
	}
	if w := blackbox.SQLLineLabel(k); w != "" {
		return w
	}
	if l, ok := figures.FieldLabel(k); ok {
		return l
	}
	return k
}

// bbMinuteGaps are the gaps the recorder wrote down plus every stretch of the answered window in which no minute holds a
// sample. At this resolution the edges of such a stretch are whole minutes; the recorder's own gaps keep their exact times.
func bbMinuteGaps(m blackbox.Manifest, rep blackbox.MinuteReport) []bbSeriesGap {
	gaps := []bbSeriesGap{}
	from := rep.CoveredFrom
	if from.Before(rep.From) {
		from = rep.From
	}
	for _, g := range m.Gaps {
		if g.To.Before(from) || g.From.After(rep.To) {
			continue
		}
		gaps = append(gaps, bbSeriesGap{From: g.From.UTC(), To: g.To.UTC(), Seconds: g.Seconds, Cause: g.Cause})
	}
	known := len(gaps)
	cadence := max(m.CadenceSeconds(), 60)
	for i := 1; i < len(rep.Samples); i++ {
		prev, next := rep.Samples[i-1].T, rep.Samples[i].T
		if _, isGap := blackbox.GapBetween(prev, next, cadence, blackbox.CauseLate); !isGap {
			continue
		}
		hole := bbSeriesGap{From: prev.Add(time.Minute).UTC(), To: next.UTC(), Cause: blackbox.CauseLate}
		hole.Seconds = int(hole.To.Sub(hole.From) / time.Second)
		covered := false
		for _, g := range gaps[:known] {
			covered = covered || (g.From.Before(hole.To) && g.To.After(hole.From))
		}
		if !covered && hole.Seconds > 0 {
			gaps = append(gaps, hole)
		}
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i].From.Before(gaps[j].From) })
	return gaps
}
