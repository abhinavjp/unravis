/**
 * "Find the cause" in the Blackbox charts (BL-1178): the pure part. It reads the answer of POST /api/blackbox/{id}/suspects (the same
 * engine as `unravis blackbox suspects` and the MCP tool blackbox_get_suspects) and puts it in the order the screen shows. The order
 * and every verdict are the engine's: nothing here ranks, scores or upgrades a finding. Text that was recorded on the server (a
 * program, an app pool, a crash file) goes through safeText and is printed as plain text. No SQL statement text is in the answer; a
 * query is its fingerprint.
 */
import { safeLine, safeText } from './blackboxHappened';
import { chartTime } from './chartTime';
import { formatStamp, parseStamp } from './tracing/pickerModel';
import { utcToWall, wallToUtc } from './zoneStamp';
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
const NO_NEW_LINES = 'no_new_lines';
const SWITCHED_OFF = 'disabled';
const NOT_ALLOWED = 'insufficient_permissions';
const STOPS_BEFORE = 'stale';
const NOT_CLEAR = 'inconclusive';

/** How many usual causes the engine checks, said before the first answer. An answer says its own count. A test holds it to the engine's list. */
export const CAUSE_COUNT = 20;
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
      id: s.id, title: safeLine(s.title, 160), verdict: s.verdict, why: safeLine(s.why, 600), reason: str(s.reason),
      // The key of a page or call is "site METHOD /pattern": cutting it to its last part, as for a file path, loses which one.
      key: s.id === 'webRoutes' ? safeLine(s.key, 120) : safeText(s.key, 120),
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
/**
 * One reading as the screen says it: the engine's sentence, or its plainer form where there is one. `sourcePlain` gives the everyday
 * word of a Windows event source ("Disk" for disk), as the server's own table says it in the charts' answer; without one the
 * recorded name stays.
 */
export function causeSay(say: string, sourcePlain: (name: string) => string = () => ''): string {
  const m = WIN_EVENT.exec(say);
  if (m) return T.windowsEvent(m[1], sourcePlain(m[2]) || m[2], Number(m[3]));
  return CAUSE_SAY[say] ?? say.replace("The same query's longest single execution on record took", 'Its longest single run took');
}

export interface CauseDetails {
  more: string; queryCode: string; unit: string; top: number; bars: CauseNumber[]; lines: Array<{ t: number; say: string }>; cut: { shown: number; total: number } | null;
}
const FINGERPRINT = /^0x[0-9A-Fa-f]{4,}$/;
/** A known program with its Windows name in brackets; any other name as recorded. */
export const programName = (key: string): string => (Object.hasOwn(CAUSE_PROGRAM, key) ? CAUSE_PROGRAM[key] + ' (' + key + ')' : key);
const PROGRAM_KEYS = new Set(['hostCpu', 'hostMemory', 'hostDisk']);

/**
 * The engine's sentences that the card already says (the first time, "from 14:06"): Details does not say them again. Any other
 * sentence is listed. A test holds each to the engine's text.
 */
const SAID_ON_CARD: Record<string, string[]> = { hostCpu: ['Processor time became busy and stayed busy from here.'] };

/** What Details shows for one finding: one sentence, the query code, the readings as bars (two or more numbers) and the other readings. */
export function causeDetails(s: CauseSuspect, sourcePlain: (name: string) => string = () => ''): CauseDetails {
  const nums = causeNumbers(s);
  const n = CAUSE_NUMBERS[s.id];
  const query = FINGERPRINT.test(s.key);
  // A key that names a Windows event (the disks, when no program stood out) is not a program: it is said by its own reading.
  const event = s.evidence.some((e) => e.key === s.key && WIN_EVENT.test(e.say));
  const key = query || event ? '' : PROGRAM_KEYS.has(s.id) ? programName(s.key) : s.key;
  const more = Object.hasOwn(CAUSE_MORE, s.id) ? CAUSE_MORE[s.id](key) : '';
  const bars = nums.length > 1 ? nums : [];
  // A reading that is a number is on the card and in the bars, so its sentence is not said again.
  const onCard = Object.hasOwn(SAID_ON_CARD, s.id) ? SAID_ON_CARD[s.id] : [];
  const lines = s.evidence.filter((e) => !(n && n.re.test(e.say)) && !onCard.includes(e.say)).map((e) => ({ t: e.t, say: causeSay(e.say, sourcePlain) }));
  return {
    more, queryCode: query ? s.key : '', unit: n?.unit ?? '', top: n?.unit === '%' ? 100 : Math.max(1, ...nums.map((x) => x.v)), bars, lines,
    cut: s.evidenceCut ? { shown: s.evidence.length, total: Math.max(s.evidenceTotal, s.evidence.length) } : null
  };
}

