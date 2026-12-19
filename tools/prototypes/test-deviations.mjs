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

// HOTFIX-TRUST (BL-1208): DEV-26 / DEV-26b / LIM-4 of the blackbox-status gate cover the hidden Trust box on another computer and nothing else.
test('blackbox-status DEV-26 covers the Trust box on another computer only, and its knock-on sizes only with it', async () => {
  const { deviations } = await import('./gates/blackbox-status/deviations.mjs');
  const real = { deviations };
  const screenId = 'sql-server-form-use-a-saved-connection-server-name-authentic-644f15';
  const other = { screenId, path: [{ name: 'SQL Server No access The login x', action: 'click' }, { name: 'More settings', action: 'click' }] };
  const here = { screenId, path: [{ name: 'SQL Server Off Optional.', action: 'click' }, { name: 'More settings', action: 'click' }] };
  const box = { role: 'checkbox', name: 'Trust server certificate (this PC only)', disabled: false, expanded: null, checked: false, selected: null };
  const make = (extra = []) => [
    { kind: 'controls in order', proto: ['a', box], built: ['a'], severity: 'FAIL' },
    { kind: 'visible text lines', proto: ['a', 'Trust server certificate (this PC only)'], built: ['a'], severity: 'FAIL' },
    { kind: 'element styles (1)', proto: ['div.more-in[0] size: 614x270'], built: ['div.more-in[0] size: 614x190'], severity: 'FAIL' },
    ...extra
  ];
  const covered = make();
  assert.deepEqual(coverDeviations(real, other, covered).sort(), ['DEV-26', 'DEV-26b']);
  assert.ok(covered.every((d) => d.severity === 'DEVIATION'));
  // On this PC the box is drawn on both sides, so a missing box is a FAIL.
  const onPc = make();
  assert.deepEqual(coverDeviations(real, here, onPc), []);
  assert.ok(onPc.every((d) => d.severity === 'FAIL'));
  // Another checkbox, or a different text line, is never explained by it.
  const unrelated = make([
    { kind: 'controls in order', proto: ['a'], built: ['a', { ...box, name: 'Save this connection' }], severity: 'FAIL' },
    { kind: 'visible text lines', proto: ['a'], built: ['a', 'Something else'], severity: 'FAIL' },
    { kind: 'element styles (1)', proto: ['div#res[0] size: 938x50'], built: ['div#res[0] size: 938x70'], severity: 'FAIL' }
  ]);
  coverDeviations(real, other, unrelated);
  assert.deepEqual(unrelated.map((d) => d.severity), ['DEVIATION', 'DEVIATION', 'DEVIATION', 'FAIL', 'FAIL', 'FAIL']);
  // The knock-on sizes alone (no Trust box difference in the state) stay a FAIL.
  const alone = [{ kind: 'element styles (1)', proto: ['div.more-in[0] size: 614x270'], built: ['div.more-in[0] size: 614x190'], severity: 'FAIL' }];
  assert.deepEqual(coverDeviations(real, other, alone), []);
  // Approved by the owner on 18 Dec 2026 18:08 UTC (cmsg_01VVUHoHEyyvssnDwyqE3iAcCxP1dDpFvULn12GZ7boy72), limited to these three entries; the note cites that message.
  for (const id of ['DEV-26', 'DEV-26b', 'LIM-4']) {
    const entry = deviations.find((d) => d.id === id);
    assert.equal(entry.approved, true, id);
    assert.ok(entry.note.includes('cmsg_01VVUHoHEyyvssnDwyqE3iAcCxP1dDpFvULn12GZ7boy72'), id);
  }
  assert.match(deviations.find((d) => d.id === 'DEV-26').note, /Claude.s design/);
  // The limit applies only to the path through the "No access" card that ends on the Trust step.
  const lim = deviations.find((d) => d.id === 'LIM-4');
  const trust = { action: 'click', name: 'Trust server certificate (this PC only)' };
  assert.equal(lim.applies({}, [{ name: 'SQL Server No access The login x', action: 'click' }, { name: 'More settings', action: 'click' }, trust]), true);
  assert.equal(lim.applies({}, [{ name: 'SQL Server Off Optional.', action: 'click' }, { name: 'More settings', action: 'click' }, trust]), false);
  assert.equal(lim.applies({}, [{ name: 'SQL Server No access The login x', action: 'click' }, { name: 'More settings', action: 'click' }]), false);
});
