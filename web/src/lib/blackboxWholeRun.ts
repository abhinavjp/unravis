import type { SavedSqlConnection, SqlConnectionInput, SqlTestRequest, CheckConnectionRequest, CheckConnectionAnswer, SqlAccessReport } from './types';
import type { Settings, ThisPc, RedisCredentialRequest, MongoCredentialRequest, SqlSetupRequest, SqlSetupAnswer } from './blackbox';
import { outcomeOfAnswer, outcomeOfSqlFailure, type MongoWhole, type Outcome, type RemoteAsk, type RedisWhole, type SqlWhole } from './blackboxWhole';
import { redisCredentialBody, redisEncrypted, redisSectionOf } from './blackboxRedis';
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
}

/** A finished run: the outcome and, when the recorder was asked again, what it now says about this PC. `kept` is set when a login is still saved although the run did not pass. */
export interface RunResult { outcome: Outcome; kept?: boolean; found?: ThisPc; /** MongoDB only: the audit trail could not take the entry of a save of another server. */ audit?: string; /** SQL only: the id of the saved connection that is now in use. */ savedId?: string }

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

/** Redis on this PC: the typed login is checked first (nothing is sealed for the check). Only a pass is saved. */
export async function runRedis(f: RedisWhole, settings: Settings | undefined, hadCredential: boolean, deps: Deps, anyway = false, savedId = ''): Promise<RunResult> {
  const port = Number(f.port);
  // With an On choice the app's own check cannot carry the Encryption choice, so the credential route (which tests before it seals) is the test.
  const encrypted = redisEncrypted(f.enc) && !(savedId && !f.password);
  if (!anyway && !encrypted) {
    let answer: CheckConnectionAnswer;
    try { answer = await deps.checkConnection(savedId && !f.password ? { kind: 'redis', savedId } : { kind: 'redis', host: LOCAL, port, username: f.user.trim() || undefined, password: f.password || undefined }); }
    catch (e) { return { outcome: { r: 'rejected', why: deps.say(e) || T.checkFailed } }; }
    const o = outcomeOfAnswer(answer);
    if (o.r !== 'ok') return { outcome: o };
  }
  let portSaved = false;
  try {
    if (settings && (settings.redis?.port ?? 6379) !== port) { await deps.apply(settingsWithRedisPort(settings, port)); portSaved = true; }
    if (f.password || encrypted) await deps.redisCredential(redisCredentialBody(f.user, f.password, f.enc));
    else if (savedId && f.hasSavedPassword) await deps.redisCredential({ savedId });
    else if (hadCredential) await deps.redisClearCredential();
  } catch (e) { return portSaved ? { outcome: { r: 'rejected', why: T.redisPortOnly }, kept: true } : { outcome: { r: 'rejected', why: deps.say(e) || T.saveFailed } }; }
  if (anyway) return { outcome: { r: 'unreachable', why: T.reachedRedis(LOCAL + ':' + port) } };
  try { const found = await deps.redisCheck(); return { outcome: outcomeOfRedisState(found), found }; }
  catch { return { outcome: { r: 'ok' } }; }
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
  return { outcome: outcomeOfMongoState(found), found, audit };
}

const sqlInput = (f: SqlWhole, name: string): SqlConnectionInput => ({
  label: name.trim() || f.server.trim(), server: f.server.trim(), auth: 'sql', username: f.user.trim(), password: f.password, rememberPassword: true,
  database: '', encrypt: 'optional', trustServerCertificate: true
});

/**
 * SQL Server. Windows sign-in is the recorder's own login on this PC. A login is tested first; a rejected sign-in saves nothing, an
 * unreachable server offers Save anyway. A picked saved connection with no new password is tested and used by its id.
 */
export async function runSql(f: SqlWhole, name: string, savedId: string, deps: Deps, anyway = false, input = sqlInput(f, name)): Promise<RunResult> {
  if (f.windows) {
    try {
      const o = outcomeOfAnswer(await deps.checkConnection({ kind: 'sql', thisPc: true }));
      if (o.r !== 'ok') return { outcome: o };
      const done = await deps.sqlSetup({ mode: 'windows', enable: true });
      return { outcome: done.grantScript ? { r: 'noaccess', why: T.nextAccess } : { r: 'ok' } };
    } catch (e) { return { outcome: noAccessOr(e, deps) }; }
  }
  const reuse = savedId !== '' && f.password === '';
  if (!anyway) {
    try { await deps.testSql(reuse ? { savedId } : input); }
    catch (e) { return { outcome: outcomeOfSqlFailure(deps.codeOf(e), deps.say(e) || T.checkFailed) }; }
  }
  if (!input.rememberPassword && !reuse && !anyway) {
    try { await deps.sqlSetup({ mode: 'login', ...input, enable: true }); return { outcome: { r: 'ok' } }; }
    catch (e) { return { outcome: noAccessOr(e, deps) }; }
  }
  let id = savedId;
  try { if (!reuse) id = (await deps.saveSql(input)).id; }
  catch (e) { return { outcome: { r: 'rejected', why: deps.say(e) || T.saveFailed } }; }
  if (anyway) return { outcome: { r: 'unreachable', why: T.reached(f.server.trim()) }, savedId: id };
  try { await deps.sqlSetup({ mode: 'login', savedId: id, enable: true }); return { outcome: { r: 'ok' }, savedId: id }; }
  catch (e) { return { outcome: noAccessOr(e, deps), savedId: id }; }
}

/** A refused "turn on" with a report that says the login cannot read enough is "no access"; any other refusal says why. */
function noAccessOr(e: unknown, deps: Deps): Outcome {
  const report = deps.reportOf(e);
  const why = deps.say(e);
  if (report && (report.verdict === 'needs-grant' || report.verdict === 'too-many-rights')) return { r: 'noaccess', why };
  return { r: 'rejected', why: why || T.checkFailed };
}
