package blackbox

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"api-audit-explorer/internal/bbsql"
)

// SQL figures of the Everything-tier kinds and of the BL-815/BL-819 parts of bb:requests
// (BL-1130, BL-1133). ONE implementation feeds both doors: the chart series
// (internal/server/blackbox_sqlseries.go, which prefixes "sqlDmv.") and the one-shot ops
// reader (internal/clioffline/sqlrows.go), so one name means one thing on every door.
//
// Every name starts with the sample's kind and a dot ("perfctr.bm.pleSec"), so a reader can
// select one kind by that prefix (the MCP selectors sqlDmv.<kind>). Identities stay in the
// name, never in a value: a latch class, a memory clerk type, a resource pool id, a
// database id, a head-blocker session number and query hash name a line; the values are
// counts, bytes, milliseconds, seconds, percentages and engine enum numbers. A value the
// service did not read is absent, never 0 (an omitted delta, an option stored as 255).
//
// Keyed lists are cut to the busiest members: the chart picks them over the whole window
// (SQLExtraKeep over all samples), a row of the ops reader picks them inside its sample
// (keep nil).

// SQLExtraFigureKinds are the kinds whose figures SQLExtraFigures gives under "<kind>.",
// sorted. bb:requests is not listed: its BL-815/819 figures sit beside the requests
// figures (requests.headBlocker..., requests.maint...).
var SQLExtraFigureKinds = []string{
	"agdetail", "conns", "facts", "factscfg", "factsdb", "grants", "latches", "mem", "memclerks",
	"pendingio", "perfctr", "rg", "trans", "workers",
}

// How many members of each keyed list get lines of their own.
const (
	sqlKeepLatches     = 5
	sqlKeepClerks      = 5
	sqlKeepPools       = 4
	sqlKeepPerfDBs     = 5
	sqlKeepAGDBs       = 5
	sqlKeepFactsDBs    = 5
	sqlKeepHeadBlocker = 5
)

// SQLFigureKeep says which members of each keyed list get lines of their own.
type SQLFigureKeep struct {
	lists map[string]map[string]bool
}

type sqlMember struct {
	name  string // as it appears in the figure name
	order string // tie-break: numeric ids zero-padded so db9 sorts before db10
}

func sqlIDMember(prefix string, id uint64) sqlMember {
	return sqlMember{name: prefix + strconv.FormatUint(id, 10), order: fmt.Sprintf("%s%020d", prefix, id)}
}

func sqlNameMember(name string) sqlMember { return sqlMember{name: name, order: name} }

// sqlWeights collects, per keyed list, a weight for each member.
type sqlWeights map[string]map[sqlMember]float64

func (w sqlWeights) add(list string, m sqlMember, v float64) {
	if w[list] == nil {
		w[list] = map[sqlMember]float64{}
	}
	w[list][m] += v
}

func (w sqlWeights) addMax(list string, m sqlMember, v float64) {
	if w[list] == nil {
		w[list] = map[sqlMember]float64{}
	}
	if cur, ok := w[list][m]; !ok || v > cur {
		w[list][m] = v
	}
}

var sqlKeepLimits = map[string]int{
	"latches": sqlKeepLatches, "memclerks": sqlKeepClerks, "rg": sqlKeepPools, "perfctr": sqlKeepPerfDBs,
	"agdetail": sqlKeepAGDBs, "factsdb": sqlKeepFactsDBs, "requests.headBlocker": sqlKeepHeadBlocker,
}

func (w sqlWeights) keep() SQLFigureKeep {
	out := SQLFigureKeep{lists: map[string]map[string]bool{}}
	for list, m := range w {
		ms := make([]sqlMember, 0, len(m))
		for k := range m {
			ms = append(ms, k)
		}
		sort.Slice(ms, func(i, j int) bool {
			if m[ms[i]] != m[ms[j]] {
				return m[ms[i]] > m[ms[j]]
			}
			return ms[i].order < ms[j].order
		})
		if n := sqlKeepLimits[list]; len(ms) > n {
			ms = ms[:n]
		}
		set := make(map[string]bool, len(ms))
		for _, x := range ms {
			set[x.name] = true
		}
		out.lists[list] = set
	}
	return out
}

