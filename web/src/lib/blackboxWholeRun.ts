import type { SavedSqlConnection, SavedRedisConnection, RedisConnectionInput, RecentConnection, RememberConnectionInput, SqlConnectionInput, SqlTestRequest, CheckConnectionRequest, CheckConnectionAnswer, SqlAccessReport } from './types';
import type { Settings, ThisPc, RedisCredentialRequest, MongoCredentialRequest, SqlSetupRequest, SqlSetupAnswer } from './blackbox';
import { outcomeOfAnswer, outcomeOfSqlFailure, type MongoWhole, type Outcome, type RemoteAsk, type RedisWhole, type SqlCertState, type SqlWhole } from './blackboxWhole';
import { redisCredentialBody, redisEncrypted, redisHostKey, redisSavedBody, redisSectionOf } from './blackboxRedis';
import { mongoCredentialBody, mongoSectionOf } from './blackboxMongo';
import { BBW_TEXT as T } from './copy/blackboxWholeCopy';
import { FORM } from './copy/blackboxConnectionCopy';

// What "Save and check" does on the real routes (BBST-4): check first, save only after a pass, and never keep a typed password.
// The calls come in through `Deps`, so the order of the steps can be tested without a server. A password is passed only to the check
// and the save call of the app's own local API. It is never put in a message, a return value or a log line.

export interface Deps {
  checkConnection(body: CheckConnectionRequest): Promise<CheckConnectionAnswer>;
  testSql(input: SqlTestRequest): Promise<unknown>;
  saveSql(input: SqlConnectionInput): Promise<SavedSqlConnection>;
  sqlSetup(body: SqlSetupRequest): Promise<SqlSetupAnswer>;
  apply(settings: Settings): Promise<unknown>;
  redisCredential(body: RedisCredentialRequest): Promise<unknown>;
  redisClearCredential(): Promise<unknown>;
  redisCheck(): Promise<ThisPc>;
  mongoCredential(body: MongoCredentialRequest): Promise<{ auditWarning?: string } | unknown>;
  mongoClearCredential(): Promise<unknown>;
  mongoCheck(): Promise<ThisPc>;
  /** Words for a thrown value, never a stack or a key. */
  say(e: unknown): string;
  /** The code of a failed SQL test, when the error has one. */
  codeOf(e: unknown): string | undefined;
  /** The access report of a refused "turn on" call, when it carries one. */
  reportOf(e: unknown): SqlAccessReport | undefined;
  /** The other-server warning of a refused MongoDB call, when it is one. */
  askOf?(e: unknown): RemoteAsk | undefined;
  /** BBC-03: "Save this connection" for Redis and MongoDB, called only after a passing check. Absent: the save is reported as not possible. */
  saveRedis?(input: RedisConnectionInput): Promise<Pick<SavedRedisConnection, 'id'>>;
  rememberMongo?(input: RememberConnectionInput): Promise<Pick<RecentConnection, 'id'>>;
}

/**
 * What happened to the "Save this connection" tick. `kept`: it joined the saved list. `not`: the tick was off. `already`: a saved connection
 * was in use, so there was nothing to add. `failed`: it passed but could not be added (the list is full, or the saved list refused it).
 */
export type Listed = 'kept' | 'not' | 'already' | 'failed';

/** A finished run: the outcome and, when the recorder was asked again, what it now says about this PC. `kept` is set when a login is still saved although the run did not pass. */
export interface RunResult {
  outcome: Outcome; kept?: boolean; found?: ThisPc;
  /** The audit log could not take the entry of a weaker choice (another server, or a certificate that is not checked). */
  audit?: string;
  /** SQL only: the id of the saved connection that is now in use. */
  savedId?: string;
  /** BBC-03: what became of the "Save this connection" tick, and the id of the saved connection when there is one. Absent: the form has no such tick. */
  listed?: Listed; listedId?: string;
}

