package blackbox

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"api-audit-explorer/internal/bbsql"
)

// The figures of the SQL extras (BL-792, GAP-10): memory, memory grants, worker and session pressure, open transactions, pending disk I/O, latch
// waits, Resource Governor pools, availability-group queues and the SQL Server performance counters; also the head blockers and the backup,
// restore, DBCC and rollback requests of bb:requests (sqlDmv.blocking, BL-815, BL-819, BL-1591), the wait time over all types of bb:waits
// (sqlDmv.perfLocking, BL-1591), the daily database options of bb:factsdb, Query Store
// among them (sqlDmv.dbOptions), and the daily server facts and settings (sqlDmv.cpu, BL-1590). One place turns a decoded SQLSample of
// those kinds into named numbers, so the chart series (internal/server) and the one-shot ops reader (internal/clioffline) name and compute them
// alike. Numbers only: no query text, login, host, program or database name. A thing with a name of its own (a memory clerk, a latch class) is
// the engine's own name; a database or pool is its number.
//
// A key is "<family>[.<item>].<field>", the chart key without its "sqlDmv." prefix. Fixed lines have no item. Lines about a named thing carry
// a Dim, an Item and a Weight, so the caller keeps the busiest few: the chart over the whole window, the ops reader inside one sample.

// SQLFig is one figure of an extras sample.
type SQLFig struct {
	Key string
	Val float64
	// Dim is "" for a fixed line, else what kind of thing the line is about: "clerk", "latch", "pool", "agdb", "perfdb", "blocker" or
	// "factsdb".
	Dim string
	// Item names the thing inside its Dim (a clerk type, a latch class, "pool2", "db5"); Weight ranks it against the others of its Dim.
	Item   string
	Weight float64
}

// The most things of each Dim that get lines of their own (the chart's, over the window; the ops reader's, inside one sample).
const (
	SQLMaxClerkLines     = 6 // memory clerks: pages and virtual memory, 2 lines each
	SQLMaxLatchLines     = 8 // latch classes: waits and wait time, 2 lines each
	SQLMaxPoolLines      = 4 // Resource Governor pools: 7 lines each
	SQLMaxAGDBLines      = 5 // availability databases: 4 lines each
	SQLMaxPerfDBLines    = 3 // databases for the per-database counters: 10 lines each
	SQLMaxBlockerLines   = 5 // head blockers (a session and the query it ran): 2 lines each
	SQLMaxSettingLines   = 3 // server settings whose change is waiting: 2 lines each
	SQLMaxFactsDBLines   = 4 // databases whose options get lines of their own: 4 lines each
	SQLMaxBackupLines    = 5 // databases backed up longest ago: 3 lines each
	SQLMaxCheckDBLines   = 5 // databases checked longest ago: 1 line each
	SQLMaxJobLines       = 8 // SQL Server Agent jobs: 2 lines each
	SQLMaxTraceFlagLines = 8 // global trace flags that are on: 1 line each
	SQLMaxIncidentLines  = 5 // databases, error numbers, nodes, spinlocks and plan types of the incident samplers
	SQLMaxStorePlans     = 4 // Query Store plans with the longest run: 8 lines each
	SQLMaxStoreDBs       = 4 // databases whose Query Store was visited: 1 or 2 lines each
)

// SQLDimCap is how many things of a Dim get lines of their own.
func SQLDimCap(dim string) int {
	switch dim {
	case "clerk":
		return SQLMaxClerkLines
	case "latch":
		return SQLMaxLatchLines
	case "pool":
		return SQLMaxPoolLines
	case "agdb":
		return SQLMaxAGDBLines
	case "perfdb":
		return SQLMaxPerfDBLines
	case "blocker":
		return SQLMaxBlockerLines
	case "factsdb":
		return SQLMaxFactsDBLines
	case "setting":
		return SQLMaxSettingLines
	case "backupdb":
		return SQLMaxBackupLines
	case "checkdbdb":
		return SQLMaxCheckDBLines
	case "job":
		return SQLMaxJobLines
	case "traceflag":
		return SQLMaxTraceFlagLines
	case "logreusedb", "connerr", "excerr", "vlfdb", "memnode", "vsdb", "spinlock", "plantype", "mirrordb",
		"pvsdb", "broker", "clockhand":
		return SQLMaxIncidentLines
	case "storeplan":
		return SQLMaxStorePlans
	case "storedb":
		return SQLMaxStoreDBs
	}
	return 0
}

// SQLTopItems returns the items with the biggest weights, at most n, ties broken by name (so the same samples always give the same lines).
func SQLTopItems(weights map[string]float64, n int) map[string]bool {
	items := make([]string, 0, len(weights))
	for k := range weights {
		items = append(items, k)
	}
	sort.Slice(items, func(i, j int) bool {
		if weights[items[i]] != weights[items[j]] {
			return weights[items[i]] > weights[items[j]]
		}
		return items[i] < items[j]
	})
	if len(items) > n {
		items = items[:n]
	}
	out := make(map[string]bool, len(items))
	for _, k := range items {
		out[k] = true
	}
	return out
}

