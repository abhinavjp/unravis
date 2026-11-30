import type { Settings, SqlSetupAnswer, ThisPc } from './blackbox';
import { SQLC_TEXT } from './copy/blackboxSqlCopy';

export const SQL_PROFILES = ['standard', 'everything', 'deep'] as const;
export type SqlProfile = (typeof SQL_PROFILES)[number];

/** The profile the installed recorder runs with. A missing or unknown value reads as standard. */
export function profileOf(s: Settings | undefined): SqlProfile {
  const p = s?.sql?.profile;
  return p === 'everything' || p === 'deep' ? p : 'standard';
}

export const QUERY_TEXT_SIZES = [500, 1000, 2000, 4000] as const;
export const DEFAULT_QUERY_TEXT_SIZE = 1000;

/** True when the installed recorder keeps query text: the deep profile with the flag. Anything else keeps none. */
export const keepsQueryText = (s: Settings | undefined): boolean => profileOf(s) === 'deep' && s?.sql?.queryText === true;

/** The size cap in force, one of the offered sizes. */
export function queryTextSizeOf(s: Settings | undefined): number {
  const n = s?.sql?.queryTextMaxChars;
  return (QUERY_TEXT_SIZES as readonly number[]).includes(n ?? 0) ? (n as number) : DEFAULT_QUERY_TEXT_SIZE;
}

/** The settings with the chosen profile, the rest untouched. Standard is written as no block, so a plain install stays plain. */
export function withProfile(s: Settings, profile: SqlProfile, text: { on: boolean; size: number } = { on: false, size: DEFAULT_QUERY_TEXT_SIZE }): Settings {
  const next: Settings = { ...s };
  const block: NonNullable<Settings['sql']> = { ...s.sql, profile };
  // Query text exists only in the deep profile: any other choice drops the flag and the size, so it can never ride along unnoticed.
  if (profile === 'deep' && text.on) { block.queryText = true; block.queryTextMaxChars = text.size; }
  else { delete block.queryText; delete block.queryTextMaxChars; }
  const bare = profile === 'standard' && !(block.extras && block.extras.length);
  if (bare) delete next.sql;
  else next.sql = block;
  return next;
}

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
