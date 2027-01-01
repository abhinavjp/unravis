import type { AiCatalog, AiChange, AiList, AiResult, AiTurnOnResult } from './aiReadable';
import type { SqlAccessReport, SavedSqlConnection, SavedRedisConnection, RedisConnectionInput, SqlConnectionInput, SqlTestRequest, SqlTestResult,Analysis,Breakdown, BreakdownDim, ConnectionInput, ConnectionTestResult, CoverageRefused, CoverageReport, Info, Page, Payload, Query, RecentConnection, RecordDetail, RememberConnectionInput, Source, SourceInput, PatternInput, PatternReport, EndpointDaily, Hypothesis, HypothesisInput, ExportPreviewInput, ExportPreview, ExportFile, VersionInfo, UpdateCheckReply, CheckConnectionRequest, CheckConnectionAnswer } from './types';
import { signalIfAppLocked } from './lockSignal';
import { configureClientLog, dropClientLog, reportAction, reportError } from './clientLog';
import { noticeKeeperRefusal, type KeeperStatus } from './keeper';
import { guardSignal, isAbortLike, READ_TIMEOUT_MS, TIMEOUT_CODE, timeoutMessage } from './requestTimeout';
import { REQUEST_FAILED_MESSAGE } from './copy/requestFailedCopy';
import { parseMongoChange, type MongoChange } from './mongoChange';
import { UNREACHABLE_CODE, UNREACHABLE_MESSAGE } from './copy/unreachableCopy';
import { noteAnswered, noteRefused, noteUnreachable, sessionHeld } from './livenessCore';
import { readReturnStatus, type ReturnProbe } from './updateLink';
import { newReturnNonce, returnClientProof, returnLaunchCode, returnServerProof, sameProof } from './returnProof';
import { rollupPath, type DailyResponse, type HourGridResponse, type RollupParams } from './rollup';

const base = '/api';

/** Shown whenever this tab has no session token, or the dashboard refused it. */
export const NO_SESSION_MESSAGE = 'Open Unravis from the link it printed when it started, or restart it.';
const SESSION_KEY = 'unravis.session';

function storage(): Storage | null {
  try { return typeof sessionStorage === 'undefined' ? null : sessionStorage; } catch { return null; }
}

/** How this tab got its token: 'link' for a fresh launch, 'stored' for a resumed session, '' for none. */
let sessionOrigin: '' | 'link' | 'stored' = '';
/** The screen a start link asked to open (the tray's "Updates", a notice's click). Only these names are taken; the rest of the fragment is ignored. */
let launchTarget: '' | 'updates' | 'whatsnew' | 'blackbox' = '';
/** The screen the start link asked for, once; later calls answer ''. */
export function takeLaunchTarget(): '' | 'updates' | 'whatsnew' | 'blackbox' {
  const to = launchTarget;
  launchTarget = '';
  return to;
}

/**
 * The token this tab holds. sessionStorage carries it across a reload; when the browser refuses storage (or the write failed), this copy
 * is what every request layer gets from readSessionToken, so the page keeps working for as long as it is open.
 */
let token = '';
/** True once the token held above is known to be in sessionStorage. While it is, storage decides (an empty one means it was forgotten). */
let storedToo = false;
/** True after a forgetSession whose storage refused to drop its copy: that copy never comes back. Only a new launch link brings a token. */
let forgotten = false;

/**
 * The dashboard never writes its session token into the page. The launch link
 * carries it in the fragment (#t=...), which the browser does not send to the
 * server. It is read once, kept for this tab (sessionStorage survives a reload,
 * not a new tab), and removed from the address bar and history entry.
 */
