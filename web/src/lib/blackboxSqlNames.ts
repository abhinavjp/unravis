/**
 * Plain names and one-sentence meanings for the lines of the SQL service's samples ("SQL Server: deeper checks"), no DOM.
 * The server keys them "sqlDmv.<kind>[.<what>].<field>": see internal/server/blackbox_sqlseries.go. Only numbers are charted,
 * so a name here never holds query text, a login or a database name: a database or file is its numeric id, a wait type is the
 * server's own wait type name, a memory-grant pool is its numeric id.
 * Blocking chain lines add overall, lock-class, head-query-fingerprint, and head-session counts and waits (sessions by number).
 */
import type { SqlTop } from './blackboxSqlTop';
import type { SqlCard, SqlCpuPoint } from './blackboxSqlChecks';

export const SQL_DMV_GROUP = 'sqlDmv';

interface Entry { name: string; meaning: string }
const own = <T>(rec: Record<string, T>, key: string): T | undefined => (Object.prototype.hasOwnProperty.call(rec, key) ? rec[key] : undefined);

/** Lines with no named thing in them, by "<kind>.<field>". */
const PLAIN: Record<string, Entry> = {
  'requests.tasks': { name: 'Requests running at once', meaning: 'How many requests were in the server at the same moment. Read every 15 seconds.' },
  'requests.blocked': { name: 'Requests held up by a lock', meaning: 'How many of those requests were held up by a lock that another session held.' },
  'requests.headBlockers': { name: 'Sessions holding up others (head blockers)', meaning: 'How many sessions held up others while nobody held them up. A chain of locks starts here.' },
  'requests.maxWaitMs': { name: 'Longest wait of a running request', meaning: 'The longest time one request had been in a wait at that moment.' },
  'requests.maxBlockMs': { name: 'Longest hold-up by a lock', meaning: 'The longest time one request had been held up by a lock at that moment.' },
  'schedulers.currentTasks': { name: 'Tasks on the schedulers', meaning: 'How much work the processor schedulers held. Online schedulers, added together.' },
  'schedulers.runnableTasks': { name: 'Tasks ready to run (runnable)', meaning: 'Work that could run but had to queue for a processor. A number above zero for long means little spare processor time.' },
  'tempdb.internalBytes': { name: 'Tempdb: used by queries (internal objects)', meaning: 'Space in tempdb that queries took for sorts and hashes. A total over open sessions, so it falls when sessions end.' },
  'tempdb.userBytes': { name: 'Tempdb: used by programs (user objects)', meaning: 'Space in tempdb for temporary tables and table variables. A total over open sessions.' },
  'fileStats.readLatencyMs': { name: 'Time per read, all database files (file stalls)', meaning: 'The average time one read from a database file took in this interval. All databases together.' },
  'fileStats.writeLatencyMs': { name: 'Time per write, all database files (file stalls)', meaning: 'The average time one write to a database file took in this interval. All databases together.' },
  'fileStats.reads': { name: 'Reads from database files', meaning: 'How many reads from database files happened in this interval. All databases together.' },
  'fileStats.writes': { name: 'Writes to database files', meaning: 'How many writes to database files happened in this interval. All databases together.' },
  'ag.databases': { name: 'Databases in availability groups', meaning: 'How many local databases belong to an availability group. Read only when the server has them on.' },
  'ag.notSynchronizing': { name: 'Availability databases not synchronizing', meaning: 'How many local databases got no changes from the other copy. Above zero is worth a look.' },
  'ag.synchronizing': { name: 'Availability databases synchronizing', meaning: 'How many got changes but had not caught up yet. Normal for a copy that commits later.' },
  'ag.synchronized': { name: 'Availability databases synchronized', meaning: 'How many were fully caught up with the other copy.' },
  'ag.other': { name: 'Availability databases reverting or starting', meaning: 'How many were in a state that is neither synchronizing nor synchronized.' },
  'waiting.tasks': { name: 'Tasks waiting right now', meaning: 'How many tasks were in a wait at that moment, all wait types together. Tasks that are running do not count.' },
  'waiting.blocked': { name: 'Waiting tasks held up by a lock', meaning: 'How many of the waiting tasks were held up by a session that held a lock. Not drawn for a reading that was cut at the row limit.' },
  'waiting.maxWaitMs': { name: 'Longest wait of any task', meaning: 'The longest time one waiting task had been in its wait at that moment. Not drawn for a reading that was cut at the row limit.' },
  'waiting.maxBlockMs': { name: 'Longest lock hold-up of any task', meaning: 'The longest time one task had been held up by a lock at that moment. Not drawn for a reading that was cut at the row limit.' },
  'locks.total': { name: 'Locks held or asked for', meaning: 'How many locks existed at that moment, all databases together. Only the number is stored, never what was locked.' },
  'locks.notGranted': { name: 'Locks asked for but not granted', meaning: 'How many lock requests had not yet been given the lock or the change of lock. A number above zero for long is worth a look. Not drawn for a reading that was cut at the row limit.' },
  'health.deadlocks': { name: 'Deadlocks', meaning: 'How many deadlocks the server recorded in this stretch. The server ends one of the two sessions in each deadlock.' },
  'health.longWaits': { name: 'Long waits reported by the server', meaning: 'How many waits the server itself flagged as long in this stretch.' },
  'health.longWaitMax': { name: 'Longest long wait reported', meaning: 'The longest of the long waits the server flagged in this stretch.' },
  'blocking.tasks': { name: 'Tasks held up by a lock (blocking chain)', meaning: 'How many tasks were held up by a lock at that moment, the whole chain together.' },
  'blocking.maxWaitMs': { name: 'Longest hold-up in the chain', meaning: 'The longest time one task in the chain had been held up.' },
  'blocking.heads': { name: 'Chains of blocking (head blockers)', meaning: 'How many separate chains there were. Each chain starts at one session that held up others while nobody held it up.' },
  'blocking.maxDepth': { name: 'Deepest chain', meaning: 'How many sessions deep the longest chain was. Not drawn for a reading that was cut at the row limit.' },
  'blocking.cycles': { name: 'Tasks stuck in a lock loop', meaning: 'How many tasks waited in a loop of locks or behind one. Above zero is worth a look at once.' },
  'connErrors.records': { name: 'SQL Server connection records', meaning: 'Connection records SQL Server noted since the reading before, a minute earlier: refused, timed out, dropped or closed connections.' },
  'connErrors.withError': { name: 'SQL Server connection records with an error', meaning: 'Of those connection records, how many carried an error number.' },
  'exceptions.raised': { name: 'SQL Server errors raised, from its own log of them', meaning: 'Errors SQL Server raised since the reading before, including ones an application caught. Counted by number.' },
  'logReuse.waiting': { name: 'Databases whose log cannot be reused', meaning: 'Databases whose transaction log cannot be reused yet. The line for each database gives the reason as SQL Server\'s code.' },
  'memNodes.notOnline': { name: 'SQL Server processor nodes not online', meaning: 'Processor nodes that are not plainly online (offline or idle). Above 0 means part of the server is not taking work.' },
  'memNodes.online': { name: 'SQL Server processor nodes online', meaning: 'Processor nodes that are online.' },
  'mirroring.databases': { name: 'Mirrored databases', meaning: 'Databases set up for database mirroring.' },
  'mirroring.notSynchronized': { name: 'Mirrored databases not synchronized', meaning: 'Mirrored databases that are not synchronized.' },
  'planCache.bytes': { name: 'SQL Server plan cache memory', meaning: 'Memory the cached plans of this object type use.' },
  'planCache.plans': { name: 'SQL Server cached plans', meaning: 'Query plans held in the plan cache.' },
  'planCache.singleUseBytes': { name: 'Memory of SQL Server plans used once', meaning: 'Memory held by plans used only once.' },
  'planCache.singleUsePlans': { name: 'SQL Server plans used once', meaning: 'Cached plans used only once. A large share wastes memory and points at queries sent without parameters.' },
  'replica.disconnected': { name: 'Availability replicas not connected', meaning: 'Availability replicas that are not connected.' },
  'replica.localRole': { name: 'Availability role of this server', meaning: 'This server\'s role in the availability group: 1 primary, 2 secondary, 0 resolving. A change means a failover.' },
  'replica.notHealthy': { name: 'Availability replicas not healthy', meaning: 'Availability replicas whose synchronisation is not healthy.' },
  'replica.replicas': { name: 'Availability replicas seen', meaning: 'Availability group replicas this server reports. A secondary reports only itself.' },
  'replica.withConnectError': { name: 'Availability replicas with a connection error', meaning: 'Availability replicas with a last connection error recorded.' },
  'versionStore.bytes': { name: 'Row version space in tempdb', meaning: 'Space in tempdb that this database\'s row versions reserve.' },
  'vlf.maxCount': { name: 'Most virtual log files in one database', meaning: 'Virtual log files in the database whose log has the most, read once an hour. Thousands of them slow recovery, restore and log backups.' },
  'quorum.state': { name: 'Failover cluster quorum state', meaning: 'State of the Windows failover cluster quorum as SQL Server sees it: 0 unknown, 1 normal, 2 forced. Anything but 1 is worth a look at once.' },
  'quorum.members': { name: 'Failover cluster members', meaning: 'Members of the failover cluster: nodes and witnesses.' },
  'quorum.membersOffline': { name: 'Failover cluster members offline', meaning: 'Failover cluster members that are offline. Each one brings the cluster closer to losing quorum.' },
  'quorum.votes': { name: 'Cluster quorum votes', meaning: 'Quorum votes all cluster members hold.' },
  'quorum.votesOnline': { name: 'Cluster quorum votes online', meaning: 'Quorum votes of the members that are online. At half of all votes or fewer the cluster stops.' },
  'clusterNodes.nodes': { name: 'Failover cluster instance nodes', meaning: 'Nodes of the failover cluster instance.' },
  'clusterNodes.notUp': { name: 'Cluster instance nodes not up', meaning: 'Failover cluster instance nodes that are not up (down, paused, joining or unknown), so a failover has fewer places to go.' },
  'pvs.bytes': { name: 'Persistent version store size', meaning: 'Space the persistent version store takes inside the databases, all together (accelerated database recovery).' },
  'pvs.abortedTransactions': { name: 'Rolled back transactions not yet cleaned up', meaning: 'Rolled back transactions whose row versions are still waiting to be cleaned up.' },
  'memBrokers.shrinking': { name: 'Memory brokers told to shrink', meaning: 'Memory brokers SQL Server last told to give memory back. Above 0 means it is short of memory inside.' },
  'clockHands.removed': { name: 'Cache entries thrown out', meaning: 'Entries the cache clock hands threw out since the reading before. A large jump means memory pressure is emptying caches.' },
  'clockHands.rounds': { name: 'Cache clock hand sweeps', meaning: 'Sweeps the cache clock hands made since the reading before.' }
};

