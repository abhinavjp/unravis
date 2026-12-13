import type { MongoCredentialRequest, MongoTlsMode, ThisPc } from './blackbox';
import { MONGOC_TEXT } from './copy/blackboxMongoCopy';
import { BBA_TEXT } from './copy/blackboxAreasCopy';
import { FORM } from './copy/blackboxConnectionCopy';

/** The reason the server gives when the account can write and the first save needs the "I accept this" tick. */
export const MONGO_ROLE_TOO_WIDE = 'mongo-role-too-wide';

/** True when a refused save asks for the "I accept this" tick. */
export const mongoAsksAccept = (reason: unknown): boolean => reason === MONGO_ROLE_TOO_WIDE;

export type MongoKind = 'recording' | 'none' | 'refused' | 'down' | 'wide' | 'denied' | 'not-trusted' | 'not-installed' | 'unknown';

export interface MongoSection {
  kind: MongoKind;
  /** The server's own sentence, or the fixed one for the kind. */
  line: string;
  chip: string;
  button: string;
  /** The read-only user script, only when the server says to show it. */
  script: string;
  showScript: boolean;
  hasCredential: boolean;
  replicaSet: boolean;
  lastOK?: string;
  needsAction: boolean;
}

const KIND_OF_STATE: Record<string, MongoKind> = {
  'ok': 'recording',
  'no-credential-needed': 'recording',
  'credential-needed': 'none',
  'auth-refused': 'refused',
  'down': 'down',
  'wide': 'wide',
  'not-trusted': 'not-trusted',
  'denied': 'denied',
  'not-installed': 'not-installed'
};

const NEEDS_ACTION: MongoKind[] = ['none', 'refused', 'denied', 'wide', 'down', 'not-trusted'];

type CopyKey = keyof typeof MONGOC_TEXT.chip;
const copyKey = (kind: MongoKind): CopyKey => (kind === 'not-trusted' ? 'notTrusted' : kind === 'not-installed' ? 'notInstalled' : kind) as CopyKey;

export const mongoChipFor = (kind: MongoKind): string => MONGOC_TEXT.chip[copyKey(kind)];
export const mongoButtonFor = (kind: MongoKind): string => MONGOC_TEXT.button[copyKey(kind)];
export const mongoAriaFor = (kind: MongoKind, name: string): string => MONGOC_TEXT.aria(copyKey(kind), name);

export function mongoSectionOf(pc: Partial<ThisPc> | undefined, fmtTime: (iso: string) => string = (s) => s): MongoSection {
  const state = pc?.mongoState;
  const kind: MongoKind = (typeof state === 'string' && Object.prototype.hasOwnProperty.call(KIND_OF_STATE, state) && KIND_OF_STATE[state]) || 'unknown';
  const say = typeof pc?.mongoSay === 'string' && pc.mongoSay !== '' ? pc.mongoSay : '';
  const showScript = pc?.mongoShowScript === true;
  const lastOK = typeof pc?.mongoLastOK === 'string' && pc.mongoLastOK !== '' ? pc.mongoLastOK : undefined;
  return {
    kind,
    line: say || MONGOC_TEXT.line[copyKey(kind)],
    chip: mongoChipFor(kind),
    button: mongoButtonFor(kind),
    script: showScript ? (pc?.mongoAclScript ?? '') : '',
    showScript,
    hasCredential: pc?.mongoHasCredential === true,
    replicaSet: pc?.mongoReplicaSet === true,
    lastOK: lastOK === undefined ? undefined : fmtTime(lastOK),
    needsAction: NEEDS_ACTION.includes(kind)
  };
}

const byteLength = (s: string): number => new TextEncoder().encode(s).length;

/** The address is a host and port only. A sign-in inside it (user:pass@host, mongodb://...) is refused here too; the server checks again. */
export function mongoAddressOk(address: string): boolean {
  const a = address.trim();
  if (a === '' || byteLength(a) > 255) return false;
  return !a.includes('@') && !/[\u0000- \u007f-\u009f]/.test(a);
}

/** Mirrors the password and user limits of the recorder. The server checks again. */
export function mongoBodyOk(address: string, user: string, password: string): boolean {
  if (!mongoAddressOk(address)) return false;
  const pw = byteLength(password);
  if (pw < 1 || pw > 256 || /[\u0000-\u001f\u007f]/.test(password)) return false;
  return user !== '' && byteLength(user) <= 128 && !/[\u0000-\u001f\u007f-\u009f]/.test(user);
}

/** The Encryption part of a credential or test request: the person's choice, the CA file path with "custom", and the answer to a warning. */
export interface MongoEncryption { tlsMode: MongoTlsMode; caCertificatePath?: string; acceptToken?: string }

/**
 * The request for "Save for the recorder" and "Test only". The password and the user are passed as typed, never trimmed. An empty sign-in
 * database is left out. The Encryption choice is always sent (Off as "off"). The same request goes up again with the token to answer a warning.
 */
export function mongoCredentialBody(address: string, user: string, password: string, authDb = '', acceptWide = false, enc?: MongoEncryption): MongoCredentialRequest {
  const body: MongoCredentialRequest = { address: address.trim(), user, password };
  const db = authDb.trim();
  if (db) body.authDb = db;
  if (acceptWide) body.acceptWide = true;
  if (enc) {
    body.tlsMode = enc.tlsMode;
    if (enc.tlsMode === 'custom') body.caCertificatePath = (enc.caCertificatePath ?? '').trim();
    if (enc.acceptToken) { body.acceptRemote = true; body.acceptToken = enc.acceptToken; }
  }
  return body;
}

/** A saved connection is sent by its id alone. Only a stored Off is confirmed with tlsMode "off", which the server needs for another server. */
export function mongoSavedBody(savedId: string, storedTls: string, acceptToken?: string): MongoCredentialRequest {
  const body: MongoCredentialRequest = { savedId };
  if (storedTls === 'off') body.tlsMode = 'off';
  if (acceptToken) { body.acceptRemote = true; body.acceptToken = acceptToken; }
  return body;
}

/**
 * The BL-1040 paragraph of the MongoDB detail: only while the saved connection is a pinned other server. The Encryption words are the form's;
 * a mode this app does not know, or a date that is missing, is left out, never guessed. `when` is the screen's time helper: only its date part is shown.
 */
export function mongoRemoteLine(pc: Partial<ThisPc> | undefined, when: (iso: string) => string): string {
  const r = pc?.mongoAcceptedRemote;
  if (!r || typeof r.address !== 'string' || r.address === '') return '';
  const encryption = r.tlsMode && Object.prototype.hasOwnProperty.call(FORM.encWords, r.tlsMode) ? FORM.encWords[r.tlsMode] : '';
  const date = r.acceptedAt ? when(r.acceptedAt).split(', ')[0].trim() : '';
  return BBA_TEXT.mongoRemote(r.address, encryption, date === '-' ? '' : date);
}
