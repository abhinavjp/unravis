/**
 * The Blackbox charts view, with no DOM: the shape check for POST /api/blackbox/{id}/series, plain names and units for every
 * measurement the recorder writes, value formats, gap breaks, per-line figures and the window presets. The recorder reads the
 * same Windows counters as Perfmon (PDH), so these charts show the same numbers Perfmon would, downsampled by the server.
 * A value that was not read is absent in the answer and stays absent here: a line breaks, it never drops to 0.
 */
import { readSqlTop } from './blackboxSqlTop';
import { SERIES_BODY_CAP } from './binaryBody';
import { readCpuPoints, readSqlCards } from './blackboxSqlChecks';
import { SQL_DMV_GROUP, sqlDmvLine, type SeriesSql } from './blackboxSqlNames';
import { readServiceChanges, readServiceNotes, serviceLabel, type ServiceChangeEntry, type ServiceNotesEntry } from './blackboxServices';

export type SeriesUnit = 'pct' | 'bytes' | 'bytesPerSec' | 'ms' | 'sec' | 'perSec' | 'count';
/** [bucket start in ms, average, lowest, highest, first?, last?]. */
export type SeriesPoint = [number, number, number, number, number?, number?]

export interface SeriesLine { key: string; group: string; label: string; unit: string; points: SeriesPoint[] }
/** partial: samples whose reading covered only part of what it sums (some network adapters, for example). Absent from an older server. */
export interface SeriesGroupCover { group: string; read: number; missing: number; slow: number; busy: number; partial?: number; unread?: string[] }
/** A selected app pool or service with no figures in part of the window: the recorder's fixed word and in how many samples. */
export interface SeriesTargetState { kind: string; name: string; state: string; samples: number }
export interface SeriesProc { name: string; peakCpuPct: number; cpu: SeriesPoint[]; workingSet: SeriesPoint[]; privateBytes: SeriesPoint[] }
export interface SeriesGap { from: string; to: string; seconds: number; cause: string }
export interface SeriesMarker { t: string; kind: string; detail?: string }
export interface SeriesEventId { channel: number; eventId: number; level: number; count: number }
/**
 * One Windows event row split by its source (BL-1141). provider is the recorder's fixed code: absent on a recording made before
 * the source was kept, 254 an unlisted source, 255 a source that could not be read. The words (providerName, providerPlain,
 * providerLabel, meaning) come from the server's fixed table, never from the recorded PC.
 */
export interface SeriesEventProvider extends SeriesEventId {
  provider?: number; providerName?: string; providerPlain?: string; providerLabel?: string; meaning?: string; firstAt?: string; lastAt?: string;
}
const text = (v: unknown): string | undefined => typeof v === 'string' && v ? v : undefined;
/** Keeps only the known fields of an event row, each in its own type, so nothing else from the answer reaches the table. */
function eventProvider(e: SeriesEventId): SeriesEventProvider {
  const r = e as unknown as Record<string, unknown>;
  const stamp = (v: unknown) => typeof v === 'string' && Number.isFinite(Date.parse(v)) ? v : undefined;
  return {
    channel: e.channel, eventId: e.eventId, level: e.level, count: e.count,
    provider: typeof r.provider === 'number' && Number.isFinite(r.provider) && r.provider > 0 ? r.provider : undefined,
    providerName: text(r.providerName), providerPlain: text(r.providerPlain), providerLabel: text(r.providerLabel), meaning: text(r.meaning),
    firstAt: stamp(r.firstAt), lastAt: stamp(r.lastAt)
  };
}
export interface SeriesDump { name: string; size: number; mtime: string; target?: string }
export interface SeriesAnswer {
  start: string; end: string; bucketSeconds: number; intervalSeconds: number; samples: number; first?: string; last?: string;
  targetStates?: SeriesTargetState[];
  /** From when this answer read everything saved, the oldest saved reading, and the days-to-keep setting (absent when the source does not say, or from an older server). */
  coveredFrom?: string; oldestSaved?: string; keepDays?: number;
  /** The data types the newest reading says do not apply on this server (BL-1173), such as "services" where none of the watched Windows services is installed. Absent from an older server. */
  notHere?: string[];
  lines: SeriesLine[]; groups: SeriesGroupCover[]; processes: SeriesProc[]; eventIds: SeriesEventId[]; dumps: SeriesDump[];
  /** The event rows split by source, with their words and times. Absent from an older server: the table then reads eventIds. */
  eventProviders?: SeriesEventProvider[];
  gaps: SeriesGap[];
  /** Runs of samples whose reading of the PC itself (CPU, memory, disk, network) was slow: those lines break across them, the other lines carry on. Absent from an older server. */
  hostBreaks?: SeriesGap[];
  markers: SeriesMarker[]; truncated?: boolean; state?: { state: string; label: string; detail: string; tone: string };
  read: { files: number; samples: number; torn: number; dropped: string[] | null; missing: string[] | null };
  /** What the SQL service's part of the answer rests on. Absent from an older server. */
  sql?: SeriesSql;
  /** The changes of the watched Windows services, oldest first, at most 100 (BL-1008), and whether more were seen. Absent when none. */
  serviceChanges?: ServiceChangeEntry[]; serviceChangesTruncated?: boolean;
  /** The watched names the newest services reading says were not found, or left out by the 16-row cap. Absent when both are empty. */
  serviceNotes?: ServiceNotesEntry;
}
export interface SeriesRequest { start: string; end: string; points?: number; width?: number; shape?: 'm4'; /** Also the five SQL Server cards (sql.checks). */ sqlChecks?: boolean; /** The per-minute summaries on a window over 2 hours, and only the stored ones (blackboxSummaryFirst.ts). */ resolution?: 'auto'; storedOnly?: boolean; /** Also the slow Redis command, latency spike and MongoDB operation lists (blackboxRows.ts). */ rows?: boolean }

/** An own property of a plain lookup table, never one inherited from Object (recorded text can say "constructor"). */
export const own = <T>(rec: Record<string, T>, key: unknown): T | undefined => (typeof key === 'string' && Object.prototype.hasOwnProperty.call(rec, key) ? rec[key] : undefined);
const isObj = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const isArr = Array.isArray;
const isPoint = (p: unknown): p is SeriesPoint => isArr(p) && (p.length === 4 || p.length === 6) && p.every((x) => typeof x === 'number' && Number.isFinite(x));
const points = (v: unknown): SeriesPoint[] | null => (isArr(v) && v.every(isPoint) ? (v as SeriesPoint[]) : null);

