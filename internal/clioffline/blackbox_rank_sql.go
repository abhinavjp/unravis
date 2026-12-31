package clioffline

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/figures"
)

// The figures of the SQL Server service in the ranked lists (BL-1012, decision D-3): only when the caller asked for a SQL group.
//
// The chart picks the busiest wait types, databases and queries over the window and the rows of the ops reader pick them inside each
// sample, so neither choice could give one list for both. This file is the one choice for every door: a figure of the whole instance, or
// of one of SQL Server's own fixed kinds (a wait type, a lock type, a memory clerk), the busiest of each kind over the window. A figure of
// one query, plan, session, database or job is never looked at.
//
// The service has its own clock: every 15 seconds, once a minute, or far more rarely. A reading it did not take is no reading, never 0. A
// figure read too rarely for the rule keeps the reason of the ranker (too few minutes); the rule is the same for every figure.

const (
	rankSQLNotAsked   = "the SQL Server service's own figures (sqlDmv and its parts), which were not asked for"
	rankSQLNotRead    = "the SQL Server service's own figures (sqlDmv): they were asked for, but could not be read"
	rankSQLNone       = "the SQL Server service's own figures (sqlDmv): they were asked for, but no reading that can be ranked was recorded in this window"
	rankSQLNamed      = "SQL Server figures of one query, plan, session, database or Agent job"
	rankSQLEvents     = "deadlocks and long waits of SQL Server (sqlDmv.health), which are events and not readings"
	rankSQLOtherParts = "the parts of the SQL Server service's figures (sqlDmv) that were not asked for"
	rankSQLFewer      = "the less busy wait types, lock types, memory clerks, latch classes and resource pools of SQL Server"
	rankSQLCutRows    = "the smallest rows of SQL Server readings that the SQL service itself cut (totals of those readings are lower bounds, and their counts per type are not used)"
	rankSQLWaits      = "SQL Server wait types outside the 20 longest that the service keeps at each reading, and a wait type that was idle before the window (it has no normal level)"
)

// sqlRankItems are the families whose lines are about one of SQL Server's own kinds of things. max is how many of them are kept (0: all
// there are, a handful) and weigh the fields whose sum over the window says which are busiest. A line about one thing of any other family
// is left out, so a new family is not ranked before someone puts it here.
var sqlRankItems = map[string]struct {
	max   int
	weigh []string
}{
	"requestsByWait": {sqlMaxReqWaitLines, []string{"tasks"}}, "waits": {sqlMaxWaitLines, []string{"deltaMs"}},
	"waitingByType": {sqlMaxWaitingLines, []string{"tasks"}}, "locksByType": {sqlMaxLockTypeLines, []string{"count"}},
	"memClerks": {blackbox.SQLMaxClerkLines, []string{"pagesBytes", "virtualBytes"}}, "latches": {blackbox.SQLMaxLatchLines, []string{"waitMs"}},
	"rg":         {blackbox.SQLMaxPoolLines, []string{"usedBytes"}},
	"connErrors": {blackbox.SQLMaxIncidentLines, []string{"count"}}, "exceptions": {blackbox.SQLMaxIncidentLines, []string{"count"}},
	"spinlocks":  {blackbox.SQLMaxIncidentLines, []string{"spins"}},
	"memBrokers": {blackbox.SQLMaxIncidentLines, []string{"bytes"}}, "clockHands": {blackbox.SQLMaxIncidentLines, []string{"removed"}}, "planCache": {blackbox.SQLMaxIncidentLines, []string{"bytes"}}, "semaphores": {}, "blockingByClass": {},
}

// sqlRankLists are the kinds of sample that list everything there was at that moment: a wait type or a lock type that such a list does not
// name was at 0 then, unless the service cut the list: the counts per type of a cut list are not used at all, for they would pass for a fall. The lists of wait and latch time are not here: they hold the busiest only, so one
// that is not named is unknown.
var sqlRankLists = map[string]struct{ family, field string }{
	"requests": {"requestsByWait", "tasks"}, "waiting": {"waitingByType", "tasks"}, "locks": {"locksByType", "count"},
	"blocking": {"blockingByClass", "tasks"},
}

// sqlRankNoBlocking are the figures that are 0 when a whole list of blocked tasks is empty. The other doors draw nothing there; for the
// ranked lists it is the normal level of a healthy server, without which the start of blocking could not be found.
var sqlRankNoBlocking = []string{"blocking.tasks", "blocking.heads", "blocking.cycles", "blocking.maxDepth", "blocking.maxWaitMs"}