export function readSessionToken(): string {
  if (sessionHeld()) return ''; // the app is gone and something else may now answer at this address: no module may send the token
  let fromLink = '';
  try {
    if (typeof location !== 'undefined' && location.hash.length > 1) {
      const params = new URLSearchParams(location.hash.slice(1));
      fromLink = params.get('t') ?? '';
      const open = params.get('open');
      if (fromLink && (open === 'updates' || open === 'whatsnew' || open === 'blackbox')) launchTarget = open;
      if (params.has('t') && typeof history !== 'undefined') history.replaceState(history.state, '', location.pathname + location.search);
    }
  } catch { /* an unreadable fragment is the same as none */ }
  const store = storage();
  if (fromLink) {
    sessionOrigin = 'link';
    token = fromLink;
    forgotten = false;
    storedToo = false;
    try { if (store) { store.setItem(SESSION_KEY, fromLink); storedToo = true; } } catch {
      // The write failed (a full quota, say): the token still works for this page, held above. An older token may still be stored, so
      // drop it; if even that fails, the check below still answers with the token held above, not the stored one.
      try { store?.removeItem(SESSION_KEY); } catch { /* the token held above wins below */ }
    }
    return fromLink;
  }
  // A forgotten token stays forgotten, even when storage could not drop its copy.
  if (forgotten) return '';
  // The newest token could not be stored: this page's copy is the current one, whatever storage still holds.
  if (token && !storedToo) return token;
  let stored = '';
  let readable = false;
  try { if (store) { stored = store.getItem(SESSION_KEY) ?? ''; readable = true; } } catch { /* storage refused: the token held above */ }
  if (stored) {
    if (!sessionOrigin) sessionOrigin = 'stored';
    if (!token) { token = stored; storedToo = true; }
    return stored;
  }
  // Storage that works and is empty after the token was put there: it was forgotten. Otherwise (no storage, or the write failed): the
  // token this page holds. forgetSession clears that too.
  return readable && storedToo ? '' : token;
}

token = readSessionToken();

/**
 * What this page recognises the app by after an update restart (returnProof.ts). It comes with the first reply that says "launched", stays
 * in this page's memory only and is never sent. The app keeps one for as long as it runs, so a later value is not taken over the first.
 */
let returnSecret = '';
async function updateReply(read: Promise<UpdateCheckReply>): Promise<UpdateCheckReply> {
  const reply = await read;
  if (!reply?.returnSecret) return reply;
  const { returnSecret: secret, ...rest } = reply;
  if (!returnSecret && rest.install?.state === 'launched') returnSecret = secret;
  return rest;
}

// The journey log (clientLog.ts) sends with this tab's token, and the session
// itself is its first entry: a launch from the link, or a resume from storage.
configureClientLog(() => (sessionHeld() ? '' : token));
if (token) reportAction('session', (sessionOrigin as string) === 'link' ? 'launch' : 'resume');

/** Whether this tab holds a session token right now. A refused token is dropped, so read this before a call to know what the tab had. */
export const hasSessionToken = (): boolean => token !== '';

/** Drops the token this tab holds, in memory and in sessionStorage, once the dashboard has refused it. */
export function forgetSession() {
  // Every caller of forgetSession is a refused-token path: the token is dead,
  // so queued journey entries could not be delivered with it anyway. Drop
  // them (and never send the refused token again); the refusal itself is in
  // the server's own request log.
  dropClientLog();
  token = '';
  try { storage()?.removeItem(SESSION_KEY); } catch { forgotten = true; /* a copy may be left: readSessionToken never answers with it */ }
}

function noSession(): ApiError {
  return new ApiError(NO_SESSION_MESSAGE, 'no_session', undefined, 401);
}

/** The server's bare 400 for a filter or window it could not use. It names nothing, so the screen says what to check. */
export const VALIDATION_MESSAGE = 'The server could not use these filters or this time window. Check them and try again.';
const BARE_VALIDATION = 'Request validation failed.';
export const plainApiMessage = (status: number, message: string): string => (status === 400 && message.trim() === BARE_VALIDATION ? VALIDATION_MESSAGE : message);