const num = (v: unknown): number => (typeof v === 'number' && Number.isFinite(v) ? v : 0);
/** The SQL part of an answer when it is an object (every count read as a number, never a guess), else undefined. */
function readSql(v: unknown): SeriesSql | undefined {
  if (!isObj(v)) return undefined;
  const checks = readSqlCards(v.checks), cpuPoints = readCpuPoints(v.cpuPoints);
  return {
    files: num(v.files), samples: num(v.samples), missing: num(v.missing), dropped: num(v.dropped), corrupt: num(v.corrupt), torn: num(v.torn), truncated: num(v.truncated),
    locked: v.locked === true, unsupported: v.unsupported === true, limited: v.limited === true, newer: v.newer === true, failed: v.failed === true,
    ...(checks ? { checks } : {}), ...(cpuPoints ? { cpuPoints } : {}), ...readSqlTop(v)
  };
}

/** The answer when it has the documented shape, else null (the view then says the answer could not be read, never draws a blank chart). */
const isGap = (g: unknown): g is SeriesGap => isObj(g) && typeof g.from === 'string' && typeof g.to === 'string' && typeof g.seconds === 'number';

export function readSeriesAnswer(v: unknown): SeriesAnswer | null {
  if (!isObj(v)) return null;
  if (typeof v.start !== 'string' || typeof v.end !== 'string' || typeof v.bucketSeconds !== 'number' || typeof v.samples !== 'number') return null;
  if (!isArr(v.lines) || !isArr(v.groups) || !isArr(v.gaps)) return null;
  for (const l of v.lines) {
    if (!isObj(l) || typeof l.key !== 'string' || typeof l.unit !== 'string' || !points(l.points)) return null;
  }
  for (const p of (isArr(v.processes) ? v.processes : [])) {
    if (!isObj(p) || typeof p.name !== 'string' || !points(p.cpu) || !points(p.workingSet) || !points(p.privateBytes)) return null;
  }
  const read = isObj(v.read) ? v.read : {};
  return {
    start: v.start, end: v.end, bucketSeconds: v.bucketSeconds, intervalSeconds: typeof v.intervalSeconds === 'number' ? v.intervalSeconds : 0,
    samples: v.samples, first: typeof v.first === 'string' ? v.first : undefined, last: typeof v.last === 'string' ? v.last : undefined,
    coveredFrom: typeof v.coveredFrom === 'string' ? v.coveredFrom : undefined, oldestSaved: typeof v.oldestSaved === 'string' ? v.oldestSaved : undefined,
    keepDays: typeof v.keepDays === 'number' && v.keepDays > 0 ? v.keepDays : undefined,
    ...(isArr(v.notHere) && v.notHere.length ? { notHere: v.notHere.filter((k): k is string => typeof k === 'string') } : {}),
    lines: v.lines as SeriesLine[], groups: v.groups as SeriesGroupCover[], processes: (isArr(v.processes) ? v.processes : []) as SeriesProc[],
    targetStates: (isArr(v.targetStates) ? v.targetStates : []).filter((t): t is SeriesTargetState => isObj(t) && [t.kind, t.name, t.state].every((s) => typeof s === 'string') && typeof t.samples === 'number'),
    eventIds: (isArr(v.eventIds) ? v.eventIds : []).filter((e): e is SeriesEventId => isObj(e) && [e.channel, e.eventId, e.level, e.count].every((n) => typeof n === 'number' && Number.isFinite(n))),
    eventProviders: isArr(v.eventProviders) ? v.eventProviders.filter((e): e is SeriesEventId => isObj(e) && [e.channel, e.eventId, e.level, e.count].every((n) => typeof n === 'number' && Number.isFinite(n))).map(eventProvider) : undefined,
    dumps: (isArr(v.dumps) ? v.dumps : []).filter((d): d is SeriesDump => isObj(d) && typeof d.name === 'string' && typeof d.mtime === 'string' && typeof d.size === 'number'),
    state: isObj(v.state) && typeof v.state.label === 'string' ? { state: typeof v.state.state === 'string' ? v.state.state : '', label: v.state.label, detail: typeof v.state.detail === 'string' ? v.state.detail : '', tone: typeof v.state.tone === 'string' ? v.state.tone : '' } : undefined,
    gaps: (v.gaps as unknown[]).filter(isGap),
    hostBreaks: (isArr(v.hostBreaks) ? v.hostBreaks : []).filter(isGap),
    markers: (isArr(v.markers) ? v.markers : []).filter((m): m is SeriesMarker => isObj(m) && typeof m.t === 'string' && typeof m.kind === 'string'), truncated: v.truncated === true,
    sql: readSql(v.sql),
    ...(readServiceChanges(v.serviceChanges)?.length ? { serviceChanges: readServiceChanges(v.serviceChanges), serviceChangesTruncated: v.serviceChangesTruncated === true } : {}),
    ...(readServiceNotes(v.serviceNotes) ? { serviceNotes: readServiceNotes(v.serviceNotes) } : {}),
    read: {
      files: typeof read.files === 'number' ? read.files : 0, samples: typeof read.samples === 'number' ? read.samples : 0,
      torn: typeof read.torn === 'number' ? read.torn : 0,
      dropped: isArr(read.dropped) ? (read.dropped as string[]) : null, missing: isArr(read.missing) ? (read.missing as string[]) : null
    }
  };
}

export const SERIES_BINARY_TYPE = 'application/vnd.unravis.series+f64';
const SERIES_BINARY_HEAD_CAP = 1 << 20;
const SERIES_BINARY_BODY_CAP = SERIES_BODY_CAP;
const SERIES_BINARY_CELL = 48;
/** The frame starts with these four bytes and a u16 version, so a layout this reader does not know is refused, never misread. */
const SERIES_BINARY_MAGIC = 'UBB1';
const SERIES_BINARY_VERSION = 1;
const SERIES_BINARY_PREFIX = 10;
const whole = (v: unknown): v is number => typeof v === 'number' && Number.isSafeInteger(v) && v >= 0;

