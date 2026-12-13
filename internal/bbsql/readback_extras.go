package bbsql

// readback_extras.go holds the reader-side shape checks of the Everything-tier extras
// (BL-1130). Each one is the SAME function the writer's own Decode calls on its output, so
// the reader cannot accept a row the writer would refuse, nor refuse one it writes.

// ValidLatches says whether l is a bb:latches row the writer could have stored: an engine
// latch class name, and a delta that moved (an idle class is never written).
func ValidLatches(l Latches) bool {
	return latchClassRe.MatchString(l.Class) && (l.DeltaWaits > 0 || l.DeltaMs > 0)
}

// ValidMemClerk says whether c is a bb:memclerks row the writer could have stored.
func ValidMemClerk(c MemClerk) bool { return clerkTypeRe.MatchString(c.Type) }

// ValidMem says whether m is a bb:mem payload the writer could have stored: the four flags
// are 0 or 1 and the utilisation is a percentage.
func ValidMem(m Mem) bool {
	return m.ProcLow <= 1 && m.VirtLow <= 1 && m.SysHighState <= 1 && m.SysLowState <= 1 && m.UtilPct <= 100
}

// ValidAGDetail says whether a is a bb:agdetail row the writer could have stored: the two
// flags are 0 or 1 and synchronization_health is 0, 1 or 2 when read.
func ValidAGDetail(a AGDetail) bool {
	return a.Local <= 1 && a.Suspended <= 1 && (a.Health == nil || *a.Health <= 2)
}

// ValidFacts says whether f is a bb:facts payload the writer could have stored.
func ValidFacts(f Facts) bool {
	return versionRe.MatchString(f.Version) && f.Clustered <= 1 && f.Hadr <= 1
}

// ValidFactsDB says whether d is a bb:factsdb row the writer could have stored: every bit
// option is 0 or 1.
func ValidFactsDB(d FactsDB) bool {
	return d.ReadOnly <= 1 && d.AutoClose <= 1 && d.AutoShrink <= 1 && d.AutoCreate <= 1 && d.AutoUpdate <= 1 &&
		d.RCSI <= 1 && d.QueryStore <= 1 && d.Encrypted <= 1
}

// perfByKey finds a perfDefs entry by the short key the writer stores.
var perfByKey = func() map[string]int {
	m := make(map[string]int, len(perfDefs))
	for i, d := range perfDefs {
		if d.key != "" {
			m[d.key] = i
		}
	}
	return m
}()

// ValidPerfCounter says whether pc is a bb:perfctr row the writer could have stored: a key
// of the fixed table (never a base counter), a database id only on a per-database counter
// and then 1 or more, and a ratio inside 0..10000 basis points.
func ValidPerfCounter(pc PerfCounter) bool {
	i, ok := perfByKey[pc.K]
	if !ok {
		return false
	}
	d := perfDefs[i]
	if pc.DB != nil && (d.inst != instDB || *pc.DB < 1) {
		return false
	}
	switch d.kind {
	case pcRatio:
		return pc.V >= 0 && pc.V <= 10000
	case pcRate, pcCum:
		return pc.V >= 0
	}
	return true
}

// PerfFigure is how the reader shows one bb:perfctr key: the figure name (its last word
// says the unit the chart picks: Bytes, Pct, Ms, Sec or a plain count) and the factor
// that turns the stored number into that unit. Every non-base key of perfDefs has one
// (TestEveryPerfKeyHasAFigure). The rate counters are differences over the sampler's
// 30 s interval, so they are counts per interval, not per second.
type PerfFigure struct {
	Name  string
	Scale float64
}

var perfFigures = map[string]PerfFigure{
	"bm.ple": {"bm.pleSec", 1}, "bm.hit": {"bm.hitPct", 0.01}, "bm.reads": {"bm.reads", 1}, "bm.writes": {"bm.writes", 1},
	"bm.lookups": {"bm.lookups", 1}, "bm.lazy": {"bm.lazyWrites", 1}, "bm.ckpt": {"bm.checkpointPages", 1},
	"bm.freestall": {"bm.freeListStalls", 1}, "bm.readahead": {"bm.readahead", 1}, "bm.dbpages": {"bm.databasePages", 1},
	"bm.target": {"bm.targetPages", 1},
	"mm.total":  {"mm.totalBytes", 1024}, "mm.target": {"mm.targetBytes", 1024}, "mm.grantpend": {"mm.grantsPending", 1},
	"mm.grantout": {"mm.grantsOutstanding", 1}, "mm.workspace": {"mm.workspaceBytes", 1024}, "mm.conn": {"mm.connectionBytes", 1024},
	"mm.optim":   {"mm.optimizerBytes", 1024},
	"ss.batches": {"ss.batches", 1}, "ss.compiles": {"ss.compiles", 1}, "ss.recompiles": {"ss.recompiles", 1},
	"ss.autoparam": {"ss.autoParamAttempts", 1}, "ss.autoparamfail": {"ss.autoParamFailed", 1}, "ss.autoparamsafe": {"ss.autoParamSafe", 1},
	"gs.conns": {"gs.userConnections", 1}, "gs.blocked": {"gs.processesBlocked", 1}, "gs.logouts": {"gs.logouts", 1},
	"gs.tmpcreate": {"gs.tempTablesCreated", 1}, "gs.tmpactive": {"gs.tempTablesActive", 1}, "gs.trans": {"gs.transactions", 1},
	"am.fullscans": {"am.fullScans", 1}, "am.idxsearch": {"am.indexSearches", 1}, "am.splits": {"am.pageSplits", 1},
	"am.forwarded": {"am.forwardedRecords", 1}, "am.workfiles": {"am.workfiles", 1}, "am.worktables": {"am.worktables", 1},
	"am.fsscans": {"am.freeSpaceScans", 1}, "am.escalations": {"am.lockEscalations", 1},
	"lk.requests": {"lk.requests", 1}, "lk.waits": {"lk.waits", 1}, "lk.timeouts": {"lk.timeouts", 1},
	"lk.deadlocks": {"lk.deadlocks", 1}, "lk.waitms": {"lk.waitMs", 1},
	"lt.waits": {"lt.waits", 1}, "lt.waitms": {"lt.waitMs", 1},
	"tx.tempfree": {"tx.tempdbFreeBytes", 1024}, "tx.vstore": {"tx.versionStoreBytes", 1024}, "tx.vgen": {"tx.versionGeneratedKb", 1},
	"tx.vclean": {"tx.versionCleanedKb", 1}, "tx.longest": {"tx.longestRunningSec", 1}, "tx.snapshots": {"tx.snapshotTransactions", 1},
	"er.errors": {"er.errors", 1},
	"db.trans":  {"db.transactions", 1}, "db.active": {"db.activeTransactions", 1}, "db.logflush": {"db.logFlushes", 1},
	"db.logbytes": {"db.logFlushedBytes", 1}, "db.loggrow": {"db.logGrowths", 1}, "db.logshrink": {"db.logShrinks", 1},
	"db.logpct": {"db.logUsedPct", 1}, "db.datakb": {"db.dataFileBytes", 1024}, "db.logkb": {"db.logFileBytes", 1024},
	"db.logusedkb": {"db.logUsedBytes", 1024},
}

// PerfFigureOf gives the figure of a stored bb:perfctr key, and whether the key is a
// per-database counter (its rows may carry a database id).
func PerfFigureOf(key string) (PerfFigure, bool, bool) {
	f, ok := perfFigures[key]
	if !ok {
		return PerfFigure{}, false, false
	}
	return f, perfDefs[perfByKey[key]].inst == instDB, true
}
