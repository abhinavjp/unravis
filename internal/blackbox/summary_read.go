package blackbox

import (
	"context"
	"io"
	"maps"
	"slices"
	"strings"
	"time"
	"unsafe"
)

// MinuteHour is one hour of a minute-resolution read that was folded from the raw samples, and why its stored summary was
// not used (one of the Summary* words).
type MinuteHour struct {
	Hour   time.Time `json:"hour"`
	Reason string    `json:"reason"`
}

// MinuteReport says what a minute-resolution read rests on.
type MinuteReport struct {
	// From and To are the window that was answered: the asked window widened to whole minutes.
	From, To time.Time
	// SummaryHours counts the hours answered from a stored summary, RawHours lists the hours folded from the raw samples.
	SummaryHours int
	RawHours     []MinuteHour
	// Samples is how many samples each minute of the window holds (T and Count only), oldest first. A minute with none is
	// not in it: nothing was recorded then.
	Samples []MinuteBin
	// Raw is what the raw reads of RawHours reported (torn, dropped, missing or corrupt files, a newer format).
	Raw ReadReport
	// CoveredFrom is the time from which the answer is complete; later than From when the file cap, or the cap on hours
	// folded from raw samples, left the oldest hours out (Limited). Ask again with To = CoveredFrom for the rest.
	CoveredFrom time.Time
	Limited     bool
	// Busy is the busiest-processes list of the hours that were read (BusyProcess; at most BusyByCPU by CPU peak plus
	// BusyByMemory by memory). It speaks for whole hours: an hour the window only touches counts in full. Empty when the
	// recording holds no process rows in those hours.
	Busy []BusyProcess
	// StepMinutes is the bucket width of the answer's bins when it is wider than one minute (MinuteReadOptions.StepMinutes).
	StepMinutes int
}

// ReadMinuteRollup answers [from, to) at one-minute resolution: per figure, the count, sum, lowest, highest, first and last
// of each minute that holds a sample. An hour whose stored summary is of the recording as the manifest has it is answered
// from that summary; any other hour (no summary, a damaged or older one, the hour being written, an hour the recorder would
// not summarize) is folded from its raw samples by the same fold, and the report names it with the reason. Both ways give
// the same numbers. A minute nothing was recorded in is absent, never zero. now is the reader's clock, used only to tell an
// hour that is still being written from one whose summary is missing.
func ReadMinuteRollup(ctx context.Context, src Source, m Manifest, from, to, now time.Time) (Rollup, MinuteReport, error) {
	return ReadMinuteRollupWith(ctx, src, m, from, to, now, MinuteReadOptions{})
}

// MinuteReadOptions narrows a minute-resolution read.
type MinuteReadOptions struct {
	// RawHours is how many hours with no usable stored summary the read works out from their raw samples before it stops
	// and says so (Limited, CoveredFrom); 0 means MaxMinuteRawHours. A caller that wants a quick first answer from what is
	// stored asks for a small number: on a recorder that keeps no summaries the read then costs those few hours, not a day.
	RawHours int
	// StepMinutes is the bucket width the caller merges the answer to. When one-minute bins of the window do not fit the read's
	// memory bound, they are held at this width instead of leaving the oldest hours out (MinuteReport.StepMinutes says so).
	// 0 keeps one-minute bins.
	StepMinutes int
}

