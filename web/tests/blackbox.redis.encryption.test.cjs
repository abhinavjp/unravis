const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1040, Redis half: the Encryption choice and the name on the certificate on the Redis whole-connection form.
// The request mirrors bbRedisCredentialReq (internal/server/blackbox_redisaccess.go): tlsMode, caCertificatePath, serverName; a saved id comes alone.
const redis = loadTypeScript('src/lib/blackboxRedis.ts');
const run = loadTypeScript('src/lib/blackboxWholeRun.ts');
const conn = loadTypeScript('src/lib/blackboxStatusConnection.ts');
const { FORM } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');
const read = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8').split('\r\n').join('\n');

test('request body: Off is sent as "off" with no path and no name', () => {
  assert.deepEqual(redis.redisCredentialBody('', 'pw', { tlsMode: 'off', caCertificatePath: 'C:\\x', serverName: 'n' }), { password: 'pw', tlsMode: 'off' });
});
test('request body: system sends the name only; custom sends the trimmed path and the name; insecure sends neither', () => {
  assert.deepEqual(redis.redisCredentialBody(' u ', 'pw', { tlsMode: 'system', caCertificatePath: 'C:\\x', serverName: ' r.example ' }), { user: 'u', password: 'pw', tlsMode: 'system', serverName: 'r.example' });
  assert.deepEqual(redis.redisCredentialBody('', 'pw', { tlsMode: 'custom', caCertificatePath: ' C:\\ca.pem ', serverName: '' }), { password: 'pw', tlsMode: 'custom', caCertificatePath: 'C:\\ca.pem' });
  assert.deepEqual(redis.redisCredentialBody('', 'pw', { tlsMode: 'insecure', caCertificatePath: 'C:\\x', serverName: 'n' }), { password: 'pw', tlsMode: 'insecure' });
});
test('request body: with no Encryption given the old body is unchanged', () => {
  assert.deepEqual(redis.redisCredentialBody('', 'pw'), { password: 'pw' });
});

const draft = (over = {}) => ({ ...conn.connectionDraft({ settings: { redis: { port: 6379 } } }), ...over });

test('the draft starts Off with no path and no name, and editing any of the three drops a picked saved connection', () => {
  const d = draft();
  assert.equal(d.tls, 'off'); assert.equal(d.caPath, ''); assert.equal(d.serverName, '');
  for (const [k, v] of [['tls', 'system'], ['caPath', 'C:\\ca.pem'], ['serverName', 'n']]) {
    const next = conn.editConnection('redis', draft({ pick: 'sv1', savedPassword: true }), k, v);
    assert.equal(next.pick, ''); assert.equal(next.savedPassword, false);
  }
});

test('validation: custom needs the CA path (field r-ca, the prototype words); the address-less sign-in part does not', () => {
  const p = conn.validateConnection('redis', draft({ tls: 'custom' }), 'full', false);
  assert.equal(p.field, 'r-ca'); assert.equal(p.message, FORM.caPathNeeded);
  assert.equal(conn.validateConnection('redis', draft({ tls: 'custom' }), 'signin', false), null);
  assert.equal(conn.validateConnection('redis', draft({ tls: 'custom', caPath: 'C:\\ca.pem' }), 'full', false), null);
  assert.equal(conn.validateConnection('redis', draft({ tls: 'system' }), 'full', false), null);
});

function fakes() {
  const calls = []; const bodies = [];
  const rec = (n, r) => async (b) => { calls.push(n); bodies.push(b); return r; };
  return { calls, bodies, deps: {
    checkConnection: rec('check', { ok: true, kind: 'redis', reasonCode: 'ok', plain: 'fine', nextStep: {}, tookMs: 1 }),
    apply: rec('apply', {}), redisCredential: rec('redisCredential', { ok: true }), redisClearCredential: rec('redisClear', { ok: true }), redisCheck: rec('redisCheck', { redisState: 'ok' }),
    say: (e) => e.message, codeOf: () => undefined, reportOf: () => undefined } };
}
const form = (over = {}) => ({ port: '6379', user: '', password: '', hasSavedPassword: false, ...over });

