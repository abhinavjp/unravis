/**
 * "Find the cause" in the Blackbox charts (BL-1178): the pure part. It reads the answer of POST /api/blackbox/{id}/suspects (the same
 * engine as `unravis blackbox suspects` and the MCP tool blackbox_get_suspects) and puts it in the order the screen shows. The order
 * and every verdict are the engine's: nothing here ranks, scores or upgrades a finding. Text that was recorded on the server (a
 * program, an app pool, a crash file) goes through safeText and is printed as plain text. No SQL statement text is in the answer; a
 * query is its fingerprint.
 */
import { safeLine, safeText } from './blackboxHappened';
import { parseRange } from './blackboxRange';
import {
  CAUSE_DISK_STALLS, CAUSE_FACT, CAUSE_FACT_POOL_HINT, CAUSE_MORE, CAUSE_PROGRAM, CAUSE_QUIET, CAUSE_REASON, CAUSE_SAY, CAUSE_TEXT as T
} from './copy/blackboxCauseCopy';

/** The engine's three verdicts (internal/correlate: Named, RuledOut, CannotTell). */
export const NAMED = 'named';
export const RULED_OUT = 'ruled_out';
export const CANNOT_TELL = 'cannot_tell';

/**
 * The engine's reason codes this page acts on (internal/correlate: Reasons). They are read from the answer; each is named here once.
 * The plain words for every code are in the copy file.
 */
const NOT_RECORDED = 'no_data';
const SWITCHED_OFF = 'disabled';
const NOT_ALLOWED = 'insufficient_permissions';
const STOPS_BEFORE = 'stale';
const NOT_CLEAR = 'inconclusive';

/** How many usual causes the engine checks, said before the first answer. An answer says its own count. A test holds it to the engine's list. */
export const CAUSE_COUNT = 16;
/** The longest time one check takes (the route's own limit); a longer one is not sent. */
export const MAX_WINDOW_MS = 24 * 3_600_000;
/** Over this long the page says to pick only the slow part. */
export const LONG_WINDOW_MS = 60 * 60_000;

export interface CauseEvidence { t: number; key: string; say: string }
export interface CauseSuspect {
  id: string; title: string; verdict: string; why: string; reason: string; key: string;
  firstSeen: number | null; afterOnsetSeconds: number | null; evidence: CauseEvidence[]; evidenceTotal: number; evidenceCut: boolean;
}
export interface CauseLink { a: string; b: string; minute: number }
export interface CauseAnswer {
  startMs: number; endMs: number; compareStartMs: number; compareEndMs: number;
  /** The recorder's state word as the answer gives it ('' when it gives none). */
  state: string;
  /** True when a part of the recording could not be read (torn, dropped or missing files). */
  unread: boolean;
  suspects: CauseSuspect[]; links: CauseLink[];
}

const isObj = (v: unknown): v is Record<string, unknown> => !!v && typeof v === 'object' && !Array.isArray(v);
const str = (v: unknown): string => (typeof v === 'string' ? v : '');
const ms = (v: unknown): number => (typeof v === 'string' ? Date.parse(v) : NaN);
const count = (v: unknown): number => (Array.isArray(v) ? v.length : 0);

/** The answer in the shape the screen uses, or null when it is not an answer this page knows. Unknown fields are ignored. */
export function readCauseAnswer(v: unknown): CauseAnswer | null {
  if (!isObj(v) || !Array.isArray(v.suspects)) return null;
  const startMs = ms(v.start), endMs = ms(v.end);
  if (!Number.isFinite(startMs) || !Number.isFinite(endMs)) return null;
  const suspects: CauseSuspect[] = [];
  for (const s of v.suspects) {
    if (!isObj(s) || typeof s.id !== 'string' || typeof s.verdict !== 'string') return null;
    const first = ms(s.firstSeen);
    const evidence: CauseEvidence[] = [];
    for (const e of Array.isArray(s.evidence) ? s.evidence : []) {
      if (!isObj(e) || !Number.isFinite(ms(e.t))) continue;
      evidence.push({ t: ms(e.t), key: safeText(e.key, 120), say: safeLine(e.say, 300) });
    }
    suspects.push({
      id: s.id, title: safeLine(s.title, 160), verdict: s.verdict, why: safeLine(s.why, 600), reason: str(s.reason), key: safeText(s.key, 120),
      firstSeen: Number.isFinite(first) ? first : null, afterOnsetSeconds: typeof s.afterOnsetSeconds === 'number' ? s.afterOnsetSeconds : null,
      evidence, evidenceTotal: typeof s.evidenceTotal === 'number' ? s.evidenceTotal : evidence.length, evidenceCut: s.evidenceCut === true
    });
  }
  const links: CauseLink[] = [];
  for (const l of Array.isArray(v.links) ? v.links : []) {
    if (isObj(l) && typeof l.a === 'string' && typeof l.b === 'string' && Number.isFinite(ms(l.minute))) links.push({ a: l.a, b: l.b, minute: ms(l.minute) });
  }
  const read = isObj(v.read) ? v.read : {};
  return {
    startMs, endMs, compareStartMs: ms(v.compareStart), compareEndMs: ms(v.compareEnd),
    state: isObj(v.state) ? str(v.state.state) : '',
    unread: (typeof read.torn === 'number' && read.torn > 0) || count(read.dropped) > 0 || count(read.missing) > 0,
    suspects, links
  };
}

