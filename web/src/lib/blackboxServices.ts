/**
 * The "Windows services" lane of the Blackbox charts (BL-1008 P-11), with no DOM: the state words and their looks, the rows built
 * from the series answer (the `services.<name>.state` lines, `serviceChanges`, `serviceNotes` and the group cover's unread names),
 * the marks, the status line and every sentence the lane shows. The words are the approved prototype's
 * (web/prototype/blackbox-charts-services-PROTOTYPE.html, approved 27 Dec 2026, cmsg_01DwkXosespyiK2P96Piv7XHEtX6h8byKgMfGriH57seVx).
 *
 * A state is a word, never a bare number: Windows' own number is only given in a tooltip next to its word. A time with no reading is
 * a gap, drawn as a gap, never as stopped; "could not be read" and "not installed" have their own looks. The CLI
 * (`unravis blackbox series --group services`, `unravis blackbox events`), MCP (`blackbox_get_series`, `blackbox_get_events`) and
 * Code mode read the same answer.
 */
import { chartTime } from './chartTime';
import type { SeriesAnswer } from './blackboxSeries';

/* ------------------------------------------------------------------ words and looks */

/** The recorder's state words (internal/blackbox/services_model.go ServiceStateWord), by Windows' number. */
export const STATE_WORDS: Readonly<Record<number, string>> = { 0: 'not installed', 1: 'stopped', 2: 'starting', 3: 'stopping', 4: 'running', 5: 'resuming', 6: 'pausing', 7: 'paused' };
/** What each state means, said once, in the legend's details. */
export const STATE_MEANS: Readonly<Record<number, string>> = {
  4: 'Windows reports it is running.',
  1: 'Windows reports it is stopped. The stop code is what Windows recorded.',
  2: 'Windows is starting it.',
  3: 'Windows is stopping it.',
  5: 'It is coming back from a pause.',
  6: 'It is being paused.',
  7: 'Someone paused it. It still runs, but takes no work.',
  0: 'It was here earlier in this recording and is gone now.'
};
/** The look of each piece of a bar: the colour token, the pattern, and the key the stylesheet draws it by. Never colour alone. */
export const STATE_LOOKS: Readonly<Record<string, { colour: string; pattern: string }>> = {
  4: { colour: '--tone-ok', pattern: 'solid' },
  1: { colour: '--bad', pattern: 'solid, stronger' },
  2: { colour: '--state-rising', pattern: 'slants up' },
  5: { colour: '--state-rising', pattern: 'slants up' },
  3: { colour: '--state-falling', pattern: 'slants down' },
  6: { colour: '--state-falling', pattern: 'slants down' },
  7: { colour: '--warn', pattern: 'upright bars' },
  0: { colour: '--pending', pattern: 'dotted outline, no fill' },
  gap: { colour: '--idle-line', pattern: 'thin hatch, no fill' },
  unread: { colour: '--warn', pattern: 'cross hatch, dashed outline' }
};
export const GAP_WORD = 'no reading';
export const UNREAD_WORD = 'could not be read';
/** The word of a piece: a state number, null for a gap, or "unread". */
export const pieceWord = (s: number | null | 'unread'): string => (s === null ? GAP_WORD : s === 'unread' ? UNREAD_WORD : STATE_WORDS[s] ?? GAP_WORD);
/** The tooltip of a piece: the word first, Windows' number only beside it. */
export const pieceTip = (s: number | null | 'unread'): string =>
  s === null ? GAP_WORD + ': no reading for this time, never stopped' : s === 'unread' ? UNREAD_WORD + ': the recorder was refused, never stopped' : STATE_WORDS[s] + " (Windows' state number " + s + ')';
export const pieceKey = (s: number | null | 'unread'): string => (s === null ? 'gap' : String(s));

/** What the marks and the "no reading" pieces mean, in the legend's details. */
export const LEGEND_EXTRA: Readonly<Record<string, [string, string]>> = {
  gap: ['no reading', 'No reading for this time. The state is not known, so nothing is drawn.'],
  unread: ['could not be read', 'The recorder tried and was refused. This is not stopped.'],
  change: ['change', 'A small diamond above the bar where the state changed. Select it for the time.'],
  restart: ['restart', 'A teal turn arrow above the bar: the service restarted. A pause and resume is not a restart.'],
  group: ['grouped', 'Changes too close to draw apart. The number says how many; teal when one is a restart. Select it to zoom in.']
};
/** The legend's order of the pieces. */
export const LEGEND_ORDER = ['4', '1', '2', '3', '6', '7', '5', '0', 'gap', 'unread'];

/** Stop codes: the number Windows kept when the service stopped (D-4), said plainly. */
export const STOP_CODES: Readonly<Record<number, string>> = {
  0: 'Windows recorded no error when it stopped.',
  1: 'An error. Windows only says "it failed"; the service\'s own log says why.',
  3: 'An error: a file or folder the service needs was not found.',
  1067: 'An error: the program ended unexpectedly, as in a crash.'
};
const STOP_SHORT: Readonly<Record<number, string>> = { 0: 'Windows recorded no error', 1: 'a failure', 3: 'a missing file or folder', 1067: 'a crash' };
export const codeMeaning = (x: number): string => STOP_CODES[x] ?? 'Not 0, so it stopped on an error.';
export const codeShort = (x: number): string => 'Stop code ' + x + ': ' + (STOP_SHORT[x] ?? 'an error') + '.';