func (k SQLFigureKeep) has(list, name string) bool { return k.lists[list][name] }

// sqlFactsDBRisk is how many settings of a database are worth a look: auto-shrink or
// auto-close on, page verification other than CHECKSUM, a state other than ONLINE. The
// riskiest databases get lines of their own.
func sqlFactsDBRisk(d bbsql.FactsDB) float64 {
	n := float64(d.AutoShrink) + float64(d.AutoClose)
	if d.PageVerify != 2 && d.PageVerify != sqlUnreadable {
		n++
	}
	if d.State != 0 && d.State != sqlUnreadable {
		n++
	}
	return n
}

// sqlUnreadable is the value bb:factsdb stores for an option SQL Server reported as NULL.
const sqlUnreadable = 255

func sqlWeigh(w sqlWeights, s *SQLSample) {
	switch s.Kind {
	case "requests":
		for _, r := range s.Requests {
			if m, ok := sqlHeadBlocker(r); ok {
				w.addMax("requests.headBlocker", m, float64(r.MaxBlockMs))
			}
		}
	case "latches":
		for _, l := range s.Latches {
			w.add("latches", sqlNameMember(l.Class), float64(l.DeltaMs)+float64(l.DeltaWaits))
		}
	case "memclerks":
		for _, c := range s.MemClerks {
			w.addMax("memclerks", sqlNameMember(c.Type), float64(c.PagesKb)+float64(c.VmKb))
		}
	case "rg":
		for _, p := range s.Pools {
			w.addMax("rg", sqlIDMember("pool", uint64(p.PoolID)), float64(p.UsedKb))
		}
	case "perfctr":
		for _, pc := range s.PerfCounters {
			if pc.DB == nil {
				continue
			}
			m := sqlIDMember("db", uint64(*pc.DB))
			switch pc.K {
			case "db.trans", "db.logflush":
				w.add("perfctr", m, float64(pc.V))
			default:
				w.add("perfctr", m, 0) // every database is a member, the busiest win
			}
		}
	case "agdetail":
		for _, a := range s.AGDetail {
			v := 0.0
			if a.SendQKb != nil {
				v += float64(*a.SendQKb)
			}
			if a.RedoQKb != nil {
				v += float64(*a.RedoQKb)
			}
			w.addMax("agdetail", sqlIDMember("db", uint64(a.DatabaseID)), v)
		}
	case "factsdb":
		for _, d := range s.FactsDB {
			w.addMax("factsdb", sqlIDMember("db", uint64(d.DatabaseID)), sqlFactsDBRisk(d))
		}
	}
}

// SQLExtraKeep picks, over all the samples, the members of each keyed list that get lines
// of their own (the chart's window-wide choice).
func SQLExtraKeep(samples []SQLSample) SQLFigureKeep {
	w := sqlWeights{}
	for i := range samples {
		sqlWeigh(w, &samples[i])
	}
	return w.keep()
}

// sqlHeadBlocker names the head blocker of one bb:requests group (BL-815): "s<session>",
// plus ".<query hash>" when the blocker was running a statement.
func sqlHeadBlocker(r bbsql.Requests) (sqlMember, bool) {
	if r.HeadSessionID == nil {
		return sqlMember{}, false
	}
	m := sqlIDMember("s", uint64(*r.HeadSessionID))
	if r.HeadQueryHash != nil {
		m.name += "." + *r.HeadQueryHash
		m.order += "." + *r.HeadQueryHash
	}
	return m, true
}

