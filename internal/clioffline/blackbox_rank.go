package clioffline

import (
	"context"
	"slices"
	"strings"
	"time"
	"unsafe"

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
	// SQLGroups are the groups of the SQL Server service the caller asked for (see IsSQLGroup). Only their figures join the ranking; with
	// none the files of that service are not opened (decision D-3).
	SQLGroups []string
	// Keep, when set, cuts the figures of the window to those a door can show and says how many it left out. It sees names only (a figure
	// without minutes), and must choose the same way from a part: a figure it leaves out is never wanted again when more are added.
	Keep func(window blackbox.Rollup) (kept map[string]bool, leftOut int)
	// Key is how the door prints a key (nil: as it is). RecordID is the id it cites the figure by, at the minute it started to change.
	Key      func(key string) string
	RecordID func(key string, at time.Time) string
}

// rankNotLookedAt is what the per-minute figures do not hold, or what is no measure of the server's load, in plain words.
var rankNotLookedAt = []string{
	"the lists of single processes (procs)",
	rankSQLNotAsked,
	"counts of Windows events and of SQL Server log entries (events, sqlLog)",
	"state codes, exit codes, settings and running times",
	"counters that only grow (Redis totals, app pool recycles and worker failures, service restarts), highest-ever marks, and what runs since the last save",
	"figures about the recording itself (log lines and bytes not read, entries lost)",
}

const rankNotNamed = "figures of one named app pool, program, service, SQL Server instance, physical disk or IIS site (request log figures by site number and free space by drive letter are looked at)"

// rankBudget is the most bytes the minutes of the window and of the time it is compared with hold together: every figure that is ranked,
// over two days. A variable so a test can lower it.
var rankBudget = int64(bbrank.MaxFigures) * 2 * 24 * 60 * rankMinuteBytes

const rankMinuteBytes = int64(unsafe.Sizeof(bbrank.Minute{}))