/** Decode the opt-in Blackbox M4 frame: magic "UBB1", u16 version, u32 header length, JSON point counts, then six little-endian doubles per point. */
export function readSeriesBinary(buffer: ArrayBuffer): SeriesAnswer | null {
  if (buffer.byteLength < SERIES_BINARY_PREFIX || buffer.byteLength > SERIES_BINARY_BODY_CAP) return null;
  const view = new DataView(buffer);
  for (let i = 0; i < SERIES_BINARY_MAGIC.length; i++) if (view.getUint8(i) !== SERIES_BINARY_MAGIC.charCodeAt(i)) return null;
  if (view.getUint16(4, true) !== SERIES_BINARY_VERSION) return null;
  const headBytes = view.getUint32(6, true);
  if (headBytes < 2 || headBytes > SERIES_BINARY_HEAD_CAP || SERIES_BINARY_PREFIX + headBytes > buffer.byteLength) return null;
  let header: unknown;
  try {
    header = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(new Uint8Array(buffer, SERIES_BINARY_PREFIX, headBytes)));
  } catch { return null; }
  if (!isObj(header) || !Array.isArray(header.lines)) return null;
  const payload = new DataView(buffer, SERIES_BINARY_PREFIX + headBytes);
  let at = 0;
  const readPoints = (ref: unknown): SeriesPoint[] | null => {
    if (!isObj(ref) || !whole(ref.n) || ref.n > (payload.byteLength - at) / SERIES_BINARY_CELL) return null;
    const out: SeriesPoint[] = [];
    for (let i = 0; i < ref.n; i++) {
      const values = Array.from({ length: 6 }, (_, column) => payload.getFloat64(at + column * 8, true));
      if (!values.every((value) => Number.isFinite(value))) return null;
      out.push(values as SeriesPoint);
      at += SERIES_BINARY_CELL;
    }
    return out;
  };
  const lines = header.lines.map((line) => {
    if (!isObj(line)) return null;
    const points = readPoints(line.points);
    return points && { ...line, points };
  });
  if (lines.some((line) => line === null)) return null;
  const processes = (Array.isArray(header.processes) ? header.processes : []).map((proc) => {
    if (!isObj(proc)) return null;
    const cpu = readPoints(proc.cpu), workingSet = readPoints(proc.workingSet), privateBytes = readPoints(proc.privateBytes);
    return cpu && workingSet && privateBytes && { ...proc, cpu, workingSet, privateBytes };
  });
  if (processes.some((proc) => proc === null) || at !== payload.byteLength) return null;
  return readSeriesAnswer({ ...header, lines, processes });
}

/* ------------------------------------------------------------------ chart width */

/** A chart's width is read in steps this many pixels wide, so a small change (a scrollbar, a panel nudge) does not read the data again. */
export const WIDTH_STEP = 64;
/** A shrink must pass the step's own edge by this many pixels before it counts, so a width sitting on an edge cannot flip back and forth. */
const WIDTH_SHRINK_SLACK = 24;

/**
 * The width a chart asks the server to cut for. A width that is not a real measure yet (0, NaN, negative) keeps the one in hand (0 means
 * "not measured, do not read yet"). A wider chart rounds up to the next step at once; a narrower one counts only when it is clearly
 * under the current step.
 */
export function settleWidth(current: number, measured: number): number {
  if (!Number.isFinite(measured) || measured <= 0) return current;
  const next = Math.ceil(measured / WIDTH_STEP) * WIDTH_STEP;
  if (current <= 0 || next > current) return next;
  return measured <= current - WIDTH_STEP - WIDTH_SHRINK_SLACK ? next : current;
}

/* ------------------------------------------------------------------ names */

/** The group titles, in the order the picker lists them. "host" is the machine-wide base set every sample carries. */
export const GROUP_TITLES: Record<string, string> = {
  host: 'Machine', diskCpu: 'Disks and processor detail', memPressure: 'Memory pressure', vm: 'Virtual machine', tcp: 'Network (TCP)',
  http: 'HTTP.sys request queues', iis: 'IIS worker processes', aspnet: 'ASP.NET', clr: '.NET runtime', proc10: 'Watched programs',
  procIO: 'Watched programs: disk and memory', sqlHost: 'SQL Server', sqlDmv: 'SQL Server: deeper checks', events: 'Windows events',
  redis: 'Redis', mongo: 'MongoDB', mongoOps: 'MongoDB: slow work', services: 'Windows services', httpErr: 'HTTP.sys error log', redisLog: 'Redis log', mongoLog: 'MongoDB log', saltLog: 'Salt minion log', iisSites: 'IIS sites', netCore: '.NET Core runtime', volumes: 'Drive free space', facts: 'Server details (counts)', iisLog: 'IIS request logs', extraCounters: 'Extra Windows readings', dumps: 'Crash dump files'
};
export const GROUP_ORDER = Object.keys(GROUP_TITLES);

/**
 * Plain names by the measurement's own field (the last part of the key). Where the field is a Perfmon counter, the counter's
 * Perfmon name is in brackets so the owner can find the same line in Perfmon.
 */