/** The "Save this connection" step shared by the three forms: nothing is saved before a pass, and a failed save never undoes the pass. */
async function listIt<T>(keep: boolean | undefined, picked: boolean, entry: T | undefined, save: ((e: T) => Promise<{ id: string }>) | undefined): Promise<{ listed?: Listed; listedId?: string }> {
  if (keep === undefined) return {};
  if (picked) return { listed: 'already' };
  if (!keep) return { listed: 'not' };
  if (!save || entry === undefined) return { listed: 'failed' };
  try { return { listed: 'kept', listedId: (await save(entry)).id }; } catch { return { listed: 'failed' }; }
}

/** The audit sentence for an answer that says the audit log did not take the entry. Silent when the answer says nothing about it. */
const auditOf = (answer: unknown): string | undefined => (answer as { auditRecorded?: unknown } | undefined)?.auditRecorded === false ? FORM.auditFailed : undefined;

const LOCAL = '127.0.0.1';

/** How the recorder's own state, read after a save, becomes an outcome: a refused or short login is "saved, but still no access". */
export function outcomeOfRedisState(pc: ThisPc): Outcome {
  const k = redisSectionOf(pc).kind;
  return k === 'refused' || k === 'denied' ? { r: 'noaccess', why: redisSectionOf(pc).line } : { r: 'ok' };
}
export function outcomeOfMongoState(pc: ThisPc): Outcome {
  const k = mongoSectionOf(pc).kind;
  return k === 'refused' || k === 'denied' || k === 'wide' ? { r: 'noaccess', why: mongoSectionOf(pc).line } : { r: 'ok' };
}

const settingsWithRedisPort = (s: Settings, port: number): Settings => ({ ...s, redis: { ...(s.redis ?? {}), port } });

/**
 * Redis on this PC or on another server: the typed login is checked first (nothing is sealed for the check). Only a pass is saved.
 * `f.address` (host:port) marks a Redis on another server: the credential route then gets the address and the person's yes to the warning,
 * and the port belongs to that address, so the port of this PC's settings is not touched.
 */
export async function runRedis(f: RedisWhole, settings: Settings | undefined, hadCredential: boolean, deps: Deps, anyway = false, savedId = ''): Promise<RunResult> {
  const port = Number(f.port);
  const far = !!f.address;
  const host = f.host !== undefined && f.host.trim() !== '' ? redisHostKey(f.host) : LOCAL;
  const at = far ? f.address as string : LOCAL + ':' + port;
  const savedOnly = savedId !== '' && !f.password;
  // With an On choice the app's own check cannot carry the Encryption choice, so the credential route (which tests before it seals) is the test.
  const encrypted = redisEncrypted(f.enc);
  if (!anyway && !encrypted) {
    let answer: CheckConnectionAnswer;
    try { answer = await deps.checkConnection(savedOnly ? { kind: 'redis', savedId } : { kind: 'redis', host, port, username: f.user.trim() || undefined, password: f.password || undefined }); }
    catch (e) { return { outcome: { r: 'rejected', why: deps.say(e) || T.checkFailed } }; }
    const o = outcomeOfAnswer(answer);
    if (o.r !== 'ok') return { outcome: o };
  }
  let portSaved = false;
  let audit: string | undefined;
  try {
    if (!far && settings && (settings.redis?.port ?? 6379) !== port) { await deps.apply(settingsWithRedisPort(settings, port)); portSaved = true; }
    if (savedOnly && f.hasSavedPassword) audit = auditOf(await deps.redisCredential(redisSavedBody(savedId, far, f.enc)));
    else if (f.password || encrypted || far) audit = auditOf(await deps.redisCredential(redisCredentialBody(f.user, f.password, f.enc, far ? f.address : undefined)));
    else if (hadCredential) await deps.redisClearCredential();
  } catch (e) { return portSaved ? { outcome: { r: 'rejected', why: T.redisPortOnly }, kept: true } : { outcome: { r: 'rejected', why: deps.say(e) || T.saveFailed } }; }
  if (anyway) return { outcome: { r: 'unreachable', why: T.reachedRedis(at) }, audit };
  let found: ThisPc | undefined;
  try { found = await deps.redisCheck(); } catch { /* the recorder could not be asked again: the sealed login stands */ }
  const outcome: Outcome = found ? outcomeOfRedisState(found) : { r: 'ok' };
  // BBC-03: only a pass joins the saved list (a refused or short login is "saved, but still no access" and stays out of it).
  const listed = outcome.r === 'ok' ? await listIt(f.keep, savedId !== '', f.entry, deps.saveRedis) : {};
  return { outcome, ...(found ? { found } : {}), audit, ...listed };
}

