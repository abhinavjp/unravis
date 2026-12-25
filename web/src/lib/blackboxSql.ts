import type { SqlSetupAnswer, ThisPc } from './blackbox';
import { SQLC_TEXT } from './copy/blackboxSqlCopy';
import { BBA_TEXT } from './copy/blackboxAreasCopy';
import { DETAIL } from './copy/blackboxDetailCopy';
import { CK_TEXT } from './copy/blackboxChecksCopy';

/** One line for a finished setup. */
export const setupLine = (a: SqlSetupAnswer): string => SQLC_TEXT.done({ installed: a.installed, started: a.started });

/** What the SQL section shows, from the recorder's own state. `login` is never about a saved SQL connection: the recorder signs in as its own Windows login. */
export interface SqlSection {
  kind: 'recording' | 'refused' | 'turned-off' | 'waiting' | 'not-installed' | 'stopped' | 'running' | 'none';
  /** The one plain sentence. */
  line: string;
  /** The grant script, only for a refusal that the script fixes. */
  script: string;
  /** Time of the last good read, only while recording. */
  lastOK?: string;
  /** True when the recorder's own turn-on is offered: the SQL part is not installed or not running yet. */
  canTurnOn: boolean;
}

/** The extra sentence for a retry reason (not a refusal): login and other say nothing more. */
const retryLine = (reason: string | undefined): string => {
  const t = SQLC_TEXT;
  switch (reason) {
    case 'query': return t.refusedQuery;
    case 'connect': return t.refusedConnect;
    case 'tls': return t.refusedTls;
    case 'timeout': return t.refusedTimeout;
    default: return '';
  }
};

const refusedLine = (reason: string | undefined): string => {
  const t = SQLC_TEXT;
  switch (reason) {
    case 'login': return t.refusedLogin;
    case 'query': return t.refusedQuery;
    case 'connect': return t.refusedConnect;
    case 'tls': return t.refusedTls;
    case 'timeout': return t.refusedTimeout;
    default: return t.refusedOther;
  }
};

export function sqlSectionOf(pc: Pick<ThisPc, 'installed' | 'sqlInstalled' | 'sqlRunning' | 'sqlState' | 'sqlReason' | 'sqlShowGrant' | 'sqlGrantScript' | 'sqlLastOK'>, when: (iso: string) => string = (s) => s): SqlSection {
  const t = SQLC_TEXT;
  if (!pc.installed) return { kind: 'none', line: '', script: '', canTurnOn: false };
  // The service manager decides first: a recorder that is not installed or stopped has no login to report on.
  if (!pc.sqlInstalled) return { kind: 'not-installed', line: t.statusNotInstalled, script: '', canTurnOn: true };
  if (!pc.sqlRunning) return { kind: 'stopped', line: t.statusStopped, script: '', canTurnOn: true };
  if (pc.sqlState === 'ok') return { kind: 'recording', line: t.recording + (pc.sqlLastOK ? '. ' + t.lastSample(when(pc.sqlLastOK)) : ''), script: '', lastOK: pc.sqlLastOK, canTurnOn: false };
  if (pc.sqlState === 'needs-grant') return { kind: 'refused', line: refusedLine(pc.sqlReason), script: pc.sqlShowGrant ? (pc.sqlGrantScript ?? '') : '', canTurnOn: false };
  // The reader turned itself off after repeated failures: only the owner's turn-on starts it again, so the button is offered.
  if (pc.sqlState === 'turned-off') return { kind: 'turned-off', line: [t.statusTurnedOff, retryLine(pc.sqlReason)].filter(Boolean).join(' '), script: '', canTurnOn: true };
  if (pc.sqlState === 'waiting') return { kind: 'waiting', line: [t.statusWaiting, retryLine(pc.sqlReason)].filter(Boolean).join(' '), script: '', canTurnOn: false };
  if (pc.sqlState === 'starting') return { kind: 'waiting', line: t.statusStarting, script: '', canTurnOn: false };
  if (pc.sqlState === 'unknown') return { kind: 'running', line: t.statusUnknown, script: '', canTurnOn: false };
  return { kind: 'running', line: t.statusRunning, script: '', canTurnOn: false };
}

