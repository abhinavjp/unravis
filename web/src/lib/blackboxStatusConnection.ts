import { api, ApiError } from './api';
import { BlackboxError, blackboxApi, refusalText, type MongoTlsMode, type ThisPc } from './blackbox';
import { mongoCredentialBody, mongoSavedBody, mongoSectionOf, type MongoEncryption } from './blackboxMongo';
import { isFarRedis, isThisPcRedis, redisAddress, redisHostKey, redisSectionOf, redisEncrypted, splitRedisAddress, type RedisEncryption } from './blackboxRedis';
import { isThisPcServer, looksLikeScript, mongoAddressProblem, outcomeOfAnswer, outcomeOfSqlFailure, portProblem, sqlServerProblem, tlsStateWords, type Outcome, type RemoteAsk, type SqlCertState, type WholeKind, type WholeProblem } from './blackboxWhole';
import type { Watch } from './blackboxApproval';
import { runMongo, runRedis, runSql, type Deps, type RunResult } from './blackboxWholeRun';
import { BB_REFUSAL } from './copy/blackboxCopy';
import { FORM as T, MONGO_STAGE_FALLBACK, REDIS_REMOTE_FALLBACK } from './copy/blackboxConnectionCopy';
import { BBA_TEXT } from './copy/blackboxAreasCopy';
import { BBW_TEXT } from './copy/blackboxWholeCopy';
import { DETAIL } from './copy/blackboxDetailCopy';
import type { RedisConnectionInput, RememberConnectionInput, SqlAuth, SqlConnectionInput, SqlEncrypt, TLSMode } from './types';

export interface ConnectionDraft {
  pick: string; user: string; password: string; savedPassword: boolean; fresh: boolean; replaced: string;
  server: string; auth: SqlAuth; encrypt: SqlEncrypt; trust: boolean; remember: boolean; database: string; name: string;
  /** BBC-03: "Save this connection for next time". Ticked when a form opens. While a saved connection is picked it is shown ticked and locked. */
  keep: boolean;
  /** Redis only: the server that runs Redis. 127.0.0.1 is this PC. */
  host: string;
  port: string; address: string; tls: TLSMode; authDb: string;
  /** The CA file on this PC, for the Encryption choice "my company's certificate file". */
  caPath: string;
  /** Redis only: the name on Redis's certificate, with the Encryption choices that check one. */
  serverName: string;
}
export type PartialConnection = 'signin' | 'address' | 'full';
/** `remote`: a saved Redis on another server. It can be picked (marked " (not this PC)"); the warning shows once it is. */
interface SavedChoice { id: string; name: string; remote?: boolean; values: Partial<ConnectionDraft> }
/** BBC-12: a saved Redis host is this PC when it is localhost, any 127.x.x.x address, ::1 or one of the names the server lists for this PC. */
export const localRedis = (host: string, ownNames: readonly string[] = []): boolean => isThisPcRedis(host, ownNames);

// Opening the MongoDB form while the recorder already holds a Mongo login starts it as "Saved password kept" (pass kind 'mongo').
// Opening the SQL form after this app set the login up starts it with that server, login and method (pass kind 'sql'). A SQL login starts as
// "Saved password kept". Nothing is filled in when the recorder is older or the name is not known for certain (sqlSignInFrom is not "app").
export const sqlPrefill = (pc: ThisPc): Partial<ConnectionDraft> => {
  if (pc.sqlSignInFacts !== true || pc.sqlSignInFrom !== 'app') return {};
  const server = pc.sqlServer?.trim() ?? '';
  if (pc.sqlSignIn === 'windows') return { auth: 'windows', server };
  if (pc.sqlSignIn === 'sql') return { auth: 'sql', server, user: pc.sqlLogin?.trim() ?? '', savedPassword: true };
  return {};
};

