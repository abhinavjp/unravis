const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { passwordWords } = loadTypeScript('src/lib/blackboxDbChangeWords.ts');
const { connectionDraft, chooseConnection, editConnection, validateConnection } = loadTypeScript('src/lib/blackboxStatusConnection.ts');
const { FORM: T } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');

const read = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8');
const pc = (extra = {}) => ({ available: true, scanned: true, installed: true, running: true, listed: true, settings: { name: 'web-a', targets: [] }, ...extra });
const row = { id: 'm1', name: 'Local', values: { address: 'mongodb://localhost:27017', user: 'reader', tls: 'system', authDb: '', savedPassword: true } };

test('Mongo with a saved password says it is kept, as Redis does', () => {
  assert.equal(passwordWords('mongo', false, { savedPassword: true }).hint, T.keptPassword);
  assert.equal(passwordWords('redis', false, { savedPassword: true }).hint, T.keptPassword);
  assert.notEqual(passwordWords('mongo', false, { savedPassword: true }).hint, T.retypePassword);
});

test('typed over, the saved password is not used and the hint says so', () => {
  assert.equal(passwordWords('mongo', false, { fresh: true, savedPassword: false }).hint, T.notUsed);
});

test('picking a saved Mongo connection with a stored password needs no typed password', () => {
  const d = chooseConnection('mongo', connectionDraft(pc()), row);
  assert.equal(d.pick, 'm1'); assert.equal(d.savedPassword, true); assert.equal(d.password, '');
  assert.equal(validateConnection('mongo', d, 'full', false), null);
});

test('editing the address, user, login database or TLS of a picked connection drops the saved password', () => {
  const d = chooseConnection('mongo', connectionDraft(pc()), row);
  for (const [key, value] of [['address', 'mongodb://localhost:27018'], ['user', 'other'], ['authDb', 'ops'], ['tls', 'insecure']]) {
    const e = editConnection('mongo', d, key, value);
    assert.equal(e.pick, ''); assert.equal(e.savedPassword, false); assert.equal(e.fresh, true);
  }
});

test('re-opening the form with the recorder login saved starts as "Saved password kept"', () => {
  const d = connectionDraft(pc({ mongoHasCredential: true }), 'mongo');
  assert.equal(d.savedPassword, true); assert.equal(d.pick, '');
  assert.equal(validateConnection('mongo', d, 'full', false), null);
  assert.equal(connectionDraft(pc({ mongoHasCredential: true }), 'sql').savedPassword, false);
  assert.equal(connectionDraft(pc({ mongoHasCredential: true })).savedPassword, false);
  assert.equal(connectionDraft(pc(), 'mongo').savedPassword, false);
});

test('editing a re-opened form drops the recorder login, so the password must be typed again', () => {
  const d = connectionDraft(pc({ mongoHasCredential: true }), 'mongo');
  for (const [key, value] of [['address', 'mongodb://localhost:27018'], ['user', 'other'], ['authDb', 'ops'], ['tls', 'insecure']]) {
    const e = editConnection('mongo', d, key, value);
    assert.equal(e.savedPassword, false); assert.equal(e.fresh, true);
  }
  const typed = editConnection('mongo', d, 'user', 'other');
  assert.ok(validateConnection('mongo', typed, 'full', false), 'a user with no password is asked for the password');
});

test('the saved password is never held in the draft, and the form shows a placeholder for it', () => {
  const svelte = read('src', 'components', 'BlackboxStatusDbChange.svelte');
  assert.match(svelte, /id="m-pw"[^>]*placeholder=\{draft\.savedPassword \? T\.keepPassword : ''\}/);
  const d = chooseConnection('mongo', connectionDraft(pc()), row);
  assert.equal(JSON.stringify(d).includes('secret'), false);
  assert.equal(d.password, '');
});

test('the connection code sends the id, not a password, for a picked saved connection', () => {
  const src = read('src', 'lib', 'blackboxStatusConnection.ts');
  assert.match(src, /savedConnectionId: f\.pick/);
  assert.match(src, /mongoCredential\(mongoSavedBody\(f\.pick, f\.tls, accept\)\)/);
  assert.match(src, /if \(mongoKept\(f\)\) return checkSaved\(kind\)/);
});
