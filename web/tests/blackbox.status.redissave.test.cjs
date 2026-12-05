const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { redisSaveInput } = loadTypeScript('src/lib/wizardRedisSave.ts');
const { SOURCES_TEXT: S } = loadTypeScript('src/lib/copy/wizardSourcesCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

test('BBST-8 the add-Redis case step saves host, port, user, password and name only when something was typed', () => {
  assert.equal(redisSaveInput('10.0.0.5:6380', '', '', ''), null);
  assert.deepEqual(redisSaveInput('10.0.0.5:6380', ' reader ', 'pw', ' Cache '), { label: 'Cache', host: '10.0.0.5', port: 6380, username: 'reader', password: 'pw', rememberPassword: true });
  assert.deepEqual(redisSaveInput('cache1', '', '', 'x'), { label: 'x', host: 'cache1', port: 6379, username: '', password: '', rememberPassword: false });
  assert.equal(redisSaveInput('cache1', '', 'pw', '').label, 'cache1', 'no name: the host names it');
});

test('BBST-8 a bad address or a secret in the address saves nothing', () => {
  assert.equal(redisSaveInput('not a host', 'u', '', ''), null);
  assert.equal(redisSaveInput('user:pw@host', 'u', '', ''), null);
});

test('BBST-8 the new add-Redis words pass the plain-words lint', () => {
  const ids = ['redisSaveIntro', 'redisUser', 'redisPassword', 'redisPasswordHint', 'redisName', 'redisSaved', 'redisSaveFailed'];
  assert.deepEqual(lintScreenStrings(ids.map((id) => ({ id: 'sources.' + id, text: S[id] })), deck.terms), []);
});