export const SV_TEXT = {
  title: 'Windows services',
  helpLabel: 'About Windows services',
  helpTitle: 'About this chart',
  help1: 'One bar per Windows service. The word in the bar is its state.',
  help2: 'Read every 15 seconds. A change happened between that reading and the one before.',
  help3: 'Stop code: the number Windows keeps when a service stops. 0 means Windows recorded no error.',
  helpMore: 'More',
  helpMore1: 'Restart: counted since the recorder last started. A pause and resume is not one. A very fast restart can be missed.',
  helpMore2: 'No reading means the state is not known. It is never drawn as stopped.',
  helpMore3: 'A very short state is drawn 3 px wide so it stays visible. Its details give the real times.',
  helpMore4: "To watch another service, run the recorder's own command on the server, with the exact name:",
  gotIt: 'Got it',
  addCommand: 'unravis-blackbox config set services.watch add <name>',
  onlyChanged: 'Only changed services',
  showAll: 'Show all services',
  showing: (n: number, m: number) => 'Showing ' + n + ' of ' + m + ' services: the ones that changed.',
  noneChanged: (range: string) => 'No service changed in ' + range + '.',
  countsSay: (n: number, ch: number, st: number, cut = false) => n + ' services watched, ' + (cut ? 'at least ' : '') + ch + ' changed state in this range, ' + st + ' stopped now',
  watched: (n: number) => n + ' watched',
  changed: (n: number, cut = false) => (cut ? 'at least ' : '') + n + ' changed',
  stoppedNow: (n: number) => n + ' stopped now',
  laneLabel: 'One bar per service',
  barLabel: (name: string, range: string) => name + ' over ' + range,
  unreadPart: 'Could not be read at times',
  unreadAll: 'could not be read in this range',
  unreadAllLabel: (name: string) => name + ': could not be read in this range. Show why',
  legendLabel: 'What the bars mean',
  details: 'Details',
  closeDetails: 'Close details',
  codeQ: (x: number) => 'What stop code ' + x + ' means',
  codeHead: (x: number) => 'Stop code ' + x,
  codeSub: 'The number Windows keeps when a service stops.',
  events: (clock: string) => 'Windows events near ' + clock,
  status: 'Open Blackbox status',
  zoom: (a: string, b: string) => 'Zoom to ' + a + ' to ' + b,
  zoomed: (a: string, b: string) => 'Zoomed to ' + a + ' to ' + b,
  changesSummary: (n: number, cut = false) => 'All changes (' + (cut ? 'newest ' : '') + n + ')',
  /** serviceChangesTruncated: the series route kept only the newest 100 changes of the range (bbServiceChangesMax). */
  truncated: (n: number) => 'Showing the newest ' + n + ' changes. Older changes in this range are not listed: zoom in to a shorter range to see them.',
  colTime: (zone: string) => 'Time (' + zone + ')',
  colService: 'Service', colChange: 'Change', colRestart: 'Restart', colCode: 'Stop code',
  yes: 'yes', no: 'no', none: '—',
  cmdSummary: 'Use it from the command line',
  cmdNote: 'The same bars as numbers, plus the list of changes and the notes on services not found or left out.',
  copy: 'Copy', copied: 'Copied', notCopied: 'Not copied: text selected',
  emptyHead: 'None of the watched services is installed on this server.',
  emptyText: 'You can add one.',
  howTo: 'How to add a service',
  howToText: "Run the recorder's own command on the server, with the exact service name:",
  howToMax: 'At most 8 added names.',
  notRecordedHead: 'Not recorded on this server.',
  notRecordedText: 'The recorder here is older, or this recording is turned off.',
  loading: 'Reading the recording…',
  errorHead: 'The recording could not be read.',
  errorText: (tries: number) => (tries ? 'Tried ' + (tries + 1) + ' times. ' : '') + 'The recording itself is safe.' + (tries ? ' Blackbox status shows whether the recorder is running.' : ' Try again.'),
  retry: 'Try again',
  keyboard: 'Tab reaches each service and each mark. Left and Right move between marks. Enter shows details.',
  notFound: (names: string[]) => 'Added to the watch list, but not on this server: ' + names.join(', ') + '.',
  leftOut: (names: string[]) => 'Left out because more than 16 matched: ' + names.join(', ') + '.',
  gapNote: (a: string, b: string) => 'No reading ' + a + ' to ' + b + ' for every service. Drawn as a gap, never as stopped.',
  drawnWider: '(drawn wider to stay visible)'
} as const;

/** The three doors that read the same lane (Parity). */
/** Where the lane takes its phone layout (the prototype's 390 px window), and where the pop-up hands "Only changed services" to it. */
export const SV_NARROW = '(max-width: 600px)';
export const SV_DOORS: ReadonlyArray<[string, string]> = [['Command line', 'unravis blackbox series --group services'], ['AI tools (MCP)', 'blackbox_get_series'], ['Code mode', 'unravis.blackbox_get_series']];

/* ------------------------------------------------------------------ names */

