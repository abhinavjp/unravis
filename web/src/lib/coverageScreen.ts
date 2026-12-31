import { forgetSession, readSessionToken } from './api';
import { COVERAGE_TEXT as T } from './copy/coverageScreenCopy';
import { formatStamp, parseStamp, type QuickRange, type Range } from './tracing/pickerModel';
import { noteRefused, reportedFetch } from './livenessCore';

/**
 * The coverage screen's client and pure rules (BL-1005). The answer is the one `blackbox_get_coverage` gives the command line and MCP,
 * served by POST /api/blackbox/{id}/coverage. Nothing here judges a recording: the states come from the answer and only get words.
 */

export type Status = 'recording' | 'behind' | 'quiet' | 'stopped' | 'not-recorded' | 'not-allowed' | 'cannot-tell';
export type WindowState = 'recorded' | 'partly' | 'not-recorded' | 'cannot-tell';

export interface TypeRow { type: string; status: Status; statusSay?: string; behindHostSeconds?: number; reason?: string }
export interface Stretch { from: string; to: string }
export interface WindowKind { type: string; state: WindowState; recordedMinutes: number; totalMinutes: number; missing?: Stretch[]; missingMore?: number; say: string }
/** `clampedToPull`: the window reached past the last pull of a saved copy, so it is judged up to that pull. */
export interface WindowResult { from: string; to: string; clampedToPull?: boolean; kinds: WindowKind[] }
export interface CoverageItem {
  name: string;
  /** Only for a copy pulled from a server: every state is then as of that pull. */
  copy?: { pulledThrough: string; say: string } | null;
  truncated?: boolean;
  clockAhead?: boolean;
  newest?: string | null;
  lagSeconds?: number | null;
  stale?: boolean;
  retainedFrom?: string | null;
  dataTypes?: TypeRow[];
  sql?: { verdict: string; code?: string; say?: string } | null;
  retention?: { keepDays?: number; maxGB?: number; earliest?: string | null; limitedBy?: string } | null;
  windows?: { maxWindowDays: number; earliest?: string | null; investigation?: WindowResult | null; comparison?: WindowResult | null; comparisonMissing?: string } | null;
}
export interface CoverageAnswer { now: string; items: CoverageItem[] }

export class CoverageError extends Error {
  readonly reason: string;
  constructor(message: string, reason: string) { super(message); this.reason = reason; }
}

export async function readCoverage(id: string, incident: Range, reference: Range | null): Promise<CoverageAnswer> {
  const token = readSessionToken();
  if (!token) throw new CoverageError(T.readError, 'no_session');
  const utc = (value: string) => value + ':00Z';
  const body = { from: utc(incident.start), to: utc(incident.end), ...(reference ? { compareFrom: utc(reference.start), compareTo: utc(reference.end) } : {}) };
  let response: Response;
  try {
    response = await reportedFetch(() => fetch('/api/blackbox/' + encodeURIComponent(id) + '/coverage', {
      method: 'POST', credentials: 'same-origin', headers: { 'X-Audit-Token': token, 'Content-Type': 'application/json' }, body: JSON.stringify(body)
    }));
  } catch {
    throw new CoverageError(T.readError, 'offline');
  }
  if (response.status === 401) { noteRefused(); forgetSession(); }
  if (!response.ok) {
    const refused = (await response.json().catch(() => ({}))) as { error?: string; reason?: string };
    throw new CoverageError(refused.error ?? T.readError, refused.reason ?? 'unreadable');
  }
  return (await response.json()) as CoverageAnswer;
}

/** The rows of the screen, in order. A kind the answer does not name shows as "cannot tell"; it is never left out. */
export const ROW_TYPES = ['host_metrics', 'processes', 'events', 'sql', 'iis_log', 'queue', 'services', 'redis', 'mongo'] as const;