export interface CauseGroups { named: CauseSuspect[]; cannot: CauseSuspect[]; ruled: CauseSuspect[] }
/** The three lists, each in the engine's order. A verdict this page does not know counts as "cannot tell": it is never drawn as fine. */
export function causeGroups(a: CauseAnswer): CauseGroups {
  return {
    named: a.suspects.filter((s) => s.verdict === NAMED),
    ruled: a.suspects.filter((s) => s.verdict === RULED_OUT),
    cannot: a.suspects.filter((s) => s.verdict !== NAMED && s.verdict !== RULED_OUT)
  };
}

/**
 * Where to start: up to three findings of the engine's earliest shared minute (`links`), else the first two in the engine's order.
 * They are always first; `rest` follows in the engine's order. `linked` says whether the engine tied them together.
 */
export function causeLead(a: CauseAnswer): { lead: CauseSuspect[]; rest: CauseSuspect[]; linked: boolean } {
  const named = causeGroups(a).named;
  let lead: CauseSuspect[] = [];
  if (a.links.length) {
    const first = Math.min(...a.links.map((l) => l.minute));
    const ids = new Set<string>();
    for (const l of a.links) if (l.minute === first) { ids.add(l.a); ids.add(l.b); }
    lead = named.filter((s) => ids.has(s.id)).slice(0, 3);
  }
  const linked = lead.length > 0;
  if (!linked) lead = named.slice(0, 2);
  return { lead, rest: named.filter((s) => !lead.includes(s)), linked };
}

/** The engine's readings as numbers, per check: what is not a number stays a sentence. Each pattern is held to the engine's text by a test. */
export const CAUSE_NUMBERS: Record<string, { re: RegExp; unit: string }> = {
  hostCpu: { re: /Highest processor reading: (\d+(?:\.\d+)?)%/, unit: '%' },
  hostDisk: { re: /A disk transfer took (\d+(?:\.\d+)?) ms/, unit: 'ms' },
  webRequests: { re: /took up to (\d+(?:\.\d+)?) s/, unit: 's' },
  sqlBlocking: { re: /had waited (\d+(?:\.\d+)?) s/, unit: 's' },
  sqlQueryCost: { re: /^Used (\d+(?:\.\d+)?) s of processor/, unit: 's' }
};

export interface CauseNumber { t: number; v: number }
/** The readings of a finding that are numbers, in the answer's order. */
export function causeNumbers(s: CauseSuspect): CauseNumber[] {
  const n = CAUSE_NUMBERS[s.id];
  if (!n) return [];
  const out: CauseNumber[] = [];
  for (const e of s.evidence) { const m = n.re.exec(e.say); if (m) out.push({ t: e.t, v: Number(m[1]) }); }
  return out;
}

/** The one number on a card: the highest reading the answer lists, in plain words, with what it is. Empty when the finding has no number. */
export function causeFact(s: CauseSuspect): { text: string; hint: string } {
  const nums = causeNumbers(s);
  const f = CAUSE_FACT[s.id];
  if (f && nums.length) return { text: f.say(Math.max(...nums.map((x) => x.v))), hint: f.hint };
  if (s.id === 'hostDisk' && s.evidence.length) return { text: CAUSE_DISK_STALLS, hint: '' };
  if (s.id === 'appPool' && s.key) return { text: s.key, hint: CAUSE_FACT_POOL_HINT };
  return { text: '', hint: '' };
}

const WIN_EVENT = /^Windows logged event (\d+) from (.+?) (\d+) time\(s\)/;
/** One reading as the screen says it: the engine's sentence, or its plainer form where there is one. */
export function causeSay(say: string): string {
  const m = WIN_EVENT.exec(say);
  if (m) return T.windowsEvent(m[1], m[2], Number(m[3]));
  return CAUSE_SAY[say] ?? say.replace("The same query's longest single execution on record took", 'Its longest single run took');
}