const FIELD_NAMES: Record<string, string> = {
  cpu: 'Processor busy (% Processor Time)', memAvail: 'Memory available (Available Bytes)', memCommit: 'Memory committed (Committed Bytes)',
  diskQueue: 'Disk queue (Current Disk Queue Length)', diskMs: 'Disk time per transfer (Avg. Disk sec/Transfer)',
  diskFreePct: 'Free space on the recordings drive', netInBps: 'Network data in (Bytes Received/sec)', netOutBps: 'Network data out (Bytes Sent/sec)',
  netInLinkPct: 'Network data in (percent of link speed)', netOutLinkPct: 'Network data out (percent of link speed)', // BL-821
  currentQueueSize: 'Requests waiting in queue (CurrentQueueSize)', maxQueueItemAge: 'Oldest waiting request (MaxQueueItemAge)',
  rejectedRequests: 'Requests turned away (RejectedRequests)', arrivalRate: 'Requests arriving (ArrivalRate)',
  applicationQueueRequests: 'Requests waiting in app queues (Requests In Application Queue; 0 is normal in Integrated mode)',
  blockedAsyncIORequests: 'Requests held by bandwidth limits (Current Blocked Async I/O Requests)',
  blockedAsyncIORequestsPerSec: 'Requests newly held by bandwidth limits (Total Blocked Async I/O Requests)',
  activeRequests: 'Requests running (Active Requests)', activeThreads: 'Threads busy (Active Threads Count)', pingLatencyMs: 'Health ping time (Health Ping Reply Latency)',
  readMs: 'Read time (Avg. Disk sec/Read)', writeMs: 'Write time (Avg. Disk sec/Write)', readsPerSec: 'Reads (Disk Reads/sec)',
  writesPerSec: 'Writes (Disk Writes/sec)', splitIOPerSec: 'Split reads and writes (Split IO/Sec)', queueLength: 'Processor queue (Processor Queue Length)',
  privilegedPct: 'Windows itself (% Privileged Time)', dpcPct: 'Driver work (% DPC Time)', interruptPct: 'Hardware interrupts (% Interrupt Time)',
  utilityPct: 'Processor utility (% Processor Utility)', contextSwitchesPerSec: 'Context switches (Context Switches/sec)',
  batchRequestsPerSec: 'Batches (Batch Requests/sec)', userConnections: 'Connections (User Connections)', lockWaitsPerSec: 'Lock waits (Lock Waits/sec)',
  processesBlocked: 'Blocked sessions (Processes blocked)', memoryGrantsPending: 'Waiting for query memory (Memory Grants Pending)',
  pageLifeExpectancy: 'Page life expectancy', freeListStallsPerSec: 'Free list stalls (Free list stalls/sec)',
  compilationsPerSec: 'Compilations (SQL Compilations/sec)', reCompilationsPerSec: 'Recompilations (SQL Re-Compilations/sec)',
  deadlocksPerSec: 'Deadlocks (Number of Deadlocks/sec)', lockWaitTimeMs: 'Lock wait time (Lock Wait Time (ms))',
  logFlushWaitTimeMs: 'Log flush wait time (Log Flush Wait Time)', forwardedRecordsPerSec: 'Forwarded records (Forwarded Records/sec)',
  gen0Bytes: 'Gen 0 heap size', gen1Bytes: 'Gen 1 heap size', gen2Bytes: 'Gen 2 heap size', lohBytes: 'Large object heap size',
  pctTimeInGC: 'Time in garbage collection (% Time in GC)', allocBytesPerSec: 'Memory allocated (Allocated Bytes/sec)',
  contentionPerSec: 'Lock contention (Contention Rate / sec)', threads: 'Threads', exceptionsPerSec: 'Exceptions thrown (# of Exceps Thrown / sec)',
  cpuPct: 'Processor busy', workingSet: 'Memory in use (Working Set)', privateBytes: 'Private memory (Private Bytes)',
  ioReadBytesPerSec: 'Disk read (IO Read Bytes/sec)', ioWriteBytesPerSec: 'Disk write (IO Write Bytes/sec)', pageFileBytes: 'Page file use (Page File Bytes)',
  virtualBytes: 'Virtual memory (Virtual Bytes)', elapsedSec: 'Time since start',
  retransmitsPerSec: 'Retransmits (Segments Retransmitted/sec)', resetsPerSec: 'Resets (Connections Reset)', outboundQueue: 'Network send queue (Output Queue Length)',
  connFailuresPerSec: 'Failed connections (Connection Failures)',
  discardedPerSec: 'Packets dropped (Packets Received Discarded)', outErrorsPerSec: 'Send errors (Packets Outbound Errors)',
  requestsQueued: 'Requests queued (Requests Queued)', requestsCurrent: 'Requests now (Requests Current)', requestsRejected: 'Requests rejected (Requests Rejected)',
  requestWaitTimeMs: 'Request wait time (Request Wait Time)', applicationRestarts: 'App restarts (Application Restarts)',
  hardFaultsPerSec: 'Pages read from disk (Pages Input/sec)', poolPagedBytes: 'Kernel paged pool (Pool Paged Bytes)',
  poolNonPagedBytes: 'Kernel non-paged pool (Pool Nonpaged Bytes)', pageFileUsagePct: 'Page file used (% Usage)', pagesPerSec: 'Paging (Pages/sec)',
  pageFaultsPerSec: 'Page faults (Page Faults/sec)', standbyBytes: 'Standby memory (Standby Cache Bytes)', modifiedBytes: 'Modified memory (Modified Page List Bytes)',
  freeBytes: 'Free memory (Free & Zero Page List Bytes)', stealPct: 'Time taken by the host (steal)', balloonBytes: 'Memory taken back by the host (balloon)',
  requestsPerSec: 'Requests', currentConnections: 'Connections open', receivedBytesPerSec: 'Data received', sentBytesPerSec: 'Data sent',
  notFoundPerSec: 'Not found errors', siteUptimeSec: 'Site running time', gcHeapBytes: 'Managed heap size', threadQueueLength: 'Thread pool queue', requestsFailedTotal: 'Failed requests',
  lost: 'Events not read in time', unreadable: 'Events that could not be read',
  maxCorePct: 'Busiest core: processor time', maxCoreDpcPct: 'Busiest core: deferred calls time', maxCoreInterruptPct: 'Busiest core: interrupt time',
  offsetUs: 'Clock offset from the time source', roundtripUs: 'Time source round trip', freqAdjustPpb: 'Clock speed correction',
  memCommitLimit: 'Memory commit limit', memCommitPct: 'Memory committed, share of the limit', sysHandles: 'Open handles (all programs)',
  sysProcesses: 'Processes running', sysThreads: 'Threads (all programs)', procsMore: 'Programs not listed', procStarts: 'Programs started',
  procExits: 'Programs stopped', procStartNamesMore: 'Started programs not named', perfPct: 'Processor speed (% Processor Performance)',
  handles: 'Open handles', pageFileUsagePeakPct: 'Page file used, highest (% Usage Peak)', mbps: 'Network link speed (megabits per second)',
  dotNetRelease: '.NET Framework release number', pendingReboot: 'Restart waiting (1 yes, 0 no)', lazyWritesPerSec: 'Lazy writes (Lazy writes/sec)',
  attentionsPerSec: 'Cancelled requests (Attention rate)', loginsPerSec: 'Logins (Logins/sec)', logoutsPerSec: 'Logouts (Logouts/sec)',
  planCachePages: 'Plan cache pages', logUsedBytes: 'Transaction log used', logSizeBytes: 'Transaction log size', versionStoreBytes: 'Version store size',
  tempdbFreeBytes: 'Free space in tempdb', targetServerMemoryBytes: 'SQL Server memory target', totalServerMemoryBytes: 'SQL Server memory in use'
};
const EVENT_LEVELS: Record<string, string> = { '1': 'Critical', '2': 'Error', '3': 'Warning', '4': 'Information' };
/** The recorded sets of a server: each line is how many entries the set holds. */
const FACT_SETS: Record<string, string> = {
  dns: 'DNS settings', scheduledTasks: 'Scheduled tasks', firewall: 'Firewall rules', iisBindings: 'IIS addresses', iisPools: 'IIS app pools'
};
/** Plain names for the Redis and MongoDB groups only, so a field like "state" or "ops" is not renamed in other groups. */
const SERVICE_FIELD_NAMES: Record<string, string> = {
  // MongoDB (mongo.status, mongo.cache, mongo.repl, mongoOps)
  uptimeSec: 'MongoDB running time', connCurrent: 'MongoDB connections used', connAvailable: 'MongoDB connections free',
  memResidentBytes: 'MongoDB memory in use', memVirtualBytes: 'MongoDB virtual memory',
  netInBytesPerSec: 'MongoDB network received', netOutBytesPerSec: 'MongoDB network sent',
  queryPerSec: 'MongoDB reads', insertPerSec: 'MongoDB inserts', updatePerSec: 'MongoDB updates', deletePerSec: 'MongoDB deletes',
  getmorePerSec: 'MongoDB cursor reads', commandPerSec: 'MongoDB commands', pageFaultsPerSec: 'MongoDB page faults',
  queueReaders: 'Reads waiting', queueWriters: 'Writes waiting', activeReaders: 'Reads running', activeWriters: 'Writes running',
  asserts: 'MongoDB asserts',
  readLatencyMs: 'MongoDB read time', writeLatencyMs: 'MongoDB write time', commandLatencyMs: 'MongoDB command time',
  cacheBytes: 'MongoDB cache in use', cacheDirtyBytes: 'MongoDB cache not yet saved', cacheMaxBytes: 'MongoDB cache size',
  cacheUsedPct: 'MongoDB cache full', cacheDirtyPct: 'MongoDB cache not yet saved (share)',
  ticketsReadOut: 'Read slots in use', ticketsReadAvail: 'Read slots free', ticketsWriteOut: 'Write slots in use', ticketsWriteAvail: 'Write slots free',
  myState: 'Replica role', state: 'Replica member state', electionCount: 'Replica elections', health: 'Replica member health', lagSec: 'Replica lag', pingMs: 'Replica ping time',
  serverStatusMs: 'MongoDB answer time', ops: 'Operations running now', longestMs: 'Longest operation', profileLevel: 'Slow-work log level',
  slowCount: 'Slow operations', slowMaxMs: 'Slowest operation',
  // Redis (redis.numbers)
  uptime_in_seconds: 'Redis running time', connected_clients: 'Redis clients connected', blocked_clients: 'Redis clients waiting', maxclients: 'Redis client limit',
  used_memory: 'Redis memory used', used_memory_rss: 'Redis memory held by Windows', used_memory_peak: 'Redis memory peak', maxmemory: 'Redis memory limit',
  mem_fragmentation_ratio: 'Redis memory waste ratio', total_connections_received: 'Redis connections accepted',
  total_commands_processed: 'Redis commands run', instantaneous_ops_per_sec: 'Redis commands per second',
  total_net_input_bytes: 'Redis network received', total_net_output_bytes: 'Redis network sent', rejected_connections: 'Redis connections turned away',
  expired_keys: 'Redis keys expired', evicted_keys: 'Redis keys removed for space', keyspace_hits: 'Redis lookups found', keyspace_misses: 'Redis lookups missed',
  latest_fork_usec: 'Redis last fork time', rdb_changes_since_last_save: 'Redis changes not yet saved', rdb_bgsave_in_progress: 'Redis save running',
  aof_enabled: 'Redis write log on', aof_rewrite_in_progress: 'Redis log rewrite running', loading: 'Redis loading data',
  connected_slaves: 'Redis copies connected', master_link_down_since_seconds: 'Redis link down for', master_repl_offset: 'Redis copy position',
  used_cpu_sys: 'Redis processor (system)', used_cpu_user: 'Redis processor (user)',
  total_system_memory: 'Redis machine memory', used_memory_lua: 'Redis script memory', used_memory_dataset: 'Redis data memory',
  mem_not_counted_for_evict: 'Redis memory outside the limit', rdb_saves: 'Redis saves made', rdb_last_save_age_sec: 'Redis time since last save',
  rdb_last_bgsave_time_sec: 'Redis last save took', rdb_last_cow_size: 'Redis memory copied by last save',
  aof_current_size: 'Redis write log size', aof_base_size: 'Redis write log size after rewrite', aof_last_rewrite_time_sec: 'Redis last log rewrite took',
  aof_delayed_fsync: 'Redis delayed disk writes', total_error_replies: 'Redis errors returned', total_forks: 'Redis process copies made',
  sync_full: 'Redis full copy resyncs', sync_partial_err: 'Redis failed partial resyncs', cluster_enabled: 'Redis cluster mode on',
  cfg_maxmemory: 'Redis memory limit (setting)', cfg_maxclients: 'Redis client limit (setting)', cfg_timeout: 'Redis idle client timeout', cfg_tcp_keepalive: 'Redis keep-alive time',
  cfg_hz: 'Redis background task rate', cfg_databases: 'Redis databases', cfg_slowlog_log_slower_than: 'Redis slow command threshold', cfg_latency_monitor_threshold: 'Redis latency threshold',
  cfg_repl_backlog_size: 'Redis copy backlog size', cfg_appendonly: 'Redis write log setting on', cfg_stop_writes_on_bgsave_error: 'Redis stops writes when a save fails',
  cfg_save_rules: 'Redis save rules', cfg_save_shortest_sec: 'Redis shortest save rule', rdb_file_bytes: 'Redis snapshot file size', rdb_file_age_sec: 'Redis snapshot file age',
  aof_file_bytes: 'Redis write log files size', aof_file_age_sec: 'Redis write log files age', errors_other: 'Redis other errors', errors_ERR: 'Redis command errors',
  errors_OOM: 'Redis out of memory errors', errors_WRONGTYPE: 'Redis wrong type errors', cluster_state_ok: 'Redis cluster working', cluster_slots_assigned: 'Redis cluster slots assigned',
  errors_NOAUTH: 'Redis refusals: not signed in', errors_NOPERM: 'Redis refusals: no permission', errors_WRONGPASS: 'Redis refusals: wrong password', errors_BUSY: 'Redis refusals: busy running a script',
  errors_BUSYKEY: 'Redis errors: key already exists', errors_BUSYGROUP: 'Redis errors: stream group already exists', errors_NOGROUP: 'Redis errors: stream or group missing', errors_LOADING: 'Redis refusals: still loading data',
  errors_READONLY: 'Redis refusals: write sent to a read-only copy', errors_MASTERDOWN: 'Redis refusals: copy has lost its main server', errors_MISCONF: 'Redis refusals: settings or save problem', errors_NOREPLICAS: 'Redis refusals: too few copies for a write',
  errors_NOSCRIPT: 'Redis errors: script not found', errors_EXECABORT: 'Redis errors: transaction dropped', errors_CROSSSLOT: 'Redis errors: keys on different cluster slots', errors_MOVED: 'Redis redirects: slot moved to another node',
  errors_ASK: 'Redis redirects: slot is being moved', errors_CLUSTERDOWN: 'Redis refusals: cluster is down', errors_TRYAGAIN: 'Redis refusals: try again during a slot move', errors_UNBLOCKED: 'Redis errors: waiting command was released',
  errors_NOTBUSY: 'Redis errors: no script to stop',
  cluster_slots_ok: 'Redis cluster slots working', cluster_slots_pfail: 'Redis cluster slots doubtful', cluster_slots_fail: 'Redis cluster slots failed',
  cluster_known_nodes: 'Redis cluster nodes known', cluster_size: 'Redis cluster primaries', sentinel_masters: 'Sentinel watched servers',
  sentinel_masters_not_ok: 'Sentinel watched servers not ok', sentinel_replicas: 'Sentinel replicas', sentinel_sentinels: 'Sentinels watching', sentinel_tilt: 'Sentinel tilt mode'

};
const SERVICE_GROUPS = ['redis', 'mongo', 'mongoOps'];
const fieldName = (group: string, field: string): string | undefined =>
  (SERVICE_GROUPS.includes(group) ? own(SERVICE_FIELD_NAMES, field) : undefined) ?? own(FIELD_NAMES, field);

