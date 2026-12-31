/**
 * The "What happened" side of the Blackbox charts view, with no DOM: crash dumps, restarts, Windows events and recording
 * health, all taken from the series answer (nothing new is collected). Every text that comes from the recorded PC (a dump's
 * file name, a note's detail, an unknown note kind) is untrusted: it goes through safeText, which keeps a file name only (no
 * folders), drops control and direction-changing characters, and cuts it short. The view prints it as plain text, never as HTML.
 */
import { SQL_TOP_TEXT as DEADLOCK } from './copy/blackboxSqlTopCopy';
import { own, GROUP_TITLES, markerAbout } from './blackboxSeries';
import type { SeriesAnswer, SeriesDump, SeriesGap, SeriesMarker, SeriesEventId, SeriesEventProvider, SeriesLine } from './blackboxSeries';

/** At most this many marks are drawn on one chart or timeline, and this many rows are listed, however much the answer carries. */
export const MAX_DRAWN = 60;
export const MAX_LISTED = 60;
export const MAX_EVENT_DOTS = 120;
const MAX_TEXT = 60;

/** Text from the recorded PC made safe to show: last path part only, no control or bidi characters, one line, cut short. */
export function safeText(raw: unknown, max = MAX_TEXT): string {
  if (typeof raw !== 'string') return '';
  // eslint-disable-next-line no-control-regex
  let s = raw.replace(/[\u0000-\u001f\u007f-\u009f​-‏‪-‮⁦-⁩﻿]/g, ' ');
  const cut = Math.max(s.lastIndexOf('/'), s.lastIndexOf('\\'));
  if (cut >= 0) s = s.slice(cut + 1);
  s = s.replace(/\s+/g, ' ').trim();
  return s.length > max ? s.slice(0, max - 1) + '…' : s;
}

export type Tone = 'bad' | 'warn' | 'info';
export type HappenedKind = 'dump' | 'restart' | 'crash' | 'late' | 'disk' | 'note' | 'held' | 'scheduled' | 'deadlock';
/**
 * `chip` and `reason` are set on a held-back note only (the chip is one of the fixed words in HELD_REASONS, empty when the reason is
 * not known). `clean` is set on a restart or crash gap when the recording confirms the earlier run stopped cleanly. `group` and
 * `every` are set on a scheduled note whose detail fits the fixed format.
 */
export interface HappenedItem { id: string; kind: HappenedKind; t: number; end?: number; title: string; detail: string; tone: Tone; chip?: string; clean?: boolean; group?: string; every?: string; /** A deadlock known only from SQL Server's counter: its time is that of the reading. */ approx?: boolean }

const CAUSE_TITLES: Record<string, { title: string; kind: HappenedKind; tone: Tone }> = {
  late: { title: 'The recorder skipped samples', kind: 'late', tone: 'warn' },
  restart: { title: 'The recorder was stopped and started again', kind: 'restart', tone: 'info' },
  crash: { title: 'The recorder ended without a clean stop', kind: 'crash', tone: 'bad' },
  'disk-low': { title: 'Recording paused: the drive was nearly full', kind: 'disk', tone: 'warn' }
};

const NOTE_TITLES: Record<string, { title: string; tone: Tone }> = {
  restart: { title: 'The recorder started again', tone: 'info' },
  'clock-jump': { title: 'The PC clock jumped forward', tone: 'warn' },
  'clock-back': { title: 'The PC clock went back', tone: 'warn' },
  'manifest-rebuilt': { title: 'The recorder rebuilt its file list', tone: 'warn' },
  'file-missing': { title: 'A recording file was missing', tone: 'bad' },
  'file-repaired': { title: 'A damaged recording file was repaired', tone: 'info' },
  'paused-disk-low': { title: 'Recording paused: the drive was nearly full', tone: 'warn' },
  resumed: { title: 'Recording resumed', tone: 'info' },
  housekeeping: { title: 'Old recordings were removed', tone: 'info' },
  'host-slow': { title: 'Reading this PC was slow', tone: 'warn' },
  'host-still-slow': { title: 'Reading this PC is still slow', tone: 'warn' },
  'host-recovered': { title: 'Reading this PC is back to normal', tone: 'info' },
  'collect-failed': { title: 'A reading failed', tone: 'warn' },
  'write-failed': { title: 'A sample could not be saved', tone: 'bad' },
  'collect-still-failing': { title: 'Readings are still failing', tone: 'warn' },
  'collect-recovered': { title: 'Readings work again', tone: 'info' },
  'write-still-failing': { title: 'Samples still cannot be saved', tone: 'bad' },
  'write-recovered': { title: 'Samples are being saved again', tone: 'info' },
  'settings-applied': { title: 'New settings were applied', tone: 'info' },
  'diag-log-stopped': { title: "The recorder's diagnostics file stopped growing", tone: 'warn' },
  'diag-log-resumed': { title: "The recorder's diagnostics file is growing again", tone: 'info' },
  'recorder-crashed': { title: 'The recorder crashed and was started again', tone: 'bad' },
  'sql-waiting': { title: 'SQL recording is waiting for SQL Server', tone: 'warn' },
  'sql-recovered': { title: 'SQL recording works again', tone: 'info' }
};
const RESTART_DETAIL: Record<string, string> = {
  'after-stop': 'The earlier run had stopped cleanly. Nothing for you to do.',
  'after-crash': 'The earlier run did not stop cleanly (power cut or forced close).'
};

