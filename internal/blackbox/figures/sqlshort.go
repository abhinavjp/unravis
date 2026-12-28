package figures

import "strings"

// sqlNames are the plain names of the figures of the SQL Server service, by "<family>.<field>", for a sentence that names one. A figure of
// one kind of thing (a wait type, a memory clerk) has the thing added by sqlItems. A chart line has a longer label (blackbox.SQLLineLabel).
var sqlNames = map[string]string{ //nolint:gosec // G101: plain names of figures, no credential
	"requests.tasks": "SQL Server tasks at work", "requests.blocked": "SQL Server tasks held up by another session",
	"requests.headBlockers": "SQL Server sessions that hold up others", "requests.maxWaitMs": "Longest wait of a running SQL Server request",
	"requests.maxBlockMs": "Longest time a SQL Server request was blocked", "requestsByWait.tasks": "SQL Server tasks at work",
	"waits.deltaMs": "SQL Server wait time since the reading before", "waits.deltaTasks": "SQL Server waits since the reading before",
	"schedulers.currentTasks": "SQL Server tasks on its schedulers", "schedulers.runnableTasks": "SQL Server tasks waiting for a processor",
	"semaphores.grantees": "Queries that hold a memory grant", "semaphores.waiters": "Queries waiting for a memory grant",
	"semaphores.forced": "Memory grants forced to the smallest size", "semaphores.timeouts": "Memory grants that timed out",
	"tempdb.internalBytes": "Space in tempdb used by the engine's own work", "tempdb.userBytes": "Space in tempdb used by temporary tables",
	"fileStats.readLatencyMs": "SQL Server file read time, all files", "fileStats.writeLatencyMs": "SQL Server file write time, all files",
	"fileStats.reads": "SQL Server file reads, all files", "fileStats.writes": "SQL Server file writes, all files",
	"waiting.tasks": "SQL Server tasks waiting", "waiting.blocked": "SQL Server waiting tasks held up by another session",
	"waiting.maxWaitMs": "Longest wait of a SQL Server task", "waiting.maxBlockMs": "Longest time a SQL Server task was blocked",
	"waitingByType.tasks": "SQL Server tasks waiting", "blocking.tasks": "SQL Server tasks in blocking chains",
	"blocking.heads": "SQL Server blocking chains", "blocking.maxWaitMs": "Longest wait in a SQL Server blocking chain",
	"blocking.maxDepth": "Deepest SQL Server blocking chain", "blocking.cycles": "SQL Server tasks in or behind a blocking loop",
	"blockingByClass.tasks": "SQL Server tasks blocked", "ag.databases": "Availability group databases",
	"ag.notSynchronizing": "Availability group databases not synchronizing", "ag.synchronizing": "Availability group databases synchronizing",
	"ag.synchronized": "Availability group databases synchronized", "ag.other": "Availability group databases reverting or starting",
	"locks.total": "SQL Server locks", "locks.notGranted": "SQL Server locks asked for and not given", "locksByType.count": "SQL Server locks",

	"mem.processBytes": "Memory SQL Server holds", "mem.utilizationPct": "SQL Server memory well used", "mem.lockedBytes": "SQL Server memory locked in RAM",
	"mem.largePageBytes": "SQL Server memory in large pages", "mem.commitAvailableBytes": "Memory SQL Server may still commit",
	"mem.pageFaults": "SQL Server page faults", "mem.systemAvailableBytes": "Memory free on the machine, seen by SQL Server",
	"mem.pageFileAvailableBytes": "Page file room free, seen by SQL Server", "mem.systemCacheBytes": "Windows file cache, seen by SQL Server",
	"mem.pagedPoolBytes": "Windows paged pool, seen by SQL Server", "mem.nonpagedPoolBytes": "Windows nonpaged pool, seen by SQL Server",
	"memClerks.pagesBytes": "SQL Server memory held as pages", "memClerks.virtualBytes": "SQL Server virtual memory",
	"grants.total": "Queries that hold or wait for a memory grant", "grants.waiting": "Queries waiting for a memory grant (all)",
	"grants.requestedBytes": "Memory asked for in grants", "grants.grantedBytes": "Memory given in grants",
	"grants.usedBytes": "Memory used out of grants", "grants.maxWaitMs": "Longest wait for a memory grant",

	"grants.largestGrantedBytes": "Largest single memory grant given", "grants.largestRequestedBytes": "Largest single memory grant asked for",
	"memClerks.tokenPermBytes": "SQL Server security cache memory", "memClerks.inMemoryOltpBytes": "In-Memory OLTP memory",

	"workers.total": "SQL Server worker threads", "workers.running": "SQL Server worker threads running",
	"workers.runnable": "SQL Server worker threads waiting for a processor", "workers.suspended": "SQL Server worker threads waiting",
	"workers.sick": "SQL Server worker threads marked stuck", "workers.preemptive": "SQL Server worker threads outside its scheduler",
	"conns.total": "SQL Server sessions", "conns.user": "SQL Server user sessions", "conns.running": "SQL Server user sessions running",
	"conns.sleeping": "SQL Server user sessions idle", "conns.inTransaction": "SQL Server sessions with an open transaction",
	"conns.idleInTransactionSec": "Longest idle session with an open transaction", "trans.open": "SQL Server transactions open",
	"conns.idleInTransaction": "SQL Server sessions idle with an open transaction", "trans.implicit": "SQL Server implicit transactions open",
	"trans.oldestSec": "Oldest open SQL Server transaction", "trans.rollingBack": "SQL Server transactions rolling back",
	"pendingIo.total": "SQL Server disk requests not finished", "pendingIo.disk": "SQL Server disk reads and writes not finished",
	"pendingIo.inOs": "SQL Server disk requests waiting in Windows", "pendingIo.inSql": "SQL Server disk requests finished but not picked up",
	"latches.waits": "SQL Server latch waits", "latches.waitMs": "SQL Server latch wait time",

	"rg.usedBytes": "Memory used by a SQL Server resource pool", "rg.targetBytes": "Memory a SQL Server resource pool may use",
	"rg.waiters": "Queries waiting for memory in resource pools", "rg.activeGrants": "Memory grants active in resource pools",
	"rg.cpuMs": "Processor time of a SQL Server resource pool", "rg.grantTimeouts": "Memory grants timed out in resource pools",
	"rg.oomCount":         "Out-of-memory events in resource pools",
	"agDetail.notHealthy": "Availability group databases not healthy", "agDetail.suspended": "Availability group databases suspended",
	"agDetail.sendQueueBytes": "Largest availability group send queue", "agDetail.redoQueueBytes": "Largest availability group redo queue",

	"perfBuffer.pageLifeExpectancy": "SQL Server page life expectancy", "perfBuffer.cacheHitPct": "SQL Server pages found in memory",
	"perfBuffer.pageReads": "SQL Server pages read from disk", "perfBuffer.pageWrites": "SQL Server pages written to disk",
	"perfBuffer.pageLookups": "SQL Server page lookups in memory", "perfBuffer.lazyWrites": "SQL Server pages written out to free memory",
	"perfBuffer.checkpointPages": "SQL Server checkpoint pages", "perfBuffer.freeListStalls": "SQL Server waits for a free memory page",
	"perfBuffer.readaheadPages": "SQL Server pages read ahead", "perfBuffer.databasePages": "SQL Server data pages in memory",
	"perfBuffer.backgroundWriterPages": "SQL Server pages written in the background",
	"perfBuffer.targetPages":           "SQL Server pages it wants in memory",
	"perfMemory.totalServerBytes":      "Memory SQL Server has taken", "perfMemory.targetServerBytes": "Memory SQL Server wants",
	"perfMemory.grantsPending": "SQL Server memory grants pending", "perfMemory.grantsOutstanding": "SQL Server memory grants held",
	"perfMemory.grantedWorkspaceBytes": "Memory given to running queries", "perfMemory.connectionBytes": "SQL Server connection memory",
	"perfMemory.freeBytes": "SQL Server memory not in use", "perfMemory.stolenBytes": "SQL Server memory not used for data pages",
	"perfMemory.optimizerBytes": "SQL Server query optimizer memory",

	"perfActivity.batchRequests": "SQL Server batches", "perfActivity.compilations": "SQL Server plan compilations",
	"perfActivity.recompilations": "SQL Server plan recompilations", "perfActivity.autoParamAttempts": "SQL Server tries to reuse a plan",
	"perfActivity.autoParamFailed": "SQL Server failed tries to reuse a plan", "perfActivity.autoParamSafe": "SQL Server safe plan reuses",
	"perfActivity.userConnections": "SQL Server users connected", "perfActivity.processesBlocked": "SQL Server processes blocked",
	"perfActivity.logouts": "SQL Server connections closed", "perfActivity.tempTablesCreated": "SQL Server temporary tables created",
	"perfActivity.activeTempTables": "SQL Server temporary tables in use", "perfActivity.transactions": "SQL Server transactions active",
	"perfActivity.fullScans": "SQL Server full scans", "perfActivity.indexSearches": "SQL Server index searches",
	"perfActivity.pageSplits": "SQL Server page splits", "perfActivity.forwardedRecords": "SQL Server forwarded records",
	"perfActivity.workfilesCreated": "SQL Server work files created", "perfActivity.worktablesCreated": "SQL Server work tables created",
	"perfActivity.freeSpaceScans": "SQL Server scans for free space", "perfActivity.tableLockEscalations": "SQL Server table lock escalations",
	"perfActivity.suboptimalPlans": "SQL Server queries run with a weaker plan",
	"perfActivity.errors":          "SQL Server errors raised",

	"perfLocking.lockRequests": "SQL Server lock requests", "perfLocking.lockWaits": "SQL Server lock requests that waited",
	"perfLocking.lockTimeouts": "SQL Server lock requests that gave up", "perfLocking.deadlocks": "SQL Server deadlocks counted",
	"perfLocking.lockWaitMs": "SQL Server lock wait time", "perfLocking.latchWaits": "SQL Server latch waits counted",
	"perfLocking.latchWaitMs": "SQL Server latch wait time counted", "perfLocking.tempdbFreeBytes": "Free space in tempdb",
	"perfLocking.versionStoreBytes": "Version store size in tempdb", "perfLocking.versionGeneratedBytes": "Row versions written",
	"perfLocking.versionCleanedBytes": "Row versions cleaned", "perfLocking.longestTransactionSec": "Longest transaction that uses row versions",
	"perfLocking.snapshotTransactions": "SQL Server snapshot transactions",

	"waitTotals.waitMs": "SQL Server wait time, all wait types", "waitTotals.waits": "SQL Server waits, all wait types",
	"waitTotals.threadpoolMs": "SQL Server waits for a free worker thread", "waitTotals.memoryGrantMs": "SQL Server waits for memory to run a query",
	"waitTotals.compileMemoryMs": "SQL Server waits for memory to compile a query", "waitTotals.ioRetryMs": "SQL Server disk reads and writes tried again",
	"waitTotals.governorMs": "SQL Server requests held back by a resource limit", "waitTotals.debuggerMs": "SQL Server time held by a debugger",

	"perfDatabases.transactions": "SQL Server transactions started, all databases", "perfDatabases.activeTransactions": "SQL Server transactions active, all databases",
	"perfDatabases.logFlushes": "Transaction log writes, all databases", "perfDatabases.logFlushedBytes": "Transaction log written, all databases",
	"perfDatabases.logGrowths": "Transaction log growths, all databases", "perfDatabases.logShrinks": "Transaction log shrinks, all databases",
	"perfDatabases.logUsedPct": "Transaction log in use, all databases", "perfDatabases.dataFileBytes": "Data file size, all databases",
	"perfDatabases.logFileBytes": "Transaction log file size, all databases", "perfDatabases.logUsedBytes": "Transaction log space in use, all databases",

	"maint.rollbacks": "SQL Server requests rolling back",
	"maint.ops":       "SQL Server backups, restores and checks running", "cpuSplit.sqlPct": "Processor time of SQL Server",
	"cpuSplit.otherPct": "Processor time of other programs", "cpuSplit.idlePct": "Processor time nothing used",
	"backups.databases": "Databases whose backups were read", "backups.noFullBackup": "Databases with no recent full backup",
	"backups.noLogBackup": "Databases with no recent log backup", "checkdb.neverChecked": "Databases never checked for damage",
	"suspect.damagedPages": "Damaged SQL Server pages", "jobs.newFailures": "SQL Server jobs that just failed",
	"jobs.failedLastDay": "SQL Server job failures in a day", "jobs.running": "SQL Server jobs running",
	"jobs.longestRunningSec": "Longest running SQL Server job",
	"quorum.state":           "Failover cluster quorum state", "quorum.members": "Failover cluster members",
	"quorum.membersOffline": "Failover cluster members offline", "quorum.votes": "Cluster quorum votes",
	"quorum.votesOnline": "Cluster quorum votes online", "clusterNodes.nodes": "Failover cluster instance nodes",
	"clusterNodes.notUp": "Cluster instance nodes not up", "pvs.bytes": "Persistent version store size",
	"pvs.abortedTransactions": "Rolled back transactions not yet cleaned up", "memBrokers.shrinking": "Memory brokers told to shrink",
	"memBrokers.bytes": "Memory a memory broker allocated", "clockHands.removed": "Cache entries thrown out",
	"clockHands.rounds": "Cache clock hand sweeps",
	"logReuse.waiting":  "Databases whose log cannot be reused", "logReuse.reason": "Why a database log cannot be reused",
	"connErrors.records": "SQL Server connection records", "connErrors.withError": "SQL Server connection records with an error",
	"connErrors.count": "SQL Server connection errors", "exceptions.raised": "SQL Server errors raised, from its own log of them",
	"exceptions.count": "SQL Server errors of one number", "vlf.maxCount": "Most virtual log files in one database",
	"vlf.count": "Virtual log files of a database", "memNodes.online": "SQL Server processor nodes online",
	"memNodes.notOnline": "SQL Server processor nodes not online", "memNodes.schedulers": "Schedulers on a processor node",
	"versionStore.bytes": "Row version space in tempdb", "replica.replicas": "Availability replicas seen",
	"replica.disconnected": "Availability replicas not connected", "replica.notHealthy": "Availability replicas not healthy",
	"replica.withConnectError": "Availability replicas with a connection error", "replica.localRole": "Availability role of this server",
	"spinlocks.spins": "SQL Server spinlock spins", "spinlocks.backoffs": "SQL Server spinlock backoffs",
	"planCache.plans": "SQL Server cached plans", "planCache.bytes": "SQL Server plan cache memory",
	"planCache.singleUsePlans": "SQL Server plans used once", "planCache.singleUseBytes": "Memory of SQL Server plans used once",
	"mirroring.databases": "Mirrored databases", "mirroring.notSynchronized": "Mirrored databases not synchronized",
	"mirroring.state": "Mirroring state of a database",
}

