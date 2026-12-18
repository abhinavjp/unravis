import type { MongoTlsMode, RedisCredentialRequest, ThisPc } from './blackbox';
import { REDISC_TEXT } from './copy/blackboxRedisCopy';
import { isThisPcHost } from './blackboxWhole';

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

/** A typed Redis host as the rules read it: trimmed, lower-cased, an IPv6 host without its brackets. */
export const redisHostKey = (host: string): string => host.trim().toLowerCase().replace(/^\[|\]$/g, '');

/** True when a Redis host is this PC: localhost, any 127.0.0.0/8 literal, ::1, or a name in `ownNames` (BBC-12). Empty is not a host. */
export function isThisPcRedis(host: string, ownNames: readonly string[] = []): boolean {
  const v = redisHostKey(host);
  return v !== '' && (isThisPcHost(v, ownNames) || /^127(\.\d{1,3}){3}$/.test(v));
}

/** True when a typed Redis host is not this PC (the other-server warning shows). An empty host is not far: it is asked for first. */
export const isFarRedis = (host: string, ownNames: readonly string[] = []): boolean => redisHostKey(host) !== '' && !isThisPcRedis(host, ownNames);

/** The host:port of the Redis on another computer that the recorder reads (BL-1205), or '' when it reads the Redis on this PC. */
export const redisFarAddress = (pc: Pick<ThisPc, 'redisRemoteAddress'> | undefined): string => pc?.redisRemoteAddress?.trim() ?? '';

/** "host:port" as the route and the screen write it: an IPv6 host is put in brackets. */
export function redisAddress(host: string, port: string | number): string {
  const h = host.trim().replace(/^\[|\]$/g, '');
  return (h.includes(':') ? '[' + h + ']' : h) + ':' + String(port).trim();
}

/** Splits a "host:port" the server sends (`redisRemoteAddress`): a bracketed IPv6 host, or one colon. Anything else is a host with no port. */
export function splitRedisAddress(address: string): { host: string; port: string } {
  const a = address.trim();
  const bracket = /^\[([^\]]+)\](?::(\d+))?$/.exec(a);
  if (bracket) return { host: bracket[1], port: bracket[2] ?? '' };
  const plain = /^([^:]+):(\d+)$/.exec(a);
  return plain ? { host: plain[1], port: plain[2] } : { host: a, port: '' };
}

/**
 * The request for "Save for the recorder". An empty user is left out. The password is never trimmed. The Encryption choice is always
 * sent (Off as "off"); the path only with "custom", the server name only with "system" or "custom", and only when typed.
 * `address` is the host:port of a Redis on another server: it comes with `acceptRemote: true` (the warning was shown on the form, and
 * saving is the person's yes). The Redis on this PC sends neither. With an address the Encryption choice must be given, or the server refuses.
 */
export function redisCredentialBody(user: string, password: string, enc?: RedisEncryption, address?: string): RedisCredentialRequest {
  const u = user.trim();
  const body: Extract<RedisCredentialRequest, { password: string }> = u ? { user: u, password } : { password };
  if (address) { body.address = address; body.acceptRemote = true; }
  if (!enc) return body;
  Object.assign(body, encryptionPart(enc));
  return body;
}

/**
 * The request for a saved Redis connection: its id alone for one on this PC (the server refuses any address or Encryption setting there);
 * for one on another server the accepted warning and the Encryption choice. Never an address: the saved record has it.
 */
export function redisSavedBody(savedId: string, far: boolean, enc?: RedisEncryption): RedisCredentialRequest {
  if (!far) return { savedId };
  return { savedId, acceptRemote: true, ...(enc ? encryptionPart(enc) : {}) };
}

function encryptionPart(enc: RedisEncryption): Pick<Extract<RedisCredentialRequest, { password: string }>, 'tlsMode' | 'caCertificatePath' | 'serverName'> {
  const part: ReturnType<typeof encryptionPart> = { tlsMode: enc.tlsMode };
  if (enc.tlsMode === 'custom') part.caCertificatePath = (enc.caCertificatePath ?? '').trim();
  const name = (enc.serverName ?? '').trim();
  if ((enc.tlsMode === 'system' || enc.tlsMode === 'custom') && name) part.serverName = name;
  return part;
}