/**
 * The server a SQL form for an existing connection starts on: the server the card already uses, so Test and Save never ask for a name the card knows
 * (the approved prototype fills it on entry, its `sql-setup` state). Nothing is changed once a server, a pick or a login is there. This PC falls back to "." on the No access card (grant) only.
 * A brand-new "Set up SQL recording" form is not passed here: it starts empty.
 */
export const sqlOpenDraft = (draft: ConnectionDraft, pc: Pick<ThisPc, 'sqlServer'>, thisPc: boolean, grant = true): ConnectionDraft => {
  if (draft.server.trim() || draft.pick || draft.user.trim()) return draft;
  const server = pc.sqlServer?.trim() || (grant && thisPc ? '.' : '');
  return server ? { ...draft, server } : draft;
};

// BBC-01: on THIS PC the SQL form starts on the recorder's own Windows account (no password); "My own SQL login" is the opt-in.
// On another server the SQL login comes first and the Windows account stays available. A sign-in the app already set up wins (sqlPrefill).
export const connectionDraft = (pc: ThisPc, kind?: WholeKind, thisPc = true): ConnectionDraft => ({
  host: '127.0.0.1',
  pick: '', user: '', password: '', savedPassword: kind === 'mongo' && !!pc.mongoHasCredential, fresh: false, replaced: '',
  server: '', auth: thisPc ? 'windows' : 'sql', encrypt: 'mandatory', trust: false, remember: false, keep: true, database: '', name: '',
  port: String(pc.settings?.redis?.port ?? 6379), address: 'mongodb://localhost:' + (pc.settings?.mongo?.port ?? 27017), tls: 'off', authDb: '', caPath: '', serverName: '',
  ...(kind === 'sql' ? sqlPrefill(pc) : {}),
  ...(kind === 'redis' ? redisPrefill(pc) : {})
});

/** A recorder that reads a Redis on another server (`redisRemoteAddress`, host:port): the Redis form opens with that host and port. */
export const redisPrefill = (pc: ThisPc): Partial<ConnectionDraft> => {
  const at = pc.redisRemoteAddress?.trim() ?? '';
  if (!at) return {};
  const { host, port } = splitRedisAddress(at);
  return host ? { host, ...(port ? { port } : {}) } : {};
};

/** The Encryption choice of a MongoDB or Redis form, for the words of a refused encryption step. */
export interface TlsState { tls: string; caPath: string }
/**
 * The words of a failure. With the form's Encryption choice (`state`), a refused encryption step that asks for a CA file or a choice the form already
 * has says what is true instead (HOTFIX-TRUST): a failure never asks for something already done.
 */
export const connectionFailure = (e: unknown, state?: TlsState): string => {
  if (e instanceof BlackboxError) {
    const own = state ? tlsStateWords(e.refusal.reason, state.tls, state.caPath) : '';
    return own || refusalText(e, { ...BB_REFUSAL, ...MONGO_STAGE_FALLBACK, ...REDIS_REMOTE_FALLBACK });
  }
  return e instanceof Error ? e.message : DETAIL.failed;
};
const deps: Deps = {
  checkConnection: api.checkConnection, testSql: api.testSqlConnection, saveSql: api.saveSqlConnection,
  sqlSetup: blackboxApi.sqlSetup, apply: blackboxApi.apply, saveRedis: api.saveRedisConnection, rememberMongo: api.rememberConnection,
  redisCredential: blackboxApi.redisCredential, redisClearCredential: blackboxApi.redisClearCredential, redisCheck: blackboxApi.redisCheck,
  mongoCredential: blackboxApi.mongoCredential, mongoClearCredential: blackboxApi.mongoClearCredential, mongoCheck: blackboxApi.mongoCheck,
  say: connectionFailure, codeOf: (e) => e instanceof ApiError ? e.code : undefined,
  reportOf: (e) => e instanceof BlackboxError ? e.refusal.report : undefined,
  askOf: (e) => askOfError(e)
};