// The sub-selectors of the SQL extras, in the order they are listed. Each one asks for the lines of a few key families. They exist because
// one answer holds at most 40 lines on the command line and the AI tools, and these families together hold far more. The plain sqlDmv
// selector never includes them.
var sqlExtraSelectors = []struct {
	name     string
	families []string
}{
	{"sqlDmv.memory", []string{"mem", "memClerks", "grants"}},
	{"sqlDmv.pressure", []string{"workers", "conns", "trans", "pendingIo", "latches"}},
	{"sqlDmv.pools", []string{"rg"}},
	{"sqlDmv.agDetail", []string{"agDetail"}},
	{"sqlDmv.perfBuffer", []string{"perfBuffer"}},
	{"sqlDmv.perfMemory", []string{"perfMemory"}},
	{"sqlDmv.perfActivity", []string{"perfActivity"}},
	{"sqlDmv.perfLocking", []string{"perfLocking", "waitTotals"}},
	{"sqlDmv.perfDatabases", []string{"perfDatabases"}},
	{"sqlDmv.blocking", []string{"headBlocker", "maint"}},
	{"sqlDmv.dbOptions", []string{"factsDb"}},
	{"sqlDmv.cpu", []string{"cpuSplit", "server", "settings"}},
	{"sqlDmv.upkeep", []string{"backups", "checkdb", "suspect", "traceFlags"}},
	{"sqlDmv.jobs", []string{"jobs"}},
	{"sqlDmv.errors", []string{"connErrors", "exceptions", "logReuse", "vlf", "mirroring", "replica"}},
	{"sqlDmv.internals", []string{"spinlocks", "memNodes", "planCache", "versionStore"}},
	{"sqlDmv.cluster", []string{"quorum", "clusterNodes", "pvs"}},
	{"sqlDmv.caches", []string{"memBrokers", "clockHands"}},
	{"sqlDmv.queryStore", []string{"queryStore"}},
}

// SQLExtraSelectors lists the sub-selectors of the SQL extras (sqlDmv.memory and so on), in a fixed order.
func SQLExtraSelectors() []string {
	out := make([]string, len(sqlExtraSelectors))
	for i, s := range sqlExtraSelectors {
		out[i] = s.name
	}
	return out
}

// IsSQLExtraSelector says whether name is one of the sub-selectors of the SQL extras.
func IsSQLExtraSelector(name string) bool {
	for _, s := range sqlExtraSelectors {
		if s.name == name {
			return true
		}
	}
	return false
}

// SQLExtraSelectorOf gives the sub-selector that owns a chart key ("sqlDmv.mem.processBytes", or the same without the prefix), or "" when
// the key is not one of the extras.
func SQLExtraSelectorOf(key string) string {
	key = strings.TrimPrefix(key, "sqlDmv.")
	fam, _, _ := strings.Cut(key, ".")
	for _, s := range sqlExtraSelectors {
		for _, f := range s.families {
			if f == fam {
				return s.name
			}
		}
	}
	return ""
}

// SQLExtraFamilies lists the key families a sub-selector stands for (nil for another name).
func SQLExtraFamilies(selector string) []string {
	for _, s := range sqlExtraSelectors {
		if s.name == selector {
			return append([]string(nil), s.families...)
		}
	}
	return nil
}

// SQLExtraKindsOf lists the sample kinds whose figures a sub-selector asks for (the kinds to hand to ReadSQLSamplesFor).
func SQLExtraKindsOf(selector string) []string {
	var out []string
	for _, fam := range SQLExtraFamilies(selector) {
		switch fam {
		case "mem", "grants", "workers", "conns", "trans", "latches", "rg":
			out = append(out, fam)
		case "memClerks":
			out = append(out, "memclerks")
		case "pendingIo":
			out = append(out, "pendingio")
		case "agDetail":
			out = append(out, "agdetail")
		case "headBlocker", "maint": // read from the Standard bb:requests lines, which every read hands back
			out = append(out, "requests")
		case "waitTotals": // a Standard kind too
			out = append(out, "waits")
		case "factsDb":
			out = append(out, "factsdb")
		case "server":
			out = append(out, "facts")
		case "settings":
			out = append(out, "factscfg")
		case "cpuSplit":
			out = append(out, "cpusplit")
		case "backups", "checkdb", "suspect":
			out = append(out, fam)
		case "traceFlags":
			out = append(out, "traceflags")
		case "jobs":
			out = append(out, "jobfails", "jobsrunning")
		case "connErrors", "logReuse", "memNodes", "planCache", "versionStore", "clusterNodes", "memBrokers", "clockHands":
			out = append(out, strings.ToLower(fam))
		case "exceptions", "vlf", "mirroring", "replica", "spinlocks", "quorum", "pvs":
			out = append(out, fam)
		case "queryStore":
			out = append(out, "querystore")
		default: // the perf families all come from the one counter kind
			out = append(out, "perfctr")
		}
	}
	return out
}