// ReadMinuteRollupWith is ReadMinuteRollup with options.
func ReadMinuteRollupWith(ctx context.Context, src Source, m Manifest, from, to, now time.Time, opt MinuteReadOptions) (Rollup, MinuteReport, error) {
	rawHours := MaxMinuteRawHours
	if opt.RawHours > 0 && opt.RawHours < rawHours {
		rawHours = opt.RawHours
	}
	from = from.UTC().Truncate(time.Minute)
	if t := to.UTC().Truncate(time.Minute); t.Before(to) {
		to = t.Add(time.Minute)
	} else {
		to = t
	}
	rep := MinuteReport{From: from, To: to, CoveredFrom: from}
	coarse := 0 // the bucket width in minutes the bins are held at, once one-minute bins no longer fit (opt.StepMinutes)
	all := make([]FileEntry, 0, len(m.Files))
	listed := make(map[string]bool, len(m.Files))
	for _, f := range m.Files {
		if !listed[f.Name] { // a file a damaged manifest lists twice is read once
			listed[f.Name] = true
			all = append(all, f)
		}
	}
	sortFiles(all)
	var names []int // indexes into all, oldest first
	for i, f := range all {
		if f.Hour.Before(to) && f.Hour.Add(time.Hour).After(from) {
			names = append(names, i)
		}
	}
	leftOut := func(f FileEntry) {
		rep.Limited = true
		if end := f.Hour.Add(time.Hour); end.After(to) {
			rep.CoveredFrom = to
		} else if end.After(rep.CoveredFrom) {
			rep.CoveredFrom = end
		}
	}
	if len(names) > MaxReadFiles {
		leftOut(all[names[len(names)-MaxReadFiles-1]])
		rep.Raw.Capped, rep.Raw.OmittedFiles = true, len(names)-MaxReadFiles
		names = names[len(names)-MaxReadFiles:]
	}
	// One decoded summary is kept at a time: the hour before a raw-folded hour is loaded for its seed and is the next hour
	// of the walk, so it is not read twice, and no older one stays in memory.
	var keptName string
	var kept minuteLoaded
	load := func(f FileEntry) (minuteLoaded, error) {
		if keptName == f.Name {
			return kept, nil
		}
		var l minuteLoaded
		rc, err := src.OpenFile(ctx, SummaryNameOf(f.Name))
		switch {
		case err == nil:
			data, rerr := io.ReadAll(io.LimitReader(rc, summaryMaxBytes+1))
			rc.Close() //nolint:errcheck,gosec // a file opened for reading: nothing to lose on close
			if rerr != nil {
				l.reason = SummaryUnreadable
			} else if l.sum, err = decodeSummary(data); err != nil {
				l.sum, l.reason = nil, SummaryDamaged
			}
		case ctx.Err() != nil:
			return l, readErr(ReadUnreachable, "The read was cancelled.", ctx.Err())
		case KindOf(err) == ReadNotFound:
			l.reason = SummaryMissing
			if now.Before(f.Hour.Add(time.Hour + SummaryGrace)) {
				l.reason = SummaryNotFinished
			}
		default:
			l.reason = SummaryUnreadable
		}
		keptName, kept = f.Name, l
		return l, nil
	}
	// Each hour is merged into the answer as it is loaded and then let go, newest first, so what is held is the answer and
	// one hour. The answer itself is bounded: once it holds minuteRollupBudget bytes of bins the older hours are left out
	// and named through Limited and CoveredFrom, as with the file cap.
	out := make(Rollup)
	busy := map[string]*BusyProcess{}
	var held int64
	var counts [][]MinuteBin // per hour, newest hour first
	merge := func(r Rollup, samples []MinuteBin) {
		// Only the minutes of the window are kept, and only then widened: a wide bucket must not hold a reading outside it.
		in1 := make(Rollup, len(r))
		for key, fig := range r {
			cut := &RollupFigure{Percentile: fig.Percentile, Entity: fig.Entity, Bins: make([]MinuteBin, 0, len(fig.Bins))}
			for _, b := range fig.Bins {
				if !b.T.Before(from) && b.T.Before(to) {
					cut.Bins = append(cut.Bins, b)
				}
			}
			if len(cut.Bins) > 0 {
				in1[key] = cut
			}
		}
		if coarse > 0 {
			in1 = MergeRollup(in1, coarse)
		}
		for key, fig := range in1 {
			dst := out[key]
			if dst == nil {
				dst = &RollupFigure{Percentile: fig.Percentile, Entity: fig.Entity}
				out[key] = dst
			}
			dst.Bins = append(dst.Bins, fig.Bins...)
			held += int64(len(fig.Bins)) * minuteBinBytes
		}
		var in []MinuteBin
		for _, b := range samples {
			if !b.T.Before(from) && b.T.Before(to) {
				in = append(in, b)
			}
		}
		counts = append(counts, in)
	}
	for k := len(names) - 1; k >= 0; k-- {
		i := names[k]
		f := all[i]
		if held >= minuteRollupBudget && coarse == 0 && opt.StepMinutes > 1 {
			// Before an hour is left out, hold what is read at the width the caller draws anyway (BL-1540): a 7-day window
			// of a busy recorder then fits whole.
			coarse = opt.StepMinutes
			out, held = widen(out, coarse), 0
			for _, fig := range out {
				held += int64(len(fig.Bins)) * minuteBinBytes
			}
		}
		if held >= minuteRollupBudget {
			leftOut(f)
			rep.Raw.OmittedFiles += k + 1
			break
		}
		var prev *FileEntry
		if i > 0 {
			prev = &all[i-1]
		}
		l, err := load(f)
		if err != nil {
			return nil, rep, err
		}
		reason := l.reason
		if reason == "" {
			reason = summaryUsable(l.sum.Header, f, prev)
		}
		if reason == "" {
			rep.SummaryHours++
			merge(l.sum.Rollup, l.sum.Samples)
			busyMerge(busy, f.Hour, l.sum.Header.Procs)
			keptName, kept = "", minuteLoaded{}
			continue
		}
		if len(rep.RawHours) >= rawHours {
			leftOut(f)
			rep.Raw.OmittedFiles += k + 1
			break
		}
		one := m
		one.Files = []FileEntry{f}
		samples, rr, err := ReadSamplesWith(ctx, src, one, f.Hour, f.Hour.Add(time.Hour), ReadOptions{})
		if err != nil {
			return nil, rep, err
		}
		if rr.Limited {
			leftOut(f) // not even this one hour fitted a read: it is not answered in part
			rep.Raw.OmittedFiles += k + 1
			break
		}
		var seed *rollupSeed
		if prev != nil {
			if seed, err = minuteSeed(ctx, src, m, *prev, load); err != nil {
				return nil, rep, err
			}
		}
		rep.Raw.Files += rr.Files
		rep.Raw.Samples += rr.Samples
		rep.Raw.Torn = append(rep.Raw.Torn, rr.Torn...)
		rep.Raw.Dropped = append(rep.Raw.Dropped, rr.Dropped...)
		rep.Raw.Missing = append(rep.Raw.Missing, rr.Missing...)
		rep.Raw.Corrupt = append(rep.Raw.Corrupt, rr.Corrupt...)
		rep.Raw.Newer = rep.Raw.Newer || rr.Newer
		folder := newRollupFolder(seed)
		var hourCounts []MinuteBin
		var spacing sampleSpacing
		for j := range samples {
			folder.add(&samples[j])
			spacing.add(samples[j].T)
			minute := samples[j].T.UTC().Truncate(time.Minute)
			if n := len(hourCounts); n > 0 && hourCounts[n-1].T.Equal(minute) {
				hourCounts[n-1].Count++
			} else {
				hourCounts = append(hourCounts, MinuteBin{T: minute, Count: 1})
			}
		}
		// A recorder that samples every 30 s or slower builds no summary and leaves no file that says so: the hour itself, or
		// the interval the recorder is set to, tells it from a summary that is only missing.
		if reason == SummaryMissing && (spacing.isSlow() || time.Duration(m.IntervalSeconds)*time.Second >= summarySlowInterval) {
			reason = SummarySlow
		}
		rep.RawHours = append(rep.RawHours, MinuteHour{Hour: f.Hour, Reason: reason})
		merge(folder.rollup, hourCounts)
		busyMerge(busy, f.Hour, folder.busy.top())
	}
	rep.Busy = busyMerged(busy)
	slices.Reverse(rep.RawHours)
	slices.Reverse(rep.Raw.Torn)
	slices.Reverse(rep.Raw.Dropped)
	slices.Reverse(rep.Raw.Missing)
	slices.Reverse(rep.Raw.Corrupt)
	rep.Raw.CoveredFrom = rep.CoveredFrom
	// The hours came newest first, each with its minutes oldest first. Every hour that was merged lies after CoveredFrom
	// (the walk stops at the first hour it leaves out).
	if coarse > 0 {
		out, rep.StepMinutes = widen(out, coarse), coarse
	} else {
		for _, fig := range out {
			slices.SortStableFunc(fig.Bins, func(a, b MinuteBin) int { return a.T.Compare(b.T) })
		}
	}
	unifyPoolSpelling(out)
	for p := len(counts) - 1; p >= 0; p-- {
		rep.Samples = append(rep.Samples, counts[p]...)
	}
	return out, rep, nil
}

