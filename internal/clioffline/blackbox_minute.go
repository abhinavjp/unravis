package clioffline

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// minuteChunk is how much of the window one minute-resolution read takes, newest first. It bounds the memory of a long window and what
// a spent budget throws away.
const minuteChunk = time.Hour

// minuteLeftOut names the figures that a summary of every reading lists and the per-minute summaries do not hold: counts of what a reading
// could not list or reach.
var minuteLeftOut = []string{
	"dumps.unreadable", "iisLog.leftOut.central", "iisLog.leftOut.notDaily", "iisLog.leftOut.off", "iisSites.rowsMore", "procStartNamesMore",
	"tcp.discardedInterfaces", "tcp.outErrorsInterfaces", "tcp.outboundQueueInterfaces",
}

// MinuteLeftOut is the part of minuteLeftOut that belongs to these groups.
func MinuteLeftOut(groups []string) []string {
	out := []string{}
	for _, name := range minuteLeftOut {
		top, _, _ := strings.Cut(name, ".")
		if slices.ContainsFunc(groups, func(g string) bool { return groupFields()[g][top] }) {
			out = append(out, name)
		}
	}
	return out
}

// reuseSource keeps the last two files that were opened. A minute read opens the hour before each hour for its first network rate, and that
// hour is the next one read: without this, every hour with no summary would be read, and paid for, twice.
type reuseSource struct {
	blackbox.Source
	names [2]string
	data  [2][]byte
}

// reuseMax is the largest file that is kept; a larger one is read as it comes.
const reuseMax = 64 << 20

func (s *reuseSource) OpenFile(ctx context.Context, name string) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for i, n := range s.names {
		if n == name {
			return io.NopCloser(bytes.NewReader(s.data[i])), nil
		}
	}
	rc, err := s.Source.OpenFile(ctx, name)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(rc, reuseMax+1))
	if readErr == nil && len(data) > reuseMax {
		return struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(data), rc), rc}, nil
	}
	rc.Close()          //nolint:errcheck,gosec // a file opened for reading: nothing to lose on close
	if readErr != nil { // told where the file is read, as an error of a source is
		return io.NopCloser(io.MultiReader(bytes.NewReader(data), failingReader{readErr})), nil //nolint:nilerr // the reader gives it
	}
	s.names[0], s.data[0], s.names[1], s.data[1] = s.names[1], s.data[1], name, data
	return io.NopCloser(bytes.NewReader(data)), nil
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

// MinuteRead says what a summary worked out from the recorder's per-minute summaries rests on (BL-1009).
type MinuteRead struct {
	// From and To are the window that was answered: the asked one widened to whole minutes.
	From, To time.Time
	// CoveredFrom is the time from which the answer is complete. Later than From when a budget, the time cap or a failed read stopped
	// it: the newest hours are read first.
	CoveredFrom  time.Time
	SummaryHours int
	// RawHours are the hours worked out from every reading, oldest first, with why their stored summary was not used.
	RawHours []blackbox.MinuteHour
	// Minutes are the minutes that hold a reading, oldest first (T and Count only).
	Minutes []blackbox.MinuteBin
}

// Source is "summary" (every hour came from a stored summary), "raw" (none did), "mixed", or "none" (no recording in the window).
func (r MinuteRead) Source() string {
	switch {
	case r.SummaryHours > 0 && len(r.RawHours) > 0:
		return "mixed"
	case r.SummaryHours > 0:
		return "summary"
	case len(r.RawHours) > 0:
		return "raw"
	}
	return "none"
}