// SQLExtraKind says whether a sample kind is one of the extras that this file turns into figures.
func SQLExtraKind(kind string) bool {
	switch kind {
	case "mem", "memclerks", "grants", "workers", "conns", "trans", "pendingio", "latches", "rg", "agdetail", "perfctr", "querystore":
		return true
	}
	return slices.Contains(sqlUpkeepKinds, kind) || slices.Contains(sqlIncidentKinds, kind) || slices.Contains(sqlClusterKinds, kind)
}

// SQLExtraFigureKind says whether SQLExtraFigures can give figures for a sample kind: the extras above, the head blockers and the
// maintenance requests of bb:requests (sqlDmv.blocking), the wait totals of bb:waits (sqlDmv.perfLocking) and the daily facts (sqlDmv.dbOptions and sqlDmv.cpu).
func SQLExtraFigureKind(kind string) bool {
	return SQLExtraKind(kind) || SQLSharedKind(kind) || SQLDailyKind(kind)
}

// SQLSharedKind says whether a Standard sample kind, which the plain sqlDmv group draws, gives lines to a sub-selector as well.
func SQLSharedKind(kind string) bool { return kind == "requests" || kind == "waits" }

// SQLSharedAsked says whether one of the asked groups takes lines from the shared kind (see SQLSharedKind).
func SQLSharedAsked(kind string, asked func(selector string) bool) bool {
	return SQLSharedKind(kind) && slices.ContainsFunc(SQLExtraSelectors(), func(sel string) bool {
		return asked(sel) && slices.Contains(SQLExtraKindsOf(sel), kind)
	})
}

// SQLDailyKind says whether a sample kind is one of the facts read once a day: the server, its databases and its settings.
func SQLDailyKind(kind string) bool {
	return kind == "facts" || kind == "factsdb" || kind == "factscfg"
}

const bytesPerKb = 1024

func kb(n uint64) float64 { return float64(n) * bytesPerKb }