export interface CauseDetails {
  more: string; queryCode: string; unit: string; top: number; bars: CauseNumber[]; lines: Array<{ t: number; say: string }>; cut: { shown: number; total: number } | null;
}
const FINGERPRINT = /^0x[0-9A-Fa-f]{4,}$/;
/** A known program with its Windows name in brackets; any other name as recorded. */
export const programName = (key: string): string => (Object.hasOwn(CAUSE_PROGRAM, key) ? CAUSE_PROGRAM[key] + ' (' + key + ')' : key);
const PROGRAM_KEYS = new Set(['hostCpu', 'hostMemory', 'hostDisk']);

/** What Details shows for one finding: one sentence, the query code, the readings as bars (two or more numbers) and the other readings. */
export function causeDetails(s: CauseSuspect): CauseDetails {
  const nums = causeNumbers(s);
  const n = CAUSE_NUMBERS[s.id];
  const query = FINGERPRINT.test(s.key);
  // A key that names a Windows event (the disks, when no program stood out) is not a program: it is said by its own reading.
  const event = s.evidence.some((e) => e.key === s.key && WIN_EVENT.test(e.say));
  const key = query || event ? '' : PROGRAM_KEYS.has(s.id) ? programName(s.key) : s.key;
  const more = Object.hasOwn(CAUSE_MORE, s.id) ? CAUSE_MORE[s.id](key) : '';
  const bars = nums.length > 1 ? nums : [];
  // A sentence that became a bar is not said twice; a single number has no bar, so its sentence stays.
  const lines = s.evidence.filter((e) => !(bars.length && n && n.re.test(e.say))).map((e) => ({ t: e.t, say: causeSay(e.say) }));
  return {
    more, queryCode: query ? s.key : '', unit: n?.unit ?? '', top: n?.unit === '%' ? 100 : Math.max(1, ...nums.map((x) => x.v)), bars, lines,
    cut: s.evidenceCut ? { shown: s.evidence.length, total: Math.max(s.evidenceTotal, s.evidence.length) } : null
  };
}

/** The times marked on a finding's chart, and how many of how many (the engine keeps the first and the highest readings). */
export function causeMarks(s: CauseSuspect): { times: number[]; shown: number; total: number; cut: boolean } {
  const nums = causeNumbers(s);
  const times = [...new Set((nums.length ? nums : s.evidence).map((e) => e.t))].sort((a, b) => a - b);
  const other = nums.length ? s.evidence.length - nums.length : 0;
  return { times, shown: nums.length || times.length, total: Math.max(s.evidenceTotal - other, nums.length || times.length), cut: s.evidenceCut };
}

/** How long before or after the processor got busy a finding was first seen, in plain words. Empty when the answer does not say. */
export function causeTiming(s: CauseSuspect): string {
  if (s.id === 'sqlQueryCost') return T.costTiming;
  const a = s.afterOnsetSeconds;
  if (s.id === 'hostCpu' || a === null || a === 0) return '';
  const abs = Math.abs(a);
  const d = abs < 60 ? T.seconds(abs) : T.minutes(Math.round(abs / 60));
  return a < 0 ? T.before(d) : T.after(d);
}

/**
 * Why a check cannot tell, in plain words: chosen by the engine's reason code. A check with a more exact sentence uses it only when
 * nothing was recorded or nothing was clear. An unknown code shows the engine's own words. `sqlOff`: the answer has no SQL Server reading.
 */
export function causeWhy(s: CauseSuspect, sqlOff = false): string {
  // With SQL Server not recorded at all, its checks say so (the line above the findings says the same).
  if (sqlOff && SQL_CHECKS.includes(s.id) && s.reason === NOT_RECORDED) return T.sqlWasNotRecorded;
  if (Object.hasOwn(CAUSE_QUIET, s.id) && (s.reason === NOT_RECORDED || s.reason === NOT_CLEAR) && (s.id !== 'redis' || s.reason === NOT_CLEAR)) return CAUSE_QUIET[s.id];
  return Object.hasOwn(CAUSE_REASON, s.reason) ? CAUSE_REASON[s.reason] : s.why;
}

/** The checks that need SQL Server's own readings (internal/correlate: sqlOnly). A test holds the list to the engine's. */
export const SQL_CHECKS = ['sqlBlocking', 'sqlPlanChange', 'sqlQueryCost', 'sqlDeadlock'];

/**
 * What the line above the findings says about SQL Server: 'locked' when a SQL check was not allowed to read, 'off' when none of the
 * SQL checks had a reading, '' otherwise.
 */
export function causeSql(a: CauseAnswer): '' | 'off' | 'locked' {
  const sql = a.suspects.filter((s) => SQL_CHECKS.includes(s.id));
  if (!sql.length) return '';
  const cannot = sql.filter((s) => s.verdict !== NAMED && s.verdict !== RULED_OUT);
  if (cannot.some((s) => s.reason === NOT_ALLOWED)) return 'locked';
  return cannot.length === sql.length && cannot.every((s) => s.reason === NOT_RECORDED || s.reason === SWITCHED_OFF) ? 'off' : '';
}