/** "diskCpu.C:.readMs" → { field: "readMs", where: "C:" }. "tcp.states.time-wait" → TCP state. */
function split(key: string): { group: string; where: string; field: string } {
  const parts = key.split('.');
  if (parts.length === 1) return { group: 'host', where: '', field: parts[0] };
  const group = parts[0];
  const field = parts[parts.length - 1];
  const where = parts.slice(1, -1).join('.');
  return { group, where, field };
}

/** Whose a line is, in plain words: a watched target ("svc:x", "pool:x"), an HTTP.sys queue Windows gave no name ("---1"), a disk ("0 C: D:"). */
function plainWhere(group: string, where: string): string {
  const target = /^(svc|pool):(.+)$/.exec(where);
  if (target) return (target[1] === 'svc' ? 'service ' : 'app pool ') + target[2];
  const unnamed = group === 'http' ? /^---(\d+)$/.exec(where) : null;
  if (unnamed) return 'unnamed queue ' + unnamed[1];
  const disk = group === 'diskCpu' ? /^(\d+)((?: [A-Za-z]:)*)$/.exec(where) : null;
  if (disk) return 'disk ' + disk[1] + (disk[2] ? ' (' + disk[2].trim() + ')' : '');
  return where;
}

/** The plain name of a measurement and, for a named thing (pool, instance, disk, program), whose it is. */
export function seriesName(key: string): { name: string; where: string; group: string } {
  const parts = split(key);
  const { group, field } = parts;
  const where = plainWhere(group, parts.where);
  if (group === SQL_DMV_GROUP) {
    const l = sqlDmvLine(key);
    if (l) return { name: l.name, where: l.where, group };
  }
  if (group === 'httpErr') {
    if (where === 'reasons') return { name: 'Requests refused or dropped by HTTP.sys', where: field, group };
    if (where === 'pools') return { name: 'HTTP.sys errors for an app pool', where: field, group };
    return { name: field === 'status503' ? 'HTTP.sys 503 answers' : field === 'lines' ? 'HTTP.sys errors logged' : field, where, group };
  }
  if (group === 'redisLog' || group === 'mongoLog') {
    const words = { lines: 'log lines', warnings: 'warnings', errors: 'errors', fatal: 'fatal errors', restarts: 'server starts', saveFailed: 'failed saves', outOfMemory: 'out of memory lines', slowDisk: 'slow disk lines', slowOperations: 'slow operations', elections: 'elections' };
    return { name: (group === 'redisLog' ? 'Redis ' : 'MongoDB ') + (own(words, field) ?? field), where, group };
  }
  if (group === 'saltLog') {
    const words = { lines: 'log lines', warnings: 'warnings', errors: 'errors', fatal: 'critical errors', restarts: 'minion starts', masterUnreachable: 'master not reached lines', authFailed: 'sign-in refused lines', jobFailed: 'failed job lines' };
    return { name: 'Salt minion ' + (own(words, field) ?? field), where, group };
  }
  if (group === 'services') {
    // The Windows services lane of What happened draws the state as words (blackboxServices.ts). A line picked here is drawn with
    // Windows' numbers, so its name sends the reader to the words.
    const name = field === 'state' ? "State (Windows' number; What happened shows the word)" : field === 'restarts' ? 'Times it came up again since the recorder started' : field;
    return { name, where: where ? serviceLabel(where) : where, group };
  }
  if (group === 'volumes') return { name: field === 'p' ? 'Free space (percent)' : field === 'f' ? 'Free space' : field, where: where ? 'drive ' + where : '', group };
  if (group === 'facts' && field === 'count') return { name: (own(FACT_SETS, where) ?? where) + ' (number of entries)', where: '', group };
  if (group === 'tcp' && where === 'states') return { name: 'Connections in state ' + field, where: '', group };
  if (group === 'events' && /^level\d$/.test(field)) return { name: (own(EVENT_LEVELS, field.slice(5)) ?? 'Level ' + field.slice(5)) + ' events', where: '', group };
  if (where === 'timeSync') return { name: fieldName(group, field) ?? field, where: '', group };
  if (group === 'diskCpu' && where === 'cpu') return { name: fieldName(group, field) ?? field, where: '', group };
  return { name: fieldName(group, field) ?? field, where, group };
}
/** Which of the labels at these places to print: left to right, one only when it is at least minGap from the last one printed. */
export function spreadLabels(places: number[], minGap: number): boolean[] {
  const show = places.map(() => false);
  let last = -Infinity;
  for (const i of places.map((_, k) => k).sort((a, b) => places[a] - places[b])) {
    if (places[i] - last >= minGap) { show[i] = true; last = places[i]; }
  }
  return show;
}