const REMOTE_REASONS = ['mongo-remote-warning', 'mongo-remote-insecure-warning', 'mongo-remote-verified-warning', 'mongo-remote-encryption-needed'];
/** The other-server warning of a refused MongoDB call. Without a token the person cannot answer it, so it is not offered as a question. */
export function askOfError(e: unknown): RemoteAsk | undefined {
  if (!(e instanceof BlackboxError) || !REMOTE_REASONS.includes(e.refusal.reason)) return undefined;
  const r = e.refusal;
  return { reason: r.reason, what: r.what || r.error, warning: r.warning ?? '', token: r.acceptToken ?? '' };
}

/** What the Encryption radios show: a saved connection that follows its address (or says nothing) is Off. */
export const radioOf = (tls: TLSMode): MongoTlsMode => tls === 'system' || tls === 'custom' || tls === 'insecure' ? tls : 'off';
/** What the person chose, as the words of a result. */
export const encryptionWords = (f: ConnectionDraft): string => T.encWords[radioOf(f.tls)];
/** What a warning was about. A changed address, Encryption, CA file or login database asks again. */
export const warnKey = (f: ConnectionDraft): string => [f.address.trim(), radioOf(f.tls), radioOf(f.tls) === 'custom' ? f.caPath.trim() : '', f.authDb.trim()].join('|');
/** The address as a person reads it in a result: host and port, without the scheme. */
export const shownAddress = (address: string): string => address.trim().replace(/^mongodb(\+srv)?:\/\//i, '').replace(/\/+$/, '');

export async function savedConnections(kind: WholeKind, ownNames: readonly string[] = []): Promise<SavedChoice[]> {
  if (kind === 'sql') return (await api.sqlConnections()).map((r) => ({
    id: r.id, name: r.label, values: { server: r.server, auth: r.auth, user: r.username, encrypt: r.encrypt, trust: r.trustServerCertificate, database: r.database, name: r.label, savedPassword: r.hasPassword, remember: r.hasPassword }
  }));
  if (kind === 'redis') return (await api.redisConnections()).map((r) => ({
    id: r.id, name: r.label, remote: !localRedis(r.host, ownNames), values: { host: r.host, port: String(r.port), user: r.username, savedPassword: r.hasPassword, tls: 'off', caPath: '', serverName: '' }
  }));
  return (await api.recentConnections()).map((r) => ({
    id: r.id, name: r.label, values: { address: r.uri, user: r.username, tls: r.tlsMode, authDb: r.authSource, savedPassword: r.hasCredentials }
  }));
}

export function chooseConnection(kind: WholeKind, draft: ConnectionDraft, row?: SavedChoice, ownNames: readonly string[] = []): ConnectionDraft {
  // BBC-06: a saved "trust the certificate" belongs to this PC only. Picked for another server it comes up off.
  const v = row?.values && kind === 'sql' ? { ...row.values, trust: !!row.values.trust && isThisPcServer(row.values.server ?? '', ownNames) } : row?.values;
  // HOTFIX-TRUST: a saved connection for another computer that still holds the tick (the Sources screen can save one) is used by the app as it is saved,
  // tick included, and refused. The form shows it off, so it is not kept as a pick: it is a new connection on the same server, and the password is typed.
  const stale = kind === 'sql' && !!row?.values.trust && !v?.trust;
  const changed = !!v && (kind === 'sql' ? !!draft.server && draft.server !== v.server : kind === 'redis' ? draft.port !== '6379' && draft.port !== v.port || draft.host !== '127.0.0.1' && draft.host !== v.host : draft.address !== T.defaultAddress && draft.address !== v.address);
  return {
    ...draft, savedPassword: false, ...v, pick: row?.id ?? '', password: '', fresh: false,
    replaced: row && (changed || draft.user && draft.user !== v?.user) ? row.name : '',
    ...(stale ? { pick: '', savedPassword: false, fresh: true, remember: false } : {})
  };
}

/** BBC-06: "Trust server certificate" is for this PC only, so a server that is not this PC puts it back to off. */
export function editConnection<K extends keyof ConnectionDraft>(kind: WholeKind, draft: ConnectionDraft, key: K, value: ConnectionDraft[K], ownNames: readonly string[] = []): ConnectionDraft {
  // The tick has no box for another computer, so a tick for one changes nothing.
  if (kind === 'sql' && key === 'trust' && value === true && !trustBoxShown(draft.server, ownNames)) return draft;
  const next = editDraft(kind, draft, key, value);
  return kind === 'sql' && key === 'server' ? settleTrust(next, ownNames) : next;
}

/**
 * HOTFIX-TRUST (BL-1208): is the Trust server certificate box offered for this server? Only for this PC (BBC-06), and while no server is typed yet
 * (the box starts off). For any other server the form shows a note in its place, so a tick cannot sit in the form that is never sent.
 */
export const trustBoxShown = (server: string, ownNames: readonly string[] = []): boolean => server.trim() === '' || isThisPcServer(server, ownNames);

/** The draft with a tick the form cannot honour put back to off: the tick shown is always the tick sent. A server not typed yet is left as it is. */
export function settleTrust(draft: ConnectionDraft, ownNames: readonly string[] = []): ConnectionDraft {
  return draft.trust && !trustBoxShown(draft.server, ownNames) ? { ...draft, trust: false } : draft;
}

/** What a SQL form really sends about the certificate, for the words of a failure: this PC or not, the skip as sent, and Encrypt. */
export const certStateOf = (f: ConnectionDraft, ownNames: readonly string[] = []): SqlCertState => ({ thisPc: sqlOnThisPc(f, ownNames), trust: trustOf(f, ownNames), encrypt: f.encrypt });

function editDraft<K extends keyof ConnectionDraft>(kind: WholeKind, draft: ConnectionDraft, key: K, value: ConnectionDraft[K]): ConnectionDraft {
  const next = { ...draft, [key]: value, replaced: '' };
  // The recorder's own Mongo login is sealed with its address, user, login database and TLS: changing any of them drops it.
  if (kind === 'mongo' && !draft.pick && draft.savedPassword && ['address', 'user', 'authDb', 'tls', 'caPath'].includes(key)) return { ...next, savedPassword: false, fresh: true };
  // The recorder's own saved SQL login stays tied to the server and login it was saved with: changing either drops it, and the password is typed again.
  if (kind === 'sql' && !draft.pick && draft.savedPassword && ['server', 'user'].includes(key) && value !== draft[key]) return { ...next, savedPassword: false, fresh: true };
  // A picked SQL connection is used by the app as it was saved (Encrypt and the tick included), so changing either is a new connection.
  const dropsPick = ['server', 'user', 'address', 'authDb', 'host', 'port', 'auth', 'tls', 'caPath', 'serverName'].includes(key) || kind === 'sql' && ['encrypt', 'trust'].includes(key);
  if (!draft.pick || !dropsPick) return next;
  return { ...next, pick: '', savedPassword: false, fresh: true, ...(kind === 'sql' ? { remember: false, name: '' } : {}) };
}

/** The words of a Redis server that cannot be used, before anything is sent: empty, with a space, or a script. */
export const redisHostProblem = (host: string): string => {
  const h = host.trim();
  if (h === '') return T.typedServerName;
  return /\s/.test(h) || looksLikeScript(host) ? T.serverNameNoSpaces : '';
};

export function validateConnection(kind: WholeKind, draft: ConnectionDraft, partial: PartialConnection, refused: boolean, ownNames: readonly string[] = []): WholeProblem | null {
  if (kind === 'sql') {
    const all: Record<string, string> = {};
    const message = !draft.server.trim() ? T.sqlTypedServer : sqlServerProblem(draft.server);
    if (message) all['f-srv'] = message;
    if (draft.auth !== 'windows') {
      if (!draft.user.trim()) all['f-usr'] = T.sqlTypedUser;
      if (!draft.password && !draft.savedPassword) all['f-pw'] = T.sqlTypedPassword;
    }
    const field = Object.keys(all)[0];
    return field ? { field, message: all[field], all } : null;
  }
  // Redis: the server is checked before the port, the same order as the form.
  const hostBad = kind === 'redis' && partial !== 'signin' ? redisHostProblem(draft.host) : '';
  if (hostBad) return { field: 'r-host', message: hostBad };
  const address = kind === 'redis' ? portProblem(draft.port) : mongoAddressProblem(draft.address);
  if (partial !== 'signin' && address) return { field: kind === 'redis' ? 'r-port' : 'm-uri', message: address };
  if (partial !== 'signin' && draft.tls === 'custom' && !draft.caPath.trim()) return { field: kind === 'redis' ? 'r-ca' : 'm-ca', message: T.caPathNeeded };
  // BL-1195: the app saves a Redis on another computer only with its password (redis-password-invalid otherwise), so the form asks first.
  if (kind === 'redis' && partial !== 'signin' && !draft.password && !(draft.pick && draft.savedPassword) && redisIsFar(draft, ownNames)) return { field: 'r-pw', message: T.farNeedsPassword };
  if (partial !== 'address' && (refused || draft.user.trim() || draft.savedPassword) && !draft.password && !(draft.savedPassword && (kind === 'mongo' || draft.pick))) return { field: kind === 'redis' ? 'r-pw' : 'm-pw', message: draft.user.trim() && !draft.savedPassword ? T.typedWithoutPassword : refused && !draft.pick ? BBW_TEXT.stillRefused(kind === 'redis' ? 'Redis' : 'MongoDB') : T.typedPassword };
  return null;
}

/** "Trust server certificate" counts only when the server is this PC (BBC-06): whatever the draft holds, another server never sends it. */
/** True when the form's SQL Server is this PC. The recorder's own Windows account with no server typed is this PC too (the form saves it as "."). */
const sqlOnThisPc = (f: ConnectionDraft, ownNames: readonly string[]): boolean => isThisPcServer(f.server, ownNames) || f.auth === 'windows' && f.server.trim() === '';
const trustOf = (f: ConnectionDraft, ownNames: readonly string[]): boolean => f.trust && sqlOnThisPc(f, ownNames);
/** "Also keep the password" counts only with the save tick on and a SQL login (BBC-03). */
const rememberOf = (f: ConnectionDraft): boolean => f.remember && f.keep && f.auth === 'sql';
const sqlInput = (f: ConnectionDraft, ownNames: readonly string[] = []): SqlConnectionInput => ({
  server: f.server.trim(), auth: f.auth, username: f.user.trim(), password: f.password, rememberPassword: rememberOf(f),
  label: f.name.trim() || f.server.trim(), encrypt: f.encrypt, trustServerCertificate: trustOf(f, ownNames), database: f.database.trim()
});

// A saved Mongo connection picked with no typed password is sent by its id, with its public fields as they were picked.
const mongoSavedPick = (f: ConnectionDraft) => !!f.pick && !f.password && f.savedPassword;
// The recorder's own login, shown as kept and not changed since the form opened: nothing is typed, nothing is picked.
// The same for the recorder's saved SQL login: a SQL login kept as it was, nothing typed or picked.
const sqlKept = (f: ConnectionDraft) => f.auth === 'sql' && !f.pick && !f.password && f.savedPassword && !f.fresh;
const mongoKept = (f: ConnectionDraft) => !f.pick && !f.password && f.savedPassword && !f.fresh;

const mongoInput = (f: ConnectionDraft) => ({
  ...(mongoSavedPick(f) ? { savedConnectionId: f.pick } : {}),
  uri: /^mongodb(\+srv)?:\/\//i.test(f.address) ? f.address.trim() : 'mongodb://' + f.address.trim(),
  username: f.user.trim(), password: f.password, authSource: f.authDb.trim(), tlsMode: f.tls, caCertificate: ''
});

export function connectionTestWords(kind: WholeKind, f: ConnectionDraft, partial: PartialConnection = 'full'): string {
  if (kind === 'mongo') return T.testedMongo(shownAddress(f.address), encryptionWords(f));
  // A saved Redis connection carries no Encryption setting, so only a typed one says which choice it was tested with.
  if (kind === 'redis' && !f.pick && partial !== 'signin') return T.testedMongo(redisAt(f), encryptionWords(f));
  const trimmed = f.user.trim();
  const user = trimmed.length > 30 ? trimmed.slice(0, 30) + '…' : trimmed;
  if (kind === 'sql') return f.auth === 'windows' ? T.testWindows : T.testSql(user);
  return user ? T.testUser(user) : f.password || f.savedPassword ? T.testPassword : T.testNoPassword;
}

/** The typed Redis server, trimmed and without IPv6 brackets. Empty (an older draft) reads as this PC. */
const redisHostOf = (f: ConnectionDraft): string => redisHostKey(f.host ?? '') ? f.host.trim().replace(/^\[|\]$/g, '') : '127.0.0.1';
/** Where Redis is, as a result says it: the typed host and port (this PC reads as 127.0.0.1). */
export const redisAt = (f: ConnectionDraft): string => redisAddress(redisHostOf(f), f.port.trim());
/** True when the form's Redis is not on this PC (this server on the another-server view: pass the Blackbox's own names). */
export const redisIsFar = (f: ConnectionDraft, ownNames: readonly string[] = []): boolean => isFarRedis(f.host ?? '', ownNames);

/** What "Save this connection" keeps of a Redis form: the typed host and port, the login name, and the password only when one was typed (BBC-03, as the prototype). */
const redisEntry = (f: ConnectionDraft): RedisConnectionInput => ({
  label: T.redisLabel(redisAt(f)), host: redisHostOf(f), port: Number(f.port), username: f.user.trim(), password: f.password, rememberPassword: !!f.password
});
/** The same for a MongoDB form. The login database and Encryption choice are kept with it; a CA file is a path on this PC, so only the other choices can be kept. */
const mongoEntry = (f: ConnectionDraft): RememberConnectionInput | undefined => f.tls === 'custom' ? undefined : {
  label: shownAddress(f.address),
  connection: { uri: mongoInput(f).uri, username: f.user.trim(), password: f.password, authSource: f.authDb.trim(), tlsMode: f.tls, caCertificate: '' },
  collection: 'ApiAuditLog', rememberPassword: !!f.password
};

/** The Encryption part of a MongoDB request: the choice and the CA file, and the token when a warning is being answered. */
const encryptionOf = (f: ConnectionDraft, token?: string): MongoEncryption => ({ tlsMode: radioOf(f.tls), caCertificatePath: f.caPath, acceptToken: token });
/** The Encryption part of a Redis request. A saved connection on this PC picked with no typed password sends none (its record has no setting); one on another server sends the choice with the accepted warning. */
const redisEncryptionOf = (f: ConnectionDraft, partial: PartialConnection, ownNames: readonly string[] = []): RedisEncryption | undefined =>
  partial === 'signin' || f.pick && !f.password && !redisIsFar(f, ownNames) ? undefined : { tlsMode: radioOf(f.tls), caCertificatePath: f.caPath, serverName: f.serverName };

export async function testConnection(kind: WholeKind, f: ConnectionDraft, partial: PartialConnection, accept?: string, ownNames: readonly string[] = []): Promise<Outcome> {
  try {
    if (kind === 'sql' && (f.auth === 'windows' || sqlKept(f))) return outcomeOfAnswer(await api.checkConnection({ kind, thisPc: true }));
    if (kind === 'sql') {
      await api.testSqlConnection(f.pick && !f.password ? { savedId: f.pick, database: f.database.trim(), encrypt: f.encrypt, trustServerCertificate: trustOf(f, ownNames) } : sqlInput(f, ownNames));
      return { r: 'ok' };
    }
    // The app's own check has no Encryption fields, so an On choice cannot be tried here (nothing is sent).
    if (kind === 'redis' && redisEncrypted(redisEncryptionOf(f, partial, ownNames))) return { r: 'rejected', why: T.redisTestNeedsSave };
    if (kind === 'redis' && f.pick && !f.password) return outcomeOfAnswer(await api.checkConnection({ kind, savedId: f.pick }));
    // The typed server goes to the check, not a fixed 127.0.0.1.
    if (kind === 'redis' && partial !== 'address') return outcomeOfAnswer(await api.checkConnection({ kind, host: redisHostOf(f), port: Number(f.port), username: f.user.trim() || undefined, password: f.password || undefined }));
    if (kind === 'redis') return outcomeOfAnswer(await api.checkConnection({ kind, host: redisHostOf(f), port: Number(f.port) }));
    if (mongoKept(f)) return (await checkSaved('mongo')).outcome;
    // A typed login (or a saved one picked by its id) is tested by the recorder's own route, which answers the other-server warning
    // before anything is sent to that server. A connection with no user name has no login to test, so the generic test keeps it.
    if (mongoSavedPick(f)) await blackboxApi.mongoTest(mongoSavedBody(f.pick, f.tls, accept));
    else if (f.user.trim() !== '') await blackboxApi.mongoTest(mongoCredentialBody(f.address, f.user, f.password, f.authDb, false, encryptionOf(f, accept)));
    else await api.testConnection(mongoInput(f));
    return { r: 'ok' };
  } catch (e) {
    const ask = askOfError(e);
    if (ask) return { r: 'ask', why: ask.what, ask };
    return outcomeOfSqlFailure(e instanceof ApiError ? e.code : undefined, connectionFailure(e, kind === 'sql' ? undefined : { tls: f.tls, caPath: f.caPath }), kind === 'sql' ? certStateOf(f, ownNames) : undefined);
  }
}

/** The calls of `deps`, with the two credential calls watched: they wait while Windows asks for approval, and Cancel can stop them. */
const watched = (watch?: Watch): Deps => !watch ? deps : {
  ...deps,
  redisCredential: (body) => watch.run((signal) => blackboxApi.redisCredential(body, signal)),
  mongoCredential: (body) => watch.run((signal) => blackboxApi.mongoCredential(body, signal))
};

/**
 * A changed host in the address-only form. The recorder seals the address with the password, so the password is typed again when the server
 * is another server (it is sealed with the password whatever changed), or when it goes back to this PC from another server.
 */
export const redisHostChanged = (f: ConnectionDraft, pc: Pick<ThisPc, 'redisRemoteAddress' | 'ownNames'>): boolean =>
  redisIsFar(f, pc.ownNames) || !!pc.redisRemoteAddress?.trim();

export async function saveConnection(kind: WholeKind, f: ConnectionDraft, pc: ThisPc, partial: PartialConnection, anyway: boolean, watch?: Watch, accept?: string): Promise<RunResult> {
  // MongoDB and Redis: a refused encryption step is worded with the form's own Encryption choice, the same as Test only does.
  const deps = kind === 'sql' ? watched(watch) : { ...watched(watch), say: (e: unknown) => connectionFailure(e, { tls: f.tls, caPath: f.caPath }) };
  if (kind === 'sql') {
    // Nothing changed and the saved password is kept: the only honest save is a real check of what the recorder already holds.
    if (sqlKept(f)) return checkSaved(kind);
    return runSql({ cert: certStateOf(f, pc.ownNames), server: f.server, user: f.user, password: f.password, windows: f.auth === 'windows', hasSavedPassword: f.savedPassword, keep: f.keep || !!f.pick }, f.name, f.pick, deps, anyway, sqlInput(f, pc.ownNames));
  }
  if (kind === 'redis') {
    if (partial === 'address' && pc.redisHasCredential) {
      // The Encryption choice and the address (host and port of another server) are sealed together with the password, so a changed choice or
      // host needs the password typed again (as for MongoDB). Another server's address is sealed with it whatever changed.
      if (redisEncrypted(redisEncryptionOf(f, partial, pc.ownNames)) || redisHostChanged(f, pc)) return { outcome: { r: 'rejected', why: T.retypePassword } };
      const result = await testConnection(kind, f, partial, undefined, pc.ownNames);
      if (result.r !== 'ok') return { outcome: result };
      const settings = (await blackboxApi.thisPc()).settings;
      if (!settings) return { outcome: { r: 'rejected', why: DETAIL.unknown } };
      await blackboxApi.apply({ ...settings, redis: { ...settings.redis, port: Number(f.port) } });
      return checkSaved(kind);
    }
    // The tick exists on the whole form only: a partial form (sign-in or address) has none, so nothing is listed.
    const tick = partial === 'full' ? { keep: f.keep || !!f.pick, entry: redisEntry(f) } : {};
    const far = redisIsFar(f, pc.ownNames);
    return runRedis({ host: redisHostOf(f), ...(far ? { address: redisAt(f) } : {}), port: f.port, user: f.user, password: f.password, hasSavedPassword: f.savedPassword, enc: redisEncryptionOf(f, partial, pc.ownNames), ...tick }, pc.settings, !!pc.redisHasCredential, deps, anyway, f.pick);
  }
  if (mongoKept(f)) return checkSaved(kind);
  if (partial === 'address' && pc.mongoHasCredential) return { outcome: { r: 'rejected', why: T.retypePassword } };
  // The credential route tests the login itself before it seals it, and answers the other-server warning first. So a typed or saved login
  // is not tested a second time here; only a connection with no user name is checked first, as before.
  if (partial !== 'signin' && !anyway && f.user.trim() === '' && !mongoSavedPick(f)) {
    const result = await testConnection(kind, f, partial);
    if (result.r !== 'ok') return { outcome: result };
  }
  if (mongoSavedPick(f)) {
    // The password stays in the key keeper; only the id of the saved connection goes to the app.
    try { await deps.mongoCredential(mongoSavedBody(f.pick, f.tls, accept)); }
    catch (e) {
      const ask = askOfError(e);
      return { outcome: ask ? { r: 'ask', why: ask.what, ask } : { r: 'rejected', why: deps.say(e) || connectionFailure(e) } };
    }
    return checkSaved(kind);
  }
  const tick = partial === 'full' ? { keep: f.keep || !!f.pick, picked: !!f.pick, entry: mongoEntry(f) } : {};
  return runMongo({ address: f.address, user: f.user, password: f.password, authDb: f.authDb, enc: encryptionOf(f, accept), ...tick }, deps, anyway);
}

export async function checkSaved(kind: WholeKind, savedId?: string): Promise<RunResult> {
  if (kind === 'sql') return { outcome: outcomeOfAnswer(await api.checkConnection({ kind, ...(savedId ? { savedId } : { thisPc: true }) })) };
  const found = kind === 'redis' ? await blackboxApi.redisCheck() : await blackboxApi.mongoCheck();
  const section = kind === 'redis' ? redisSectionOf(found) : mongoSectionOf(found);
  if (section.kind === 'recording') return { outcome: { r: 'ok' }, found };
  // A recorder that looked on this PC and got no answer says where it looked, as the card does.
  if (section.kind === 'down') {
    const port = (kind === 'redis' ? found.settings?.redis?.port : found.settings?.mongo?.port) ?? (kind === 'redis' ? 6379 : 27017);
    const remote = kind === 'redis' ? found.redisRemoteAddress?.trim() : '';
    return { outcome: { r: 'unreachable', why: BBA_TEXT.nothingAnswered(remote || 'localhost:' + port) }, found };
  }
  if (section.kind === 'unknown' || section.kind === 'not-installed') return { outcome: { r: 'unreachable', why: section.line }, found };
  if (section.kind === 'denied' || section.kind === 'wide') return { outcome: { r: 'noaccess', why: section.line }, found };
  return { outcome: { r: 'rejected', why: section.line }, found };
}
