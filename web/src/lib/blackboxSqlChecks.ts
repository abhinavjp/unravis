/**
 * The five SQL Server cards of Open charts (BL-1330), with no DOM: reading them from the series answer, joining the parts of a long
 * range, and turning one card into the words, figures and rows it shows. The server decides what a reading means (state, tone and the
 * owner's rules D-1 to D-4: internal/blackbox/sqlcheckcards.go), so the screen, the command line and the AI tools cannot disagree.
 */
import { SQL_CARDS, SQL_CHECKS_TEXT as T, type SqlCardId } from './copy/blackboxSqlChecksCopy';

export type SqlTone = 'good' | 'warn' | 'bad' | 'idle';
export interface SqlCpuPoint { t: number; sql: number; other?: number; idle?: number }
export interface SqlCpu { readings: number; avgPct: number; maxPct: number; maxAt: string; otherAvgPct?: number; idleMinPct?: number; highSec: number; headSec: number; tailSec: number; first: string; last: string }
export interface SqlBackups {
  databases: number; noFull: number; logLate: number; withoutRecentBackup: number; oldestFullMin?: number; oldestLogMin?: number; more?: number; cut?: boolean;
  rows: Array<{ db: number; fullMin?: number; diffMin?: number; logMin?: number; needsLog: boolean; logLate: boolean }>;
}
export interface SqlChecks {
  pagesRead: boolean; damagedPages: number; repairedPages: number; newestDamageMin?: number; checksRead: boolean; neverChecked: number; late: number; oldestHours?: number; more?: number; cut?: boolean;
  rows: Array<{ db: number; never: boolean; ageHours?: number; late: boolean }>;
}
export interface SqlJobs { failedLastDay?: number; running?: number; longestRunningSec?: number; more?: number; cut?: boolean; rows: Array<{ job: string; failedLastDay?: number; runningSec?: number }> }
export interface SqlStore {
  databases: number; unread: number; slowerQueries: number; query?: string; queryPlans?: number; ratio?: number; ratioAtLeast?: boolean; notCompared?: number; severalPlans: boolean; longestMs?: number;
  rows: Array<{ db: number; plan: number; query: string; longestMs: number; averageMs: number; runs: number; plansOfQuery: number; slower: boolean }>;
}
export interface SqlCard {
  id: SqlCardId; state: string; tone: SqlTone; readAt?: string; fix?: string; without?: Array<{ check: string; state: string }>;
  cpu?: SqlCpu; backups?: SqlBackups; checks?: SqlChecks; jobs?: SqlJobs; queryStore?: SqlStore;
}

const isObj = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);
const TONES = ['good', 'warn', 'bad', 'idle'];

/** The cards of an answer. A card without the shape its state promises is left out, never drawn half. */
export function readSqlCards(v: unknown): SqlCard[] | undefined {
  if (!Array.isArray(v)) return undefined;
  return v.filter((c): c is SqlCard => {
    if (!isObj(c) || !SQL_CARDS.some((d) => d.id === c.id) || typeof c.state !== 'string' || !TONES.includes(c.tone as string)) return false;
    if (c.without !== undefined && !(Array.isArray(c.without) && c.without.every((w) => isObj(w) && typeof w.check === 'string' && typeof w.state === 'string'))) return false;
    if (c.state !== 'reading') return true;
    const f = c[c.id as string];
    return isObj(f) && (c.id === 'cpu' ? typeof f.avgPct === 'number' && typeof f.maxAt === 'string' : Array.isArray(f.rows) && f.rows.every(isObj));
  });
}

export function readCpuPoints(v: unknown): SqlCpuPoint[] | undefined {
  if (!Array.isArray(v)) return undefined;
  const ok = (n: unknown) => n === undefined || (typeof n === 'number' && Number.isFinite(n));
  return v.filter((p): p is SqlCpuPoint => isObj(p) && typeof p.t === 'number' && typeof p.sql === 'number' && ok(p.other) && ok(p.idle));
}

