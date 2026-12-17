import type { Tone } from './blackbox';
import { DISKS as T } from './copy/blackboxDisksCopy';

/**
 * "Which drives to watch" (FID-22): the pure parts. The answers of the four routes (docs/blackbox/FID-22-api.md), the draft the picker holds,
 * the whole choice a save sends, the path rules for typing as you go, the per-place states and the Disk space card line. No DOM, no fetch.
 * The words are in copy/blackboxDisksCopy.ts and are the approved prototype's.
 */

/* ---------------------------------------------------------------- the answers */

export type DiskMode = 'recording' | 'all' | 'selected';
/** A choice is always sent whole (api doc section 1). `check` is for the plan route only. */
export interface DiskChoice { mode: DiskMode; letters: string[]; shares: string[] }
export interface DiskDrive {
  letter: string; label: string; type: string; system: boolean;
  freeBytes: number | null; totalBytes: number | null;
  pickable: boolean; recording?: boolean; note?: string;
}
export type RowState = 'ok' | 'waiting' | 'unreachable' | 'skipped';
/** One row of the recorder's own `/status` `disks` (contract section 3). Exactly one of `letter` and `path`. */
export interface DiskRow {
  letter?: string; path?: string; label?: string; type: string; recording?: boolean; state: RowState;
  reason?: string; freePercent?: number; freeBytes?: number; totalBytes?: number; lastGoodAt?: string;
}
export interface DisksStatus { mode: DiskMode; rows: DiskRow[]; more?: number }
export interface DisksView {
  saved: boolean; selection: DiskChoice; recordingDrive: string; recorderTakesIt: boolean;
  /** Present only with `recorderTakesIt` false: the fixed sentence to show. */
  tooOld?: string;
  drives: DiskDrive[];
  /** Absent when the recorder reports none (too old, stopped, no choice saved yet, or before its first sample). */
  disks?: DisksStatus;
}
export interface DiskProblem { field: string; index?: number; value?: string; message: string }
/** One path test (the Test button). `waiting` is asked again; it is never an error. */
export interface PathTest {
  path: string; type: string; state: RowState; reason?: string;
  freePercent?: number; freeBytes?: number; totalBytes?: number; checkedAt?: string;
}
export interface DiskPlan {
  changed: boolean; before: DiskChoice; after: DiskChoice; saved: boolean;
  addedLetters: string[]; removedLetters: string[]; addedShares: string[]; removedShares: string[];
  watching: number; recordingDrive: string; paths?: PathTest[]; notes: string[];
  settings: { diskDrives: DiskChoice };
}
export interface DiskSaved extends Omit<DiskPlan, 'paths'> {
  ok: boolean; restarted: boolean; wrote: boolean; bindWarning?: string; sqlWarning?: string;
}

/** What the status dialog needs of the panel it hosts: save, discard (for the "Save your changes?" prompt) and, for the drives picker, show. */
export interface LeavePicker { save(): Promise<boolean>; discard(): void; show?(): Promise<void> | void }

/* ---------------------------------------------------------------- numbers and words */

export const DISK_WARN_PERCENT = 20;
export const MAX_PLACES = 16;

/** Bytes as the prototype writes them: "349.6 GB", "3.6 TB". */
export function fmtBytes(bytes: number): string {
  const gb = bytes / 1e9;
  return gb >= 1000 ? (gb / 1000).toFixed(1) + ' TB' : gb.toFixed(1) + ' GB';
}

/** "just now", "4 min ago", "3 h ago", "2 days ago". `now` is passed in so the words can be tested. */
export function ageText(iso: string | undefined, now: number): string {
  const at = iso ? Date.parse(iso) : NaN;
  if (Number.isNaN(at)) return '';
  const minutes = Math.max(0, Math.floor((now - at) / 60000));
  if (minutes < 1) return 'just now';
  if (minutes < 60) return minutes + ' min ago';
  const hours = Math.floor(minutes / 60);
  if (hours < 48) return hours + ' h ago';
  return Math.floor(hours / 24) + ' days ago';
}

