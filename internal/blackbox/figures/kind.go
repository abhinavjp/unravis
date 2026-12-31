package figures

import "strings"

// Kind says what sort of number a figure is, beside its Unit. Only a Gauge, and the fall of a FallsOnly, can be compared with an
// earlier level of itself.
type Kind int

const (
	// Gauge is a level, a rate, or a count of one reading: it goes up and down with the load.
	Gauge Kind = iota
	// Total only grows from the moment something started (a program, the recorder, the last save) or is the highest since then. It rises
	// on a quiet server as well, so a higher value says nothing by itself.
	Total
	// Setting is a state code, a setting, a limit or a running time.
	Setting
	// Reading describes the recording itself: what was not read, or how long a read took.
	Reading
	// FallsOnly is a level that climbs by itself on a quiet server and drops when something happens: a higher value says nothing, a lower one does.
	FallsOnly
)

// Ranked says whether a figure of this kind can be compared with an earlier level of itself.
func (k Kind) Ranked() bool { return k == Gauge || k == FallsOnly }

// kinds is the kind of every figure that is not a Gauge, by "<group>.<last part of the key>" (redis.numbers.evicted_keys is
// redis.evicted_keys, http.<pool>.poolRecycles is http.poolRecycles); a figure of the SQL Server service has its family as well
// (sqlDmv.waits.<wait type>.deltaMs is sqlDmv.waits.deltaMs). The collector named beside a block says so. A new field that only
// grows belongs here. A figure that is not here is a Gauge; the Redis fields that are one are named as well, so a new field is never left
// unsaid (TestBL1012RedisKinds). Every figure of the SQL Server service is named: one that is not is never ranked (KindSaid).
var kinds = map[string]Kind{
	// Redis INFO (bbredis.InfoNumbers): totals and highest marks since the server started, then what runs since the last save.
	"redis.total_connections_received": Total, "redis.total_commands_processed": Total, "redis.total_net_input_bytes": Total,
	"redis.total_net_output_bytes": Total, "redis.rejected_connections": Total, "redis.expired_keys": Total, "redis.evicted_keys": Total,
	"redis.keyspace_hits": Total, "redis.keyspace_misses": Total, "redis.master_repl_offset": Total, "redis.used_cpu_sys": Total,
	"redis.used_cpu_user": Total, "redis.rdb_saves": Total, "redis.aof_delayed_fsync": Total, "redis.total_error_replies": Total,
	"redis.total_forks": Total, "redis.sync_full": Total, "redis.sync_partial_err": Total, "redis.used_memory_peak": Total,
	"redis.rdb_changes_since_last_save": Total, "redis.rdb_last_save_age_sec": Total,
	"redis.uptime_in_seconds": Setting, "redis.maxclients": Setting, "redis.maxmemory": Setting, "redis.total_system_memory": Setting,
	"redis.aof_enabled": Setting, "redis.cluster_enabled": Setting,
	"redis.connected_clients": Gauge, "redis.blocked_clients": Gauge, "redis.used_memory": Gauge, "redis.used_memory_rss": Gauge,
	"redis.mem_fragmentation_ratio": Gauge, "redis.instantaneous_ops_per_sec": Gauge, "redis.latest_fork_usec": Gauge,
	"redis.rdb_bgsave_in_progress": Gauge, "redis.aof_rewrite_in_progress": Gauge, "redis.loading": Gauge,
	"redis.connected_slaves": Gauge, "redis.master_link_down_since_seconds": Gauge, "redis.used_memory_lua": Gauge,
	"redis.used_memory_dataset": Gauge, "redis.mem_not_counted_for_evict": Gauge, "redis.rdb_last_bgsave_time_sec": Gauge,
	"redis.rdb_last_cow_size": Gauge, "redis.aof_current_size": Gauge, "redis.aof_base_size": Gauge,
	"redis.aof_last_rewrite_time_sec": Gauge,
	// Redis command statistics (redis.<command>.<field>).
	"redis.calls": Total, "redis.usec": Total,
	// App pool counters of the pool manager (http.go, appPoolWASCounters): totals since it started.
	"http.workerFailures": Total, "http.workerStartupFailures": Total, "http.workerPingFailures": Total, "http.poolRecycles": Total,
	"http.poolState": Setting,
	// netcore.go: total since the program started.
	"netCore.requestsFailedTotal": Total,
	// aspnet.go: read as Windows gives it, a total since the server started.
	"aspnet.applicationRestarts": Total,
	// bbmongo: elections and asserts are totals since the server started.
	"mongo.electionCount": Total, "mongo.asserts": Total,
	"mongo.uptimeSec": Setting, "mongo.myState": Setting, "mongo.state": Setting, "mongo.health": Setting, "mongo.cacheMaxBytes": Setting,
	"mongoOps.profileLevel": Setting, "mongo.serverStatusMs": Reading,
	// services_model.go: restarts are counted since the recorder started; the exit code is a code.
	"services.restarts": Total, "services.state": Setting, "services.exitCode": Setting,
	// The highest since the machine started (memPressure), a clock adjustment, the port range and running times.
	"memPressure.pageFileUsagePeakPct": Total, "memPressure.freqAdjustPpb": Setting,
	"tcp.rangeStart": Setting, "tcp.rangePorts": Setting, "iisSites.siteUptimeSec": Setting, "procIO.elapsedSec": Setting,
	// What the recorder could not read, had not read yet, or left out.
	"iisLog.skipped": Reading, "iisLog.behindBytes": Reading, "iisLog.omitted": Reading, "iisLog.coverSec": Reading,
	"sqlLog.lost": Reading, "sqlLog.unreadable": Reading, "events.lost": Reading, "events.unreadable": Reading, "procsMore": Reading,
	// The SQL Server service (internal/clioffline/blackbox_rank_sql.go). A count of what happened since the reading before (waits, file reads,
	// performance counters, forced and timed-out grants) is a level of that stretch, so it is a Gauge.
	"sqlDmv.requests.tasks": Gauge, "sqlDmv.requests.blocked": Gauge, "sqlDmv.requests.headBlockers": Gauge, "sqlDmv.requests.maxWaitMs": Gauge,
	"sqlDmv.requests.maxBlockMs":  Gauge,
	"sqlDmv.requestsByWait.tasks": Gauge,
	"sqlDmv.waits.deltaMs":        Gauge, "sqlDmv.waits.deltaTasks": Gauge,
	"sqlDmv.schedulers.currentTasks": Gauge, "sqlDmv.schedulers.runnableTasks": Gauge,
	"sqlDmv.semaphores.grantees": Gauge, "sqlDmv.semaphores.waiters": Gauge, "sqlDmv.semaphores.forced": Gauge, "sqlDmv.semaphores.timeouts": Gauge,
	"sqlDmv.tempdb.internalBytes": Gauge, "sqlDmv.tempdb.userBytes": Gauge,
	"sqlDmv.fileStats.readLatencyMs": Gauge, "sqlDmv.fileStats.writeLatencyMs": Gauge, "sqlDmv.fileStats.reads": Gauge, "sqlDmv.fileStats.writes": Gauge,
	"sqlDmv.waiting.tasks": Gauge, "sqlDmv.waiting.blocked": Gauge, "sqlDmv.waiting.maxWaitMs": Gauge, "sqlDmv.waiting.maxBlockMs": Gauge,
	"sqlDmv.waitingByType.tasks": Gauge,
	"sqlDmv.blocking.tasks":      Gauge, "sqlDmv.blocking.heads": Gauge, "sqlDmv.blocking.maxWaitMs": Gauge, "sqlDmv.blocking.maxDepth": Gauge,
	"sqlDmv.blocking.cycles":       Gauge,
	"sqlDmv.blockingByClass.tasks": Gauge,
	"sqlDmv.ag.databases":          Gauge, "sqlDmv.ag.notSynchronizing": Gauge, "sqlDmv.ag.synchronizing": Gauge, "sqlDmv.ag.synchronized": Gauge,
	"sqlDmv.ag.other":    Gauge,
	"sqlDmv.locks.total": Gauge, "sqlDmv.locks.notGranted": Gauge,
	"sqlDmv.locksByType.count": Gauge,
	"sqlDmv.mem.processBytes":  Gauge, "sqlDmv.mem.utilizationPct": Gauge, "sqlDmv.mem.lockedBytes": Gauge, "sqlDmv.mem.largePageBytes": Gauge,
	"sqlDmv.mem.commitAvailableBytes": Gauge, "sqlDmv.mem.pageFaults": Gauge, "sqlDmv.mem.systemAvailableBytes": Gauge,
	"sqlDmv.mem.pageFileAvailableBytes": Gauge, "sqlDmv.mem.systemCacheBytes": Gauge, "sqlDmv.mem.pagedPoolBytes": Gauge,
	"sqlDmv.mem.nonpagedPoolBytes": Gauge,
	"sqlDmv.memClerks.pagesBytes":  Gauge, "sqlDmv.memClerks.virtualBytes": Gauge,
	"sqlDmv.grants.total": Gauge, "sqlDmv.grants.waiting": Gauge, "sqlDmv.grants.requestedBytes": Gauge, "sqlDmv.grants.grantedBytes": Gauge,
	"sqlDmv.grants.usedBytes": Gauge, "sqlDmv.grants.maxWaitMs": Gauge,
	"sqlDmv.workers.total": Gauge, "sqlDmv.workers.running": Gauge, "sqlDmv.workers.runnable": Gauge, "sqlDmv.workers.suspended": Gauge,
	"sqlDmv.workers.sick": Gauge, "sqlDmv.workers.preemptive": Gauge,
	"sqlDmv.conns.total": Gauge, "sqlDmv.conns.user": Gauge, "sqlDmv.conns.running": Gauge, "sqlDmv.conns.sleeping": Gauge,
	"sqlDmv.conns.inTransaction": Gauge, "sqlDmv.conns.idleInTransactionSec": Gauge,
	"sqlDmv.trans.open": Gauge, "sqlDmv.trans.oldestSec": Gauge, "sqlDmv.trans.rollingBack": Gauge,
	"sqlDmv.pendingIo.total": Gauge, "sqlDmv.pendingIo.disk": Gauge, "sqlDmv.pendingIo.inOs": Gauge, "sqlDmv.pendingIo.inSql": Gauge,
	"sqlDmv.latches.waits": Gauge, "sqlDmv.latches.waitMs": Gauge,
	"sqlDmv.rg.usedBytes": Gauge, "sqlDmv.rg.targetBytes": Gauge, "sqlDmv.rg.waiters": Gauge, "sqlDmv.rg.activeGrants": Gauge, "sqlDmv.rg.cpuMs": Gauge,
	"sqlDmv.rg.grantTimeouts": Gauge, "sqlDmv.rg.oomCount": Gauge,
	"sqlDmv.agDetail.notHealthy": Gauge, "sqlDmv.agDetail.suspended": Gauge, "sqlDmv.agDetail.sendQueueBytes": Gauge,
	"sqlDmv.agDetail.redoQueueBytes":       Gauge,
	"sqlHost.pageLifeExpectancy":           FallsOnly, // the same counter, read by the host recorder
	"sqlDmv.perfBuffer.pageLifeExpectancy": FallsOnly, // about 1 second more every second while nothing pushes pages out
	"sqlDmv.perfBuffer.cacheHitPct":        Gauge, "sqlDmv.perfBuffer.pageReads": Gauge,
	"sqlDmv.perfBuffer.pageWrites": Gauge, "sqlDmv.perfBuffer.pageLookups": Gauge, "sqlDmv.perfBuffer.lazyWrites": Gauge,
	"sqlDmv.perfBuffer.checkpointPages": Gauge, "sqlDmv.perfBuffer.freeListStalls": Gauge, "sqlDmv.perfBuffer.readaheadPages": Gauge,
	"sqlDmv.perfBuffer.databasePages": Gauge, "sqlDmv.perfBuffer.targetPages": Gauge,
	"sqlDmv.perfMemory.totalServerBytes": Gauge, "sqlDmv.perfMemory.targetServerBytes": Gauge, "sqlDmv.perfMemory.grantsPending": Gauge,
	"sqlDmv.perfMemory.grantsOutstanding": Gauge, "sqlDmv.perfMemory.grantedWorkspaceBytes": Gauge, "sqlDmv.perfMemory.connectionBytes": Gauge,
	"sqlDmv.perfMemory.optimizerBytes":  Gauge,
	"sqlDmv.perfActivity.batchRequests": Gauge, "sqlDmv.perfActivity.compilations": Gauge, "sqlDmv.perfActivity.recompilations": Gauge,
	"sqlDmv.perfActivity.autoParamAttempts": Gauge, "sqlDmv.perfActivity.autoParamFailed": Gauge, "sqlDmv.perfActivity.autoParamSafe": Gauge,
	"sqlDmv.perfActivity.userConnections": Gauge, "sqlDmv.perfActivity.processesBlocked": Gauge, "sqlDmv.perfActivity.logouts": Gauge,
	"sqlDmv.perfActivity.tempTablesCreated": Gauge, "sqlDmv.perfActivity.activeTempTables": Gauge, "sqlDmv.perfActivity.transactions": Gauge,
	"sqlDmv.perfActivity.fullScans": Gauge, "sqlDmv.perfActivity.indexSearches": Gauge, "sqlDmv.perfActivity.pageSplits": Gauge,
	"sqlDmv.perfActivity.forwardedRecords": Gauge, "sqlDmv.perfActivity.workfilesCreated": Gauge, "sqlDmv.perfActivity.worktablesCreated": Gauge,
	"sqlDmv.perfActivity.freeSpaceScans": Gauge, "sqlDmv.perfActivity.tableLockEscalations": Gauge, "sqlDmv.perfActivity.errors": Gauge,
	"sqlDmv.perfLocking.lockRequests": Gauge, "sqlDmv.perfLocking.lockWaits": Gauge, "sqlDmv.perfLocking.lockTimeouts": Gauge,
	"sqlDmv.perfLocking.deadlocks": Gauge, "sqlDmv.perfLocking.lockWaitMs": Gauge, "sqlDmv.perfLocking.latchWaits": Gauge,
	"sqlDmv.perfLocking.latchWaitMs": Gauge, "sqlDmv.perfLocking.tempdbFreeBytes": Gauge, "sqlDmv.perfLocking.versionStoreBytes": Gauge,
	"sqlDmv.perfLocking.versionGeneratedBytes": Gauge, "sqlDmv.perfLocking.versionCleanedBytes": Gauge,
	"sqlDmv.perfLocking.longestTransactionSec": Gauge, "sqlDmv.perfLocking.snapshotTransactions": Gauge,
	"sqlDmv.perfDatabases.transactions": Gauge, "sqlDmv.perfDatabases.activeTransactions": Gauge, "sqlDmv.perfDatabases.logFlushes": Gauge,
	"sqlDmv.perfDatabases.logFlushedBytes": Gauge, "sqlDmv.perfDatabases.logGrowths": Gauge, "sqlDmv.perfDatabases.logShrinks": Gauge,
	"sqlDmv.perfDatabases.logUsedPct": Gauge, "sqlDmv.perfDatabases.dataFileBytes": Gauge, "sqlDmv.perfDatabases.logFileBytes": Gauge,
	"sqlDmv.perfDatabases.logUsedBytes": Gauge,
	"sqlDmv.maint.ops":                  Gauge,
	"sqlDmv.cpuSplit.sqlPct":            Gauge, "sqlDmv.cpuSplit.otherPct": Gauge, "sqlDmv.cpuSplit.idlePct": Gauge,
	"sqlDmv.backups.databases": Gauge, "sqlDmv.backups.noFullBackup": Gauge, "sqlDmv.backups.noLogBackup": Gauge,
	"sqlDmv.checkdb.neverChecked": Gauge,
	"sqlDmv.suspect.damagedPages": Gauge,
	"sqlDmv.jobs.newFailures":     Gauge, "sqlDmv.jobs.failedLastDay": Gauge, "sqlDmv.jobs.running": Gauge, "sqlDmv.jobs.longestRunningSec": Gauge,
	// BL-1591: levels, and what happened since the reading before.
	"sqlDmv.grants.largestGrantedBytes": Gauge, "sqlDmv.grants.largestRequestedBytes": Gauge,
	"sqlDmv.memClerks.tokenPermBytes": Gauge, "sqlDmv.memClerks.inMemoryOltpBytes": Gauge,
	"sqlDmv.conns.idleInTransaction": Gauge, "sqlDmv.trans.implicit": Gauge, "sqlDmv.maint.rollbacks": Gauge,
	"sqlDmv.perfBuffer.backgroundWriterPages": Gauge, "sqlDmv.perfMemory.freeBytes": Gauge, "sqlDmv.perfMemory.stolenBytes": Gauge,
	"sqlDmv.perfActivity.suboptimalPlans": Gauge,
	"sqlDmv.waitTotals.waitMs":            Gauge, "sqlDmv.waitTotals.waits": Gauge, "sqlDmv.waitTotals.threadpoolMs": Gauge,
	"sqlDmv.waitTotals.memoryGrantMs": Gauge, "sqlDmv.waitTotals.compileMemoryMs": Gauge, "sqlDmv.waitTotals.ioRetryMs": Gauge,
	"sqlDmv.waitTotals.governorMs": Gauge, "sqlDmv.waitTotals.debuggerMs": Gauge,
	// A limit SQL Server works out from its memory, and a mark that something happened.
	"sqlDmv.perfMemory.maxWorkspaceBytes": Setting, "sqlDmv.waitTotals.cleared": Setting,
	// Totals: the share done of a running backup, check or rollback, and pages repaired so far.
	"sqlDmv.maint.rollbackPct": Total,
	"sqlDmv.maint.maxPct":      Total, "sqlDmv.suspect.repairedPages": Total,
	// Fixed sizes, state codes of the memory signals, ages that grow by themselves, trace flags and the daily database options.
	"sqlDmv.mem.systemTotalBytes": Setting, "sqlDmv.mem.pageFileTotalBytes": Setting, "sqlDmv.mem.processMemoryLow": Setting,
	"sqlDmv.mem.virtualMemoryLow": Setting, "sqlDmv.mem.systemMemoryHigh": Setting, "sqlDmv.mem.systemMemoryLow": Setting,
	"sqlDmv.backups.oldestFullAgeMin": Setting, "sqlDmv.backups.oldestLogAgeMin": Setting,
	"sqlDmv.checkdb.oldestAgeHours":     Setting,
	"sqlDmv.suspect.newestDamageAgeMin": Setting,
	"sqlDmv.traceFlags.on":              Setting,
	"sqlDmv.quorum.state":               Setting, "sqlDmv.quorum.members": Setting, "sqlDmv.quorum.votes": Setting, "sqlDmv.quorum.votesOnline": Setting,
	"sqlDmv.quorum.membersOffline": Gauge, "sqlDmv.clusterNodes.nodes": Setting, "sqlDmv.clusterNodes.notUp": Gauge,
	"sqlDmv.pvs.bytes": Gauge, "sqlDmv.pvs.abortedTransactions": Gauge, "sqlDmv.memBrokers.shrinking": Gauge, "sqlDmv.memBrokers.bytes": Gauge,
	"sqlDmv.clockHands.removed": Gauge, "sqlDmv.clockHands.rounds": Gauge,
	"sqlDmv.logReuse.reason": Setting, "sqlDmv.mirroring.state": Setting, "sqlDmv.replica.localRole": Setting,
	"sqlDmv.exceptions.raised": Gauge, "sqlDmv.connErrors.records": Gauge, "sqlDmv.connErrors.withError": Gauge, "sqlDmv.connErrors.count": Gauge,
	"sqlDmv.exceptions.count": Gauge, "sqlDmv.spinlocks.spins": Gauge, "sqlDmv.spinlocks.backoffs": Gauge,
	"sqlDmv.logReuse.waiting": Gauge, "sqlDmv.memNodes.online": Setting, "sqlDmv.memNodes.notOnline": Setting,
	"sqlDmv.versionStore.bytes": Gauge, "sqlDmv.planCache.bytes": Gauge, "sqlDmv.planCache.plans": Gauge,
	"sqlDmv.planCache.singleUsePlans": Gauge, "sqlDmv.planCache.singleUseBytes": Gauge,
	"sqlDmv.mirroring.databases": Setting, "sqlDmv.mirroring.notSynchronized": Gauge,
	"sqlDmv.replica.replicas": Setting, "sqlDmv.replica.disconnected": Gauge, "sqlDmv.replica.notHealthy": Gauge,
	"sqlDmv.replica.withConnectError": Gauge,
	"sqlDmv.vlf.maxCount":             Setting, "sqlDmv.vlf.count": Setting,
	"sqlDmv.factsDb.databases": Setting, "sqlDmv.factsDb.queryStoreOn": Setting, "sqlDmv.factsDb.autoShrinkOn": Setting,
	"sqlDmv.factsDb.autoCloseOn": Setting, "sqlDmv.factsDb.rcsiOn": Setting, "sqlDmv.factsDb.snapshotIsolationOn": Setting,
	"sqlDmv.factsDb.readOnly": Setting, "sqlDmv.factsDb.encrypted": Setting, "sqlDmv.factsDb.notOnline": Setting,
	"sqlDmv.factsDb.pageVerifyNotChecksum": Setting, "sqlDmv.factsDb.autoCreateStatsOff": Setting, "sqlDmv.factsDb.autoUpdateStatsOff": Setting,
	"sqlDmv.factsDb.recoveryFull": Setting, "sqlDmv.factsDb.recoveryBulkLogged": Setting, "sqlDmv.factsDb.recoverySimple": Setting,
	"sqlDmv.factsDb.asyncStatsOn":        Setting,
	"sqlDmv.factsDb.forcedParamOn":       Setting,
	"sqlDmv.factsDb.snapshots":           Setting,
	"sqlDmv.factsDb.delayedDurability":   Setting,
	"sqlDmv.factsDb.adrOn":               Setting,
	"sqlDmv.factsDb.tempdbDataFiles":     Setting,
	"sqlDmv.factsDb.tempdbUneven":        Setting,
	"sqlDmv.factsDb.tempdbPercentGrowth": Setting,
	"sqlDmv.factsDb.tempdbNoGrowth":      Setting,
	"sqlDmv.server.processors":           Setting,
	"sqlDmv.server.processorsUnused":     Setting,
	"sqlDmv.server.sockets":              Setting,
	"sqlDmv.server.numaNodes":            Setting,
	"sqlDmv.server.memoryModel":          Setting,
	"sqlDmv.server.instantFileInit":      Setting,
	"sqlDmv.server.memoryDumps":          Setting,
	"sqlDmv.server.newestDumpAgeMin":     Setting,
	"sqlDmv.settings.pending":            Setting,
	"sqlDmv.settings.maxMemoryBytes":     Setting,
	"sqlDmv.settings.maxDop":             Setting,
	"sqlDmv.settings.costThreshold":      Setting,
	"sqlDmv.settings.optimizeAdHoc":      Setting,
}

// KindOf is the kind of a figure, read from its key.
func KindOf(key string) Kind {
	k, _ := KindSaid(key)
	return k
}

// KindSaid is KindOf that also says whether the table names the figure. One it does not name counts as a Gauge there.
func KindSaid(key string) (Kind, bool) {
	group, rest, ok := strings.Cut(key, ".")
	if !ok {
		k, said := kinds[key]
		return k, said
	}
	if group == "facts" { // versions and set sizes, read once an hour
		return Setting, true
	}
	if strings.HasPrefix(key, redisErrorKey) { // bbredis.ErrorStats: a running total for each error kind
		return Total, true
	}
	if group == "sqlDmv" {
		family, _, _ := strings.Cut(rest, ".")
		group += "." + family
	}
	k, said := kinds[group+key[strings.LastIndexByte(key, '.'):]]
	return k, said
}
