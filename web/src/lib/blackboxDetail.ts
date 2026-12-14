import { shownBytes, type BlackboxItem, type ThisPc, type Tone } from './blackbox';
import type { AreaCard, StatusArea } from './blackboxAreas';
import { DETAIL as T } from './copy/blackboxDetailCopy';
import { BBA_TEXT as A } from './copy/blackboxAreasCopy';
import { BBS_TEXT as S } from './copy/blackboxStatusCopy';
import type { WholeKind } from './blackboxWhole';
import { sqlSignInView } from './blackboxSql';
import { DISKS } from './copy/blackboxDisksCopy';

export type View = 'detail' | 'sql-setup' | 'sql-grant' | 'db-change' | 'tz' | 'doctor';
export interface Screen { view: View; id: StatusArea; key: string }
export type Mode = 'ok' | 'saved' | 'setup' | 'grant' | 'signin' | 'address' | 'unknown';
export type RecorderMode = 'on' | 'paused' | 'disk' | 'room' | 'service' | 'stopped' | 'unknown';
export interface Button { key: string; label: string; style?: 'quiet' | 'primary' | 'danger'; screen?: Screen; path?: string }
export interface Result { tone: Tone; lead: string; text: string; /** The step after a failure, on its own line under the text (prototype `next-step`). */ next?: string; at?: string; actions?: Button[]; /** The audit trail could not take the entry of a save of another server. Shown as its own amber line. */ audit?: string }
export interface Next { id: WholeKind; state: 'ok' | 'untested' | 'noaccess'; confirmation: string; text: string; first?: boolean; fixed?: boolean; /** As Result.audit. */ audit?: string }
export interface Checked { at: string; text: string }
export interface SessionState { paused?: boolean; room?: boolean; db?: Partial<Record<WholeKind, Next['state']>>; windows?: boolean; sqlUser?: string }

export const isDatabase = (id?: StatusArea): id is WholeKind => id === 'sql' || id === 'redis' || id === 'mongo';
export const connectionView = (id: WholeKind): View => id === 'sql' ? 'sql-setup' : 'db-change';
export const screenFor = (id: StatusArea, key = `card:${id}`, view: View = 'detail'): Screen => ({ id, key, view });
/** The Check this PC screen. `key` is the data-key of the control that opened it, so Back lands the focus there again. */
export const doctorScreen = (key: string, id: StatusArea = 'recorder'): Screen => ({ id, key, view: 'doctor' });
export const button = (key: string, label: string, style?: Button['style'], screen?: Screen): Button => ({ key, label, style, screen });
export const wholeButton = (id: WholeKind): Button => button('whole', T.whole, undefined, screenFor(id, 'whole', connectionView(id)));
export const adminButton = button('admin', A.copyAdmin, 'primary');
/** Redis or MongoDB on another server whose Blackbox does not report it: nothing is known and nothing is there to act on (DEV-12). */
export const isNotKnown = (card: AreaCard, item: BlackboxItem, mode: Mode): boolean =>
  !item.thisPc && (card.id === 'redis' || card.id === 'mongo') && mode === 'unknown' && !!card.help && !card.off;
/** Redis or MongoDB asked on this PC and not answered (the "No report" card): it has its own note and a Check again button. */
export const isSilent = (card: AreaCard, mode: Mode): boolean =>
  mode === 'setup' && (card.id === 'redis' || card.id === 'mongo') && card.word === S.noReport && card.access === 'unknown' && card.action?.label === T.checkAgain;
export const dbMode = (card: AreaCard, session?: SessionState): Mode => {
  if (!isDatabase(card.id)) return 'unknown';
  if (session?.db?.[card.id] === 'untested') return 'saved';
  if (session?.db?.[card.id] === 'ok' || card.tone === 'good') return 'ok';
  if (card.id === 'sql') {
    if (session?.db?.sql === 'noaccess' || card.word === A.noAccess || card.word === T.noLogin) return 'grant';
    return card.tone === 'idle' && card.help ? 'unknown' : 'setup';
  }
  if (card.access === 'down') return 'address';
  if (card.access === 'refused' || card.access === 'none' || card.access === 'denied') return 'signin';
  return card.help ? 'unknown' : 'setup';
};

export function recorderMode(item: BlackboxItem, pc: ThisPc, session?: SessionState): RecorderMode {
  const diskPaused = item.state.state === 'disk-low' && item.state.tone === 'bad';
  // Keep the recorder actions in place while they are disabled during a restart.
  if (item.thisPc && item.restarting) {
    if (item.restarting.reason === 'start') return 'stopped';
    return diskPaused ? 'disk' : 'on';
  }
  if (session?.paused && item.thisPc) return 'paused';
  if (diskPaused) return 'disk';
  if (session?.room && item.thisPc) return 'room';
  if (item.state.state === 'running' || item.state.state === 'clock-differs' || item.state.state === 'running-late') return 'on';
  if (item.thisPc && pc.installed && pc.scanned && !pc.running) return 'service';
  if (item.state.state === 'stopped') return 'stopped';
  return 'unknown';
}

