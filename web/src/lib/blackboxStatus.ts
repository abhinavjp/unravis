import { shownBytes, type BlackboxItem, type Settings, type ThisPc, type Tone } from './blackbox';
import { redisSectionOf, type RedisKind } from './blackboxRedis';
import { mongoSectionOf, type MongoKind } from './blackboxMongo';
import { MONGOC_TEXT } from './copy/blackboxMongoCopy';
import { BBS_TEXT as T } from './copy/blackboxStatusCopy';
import { BBY_TEXT as Y, type HelpDb } from './copy/blackboxWhyCopy';
import { notKnownReason } from './blackboxWhy';

/** One part of the machine the Blackbox looks at, with what Unravis has read about it. Nothing here is guessed. */
export interface TechCard { id: 'recorder' | 'sql' | 'redis' | 'mongo' | 'disk' | 'gaps' | 'tz' | 'files' | 'sites'; title: string; tone: Tone; word: string; sub: string; note: string; action?: { label: string };
  /** The state kind when this part needs the person to act (Redis and MongoDB only). */
  access?: string;
  /** Set on a card of a Blackbox on another server where Unravis cannot act: the card shows "How to set it up" for this database. */
  help?: HelpDb;
  /** Set on a card of a Blackbox on this PC: the card offers "Change", which opens this database's step with today's values. */
  change?: HelpDb }

/** A database card of a Blackbox on another server that the recorder's status page does not cover: it says so and shows how to set it up. */
function notKnownCard(id: HelpDb, title: string): TechCard {
  return { id, title, tone: 'idle', word: Y.notKnown, sub: '', note: notKnownReason(id), help: id };
}

/** "412 MB used of 5 GB". Only the parts that were read: no cap means no "of", no size means no line. */
export function usedLine(item: BlackboxItem): string {
  const f = item.facts;
  if (!f || !f.bytes) return '';
  const used = shownBytes(f.bytes);
  return f.maxGB ? T.usedOf(used, shownGB(f.maxGB)) : T.usedOnly(used);
}

function shownGB(gb: number): string {
  return String(Number(gb.toFixed(2))) + ' GB';
}

/** The summary parts, in order, for the line under the headline. Each part is left out when it was not read. */
export function stripParts(item: BlackboxItem, since: string): string[] {
  const parts: string[] = [];
  const used = usedLine(item);
  if (used) parts.push(used);
  if (since) parts.push(T.since(since));
  if (item.facts?.keepDays) parts.push(T.kept(item.facts.keepDays));
  return parts;
}

/** The SQL collector, from the recorder's own status page and the service manager. A Blackbox on another server shows the status page only. */
function sqlCard(item: BlackboxItem, pc: ThisPc, when: (iso: string) => string): TechCard | null {
  const card = sqlCardState(item, pc, when);
  if (!card) return null;
  // Another server: where the recorder's own page says it is not working, the card says how an admin there sets it up.
  if (!item.thisPc && !card.help && card.tone !== 'good' && card.word !== T.sqlWaiting && card.word !== T.sqlRetrying) card.help = 'sql';
  // This PC: Change opens the SQL step, when the recorder's own settings were read.
  if (item.thisPc && pc.installed && pc.settings) card.change = 'sql';
  return card;
}