const FRIENDLY: Readonly<Record<string, string>> = {
  W3SVC: 'IIS web sites', WAS: 'IIS process activation (app pools)', MSSQLSERVER: 'SQL Server (default instance)', SQLSERVERAGENT: 'SQL Server Agent (default instance)',
  REDIS: 'Redis', MONGODB: 'MongoDB', UNRAVISBLACKBOX: 'Unravis Blackbox recorder', UNRAVISBLACKBOXSQL: 'Unravis Blackbox SQL reader', UNRAVISKEEPER: 'Unravis Keeper'
};
const own = (rec: Readonly<Record<string, string>>, k: string): string | undefined => (Object.prototype.hasOwnProperty.call(rec, k) ? rec[k] : undefined);
/** A long instance name in a row's plain name keeps its first and last 9 letters; the title and the details keep it whole. */
const inst = (x: string, whole: boolean) => (whole || x.length <= 20 ? x : x.slice(0, 9) + '…' + x.slice(-9));
/** The plain name of a default service (the series route's own table, bbServiceLabel), or '' for a name the owner added. */
export function plainName(name: string, whole = false): string {
  const up = name.toUpperCase();
  const f = own(FRIENDLY, up);
  if (f) return f;
  if (up.startsWith('MSSQL$') && name.length > 6) return 'SQL Server instance ' + inst(name.slice(6), whole);
  if (up.startsWith('SQLAGENT$') && name.length > 9) return 'SQL Server Agent for instance ' + inst(name.slice(9), whole);
  if (up.startsWith('MEMURAI')) return 'Memurai (Redis for Windows)';
  if (up.startsWith('REDIS')) return 'Redis';
  return '';
}
export const serviceLabel = (name: string): string => plainName(name) || name;
/** "IIS web sites (W3SVC)": the row's title and the details, whole. */
export function fullName(name: string): string {
  const p = plainName(name, true);
  return p && p.toLowerCase() !== name.toLowerCase() ? p + ' (' + name + ')' : name;
}
/** The details' head: the plain name and the Windows name beside it. */
export function headParts(name: string): { plain: string; windows: string } {
  const p = plainName(name, true);
  return p && p.toLowerCase() !== name.toLowerCase() ? { plain: p, windows: name } : { plain: name, windows: '' };
}
/** A long name cut in the middle, so its start and its end both show. */
export const midCut = (s: string, max: number): string => (s.length <= max ? s : s.slice(0, Math.ceil((max - 1) / 2)) + '…' + s.slice(s.length - Math.floor((max - 1) / 2)));
/** The row's own name: a plain name, or the Windows name cut in the middle. */
export const rowName = (name: string, narrow: boolean): string => (plainName(name) ? serviceLabel(name) : midCut(name, narrow ? 34 : 30));

/* ------------------------------------------------------------------ the rows */

export interface SvcChange { t: number; s: number; from: number | null; restart: boolean; exit?: number; down?: number }
export interface SvcSeg { a: number; b: number; s: number | null }
export interface SvcRow { name: string; segs: SvcSeg[]; changes: SvcChange[]; unread: '' | 'part' | 'all'; exitNow?: number }
export interface ServicesModel {
  kind: 'ok' | 'empty' | 'not-recorded';
  rows: SvcRow[];
  notFound: string[];
  leftOut: string[];
  /** A run with no reading of any service inside the window (the recording's own gap), or null. */
  gap: [number, number] | null;
  /** The series route listed only the newest 100 changes (serviceChangesTruncated): counts made from the changes are lower bounds. */
  truncated: boolean;
  startMs: number;
  endMs: number;
}

/** A change entry of the series answer (internal/server/blackbox_series_services.go bbServiceChange). */
export interface ServiceChangeEntry { t: string; service: string; state: number; from?: number; restart?: boolean; exitCode?: number; recordId?: string }
export interface ServiceNotesEntry { notFound?: string[]; leftOut?: string[] }

const isState = (v: unknown): v is number => typeof v === 'number' && Number.isInteger(v) && v >= 0 && v <= 7;
/** The change list when it has the documented shape; anything else is left out, never guessed. */
export function readServiceChanges(v: unknown): ServiceChangeEntry[] | undefined {
  if (!Array.isArray(v)) return undefined;
  return v.filter((c): c is ServiceChangeEntry => !!c && typeof c === 'object' && typeof c.t === 'string' && Number.isFinite(Date.parse(c.t)) && typeof c.service === 'string' && isState(c.state))
    .map((c) => ({ t: c.t, service: c.service, state: c.state, ...(isState(c.from) ? { from: c.from } : {}), ...(typeof c.restart === 'boolean' ? { restart: c.restart } : {}),
      ...(typeof c.exitCode === 'number' && Number.isFinite(c.exitCode) ? { exitCode: c.exitCode } : {}), ...(typeof c.recordId === 'string' ? { recordId: c.recordId } : {}) }));
}
export function readServiceNotes(v: unknown): ServiceNotesEntry | undefined {
  if (!v || typeof v !== 'object' || Array.isArray(v)) return undefined;
  const names = (x: unknown) => (Array.isArray(x) ? x.filter((n): n is string => typeof n === 'string') : []);
  const o = v as Record<string, unknown>;
  return { notFound: names(o.notFound), leftOut: names(o.leftOut) };
}

const lower = (s: string) => s.toLowerCase();
/** Where one point's reading run is broken: no reading for longer than this is a gap. */
const gapLimit = (intervalMs: number, bucketMs: number) => Math.max(2.5 * intervalMs, bucketMs + intervalMs);

