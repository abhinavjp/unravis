const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// 17 Dec 2026: the Redis Server field is a normal field; a server that is not this PC shows the warning, and the requests carry it
// (bbRedisCredentialReq: address, acceptRemote, tlsMode; a saved id never sends an address).
const redis = loadTypeScript('src/lib/blackboxRedis.ts');
const run = loadTypeScript('src/lib/blackboxWholeRun.ts');
const actions = loadTypeScript('src/lib/blackboxStatusActions.ts');
const { FORM } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');
const { BBA_TEXT } = loadTypeScript('src/lib/copy/blackboxAreasCopy.ts');
const checks = [];
const conn = loadTypeScript('src/lib/blackboxStatusConnection.ts', {
  './api': { api: { checkConnection: async (b) => { checks.push(b); return { ok: true, kind: 'redis', reasonCode: 'ok', plain: 'fine', nextStep: {}, tookMs: 1 }; } }, ApiError: class ApiError extends Error {} }
});
const read = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8').split('\r\n').join('\n');
const draft = (over = {}) => ({ ...conn.connectionDraft({ settings: { redis: { port: 6379 } } }, 'redis'), ...over });
const OWN = ['web-a', 'web-a.corp.example.test'];

test('far-host detection: empty, this PC in every spelling and an own name are not far; any other server is', () => {
  for (const h of ['', '  ', 'localhost', ' LocalHost ', '127.0.0.1', '127.1.2.3', '::1', '[::1]', 'web-a', 'WEB-A.corp.example.test']) assert.equal(redis.isFarRedis(h, OWN), false, JSON.stringify(h));
  for (const h of ['redis.example.test', '10.0.0.5', '192.168.4.9', '128.0.0.1', '[2001:db8::1]', 'web-b']) assert.equal(redis.isFarRedis(h, OWN), true, h);
  assert.equal(redis.isFarRedis('web-a', []), true, 'an own name needs the server\u2019s list');
});

test('address and prefill: host:port with an IPv6 host in brackets, and the server\u2019s redisRemoteAddress opens the form', () => {
  assert.equal(redis.redisAddress('redis.example.test', '6380'), 'redis.example.test:6380');
  assert.equal(redis.redisAddress(' [2001:db8::1] ', ' 6379 '), '[2001:db8::1]:6379');
  assert.deepEqual(redis.splitRedisAddress('redis.example.test:6380'), { host: 'redis.example.test', port: '6380' });
  assert.deepEqual(redis.splitRedisAddress('[2001:db8::1]:6381'), { host: '2001:db8::1', port: '6381' });
  assert.equal(draft().host, '127.0.0.1');
  const d = conn.connectionDraft({ settings: { redis: { port: 6379 } }, redisRemoteAddress: 'redis.example.test:6380' }, 'redis');
  assert.equal(d.host, 'redis.example.test'); assert.equal(d.port, '6380');
  assert.equal(conn.connectionDraft({ settings: { redis: { port: 6379 } }, redisRemoteAddress: '' }, 'redis').host, '127.0.0.1');
});

test('request body: this PC sends no address and no acceptRemote; another server sends both and always a tlsMode', () => {
  assert.deepEqual(redis.redisCredentialBody('', 'pw', { tlsMode: 'off' }), { password: 'pw', tlsMode: 'off' });
  assert.deepEqual(redis.redisCredentialBody(' u ', 'pw', { tlsMode: 'system', serverName: ' r.example.test ' }, 'redis.example.test:6379'),
    { user: 'u', password: 'pw', address: 'redis.example.test:6379', acceptRemote: true, tlsMode: 'system', serverName: 'r.example.test' });
  assert.deepEqual(redis.redisCredentialBody('', 'pw', { tlsMode: 'off' }, '[2001:db8::1]:6379'), { password: 'pw', address: '[2001:db8::1]:6379', acceptRemote: true, tlsMode: 'off' });
  assert.deepEqual(redis.redisCredentialBody('', 'pw'), { password: 'pw' }, 'the old body is unchanged');
});