/** Rule D-3 (10 minutes at 70% or more) and the longest hole inside one stretch, as the server has them: only for joining two parts. */
const HIGH_SEC = 600, HOLE_SEC = 180;

function joinCpu(a: SqlCpu, b: SqlCpu): SqlCpu {
  const sec = (from: string, to: string) => (Date.parse(to) - Date.parse(from)) / 1000;
  const n = a.readings + b.readings;
  const mean = (x?: number, y?: number) => (x === undefined ? y : y === undefined ? x : (x * a.readings + y * b.readings) / n);
  const least = (x?: number, y?: number) => (x === undefined ? y : y === undefined ? x : Math.min(x, y));
  const hole = sec(a.last, b.first);
  const across = a.tailSec > 0 && b.headSec > 0 && hole <= HOLE_SEC;
  // A stretch counts each reading as its own minute; the step from the last reading of a to the first of b replaces one of those.
  const joined = across ? a.tailSec + b.headSec + hole - 60 : 0;
  const whole = (c: SqlCpu) => c.headSec >= sec(c.first, c.last) + 60;
  const peak = b.maxPct > a.maxPct ? b : a;
  return {
    readings: n, avgPct: mean(a.avgPct, b.avgPct)!, maxPct: peak.maxPct, maxAt: peak.maxAt, otherAvgPct: mean(a.otherAvgPct, b.otherAvgPct), idleMinPct: least(a.idleMinPct, b.idleMinPct),
    highSec: Math.max(a.highSec, b.highSec, joined), headSec: across && whole(a) ? joined : a.headSec, tailSec: across && whole(b) ? joined : b.tailSec, first: a.first, last: b.last
  };
}

/** The cards of adjacent parts, oldest first, as one: the newest part's word and reading; the processor card covers every part. */
export function joinSqlCards(parts: Array<SqlCard[] | undefined>): SqlCard[] | undefined {
  const have = parts.filter((p): p is SqlCard[] => !!p && p.length > 0);
  if (!have.length) return undefined;
  return have.reduce((older, newer) => SQL_CARDS.flatMap(({ id }) => {
    const a = older.find((c) => c.id === id), b = newer.find((c) => c.id === id);
    if (!a || !b) return a ?? b ?? [];
    if (a.state === 'reading' && ['noReading', 'unknown'].includes(b.state)) return a; // the latest reading is in the older part
    if (id !== 'cpu' || !a.cpu || !b.cpu) return b;
    const cpu = joinCpu(a.cpu, b.cpu);
    return { ...b, cpu, tone: (cpu.highSec >= HIGH_SEC ? 'warn' : 'good') as SqlTone };
  }));
}

/* ------------------------------------------------------------------ words */
const unit = (n: number, word: string) => n + ' ' + word + (n === 1 ? '' : 's');
/** An age in a sentence: 12 minutes, 26 hours, 3 days. */
export const ageLong = (min: number): string => (min < 60 ? unit(Math.floor(min), 'minute') : min < 48 * 60 ? unit(Math.floor(min / 60), 'hour') : unit(Math.floor(min / 1440), 'day'));
/** An age in a figure or a cell: 12 min, 26 h, 3 days. A full or differential backup turns to days after one day, a log backup after two. */
export const ageShort = (min: number, daysFrom = 48): string => (min < 60 ? Math.floor(min) + ' min' : min < daysFrom * 60 ? Math.floor(min / 60) + ' h' : unit(Math.floor(min / 1440), 'day'));
export const runLong = (sec: number): string => {
  const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60);
  return h ? unit(h, 'hour') + (m ? ' ' + unit(m, 'minute') : '') : m ? unit(m, 'minute') : unit(Math.floor(sec), 'second');
};
export const runShort = (sec: number): string => {
  const h = Math.floor(sec / 3600), m = Math.floor((sec % 3600) / 60);
  return h ? h + ' h ' + m + ' m' : m ? m + ' min' : Math.floor(sec) + ' s';
};
export const msWords = (ms: number): string => (ms >= 95 ? (ms / 1000).toFixed(1) + ' s' : ms >= 1 ? Math.round(ms) + ' ms' : 'under 1 ms');
const count = (n: number): string => n.toLocaleString('en-US');