/** The pieces of one bar: the state read in each point, split at the change times, with a gap wherever nothing was read. */
function segments(points: number[][], changes: SvcChange[], startMs: number, endMs: number, bucketMs: number, intervalMs: number): SvcSeg[] {
  const out: SvcSeg[] = [];
  const push = (a: number, b: number, s: number | null) => {
    a = Math.max(a, startMs); b = Math.min(b, endMs);
    if (b <= a) return;
    const p = out[out.length - 1];
    if (p && p.s === s && p.b >= a) p.b = Math.max(p.b, b);
    else out.push({ a, b, s });
  };
  const limit = gapLimit(intervalMs, bucketMs);
  const pts = points.filter((p) => Number.isFinite(p[0]) && Number.isFinite(p[1])).sort((x, y) => x[0] - y[0]);
  let cursor = startMs;
  for (let i = 0; i < pts.length; i++) {
    const p = pts[i], t0 = p[0];
    const next = pts[i + 1];
    const own = t0 + bucketMs;
    // A point reaches the next one when the hole between them is shorter than a gap; else it ends at its own bucket's end.
    // The last point reaches the window's end the same way, and the first one reaches back to its start: a hole shorter than a
    // gap at either end is drawn with the state next to it, as the prototype draws a bar from edge to edge.
    const t1 = next ? (next[0] - own <= limit ? next[0] : own) : endMs - own <= limit ? endMs : Math.min(own, endMs);
    if (t0 - cursor > limit) push(cursor, t0, null);
    const first = p.length >= 6 ? p[4] : p[1], last = p.length >= 6 ? p[5] : p[1];
    const inside = changes.filter((c) => c.t >= t0 && c.t < t1);
    let cur = inside.length ? inside[0].from ?? first : first, a = i === 0 && t0 - cursor <= limit ? cursor : t0;
    for (const c of inside) { push(a, c.t, cur); cur = c.s; a = c.t; }
    if (!inside.length && first !== last) { const mid = (t0 + Math.min(own, t1)) / 2; push(a, mid, first); a = mid; cur = last; }
    push(a, t1, isState(cur) ? cur : last);
    cursor = t1;
  }
  if (pts.length && endMs - cursor > limit) push(cursor, endMs, null);
  if (!pts.length) push(startMs, endMs, null);
  return out;
}

/** The lane from one series answer. `startMs` and `endMs` are the window on screen. */
export function servicesModel(a: SeriesAnswer & { serviceChanges?: ServiceChangeEntry[]; serviceChangesTruncated?: boolean; serviceNotes?: ServiceNotesEntry }, startMs: number, endMs: number): ServicesModel {
  const cover = a.groups.find((g) => g.group === 'services');
  const stateLines = a.lines.filter((l) => l.group === 'services' && l.key.endsWith('.state'));
  const notes = a.serviceNotes ?? {};
  const notFound = notes.notFound ?? [], leftOut = notes.leftOut ?? [];
  const base = { notFound, leftOut, startMs, endMs, truncated: a.serviceChangesTruncated === true };
  // A recorder that found none of the watched services (and has no added name) writes no block, and its readings say the group does
  // not apply here: the route lists "services" in notHere (BL-1173). That is "none installed", not "not recorded" (BL-1008f). An older
  // recorder or app never says it.
  const recorded = (cover?.read ?? 0) > 0 || (a.notHere ?? []).includes('services') || stateLines.length > 0 || notFound.length > 0 || leftOut.length > 0;
  if (!recorded) return { kind: 'not-recorded', rows: [], gap: null, ...base };
  const bucketMs = Math.max(1, a.bucketSeconds) * 1000, intervalMs = Math.max(1, a.intervalSeconds || 15) * 1000;
  const byName = new Map<string, SvcChange[]>();
  const sorted = (a.serviceChanges ?? []).map((c) => ({ c, t: Date.parse(c.t) })).sort((x, y) => x.t - y.t);
  for (const { c, t } of sorted) {
    const k = lower(c.service);
    if (!byName.has(k)) byName.set(k, []);
    const list = byName.get(k)!;
    // "from" is left out when the state did not change (stopped and started between two readings); it is the state itself then.
    const prev = list[list.length - 1];
    const from = c.from ?? (c.restart !== undefined ? c.state : prev ? prev.s : null);
    const ch: SvcChange = { t, s: c.state, from, restart: c.restart === true, ...(c.state === 1 && c.exitCode !== undefined ? { exit: c.exitCode } : {}) };
    if (ch.restart && ch.from !== ch.s) { const st = list.filter((x) => x.s === 1).pop(); if (st) ch.down = t - st.t; }
    list.push(ch);
  }
  const unread = new Set((cover?.unread ?? []).map(lower));
  const rows: SvcRow[] = stateLines.map((l) => {
    const name = l.key.slice('services.'.length, -'.state'.length);
    const changes = byName.get(lower(name)) ?? [];
    const segs = segments(l.points as number[][], changes, startMs, endMs, bucketMs, intervalMs);
    const exitNow = changes.filter((c) => c.s === 1).map((c) => c.exit).pop();
    return { name, segs, changes, unread: unread.has(lower(name)) ? 'part' as const : '' as const, ...(exitNow !== undefined ? { exitNow } : {}) };
  });
  const charted = new Set(rows.map((r) => lower(r.name)));
  for (const n of cover?.unread ?? []) if (!charted.has(lower(n))) rows.push({ name: n, segs: [], changes: [], unread: 'all' });
  if (!rows.length) return { kind: 'empty', rows: [], gap: null, ...base };
  // The recording's own gap: a run of no reading for every service.
  const g = a.gaps.map((x) => [Date.parse(x.from), Date.parse(x.to)] as [number, number]).filter(([x, y]) => Number.isFinite(x) && Number.isFinite(y) && x < endMs && y > startMs).sort((x, y) => (y[1] - y[0]) - (x[1] - x[0]))[0];
  return { kind: 'ok', rows, gap: g ? [Math.max(g[0], startMs), Math.min(g[1], endMs)] : null, ...base };
}