/**
 * MongoDB on this PC. The credential route tests a typed login before it seals it, so a wrong password is refused there and the earlier saved
 * login stays. The recorder then checks the sealed login, and a sign-in that did not pass is taken back out again so it is never left saved.
 */
export async function runMongo(f: MongoWhole, deps: Deps, anyway = false): Promise<RunResult> {
  let audit: string | undefined;
  try {
    if (f.user.trim() === '') await deps.mongoClearCredential();
    else {
      const sent = await deps.mongoCredential(mongoCredentialBody(f.address, f.user, f.password, f.authDb ?? '', false, f.enc)) as { auditWarning?: unknown } | undefined;
      if (sent?.auditWarning) audit = typeof sent.auditWarning === 'string' ? sent.auditWarning : FORM.auditFailed;
      else audit = auditOf(sent);
    }
  } catch (e) {
    const ask = deps.askOf?.(e);
    if (ask) return { outcome: { r: 'ask', why: ask.what, ask } };
    return { outcome: { r: 'rejected', why: deps.say(e) || T.saveFailed } };
  }
  // A login that did not pass is taken back out, so the screen's "Nothing was saved" is true. Save anyway (`anyway`) keeps it on purpose.
  const takeBack = async (): Promise<boolean> => {
    if (f.user.trim() === '') return true;
    try { await deps.mongoClearCredential(); return true; } catch { return false; }
  };
  let found: ThisPc;
  try { found = await deps.mongoCheck(); }
  catch (e) {
    if (anyway) return { outcome: { r: 'unreachable', why: deps.say(e) || T.checkFailed } };
    if (!(await takeBack())) return { outcome: { r: 'rejected', why: T.mongoStillSaved }, kept: true };
    return { outcome: { r: 'unreachable', why: deps.say(e) || T.checkFailed } };
  }
  const kind = mongoSectionOf(found).kind;
  if (kind === 'refused') {
    if (!(await takeBack())) return { outcome: { r: 'rejected', why: T.mongoStillSaved }, found, kept: true };
    return { outcome: { r: 'rejected', why: mongoSectionOf(found).line }, found };
  }
  if (kind === 'down') {
    if (!anyway && !(await takeBack())) return { outcome: { r: 'rejected', why: T.mongoStillSaved }, found, kept: true };
    return { outcome: { r: 'unreachable', why: mongoSectionOf(found).line }, found };
  }
  const outcome = outcomeOfMongoState(found);
  // BBC-03: only a pass joins the saved list.
  const listed = outcome.r === 'ok' ? await listIt(f.keep, !!f.picked, f.entry, deps.rememberMongo) : {};
  return { outcome, found, audit, ...listed };
}

const sqlInput = (f: SqlWhole, name: string): SqlConnectionInput => ({
  label: name.trim() || f.server.trim(), server: f.server.trim(), auth: 'sql', username: f.user.trim(), password: f.password, rememberPassword: true,
  database: '', encrypt: 'optional', trustServerCertificate: true
});

/**
 * SQL Server. Windows sign-in is the recorder's own login on this PC. A login is tested first; a rejected sign-in saves nothing, an
 * unreachable server offers Save anyway. A picked saved connection with no new password is tested and used by its id.
 * BBC-03: after a pass, "Save this connection" (`f.keep`) adds the connection to the saved list. The password is kept in it only when
 * `input.rememberPassword` is on ("Also keep the password"); otherwise the recorder is set up with the typed login, as when nothing is kept.
 */