// widen puts each figure's bins, appended newest hour first, in time order and merges them to step minutes. A bucket two
// hours share is joined oldest first, so its First and Last are those of the readings.
func widen(r Rollup, step int) Rollup {
	for _, fig := range r {
		slices.Reverse(fig.Bins) // equal times: the older hour's part, appended later, comes first
		slices.SortStableFunc(fig.Bins, func(a, b MinuteBin) int { return a.T.Compare(b.T) })
	}
	return MergeRollup(r, step)
}

// minuteBinBytes is what one minute of one figure holds in memory.
const minuteBinBytes = int64(unsafe.Sizeof(MinuteBin{}))

// MaxMinuteRollupBytes bounds the bins one minute-resolution read holds (about 1.7 million minutes of figures). A read that
// would hold more answers its newest hours and says so through Limited and CoveredFrom.
const MaxMinuteRollupBytes = 128 << 20

// minuteRollupBudget is MaxMinuteRollupBytes; a variable so a test can lower it.
var minuteRollupBudget = int64(MaxMinuteRollupBytes)

// unifyPoolSpelling gives each application pool one spelling across the hours of a read, compared without letter case, as
// one fold of the raw samples does: each hour was folded on its own, so "ApiPool" in one hour and "apipool" in the next
// would be two lines. The spelling of the oldest minute wins. The figures of a pool are "http.<pool>.<field>".
func unifyPoolSpelling(out Rollup) {
	type spelling struct {
		name  string
		first time.Time
	}
	pick := map[string]spelling{}
	several := false
	poolOf := func(key string) (pool, field string, ok bool) {
		rest, isHTTP := strings.CutPrefix(key, "http.")
		dot := strings.LastIndexByte(rest, '.')
		if !isHTTP || dot <= 0 {
			return "", "", false
		}
		return rest[:dot], rest[dot:], true
	}
	for _, key := range slices.Sorted(maps.Keys(out)) {
		pool, _, ok := poolOf(key)
		if !ok || len(out[key].Bins) == 0 {
			continue
		}
		first, low := out[key].Bins[0].T, strings.ToLower(pool)
		was, seen := pick[low]
		several = several || seen && was.name != pool
		if !seen || first.Before(was.first) {
			pick[low] = spelling{pool, first}
		}
	}
	if !several {
		return
	}
	for _, key := range slices.Sorted(maps.Keys(out)) {
		pool, field, ok := poolOf(key)
		if !ok {
			continue
		}
		want, known := pick[strings.ToLower(pool)]
		if !known || want.name == pool {
			continue
		}
		to := "http." + want.name + field
		if dst := out[to]; dst != nil {
			dst.Bins = append(dst.Bins, out[key].Bins...)
			slices.SortStableFunc(dst.Bins, func(a, b MinuteBin) int { return a.T.Compare(b.T) })
		} else {
			out[to] = out[key]
		}
		delete(out, key)
	}
}