export function statusFacts(card: AreaCard, item: BlackboxItem, pc: ThisPc, mode: Mode, rec: RecorderMode, zone: string, when: (value?: string) => string, session: SessionState, driveFree?: number): [string, string][] {
  const f = item.facts;
  const s = item.thisPc ? pc.settings : undefined;
  const L = T.facts;
  const interval = s?.intervalSeconds ?? f?.intervalSeconds;
  const max = s?.maxGB ?? f?.maxGB;
  const keep = s?.keepDays ?? f?.keepDays;
  const floor = s?.minFreePercent ?? f?.minFreePercent;
  const used = f?.bytes === undefined ? '' : shownBytes(f.bytes).replace(/\.0+(?=\s)/, '');
  const size = max === undefined || !used ? used : T.size(used, max);
  const folder = s?.folder ?? (item.kind !== 'url' ? item.location : '');
  const drive = /^[a-z]:/i.exec(folder)?.[0];
  const n = (value?: number) => value?.toLocaleString('en-US');
  const longest = f?.longestGapSeconds;
  const duration = longest === undefined ? undefined : longest >= 3600 ? `${Number((longest / 3600).toFixed(1))} hours` : longest >= 60 ? `${Number((longest / 60).toFixed(1))} minutes` : `${longest} seconds`;
  // Off by choice or never set up: one fact, the state, and nothing else to read (DEV-12).
  if (card.off && card.id !== 'recorder') return [[L.state, card.off === 'setup' ? A.stateNotSetUp : A.off]];
  if (isNotKnown(card, item, mode)) return [[L.state, card.word]];
  const state = item.thisPc && item.restarting ? card.word : rec === 'on' ? A.recorderOn : rec === 'paused' ? T.pausedWord : rec === 'disk' ? T.stoppedDisk : rec === 'service' ? T.stoppedService : card.word;
  let pairs: [string, string | undefined][];
  switch (card.id) {
    case 'recorder': pairs = [[L.state, state], [L.reads, interval && T.every(interval) || undefined], [L.lastReading, when(f?.lastSample)], [L.program, f?.version ?? (item.thisPc ? pc.recorderVersion : undefined)], [L.computer, f?.host ?? item.recorderHost], [L.targets, s?.targets?.map((t) => /^Tailscale/i.test(t.name) ? T.network : t.name).join(', ')]]; break;
    case 'disk': pairs = card.disks ? [[L.used, size], [L.floor, floor ? DISKS.stopsAt(floor, card.disks.letter) : undefined], [L.kept, keep ? T.days(keep) : undefined]] : [[L.disk, drive ?? (item.thisPc ? undefined : T.driveUnnamed)], [L.free, f?.freePercent === undefined ? undefined : T.free(Math.round(f.freePercent), f.freeGB ?? driveFree)], [L.used, size], [L.floor, floor ? T.floor(floor) : undefined], [L.kept, keep ? T.days(keep) : undefined]]; break;
    case 'gaps': pairs = [[interval ? T.gaps(3 * interval) : card.title, n(f?.gaps)], [L.longest, duration], [L.window, keep ? T.gapWindow(keep) : undefined]]; break;
    case 'files': pairs = [[L.files, n(f?.files)], [L.readings, n(f?.samples)], [L.first, when(f?.firstSample)], [L.folder, folder], [L.size, size], [L.kept, keep ? T.days(keep) : undefined]]; break;
    case 'tz': pairs = [[L.shown, zone], [L.utc, 'UTC']]; break;
    case 'sql': {
      const profile = s?.sql?.profile;
      const signs = sqlSignInView(pc, item.thisPc, session);
      const reads = s?.sql?.queryText || profile === 'deep' ? T.queryNumbers : profile === 'everything' ? T.extraNumbers : profile === 'custom' ? T.customNumbers : T.numbers;
      pairs = mode === 'ok' ? [[L.signsIn, signs.windows === undefined ? undefined : signs.windows ? T.windowsMethod : T.sqlMethod], [L.reads, reads], [L.lastRead, when(item.thisPc ? pc.sqlLastOK || f?.sql?.lastOK : f?.sql?.lastOK)]] : [];
      break;
    }
    default: {
      const credential = card.id === 'redis' ? pc.redisHasCredential : pc.mongoHasCredential;
      const port = card.id === 'redis' ? s?.redis?.port ?? 6379 : s?.mongo?.port ?? 27017;
      pairs = mode === 'ok' ? [[L.port, item.thisPc ? String(port) : undefined], [L.signIn, item.thisPc && credential !== undefined ? credential ? T.savedHere : T.noPassword : undefined]] : [];
    }
  }
  return pairs.map(([label, value]) => [label, value || T.unknown]);
}