/**
 * Which labels on a chart to print, for the shaded stretches (start, end) and then the marks. A stretch is named only when its name
 * fits inside it (LABEL_PX), so the words never sit on a line beside it; names that would run into each other are thinned.
 */
export function chartLabels(areas: Array<[number, number]>, marks: number[], visibleMs: number, plotPx: number): boolean[] {
  const perPx = visibleMs / Math.max(1, plotPx);
  const fits = areas.map(([from, to]) => to - from >= LABEL_PX * perPx);
  const places = [...areas.map(([from, to]) => (from + to) / 2), ...marks];
  const wanted = places.map((_, i) => i).filter((i) => i >= areas.length || fits[i]);
  const spread = spreadLabels(wanted.map((i) => places[i]), Math.max(visibleMs * 0.1, 90 * perPx));
  const show = places.map(() => false);
  wanted.forEach((i, n) => { show[i] = spread[n]; });
  return show;
}
const LABEL_PX = 80;

export const seriesTitle = (key: string): string => {
  const n = seriesName(key);
  return n.where ? n.name + ': ' + n.where : n.name;
};

const TITLE_MAX = 120;
/** The server's own text for an IIS site line or IIS queue line (it names the site); null for every other line. */
export function siteLabel(line: SeriesLine): string | null {
  const label = line.label;
  if (typeof label !== 'string' || label === '' || label === line.key) return null;
  const iis = line.group === 'iisLog' || (line.key.startsWith('http.') && label.includes('(pool '));
  return iis ? label : null;
}
/** The title to show for a line: the server's label for IIS lines (cut to 120 characters), else the key-table title. */
export function lineTitle(line: SeriesLine): string {
  const l = siteLabel(line);
  if (l === null) return seriesTitle(line.key);
  return l.length > TITLE_MAX ? l.slice(0, TITLE_MAX - 1) + '…' : l;
}

/** The unit to draw: the server's (it sets the units of every field). An unknown one is a plain count. */
export function seriesUnit(_key: string, serverUnit: string): SeriesUnit {
  return (['pct', 'bytes', 'bytesPerSec', 'ms', 'sec', 'perSec', 'count'] as const).find((u) => u === serverUnit) ?? 'count';
}

export const UNIT_TITLES: Record<SeriesUnit, string> = {
  pct: 'Percent', bytes: 'Bytes', bytesPerSec: 'Bytes per second', ms: 'Milliseconds', sec: 'Seconds', perSec: 'Per second', count: 'Count'
};