/** Why a reading or a save failed, from the recorder's fixed codes. Anything else is not repeated. */
const FAILURE_CAUSE: Record<string, string> = {
  'collect-failed': 'the Windows counters could not be read',
  'host-slow': 'reading this PC took too long',
  'host-busy': 'an earlier reading of this PC was still running',
  'write-failed': 'the sample could not be written',
  'permission-denied': 'permission was denied',
  'disk-full': 'the drive is full'
};
const roundsWords = (n: number) => n + (n === 1 ? ' round' : ' rounds');

/**
 * The detail of a "still failing" note ("code=disk-full rounds=3") or a "recovered" note ("rounds=11 seconds=3300") in plain
 * words. Only the fixed codes and whole numbers are read; a detail that does not fit gives no text at all.
 */
export function failureDetail(kind: string, detail: unknown): string {
  if (typeof detail !== 'string') return '';
  if (kind === 'diag-log-stopped') return detail === 'diag-log-stuck' ? 'Your recordings are not affected. Another program may be holding the file diagnostics.log in the recordings folder. The recorder checks again every minute and adds a note here when it is writing to the file again.' : '';
  if (kind === 'sql-waiting') return detail === 'connect' || detail === 'timeout' ? 'SQL Server has not answered for many reads in a row. The SQL reader keeps trying every 15 minutes and records again by itself. Check that SQL Server is running.' : '';
  if (kind === 'sql-recovered') return detail === 'sql-ok' ? 'SQL Server answers again and is being recorded.' : '';
  if (kind === 'diag-log-resumed') return detail === 'diag-log-ok' ? 'The recorder can write to the file diagnostics.log in the recordings folder again.' : '';
  const slow = kind === 'host-still-slow' || kind === 'host-recovered';
  if (kind === 'collect-still-failing' || kind === 'write-still-failing' || kind === 'host-still-slow') {
    const m = /^code=([a-z-]{1,30}) rounds=(\d{1,9})$/.exec(detail);
    if (!m) return '';
    const cause = own(FAILURE_CAUSE, m[1]);
    return (cause ? 'Latest cause: ' + cause + '. ' : '') + roundsWords(Number(m[2])) + (slow ? ' had no reading of this PC since the last note.' : ' failed since the last note.');
  }
  if (kind === 'housekeeping') {
    // Only a removal the nearly full drive caused has a sentence; the same words are in internal/blackbox/marker_words.go.
    const m = /^removed \d{1,9} file\(s\), (\d{1,9}) of them to keep (\d{1,3})% of the drive free, oldest first: [A-Za-z0-9.-]{1,64} to [A-Za-z0-9.-]{1,64}$/.exec(detail);
    const n = m ? Number(m[1]) : 0;
    if (!m || !n) return '';
    return (n === 1 ? '1 recording file was' : n + ' recording files were') + ' deleted to keep ' + Number(m[2]) + '% of the drive free. Free some space on that drive to keep a longer history.';
  }
  if (kind === 'recorder-crashed') {
    const m = /^crashes=([0-9]{1,6}) at=/.exec(detail);
    if (!m) return '';
    const n = Number(m[1]);
    return (n === 1 ? 'A crash file was saved' : n + ' crash files were saved') + ' in the "crash" folder inside the recordings folder. Keep it: it shows what the recorder was doing when it stopped.';
  }
  if (kind === 'collect-recovered' || kind === 'write-recovered' || kind === 'host-recovered') {
    const m = /^rounds=(\d{1,9}) seconds=(\d{1,9})$/.exec(detail);
    if (!m) return '';
    return slow ? 'It was slow for ' + roundsWords(Number(m[1])) + ' over ' + lengthWords(Number(m[2])) + ', then was back to normal.' : 'It failed for ' + roundsWords(Number(m[1])) + ' over ' + lengthWords(Number(m[2])) + ', then worked again.';
  }
  return '';
}

