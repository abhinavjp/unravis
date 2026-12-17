import { shownBytes, type BlackboxItem, type ThisPc, type Tone } from './blackbox';
import { BBA_TEXT as T } from './copy/blackboxAreasCopy';
import { DETAIL } from './copy/blackboxDetailCopy';
import type { SessionState } from './blackboxDetail';
import { BBS_TEXT } from './copy/blackboxStatusCopy';
import { techCards, type TechCard } from './blackboxStatus';
import { sqlMethodLead, sqlNoAccessLine, sqlSignInView, sqlWho } from './blackboxSql';
import { diskSummary, type DiskSummary, type DisksStatus } from './blackboxDisks';
import { restartOf } from './blackboxRestart';

export type StatusArea = Exclude<TechCard['id'], 'sites'>;
/** `off` marks a card that is off by choice ('off') or was never set up ('setup'): grey, never counted (DEV-12). */
export type AreaCard = TechCard & { id: StatusArea; off?: 'off' | 'setup'; /** While the recorder restarts: the card shows its last reading ("Last known: ..."). `unknown` is a part that was not set up and cannot be checked now. */ stale?: boolean; /** A small word beside the title (BL-1040: "Another server (accepted)" on MongoDB). */ mark?: string; unknown?: boolean; /** The Disk space card when more than one drive or path is watched (FID-22). */ disks?: DiskSummary };
export const isOff = (c: AreaCard): boolean => c.off !== undefined;

/**
 * Caption and tooltip for a disabled Open charts button when no reading exists yet (BL-1082).
 * Only a running or restarting recorder promises a first reading soon; paused, stopped, or
 * not-set-up recorders explain why no readings are arriving.
 */
export function chartsCaption(item: BlackboxItem, rec?: Pick<AreaCard, 'word' | 'tone'>, session?: SessionState, pc?: ThisPc): string {
  if (restartOf(item)) return T.chartsWait(item.facts?.intervalSeconds);
  if (rec?.word === DETAIL.pausedWord || (item.thisPc && session?.paused)) return T.chartsPaused;
  const diskPaused = item.state.state === 'disk-low' && item.state.tone === 'bad';
  if (
    rec?.word === T.recorderStopped ||
    rec?.word === DETAIL.serviceWord ||
    diskPaused ||
    (item.thisPc && session?.room) ||
    item.state.state === 'stopped' ||
    (item.thisPc && pc?.installed && pc?.scanned && !pc?.running)
  ) {
    return T.chartsStopped;
  }
  if (
    rec?.word === T.recorderOn ||
    rec?.word === T.recorderLate ||
    item.state.state === 'running' ||
    item.state.state === 'clock-differs' ||
    item.state.state === 'running-late' ||
    (item.state.state === 'disk-low' && !diskPaused)
  ) {
    return T.chartsWait(item.facts?.intervalSeconds);
  }
  return T.chartsNotSetUp;
}

const DISK_WARN_PERCENT = 20;

/** The drive letter of a Windows folder ("D:\Blackbox" gives "D"); undefined for a share or a web address. */
export const driveLetter = (location: string): string | undefined => /^([A-Za-z]):[\\/]/.exec(location)?.[1]?.toUpperCase();

function recorderCard(item: BlackboxItem, when: (iso: string) => string): AreaCard {
  const f = item.facts;
  const base = { id: 'recorder' as const, title: T.recorderTitle, sub: '' };
  const recording = { ...base, tone: 'good' as const, word: T.recorderOn, note: f?.intervalSeconds ? T.recorderNoteOn(f.effectiveIntervalSeconds ?? f.intervalSeconds, f.lastSample ? when(f.lastSample) : '') : T.recorderNoteNone };
  switch (item.state.state) {
    case 'running':
    case 'clock-differs': return recording;
    case 'running-late': return { ...base, tone: 'warn', word: T.recorderLate, note: T.recorderNoteLate };
    case 'disk-low': return item.state.tone === 'bad' ? { ...base, tone: 'bad', word: T.recorderStopped, note: T.recorderNoteDisk(driveLetter(item.location)) } : recording;
    case 'stopped': return { ...base, tone: 'bad', word: T.recorderStopped, note: T.recorderNoteStopped };
    default: return { ...base, tone: item.state.tone, word: item.state.label || T.recorderNoFacts, note: item.state.detail || T.recorderNoteNone };
  }
}

function unreadCard(id: StatusArea, title: string): AreaCard {
  return { id, title, tone: 'idle', word: T.recorderNoFacts, sub: '', note: T.unavailable };
}