/* ----------------------------------------------------------------- values */

const trim = (n: number, digits: number) => Number(n.toFixed(digits)).toLocaleString('en-US');
const scaled = (n: number, base: number, names: string[]) => {
  let i = 0;
  let v = Math.abs(n);
  while (v >= base && i < names.length - 1) { v /= base; i++; }
  const sign = n < 0 ? '-' : '';
  return sign + trim(v, v < 10 && i > 0 ? 2 : v < 100 && i > 0 ? 1 : i === 0 && v < 10 ? 2 : 0) + ' ' + names[i];
};
const plain = (v: number) => (Math.abs(v) >= 1000 ? trim(v, 0) : Math.abs(v) >= 10 ? trim(v, 1) : trim(v, 2));

/** One value as text, with its unit. */
export function formatValue(unit: SeriesUnit, v: number | null | undefined): string {
  if (v == null || !Number.isFinite(v)) return 'not read';
  switch (unit) {
    case 'pct': return plain(v) + ' %';
    case 'bytes': return scaled(v, 1024, ['B', 'KB', 'MB', 'GB', 'TB']);
    case 'bytesPerSec': return scaled(v, 1024, ['B/s', 'KB/s', 'MB/s', 'GB/s']);
    case 'ms': return Math.abs(v) >= 1000 ? trim(v / 1000, 2) + ' s' : plain(v) + ' ms';
    case 'sec': return Math.abs(v) >= 3600 ? trim(v / 3600, 1) + ' h' : Math.abs(v) >= 60 ? trim(v / 60, 1) + ' min' : plain(v) + ' s';
    case 'perSec': return plain(v) + ' /s';
    default: return plain(v);
  }
}

/**
 * A round top for a byte axis (BLACKBOX-15). Labels are in binary units (KB, MB, GB are 1024 apart), so the grid has to be
 * round in those units: a top of 2 GB split in four gives 512 MB, 1 GB, 1.5 GB, 2 GB, where the chart's own rounding in
 * plain decimal gave 954 MB, 1.86 GB, 2.79 GB. The top is the next power of two in the unit of the biggest value, so the
 * four steps are powers of two as well. Null when there is nothing to size.
 */
export function niceBinaryMax(value: number): number | null {
  if (!Number.isFinite(value) || value <= 0) return null;
  let unit = 1;
  while (value >= unit * 1024) unit *= 1024;
  return Math.pow(2, Math.ceil(Math.log2(value / unit))) * unit;
}

/** The biggest plotted value (the average of a bucket, which is what the line draws) among some lines, or null when none was read. */
export function biggestPlotted(lines: Array<{ points: SeriesPoint[] }>): number | null {
  let max = -Infinity;
  for (const l of lines) for (const p of l.points) if (Number.isFinite(p[1]) && p[1] > max) max = p[1];
  return Number.isFinite(max) ? max : null;
}

/** A short axis label (no long decimals). */
export function axisValue(unit: SeriesUnit, v: number): string {
  if (!Number.isFinite(v)) return '';
  if (unit === 'bytes' || unit === 'bytesPerSec' || unit === 'ms' || unit === 'sec') return formatValue(unit, v);
  const a = Math.abs(v);
  const s = a >= 1e9 ? trim(v / 1e9, 1) + 'G' : a >= 1e6 ? trim(v / 1e6, 1) + 'M' : a >= 1e4 ? trim(v / 1e3, 0) + 'k' : a >= 10 || a === 0 ? trim(v, 0) : trim(v, 2);
  return unit === 'pct' ? s + ' %' : unit === 'perSec' ? s + ' /s' : s;
}

/* ------------------------------------------------------------- lines */

/**
 * The points as chart data: [t, value], with a null where a real gap (one the server reports: a recorder stop, or a hole the
 * samples show at the recorder's own pace) falls between two points, so the line breaks only where the recorder had no reading.
 * Spacing alone is not used: the recorder slows down when the PC is busy, and that busy hour must still draw as a line.
 * On a log scale a value at or below 0 cannot be drawn; it becomes a break too and is counted.
 */
export function chartData(pts: SeriesPoint[], gaps: Array<{ fromMs: number; toMs: number }>, log: boolean, pick: 1 | 2 | 3 = 1): { data: Array<[number, number | null]>; hidden: number } {
  const out: Array<[number, number | null]> = [];
  let hidden = 0;
  let prev: number | null = null;
  for (const p of pts) {
    if (prev != null) {
      const a = prev;
      const g = gaps.find((x) => x.toMs > a && x.fromMs < p[0]);
      if (g) out.push([Math.max(a + 1, Math.min(p[0] - 1, Math.round((Math.max(a, g.fromMs) + Math.min(p[0], g.toMs)) / 2))), null]);
    }
    const v = p[pick];
    if (log && !(v > 0)) { hidden++; out.push([p[0], null]); } else out.push([p[0], v]);
    prev = p[0];
  }
  return { data: out, hidden };
}

/** The server's gaps as millisecond ranges, for chartData. A gap with a time that does not parse is left out. */
export function gapRanges(gaps: SeriesGap[]): Array<{ fromMs: number; toMs: number }> {
  return gaps.map((g) => ({ fromMs: Date.parse(g.from), toMs: Date.parse(g.to) })).filter((g) => Number.isFinite(g.fromMs) && Number.isFinite(g.toMs) && g.toMs > g.fromMs);
}

/**
 * Whether a line comes from the reading of the PC itself (CPU, memory, disk queue and time, network). Those lines are left empty when that reading
 * was slow, so they break there; counter-group lines (they have a dot in the key) and the recordings-drive free space do not.
 */
export const isHostLine = (key: string): boolean => !key.includes('.') && key !== 'diskFreePct';

/** The gaps that apply to one line: the recorder's own gaps, plus the slow-host runs for a host line. A slow host read is a gap, never a 0. */
export function gapsForLine(a: Pick<SeriesAnswer, 'gaps' | 'hostBreaks'>, key: string): Array<{ fromMs: number; toMs: number }> {
  return gapRanges(isHostLine(key) ? [...a.gaps, ...(a.hostBreaks ?? [])] : a.gaps);
}

/** Last, average, lowest and highest over the shown points (Perfmon's bar under the chart). The average weighs every bucket the same. */
export function lineFigures(pts: SeriesPoint[], fromMs = -Infinity, toMs = Infinity): { last: number | null; avg: number | null; min: number | null; max: number | null; maxAt: number | null; n: number } {
  let sum = 0, n = 0, min = Infinity, max = -Infinity, last: number | null = null, maxAt: number | null = null;
  for (const p of pts) {
    if (p[0] < fromMs || p[0] > toMs) continue;
    sum += p[1]; n++;
    min = Math.min(min, p[2]);
    if (p[3] > max) { max = p[3]; maxAt = p[0]; }
    last = p[1];
  }
  return n ? { last, avg: sum / n, min, max, maxAt, n } : { last: null, avg: null, min: null, max: null, maxAt: null, n: 0 };
}