export function lengthWords(seconds: number): string {
  const s = Math.max(0, Math.round(seconds));
  if (s < 90) return s + ' s';
  if (s < 5400) return Math.round(s / 60) + ' min';
  return (s / 3600).toFixed(s % 3600 < 360 ? 0 : 1) + ' h';
}
const bytesWords = (n: number) => {
  if (!Number.isFinite(n) || n < 0) return '';
  const u = ['B', 'KB', 'MB', 'GB'];
  let v = n, i = 0;
  while (v >= 1024 && i < u.length - 1) { v /= 1024; i++; }
  return (i === 0 || v >= 100 ? Math.round(v) : Number(v.toFixed(1))) + ' ' + u[i];
};

export function dumpItem(d: SeriesDump): HappenedItem | null {
  const t = Date.parse(d.mtime);
  if (!Number.isFinite(t)) return null;
  const target = safeText(d.target);
  const size = bytesWords(d.size);
  return {
    id: 'dump:' + safeText(d.name, 120) + ':' + t, kind: 'dump', t, tone: 'bad',
    title: 'Crash dump: ' + (safeText(d.name) || 'unnamed file'),
    detail: [target ? 'Program: ' + target + '.' : '', size ? 'Size ' + size + '.' : ''].filter(Boolean).join(' ')
  };
}
export function gapItem(g: SeriesGap, i: number): HappenedItem | null {
  const t = Date.parse(g.from), end = Date.parse(g.to);
  if (!Number.isFinite(t) || !Number.isFinite(end)) return null;
  const c = own(CAUSE_TITLES, g.cause) ?? { title: 'No samples for a while', kind: 'late' as HappenedKind, tone: 'warn' as Tone };
  return { id: 'gap:' + i + ':' + t, kind: c.kind, t, end, tone: c.tone, title: c.title, detail: 'No samples for ' + lengthWords(g.seconds) + '.' };
}
/* ------------------------------------------------------------ held-back and by-design notes */

/** Plain names of the parts the recorder reads. A name not listed here falls back to the charts' group titles, then to none. */
const PART_NAMES: Record<string, string> = {
  facts: 'Server details', paths: 'Log and settings file locations', sqlLog: 'SQL Server error log',
  proc10: 'Watched programs\u2019 processor and memory', procIO: 'Watched program activity', aspnet: 'Web app readings',
  clr: 'Windows program readings', iis: 'Web server processes', http: 'Waiting web requests', extraCounters: 'Extra Windows readings'
};
export const partName = (group: unknown): string | undefined => own(PART_NAMES, group) ?? own(GROUP_TITLES, group);

const MAIN_READINGS = 'The main readings (processor, memory, disk, network) carried on.';
const OWN_LIMIT_CHIP = 'recorder at its limit';
const OWN_MEMORY_CHIP = "recorder's own memory";
/** Why the recorder skipped one reading on purpose: the chip and the help text for each fixed reason code (see internal/blackbox/throttle.go). */
export const HELD_REASONS: Record<string, { chip: string; why: string }> = {
  'own-cpu': { chip: OWN_LIMIT_CHIP, why: 'The recorder held back this reading. It had reached its processor limit. ' + MAIN_READINGS + ' Nothing for you to do.' },
  'read-cap': { chip: OWN_LIMIT_CHIP, why: 'The recorder held back this reading. It had reached its limit for how much it reads at once. ' + MAIN_READINGS + ' Nothing for you to do.' },
  'own-heap': { chip: OWN_MEMORY_CHIP, why: 'The recorder held back this reading. It had reached its memory limit. ' + MAIN_READINGS + ' Nothing for you to do.' },
  'own-private': { chip: OWN_MEMORY_CHIP, why: 'The recorder held back this reading. It had reached its memory limit. ' + MAIN_READINGS + ' Nothing for you to do.' },
  'still-running': { chip: 'last read still running', why: 'The recorder held back this reading while the previous one was still running. Nothing for you to do.' },
  failing: { chip: 'will retry', why: 'The recorder skipped this reading after three failures. It tries again by itself. ' + MAIN_READINGS + ' Nothing for you to do now.' }
};
/** The order the chips are listed in a split. */
const CHIP_ORDER = [OWN_LIMIT_CHIP, OWN_MEMORY_CHIP, 'last read still running', 'will retry'];
export const HELD_UNKNOWN_CHIP = 'reason not shown';
export const SCHEDULED_NOTE = 'Some readings are taken less often by design, so gaps in them are normal.';