/** The recorder's own `disks` rows for this item: this PC's come from the drives route, another server's from its status facts. */
export const disksOf = (item: BlackboxItem, view?: { disks?: DisksStatus } | null): DisksStatus | undefined => (item.thisPc ? view?.disks : undefined) ?? item.facts?.disks;

/** The Disk space summary when more than one place is watched. null means today's one-drive card. */
export function diskSummaryOf(item: BlackboxItem, pc: ThisPc, view?: { disks?: DisksStatus } | null, now: number = Date.now()): DiskSummary | null {
  const floor = (item.thisPc ? pc.settings?.minFreePercent : undefined) ?? item.facts?.minFreePercent;
  const folder = item.thisPc ? pc.settings?.folder ?? item.location : item.location;
  return diskSummary(disksOf(item, view), {
    floor, letter: driveLetter(folder) ?? '', stopped: item.state.state === 'disk-low' && item.state.tone === 'bad',
    free: item.facts?.freePercent == null ? undefined : Math.round(item.facts.freePercent), now
  });
}

function diskCard(item: BlackboxItem, pc: ThisPc, view?: { disks?: DisksStatus } | null, now?: number): AreaCard {
  // More than one place watched: the header follows the recording drive only, the rest is a quiet extra in the line (FID-22).
  const summary = diskSummaryOf(item, pc, view, now);
  if (summary) return { id: 'disk', title: T.diskTitle, tone: summary.tone, word: summary.word, sub: '', note: summary.line, disks: summary };
  const free = item.facts?.freePercent;
  if (free == null) return unreadCard('disk', T.diskTitle);
  const tone: Tone = item.state.state === 'disk-low' && item.state.tone === 'bad' ? 'bad' : free < DISK_WARN_PERCENT ? 'warn' : 'good';
  const word = tone === 'bad' ? T.diskFull : tone === 'warn' ? T.diskLow : T.diskOk;
  const floor = (item.thisPc ? pc.settings?.minFreePercent : undefined) ?? item.facts?.minFreePercent;
  return { id: 'disk', title: T.diskTitle, tone, word, sub: '', note: tone === 'bad' ? T.diskNoteStopped(Math.round(free)) : T.diskNote(Math.round(free), floor) };
}

function gapsCard(item: BlackboxItem): AreaCard {
  const f = item.facts;
  if (!f) return unreadCard('gaps', T.gapsTitle);
  const seconds = f.longestGapSeconds ?? 0;
  const longest = seconds >= 3600 ? `${Number((seconds / 3600).toFixed(1))} h`
    : seconds >= 60 ? `${Number((seconds / 60).toFixed(1))} min`
    : seconds > 0 ? `${seconds} s` : '';
  return f.gaps > 0
    ? { id: 'gaps', title: T.gapsTitle, tone: 'idle', word: T.gapsSome, sub: '', note: T.gapsNote(f.gaps, longest) }
    : { id: 'gaps', title: T.gapsTitle, tone: 'good', word: T.gapsNone, sub: '', note: T.gapsNoteNone };
}

function filesCard(item: BlackboxItem): AreaCard {
  const f = item.facts;
  if (!f) return unreadCard('files', T.filesTitle);
  const unread = f.unread ?? 0;
  return unread > 0
    ? { id: 'files', title: T.filesTitle, tone: 'warn', word: T.filesUnread, sub: '', note: T.filesNoteUnread(unread) }
    : { id: 'files', title: T.filesTitle, tone: 'good', word: T.filesOk, sub: '', note: T.filesNote(f.files, f.keepDays ?? 0) };
}

const tzCard = (zoneName: string): AreaCard => ({ id: 'tz', title: T.tzTitle, tone: 'good', word: T.tzOk, sub: '', note: T.tzNote(zoneName) });

