const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const R = loadTypeScript('src/lib/blackboxWholeRun.ts');

// A fake of the routes. `calls` records the order; `bodies` is searched to prove a password reaches only the call that needs it.
function fakes(over = {}) {
  const calls = [];
  const bodies = [];
  const rec = (name, result) => async (b) => { calls.push(name); bodies.push(JSON.stringify(b ?? null)); const r = typeof result === 'function' ? result(b) : result; if (r instanceof Error) throw r; return r; };
  const deps = {
    checkConnection: rec('check', { ok: true, kind: 'redis', reasonCode: 'ok', plain: 'fine', nextStep: {}, tookMs: 1 }),
    testSql: rec('testSql', {}), saveSql: rec('saveSql', { id: 'sv1' }), sqlSetup: rec('sqlSetup', { ok: true }),
    apply: rec('apply', {}), redisCredential: rec('redisCredential', { ok: true }), redisClearCredential: rec('redisClear', { ok: true }),
    redisCheck: rec('redisCheck', { redisState: 'ok' }),
    mongoCredential: rec('mongoCredential', { ok: true }), mongoClearCredential: rec('mongoClear', { ok: true }), mongoCheck: rec('mongoCheck', { mongoState: 'ok' }),
    say: (e) => e.message, codeOf: (e) => e.code, reportOf: (e) => e.report,
    ...over
  };
  return { deps, calls, bodies };
}
const answer = (ok, reasonCode) => ({ ok, kind: 'redis', reasonCode, plain: reasonCode, nextStep: {}, tookMs: 1 });
const redisForm = (over = {}) => ({ port: '6379', user: '', password: '', hasSavedPassword: false, ...over });
const err = (message, extra = {}) => Object.assign(new Error(message), extra);

test('BBST-4 Redis: the check runs before anything is saved, and a rejected sign-in saves nothing', async () => {
  const { deps, calls } = fakes({ checkConnection: async () => answer(false, 'login_refused') });
  const r = await R.runRedis(redisForm({ password: 'pw' }), { name: 'x' }, true, deps);
  assert.equal(r.outcome.r, 'rejected');
  assert.deepEqual(calls, []);
});

test('BBST-4 Redis: unreachable saves nothing until Save anyway, which saves without a check and says untested', async () => {
  const { deps, calls } = fakes({ checkConnection: async () => answer(false, 'cannot_reach') });
  assert.equal((await R.runRedis(redisForm({ port: '6380', password: 'pw' }), { redis: { port: 6379 } }, false, deps)).outcome.r, 'unreachable');
  assert.deepEqual(calls, []);
  const f = fakes();
  const r = await R.runRedis(redisForm({ port: '6380', password: 'pw' }), { redis: { port: 6379 } }, false, f.deps, true);
  assert.equal(r.outcome.r, 'unreachable');
  assert.deepEqual(f.calls, ['apply', 'redisCredential']);
});

test('BBST-4 Redis: a pass saves the port and the password, then asks the recorder again; the password reaches only the sealing call', async () => {
  const { deps, calls, bodies } = fakes();
  const r = await R.runRedis(redisForm({ port: '6380', user: 'app', password: 'S3cret-pw' }), { redis: { port: 6379 } }, false, deps);
  assert.deepEqual(calls, ['check', 'apply', 'redisCredential', 'redisCheck']);
  assert.equal(r.outcome.r, 'ok');
  bodies.forEach((b, i) => assert.equal(b.includes('S3cret-pw'), ['check', 'apply', 'redisCredential', 'redisCheck'][i] === 'check' || calls[i] === 'redisCredential', calls[i]));
  assert.ok(!JSON.stringify(r).includes('S3cret-pw'));
});

test('BBST-4 Redis: a pass with no password clears an old saved one; a refused state afterwards is "no access"', async () => {
  const { deps, calls } = fakes({ redisCheck: async () => ({ redisState: 'password-refused' }) });
  const r = await R.runRedis(redisForm(), { redis: { port: 6379 } }, true, deps);
  assert.deepEqual(calls, ['check', 'redisClear']);
  assert.equal(r.outcome.r, 'noaccess');
});

