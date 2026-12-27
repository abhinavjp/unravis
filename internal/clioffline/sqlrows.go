package clioffline

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clicore"
)

// The SQL service's samples for the one-shot ops reader (`unravis ops blackbox --group sqlDmv`, `unravis ops coverage`).
//
// The SQL service writes bb-sql-<hour>.ndjson into <recordings>\sql, a folder that only SYSTEM, administrators and the service account
// may read. The ops reader runs as SYSTEM (through Salt), so it opens that folder directly, through the same read-only opener as the
// recording files. Everything here reads what blackbox.ReadSQLSamples already accepts: a known kind, no field the writer does not have,
// validated wait types, numbers and engine enums only. Nothing is collected and nothing is written.
//
// The figures of a SQL sample carry the SAME names as the lines of the chart series (internal/server/blackbox_sqlseries.go), without the
// "sqlDmv." prefix, so one name means one thing on every door. A test in internal/server holds the two sets of names together. The
// differences are the ones a row has to have: a row is ONE sample, so the busiest wait types, databases, lock groups and query pairs are
// picked inside that sample (the chart picks them over the whole window), and nothing is filled with a made-up zero.

// The groups of the SQL service. They are not groups of a host sample, so they live beside GroupNames.
const (
	SQLGroup       = "sqlDmv"
	SQLHealthGroup = "sqlDmv.health"
	SQLQhashGroup  = "sqlDmv.qhash"
)

// The most of each kind of line that one SQL sample gives (the chart's own limits, per sample here).
const (
	sqlMaxWaitLines     = 40
	sqlMaxReqWaitLines  = 20
	sqlMaxDBLines       = 20
	sqlMaxWaitingLines  = 20
	sqlMaxLockTypeLines = 12
	sqlMaxLockDBLines   = 10
	sqlPageBytes        = 8192
	// sqlMaxHealthEvents bounds the distinct health events one read keeps for the window.
	sqlMaxHealthEvents = 10000
)

// SQLGroupNames lists the groups of the SQL service: sqlDmv, sqlDmv.health, sqlDmv.qhash and the sub-selectors of the SQL extras
// (sqlDmv.memory, sqlDmv.pressure and so on, GAP-10).
func SQLGroupNames() []string {
	return append([]string{SQLGroup, SQLHealthGroup, SQLQhashGroup}, blackbox.SQLExtraSelectors()...)
}

// IsSQLGroup says whether name is a group of the SQL service (sqlDmv, sqlDmv.health, sqlDmv.qhash or a sub-selector of the SQL extras).
func IsSQLGroup(name string) bool {
	switch name {
	case SQLGroup, SQLHealthGroup, SQLQhashGroup:
		return true
	}
	return blackbox.IsSQLExtraSelector(name)
}

// SQLExtraKinds lists the sample kinds of the SQL extras that the asked groups need (for SQLWindowOptions.Extras): none for the plain groups.
func SQLExtraKinds(groups []string) map[string]bool {
	var out map[string]bool
	for _, g := range groups {
		for _, k := range blackbox.SQLExtraKindsOf(g) {
			if out == nil {
				out = map[string]bool{}
			}
			out[k] = true
		}
	}
	return out
}

// OpsGroupNames lists every value --group of `ops blackbox` takes: the groups of a host sample and those of the SQL service, sorted.
func OpsGroupNames() []string {
	out := append(GroupNames(), SQLGroupNames()...)
	sort.Strings(out)
	return out
}

// SQLRow is one reading of the SQL service as figures: the time, the group it belongs to and its numbers.
type SQLRow struct {
	T       time.Time
	Group   string
	Figures map[string]float64
}

// SQLWindowRead says what ReadSQLWindow read and what stopped it.
type SQLWindowRead struct {
	Report blackbox.SQLReadReport
	// Hours is how many hourly files of the window were asked for.
	Hours int
	// BytesCut: the byte budget was spent before the window was read to its end.
	BytesCut bool
	// Stopped: each asked to stop (the row budget is spent).
	Stopped bool
	// Interrupted: the context ended (the wall cap or a cancel) before the window was read to its end.
	Interrupted bool
}

