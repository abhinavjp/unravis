import { shownBytes, type BlackboxItem, type ThisPc, type Tone } from './blackbox';
import { BBA_TEXT as T } from './copy/blackboxAreasCopy';
import { BBS_TEXT } from './copy/blackboxStatusCopy';
import { techCards, type TechCard } from './blackboxStatus';

export type StatusArea = Exclude<TechCard['id'], 'sites'>;
export type AreaCard = TechCard & { id: StatusArea };

const DISK_WARN_PERCENT = 20;

function recorderCard(item: BlackboxItem, when: (iso: string) => string): AreaCard {
  const f = item.facts;
  const base = { id: 'recorder' as const, title: T.recorderTitle, sub: '' };
  const recording = { ...base, tone: 'good' as const, word: T.recorderOn, note: f?.intervalSeconds ? T.recorderNoteOn(f.effectiveIntervalSeconds ?? f.intervalSeconds, f.lastSample ? when(f.lastSample) : '') : T.recorderNoteNone };
  switch (item.state.state) {
    case 'running':
    case 'clock-differs': return recording;
    case 'running-late': return { ...base, tone: 'warn', word: T.recorderLate, note: T.recorderNoteLate };
    case 'disk-low': return item.state.tone === 'bad' ? { ...base, tone: 'bad', word: T.recorderDisk, note: T.recorderNoteDisk } : recording;
    case 'stopped': return { ...base, tone: 'bad', word: T.recorderStopped, note: T.recorderNoteStopped };
    default: return { ...base, tone: item.state.tone, word: item.state.label || T.recorderNoFacts, note: item.state.detail || T.recorderNoteNone };
  }
}

function unreadCard(id: StatusArea, title: string): AreaCard {
  return { id, title, tone: 'idle', word: T.recorderNoFacts, sub: '', note: T.unavailable };
}

function diskCard(item: BlackboxItem, pc: ThisPc): AreaCard {
  const free = item.facts?.freePercent;
  if (free == null) return unreadCard('disk', T.diskTitle);
  const tone: Tone = item.state.state === 'disk-low' && item.state.tone === 'bad' ? 'bad' : free < DISK_WARN_PERCENT ? 'warn' : 'good';
  const word = tone === 'bad' ? T.diskFull : tone === 'warn' ? T.diskLow : T.diskOk;
  const floor = item.thisPc ? pc.settings?.minFreePercent : undefined;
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
    // A stopped/uninstalled collector does not tell us if SQL Server itself was found.
    return { ...unreadCard(id, title), tone: 'bad', word: T.sqlNotRecording, note: T.sqlSetupUnknown };
  }
  const absent = item.thisPc && (id === 'redis' ? pc.redisState === 'not-installed' : id === 'mongo' && pc.mongoState === 'not-installed');
  if (absent) return { ...unreadCard(id, title), word: T.notSetUp, note: T.notFoundHere(true) };
  if (!card) return unreadCard(id, title);
  if (card.tone === 'good') return { ...card, id, word: T.recorderOn, note: T.readBasic };
  if (card.access === 'refused') return { ...card, id, tone: 'bad', word: T.refused, note: id === 'redis' ? T.redisRefused : T.mongoRefused };
  if (card.access === 'denied' || (id === 'sql' && card.word === BBS_TEXT.sqlGrant)) return { ...card, id, tone: 'bad', word: T.noAccess, note: id === 'sql' ? T.sqlNeedsAccess : card.note };
  if (card.access === 'down') return { ...card, id, tone: 'bad', word: T.noAnswer };
  return { ...card, id };
}

/** The eight overview cards stay in place when a reading is missing. */
export function areaCards(item: BlackboxItem, pc: ThisPc, when: (iso: string) => string, zoneName: string): AreaCard[] {
  const db = techCards(item, pc, when);
  const pick = (id: 'sql' | 'redis' | 'mongo', title: string) => databaseCard(id, title, db.find((c) => c.id === id), item, pc);
  return [recorderCard(item, when), pick('sql', BBS_TEXT.sqlTitle), pick('redis', BBS_TEXT.redisTitle), pick('mongo', BBS_TEXT.mongoTitle), diskCard(item, pc), gapsCard(item), filesCard(item), tzCard(zoneName)];
}

/** True when a card asks for the person: the recorder not recording, a database that failed, or a drive that is full. */
export const needsYou = (c: TechCard): boolean => (c.tone === 'bad' || c.tone === 'warn') && c.id !== 'sites' && c.id !== 'files';

export interface Headline { tone: Tone; text: string; sub: string }

/** The one-line headline over the cards. The sub line is always present (maybe empty) so the cards never move. */
export function headlineOf(cards: readonly TechCard[], item: BlackboxItem, last = ''): Headline {
  const rec = cards.find((c) => c.id === 'recorder');
  const need = cards.filter(needsYou);
  const others = need.filter((c) => c.id !== 'recorder').map((c) => c.title);
  if (rec && rec.tone !== 'good') {
    const text = item.state.state === 'disk-low' ? T.headDisk : item.state.state === 'running-late' ? T.headLate : T.headStopped;
    return { tone: rec.tone, text, sub: others.length ? T.headAlso(others) : '' };
  }
  if (need.length) {
    const tone: Tone = need.some((c) => c.tone === 'bad') ? 'bad' : 'warn';
    const names = need.map((c) => c.title);
    return { tone, sub: '', text: names.length === 1 ? T.headOne(names[0]) : names.length === 2 ? T.headTwo(names[0], names[1]) : T.headMany(names.length) };
  }
  return { tone: 'good', text: T.headFine, sub: last ? T.lastRead(last) : '' };
}

export function statusRow(cards: readonly AreaCard[], item: BlackboxItem, last: string) {
  const rec = cards[0];
  const on = rec.word === T.recorderOn || item.state.state === 'running-late';
  const needs = cards.filter((c) => c.id !== 'recorder' && needsYou(c));
  const names = needs.map((c) => c.title.replace(' Server', ''));
  const word = !on ? T.rowStopped
    : names.length === 1 ? T.rowOne(names[0]) : names.length === 2 ? T.rowTwo(names[0], names[1])
    : names.length > 2 ? T.rowMany(names[0], names.length - 1) : T.rowFine;
  const tone: Tone = !on || needs.some((c) => c.tone === 'bad') ? 'bad' : needs.length ? 'warn' : 'good';
  const reading = on && last ? T.lastRead(last) : rec.note;
  const f = item.facts;
  const storage = f?.bytes != null && f.maxGB ? T.storage(shownBytes(f.bytes).replace(/\.0+(?= )/, ''), `${f.maxGB} GB`) : '';
  return { word, tone, on, line: [reading, storage].filter(Boolean).join(' ') };
}
