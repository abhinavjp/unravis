package blackbox

import (
	"context"
	"io"
	"slices"
	"time"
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
}

// ReadMinuteRollup answers [from, to) at one-minute resolution: per figure, the count, sum, lowest, highest, first and last
// of each minute that holds a sample. An hour whose stored summary is of the recording as the manifest has it is answered
// from that summary; any other hour (no summary, a damaged or older one, the hour being written, an hour the recorder would
// not summarize) is folded from its raw samples by the same fold, and the report names it with the reason. Both ways give
// the same numbers. A minute nothing was recorded in is absent, never zero. now is the reader's clock, used only to tell an
// hour that is still being written from one whose summary is missing.
func ReadMinuteRollup(ctx context.Context, src Source, m Manifest, from, to, now time.Time) (Rollup, MinuteReport, error) {
	from = from.UTC().Truncate(time.Minute)
	if t := to.UTC().Truncate(time.Minute); t.Before(to) {
		to = t.Add(time.Minute)
	} else {
		to = t
	}
	rep := MinuteReport{From: from, To: to, CoveredFrom: from}
	all := slices.Clone(m.Files)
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
	cache := map[string]minuteLoaded{}
	load := func(f FileEntry) (minuteLoaded, error) {
		if l, ok := cache[f.Name]; ok {
			return l, nil
		}
		var l minuteLoaded
		rc, err := src.OpenFile(ctx, SummaryNameOf(f.Name))
		switch {
		case err == nil:
			data, rerr := io.ReadAll(io.LimitReader(rc, summaryMaxBytes+1))
			rc.Close()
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
		cache[f.Name] = l
		return l, nil
	}
	type part struct {
		rollup  Rollup
		samples []MinuteBin
	}
	var parts []part // newest hour first
	for k := len(names) - 1; k >= 0; k-- {
		i := names[k]
		f := all[i]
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
			parts = append(parts, part{l.sum.Rollup, l.sum.Samples})
			continue
		}
		if len(rep.RawHours) >= MaxMinuteRawHours {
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
		var counts []MinuteBin
		for j := range samples {
			folder.add(&samples[j])
			minute := samples[j].T.UTC().Truncate(time.Minute)
			if n := len(counts); n > 0 && counts[n-1].T.Equal(minute) {
				counts[n-1].Count++
			} else {
				counts = append(counts, MinuteBin{T: minute, Count: 1})
			}
		}
		rep.RawHours = append(rep.RawHours, MinuteHour{Hour: f.Hour, Reason: reason})
		parts = append(parts, part{folder.rollup, counts})
	}
	slices.Reverse(rep.RawHours)
	slices.Reverse(rep.Raw.Torn)
	slices.Reverse(rep.Raw.Dropped)
	slices.Reverse(rep.Raw.Missing)
	slices.Reverse(rep.Raw.Corrupt)
	rep.Raw.CoveredFrom = rep.CoveredFrom
	inWindow := func(t time.Time) bool { return !t.Before(rep.CoveredFrom) && t.Before(to) }
	out := make(Rollup)
	for p := len(parts) - 1; p >= 0; p-- {
		for key, fig := range parts[p].rollup {
			var dst *RollupFigure
			for _, b := range fig.Bins {
				if !inWindow(b.T) {
					continue
				}
				if dst == nil {
					if dst = out[key]; dst == nil {
						dst = &RollupFigure{Percentile: fig.Percentile}
						out[key] = dst
					}
				}
				dst.Bins = append(dst.Bins, b)
			}
		}
		for _, b := range parts[p].samples {
			if inWindow(b.T) {
				rep.Samples = append(rep.Samples, b)
			}
		}
	}
	return out, rep, nil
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
