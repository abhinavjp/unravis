const test = require('node:test');
const assert = require('node:assert/strict');
const { loadTypeScript } = require('./helpers/loadTs.cjs');
const { passwordWords } = loadTypeScript('src/lib/blackboxDbChangeWords.ts');
const { FORM: T } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');

for (const kind of ['redis', 'mongo']) {
  test(`FID-12 DEV-10 ${kind}: typing over a saved connection says the saved password is not used`, () => {
    const w = passwordWords(kind, true, { fresh: true, savedPassword: true });
    assert.equal(w.hint, T.notUsed);
    assert.equal(w.label, 'Password (optional)');
  });
  test(`FID-12 DEV-10 ${kind}: a refused password that is not typed over still asks for the password`, () => {
    assert.equal(passwordWords(kind, true, {}).label, T.password);
    assert.equal(passwordWords(kind, true, {}).hint, kind === 'redis' ? T.redisRefused : T.mongoRefused);
  });
  test(`FID-12 DEV-10 ${kind}: a picked saved connection keeps its own hint`, () => {
    const w = passwordWords(kind, true, { pick: 'a', savedPassword: true });
    assert.equal(w.label, T.passwordOptional);
    assert.equal(w.hint, T.keptPassword); // FID-9: a saved Mongo password is used now, like Redis
  });
}
