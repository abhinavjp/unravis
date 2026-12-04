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