/** How often a part is read, in plain words, from whole seconds. */
export function everyWords(secs: number): string {
  return secs === 3600 ? 'once an hour' : secs === 60 ? 'once a minute' : secs === 1 ? 'every second' : secs % 3600 === 0 ? 'every ' + secs / 3600 + ' hours' : secs % 60 === 0 ? 'every ' + secs / 60 + ' minutes' : 'every ' + secs + ' seconds';
}

/** "<reason>:<group>" with a lower-case reason code and a group of 1-32 letters or digits. Anything else is not repeated. */
export function parseHeldDetail(detail: unknown): { reason: string; group: string } | null {
  const m = typeof detail === 'string' ? /^([a-z]{1,16}(?:-[a-z]{1,16})?):([A-Za-z0-9]{1,32})$/.exec(detail) : null;
  return m && own(HELD_REASONS, m[1]) ? { reason: m[1], group: m[2] } : null;
}
/** "<group>:<seconds>", seconds a whole number from 1 to 86400. */
export function parseScheduledDetail(detail: unknown): { group: string; seconds: number } | null {
  const m = typeof detail === 'string' ? /^([A-Za-z0-9]{1,32}):(\d{1,5})$/.exec(detail) : null;
  if (!m) return null;
  const seconds = Number(m[2]);
  return seconds >= 1 && seconds <= 86400 ? { group: m[1], seconds } : null;
}

/** BL-AUD-081 (scheduled-cadence.html): the titles of a held-back note, and the help when the note cannot be read. */
export const HELD_TITLE = (part: string): string => 'Held back: ' + part;
export const HELD_TITLE_UNKNOWN = 'Reading held back';
export const HELD_WHY_UNKNOWN = 'This copy of Unravis cannot show which reading was held back, or why.';
function heldNote(m: SeriesMarker, base: Pick<HappenedItem, 'id' | 't'>): HappenedItem {
  const d = parseHeldDetail(m.detail);
  const reason = d ? own(HELD_REASONS, d.reason) : undefined;
  const part = d ? partName(d.group) : undefined;
  // Only a fixed reason and a known part name are ever shown; a note that does not parse says this copy cannot read it.
  return { ...base, kind: 'held', tone: 'info', title: part ? HELD_TITLE(part) : HELD_TITLE_UNKNOWN, detail: reason?.why ?? HELD_WHY_UNKNOWN, chip: reason?.chip ?? '' };
}
function scheduledNote(m: SeriesMarker, base: Pick<HappenedItem, 'id' | 't'>): HappenedItem {
  const d = parseScheduledDetail(m.detail);
  const part = d ? partName(d.group) : undefined;
  return {
    ...base, kind: 'scheduled', tone: 'info', title: part ? part + ' is read less often, by design' : 'Some readings are read less often, by design',
    detail: d ? SCHEDULED_NOTE : '', ...(d && part ? { group: d.group, every: everyWords(d.seconds) } : {})
  };
}