test('BBCK-11 MongoDB: a refused sign-in is taken back out, a pass is kept, an unreachable server says so', async () => {
  const form = { address: 'host:27017', user: 'u', password: 'p' };
  const refused = fakes();
  refused.deps.mongoCheck = async () => { refused.calls.push('mongoCheck'); return { mongoState: 'auth-refused' }; };
  assert.equal((await R.runMongo(form, refused.deps)).outcome.r, 'rejected');
  assert.deepEqual(refused.calls, ['mongoCredential', 'mongoCheck', 'mongoClear']);
  const good = fakes();
  assert.equal((await R.runMongo(form, good.deps)).outcome.r, 'ok');
  assert.deepEqual(good.calls, ['mongoCredential', 'mongoCheck']);
  const blank = fakes();
  await R.runMongo({ ...form, user: '', password: '' }, blank.deps);
  assert.deepEqual(blank.calls, ['mongoClear', 'mongoCheck']);
});

test('BBCK-11 MongoDB: an unreachable server takes the typed login back out; Save anyway keeps it; a failed take-back says it is still saved', async () => {
  const form = { address: 'host:27017', user: 'u', password: 'p' };
  const down = fakes();
  down.deps.mongoCheck = async () => { down.calls.push('mongoCheck'); return { mongoState: 'down' }; };
  assert.equal((await R.runMongo(form, down.deps)).outcome.r, 'unreachable');
  assert.deepEqual(down.calls, ['mongoCredential', 'mongoCheck', 'mongoClear']);
  const threw = fakes();
  threw.deps.mongoCheck = async () => { threw.calls.push('mongoCheck'); throw err('timed out'); };
  assert.equal((await R.runMongo(form, threw.deps)).outcome.r, 'unreachable');
  assert.deepEqual(threw.calls, ['mongoCredential', 'mongoCheck', 'mongoClear']);
  const anyway = fakes();
  anyway.deps.mongoCheck = async () => { anyway.calls.push('mongoCheck'); return { mongoState: 'down' }; };
  assert.equal((await R.runMongo(form, anyway.deps, true)).outcome.r, 'unreachable');
  assert.deepEqual(anyway.calls, ['mongoCredential', 'mongoCheck']);
  const stuck = fakes();
  stuck.deps.mongoCheck = async () => { stuck.calls.push('mongoCheck'); return { mongoState: 'auth-refused' }; };
  stuck.deps.mongoClearCredential = async () => { throw err('disk'); };
  const r = await R.runMongo(form, stuck.deps);
  assert.equal(r.outcome.r, 'rejected');
  assert.equal(r.kept, true);
  assert.match(r.outcome.why, /still saved/);
});

test('BBST-4 Redis: a port saved before the password failed is said so, not "nothing changed"', async () => {
  const { deps } = fakes({ redisCredential: async () => { throw err('disk'); } });
  const r = await R.runRedis(redisForm({ port: '6380', password: 'pw' }), { redis: { port: 6379 } }, false, deps);
  assert.equal(r.outcome.r, 'rejected');
  assert.equal(r.kept, true);
  assert.match(r.outcome.why, /port was saved/);
});

test('BBST-4 SQL login: test first, save after a pass, then set up; a rejected sign-in saves nothing, a short login is "no access"', async () => {
  const f = { server: 'db1', windows: false, user: 'u', password: 'P4ss-word', hasSavedPassword: false };
  const ok = fakes();
  const r = await R.runSql(f, '', '', ok.deps);
  assert.deepEqual(ok.calls, ['testSql', 'saveSql', 'sqlSetup']);
  assert.equal(r.outcome.r, 'ok');
  assert.equal(r.savedId, 'sv1');
  const bad = fakes({ testSql: async () => { throw err('Sign-in refused.', { code: 'login' }); } });
  assert.equal((await R.runSql(f, '', '', bad.deps)).outcome.r, 'rejected');
  assert.deepEqual(bad.calls, []);
  const down = fakes({ testSql: async () => { throw err('No answer.', { code: 'network' }); } });
  assert.equal((await R.runSql(f, '', '', down.deps)).outcome.r, 'unreachable');
  const any = fakes();
  assert.equal((await R.runSql(f, '', '', any.deps, true)).outcome.r, 'unreachable');
  assert.deepEqual(any.calls, ['saveSql']);
  const short = fakes({ sqlSetup: async () => { throw err('Not ready.', { report: { verdict: 'needs-grant' } }); } });
  assert.equal((await R.runSql(f, '', '', short.deps)).outcome.r, 'noaccess');
});