export function detailButtons(card: AreaCard, item: BlackboxItem, pc: ThisPc, mode: Mode, recorder: RecorderMode, guided: boolean, next?: Next): Button[] {
  const { id } = card;
  if (isNotKnown(card, item, mode)) return [];
  if (!item.thisPc) return [card.off === 'off' && id !== 'recorder' ? button('admin', A.copyRequest) : adminButton];
  if (next?.state === 'ok' && isDatabase(id)) return [wholeButton(id), button('done', T.done, 'primary')];
  if (id === 'tz') return [button('sub:tz', T.changeZone, 'primary', screenFor(id, 'sub:tz', 'tz'))];
  if (id === 'files' || id === 'disk') {
    const actions = [button('copy-path', T.copyFolderPath, 'quiet'), button('open-folder', id === 'disk' && card.disks ? DISKS.openRecordings : T.openFolder, 'primary')];
    if (id === 'disk' && (card.tone === 'bad' || card.tone === 'warn' || card.disks?.quiet)) actions.unshift(button('disk-check', T.checkAgain, 'quiet'));
    return actions;
  }
  if (id === 'recorder' && pc.installed) {
    const actions = [button('snap', A.snapshot, 'quiet')];
    if (recorder === 'on') actions.push(button('stop', A.stop, 'danger'));
    else if (recorder !== 'service' && recorder !== 'unknown') actions.push(button('start-rec', A.start, recorder === 'paused' ? undefined : 'primary'));
    return actions;
  }
  if (!isDatabase(id) || !pc.installed || guided) return [];
  const view = connectionView(id);
  const setup = (label: string, style?: Button['style']) => button(`sub:${view}`, label, style, screenFor(id, `sub:${view}`, view));
  const check = (style?: Button['style']) => button('check', T.check, style);
  // An older recorder does not say how it signs in: the same Update the recorder as the panel's, offered next to the card's own buttons.
  const update = id === 'sql' && sqlSignInView(pc, item.thisPc).oldRecorder ? [button('sql-update', T.sqlSignInUpdate, 'quiet')] : [];
  if (mode === 'ok') return [check('quiet'), setup(T.change), ...update];
  if (mode === 'saved') return [setup(T.change, 'quiet'), check('primary'), ...update];
  // Prototype (sql, mode grant): Check connection is a plain button, no quiet style.
  if (mode === 'grant') return [check(), wholeButton(id), button('sub:sql-grant', card.word === T.noLogin ? T.login : T.grant, 'primary', screenFor(id, 'sub:sql-grant', 'sql-grant'))];
  if (mode === 'address' || mode === 'signin') return [check('quiet'), wholeButton(id), setup(mode === 'address' ? T.changeAddress : T.changeSignIn, 'primary')];
  // Asked and not answered: Check again asks the recorder, the set-up button stays as a quiet one.
  if (isSilent(card, mode)) return [{ ...check('primary'), label: T.checkAgain }, setup(T.dbSetup(card.title), 'quiet')];
  // Optional and not turned on: a quiet button, never the one filled button (DEV-12).
  return [setup(id === 'sql' ? T.sqlSetup : T.dbSetup(card.title), card.off ? undefined : 'primary')];
}

export function detailSay(card: AreaCard, item: BlackboxItem, pc: ThisPc, mode: Mode, rec: RecorderMode): string {
  if (card.id === 'recorder' && item.thisPc && item.restarting) return '';
  if (card.id === 'recorder') return rec === 'paused' ? T.pausedSay : rec === 'room' ? T.room : rec === 'service' ? T.service : card.tone === 'good' ? '' : card.note;
  const floor = (item.thisPc ? pc.settings?.minFreePercent : undefined) ?? item.facts?.minFreePercent;
  // More than one place watched: the sentence comes with the summary (the recording drive first, then the quiet extras).
  if (card.id === 'disk' && card.disks) return card.disks.say;
  if (card.id === 'disk' && floor !== undefined) {
    if (card.tone === 'bad') return T.diskStopped(floor, /^([a-z]):/i.exec(pc.settings?.folder ?? (item.kind === 'url' ? '' : item.location))?.[1] ?? '');
    if (card.tone === 'warn') return T.diskWarn(floor);
  }
  if (mode === 'saved') return card.id === 'sql' ? T.uncheckedSql : T.uncheckedDb;
  if (card.off === 'off') return card.id === 'sql' ? item.thisPc ? A.sqlOffSayThisPc : A.sqlOffSayOther : card.note;
  if (isSilent(card, mode)) return card.note;
  if ((card.id === 'redis' || card.id === 'mongo') && mode === 'setup') return item.thisPc && card.word !== A.notSetUp ? T.notReported(card.title) : T.notFound(item.thisPc);
  if ((card.id === 'redis' || card.id === 'mongo') && card.word === A.noAnswer && item.thisPc) return card.note + ' ' + T.noAnswerMore(card.title);
  if (card.id === 'sql' && mode === 'setup' && card.word === S.sqlStopped) return card.note;
  return card.tone === 'warn' || card.tone === 'bad' || card.help ? card.note : '';
}