// Complete is true when nothing cut the read.
func (w SQLWindowRead) Complete() bool {
	r := w.Report
	return !w.BytesCut && !w.Stopped && !w.Interrupted && !r.Limited && !r.Locked && r.Dropped == 0
}

// countSQLSource counts the bytes taken from the SQL files, like countSource does for the recording files, and fails the read once the
// budget says no.
type countSQLSource struct {
	*countSource
	sql blackbox.SQLSource
}

func (c *countSQLSource) OpenSQLFile(ctx context.Context, name string) (io.ReadCloser, error) {
	if c.cut {
		return nil, errBytesCut
	}
	rc, err := c.sql.OpenSQLFile(ctx, name)
	if err != nil {
		return nil, err
	}
	return &countReader{rc: rc, c: c.countSource}, nil
}

// SQLWindowOptions says what ReadSQLWindow reads and what it may spend.
type SQLWindowOptions struct {
	// From and To are the window: From is included, To is not.
	From, To time.Time
	// AddRead is asked for every chunk of bytes taken from a SQL file. False means the byte budget is spent. Nil means no limit.
	AddRead func(n int64) bool
	// Extras names the kinds of the SQL extras to hand back (see SQLExtraKinds). Their lines are read and checked either way.
	Extras map[string]bool
}

// ReadSQLWindow reads the hourly SQL files that overlap [From, To), one hour at a time, oldest first, and hands the samples of each hour
// to each (false stops the read). Only one hour is held in memory at once. It never fails for a file that is missing, locked or damaged:
// the report says what happened and the next hour is tried. The error is only for a read that cannot start (too many Blackbox reads in
// this process). src must be a source that can open SQL files (a folder); any other gives Report.Unsupported.
func ReadSQLWindow(ctx context.Context, src blackbox.Source, opt SQLWindowOptions, each func(samples []blackbox.SQLSample) bool) (SQLWindowRead, *clicore.Error) {
	var out SQLWindowRead
	ss, ok := src.(blackbox.SQLSource)
	if !ok {
		out.Report.Unsupported = true
		return out, nil
	}
	cs := &countSQLSource{countSource: &countSource{Source: src, add: opt.AddRead}, sql: ss}
	for h := opt.From.UTC().Truncate(time.Hour); h.Before(opt.To); h = h.Add(time.Hour) {
		if ctx.Err() != nil {
			out.Interrupted = true
			break
		}
		out.Hours++
		from, to := h, h.Add(time.Hour)
		if opt.From.After(from) {
			from = opt.From
		}
		if opt.To.Before(to) {
			to = opt.To
		}
		samples, rep, err := blackbox.ReadSQLSamplesFor(ctx, cs, from, to, opt.Extras)
		r := &out.Report
		r.Files += rep.Files
		r.Samples += rep.Samples
		r.Lines += rep.Lines
		r.Missing += rep.Missing
		r.Dropped += rep.Dropped
		r.Corrupt += rep.Corrupt
		r.NotServed += rep.NotServed
		r.Torn += rep.Torn
		r.Newer = r.Newer || rep.Newer
		r.Locked = r.Locked || rep.Locked
		r.Unsupported = r.Unsupported || rep.Unsupported
		r.Limited = r.Limited || rep.Limited
		for k, n := range rep.Kinds {
			if r.Kinds == nil {
				r.Kinds = map[string]int{}
			}
			r.Kinds[k] += n
		}
		// A read that the context ends in the middle of a file comes back as a dropped file without an error, so the context is asked itself.
		out.Interrupted = ctx.Err() != nil
		if err != nil {
			switch {
			case out.Interrupted:
			case blackbox.KindOf(err) == blackbox.ReadBusy:
				return out, clicore.NewError(clicore.CodeIncomplete, "Too many Blackbox reads are running in this process.", "")
			default:
				r.Dropped++
			}
		}
		if len(samples) > 0 && each != nil && !each(samples) {
			out.Stopped = true
			break
		}
		if cs.cut {
			out.BytesCut = true
			break
		}
		if out.Interrupted {
			break
		}
	}
	// An ordinary account that may pass through the recordings folder but not list the sql folder sees "no such file" for every hour
	// (Windows hides what the account may not list). Say what is really the case when no hour could be opened.
	if out.Report.Files == 0 && out.Report.Missing > 0 && sqlFolderLocked(src) {
		out.Report.Locked = true
	}
	return out, nil
}