/* ------------------------------------------------------------------ what the lane says */

export interface SvcContext {
  /** The IANA zone every time on screen is in. */
  zone: string;
  /** "London time", "UTC". */
  zoneShort: string;
  startMs: number;
  endMs: number;
  /** "the last hour", "the last 6 hours", "this zoomed part". */
  range: string;
  /** The bar's width in pixels, for the 3 px pieces. */
  barPx: number;
  /** The width the marks are spaced on (marks closer than 24 px are one): the prototype's rule, from the lane's width. Default barPx;
   * never wider than barPx, so two marks drawn closer than 24 px on the real bar are always one. */
  markPx?: number;
  /** The change list was cut to its newest entries (serviceChangesTruncated): a count made from it says "at least". */
  cut?: boolean;
  narrow: boolean;
}
export const clock = (ms: number, zone: string, secs = false): string => chartTime(ms, zone, { seconds: secs, zone: false, date: false });
/** " (13:02:15 UTC)", " (same as UTC)", or nothing when the times are in UTC. */
export function utcPart(ms: number, zone: string): string {
  if (zone === 'UTC') return '';
  const here = chartTime(ms, zone, { zone: false }), utc = chartTime(ms, 'UTC', { zone: false });
  return here === utc ? ' (same as UTC)' : ' (' + clock(ms, 'UTC', true) + ' UTC)';
}
/** How long something lasted: seconds under a minute, minutes up to two hours, then hours and minutes. */
export function duration(ms: number): string {
  const m = ms / 60_000;
  return m < 1 ? Math.round(m * 60) + ' seconds' : m < 120 ? Math.round(m) + (Math.round(m) === 1 ? ' minute' : ' minutes') : Math.floor(m / 60) + ' h ' + Math.round(m % 60) + ' min';
}
export const times = (n: number): string => (n === 1 ? 'once' : n + ' times');
const LONG_DOWN = 2 * 60_000;

export const inWindow = (ctx: SvcContext, t: number): boolean => t >= ctx.startMs && t <= ctx.endMs;
export const changesIn = (ctx: SvcContext, r: SvcRow): SvcChange[] => r.changes.filter((c) => inWindow(ctx, c.t));
export function stateAt(r: SvcRow, t: number): number | null {
  for (const g of r.segs) if (t >= g.a && t < g.b) return g.s;
  return r.segs.length ? r.segs[r.segs.length - 1].s : null;
}
export const nowState = (r: SvcRow): number | null | 'unread' => (r.unread === 'all' ? 'unread' : r.segs.length ? r.segs[r.segs.length - 1].s : null);

/** Rows: stopped now first, then the services that changed (first change first), then the rest by name. */
export function orderRows(ctx: SvcContext, rows: SvcRow[], onlyChanged: boolean): SvcRow[] {
  const rank = (v: SvcRow) => (nowState(v) === 1 ? 0 : changesIn(ctx, v).length ? 1 : v.unread ? 2 : 3);
  let r = rows.slice().sort((a, b) => rank(a) - rank(b) || (rank(a) === 1 ? changesIn(ctx, a)[0].t - changesIn(ctx, b)[0].t : 0) || serviceLabel(a.name).localeCompare(serviceLabel(b.name)));
  if (onlyChanged) r = r.filter((v) => changesIn(ctx, v).length || nowState(v) === 1);
  return r;
}

/** A change time that moved with the state the same and no restart counted: Windows changed the state and changed it back between
 * two readings (paused and resumed, or started and stopped again). The series route then sends restart false and no "from". */
const backAgain = (c: SvcChange) => !c.restart && c.from === c.s;
const backWord = (c: SvcChange) => 'left ' + STATE_WORDS[c.s] + ' and came back between two readings';
export function changeWord(c: SvcChange): string {
  if (c.restart && c.from === c.s) return 'restarted between two readings';
  if (backAgain(c)) return backWord(c);
  const to = STATE_WORDS[c.s];
  const head = c.from === null ? 'changed to ' + to : STATE_WORDS[c.from] + ' → ' + to;
  return head + (c.restart ? (c.down !== undefined && c.down >= LONG_DOWN ? ', back after ' + duration(c.down) + ' down' : ', restart') : '');
}
/** The change column of the All changes table. */
export const changeCell = (c: SvcChange): string => (c.restart && c.from === c.s ? 'restarted between two readings' : backAgain(c) ? backWord(c) : c.from === null ? 'changed to ' + STATE_WORDS[c.s] : STATE_WORDS[c.from] + ' → ' + STATE_WORDS[c.s]);
export function restartWords(list: SvcChange[], cut = false): string {
  const r = list.filter((c) => c.restart), d = Math.max(0, ...r.map((c) => c.down ?? 0));
  return r.length ? 'Restarted ' + (cut ? 'at least ' : '') + times(r.length) + (d >= LONG_DOWN ? (r.length === 1 ? ' after ' : ', the longest after ') + duration(d) + ' down' : '') : '';
}

