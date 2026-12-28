package blackbox

import (
	"strings"
)

// Plain words for the lines of the SQL extras (GAP-10): what each number is, written for a person who has never opened a SQL Server counter.
// The chart series gives them as the label of a line, so the command line, the AI tools and Code mode all show them. Static text only; a
// named thing (a clerk, a latch class, a pool or database number) is added after the words, never read from a file.

// sqlFixedWords is the label of a fixed line, keyed "<family>.<field>".
var sqlFixedWords = map[string]string{
	"mem.processBytes":           "Memory the SQL Server process holds in RAM, in bytes. A steady climb to the machine's limit means memory is tight.",
	"mem.utilizationPct":         "How much of its memory the SQL Server process is using well, in percent (the engine's own gauge). Low numbers mean the process was pushed out of memory.",
	"mem.lockedBytes":            "Memory SQL Server locked in RAM so Windows cannot page it out, in bytes. 0 is normal unless the service holds the lock-pages right.",
	"mem.largePageBytes":         "Memory SQL Server took as large pages, in bytes. 0 is normal.",
	"mem.commitAvailableBytes":   "How much more memory Windows will let the process commit, in bytes. Close to 0 means the machine is nearly out of commit room.",
	"mem.pageFaults":             "Page faults of the SQL Server process since the previous reading (the process asked Windows for memory that was not in RAM). A burst means it was paging.",
	"mem.processMemoryLow":       "1 when SQL Server reported its own physical memory as low, else 0.",
	"mem.virtualMemoryLow":       "1 when SQL Server reported its own virtual memory as low, else 0.",
	"mem.systemTotalBytes":       "Physical memory of the machine, in bytes.",
	"mem.systemAvailableBytes":   "Physical memory still free on the machine, in bytes. Near 0 means the machine is out of RAM.",
	"mem.pageFileTotalBytes":     "Size of the Windows page file plus RAM the system can commit, in bytes.",
	"mem.pageFileAvailableBytes": "Page file room still free, in bytes.",
	"mem.systemCacheBytes":       "Memory Windows uses for its file cache, in bytes.",
	"mem.pagedPoolBytes":         "Memory of the Windows kernel that may be paged out, in bytes.",
	"mem.nonpagedPoolBytes":      "Memory of the Windows kernel that must stay in RAM, in bytes. A steady climb points to a driver leak.",
	"mem.systemMemoryHigh":       "1 when Windows signals that the machine has plenty of free memory, else 0.",
	"mem.systemMemoryLow":        "1 when Windows signals that the machine is low on memory, else 0. SQL Server then gives memory back.",

	"grants.total":          "Queries that held or waited for a memory grant (memory for sorts and hashes) at that moment.",
	"grants.waiting":        "Queries waiting for a memory grant that had not been given yet. Above 0 for long means queries queue for memory before they can run.",
	"grants.requestedBytes": "Memory the queries asked for in grants, added together, in bytes.",
	"grants.grantedBytes":   "Memory already given in grants, in bytes.",
	"grants.usedBytes":      "Memory the queries actually used out of their grants, in bytes. Far below the granted figure means grants were too big.",
	"grants.maxWaitMs":      "The longest time a query had been waiting for its memory grant, in milliseconds (0 when none waited).",

	"grants.largestGrantedBytes":   "The largest single memory grant a query held at that moment, in bytes. One query with most of the memory for grants makes the others wait.",
	"grants.largestRequestedBytes": "The largest single memory grant a query asked for at that moment, in bytes, given or not.",
	"memClerks.tokenPermBytes":     "Memory of the cache of security checks (USERSTORE_TOKENPERM), in bytes. When it grows to gigabytes it slows every query down.",
	"memClerks.inMemoryOltpBytes":  "Memory of In-Memory OLTP tables (MEMORYCLERK_XTP), in bytes. SQL Server cannot push these tables out when memory is short.",

	"workers.total":      "Worker threads of SQL Server at that moment.",
	"workers.running":    "Worker threads running on a processor right now.",
	"workers.runnable":   "Worker threads ready to run but waiting for a processor. A high number for long means the processors are the bottleneck.",
	"workers.suspended":  "Worker threads waiting for something (a lock, a disk, memory). Most idle threads sit here.",
	"workers.sick":       "Worker threads the engine marked sick (stuck). Anything above 0 is worth a look.",
	"workers.preemptive": "Worker threads running outside the SQL Server scheduler (linked servers, CLR, extended procedures).",

	"conns.total":                "Sessions open on the server, every kind together, not counting this recorder's own.",
	"conns.user":                 "Sessions opened by programs and people (not the engine's own).",
	"conns.running":              "User sessions running a request right now.",
	"conns.sleeping":             "User sessions open and waiting for their next request.",
	"conns.inTransaction":        "User sessions that hold a transaction open. A pile-up can hold locks and keep the log from clearing.",
	"conns.idleInTransactionSec": "The longest time a session had sat idle with a transaction left open, in seconds. A large number is a program that forgot to commit.",

	"conns.idleInTransaction": "User sessions that sat idle with a transaction left open at that moment. Each one can hold locks that block others.",

	"trans.open":        "Read-write and distributed transactions open at that moment.",
	"trans.oldestSec":   "Age of the oldest open transaction, in seconds. A transaction open for minutes can hold locks and stop the log from clearing.",
	"trans.rollingBack": "Transactions that were rolling back at that moment. A rollback of a big change can take as long as the change did.",

	"trans.implicit": "Open transactions that SQL Server began by itself, because the program has implicit transactions on. They stay open until the program commits, which it can forget.",

	"pendingIo.total": "Disk requests the engine had sent and not yet seen finished. Above 0 for long means the disk is slow to answer.",
	"pendingIo.disk":  "Pending requests that are disk reads and writes.",
	"pendingIo.inOs":  "Pending requests still inside the operating system or the storage driver (the disk side is slow).",
	"pendingIo.inSql": "Pending requests that finished at the disk and wait for SQL Server to pick them up (the processors are busy).",

	"latches.waits":  "Waits on internal latches since the previous reading, all latch classes together (cut to the classes that waited longest).",
	"latches.waitMs": "Time spent in latch waits since the previous reading, in milliseconds, all classes together. A latch is a short internal lock on memory.",

	"rg.waiters":              "Queries waiting for a memory grant, in all Resource Governor pools together.",
	"rg.activeGrants":         "Memory grants active, in all Resource Governor pools together.",
	"rg.grantTimeouts":        "Memory grants that timed out since the previous reading, in all pools together. A query gave up waiting for memory.",
	"rg.oomCount":             "Out-of-memory events since the previous reading, in all pools together.",
	"agDetail.notHealthy":     "Availability-group databases whose synchronization health was not fully healthy.",
	"agDetail.suspended":      "Availability-group databases whose data movement was suspended.",
	"agDetail.sendQueueBytes": "The largest send queue of any availability database, in bytes: changes the primary has not yet sent to the other copy.",
	"agDetail.redoQueueBytes": "The largest redo queue of any availability database, in bytes: changes the copy has received but not yet applied.",

	"perfBuffer.pageLifeExpectancy":    "How long a data page is expected to stay in memory before it is pushed out, in seconds. A fall means memory pressure.",
	"perfBuffer.cacheHitPct":           "Share of page requests found already in memory, in percent. Below about 95 the disk is being used a lot.",
	"perfBuffer.pageReads":             "Pages read from disk since the previous reading (a reading is about 30 seconds apart).",
	"perfBuffer.pageWrites":            "Pages written to disk since the previous reading.",
	"perfBuffer.pageLookups":           "Times a page was looked up in memory since the previous reading.",
	"perfBuffer.lazyWrites":            "Pages the lazy writer pushed to disk since the previous reading (it does this when memory is short).",
	"perfBuffer.checkpointPages":       "Pages written by checkpoints since the previous reading.",
	"perfBuffer.backgroundWriterPages": "Pages the background writer put on disk since the previous reading, to keep recovery after a crash short.",
	"perfBuffer.freeListStalls":        "Times a request had to wait for a free memory page since the previous reading. Above 0 often means memory pressure.",
	"perfBuffer.readaheadPages":        "Pages read ahead of need since the previous reading.",
	"perfBuffer.databasePages":         "Pages of data held in memory at that moment.",
	"perfBuffer.targetPages":           "Pages SQL Server would like to hold in memory at that moment.",

	"perfMemory.totalServerBytes":      "Memory SQL Server has taken, in bytes (its own count).",
	"perfMemory.targetServerBytes":     "Memory SQL Server would like to have, in bytes. Total below target means it is still growing; above means it is giving memory back.",
	"perfMemory.grantsPending":         "Queries waiting for a memory grant at that moment. Above 0 for long means queries queue for memory.",
	"perfMemory.grantsOutstanding":     "Memory grants given and still held at that moment.",
	"perfMemory.grantedWorkspaceBytes": "Memory given to running queries for sorts and hashes, in bytes.",
	"perfMemory.connectionBytes":       "Memory used by open connections, in bytes.",
	"perfMemory.optimizerBytes":        "Memory used by the query optimizer, in bytes.",

	"perfMemory.freeBytes":         "Memory SQL Server has taken and does not use, in bytes. A sudden rise means something large was thrown out of memory.",
	"perfMemory.maxWorkspaceBytes": "The most memory SQL Server would give to queries for sorts and hashes, all together, in bytes.",
	"perfMemory.stolenBytes":       "Memory SQL Server uses for other things than data pages (plans, locks, sorts), in bytes. A rise leaves less room for data.",

	"perfActivity.batchRequests":        "Batches of work received since the previous reading (the best single measure of how busy the server is).",
	"perfActivity.compilations":         "Query plans compiled since the previous reading. High next to batch requests means plans are not being reused.",
	"perfActivity.recompilations":       "Query plans compiled again since the previous reading.",
	"perfActivity.autoParamAttempts":    "Times the server tried to turn a query into a reusable plan since the previous reading.",
	"perfActivity.autoParamFailed":      "Tries to reuse a plan that failed since the previous reading.",
	"perfActivity.autoParamSafe":        "Safe plan reuses since the previous reading.",
	"perfActivity.userConnections":      "Users connected at that moment.",
	"perfActivity.processesBlocked":     "Processes held up by a lock at that moment.",
	"perfActivity.logouts":              "Connections closed since the previous reading.",
	"perfActivity.tempTablesCreated":    "Temporary tables created since the previous reading.",
	"perfActivity.activeTempTables":     "Temporary tables in use at that moment.",
	"perfActivity.transactions":         "Transactions active in the server at that moment.",
	"perfActivity.fullScans":            "Full scans of a table or index since the previous reading. A burst often means a missing index.",
	"perfActivity.indexSearches":        "Index searches since the previous reading.",
	"perfActivity.pageSplits":           "Page splits since the previous reading (a full page was divided to make room). Many point to a badly filled index.",
	"perfActivity.forwardedRecords":     "Rows fetched through a forwarding pointer since the previous reading (slow reads of a heap table).",
	"perfActivity.workfilesCreated":     "Work files created since the previous reading (for hash joins and sorts).",
	"perfActivity.worktablesCreated":    "Work tables created since the previous reading.",
	"perfActivity.freeSpaceScans":       "Scans for free space to insert a row since the previous reading.",
	"perfActivity.tableLockEscalations": "Times many row locks were swapped for one table lock since the previous reading. A table lock can block everyone.",
	"perfActivity.suboptimalPlans":      "Queries that ran with a weaker plan than the best one, since the previous reading, because memory for compiling or running them was short.",
	"perfActivity.errors":               "Errors raised since the previous reading, all kinds together.",

	"perfLocking.lockRequests":          "Lock requests since the previous reading.",
	"perfLocking.lockWaits":             "Lock requests that had to wait since the previous reading.",
	"perfLocking.lockTimeouts":          "Lock requests that gave up waiting since the previous reading.",
	"perfLocking.deadlocks":             "Deadlocks since the previous reading.",
	"perfLocking.lockWaitMs":            "Time spent waiting for locks since the previous reading, in milliseconds, added over all requests.",
	"perfLocking.latchWaits":            "Latch waits since the previous reading (a latch is a short internal lock on memory).",
	"perfLocking.latchWaitMs":           "Time spent waiting for latches since the previous reading, in milliseconds.",
	"perfLocking.tempdbFreeBytes":       "Free space in tempdb, in bytes. Near 0 and queries that sort or hash big sets will fail.",
	"perfLocking.versionStoreBytes":     "Size of the version store in tempdb, in bytes. It grows while an old transaction stays open.",
	"perfLocking.versionGeneratedBytes": "Row versions written to the version store since the previous reading, in bytes.",
	"perfLocking.versionCleanedBytes":   "Row versions cleaned from the version store since the previous reading, in bytes.",
	"perfLocking.longestTransactionSec": "Age of the longest running transaction that uses row versions, in seconds.",
	"perfLocking.snapshotTransactions":  "Snapshot transactions active at that moment.",

	"waitTotals.waitMs":          "Time all tasks together spent waiting since the previous reading, in milliseconds, for everything but the waits that are idle by design. Divide by the seconds between two readings (60) and by the processors to compare servers.",
	"waitTotals.waits":           "Waits since the previous reading, for everything but the waits that are idle by design.",
	"waitTotals.cleared":         "1 when the wait statistics of SQL Server were seen to be cleared since the previous reading: the wait times of that reading are then missing. 0 when no counter had gone back. A clear is missed when every counter had passed its old value again by the next reading.",
	"waitTotals.threadpoolMs":    "Time spent waiting for a free worker thread (THREADPOOL) since the previous reading, in milliseconds. A few milliseconds are normal; a lot of it for long means SQL Server has run out of threads and new work hangs.",
	"waitTotals.memoryGrantMs":   "Time queries waited for memory to run (RESOURCE_SEMAPHORE) since the previous reading, in milliseconds.",
	"waitTotals.compileMemoryMs": "Time queries waited for memory to be compiled (RESOURCE_SEMAPHORE_QUERY_COMPILE) since the previous reading, in milliseconds.",
	"waitTotals.ioRetryMs":       "Time spent on disk reads and writes that failed and were tried again (IO_RETRY) since the previous reading, in milliseconds. More than a little points to a disk or storage path in trouble.",
	"waitTotals.governorMs":      "Time requests were held back at the request limit of a Resource Governor group (RESMGR_THROTTLED) since the previous reading, in milliseconds.",
	"waitTotals.debuggerMs":      "Time SQL Server stood still for a debugger (PREEMPTIVE_DEBUG) since the previous reading, in milliseconds. On a live server look for who attached one.",

	"perfDatabases.transactions":       "Transactions started since the previous reading, all databases together.",
	"perfDatabases.activeTransactions": "Transactions active at that moment, all databases together.",
	"perfDatabases.logFlushes":         "Log flushes (writes of the transaction log to disk) since the previous reading, all databases together.",
	"perfDatabases.logFlushedBytes":    "Bytes of transaction log written to disk since the previous reading, all databases together.",
	"perfDatabases.logGrowths":         "Times a transaction log had to grow since the previous reading, all databases together. Growing is slow and stalls writers.",
	"perfDatabases.logShrinks":         "Times a transaction log was shrunk since the previous reading, all databases together.",
	"perfDatabases.logUsedPct":         "Share of the transaction log in use, in percent, all databases together. Near 100 the log is full or cannot clear.",
	"perfDatabases.dataFileBytes":      "Size of the data files, in bytes, all databases together.",
	"perfDatabases.logFileBytes":       "Size of the transaction log files, in bytes, all databases together.",
	"perfDatabases.logUsedBytes":       "Log space in use, in bytes, all databases together.",

	"maint.ops":    "Backups, restores and database checks (DBCC) running at that moment. No line means none was running, or the recorder is older than this reading.",
	"maint.maxPct": "How far the furthest of those backups, restores or checks had got, in percent. No line means none reported its progress.",

	"maint.rollbacks":   "Requests that were rolling back at that moment. No line means none was, or the recorder is older than this reading.",
	"maint.rollbackPct": "How far the rollback with the most left to do had got, in percent. No line means none reported its progress (a killed session reports none).",

	"factsDb.databases":             "Databases on the server, from the daily facts the recorder reads once a day.",
	"factsDb.queryStoreOn":          "Databases with Query Store on (the engine's own history of query plans and their speed).",
	"factsDb.autoShrinkOn":          "Databases with auto-shrink on. Shrinking over and over fragments the files and slows the server; it is best off.",
	"factsDb.autoCloseOn":           "Databases with auto-close on. Each one is closed when its last user leaves and opened again on the next, which is slow.",
	"factsDb.rcsiOn":                "Databases where readers see the last committed rows instead of waiting for writers (read committed snapshot on).",
	"factsDb.snapshotIsolationOn":   "Databases that allow snapshot isolation.",
	"factsDb.readOnly":              "Databases that are read-only.",
	"factsDb.encrypted":             "Databases encrypted on disk (transparent data encryption).",
	"factsDb.notOnline":             "Databases that were not online (restoring, recovering, suspect, offline). Anything above 0 is worth a look.",
	"factsDb.pageVerifyNotChecksum": "Databases that do not check pages with a checksum, so damage on disk can go unnoticed.",
	"factsDb.autoCreateStatsOff":    "Databases that do not create statistics by themselves. Queries can then get poor plans.",
	"factsDb.autoUpdateStatsOff":    "Databases that do not update statistics by themselves. Queries can then get poor plans.",
	"factsDb.recoveryFull":          "Databases in the full recovery model (their log is kept until a log backup).",
	"factsDb.recoveryBulkLogged":    "Databases in the bulk-logged recovery model.",
	"factsDb.recoverySimple":        "Databases in the simple recovery model (no log backups, so no restore to a point in time).",
	"factsDb.asyncStatsOn":          "Databases that update statistics in the background, so a query does not wait for the update.",
	"factsDb.forcedParamOn":         "Databases with forced parameterization on, which reuses one plan for statements that differ only in their values.",
	"factsDb.snapshots":             "Database snapshots on the server. Each one adds work to every first change of a page in its source database.",
	"factsDb.delayedDurability":     "Databases that allow or force delayed durability. Commits get faster there, and the last ones can be lost in a crash.",
	"factsDb.adrOn":                 "Databases with accelerated database recovery on (SQL Server 2019 and later; no line on an older version).",
	"factsDb.tempdbDataFiles":       "Data files of tempdb. One file on a server with many processors can become a queue.",
	"factsDb.tempdbUneven":          "1 when the data files of tempdb are not all the same size, so the biggest gets most of the work, else 0.",
	"factsDb.tempdbPercentGrowth":   "Data files of tempdb that grow by a percentage, so each growth is bigger and slower than the last.",
	"factsDb.tempdbNoGrowth":        "Data files of tempdb that may not grow. When all of them are full, work that needs tempdb fails.",

	"server.processors":       "Logical processors on the machine, seen by SQL Server. Read once a day.",
	"server.processorsUnused": "Logical processors SQL Server does not use, because of its processor affinity setting or the limit of its edition. Anything above 0 is worth a look.",
	"server.sockets":          "Processor sockets on the machine. Some editions limit how many they use.",
	"server.numaNodes":        "NUMA nodes SQL Server works with: groups of processors that each have memory of their own, the ones it made itself included.",
	"server.memoryModel":      "How SQL Server takes memory: 1 the usual way (Windows can page it out), 2 locked in RAM, 3 large pages.",
	"server.instantFileInit":  "1 when data files grow without being filled with zeros first, 0 when every growth waits for that. No line when the server does not say (SQL Server on Linux, or the login may not read it).",
	"server.memoryDumps":      "Memory dump files SQL Server has written. It writes one when it hits a serious fault inside itself.",
	"server.newestDumpAgeMin": "Minutes since SQL Server wrote its newest memory dump. No line when it has written none or gives no date (SQL Server on Linux).",

	"settings.pending":        "Server settings that were changed and are not in effect yet: they wait for RECONFIGURE or a restart. Read once a day.",
	"settings.maxMemoryBytes": "The most memory SQL Server may use for its caches (max server memory), in bytes. 2,147,483,647 MB, the default, means no limit.",
	"settings.maxDop":         "The most processors one query may use at once (max degree of parallelism). 0 means all of them.",
	"settings.costThreshold":  "The estimated cost above which a query may use several processors (cost threshold for parallelism).",
	"settings.optimizeAdHoc":  "1 when a plan is kept only from its second use (optimize for ad hoc workloads), else 0.",
}