/** Why a kind was not recorded (BL-1061): the sentence the command line gives, with its tool name said in the screen's words. */
export const typeReason = (row: TypeRow | undefined): string => (row?.reason ?? '').replace(/ blackbox_get_status with area \w+ says which\.$/, ' The Blackbox status says which.');

export type Tone = 'good' | 'idle' | 'warn' | 'bad';
export interface Chip { word: string; mark: string; tone: Tone }

const CHIPS: Record<Status | 'unreliable' | 'recorded', Chip> = {
  recording: { word: T.recording, mark: '✓', tone: 'good' },
  recorded: { word: T.recorded, mark: '✓', tone: 'good' },
  quiet: { word: T.quiet, mark: '○', tone: 'idle' },
  unreliable: { word: T.unreliable, mark: '▲', tone: 'warn' },
  behind: { word: T.behind, mark: '▲', tone: 'warn' },
  stopped: { word: T.stopped, mark: '■', tone: 'idle' },
  'not-recorded': { word: T.notRecorded, mark: '—', tone: 'idle' },
  'not-allowed': { word: T.notReadable, mark: '×', tone: 'bad' },
  'cannot-tell': { word: T.cannotTell, mark: '?', tone: 'warn' }
};

export function duration(seconds: number): string {
  const n = (value: number, unit: string) => value + ' ' + unit + (value === 1 ? '' : 's');
  if (seconds >= 3600) return n(Math.floor(seconds / 3600), 'hour');
  if (seconds >= 60) return n(Math.floor(seconds / 60), 'minute');
  return n(Math.max(0, Math.floor(seconds)), 'second');
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/** "6 Dec 14:02 UTC"; the year is added only when it is not the year of `nowIso`. */
export function stamp(iso: string, nowIso: string): string {
  const d = new Date(iso);
  const year = d.getUTCFullYear() === new Date(nowIso).getUTCFullYear() ? '' : ' ' + d.getUTCFullYear();
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}${year} ${d.toISOString().slice(11, 16)} UTC`;
}

/** The chip of the "Right now" column. */
export function nowChip(item: CoverageItem, row: TypeRow | undefined): Chip & { note: string } {
  if (!row) return { ...CHIPS['cannot-tell'], note: '' };
  if (item.clockAhead && (row.status === 'recording' || row.status === 'behind' || row.status === 'quiet')) return { ...CHIPS.unreliable, note: T.clockNote };
  const chip = CHIPS[row.status] ?? CHIPS['cannot-tell'];
  const word = row.status === 'behind' && row.behindHostSeconds ? T.behindBy(duration(row.behindHostSeconds)) : chip.word;
  return { ...chip, word, note: row.statusSay ?? '' };
}

/** A window cell. `gaps` is set only for a partly recorded window, whose missing stretches can be opened. */
export function windowChip(item: CoverageItem, row: TypeRow | undefined, kind: WindowKind | undefined): Chip & { note: string; gaps: Stretch[] | null } {
  if (!kind) return { ...CHIPS['cannot-tell'], note: '', gaps: null };
  // A window cell never says more than the "Right now" cell of its row: wrong clock, or a row that cannot be told.
  const rightNow = nowChip(item, row);
  if (rightNow.word === T.unreliable) return { ...CHIPS.unreliable, note: T.clockNote, gaps: null };
  if (row?.status === 'cannot-tell' && kind.state !== 'recorded') return { ...CHIPS['cannot-tell'], note: rightNow.note, gaps: null };
  if (kind.state === 'partly') {
    const gaps = kind.missing ?? [];
    return { word: T.partly(gaps.length + (kind.missingMore ?? 0)), mark: '▲', tone: 'warn', note: T.minutes(kind.recordedMinutes, kind.totalMinutes), gaps };
  }
  return { ...(CHIPS[kind.state] ?? CHIPS['cannot-tell']), note: kind.say, gaps: null };
}

export interface Headline { tone: Tone; mark: string; text: string; hint?: string; retry?: boolean }

export function headline(item: CoverageItem, now: string): Headline {
  const live = liveHeadline(item, now);
  // A saved copy says so first. What was wrong when it was pulled stays, as the second line; an empty, cut or untrusted read keeps its own words.
  if (!item.copy || live.retry || item.clockAhead || (!item.newest && !item.retainedFrom)) return live;
  const wrong = !item.stale && (live.tone === 'warn' || live.tone === 'bad');
  return { tone: wrong ? live.tone : 'idle', mark: '■', text: item.copy.say, hint: wrong ? T.copyProblem(live.text) : T.copyHint };
}

function liveHeadline(item: CoverageItem, now: string): Headline {
  const age = item.lagSeconds ?? 0;
  const cut: Headline = { tone: 'warn', mark: '▲', text: T.cutShort, hint: T.cutShortHint, retry: true };
  if (!item.newest && !item.retainedFrom) return item.truncated ? cut : { tone: 'idle', mark: '○', text: T.never, hint: T.neverHint };
  if (item.clockAhead) return { tone: 'warn', mark: '▲', text: T.clock(item.name), hint: T.clockHint };
  if (item.truncated) return cut;
  if (item.stale && item.newest) return { tone: 'idle', mark: '■', text: T.stoppedSince(duration(age), stamp(item.newest, now)), hint: T.stoppedHint };
  const verdict = item.sql?.verdict ?? '';
  const refused: Record<string, string> = { 'needs-grant': T.sqlNeedsGrant, 'too-many-rights': T.sqlTooMany, denied: T.sqlDenied };
  if (item.sql?.code === 'login-failed') return { tone: 'bad', mark: '×', text: T.sqlSignIn };
  if (refused[verdict]) return { tone: 'bad', mark: '×', text: refused[verdict] };
  const behind = (item.dataTypes ?? []).find((row) => row.status === 'behind');
  if (behind) return { tone: 'warn', mark: '▲', text: T.behindHeadline(T.typeName(behind.type), duration(behind.behindHostSeconds ?? 0)), hint: T.behindHint };
  if (verdict === 'not-reported') return { tone: 'warn', mark: '?', text: T.sqlUnknown, hint: T.sqlUnknownHint };
  if (verdict === 'not-recording') return { tone: 'warn', mark: '▲', text: T.sqlOff, hint: T.sqlOffHint };
  if (verdict === 'not-installed') return { tone: 'good', mark: '✓', text: T.sqlAbsent(item.name) };
  return { tone: 'good', mark: '✓', text: T.fresh(duration(age)) };
}

/**
 * The headline when the windows come from a case: a good "right now" must not sit over a case window that has holes,
 * so it says what the cells below say (BL-AUD-079). Anything that is already wrong, and a saved copy, keep their own words.
 */
export function caseHeadline(item: CoverageItem, now: string): Headline {
  const live = headline(item, now);
  if (live.tone !== 'good' || item.copy) return live;
  if (item.windows?.comparisonMissing) return { tone: 'warn', mark: '▲', text: T.noComparisonHeadline };
  if (item.windows?.investigation?.kinds.some((k) => k.state === 'partly')) return { tone: 'warn', mark: '▲', text: T.gapHeadline, hint: T.gapHeadlineHint };
  return live;
}

/** What the answer says after the person pressed Refresh (BL-AUD-079). */
export function checkedNote(item: CoverageItem): string {
  if (item.copy) return T.checkedCopy;
  if (!item.newest) return T.checked;
  const ago = duration(item.lagSeconds ?? 0);
  return item.stale ? T.checkedStopped(ago) : T.checkedNewest(ago);
}

/** The note under the SQL row's name, or null when SQL records, is not judged, or the whole recorder stopped. */
export function sqlRowNote(item: CoverageItem): { cause: string; details?: string } | null {
  if (item.stale || !item.sql) return null;
  if (item.sql.code !== 'login-failed' && item.sql.verdict === 'not-installed') return { cause: T.sqlRowAbsent(item.name) };
  const note = T.sqlRow(item.sql.code === 'login-failed' ? 'login-failed' : item.sql.verdict);
  return note ? { cause: note.cause, ...(sqlCommandHelps(item) && note.details ? { details: note.details } : {}) } : null;
}

/** True when running the read-only sql-status command on that computer helps. */
export const sqlCommandHelps = (item: CoverageItem): boolean =>
  ['needs-grant', 'too-many-rights', 'denied', 'not-reported', 'not-recording'].includes(item.sql?.verdict ?? '') || item.sql?.code === 'login-failed';

export function retentionLine(item: CoverageItem, now: string): string {
  const r = item.retention;
  // A recording opened from a folder reports no keep settings: say how far back it goes and nothing more.
  const oldest = item.retainedFrom ?? item.windows?.earliest;
  if (!r) return oldest ? T.goBack(stamp(oldest, now)) : '';
  const kept = r.keepDays ? T.kept(r.keepDays) : '';
  if (!r.earliest) return [kept, T.nothingYet].filter(Boolean).join(' ');
  const why = r.limitedBy === 'size' ? (r.maxGB ? T.limitedSize(r.maxGB) : '') : r.limitedBy === 'recording-started' ? T.limitedStart : r.limitedBy === 'unknown' ? T.limitedUnknown : '';
  return [kept, T.goBack(stamp(r.earliest, now)), why].filter(Boolean).join(' ');
}

/** The last 24 hours, up to the whole minute now. */
export function lastDay(nowMs: number): Range {
  const end = Math.floor(nowMs / 60_000) * 60_000;
  return { start: formatStamp(end - 86_400_000), end: formatStamp(end) };
}

export function quickRanges(nowMs: number, maxDays: number): QuickRange[] {
  const end = Math.floor(nowMs / 60_000) * 60_000;
  const lengths: Array<[string, string, number]> = [['15m', T.q15m, 15], ['1h', T.q1h, 60], ['4h', T.q4h, 240], ['24h', T.q24h, 1440], ['7d', T.q7d, 10080], ['30d', T.q30d, 43200]];
  return lengths.map(([id, label, minutes]) => ({ id, label, range: minutes > maxDays * 1440 ? null : { start: formatStamp(end - minutes * 60_000), end: formatStamp(end) },
    ...(minutes > maxDays * 1440 ? { why: T.tooLong(maxDays) } : {}) }));
}

/** Why the windows cannot be read, or '' when they can. */
export function windowProblem(incident: Range, reference: Range | null, maxDays: number): string {
  const bad = (w: Range) => {
    const from = parseStamp(w.start);
    const to = parseStamp(w.end);
    return !(to > from) || to - from > maxDays * 86_400_000;
  };
  return bad(incident) || (reference && bad(reference)) ? T.windowError(maxDays) : '';
}

/** The windows a case holds, from its saved workspace. Null when it has no investigation window. */
export function caseWindows(saved: unknown): { incident: Range; reference: Range | null } | null {
  const w = (saved ?? {}) as Record<string, unknown>;
  const pair = (a: unknown, b: unknown): Range | null => typeof a === 'string' && typeof b === 'string' && parseStamp(a.slice(0, 16)) < parseStamp(b.slice(0, 16))
    ? { start: a.slice(0, 16), end: b.slice(0, 16) } : null;
  const incident = pair(w.incidentStart, w.incidentEnd);
  return incident ? { incident, reference: pair(w.referenceStart, w.referenceEnd) } : null;
}

export const sameRange = (a: Range | null, b: Range | null): boolean => (!a && !b) || (!!a && !!b && a.start === b.start && a.end === b.end);

/** A window moved back by one day, for "Add a comparison period". */
export function dayBefore(w: Range): Range {
  return { start: formatStamp(parseStamp(w.start) - 86_400_000), end: formatStamp(parseStamp(w.end) - 86_400_000) };
}