/** What this page knows about how the recorder signs in to SQL Server. `windows` is undefined while it is not known. */
export interface SqlSignInView {
  /** True: the recorder's own Windows login. False: a saved SQL login. Undefined: not known, so no method words are shown. */
  windows?: boolean;
  /** The saved SQL login name, only when it is known for certain. Never set for a Windows login. Trimmed: for the words on screen. */
  login?: string;
  /** The same login exactly as typed or kept, untrimmed: the grant script takes this one, so sqlLoginIdent refuses a leading space as the recorder does (FID-24). */
  grantLogin?: string;
  /** The recorder's own Windows account name (BL-1089), only for a Windows sign-in the recorder reports, and only when it gives the name. Kept apart from `login`, which is always a SQL login. */
  account?: string;
  /** The server the saved login is for, with the same rule as the login. */
  server?: string;
  /** True for a recorder that does not report how it signs in: the page shows the older words and offers the update. */
  oldRecorder: boolean;
}

/**
 * How the recorder signs in, from the two places that know. What was just typed and tested on this screen comes first. Otherwise the this-PC
 * block, and only when the recorder reports the facts (an older recorder gives nothing, even if this app kept a record: nothing can confirm it is
 * still true). The name and server come only from this app's own record (`sqlSignInFrom` "app"), and only for a SQL login.
 */
export function sqlSignInView(pc: Pick<ThisPc, 'installed' | 'sqlSignIn' | 'sqlLogin' | 'sqlServer' | 'sqlSignInFrom' | 'sqlSignInFacts' | 'recorderCapabilities'>, here: boolean, session?: { windows?: boolean; sqlUser?: string }): SqlSignInView {
  const facts = here && pc.sqlSignInFacts === true;
  // Only a recorder that answered (it listed its capabilities) and left this one out is "older"; one that could not be asked is not.
  const oldRecorder = here && pc.installed && pc.sqlSignInFacts === false && (pc.recorderCapabilities?.length ?? 0) > 0;
  const fromPc = facts && (pc.sqlSignIn === 'windows' || pc.sqlSignIn === 'sql') ? pc.sqlSignIn === 'windows' : undefined;
  const windows = session?.windows ?? fromPc;
  if (windows !== false) {
    const account = windows && facts && pc.sqlSignIn === 'windows' ? pc.sqlLogin?.trim() || undefined : undefined;
    return { windows, account, oldRecorder };
  }
  // Trimmed only to choose and to show; the grant gets the name as written (FID-24: " admin" is another login to SQL Server).
  const typed = session?.windows === false ? session.sqlUser ?? '' : '';
  const known = facts && pc.sqlSignInFrom === 'app' ? pc.sqlLogin ?? '' : '';
  const raw = typed.trim() ? typed : known.trim() ? known : '';
  const login = raw.trim() || undefined;
  const grantLogin = raw || undefined;
  const server = !typed.trim() && known.trim() && pc.sqlServer?.trim() ? pc.sqlServer.trim() : undefined;
  return { windows, login, grantLogin, server, oldRecorder };
}

/** The name the "No access" sentence uses: the SQL login, or the recorder's Windows account (the prototype's sqlWho, BL-1089). */
export const sqlWho = (view: Pick<SqlSignInView, 'login' | 'account'>): string | undefined => view.login ?? view.account;

/** The reasons for which the sign-in worked and the read was refused. For `login` nothing got in, and for the rest nothing was tried. */
const SIGNED_IN_REASONS = ['rights', 'query'];

/**
 * The "No access" sentence. It names the login (a SQL login, or the recorder's Windows account) only when the sign-in worked and the read was refused (reason rights or query) and the name is known.
 * It never depends on the state word: `needs-grant` also covers a refused sign-in and a service that was never tried.
 */
export const sqlNoAccessLine = (reason: string | undefined, login: string | undefined): string =>
  login && reason !== undefined && SIGNED_IN_REASONS.includes(reason) ? DETAIL.sqlDenied(login) : BBA_TEXT.sqlNeedsAccess;

/** The card's opening words: "Windows login. " or "Saved SQL login. ", or nothing while the method is not known. */
export const sqlMethodLead = (windows: boolean | undefined): string => windows === undefined ? '' : (windows ? DETAIL.sqlWindows : DETAIL.sqlLogin) + ' ';

/** The recorder reports a capability word. An absent list reads as "does not". */
export const hasCapability = (pc: Pick<ThisPc, 'recorderCapabilities'>, word: string): boolean => !!pc.recorderCapabilities?.includes(word);

/** The capability word of a recorder that deletes the query text it kept when the box is unticked. */
export const TEXT_PURGE = 'sql.textPurge';

/** Days kept when the settings do not say (the recorder's own default). */
const DEFAULT_KEEP_DAYS = 7;

/**
 * The line after a save that touched Text of the heaviest queries: "Query text is now recorded." whenever it is on after the save (the prototype says it after every save with the box ticked), and what happens to the
 * text already kept when it was switched off. Nothing when the box did not change. `pc` is the this-PC block read just after the save.
 */