// SQLExtraFigures turns one sample of an extras kind into its figures. Other kinds give none. A reading the recorder did not take is
// absent, never 0: an empty sample gives nothing, and a figure that exists only beside an earlier reading (a page-fault count, a pool's
// change since the last reading) is left out when the line did not carry it. A sample the recorder cut at its row cap gives no total that
// the dropped rows could have changed.
func SQLExtraFigures(s *SQLSample) []SQLFig {
	var out []SQLFig
	add := func(key string, v float64) { out = append(out, SQLFig{Key: key, Val: v}) }
	addItem := func(dim, item, key string, v, weight float64) {
		out = append(out, SQLFig{Key: key, Val: v, Dim: dim, Item: item, Weight: weight})
	}
	switch s.Kind {
	case "mem":
		if m := s.Mem; m != nil {
			add("mem.processBytes", kb(m.ProcKb))
			add("mem.utilizationPct", float64(m.UtilPct))
			add("mem.lockedBytes", kb(m.LockedKb))
			add("mem.largePageBytes", kb(m.LargeKb))
			add("mem.commitAvailableBytes", kb(m.CommitAvail))
			if m.PageFaults != nil {
				add("mem.pageFaults", float64(*m.PageFaults))
			}
			add("mem.processMemoryLow", float64(m.ProcLow))
			add("mem.virtualMemoryLow", float64(m.VirtLow))
			add("mem.systemTotalBytes", kb(m.SysTotalKb))
			add("mem.systemAvailableBytes", kb(m.SysAvailKb))
			add("mem.pageFileTotalBytes", kb(m.PfTotalKb))
			add("mem.pageFileAvailableBytes", kb(m.PfAvailKb))
			add("mem.systemCacheBytes", kb(m.CacheKb))
			add("mem.pagedPoolBytes", kb(m.PagedKb))
			add("mem.nonpagedPoolBytes", kb(m.NonpagedKb))
			add("mem.systemMemoryHigh", float64(m.SysHighState))
			add("mem.systemMemoryLow", float64(m.SysLowState))
		}
	case "memclerks":
		for _, c := range s.MemClerks {
			w := float64(c.PagesKb) + float64(c.VmKb)
			addItem("clerk", c.Type, "memClerks."+c.Type+".pagesBytes", kb(c.PagesKb), w)
			addItem("clerk", c.Type, "memClerks."+c.Type+".virtualBytes", kb(c.VmKb), w)
			watchedClerkFigure(c, add)
		}
		for _, c := range s.More.Clerks { // too small for the ten biggest: no line of its own, so the biggest stay what they were
			watchedClerkFigure(c, add)
		}
	case "grants":
		if g := s.Grants; g != nil {
			add("grants.total", float64(g.Total))
			add("grants.waiting", float64(g.Waiting))
			add("grants.requestedBytes", kb(g.RequestedKb))
			add("grants.grantedBytes", kb(g.GrantedKb))
			add("grants.usedBytes", kb(g.UsedKb))
			add("grants.maxWaitMs", float64(g.MaxWaitMs))
			m := s.More.Grants
			switch {
			case g.Total == 0: // the largest of none; the recorder writes no second line for it
				add("grants.largestGrantedBytes", 0)
				add("grants.largestRequestedBytes", 0)
			case m != nil:
				if m.MaxGrantedKb != nil {
					add("grants.largestGrantedBytes", kb(*m.MaxGrantedKb))
				}
				if m.MaxRequestedKb != nil {
					add("grants.largestRequestedBytes", kb(*m.MaxRequestedKb))
				}
			}
		}
	case "workers":
		if w := s.Workers; w != nil {
			add("workers.total", float64(w.Total))
			add("workers.running", float64(w.Running))
			add("workers.runnable", float64(w.Runnable))
			add("workers.suspended", float64(w.Suspended))
			add("workers.sick", float64(w.Sick))
			add("workers.preemptive", float64(w.Preemptive))
		}
	case "conns":
		if c := s.Conns; c != nil {
			add("conns.total", float64(c.Total))
			add("conns.user", float64(c.User))
			add("conns.running", float64(c.Running))
			add("conns.sleeping", float64(c.Sleeping))
			add("conns.inTransaction", float64(c.InTran))
			add("conns.idleInTransactionSec", float64(c.IdleTranMaxSec))
			if c.InTran == 0 || c.Sleeping == 0 { // so none is both; the recorder writes no second line for it
				add("conns.idleInTransaction", 0)
			} else if m := s.More.Conns; m != nil {
				add("conns.idleInTransaction", float64(m.IdleTran))
			}
		}
	case "trans":
		if t := s.Trans; t != nil {
			add("trans.open", float64(t.Open))
			add("trans.oldestSec", float64(t.OldestSec))
			add("trans.rollingBack", float64(t.RollingBack))
			if t.Open == 0 { // no second line for it either
				add("trans.implicit", 0)
			} else if m := s.More.Trans; m != nil {
				add("trans.implicit", float64(m.Implicit))
			}
		}
	case "pendingio":
		if p := s.PendingIO; p != nil {
			add("pendingIo.total", float64(p.Total))
			add("pendingIo.disk", float64(p.Disk))
			add("pendingIo.inOs", float64(p.InOS))
			add("pendingIo.inSql", float64(p.InSQL))
		}
	case "latches":
		var waits, ms float64
		for _, l := range s.Latches {
			waits += float64(l.DeltaWaits)
			ms += float64(l.DeltaMs)
			addItem("latch", l.Class, "latches."+l.Class+".waits", float64(l.DeltaWaits), float64(l.DeltaMs))
			addItem("latch", l.Class, "latches."+l.Class+".waitMs", float64(l.DeltaMs), float64(l.DeltaMs))
		}
		if len(s.Latches) > 0 { // a sample with no rows is a first or idle reading: not a made-up zero
			add("latches.waits", waits) // a cut sample keeps the classes that waited longest: a lower bound
			add("latches.waitMs", ms)
		}
	case "rg":
		if len(s.RG) == 0 {
			break
		}
		var waiters, active, timeouts, oom float64
		allDelta := true
		for _, r := range s.RG {
			item := "pool" + strconv.FormatUint(uint64(r.PoolID), 10)
			p := "rg." + item + "."
			w := float64(r.UsedKb)
			waiters += float64(r.Waiters)
			active += float64(r.Active)
			addItem("pool", item, p+"usedBytes", kb(r.UsedKb), w)
			addItem("pool", item, p+"targetBytes", kb(r.TargetKb), w)
			addItem("pool", item, p+"waiters", float64(r.Waiters), w)
			addItem("pool", item, p+"activeGrants", float64(r.Active), w)
			if r.CPUMs != nil && r.GrantTimeouts != nil && r.OOMCount != nil {
				timeouts += float64(*r.GrantTimeouts)
				oom += float64(*r.OOMCount)
				addItem("pool", item, p+"cpuMs", float64(*r.CPUMs), w)
				addItem("pool", item, p+"grantTimeouts", float64(*r.GrantTimeouts), w)
				addItem("pool", item, p+"oomCount", float64(*r.OOMCount), w)
			} else {
				allDelta = false
			}
		}
		if !s.Truncated { // the pools that a cut drops are the ones with the highest ids: a total over the rest would understate
			add("rg.waiters", waiters)
			add("rg.activeGrants", active)
			if allDelta {
				add("rg.grantTimeouts", timeouts)
				add("rg.oomCount", oom)
			}
		}
	case "agdetail":
		agDetailFigures(s, add, addItem)
	case "perfctr":
		for _, c := range slices.Concat(s.Perf, s.More.Perf) {
			lane, ok := perfLanes[c.K]
			if !ok {
				continue
			}
			v := float64(c.V)
			if lane.mul != 0 {
				v *= lane.mul
			}
			if c.DB == nil {
				add(lane.family+"."+lane.name, v)
				continue
			}
			item := "db" + strconv.FormatUint(uint64(*c.DB), 10)
			var w float64
			if lane.name == "transactions" || lane.name == "logFlushedBytes" {
				w = v
			}
			addItem("perfdb", item, lane.family+"."+item+"."+lane.name, v, w)
		}
	case "requests":
		requestsExtraFigures(s, add, addItem)
	case "waits":
		waitTotalFigures(s, add)
	case "factsdb":
		factsDBFigures(s, add, addItem)
	case "facts":
		serverFigures(s, add)
	case "factscfg":
		settingFigures(s, add, addItem)
	case "querystore":
		queryStoreFigures(s, addItem)
	default:
		upkeepFigures(s, add, addItem)
	}
	return out
}

