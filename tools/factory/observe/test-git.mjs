import test from 'node:test';
import assert from 'node:assert/strict';
import { readGit } from './git.mjs';
import { observed, unknown } from './lib.mjs';

const state = (item, stage = 'plan', branch = null) => JSON.stringify({ schema: 1, item, stage, links: { branch } });
function fixture(refs, calls = []) {
  return { git: async (args) => {
    calls.push(args);
    if (args[0] === 'rev-parse') return observed(`refs/heads/${args[4]}`, 'git');
    if (args[0] === 'merge-base') return refs[args[3]] ? observed('origin/develop', 'git') : unknown('command');
    const ref = args[0] === 'ls-tree' ? args[5] : args[2].split(':')[0];
    if (!(ref in refs)) return unknown('command');
    if (args[0] === 'ls-tree') return observed(Object.keys(refs[ref]).map((item) => `.forge/${item}/state.json\0`).join(''), 'git');
    const item = args[2].split(':')[1].split('/')[1];
    const value = refs[ref][item];
    return value === null ? unknown('command') : observed(value, 'git');
  } };
}

test('item-on-develop', async () => {
  const result = await readGit({ runner: fixture({ 'origin/develop': { alpha: state('alpha', 'plan', 'feature/alpha') } }) });
  assert.equal(result.snapshots[0].items.alpha.value.stage, 'plan');
  assert.deepEqual(result.links, [{ branch: 'feature/alpha', item: 'alpha', ref: 'origin/develop' }]);
});

test('item-only-on-pr-head', async () => {
  const result = await readGit({ heads: [{ ref: 'pr/1', branch: 'feature/beta' }], runner: fixture({ 'origin/develop': {}, 'pr/1': { beta: state('beta') } }) });
  assert.equal(result.snapshots[1].items.beta.value.item, 'beta');
  assert.equal(result.links[0].branch, 'feature/beta');
});

test('divergence-reported', async () => {
  const result = await readGit({ heads: ['pr/1', 'pr/2'], runner: fixture({ 'origin/develop': { alpha: state('alpha') }, 'pr/1': { alpha: state('alpha', 'review') }, 'pr/2': { alpha: state('alpha') } }) });
  assert.deepEqual(result.divergences, [{ item: 'alpha', develop: 'origin/develop', head: 'pr/1' }]);
  assert.equal(result.snapshots[1].items.alpha.value.stage, 'review');
  assert.equal(result.snapshots[2].items.alpha.value.stage, 'plan');
});

test('deleted-branch-unknown', async () => {
  const result = await readGit({ heads: ['gone', 'pr/2'], runner: fixture({ 'origin/develop': { alpha: state('alpha') }, 'pr/2': { beta: null, gamma: state('gamma') } }) });
  assert.equal(result.snapshots[1].error.unknown, true);
  assert.equal(result.snapshots[2].items.beta.unknown, true);
  assert.equal(result.snapshots[2].items.gamma.value.item, 'gamma');
  assert.equal(result.snapshots[0].items.alpha.value.item, 'alpha');
});

test('malformed-state-unknown', async () => {
  const result = await readGit({ runner: fixture({ 'origin/develop': { bad: '{', good: state('good') } }) });
  assert.equal(result.snapshots[0].items.bad.reason, 'malformed-state');
  assert.equal(result.snapshots[0].items.good.value.item, 'good');
});

test('no-checkout-performed', async () => {
  const calls = [];
  await readGit({ heads: ['pr/1'], runner: fixture({ 'origin/develop': { alpha: state('alpha') }, 'pr/1': { beta: state('beta') } }, calls) });
  assert.deepEqual(calls.map((args) => args[0]), ['ls-tree', 'show', 'ls-tree', 'show', 'merge-base', 'ls-tree', 'show', 'rev-parse']);
  assert.ok(calls.every((args) => args[0] === 'show' || args[0] === 'ls-tree' || args[0] === 'merge-base' || args[0] === 'rev-parse'));
});



test('develop-unreadable-comparison-unknown', async () => {
  const result = await readGit({ heads: [{ ref: 'pr/1', branch: 'feature/a' }], runner: fixture({ 'pr/1': { alpha: state('alpha') } }) });
  assert.equal(result.snapshots[1].items.alpha.reason, 'develop unreadable');
  assert.deepEqual(result.links, []);
  assert.deepEqual(result.divergences, []);
});

test('stale-head-unchanged-from-merge-base', async () => {
  const refs = { 'origin/develop': { alpha: state('alpha', 'review') }, 'pr/1': { alpha: state('alpha') }, ancestor: { alpha: state('alpha') } };
  const delegate = fixture(refs);
  const runner = { git: async (args) => args[0] === 'merge-base' ? observed('ancestor\n', 'git') : delegate.git(args) };
  const result = await readGit({ heads: [{ ref: 'pr/1', branch: 'feature/a' }], runner });
  assert.deepEqual(result.links, []);
  assert.deepEqual(result.divergences, []);
  assert.equal(result.snapshots[1].items.alpha.value.stage, 'plan');
});

test('merge-base-unreadable-comparison-unknown', async () => {
  const delegate = fixture({ 'origin/develop': {}, 'pr/1': { alpha: state('alpha') } });
  const result = await readGit({ heads: ['pr/1'], runner: { git: async (args) => args[0] === 'merge-base' ? unknown('command') : delegate.git(args) } });
  assert.equal(result.snapshots[1].items.alpha.reason, 'merge-base unreadable');
  assert.deepEqual(result.links, []);
});

test('invalid-ref-never-reaches-git', async () => {
  const calls = [];
  const result = await readGit({ heads: ['--output=x'], runner: fixture({ 'origin/develop': {} }, calls) });
  assert.equal(result.snapshots[1].error.reason, 'invalid ref');
  assert.ok(calls.every((args) => !args.some((arg) => arg.includes('--output=x'))));
});

test('sha-and-pull-refs-are-not-branch-links', async () => {
  const sha = 'a'.repeat(40);
  const result = await readGit({ heads: [sha, 'refs/pull/1/head'], runner: fixture({ 'origin/develop': {}, [sha]: { alpha: state('alpha') }, 'refs/pull/1/head': { beta: state('beta') } }) });
  assert.deepEqual(result.links, []);
});


test('shared-merge-base-is-read-once', async () => {
  const calls = [];
  const refs = { 'origin/develop': { alpha: state('alpha') }, 'pr/1': { alpha: state('alpha', 'review') }, 'pr/2': { alpha: state('alpha', 'plan') } };
  await readGit({ heads: ['pr/1', 'pr/2'], runner: fixture(refs, calls) });
  // Both heads share one merge-base: its states are listed once, not once per head.
  assert.equal(calls.filter((args) => args[0] === 'ls-tree' && args[5] === 'origin/develop').length, 2);
});

test('many-state-files-are-all-read', async () => {
  const items = Object.fromEntries(Array.from({ length: 30 }, (_, i) => [`item${i}`, state(`item${i}`)]));
  const result = await readGit({ runner: fixture({ 'origin/develop': items }) });
  assert.equal(Object.keys(result.snapshots[0].items).length, 30);
  assert.ok(Object.values(result.snapshots[0].items).every((entry) => entry.value.stage === 'plan'));
});