/** The reason Windows gave, in Windows' own words. */
export const whyWords = (reason?: string): string => (reason ? T.why[reason] : undefined) ?? T.whyOther;

const names = (list: readonly string[]): string => list.join(list.length > 2 ? ', ' : ' and ');
const plural = (n: number): boolean => n !== 1;

/* ---------------------------------------------------------------- one watched place */

export interface Place {
  key: string;
  /** "D:" or the path. */
  name: string;
  /** The volume label, or "on drive E:" for a folder. */
  label: string;
  recording: boolean;
  tone: Tone;
  word: string;
  state: RowState;
  /** Whole percent free of the last good reading. */
  pct?: number;
  freeBytes?: number;
  totalBytes?: number;
  age: string;
  why: string;
  /** Low on space and not the recording drive (never stops the recording). */
  low: boolean;
  unreadable: boolean;
  waiting: boolean;
  skipped: boolean;
  isPath?: boolean;
}

export interface PlaceContext { floor?: number; now: number }

function percentOf(row: DiskRow): number | undefined {
  if (row.freePercent !== undefined) return Math.floor(row.freePercent);
  if (row.freeBytes !== undefined && row.totalBytes) return Math.floor((row.freeBytes / row.totalBytes) * 100);
  return undefined;
}

/**
 * One row of the recorder as the person reads it. LOAD NOT DURATION: a `waiting` row is grey and keeps its last good value, it is never red.
 * Only the recording drive can be red (Too full): every other place that is low on space is amber and never counted (DEV-12).
 */
export function placeOf(row: DiskRow, ctx: PlaceContext): Place {
  const recording = !!row.recording;
  const name = row.letter ? row.letter.toUpperCase() + ':' : row.path ?? '';
  const label = row.label ?? (row.type === 'folder' && row.path ? 'on drive ' + row.path.slice(0, 1).toUpperCase() + ':' : '');
  const pct = percentOf(row);
  const base = {
    key: name.toLowerCase(), name, label, recording, state: row.state, pct, freeBytes: row.freeBytes, totalBytes: row.totalBytes,
    age: ageText(row.lastGoodAt, ctx.now), why: '', low: false, unreadable: false, waiting: false, skipped: false,
    isPath: !row.letter
  };
  if (row.state === 'unreachable') return { ...base, tone: 'warn', word: T.cantRead, why: whyWords(row.reason), unreadable: true };
  if (row.state === 'waiting') return { ...base, tone: 'idle', word: T.stillWaiting, waiting: true };
  if (row.state === 'skipped' || pct === undefined) return { ...base, tone: 'idle', word: T.notRead, skipped: true };
  if (recording) {
    const bad = ctx.floor !== undefined && (row.freePercent ?? pct) < ctx.floor;
    const tone: Tone = bad ? 'bad' : pct < DISK_WARN_PERCENT ? 'warn' : 'good';
    return { ...base, tone, word: tone === 'bad' ? T.tooFull : tone === 'warn' ? T.gettingFull : T.allFine };
  }
  return pct < DISK_WARN_PERCENT ? { ...base, tone: 'warn', word: T.lowOnSpace, low: true } : { ...base, tone: 'good', word: T.allFine };
}

/* ---------------------------------------------------------------- the Disk space card line */

export interface DiskSummary {
  tone: Tone;
  word: string;
  /** The recording drive needs the person (amber or red). The card header follows the recording drive only. */
  attn: boolean;
  /** Something other than the recording drive needs a look: Check again is offered, the card is not counted. */
  quiet: boolean;
  line: string;
  say: string;
  /** The text for the note to the admin of another server. */
  admin: string;
  places: Place[];
  floor?: number;
  /** The recording drive's letter, '' when the recordings are not on a lettered drive. */
  letter: string;
  stopped: boolean;
}

