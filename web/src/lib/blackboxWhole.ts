import type { CheckConnectionAnswer, RedisConnectionInput, RememberConnectionInput } from './types';
import { mongoAddressOk, type MongoEncryption } from './blackboxMongo';
import { BBW_TEXT as T } from './copy/blackboxWholeCopy';
import { BBS_TEXT as S } from './copy/blackboxStatusCopy';
import type { TechCard } from './blackboxStatus';
import type { RedisEncryption } from './blackboxRedis';
import type { SqlEncrypt } from './types';

// The pure parts of "Change the whole connection" (BBCK-11, BBST-4, BBST-8): which cards offer it, the shape checks that run before
// anything is sent, how an answer becomes one of four outcomes, and the words of the banner and the what-is-recorded summary.
// Nothing here holds, logs or returns a password: the forms are checked for presence and shape only.

export type WholeKind = 'sql' | 'redis' | 'mongo';

/** What a SQL connection really sent, for the words of a certificate failure: whether the server is this PC, whether the skip was sent, and the Encrypt choice. */
export interface SqlCertState { thisPc: boolean; trust: boolean; encrypt: SqlEncrypt }
export interface SqlWhole { /** What was sent, for the words of a certificate failure (see sqlCertificateWords). */ cert?: SqlCertState; server: string; windows: boolean; user: string; password: string; hasSavedPassword: boolean; /** BBC-03: the "Save this connection" tick. Absent: the form has no such tick (nothing is listed). */ keep?: boolean }
export interface RedisWhole { /** The typed server. Absent: this PC (127.0.0.1). */ host?: string; /** host:port of a Redis on another server, empty for the one on this PC. */ address?: string; port: string; user: string; password: string; hasSavedPassword: boolean; /** The Encryption choice. Absent: the form sends none (a saved id). */ enc?: RedisEncryption; /** BBC-03: the tick, and what is saved when it is on. Absent: no tick. */ keep?: boolean; entry?: RedisConnectionInput }
export interface MongoWhole { address: string; user: string; password: string; authDb?: string; /** The Encryption choice, and the token that answers the other-server warning. */ enc?: MongoEncryption; /** BBC-03: the tick, whether a saved connection is already in use, and what is saved when the tick is on. Absent: no tick. */ keep?: boolean; picked?: boolean; entry?: RememberConnectionInput }
/** Where the form stands: a failed card that was refused (sign-in rejected) needs a typed password; a saved connection may keep its own. */
export interface WholeContext { refused: boolean; picked: boolean }
/** The first problem decides where the focus goes. `all` lists every field that is wrong, so the form can mark them together. */
export interface WholeProblem { field: string; message: string; all?: Record<string, string> }