test('save with Off keeps the order: check, then credential with tlsMode off, then the recorder is asked', async () => {
  const f = fakes();
  await run.runRedis(form({ password: 'pw', enc: { tlsMode: 'off' } }), { redis: { port: 6379 } }, false, f.deps);
  assert.deepEqual(f.calls, ['check', 'redisCredential', 'redisCheck']);
  assert.equal(f.bodies[1].tlsMode, 'off');
});
test('save with an On choice goes straight to the credential route (the app check cannot carry the choice)', async () => {
  const f = fakes();
  const enc = { tlsMode: 'system', serverName: 'r.example' };
  const r = await run.runRedis(form({ password: 'pw', enc }), { redis: { port: 6379 } }, false, f.deps);
  assert.deepEqual(f.calls, ['redisCredential', 'redisCheck']);
  assert.deepEqual(f.bodies[0], { password: 'pw', tlsMode: 'system', serverName: 'r.example' });
  assert.equal(r.outcome.r, 'ok');
});
test('a refusal of the Encryption choice is the server\'s sentence and saves nothing else', async () => {
  const f = fakes();
  f.deps.redisCredential = async () => { throw new Error('The server sentence.'); };
  const r = await run.runRedis(form({ password: 'pw', enc: { tlsMode: 'custom', caCertificatePath: 'C:\\ca.pem' } }), { redis: { port: 6379 } }, false, f.deps);
  assert.equal(r.outcome.r, 'rejected'); assert.equal(r.outcome.why, 'The server sentence.');
  assert.ok(!f.calls.includes('redisCheck'));
});
test('a saved id sends none of the three Encryption fields', async () => {
  const f = fakes();
  await run.runRedis(form({ hasSavedPassword: true, enc: undefined }), { redis: { port: 6379 } }, false, f.deps, false, 'sv1');
  assert.deepEqual(f.bodies[f.calls.indexOf('redisCredential')], { savedId: 'sv1' });
  const d = draft({ pick: 'sv1', savedPassword: true, tls: 'system', serverName: 'n' });
  assert.match(read('src', 'lib', 'blackboxStatusConnection.ts'), /partial === 'signin' \|\| f\.pick && !f\.password && !redisIsFar\(f, ownNames\) \? undefined/);
  assert.equal(conn.chooseConnection('redis', d, { id: 'sv1', name: 'x', values: { port: '6379', tls: 'off', caPath: '', serverName: '' } }).tls, 'off');
});

test('words: the test and the save say which Encryption, the failure tail is kept', () => {
  assert.equal(conn.connectionTestWords('redis', draft({ tls: 'off' })), 'Connected to 127.0.0.1:6379 with Encryption off. Nothing was saved.');
  assert.equal(conn.connectionTestWords('redis', draft({ tls: 'insecure' })), 'Connected to 127.0.0.1:6379 with Encryption on, certificate not checked. Nothing was saved.');
  assert.equal(FORM.savedRedis('127.0.0.1:6379', FORM.encWords.system), 'Redis saved. This PC now reads 127.0.0.1:6379 with Encryption on, checked with this PC\u2019s trust list.');
  assert.equal(FORM.keepsRecording('127.0.0.1:6379'), 'Recording continues with the connection you had (127.0.0.1:6379).');
  assert.equal(FORM.serverName, 'Server name on its certificate');
});

test('Test only with an On choice sends nothing (the check route has no Encryption fields) and says so', async () => {
  const o = await conn.testConnection('redis', draft({ tls: 'system', password: 'pw' }), 'full');
  assert.equal(o.r, 'rejected'); assert.equal(o.why, FORM.redisTestNeedsSave);
});

test('the form: one Encryption component for both databases, under the port, with the result after it; no other-server box for Redis', () => {
  const change = read('src', 'components', 'BlackboxStatusDbChange.svelte');
  assert.equal((change.match(/<Encryption/g) || []).length, 2);
  assert.match(change, /id="r-port"[\s\S]*<Encryption kind="redis"[\s\S]*\{@render results\?\.\(\)\}[\s\S]*id="r-usr"/);
  assert.ok(!fs.existsSync(path.join(__dirname, '..', 'src', 'components', 'BlackboxStatusEncryptionRedis.svelte')), 'not forked');
  const enc = read('src', 'components', 'BlackboxStatusEncryption.svelte');
  assert.match(enc, /id="r-sn"/);
  assert.doesNotMatch(enc, /Another server/);
  assert.equal(FORM.redisServer, 'Server');
  assert.equal(FORM.redisServerHint, 'The name or address of the computer that runs Redis.');
  assert.doesNotMatch(read('src', 'lib', 'copy', 'blackboxConnectionCopy.ts'), /Redis is read on this PC/, 'the dead-end hint is gone');
});