test('BBST-8 SQL: a picked saved connection with no new password is tested and used by its id, nothing new is saved', async () => {
  const { deps, calls, bodies } = fakes();
  const r = await R.runSql({ server: 'db1', windows: false, user: 'u', password: '', hasSavedPassword: true }, '', 'sv9', deps);
  assert.deepEqual(calls, ['testSql', 'sqlSetup']);
  assert.ok(bodies[0].includes('sv9') && bodies[1].includes('sv9'));
  assert.equal(r.savedId, 'sv9');
});

test('BBST-4 SQL Windows sign-in checks this PC and sets up; a grant script means "no access"', async () => {
  const f = { server: '', windows: true, user: '', password: '', hasSavedPassword: false };
  const ok = fakes();
  assert.equal((await R.runSql(f, '', '', ok.deps)).outcome.r, 'ok');
  assert.deepEqual(ok.calls, ['check', 'sqlSetup']);
  const g = fakes({ sqlSetup: async () => ({ ok: true, grantScript: 'GRANT ...' }) });
  assert.equal((await R.runSql(f, '', '', g.deps)).outcome.r, 'noaccess');
});

// BL-1089 (BBC-03, BBC-06): "Save this connection" after a pass, and the audit line of a weaker choice.
const { FORM } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');
const mongoForm = (over = {}) => ({ address: 'host:27017', user: 'u', password: 'p', ...over });
const sqlForm = (over = {}) => ({ server: 'db1', windows: false, user: 'u', password: 'P4ss-word', hasSavedPassword: false, ...over });
const sqlIn = (over = {}) => ({ label: 'db1', server: 'db1', auth: 'sql', username: 'u', password: 'P4ss-word', rememberPassword: false, database: '', encrypt: 'mandatory', trustServerCertificate: false, ...over });

test('BBC-03 SQL login with the tick on and no password kept: the entry is saved without a password, the recorder is set up with the typed login', async () => {
  const { deps, calls, bodies } = fakes();
  const r = await R.runSql(sqlForm({ keep: true }), '', '', deps, false, sqlIn());
  assert.deepEqual(calls, ['testSql', 'saveSql', 'sqlSetup']);
  assert.equal(r.listed, 'kept');
  assert.equal(r.listedId, 'sv1');
  assert.ok(JSON.parse(bodies[1]).rememberPassword === false);
  // Without a kept password the setup carries the typed login, never the id of an entry that holds none.
  assert.ok(!bodies[2].includes('"savedId"'));
  assert.ok(bodies[2].includes('"mode":"login"'));
});

test('BBC-03 SQL login with the tick on and "Also keep the password": saved with it, the recorder is set up by the id', async () => {
  const { deps, calls, bodies } = fakes();
  const r = await R.runSql(sqlForm({ keep: true }), '', '', deps, false, sqlIn({ rememberPassword: true }));
  assert.deepEqual(calls, ['testSql', 'saveSql', 'sqlSetup']);
  assert.equal(r.listed, 'kept');
  assert.ok(bodies[2].includes('sv1') && !bodies[2].includes('P4ss-word'));
});

test('BBC-03 SQL login with the tick off: tested, set up with the typed login, nothing saved, and it says so', async () => {
  const { deps, calls } = fakes();
  const r = await R.runSql(sqlForm({ keep: false }), '', '', deps, false, sqlIn());
  assert.deepEqual(calls, ['testSql', 'sqlSetup']);
  assert.equal(r.outcome.r, 'ok');
  assert.equal(r.listed, 'not');
});

test('BBC-03 a rejected sign-in saves nothing even with the tick on', async () => {
  const { deps, calls } = fakes({ testSql: async () => { throw err('Sign-in refused.', { code: 'login' }); } });
  const r = await R.runSql(sqlForm({ keep: true }), '', '', deps, false, sqlIn());
  assert.equal(r.outcome.r, 'rejected');
  assert.deepEqual(calls, []);
  assert.equal(r.listed, undefined);
});

