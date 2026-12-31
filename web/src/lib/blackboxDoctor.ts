import { NO_SESSION_MESSAGE, forgetSession, readSessionToken } from './api';
import { parseCollections, type Collection } from './blackboxDoctorCollections';
import { CHECK_HEAD, CHECK_TITLE, DOC, STEP_WORDS } from './copy/blackboxDoctorCopy';
import { noteRefused, reportedFetch } from './livenessCore';

/**
 * "Check this PC" (the doctor) in the Blackbox status pop-up: the typed client of the doctor routes and the pure rules
 * (what the checks mean, which steps follow, which checks to ask again, when to ask). No Svelte, no timers of its own.
 * The store in blackboxDoctorRun.svelte.ts and the components use it. Prototype: docs/prototypes/blackbox-doctor-journey.
 */

/* ------------------------------------------------------------------ the wire */

export type CheckState = 'ok' | 'warn' | 'fail' | 'unknown' | 'skipped';
export interface DoctorCheck { id: string; state: CheckState; reason?: string; say: string; fix?: string[] }
export interface DoctorReport {
  supported: boolean; version?: string; at?: string; verdict?: string; partial?: boolean; only?: string[]; truncated?: boolean; checks?: DoctorCheck[]; say?: string;
  /** What this PC records, one entry per recorder group (a full run only). */
  collections?: Collection[];
}
export type FixAction = 'start-recorder' | 'install-sql' | 'set-sql-port' | 'update-recorder' | 'apply-settings' | 'enable-sql' | 'repair-service' | 'repair-sql-service';
export type FixOutcome = 'done' | 'cancelled' | 'not-permitted' | 'failed' | 'timed-out' | 'refused' | 'partial';
export interface FixSpec { action: FixAction; title: string; consent: string; needsPort: boolean; manual: string[] }
export interface VerifyRow { id: string; state: string }
/** What a change ended as. The first seven are the recorder's outcomes; the rest are what this page knows when it could not ask. */
export type EndKind = FixOutcome | 'busy' | 'network' | 'session' | 'unexpected' | 'stopped';
export interface FixEnd { outcome: EndKind; reason: string; say: string; next: string; manual: string[]; verify: VerifyRow[] }
export interface PortCandidate { instance: string; port: number; source: string; listening: boolean; dynamic: boolean }
/** What saving the support bundle came to: the zip, or how it ended without one. */
export type BundleAnswer = { kind: 'saved'; path: string; zipBytes: number; files: number } | { kind: 'end'; end: FixEnd };
export interface PortAnswer { candidates: PortCandidate[]; found: boolean; say: string }

export const CHECK_STATES: readonly string[] = ['ok', 'warn', 'fail', 'unknown', 'skipped'];
export const FIX_OUTCOMES: readonly string[] = ['done', 'cancelled', 'not-permitted', 'failed', 'timed-out', 'refused', 'partial'];
/** The doctor asks the recorder for 15 s at most; the page gives up a little later. */
export const REPORT_TIMEOUT_MS = 20_000;
/** The recorder gives the Windows box 3 minutes (bbActionTimeout on the server). */
export const FIX_WAIT_SECONDS = 180;

/** Why the check itself could not be done. This is about the check, never about the recorder. */
export type FailKind = 'unavailable' | 'unsupported' | 'blocked' | 'timeout' | 'unreadable' | 'rate' | 'network' | 'session' | 'other';
export class DoctorFailure extends Error {
  readonly kind: FailKind;
  readonly status: number;
  readonly reason: string;
  constructor(kind: FailKind, status = 0, reason = '', message = '') {
    super(message || kind);
    this.name = 'DoctorFailure';
    this.kind = kind;
    this.status = status;
    this.reason = reason;
  }
}