/** A crash file is shown by its name only: at most this many names, each cut to this length. */
export const CRASH_FILES_SHOWN = 3;
export const CRASH_FILE_MAX = 80;
const DUMP_FILE = /\.(?:dmp|mdmp|hdmp)$/i;
/**
 * The names of the crash files of a finding (owner decision D3d). The engine's key is the crashed program when the file name says it,
 * else the file name. So the name is read from the charts' own answer (its crash files, by the same time and key), or is the key itself
 * when the key is a crash file's name. A reading without a key is the crash file of its time, when exactly one has that time. Nothing
 * is made up: a reading with none of these has no name. A name goes through safeText: the file name only (no folder), no control or
 * direction characters, cut short. The page prints it as plain text.
 */
export function causeCrashFiles(s: CauseSuspect, dumps: Array<{ name: string; mtime: string; target?: string }> = []): { names: string[]; more: number } {
  const all: string[] = [];
  if (s.id !== 'crashDump') return { names: all, more: 0 };
  for (const e of s.evidence) {
    const then = dumps.filter((x) => Date.parse(x.mtime) === e.t);
    const d = e.key ? then.find((x) => safeText(x.target || x.name, 120) === e.key) : then.length === 1 ? then[0] : undefined;
    const name = d ? safeText(d.name, CRASH_FILE_MAX) : DUMP_FILE.test(e.key) ? safeText(e.key, CRASH_FILE_MAX) : '';
    if (name && !all.includes(name)) all.push(name);
  }
  return { names: all.slice(0, CRASH_FILES_SHOWN), more: Math.max(0, all.length - CRASH_FILES_SHOWN) };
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
 * `partRead`: part of the recording could not be read, so a check it stopped says the words of the line above the findings.
 */
export function causeWhy(s: CauseSuspect, sqlOff = false, partRead = false): string {
  if (partRead && s.reason === 'partial') return T.partial;
  // With SQL Server not recorded at all, its checks say so (the line above the findings says the same).
  // Not when a part could not be read: its readings may be in that part, and the line above says "Part was unreadable." instead.
  if (sqlOff && !partRead && SQL_CHECKS.includes(s.id) && s.reason === NOT_RECORDED) return T.sqlWasNotRecorded;
  if (Object.hasOwn(CAUSE_QUIET, s.id) && (s.reason === NOT_RECORDED || s.reason === NO_NEW_LINES || s.reason === NOT_CLEAR) && (s.id !== 'redis' || s.reason === NOT_CLEAR)) return CAUSE_QUIET[s.id];
  return Object.hasOwn(CAUSE_REASON, s.reason) ? CAUSE_REASON[s.reason] : s.why;
}

/** The checks that need SQL Server's own readings (internal/correlate: sqlOnly). A test holds the list to the engine's. */
export const SQL_CHECKS = ['sqlBlocking', 'sqlPlanChange', 'sqlQueryCost', 'sqlDeadlock'];

/**
 * What the line above the findings says about SQL Server: 'locked' when a SQL check was not allowed to read, 'off' when none of the
 * SQL checks had a reading, '' otherwise. 'off' is not claimed when a part of the recording could not be read (`unread`): the SQL
 * readings may be in the part that was not read, and the page says "Part was unreadable." instead. Only "no reading" and "switched
 * off" (the engine's codes) mean not recorded; a check that was partly read, not allowed or anything else never does.
 */
export function causeSql(a: CauseAnswer): '' | 'off' | 'locked' {
  const sql = a.suspects.filter((s) => SQL_CHECKS.includes(s.id));
  if (!sql.length) return '';
  const cannot = sql.filter((s) => s.verdict !== NAMED && s.verdict !== RULED_OUT);
  if (cannot.some((s) => s.reason === NOT_ALLOWED)) return 'locked';
  return !a.unread && cannot.length === sql.length && cannot.every((s) => s.reason === NOT_RECORDED || s.reason === SWITCHED_OFF) ? 'off' : '';
}

/**
 * True when no check could tell because nothing was recorded in the checked time: every check has no reading, or the recording stops
 * before the checked time starts. "The recording stops before the end" is also the code of a recorder that stopped part way through
 * the checked time, with readings before it stopped: then something was recorded, so this is true only when the last reading
 * (`lastReadingMs`, from the list of Blackboxes) is before the checked time. Not known is not claimed. Nor is it claimed when a part of
 * the recording could not be read (`unread`): the readings of that time may be in the part that was not read, and the page says
 * "Part was unreadable" instead. And never when the last reading is inside the checked time, whatever the checks say: a reading
 * was written then, so something was recorded (a recorder that had only just started, or one whose readings no check uses).
 */
export function causeUnrecorded(a: CauseAnswer, lastReadingMs: number | null = null): boolean {
  const g = causeGroups(a);
  if (a.unread || !a.suspects.length || g.cannot.length !== a.suspects.length || !g.cannot.every((s) => s.reason === NOT_RECORDED || s.reason === STOPS_BEFORE)) return false;
  const last = lastReadingMs !== null && Number.isFinite(lastReadingMs) ? lastReadingMs : null;
  if (last !== null && last >= a.startMs && last <= a.endMs) return false;
  return !g.cannot.some((s) => s.reason === STOPS_BEFORE) || (last !== null && last < a.startMs);
}

/** The title of an answer. It never says all is fine. */
export function causeTitle(a: CauseAnswer, lastReadingMs: number | null = null): string {
  const n = causeGroups(a).named.length;
  return n ? T.standOut(n) : causeUnrecorded(a, lastReadingMs) ? T.nothingRecorded : T.nothing;
}

/** The web chart: how long the slowest 5 in 100 requests took, from the IIS request log (one line per website). */
export const WEB_FIELD = 'p95Ms';
/** The counters of a finding's own chart, by the last part of a line's key (as the quick questions pick theirs). */
const CAUSE_FIELDS: Record<string, string[]> = {
  hostCpu: ['cpu'], hostMemory: ['memCommit'], hostDisk: ['diskMs'], network: ['retransmitsPerSec'], webRequests: [WEB_FIELD], appPool: [WEB_FIELD],
  sqlBlocking: ['blocked'], sqlQueryCost: ['cpu'], sqlDeadlock: ['deadlocks']
};
/** The charts drawn without asking, in this fixed order: processor, disk, web. */
export const USUAL_FIELDS = ['cpu', 'diskMs', WEB_FIELD];
/** A finding with no chart of its own is marked on the processor chart. */
export const causeFields = (id: string): string[] => (Object.hasOwn(CAUSE_FIELDS, id) ? CAUSE_FIELDS[id] : ['cpu']);

/**
 * The line a finding's readings are marked on: its own chart, else the processor chart (always one of the charts drawn). '' when
 * neither was recorded: nothing can be marked then.
 */
export const causeMarkKey = (id: string, lines: Array<{ key: string }>): string => fieldKeys(causeFields(id), lines, 1)[0] ?? fieldKeys(['cpu'], lines, 1)[0] ?? '';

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

/**
 * Whether the heading of a result may take the keyboard focus (so the result is read out). It does when the focus is nowhere (the
 * pressed button is gone: Stop, Try again), or on a control of the panel (`inPanel`) that is still the one the check was started from
 * (`same`; a result that comes at once has no other) and nothing was typed since (`edited`). It never takes it from a control the
 * person moved to meanwhile, from a box they are typing in, or from a control outside the panel (a range button, a tab, a chart
 * button: a drag starts a check from wherever the focus is). A result that does not take the focus is said in the panel's quiet
 * line for screen readers instead (causeSaid).
 */
export function takesFocus(at: { body: boolean; inPanel: boolean; same: boolean; edited: boolean }): boolean {
  return at.body || (at.inPanel && at.same && !at.edited);
}

/** What a screen reader is told when a result came and the focus stayed where it was: the title and the time it is for. */
export function causeSaid(a: CauseAnswer, lastReadingMs: number | null, box: (ms: number) => string): string {
  return T.resultFor(causeTitle(a, lastReadingMs), box(a.startMs), box(a.endMs));
}

/**
 * True when the marks of a finding must go because the range shown has no such line. While the range is still being read (a long
 * range comes part by part, and a first part may not hold the counter) nothing is known yet, so the marks stay.
 */
export const causeMarkLost = (key: string, lines: Array<{ key: string }> | null | undefined, reading: boolean): boolean =>
  !reading && !!lines && !lines.some((l) => l.key === key);

export type TimesError = 'missing' | 'bad' | 'order' | 'outside';
export type TimesRead = { error: TimesError } | { startMs: number; endMs: number };
const MINUTE = 60_000;
const DAY = 24 * 3_600_000;

const clock = (ms: number, zone: string, date: boolean) => chartTime(ms, zone, { seconds: false, zone: false, date });
const dayOf = (ms: number, zone: string) => chartTime(ms, zone, { zone: false, time: false });
/** True when the range covers two days in the zone: the boxes and the times then say the day. */
export const rangeDated = (range: { startMs: number; endMs: number }, zone: string): boolean => dayOf(range.startMs, zone) !== dayOf(range.endMs, zone);
/** A moment as a time box holds it and as the page says it: "14:05", or "25 Dec 14:05" when the range covers two days or the moment is on another day than its end. */
export const causeBox = (ms: number, zone: string, range: { startMs: number; endMs: number }): string =>
  clock(ms, zone, rangeDated(range, zone) || dayOf(ms, zone) !== dayOf(range.endMs, zone));
/** A moment as a time only ("14:05"), for a list of readings. */
export const causeClock = (ms: number, zone: string): string => clock(ms, zone, false);

// "14:05", "14.05", "1405" or "905", with its day in front when the person wrote one: "25 Dec 14:05".
const TYPED = /^\s*(?:(\d{1,2})\s*([a-z]{3,})\.?\s+)?(\d{1,2})[:.]?(\d{2})\s*$/i;
const HAS_DAY = /[a-z]/i;
// The months as a person writes them: three letters or more of the name ("Dec", "Sept", "December").
const MONTH_NAMES = Array.from({ length: 12 }, (_, i) => new Intl.DateTimeFormat('en-GB', { month: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(2000, i, 1))).toLowerCase());
/** The months (1 to 12) a typed word can mean; none when it is not a month. */
const monthsOf = (word: string): number[] => MONTH_NAMES.flatMap((name, i) => (name.startsWith(word.toLowerCase()) ? [i + 1] : []));

/**
 * Every moment inside the range that a typed time can mean, latest first: the same wall time on each day the range touches (and the
 * day and month typed, when there are). 'bad' when the text is not a time; an empty list when the time is not on the chart.
 */
function typedMoments(text: string, zone: string, range: { startMs: number; endMs: number }): number[] | 'bad' {
  const m = TYPED.exec(text);
  if (!m || Number(m[3]) > 23 || Number(m[4]) > 59) return 'bad';
  const months = m[2] ? monthsOf(m[2]) : [];
  if (m[2] && !months.length) return 'bad';
  const hhmm = m[3].padStart(2, '0') + ':' + m[4];
  const out: number[] = [];
  const first = parseStamp(utcToWall(formatStamp(range.startMs), zone).slice(0, 10) + 'T00:00');
  if (!Number.isFinite(first)) return 'bad';
  for (let d = first + Math.ceil((range.endMs - range.startMs) / DAY) * DAY + DAY; d >= first - DAY; d -= DAY) {
    const wall = formatStamp(d).slice(0, 10) + 'T' + hhmm;
    const at = parseStamp(wallToUtc(wall, zone));
    if (!Number.isFinite(at) || at < range.startMs - MINUTE || at > range.endMs + MINUTE) continue;
    if (m[1] && (Number(wall.slice(8, 10)) !== Number(m[1]) || !months.includes(Number(wall.slice(5, 7))))) continue;
    if (!out.includes(at)) out.push(at);
  }
  return out;
}

/**
 * Reads the two time boxes against the range the charts show. A box holds a time as the person writes it ("14:05", or with its day,
 * "25 Dec 14:05"), in the chosen zone; a time means the latest moment on the chart with that time. The boxes hold whole minutes, so a
 * time within one minute of the range's edge is on the chart. The route refuses a wrong order and a time over 24 hours with one general
 * message, so the page checks first and says which: the order here, the length (MAX_WINDOW_MS) before it sends.
 */
export function readTimes(from: string, to: string, zone: string, range: { startMs: number; endMs: number }): TimesRead {
  if (!from.trim() || !to.trim()) return { error: 'missing' };
  const a = typedMoments(from, zone, range), b = typedMoments(to, zone, range);
  if (a === 'bad' || b === 'bad') return { error: 'bad' };
  if (!a.length || !b.length) return { error: 'outside' };
  const end = b[0];
  // Without a day, a To at or before From on a range of two days means From on the day before.
  const start = HAS_DAY.test(from) ? a[0] : a.find((x) => x < end) ?? a[0];
  if (start >= end) return { error: 'order' };
  // The typed minute is what is checked, also when the range starts some seconds into it; nothing after the range's end is asked.
  const endMs = Math.min(end, range.endMs);
  if (endMs <= start) return { error: 'order' };
  return { startMs: start, endMs };
}

/**
 * A time that starts before the first reading is shortened to it (owner decision D3c): the start to check instead (the minute that holds
 * the first reading, as the boxes hold whole minutes), or null when nothing is shortened. A time that ends before the first reading is left
 * as the person chose it.
 */
export function shortenedStart(startMs: number, endMs: number, firstMs: number): number | null {
  if (!Number.isFinite(firstMs)) return null;
  const first = Math.floor(firstMs / MINUTE) * MINUTE;
  return startMs < first && endMs - first >= MINUTE ? first : null;
}

/**
 * True when the page must say what was really checked (D3c): the time range the person chose starts before the first reading, and the
 * checked time starts at the first reading.
 */
export function causeShortened(checkedStartMs: number, chosenStartMs: number, firstMs: number | null): boolean {
  return firstMs !== null && Number.isFinite(firstMs) && Number.isFinite(chosenStartMs) && chosenStartMs < firstMs - MINUTE && Math.abs(checkedStartMs - firstMs) < MINUTE;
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