// SQLExtraFigures gives the figures of one sample of an Everything-tier kind, and the
// BL-815/BL-819 figures of a bb:requests sample. keep nil picks the keyed members inside
// this sample. Any other kind gives none.
func SQLExtraFigures(s *SQLSample, keep *SQLFigureKeep) map[string]float64 {
	if keep == nil {
		w := sqlWeights{}
		sqlWeigh(w, s)
		k := w.keep()
		keep = &k
	}
	f := map[string]float64{}
	kb := func(v uint64) float64 { return float64(v) * 1024 }
	switch s.Kind {
	case "requests":
		sqlRequestsExtra(s, keep, f)
	case "latches":
		if len(s.Latches) == 0 {
			break // no rows: first cycle, a reset or nothing waited; ambiguous, so no point
		}
		var waits, ms float64
		for _, l := range s.Latches {
			waits += float64(l.DeltaWaits)
			ms += float64(l.DeltaMs)
			if keep.has("latches", l.Class) {
				f["latches.byClass."+l.Class+".waits"] = float64(l.DeltaWaits)
				f["latches.byClass."+l.Class+".waitMs"] = float64(l.DeltaMs)
			}
		}
		f["latches.waits"], f["latches.waitMs"] = waits, ms
	case "trans":
		if t := s.Trans; t != nil {
			f["trans.open"], f["trans.oldestSec"], f["trans.rollingBack"] = float64(t.Open), float64(t.OldestSec), float64(t.RollingBack)
		}
	case "grants":
		if g := s.Grants; g != nil {
			f["grants.total"], f["grants.waiting"] = float64(g.Total), float64(g.Waiting)
			f["grants.requestedBytes"], f["grants.grantedBytes"], f["grants.usedBytes"] = kb(g.RequestedKb), kb(g.GrantedKb), kb(g.UsedKb)
			f["grants.maxWaitMs"] = float64(g.MaxWaitMs)
		}
	case "mem":
		if m := s.Mem; m != nil {
			f["mem.processBytes"], f["mem.utilizationPct"] = kb(m.ProcKb), float64(m.UtilPct)
			f["mem.lockedPagesBytes"], f["mem.largePagesBytes"], f["mem.commitAvailableBytes"] = kb(m.LockedKb), kb(m.LargeKb), kb(m.CommitAvail)
			if m.PageFaults != nil {
				f["mem.pageFaults"] = float64(*m.PageFaults)
			}
			f["mem.processPhysicalLow"], f["mem.processVirtualLow"] = float64(m.ProcLow), float64(m.VirtLow)
			f["mem.systemTotalBytes"], f["mem.systemAvailableBytes"] = kb(m.SysTotalKb), kb(m.SysAvailKb)
			f["mem.pageFileTotalBytes"], f["mem.pageFileAvailableBytes"] = kb(m.PfTotalKb), kb(m.PfAvailKb)
			f["mem.systemCacheBytes"], f["mem.kernelPagedBytes"], f["mem.kernelNonpagedBytes"] = kb(m.CacheKb), kb(m.PagedKb), kb(m.NonpagedKb)
			f["mem.systemHighSignal"], f["mem.systemLowSignal"] = float64(m.SysHighState), float64(m.SysLowState)
		}
	case "memclerks":
		if len(s.MemClerks) == 0 {
			break
		}
		var total float64
		for _, c := range s.MemClerks {
			total += kb(c.PagesKb) + kb(c.VmKb)
			if keep.has("memclerks", c.Type) {
				f["memclerks.byType."+c.Type+".pagesBytes"] = kb(c.PagesKb)
				f["memclerks.byType."+c.Type+".virtualBytes"] = kb(c.VmKb)
			}
		}
		f["memclerks.topTotalBytes"] = total // the ten biggest clerks only
	case "conns":
		if c := s.Conns; c != nil {
			f["conns.total"], f["conns.user"], f["conns.running"], f["conns.sleeping"] = float64(c.Total), float64(c.User), float64(c.Running), float64(c.Sleeping)
			f["conns.inTransaction"], f["conns.idleInTransactionSec"] = float64(c.InTran), float64(c.IdleTranMaxSec)
		}
	case "workers":
		if w := s.Workers; w != nil {
			f["workers.total"], f["workers.running"], f["workers.runnable"] = float64(w.Total), float64(w.Running), float64(w.Runnable)
			f["workers.suspended"], f["workers.sick"], f["workers.preemptive"] = float64(w.Suspended), float64(w.Sick), float64(w.Preemptive)
		}
	case "pendingio":
		if p := s.PendingIO; p != nil {
			f["pendingio.total"], f["pendingio.disk"], f["pendingio.inOs"], f["pendingio.inSql"] = float64(p.Total), float64(p.Disk), float64(p.InOS), float64(p.InSQL)
		}
	case "rg":
		if len(s.Pools) == 0 {
			break
		}
		f["rg.pools"] = float64(len(s.Pools))
		for _, p := range s.Pools {
			name := "pool" + strconv.FormatUint(uint64(p.PoolID), 10)
			if !keep.has("rg", name) {
				continue
			}
			pre := "rg." + name + "."
			f[pre+"usedBytes"], f[pre+"targetBytes"] = kb(p.UsedKb), kb(p.TargetKb)
			f[pre+"waiters"], f[pre+"activeGrants"] = float64(p.Waiters), float64(p.Active)
			if p.CPUMs != nil {
				f[pre+"cpuMs"] = float64(*p.CPUMs)
			}
			if p.GrantTimeouts != nil {
				f[pre+"grantTimeouts"] = float64(*p.GrantTimeouts)
			}
			if p.OOMCount != nil {
				f[pre+"oomCount"] = float64(*p.OOMCount)
			}
		}
	case "perfctr":
		for _, pc := range s.PerfCounters {
			fig, _, ok := bbsql.PerfFigureOf(pc.K)
			if !ok {
				continue
			}
			// A per-second counter is its difference over the elapsed seconds of the two
			// reads (R-07); a row without that time has no figure, never 0.
			v, ok := bbsql.PerfValue(pc)
			if !ok {
				continue
			}
			if pc.DB == nil {
				f["perfctr."+fig.Name] = v // server-wide, or _Total of a per-database counter
				continue
			}
			db := "db" + strconv.FormatUint(uint64(*pc.DB), 10)
			if keep.has("perfctr", db) {
				f["perfctr.byDb."+db+"."+strings.TrimPrefix(fig.Name, "db.")] = v
			}
		}
	case "agdetail":
		sqlAGDetailFigures(s, keep, f)
	case "facts":
		sqlFactsFigures(s, f)
	case "factsdb":
		sqlFactsDBFigures(s, keep, f)
	case "factscfg":
		if len(s.FactsCfg) == 0 {
			break
		}
		unnamed := 0
		for _, c := range s.FactsCfg {
			fig, ok := sqlConfigFigures[c.ID]
			if !ok {
				unnamed++
				continue
			}
			f["factscfg."+fig.name] = float64(c.Value) * fig.scale
		}
		f["factscfg.settings"], f["factscfg.unnamed"] = float64(len(s.FactsCfg)), float64(unnamed)
	}
	return f
}

