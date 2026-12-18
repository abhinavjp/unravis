const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1205: a recorder that reads a Redis on another computer must never have a typed password sent without its address, never copy a
// password into the Redis security note, and never open the guided sign-in that has no Encryption choice.
const whole = loadTypeScript('src/lib/blackboxWhole.ts');
const redis = loadTypeScript('src/lib/blackboxRedis.ts');
const guide = loadTypeScript('src/lib/blackboxStatusGuide.ts');
const { REDISX_TEXT } = loadTypeScript('src/lib/copy/blackboxRedisConnectCopy.ts');
const read = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8').split('\r\n').join('\n');

const SCRIPT = 'ACL SETUSER unravis-bb reset on >PASTE_A_PASSWORD -@all +ping +info';
const note = (host, port = '6379') => whole.redisSecurityNote('web', host, port, SCRIPT);

test('BL-1205 note host: a pasted link is reduced to its bare host', () => {
  const cases = [
    ['redis://:secret@redis.example.test', 'redis.example.test'],
    ['rediss://user:pa@ss:word@Redis.Example.Test:6380/0?x=1#f', 'Redis.Example.Test'],
    ['user:secret@10.0.0.5', '10.0.0.5'],
    ['redis://:se/cret@cache01/2', 'cache01'],
    ['redis.example.test:6380', 'redis.example.test'],
    ['  redis.example.test  ', 'redis.example.test'],
    ['[2001:db8::1]:6379', '2001:db8::1'],
    ['2001:db8::1', '2001:db8::1'],
    ['redis://:secret@[2001:db8::1]:6379/0', '2001:db8::1']
  ];
  for (const [typed, host] of cases) assert.equal(whole.redisNoteHost(typed), host, typed);
  // Not a host at all: nothing of it is kept.
  for (const typed of ['host:secret', 'redis://', '', '   ', 'a b', '://x', '@@', 'p@ss word@']) assert.equal(whole.redisNoteHost(typed), '', JSON.stringify(typed));
});

test('BL-1205 note: no password, user name, link scheme or @ ever reaches the Redis security note', () => {
  const typed = ['redis://:secret@redis.example.test', 'rediss://admin:S3cr3t!@redis.example.test:6380/0', 'admin:S3cr3t!@redis.example.test', 'host:S3cr3t!', ':S3cr3t!@host', 'redis://:S3cr3t@@host/9'];
  for (const t of typed) {
    const n = note(t);
    const lines = n.split('\n').filter((l) => !l.startsWith('ACL SETUSER'));
    for (const l of lines) assert.ok(!l.includes('@') && !l.includes('://'), t + ' -> ' + l);
    assert.ok(!/S3cr3t|secret/.test(lines.join('\n')), t);
  }
  assert.match(note('redis://:secret@redis.example.test'), /wants to read Redis on redis\.example\.test, port 6379\./);
  // A port box that holds anything but digits falls back to the default.
  assert.match(note('cache01', 'p@ss:word'), /Redis on cache01, port 6379\./);
  assert.match(note('cache01', ' 6380 '), /Redis on cache01, port 6380\./);
  // A host that cannot be read says so in words, never with the typed text.
  assert.match(note('host:S3cr3t'), /Redis on your Redis server, port 6379\./);
  // The approved note is unchanged for a plain host.
  assert.equal(whole.redisSecurityNote('web', ' redis.example.test ', ' ', SCRIPT), ['Hello,', '', 'Unravis Blackbox on the server "web" wants to read Redis on redis.example.test, port 6379. It only reads.',
    'Please allow that connection from "web" only, turn on TLS, and give it a read-only user (safe to run twice):', SCRIPT, '', 'Thank you.'].join('\n'));
});

