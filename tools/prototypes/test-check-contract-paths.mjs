import test from 'node:test';
import assert from 'node:assert/strict';
import { prototypePath, checkContract, checkScreens } from './check-contract-paths.mjs';

const ok = { exists: () => true, tracked: () => true };
test('prototypePath reads a backticked or a bare path', () => {
  assert.equal(prototypePath('# C\n\nPrototype file: `web/prototype/a.html`  \nx'), 'web/prototype/a.html');
  assert.equal(prototypePath('Prototype file: web/prototype/b.html (standalone)'), 'web/prototype/b.html');
  assert.equal(prototypePath('no line here'), null);
});
test('a contract without the line, with a Desktop or scratch path, a missing or an untracked file is a problem', () => {
  assert.equal(checkContract('a', 'x', ok)[0].problem, 'has no "Prototype file:" line');
  assert.match(checkContract('a', 'Prototype file: D:/Scratch/x/p.html', ok)[0].problem, /outside the repository/);
  assert.match(checkContract('a', 'Prototype file: `p.html`', { exists: () => false, tracked: () => true })[0].problem, /does not exist/);
  assert.match(checkContract('a', 'Prototype file: `p.html`', { exists: () => true, tracked: () => false })[0].problem, /not tracked/);
  assert.deepEqual(checkContract('a', 'Prototype file: `p.html`', ok), []);
});
test('an approved screen whose prototype is missing, absolute, home-relative or untracked is a problem', () => {
  const run = (prototype, io) => checkScreens([{ slug: 's', prototype }], io);
  assert.match(run('web/p.html', { exists: () => false, tracked: () => true })[0].problem, /is missing/);
  assert.match(run('/tmp/p.html', ok)[0].problem, /outside the repository/);
  assert.match(run('C:\\x\\p.html', ok)[0].problem, /outside the repository/);
  assert.match(run('~/p.html', ok)[0].problem, /outside the repository/);
  assert.match(run('web/p.html', { exists: () => true, tracked: () => false })[0].problem, /not tracked/);
  assert.equal(run('web/p.html', { exists: () => true, tracked: () => false })[0].slug, 's');
  assert.deepEqual(run('web/p.html', ok), []);
});