test('BBC-03 a save that fails after a pass does not undo the pass: the recorder is set up and the line says it was not added', async () => {
  const { deps, calls } = fakes({ saveSql: async () => { throw err('The list is full.'); } });
  const r = await R.runSql(sqlForm({ keep: true }), '', '', deps, false, sqlIn());
  assert.equal(r.outcome.r, 'ok');
  assert.equal(r.listed, 'failed');
  assert.deepEqual(calls, ['testSql', 'sqlSetup']);
});

test('BBC-03 a picked saved SQL connection is "already saved": nothing new is listed', async () => {
  const { deps, calls } = fakes();
  const r = await R.runSql(sqlForm({ keep: true, password: '', hasSavedPassword: true }), '', 'sv9', deps, false, sqlIn({ password: '' }));
  assert.deepEqual(calls, ['testSql', 'sqlSetup']);
  assert.equal(r.listed, 'already');
});

test('BBC-03 Windows account of the recorder: saved after the pass as a Windows entry with no login and no password', async () => {
  const { deps, calls, bodies } = fakes();
  const r = await R.runSql({ server: '', windows: true, user: '', password: '', hasSavedPassword: false, keep: true }, '', '', deps, false, sqlIn({ auth: 'windows', server: '', username: '', password: '', label: '' }));
  assert.deepEqual(calls, ['check', 'sqlSetup', 'saveSql']);
  assert.equal(r.listed, 'kept');
  const entry = JSON.parse(bodies[2]);
  assert.deepEqual([entry.auth, entry.username, entry.password, entry.rememberPassword, entry.server, entry.label], ['windows', '', '', false, '.', FORM.thisPcLabel]);
  const off = fakes();
  assert.equal((await R.runSql({ server: '', windows: true, user: '', password: '', hasSavedPassword: false, keep: false }, '', '', off.deps)).listed, 'not');
  assert.deepEqual(off.calls, ['check', 'sqlSetup']);
});

test('BBC-03 Redis: only a pass is listed, with the tick on; a refused state or an untouched tick lists nothing', async () => {
  const entry = { label: 'Redis on 127.0.0.1:6379', host: '127.0.0.1', port: 6379, username: '', password: 'S3cret-pw', rememberPassword: true };
  const on = fakes();
  on.deps.saveRedis = async (e) => { on.calls.push('saveRedis'); on.bodies.push(JSON.stringify(e)); return { id: 'r1' }; };
  const r = await R.runRedis(redisForm({ password: 'S3cret-pw', keep: true, entry }), { redis: { port: 6379 } }, false, on.deps);
  assert.deepEqual(on.calls, ['check', 'redisCredential', 'redisCheck', 'saveRedis']);
  assert.deepEqual([r.listed, r.listedId], ['kept', 'r1']);
  const off = fakes();
  assert.equal((await R.runRedis(redisForm({ password: 'x', keep: false, entry }), { redis: { port: 6379 } }, false, off.deps)).listed, 'not');
  assert.ok(!off.calls.includes('saveRedis'));
  const refused = fakes({ redisCheck: async () => ({ redisState: 'password-refused' }) });
  refused.deps.saveRedis = async () => { refused.calls.push('saveRedis'); return { id: 'r2' }; };
  const rr = await R.runRedis(redisForm({ password: 'x', keep: true, entry }), { redis: { port: 6379 } }, false, refused.deps);
  assert.equal(rr.outcome.r, 'noaccess');
  assert.equal(rr.listed, undefined);
  assert.ok(!refused.calls.includes('saveRedis'));
  const picked = fakes();
  picked.deps.saveRedis = async () => { picked.calls.push('saveRedis'); return { id: 'r3' }; };
  assert.equal((await R.runRedis(redisForm({ keep: true, entry }), { redis: { port: 6379 } }, false, picked.deps, false, 'sv-r')).listed, 'already');
  assert.ok(!picked.calls.includes('saveRedis'));
  const old = fakes();
  assert.equal((await R.runRedis(redisForm({ password: 'x' }), { redis: { port: 6379 } }, false, old.deps)).listed, undefined);
});