export async function runSql(f: SqlWhole, name: string, savedId: string, deps: Deps, anyway = false, input = sqlInput(f, name)): Promise<RunResult> {
  const reuse = savedId !== '' && f.password === '';
  if (f.windows) {
    const trust = input.trustServerCertificate === true;
    let audit: string | undefined;
    let done: SqlSetupAnswer;
    try {
      const o = outcomeOfAnswer(await deps.checkConnection({ kind: 'sql', thisPc: true }));
      if (o.r !== 'ok') return { outcome: o };
      done = await deps.sqlSetup({ mode: 'windows', enable: true, ...(trust ? { trustServerCertificate: true } : {}) });
      if (trust) audit = auditOf(done);
    } catch (e) { return { outcome: noAccessOr(e, deps, f.cert) }; }
    const entry: SqlConnectionInput = { ...input, auth: 'windows', username: '', password: '', rememberPassword: false, server: input.server.trim() || '.', label: input.label.trim() || FORM.thisPcLabel };
    const listed = await listIt(f.keep, reuse, entry, deps.saveSql);
    return { outcome: done.grantScript ? { r: 'noaccess', why: T.nextAccess } : { r: 'ok' }, audit, ...listed };
  }
  if (!anyway) {
    // A picked connection is tested with the same fields as Test only sends (HOTFIX-TRUST): the same settings give the same answer.
    try { await deps.testSql(reuse ? { savedId, database: input.database, encrypt: input.encrypt, trustServerCertificate: input.trustServerCertificate } : input); }
    catch (e) { return { outcome: outcomeOfSqlFailure(deps.codeOf(e), deps.say(e) || T.checkFailed, f.cert) }; }
  }
  const keep = f.keep ?? input.rememberPassword;
  const trust = input.trustServerCertificate === true && !reuse;
  // Nothing is kept: the recorder is set up with the typed login and the connection is not added to the saved list.
  if (!keep && !reuse && !anyway) {
    try { const done = await deps.sqlSetup({ mode: 'login', ...input, enable: true }); return { outcome: { r: 'ok' }, audit: trust ? auditOf(done) : undefined, listed: f.keep === undefined ? undefined : 'not' }; }
    catch (e) { return { outcome: noAccessOr(e, deps, f.cert) }; }
  }
  let id = savedId;
  let listed: Listed | undefined = reuse ? 'already' : f.keep === undefined ? undefined : 'kept';
  if (!reuse) {
    try { id = (await deps.saveSql(input)).id; }
    catch (e) {
      // "Save anyway" has nothing but the save to do, so its failure is the answer. After a pass the connection is in use all the same: only the list misses it.
      if (anyway || f.keep === undefined) return { outcome: { r: 'rejected', why: deps.say(e) || T.saveFailed } };
      id = ''; listed = 'failed';
    }
  }
  if (anyway) return { outcome: { r: 'unreachable', why: T.reached(f.server.trim()) }, savedId: id, listed, listedId: id };
  try {
    // A saved password is used by its id. Without one the recorder is set up with what was typed.
    const done = reuse || (id && input.rememberPassword) ? await deps.sqlSetup({ mode: 'login', savedId: id, enable: true }) : await deps.sqlSetup({ mode: 'login', ...input, enable: true });
    return { outcome: { r: 'ok' }, savedId: id || undefined, listed, listedId: listed === 'kept' ? id : undefined, audit: trust ? auditOf(done) : undefined };
  }
  catch (e) { return { outcome: noAccessOr(e, deps, f.cert), savedId: id || undefined, listed, listedId: listed === 'kept' ? id : undefined }; }
}

/** A refused "turn on" with a report that says the login cannot read enough is "no access"; any other refusal says why. */
function noAccessOr(e: unknown, deps: Deps, cert?: SqlCertState): Outcome {
  const report = deps.reportOf(e);
  const why = deps.say(e);
  if (report && (report.verdict === 'needs-grant' || report.verdict === 'too-many-rights')) return { r: 'noaccess', why };
  // The recorder's own set-up can fail on the certificate too: the same words as the test, by what was sent.
  if (cert && ['certificate', 'trust-not-this-pc'].includes(deps.codeOf(e) ?? '')) return outcomeOfSqlFailure(deps.codeOf(e), why, cert);
  return { r: 'rejected', why: why || T.checkFailed };
}
