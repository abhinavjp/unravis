import type { RedisSection } from './blackboxRedis';
import { REDISX_TEXT as T } from './copy/blackboxRedisConnectCopy';

// The decisions of the "Connect Redis to the recorder" popup. No Svelte and no DOM, so node tests can load it.

/** The user the read-only script makes. The popup sends exactly this name after the script ran. */
export const READ_ONLY_USER = 'unravis-bb';
export const PLACEHOLDER = 'PASTE_A_PASSWORD';
const UNDO_MARK = 'To take the user away again:';

export type Mode = 'flow' | 'manage';
export type Goes = 'step2' | 'step4' | 'recheck' | 'none';
export type Skip2 = 'none' | 'already' | 'notNeeded';

export interface Step1Plan { label: string; disabled: boolean; goes: Goes; note?: string }
export interface StepDot { n: number; label: string; done: boolean; caption: string }
export interface TickPart { text: string; code: boolean }

export const startMode = (section: Pick<RedisSection, 'kind'>): Mode => (section.kind === 'recording' ? 'manage' : 'flow');

/** Old Redis needs the owner's tick before a password for it is sent. */
export const mayCheck = (section: Pick<RedisSection, 'kind'>, accepted: boolean, busy: boolean): boolean => !busy && !(section.kind === 'old' && !accepted);

/** The whole decision table of step 1: what the one primary button says and does. */
export function step1Plan(section: Pick<RedisSection, 'kind' | 'showScript' | 'script'>, accepted: boolean, busy: boolean, everChecked: boolean): Step1Plan {
  const kind = section.kind;
  const offersUser = (kind === 'none' || kind === 'refused' || kind === 'denied') && section.showScript && section.script !== '';
  if (!everChecked && kind !== 'recording' && !offersUser) return { label: T.next, disabled: true, goes: 'none', note: T.nextLocked };
  if (kind === 'recording') return { label: T.next, disabled: busy, goes: 'step4' };
  if (kind === 'none' || kind === 'refused' || kind === 'denied') {
    if (section.showScript && section.script !== '') return { label: T.makeUser, disabled: busy, goes: 'step2' };
    return { label: T.makeUser, disabled: true, goes: 'none', note: T.scriptMissing };
  }
  const label = busy ? T.checking : T.testAgain;
  if (kind === 'old' && !accepted) return { label, disabled: true, goes: 'recheck', note: T.acceptFirst };
  return { label, disabled: busy, goes: 'recheck' };
}

/** Hex SHA-256 of the password, the form Redis 6+ takes after `#` in ACL SETUSER. Computed in the browser. */
export async function passwordHashHex(password: string): Promise<string> {
  const digest = await globalThis.crypto.subtle.digest('SHA-256', new TextEncoder().encode(password));
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, '0')).join('');
}

/** The script with `>placeholder` replaced by `#<hash of the typed password>`, so the password itself is never in the text.
 *  An empty password leaves the placeholder. */
export async function scriptWithPasswordHash(script: string, password: string): Promise<string> {
  if (password === '') return script;
  return script.split('>' + PLACEHOLDER).join('#' + (await passwordHashHex(password)));
}

/** The part of the script that takes the user away again, or '' when the script has none. */
export function undoPart(script: string): string {
  const at = script.indexOf(UNDO_MARK);
  return at < 0 ? '' : script.slice(at);
}

/** The script without the undo part: only the lines that make the user. */
export function aclPart(script: string): string {
  const at = script.indexOf(UNDO_MARK);
  return (at < 0 ? script : script.slice(0, at)).trimEnd();
}

/** Splits on backticks: odd parts are code. A backtick with no partner stays as plain text. */
export function splitTicks(s: string): TickPart[] {
  const segs = s.split('`');
  const open = segs.length % 2 === 0;
  const parts: TickPart[] = [];
  segs.forEach((seg, i) => {
    const last = i === segs.length - 1;
    const strayTail = open && last;
    const text = strayTail ? '`' + seg : seg;
    if (text !== '') parts.push({ text, code: i % 2 === 1 && !strayTail });
  });
  return parts;
}

/** Step 2 is skipped when the section already works; older Redis has no user to make. */
export const skip2For = (section: Pick<RedisSection, 'hasUserStep'>): Skip2 => (section.hasUserStep ? 'already' : 'notNeeded');

/** The four dots. Step 3 is never shown on this PC (the password is saved with the check), so it reads "Already set" once passed. */
export function stepDots(step: number, skip2: Skip2): StepDot[] {
  return T.stepLabels.map((label, i) => {
    const n = i + 1;
    const done = step > n;
    let caption = '';
    if (done && n === 2) caption = skip2 === 'already' ? T.captionAlready : skip2 === 'notNeeded' ? T.captionNotNeeded : '';
    if (done && n === 3) caption = T.captionAlready;
    return { n, label, done, caption };
  });
}

const two = (n: number): string => String(n).padStart(2, '0');

/** HH:MM on the local clock. An unreadable time is shown as it came. */
export function clock(value: Date | string): string {
  const d = typeof value === 'string' ? new Date(value) : value;
  return Number.isNaN(d.getTime()) ? String(value) : two(d.getHours()) + ':' + two(d.getMinutes());
}

/** What step 2 says when the test after the script did not reach "recording". */
export function stepTwoText(section: Pick<RedisSection, 'kind' | 'line'>, now: Date): string {
  // The fixed sentences point to a button on step 1, so step 2 uses its own words for these kinds.
  const line = section.kind === 'refused' ? T.stillRefused
    : section.kind === 'none' ? T.stepTwoNone
    : section.kind === 'denied' ? T.stepTwoDenied
    : section.line;
  return T.testedAt(line, clock(now));
}

/** What the result panel says for a checked section. Old Redis shows the fixed old-Redis words. */
export function resultText(section: Pick<RedisSection, 'kind' | 'line' | 'lastOK'>, now: Date): string {
  if (section.kind === 'recording') return T.testedAt(T.connected + (section.lastOK ? T.lastRead(section.lastOK) : ''), clock(now));
  return T.testedAt(section.kind === 'old' ? T.old : section.line, clock(now));
}