function databaseCard(id: 'sql' | 'redis' | 'mongo', title: string, card: TechCard | undefined, item: BlackboxItem, pc: ThisPc): AreaCard {
  if (id === 'sql' && item.thisPc && pc.installed && !pc.sqlInstalled) {
    // The SQL collector is not set up on this PC. Recording SQL is optional, so this is off by choice, not a problem.
    return { ...unreadCard(id, title), word: T.off, note: T.sqlOffThisPc, off: 'off' };
  }
  const absent = item.thisPc && (id === 'redis' ? pc.redisState === 'not-installed' : id === 'mongo' && pc.mongoState === 'not-installed');
  if (absent) return { ...unreadCard(id, title), word: T.notSetUp, note: T.notFoundHere(true), off: 'setup' };
  // This PC's own recorder: never "Not read". The app could not ask, or the recorder said nothing: say so and offer to ask again.
  if (!card) return item.thisPc && pc.installed ? { ...unreadCard(id, title), word: BBS_TEXT.noReport, note: BBS_TEXT.noReportUnread, action: { label: BBS_TEXT.checkAgain }, access: 'unknown' } : unreadCard(id, title);
  // Never set up on this PC: grey and optional, like a database that is not installed.
  if (item.thisPc && id !== 'sql' && card.word === BBS_TEXT.notSetUp) return { ...card, id, off: 'setup' };
  // Recording turned off on purpose: grey, the word Off, and (for SQL) one plain reason that says it is optional.
  if (id === 'sql' && card.word === BBS_TEXT.sqlOff) return { ...card, id, word: T.off, note: item.thisPc ? T.sqlOffThisPc : T.sqlOffOther, off: 'off' };
  if (id === 'redis' && card.word === BBS_TEXT.redisOff) return { ...card, id, word: T.off, off: 'off' };
  if (card.tone === 'good') return { ...card, id, word: T.recorderOn, note: T.readBasic };
  if (card.access === 'refused') return { ...card, id, tone: 'bad', word: T.refused, note: id === 'redis' ? T.redisRefused : T.mongoRefused };
  if (card.access === 'denied' || (id === 'sql' && card.word === BBS_TEXT.sqlGrant)) return { ...card, id, tone: 'bad', word: T.noAccess, note: id === 'sql' ? T.sqlNeedsAccess : card.note };
  if (card.access === 'down') {
    // The recorder on this PC looks for it on this PC, at the port in its settings.
    const port = (id === 'redis' ? pc.settings?.redis?.port : pc.settings?.mongo?.port) ?? (id === 'redis' ? 6379 : 27017);
    return { ...card, id, tone: 'bad', word: T.noAnswer, note: item.thisPc ? T.nothingAnswered('localhost:' + port) : card.note };
  }
  return { ...card, id };
}

/** The small mark on the MongoDB card while this PC reads a pinned other server (BL-1040). */
const mongoMark = (item: BlackboxItem, pc: ThisPc): string | undefined => item.thisPc && pc.mongoAcceptedRemote?.address ? T.mongoRemoteMark : undefined;

/** The eight overview cards stay in place when a reading is missing. */
export function areaCards(item: BlackboxItem, pc: ThisPc, when: (iso: string) => string, zoneName: string, session?: SessionState, disks?: { disks?: DisksStatus } | null, now?: number): AreaCard[] {
  const db = techCards(item, pc, when);
  const pick = (id: 'sql' | 'redis' | 'mongo', title: string): AreaCard => {
    const { off, ...plain } = databaseCard(id, title, db.find((c) => c.id === id), item, pc);
    const mark = id === 'mongo' ? mongoMark(item, pc) : undefined;
    const base: AreaCard = mark ? { ...plain, mark } : plain;
    const state = session?.db?.[id];
    if (state === 'untested') return { ...base, tone: 'idle', word: DETAIL.unchecked, note: id === 'sql' ? DETAIL.uncheckedSql : DETAIL.uncheckedDb };
    if (state === 'noaccess' || id === 'sql' && item.thisPc && pc.sqlState === 'needs-grant') {
      const notFound = pc.sqlReason === 'login' && !pc.sqlShowGrant;
      return { ...base, tone: 'bad', word: notFound ? DETAIL.noLogin : T.noAccess, note: notFound ? DETAIL.noLoginLine : sqlNoAccessLine(item.thisPc ? pc.sqlReason : undefined, sqlWho(sqlSignInView(pc, item.thisPc, session))) };
    }
    if (state !== 'ok' && base.tone !== 'good') return off ? { ...base, off } : base;
    const profile = item.thisPc ? pc.settings?.[id]?.profile : undefined;
    const text = profile === 'everything' ? DETAIL.extraRead : profile === 'deep' ? DETAIL.queryRead : profile === 'custom' ? DETAIL.customRead : T.readBasic;
    const login = id === 'sql' ? sqlMethodLead(sqlSignInView(pc, item.thisPc, session).windows) : '';
    return { ...base, tone: 'good', word: T.recorderOn, note: login + text };
  };
  let recorder = recorderCard(item, when);
  // Paused by the person is calm, not a problem: grey, not counted (DEV-12). Stopped by a problem stays red.
  if (item.thisPc && session?.paused && !item.restarting) recorder = { ...recorder, tone: 'idle', word: DETAIL.pausedWord, note: DETAIL.paused, off: 'off' };
  else if (item.thisPc && session?.room && !item.restarting) recorder = { ...recorder, tone: 'bad', word: T.recorderStopped, note: DETAIL.room };
  else if (item.thisPc && pc.installed && pc.scanned && !pc.running && item.state.state === 'stopped') recorder = { ...recorder, tone: 'bad', word: DETAIL.serviceWord, note: DETAIL.service };
  const cards = [recorder, pick('sql', BBS_TEXT.sqlTitle), pick('redis', BBS_TEXT.redisTitle), pick('mongo', BBS_TEXT.mongoTitle), diskCard(item, pc, disks, now), gapsCard(item), filesCard(item), tzCard(zoneName)];
  // After Stop the recorder card keeps the other problems (prototype K19).
  if (item.thisPc && session?.paused && !item.restarting) {
    const others = cards.filter((c) => c.id !== 'recorder' && needsYou(c)).map((c) => c.title);
    if (others.length) cards[0] = { ...cards[0], note: cards[0].note + ' ' + T.headAlso(others.length > 2 ? [others.length + ' other things'] : others) };
  }
  return cards;
}