/** Where a time sits on the bar, 0 to 100. */
export const pct = (ctx: SvcContext, t: number): number => ((Math.max(ctx.startMs, Math.min(ctx.endMs, t)) - ctx.startMs) / Math.max(1, ctx.endMs - ctx.startMs)) * 100;
export const MIN_PIECE_PX = 3;
export interface Piece { key: string; word: string; tip: string; left: number; width: number; short: boolean; a: number; b: number; s: number | null }
export function pieces(ctx: SvcContext, r: SvcRow): Piece[] {
  return r.segs.flatMap((g) => {
    const a = Math.max(g.a, ctx.startMs), b = Math.min(g.b, ctx.endMs);
    if (b <= a) return [];
    const left = pct(ctx, a), width = pct(ctx, b) - left;
    return [{ key: pieceKey(g.s), word: pieceWord(g.s), tip: pieceTip(g.s), left, width, short: (width / 100) * ctx.barPx < MIN_PIECE_PX, a, b, s: g.s }];
  });
}

export interface Cluster { x0: number; x1: number; items: SvcChange[] }
/** The marks of one bar: changes closer than 24 px are one grouped mark. */
/** The prototype's spacing width (its barWidth): the window's content width less the name column, at most 1000 less 360; on a narrow
 * screen the content width less 76. `laneW` is the width of the lane inside the card (the prototype's card inner width): its content is 68 px wider on a phone and
 * 444 px wider at 1440. */
export const markWidth = (laneW: number, narrow: boolean): number => (narrow ? Math.max(240, laneW + 68 - 76) : Math.max(240, Math.min(1000, laneW + 444) - 360));
/** The width marks are spaced on: the prototype's (markPx), but never more than the bar really has, or 24 px buttons would overlap. */
export const spacingPx = (ctx: SvcContext): number => Math.max(1, Math.min(ctx.markPx ?? ctx.barPx, ctx.barPx));
export function clusters(ctx: SvcContext, r: SvcRow): Cluster[] {
  const W = spacingPx(ctx), out: Cluster[] = [];
  for (const c of changesIn(ctx, r)) {
    const x = (pct(ctx, c.t) / 100) * W, p = out[out.length - 1];
    if (p && x - p.x1 < 24) { p.items.push(c); p.x1 = x; } else out.push({ x0: x, x1: x, items: [c] });
  }
  return out;
}
export interface Mark { id: string; kind: 'ch' | 'rs' | 'grp' | 'grp rs'; left: number; count: number; label: string; cluster: Cluster }
export function marks(ctx: SvcContext, r: SvcRow): Mark[] {
  const W = spacingPx(ctx);
  return clusters(ctx, r).map((cl, i) => {
    const n = cl.items.length, rs = cl.items.some((c) => c.restart), c0 = cl.items[0];
    const label = n > 1 ? n + ' changes, ' + serviceLabel(r.name) + ', from ' + clock(c0.t, ctx.zone, true) : serviceLabel(r.name) + ': ' + changeWord(c0) + ' at ' + clock(c0.t, ctx.zone, true);
    return { id: r.name + '#' + i, kind: n > 1 ? (rs ? 'grp rs' : 'grp') : rs ? 'rs' : 'ch', left: ((cl.x0 + cl.x1) / 2 / W) * 100, count: n, label, cluster: cl };
  });
}
/** A zoom that draws a grouped mark's changes apart: a little room on each side, whole minutes. */
export function zoomFor(ctx: SvcContext, cl: Cluster): { startMs: number; endMs: number } {
  const f = cl.items[0].t, l = cl.items[cl.items.length - 1].t, pad = Math.max((ctx.narrow ? 0.5 : 1.5) * 60_000, (l - f) * 0.25);
  return { startMs: Math.floor((f - pad) / 60_000) * 60_000, endMs: Math.ceil((l + pad) / 60_000) * 60_000 };
}

/** The time axis: 5 ticks (3 when narrow); the day is named when the range crosses midnight in the zone. */
export function axisTicks(ctx: SvcContext, nowMs = Date.now()): Array<{ left: number; text: string }> {
  const n = ctx.narrow ? 3 : 5, span = ctx.endMs - ctx.startMs;
  const day = (t: number) => chartTime(t, ctx.zone, { time: false, zone: false });
  const cross = day(ctx.startMs) !== day(ctx.endMs);
  const today = day(nowMs), yesterday = day(nowMs - 86_400_000);
  const out: Array<{ left: number; text: string }> = [];
  for (let i = 0; i < n; i++) {
    const t = ctx.startMs + (span * i) / (n - 1), d = day(t), prev = i ? day(ctx.startMs + (span * (i - 1)) / (n - 1)) : null;
    const pre = cross && (i === 0 || d !== prev) ? (d === today ? 'Today ' : d === yesterday ? 'Yesterday ' : d + ' ') : '';
    out.push({ left: (i / (n - 1)) * 100, text: pre + clock(t, ctx.zone, span <= 30 * 60_000) });
  }
  return out;
}