export function queryTextLine(wasOn: boolean, nowOn: boolean, pc?: Pick<ThisPc, 'recorderCapabilities' | 'settings'>): string {
  if (nowOn) return CK_TEXT.textKept;
  if (!nowOn && wasOn) {
    const days = pc?.settings?.keepDays;
    return CK_TEXT.textUntick(!!pc && hasCapability(pc, TEXT_PURGE), Number.isInteger(days) && (days as number) > 0 ? (days as number) : DEFAULT_KEEP_DAYS);
  }
  return '';
}

/** The words after a passed SQL check on this PC: what is true (the recorder's last read worked), with the method and the login when they are known. */
export function sqlCheckPassedLine(view: SqlSignInView): string {
  if (view.windows === undefined) return DETAIL.checkSqlUnknown;
  if (view.windows) return DETAIL.checkSqlWindows;
  return view.login ? DETAIL.checkSqlLogin(view.login) : DETAIL.checkSqlSaved;
}

/**
 * The grant script as the person's SQL Server version needs it (prototype sqlScript): the "2019 and older: use VIEW SERVER STATE instead" comment line is
 * dropped because the version choice replaces it, and 2019 or older swaps the one permission name. 2022 or newer keeps VIEW SERVER PERFORMANCE STATE.
 */
export function sqlScriptFor(source: string, version: '2022' | '2019'): string {
  const script = source.split(/\r?\n/).filter((line) => !/^-- SQL Server 2019 (or|and) older/.test(line)).join('\n');
  return version === '2019' ? script.replaceAll('VIEW SERVER PERFORMANCE STATE', 'VIEW SERVER STATE') : script;
}

/** Where the login goes in the recorder's grant template for a SQL login (blackbox.SQLLoginPlaceholder). */
export const SQL_LOGIN_PLACEHOLDER = '{{login}}';

/** A character that does not print: control, format, private use, unassigned, surrogate, or any space but the plain one (Go's unicode.IsPrint is false). */
const NOT_PRINTED = /[\p{C}\p{Z}]/u;

/** SQL syntax a look-alike may not turn into under NFKC (a fullwidth bracket, a small hyphen). */
const SQL_SYNTAX = /[[\]';\-/*]/;

/**
 * FID-24: a SQL login written into a script as a bracketed identifier, with `]` doubled, or undefined for a name that cannot be written safely.
 * The rule is the recorder's (blackbox.SQLGrantScriptFor): no leading space (SQL Server keeps it), trailing U+0020 spaces dropped (SQL Server ignores
 * only those; a trailing tab, no-break space, newline or U+3000 stays and is refused as not printed), 1 to 128 UTF-16 units
 * (sysname), no semicolon, no `--`, `/*` or `*` + `/`, no U+FFFD, every character printable, and no character whose NFKC form is SQL syntax,
 * so the script an admin reads is the script SSMS runs. Both sides are checked against internal/blackbox/testdata/sql-login-ident.json.
 */
export function sqlLoginIdent(login: string): string | undefined {
  if (/^\p{White_Space}/u.test(login)) return undefined;
  const name = login.replace(/ +$/, '');
  if (name.length === 0 || name.length > 128) return undefined;
  if (name.includes(';') || name.includes('--') || name.includes('/*') || name.includes('*/')) return undefined;
  const bad = (c: string) => c === '\uFFFD' || (c !== ' ' && NOT_PRINTED.test(c)) || (!SQL_SYNTAX.test(c) && SQL_SYNTAX.test(c.normalize('NFKC')));
  if ([...name].some(bad)) return undefined;
  return '[' + name.split(']').join(']]') + ']';
}

/**
 * FID-24: the grant for the SQL login the recorder signs in with, from the recorder's own template (the Blackbox list answer's `helpScripts.sqlLogin`).
 * Undefined when there is no template, no login, or a login `sqlLoginIdent` refuses: the caller then shows the Windows-login script with the
 * "give these same rights to that login" line, as before. Split and join, never replaceAll: a replace string reads `$&`, `$$` and the like as
 * patterns, and a login may contain them.
 */
export function sqlGrantForLogin(template: string | undefined, login: string | undefined): string | undefined {
  if (!template || !login || !template.includes(SQL_LOGIN_PLACEHOLDER)) return undefined;
  const ident = sqlLoginIdent(login);
  return ident ? template.split(SQL_LOGIN_PLACEHOLDER).join(ident) : undefined;
}