// sqlItemWords is the label of a line about one named thing, keyed "<family>.<field>"; the thing is added after it.
var sqlItemWords = map[string]string{
	"memClerks.pagesBytes":         "Memory this clerk holds as pages, in bytes. A clerk is one part of SQL Server that takes memory (the buffer pool, the plan cache). Only the biggest are drawn.",
	"memClerks.virtualBytes":       "Virtual memory this clerk has committed, in bytes. Only the biggest clerks are drawn.",
	"latches.waits":                "Waits on this latch class since the previous reading. A latch is a short internal lock on memory; BUFFER latches are pages in memory. Only the busiest classes are drawn.",
	"latches.waitMs":               "Time spent waiting on this latch class since the previous reading, in milliseconds. Only the busiest classes are drawn.",
	"rg.usedBytes":                 "Memory this Resource Governor pool uses, in bytes. Pool 1 is the engine's own, pool 2 the default; 256 and up are pools someone created. Only the biggest pools are drawn.",
	"rg.targetBytes":               "Memory this pool may use, in bytes.",
	"rg.waiters":                   "Queries in this pool waiting for a memory grant.",
	"rg.activeGrants":              "Memory grants active in this pool.",
	"rg.cpuMs":                     "Processor time this pool used since the previous reading, in milliseconds.",
	"rg.grantTimeouts":             "Memory grants of this pool that timed out since the previous reading.",
	"rg.oomCount":                  "Out-of-memory events in this pool since the previous reading.",
	"agDetail.sendQueueBytes":      "Send queue of this availability database, in bytes: changes the primary has not yet sent to the other copy. Only the biggest queues are drawn.",
	"agDetail.redoQueueBytes":      "Redo queue of this availability database, in bytes: changes received and not yet applied.",
	"agDetail.sendRateBytesPerSec": "Slowest rate at which this database sends changes to another copy, in bytes a second. 0 beside a big queue means the copy is stalled; 0 beside an empty queue is normal.",
	"agDetail.redoRateBytesPerSec": "Slowest rate at which a copy of this database applies changes, in bytes a second. 0 beside a big queue means it is stalled.",
	"headBlocker.maxBlockMs":       "The longest block, in milliseconds, in the wait-type groups whose longest direct block this head blocker caused. A head blocker is the session at the front of a blocking chain; it is named by its session number and the query hash of what it ran, never by its text. Only the worst are drawn.",
	"headBlocker.blockedTasks":     "Requests blocked at that moment in the wait-type groups this session headed. Drawn only when it was the one head blocker of each group.",
	"factsDb.queryStore":           "1 when Query Store is on for this database, else 0. Only the databases with the riskiest options get lines of their own.",
	"factsDb.autoShrink":           "1 when auto-shrink is on for this database, else 0.",
	"factsDb.autoClose":            "1 when auto-close is on for this database, else 0.",
	"settings.configured":          "The value a changed server setting is configured to, while the change waits to take effect. The number is its configuration_id in sys.configurations.",
	"settings.inUse":               "The value the server still runs with for this changed setting. It takes the configured one after RECONFIGURE or, for some settings, a restart.",
	"factsDb.rcsi":                 "1 when readers see the last committed rows instead of waiting for writers in this database (read committed snapshot), else 0.",
}