// sqlRankNothing are the groups that hold no figure that can be ranked: their files are not opened for them.
var sqlRankNothing = map[string]bool{SQLHealthGroup: true, SQLQhashGroup: true, "sqlDmv.queryStore": true, "sqlDmv.dbOptions": true}

// sqlRank gathers the figures of the asked SQL groups, by key without "sqlDmv.".
type sqlRank struct {
	asked map[string]bool // the SQL groups asked for, also those with nothing to rank
	want  map[string]bool
	figs  map[string]*rankFigure
	// taken are the minutes of the window, per kind of sqlRankLists, with how many whole lists were read in them.
	taken map[string][]bbrank.Minute

	read, unread, partly, fewer, cutRows, waits bool
}

func newSQLRank(groups []string) *sqlRank {
	q := &sqlRank{asked: map[string]bool{}, want: map[string]bool{}, figs: map[string]*rankFigure{}, taken: map[string][]bbrank.Minute{}}
	for _, g := range groups {
		if !IsSQLGroup(g) {
			continue
		}
		q.asked[g] = true
		if !sqlRankNothing[g] {
			q.want[g] = true
		}
	}
	return q
}

// say puts what is left out of the SQL Server figures in the place of the text that they were not asked for.
func (q *sqlRank) say(texts []string) []string {
	if len(q.asked) == 0 {
		return texts
	}
	var out []string
	add := func(on bool, text string) {
		if on {
			out = append(out, text)
		}
	}
	add(q.unread, rankSQLNotRead)
	add(q.read && !q.unread && len(q.figs) == 0, rankSQLNone)
	add(true, rankSQLNamed)
	add(true, rankSQLEvents)
	add(len(q.asked) < len(SQLGroupNames()), rankSQLOtherParts)
	add(q.fewer, rankSQLFewer)
	add(q.cutRows, rankSQLCutRows)
	add(q.waits, rankSQLWaits)
	all := []string{rankSQLNotAsked, rankSQLNotRead, rankSQLNone, rankSQLNamed, rankSQLEvents, rankSQLOtherParts, rankSQLFewer, rankSQLCutRows, rankSQLWaits}
	at := slices.IndexFunc(texts, func(s string) bool { return slices.Contains(all, s) })
	rest := slices.DeleteFunc(slices.Clone(texts), func(s string) bool { return slices.Contains(all, s) })
	return slices.Insert(rest, max(at, 0), out...)
}

// readSQL reads the asked SQL groups over the window and the time it is compared with (zero: none), with the byte budget, the time and
// the memory of the read of the machine's figures. A read that one of them stopped stops the ranking as a whole, as everywhere. Files
// that cannot be opened leave the SQL figures out and nothing else.
func (r *rankReader) readSQL(ctx context.Context, src blackbox.Source, q *sqlRank, from, to, normalFrom, normalTo time.Time) {
	groups := slices.Collect(maps.Keys(q.want))
	part := func(from, to time.Time, before bool) {
		rd, e := ReadSQLWindow(ctx, src, SQLWindowOptions{From: from, To: to, AddRead: r.opt.AddRead, Extras: SQLExtraKinds(groups)}, func(samples []blackbox.SQLSample) bool {
			for i := range samples {
				r.held += q.add(&samples[i], before) * rankMinuteBytes
			}
			return r.held <= rankBudget
		})
		rep := rd.Report
		r.busy = r.busy || e != nil
		r.wr.BytesCut = r.wr.BytesCut || rd.BytesCut
		r.wr.Interrupted = r.wr.Interrupted || rd.Interrupted
		r.wr.Report.Limited = r.wr.Report.Limited || rep.Limited || rd.Stopped
		q.read = true
		unread := rep.Locked || rep.Unsupported || rep.Files == 0 && rep.Dropped > 0
		q.unread = q.unread || unread && !before // without the comparison time alone the figures were read, but have no normal level
		q.partly = q.partly || unread || rep.Dropped > 0 || rep.Corrupt > 0 || rep.Newer
	}
	part(from, to, false)
	if !normalFrom.IsZero() && !q.unread && !r.stopped() {
		normalFrom, normalTo = bbrank.Whole(normalFrom, normalTo)
		part(normalFrom, normalTo, true)
	}
	if q.unread {
		clear(q.figs) // a part of what the service recorded is not ranked
	}
	q.keepBusiest()
}