test('BBC-03 MongoDB: listed after a pass only; a taken-back login is never listed; a save that fails says so', async () => {
  const entry = { label: 'host:27017', uri: 'mongodb://host:27017', username: 'u', password: 'p', authSource: '', tlsMode: 'off', caCertificate: '', collection: 'ApiAuditLog', rememberPassword: true };
  const good = fakes();
  good.deps.rememberMongo = async (e) => { good.calls.push('rememberMongo'); return { id: 'm1' }; };
  const r = await R.runMongo(mongoForm({ keep: true, entry }), good.deps);
  assert.deepEqual(good.calls, ['mongoCredential', 'mongoCheck', 'rememberMongo']);
  assert.deepEqual([r.listed, r.listedId], ['kept', 'm1']);
  const refused = fakes();
  refused.deps.mongoCheck = async () => ({ mongoState: 'auth-refused' });
  refused.deps.rememberMongo = async () => { refused.calls.push('rememberMongo'); return { id: 'm2' }; };
  assert.equal((await R.runMongo(mongoForm({ keep: true, entry }), refused.deps)).listed, undefined);
  assert.ok(!refused.calls.includes('rememberMongo'));
  const full = fakes();
  full.deps.rememberMongo = async () => { throw err('The list is full.'); };
  const f = await R.runMongo(mongoForm({ keep: true, entry }), full.deps);
  assert.equal(f.outcome.r, 'ok');
  assert.equal(f.listed, 'failed');
  assert.equal((await R.runMongo(mongoForm({ keep: false, entry }), fakes().deps)).listed, 'not');
  assert.equal((await R.runMongo(mongoForm({ keep: true, picked: true, entry }), fakes().deps)).listed, 'already');
  // A CA file is a path on this PC, so such a connection has no entry to keep: the tick says it could not be added.
  const custom = await R.runMongo(mongoForm({ keep: true, entry: undefined }), fakes().deps);
  assert.equal(custom.listed, 'failed');
});

test('BBC-06 the audit line: the setup answers carry auditRecorded; false shows the audit sentence, true or absent shows nothing', async () => {
  const trusted = sqlIn({ trustServerCertificate: true });
  const bad = await R.runSql(sqlForm({ keep: false }), '', '', fakes({ sqlSetup: async () => ({ ok: true, auditRecorded: false }) }).deps, false, trusted);
  assert.equal(bad.audit, FORM.auditFailed);
  assert.equal(bad.outcome.r, 'ok');
  for (const answer of [{ ok: true, auditRecorded: true }, { ok: true }]) assert.equal((await R.runSql(sqlForm({ keep: false }), '', '', fakes({ sqlSetup: async () => answer }).deps, false, trusted)).audit, undefined);
  // Not ticked: nothing was asked to be recorded, so the line is not shown even when the answer says false.
  assert.equal((await R.runSql(sqlForm({ keep: false }), '', '', fakes({ sqlSetup: async () => ({ ok: true, auditRecorded: false }) }).deps, false, sqlIn())).audit, undefined);
  // Windows account: the choice is sent only when ticked.
  const win = fakes({ sqlSetup: async (b) => ({ ok: true, auditRecorded: b.trustServerCertificate ? false : undefined }) });
  const w = await R.runSql({ server: '.', windows: true, user: '', password: '', hasSavedPassword: false }, '', '', win.deps, false, sqlIn({ auth: 'windows', server: '.', trustServerCertificate: true }));
  assert.equal(w.audit, FORM.auditFailed);
  const plain = fakes();
  await R.runSql({ server: '.', windows: true, user: '', password: '', hasSavedPassword: false }, '', '', plain.deps, false, sqlIn({ auth: 'windows', server: '.' }));
  assert.equal(plain.bodies[1], JSON.stringify({ mode: 'windows', enable: true }));
});

test('BBC-06 Redis and MongoDB: auditRecorded=false on the credential answer shows the audit sentence', async () => {
  const redis = fakes({ redisCredential: async () => ({ ok: true, auditRecorded: false }) });
  assert.equal((await R.runRedis(redisForm({ password: 'x', enc: { tlsMode: 'insecure' } }), { redis: { port: 6379 } }, false, redis.deps)).audit, FORM.auditFailed);
  const mongo = fakes({ mongoCredential: async () => ({ ok: true, auditRecorded: false }) });
  assert.equal((await R.runMongo(mongoForm(), mongo.deps)).audit, FORM.auditFailed);
});