// watchedClerkFigure draws one of the two clerks that are recorded at any size (BL-1591).
func watchedClerkFigure(c bbsql.MemClerk, add func(string, float64)) {
	switch c.Type {
	case bbsql.ClerkTokenPerm:
		add("memClerks.tokenPermBytes", kb(c.PagesKb)+kb(c.VmKb))
	case bbsql.ClerkXTP:
		add("memClerks.inMemoryOltpBytes", kb(c.PagesKb)+kb(c.VmKb))
	}
}

// watchedWaitLines names the lines of the wait types that are recorded however short they are (bbsql.WatchedWaits): SQL Server has no worker thread free, no memory for a
// query to run or to be compiled, had to try a disk read or write again, or holds requests back at a Resource Governor limit.
var watchedWaitLines = map[string]string{
	"THREADPOOL": "threadpoolMs", "RESOURCE_SEMAPHORE": "memoryGrantMs", "RESOURCE_SEMAPHORE_QUERY_COMPILE": "compileMemoryMs",
	"IO_RETRY": "ioRetryMs", "RESMGR_THROTTLED": "governorMs", "PREEMPTIVE_DEBUG": "debuggerMs",
}

// waitTotalFigures draws the wait time over every wait type of one bb:waits sample and that of the watched types (BL-1591), from its second
// line; a recording from before BL-1591 has none and gives nothing. A watched type that is on neither list of the line was read and waited
// 0; one the server never returned gives no line. A reading that found the statistics cleared says so and holds no time.
func waitTotalFigures(s *SQLSample, add func(string, float64)) {
	m := s.More.Waits
	if m == nil {
		return
	}
	add("waitTotals.cleared", float64(m.Cleared))
	if m.Cleared != 0 {
		return
	}
	add("waitTotals.waitMs", float64(m.AllMs))
	add("waitTotals.waits", float64(m.AllTasks))
	ms := map[string]float64{}
	for _, w := range m.Watched {
		ms[w.WaitType] = float64(w.DeltaMs)
	}
	for _, waitType := range bbsql.WatchedWaits {
		if !slices.Contains(m.Unread, waitType) {
			add("waitTotals."+watchedWaitLines[waitType], ms[waitType])
		}
	}
}

// requestsExtraFigures draws the head blockers (BL-815), the backup, restore and DBCC requests (BL-819) and the rollbacks (BL-1591) of one bb:requests sample. A head
// blocker is named by its session number and the query hash of what it ran ("s52_0x..."), never by a login, host or statement; its lines are
// the longest block in the wait-type groups whose longest direct block it heads, and the tasks blocked in those groups, drawn only when it
// was the one head blocker of each (a group with two head blockers mixes their victims). The writer stores neither reading when there is
// none, and a recording older than BL-815 or BL-819 cannot say, so no line is ever drawn at 0. A sample the recorder cut at its row cap gives
// no maintenance total, because the dropped groups could have held more.
func requestsExtraFigures(s *SQLSample, add func(string, float64), addItem func(dim, item, key string, v, weight float64)) {
	type blocker struct {
		maxBlockMs, blocked float64
		shared              bool // a group it headed had more than one head blocker, so its blocked count is not all this session's
	}
	var order []string
	byItem := map[string]*blocker{}
	var maintOps, maxPct float64
	havePct := false
	for _, r := range s.Requests {
		maintOps += float64(r.MaintOps)
		if r.MaintMaxPct != nil && (!havePct || *r.MaintMaxPct > maxPct) {
			maxPct, havePct = *r.MaintMaxPct, true
		}
		item, ok := sqlHeadBlockerItem(r)
		if !ok {
			continue
		}
		b := byItem[item]
		if b == nil {
			b = &blocker{}
			byItem[item] = b
			order = append(order, item)
		}
		b.maxBlockMs = maxF(b.maxBlockMs, float64(r.MaxBlockMs))
		b.blocked += float64(r.Blocked)
		b.shared = b.shared || r.HeadBlockers != 1
	}
	for _, item := range order {
		b := byItem[item]
		addItem("blocker", item, "headBlocker."+item+".maxBlockMs", b.maxBlockMs, b.maxBlockMs)
		if !b.shared { // review: with two head blockers in a group, the group's blocked count is not this session's alone
			addItem("blocker", item, "headBlocker."+item+".blockedTasks", b.blocked, b.maxBlockMs)
		}
	}
	if s.Truncated {
		return
	}
	if maintOps > 0 {
		add("maint.ops", maintOps)
	}
	if havePct {
		add("maint.maxPct", maxPct)
	}
	if m := s.More.Requests; m != nil {
		add("maint.rollbacks", float64(m.RollbackOps))
		if m.RollbackMinPct != nil {
			add("maint.rollbackPct", *m.RollbackMinPct)
		}
	}
}