// SQLLineLabel gives the plain-word label of a chart key of the SQL extras ("sqlDmv.mem.processBytes" or the same without the prefix), or "" when
// the key is not one of them. A line about a named thing ends with the thing: the clerk or latch class as the engine names it, a pool or a
// database by its number.
func SQLLineLabel(key string) string {
	key = strings.TrimPrefix(key, "sqlDmv.")
	p := strings.Split(key, ".")
	switch len(p) {
	case 2:
		return sqlFixedWords[key]
	case 3:
		words, ok := sqlItemWords[p[0]+"."+p[2]]
		if !ok {
			// A per-database counter has the words of its all-database twin, said for one database.
			twin := sqlFixedWords[p[0]+"."+p[2]]
			if p[0] != "perfDatabases" || twin == "" || !strings.HasPrefix(p[1], "db") {
				return ""
			}
			words = strings.TrimSuffix(twin, ", all databases together.") + ", for this database."
		}
		return words + " (" + sqlItemName(p[0], p[1]) + ")"
	}
	return ""
}

// sqlItemName says what the second part of a key names, for the end of a label.
func sqlItemName(family, item string) string {
	switch family {
	case "logReuse", "vlf", "versionStore", "mirroring", "pvs":
		return "database " + strings.TrimPrefix(item, "db")
	case "connErrors", "exceptions":
		return "error " + strings.TrimPrefix(item, "e")
	case "memNodes":
		return "node " + strings.TrimPrefix(item, "n")
	case "spinlocks":
		return "spinlock " + item
	case "memBrokers":
		return "memory broker " + strings.ReplaceAll(item, "_", " ")
	case "clockHands":
		return item
	case "planCache":
		return item + " plans"
	case "jobs":
		return "job " + strings.TrimPrefix(item, "j")
	case "traceFlags":
		return "flag " + strings.TrimPrefix(item, "tf")
	case "perfDatabases", "agDetail", "factsDb", "backups", "checkdb":
		if strings.HasPrefix(item, "db") && len(item) > 2 {
			return "database " + item[2:]
		}
	case "settings":
		if strings.HasPrefix(item, "c") && len(item) > 1 {
			return "setting " + item[1:]
		}
	case "rg":
		if strings.HasPrefix(item, "pool") && len(item) > 4 {
			return "pool " + item[4:]
		}
	case "memClerks":
		return "clerk " + item
	case "latches":
		return "latch class " + item
	case "queryStore":
		if rest, ok := strings.CutPrefix(item, "db"); ok {
			db, plan, isPlan := strings.Cut(rest, "_p")
			if !isPlan {
				return "database " + db
			}
			id, hash, _ := strings.Cut(plan, "_")
			return "database " + db + ", plan " + id + ", query " + hash
		}
	case "headBlocker":
		if strings.HasPrefix(item, "s") {
			session, hash, ok := strings.Cut(item[1:], "_")
			if ok {
				return "session " + session + ", query " + hash
			}
			return "session " + session + ", no running query"
		}
	}
	return item
}