export function noteItem(m: SeriesMarker, i: number): HappenedItem | null {
  const t = Date.parse(m.t);
  if (!Number.isFinite(t)) return null;
  const base = { id: 'note:' + i + ':' + t, t };
  if (m.kind === 'throttled') return heldNote(m, base);
  if (m.kind === 'scheduled') return scheduledNote(m, base);
  if (m.kind === 'deadlock') return { ...base, kind: 'deadlock', tone: 'bad', title: DEADLOCK.markTitle, detail: DEADLOCK.markDetail };
  if (m.kind === 'deadlock-seen') {
    const about = markerAbout(m);
    return { ...base, kind: 'deadlock', tone: 'warn', title: DEADLOCK.markSeenTitle, detail: about ? DEADLOCK.markSeenDetailAbout(about) : DEADLOCK.markSeenDetail, approx: true };
  }
  // A start after a clean stop has the prototype's own title (scheduled-cadence.html, TITLE_RESTART); any other restart keeps the plain one.
  const known = m.kind === 'restart' && m.detail === 'after-stop' ? { title: 'Clean stop and restart', tone: 'info' as Tone } : own(NOTE_TITLES, m.kind);
  const detail = m.kind === 'restart' ? (own(RESTART_DETAIL, m.detail) ?? '') : failureDetail(m.kind, m.detail);
  return { id: 'note:' + i + ':' + t, kind: m.kind === 'restart' ? 'restart' : 'note', t, tone: known?.tone ?? 'info', title: known?.title ?? 'Recorder note: ' + (safeText(m.kind, 40) || 'unknown'), detail };
}

/**
 * Everything that happened inside the answer's range, newest first. The recorder lists the whole dump folder on every scan, so a
 * dump (or note) older than the range is left out here. A restart that shows both as a note and as a gap is listed once (the gap
 * carries the length). `drawn` holds each kind on its own, capped on its own, so many gaps never push dumps off the timeline.
 */
export interface ByDesign { parts: Array<{ group: string; part: string; every: string }>; ignored: number }
export interface Happened { items: HappenedItem[]; more: number; held: ReturnType<typeof heldSummary>; byDesign: ByDesign; drawn: { gaps: HappenedItem[]; dumps: HappenedItem[]; restarts: HappenedItem[]; deadlocks: HappenedItem[] } }
export const NO_HAPPENED: Happened = { items: [], more: 0, held: { count: 0, split: [] }, byDesign: { parts: [], ignored: 0 }, drawn: { gaps: [], dumps: [], restarts: [], deadlocks: [] } };
export function happenedItems(a: SeriesAnswer): Happened {
  const lo = Date.parse(a.start), hi = Date.parse(a.end);
  const inRange = (x: HappenedItem) => !(Number.isFinite(lo) && (x.end ?? x.t) < lo) && !(Number.isFinite(hi) && x.t > hi);
  const gaps = a.gaps.map(gapItem).filter((x): x is HappenedItem => !!x).filter(inRange);
  const gapSpans = gaps.filter((g) => g.kind === 'restart' || g.kind === 'crash' || g.kind === 'disk');
  // The recording confirms a clean stop when a restart note says "after-stop" at the end of the gap (the note itself is then not listed twice).
  const stops = a.markers.filter((m) => m.kind === 'restart' && m.detail === 'after-stop').map((m) => Date.parse(m.t)).filter(Number.isFinite);
  for (const g of gapSpans) if (g.kind === 'restart' && stops.some((t) => t >= g.t - 60_000 && t <= (g.end ?? g.t) + 60_000)) {
    g.clean = true;
    g.title = 'Clean stop and restart';
  }
  const noted = a.markers.map(noteItem).filter((x): x is HappenedItem => !!x).filter(inRange);
  const notes = noted.filter((n) => n.kind !== 'scheduled')
    .filter((n) => !(n.kind === 'restart' && gapSpans.some((g) => n.t >= g.t - 60_000 && n.t <= (g.end ?? g.t) + 60_000)));
  const dumps = a.dumps.map(dumpItem).filter((x): x is HappenedItem => !!x).filter(inRange);
  const newest = (xs: HappenedItem[]) => xs.slice().sort((x, y) => y.t - x.t);
  const all = newest([...dumps, ...gaps, ...notes]);
  const restarts = [...notes, ...gaps].filter((x) => x.kind === 'restart' || x.kind === 'crash');
  return {
    items: all.slice(0, MAX_LISTED), more: Math.max(0, all.length - MAX_LISTED), held: heldSummary(all), byDesign: byDesignList(noted),
    drawn: { gaps: newest(gaps).slice(0, MAX_DRAWN), dumps: newest(dumps).slice(0, MAX_DRAWN), restarts: newest(restarts).slice(0, MAX_DRAWN), deadlocks: newest(notes.filter((x) => x.kind === 'deadlock')).slice(0, MAX_DRAWN) }
  };
}