// sqlFolderLocked says whether the sql folder of a recordings folder exists but this account may not open it.
func sqlFolderLocked(src blackbox.Source) bool {
	fsrc, ok := src.(*blackbox.FolderSource)
	if !ok {
		return false
	}
	da, ok := fsrc.Access.(blackbox.DirAccess)
	if !ok {
		return false
	}
	f, err := os.Open(filepath.Join(da.Dir, blackbox.SQLDataSubdir))
	if f != nil {
		_ = f.Close()
	}
	return errors.Is(err, fs.ErrPermission)
}

// SQLRowBuilder turns the samples of the SQL service into rows, hour after hour. The health events of the window are held until Health is
// called, because the same event can be written into more than one sample: it counts once.
type SQLRowBuilder struct {
	from, to time.Time
	want     map[string]bool
	events   map[sqlEventKey]uint64
	// Capped is true when more distinct health events were seen than one read keeps.
	Capped bool
	// Truncated counts the samples that the SQL service cut at its own row cap: their totals are lower bounds.
	Truncated int
}

type sqlEventKey struct {
	kind string
	t    time.Time
}

// NewSQLRowBuilder starts a builder for the window and the SQL groups asked for (see IsSQLGroup).
func NewSQLRowBuilder(from, to time.Time, groups []string) *SQLRowBuilder {
	b := &SQLRowBuilder{from: from.UTC(), to: to.UTC(), want: map[string]bool{}, events: map[sqlEventKey]uint64{}}
	for _, g := range groups {
		if IsSQLGroup(g) {
			b.want[g] = true
		}
	}
	return b
}

// Add takes the samples of one hour and gives the rows of the sqlDmv and sqlDmv.qhash groups, in time order. Samples taken at the same
// moment (different kinds) share one sqlDmv row; the same goes for each sub-selector of the SQL extras.
func (b *SQLRowBuilder) Add(samples []blackbox.SQLSample) []SQLRow {
	var rows []SQLRow
	dmv := map[time.Time]*SQLRow{}
	ext := map[sqlExtraRowKey]*SQLRow{}
	for i := range samples {
		s := &samples[i]
		if s.Truncated {
			b.Truncated++
		}
		if blackbox.SQLExtraKind(s.Kind) || blackbox.SQLDailyKind(s.Kind) { // the reader's own list, so a new kind cannot be missing here
			b.addExtras(s, ext)
			continue
		}
		switch s.Kind {
		case "health", "deadlocks":
			if b.want[SQLHealthGroup] {
				b.addEvents(s)
			}
		case "qhash":
			if !b.want[SQLQhashGroup] {
				continue
			}
			if figs := sqlQueryFigures(s); len(figs) > 0 {
				rows = append(rows, SQLRow{T: s.T.UTC(), Group: SQLQhashGroup, Figures: figs})
			}
		default:
			if blackbox.SQLSharedAsked(s.Kind, func(sel string) bool { return b.want[sel] }) { // the lines of a sub-selector that this kind carries as well
				b.addExtras(s, ext)
			}
			if !b.want[SQLGroup] {
				continue
			}
			figs := SQLFigures(s)
			if len(figs) == 0 {
				continue
			}
			t := s.T.UTC()
			if row := dmv[t]; row != nil {
				for k, v := range figs {
					row.Figures[k] = v
				}
				continue
			}
			dmv[t] = &SQLRow{T: t, Group: SQLGroup, Figures: figs}
		}
	}
	for _, r := range dmv {
		rows = append(rows, *r)
	}
	for _, r := range ext {
		rows = append(rows, *r)
	}
	sortSQLRows(rows)
	return rows
}

