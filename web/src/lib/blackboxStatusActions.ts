import { blackboxApi, type BlackboxItem, type HelpScripts, type ThisPc } from './blackbox';
import type { AreaCard } from './blackboxAreas';
import { button, screenFor, type Mode, type Next, type Result } from './blackboxDetail';
import { GUIDE } from './copy/blackboxGuideCopy';
import { DETAIL as T } from './copy/blackboxDetailCopy';
import { BBA_TEXT as A } from './copy/blackboxAreasCopy';
import { adminNote, adminRequest, redisSecurityNote } from './blackboxWhole';
import { sqlGrantForLogin } from './blackboxSql';

export const folderOf = (item: BlackboxItem, pc: ThisPc) => item.thisPc && (pc.settings?.folder || pc.folder) || (item.kind !== 'url' ? item.location : '');

export function nextOf(id: Next['id'], name: string, mode: Mode, state: Next['state'], fixed = false): Next {
  const first = mode === 'setup';
  if (state === 'noaccess') return { id, state, text: T.savedNoAccess.replace(/^Sign-in saved\. /, ''), confirmation: T.savedNoAccess };
  if (state === 'untested') return { id, state, text: T.notTested, confirmation: T.savedUntested(id === 'sql' ? 'SQL' : name) };
  const confirmation = fixed ? T.fixedDb(name) : id === 'sql' ? first ? T.startedSql : T.savedSql : T.savedDb(name);
  return { id, state, text: fixed ? confirmation : first && id === 'sql' ? confirmation : T.connectionWorks, confirmation, first, fixed };
}

export function snapshotResult(path: string): Result {
  return { tone: 'good', lead: T.snapSaved, text: path, actions: [
    { ...button('r-copy', T.copyPath, 'quiet'), path },
    { ...button('r-open', T.openFolder, 'quiet'), path }
  ] };
}

export async function diskResult(item: BlackboxItem, pc: ThisPc, at: () => string): Promise<{ item: BlackboxItem; room: boolean; result: Result }> {
  const updated = await blackboxApi.check(item.id);
  const floor = pc.settings?.minFreePercent;
  const free = updated.facts?.freePercent;
  if (free === undefined || floor === undefined) return { item: updated, room: false, result: { tone: 'idle', lead: T.checkedWord, text: T.diskUnknown, at: at() } };
  if (free < floor) return { item: updated, room: false, result: { tone: 'bad', lead: T.stillFull, text: T.stillFullText(floor), at: at() } };
  const room = item.state.state === 'disk-low' && updated.state.state === 'stopped';
  return { item: updated, room, result: { tone: 'good', lead: T.checkedWord, text: room ? T.diskRoom(floor) : T.diskAllowed(Math.round(free)), at: at(),
    actions: room ? [button('r-rec', T.openRecorder, 'quiet', screenFor('recorder', 'r-rec'))] : undefined } };
}

/** What Check again says when more than one place is watched: the same line the card shows, red only when the recording drive needs the person. */
export function disksCheckResult(card: AreaCard, at: string, before?: AreaCard): Result | undefined {
  if (!card.disks) return undefined;
  // A place that could not be read before and answers now is named, as the prototype does.
  const answers = (before?.disks?.places ?? []).filter((p) => p.unreadable && card.disks?.places.some((q) => q.name === p.name && !q.unreadable && !q.waiting)).map((p) => p.name);
  if (answers.length && !card.disks.places.some((p) => p.unreadable)) return { tone: 'good', lead: T.checkedWord, text: answers.join(', ') + T.answersNow, at };
  return { tone: card.disks.attn ? 'bad' : 'good', lead: card.disks.attn ? T.stillNeedsLook : T.checkedWord, text: card.disks.line, at };
}

export { redisSecurityNote };

/** The heading of the copied-note panel: the Redis security note has its own, every other note is for the server admin. */
export const noteTitle = (from: string): string => from === 'redis-far' ? A.redisNoteTitle : A.adminTitle;

/** `sqlLogin`: the SQL login the recorder signs in with, when known; a "No access" card's script then grants to it (FID-24), as the guide does. */
export function noteFor(name: string, cards: AreaCard[], scripts?: HelpScripts, sqlLogin?: string): string {
  // Something off by choice on another server is asked for, not reported as a problem (DEV-12).
  if (cards.length === 1 && cards[0].off === 'off' && cards[0].id !== 'recorder') return adminRequest(name, cards[0].title);
  return adminNote(name, cards.map((card) => {
    // More than one drive or path watched: the note carries the drive lines (FID-22).
    if (card.id === 'disk' && card.disks) return { ...card, note: card.disks.admin };
    const script = card.id === 'sql' && card.word === A.noAccess ? sqlGrantForLogin(scripts?.sqlLogin, sqlLogin) ?? scripts?.sql
      : card.id === 'sql' && card.word === T.noLogin ? scripts?.sql
      : (card.id === 'redis' || card.id === 'mongo') && card.access === 'denied' ? scripts?.[card.id]
      : card.id === 'recorder' && card.word === T.serviceWord ? GUIDE.serviceScript : undefined;
    return script ? { ...card, note: (card.id === 'sql' ? GUIDE.sqlAdminLead : card.note) + '\n' + script } : card;
  }));
}

export async function copyStatusText(value: string): Promise<boolean> {
  if (!value) return false;
  try {
    await navigator.clipboard.writeText(value);
    return true;
  } catch {
    const dialog = document.querySelector('dialog.bb-status-pop[open]');
    if (!dialog) return false;
    const input = document.createElement('textarea');
    input.value = value;
    input.style.position = 'fixed';
    input.style.opacity = '0';
    dialog.append(input);
    try { input.select(); return document.execCommand('copy'); }
    catch { return false; }
    finally { input.remove(); }
  }
}