// RankWindow says which figures of the window changed first and which changed most (BL-1012). It is the one way from a recording to
// internal/bbrank, for every door: it always reads per-minute figures (blackbox.ReadMinuteRollup), whatever resolution the door's own
// answer has, so the same window gives the same lists everywhere. A read that a budget, the clock or an error stopped is not ranked, and
// the answer says so; the WindowRead tells the door what stopped it.
func RankWindow(ctx context.Context, src blackbox.Source, m blackbox.Manifest, opt RankOptions) (bbrank.Ranked, WindowRead) {
	in := bbrank.Input{From: opt.From, To: opt.To, NotLookedAt: slices.Clone(rankNotLookedAt)}
	if opt.MachineOnly {
		in.NotLookedAt = append(in.NotLookedAt, rankNotNamed)
	}
	if in.Chosen = !opt.CompareFrom.IsZero(); in.Chosen {
		in.NormalFrom, in.NormalTo = opt.CompareFrom, opt.CompareTo
	}
	sql := newSQLRank(opt.SQLGroups)
	in.NotLookedAt = sql.say(in.NotLookedAt)
	var wr WindowRead
	if !bbrank.CanRank(opt.From, opt.To) {
		return bbrank.Rank(in), wr // nothing is read for a window that is not ranked
	}
	from, to := bbrank.Whole(opt.From, opt.To)
	cs := &countSource{Source: src, add: opt.AddRead}
	rd := &rankReader{src: &reuseSource{Source: cs}, cs: cs, m: m, opt: opt, wr: &wr, figs: map[string]*rankFigure{}, names: map[string]bool{}, pools: map[string]string{}}
	rd.read(ctx, from, to, false)
	if in.Chosen {
		cf, ct := bbrank.Whole(opt.CompareFrom, opt.CompareTo)
		rd.read(ctx, cf, ct, true)
	} else {
		cf := from.Add(from.Sub(to))
		if bbrank.EnoughBefore(rd.read(ctx, cf, from, true)) {
			in.NormalFrom, in.NormalTo = cf, from
		}
	}
	rd.cutToKept()
	if len(sql.want) > 0 && !rd.stopped() {
		rd.readSQL(ctx, src, sql, from, to, in.NormalFrom, in.NormalTo)
		in.NotLookedAt = sql.say(in.NotLookedAt)
	}
	r := wr.Report
	in.TooMany, in.Busy = rd.tooMany, rd.busy
	in.Unfinished = wr.BytesCut || wr.Interrupted || r.Limited
	in.PartlyRead = sql.partly || len(r.Dropped) > 0 || len(r.Missing) > 0 || len(r.Corrupt) > 0 || r.Newer
	if rd.leftOut {
		in.NotLookedAt = append(in.NotLookedAt, "lines over the limit of one answer (truncated)")
	}
	if !rd.stopped() {
		in.Figures = make([]bbrank.Figure, 0, len(rd.figs)+len(sql.figs))
		add := func(key string, f *rankFigure, ownClock bool) {
			// RecordID holds the figure's own key until its minute is known.
			fig := bbrank.Figure{OwnClock: ownClock, FallsOnly: figures.KindOf(key) == figures.FallsOnly, Key: key, Group: rankGroup(key), Unit: figures.Unit(key), Label: figures.Short(key, f.entity), Minutes: f.minutes, RecordID: key}
			if !in.NormalFrom.IsZero() {
				fig.Before = f.before
			}
			if opt.Key != nil {
				fig.Key = opt.Key(key)
			}
			in.Figures = append(in.Figures, fig)
		}
		for id, f := range rd.figs {
			add(rd.spelling(id), f, false)
		}
		for key, f := range sql.figs {
			add(SQLGroup+"."+key, f, true)
		}
	}
	out := bbrank.Rank(in)
	for _, l := range []bbrank.List{out.ChangedFirst, out.ChangedMost} {
		for i := range l.Items {
			it := &l.Items[i]
			at, err := time.Parse(time.RFC3339, it.At)
			if opt.RecordID == nil || err != nil {
				it.RecordID = ""
				continue
			}
			it.RecordID = opt.RecordID(it.RecordID, at)
		}
	}
	return out, wr
}

// rankFigure is what is kept of one figure: its minutes in the window and in the time that is compared with it.
type rankFigure struct {
	entity          bool
	minutes, before []bbrank.Minute
}

// rankReader reads the minutes of the window and then of the time it is compared with, an hour at a time, and keeps only what is ranked.
type rankReader struct {
	src *reuseSource
	cs  *countSource
	m   blackbox.Manifest
	opt RankOptions
	wr  *WindowRead
	// figs are the figures by id (figureID). names are all the figures of the window, ranked or not, for RankOptions.Keep.
	figs  map[string]*rankFigure
	names map[string]bool
	// pools gives each app pool one spelling over all reads (its name in lower case to the name in the oldest hour of the window).
	pools map[string]string
	held  int64 // bytes of all minutes held

	tooMany, busy, leftOut bool
}

func (r *rankReader) stopped() bool {
	return r.tooMany || r.busy || r.wr.BytesCut || r.wr.Interrupted || r.wr.Report.Limited
}

// read adds the minutes of [from, to), newest hour first, and gives how many of its minutes hold a reading. before says that it is the time
// the window is compared with: only figures of the window count then. After a stop nothing that was read may be used.
func (r *rankReader) read(ctx context.Context, from, to time.Time, before bool) int {
	minutes := 0
	for end := to; end.After(from) && !r.stopped(); {
		start := end.Add(-time.Nanosecond).Truncate(minuteChunk)
		if start.Before(from) {
			start = from
		}
		part, rep, err := blackbox.ReadMinuteRollup(ctx, r.src, r.m, start, end, r.opt.Now)
		if err != nil || r.cs.cut || ctx.Err() != nil {
			// A wait for a place among the running reads ends with the call's own time, so busy is asked first.
			r.busy = err != nil && blackbox.KindOf(err) == blackbox.ReadBusy
			r.wr.Interrupted = ctx.Err() != nil
			r.wr.BytesCut = r.cs.cut
			r.wr.Report.Limited = r.wr.Report.Limited || !r.busy && !r.wr.Interrupted && !r.wr.BytesCut
			break
		}
		minutes += len(rep.Samples)
		mergeReport(&r.wr.Report, rep.Raw)
		if rep.Limited {
			r.wr.Report.Limited = true // one hour is too large for a read: nothing further back can be reached
			break
		}
		r.merge(part, before)
		end = start
	}
	return minutes
}