function sqlCardState(item: BlackboxItem, pc: ThisPc, when: (iso: string) => string): TechCard | null {
  const q = item.facts?.sql;
  if (!q && !item.thisPc) return notKnownCard('sql', T.sqlTitle);
  if (!q && !(item.thisPc && pc.installed)) return null;
  const base = { id: 'sql' as const, title: T.sqlTitle, sub: '' };
  // The service manager is only read for the recorder on this PC.
  if (item.thisPc && pc.installed && !pc.sqlInstalled) return { ...base, tone: 'idle', word: T.sqlOff, note: T.sqlNoteOff };
  if (item.thisPc && pc.installed && pc.sqlInstalled && !pc.sqlRunning) return { ...base, tone: 'warn', word: T.sqlStopped, note: T.sqlNoteStopped };
  if (!q) return null;
  // "Collect SQL data below" exists only for the recorder on this PC, so a recorder elsewhere gets a note without it.
  const local = item.thisPc && pc.installed;
  if (q.state === 'denied') return { ...base, tone: 'warn', word: T.sqlGrant, note: local ? T.sqlNoteGrant : T.sqlNoteGrantRemote };
  if (q.state === 'auto-off') return { ...base, tone: 'bad', word: T.sqlTurnedOff, note: local ? T.sqlNoteTurnedOff : T.sqlNoteTurnedOffRemote };
  if (q.enabled && q.state === 'on' && q.lastOK) return { ...base, tone: 'good', word: T.sqlOn, sub: T.sqlLastOk(when(q.lastOK)), note: T.sqlNoteOn };
  if (q.state === 'backing-off') return { ...base, tone: 'warn', word: T.sqlRetrying, sub: q.lastOK ? T.sqlLastOk(when(q.lastOK)) : '', note: T.sqlNoteRetrying(q.failures ?? 0) };
  if (!q.enabled && q.state === 'off') {
    // On this PC the service manager already said it is installed and running, so "not set up" would contradict it.
    if (local && pc.sqlInstalled && pc.sqlRunning) return { ...base, tone: 'idle', word: T.sqlWaiting, note: T.sqlNoteRunsOff };
    return { ...base, tone: 'idle', word: T.sqlOff, note: local ? T.sqlNoteOff : T.sqlNoteOffRemote };
  }
  return { ...base, tone: 'idle', word: T.sqlWaiting, note: T.sqlNoteWaiting };
}

/** This PC's recorder, installed, but it said nothing (or 'unknown') about a database. True when the settings or the saved person's setup say it was set up. */
function wasSetUp(id: 'redis' | 'mongo', s: Settings | undefined, pc: ThisPc): boolean {
  const collectorOn = Object.entries(s?.collectors ?? {}).some(([key, c]) => key.startsWith(id) && c?.on === true);
  return !!s?.[id] || collectorOn || (id === 'mongo' && (!!pc.mongoHasCredential || !!pc.mongoAcceptedRemote));
}

/** The card for a database the recorder on this PC reports nothing about. "No report" (idle) when the settings were unread and nothing says it was set up. */
function silentCard(id: 'redis' | 'mongo', s: Settings | undefined, pc: ThisPc): TechCard | null {
  const title = id === 'redis' ? T.redisTitle : T.mongoTitle;
  if (wasSetUp(id, s, pc)) return { id, title, tone: 'warn', word: T.noReport, sub: '', note: T.noReportNote(title), action: { label: T.checkAgain }, access: 'unknown' };
  if (!s) return { id, title, tone: 'idle', word: T.noReport, sub: '', note: T.noReportUnread, action: { label: T.checkAgain }, access: 'unknown' };
  return { id, title, tone: 'idle', word: T.notSetUp, sub: '', note: T.notSetUpNote, action: { label: T.setUpButton }, change: id };
}

const REDIS_TONE: Record<RedisKind, Tone> = {
  recording: 'good', none: 'warn', refused: 'warn', denied: 'warn', old: 'warn', down: 'warn', 'not-trusted': 'warn', unknown: 'idle', 'not-installed': 'idle'
};

/** Redis: the recorder's own answer for this PC when it gave one; otherwise the settings only, and the card says so. */
function redisCard(item: BlackboxItem, s: Settings | undefined, pc: ThisPc, when: (iso: string) => string): TechCard | null {
  if (!item.thisPc) return notKnownCard('redis', T.redisTitle);
  // The recorder's own report is enough for a card: a recorder with the standard Redis choice saves no Redis block in its settings.
  const reported = pc.installed && typeof pc.redisState === 'string' && pc.redisState !== 'unknown' && pc.redisState !== 'not-installed';
  const unknownState = pc.installed && pc.redisState === 'unknown';
  const silent = pc.installed && (unknownState || pc.redisState === undefined);
  if (!s?.redis && !reported && !silent) return null;
  const choice = s?.redis ?? {};
  const off = s?.collectors?.['redis.info']?.on === false;
  if (off) return { id: 'redis', title: T.redisTitle, tone: 'idle', word: T.redisOff, sub: '', note: T.redisNoteOff };
  // Asked and not answered, or never set up: say which, instead of nothing.
  if (unknownState || (silent && !s?.redis)) return silentCard('redis', s, pc);
  const set = choice.profile ? choice.profile.charAt(0).toUpperCase() + choice.profile.slice(1) : 'Standard';
  // With the settings unread, the port and the set are not claimed.
  const port = s ? T.redisSub(choice.port ?? 6379, set) : '';
  if (item.thisPc && typeof pc.redisState === 'string') {
    const section = redisSectionOf(pc, when);
    const card: TechCard = {
      id: 'redis', title: T.redisTitle, tone: REDIS_TONE[section.kind], word: section.chip,
      sub: section.lastOK ? [port, T.redisLastOk(section.lastOK)].filter(Boolean).join(' · ') : port, note: section.line
    };
    if (section.needsAction || section.kind === 'recording') card.action = { label: section.button };
    if (section.needsAction) card.access = section.kind;
    if (pc.settings) card.change = 'redis';
    return card;
  }
  return { id: 'redis', title: T.redisTitle, tone: 'idle', word: T.redisSet, sub: port, note: T.redisNote, ...(pc.settings ? { change: 'redis' as const } : {}) };
}