/**
 * The parts that are read less often by design, one line each (the newest note of a part wins), in the order of the plain names.
 * A scheduled note that does not fit the fixed format, or names a part this copy does not know, is only counted in `ignored`.
 * This list is kept apart from the held-back count on purpose: the two are never shown side by side.
 */
export function byDesignList(items: HappenedItem[]): ByDesign {
  const byGroup = new Map<string, { t: number; every: string }>();
  let ignored = 0;
  for (const it of items) {
    if (it.kind !== 'scheduled') continue;
    if (!it.group || !it.every) { ignored++; continue; }
    const seen = byGroup.get(it.group);
    if (!seen || it.t >= seen.t) byGroup.set(it.group, { t: it.t, every: it.every });
  }
  const parts = [...byGroup].map(([group, v]) => ({ group, part: partName(group) ?? '', every: v.every })).filter((p) => p.part).sort((x, y) => x.part.localeCompare(y.part));
  return { parts, ignored };
}

/** The held-back notes among the listed items, how many there are, and the count per chip, only when more than one reason is in play. */
export function heldSummary(items: HappenedItem[]): { count: number; split: Array<{ chip: string; count: number }> } {
  const held = items.filter((x) => x.kind === 'held');
  const counts = new Map<string, number>();
  for (const x of held) { const chip = x.chip || HELD_UNKNOWN_CHIP; counts.set(chip, (counts.get(chip) ?? 0) + 1); }
  const order = (c: string) => { const i = CHIP_ORDER.indexOf(c); return i < 0 ? CHIP_ORDER.length : i; };
  const split = counts.size > 1 ? [...counts].map(([chip, count]) => ({ chip, count })).sort((x, y) => order(x.chip) - order(y.chip)) : [];
  return { count: held.length, split };
}

/**
 * Whether the recorder itself is fine, for the verdict line: only when the recording's own state says it is running and nothing in
 * this answer points the other way (no saved copy, no running late, nothing unread). Otherwise `problem` carries the worded state.
 */
export function recorderVerdict(a: SeriesAnswer | null): { ok: boolean; problem: string } {
  if (!a || !a.state) return { ok: false, problem: '' };
  const ok = a.state.state === 'running' && statusChips(a).length === 0;
  if (ok) return { ok, problem: '' };
  return { ok, problem: safeText(a.state.label, 40) + (a.state.detail ? ': ' + safeText(a.state.detail, 140) : '') };
}

/** "a", "a and b", "a, b and c". */
export const andList = (parts: string[]): string => parts.length < 2 ? parts.join('') : parts.slice(0, -1).join(', ') + ' and ' + parts[parts.length - 1];

/** Times (ms) of Windows event dots within `slackMs` of the start or the end of a restart or crash gap, oldest first, at most `max`. */
export function nearbyEventTimes(gap: HappenedItem, dots: Array<{ t: number }>, slackMs = 60_000, max = 4): number[] {
  if ((gap.kind !== 'restart' && gap.kind !== 'crash') || gap.end === undefined) return [];
  const end = gap.end;
  const near = (t: number) => Math.abs(t - gap.t) <= slackMs || Math.abs(t - end) <= slackMs;
  return [...new Set(dots.map((d) => d.t).filter(near))].sort((x, y) => x - y).slice(0, max);
}

/* ------------------------------------------------------------ windows events */

const LEVELS: Record<string, string> = { 1: 'Critical', 2: 'Error', 3: 'Warning', 4: 'Information' };
const CHANNELS: Record<string, string> = { 1: 'System', 2: 'Application' };
/** Well-known events, by log and ID. Anything else is shown by its number, to look up in Event Viewer. */
const KNOWN_EVENTS: Record<string, string> = {
  '1:41': 'Windows restarted without a clean shutdown (Kernel-Power)',
  '1:6008': 'The last shutdown was not expected',
  '1:1074': 'A shutdown or restart was started',
  '1:6005': 'The Windows event log started (the PC booted)',
  '1:6006': 'The Windows event log stopped (the PC shut down)',
  '1:7031': 'A service ended without being asked to',
  '1:7034': 'A service ended without being asked to',
  '2:1000': 'A program crashed',
  '2:1002': 'A program stopped responding'
};
/**
 * One row of the Windows events table (BL-1141). `source` says what is known of the event's source: 'named' (name, and plain when
 * the server has an everyday word for it), 'unlisted' and 'unread' (the recorder's two codes without a name) or 'none' (a recording
 * made before the source was kept). `meaning` is the line to show ('' when there is none) and `meaningFull` the server's whole line.
 * `firstAt` and `lastAt` are times in ms, absent when the recording holds none. Every word comes from the server's fixed table.
 */