/** The kind of failure by the server's reason first, then by the status. Never by text. */
export function failKind(status: number, reason: string): FailKind {
  switch (reason) {
    case 'unavailable': return 'unavailable';
    case 'doctor-blocked': return 'blocked';
    case 'doctor-timeout': return 'timeout';
    case 'doctor-unreadable': return 'unreadable';
    case 'rate': return 'rate';
    case 'no_session': return 'session';
    default: break;
  }
  if (status === 429) return 'rate';
  if (status === 504) return 'timeout';
  if (status === 401) return 'session';
  if (status === 503) return 'unavailable';
  return 'other';
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === 'object' && v !== null && !Array.isArray(v);

/** A report that is not shaped as the recorder's closed list is unreadable. */
export function parseReport(body: unknown): DoctorReport {
  if (!isRecord(body) || typeof body.supported !== 'boolean') throw new DoctorFailure('unreadable', 200, 'doctor-unreadable');
  if (!body.supported) return { supported: false, say: typeof body.say === 'string' ? body.say : '' };
  if (!Array.isArray(body.checks)) throw new DoctorFailure('unreadable', 200, 'doctor-unreadable');
  const checks: DoctorCheck[] = [];
  for (const raw of body.checks) {
    if (!isRecord(raw) || typeof raw.id !== 'string' || typeof raw.state !== 'string' || !CHECK_STATES.includes(raw.state)) throw new DoctorFailure('unreadable', 200, 'doctor-unreadable');
    checks.push({
      id: raw.id, state: raw.state as CheckState, reason: typeof raw.reason === 'string' ? raw.reason : '',
      say: typeof raw.say === 'string' ? raw.say : '', fix: Array.isArray(raw.fix) ? raw.fix.filter((f): f is string => typeof f === 'string') : []
    });
  }
  return {
    supported: true, version: typeof body.version === 'string' ? body.version : undefined, at: typeof body.at === 'string' ? body.at : undefined,
    verdict: typeof body.verdict === 'string' ? body.verdict : undefined, partial: body.partial === true, only: Array.isArray(body.only) ? body.only.filter((o): o is string => typeof o === 'string') : undefined,
    truncated: body.truncated === true, checks, collections: parseCollections(body.collections)
  };
}

/** The end of a change from the recorder's answer. An answer that is not shaped as promised is 'unexpected', never a success. */
export function parseFixAnswer(body: unknown): FixEnd {
  const result = isRecord(body) && isRecord(body.result) ? body.result : undefined;
  if (!result || typeof result.outcome !== 'string' || !FIX_OUTCOMES.includes(result.outcome)) return endOf('unexpected');
  const verify: VerifyRow[] = [];
  if (isRecord(body) && Array.isArray(body.verify)) for (const row of body.verify) if (isRecord(row) && typeof row.id === 'string' && typeof row.state === 'string') verify.push({ id: row.id, state: row.state });
  return {
    outcome: result.outcome as FixOutcome, reason: typeof result.reason === 'string' ? result.reason : '', say: typeof result.say === 'string' ? result.say : '',
    next: typeof result.next === 'string' ? result.next : '', manual: Array.isArray(result.manual) ? result.manual.filter((m): m is string => typeof m === 'string') : [], verify
  };
}

/** An end this page knows without an answer, in the page's own plain words. */
export function endOf(kind: Exclude<EndKind, FixOutcome> | 'failed', reason = ''): FixEnd {
  const o = DOC.out;
  const say = kind === 'busy' ? o.busy : kind === 'network' ? o.network : kind === 'session' ? o.session : kind === 'stopped' ? o.stopped : o.failed;
  const next = kind === 'busy' ? o.busyNext : kind === 'network' ? o.networkNext : kind === 'session' ? o.sessionNext : kind === 'stopped' ? o.stoppedNext : o.failedNext;
  return { outcome: kind, reason, say, next, manual: [], verify: [] };
}

/** An approval reason the recorder gives for the full check, by reason (same words as the other Windows approval steps). */
function endOfRefusal(status: number, reason: string, say: string): FixEnd {
  const kind: EndKind = status === 409 ? 'busy' : reason === 'declined' ? 'cancelled' : reason === 'no-admin' ? 'not-permitted' : reason === 'helper-changed' ? 'refused' : status === 504 || reason === 'timed-out' ? 'timed-out' : 'failed';
  const words = outcomeWords(kind);
  return { outcome: kind, reason, say: say || words.say, next: words.next, manual: [], verify: [] };
}

/** Plain words for an outcome, used when the recorder gave none. */
export function outcomeWords(kind: EndKind): { say: string; next: string } {
  const o = DOC.out;
  switch (kind) {
    case 'done': return { say: o.done, next: '' };
    case 'cancelled': return { say: o.cancelled, next: o.cancelledNext };
    case 'not-permitted': return { say: o.notPermitted, next: o.notPermittedNext };
    case 'timed-out': return { say: o.timedOut, next: o.timedOutNext };
    case 'refused': return { say: o.refused, next: o.refusedNext };
    case 'partial': return { say: o.partial, next: o.partialNext };
    case 'busy': return { say: o.busy, next: o.busyNext };
    case 'network': return { say: o.network, next: o.networkNext };
    case 'session': return { say: o.session, next: o.sessionNext };
    case 'stopped': return { say: o.stopped, next: o.stoppedNext };
    default: return { say: o.failed, next: o.failedNext };
  }
}

/** The one-line sentence shown for a change that ended: the recorder's own sentence first, then what to do. */
export const endLines = (end: FixEnd): { say: string; next: string } => {
  const words = outcomeWords(end.outcome);
  // The recorder's sentence for a closed Windows box says "press the button again"; the page says the same in its own words, so keep both short.
  return { say: end.say || words.say, next: end.next || words.next };
};

/* ------------------------------------------------------------------ the client */

const base = '/api/blackbox/this-pc/doctor';

export interface DoctorDeps { fetch?: (input: string, init?: RequestInit) => Promise<Response>; token?: () => string; forget?: () => void }
export interface ReportAsk { only?: readonly string[]; quiet?: boolean }
export type FullCheckAnswer = { kind: 'report'; report: DoctorReport } | { kind: 'end'; end: FixEnd } | { kind: 'not-built' };
export type DoctorApi = ReturnType<typeof createDoctorApi>;

export function createDoctorApi(deps: DoctorDeps = {}) {
  const doFetch = deps.fetch ?? ((input: string, init?: RequestInit) => fetch(input, init));
  const token = deps.token ?? readSessionToken;
  const forget = deps.forget ?? forgetSession;
  const noSession = () => new DoctorFailure('session', 401, 'no_session', NO_SESSION_MESSAGE);

  async function send(method: 'GET' | 'POST', path: string, body?: unknown, signal?: AbortSignal): Promise<Response> {
    const t = token();
    if (!t) throw noSession();
    const headers: Record<string, string> = { 'X-Audit-Token': t };
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    let response: Response;
    try {
      response = await reportedFetch(() => doFetch(base + path, { method, credentials: 'same-origin', signal, headers, body: body === undefined ? undefined : JSON.stringify(body) }));
    } catch (cause) {
      if (signal?.aborted || (cause instanceof DOMException && cause.name === 'AbortError')) throw cause;
      throw new DoctorFailure('network', 0, 'offline');
    }
    if (response.status === 401) { noteRefused(); forget(); throw noSession(); }
    return response;
  }
  async function readBody(response: Response): Promise<{ json?: unknown; text: boolean }> {
    try { return { json: await response.json(), text: false }; } catch { return { text: true }; }
  }
  async function failure(response: Response): Promise<DoctorFailure> {
    const { json } = await readBody(response);
    const reason = isRecord(json) && typeof json.reason === 'string' ? json.reason : '';
    const say = isRecord(json) && typeof json.error === 'string' ? json.error : '';
    return new DoctorFailure(failKind(response.status, reason), response.status, reason, say);
  }

  return {
    /** One pass. `only` asks for just those checks; `quiet` uses its own, calmer limit on the server. */
    async report(ask: ReportAsk = {}, signal?: AbortSignal): Promise<DoctorReport> {
      const q: string[] = [];
      if (ask.quiet) q.push('quiet=1');
      if (ask.only?.length) q.push('only=' + ask.only.map(encodeURIComponent).join(','));
      const response = await send('GET', q.length ? '?' + q.join('&') : '', undefined, signal);
      if (!response.ok) throw await failure(response);
      const { json, text } = await readBody(response);
      if (text) throw new DoctorFailure('unreadable', response.status, 'doctor-unreadable');
      const report = parseReport(json);
      if (!report.supported) throw new DoctorFailure('unsupported', 200, 'unsupported', report.say ?? '');
      return report;
    },
    /** The three changes Unravis can make after consent, with the recorder's own consent words. */
    async fixes(signal?: AbortSignal): Promise<FixSpec[]> {
      const response = await send('GET', '/fixes', undefined, signal);
      if (!response.ok) throw await failure(response);
      const { json } = await readBody(response);
      const list = isRecord(json) && Array.isArray(json.fixes) ? json.fixes : [];
      const out: FixSpec[] = [];
      for (const raw of list) {
        if (!isRecord(raw) || typeof raw.action !== 'string' || !isFixAction(raw.action)) continue;
        out.push({ action: raw.action, title: String(raw.title ?? ''), consent: String(raw.consent ?? ''), needsPort: raw.needsPort === true, manual: Array.isArray(raw.manual) ? raw.manual.filter((m): m is string => typeof m === 'string') : [] });
      }
      return out;
    },
    /** The SQL Server port read (read only) from this PC. */
    async sqlPort(signal?: AbortSignal): Promise<PortAnswer> {
      const response = await send('GET', '/sql-port', undefined, signal);
      if (!response.ok) throw await failure(response);
      const { json } = await readBody(response);
      const o = isRecord(json) ? json : {};
      const candidates: PortCandidate[] = [];
      if (Array.isArray(o.candidates)) {
        for (const c of o.candidates) {
          if (isRecord(c) && typeof c.port === 'number' && Number.isInteger(c.port) && c.port >= 1 && c.port <= 65535) candidates.push({ instance: String(c.instance ?? ''), port: c.port, source: String(c.source ?? ''), listening: c.listening === true, dynamic: c.dynamic === true });
        }
      }
      return { candidates, found: o.found === true && candidates.length > 0, say: typeof o.say === 'string' ? o.say : '' };
    },
    /**
     * Makes one change on this PC after Windows approval. The Windows box can stay open for 3 minutes: the call has no time limit of its own.
     * It never throws for a refusal: every ending, including "another change is running" (409) and "could not be asked", is a FixEnd.
     */
    async runFix(action: FixAction, port?: number, signal?: AbortSignal): Promise<FixEnd> {
      let response: Response;
      try {
        response = await send('POST', '/fix', port === undefined ? { action } : { action, port }, signal);
      } catch (cause) {
        if (cause instanceof DoctorFailure) return endOf(cause.kind === 'session' ? 'session' : 'network', cause.reason);
        throw cause;
      }
      const { json } = await readBody(response);
      if (response.status === 409) return endOf('busy', isRecord(json) && typeof json.reason === 'string' ? json.reason : 'busy-here');
      if (!response.ok) {
        const reason = isRecord(json) && typeof json.reason === 'string' ? json.reason : '';
        const say = isRecord(json) ? String(json.what ?? json.error ?? '') : '';
        const next = isRecord(json) && typeof json.next === 'string' ? json.next : '';
        const end = endOfRefusal(response.status, reason, say);
        return { ...end, next: next || end.next };
      }
      return parseFixAnswer(json);
    },
    /**
     * "Still stuck?": the recorder's own notes from the last 2 hours in one zip, after Windows approval (the recordings folder and the
     * recorder's settings are for administrators only). The page sends nothing: the server always asks for 2 hours. It never throws for a
     * refusal: every ending is a FixEnd, and a saved zip is its path and size.
     */
    async bundle(signal?: AbortSignal): Promise<BundleAnswer> {
      let response: Response;
      try {
        response = await send('POST', '/bundle', {}, signal);
      } catch (cause) {
        if (cause instanceof DoctorFailure) return { kind: 'end', end: endOf(cause.kind === 'session' ? 'session' : 'network', cause.reason) };
        throw cause;
      }
      const { json } = await readBody(response);
      if (response.status === 409) return { kind: 'end', end: endOf('busy', isRecord(json) && typeof json.reason === 'string' ? json.reason : 'busy-here') };
      if (!response.ok) {
        const reason = isRecord(json) && typeof json.reason === 'string' ? json.reason : '';
        const end = endOfRefusal(response.status, reason, isRecord(json) ? String(json.what ?? json.error ?? '') : '');
        const next = isRecord(json) && typeof json.next === 'string' ? json.next : '';
        return { kind: 'end', end: { ...end, next: next || end.next } };
      }
      if (!isRecord(json) || typeof json.path !== 'string' || !json.path) return { kind: 'end', end: endOf('unexpected') };
      return { kind: 'saved', path: json.path, zipBytes: typeof json.zipBytes === 'number' ? json.zipBytes : 0, files: typeof json.files === 'number' ? json.files : 0 };
    },
    /**
     * The full check with Windows approval (the skipped, administrator-only checks). The route is not in every build: a 404, a 405 or an
     * answer that is not JSON says "not built", and the screen falls back to the copy command. Asking it raises the Windows box, so it is
     * never probed; it is tried when the person presses the button.
     */
    async fullCheck(signal?: AbortSignal): Promise<FullCheckAnswer> {
      let response: Response;
      try {
        response = await send('POST', '/full-check', {}, signal);
      } catch (cause) {
        if (cause instanceof DoctorFailure) return { kind: 'end', end: endOf(cause.kind === 'session' ? 'session' : 'network', cause.reason) };
        throw cause;
      }
      if (response.status === 404 || response.status === 405) return { kind: 'not-built' };
      const { json, text } = await readBody(response);
      if (text && response.ok) return { kind: 'not-built' };
      if (!response.ok) {
        const reason = isRecord(json) && typeof json.reason === 'string' ? json.reason : '';
        return { kind: 'end', end: endOfRefusal(response.status, reason, isRecord(json) ? String(json.what ?? json.error ?? '') : '') };
      }
      try {
        // The recorder always answers 200 with a typed result: {outcome:'done', elevated:true, report} or {outcome, reason, say, next, manual}.
        // A bare report (no outcome) is accepted too.
        const typed = isRecord(json) && typeof json.outcome === 'string';
        if (typed && json.outcome !== 'done') {
          const end = parseFixAnswer({ result: json });
          return end.outcome === 'done' ? { kind: 'end', end: endOf('unexpected') } : { kind: 'end', end };
        }
        const report = parseReport(typed ? (json as Record<string, unknown>).report : json);
        if (!report.supported) return { kind: 'end', end: { ...endOf('failed'), say: report.say || DOC.fail.unsupported.say } };
        return { kind: 'report', report };
      } catch { return { kind: 'end', end: endOf('unexpected') }; }
    }
  };
}

export const doctorApi = createDoctorApi();

export const isFixAction = (v: string): v is FixAction => v === 'start-recorder' || v === 'install-sql' || v === 'set-sql-port' || v === 'update-recorder' || v === 'apply-settings' || v === 'enable-sql' || v === 'repair-service' || v === 'repair-sql-service';

/* ------------------------------------------------------------------ what the checks mean */

export const FOLLOWS: Record<string, readonly string[]> = { 'recording': ['host-service'], 'sql-reader': ['sql-service', 'sql-port'], 'sql-install-record': ['sql-service'] };
export const RANK: readonly string[] = ['host-service', 'settings', 'recording', 'sql-port', 'sql-service', 'sql-install-record', 'sql-reader', 'mongo', 'redis', 'program-folder-rights', 'leftovers'];
/** The checks an approved full check can answer (the rest of a normal pass needs no administrator). */
export const ADMIN_IDS: readonly string[] = ['sql-install-record', 'program-folder-rights', 'elevation'];
/** The checks each change moves. The recorder's own list is not sent to the page. */
export const ACTION_CHECKS: Record<FixAction, readonly string[]> = {
  'start-recorder': ['host-service', 'recording'],
  'install-sql': ['sql-service', 'sql-install-record'],
  'set-sql-port': ['sql-port', 'sql-reader'],
  'update-recorder': ['recording', 'settings'],
  'apply-settings': ['recording', 'settings', 'sql-install-record'],
  'enable-sql': ['sql-service', 'sql-reader'],
  'repair-service': ['host-service'],
  'repair-sql-service': ['sql-service']
};
export const titleOf = (id: string): string => CHECK_TITLE[id] ?? id;
export const headOf = (c: DoctorCheck): string => CHECK_HEAD[c.id + '.' + (c.reason ?? '')] ?? titleOf(c.id) + ' needs you';

export interface Analysis {
  by: Record<string, DoctorCheck>;
  /** Failing or not known. */
  bad: DoctorCheck[];
  warn: DoctorCheck[];
  admin: DoctorCheck[];
  optional: DoctorCheck[];
  other: DoctorCheck[];
  fine: DoctorCheck[];
  /** The failing checks nothing else explains, in the order to fix them. */
  roots: DoctorCheck[];
  followers: (id: string) => DoctorCheck[];
  alsoOther: DoctorCheck[];
}

export function analyse(checks: readonly DoctorCheck[]): Analysis {
  const by: Record<string, DoctorCheck> = Object.fromEntries(checks.map((c) => [c.id, c]));
  const bad = checks.filter((c) => c.state === 'fail' || c.state === 'unknown');
  const warn = checks.filter((c) => c.state === 'warn' && c.id !== 'elevation');
  const admin = checks.filter((c) => c.state === 'skipped' && c.reason === 'needs-admin');
  const optional = checks.filter((c) => c.state === 'skipped' && c.reason === 'not-configured');
  const other = checks.filter((c) => c.state === 'skipped' && c.reason !== 'needs-admin' && c.reason !== 'not-configured');
  const fine = checks.filter((c) => c.state === 'ok');
  const failing = new Set(bad.map((c) => c.id));
  const roots = bad.filter((c) => !(FOLLOWS[c.id] ?? []).some((p) => failing.has(p)));
  roots.sort((a, b) => RANK.indexOf(a.id) - RANK.indexOf(b.id));
  const followers = (id: string) => bad.filter((c) => c.id !== id && (FOLLOWS[c.id] ?? []).includes(id));
  const alsoOther = other.filter((c) => (FOLLOWS[c.id] ?? []).some((p) => failing.has(p)));
  return { by, bad, warn, admin, optional, other, fine, roots, followers, alsoOther };
}

export interface Verdict { tone: 'good' | 'warn' | 'bad'; title: string; sub: string }
/** The headline. The recorder's own verdict word is not used: it says degraded for a normal pass that found nothing wrong. */
export function verdictOf(an: Analysis): Verdict {
  if (an.roots.length) {
    const r = an.roots[0];
    const f = an.followers(r.id).map((c) => titleOf(c.id)).concat(an.alsoOther.map((c) => titleOf(c.id))).filter((v, i, a) => a.indexOf(v) === i);
    const sub = an.roots.length > 1 ? DOC.subSteps(an.roots.length) : f.length ? DOC.subAlsoStops(f.join(', ')) : '';
    return { tone: 'bad', title: headOf(r), sub };
  }
  if (an.bad.length) return { tone: 'bad', title: headOf(an.bad[0]), sub: '' };
  if (an.warn.length) return { tone: 'warn', title: DOC.titleWarn, sub: an.admin.length ? DOC.subWarnSkipped(an.admin.length) : '' };
  const sk = an.admin.length;
  return { tone: 'good', title: sk ? DOC.titleCleanSkipped : DOC.titleClean, sub: DOC.subFine(an.fine.length) + (sk ? DOC.subSkipped(sk) : '') };
}

/** Nothing failing, not known, or skipped for a reason that can change: asking again would change nothing. */
export const isSettled = (checks: readonly DoctorCheck[]): boolean => analyse(checks).bad.length === 0 && analyse(checks).other.length === 0;

/** The checks to ask again: everything not fine and able to change, the checks that follow from them, and (when given) a change's own. */
export function recheckIds(checks: readonly DoctorCheck[], extra: readonly string[] = []): string[] {
  const want = new Set<string>(extra);
  for (const c of checks) {
    if (c.state === 'fail' || c.state === 'unknown') want.add(c.id);
    else if (c.state === 'skipped' && c.reason !== 'needs-admin' && c.reason !== 'not-configured') want.add(c.id);
  }
  // A check that follows from a wanted one can change with it (after the SQL service is added, the reader and the install record move too).
  for (const [id, parents] of Object.entries(FOLLOWS)) if (parents.some((p) => want.has(p))) want.add(id);
  // The server's own order, so the query is the same each time.
  return Object.keys(CHECK_TITLE).filter((id) => want.has(id));
}

/** Puts a partial answer into the last full one by check id. A partial answer's own verdict is never used. */
export function mergeReport(prev: DoctorReport | undefined, next: DoctorReport): DoctorReport {
  if (!next.partial || !prev?.checks) return { ...next, partial: false, only: undefined };
  const replaced = new Map((next.checks ?? []).map((c) => [c.id, c]));
  const checks = prev.checks.map((c) => replaced.get(c.id) ?? c);
  for (const c of next.checks ?? []) if (!prev.checks.some((p) => p.id === c.id)) checks.push(c);
  return { ...prev, at: next.at ?? prev.at, version: next.version ?? prev.version, checks, partial: false, only: undefined, verdict: undefined };
}

/** Keeps the answers of an approved full check for the checks a normal pass cannot see. */
export function keepAdmin(report: DoctorReport, kept: Record<string, DoctorCheck>): DoctorReport {
  if (!report.checks) return report;
  return { ...report, checks: report.checks.map((c) => (c.state === 'skipped' && c.reason === 'needs-admin' && kept[c.id]) ? kept[c.id] : c) };
}
export function adminOf(report: DoctorReport): Record<string, DoctorCheck> {
  const out: Record<string, DoctorCheck> = {};
  for (const c of report.checks ?? []) if (ADMIN_IDS.includes(c.id) && !(c.state === 'skipped' && c.reason === 'needs-admin')) out[c.id] = c;
  return out;
}

/** A signature of what is wrong, to see that three checks in a row found the same thing. */
export const signatureOf = (checks: readonly DoctorCheck[]): string => analyse(checks).roots.map((r) => r.id + '.' + (r.reason ?? '')).join('|');

/* ------------------------------------------------------------------ steps */

export type StepKind = 'fix' | 'port' | 'grant' | 'manual';
export interface Step {
  kind: StepKind;
  /** The key of this step in the list (stable across checks, so a result stays with its step). */
  key: string;
  title: string;
  detail?: string;
  does?: string;
  worked?: string;
  /** The command to copy. Placeholders are kept. */
  cmd?: string;
  /** What Unravis can run for the person after Windows approves it. Missing: Unravis cannot do this step yet, or it is for somebody else. */
  action?: FixAction;
  admin: boolean;
  where?: 'admin' | 'ssms' | 'cm';
  placeholder?: boolean;
  /** For the port step: Unravis shows a box with the port it found. */
  see?: string;
  doneText?: string;
  unknown?: boolean;
  acked?: boolean;
  refused?: boolean;
}

const READ_ONLY = new Set(['status', 'sql-status', 'mongo-status', 'redis-status', 'doctor']);
const verbOf = (cmd: string): string => cmd.startsWith('sc.exe') ? 'sc.exe' : (cmd.match(/^unravis-blackbox\s+(\S+)/)?.[1] ?? '');
/** The change Unravis can run for this command, if any. A command with a placeholder other than the port is never run. */
export function actionForCommand(cmd: string): FixAction | undefined {
  const verb = verbOf(cmd);
  if (verb === 'start' && /^unravis-blackbox\s+start\s*$/.test(cmd)) return 'start-recorder';
  if (verb === 'install-sql' && /^unravis-blackbox\s+install-sql\s*$/.test(cmd)) return 'install-sql';
  if (verb === 'config' && /^unravis-blackbox\s+config\s+set\s+probe\.port\b/.test(cmd)) return 'set-sql-port';
  if (verb === 'update' && /^unravis-blackbox\s+update\s*$/.test(cmd)) return 'update-recorder';
  if (verb === 'apply' && /^unravis-blackbox\s+apply\s*$/.test(cmd)) return 'apply-settings';
  if (verb === 'enable-sql' && /^unravis-blackbox\s+enable-sql\s*$/.test(cmd)) return 'enable-sql';
  if (verb === 'sc.exe') {
    if (/^sc\.exe\s+config\s+UnravisBlackbox\s+start=\s+auto\s*$/.test(cmd) ||
        /^sc\.exe\s+failure\s+UnravisBlackbox\s+reset=\s+86400\s+actions=\s+restart\/5000\/restart\/15000\/restart\/60000\s*$/.test(cmd) ||
        /^sc\.exe\s+failureflag\s+UnravisBlackbox\s+1\s*$/.test(cmd)) return 'repair-service';
    if (/^sc\.exe\s+config\s+UnravisBlackboxSql\s+start=\s+auto\s*$/.test(cmd) ||
        /^sc\.exe\s+failure\s+UnravisBlackboxSql\s+reset=\s+86400\s+actions=\s+restart\/5000\/restart\/15000\/restart\/60000\s*$/.test(cmd) ||
        /^sc\.exe\s+failureflag\s+UnravisBlackboxSql\s+1\s*$/.test(cmd)) return 'repair-sql-service';
    return undefined;
  }
  return undefined;
}

/** One line of the recorder's fix list as a step. Read-only lines and lines that say nothing is needed are not steps. */
export function parseStep(line: string, key: string): Step | null {
  let m = line.match(/Run as administrator:\s*(.+)$/);
  if (m) {
    const cmd = m[1].trim();
    const prefix = line.slice(0, m.index).trim();
    const verb = verbOf(cmd);
    if (READ_ONLY.has(verb)) return null;
    // A named instance is another way to the same goal, not the next step.
    if (/probe\.instance\b/.test(cmd)) return null;
    const words = STEP_WORDS[verb] ?? { title: 'Run this command', does: '', worked: '' };
    const action = actionForCommand(cmd);
    const placeholder = /<[^>]+>/.test(cmd);
    const optional = /^Optional/i.test(prefix);
    return {
      kind: action === 'set-sql-port' ? 'port' : 'fix', key, title: action === 'set-sql-port' ? DOC.portTitle : words.title, does: action === 'set-sql-port' ? DOC.portDoes : words.does, worked: words.worked, cmd, action, admin: true, where: 'admin', placeholder,
      detail: prefix && !optional && !/^For a named instance/i.test(prefix) ? prefix.replace(/\.$/, '') + '.' : undefined
    };
  }
  m = line.match(/^(?:Optional: .*?\.\s*)?(unravis-blackbox\s+.+)$/);
  if (m) {
    const cmd = m[1].replace(/\s*\(.*\)$/, '').trim();
    if (READ_ONLY.has(verbOf(cmd))) return null;
    const words = STEP_WORDS[verbOf(cmd)] ?? { title: 'Run this command', does: '', worked: '' };
    return { kind: 'fix', key, title: words.title, does: words.does, worked: words.worked, cmd, admin: false, where: undefined, placeholder: /<[^>]+>/.test(cmd) };
  }
  if (/SQL Server Management Studio/.test(line)) return { kind: 'grant', key, title: DOC.grantTitle, admin: false, where: 'ssms' };
  if (/^No action is required/.test(line) || /^Run this command from an elevated/.test(line)) return null;
  const cm = /Configuration Manager/.test(line);
  const parts = line.replace(/\.$/, '').match(/^(.+?)(?: \((.+)\))?(?:, or (.+))?$/);
  return {
    kind: 'manual', key, title: parts ? parts[1] : line, admin: false, where: cm ? 'cm' : undefined,
    detail: parts ? [parts[2] && !cm ? 'Look in ' + parts[2] + '.' : '', parts[3] ? 'Or ' + parts[3] + '.' : ''].filter(Boolean).join(' ') : undefined,
    see: cm ? 'In SQL Server Configuration Manager open SQL Server Network Configuration, then Protocols, then TCP/IP, then Properties, then the IP Addresses tab. The number next to TCP Port is the port. Not sure? Ask whoever runs SQL Server.' : undefined,
    doneText: cm ? 'You have a number, such as 1433 or 1655.' : undefined
  };
}

/** The ordered steps of one failing check. */
export function stepsFor(check: DoctorCheck): Step[] {
  const out: Step[] = [];
  (check.fix ?? []).forEach((line, i) => { const s = parseStep(line, check.id + ':' + i); if (s) out.push(s); });
  // With a port step Unravis reads the port itself: the "find the port" lines are not steps.
  if (out.some((s) => s.kind === 'port')) return out.filter((s) => s.kind === 'port' || !/Find the port|SQL Server Configuration Manager|Start SQL Server if/.test(s.title + ' ' + (s.detail ?? '')));
  return out;
}

/* The SQL list: port, add the service, grant, turn on. One list across several checks, so it ticks as one. */
const PLAN_SERVICE = ['not-installed', 'stopped'];
const PLAN_PORT = ['port-not-set', 'nothing-listening'];
const PLAN_READER = ['login', 'denied', 'rights', 'turned-off'];
/** Whether a failing check belongs to the one SQL list. Other reasons (cannot connect, encryption, slow) are listed by themselves. */
/**
 * Whether saving the support bundle can work on this PC: the recorder's bundle reads its settings and the recordings folder, so it
 * cannot when the recorder is not installed, its settings cannot be read, or the recordings folder is missing. The person is then not
 * asked to approve a Windows box for nothing.
 */
export function bundleCanRun(checks: readonly DoctorCheck[]): boolean {
  return !checks.some((c) => c.state === 'fail' && ((c.id === 'host-service' && c.reason === 'not-installed') || c.id === 'settings' || (c.id === 'recording' && c.reason === 'folder-missing')));
}

export function inSqlPlan(c: DoctorCheck): boolean {
  if (c.state !== 'fail') return false;
  const r = c.reason ?? '';
  return (c.id === 'sql-service' && PLAN_SERVICE.includes(r)) || (c.id === 'sql-port' && PLAN_PORT.includes(r)) || (c.id === 'sql-reader' && PLAN_READER.includes(r));
}

export interface SqlMemory { seen: Record<string, boolean>; ack: boolean; refused: boolean }
export const newSqlMemory = (): SqlMemory => ({ seen: {}, ack: false, refused: false });
export interface SqlPlan { steps: Step[]; done: boolean[] }

/** The index of the step the person should do next. A SQL list (with `done`) skips ticked steps and steps the check cannot confirm yet. */
export function currentStep(steps: readonly Step[], done?: readonly boolean[], ends?: Record<string, FixEnd>): number {
  const i = done
    ? steps.findIndex((st, k) => !done[k] && !st.unknown)
    : steps.findIndex((st) => ends?.[st.key]?.outcome !== 'done');
  return i < 0 ? (done ? steps.length : steps.length - 1) : i;
}

/** The SQL list for this result. A step stays in the list, ticked, after the check sees it done. Mutates `mem` (what was seen, the grant note). */
export function sqlPlan(an: Analysis, mem: SqlMemory): SqlPlan | null {
  const svc = an.by['sql-service'], rd = an.by['sql-reader'], pt = an.by['sql-port'];
  if (!svc || !rd || !pt) return null;
  const out: { step: Step; done: boolean }[] = [];
  const add = (id: string, relevant: boolean, done: boolean, step: Step) => {
    if (relevant || mem.seen[id]) { if (relevant) mem.seen[id] = true; out.push({ step, done }); }
  };
  const svcPlan = inSqlPlan(svc), rdPlan = inSqlPlan(rd), ptPlan = inSqlPlan(pt);
  if (rd.state === 'fail' && rd.reason !== 'turned-off' && mem.ack) { mem.ack = false; mem.refused = true; }
  if (rd.state === 'ok') mem.refused = false;
  const portStep = parseStep('Run as administrator: unravis-blackbox config set probe.port <the port SQL Server listens on>', 'sql:port');
  const installStep = parseStep('Run as administrator: unravis-blackbox install-sql', 'sql:install');
  const enableStep = parseStep('Run as administrator: unravis-blackbox enable-sql', 'sql:enable');
  if (portStep) add('port', ptPlan, pt.state === 'ok', { ...portStep, doneText: 'The recorder knows the SQL Server port' });
  if (installStep) add('install', svcPlan && svc.reason === 'not-installed', svc.reason !== 'not-installed', { ...installStep, doneText: 'The SQL recording service is added' });
  add('grant', svcPlan || rdPlan, rd.state === 'ok', {
    kind: 'grant', key: 'sql:grant', title: DOC.grantTitle, admin: false, where: 'ssms', unknown: (rd.state !== 'fail' && rd.state !== 'ok') || rd.reason === 'turned-off', acked: mem.ack, refused: mem.refused && rd.state === 'fail', doneText: 'SQL Server accepts the recorder'
  });
  // The approved prototype lists "Turn SQL recording on" only while the SQL service is missing or stopped; a refused sign-in alone is the grant step. A reader that is turned off still needs it.
  if (enableStep) add('enable', svcPlan || (rdPlan && rd.reason === 'turned-off'), svc.state === 'ok' && rd.reason !== 'turned-off', { ...enableStep, doneText: 'SQL recording is on' });
  return { steps: out.map((o) => o.step), done: out.map((o) => o.done) };
}

/* ------------------------------------------------------------------ when to ask again */

export const RECHECK_MS = 10_000;
export const RECHECK_MAX_MS = 120_000;
export type RecheckResult = 'settled' | 'again' | 'rate' | 'error';

/** The pause before the next quiet re-check. A refused or failed one waits longer each time, up to 2 minutes. */
export function recheckDelay(failures: number, last: RecheckResult | 'start'): number {
  if (failures <= 0) return RECHECK_MS;
  const floor = last === 'rate' ? 30_000 : RECHECK_MS;
  return Math.min(RECHECK_MAX_MS, Math.max(floor, RECHECK_MS * 2 ** failures));
}

export interface RecheckDeps {
  /** Asks again for the checks that can change. */
  run: () => Promise<RecheckResult>;
  /** Whether it is fine to run now: nothing running, no box with typing in it, no Windows box open. */
  idle: () => boolean;
  visible: () => boolean;
  setTimer: (fn: () => void, ms: number) => unknown;
  clearTimer: (handle: unknown) => void;
}
export interface RecheckLoop {
  /** Starts (or restarts) the loop: the first re-check comes one full pause later. */
  start: () => void;
  /** The screen closed, or the verdict is settled: nothing is scheduled any more. */
  stop: () => void;
  /** The tab was shown again: a paused loop goes on. */
  resume: () => void;
  readonly running: boolean;
  readonly failures: number;
}

/**
 * The quiet re-check while the screen is open: one run at a time, never while the tab is hidden or the person is typing, a longer pause after
 * a refusal (429) or an error, and it stops by itself when the answer is settled.
 */
export function createRecheckLoop(deps: RecheckDeps): RecheckLoop {
  let timer: unknown;
  let running = false;
  let busy = false;
  let failures = 0;
  let last: RecheckResult | 'start' = 'start';
  const clear = () => { if (timer !== undefined) { deps.clearTimer(timer); timer = undefined; } };
  const arm = (ms: number) => { clear(); timer = deps.setTimer(fire, ms); };
  function fire() {
    timer = undefined;
    if (!running || busy) return;
    // A hidden tab asks nothing. resume() goes on when it is shown again.
    if (!deps.visible()) return;
    // Something else is happening (a check, a Windows box, typing): try again soon, and never stack.
    if (!deps.idle()) { arm(1000); return; }
    busy = true;
    deps.run().then((result) => {
      busy = false;
      last = result;
      if (!running) return;
      if (result === 'settled') { running = false; return; }
      failures = result === 'rate' || result === 'error' ? failures + 1 : 0;
      arm(recheckDelay(failures, result));
    }, () => {
      busy = false;
      last = 'error';
      if (!running) return;
      failures += 1;
      arm(recheckDelay(failures, 'error'));
    });
  }
  return {
    start() { running = true; failures = 0; last = 'start'; arm(RECHECK_MS); },
    stop() { running = false; clear(); },
    resume() { if (running && timer === undefined && !busy) arm(recheckDelay(failures, last)); },
    get running() { return running; },
    get failures() { return failures; }
  };
}

/* ------------------------------------------------------------------ the port box */

/** A port is a whole number from 1 to 65535. */
export const portOk = (v: string): boolean => /^\d{1,5}$/.test(v) && +v >= 1 && +v <= 65535;
/** The port Unravis prefills: the first one it found (a port SQL Server answers on comes first on the server). */
export const foundPort = (a: PortAnswer | undefined): number | undefined => (a?.found ? a.candidates[0]?.port : undefined);