/** Lines about a named thing, by "<kind>.<field>"; the thing is shown after the name. */
const NAMED: Record<string, Entry> = {
  'waitingByType.tasks': { name: 'Tasks waiting in wait type', meaning: 'How many tasks were in this wait type at that moment. SQL Server names each kind of wait.' },
  'locksByType.count': { name: 'Locks of type', meaning: 'How many locks of this resource type existed at that moment. Only the busiest types are drawn.' },
  'requestsByWait.tasks': { name: 'Requests in wait type', meaning: 'How many requests were in this wait type at that moment. SQL Server names each kind of wait.' },
  'waits.deltaMs': { name: 'Wait time added (wait stats)', meaning: 'Time requests spent in this wait type since the last reading. Added over all requests, so it can exceed the time that passed.' },
  'waits.deltaTasks': { name: 'Waits ended (wait stats)', meaning: 'How many waits of this wait type ended since the last reading.' },
  'semaphores.grantees': { name: 'Queries holding a memory grant', meaning: 'How many queries held memory for sorts and hashes from this pool and semaphore.' },
  'semaphores.waiters': { name: 'Queries queued for a memory grant', meaning: 'How many queries sat in the queue for memory from this pool and semaphore. Above zero for long means little memory for queries.' },
  'semaphores.forced': { name: 'Memory grants forced', meaning: 'How many grants the server forced with less memory than asked since the last reading.' },
  'semaphores.timeouts': { name: 'Memory grant queues that timed out', meaning: 'How many queries gave up their place in the memory queue since the last reading.' },
  'blockingByClass.tasks': { name: 'Tasks held up on lock type', meaning: 'How many tasks were held up on this kind of lock at that moment.' },
  'blockingByHeadQuery.blocked': { name: 'Tasks held up by query fingerprint', meaning: 'How many tasks were held up by sessions running this query shape (a fingerprint, never the text).' },
  'blockingByHead.blocked': { name: 'Tasks held up by session', meaning: 'How many tasks one head blocker held up. The session is shown by its number.' },
  'blockingByHead.maxWaitMs': { name: 'Longest hold-up by session', meaning: 'The longest hold-up caused by this head blocker.' },
  'blockingByHead.maxDepth': { name: 'Chain depth below session', meaning: 'How many sessions deep the chain below this head blocker went.' },
  'qhash.qMaxElapsedUs': { name: 'Longest single run, by query fingerprint', meaning: 'The longest one run of this query took, since the server cached its plan. If the plan leaves the cache the number starts again.' },
  'qhash.qMaxCpuUs': { name: 'Most processor time in one run, by query fingerprint', meaning: 'The most processor time one run of this query used, since the server cached its plan.' },
  'qhash.qPlanCreated': { name: 'Plan cached at, by query fingerprint', meaning: 'When the server built the plan these figures belong to. A new time means the plan was rebuilt and earlier figures were lost.' },
  'qhash.qNewRecord': { name: 'New longest run in this interval', meaning: '1 when a run in this interval was longer than any before it for this query plan.' },
  'connErrors.count': { name: 'SQL Server connection errors', meaning: 'Connection records with this error number since the reading before.' },
  'exceptions.count': { name: 'SQL Server errors of one number', meaning: 'Times this error number was raised since the reading before. Look it up in sys.messages.' },
  'logReuse.reason': { name: 'Why a database log cannot be reused', meaning: 'Why this database\'s log cannot be reused, as sys.databases log_reuse_wait: 1 checkpoint, 2 log backup, 3 backup or restore running, 4 an open transaction, 5 mirroring, 6 replication, 9 an availability replica, 13 oldest page, 16 in-memory checkpoint.' },
  'memNodes.schedulers': { name: 'Schedulers on a processor node', meaning: 'Online schedulers on this processor node.' },
  'mirroring.state': { name: 'Mirroring state of a database', meaning: 'Mirroring state of this database: 0 suspended, 1 disconnected, 2 synchronizing, 3 pending failover, 4 synchronized, 5 and 6 not synchronized or synchronized without a witness.' },
  'planCache.bytes': { name: 'SQL Server plan cache memory', meaning: 'Memory the cached plans of this object type use.' },
  'planCache.plans': { name: 'SQL Server cached plans', meaning: 'Query plans held in the plan cache.' },
  'planCache.singleUseBytes': { name: 'Memory of SQL Server plans used once', meaning: 'Memory held by plans used only once.' },
  'planCache.singleUsePlans': { name: 'SQL Server plans used once', meaning: 'Cached plans used only once. A large share wastes memory and points at queries sent without parameters.' },
  'spinlocks.backoffs': { name: 'SQL Server spinlock backoffs', meaning: 'Times a thread gave up spinning on this internal lock and slept, since the reading before.' },
  'spinlocks.spins': { name: 'SQL Server spinlock spins', meaning: 'Spins on this internal lock since the reading before. Compare with a normal hour: a large jump points at contention.' },
  'versionStore.bytes': { name: 'Row version space in tempdb', meaning: 'Space in tempdb that this database\'s row versions reserve.' },
  'vlf.count': { name: 'Virtual log files of a database', meaning: 'Virtual log files in this database\'s log.' },
  'pvs.bytes': { name: 'Persistent version store size', meaning: 'Space this database\'s persistent version store takes.' },
  'memBrokers.bytes': { name: 'Memory a memory broker allocated', meaning: 'Memory SQL Server\'s memory broker of this kind has allocated, all resource pools together.' },
  'clockHands.removed': { name: 'Cache entries thrown out', meaning: 'Entries thrown out of this cache since the reading before.' },
  'clockHands.rounds': { name: 'Cache clock hand sweeps', meaning: 'Sweeps of this cache\'s clock hands since the reading before.' }
};

