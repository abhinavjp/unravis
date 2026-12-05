const test = require('node:test');
const assert = require('node:assert/strict');
const { loadTypeScript } = require('./helpers/loadTs.cjs');
const stub = { button: () => ({}), adminButton: {}, wholeButton: () => ({}) };
const { guideWords } = loadTypeScript('src/lib/blackboxStatusGuide.ts', { './blackboxDetail': stub, './blackboxAreas': {} });
const { GUIDE } = loadTypeScript('src/lib/copy/blackboxGuideCopy.ts');
const card = { id: 'sql' };
const script = (older) => ['-- SQL Server 2019 ' + older + ' older: use VIEW SERVER STATE', 'GRANT VIEW SERVER PERFORMANCE STATE TO [x];'].join('\n');

for (const older of ['or', 'and']) {
  for (const version of ['2022', '2019']) {
    test(`FID-12 DEV-9 the comment line is gone ("2019 ${older} older", ${version})`, () => {
      const w = guideWords('sql', 'perm', { step: 1, version }, { sqlGrantScript: script(older) });
      assert.doesNotMatch(w.script, /2019 (or|and) older/);
      assert.match(w.script, version === '2019' ? /VIEW SERVER STATE/ : /VIEW SERVER PERFORMANCE STATE/);
    });
  }
}
test('FID-12 DEV-9 the SQL login line shows under the script on both steps', () => {
  for (const step of [1, 2]) assert.equal(guideWords('sql', 'perm', { step, version: '2022' }, { sqlGrantScript: script('or') }).small, GUIDE.sqlOtherLogin);
  assert.equal(GUIDE.sqlOtherLogin, 'If the recorder signs in with a SQL login, give these same rights to that login instead.');
});
test('FID-12 DEV-9 no script, no login line', () => {
  assert.equal(guideWords('sql', 'perm', { step: 1, version: '2022' }, {}).small, undefined);
  assert.equal(guideWords('redis', 'auth', { step: 1, version: '2022' }, {}).small, undefined);
});
