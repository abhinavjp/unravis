// BL-1171. Self-test of check-blackbox-expectations.mjs: every rule is killed by a mutant world (no files, no network, no git).
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { evaluate, classOf, doorGaps, stageProblems, STAGES, DOORS } from './check-blackbox-expectations.mjs';

const ok = (extra = {}) => ({ state: 'yes', ...extra });
const stages = () => Object.fromEntries(STAGES.map((s) => [s, ok()]));
const cls = (over = {}) => ({ id: 'c1', match: { ids: ['group:a'] }, doors: ['mcp', 'cli'], notExpected: Object.fromEntries(DOORS.filter((d) => !['mcp', 'cli'].includes(d)).map((d) => [d, 'not part of this class here'])), stages: stages(), ...over });
const row = (over = {}) => ({ id: 'group:a', kind: 'group', implemented: true, enabledBy: 'x.y', persisted: 'host-sample', doors: { mcp: { state: 'yes' }, cli: { state: 'yes' } }, ...over });
const world = (o = {}) => ({ expect: { classes: [cls()] }, matrix: { rows: [row()] }, baseline: { doorGaps: [] }, backlogText: '- [ ] **BL-1** x', ...o });
const run = (o) => evaluate(world(o));

test('a complete world passes', () => assert.deepEqual(run().problems, []));

test('X1: a collection no class covers fails, named', () => {
  const r = run({ matrix: { rows: [row(), row({ id: 'group:new' })] } });
  assert.ok(r.problems.some((p) => p.startsWith('group:new: no class')), r.problems.join('\n'));
});

test('X2: a blank stage, a gap with no backlog id, a gap naming an absent item and a reasonless exception all fail', () => {
  const blank = stages(); delete blank.diagnosis;
  assert.ok(run({ expect: { classes: [cls({ stages: blank })] } }).problems.some((p) => /"diagnosis" is not answered/.test(p)));
  const noBl = { ...stages(), recovery: { state: 'gap' } };
  assert.ok(run({ expect: { classes: [cls({ stages: noBl })] } }).problems.some((p) => /needs "backlog"/.test(p)));
  const ghost = { ...stages(), recovery: { state: 'gap', backlog: 'BL-999' } };
  assert.ok(run({ expect: { classes: [cls({ stages: ghost })] } }).problems.some((p) => /not in docs\/BACKLOG\.md/.test(p)));
  const shortReason = { ...stages(), visualization: { state: 'not_applicable', reason: 'no' } };
  assert.ok(run({ expect: { classes: [cls({ stages: shortReason })] } }).problems.some((p) => /needs a reason/.test(p)));
  const real = { ...stages(), recovery: { state: 'gap', backlog: 'BL-1' } };
  assert.deepEqual(run({ expect: { classes: [cls({ stages: real })] } }).problems, []);
});

test('X2: a door that is neither expected nor excused with a reason fails', () => {
  const c = cls({ notExpected: {} });
  assert.ok(stageProblems(c, '').some((p) => /neither expected nor in notExpected/.test(p)));
});

test('X3: collection=yes needs an implemented row; configuration=yes needs a collector setting; storage=yes needs persistence', () => {
  assert.ok(run({ matrix: { rows: [row({ implemented: false })] } }).problems.some((p) => /not implemented/.test(p)));
  assert.ok(run({ matrix: { rows: [row({ enabledBy: null })] } }).problems.some((p) => /enabledBy/.test(p)));
  assert.ok(run({ matrix: { rows: [row({ persisted: null })] } }).problems.some((p) => /nothing persists/.test(p)));
});

test('X4: an expected door that does not read fails, named by collection and door', () => {
  const r = run({ matrix: { rows: [row({ doors: { mcp: { state: 'yes' }, cli: { state: 'no' } } })] } });
  assert.ok(r.problems.some((p) => p.startsWith('door gap group:a:cli')), r.problems.join('\n'));
});