/** Per-database file lines: "fileStats.db12.readLatencyMs". */
const DB_FIELD: Record<string, Entry> = {
  readLatencyMs: { name: 'Time per read (file stalls)', meaning: 'The average time one read from this database took in this interval. The database is shown by its number.' },
  writeLatencyMs: { name: 'Time per write (file stalls)', meaning: 'The average time one write to this database took in this interval. The database is shown by its number.' }
};

export interface SqlDmvName { name: string; where: string; meaning: string }

/** The name, the thing it is about and the meaning of a sqlDmv key, or null when the key is not one of this view's shapes. */
export function sqlDmvLine(key: string): SqlDmvName | null {
  const p = key.split('.');
  if (p[0] !== SQL_DMV_GROUP || p.length < 3) return null;
  const kind = p[1];
  const field = p[p.length - 1];
  if (p.length === 3) {
    const e = own(PLAIN, kind + '.' + field);
    return e ? { name: e.name, where: '', meaning: e.meaning } : null;
  }
  if (p.length === 4 && kind === 'fileStats') {
    const m = /^db(\d+)$/.exec(p[2]);
    const e = own(DB_FIELD, field);
    return m && e ? { name: e.name, where: 'database ' + m[1], meaning: e.meaning } : null;
  }
  if (p.length === 4 && kind === 'locksByDb' && field === 'count') {
    const m = /^db(\d+)$/.exec(p[2]);
    return m ? { name: 'Locks in a database', where: 'database ' + m[1], meaning: 'How many locks existed in this database at that moment. The database is shown by its number. Only the busiest databases are drawn.' } : null;
  }
  if (p.length === 4) {
    const e = own(NAMED, kind + '.' + field);
    if (!e) return null;
    if (kind === 'semaphores') {
      const m = /^pool(\d+)sem(\d+)$/.exec(p[2]);
      return m ? { name: e.name, where: 'pool ' + m[1] + ', semaphore ' + m[2], meaning: e.meaning } : null;
    }
    if (kind === 'blockingByHead') {
      const m = /^s?(\d+)$/.exec(p[2]);
      return { name: e.name, where: m ? 'session ' + m[1] : p[2], meaning: e.meaning };
    }
    const db = /^db(\d+)$/.exec(p[2]);
    const num = /^([en])(\d+)$/.exec(p[2]);
    const where = db ? 'database ' + db[1] : num ? (num[1] === 'e' ? 'error ' : 'node ') + num[2]
      : kind === 'memBrokers' ? 'memory broker ' + p[2].replace(/_/g, ' ') : p[2];
    return { name: e.name, where, meaning: e.meaning };
  }
  return null;
}