// SQLExtraHelp says in plain words what each sub-selector of the SQL extras reads, for the help of every door. Every line of the answer also
// carries its own plain sentence (the line label), so a first-time reader never has to guess what a counter is.
const SQLExtraHelp = "Memory and pressure of the SQL Server service, read from what its recorder wrote, as numbers only (no query text, login, host, program or database name; a reading the service did not take is absent, never 0): " +
	"sqlDmv.memory (how much memory SQL Server holds and what is left on the machine, what its memory clerks use, the memory grants queries ask for and wait on, and the largest single one), " +
	"sqlDmv.pressure (worker threads running, runnable or waiting, sessions and open transactions with the oldest age in seconds, how many sessions sit idle with one open, implicit transactions, pending disk reads and writes, and latch waits), " +
	"sqlDmv.pools (Resource Governor pools: memory used against target, requests waiting, CPU time, memory grant timeouts and out-of-memory counts), " +
	"sqlDmv.agDetail (availability group send and redo queues and rates per database), " +
	"sqlDmv.perfBuffer (page life expectancy, cache hit ratio, page reads and writes, checkpoint and lazy write pages), sqlDmv.perfMemory (server memory against its target, free and stolen memory, the most memory for grants, memory grants pending, optimizer and connection memory), " +
	"sqlDmv.perfActivity (batch requests, compilations, user connections, blocked processes, scans, page splits, temp tables, errors), sqlDmv.perfLocking (the wait time of all wait types together and of six that need a look when they grow (no free worker thread, no memory to run or compile a query, a disk retry, a resource limit, a debugger), whether the wait statistics were seen to be cleared, lock and latch waits, deadlocks, longest transaction, tempdb free space, version store), sqlDmv.perfDatabases (transactions, log use, log flushes and log growths, overall and per database), sqlDmv.blocking (the head blockers of blocking chains by session number and query hash, with the longest block and the requests held up, and backups, restores and DBCC checks running with their progress) and sqlDmv.dbOptions (the daily database options: how many databases have Query Store, auto-shrink, auto-close, background statistics, forced parameterization and the other options on, how many are snapshots, how the data files of tempdb are laid out, and the main options for the riskiest databases by number; read once a day, so a short window often has no point). The plain blocked and head blocker counts (requests.blocked, requests.headBlockers) come with the sqlDmv group itself, not with sqlDmv.blocking. " +
	"sqlDmv.cpu (processor time of SQL Server, of everything else and idle, once a minute; and once a day the server itself: processors and how many it does not use, sockets, NUMA nodes, how it takes memory, instant file initialization, memory dumps, its main settings and any changed setting that is not in effect yet), sqlDmv.upkeep (age of each database's last full, differential and log backup, age of its last clean consistency check, damaged pages and the global trace flags that are on) and sqlDmv.jobs (SQL Server Agent jobs running now with how long, and runs that failed or were cancelled; a job is the first eight characters of its id). " +
	"sqlDmv.queryStore (the plans with the longest runs in each user database's Query Store over about the last hour: longest and average run and processor time, runs, how many plans the query had, whether the plan is forced; a database, plan and query are numbers, and a database that could not be read says why; recorded only when sql.queryStore is on, which it is not by default). " +
	"sqlDmv.errors (connection records and errors raised, counted by error number; why a transaction log cannot be reused; virtual log files; database mirroring and availability replica states, sqlDmv.internals (spinlock activity, processor nodes, the plan cache by object type and row version space by database), sqlDmv.cluster (failover cluster quorum, members and instance nodes; persistent version store by database) and sqlDmv.caches (memory brokers and cache clock hands). " +
	"Counters that count things (batch requests, lock waits) give the count in each interval. " +
	"They are drawn only when asked for, and the busiest clerks, latch classes, pools and databases get lines of their own."