// minuteLoaded is one summary file as a read found it: decoded, or the reason it could not be.
type minuteLoaded struct {
	sum    *hourSummary
	reason string
}

// minuteSeed is the newest sample of the recording before a raw-folded hour, so its first network rate is the one a stored
// summary holds: from that recording's summary when it is of the file as it is now, else from its raw samples. A recording
// that cannot be read gives no seed: the first rate of the hour is then absent, not guessed.
func minuteSeed(ctx context.Context, src Source, m Manifest, prev FileEntry, load func(FileEntry) (minuteLoaded, error)) (*rollupSeed, error) {
	l, err := load(prev)
	if err != nil {
		return nil, err
	}
	if l.sum != nil && l.sum.Header.Src.Name == prev.Name && l.sum.Header.Src.Bytes == prev.Bytes && l.sum.Header.Tail != nil {
		return l.sum.Header.Tail, nil
	}
	m.Files = []FileEntry{prev}
	samples, rr, err := ReadSamplesWith(ctx, src, m, prev.Hour, prev.Hour.Add(time.Hour), ReadOptions{})
	if err != nil {
		return nil, err
	}
	if len(samples) == 0 || rr.Limited {
		return nil, nil
	}
	last := samples[len(samples)-1]
	return &rollupSeed{T: last.T, Run: last.Run, NetIn: last.NetIn, NetOut: last.NetOut}, nil
}