/** What went wrong with the SQL part of an answer, in plain words, or null when nothing needs saying. */
export interface SeriesSql extends SqlTop {
  files: number; samples: number; missing: number; dropped: number; corrupt: number; torn: number; truncated: number;
  locked?: boolean; unsupported?: boolean; limited?: boolean; newer?: boolean; failed?: boolean;
  /** The five SQL Server cards and the drawing of the processor card (BL-1330). Absent from an older server and where SQL Server is not recorded. */
  checks?: SqlCard[]; cpuPoints?: SqlCpuPoint[];
}

export function sqlNote(s: SeriesSql | undefined): string | null {
  if (!s) return null;
  if (s.locked) return 'the folder is locked to administrators, so this PC cannot read it. Open this Blackbox by its address (the http:// address of the recorder) to see them';
  if (s.newer) return 'written by a newer version than this Unravis understands. Update Unravis to read them';
  if (s.unsupported) return 'this way of reaching the Blackbox cannot read them. Open it by its address instead';
  if (s.limited) return 'the range holds more than one read can take in, so the start of it is missing. Pick a shorter range';
  if (s.failed) return 'the read stopped before it was done, so some points are missing. Try again, or pick a shorter range';
  if (s.dropped > 0 && s.files === 0) return 'could not be read from the Blackbox. Try again';
  if (s.dropped > 0) return 'part of the range could not be read, so some points are missing';
  if (s.corrupt > 0 || s.torn > 1) return 'some lines in the recording were damaged and were left out';
  if (s.truncated > 0) return s.truncated === 1 ? 'one reading was cut at the service\'s row limit, so its totals are low' : s.truncated + ' readings were cut at the service\'s row limit, so their totals are low';
  return null;
}