// sqlRequestsExtra is BL-815 (the head blocker of each wait-type group: its session number
// and the query hash of what it runs, as the NAME of a line whose values are the longest
// block it caused and how many tasks it blocked) and BL-819 (backup, restore and DBCC
// requests running now, and their highest percent complete). The writer stores neither
// when there is none, and a recording older than BL-815/819 cannot say, so no line is
// drawn at zero.
func sqlRequestsExtra(s *SQLSample, keep *SQLFigureKeep, f map[string]float64) {
	var maint float64
	var maxPct *float64
	for _, r := range s.Requests {
		maint += float64(r.MaintOps)
		if r.MaintMaxPct != nil && (maxPct == nil || *r.MaintMaxPct > *maxPct) {
			v := *r.MaintMaxPct
			maxPct = &v
		}
		m, ok := sqlHeadBlocker(r)
		if !ok || !keep.has("requests.headBlocker", m.name) {
			continue
		}
		pre := "requests.headBlocker." + m.name + "."
		f[pre+"maxBlockMs"] = maxF64(f[pre+"maxBlockMs"], float64(r.MaxBlockMs))
		f[pre+"blockedTasks"] += float64(r.Blocked)
	}
	if maint > 0 {
		f["requests.maintOps"] = maint
	}
	if maxPct != nil {
		f["requests.maintMaxPct"] = *maxPct
	}
}