export interface Cell { text: string; tone?: 'bad' | 'warn'; small?: string }
export interface Figure { value: string; label: string; tone?: 'bad' | 'warn' }
export interface CardView {
  id: SqlCardId; title: string; help: string; tone: SqlTone; head: string; text: string;
  figures: Figure[]; columns: string[]; rows: Cell[][]; notes: string[]; plot: boolean;
  action?: 'record' | 'fix'; fix?: string;
}

const toneIf = (on: boolean, tone: 'bad' | 'warn') => (on ? tone : undefined);
const join = (...parts: Array<string | false | undefined>): string => parts.filter(Boolean).join(' ');

function reading(c: SqlCard, v: CardView, when: (ms: number) => string): void {
  if (c.cpu) {
    const f = c.cpu, high = c.tone === 'warn';
    v.plot = true;
    v.head = high ? T.cpuHigh(Math.floor(f.highSec / 60)) : T.cpuFine;
    v.text = high
      ? join(T.cpuPeak(f.maxPct, when(Date.parse(f.maxAt))), f.otherAvgPct !== undefined && T.cpuOther(Math.round(f.otherAvgPct)))
      : join(T.cpuAvg(Math.round(f.avgPct)), f.idleMinPct !== undefined && f.idleMinPct > 0 && T.cpuIdle(f.idleMinPct - 1));
  } else if (c.backups) {
    const f = c.backups, fine = c.tone === 'good';
    if (!f.databases) { v.head = T.bkNone; return; }
    v.head = f.withoutRecentBackup ? T.bkBad(f.withoutRecentBackup) : T.bkFine;
    const noFull = f.rows.filter((r) => r.fullMin === undefined), late = f.rows.filter((r) => r.logLate && r.fullMin !== undefined);
    const lateCount = f.withoutRecentBackup - f.noFull;
    v.text = f.withoutRecentBackup
      ? join(f.noFull === 1 && noFull[0] ? T.bkNoFullOne(noFull[0].db) : f.noFull > 1 && T.bkNoFullMany(f.noFull),
        lateCount === 1 && late[0] ? (late[0].logMin === undefined ? T.bkNoLogOne(late[0].db) : T.bkLogOne(late[0].db, ageLong(late[0].logMin))) : lateCount > 1 && T.bkLogMany(lateCount))
      : f.oldestFullMin !== undefined ? T.bkOldest(ageLong(f.oldestFullMin), f.oldestLogMin !== undefined ? ageLong(f.oldestLogMin) : '') : '';
    const log: Figure[] = f.oldestLogMin === undefined ? [] : [{ value: ageShort(f.oldestLogMin), label: T.kvOldestLog, tone: toneIf(f.oldestLogMin > 1440, 'warn') }];
    const full: Figure[] = f.oldestFullMin === undefined ? [] : [{ value: ageShort(f.oldestFullMin, 24), label: fine ? T.kvOldestFull : T.kvOldestFullFound }];
    v.figures = [{ value: String(f.databases), label: T.kvDatabases }, { value: String(f.noFull), label: T.kvNoFull, tone: toneIf(f.noFull > 0, 'bad') }, ...(fine ? [...full, ...log] : [...log, ...full])];
    if (!fine) {
      v.columns = [T.colDatabase, T.colFull, T.colDiff, T.colLog];
      v.rows = f.rows.map((r) => [
        { text: T.dbNumber(r.db) },
        r.fullMin === undefined ? { text: T.none35, tone: 'bad' } : { text: ageShort(r.fullMin, 24) },
        { text: r.diffMin === undefined ? T.none : ageShort(r.diffMin, 24) },
        { text: r.logMin === undefined ? (r.needsLog ? T.none35 : T.none) : ageShort(r.logMin), tone: toneIf(r.logLate, 'warn') }
      ]);
    }
  } else if (c.checks) {
    const f = c.checks, fine = c.tone === 'good';
    const never = f.rows.filter((r) => r.never), old = f.rows.filter((r) => r.late && !r.never), oldCount = f.late - f.neverChecked;
    const lateText = join(f.neverChecked === 1 && never[0] ? T.ckNeverOne(never[0].db) : f.neverChecked > 1 && T.ckNeverMany(f.neverChecked),
      oldCount === 1 && old[0]?.ageHours !== undefined ? T.ckLateOne(old[0].db, ageLong(old[0].ageHours * 60)) : oldCount > 1 && T.ckLateMany(oldCount));
    if (f.damagedPages) {
      v.head = T.ckDamaged(f.damagedPages);
      v.text = join(f.newestDamageMin !== undefined && T.ckNewest(ageLong(f.newestDamageMin)), T.ckRepair);
    } else if (f.late) { v.head = T.ckLate(f.late); v.text = lateText; }
    else {
      v.head = f.pagesRead && f.checksRead ? T.ckFine : f.checksRead ? T.ckFineDates : f.pagesRead ? T.ckFinePages : T.bkNone;
      v.text = f.oldestHours !== undefined ? T.ckOldest(ageLong(f.oldestHours * 60)) : '';
    }
    v.figures = [
      ...(f.pagesRead ? [{ value: String(f.damagedPages), label: T.kvDamaged, tone: toneIf(f.damagedPages > 0, 'bad') }] : []),
      ...(f.pagesRead && !fine ? [{ value: String(f.repairedPages), label: T.kvRepaired }] : []),
      ...(f.checksRead ? [{ value: String(f.neverChecked), label: fine ? T.kvNeverNone : T.kvNever(f.neverChecked), tone: toneIf(f.neverChecked > 0, 'warn') }] : []),
      ...(f.oldestHours !== undefined ? [{ value: ageShort(f.oldestHours * 60), label: T.kvOldestCheck, tone: toneIf(f.rows.some((r) => r.late && !r.never), 'warn') }] : [])
    ];
    if (!fine && f.rows.length) {
      v.columns = [T.colDatabase, T.colCheck];
      v.rows = f.rows.map((r) => [{ text: T.dbNumber(r.db) }, { text: r.never || r.ageHours === undefined ? T.never : T.ago(ageShort(r.ageHours * 60)), tone: toneIf(r.late, 'warn') }]);
    }
  } else if (c.jobs) {
    const f = c.jobs, fine = c.tone === 'good', long = f.longestRunningSec ?? 0, isLong = long >= 7200;
    const now = isLong ? T.jobLong(runLong(long)) + '.' : f.running === undefined ? '' : f.running ? T.jobRunning(f.running) : T.jobIdle;
    v.head = f.failedLastDay ? T.jobFailed(f.failedLastDay) : isLong ? T.jobLong(runLong(long)) : f.failedLastDay === undefined ? T.jobRunOnly : T.jobFine;
    v.text = isLong && !f.failedLastDay ? (f.failedLastDay === 0 ? T.jobFine + '.' : '') : now;
    v.figures = [
      ...(f.running !== undefined ? [{ value: String(f.running), label: T.kvRunning }] : []),
      ...(f.running ? [{ value: runShort(long), label: T.kvLongest, tone: toneIf(isLong, 'warn') }] : []),
      ...(f.failedLastDay !== undefined ? [{ value: String(f.failedLastDay), label: T.kvFailed, tone: toneIf(f.failedLastDay > 0, 'bad') }] : [])
    ];
    if (f.rows.length && !(fine && !f.running)) {
      v.columns = [T.colJob, T.colFailed, T.colRunning];
      v.rows = f.rows.map((r) => [
        { text: r.job }, { text: r.failedLastDay === undefined ? '-' : String(r.failedLastDay), tone: toneIf(!!r.failedLastDay, 'bad') },
        { text: r.runningSec === undefined ? '-' : runShort(r.runningSec), tone: toneIf((r.runningSec ?? 0) >= 7200, 'warn') }
      ]);
    }
  } else if (c.queryStore) {
    const f = c.queryStore;
    v.head = f.slowerQueries ? T.qsSlower(f.slowerQueries) : f.severalPlans ? T.qsFineMany : T.qsFine;
    v.text = join(f.slowerQueries ? T.qsWhich(f.query ?? '', f.queryPlans ?? 2, Math.floor(f.ratio ?? 0), f.ratioAtLeast === true) : f.longestMs === undefined ? T.qsNothing : T.qsLongest(msWords(f.longestMs)), (f.notCompared ?? 0) > 0 && T.qsUncompared(f.notCompared ?? 0), f.unread > 0 && T.qsUnread(f.unread));
    if (f.rows.length) {
      v.columns = [T.colPlan, T.colLongest, T.colAverage, T.colRuns, T.colPlans];
      v.rows = f.rows.map((r) => [
        { text: T.plan(r.db, r.plan), small: r.query }, { text: msWords(r.longestMs), tone: toneIf(r.slower, 'bad') }, { text: msWords(r.averageMs) },
        { text: count(r.runs) }, { text: String(r.plansOfQuery), tone: toneIf(r.slower, 'warn') }
      ]);
    }
  }
}