/** The legend: every piece and mark drawn in this window; running and stopped always. */
export function legendKeys(ctx: SvcContext, rows: SvcRow[]): string[] {
  const seen = new Set<string>(['4', '1']);
  for (const v of rows) {
    if (v.unread === 'all') seen.add('unread');
    for (const g of v.segs) if (g.b > ctx.startMs && g.a < ctx.endMs) seen.add(pieceKey(g.s));
  }
  const keys = LEGEND_ORDER.filter((k) => seen.has(k));
  if (rows.some((v) => changesIn(ctx, v).length)) keys.push('change');
  if (rows.some((v) => changesIn(ctx, v).some((c) => c.restart))) keys.push('restart');
  if (rows.some((v) => clusters(ctx, v).some((cl) => cl.items.length > 1))) keys.push('group');
  return keys;
}

/** The status line: one box with a tone, a headline, one sentence and its action. */
export interface StatusLine { tone: 'good' | 'warn' | 'bad' | 'idle'; head: string; text: string; code?: number; act?: { kind: 'events'; t: number } | { kind: 'status' }; gapSaid: boolean }

export function statusLine(ctx: SvcContext, m: ServicesModel): StatusLine {
  const all = m.rows, c = (t: number) => clock(t, ctx.zone, true), L = (v: SvcRow) => serviceLabel(v.name);
  const early = (x: SvcChange) => (x.t < ctx.startMs ? 'The stop began before this view. ' : '');
  const box = (tone: StatusLine['tone'], head: string, text: string, more: Partial<StatusLine> = {}): StatusLine => ({ tone, head, text, gapSaid: false, ...more });
  const downBox = (v: SvcRow, x: SvcChange): StatusLine => {
    const backAt = v.changes.find((y) => y.t > x.t && y.s === 4);
    const code = x.exit !== undefined ? { code: x.exit } : {};
    const tail = x.exit !== undefined ? ' ' + codeShort(x.exit) : '';
    if (!backAt) return box('warn', L(v) + ' stopped at ' + c(x.t) + '.', (early(x) + tail.trim()).trim(), { ...code, act: { kind: 'events', t: x.t } });
    return box('warn', L(v) + ' was stopped for ' + duration(backAt.t - x.t) + '.', c(x.t) + ' to ' + c(backAt.t) + ', ' + (nowState(v) === 4 ? 'running again now.' : 'running again then.') + (x.t < ctx.startMs ? ' The stop began before this view.' : '') + tail, { ...code, act: { kind: 'events', t: x.t } });
  };
  const stoppedNow = all.filter((v) => nowState(v) === 1);
  if (stoppedNow.length) {
    const v = stoppedNow[0], x = v.changes.filter((y) => y.s === 1).pop(), more = stoppedNow.length - 1;
    const head = L(v) + (more ? ' and ' + more + ' more are' : ' is') + ' stopped now.';
    if (!x) return box('bad', head, '');
    return box('bad', head, (more ? L(v) + ' stopped at ' : 'Stopped at ') + c(x.t) + '. ' + early(x) + (v.exitNow !== undefined ? codeShort(v.exitNow) : ''), { ...(v.exitNow !== undefined ? { code: v.exitNow } : {}), act: { kind: 'events', t: x.t } });
  }
  const stopped = all.filter((v) => changesIn(ctx, v).some((y) => y.s === 1));
  if (stopped.length) {
    const v = stopped.slice().sort((a, b) => changesIn(ctx, b).filter((y) => y.s === 1).length - changesIn(ctx, a).filter((y) => y.s === 1).length)[0];
    const ch = changesIn(ctx, v), st = ch.filter((y) => y.s === 1), rs = ch.filter((y) => y.restart).length, last = st[st.length - 1];
    if (st.length > 1 || rs > 2) {
      const least = ctx.cut ? 'at least ' : '';
      const head = rs ? L(v) + ' restarted ' + least + times(rs) + '.' : L(v) + ' stopped ' + least + times(st.length) + '.';
      const text = c(ch[0].t) + ' to ' + c(ch[ch.length - 1].t) + ', ' + duration(ch[ch.length - 1].t - ch[0].t) + '.' + (last.exit !== undefined ? ' Last ' + codeShort(last.exit).replace('Stop', 'stop') : '');
      return box('warn', head, text, { ...(last.exit !== undefined ? { code: last.exit } : {}), act: { kind: 'events', t: st[0].t } });
    }
    return downBox(v, st[0]);
  }
  const paused = all.find((v) => changesIn(ctx, v).some((y) => y.s === 7));
  if (paused) {
    const a = changesIn(ctx, paused).find((y) => y.s === 7)!, b = paused.changes.find((y) => y.t > a.t && y.s === 4);
    const end = b ? b.t : ctx.endMs;
    return box('warn', L(paused) + ' was paused for ' + Math.round((end - a.t) / 60_000) + ' minutes.', c(a.t) + ' to ' + c(end) + '. A pause is not a restart.');
  }
  const gone = all.find((v) => nowState(v) === 0 && v.changes.some((y) => y.s === 0 && y.t < ctx.endMs));
  if (gone) return box('warn', L(gone) + ' is not installed now.', 'Not found on this server since ' + c(gone.changes.filter((y) => y.s === 0).pop()!.t) + ' (removed or renamed). Before that it was running.');
  const other = all.find((v) => changesIn(ctx, v).length);
  if (other) {
    const backAt = changesIn(ctx, other).find((y) => y.s === 4), prev = other.changes.filter((y) => y.s === 1 && y.t < ctx.startMs).pop();
    if (backAt && prev) return downBox(other, prev);
    return box('warn', L(other) + ' changed state.', 'At ' + c(changesIn(ctx, other)[0].t) + '.');
  }
  const unk = all.filter((v) => v.unread).length, g = m.gap;
  if (unk || g) {
    const some = (k: number) => (k === 1 ? '1 service' : k + ' services');
    const head = g ? 'No readings ' + clock(g[0], ctx.zone) + ' to ' + clock(g[1], ctx.zone) + ', every service.' : some(unk) + ' could not be read at times.';
    const text = g ? 'State unknown in that gap, not stopped; no stop seen outside it.' + (unk ? ' ' + some(unk) + ' could not always be read.' : '') : 'No stop in the readings that exist.';
    return box('idle', head, text, { gapSaid: !!g, ...(unk ? { act: { kind: 'status' as const } } : {}) });
  }
  return box('good', 'All ' + all.length + ' services kept running.', 'No change in ' + ctx.range + '.');
}