// sqlHeadBlockerItem names the head blocker of one bb:requests group: "s<session>", with "_<query hash>" when the blocker was running a
// statement. A group without a head-blocker identity (none was blocking, or a recording older than BL-815) has none.
func sqlHeadBlockerItem(r bbsql.Requests) (string, bool) {
	if r.HeadSessionID == nil {
		return "", false
	}
	item := "s" + strconv.FormatUint(uint64(*r.HeadSessionID), 10)
	if r.HeadQueryHash != nil {
		item += "_" + *r.HeadQueryHash
	}
	return item, true
}

// The option values of sys.databases the database counts read: recovery_model 1 FULL, 2 BULK_LOGGED, 3 SIMPLE; state 0 ONLINE;
// page_verify_option 2 CHECKSUM; snapshot_isolation_state 1 ON. The writer stores 255 for a value it could not read.
const (
	sqlRecoveryFull       = 1
	sqlRecoveryBulkLogged = 2
	sqlRecoverySimple     = 3
	sqlStateOnline        = 0
	sqlPageVerifyChecksum = 2
	sqlSnapshotOn         = 1
	sqlOptionUnreadable   = 255
)

// factsDBFigures draws the daily database options of one bb:factsdb sample (sys.databases, ids and numbers only, never a database name): how
// many databases have Query Store, auto-shrink, auto-close and the other options on, and the 0-or-1 options of the riskiest databases by
// number. An option the writer stored as unreadable (255) is not counted. A sample the recorder cut at its row cap gives no count, because
// the dropped databases could have changed it.
func factsDBFigures(s *SQLSample, add func(string, float64), addItem func(dim, item, key string, v, weight float64)) {
	if len(s.FactsDB) == 0 {
		return
	}
	var qs, shrink, closeOn, rcsi, snap, ro, enc, notOnline, notChecksum, noCreate, noUpdate, full, bulk, simple float64
	for _, d := range s.FactsDB {
		qs += float64(d.QueryStore)
		shrink += float64(d.AutoShrink)
		closeOn += float64(d.AutoClose)
		rcsi += float64(d.RCSI)
		ro += float64(d.ReadOnly)
		enc += float64(d.Encrypted)
		noCreate += float64(1 - d.AutoCreate)
		noUpdate += float64(1 - d.AutoUpdate)
		if d.Snapshot == sqlSnapshotOn {
			snap++
		}
		offline := d.State != sqlStateOnline && d.State != sqlOptionUnreadable
		if offline {
			notOnline++
		}
		weakVerify := d.PageVerify != sqlPageVerifyChecksum && d.PageVerify != sqlOptionUnreadable
		if weakVerify {
			notChecksum++
		}
		switch d.Recovery {
		case sqlRecoveryFull:
			full++
		case sqlRecoveryBulkLogged:
			bulk++
		case sqlRecoverySimple:
			simple++
		}
		item := "db" + strconv.FormatUint(uint64(d.DatabaseID), 10)
		w := factsDBRisk(d, offline, weakVerify)
		addItem("factsdb", item, "factsDb."+item+".queryStore", float64(d.QueryStore), w)
		addItem("factsdb", item, "factsDb."+item+".autoShrink", float64(d.AutoShrink), w)
		addItem("factsdb", item, "factsDb."+item+".autoClose", float64(d.AutoClose), w)
		addItem("factsdb", item, "factsDb."+item+".rcsi", float64(d.RCSI), w)
	}
	if s.Truncated {
		return
	}
	add("factsDb.databases", float64(len(s.FactsDB)))
	add("factsDb.queryStoreOn", qs)
	add("factsDb.autoShrinkOn", shrink)
	add("factsDb.autoCloseOn", closeOn)
	add("factsDb.rcsiOn", rcsi)
	add("factsDb.snapshotIsolationOn", snap)
	add("factsDb.readOnly", ro)
	add("factsDb.encrypted", enc)
	add("factsDb.notOnline", notOnline)
	add("factsDb.pageVerifyNotChecksum", notChecksum)
	add("factsDb.autoCreateStatsOff", noCreate)
	add("factsDb.autoUpdateStatsOff", noUpdate)
	add("factsDb.recoveryFull", full)
	add("factsDb.recoveryBulkLogged", bulk)
	add("factsDb.recoverySimple", simple)
	factsDBOptionFigures(s, add)
}

// factsDBRisk ranks a database for a line of its own: one that is not online, shrinks or closes itself, has a weak page check, keeps no
// statistics up to date or has Query Store off comes first.
func factsDBRisk(d bbsql.FactsDB, offline, weakVerify bool) float64 {
	r := 4*float64(d.AutoShrink) + 4*float64(d.AutoClose) + float64(1-d.AutoCreate) + float64(1-d.AutoUpdate) + float64(1-d.QueryStore)
	if d.DatabaseID <= 4 { // Query Store cannot be on for master, tempdb, model or msdb: off is not a risk there
		r -= float64(1 - d.QueryStore)
	}
	if offline {
		r += 8
	}
	if weakVerify {
		r += 2
	}
	return r
}