export class ApiError extends Error {
  readonly code?: string;
  readonly stage?: string;
  readonly status?: number;
  /** Plain-language reasons a guard blocked a ledger change (422, code guard_blocked). */
  readonly reasons?: string[];
  /** The short reason name a case route sends beside its message (for example `case-import-running`); absent on older routes. */
  readonly reason?: string;
  /** For code collection_missing: the collections of that database whose name looks like an audit log. */
  readonly collections?: string[];
  /** For code mongo_driver_change: the held MongoDB version change, to accept with Accept and open (BL-AUD-061). */
  mongoChange?: MongoChange;
  constructor(message: string, code?: string, stage?: string, status?: number, reasons?: string[], reason?: string, collections?: string[]) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.stage = stage;
    this.status = status;
    this.reasons = reasons;
    this.reason = reason;
    this.collections = collections;
  }
}

const ledgerBase = (caseId: string): string => (caseId ? '/cases/' + encodeURIComponent(caseId) + '/ledger' : '/ledger');

/** The request id the server stamped on this response, when the response carries one. */
function responseRequestId(response: Response): string | undefined {
  try { return response.headers?.get('X-Request-Id') ?? undefined; } catch { return undefined; }
}

/** `timeoutMs` null means no time limit (a job poll or a download). The default is the read limit. */
async function request<T>(path: string, init: RequestInit = {}, signal?: AbortSignal, timeoutMs: number | null = READ_TIMEOUT_MS): Promise<T> {
  if (sessionHeld()) throw networkFailure(new TypeError('Failed to fetch'));
  if (!token) throw noSession();
  const guard = guardSignal(signal, timeoutMs);
  try {
    return await requestOnce<T>(path, init, guard.signal);
  } catch (cause) {
    // A read stopped by the time limit (not by the person) says so in plain words; a cancel keeps its own abort error.
    if (guard.timedOut() && isAbortLike(cause)) {
      const failure = new ApiError(timeoutMessage(), TIMEOUT_CODE, undefined, 0);
      reportError({ status: 0, code: TIMEOUT_CODE, message: failure.message });
      throw failure;
    }
    // The browser could not reach the app at all (closed, updated, crashed, network down): one plain sentence, not "Failed to fetch".
    throw networkFailure(cause) ?? cause;
  } finally { guard.done(); }
}

/**
 * The shared error for a fetch that never got an answer. The browser reports that as a TypeError (the text differs by browser).
 * An ApiError, a cancel or time limit (abort errors) and any other kind of error are not network failures and return null.
 * The failure is logged like every ApiError, so the support log shows the page lost the app.
 */
function networkFailure(cause: unknown): ApiError | null {
  if (cause instanceof ApiError || isAbortLike(cause) || !(cause instanceof TypeError)) return null;
  const failure = new ApiError(UNREACHABLE_MESSAGE, UNREACHABLE_CODE, undefined, 0);
  reportError({ status: 0, code: UNREACHABLE_CODE, message: failure.message });
  noteUnreachable(); // three in a row make the page say the app has stopped (liveness.svelte.ts)
  return failure;
}

