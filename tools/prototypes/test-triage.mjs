// The triage must never lower the number of looks by hiding a difference: every injected defect has to land in `look`, whatever the rest of the
// run looks like, and the same defect on many states has to cost one look. Defects are injected into the report a gate run writes.
import test from 'node:test';
import assert from 'node:assert/strict';
import { classify, triageReport } from './gate/triage.mjs';

let n = 0;
const state = (over = {}) => ({ id: 's' + n, screenId: 'overview', viewport: '1440', theme: 'dark', status: 'PASS', diffs: [{ severity: 'INFO' }], deviations: [],
  picture: { checked: true, changed: 0, changedBox: null, sizeDiffers: false }, pairHash: 'p' + n++, ...over });
const run = (states, previous = null) => triageReport({ states }, previous);

const defects = {
  'a failed state': { status: 'FAIL' },
  'a missing button (structural difference)': { diffs: [{ severity: 'FAIL', kind: 'missing', text: 'Copy a Redis note' }] },
  'a changed word': { diffs: [{ severity: 'WARN', kind: 'text' }] },
  'a picture changed past its limit (the gate says FAIL)': { status: 'FAIL', picture: { checked: true, changed: 5, changedBox: [10, 10, 80, 16], sizeDiffers: false } },
  'a picture of another size': { picture: { checked: true, changed: 0, changedBox: null, sizeDiffers: true } },
  'a deviation is in play': { deviations: ['DEV-1'] },
  'the picture was never compared': { picture: { checked: false, reason: 'deviation' } }
};

for (const [name, over] of Object.entries(defects)) {
  test(`injected defect is looked at: ${name}`, () => {
    assert.equal(classify(state(over)), 'look');
    const sum = run([...Array.from({ length: 30 }, () => state()), state(over)]);
    assert.equal(sum.clean, 30);
    assert.equal(sum.look, 1);
    assert.equal(sum.needsLook, 1);
  });
}

test('a defect is looked at even when its pair looks like an old one but is not byte-identical', () => {
  const old = state(); const changed = state({ pairHash: 'new', status: 'FAIL', picture: { checked: true, changed: 3, changedBox: [0, 0, 32, 16], sizeDiffers: false } });
  assert.equal(run([changed], { states: [old] }).needsLook, 1);
});

test('a byte-identical pair of the last attested run costs nothing, a clean one costs nothing', () => {
  const old = state({ picture: { checked: true, changed: 4, changedBox: [0, 0, 8, 8] }, deviations: ['DEV-2'] });
  const sum = run([{ ...old, id: 'again' }, state()], { states: [old] });
  assert.deepEqual([sum.carry, sum.clean, sum.needsLook], [1, 1, 0]);
});

test('the same defect on many screens of one shape is one look; another screen or another defect is another look', () => {
  const same = (screenId) => state({ screenId, diffs: [{ severity: 'FAIL', kind: 'missing', text: 'x' }] });
  const states = [...Array.from({ length: 20 }, () => same('overview')), same('redis'), state({ status: 'FAIL' })];
  const sum = run(states);
  assert.deepEqual([sum.pairs, sum.look, sum.needsLook], [22, 22, 3]);
});

test('a state the test cannot reach is listed, never called fine and never counted as a look', () => {
  const sum = run([state({ deviations: ['LIM-2'] }), state()]);
  assert.deepEqual([sum.unchecked, sum.clean, sum.needsLook], [1, 1, 0]);
});

test('states with one pairHash count once', () => {
  const a = state(); const sum = run([a, { ...a, id: 'dup', theme: 'light' }]);
  assert.deepEqual([sum.states, sum.pairs], [2, 1]);
});