// agDetailFigures draws one bb:agdetail sample. The recorder writes two rows per database (this server's own copy and the other copies);
// a database's queue is the largest of its rows and its rate the lowest one reported (a 0 beside a big queue is a stalled copy).
func agDetailFigures(s *SQLSample, add func(string, float64), addItem func(dim, item, key string, v, weight float64)) {
	if len(s.AGDetail) == 0 {
		return
	}
	type db struct {
		sendQ, redoQ, sendRate, redoRate uint64
		hasSendQ, hasRedoQ               bool
		hasSendRate, hasRedoRate         bool
		notHealthy, suspended            bool
	}
	byDB := map[uint32]*db{}
	for _, r := range s.AGDetail {
		d := byDB[r.DatabaseID]
		if d == nil {
			d = &db{}
			byDB[r.DatabaseID] = d
		}
		if r.SendQKb != nil {
			d.sendQ, d.hasSendQ = max(d.sendQ, *r.SendQKb), true
		}
		if r.RedoQKb != nil {
			d.redoQ, d.hasRedoQ = max(d.redoQ, *r.RedoQKb), true
		}
		if r.SendRate != nil {
			d.sendRate = pickMin(d.sendRate, *r.SendRate, d.hasSendRate)
			d.hasSendRate = true
		}
		if r.RedoRate != nil {
			d.redoRate = pickMin(d.redoRate, *r.RedoRate, d.hasRedoRate)
			d.hasRedoRate = true
		}
		if r.Health != nil && *r.Health < 2 {
			d.notHealthy = true
		}
		if r.Suspended == 1 {
			d.suspended = true
		}
	}
	ids := make([]uint32, 0, len(byDB))
	for id := range byDB {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var maxSend, maxRedo, notHealthy, suspended float64
	var anySend, anyRedo bool
	for _, id := range ids {
		d := byDB[id]
		item := "db" + strconv.FormatUint(uint64(id), 10)
		w := float64(d.sendQ) + float64(d.redoQ)
		if d.hasSendQ {
			addItem("agdb", item, "agDetail."+item+".sendQueueBytes", kb(d.sendQ), w)
			maxSend, anySend = maxF(maxSend, kb(d.sendQ)), true
		}
		if d.hasRedoQ {
			addItem("agdb", item, "agDetail."+item+".redoQueueBytes", kb(d.redoQ), w)
			maxRedo, anyRedo = maxF(maxRedo, kb(d.redoQ)), true
		}
		if d.hasSendRate {
			addItem("agdb", item, "agDetail."+item+".sendRateBytesPerSec", kb(d.sendRate), w)
		}
		if d.hasRedoRate {
			addItem("agdb", item, "agDetail."+item+".redoRateBytesPerSec", kb(d.redoRate), w)
		}
		if d.notHealthy {
			notHealthy++
		}
		if d.suspended {
			suspended++
		}
	}
	if s.Truncated {
		return // the cut drops the databases with the highest ids: a count or a largest queue over the rest could understate
	}
	add("agDetail.notHealthy", notHealthy)
	add("agDetail.suspended", suspended)
	if anySend {
		add("agDetail.sendQueueBytes", maxSend)
	}
	if anyRedo {
		add("agDetail.redoQueueBytes", maxRedo)
	}
}

func pickMin(cur, v uint64, have bool) uint64 {
	if !have || v < cur {
		return v
	}
	return cur
}

func maxF(a, b float64) float64 {
	if b > a {
		return b
	}
	return a
}

// perfLane names one performance counter of the writer's fixed table (bbsql.PerfKeys) as a chart line: the family it belongs to (and so
// the sub-selector that reaches it), its field name, and a factor when the stored number is not in the unit of the line (kilobytes to bytes,
// basis points to a percent).
type perfLane struct {
	family, name string
	mul          float64 // 0 means 1
}

const (
	kbMul  = bytesPerKb
	bpsPct = 0.01 // basis points (10000 = 100%) to a percent
)

// perfLanes is keyed by the writer's counter key. TestPerfLanesCoverEveryWriterKey keeps it in step with bbsql.PerfKeys.
var perfLanes = map[string]perfLane{
	"bm.ple":       {"perfBuffer", "pageLifeExpectancy", 0},
	"bm.hit":       {"perfBuffer", "cacheHitPct", bpsPct},
	"bm.reads":     {"perfBuffer", "pageReads", 0},
	"bm.writes":    {"perfBuffer", "pageWrites", 0},
	"bm.lookups":   {"perfBuffer", "pageLookups", 0},
	"bm.lazy":      {"perfBuffer", "lazyWrites", 0},
	"bm.ckpt":      {"perfBuffer", "checkpointPages", 0},
	"bm.bgwriter":  {"perfBuffer", "backgroundWriterPages", 0},
	"bm.freestall": {"perfBuffer", "freeListStalls", 0},
	"bm.readahead": {"perfBuffer", "readaheadPages", 0},
	"bm.dbpages":   {"perfBuffer", "databasePages", 0},
	"bm.target":    {"perfBuffer", "targetPages", 0},

	"mm.total":     {"perfMemory", "totalServerBytes", kbMul},
	"mm.target":    {"perfMemory", "targetServerBytes", kbMul},
	"mm.grantpend": {"perfMemory", "grantsPending", 0},
	"mm.grantout":  {"perfMemory", "grantsOutstanding", 0},
	"mm.workspace": {"perfMemory", "grantedWorkspaceBytes", kbMul},
	"mm.conn":      {"perfMemory", "connectionBytes", kbMul},
	"mm.optim":     {"perfMemory", "optimizerBytes", kbMul},

	"mm.free":         {"perfMemory", "freeBytes", kbMul},
	"mm.maxworkspace": {"perfMemory", "maxWorkspaceBytes", kbMul},
	"mm.stolen":       {"perfMemory", "stolenBytes", kbMul},

	"ss.batches":       {"perfActivity", "batchRequests", 0},
	"ss.compiles":      {"perfActivity", "compilations", 0},
	"ss.recompiles":    {"perfActivity", "recompilations", 0},
	"ss.autoparam":     {"perfActivity", "autoParamAttempts", 0},
	"ss.autoparamfail": {"perfActivity", "autoParamFailed", 0},
	"ss.autoparamsafe": {"perfActivity", "autoParamSafe", 0},
	"gs.conns":         {"perfActivity", "userConnections", 0},
	"gs.blocked":       {"perfActivity", "processesBlocked", 0},
	"gs.logouts":       {"perfActivity", "logouts", 0},
	"gs.tmpcreate":     {"perfActivity", "tempTablesCreated", 0},
	"gs.tmpactive":     {"perfActivity", "activeTempTables", 0},
	"gs.trans":         {"perfActivity", "transactions", 0},
	"am.fullscans":     {"perfActivity", "fullScans", 0},
	"am.idxsearch":     {"perfActivity", "indexSearches", 0},
	"am.splits":        {"perfActivity", "pageSplits", 0},
	"am.forwarded":     {"perfActivity", "forwardedRecords", 0},
	"am.workfiles":     {"perfActivity", "workfilesCreated", 0},
	"am.worktables":    {"perfActivity", "worktablesCreated", 0},
	"am.fsscans":       {"perfActivity", "freeSpaceScans", 0},
	"am.escalations":   {"perfActivity", "tableLockEscalations", 0},
	"er.errors":        {"perfActivity", "errors", 0},

	"wg.suboptimal": {"perfActivity", "suboptimalPlans", 0},

	"lk.requests":  {"perfLocking", "lockRequests", 0},
	"lk.waits":     {"perfLocking", "lockWaits", 0},
	"lk.timeouts":  {"perfLocking", "lockTimeouts", 0},
	"lk.deadlocks": {"perfLocking", "deadlocks", 0},
	"lk.waitms":    {"perfLocking", "lockWaitMs", 0},
	"lt.waits":     {"perfLocking", "latchWaits", 0},
	"lt.waitms":    {"perfLocking", "latchWaitMs", 0},
	"tx.tempfree":  {"perfLocking", "tempdbFreeBytes", kbMul},
	"tx.vstore":    {"perfLocking", "versionStoreBytes", kbMul},
	"tx.vgen":      {"perfLocking", "versionGeneratedBytes", kbMul},
	"tx.vclean":    {"perfLocking", "versionCleanedBytes", kbMul},
	"tx.longest":   {"perfLocking", "longestTransactionSec", 0},
	"tx.snapshots": {"perfLocking", "snapshotTransactions", 0},

	"db.trans":     {"perfDatabases", "transactions", 0},
	"db.active":    {"perfDatabases", "activeTransactions", 0},
	"db.logflush":  {"perfDatabases", "logFlushes", 0},
	"db.logbytes":  {"perfDatabases", "logFlushedBytes", 0},
	"db.loggrow":   {"perfDatabases", "logGrowths", 0},
	"db.logshrink": {"perfDatabases", "logShrinks", 0},
	"db.logpct":    {"perfDatabases", "logUsedPct", 0},
	"db.datakb":    {"perfDatabases", "dataFileBytes", kbMul},
	"db.logkb":     {"perfDatabases", "logFileBytes", kbMul},
	"db.logusedkb": {"perfDatabases", "logUsedBytes", kbMul},
}

// SQLPerfKeysHaveLanes lists the writer's counter keys that have no chart line (none, when the two tables are in step).
func SQLPerfKeysHaveLanes() []string {
	var missing []string
	for _, k := range bbsql.PerfKeys() {
		if _, ok := perfLanes[k]; !ok {
			missing = append(missing, k)
		}
	}
	return missing
}
