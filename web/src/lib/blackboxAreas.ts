import type { BlackboxItem, ThisPc, Tone } from './blackbox';
import { BBA_TEXT as T } from './copy/blackboxAreasCopy';
import { techCards, type TechCard } from './blackboxStatus';

// The headline and the five small area cards of the Blackbox status screen (BBST-1/5). Every line comes from what the recorder reported;
// a part that was not read gets no card. The SQL, Redis and MongoDB cards come from techCards.

const DISK_WARN_PERCENT = 20;

function recorderCard(item: BlackboxItem): TechCard {
  const f = item.facts;
  const base = { id: 'recorder' as const, title: T.recorderTitle, sub: '' };
  switch (item.state.state) {
    case 'running': return { ...base, tone: 'good', word: T.recorderOn, note: f ? T.recorderNoteOn(f.effectiveIntervalSeconds ?? f.intervalSeconds) : T.recorderNoteNone };
    case 'running-late': return { ...base, tone: 'warn', word: T.recorderLate, note: T.recorderNoteLate };
    case 'disk-low': return { ...base, tone: 'bad', word: T.recorderDisk, note: T.recorderNoteDisk };
    case 'stopped': return { ...base, tone: 'bad', word: T.recorderStopped, note: T.recorderNoteStopped };
    default: return { ...base, tone: item.state.tone, word: item.state.label || T.recorderNoFacts, note: item.state.detail || T.recorderNoteNone };
  }
}

function diskCard(item: BlackboxItem): TechCard | null {
  const free = item.facts?.freePercent;
  if (free == null) return null;
  const tone: Tone = item.state.state === 'disk-low' ? 'bad' : free < DISK_WARN_PERCENT ? 'warn' : 'good';
  const word = tone === 'bad' ? T.diskFull : tone === 'warn' ? T.diskLow : T.diskOk;
  return { id: 'disk', title: T.diskTitle, tone, word, sub: '', note: T.diskNote(Math.round(free)) };
}

function gapsCard(item: BlackboxItem): TechCard | null {
  const f = item.facts;
  if (!f) return null;
  return f.gaps > 0
    ? { id: 'gaps', title: T.gapsTitle, tone: 'idle', word: T.gapsSome, sub: '', note: T.gapsNote(f.gaps) }
    : { id: 'gaps', title: T.gapsTitle, tone: 'good', word: T.gapsNone, sub: '', note: T.gapsNoteNone };
}

function filesCard(item: BlackboxItem): TechCard | null {
  const f = item.facts;
  if (!f) return null;
  const unread = f.unread ?? 0;
  return unread > 0
    ? { id: 'files', title: T.filesTitle, tone: 'warn', word: T.filesUnread, sub: '', note: T.filesNoteUnread(unread) }
    : { id: 'files', title: T.filesTitle, tone: 'good', word: T.filesOk, sub: '', note: T.filesNote(f.files, f.keepDays ?? 0) };
}

const tzCard = (zoneName: string): TechCard => ({ id: 'tz', title: T.tzTitle, tone: 'good', word: T.tzOk, sub: '', note: T.tzNote(zoneName) });

/** Every card of one Blackbox, in the order of the approved screen: Recorder, SQL, Redis, MongoDB, Disk space, Gaps, Time zone, Files, then the sites card. */
export function areaCards(item: BlackboxItem, pc: ThisPc, when: (iso: string) => string, zoneName: string): TechCard[] {
  const db = techCards(item, pc, when);
  const pick = (id: TechCard['id']): TechCard[] => db.filter((c) => c.id === id);
  const rest = [diskCard(item), gapsCard(item), tzCard(zoneName), filesCard(item)].filter((c): c is TechCard => c !== null);
  return [recorderCard(item), ...pick('sql'), ...pick('redis'), ...pick('mongo'), ...rest, ...pick('sites')];
}

/** True when a card asks for the person: the recorder not recording, a database that failed, or a drive that is full. */
export const needsYou = (c: TechCard): boolean => (c.tone === 'bad' || c.tone === 'warn') && c.id !== 'sites' && c.id !== 'files';

export interface Headline { tone: Tone; text: string; sub: string }

/** The one-line headline over the cards. The sub line is always present (maybe empty) so the cards never move. */
export function headlineOf(cards: readonly TechCard[], item: BlackboxItem): Headline {
  const rec = cards.find((c) => c.id === 'recorder');
  const need = cards.filter(needsYou);
  const others = need.filter((c) => c.id !== 'recorder').map((c) => c.title);
  if (rec && rec.tone !== 'good') {
    const text = item.state.state === 'running-late' ? T.headLate : T.headStopped;
    return { tone: rec.tone, text, sub: others.length ? T.headAlso(others) : '' };
  }
  if (need.length) {
    const tone: Tone = need.some((c) => c.tone === 'bad') ? 'bad' : 'warn';
    const names = need.map((c) => c.title);
    return { tone, sub: '', text: names.length === 1 ? T.headOne(names[0]) : names.length === 2 ? T.headTwo(names[0], names[1]) : T.headMany(names.length) };
  }
  return { tone: 'good', text: T.headFine, sub: '' };
}