test('X4: a withheld or not_applicable cell passes only with a reason of 12+ characters', () => {
  const withheld = (reason) => row({ doors: { mcp: { state: 'withheld', reason }, cli: { state: 'yes' } } });
  assert.deepEqual(run({ matrix: { rows: [withheld('scrubbed text is never served')] } }).problems, []);
  assert.ok(run({ matrix: { rows: [withheld('no')] } }).problems.some((p) => p.startsWith('door gap group:a:mcp')));
});

test('X4: a known gap in the baseline passes; a closed one is a note, never a failure; a new one still fails', () => {
  const r0 = row({ doors: { mcp: { state: 'no' }, cli: { state: 'yes' } } });
  assert.deepEqual(run({ matrix: { rows: [r0] }, baseline: { doorGaps: ['group:a:mcp'] } }).problems, []);
  const closed = run({ baseline: { doorGaps: ['group:a:mcp'] } });
  assert.deepEqual(closed.problems, []);
  assert.ok(closed.notes.some((n) => /closed/.test(n)));
  assert.ok(run({ matrix: { rows: [r0] }, baseline: { doorGaps: ['group:other:mcp'] } }).problems.length > 0);
  assert.ok(run({ matrix: { rows: [r0] }, baseline: null }).notes.some((n) => /no docs\/blackbox\/expectations-baseline\.json/.test(n)));
});

test('classOf matches by id and by kind', () => {
  const classes = [cls({ match: { kinds: ['sqlkind'] } }), cls({ id: 'c2' })];
  assert.equal(classOf({ id: 'sqlkind:x', kind: 'sqlkind' }, classes).id, 'c1');
  assert.equal(classOf({ id: 'group:a', kind: 'group' }, classes).id, 'c2');
  assert.equal(classOf({ id: 'group:zzz', kind: 'group' }, classes), null);
  assert.deepEqual(doorGaps(row(), cls()), []);
});

test('the real files hold together', () => {
  const read = (p) => readFileSync(new URL(`../../${p}`, import.meta.url), 'utf8');
  const matrix = JSON.parse(read('docs/blackbox/collection-matrix.json'));
  const expect = JSON.parse(read('docs/blackbox/collection-expectations.json'));
  let baseline = null; try { baseline = JSON.parse(read('docs/blackbox/expectations-baseline.json')); } catch { /* not armed */ }
  const res = evaluate({ expect, matrix, baseline, backlogText: read('docs/BACKLOG.md') });
  assert.deepEqual(res.problems, []);
});

test('review: a baseline that grew against the base fails; an empty matrix, a missing expected collection and junk reasons fail', () => {
  const r0 = row({ doors: { mcp: { state: 'no' }, cli: { state: 'yes' } } });
  const grown = run({ matrix: { rows: [r0] }, baseline: { doorGaps: ['group:a:mcp'] }, baseBaseline: { doorGaps: [] } });
  assert.ok(grown.problems.some((p) => /baseline grew/.test(p)), grown.problems.join('\n'));
  assert.deepEqual(run({ matrix: { rows: [r0] }, baseline: { doorGaps: ['group:a:mcp'] }, baseBaseline: { doorGaps: ['group:a:mcp'] } }).problems, []);
  assert.ok(run({ matrix: { rows: [] } }).problems.some((p) => /no rows/.test(p)));
  assert.ok(run({ matrix: {} }).problems.some((p) => /no rows/.test(p)));
  assert.ok(run({ expect: { classes: [cls({ match: { ids: ['group:a', 'group:gone'] } })] } }).problems.some((p) => /group:gone/.test(p)));
  const junk = { ...stages(), visualization: { state: 'not_applicable', reason: '............' } };
  assert.ok(run({ expect: { classes: [cls({ stages: junk })] } }).problems.some((p) => /needs a reason/.test(p)));
  const obj = { ...stages(), visualization: { state: 'withheld', reason: {} } };
  assert.ok(run({ expect: { classes: [cls({ stages: obj })] } }).problems.some((p) => /needs a reason/.test(p)));
  const gap = { ...stages(), recovery: { state: 'gap', backlog: 'BL-1' } };
  assert.ok(run({ expect: { classes: [cls({ stages: gap })] }, backlogText: '' }).problems.some((p) => /could not be read/.test(p)));
});