func sqlAGDetailFigures(s *SQLSample, keep *SQLFigureKeep, f map[string]float64) {
	if len(s.AGDetail) == 0 {
		return
	}
	type perDB struct {
		sendQ, redoQ, sendRate, redoRate, health *float64
		suspended                                float64
	}
	maxP := func(p **float64, v float64) {
		if *p == nil || v > **p {
			*p = &v
		}
	}
	var local, suspended, notHealthy, partial float64
	var sendQ, redoQ *float64
	byDB := map[string]*perDB{}
	for _, a := range s.AGDetail {
		local += float64(a.Local)
		suspended += float64(a.Suspended)
		if a.Health != nil {
			switch *a.Health {
			case 0:
				notHealthy++
			case 1:
				partial++
			}
		}
		if a.SendQKb != nil {
			v := float64(*a.SendQKb) * 1024
			if sendQ == nil {
				sendQ = new(float64)
			}
			*sendQ += v
		}
		if a.RedoQKb != nil {
			v := float64(*a.RedoQKb) * 1024
			if redoQ == nil {
				redoQ = new(float64)
			}
			*redoQ += v
		}
		name := "db" + strconv.FormatUint(uint64(a.DatabaseID), 10)
		if !keep.has("agdetail", name) {
			continue
		}
		d := byDB[name]
		if d == nil {
			d = &perDB{}
			byDB[name] = d
		}
		if a.SendQKb != nil {
			maxP(&d.sendQ, float64(*a.SendQKb)*1024)
		}
		if a.RedoQKb != nil {
			maxP(&d.redoQ, float64(*a.RedoQKb)*1024)
		}
		if a.SendRate != nil {
			maxP(&d.sendRate, float64(*a.SendRate)*1024)
		}
		if a.RedoRate != nil {
			maxP(&d.redoRate, float64(*a.RedoRate)*1024)
		}
		if a.Health != nil {
			h := float64(*a.Health)
			if d.health == nil || h < *d.health { // the worst replica
				d.health = &h
			}
		}
		d.suspended = maxF64(d.suspended, float64(a.Suspended))
	}
	f["agdetail.replicas"], f["agdetail.local"], f["agdetail.suspended"] = float64(len(s.AGDetail)), local, suspended
	f["agdetail.notHealthy"], f["agdetail.partiallyHealthy"] = notHealthy, partial
	if sendQ != nil {
		f["agdetail.sendQueueBytes"] = *sendQ
	}
	if redoQ != nil {
		f["agdetail.redoQueueBytes"] = *redoQ
	}
	for name, d := range byDB {
		pre := "agdetail.byDb." + name + "."
		set := func(k string, p *float64) {
			if p != nil {
				f[pre+k] = *p
			}
		}
		set("sendQueueBytes", d.sendQ)
		set("redoQueueBytes", d.redoQ)
		set("sendRateBytesPerSec", d.sendRate)
		set("redoRateBytesPerSec", d.redoRate)
		set("health", d.health)
		f[pre+"suspended"] = d.suspended
	}
}