/** True when no check could tell and every one says nothing was recorded then (or the recording stops before). */
export function causeUnrecorded(a: CauseAnswer): boolean {
  const g = causeGroups(a);
  return a.suspects.length > 0 && g.cannot.length === a.suspects.length && g.cannot.every((s) => s.reason === NOT_RECORDED || s.reason === STOPS_BEFORE);
}

/** The title of an answer. It never says all is fine. */
export function causeTitle(a: CauseAnswer): string {
  const n = causeGroups(a).named.length;
  return n ? T.standOut(n) : causeUnrecorded(a) ? T.nothingRecorded : T.nothing;
}

/** The counters of a finding's own chart, by the last part of a line's key (as the quick questions pick theirs). */
const CAUSE_FIELDS: Record<string, string[]> = {
  hostCpu: ['cpu'], hostMemory: ['memCommit'], hostDisk: ['diskMs'], network: ['retransmitsPerSec'], webRequests: ['currentQueueSize'], appPool: ['currentQueueSize'],
  sqlBlocking: ['blocked'], sqlQueryCost: ['cpu'], sqlDeadlock: ['deadlocks']
};
/** The charts drawn without asking, in this fixed order: processor, disk, web. */
export const USUAL_FIELDS = ['cpu', 'diskMs', 'currentQueueSize'];
/** A finding with no chart of its own is marked on the processor chart. */
export const causeFields = (id: string): string[] => (Object.hasOwn(CAUSE_FIELDS, id) ? CAUSE_FIELDS[id] : ['cpu']);

/** The line keys for some fields, from what was recorded, in the order of the fields. At most `max` lines per field. */
export function fieldKeys(fields: string[], lines: Array<{ key: string }>, max = 3): string[] {
  const out: string[] = [];
  for (const f of fields) {
    let n = 0;
    for (const l of lines) if (l.key.split('.').pop() === f && !out.includes(l.key) && n < max) { out.push(l.key); n++; }
  }
  return out;
}

/** The lines drawn for an answer: the usual charts, then the charts of the findings to start with. Always in the same order. */
export function causeChartKeys(a: CauseAnswer | null, lines: Array<{ key: string }>, focusId = ''): string[] {
  const fields = [...USUAL_FIELDS];
  const add = (id: string) => { for (const f of causeFields(id)) if (!fields.includes(f)) fields.push(f); };
  if (a) for (const s of causeLead(a).lead) add(s.id);
  if (focusId) add(focusId);
  return fieldKeys(fields, lines);
}

export type TimesError = 'missing' | 'bad' | 'order' | 'outside';
export type TimesRead = { error: TimesError } | { startMs: number; endMs: number };
const MINUTE = 60_000;

/**
 * Reads the two time boxes (wall time in the chosen zone) against the range the charts show. The boxes hold whole minutes, so a time
 * within one minute of the range's edge is the edge. The route refuses a wrong order and a time over 24 hours with one general
 * message, so the page checks first and says which: the order here, the length (MAX_WINDOW_MS) before it sends.
 */
export function readTimes(from: string, to: string, zone: string, range: { startMs: number; endMs: number }): TimesRead {
  const r = parseRange(from, to, zone, Number.POSITIVE_INFINITY);
  if (r.error === 'missing') return { error: 'missing' };
  if (r.error === 'order') return { error: 'order' };
  if (r.error) return { error: 'bad' };
  if (r.startMs < range.startMs - MINUTE || r.endMs > range.endMs + MINUTE) return { error: 'outside' };
  const startMs = Math.max(r.startMs, range.startMs), endMs = Math.min(r.endMs, range.endMs);
  if (endMs <= startMs) return { error: 'order' };
  return { startMs, endMs };
}

/** Whether a checked time still fits the range the charts show now. */
export const fitsRange = (w: { startMs: number; endMs: number }, range: { startMs: number; endMs: number }): boolean =>
  w.startMs >= range.startMs - MINUTE && w.endMs <= range.endMs + MINUTE;

/** A dragged stretch as whole minutes inside the range, or null when it is too short to mean a time (under 1/60 of the range or one minute). */
export function dragTimes(aMs: number, bMs: number, range: { startMs: number; endMs: number }): { startMs: number; endMs: number } | null {
  const lo = Math.max(range.startMs, Math.min(aMs, bMs)), hi = Math.min(range.endMs, Math.max(aMs, bMs));
  if (hi - lo < (range.endMs - range.startMs) / 60) return null;
  const startMs = Math.max(range.startMs, Math.round(lo / MINUTE) * MINUTE), endMs = Math.min(range.endMs, Math.round(hi / MINUTE) * MINUTE);
  return endMs - startMs >= MINUTE ? { startMs, endMs } : null;
}