type sqlExtraRowKey struct {
	t     time.Time
	group string
}

// addExtras puts the figures of one sample of the SQL extras into the row of each asked sub-selector that owns them. The things that get
// lines of their own (the busiest clerks, latch classes, pools and databases) are picked inside this one sample.
func (b *SQLRowBuilder) addExtras(s *blackbox.SQLSample, ext map[sqlExtraRowKey]*SQLRow) {
	figs := blackbox.SQLExtraFigures(s)
	if len(figs) == 0 {
		return
	}
	weights := map[string]map[string]float64{}
	for _, f := range figs {
		if f.Dim != "" {
			if weights[f.Dim] == nil {
				weights[f.Dim] = map[string]float64{}
			}
			weights[f.Dim][f.Item] += f.Weight
		}
	}
	keep := map[string]map[string]bool{}
	for dim, w := range weights {
		keep[dim] = blackbox.SQLTopItems(w, blackbox.SQLDimCap(dim))
	}
	t := s.T.UTC()
	for _, f := range figs {
		sel := blackbox.SQLExtraSelectorOf(f.Key)
		if sel == "" || !b.want[sel] || (f.Dim != "" && !keep[f.Dim][f.Item]) {
			continue
		}
		k := sqlExtraRowKey{t, sel}
		row := ext[k]
		if row == nil {
			row = &SQLRow{T: t, Group: sel, Figures: map[string]float64{}}
			ext[k] = row
		}
		row.Figures[f.Key] = f.Val
	}
}

func (b *SQLRowBuilder) addEvents(s *blackbox.SQLSample) {
	for _, e := range s.Health {
		t := e.T.UTC()
		if t.Before(b.from) || !t.Before(b.to) {
			continue
		}
		k := sqlEventKey{e.Kind, t}
		if _, seen := b.events[k]; !seen && len(b.events) >= sqlMaxHealthEvents {
			b.Capped = true
			continue
		}
		// Two copies of an instant collapse and the larger duration wins, so a repeat never understates a long wait.
		b.events[k] = max(b.events[k], e.Ms)
	}
}

// Health gives the rows of the sqlDmv.health group: one row per distinct event, at the time the event happened. A deadlock row has
// deadlocks 1; a long-wait row has longWaits 1 and longWaitMaxMs. Call it once, after every hour was added.
func (b *SQLRowBuilder) Health() []SQLRow {
	rows := make([]SQLRow, 0, len(b.events))
	for k, ms := range b.events {
		switch k.kind {
		case bbsql.HealthDeadlock:
			rows = append(rows, SQLRow{T: k.t, Group: SQLHealthGroup, Figures: map[string]float64{"deadlocks": 1}})
		case bbsql.HealthLongWait:
			rows = append(rows, SQLRow{T: k.t, Group: SQLHealthGroup, Figures: map[string]float64{"longWaits": 1, "longWaitMaxMs": float64(ms)}})
		}
	}
	sortSQLRows(rows)
	return rows
}

func sortSQLRows(rows []SQLRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		if !rows[i].T.Equal(rows[j].T) {
			return rows[i].T.Before(rows[j].T)
		}
		return rows[i].Group < rows[j].Group
	})
}

// topNames returns the names of m with the biggest values, at most n, in a fixed order (value first, then name).
func topNames(m map[string]float64, n int) map[string]bool {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > n {
		keys = keys[:n]
	}
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}