export type EventSource = 'named' | 'unlisted' | 'unread' | 'none';
export interface EventRow {
  id: string; log: string; level: string; levelNum: number; eventId: number; count: number; meaning: string; meaningFull: string;
  source: EventSource; sourceName: string; sourcePlain: string; firstAt?: number; lastAt?: number;
}

const PROVIDER_UNLISTED = 254;
const PROVIDER_UNREAD = 255;
/** The server's line without its last bracket (the whole line stays as the tooltip); a line that only names the source is no meaning. */
function shortMeaning(full: string): string {
  if (!full || /^Logged by /.test(full)) return '';
  // The storage driver's line also loses what follows its colon, as the prototype draws that row (docs/prototypes/blackbox-investigate).
  return full.replace(/ \([^)]*\)$/, '').replace(/: disk reads and writes stalled$/, '');
}

/**
 * The rows of the Windows events table. With `providers` (the answer's eventProviders) there is one row per channel, event id, level
 * and source, so two entries that differ only in the source are two rows with two keys. Without it (an older server) the merged
 * `ids` are listed with no source.
 */
export function eventRows(ids: SeriesEventId[], providers?: SeriesEventProvider[]): { rows: EventRow[]; more: number; noSource: boolean } {
  const list: SeriesEventProvider[] = providers ?? ids;
  const rows = list.filter((e) => Number.isFinite(e.eventId) && Number.isFinite(e.count)).map((e): EventRow & { prov: number } => {
    const prov = Math.trunc(e.provider ?? 0);
    const source: EventSource = prov === PROVIDER_UNREAD ? 'unread' : prov === PROVIDER_UNLISTED ? 'unlisted' : prov > 0 && e.providerName ? 'named' : 'none';
    const known = own(KNOWN_EVENTS, e.channel + ':' + e.eventId);
    // An older line keeps today's "Usually means" text; a line with a source says what the server's table says of it.
    const full = source === 'none' ? (known ? 'Usually means: ' + known : '') : source === 'unread' ? '' : safeLine(e.meaning);
    const first = e.firstAt ? Date.parse(e.firstAt) : NaN, last = e.lastAt ? Date.parse(e.lastAt) : NaN;
    return {
      id: e.channel + ':' + e.eventId + ':' + e.level + ':' + prov, prov,
      log: own(CHANNELS, String(e.channel)) ?? 'Log ' + Math.trunc(e.channel),
      level: own(LEVELS, String(e.level)) ?? 'Level ' + Math.trunc(e.level), levelNum: e.level,
      eventId: Math.trunc(e.eventId), count: Math.trunc(e.count),
      meaning: source === 'none' ? full : shortMeaning(full), meaningFull: full,
      source, sourceName: source === 'named' ? safeLine(e.providerName) : '', sourcePlain: source === 'named' ? safeLine(e.providerPlain) : '',
      firstAt: Number.isFinite(first) ? first : undefined, lastAt: Number.isFinite(last) ? last : Number.isFinite(first) ? first : undefined
    };
  }).sort((x, y) => (x.levelNum - y.levelNum) || (y.count - x.count) || (x.eventId - y.eventId) || (x.prov - y.prov))
    .map(({ prov: _prov, ...row }): EventRow => row);
  const listed = rows.slice(0, MAX_LISTED);
  return { rows: listed, more: Math.max(0, rows.length - MAX_LISTED), noSource: providers !== undefined && listed.some((r) => r.source === 'none') };
}

/** A fixed word of the server made safe to show anyway: one line, no control or direction characters, cut short. */
export function safeLine(raw: unknown, max = 200): string {
  if (typeof raw !== 'string') return '';
  // eslint-disable-next-line no-control-regex
  const s = raw.replace(/[\u0000-\u001f\u007f-\u009f\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]/g, ' ').replace(/\s+/g, ' ').trim();
  return s.length > max ? s.slice(0, max - 1) + '…' : s;
}

