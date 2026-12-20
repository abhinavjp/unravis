import assert from 'node:assert/strict';
import test from 'node:test';
import { buildTrace, createTracer, mentionsId, NOT_RECORDED } from './trace.mjs';

const empty = (items) => ({ items, commits: [], prs: [], rounds: [], forge: [], closed: { schema: 1, items: {} }, reservations: [], branches: [], prototypes: [], runs: [], jobs: [], releaseOf: {}, unreadable: [] });
const item = (id, mark = ' ', text = '[Must] thing') => ({ id, mark, text, line: 1, section: 'S', priority: 'Must' });

test('ids do not match longer ids', () => {
  assert.ok(mentionsId('claude/bl-12-fix', 'BL-12'));
  assert.ok(!mentionsId('BL-123', 'BL-12'));
  assert.ok(!mentionsId('BL-12.1', 'BL-12'));
});

test('an item with no records says not recorded everywhere', () => {
  const t = buildTrace('BL-12', empty([item('BL-12')]));
  for (const k of ['stage', 'execution', 'owner', 'next', 'pipelineVersion']) assert.equal(t[k], NOT_RECORDED, k);
  assert.equal(t.waitingSince, null);
  assert.ok(t.ladder.every((s) => s.status === NOT_RECORDED));
  assert.equal(buildTrace('BL-99', empty([])), null);
});

test('ticked without a release is not a verified release; with one it is', () => {
  const r = empty([item('BL-12', 'x')]);
  assert.equal(buildTrace('BL-12', r).stage, 'verified, release not recorded');
  r.prs = [{ number: 3, title: 'BL-12: x', headRefName: 'a', state: 'MERGED', mergedAt: '2026-01-01T00:00:00Z', mergeCommit: { oid: 'abc' } }];
  r.releaseOf = { abc: { tag: 'v1', at: '2026-01-02' } };
  assert.equal(buildTrace('BL-12', r).stage, 'verified release');
});

test('skips carry their justification; an open round blocking the item needs you', () => {
  const r = empty([item('BL-12', ' ', 'depends on BL-11')]);
  r.forge = [{ schema: 1, item: 'bl-12-x', stage: 'plan', stages: { prototype: { status: 'skipped', gates: [] }, clarify: { status: 'not-needed', gates: [] } }, blockers: [], decisions: [], history: [{ stage: 'prototype', detail: 'no UI' }] }];
  r.rounds = [{ round: 'r1', title: 'Pick', createdAt: 1000, answered: false, blocks: [{ ref: 'BL-12', reason: 'why' }] }];
  const t = buildTrace('BL-12', r);
  assert.equal(t.ladder[1].justification, 'no UI');
  assert.equal(t.ladder[2].justification, NOT_RECORDED);
  assert.deepEqual([t.execution, t.needsYou, t.stage, t.waitingSince], ['blocked', ['r1'], 'plan', 1000]);
  assert.deepEqual(t.dependencies.map((d) => d.ref), ['BL-11', 'r1']);
});

test('sources that cannot be read are named', async () => {
  const ctx = { git: async (a) => { if (a[0] === 'show' && a[1].endsWith('BACKLOG.md')) return '- [ ] **BL-12** [Must] thing\n'; throw new Error('no'); }, gh: async () => { throw new Error('no'); }, roundsDir: '/none', runtimeDir: '/none', closedFile: '/none', ciStore: '/none', factoryDir: '/none', repo: 'x/y' };
  const t = await createTracer(ctx).item('BL-12');
  assert.ok(t.unreadable.includes('pull requests (gh)') && t.unreadable.includes('Home Stretch runs'));
});