/** One card as the screen draws it. `when` writes a time in the zone the person chose; `locked` says this PC may not open the SQL files. */
export function sqlCardView(c: SqlCard, when: (ms: number) => string, locked = false, rangeMs = Infinity): CardView {
  const def = SQL_CARDS.find((d) => d.id === c.id)!;
  const v: CardView = { id: c.id, title: def.title, help: def.help, tone: c.tone, head: '', text: '', figures: [], columns: [], rows: [], notes: [], plot: false };
  const store = c.id === 'queryStore', say = (head: string, text: string) => { v.head = head; v.text = text; };
  switch (c.state) {
    case 'reading': {
      reading(c, v, when);
      const f = c.backups ?? c.checks ?? c.jobs;
      if (f?.more && v.rows.length) v.notes.push(T.more(f.more));
      if (f?.cut) v.notes.push(T.cut);
      for (const w of c.without ?? []) if (T.checkNames[w.check]) v.notes.push('“' + T.checkNames[w.check] + '” ' + (T.without[w.state] ?? T.without.unknown));
      break;
    }
    case 'notTicked':
      if (store) say(T.storeOffTitle, T.storeOffText); else { say(T.offTitle, T.offText(def.check)); v.action = 'record'; }
      break;
    case 'noPermission':
      say(T.rightsTitle, c.id === 'jobs' ? T.rightsJobs : store ? T.rightsStore : T.rightsServer);
      if (c.fix) { v.action = 'fix'; v.fix = c.fix; }
      break;
    case 'refused': say(T.rightsTitle, T.refusedText); break;
    case 'off': say(T.offFailTitle, T.offFailText); break;
    case 'failing': say(T.failingTitle, T.failingText); break;
    case 'notSupported': say(T.unsupportedTitle, T.unsupportedText); break;
    case 'noDatabases': say(T.noStoreTitle, T.noStoreText); break;
    case 'noReading': {
      const hourly = c.id === 'backups' || c.id === 'checks';
      if (hourly && rangeMs < 65 * 60_000) say(T.shortTitle, T.shortHour); else say(T.emptyTitle, hourly ? T.emptyHour : T.emptyMinutes);
      break;
    }
    default: say(T.emptyTitle, locked ? T.lockedText : T.unknownText);
  }
  return v;
}

/** The points as line pieces: a hole of more than three readings (or three buckets) breaks the line, it is never drawn across. */
export function cpuPieces(points: SqlCpuPoint[], field: 'sql' | 'other' | 'idle', bucketMs: number): Array<Array<[number, number]>> {
  const out: Array<Array<[number, number]>> = [];
  let last = -Infinity;
  for (const p of points) {
    const y = p[field];
    if (y === undefined) continue;
    if (p.t - last > Math.max(HOLE_SEC * 1000 + bucketMs, 3 * bucketMs)) out.push([]);
    out[out.length - 1].push([p.t, y]);
    last = p.t;
  }
  return out;
}
