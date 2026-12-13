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
// and then 1 or more, a ratio inside 0..10000 basis points, and an elapsed time ("ms") only
// on a per-second counter and then 1 ms or more. A per-second row without "ms" is a line
// from a writer before R-07: it is read, and its figure is left out (PerfPerSecond).
func ValidPerfCounter(pc PerfCounter) bool {
	i, ok := perfByKey[pc.K]
	if !ok {
		return false
	}
	d := perfDefs[i]
	if pc.DB != nil && (d.inst != instDB || *pc.DB < 1) {
		return false
	}
	if pc.Ms != nil && (d.kind != pcRate || *pc.Ms < 1) {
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
// says the unit the chart picks: BytesPerSec, PerSec, Bytes, Pct, Ms, Sec or a plain
// count) and the factor that turns the stored number into that unit. Every non-base key
// of perfDefs has one (TestEveryPerfKeyHasAFigure).
//
// R-07: a per-second counter (pcRate) is stored as a difference between two reads with
// the time between them ("ms"); its figure is that difference per second, so it reads in
// the same unit as the sqlHost PDH figures (batchRequestsPerSec and the rest), and every
// one of its names ends in PerSec (TestEveryPerfRateIsPerSecond). KB counters are turned
// into bytes, the two version-store rates included. A running count (log growths and
// shrinks) stays a count since the previous reading.
type PerfFigure struct {
	Name  string
	Scale float64
	// PerSec says the stored value is a difference to divide by the elapsed seconds.
	PerSec bool
}

var perfFigures = map[string]PerfFigure{
	"bm.ple": {"bm.pleSec", 1, false}, "bm.hit": {"bm.hitPct", 0.01, false},
	"bm.reads": {"bm.pageReadsPerSec", 1, true}, "bm.writes": {"bm.pageWritesPerSec", 1, true},
	"bm.lookups": {"bm.pageLookupsPerSec", 1, true}, "bm.lazy": {"bm.lazyWritesPerSec", 1, true},
	"bm.ckpt": {"bm.checkpointPagesPerSec", 1, true}, "bm.freestall": {"bm.freeListStallsPerSec", 1, true},
	"bm.readahead": {"bm.readaheadPagesPerSec", 1, true}, "bm.dbpages": {"bm.databasePages", 1, false},
	"bm.target": {"bm.targetPages", 1, false},
	"mm.total":  {"mm.totalBytes", 1024, false}, "mm.target": {"mm.targetBytes", 1024, false},
	"mm.grantpend": {"mm.grantsPending", 1, false}, "mm.grantout": {"mm.grantsOutstanding", 1, false},
	"mm.workspace": {"mm.workspaceBytes", 1024, false}, "mm.conn": {"mm.connectionBytes", 1024, false},
	"mm.optim":   {"mm.optimizerBytes", 1024, false},
	"ss.batches": {"ss.batchRequestsPerSec", 1, true}, "ss.compiles": {"ss.compilationsPerSec", 1, true},
	"ss.recompiles": {"ss.recompilationsPerSec", 1, true}, "ss.autoparam": {"ss.autoParamAttemptsPerSec", 1, true},
	"ss.autoparamfail": {"ss.autoParamFailedPerSec", 1, true}, "ss.autoparamsafe": {"ss.autoParamSafePerSec", 1, true},
	"gs.conns": {"gs.userConnections", 1, false}, "gs.blocked": {"gs.processesBlocked", 1, false},
	"gs.logouts": {"gs.logoutsPerSec", 1, true}, "gs.tmpcreate": {"gs.tempTablesCreatedPerSec", 1, true},
	"gs.tmpactive": {"gs.tempTablesActive", 1, false}, "gs.trans": {"gs.transactions", 1, false},
	"am.fullscans": {"am.fullScansPerSec", 1, true}, "am.idxsearch": {"am.indexSearchesPerSec", 1, true},
	"am.splits": {"am.pageSplitsPerSec", 1, true}, "am.forwarded": {"am.forwardedRecordsPerSec", 1, true},
	"am.workfiles": {"am.workfilesCreatedPerSec", 1, true}, "am.worktables": {"am.worktablesCreatedPerSec", 1, true},
	"am.fsscans": {"am.freeSpaceScansPerSec", 1, true}, "am.escalations": {"am.lockEscalationsPerSec", 1, true},
	"lk.requests": {"lk.requestsPerSec", 1, true}, "lk.waits": {"lk.waitsPerSec", 1, true},
	"lk.timeouts": {"lk.timeoutsPerSec", 1, true}, "lk.deadlocks": {"lk.deadlocksPerSec", 1, true},
	"lk.waitms": {"lk.waitMsPerSec", 1, true},
	"lt.waits":  {"lt.waitsPerSec", 1, true}, "lt.waitms": {"lt.waitMsPerSec", 1, true},
	"tx.tempfree": {"tx.tempdbFreeBytes", 1024, false}, "tx.vstore": {"tx.versionStoreBytes", 1024, false},
	"tx.vgen": {"tx.versionGeneratedBytesPerSec", 1024, true}, "tx.vclean": {"tx.versionCleanedBytesPerSec", 1024, true},
	"tx.longest": {"tx.longestRunningSec", 1, false}, "tx.snapshots": {"tx.snapshotTransactions", 1, false},
	"er.errors": {"er.errorsPerSec", 1, true},
	"db.trans":  {"db.transactionsPerSec", 1, true}, "db.active": {"db.activeTransactions", 1, false},
	"db.logflush": {"db.logFlushesPerSec", 1, true}, "db.logbytes": {"db.logFlushedBytesPerSec", 1, true},
	"db.loggrow": {"db.logGrowths", 1, false}, "db.logshrink": {"db.logShrinks", 1, false},
	"db.logpct": {"db.logUsedPct", 1, false}, "db.datakb": {"db.dataFileBytes", 1024, false},
	"db.logkb": {"db.logFileBytes", 1024, false}, "db.logusedkb": {"db.logUsedBytes", 1024, false},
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

// PerfValue gives the figure value of a stored bb:perfctr row in its figure's unit, and
// false when there is none to show: an unknown key, or a per-second counter without a
// positive elapsed time (a line written before R-07). A per-second value is the stored
// difference divided by the elapsed seconds between the two reads, so it is never
// negative; a reset or a restart was never written (the writer drops the row).
func PerfValue(pc PerfCounter) (float64, bool) {
	f, ok := perfFigures[pc.K]
	if !ok {
		return 0, false
	}
	v := float64(pc.V) * f.Scale
	if !f.PerSec {
		return v, true
	}
	if pc.Ms == nil || *pc.Ms < 1 || pc.V < 0 {
		return 0, false
	}
	return v * 1000 / float64(*pc.Ms), true
}