func sqlFactsFigures(s *SQLSample, f map[string]float64) {
	x := s.Facts
	if x == nil {
		return
	}
	// ProductVersion is major.minor.build[.revision]; the writer checked the shape.
	parts := strings.Split(x.Version, ".")
	if v, err := strconv.ParseUint(parts[0], 10, 32); err == nil {
		f["facts.versionMajor"] = float64(v)
	}
	if len(parts) >= 3 {
		if v, err := strconv.ParseUint(parts[2], 10, 32); err == nil {
			f["facts.versionBuild"] = float64(v)
		}
	}
	f["facts.engineEdition"], f["facts.clustered"], f["facts.hadrEnabled"] = float64(x.EngineEdition), float64(x.Clustered), float64(x.Hadr)
	f["facts.cpus"], f["facts.hyperthreadRatio"], f["facts.schedulers"], f["facts.maxWorkers"] = float64(x.CPUs), float64(x.HTRatio), float64(x.Schedulers), float64(x.MaxWorkers)
	f["facts.physicalMemoryBytes"], f["facts.committedTargetBytes"] = float64(x.PhysKb)*1024, float64(x.TargetKb)*1024
	f["facts.vmType"], f["facts.uptimeSec"] = float64(x.VMType), float64(x.UptimeSec)
}

// sqlFactsDBFigures counts the databases by their options (sys.databases: recovery_model
// 1 FULL, 2 BULK_LOGGED, 3 SIMPLE; state 0 ONLINE; page_verify_option 2 CHECKSUM;
// snapshot_isolation_state 1 ON), and gives the options of the riskiest databases by id.
// An option stored as 255 was unreadable: it is not counted and has no line.
func sqlFactsDBFigures(s *SQLSample, keep *SQLFigureKeep, f map[string]float64) {
	if len(s.FactsDB) == 0 {
		return
	}
	var shrink, closeOn, rcsi, qs, ro, enc, snap, notOnline, notChecksum, noCreate, noUpdate, full, bulk, simple float64
	for _, d := range s.FactsDB {
		shrink += float64(d.AutoShrink)
		closeOn += float64(d.AutoClose)
		rcsi += float64(d.RCSI)
		qs += float64(d.QueryStore)
		ro += float64(d.ReadOnly)
		enc += float64(d.Encrypted)
		noCreate += float64(1 - d.AutoCreate)
		noUpdate += float64(1 - d.AutoUpdate)
		if d.Snapshot == 1 {
			snap++
		}
		if d.State != 0 && d.State != sqlUnreadable {
			notOnline++
		}
		if d.PageVerify != 2 && d.PageVerify != sqlUnreadable {
			notChecksum++
		}
		switch d.Recovery {
		case 1:
			full++
		case 2:
			bulk++
		case 3:
			simple++
		}
		name := "db" + strconv.FormatUint(uint64(d.DatabaseID), 10)
		if !keep.has("factsdb", name) {
			continue
		}
		pre := "factsdb.byDb." + name + "."
		opt := func(k string, v uint16) {
			if v != sqlUnreadable {
				f[pre+k] = float64(v)
			}
		}
		opt("compatLevel", d.Compat)
		opt("recoveryModel", uint16(d.Recovery))
		opt("state", uint16(d.State))
		opt("pageVerify", uint16(d.PageVerify))
		f[pre+"autoShrink"], f[pre+"autoClose"], f[pre+"rcsi"], f[pre+"queryStore"] = float64(d.AutoShrink), float64(d.AutoClose), float64(d.RCSI), float64(d.QueryStore)
	}
	f["factsdb.databases"] = float64(len(s.FactsDB))
	f["factsdb.autoShrinkOn"], f["factsdb.autoCloseOn"], f["factsdb.rcsiOn"], f["factsdb.queryStoreOn"] = shrink, closeOn, rcsi, qs
	f["factsdb.readOnly"], f["factsdb.encrypted"], f["factsdb.snapshotIsolationOn"] = ro, enc, snap
	f["factsdb.notOnline"], f["factsdb.pageVerifyNotChecksum"] = notOnline, notChecksum
	f["factsdb.autoCreateStatsOff"], f["factsdb.autoUpdateStatsOff"] = noCreate, noUpdate
	f["factsdb.recoveryFull"], f["factsdb.recoveryBulkLogged"], f["factsdb.recoverySimple"] = full, bulk, simple
}

func maxF64(a, b float64) float64 {
	if b > a {
		return b
	}
	return a
}
