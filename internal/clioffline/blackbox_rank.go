package clioffline

import (
	"context"
	"strings"
	"time"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/figures"
)

// RankOptions says what RankWindow ranks. The window and the read budget are those of WindowOptions; Each is not used.
type RankOptions struct {
	WindowOptions
	// CompareFrom and CompareTo are the time the caller chose as normal (check them with bbrank.CheckComparison first). Both zero: the
	// same length of time just before the window, or the window's own first quarter when too little was recorded then.
	CompareFrom, CompareTo time.Time
	// Now is the reader's clock.
	Now time.Time
	// MachineOnly leaves out the figures of named items (an app pool, a program, a SQL Server instance): a door that does not print such
	// names by default does not rank them, and the answer says so.
	MachineOnly bool
	// Keep, when set, cuts the figures of the window to those a door can show and says how many it left out.
	Keep func(window blackbox.Rollup) (kept map[string]bool, leftOut int)
	// Key is how the door prints a key (nil: as it is), RecordID the id it cites the figure by.
	Key      func(key string) string
	RecordID func(key string) string
}

// rankNotLookedAt is what the per-minute figures do not hold, or what is no measure of the server's load, in plain words.
var rankNotLookedAt = []string{
	"the lists of single processes (procs)",
	"the SQL Server service's own figures (sqlDmv and its parts)",
	"counts of Windows events and of SQL Server log entries (events, sqlLog)",
	"state codes, settings, running times and totals that only grow",
}

const rankNotNamed = "figures of one named item: an app pool, a program, a service, a SQL Server instance, a disk or an IIS site by name"

// RankWindow says which figures of the window changed first and which changed most (BL-1012). It is the one way from a recording to
// internal/bbrank, for every door: it always reads per-minute figures (blackbox.ReadMinuteRollup), whatever resolution the door's own
// answer has, so the same window gives the same lists everywhere. A read that a budget, the clock or an error stopped is not ranked, and
// the answer says so; the WindowRead tells the door what stopped it.
func RankWindow(ctx context.Context, src blackbox.Source, m blackbox.Manifest, opt RankOptions) (bbrank.Ranked, WindowRead) {
	in := bbrank.Input{From: opt.From, To: opt.To}
	var wr WindowRead
	if !bbrank.CanRank(opt.From, opt.To) {
		return bbrank.Rank(in), wr // nothing is read for a window that is not ranked
	}
	from, to := bbrank.Whole(opt.From, opt.To)
	cs := &countSource{Source: src, add: opt.AddRead}
	rd := &rankReader{src: &reuseSource{Source: cs}, cs: cs, m: m, now: opt.Now, wr: &wr, keys: map[string]string{}}
	window, _ := rd.read(ctx, from, to)
	before := blackbox.Rollup{}
	if in.Chosen = !opt.CompareFrom.IsZero(); in.Chosen {
		in.NormalFrom, in.NormalTo = opt.CompareFrom, opt.CompareTo
		cf, ct := bbrank.Whole(opt.CompareFrom, opt.CompareTo)
		before, _ = rd.read(ctx, cf, ct)
	} else {
		cf := from.Add(from.Sub(to))
		b, minutes := rd.read(ctx, cf, from)
		if bbrank.EnoughBefore(minutes) {
			before, in.NormalFrom, in.NormalTo = b, cf, from
		}
	}
	r := wr.Report
	in.Unfinished = wr.BytesCut || wr.Interrupted || r.Limited
	in.PartlyRead = len(r.Dropped) > 0 || len(r.Missing) > 0 || len(r.Corrupt) > 0 || r.Newer

	in.NotLookedAt = append(in.NotLookedAt, rankNotLookedAt...)
	if opt.MachineOnly {
		in.NotLookedAt = append(in.NotLookedAt, rankNotNamed)
	}
	var kept map[string]bool
	if opt.Keep != nil {
		var leftOut int
		if kept, leftOut = opt.Keep(window); leftOut > 0 {
			in.NotLookedAt = append(in.NotLookedAt, "lines over the limit of one answer (truncated)")
		}
	}
	for key, f := range window {
		if rankSkip(key) || opt.MachineOnly && rankNamed(key, f) || kept != nil && !kept[key] {
			continue
		}
		fig := bbrank.Figure{Key: key, Group: rankGroup(key), Unit: figures.Unit(key), Label: figures.Short(key, f.Entity), Minutes: rankMinutes(f)}
		if b := before[key]; b != nil {
			fig.Before = rankMinutes(b)
		}
		if opt.RecordID != nil {
			fig.RecordID = opt.RecordID(key)
		}
		if opt.Key != nil {
			fig.Key = opt.Key(key)
		}
		in.Figures = append(in.Figures, fig)
	}
	return bbrank.Rank(in), wr
}