async function requestOnce<T>(path: string, init: RequestInit, signal: AbortSignal | undefined): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set('X-Audit-Token', token);
  if (init.body) headers.set('Content-Type', 'application/json');
  const response = await fetch(base + path, { ...init, headers, credentials: 'same-origin', signal });
  // The server gives every request an id; an error entry quotes it so a user
  // can name it and the developer can find the exact server line.
  const reqId = responseRequestId(response);
  // Any answer means the app is there. A refused session is the exception: the app is there but this page belongs to an earlier run.
  if (response.status === 401) noteRefused(); else noteAnswered();
  if (response.status === 401) {
    reportError({ status: 401, code: 'no_session', message: NO_SESSION_MESSAGE, reqId });
    forgetSession();
    throw noSession();
  }
  // 423: the master key is locked. Tell the app so it shows the unlock screen; the caller still gets the refusal.
  await signalIfAppLocked(response);
  if (!response.ok) {
    // No message from the server: the plain sentence. The status number is not shown; it goes to the error log entry below.
    let message = REQUEST_FAILED_MESSAGE;
    let code: string | undefined;
    let stage: string | undefined;
    let reasons: string[] | undefined;
    let reason: string | undefined;
    let collections: string[] | undefined;
    let mongoChange: MongoChange | undefined;
    try {
      // Only fields of the documented type are taken: a wrong shape keeps the plain sentence (a non-string message used to throw a
      // TypeError below, which the caller then reported as "the app could not be reached").
      const body = await response.json() as { error?: unknown; code?: unknown; stage?: unknown; reasons?: unknown; reason?: unknown; collections?: unknown; mongoChange?: unknown } | null;
      if (body && typeof body === 'object') {
        if (typeof body.error === 'string' && body.error) message = body.error;
        if (typeof body.code === 'string' && body.code) code = body.code;
        if (typeof body.stage === 'string' && body.stage) stage = body.stage;
        if (Array.isArray(body.reasons)) reasons = body.reasons.filter((r): r is string => typeof r === 'string');
        if (typeof body.reason === 'string' && body.reason) reason = body.reason;
        if (Array.isArray(body.collections)) collections = body.collections.filter((c): c is string => typeof c === 'string');
        if (code === 'mongo_driver_change') mongoChange = parseMongoChange(body.mongoChange);
      }
    } catch { /* keep the plain sentence */ }
    const failure = new ApiError(plainApiMessage(response.status, message), code, stage, response.status, reasons, reason, collections);
    if (mongoChange) failure.mongoChange = mongoChange;
    // Every ApiError is reported: it is, by construction, an error the caller
    // is about to show the user.
    reportError({ status: failure.status, code: failure.code, stage: failure.stage, message: failure.message, reqId });
    noticeKeeperRefusal(failure); // any read the key keeper refused makes the page read the source list again, not only an analysis
    throw failure;
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

const json = (value: unknown): RequestInit => ({ method: 'POST', body: JSON.stringify(value) });

/** Where the support log file is, how big it is, and when its newest entry was written. */
export interface LogsInfo { path: string; dir: string; size: number; newest: string }

/** The answer for "too many checks": the app sends it as a 429 with the same fixed sentence. The request layer turns every non-2xx into an error, so it is rebuilt here. */
const TOO_MANY_CHECKS: Omit<CheckConnectionAnswer, 'kind'> = {
  ok: false, reasonCode: 'too_many', plain: 'Too many checks in the last minute. Nothing was sent to the server.', nextStep: { label: 'Wait a minute, then try again', action: 'retry' }, tookMs: 0
};

/** Checks one database connection. Read-only on the server. A 429 comes back as the "too many checks" answer; any other failure is thrown. */
async function checkConnection(body: CheckConnectionRequest, signal?: AbortSignal): Promise<CheckConnectionAnswer> {
  try {
    return await request<CheckConnectionAnswer>('/blackbox/check-connection', json(body), signal, 20000);
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 429) return { ...TOO_MANY_CHECKS, kind: body.kind };
    throw cause;
  }
}

/** The answer to "Import update": code is one of IMPORT_TEXT.refused, or "started". */
export interface UpdateImportReply { started: boolean; code: string; version?: string; current?: string }

