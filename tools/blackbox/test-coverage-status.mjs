import test from 'node:test';
import assert from 'node:assert/strict';
import { status } from './coverage-status.mjs';

const row = (id, implemented = true) => ({ id, implemented, title: id });

test('counts implemented, released, verified, blocked, missing and open stages', () => {
  const s = status({
    matrix: { rows: [row('a'), row('b'), row('c'), row('p', false)] },
    released: { rows: [row('a'), row('b')] },
    live: { verified: [{ id: 'a' }, { id: 'gone' }], blocked: [{ id: 'b', reason: 'needs SQL Server' }, { id: 'a', reason: 'old' }] },
    expectations: { classes: [{ id: 'k', stages: { collection: { state: 'yes' }, recovery: { state: 'gap', backlog: 'BL-1' } } }] },
  });
  assert.equal(s.implemented, 3);
  assert.equal(s.released, 2);
  assert.deepEqual(s.unreleased, ['c']);
  assert.equal(s.verified, 1);
  assert.equal(s.notVerified, 2);
  assert.deepEqual(s.blocked.map((b) => b.id), ['b']);
  assert.deepEqual(s.missing.map((m) => m.id), ['p']);
  assert.deepEqual(s.stageGaps, [{ class: 'k', stage: 'recovery', backlog: 'BL-1' }]);
});

test('no rc tag means released is unknown, not zero', () => {
  assert.equal(status({ matrix: { rows: [row('a')] }, released: null, live: {}, expectations: { classes: [] } }).released, null);
});

test('container evidence is counted apart and never as verified', () => {
  const s = status({
    matrix: { rows: [row('a'), row('b'), row('c')] },
    released: null,
    live: { verified: [{ id: 'a' }], container: [{ id: 'a' }, { id: 'b' }] },
    expectations: { classes: [] },
  });
  assert.equal(s.verified, 1);
  assert.equal(s.containerOnly, 1);
  assert.equal(s.noEvidence, 1);
});

test('charts count the same rows: not_applicable is left out, and seen needs its own evidence', () => {
  const chart = (id, state) => ({ ...row(id), doors: { chart: { state } } });
  const rows = [chart('a', 'yes'), chart('b', 'yes'), chart('c', 'no'), chart('d', 'not_applicable')];
  const s = status({
    matrix: { rows },
    released: { rows: [chart('a', 'yes'), chart('b', 'no')] },
    live: { verified: [{ id: 'b' }], charts: [{ id: 'a' }, { id: 'c' }] },
    expectations: { classes: [] },
  });
  assert.deepEqual(s.charts, { applicable: 3, built: 2, released: 1, seenOnRealRecording: 1, noChart: [{ id: 'c', state: 'no' }] });
});