const MAX_VALUE = 120;
const SCRIPTY = /(\b(drop|delete|insert|select|exec|grant)\b\s)|[;`<>]|\$\(|--/i;
export const looksLikeScript = (s: string): boolean => SCRIPTY.test(s);
const ok = (v: boolean, field: string, message: string): WholeProblem | null => (v ? null : { field, message });

/** SQL server names: a name, an address, a name\instance, or a name,port. Never a link or a script. */
export function sqlServerProblem(server: string): string {
  const s = server.trim();
  if (s === '') return T.typeServer;
  if (looksLikeScript(s)) return T.serverIsScript;
  if (s.includes('://')) return T.serverIsLink;
  return /^[\w.\-()\\$, :]+$/.test(s) ? '' : T.serverBad;
}

/** The names that always mean this PC, whatever the server says its own names are. */
const THIS_PC = ['localhost', '.', '(local)', '127.0.0.1'];
/** Redis saved hosts could also be the IPv6 loopback before this rule moved here, so they stay this PC. */
const LOOPBACK6 = ['::1', '[::1]'];

/** True when a host is this PC: localhost, ".", "(local)", 127.0.0.1, or a name the server lists in `ownNames` (BBC-12, BBC-14). Case does not matter. */
export function isThisPcHost(host: string, ownNames: readonly string[] = []): boolean {
  const h = host.trim().toLowerCase();
  if (h === '') return false;
  return THIS_PC.includes(h) || LOOPBACK6.includes(h) || ownNames.some((n) => n.trim().toLowerCase() === h);
}

/** The host part of a typed SQL server: without a "tcp:" or "lpc:" start, a \instance or a ,port. */
export function sqlHostOf(server: string): string {
  return server.trim().replace(/^(tcp|lpc|np):/i, '').split('\\')[0].split(',')[0].trim();
}

/** True when the typed SQL server (name, name\instance, name,port) is this PC. */
export function isThisPcServer(server: string, ownNames: readonly string[] = []): boolean {
  // The page's own rule is the careful half of the server's: whatever it calls this PC, the server calls this PC (a table test holds the two together).
  // It does not know addresses or aliases; the server answers for those (see askThisPc in blackboxThisPc.ts). tcp: and np: starts, a [bracketed] host
  // and a \instance together with a ,port are not forms the server judges as this PC, so the page does not either.
  const s = server.trim().replace(/^lpc:/i, '');
  if (/^(tcp|np):/i.test(s) || s.startsWith('[')) return false;
  if (s.includes('\\') && s.includes(',')) return false;
  return isThisPcHost(sqlHostOf(s), ownNames);
}

/** MongoDB addresses: host:port, optionally behind mongodb://. A sign-in inside the address is refused. */
export function mongoAddressProblem(address: string): string {
  const a = address.trim();
  if (a === '') return T.typeAddress;
  if (looksLikeScript(a)) return T.addressIsScript;
  return mongoAddressOk(a) && /^(mongodb(\+srv)?:\/\/)?[\w.\-,:%]+(\/[^\s]*)?(\?[^\s]*)?$/i.test(a) ? '' : T.addressBad;
}

export function portProblem(port: string): string {
  const p = port.trim();
  const n = Number(p);
  return p !== '' && Number.isInteger(n) && n >= 1 && n <= 65535 ? '' : T.portBad;
}

export function validateSql(f: SqlWhole): WholeProblem | null {
  // Windows sign-in is the recorder's own login to the SQL Server on this PC, so there is no server name to type.
  if (f.windows) return null;
  const msg = sqlServerProblem(f.server);
  if (msg) return { field: 'server', message: msg };
  return ok(f.user.trim() !== '', 'user', T.typeUser) ?? ok(f.password !== '' || f.hasSavedPassword, 'password', T.typePassword);
}

/** A user name needs a password; a refused sign-in cannot be repeated with no password at all (the old one is refused). */
function blankPassword(user: string, password: string, usable: boolean, ctx: WholeContext, name: string): WholeProblem | null {
  if (user.trim() !== '' && password === '' && !usable) return { field: 'password', message: T.userNoPassword };
  if (ctx.refused && password === '' && !usable) return { field: 'password', message: T.stillRefused(name) };
  return null;
}

export function validateRedis(f: RedisWhole, ctx: WholeContext): WholeProblem | null {
  const bad = portProblem(f.port);
  if (bad) return { field: 'port', message: bad };
  if ([f.port, f.user, f.password].some((v) => v.length > MAX_VALUE)) return { field: 'port', message: T.tooLong };
  // The saved password of a saved connection never reaches this page, so it cannot be used for the check: it is typed again.
  return blankPassword(f.user, f.password, false, ctx, 'Redis');
}

export function validateMongo(f: MongoWhole, ctx: WholeContext): WholeProblem | null {
  const bad = mongoAddressProblem(f.address);
  if (bad) return { field: 'address', message: bad };
  if ([f.address, f.user, f.password].some((v) => v.length > MAX_VALUE)) return { field: 'address', message: T.tooLong };
  return blankPassword(f.user, f.password, false, ctx, 'MongoDB');
}

/** The other-server warning of the MongoDB routes: what to say, and the token that answers it when the request is sent again. */
export interface RemoteAsk {
  reason: string;
  /** The server's own main sentence. */
  what: string;
  /** The server's second sentence, about the Encryption choice. Empty when the choice was not made. */
  warning: string;
  token: string;
}

export type Outcome =
  | { r: 'ok' }
  /** The address is another server: the person is asked before anything is sent to it. */
  | { r: 'ask'; why: string; ask: RemoteAsk }
  | { r: 'rejected'; why: string; field?: string; code?: string }
  /** The server did not answer: the details may still be saved, untested. */
  | { r: 'unreachable'; why: string; code?: string }
  /** Signed in, but the login cannot read what the recorder reads. */
  | { r: 'noaccess'; why: string; code?: string };

const UNREACHABLE_CODES = ['cannot_reach', 'host_not_found', 'timeout', 'blocked_address', 'network'];
const NOACCESS_CODES = ['permission_missing', 'too_many_rights'];

/** An answer of the app's own check (Redis, or a saved SQL or MongoDB connection) as one of the four outcomes. */
export function outcomeOfAnswer(a: CheckConnectionAnswer): Outcome {
  if (a.ok) return { r: 'ok' };
  if (UNREACHABLE_CODES.includes(a.reasonCode)) return { r: 'unreachable', why: a.plain, code: a.reasonCode };
  if (NOACCESS_CODES.includes(a.reasonCode)) return { r: 'noaccess', why: a.plain, code: a.reasonCode };
  return { r: 'rejected', why: a.plain, code: a.reasonCode };
}

/**
 * HOTFIX-TRUST (BL-1208): the words of a failed certificate check, by what was really sent (never the fixed sentence of the server, which cannot know
 * whether the tick is there). Another computer: the tick is for this PC only (BBC-06), so the way out is installing the certificate. This PC with
 * the tick off: tick it. This PC with the tick on: never asked to tick again; Strict ignores the tick, so it says so.
 */
export function sqlCertificateWords(s: SqlCertState): string {
  if (!s.thisPc) return T.certRemote;
  if (!s.trust) return T.certTick;
  return s.encrypt === 'strict' ? T.certStrict : T.certStillOn;
}

/** The server's own words for a failure that is about the certificate and the skip. */
const CERTIFICATE_CODES = ['certificate', 'trust-not-this-pc'];

/**
 * The code the SQL test route puts on a failed typed test (network and timeout are unreachable; everything else blocks the save).
 * With the state that was sent, a certificate failure gets the words of that state, the same for Test only and Start recording.
 */
export function outcomeOfSqlFailure(code: string | undefined, message: string, cert?: SqlCertState): Outcome {
  if (cert && code && CERTIFICATE_CODES.includes(code)) {
    // The server refusing the skip means it does not count this server as this PC: the words of another computer, whatever the page thought.
    return { r: 'rejected', why: sqlCertificateWords(code === 'trust-not-this-pc' ? { ...cert, thisPc: false } : cert), code };
  }
  return code === 'network' || code === 'timeout' ? { r: 'unreachable', why: message } : { r: 'rejected', why: message };
}

/**
 * HOTFIX-TRUST (BL-1208): the fixed sentence of a refused MongoDB or Redis encryption step asks for a CA file or an Encryption choice. When the form
 * already has that, the sentence is replaced by what is true. Empty: keep the server's own words.
 */
export function tlsStateWords(reason: string, tls: string, caPath: string): string {
  if (/-tls-untrusted$/.test(reason) && tls === 'custom' && caPath.trim() !== '') return T.tlsUntrustedCa;
  if (/-tls-needed$/.test(reason) && tls !== 'off') return T.tlsNeededChosen;
  if (/-tls-refused$/.test(reason) && tls === 'off') return T.tlsRefusedOff;
  return '';
}

export type BannerKind = 'fixed' | 'saved' | 'noaccess';

/** The first line of the next step: Fixed after a failed card was repaired, Saved after a first setup or a change, or still no access. */
export function bannerKindOf(o: Outcome, startedFailed: boolean): BannerKind {
  if (o.r === 'noaccess') return 'noaccess';
  return startedFailed && o.r === 'ok' ? 'fixed' : 'saved';
}

export const bannerText = (k: BannerKind): string => (k === 'fixed' ? T.bannerFixed : k === 'noaccess' ? T.bannerStillNoAccess : T.bannerSaved);

/** The line under the banner: what comes next. `untested` is a save-anyway; `first` is a first setup. */
export function nextLine(k: BannerKind, untested: boolean, first: boolean): string {
  if (k === 'noaccess') return T.nextAccess;
  if (untested) return T.nextUntested;
  return T.nextChoose + ' ' + (first ? T.nextFirst : T.nextChange);
}

/** "Tried 127.0.0.1:6379 with no user name and no password." Never the password itself. */
export function triedText(at: string, user: string, typedPassword: boolean): string {
  return T.tried(at, user.trim() ? T.triedUser(user.trim()) : T.triedNoUser, typedPassword ? T.triedTyped : T.triedNone);
}

/** Which cards offer "Change the whole connection": a database card that failed, was refused, got no answer or has no access. */
export function offersWhole(c: TechCard): c is TechCard & { id: WholeKind } {
  if (c.id === 'redis' || c.id === 'mongo') return !!c.access;
  return c.id === 'sql' && c.tone !== 'good' && c.tone !== 'idle' && [S.sqlGrant, S.sqlTurnedOff, S.sqlRetrying].includes(c.word);
}

/**
 * The note a person can send to the admin of another server: names the server and what is wrong, never a password or localhost, then how to
 * find the cause there (the recorder's read-only check), as the owner chose on 25 Dec 2026 in place of the design's separate screen (BL-AUD-086).
 */
export function adminNote(server: string, cards: readonly { title: string; note: string }[]): string {
  return [T.noteGreeting, '', T.noteIntro(server), ...cards.map((c) => T.noteLine(c.title, c.note)), '', T.noteCheckLead(server), '', T.noteCheckCommand, '', T.noteCheckSend, '', T.noteThanks].join('\n');
}

/**
 * A typed Redis server reduced to a bare host for the security note (BL-1205): no scheme, no sign-in (everything up to the last @), no port,
 * path, query or fragment. Anything that is not a plain host name, an IPv4 address or an IPv6 address comes out empty, so a pasted link can
 * never carry a user name or password into the note.
 */
export function redisNoteHost(typed: string): string {
  let s = typed.trim().replace(/^[a-z][a-z0-9+.-]*:\/\//i, '');
  const at = s.lastIndexOf('@');
  if (at >= 0) s = s.slice(at + 1);
  s = s.split(/[\/?#]/)[0];
  if (/\s/.test(s)) return '';
  const v6 = /^\[([0-9a-f:.]+)\](?::\d{1,5})?$/i.exec(s);
  if (v6) return v6[1].includes(':') ? v6[1] : '';
  if (/^[0-9a-f]*:[0-9a-f:.]*:[0-9a-f:.]*$/i.test(s)) return s;
  const plain = /^([a-z0-9._-]+)(?::\d{1,5})?$/i.exec(s);
  return plain ? plain[1] : '';
}

/** The note for whoever runs a Redis on another server: what the Blackbox wants to read, to allow it from this server only, to use TLS, and the read-only user script. */
export function redisSecurityNote(server: string, host: string, port: string, script: string): string {
  // BL-1205: the typed Server box can hold a pasted link with a password (redis://:secret@host). Only a bare host or a bare port goes into the note.
  const at = redisNoteHost(host) || T.redisNoteNoHost;
  const on = /^\d{1,5}$/.test(port.trim()) ? port.trim() : '';
  // The note carries the command only (prototype REDIS_CMD); the how-to lines around it in the recorder's script are for the person who runs it here.
  const setUser = script.split(/\r?\n/).map((line) => line.trim()).filter((line) => /^ACL SETUSER /i.test(line));
  const command = setUser.length ? setUser : script.trim() ? [script.trim()] : [];
  return [T.noteGreeting, '', T.redisNoteIntro(server, at, on || '6379'), T.redisNoteAsk(server), ...command, '', T.noteThanks].join('\n');
}

/** The request for something that is off by choice on another server: nothing is broken, so it asks instead of reporting. */
export function adminRequest(server: string, area: string): string {
  return [T.noteGreeting, '', T.requestIntro(server, area), T.requestAsk, '', T.noteThanks].join('\n');
}