/** The lines the view starts with: the four Perfmon starts with for a slow server, in this order, when they were recorded. */
export const DEFAULT_KEYS = ['cpu', 'memAvail', 'diskMs', 'diskQueue'];
export function defaultSelection(lines: Pick<SeriesLine, 'key'>[]): string[] {
  const have = new Set(lines.map((l) => l.key));
  const picked = DEFAULT_KEYS.filter((k) => have.has(k));
  return picked.length ? picked : lines.slice(0, 1).map((l) => l.key);
}

/** The lines grouped for the picker, in GROUP_ORDER, each group sorted by its plain title. */
export function pickerGroups(lines: SeriesLine[]): Array<{ group: string; title: string; lines: SeriesLine[] }> {
  const by = new Map<string, SeriesLine[]>();
  for (const l of lines) {
    const g = l.group || 'host';
    if (!by.has(g)) by.set(g, []);
    by.get(g)!.push(l);
  }
  const order = [...GROUP_ORDER, ...[...by.keys()].filter((g) => !GROUP_ORDER.includes(g)).sort()];
  return order.filter((g) => by.has(g)).map((g) => ({
    group: g, title: own(GROUP_TITLES, g) ?? g,
    lines: by.get(g)!.slice().sort((a, b) => lineTitle(a).localeCompare(lineTitle(b)))
  }));
}

/**
 * The units of the picked lines, in first-picked order: one chart strip per unit, so no two scales share an axis. A line that `apart`
 * names never shares a strip with the others, whatever its unit (the web times of Find the cause beside the disk times).
 */
export function unitStrips(keys: string[], lines: SeriesLine[], apart: (l: SeriesLine) => boolean = () => false): Array<{ unit: SeriesUnit; keys: string[]; apart?: true }> {
  const byKey = new Map(lines.map((l) => [l.key, l]));
  const strips: Array<{ unit: SeriesUnit; keys: string[]; apart?: true }> = [];
  for (const k of keys) {
    const l = byKey.get(k);
    if (!l) continue;
    const u = seriesUnit(l.key, l.unit);
    const own = apart(l);
    let s = strips.find((x) => x.unit === u && !!x.apart === own);
    if (!s) { s = own ? { unit: u, keys: [], apart: true } : { unit: u, keys: [] }; strips.push(s); }
    s.keys.push(k);
  }
  return strips;
}

/** A group with samples but no readings in the window: why, in plain words. Null when it was read at least once or never asked for. */
export function coverNote(c: SeriesGroupCover): string | null {
  // The SQL service's part has its own notes (sqlNote): its "partial" is a cut at the row limit, not adapters.
  if (c.group === SQL_DMV_GROUP) return null;
  if (c.read > 0) {
    if (c.unread?.length) return 'could not read ' + c.unread.join(', ') + ' in some readings';
    const p = c.partial ?? 0;
    if (p <= 0) return null;
    return p === c.read ? 'every reading covered only part of what it adds up (for example some network adapters), so totals are low'
      : p + ' of ' + c.read + ' readings covered only part of what they add up (for example some network adapters), so those totals are low';
  }
  if (c.slow > 0) return 'skipped: the reading took too long, so the recorder left it out to stay light';
  if (c.busy > 0) return 'skipped: the last reading was still running';
  if (c.missing > 0) return 'could not be read on this server';
  return null;
}

const TARGET_STATE_WORDS: Record<string, string> = { 'not-running': 'not running', unavailable: 'could not be read', ambiguous: 'more than one process, so only the IIS figures were recorded' };
/** Why a selected target has no figures for part of the window, in plain words. Never drawn as 0. */
export function targetNote(t: SeriesTargetState, samples: number): string {
  return (t.kind === 'appPool' ? 'App pool ' : 'Service ') + t.name + ': ' + (own(TARGET_STATE_WORDS, t.state) ?? 'not read')
    + (t.samples >= samples ? ' in every reading' : ' in ' + t.samples + ' of ' + samples + ' readings');
}

/* ------------------------------------------------------------- windows */

export type WindowPreset = '15m' | '1h' | '6h' | '24h' | '7d';
export const PRESET_MS: Record<WindowPreset, number> = { '15m': 15 * 60_000, '1h': 3_600_000, '6h': 6 * 3_600_000, '24h': 24 * 3_600_000, '7d': 7 * 24 * 3_600_000 };
export const PRESET_LABELS: Record<WindowPreset, string> = { '15m': 'Last 15 min', '1h': 'Last hour', '6h': 'Last 6 hours', '24h': 'Last 24 hours', '7d': 'Last 7 days' };
/**
 * A preset window ending at the last recorded sample (not now: a stopped Blackbox still shows its last hours), never starting
 * before the first sample. Null when nothing was recorded.
 */
export function presetWindow(preset: WindowPreset, firstSample: string | undefined, lastSample: string | undefined): { startMs: number; endMs: number } | null {
  const last = Date.parse(lastSample ?? '');
  if (!Number.isFinite(last)) return null;
  const first = Date.parse(firstSample ?? '');
  const endMs = last + 1000;
  let startMs = endMs - PRESET_MS[preset];
  if (Number.isFinite(first) && startMs < first) startMs = first;
  if (endMs - startMs < 60_000) startMs = endMs - 60_000;
  return { startMs, endMs };
}

/** The smallest preset that holds the whole recording, so the first view shows all of a short one. */
export function firstPreset(firstSample: string | undefined, lastSample: string | undefined): WindowPreset {
  const span = Date.parse(lastSample ?? '') - Date.parse(firstSample ?? '');
  if (!Number.isFinite(span)) return '1h';
  return (Object.keys(PRESET_MS) as WindowPreset[]).find((p) => PRESET_MS[p] >= span) ?? '7d';
}

/**
 * The request for a window: the bucket is a whole number of recorder intervals (so each point averages the same number of
 * readings and the line does not wobble), the window is stretched back to a whole number of buckets, and at most `max` points.
 */
export function alignedRequest(startMs: number, endMs: number, intervalSeconds: number, max = 600): { startMs: number; endMs: number; points: number; bucketSeconds: number } {
  const iv = Math.max(1, Math.round(intervalSeconds || 15));
  const spanS = Math.max(1, (endMs - startMs) / 1000);
  const bucketSeconds = iv * Math.max(1, Math.ceil(spanS / max / iv));
  const step = bucketSeconds * 1000;
  const alignedEnd = Math.ceil(endMs / step) * step;
  const points = Math.min(max, Math.max(1, Math.ceil((alignedEnd - startMs) / step)));
  return { startMs: alignedEnd - points * step, endMs: alignedEnd, points, bucketSeconds };
}