test('BL-1205 guided sign-in: a Redis on another computer never gets the guided sign-in that cannot carry an Encryption choice', () => {
  const card = (access) => ({ id: 'redis', access });
  const local = { redisAclPossible: true };
  const far = { redisAclPossible: true, redisRemoteAddress: 'redis.example.test:6380' };
  // This PC: unchanged, the guide opens for a refused or missing password and for missing rights.
  for (const access of ['refused', 'none', 'denied']) assert.equal(guide.guideId(card(access), 'signin', 'on', local), 'redis', 'local ' + access);
  // Another computer: the whole form (which has the Encryption choice) takes over; only the rights guide, which just checks again, stays.
  for (const access of ['refused', 'none']) assert.equal(guide.guideId(card(access), 'signin', 'on', far), undefined, 'far ' + access);
  assert.equal(guide.guideId(card('denied'), 'signin', 'on', far), 'redis');
  assert.equal(guide.guideKind('redis', card('denied')), 'rights');
  assert.equal(guide.guideKind('redis', card('refused')), 'auth');
  // A blank remote address is this PC.
  assert.equal(guide.guideId(card('refused'), 'signin', 'on', { redisAclPossible: true, redisRemoteAddress: '  ' }), 'redis');
  assert.equal(redis.redisFarAddress({ redisRemoteAddress: ' redis.example.test:6379 ' }), 'redis.example.test:6379');
  assert.equal(redis.redisFarAddress({}), '');
});

test('BL-1205 the small Redis pop-up refuses to send a password while the recorder reads another computer', () => {
  const src = read('src', 'components', 'BlackboxRedisConnect.svelte').replace(/<style>[\s\S]*<\/style>/, '');
  assert.match(src, /const farAt = \$derived\(redisFarAddress\(pc\)\)/);
  // Every route that sends a typed password, or removes the saved one, asks first and stops before any call.
  assert.match(src, /async function check\(\) \{\s*if \(busy\) return;\s*if \(password !== '' && refuseFar\(\)\) return;/);
  assert.match(src, /async function testScript\(\) \{\s*if \(busy\) return;\s*if \(newPassword !== '' && refuseFar\(\)\) return;/);
  assert.match(src, /async function removeSaved\(\) \{\s*if \(busy\) return;\s*if \(refuseFar\(\)\)/);
  // And the one function that makes the call also refuses, so a new caller cannot skip the check.
  assert.match(src, /async function sendPassword\(name: string, value: string\) \{\s*if \(farAt\) \{[^}]*throw new Error\('far'\); \}/);
  assert.equal((src.match(/redisCredentialBody\(/g) || []).length, 1, 'one place builds the body');
  assert.match(src, /data-far-open-whole onclick=\{onOpenWhole\}/);
  assert.match(REDISX_TEXT.farStop('redis.example.test:6380'), /redis\.example\.test:6380/);
  assert.match(REDISX_TEXT.farStop('x'), /not sent anywhere/);
});

test('BL-1205 the panel opens the whole Redis form, not the small pop-up, for a recorder that reads another computer', () => {
  const src = read('src', 'components', 'BlackboxPanel.svelte');
  assert.match(src, /function openRedisWholeForm\(item: BlackboxItem, kind: CheckKind, opener: HTMLElement\): boolean \{\s*if \(kind !== 'redis' \|\| !redisFarAddress\(thisPc\)\) return false;\s*void show\(\{ kind: 'status', id: item\.id \}, opener\);\s*redisWholeForm = true;/);
  assert.match(src, /function editThisPc\(item: BlackboxItem, kind: CheckKind, opener: HTMLElement\): void \{\s*if \(openRedisWholeForm\(item, kind, opener\)\) return;/);
  assert.match(src, /function openRecorderEditor\([^)]*\) \{\s*if \(openRedisWholeForm\(item, kind, opener\)\) return;/);
  assert.match(src, /initial=\{savedRedis \|\| redisWholeForm \? screenFor\('redis', 'whole', 'db-change'\)/);
  assert.match(src, /onOpenWhole=\{/);
});

test('BL-1205 the guided sign-in check is the only caller that saves with a sign-in-only draft, and a far Redis cannot reach it', () => {
  const run = read('src', 'lib', 'blackboxStatusRun.svelte.ts');
  assert.equal((run.match(/saveConnection\(kind, draft, host\.pc\(\), 'signin', false\)/g) || []).length, 1);
  assert.match(run, /const auth = guided\?\.kind === 'auth';/);
  // The guide (and with it g-check) exists only where guideId says so; see the guideId test above.
  const dialog = read('src', 'components', 'BlackboxStatusDialog.svelte');
  assert.match(dialog, /const guided = \$derived\(item\.thisPc && card \? guideId\(card, mode, rec, pc\) : undefined\);/);
  assert.match(dialog, /db === 'redis' && mode === 'signin' && pc\.redisRemoteAddress/);
});