func (r *rankReader) merge(part blackbox.Rollup, before bool) {
	for key, f := range part {
		id := r.figureID(key, !before)
		if !before && r.opt.Keep != nil {
			r.names[id] = f.Entity
		}
		if !figures.KindOf(key).Ranked() || r.opt.MachineOnly && rankNamed(key, f) {
			continue
		}
		have := r.figs[id]
		if have == nil {
			if before {
				continue
			}
			have = &rankFigure{entity: f.Entity}
			r.figs[id] = have
		}
		into := &have.minutes
		if before {
			into = &have.before
		}
		*into = appendMinutes(*into, f)
		r.held += int64(len(f.Bins)) * rankMinuteBytes
	}
	if len(r.figs) > bbrank.MaxFigures {
		r.cutToKept()
		r.tooMany = len(r.figs) > bbrank.MaxFigures
	}
	if r.held > rankBudget {
		r.wr.Report.Limited = true
	}
}

// cutToKept lets go of the figures of the window that the door cannot show.
func (r *rankReader) cutToKept() {
	if r.opt.Keep == nil {
		return
	}
	shown := make(blackbox.Rollup, len(r.names))
	for id, entity := range r.names {
		shown[r.spelling(id)] = &blackbox.RollupFigure{Entity: entity}
	}
	kept, leftOut := r.opt.Keep(shown)
	if leftOut == 0 {
		return
	}
	r.leftOut = true
	for id := range r.names {
		if kept[r.spelling(id)] {
			continue
		}
		delete(r.names, id)
		if f := r.figs[id]; f != nil {
			r.held -= int64(len(f.minutes)+len(f.before)) * rankMinuteBytes
			delete(r.figs, id)
		}
	}
}

// poolOfKey cuts http.<pool>.<field> into the pool and the rest; ok is false for any other key.
func poolOfKey(key string) (pool, field string, ok bool) {
	rest, isHTTP := strings.CutPrefix(key, "http.")
	dot := strings.LastIndexByte(rest, '.')
	if !isHTTP || dot <= 0 {
		return "", "", false
	}
	return rest[:dot], rest[dot:], true
}

// figureID is one id for one figure over all reads: app pool names are the same name in any letter case. learn keeps the spelling of this
// read, which is of an older hour than every read before it.
func (r *rankReader) figureID(key string, learn bool) string {
	pool, field, ok := poolOfKey(key)
	if !ok {
		return key
	}
	low := strings.ToLower(pool)
	if learn {
		r.pools[low] = pool
	}
	return "http." + low + field
}

// spelling is the key a figure is shown by.
func (r *rankReader) spelling(id string) string {
	pool, field, ok := poolOfKey(id)
	if !ok {
		return id
	}
	return "http." + r.pools[pool] + field
}

// appendMinutes adds a figure's minutes as the ranker takes them. A percentile has no sum, so its highest reading stands for the minute.
func appendMinutes(out []bbrank.Minute, f *blackbox.RollupFigure) []bbrank.Minute {
	for _, b := range f.Bins {
		if f.Percentile {
			b.Count, b.Sum = 1, b.Max
		}
		out = append(out, bbrank.Minute{T: b.T, Count: b.Count, Sum: b.Sum})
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