func maxFloat(a, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

// SQLFigures is the figures of one sample of the sqlDmv group, under the names of the chart lines without "sqlDmv.". Health events and
// query fingerprints have their own groups and give none here. A reading the service did not take is absent, never 0; a request list
// with no rows is a real zero, as in the chart.
func SQLFigures(s *blackbox.SQLSample) map[string]float64 { return sqlFigures(s, topNames) }

// sqlPick chooses which of the named things of one sample get lines of their own: topNames for a row, everyName for the ranked lists,
// which choose over the whole window.
type sqlPick func(m map[string]float64, n int) map[string]bool

func everyName(m map[string]float64, _ int) map[string]bool { return topNames(m, len(m)) }

func sqlFigures(s *blackbox.SQLSample, pick sqlPick) map[string]float64 {
	f := map[string]float64{}
	switch s.Kind {
	case "requests":
		var tasks, blocked, heads, maxWait, maxBlock float64
		byWait := map[string]float64{}
		for _, r := range s.Requests {
			tasks += float64(r.Tasks)
			blocked += float64(r.Blocked)
			heads += float64(r.HeadBlockers)
			maxWait = maxFloat(maxWait, float64(r.MaxWaitMs))
			maxBlock = maxFloat(maxBlock, float64(r.MaxBlockMs))
			byWait[r.WaitType] += float64(r.Tasks)
		}
		for w := range pick(byWait, sqlMaxReqWaitLines) {
			f["requestsByWait."+w+".tasks"] = byWait[w]
		}
		f["requests.tasks"], f["requests.blocked"], f["requests.headBlockers"] = tasks, blocked, heads
		f["requests.maxWaitMs"], f["requests.maxBlockMs"] = maxWait, maxBlock
	case "waits":
		ms := map[string]float64{}
		tasks := map[string]float64{}
		for _, w := range s.Waits {
			ms[w.WaitType] += float64(w.DeltaMs)
			tasks[w.WaitType] += float64(w.DeltaTasks)
		}
		for w := range pick(ms, sqlMaxWaitLines) {
			f["waits."+w+".deltaMs"] = ms[w]
			f["waits."+w+".deltaTasks"] = tasks[w]
		}
	case "schedulers":
		if s.Schedulers != nil {
			f["schedulers.currentTasks"] = float64(s.Schedulers.CurrentTasks)
			f["schedulers.runnableTasks"] = float64(s.Schedulers.RunnableTasks)
		}
	case "semaphores":
		for _, r := range s.Semaphores {
			if r.PoolID == nil || *r.PoolID < 0 || r.ResourceSemaphoreID < 0 {
				continue // an unreadable identity is missing, never pool 0
			}
			id := "pool" + strconv.Itoa(int(*r.PoolID)) + "sem" + strconv.Itoa(int(r.ResourceSemaphoreID))
			f["semaphores."+id+".grantees"] = float64(r.Grantees)
			f["semaphores."+id+".waiters"] = float64(r.Waiters)
			if r.Forced != nil {
				f["semaphores."+id+".forced"] = float64(*r.Forced)
			}
			if r.Timeouts != nil {
				f["semaphores."+id+".timeouts"] = float64(*r.Timeouts)
			}
		}
	case "tempdb":
		if s.Tempdb != nil {
			f["tempdb.internalBytes"] = float64(s.Tempdb.InternalPages) * sqlPageBytes
			f["tempdb.userBytes"] = float64(s.Tempdb.UserPages) * sqlPageBytes
		}
	case "filestats":
		sqlFileFigures(s, f, pick)
	case "waiting":
		sqlWaitingFigures(s, f, pick)
	case "blocking":
		for k, v := range blackbox.SQLBlockingFigures(s) {
			f[k] = v
		}
	case "locks":
		sqlLockFigures(s, f, pick)
	case "ag":
		if len(s.AG) == 0 {
			break
		}
		var n, notSync, syncing, synced, other float64
		for _, r := range s.AG {
			n++
			switch r.SyncState {
			case 0:
				notSync++
			case 1:
				syncing++
			case 2:
				synced++
			default:
				other++ // reverting, initializing
			}
		}
		f["ag.databases"], f["ag.notSynchronizing"], f["ag.synchronizing"], f["ag.synchronized"], f["ag.other"] = n, notSync, syncing, synced, other
	}
	return f
}

func sqlFileFigures(s *blackbox.SQLSample, f map[string]float64, pick sqlPick) {
	if len(s.FileStats) == 0 {
		return
	}
	type tot struct{ rStall, wStall, reads, writes float64 }
	var all tot
	byDB := map[uint32]*tot{}
	stall := map[string]float64{}
	for _, fs := range s.FileStats {
		all.rStall += float64(fs.ReadStallMs)
		all.wStall += float64(fs.WriteStallMs)
		all.reads += float64(fs.Reads)
		all.writes += float64(fs.Writes)
		t := byDB[fs.DatabaseID]
		if t == nil {
			t = &tot{}
			byDB[fs.DatabaseID] = t
		}
		t.rStall += float64(fs.ReadStallMs)
		t.wStall += float64(fs.WriteStallMs)
		t.reads += float64(fs.Reads)
		t.writes += float64(fs.Writes)
		stall["db"+strconv.FormatUint(uint64(fs.DatabaseID), 10)] += float64(fs.ReadStallMs) + float64(fs.WriteStallMs)
	}
	latency := func(prefix string, t tot) {
		if t.reads > 0 {
			f[prefix+"readLatencyMs"] = t.rStall / t.reads
		}
		if t.writes > 0 {
			f[prefix+"writeLatencyMs"] = t.wStall / t.writes
		}
	}
	latency("fileStats.", all)
	f["fileStats.reads"], f["fileStats.writes"] = all.reads, all.writes
	for name := range pick(stall, sqlMaxDBLines) {
		id, _ := strconv.ParseUint(name[2:], 10, 32)
		latency("fileStats."+name+".", *byDB[uint32(id)])
	}
}

func sqlWaitingFigures(s *blackbox.SQLSample, f map[string]float64, pick sqlPick) {
	var tasks, blocked, maxWait, maxBlock float64
	byType := map[string]float64{}
	for _, w := range s.Waiting {
		tasks += float64(w.Tasks)
		blocked += float64(w.Blocked)
		maxWait = maxFloat(maxWait, float64(w.MaxMs))
		maxBlock = maxFloat(maxBlock, float64(w.MaxBlockMs))
		byType[w.WaitType] += float64(w.Tasks)
	}
	for w := range pick(byType, sqlMaxWaitingLines) {
		f["waitingByType."+w+".tasks"] = byType[w]
	}
	f["waiting.tasks"] = tasks // a cut sample keeps the busiest groups: a lower bound
	if s.Truncated {
		return // the dropped groups are the smallest, so a blocked count or a longest wait could sit in them: give none
	}
	f["waiting.blocked"], f["waiting.maxWaitMs"], f["waiting.maxBlockMs"] = blocked, maxWait, maxBlock
}

func sqlLockFigures(s *blackbox.SQLSample, f map[string]float64, pick sqlPick) {
	var total, notGranted float64
	byType := map[string]float64{}
	byDB := map[string]float64{}
	for _, l := range s.Locks {
		n := float64(l.Count)
		total += n
		if l.Status != "GRANT" {
			notGranted += n
		}
		byType[l.Type] += n
		byDB["db"+strconv.FormatUint(uint64(l.DB), 10)] += n
	}
	f["locks.total"] = total
	if !s.Truncated { // waiters sit in small groups, which a cut drops first: never give a made-up low count
		f["locks.notGranted"] = notGranted
	}
	for t := range pick(byType, sqlMaxLockTypeLines) {
		f["locksByType."+t+".count"] = byType[t]
	}
	for d := range pick(byDB, sqlMaxLockDBLines) {
		f["locksByDb."+d+".count"] = byDB[d]
	}
}

// sqlQueryFigures is the cost of the busiest query and plan pairs of one sample (by CPU), the longest-execution lines of the pairs with
// the longest single execution (picked on their own: a query that ran long while blocked uses little CPU) and the plan lines of the pairs
// with a plan change or several plans (picked on their own too: a quiet pair that flipped plan is still served). The name of a pair is the
// fingerprint the service stored; a fingerprint is not query text.
func sqlQueryFigures(s *blackbox.SQLSample) map[string]float64 {
	cpu := map[string]float64{}
	longest := map[string]float64{}
	plan := map[string]float64{}
	byKey := map[string]bbsql.QHash{}
	for _, q := range s.QHashes {
		k := "qhash." + q.Hash
		if q.PlanHash != "" {
			k += "." + q.PlanHash
		}
		cpu[k] += float64(q.CPUUs)
		if r := blackbox.SQLQueryLongestRank(q); r > longest[k] {
			longest[k] = r
		}
		if r := blackbox.SQLQueryPlanRank(q); r > plan[k] {
			plan[k] = r
		}
		byKey[k] = q
	}
	f := map[string]float64{}
	for k := range topNames(cpu, blackbox.SQLQueryCostPairs) {
		q := byKey[k]
		for field, v := range blackbox.SQLQueryCostFigures(q) {
			f[k+"."+field] = v
		}
	}
	for k, r := range longest {
		if r == 0 {
			delete(longest, k)
		}
	}
	for k := range topNames(longest, blackbox.SQLQueryLongestPairs) {
		for field, v := range blackbox.SQLQueryLongestFigures(byKey[k]) {
			f[k+"."+field] = v
		}
	}
	for k, r := range plan {
		if r == 0 {
			delete(plan, k)
		}
	}
	for k := range topNames(plan, blackbox.SQLQueryPlanPairs) {
		for field, v := range blackbox.SQLQueryPlanFigures(byKey[k]) {
			f[k+"."+field] = v
		}
	}
	return f
}

func newAcc() *acc { return &acc{min: math.Inf(1), max: math.Inf(-1)} }

func (a *acc) add(v float64) {
	a.count++
	a.sum += v
	a.min, a.max = math.Min(a.min, v), math.Max(a.max, v)
}

// addFigures adds one row of named figures to a summary, the way add does for a sample.
func (z *summarizer) addFigures(figs map[string]float64) {
	for name, v := range figs {
		a := z.figs[name]
		if a == nil {
			if len(z.figs) >= maxFigures {
				z.capped = true
				continue
			}
			a = newAcc()
			z.figs[name] = a
		}
		a.add(v)
	}
}

// SummarizeSQL reads [From, To) of the SQL service and gives, per SQL group, count, min, max and mean of each figure. No row is kept. The
// count of a figure is the number of rows that carried it. The third result is how many samples the SQL service itself had cut at its row
// cap (their totals are lower bounds).
func SummarizeSQL(ctx context.Context, src blackbox.Source, opt SQLWindowOptions, groups []string) ([]GroupSummary, SQLWindowRead, int, *clicore.Error) {
	b := NewSQLRowBuilder(opt.From, opt.To, groups)
	sums := make([]*summarizer, len(groups))
	for i := range groups {
		sums[i] = newSummarizer()
	}
	feed := func(rows []SQLRow) {
		for _, r := range rows {
			for i, g := range groups {
				if g == r.Group {
					sums[i].addFigures(r.Figures)
				}
			}
		}
	}
	rd, e := ReadSQLWindow(ctx, src, opt, func(samples []blackbox.SQLSample) bool {
		feed(b.Add(samples))
		return true
	})
	feed(b.Health())
	out := make([]GroupSummary, len(groups))
	for i, g := range groups {
		out[i] = GroupSummary{Group: g, Figures: sums[i].figures(), Capped: sums[i].capped || (g == SQLHealthGroup && b.Capped)}
	}
	return out, rd, b.Truncated, e
}