// SummarizeGroupsByMinute is SummarizeGroups read from the per-minute summaries where the recorder kept one, and from every reading for
// the other hours. Count, lowest, highest and average are those of every reading of the widened window; a percentile figure has no
// average (Figure.NoAvg), because the average of percentiles says nothing. now is the reader's clock.
func SummarizeGroupsByMinute(ctx context.Context, src blackbox.Source, m blackbox.Manifest, opt WindowOptions, groups []string, now time.Time) ([]GroupSummary, MinuteRead, WindowRead, *clicore.Error) {
	from, to := opt.From.UTC().Truncate(time.Minute), opt.To.UTC().Truncate(time.Minute)
	if to.Before(opt.To) {
		to = to.Add(time.Minute)
	}
	out := MinuteRead{From: from, To: to, CoveredFrom: to, RawHours: []blackbox.MinuteHour{}}
	var wr WindowRead
	cs := &countSource{Source: src, add: opt.AddRead}
	reuse := &reuseSource{Source: cs}
	figs := map[string]*acc{}
	for end := to; end.After(from); {
		start := end.Add(-time.Nanosecond).Truncate(minuteChunk)
		if start.Before(from) {
			start = from
		}
		rollup, rep, err := blackbox.ReadMinuteRollup(ctx, reuse, m, start, end, now)
		switch {
		case ctx.Err() != nil:
			wr.Interrupted = true
		case cs.cut:
			wr.BytesCut = true
		case err != nil && blackbox.KindOf(err) == blackbox.ReadBusy:
			return nil, out, wr, clicore.NewError(clicore.CodeIncomplete, "Too many Blackbox reads are running in this process.", "")
		case err != nil:
			wr.Report.Limited = true
		}
		if wr.Interrupted || wr.BytesCut || wr.Report.Limited {
			break // this part is thrown away: a part that was cut would give a wrong count
		}
		for name, f := range rollup {
			if !minuteFigure(name, f) {
				continue
			}
			a := figs[name]
			if a == nil {
				a = &acc{min: math.Inf(1), max: math.Inf(-1), noAvg: f.Percentile}
				figs[name] = a
			}
			for _, b := range f.Bins {
				a.count += int(b.Count) //nolint:gosec // readings of at most 7 days
				a.sum += b.Sum
				a.min, a.max = math.Min(a.min, b.Min), math.Max(a.max, b.Max)
			}
		}
		out.SummaryHours += rep.SummaryHours
		out.RawHours = append(append([]blackbox.MinuteHour{}, rep.RawHours...), out.RawHours...)
		out.Minutes = append(slices.Clone(rep.Samples), out.Minutes...)
		mergeReport(&wr.Report, rep.Raw)
		out.CoveredFrom = start
		if rep.Limited && rep.CoveredFrom.After(start) {
			out.CoveredFrom = rep.CoveredFrom
			if !rep.CoveredFrom.Before(end) {
				wr.Report.Limited = true // one hour is too large for a read: nothing further back can be reached
				break
			}
		}
		end = out.CoveredFrom
	}
	sums := make([]GroupSummary, len(groups))
	for i, g := range groups {
		fields := groupFields()[g]
		z := &summarizer{figs: map[string]*acc{}}
		for name, a := range figs {
			top, _, _ := strings.Cut(name, ".")
			if fields[top] {
				z.figs[name] = a
			}
		}
		list := z.figures()
		sums[i] = GroupSummary{Group: g, Figures: list, Capped: len(list) > maxFigures}
		if sums[i].Capped {
			sums[i].Figures = list[:maxFigures]
		}
	}
	return sums, out, wr, nil
}

// minuteFigure says whether a figure of the per-minute summaries is one that a summary of every reading names. The figures of list rows
// (a disk, a pool, a site, a connection state) are not: a summary skips lists, so both ways list the same figures, but for MinuteLeftOut.
func minuteFigure(name string, f *blackbox.RollupFigure) bool {
	return !f.Entity && !strings.HasPrefix(name, "volumes.") && !strings.HasPrefix(name, "iisLog.W3SVC") && !strings.HasPrefix(name, "tcp.states.")
}

func mergeReport(into *blackbox.ReadReport, r blackbox.ReadReport) {
	into.Files += r.Files
	into.Samples += r.Samples
	into.Torn = append(into.Torn, r.Torn...)
	into.Dropped = append(into.Dropped, r.Dropped...)
	into.Missing = append(into.Missing, r.Missing...)
	into.Corrupt = append(into.Corrupt, r.Corrupt...)
	into.Newer = into.Newer || r.Newer
}

// groupFields is, per group, the first part of the names its figures have: the sample fields that the group's own copier copies.
var groupFields = sync.OnceValue(func() map[string]map[string]bool {
	var full blackbox.Sample
	v := reflect.ValueOf(&full).Elem()
	for i := range v.NumField() {
		switch f := v.Field(i); f.Kind() {
		case reflect.Pointer:
			f.Set(reflect.New(f.Type().Elem()))
		case reflect.Slice:
			f.Set(reflect.MakeSlice(f.Type(), 1, 1))
		case reflect.Int:
			f.SetInt(1)
		case reflect.Bool:
			f.SetBool(true)
		}
	}
	out := map[string]map[string]bool{}
	for g, cp := range groupCopiers {
		var one blackbox.Sample
		cp(&full, &one)
		raw, _ := json.Marshal(one) // a sample always marshals
		var doc map[string]any
		_ = json.Unmarshal(raw, &doc)
		fields := map[string]bool{}
		for k := range doc {
			switch k {
			case "v", "run", "seq", "t":
			case "netIn", "netOut":
				fields[k+"Bps"] = true
			default:
				fields[k] = true
			}
		}
		out[g] = fields
	}
	return out
})
