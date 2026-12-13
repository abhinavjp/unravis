import type { MongoTlsMode, RedisCredentialRequest, ThisPc } from './blackbox';
import { REDISC_TEXT } from './copy/blackboxRedisCopy';

export type RedisKind = 'recording' | 'none' | 'refused' | 'down' | 'old' | 'denied' | 'not-trusted' | 'not-installed' | 'unknown';

export interface RedisSection {
  kind: RedisKind;
  /** The server's own sentence, or the fixed one for the kind. */
  line: string;
  chip: string;
  button: string;
  /** The read-only user script, only when the server says to show it. */
  script: string;
  showScript: boolean;
  /** False when Redis has no separate users (before version 6). */
  hasUserStep: boolean;
  hasCredential: boolean;
  lastOK?: string;
  needsAction: boolean;
}

const KIND_OF_STATE: Record<string, RedisKind> = {
  'ok': 'recording',
  'no-password-needed': 'recording',
  'password-needed': 'none',
  'password-refused': 'refused',
  'down': 'down',
  'too-old-for-user': 'old',
  'denied': 'denied',
  'not-trusted': 'not-trusted',
  'not-installed': 'not-installed'
};

const NEEDS_ACTION: RedisKind[] = ['none', 'refused', 'denied', 'old', 'down', 'not-trusted'];

/** The copy key of a kind: the table uses camelCase. */
type CopyKey = keyof typeof REDISC_TEXT.chip;
const copyKey = (kind: RedisKind): CopyKey => (kind === 'not-trusted' ? 'notTrusted' : kind === 'not-installed' ? 'notInstalled' : kind) as CopyKey;

export const redisChipFor = (kind: RedisKind): string => REDISC_TEXT.chip[copyKey(kind)];
export const redisButtonFor = (kind: RedisKind): string => REDISC_TEXT.button[copyKey(kind)];
export const redisAriaFor = (kind: RedisKind, name: string): string => REDISC_TEXT.aria(copyKey(kind), name);

export function redisSectionOf(pc: Partial<ThisPc> | undefined, fmtTime: (iso: string) => string = (s) => s): RedisSection {
  const state = pc?.redisState;
  const kind: RedisKind = (typeof state === 'string' && Object.prototype.hasOwnProperty.call(KIND_OF_STATE, state) && KIND_OF_STATE[state]) || 'unknown';
  const say = typeof pc?.redisSay === 'string' && pc.redisSay !== '' ? pc.redisSay : '';
  const showScript = pc?.redisShowScript === true;
  const lastOK = typeof pc?.redisLastOK === 'string' && pc.redisLastOK !== '' ? pc.redisLastOK : undefined;
  return {
    kind,
    line: say || REDISC_TEXT.line[copyKey(kind)],
    chip: redisChipFor(kind),
    button: redisButtonFor(kind),
    script: showScript ? (pc?.redisAclScript ?? '') : '',
    showScript,
    hasUserStep: kind !== 'old' && pc?.redisAclPossible !== false,
    hasCredential: pc?.redisHasCredential === true,
    lastOK: lastOK === undefined ? undefined : fmtTime(lastOK),
    needsAction: NEEDS_ACTION.includes(kind)
  };
}

const byteLength = (s: string): number => new TextEncoder().encode(s).length;

/** Mirrors ValidPassword and ValidUser in internal/bbredis/password.go. The server checks again. */
export function redisBodyOk(user: string, password: string): boolean {
  const pw = byteLength(password);
  if (pw < 1 || pw > 256 || /[\u0000-\u001f\u007f]/.test(password)) return false;
  if (user === '') return true;
  return byteLength(user) <= 64 && !/[\u0000- \u007f-\u009f]/.test(user);
}

/** The Encryption part of a Redis request: the person's choice, the CA file path with "custom", and the name on the certificate. */
export interface RedisEncryption { tlsMode: MongoTlsMode; caCertificatePath?: string; serverName?: string }

/** True when the person chose one of the On choices (the pre-check of the app cannot carry it, so the save route does the test). */
export const redisEncrypted = (enc?: RedisEncryption): boolean => !!enc && enc.tlsMode !== 'off';

/**
 * The request for "Save for the recorder". An empty user is left out. The password is never trimmed. The Encryption choice is always
 * sent (Off as "off"); the path only with "custom", the server name only with "system" or "custom", and only when typed.
 */
export function redisCredentialBody(user: string, password: string, enc?: RedisEncryption): RedisCredentialRequest {
  const u = user.trim();
  const body: Extract<RedisCredentialRequest, { password: string }> = u ? { user: u, password } : { password };
  if (!enc) return body;
  body.tlsMode = enc.tlsMode;
  if (enc.tlsMode === 'custom') body.caCertificatePath = (enc.caCertificatePath ?? '').trim();
  const name = (enc.serverName ?? '').trim();
  if ((enc.tlsMode === 'system' || enc.tlsMode === 'custom') && name) body.serverName = name;
  return body;
}