/** True when a card asks for the person: the recorder not recording, a database that failed, or a drive that is full. */
export const needsYou = (c: TechCard): boolean => (c.tone === 'bad' || c.tone === 'warn') && c.id !== 'sites' && c.id !== 'files';

export interface Headline { tone: Tone; text: string; sub: string }

/** The one-line headline over the cards. The sub line is always present (maybe empty) so the cards never move. */
export function headlineOf(cards: readonly AreaCard[], item: BlackboxItem, last = ''): Headline {
  const rec = cards.find((c) => c.id === 'recorder');
  const need = cards.filter(needsYou);
  const others = need.filter((c) => c.id !== 'recorder').map((c) => c.title);
  const paused = rec?.word === DETAIL.pausedWord;
  if (paused && !others.length) return { tone: 'idle', text: DETAIL.pausedHeadline, sub: DETAIL.pausedHint };
  if (rec && rec.tone !== 'good') {
    const text = paused ? DETAIL.pausedHeadline : item.state.state === 'disk-low' ? T.headDisk : item.state.state === 'running-late' ? T.headLate : T.headStopped;
    const tone: Tone = paused ? need.some((c) => c.tone === 'bad') ? 'bad' : 'warn' : rec.tone;
    return { tone, text, sub: others.length ? (paused ? DETAIL.pausedLead : '') + T.headAlso(others) : '' };
  }
  if (need.length) {
    const tone: Tone = need.some((c) => c.tone === 'bad') ? 'bad' : 'warn';
    const names = need.map((c) => c.title);
    return { tone, sub: '', text: names.length === 1 ? T.headOne(names[0]) : names.length === 2 ? T.headTwo(names[0], names[1]) : T.headMany(names.length) };
  }
  const untested = cards.filter((c) => c.word === DETAIL.unchecked).map((c) => c.id === 'sql' ? 'SQL' : c.title);
  if (untested.length) return { tone: 'idle', text: DETAIL.uncheckedHeadline(untested.length > 1 ? untested.slice(0, -1).join(', ') + ' and ' + untested.at(-1) : untested[0]), sub: DETAIL.uncheckedHint };
  const optional = cards.filter((c) => c.id !== 'recorder' && isOff(c)).map((c) => c.title);
  return { tone: 'good', text: T.headFine, sub: [last ? T.lastRead(last) : '', optional.length ? T.headOptional(optional) : ''].filter(Boolean).join(' ') };
}

export function statusRow(cards: readonly AreaCard[], item: BlackboxItem, last: string) {
  const rec = cards[0];
  const on = rec.word === T.recorderOn || rec.word === T.recorderLate;
  const paused = rec.word === DETAIL.pausedWord;
  const needs = cards.filter((c) => c.id !== 'recorder' && needsYou(c));
  const names = needs.map((c) => c.title.replace(' Server', ''));
  const needWord = names.length === 1 ? T.rowOne(names[0]) : names.length === 2 ? T.rowTwo(names[0], names[1])
    : names.length > 2 ? T.rowMany(names[0], names.length - 1) : T.rowFine;
  // Paused by the person is grey and names whatever else needs them; stopped by a problem is red.
  const word = on ? needWord : paused ? DETAIL.pausedRow + (needs.length ? '. ' + needWord : '') : T.rowStopped;
  const tone: Tone = !on && !paused || needs.some((c) => c.tone === 'bad') ? 'bad' : needs.length ? 'warn' : paused ? 'idle' : 'good';
  const reading = on && last ? T.lastRead(last) : rec.note;
  const f = item.facts;
  const storage = f?.bytes != null && f.maxGB ? T.storage(shownBytes(f.bytes).replace(/\.0+(?= )/, ''), `${f.maxGB} GB`) : '';
  return { word, tone, on, line: [reading, storage].filter(Boolean).join(' ') };
}