/** The three count chips and the sentence they are read out as. */
export function counts(ctx: SvcContext, rows: SvcRow[]): { watched: number; changed: number; stopped: number } {
  return { watched: rows.length, changed: rows.filter((v) => changesIn(ctx, v).length).length, stopped: rows.filter((v) => nowState(v) === 1).length };
}

/** The notes under the bars: the gap (when the status line did not say it), the names not found, the names left out. */
export function notes(ctx: SvcContext, m: ServicesModel, gapSaid: boolean): Array<{ text: string; warn: boolean }> {
  const out: Array<{ text: string; warn: boolean }> = [];
  if (m.gap && !gapSaid) out.push({ text: SV_TEXT.gapNote(clock(m.gap[0], ctx.zone), clock(m.gap[1], ctx.zone)), warn: false });
  if (m.notFound.length) out.push({ text: SV_TEXT.notFound(m.notFound), warn: true });
  if (m.leftOut.length) out.push({ text: SV_TEXT.leftOut(m.leftOut.map(serviceLabel)), warn: true });
  if (m.truncated) out.push({ text: SV_TEXT.truncated(changeList(ctx, m.rows).length), warn: true });
  return out;
}

/** Every change in the window, oldest first, for the All changes table. */
export function changeList(ctx: SvcContext, rows: SvcRow[]): Array<{ v: SvcRow; c: SvcChange }> {
  const list: Array<{ v: SvcRow; c: SvcChange }> = [];
  rows.forEach((v) => changesIn(ctx, v).forEach((c) => list.push({ v, c })));
  return list.sort((a, b) => a.c.t - b.c.t);
}

/** The details of one row. */
export function rowDetails(ctx: SvcContext, v: SvcRow): { now: string; lines: string[]; sub: string; status: boolean } {
  const ns = nowState(v), ch = changesIn(ctx, v);
  if (ns === 'unread') return { now: '', lines: ['Could not be read in ' + ctx.range + '. The state is not known. This is not stopped.'], sub: 'The recorder was refused, often because its account may not read this service. The answer covers the whole range, not each reading.', status: true };
  const lines: string[] = [];
  const r = restartWords(ch, ctx.cut);
  if (r) lines.push(r + ', in ' + ctx.range + '.');
  if (ns === 1 && v.exitNow !== undefined) lines.push('Stop code ' + v.exitNow + '. ' + codeMeaning(v.exitNow));
  return {
    now: ns === null ? GAP_WORD : STATE_WORDS[ns],
    lines: [(ch.length ? (ctx.cut ? 'At least ' : '') + ch.length + (ch.length === 1 ? ' change' : ' changes') : ctx.cut ? 'No change listed' : 'No change') + ' in ' + ctx.range + '.', ...lines],
    sub: v.unread === 'part' ? 'Some readings were refused in this range, so some gaps may be refused readings. Often its account may not read this service, or the service was removed.' : '',
    status: v.unread === 'part'
  };
}
/** The details of one change. */
export function changeDetails(ctx: SvcContext, c: SvcChange): { word: string; seen: string; sub: string; code: string } {
  return {
    word: changeWord(c),
    seen: 'Seen at ' + clock(c.t, ctx.zone, true) + ' ' + ctx.zoneShort + utcPart(c.t, ctx.zone) + '.',
    sub: c.restart && c.from === c.s ? 'It stopped and started again between two readings, so no stop was seen.' : backAgain(c) ? 'Windows changed its state and changed it back between two readings, with no restart counted.' : '',
    code: c.exit !== undefined ? (STOP_CODES[c.exit] ? 'Stop code ' + c.exit + '. ' + STOP_CODES[c.exit] : 'Stop code ' + c.exit + ': not 0, so it stopped on an error.') : ''
  };
}

/* ------------------------------------------------------------------ the error card */

/**
 * The sentence the lane's error card writes under its heading for a failed read, or '' for none. `error` is what the read threw
 * (a BlackboxError carries `refusal`), `words` the charts' own sentence for it. A refusal with no reason of its own (any 500, 413
 * or 400 the server did not explain: no `what`, reason "other") gets no sentence: the app's generic words for it speak of a
 * "Check again" button this card has not, and the approved drawing's error card has none. Every other reason is kept.
 */
export function laneReason(error: unknown, words: string): string {
  if (!words) return '';
  const refusal = error && typeof error === 'object' ? (error as { refusal?: { reason?: unknown; what?: unknown } }).refusal : undefined;
  if (refusal && !refusal.what && (refusal.reason === 'other' || !refusal.reason)) return '';
  return words;
}
