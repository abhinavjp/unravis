import type { CheckConnectionAnswer, CheckConnectionRequest } from './types';
import { CHK_TEXT, type CheckKind, type CheckState } from './copy/blackboxCheckCopy';

/**
 * Pure helpers for "Check connection" (no Svelte, no network): the keys, the state of one source, the plain sentence, the summary
 * line, the Redis address rules and the one-after-another runner. The store in blackboxCheck.svelte.ts and the components use them.
 */

export const CHECK_KINDS: CheckKind[] = ['sql', 'redis', 'mongo'];
/** How long Check again stays closed after a refused sign-in: a second try with the same sign-in can lock the account. */
export const LOCK_AFTER_REFUSAL_MS = 5000;
/** The app gives a check 8 seconds. The counter stops there. */
export const CHECK_BUDGET_SECONDS = 8;

/** One result of one source: either the app's answer or, when the app could not be asked, a plain sentence. */
export interface CheckEntry {
  phase: 'run' | 'done';
  startedAt: number;
  at: number;
  res?: CheckConnectionAnswer;
  /** Set when the app could not be asked at all (closed, locked, lost). Never a database answer. */
  error?: string;
  /** The person stopped waiting. A late answer is not shown. */
  stopped?: boolean;
  /** Check again opens at this time (a refused sign-in closes it for a few seconds). 0 = open. */
  lockUntil: number;
}

/** The key of one source: where it is (a Blackbox id, or "setup") and which database. */
export const checkKey = (scope: string, kind: CheckKind): string => scope + '.' + kind;

/** What the sticker says. `isSet` is false when there is nothing to check (no saved connection, no address). */
export function stateOf(entry: CheckEntry | undefined, isSet: boolean): CheckState {
  if (!isSet) return 'notset';
  if (!entry) return 'idle';
  if (entry.phase === 'run') return 'run';
  if (entry.error) return 'fail';
  // The app itself can say "not set up" (for example a typed server name it cannot use): the sticker is Not set up, not Failed.
  if (entry.res) return entry.res.ok ? 'ok' : entry.res.reasonCode === 'not_set_up' ? 'notset' : 'fail';
  return 'idle';
}

/** The app's sentence for a passed check starts with "Works." The sticker already says Passed, so that word is dropped. */
export function plainSentence(res: CheckConnectionAnswer): string {
  const text = res.plain.trim();
  if (res.ok && text.startsWith('Works. ')) return text.slice('Works. '.length);
  return text;
}

export const seconds = (ms: number): string => (Math.max(0, ms) / 1000).toFixed(1);

/** The whole seconds a running check has used, never more than the budget. */
export function secondsUsed(startedAt: number, now: number): number {
  return Math.min(CHECK_BUDGET_SECONDS, Math.max(0, Math.floor((now - startedAt) / 1000)));
}

/** True while a refused sign-in keeps Check again closed. */
export const isLocked = (entry: CheckEntry | undefined, now: number): boolean => !!entry && entry.lockUntil > now;

/** A fresh entry for a finished answer. A refusal closes Check again for a few seconds. */
export function finishedEntry(startedAt: number, res: CheckConnectionAnswer, now: number): CheckEntry {
  return { phase: 'done', startedAt, at: now, res, lockUntil: res.reasonCode === 'login_refused' ? now + LOCK_AFTER_REFUSAL_MS : 0 };
}

export function failedEntry(startedAt: number, now: number): CheckEntry {
  return { phase: 'done', startedAt, at: now, error: CHK_TEXT.noAnswer, lockUntil: 0 };
}

/** The summary line of the Connections section. */
export function summaryText(states: CheckState[]): string {
  const set = states.filter((s) => s !== 'notset');
  if (!set.length) return CHK_TEXT.summaryNone;
  const running = states.filter((s) => s === 'run').length;
  if (running) return CHK_TEXT.summaryRunning(running);
  const done = states.filter((s) => s === 'ok' || s === 'fail');
  if (!done.length) return '';
  const ok = states.filter((s) => s === 'ok').length;
  const left = states.filter((s) => s === 'idle').length;
  if (ok === set.length) return set.length === 3 ? CHK_TEXT.summaryAllThree : CHK_TEXT.summaryAll(set.length);
  if (ok === 0 && !left) return CHK_TEXT.summaryNonePassed;
  return CHK_TEXT.summaryMixed(ok, set.length, left);
}