export const api = {
  info: () => request<Info>('/info'),
  version: () => request<VersionInfo>('/version'),
  logsInfo: () => request<LogsInfo>('/logs/info'),
  /** preview: a demo-only canned answer (latest, available, offline). Ignored by a real build. */
  updateCheck: (preview = '') => updateReply(request<UpdateCheckReply>('/update-check' + (preview ? '?preview=' + encodeURIComponent(preview) : ''), { method: 'POST' })),
  /** The last known update answer and the settings. Makes no network call. preview: demo only. */
  updateStatus: (preview = '') => updateReply(request<UpdateCheckReply>('/update/status' + (preview ? '?preview=' + encodeURIComponent(preview) : ''))),
  /** Starts the download of the verified update. Returns at once; poll updateStatus for progress. preview: demo only. */
  updateDownload: (preview = '') => updateReply(request<UpdateCheckReply>('/update/download' + (preview ? '?preview=' + encodeURIComponent(preview) : ''), { method: 'POST' })),
  /** Opens the installer for the downloaded, re-checked file. preview: demo only. */
  updateInstall: (preview = '') => updateReply(request<UpdateCheckReply>('/update/install' + (preview ? '?preview=' + encodeURIComponent(preview) : ''), { method: 'POST' })),
  /** Checks a release folder on this PC, offline, and starts its setup only if everything is right. preview: demo only. */
  updateImport: (folder: string, preview = '') => request<UpdateImportReply>('/update/import' + (preview ? '?preview=' + encodeURIComponent(preview) : ''), { method: 'POST', body: JSON.stringify({ folder }) }),
  /** Says a person is using the page, so an update is not applied under them. Sent only while the page is visible and was touched. */
  uiPresence: () => request<{ ok: boolean }>('/ui/presence', { method: 'POST' }),
  /**
   * The update-restart watch: asks whether the app is at this page's address. The page sends a nonce and a proof made with the return
   * secret, never the secret or its token, and trusts only an answer that proves the same (see returnProof.ts). 'back': the copy that
   * launched the update still runs. `{ open }`: the copy that started after it; the link opens its new session, once. 'refused': something
   * else answers here, or this page never got the secret. It reports nothing to the liveness rules: during a restart a lost connection or a
   * refusal is expected and is read by the caller, not by the request layer.
   */
  probeReturn: async (): Promise<ReturnProbe> => {
    if (!returnSecret) return 'refused';
    try {
      const port = String(window.location.port);
      const nonce = newReturnNonce();
      const signal = typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function' ? AbortSignal.timeout(4000) : undefined;
      const response = await fetch(base + '/ui/returned', {
        method: 'POST', credentials: 'same-origin', cache: 'no-store', signal,
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ nonce, proof: await returnClientProof(returnSecret, port, nonce) })
      });
      const answer = readReturnStatus(response.status);
      if (answer === 'down') return 'down';
      const body = answer === 'back' ? ((await response.json()) as { proof?: unknown; salt?: unknown }) : {};
      const salt = typeof body.salt === 'string' ? body.salt : '';
      if (answer === 'back' && sameProof(body.proof, await returnServerProof(returnSecret, port, nonce, salt))) {
        return salt ? { open: '/launch?c=' + (await returnLaunchCode(returnSecret, port, nonce, salt)) } : 'back';
      }
      // Another run (401) or another program (a wrong proof) answers at this address: this page's token is of no use there.
      forgetSession();
      return 'refused';
    } catch { return 'down'; }
  },
  /** The person has read what the last unattended update did. */
  updateResultDismiss: () => updateReply(request<UpdateCheckReply>('/update/result/dismiss', { method: 'POST' })),
  updateSettings: (auto: boolean, intervalMinutes: number, applyAuto?: boolean) => updateReply(request<UpdateCheckReply>('/update/settings', { method: 'PUT', body: JSON.stringify(applyAuto === undefined ? { auto, intervalMinutes } : { auto, intervalMinutes, applyAuto }) })),
  /** preview: a keeper screenshot preview (saved or stopped), answered only in the demo. */
  sources: (preview = '') => request<Source[]>('/sources' + (preview ? '?preview=' + encodeURIComponent(preview) : '')),
  recentConnections: () => request<RecentConnection[]>('/connections/recent'),
  rememberConnection: (input: RememberConnectionInput) => request<RecentConnection>('/connections/remember', json(input)),
  forgetConnection: (id: string) => request<void>('/connections/recent/' + encodeURIComponent(id), { method: 'DELETE' }),
  /** RV-DAT-1: rename an unreadable saved MongoDB connections file and keep it. The server refuses unless that file really cannot be read. */
  setAsideConnections: () => request<{ name: string; folder?: string }>('/connections/recent/set-aside', { method: 'POST' }),
  sqlConnections: () => request<SavedSqlConnection[]>('/sql-connections'),
  saveSqlConnection: (input: SqlConnectionInput) => request<SavedSqlConnection>('/sql-connections', json(input)),
  testSqlConnection: (input: SqlTestRequest, signal?: AbortSignal) => request<SqlTestResult>('/sql-connections/test', json(input), signal),
  checkSqlAccess: (input: SqlTestRequest, signal?: AbortSignal) => request<SqlAccessReport>('/sql-connections/access', json(input), signal),
  /** Check connection: one read-only check of a SQL Server, Redis or MongoDB the Blackbox uses. Nothing is saved; a typed password is used once. */
  checkConnection,
  forgetSqlConnection: (id: string) => request<void>('/sql-connections/' + encodeURIComponent(id), { method: 'DELETE' }),
  redisConnections: () => request<SavedRedisConnection[]>('/redis-connections'),
  saveRedisConnection: (input: RedisConnectionInput) => request<SavedRedisConnection>('/redis-connections', json(input)),
  forgetRedisConnection: (id: string) => request<void>('/redis-connections/' + encodeURIComponent(id), { method: 'DELETE' }),
  /** The key keeper (P14): whether it runs and what still waits to be moved. preview is answered only in the demo. */
  keeperStatus: (preview = '') => request<KeeperStatus>('/keeper/status' + (preview ? '?preview=' + encodeURIComponent(preview) : '')),
  keeperMigrate: () => request<KeeperStatus>('/keeper/migrate', json({})),
  keeperRemoveOld: (confirmDuplicates = false) => request<KeeperStatus>('/keeper/remove-old', json({ confirm: true, confirmDuplicates })),
  testConnection: (input: ConnectionInput, signal?: AbortSignal) => request<ConnectionTestResult>('/connections/test', {
    method: 'POST', body: JSON.stringify(input)
  }, signal),
  addSource: (input: SourceInput) => request<Source>('/sources', json(input)),
  /** Accept a held MongoDB version change (BL-AUD-061, Accept and open): the server's sources then open with the driver its version needs. */
  acceptMongoChange: (key: string) => request<{ note: string }>('/mongo-versions/accept', json({ key })),
  deleteSource: (id: string) => request<void>('/sources/' + encodeURIComponent(id), { method: 'DELETE' }),
  /** The size line of one audit source: an estimated document count (-1 when unknown) and the time of the newest document. Cheap: no scan. */
  sourceStats: async (sourceId: string, signal?: AbortSignal): Promise<{ docs: number; newestAt: string }> => {
    const raw = await request<{ docs?: unknown; newestAt?: unknown }>('/sources/' + encodeURIComponent(sourceId) + '/stats', {}, signal);
    return { docs: typeof raw.docs === 'number' ? raw.docs : -1, newestAt: typeof raw.newestAt === 'string' ? raw.newestAt : '' };
  },
  /** The coverage census. It is never run by itself. A 409 means the server refused a broad scan on a live source, and that comes back as { refused }. */
  coverage: async (sourceId: string, start: string, end: string, signal?: AbortSignal): Promise<CoverageReport | CoverageRefused> => {
    try {
      return await request<CoverageReport>('/sources/' + encodeURIComponent(sourceId) + '/coverage?' + new URLSearchParams({ start, end }).toString(), {}, signal);
    } catch (cause) {
      if (cause instanceof ApiError && (cause.status === 409 || cause.code === 'broad_scan_refused')) return { refused: cause.message };
      throw cause;
    }
  },
  /** P2-lite incident patterns for one window (rules B1, B2, B6, B12). */
  patterns: (input: PatternInput, signal?: AbortSignal) => request<PatternReport>('/patterns', json(input), signal),
  /** The daily p95 and count of one operation, one entry for each whole local day. A live source is refused beyond 14 days (409, code broad_scan_refused). */
  endpointDaily: (operation: string, sourceIds: string[], start: string, end: string, tz: string, signal?: AbortSignal) =>
    request<EndpointDaily>('/endpoint-daily?' + new URLSearchParams({ op: operation, sources: sourceIds.join(','), start, end, ...(tz ? { tz } : {}) }).toString(), {}, signal),
  /** The theories. With a case id they belong to that case (/cases/{id}/ledger); without one, the older shared list. */
  ledgerList: (caseId = '') => request<Hypothesis[]>(ledgerBase(caseId)),
  ledgerCreate: (text: string, caseId = '') => request<Hypothesis>(ledgerBase(caseId), json({ text })),
  /** A 422 ApiError with code guard_blocked carries .reasons. */
  aiReadable: (signal?: AbortSignal) => request<AiList>('/ai-readable', {}, signal),
  aiReadableDatabases: (id: string, signal?: AbortSignal) => request<AiCatalog>('/ai-readable/' + encodeURIComponent(id) + '/databases', {}, signal, null),
  // Both changes wait for the Windows administrator box, so they have no time limit here (the app gives up after its own).
  aiReadableAllow: (id: string, change: AiChange) => request<{ result: AiResult }>('/ai-readable/' + encodeURIComponent(id), { method: 'PUT', body: JSON.stringify(change) }, undefined, null),
  aiReadableOff: (id: string) => request<{ result: AiResult }>('/ai-readable/' + encodeURIComponent(id), { method: 'DELETE' }, undefined, null),
  aiReadableTurnOn: () => request<{ result: AiTurnOnResult }>('/ai-readable/turn-on', { method: 'POST', body: '{}' }, undefined, null),
  ledgerUpdate: (id: string, input: HypothesisInput, caseId = '') => request<Hypothesis>(ledgerBase(caseId) + '/' + encodeURIComponent(id), { method: 'PUT', body: JSON.stringify(input) }),
  ledgerReuse: (id: string, caseId = '') => request<Hypothesis>(ledgerBase(caseId) + '/' + encodeURIComponent(id) + '/reuse', { method: 'POST' }),
  ledgerDelete: (id: string, caseId = '') => request<void>(ledgerBase(caseId) + '/' + encodeURIComponent(id), { method: 'DELETE' }),
  /** Copies the older shared theories into this case once. Refused (409) when the case already has theories. */
  ledgerCopyShared: (caseId: string) => request<Hypothesis[]>(ledgerBase(caseId) + '/copy-shared', { method: 'POST' }),
  /** The older shared list, read-only here: used to offer the one-time copy into a case. */
  ledgerSharedList: () => request<Hypothesis[]>('/ledger'),
  /** The case's saved workspace: which saved MongoDB connection and databases it used, and the investigation filters. {} when none. No secrets. */
  caseWorkspace: (caseId: string, signal?: AbortSignal) => request<unknown>('/cases/' + encodeURIComponent(caseId) + '/workspace', {}, signal),
  /** Replaces the case's workspace. The server refuses any key that looks like a password, address or user name (400). */
  saveCaseWorkspace: (caseId: string, workspace: object) => request<unknown>('/cases/' + encodeURIComponent(caseId) + '/workspace', { method: 'PUT', body: JSON.stringify(workspace) }),
  exportPreview: (input: ExportPreviewInput, signal?: AbortSignal) => request<ExportPreview>('/export/preview', json(input), signal),
  exportConfirm: (previewId: string, signal?: AbortSignal) => { reportAction('evidence', 'export'); return request<ExportFile>('/export/confirm', json({ previewId }), signal, null); },
  /** The daily table and the hour grid: one read of the sources each, cached for a minute by the server. */
  daily: (params: RollupParams, signal?: AbortSignal) => request<DailyResponse>(rollupPath('daily', params), {}, signal),
  hourGrid: (params: RollupParams, signal?: AbortSignal) => request<HourGridResponse>(rollupPath('hourgrid', params), {}, signal),
  analyze: (query: Query, signal?: AbortSignal) => request<Analysis>('/analyze', json(query), signal),
  breakdown: (query: Query, dim: BreakdownDim, top = 20, signal?: AbortSignal, tz?: string) =>
    request<Breakdown>('/breakdown', json({ query, dim, top, ...(tz ? { tz } : {}) }), signal),
  slowest: (query:Query,signal?:AbortSignal,options:{cursor?:string;minMs?:number|null}={})=>request<Page>('/slowest',json({query,limit:50,apiKey:'',cursor:options.cursor??'',...(options.minMs==null?{}:{minMs:options.minMs})}),signal),
  /** state narrows the page to one quality state (complete, incomplete, invalid, pending, unclassified); an empty apiKey pages the whole query. */
  requests: (query: Query, apiKey: string, cursor = '', signal?: AbortSignal, state = '', order = '') =>
    request<Page>('/requests', json({ query, apiKey, cursor, limit: 100, state, ...(order ? { order } : {}) }), signal),
  payload: (sourceId: string, id: string, signal?: AbortSignal) =>
    request<Payload>('/payload', json({ sourceId, id }), signal),
  record: (sourceId: string, id: string, signal?: AbortSignal) =>
    request<RecordDetail>('/record', json({ sourceId, id }), signal),
  activity: (input: import('./types').ActivityInput, signal?: AbortSignal) => request<Page>('/activity', json(input), signal),
  /** One audited call as a timeline. With a case id the case's files are read too (/cases/{id}/call-trace); without one only the audit record is. */
  callTrace: (input: import('./callTrace').CallTraceRequest, caseId = '', signal?: AbortSignal) => request<import('./callTrace').CallTraceResult>((caseId ? '/cases/' + encodeURIComponent(caseId) : '') + '/call-trace', json(input), signal),
  export: async (query: Query, apiKey: string, signal?: AbortSignal, state = '', order = '') => {
    if (sessionHeld()) throw networkFailure(new TypeError('Failed to fetch'));
    if (!token) throw noSession();
    reportAction('analysis', 'export');
    let response: Response;
    try {
      response = await fetch(base + '/export', {
        method: 'POST', credentials: 'same-origin', signal,
        headers: { 'X-Audit-Token': token, 'Content-Type': 'application/json' },
        body: JSON.stringify({ query, apiKey, cursor: '', limit: 100, state, ...(order ? { order } : {}) })
      });
    } catch (cause) { throw networkFailure(cause) ?? cause; }
    const reqId = responseRequestId(response);
    // The same liveness notes as every other call: an answer means the app is there; a refused session is the exception.
    if (response.status === 401) {
      noteRefused();
      reportError({ status: 401, code: 'no_session', message: NO_SESSION_MESSAGE, reqId });
      forgetSession();
      throw noSession();
    }
    noteAnswered();
    if (!response.ok) {
      let message = REQUEST_FAILED_MESSAGE;
      let code: string | undefined;
      try {
        const body = (await response.json()) as { error?: unknown; code?: unknown } | null;
        if (body && typeof body === 'object') {
          if (typeof body.error === 'string' && body.error) message = body.error;
          if (typeof body.code === 'string' && body.code) code = body.code;
        }
      } catch { /* status is enough */ }
      const mapped = plainApiMessage(response.status, message);
      reportError({ status: response.status, code, message: mapped, reqId });
      // An ApiError like every other call, so a caller can read the status and the server's code (the message is unchanged).
      const failure = new ApiError(mapped, code, undefined, response.status);
      noticeKeeperRefusal(failure); // a key-keeper refusal on export makes the page read the source list again, as on every other call
      throw failure;
    }
    return { blob: await response.blob(), limited: response.headers.get('X-Export-Truncated') === 'true' };
  }
};