export interface SummaryContext {
  floor?: number;
  /** The letter the app knows for the recordings folder ("D"), used when the rows name no recording drive. */
  letter: string;
  /** The recorder itself said it stopped for this drive (disk-low, bad). */
  stopped: boolean;
  /** The recorder's own whole-percent free reading, used when no row is the recording drive. */
  free?: number;
  now: number;
}

/**
 * The card line, the sentence on the detail and the note for an admin when more than one place is watched. null means today's one-drive card
 * (fewer than two places, or the recorder sends no `disks`). The header, the headline and the strip follow the recording drive only.
 */
export function diskSummary(status: DisksStatus | undefined, ctx: SummaryContext): DiskSummary | null {
  if (!status || status.rows.length < 2) return null;
  const places = status.rows.map((row) => placeOf(row, ctx));
  const rec = places.find((p) => p.recording);
  const letter = rec?.name.replace(':', '') ?? ctx.letter;
  const recPct = rec ? rec.pct : ctx.free;
  if (!rec && recPct === undefined) return null;
  const floor = ctx.floor;
  const low = places.filter((p) => p.low), unreadable = places.filter((p) => p.unreadable && p !== rec), waiting = places.filter((p) => p.waiting && p !== rec);
  const stopped = ctx.stopped || rec?.tone === 'bad' || (!rec && floor !== undefined && recPct !== undefined && recPct < floor);
  const recTone: Tone = stopped ? 'bad' : rec ? rec.tone : recPct !== undefined && recPct < DISK_WARN_PERCENT ? 'warn' : 'good';
  const recWord = stopped ? T.tooFull : rec ? rec.word : recTone === 'warn' ? T.gettingFull : T.allFine;
  const tone: Tone = recTone !== 'good' ? recTone : (low.length || unreadable.length) ? 'warn' : 'good';
  const word = recTone !== 'good' ? recWord : low.length ? T.lowOnSpace : unreadable.length ? T.couldNotRead : T.allFine;
  const attn = tone === 'bad' || tone === 'warn';
  const drvName = (p: Place): string => p.isPath || !/^[A-Z]:$/i.test(p.name) ? p.name : 'Drive ' + p.name;
  const lowText = low.length ? T.lowText(names(low.map(drvName)), plural(low.length)) : '';
  const unText = unreadable.length ? T.unreadableText(names(unreadable.map((p) => p.name))) : '';
  const waitLine = waiting.length ? T.waitingLine(waiting.length, waiting[0].pct, waiting[0].age) : '';
  const line = T.line(places.length, letter, recPct, stopped, lowText, unText, waitLine);
  const driveSay = stopped ? T.stoppedSay(floor, letter) : recTone === 'warn' && recPct !== undefined && !rec?.unreadable ? T.gettingFullSay(letter, recPct, floor) : '';
  const others = [lowText, unreadable.map((p) => T.cantReadSay(p.name, p.why)).join(' '), waiting.length ? T.slowSay(names(waiting.map((p) => p.name)), plural(waiting.length)) : ''].filter(Boolean).join(' ');
  const say = [driveSay, others && others + (stopped ? T.onlyCanStop(letter) : T.notAffected)].filter(Boolean).join(' ');
  const rows = places.map((p) => p.unreadable ? T.noteCantRead(p.name, p.why)
    : p.waiting ? T.noteWaiting(p.name, p.pct, p.age)
    : p.skipped ? T.noteSkipped(p.name)
    : T.noteFree(p.name, p.pct ?? 0, p.totalBytes ? fmtBytes(p.totalBytes) : '', p.word.toLowerCase(), p.recording));
  const note = [T.noteTitle(places.length), ...rows, T.noteFloor(letter, floor)].join('\n');
  const parts: string[] = [];
  if (stopped) parts.push(T.adminStopped(floor, letter));
  else if (recTone === 'warn' && recPct !== undefined && !rec?.unreadable) parts.push(T.adminGettingFull(letter, recPct));
  if (low.length) parts.push(low.map((p) => T.adminLow(p.name, p.pct ?? 0)).join(' ') + T.adminLowTail);
  if (unreadable.length) parts.push(unreadable.map((p) => T.adminCantRead(p.name, p.why)).join(' and ') + T.adminCantReadTail);
  return { tone, word, attn, quiet: !!(low.length || unreadable.length || waiting.length), line, say, admin: (parts.length ? parts.join(' ') + '\n' : '') + note, places, floor, letter, stopped };
}