/* ---------------------------------------------------------------- addresses */

/** A port typed in a box: a whole number from 1 to 65535, else 0. */
export function parsePort(text: string): number {
  const t = text.trim();
  if (!/^\d{1,5}$/.test(t)) return 0;
  const n = Number(t);
  return n >= 1 && n <= 65535 ? n : 0;
}

const LOCAL = new Set(['localhost', '127.0.0.1', '::1', '[::1]']);

/** The host of "host", "host:port" or "mongodb://host:port/...". Lower case, no brackets. Empty when none is found. */
export function hostOf(text: string): string {
  let t = text.trim().toLowerCase();
  if (!t) return '';
  t = t.replace(/^[a-z][a-z0-9+.-]*:\/\//, '');
  t = t.replace(/^[^@/]*@/, '');
  t = t.split(/[/?#]/)[0];
  if (t.startsWith('[')) return t.slice(1, t.indexOf(']') === -1 ? undefined : t.indexOf(']'));
  // a name with several commas is a replica set list: the first host stands for it
  t = t.split(',')[0];
  const colon = t.lastIndexOf(':');
  return colon > 0 && !t.slice(colon + 1).includes(':') && /^\d*$/.test(t.slice(colon + 1)) ? t.slice(0, colon) : t;
}

/** True when two server texts name the same machine ("localhost" and "127.0.0.1" count as the same). */
export function sameHost(a: string, b: string): boolean {
  const x = hostOf(a), y = hostOf(b);
  if (!x || !y) return false;
  if (x === y) return true;
  return LOCAL.has(x) && LOCAL.has(y);
}

/** The saved entries whose server matches `host`, in the order given. Empty `host` matches nothing. */
export function matchingBy<T>(items: readonly T[], host: string, serverOf: (item: T) => string): T[] {
  if (!host) return [];
  return items.filter((it) => sameHost(serverOf(it), host));
}

/* ---------------------------------------------------------------- running */

/** One thing to check: where its answer goes, and what to send. The body is built when it is time to ask (a typed password is read then). */
export interface CheckJob { key: string; body: () => CheckConnectionRequest }

/**
 * Runs the jobs one after another. At most one request is in flight. `cancelled` is read before each one, so a stop between two
 * checks ends the run. Returns the number of checks that were asked.
 */
export async function runInOrder(jobs: readonly CheckJob[], runOne: (job: CheckJob) => Promise<void>, cancelled: () => boolean): Promise<number> {
  let asked = 0;
  for (const job of jobs) {
    if (cancelled()) break;
    await runOne(job);
    asked++;
  }
  return asked;
}

/* ---------------------------------------------------------------- which sources a Blackbox has */

/** A saved SQL Server entry or a saved MongoDB connection, reduced to what the picker needs. */
export interface Candidate { id: string; label: string; server: string }

/** What the check knows about one database of one Blackbox: whether it can be checked, where, and what a press sends. */
export interface Resolved {
  kind: CheckKind;
  /** False: nothing is set up to check ("Not set up"). */
  set: boolean;
  /** A short line saying where the check goes. */
  addr: string;
  /** SQL Server on this PC: the recorder's own Windows login is asked. */
  thisPc: boolean;
  /** SQL Server and MongoDB: the saved entry that is asked. Empty when none is chosen. */
  savedId: string;
  candidates: Candidate[];
  /** True when the saved entry was chosen by its server matching the Blackbox's server, not by the person. */
  autoPicked: boolean;
  /** Redis: the server and port. Typed in the box when the Blackbox has no saved server entry. */
  host: string;
  port: number;
  askAddress: boolean;
  /** Redis: the address the Blackbox itself knows (this PC's recorder, or the saved server). Empty when none. */
  knownHost?: string;
}

export interface ResolveInput {
  thisPc: boolean;
  /** This PC only: what the recorder installed here reports. */
  pc?: { sqlInstalled?: boolean; redisState?: string; redisPort?: number; mongoState?: string };
  /** Another server: the saved server entry of this Blackbox (host as saved), else ''. */
  serverHost: string;
  sql: Candidate[];
  mongo: Candidate[];
  /** What the person chose in a picker, by kind. */
  picks: Partial<Record<CheckKind, string>>;
  /** The Redis address typed in the box. */
  typed: { host: string; port: string };
}

const REDIS_DEFAULT_PORT = 6379;

/** The recorder's own MongoDB words that mean MongoDB is on this PC and the recorder can be asked about it. */
export const mongoOnThisPc = (state: string | undefined): boolean => !!state && state !== 'not-installed' && state !== 'unknown';
const SERVER_WORD = 'Server ';

function saved(kind: 'sql' | 'mongo', all: Candidate[], inp: ResolveInput): Resolved {
  const host = inp.thisPc ? 'localhost' : inp.serverHost;
  const matches = matchingBy(all, host, (c) => c.server);
  const chosen = all.find((c) => c.id === inp.picks[kind]);
  const auto = !chosen && matches.length === 1 ? matches[0] : undefined;
  const pick = chosen ?? auto;
  return { kind, set: !!pick, addr: pick ? pick.label + (pick.server ? ', ' + pick.server : '') : '', thisPc: false, savedId: pick?.id ?? '', candidates: all, autoPicked: !!auto, host: '', port: 0, askAddress: false };
}

/** The three sources of one Blackbox: SQL Server, Redis and MongoDB. Pure; the page feeds it what it has read. */
export function resolveSources(inp: ResolveInput): Record<CheckKind, Resolved> {
  const sql: Resolved = inp.thisPc
    ? { kind: 'sql', set: !!inp.pc?.sqlInstalled, addr: "The recorder's own Windows login", thisPc: true, savedId: '', candidates: [], autoPicked: false, host: '', port: 0, askAddress: false }
    : saved('sql', inp.sql, inp);
  // MongoDB on this PC: the recorder's own saved read-only user is asked, like the Windows login for SQL Server. When the recorder
  // has not reported MongoDB here, a saved connection can still be picked.
  const mongo: Resolved = inp.thisPc && mongoOnThisPc(inp.pc?.mongoState)
    ? { kind: 'mongo', set: true, addr: CHK_TEXT.mongoThisPc, thisPc: true, savedId: '', candidates: [], autoPicked: false, host: '', port: 0, askAddress: false }
    : saved('mongo', inp.mongo, inp);
  // Redis: this PC's recorder says where its Redis is (the port from its settings); another server's address is its saved entry. The password is never known here.
  const known = inp.thisPc
    ? (inp.pc?.redisState && inp.pc.redisState !== 'not-installed' ? { host: '127.0.0.1', port: inp.pc.redisPort || REDIS_DEFAULT_PORT } : null)
    : (inp.serverHost ? { host: inp.serverHost, port: REDIS_DEFAULT_PORT } : null);
  // A server that has a saved address can still be told another one: what is typed in the row wins over the saved address (the fix button of Redis types into it).
  const typedHost = inp.typed.host.trim();
  const override = !inp.thisPc && typedHost !== '';
  const host = override ? typedHost : known ? known.host : typedHost;
  const port = override ? parsePort(inp.typed.port) : known ? known.port : parsePort(inp.typed.port);
  const redis: Resolved = {
    kind: 'redis', set: !!host && port > 0, addr: host && port > 0 ? SERVER_WORD + host + ', port ' + port : '', thisPc: false, savedId: '', candidates: [], autoPicked: false, host, port, askAddress: !known, knownHost: known ? known.host : ''
  };
  return { sql, redis, mongo };
}

/** What a press of Check connection sends for one source, or a plain sentence saying what is missing. A password is typed for this one call. */
export function requestFor(r: Resolved, password: string): CheckConnectionRequest | string {
  if (r.kind === 'sql') return r.thisPc ? { kind: 'sql', thisPc: true } : r.savedId ? { kind: 'sql', savedId: r.savedId } : CHK_TEXT.pickNone;
  if (r.kind === 'mongo') return r.thisPc ? { kind: 'mongo', thisPc: true } : r.savedId ? { kind: 'mongo', savedId: r.savedId } : CHK_TEXT.pickNone;
  if (!r.host) return CHK_TEXT.redisNeedHost;
  if (r.port < 1) return CHK_TEXT.redisNeedPort;
  return { kind: 'redis', host: r.host, port: r.port, password };
}
