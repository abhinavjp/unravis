const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { redisSaveInput } = loadTypeScript('src/lib/wizardRedisSave.ts');
const { SOURCES_TEXT: S } = loadTypeScript('src/lib/copy/wizardSourcesCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

test('FID-13 the case card always saves: host and port alone are enough', () => {
  const r = redisSaveInput('127.0.0.1', '6379', '', '', '');
  assert.equal(r.ok, true);
  assert.equal(r.address, '127.0.0.1:6379');
  assert.deepEqual(r.input, { label: 'Redis on 127.0.0.1:6379', host: '127.0.0.1', port: 6379, username: '', password: '', rememberPassword: false });
});

test('FID-13 user, password and name are carried; the password is remembered only when typed', () => {
  const r = redisSaveInput(' 10.0.0.5 ', ' 6380 ', ' reader ', 'pw', ' Cache ');
  assert.equal(r.ok, true);
  assert.deepEqual(r.input, { label: 'Cache', host: '10.0.0.5', port: 6380, username: 'reader', password: 'pw', rememberPassword: true });
  assert.equal(redisSaveInput('cache1', '6379', '', '', 'x').input.rememberPassword, false);
});

test('FID-13 checks run in the prototype order with its words', () => {
  const bad = (args) => redisSaveInput(...args);
  assert.deepEqual(bad(['', '6379', '', '', '']), { ok: false, field: 'host', message: 'Type the server name, with no spaces.' });
  assert.equal(bad(['my host', '6379', '', '', '']).field, 'host');
  assert.deepEqual(bad(['h', '0', '', '', '']), { ok: false, field: 'port', message: 'Type a port from 1 to 65535.' });
  assert.equal(bad(['h', '65536', '', '', '']).field, 'port');
  assert.equal(bad(['h', '63x', '', '', '']).field, 'port');
  assert.deepEqual(bad(['h', '6379', 'u', '', '']), { ok: false, field: 'password', message: 'A user name needs a password. Type the password, or clear the user name.' });
  assert.equal(bad(['bad host', '99999', 'u', '', '']).field, 'host', 'host is checked before port and password');
});

test('FID-13 a secret or a web address in the server field saves nothing', () => {
  assert.equal(redisSaveInput('user:pw@host', '6379', '', '', '').ok, false);
  assert.equal(redisSaveInput('redis://host', '6379', '', '', '').ok, false);
});

test('FID-13 the same host, port and user give the same entry to update', () => {
  const a = redisSaveInput('cache1', '6379', 'u', 'one', 'First').input, b = redisSaveInput('cache1', '6379', 'u', 'two', 'Second').input;
  assert.deepEqual([a.host, a.port, a.username], [b.host, b.port, b.username]);
});

test('FID-13 the password never appears in a result message or label', () => {
  const secret = 'S3cretPw!';
  for (const r of [redisSaveInput('h h', '6379', 'u', secret, ''), redisSaveInput('h', '0', 'u', secret, ''), redisSaveInput('h', '6379', '', secret, '')]) {
    const text = JSON.stringify(r.ok ? { label: r.input.label, address: r.address } : r);
    assert.equal(text.includes(secret), false);
  }
});

test('FID-13 the case card words pass the plain-words lint', () => {
  const ids = ['redisCardHeading', 'redisHost', 'redisHostHint', 'redisPort', 'redisPortHint', 'redisUser', 'redisUserHint', 'redisPassword', 'redisPasswordHint', 'redisName', 'redisNameHint', 'redisShowPassword', 'redisSave', 'redisSaving', 'redisHostBad', 'redisPortBad', 'redisNeedPassword', 'redisSaveFailed', 'redisUseThisPcOnly'];
  assert.deepEqual(lintScreenStrings(ids.map((id) => ({ id: 'sources.' + id, text: S[id] })), deck.terms), []);
});