/* ---------------------------------------------------------------- the draft */

/** What the picker holds: `letters` never lists the recording drive (it is always watched) and is ignored when `all` is set. */
export interface DiskDraft { all: boolean; letters: string[]; shares: string[] }

const upper = (letter: string): string => letter.replace(/:\\?$/, '').trim().toUpperCase();
const sameKey = (a: string, b: string): boolean => a.toLowerCase() === b.toLowerCase();
const sortedUnique = (list: readonly string[]): string[] => [...new Set(list)].sort();

export const fixedDrives = (drives: readonly DiskDrive[]): DiskDrive[] => drives.filter((d) => d.type === 'fixed' && d.pickable !== false);

/** The draft that shows a saved choice. An old file (nothing saved) reads as the recording drive only. */
export function draftOf(choice: DiskChoice, recording: string): DiskDraft {
  const rec = upper(recording);
  return {
    all: choice.mode.toLowerCase() === 'all',
    letters: sortedUnique(choice.mode.toLowerCase() === 'selected' ? choice.letters.map(upper).filter((l) => l && l !== rec) : []),
    shares: [...choice.shares]
  };
}

export const cloneDraft = (draft: DiskDraft): DiskDraft => ({ all: draft.all, letters: [...draft.letters], shares: [...draft.shares] });

export const isOn = (draft: DiskDraft, recording: string, letter: string): boolean => draft.all || letter === upper(recording) || draft.letters.includes(letter);

/** The fixed drives that are watched with this draft. */
export const watchedDrives = (draft: DiskDraft, drives: readonly DiskDrive[], recording: string): DiskDrive[] => fixedDrives(drives).filter((d) => isOn(draft, recording, d.letter));

/** The number of places watched with this draft, the recording drive included. */
export const countPlaces = (draft: DiskDraft, drives: readonly DiskDrive[], recording: string): number => watchedDrives(draft, drives, recording).length + draft.shares.length;

/** Ticks or unticks one drive. The recording drive stays on. Every fixed drive ticked reads as "All drives". */
export function tickDrive(draft: DiskDraft, drives: readonly DiskDrive[], recording: string, letter: string, on: boolean): DiskDraft {
  const rec = upper(recording);
  const fixed = fixedDrives(drives).map((d) => d.letter);
  let picked = draft.all ? fixed.filter((l) => l !== rec) : [...draft.letters];
  picked = on ? [...picked, letter] : picked.filter((l) => l !== letter);
  picked = sortedUnique(picked.filter((l) => l !== rec && fixed.includes(l)));
  const all = fixed.length > 0 && fixed.every((l) => l === rec || picked.includes(l));
  return { all, letters: all ? [] : picked, shares: [...draft.shares] };
}

/** The master tick: on means every drive, including ones added later; off leaves the recording drive only. */
export const tickAll = (draft: DiskDraft, on: boolean): DiskDraft => ({ all: on, letters: [], shares: [...draft.shares] });

export type MasterState = 'all' | 'some' | 'none';
export function masterState(draft: DiskDraft, drives: readonly DiskDrive[], recording: string): { state: MasterState; on: number; total: number } {
  const total = fixedDrives(drives).length;
  const on = watchedDrives(draft, drives, recording).length;
  return { state: total > 0 && on === total ? 'all' : on > 0 ? 'some' : 'none', on, total };
}