/** Times where Windows wrote events at each level (from the per-level count lines the recorder keeps). Newest kept when capped. */
export interface EventDot { t: number; level: number; count: number }
export function eventDots(lines: Pick<SeriesLine, 'key' | 'points'>[]): { dots: EventDot[]; more: number } {
  const all: EventDot[] = [];
  for (const l of lines) {
    const m = /^events\.level(\d)$/.exec(l.key);
    if (!m) continue;
    for (const p of l.points) if (p[1] > 0) all.push({ t: p[0], level: Number(m[1]), count: p[1] });
  }
  all.sort((a, b) => (a.level - b.level) || (b.t - a.t));
  const kept = all.slice(0, MAX_EVENT_DOTS).sort((a, b) => a.t - b.t);
  return { dots: kept, more: Math.max(0, all.length - kept.length) };
}

/* ------------------------------------------------------------ recording health */

export interface HealthRow { label: string; value: string; tone: Tone }

/** part is what the figures are limited to (", loaded part only"), empty when they cover the whole range. */
export function healthRows(a: SeriesAnswer, part = ''): HealthRow[] {
  const rows: HealthRow[] = [];
  if (a.state) rows.push({ label: 'Blackbox state', value: safeText(a.state.label, 40) + (a.state.detail ? ': ' + safeText(a.state.detail, 140) : ''), tone: a.state.tone === 'bad' ? 'bad' : a.state.tone === 'warn' ? 'warn' : 'info' });
  const span = (Date.parse(a.end) - Date.parse(a.start)) / 1000;
  const want = a.intervalSeconds > 0 && span > 0 ? Math.floor(span / a.intervalSeconds) : 0;
  if (want > 0) {
    const pct = Math.min(100, Math.round((a.samples / want) * 100));
    rows.push({ label: 'Samples in this range', value: a.samples + ' of about ' + want + ' (' + pct + ' %)' + part, tone: pct < 90 ? 'warn' : 'info' });
  } else rows.push({ label: 'Samples in this range', value: String(a.samples) + part, tone: 'info' });
  const lost = a.gaps.reduce((n, g) => n + (Number.isFinite(g.seconds) ? g.seconds : 0), 0);
  rows.push({ label: 'Time with no recording', value: a.gaps.length ? lengthWords(lost) + ' in ' + a.gaps.length + (a.gaps.length === 1 ? ' gap' : ' gaps') + part : 'None' + part, tone: a.gaps.length ? 'warn' : 'info' });
  const unread = (a.read.dropped?.length ?? 0) + (a.read.missing?.length ?? 0);
  rows.push({ label: 'Recording files', value: unread ? unread + ' of ' + a.read.files + ' could not be read to the end' : a.read.files + ' read', tone: unread ? 'warn' : 'info' });
  if (a.read.torn > 0) rows.push({ label: 'Damaged lines', value: a.read.torn + ' skipped', tone: 'warn' });
  return rows;
}

/* ------------------------------------------------------------ status chips */

export interface Chip { id: 'saved' | 'late' | 'partly'; text: string; hint: string }

/**
 * The chips come from this answer only: the recorder's own state (stopped, running late) read with the series, and what could not
 * be read in this range. The drawer's older snapshot and this PC's clock are not used, so a chip never disagrees with the health list.
 */
export function statusChips(a: SeriesAnswer | null): Chip[] {
  const chips: Chip[] = [];
  if (!a) return chips;
  if (a.state?.state === 'stopped') chips.push({ id: 'saved', text: 'Saved copy', hint: 'This Blackbox is not recording right now. You are looking at what it saved earlier.' });
  if (a.state?.state === 'running-late') chips.push({ id: 'late', text: 'Running late', hint: 'The recorder is taking samples later than planned right now. A busy PC makes it slow down on purpose to stay light.' });
  const unread = (a.read.dropped?.length ?? 0) + (a.read.missing?.length ?? 0) > 0;
  const cut = a.groups.some((g) => a.samples > 0 && g.read === 0 && (g.slow > 0 || g.busy > 0 || g.missing > 0)) || !!a.truncated;
  if (unread || cut) chips.push({ id: 'partly', text: 'Partly ready', hint: 'Some recording files or some counters could not be read in this range. Charts show what was read.' });
  return chips;
}