// add takes the figures of one sample and gives how many minutes it added to those held.
func (q *sqlRank) add(s *blackbox.SQLSample, before bool) int64 {
	var added int64
	named := map[string]bool{}
	l, whole := sqlRankLists[s.Kind]
	put := func(key string, v float64) {
		family, rest, _ := strings.Cut(key, ".")
		if whole && s.Truncated && family == l.family {
			return // a type can be low or missing here only because the service cut its rows
		}
		if _, one := sqlRankItems[family]; strings.Contains(rest, ".") && !one {
			return // about one query, session, database or job
		}
		if kind, said := figures.KindSaid(SQLGroup + "." + key); !said || !kind.Ranked() {
			return
		}
		named[key] = true
		f := q.figs[key]
		if f == nil {
			if before {
				return // as for the machine's figures, only figures of the window count
			}
			f = &rankFigure{}
			if whole && family == l.family {
				f.minutes = slices.Clone(q.taken[s.Kind]) // it was at 0 in every whole list so far
				added += int64(len(f.minutes))
			}
			q.figs[key] = f
		}
		added += f.reading(s.T, v, before)
	}
	extra := blackbox.SQLExtraKind(s.Kind) || blackbox.SQLDailyKind(s.Kind)
	if q.want[SQLGroup] && !extra {
		for k, v := range sqlFigures(s, everyName) {
			put(k, v)
		}
		if s.Kind == "blocking" && !s.Truncated && len(s.Blocking) == 0 {
			for _, k := range sqlRankNoBlocking {
				put(k, 0)
			}
		}
	}
	if extra || blackbox.SQLSharedAsked(s.Kind, func(sel string) bool { return q.want[sel] }) {
		for _, f := range blackbox.SQLExtraFigures(s) {
			if q.want[blackbox.SQLExtraSelectorOf(f.Key)] {
				put(f.Key, f.Val)
			}
		}
	}
	// The service always keeps the 20 longest waits only, so that is said in its own words and not as a cut.
	q.waits = q.waits || q.want[SQLGroup] && s.Kind == "waits" && len(named) > 0
	q.cutRows = q.cutRows || s.Truncated && s.Kind != "waits" && len(named) > 0
	if !whole || s.Truncated || !q.want[SQLGroup] {
		return added
	}
	for key, f := range q.figs {
		if family, _, _ := strings.Cut(key, "."); family == l.family && !named[key] {
			added += f.reading(s.T, 0, before)
		}
	}
	if !before {
		var n int64
		q.taken[s.Kind], n = addReading(q.taken[s.Kind], s.T, 0)
		added += n
	}
	return added
}

// reading adds one reading to a figure and gives 1 when it began a new minute.
func (f *rankFigure) reading(t time.Time, v float64, before bool) int64 {
	into := &f.minutes
	if before {
		into = &f.before
	}
	var n int64
	*into, n = addReading(*into, t, v)
	return n
}

// addReading adds a reading to its minute. Samples come in time order.
func addReading(minutes []bbrank.Minute, t time.Time, v float64) ([]bbrank.Minute, int64) {
	t = t.UTC().Truncate(time.Minute)
	if n := len(minutes); n > 0 && minutes[n-1].T.Equal(t) {
		minutes[n-1].Count++
		minutes[n-1].Sum += v
		return minutes, 0
	}
	return append(minutes, bbrank.Minute{T: t, Count: 1, Sum: v}), 1
}

// keepBusiest lets go of the less busy things of each family. The chart of the same window keeps as many, by the same sums.
func (q *sqlRank) keepBusiest() {
	split := func(key string) (family, item, field string) {
		p := strings.Split(key, ".")
		if len(p) != 3 {
			return p[0], "", ""
		}
		return p[0], p[1], p[2]
	}
	weights := map[string]map[string]float64{}
	for key, f := range q.figs {
		family, item, field := split(key)
		if item == "" {
			continue
		}
		if weights[family] == nil {
			weights[family] = map[string]float64{}
		}
		sum := 0.0
		if slices.Contains(sqlRankItems[family].weigh, field) {
			for _, m := range f.minutes {
				sum += m.Sum
			}
		}
		weights[family][item] += sum
	}
	for family, w := range weights {
		most := sqlRankItems[family].max
		if most == 0 || len(w) <= most {
			continue
		}
		q.fewer = true
		keep := topNames(w, most)
		maps.DeleteFunc(q.figs, func(key string, _ *rankFigure) bool {
			of, item, _ := split(key)
			return of == family && item != "" && !keep[item]
		})
	}
}