test('saved id: this PC sends the id alone; another server sends the accepted warning and the choice, never an address', () => {
  assert.deepEqual(redis.redisSavedBody('sv1', false, { tlsMode: 'system', serverName: 'n' }), { savedId: 'sv1' });
  assert.deepEqual(redis.redisSavedBody('sv2', true, { tlsMode: 'custom', caCertificatePath: ' C:\\ca.pem ', serverName: 'r.example.test' }),
    { savedId: 'sv2', acceptRemote: true, tlsMode: 'custom', caCertificatePath: 'C:\\ca.pem', serverName: 'r.example.test' });
  assert.ok(!('address' in redis.redisSavedBody('sv2', true, { tlsMode: 'off' })));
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

test('save: a far typed server sends address + acceptRemote + tlsMode, checks the typed host, and leaves this PC\u2019s port alone', async () => {
  const f = fakes();
  const r = await run.runRedis(form({ host: ' Redis.Example.Test ', address: 'redis.example.test:6390', port: '6390', password: 'pw', enc: { tlsMode: 'off' } }), { redis: { port: 6379 } }, false, f.deps);
  assert.deepEqual(f.calls, ['check', 'redisCredential', 'redisCheck']);
  assert.equal(f.bodies[0].host, 'redis.example.test'); assert.equal(f.bodies[0].port, 6390);
  assert.deepEqual(f.bodies[1], { password: 'pw', address: 'redis.example.test:6390', acceptRemote: true, tlsMode: 'off' });
  assert.equal(r.outcome.r, 'ok');
});
test('save: this PC sends no address and no acceptRemote, as before', async () => {
  const f = fakes();
  await run.runRedis(form({ host: 'localhost', password: 'pw', enc: { tlsMode: 'off' } }), { redis: { port: 6379 } }, false, f.deps);
  assert.equal(f.bodies[0].host, 'localhost');
  assert.deepEqual(f.bodies[1], { password: 'pw', tlsMode: 'off' });
});
test('save: a far saved id with no typed password sends the id, acceptRemote and the choice (an On choice skips the app check)', async () => {
  const f = fakes();
  await run.runRedis(form({ host: 'redis.example.test', address: 'redis.example.test:6379', hasSavedPassword: true, enc: { tlsMode: 'system', serverName: 'r.example.test' } }), { redis: { port: 6379 } }, false, f.deps, false, 'sv2');
  assert.deepEqual(f.calls, ['redisCredential', 'redisCheck']);
  assert.deepEqual(f.bodies[0], { savedId: 'sv2', acceptRemote: true, tlsMode: 'system', serverName: 'r.example.test' });
  const g = fakes();
  await run.runRedis(form({ hasSavedPassword: true }), { redis: { port: 6379 } }, false, g.deps, false, 'sv1');
  assert.deepEqual(g.bodies[g.calls.indexOf('redisCredential')], { savedId: 'sv1' });
});

test('the app pre-check sends the typed host, not 127.0.0.1', async () => {
  checks.length = 0;
  await conn.testConnection('redis', draft({ host: 'redis.example.test', port: '6380', password: 'pw' }), 'full');
  assert.equal(checks[0].host, 'redis.example.test'); assert.equal(checks[0].port, 6380);
  await conn.testConnection('redis', draft({ host: 'redis.example.test' }), 'address');
  assert.equal(checks[1].host, 'redis.example.test');
});

test('the saved-list entry keeps the typed host and labels it host:port', () => {
  const src = read('src', 'lib', 'blackboxStatusConnection.ts');
  assert.match(src, /label: T\.redisLabel\(redisAt\(f\)\), host: redisHostOf\(f\), port: Number\(f\.port\)/);
  assert.doesNotMatch(src, /host: '127\.0\.0\.1', port: Number/);
  assert.equal(conn.redisAt(draft({ host: 'redis.example.test', port: '6380' })), 'redis.example.test:6380');
  assert.equal(conn.redisAt(draft({ host: '2001:db8::1', port: '6379' })), '[2001:db8::1]:6379');
  assert.equal(conn.redisAt(draft()), '127.0.0.1:6379');
});

test('picking a saved Redis on another server is allowed: it is marked, fills host and port, and the host edit clears the pick', async () => {
  const row = { id: 'sv2', name: 'Redis on redis.example.test:6380', remote: true, values: { host: 'redis.example.test', port: '6380', user: 'u', savedPassword: true, tls: 'off', caPath: '', serverName: '' } };
  const d = conn.chooseConnection('redis', draft(), row, OWN);
  assert.equal(d.pick, 'sv2'); assert.equal(d.host, 'redis.example.test'); assert.equal(d.port, '6380'); assert.equal(d.savedPassword, true);
  const edited = conn.editConnection('redis', d, 'host', 'redis2.example.test');
  assert.equal(edited.pick, ''); assert.equal(edited.savedPassword, false); assert.equal(edited.fresh, true);
  const saved = read('src', 'components', 'BlackboxStatusSavedConnection.svelte');
  assert.doesNotMatch(saved, /disabled=\{row\.disabled\}/);
  assert.match(saved, /row\.remote \? T\.remote : ''/);
  assert.equal(FORM.remote, ' (not this PC)');
  assert.equal(conn.localRedis('127.9.9.9'), true); assert.equal(conn.localRedis('redis.example.test', OWN), false);
});

test('validation: empty and unusable servers are refused before any call, on r-host, with the prototype words', () => {
  const v = (host, port = '6379') => conn.validateConnection('redis', draft({ host, port, password: 'pw' }), 'full', false);
  assert.deepEqual([v('').field, v('').message], ['r-host', 'Type the server name first.']);
  assert.deepEqual([v('  ').field, v('  ').message], ['r-host', 'Type the server name first.']);
  assert.deepEqual([v('red is').field, v('red is').message], ['r-host', 'Type the server name, with no spaces.']);
  assert.equal(v('drop table x;').message, 'Type the server name, with no spaces.');
  assert.equal(v('redis.example.test'), null);
  assert.equal(v('redis.example.test', '0').field, 'r-port', 'the port is still checked');
  assert.equal(v('', '0').field, 'r-host', 'the server comes first, as on the form');
  assert.equal(conn.validateConnection('redis', draft({ host: '' }), 'signin', false), null, 'the sign-in part has no server');
  assert.equal(FORM.redisHostScript, 'That looks like a script, not an address.');
});

test('address-only form: a far server needs the password typed again, with the same words as an Encryption change', async () => {
  const pc = { settings: { redis: { port: 6379 } }, redisHasCredential: true, ownNames: OWN };
  const o = await conn.saveConnection('redis', draft({ host: 'redis.example.test' }), pc, 'address', false);
  assert.equal(o.outcome.r, 'rejected'); assert.equal(o.outcome.why, FORM.retypePassword);
  assert.equal(conn.redisHostChanged(draft({ host: 'redis.example.test' }), pc), true);
  assert.equal(conn.redisHostChanged(draft({ host: 'localhost' }), pc), false);
  assert.equal(conn.redisHostChanged(draft({ host: 'localhost' }), { ...pc, redisRemoteAddress: 'redis.example.test:6379' }), true, 'back to this PC from another server');
});

test('the refusal reasons of a Redis on another server map to the server\u2019s own sentences', () => {
  const words = read('..', 'internal', 'blackbox', 'redispassword_words.go');
  for (const reason of ['redis-remote-warning', 'redis-remote-encryption-needed', 'redis-address-invalid', 'redis-remote-unreachable', 'redis-tls-remote']) {
    const sentence = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts').REDIS_REMOTE_FALLBACK[reason];
    assert.ok(sentence, reason);
    assert.ok(words.includes('"' + reason + '":') && words.includes(sentence), reason + ' is the server\u2019s text');
  }
});

test('the note: Redis security note has its own heading, every other note keeps the admin one; the text names the server and port', () => {
  assert.equal(actions.noteTitle('redis-far'), 'Note for whoever runs Redis');
  assert.equal(actions.noteTitle('admin'), 'Note for the server admin');
  assert.equal(actions.noteTitle('g-note'), 'Note for the server admin');
  assert.equal(actions.noteTitle(''), 'Note for the server admin');
  assert.equal(BBA_TEXT.sendRedisNote, 'Send the note below to whoever runs Redis.');
  assert.equal(BBA_TEXT.closeNote, 'Close note');
  const note = actions.redisSecurityNote('web', ' redis.example.test ', ' ', 'ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping');
  assert.equal(note, ['Hello,', '', 'Unravis Blackbox on the server "web" wants to read Redis on redis.example.test, port 6379. It only reads.',
    'Please allow that connection from "web" only, turn on TLS, and give it a read-only user (safe to run twice):', 'ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping', '', 'Thank you.'].join('\n'));
});

test('hooks and words: the warning, its two buttons, the close button and the form wiring carry their data hooks', () => {
  const far = read('src', 'components', 'BlackboxStatusRedisFar.svelte');
  assert.match(far, /<div id="r-far" aria-live="polite">/);
  assert.match(far, /class="enc-warn" role="note"/);
  assert.match(far, /data-act="far-tls" data-key="far-tls"/);
  assert.match(far, /data-act="admin" data-note="redis-far" data-key="redis-far"/);
  assert.equal(FORM.farHead('this PC') + FORM.farTlsOff, 'This Redis is not on this PC. Your password and the data cross the network. Turn on TLS (encryption).');
  assert.equal(FORM.farHead('this server') + FORM.farTlsInsecure, 'This Redis is not on this server. Your password and the data cross the network. TLS is on, but without checking the certificate, so it may be the wrong server.');
  assert.equal(FORM.farTlsOn, 'TLS is on, so they are encrypted on the way.');
  assert.equal(FORM.farChoose, 'Choose encryption'); assert.equal(FORM.farNote, 'Copy a Redis security note');
  const change = read('src', 'components', 'BlackboxStatusDbChange.svelte');
  assert.match(change, /<Field id="r-host"[^>]*value=\{draft\.host\}[^>]*onchange=\{\(v\) => onEdit\('host', v\)\}/);
  assert.doesNotMatch(change, /<Field id="r-host"[^>]* readonly/);
  assert.match(change, /id="r-host"[\s\S]*<RedisFar[\s\S]*id="r-port"/);
  const dialog = read('src', 'components', 'BlackboxStatusDialog.svelte');
  assert.match(dialog, /<div class="note-head">\s*<h4 class="sec-title">\{noteTitle\(status\.noteFrom\)\}<\/h4>\s*<button type="button" class="x" data-act="note-close" data-key="note-close" aria-label=\{A\.closeNote\} onclick=\{closeNote\}>&times;<\/button>/);
  assert.match(dialog, /else if \(status\.stop\) [^\n]*\n\s*else if \(status\.note\) closeNote\(\);/, 'Escape closes a shown note after the inner layers');
  assert.match(dialog, /\.note-head\) \{ display: flex; align-items: center; justify-content: space-between; gap: var\(--space-2\); \}/);
  assert.equal(FORM.redisServerHint, 'The name or address of the computer that runs Redis.');
  assert.equal(read('src', 'lib', 'copy', 'blackboxWholeCopy.ts').includes('only the port can change'), false);
  assert.equal(read('src', 'lib', 'copy', 'blackboxDetailCopy.ts').includes('only the port can change'), false);
  assert.equal(loadTypeScript('src/lib/copy/blackboxDetailCopy.ts').DETAIL.wholeHint.redis, 'This could also be the wrong server name or port.');
});

test('the case wizard card offers Use it for recording for a Redis on any computer', () => {
  const card = read('src', 'components', 'wizard', 'RedisCaseCard.svelte');
  assert.doesNotMatch(card, /this PC only|localRedis|redisUseThisPcOnly/);
  assert.equal('redisUseThisPcOnly' in loadTypeScript('src/lib/copy/wizardSourcesCopy.ts').SOURCES_TEXT, false);
});

test('BL-1195: a Redis on another computer is not saved without its password; the form asks before anything is sent', () => {
  const v = (over, partial = 'full') => conn.validateConnection('redis', draft(over), partial, false, OWN);
  assert.deepEqual(v({ host: 'redis.example.test' }), { field: 'r-pw', message: 'A Redis on another computer needs its password. Type it.' });
  assert.equal(v({ host: 'redis.example.test', password: 'pw' }), null);
  assert.equal(v({ host: 'redis.example.test', pick: 'sv2', savedPassword: true }), null, 'a saved far connection keeps its own password');
  assert.equal(v({ host: '127.0.0.1' }), null, 'this PC may have no password');
  assert.equal(v({ host: 'web-a' }), null, 'an own name is this PC');
  assert.equal(v({ host: 'redis.example.test' }, 'signin'), null, 'the sign-in part has no server');
  assert.match(read('src', 'lib', 'blackboxStatusRun.svelte.ts'), /validateConnection\(kind, draft, partial, refused, host\.pc\(\)\.ownNames \?\? \[\]\)/);
});

test('the Redis security note carries only the ACL SETUSER command of the recorder script (prototype REDIS_CMD)', () => {
  const script = ['Run this in redis-cli as an administrator.', 'ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping', 'To take the user away again:', 'ACL DELUSER unravis-bb'].join('\r\n');
  const note = actions.redisSecurityNote('web', 'cache01', '6379', script).split('\n');
  assert.ok(note.includes('ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping'));
  assert.ok(!note.some((l) => /DELUSER|redis-cli|take the user away/.test(l)));
  assert.match(read('src', 'components', 'BlackboxStatusRedisFar.svelte'), /\{T\.farNote\}<\/button>\{#if copied\}<span class="copied"/, 'Copied. sits right after the button, as in the prototype');
});