/** The whole choice a save (or a plan) sends. The recording drive is left out of `letters`: it is always watched. */
export function choiceOf(draft: DiskDraft): DiskChoice {
  if (draft.all) return { mode: 'all', letters: [], shares: [...draft.shares] };
  if (draft.letters.length) return { mode: 'selected', letters: [...draft.letters], shares: [...draft.shares] };
  return { mode: 'recording', letters: [], shares: [...draft.shares] };
}

const signature = (draft: DiskDraft): string => JSON.stringify([draft.all ? 1 : draft.letters, draft.shares.map((s) => s.toLowerCase())]);
/** The list itself changed: this drives the Not saved yet bar and chip. */
export const listChanged = (draft: DiskDraft, saved: DiskDraft): boolean => signature(draft) !== signature(saved);
/** Typed-but-not-added text also counts for the leave prompt and for Save. */
export const hasUnsaved = (draft: DiskDraft, saved: DiskDraft, typed: string): boolean => listChanged(draft, saved) || typed.trim() !== '';
/** Save refuses a path that was typed and not added. */
export const typedProblem = (typed: string): string => (typed.trim() ? T.typedNotAdded : '');

/** "D: only", "E:, D:", "5 drives", "3 drives and paths watched (D: only + 2 paths)". */
export function shortOf(draft: DiskDraft, drives: readonly DiskDrive[], recording: string): string {
  const on = watchedDrives(draft, drives, recording);
  const rec = upper(recording);
  const drivesWords = draft.all ? T.allOf(on.length) : on.length === 1 ? T.onlyDrive(on[0].letter) : T.nDrives(on.length);
  if (draft.shares.length) return T.withPaths(on.length + draft.shares.length, on.length === 1 && !draft.all && rec ? T.onlyDrive(rec) : drivesWords, draft.shares.length);
  if (draft.all) return T.allDrives(on.length);
  if (on.length === 1) return T.onlyDrive(on[0].letter);
  return on.length <= 3 ? on.map((d) => d.letter + ':').join(', ') : T.nDrives(on.length);
}

/* ---------------------------------------------------------------- the path box */

/** One spelling of a path: drive letter in capitals, no repeated or trailing backslash, `.` and `..` resolved. */
export function normalisePath(raw: string): { path: string; above: boolean } {
  const t = raw.trim(), unc = t.startsWith('\\\\');
  let rest = unc ? t.slice(2) : t, drive = '';
  if (!unc && /^[A-Za-z]:/.test(rest)) { drive = rest[0].toUpperCase() + ':'; rest = rest.slice(2); }
  const keep = unc ? 2 : 0, out: string[] = [];
  let above = false;
  for (const part of rest.split('\\')) {
    if (part === '' || part === '.') continue;
    if (part === '..') { if (out.length > keep) out.pop(); else if (unc) above = true; } else out.push(part);
  }
  return { path: unc ? '\\\\' + out.join('\\') : drive + '\\' + out.join('\\'), above };
}

export interface PathContext {
  /** The fixed drives of this PC and the letters now watched with the draft. */
  fixed: readonly string[];
  watched: readonly string[];
  shares: readonly string[];
  /** Testing a path already in the list is allowed (it gets checked), and so is a full list. */
  test?: boolean;
}

/**
 * The sentence for the Add a path line, or '' when the path is fine. It says which part is wrong. These are the prototype's sentences and the
 * server's own (api doc section 6); the server's answer is the one that counts.
 */