const MONGO_TONE: Record<MongoKind, Tone> = {
  recording: 'good', none: 'warn', refused: 'warn', denied: 'warn', wide: 'warn', down: 'warn', 'not-trusted': 'warn', unknown: 'idle', 'not-installed': 'idle'
};

/** MongoDB: only for this PC, only when the recorder gave a state worth showing or the settings name Mongo. Never a made-up state. */
function mongoCard(item: BlackboxItem, s: Settings | undefined, pc: ThisPc, when: (iso: string) => string): TechCard | null {
  const card = mongoCardState(item, s, pc, when);
  // MongoDB has no wizard step, so Change opens its Connect pop-up. A card that already has that button does not get a second one.
  if (card && item.thisPc && pc.installed && !card.action) card.change = 'mongo';
  return card;
}

function mongoCardState(item: BlackboxItem, s: Settings | undefined, pc: ThisPc, when: (iso: string) => string): TechCard | null {
  if (!item.thisPc) return notKnownCard('mongo', T.mongoTitle);
  const section = mongoSectionOf(pc, when);
  const port = s?.mongo ? T.mongoSub(s.mongo.port ?? 27017) : '';
  if (section.kind !== 'unknown' && section.kind !== 'not-installed') {
    const sub = section.lastOK ? [port, T.mongoLastOk(section.lastOK)].filter(Boolean).join(' · ') : port;
    const card: TechCard = { id: 'mongo', title: T.mongoTitle, tone: MONGO_TONE[section.kind], word: section.chip, sub, note: pc.mongoSay ? section.line : MONGOC_TEXT.cardLine[section.kind === 'not-trusted' ? 'notTrusted' : section.kind] ?? section.line };
    if (section.needsAction || section.kind === 'recording') card.action = { label: section.button };
    if (section.needsAction) card.access = section.kind;
    return card;
  }
  const raw = pc.mongoState;
  if (pc.installed && (raw === 'unknown' || (raw === undefined && !s?.mongo))) return silentCard('mongo', s, pc);
  if (!s?.mongo) return null;
  return { id: 'mongo', title: T.mongoTitle, tone: 'idle', word: T.mongoSet, sub: port, note: T.mongoNote };
}

function sitesCard(s: Settings | undefined): TechCard | null {
  if (!s) return null;
  const targets = s.targets ?? [];
  const pools = targets.filter((t) => t.kind === 'appPool').length;
  const services = targets.length - pools;
  return targets.length === 0
    ? { id: 'sites', title: T.sitesTitle, tone: 'idle', word: T.sitesNone, sub: '', note: T.sitesNoteNone }
    : { id: 'sites', title: T.sitesTitle, tone: 'good', word: T.sitesPicked, sub: '', note: T.sitesNotePicked(pools, services) };
}

/** The cards for one Blackbox. Only parts with something read are listed: no card for the Salt minion, nothing Unravis cannot see. */
export function techCards(item: BlackboxItem, pc: ThisPc, when: (iso: string) => string): TechCard[] {
  const settings = item.thisPc ? pc.settings : undefined;
  return [sqlCard(item, pc, when), redisCard(item, settings, pc, when), mongoCard(item, settings, pc, when), sitesCard(settings)].filter((c): c is TechCard => c !== null);
}
