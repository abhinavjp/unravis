import { test } from 'node:test';
import assert from 'node:assert/strict';
import { coverDeviations, differing, summarizeDeviations } from './gate/deviations.mjs';

const gate = { deviations: [
  { id: 'DEV-X', approved: false, note: 'one listed difference', kinds: ['visible text lines'], scope: (state) => state.screenId === 'row', pattern: /More about/ }
] };
const state = { screenId: 'row' };

test('differing finds the entries the lists do not share, however a line shifts the rest', () => {
  assert.deepEqual(differing(['a', 'b'], ['a', 'c']), ['"b"', '"c"']);
  assert.deepEqual(differing(['a'], ['a', 'More about']), ['"More about"']);
  assert.deepEqual(differing(['a', 'b'], ['b', 'a']), ['#moved#', '#moved#']);
  assert.deepEqual(differing(['x', 'a', 'b'], ['y', 'z', 'a', 'b']), ['"x"', '"y"', '"z"']);
});

test('a listed difference becomes a DEVIATION and is counted; anything else stays a FAIL', () => {
  const diffs = [
    { kind: 'visible text lines', proto: ['a'], built: ['a', 'More about this recorder'], severity: 'FAIL' },
    { kind: 'visible text lines', proto: ['a'], built: ['a', 'Something else'], severity: 'FAIL' },
    { kind: 'controls in order', proto: ['a'], built: ['a', 'More about'], severity: 'FAIL' }
  ];
  assert.deepEqual(coverDeviations(gate, state, diffs), ['DEV-X']);
  assert.deepEqual(diffs.map((diff) => diff.severity), ['DEVIATION', 'FAIL', 'FAIL']);
  assert.deepEqual(summarizeDeviations(gate, [{ deviations: ['DEV-X'] }, {}]), [{ id: 'DEV-X', note: 'one listed difference', approved: false, states: 1 }]);
});

test('the scope keeps a deviation from covering another screen, and a reordering is never covered', () => {
  const other = [{ kind: 'visible text lines', proto: ['a'], built: ['More about'], severity: 'FAIL' }];
  assert.deepEqual(coverDeviations(gate, { screenId: 'status' }, other), []);
  const reordered = [{ kind: 'visible text lines', proto: ['More about', 'a'], built: ['a', 'More about'], severity: 'FAIL' }];
  assert.deepEqual(coverDeviations(gate, state, reordered), []);
});

test('a control the built app names differently is asked for by its real name, and the deviation is recorded', async () => {
  const { aliasStep } = await import('./gate/deviations.mjs');
  const aliased = { deviations: [
    { id: 'DEV-A', alias: [{ when: (fixture) => fixture.who === 'other', from: /^Redis (.*)$/, to: (match) => 'Redis changed ' + match[1] }] },
    { id: 'DEV-B', limit: true, applies: () => true }
  ] };
  const step = { role: 'button', name: 'Redis Not set up', action: 'click' };
  assert.deepEqual(aliasStep(aliased, { who: 'other' }, step), { step: { ...step, name: 'Redis changed Not set up' }, ids: ['DEV-A'] });
  assert.equal(aliasStep(aliased, { who: 'pc' }, step), undefined);
});

test('a "not exercised" entry never covers a difference', () => {
  const limited = { deviations: [{ id: 'LIM-X', limit: true, approved: false, note: 'cannot run', applies: () => true }] };
  const diffs = [{ kind: 'visible text lines', proto: ['a'], built: ['b'], severity: 'FAIL' }];
  assert.deepEqual(coverDeviations(limited, {}, diffs), []);
  assert.equal(diffs[0].severity, 'FAIL');
});

test('a knock-on deviation (after) covers box sizes only in a state where its parent already applies', () => {
  const g = { deviations: [
    { id: 'DEV-P', approved: false, note: 'wording', kinds: ['visible text lines'], pattern: /Longer wording/ },
    { id: 'DEV-K', approved: false, note: 'knock-on sizes', after: ['DEV-P'], kinds: ['element styles'], pattern: /^"[^"]+ size: \d+x\d+"$/ }
  ] };
  const sizes = () => ({ kind: 'element styles (1)', proto: ['p size: 10x10'], built: ['p size: 10x20'], severity: 'FAIL' });
  const withParent = [{ kind: 'visible text lines', proto: ['a'], built: ['a', 'Longer wording'], severity: 'FAIL' }, sizes()];
  assert.deepEqual(coverDeviations(g, {}, withParent).sort(), ['DEV-K', 'DEV-P']);
  assert.deepEqual(withParent.map((diff) => diff.severity), ['DEVIATION', 'DEVIATION']);
  const alone = [sizes()];
  assert.deepEqual(coverDeviations(g, {}, alone), []);
  assert.equal(alone[0].severity, 'FAIL');
  const colour = [{ kind: 'visible text lines', proto: ['a'], built: ['a', 'Longer wording'], severity: 'FAIL' }, { kind: 'element styles (1)', proto: ['p color: red'], built: ['p color: blue'], severity: 'FAIL' }];
  coverDeviations(g, {}, colour);
  assert.equal(colour[1].severity, 'FAIL');
});