// sqlItems says what the item of a family is. The items are SQL Server's own fixed names, or the number of a resource pool.
var sqlItems = map[string]string{
	"requestsByWait": "wait type", "waits": "wait type", "waitingByType": "wait type", "locksByType": "lock type", "blockingByClass": "resource",
	"memClerks": "memory clerk", "latches": "latch class", "spinlocks": "spinlock", "memBrokers": "memory broker", "clockHands": "cache", "connErrors": "error number",
	"exceptions": "error number", "planCache": "plan type", "semaphores": "memory queue", "rg": "resource",
}

// sqlShort is the plain name of a figure of the SQL Server service (its key without "sqlDmv."). An item that has no fixed name of SQL
// Server's own is never named: it could be a query, a session or a database.
func sqlShort(rest string) string {
	p := strings.Split(rest, ".")
	if len(p) < 2 || len(p) > 3 {
		return "A figure of the group sqlDmv"
	}
	name, ok := sqlNames[p[0]+"."+p[len(p)-1]]
	if !ok {
		return "A figure of the group sqlDmv"
	}
	if len(p) == 2 {
		return name
	}
	what, ok := sqlItems[p[0]]
	if !ok || !SafeName.MatchString(p[1]) {
		return "A figure of the group sqlDmv"
	}
	return name + " (" + what + " " + p[1] + ")"
}