export function pathProblem(raw: string, ctx: PathContext): string {
  const t = raw.trim();
  if (!t) return T.typeAPath;
  if (/[\r\n;`]|&&|\$\(|^(rm|del|cmd|powershell|curl|wget)\s/i.test(t)) return T.script;
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(t)) return T.control;
  if (t.length > 260) return T.tooLong;
  if (t.includes('/')) return T.slashes;
  const unc = t.startsWith('\\\\'), local = /^[A-Za-z]:/.test(t);
  if (!unc && !local) {
    if (t[0] === '\\') return T.oneBackslash;
    if (/^\.\.?(\\|$)/.test(t)) return T.relative;
    return T.noDriveOrServer;
  }
  const body = t.slice(2);
  if (local && body && body[0] !== '\\') return T.needsBackslash;
  if (unc) {
    const parts = body.split('\\');
    if (!parts[0]) return T.noServer;
    if (/\s/.test(parts[0])) return T.serverSpaces;
    if (!parts[1]) return T.noShare;
  }
  if (/[*?"<>|:]/.test(body)) return T.forbidden;
  const normal = normalisePath(t);
  if (normal.above) return T.above;
  const root = /^([A-Z]):\\$/.exec(normal.path);
  if (root && ctx.fixed.includes(root[1])) return T.driveTwice + (ctx.watched.includes(root[1]) ? '' : T.tickIt);
  if (!ctx.test && ctx.shares.some((s) => sameKey(s, normal.path))) return T.pathTwice;
  if (!ctx.test && ctx.watched.length + ctx.shares.length >= MAX_PLACES) return T.over16;
  return '';
}

/** The picker's own check of a path against its draft (the letters watched, the fixed drives, the paths already added). */
export function checkAgainstDraft(raw: string, draft: DiskDraft, drives: readonly DiskDrive[], recording: string, test = false): string {
  return pathProblem(raw, { fixed: fixedDrives(drives).map((d) => d.letter), watched: watchedDrives(draft, drives, recording).map((d) => d.letter), shares: draft.shares, test });
}

/** Adds an already checked path to the draft (one spelling). */
export function addShare(draft: DiskDraft, raw: string): DiskDraft {
  return { all: draft.all, letters: [...draft.letters], shares: [...draft.shares, normalisePath(raw).path] };
}

export function removeShare(draft: DiskDraft, index: number): DiskDraft {
  return { all: draft.all, letters: [...draft.letters], shares: draft.shares.filter((_, i) => i !== index) };
}

/* ---------------------------------------------------------------- the path test: poll, never time out */

export interface TestOptions {
  /** Waits between two asks. */
  sleep: (ms: number) => Promise<void>;
  signal?: AbortSignal;
  /** Called with every `waiting` answer, so the screen can say it is still waiting. */
  onWaiting?: (answer: PathTest) => void;
  /** 1 to 2 seconds between asks (api doc section 4). */
  every?: number;
}

/**
 * Asks the test route again and again until the share answers. LOAD NOT DURATION (owner rule): there is no time limit and no count, a slow
 * share stays `waiting` for as long as Windows takes and is never an error. Returns null only when the person left (the signal).
 * A failed ask (the app cannot be reached) is thrown by `ask` and passes through: that is not the share's answer.
 */
export async function testPath(ask: (path: string) => Promise<PathTest>, path: string, options: TestOptions): Promise<PathTest | null> {
  for (;;) {
    if (options.signal?.aborted) return null;
    const answer = await ask(path);
    if (options.signal?.aborted) return null;
    if (answer.state !== 'waiting') return answer;
    options.onWaiting?.(answer);
    await options.sleep(options.every ?? 1500);
  }
}

/** The sentence under the box for a finished or waiting test (never red for waiting). */
export function testResult(answer: PathTest, ctx: { recording: string }): { tone: Tone; text: string } {
  if (answer.state === 'waiting') return { tone: 'idle', text: T.testWaiting };
  if (answer.state === 'unreachable' || answer.freePercent === undefined && answer.freeBytes === undefined) return { tone: 'warn', text: T.testCantRead(answer.path, whyWords(answer.reason)) };
  const pct = Math.floor(answer.freePercent ?? (answer.freeBytes ?? 0) / (answer.totalBytes || 1) * 100);
  const low = pct < DISK_WARN_PERCENT;
  const letter = answer.type === 'folder' && /^[A-Za-z]:/.test(answer.path) ? answer.path[0].toUpperCase() : '';
  return {
    tone: low ? 'warn' : 'good',
    text: T.reached(answer.freeBytes !== undefined ? fmtBytes(answer.freeBytes) : '', answer.totalBytes ? fmtBytes(answer.totalBytes) : '', pct, letter, low, upper(ctx.recording)) + T.reachedNote
  };
}

/* ---------------------------------------------------------------- the picker rows */

export interface PathRow {
  path: string;
  /** Not in the saved list yet. */
  isNew: boolean;
  tone: Tone;
  word: string;
  /** The tag next to the path: Not checked yet, Can't read, Still waiting, Low on space (or ''). */
  tag: string;
  line: string;
  act: string;
}

/**
 * How one path of the draft reads. A saved path is read from the recorder's own row (waiting is grey, with the last good value); a new one
 * from its Test answer, or "Not checked yet". Nothing is invented.
 */
export function pathRow(path: string, live: Place | undefined, tested: PathTest | undefined, saved: DiskDraft, ctx: { recording: string; now: number }): PathRow {
  const isNew = !saved.shares.some((s) => sameKey(s, path));
  const base = { path, isNew };
  const fromTest = !live && tested ? placeOf({ path, type: tested.type, state: tested.state, reason: tested.reason, freePercent: tested.freePercent, freeBytes: tested.freeBytes, totalBytes: tested.totalBytes, lastGoodAt: tested.checkedAt }, { now: ctx.now }) : undefined;
  const place = live ?? fromTest;
  const rec = upper(ctx.recording);
  // A saved share the recorder has not read yet (rows come after its first sample) is waiting, never an error.
  if (!place && !isNew) return { ...base, tone: 'idle', word: T.stillWaiting, tag: T.stillWaiting, line: T.pickerWaiting(undefined, ''), act: T.waitingAct };
  if (!place) return { ...base, tone: 'idle', word: T.notCheckedYet, tag: T.notCheckedYet, line: T.notCheckedLine, act: '' };
  if (place.unreadable) return { ...base, tone: 'warn', word: T.cantRead, tag: T.cantRead, line: T.keptLine(place.why), act: T.cantReadAct };
  if (place.waiting) {
    return { ...base, tone: 'idle', word: T.stillWaiting, tag: T.stillWaiting, line: T.pickerWaiting(place.pct, place.age), act: T.waitingAct };
  }
  if (place.skipped) return { ...base, tone: 'idle', word: T.notRead, tag: T.notRead, line: T.skippedNums, act: '' };
  const letter = /^([A-Za-z]):\\/.test(path) ? path[0].toUpperCase() : '';
  const line = T.freeOf(place.freeBytes !== undefined ? fmtBytes(place.freeBytes) : '', place.totalBytes ? fmtBytes(place.totalBytes) : '', place.pct ?? 0) + (letter ? T.sameSpace(letter) : '');
  return place.low ? { ...base, tone: 'warn', word: T.lowOnSpace, tag: T.lowOnSpace, line, act: T.onlyCanStopShort(rec) } : { ...base, tone: 'good', word: T.allFine, tag: '', line, act: '' };
}

/** What a failed save says. `problems` mark each box; the first one is the sentence under the path box. */
export interface SaveFailure { text: string; tooOld: boolean; indexes: number[] }
export function saveFailure(refusal: { reason?: string; what?: string; error?: string; problems?: DiskProblem[] }): SaveFailure {
  if (refusal.reason === 'recorder-too-old') return { text: refusal.what || T.tooOldFallback, tooOld: true, indexes: [] };
  if (refusal.reason === 'busy-here') return { text: T.busy, tooOld: false, indexes: [] };
  const problems = refusal.problems ?? [];
  const first = problems[0]?.message ?? refusal.what ?? refusal.error ?? T.failed;
  return { text: first, tooOld: false, indexes: problems.filter((p) => p.field === 'shares' && p.index !== undefined).map((p) => p.index as number) };
}
