import { MONGOX_TEXT as T } from './copy/blackboxMongoConnectCopy';
import { clock, splitTicks, stepDots, startMode, undoPart } from './blackboxRedisFlow';
import type { Mode, Step1Plan } from './blackboxRedisFlow';

// The decisions of the "Connect Mongo to the recorder" popup. No Svelte and no DOM, so node tests can load it.
// The generic helpers are the Redis popup's own; only what differs for Mongo is written here.

export { clock, splitTicks, stepDots, startMode, undoPart };
export type { Mode, Step1Plan };

export type MongoFlowKind = 'recording' | 'none' | 'refused' | 'down' | 'wide' | 'not-trusted' | 'not-installed' | 'unknown';

/** The part of the Mongo section the popup reads. The server's Mongo section has these fields. */
export interface MongoFlowSection {
  kind: MongoFlowKind;
  line: string;
  showScript: boolean;
  script: string;
  lastOK?: string;
  /** How many databases the login saw, when the server sent a count. */
  databases?: number;
}

const OFFERS_USER: MongoFlowKind[] = ['none', 'refused'];

/** A Mongo account that can write needs the owner's tick before a sign-in is sent. */
export const mayTest = (section: Pick<MongoFlowSection, 'kind'>, accepted: boolean, busy: boolean): boolean => !busy && !(section.kind === 'wide' && !accepted);

/** The decision table of step 1: what the one primary button says and does. */
export function mongoStep1Plan(section: MongoFlowSection, accepted: boolean, busy: boolean, everChecked: boolean): Step1Plan {
  const kind = section.kind;
  const offersUser = OFFERS_USER.includes(kind) && section.showScript && section.script !== '';
  if (!everChecked && kind !== 'recording' && !offersUser) return { label: T.next, disabled: true, goes: 'none', note: T.nextLocked };
  if (kind === 'recording') return { label: T.next, disabled: busy, goes: 'step4' };
  if (OFFERS_USER.includes(kind)) {
    if (offersUser) return { label: T.makeUser, disabled: busy, goes: 'step2' };
    return { label: T.makeUser, disabled: true, goes: 'none', note: T.scriptMissing };
  }
  const label = busy ? T.checking : T.testAgain;
  if (!mayTest(section, accepted, false)) return { label, disabled: true, goes: 'recheck', note: T.acceptFirst };
  return { label, disabled: busy, goes: 'recheck' };
}

/**
 * The script as shown and copied. The Mongo script asks for the password inside mongosh (passwordPrompt()),
 * so no typed password is ever put into the text.
 */
export const mongoScript = (script: string): string => script;

/** The database count line, or '' when the server sent none. */
export const databasesText = (n: number | undefined): string => (typeof n === 'number' && Number.isInteger(n) && n >= 0 ? T.databases(n) : '');

/** What the result panel says for a checked section. */
export function resultText(section: Pick<MongoFlowSection, 'kind' | 'line' | 'lastOK' | 'databases'>, now: Date): string {
  if (section.kind !== 'recording') return T.testedAt(section.kind === 'wide' ? T.wide : section.line, clock(now));
  const count = databasesText(section.databases);
  const connected = T.connected + (count === '' ? '' : ' ' + count) + (section.lastOK ? T.lastRead(section.lastOK) : '');
  return T.testedAt(connected, clock(now));
}