// rankReader reads the minutes of the window and of the time it is compared with.
type rankReader struct {
	src blackbox.Source
	cs  *countSource
	m   blackbox.Manifest
	now time.Time
	wr  *WindowRead
	// keys gives each figure one spelling over all reads: app pool names are the same name in any letter case.
	keys map[string]string
}

// read gives the figures of [from, to) and how many of its minutes hold a reading. When one read cannot hold it all, the older part is
// read next. After a stop, which wr tells, the result must not be used.
func (r *rankReader) read(ctx context.Context, from, to time.Time) (blackbox.Rollup, int) {
	out, minutes := blackbox.Rollup{}, 0
	for end := to; end.After(from); {
		if r.wr.BytesCut || r.wr.Interrupted || r.wr.Report.Limited {
			break
		}
		part, rep, err := blackbox.ReadMinuteRollup(ctx, r.src, r.m, from, end, r.now)
		switch {
		case ctx.Err() != nil:
			r.wr.Interrupted = true
			continue
		case r.cs.cut:
			r.wr.BytesCut = true
			continue
		case err != nil:
			r.wr.Report.Limited = true
			continue
		}
		for key, f := range part {
			key = r.spelling(key)
			if have := out[key]; have != nil {
				have.Bins = append(have.Bins, f.Bins...)
			} else {
				out[key] = f
			}
		}
		minutes += len(rep.Samples)
		mergeReport(&r.wr.Report, rep.Raw)
		if !rep.Limited || !rep.CoveredFrom.After(from) {
			break
		}
		if !rep.CoveredFrom.Before(end) {
			r.wr.Report.Limited = true // one hour is too large for a read: nothing further back can be reached
			break
		}
		end = rep.CoveredFrom
	}
	return out, minutes
}

func (r *rankReader) spelling(key string) string {
	if !strings.HasPrefix(key, "http.") {
		return key
	}
	low := strings.ToLower(key)
	if have, ok := r.keys[low]; ok {
		return have
	}
	r.keys[low] = key
	return key
}

// rankMinutes is a figure's minutes as the ranker takes them. A percentile has no sum, so its highest reading stands for the minute.
func rankMinutes(f *blackbox.RollupFigure) []bbrank.Minute {
	out := make([]bbrank.Minute, len(f.Bins))
	for i, b := range f.Bins {
		out[i] = bbrank.Minute{T: b.T, Count: b.Count, Sum: b.Sum, Min: b.Min, Max: b.Max}
		if f.Percentile {
			out[i].Count, out[i].Sum = 1, b.Max
		}
	}
	return out
}

func rankGroup(key string) string {
	if g, _, ok := strings.Cut(key, "."); ok {
		return g
	}
	return "host"
}

// rankNamed says whether a figure belongs to one named item. The HTTP error log counts its app pools by name without being a list of items.
func rankNamed(key string, f *blackbox.RollupFigure) bool {
	return f.Entity || strings.HasPrefix(key, "httpErr.pools.")
}

// rankSkip says whether a figure is no measure that can move: a code, a setting, a running time, or a total that only grows.
func rankSkip(key string) bool {
	if g := rankGroup(key); g == "facts" || g == "events" {
		return true
	}
	if strings.HasPrefix(key, "redis.") && (strings.HasSuffix(key, ".calls") || strings.HasSuffix(key, ".usec")) {
		return true
	}
	switch key[strings.LastIndexByte(key, '.')+1:] {
	case "state", "myState", "poolState", "health", "freqAdjustPpb", "rangePorts", "rangeStart",
		"uptimeSec", "siteUptimeSec", "elapsedSec", "uptime_in_seconds",
		"keyspace_hits", "keyspace_misses", "total_commands_processed", "total_connections_received", "expired_keys":
		return true
	}
	return false
}
