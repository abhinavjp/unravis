import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { writeClosed } from '../lib/derived-done.mjs';
import { observe } from './index.mjs';

const readers = {
  github: async () => ({ value: { pulls: [{ state: 'open', head: { sha: 'abc', ref: 'feature' } }] } }),
  git: async ({ heads }) => ({ heads }),
  hub: async (hub) => ({ name: hub.name }),
  usage: async () => ({ value: 42 }),
  sessions: () => ({ value: 'sessions' }),
};
const hubs = { local: { name: 'local' } };

test('all-readers-composed', async () => {
  const result = await observe({ readers, hubs });
  assert.deepEqual(result.git.heads, [{ ref: 'abc', branch: 'feature' }]);
  assert.equal(result.hub.local.name, 'local');
  assert.equal(result.usage.value, 42);
  assert.equal(result.sessions.value, 'sessions');
  assert.equal(result.github.value.pulls.length, 1);
});

test('budget-60s-respected', async () => {
  const start = Date.now();
  // Both readers never answer, so each one ends on the budget whether the budget is already spent when it starts (git starts after
  // github's cut-off) or runs out while it waits: a git reader that answers at once could finish inside the last millisecond.
  const never = () => new Promise(() => {});
  const result = await observe({ readers: { ...readers, github: never, git: never }, hubs, budgetMs: 40 });
  assert.ok(Date.now() - start < 1000);
  assert.equal(result.github.reason, 'budget');
  assert.equal(result.git.reason, 'budget');
});

test('one-reader-down-others-ok', async () => {
  const result = await observe({ readers: { ...readers, usage: () => { throw new Error('down'); } }, hubs });
  assert.equal(result.usage.unknown, true);
  assert.equal(result.github.value.pulls.length, 1);
  assert.equal(result.hub.local.name, 'local');
});

test('no-writes-performed', async () => {
  const calls = [];
  const runner = { git: async (args) => { calls.push(args); return { value: '' }; }, gh: async (args) => { calls.push(args); return { value: args[1].includes('workflows') ? '{"workflows":[]}' : '[]' }; } };
  await observe({ runner, hubs: {}, readers: { usage: readers.usage, sessions: readers.sessions } });
  assert.ok(calls.length > 0);
  assert.ok(calls.every((args) => ['api', 'ls-tree', 'show', 'merge-base', 'rev-parse'].includes(args[0])));
});

test('one-hub-slow-does-not-hide-the-other', async () => {
  const hubReader = (hub) => (hub.name === 'remote' ? new Promise(() => {}) : Promise.resolve({ name: hub.name }));
  const result = await observe({ readers: { ...readers, hub: hubReader }, hubs: { local: { name: 'local' }, remote: { name: 'remote' } }, budgetMs: 300 });
  assert.equal(result.hub.local.name, 'local');
  assert.equal(result.hub.remote.unknown, true);
});

test('github-down-marks-pr-heads-unknown', async () => {
  const down = { ...readers, github: async () => ({ unknown: true, reason: 'gh-missing' }) };
  const result = await observe({ readers: down, hubs });
  assert.deepEqual(result.git.heads, []);
  assert.equal(result.git.headsUnknown.unknown, true);
  assert.equal(result.git.headsUnknown.reason, 'github unreadable');
  const ok = await observe({ readers, hubs });
  assert.equal(ok.git.headsUnknown, undefined);
});

test('observe supplements the global list using only unfinished develop items', async () => {
  const listed = { number: 1, state: 'open', head: { ref: 'listed', sha: 'abc' } };
  const historical = { number: 2, state: 'closed', merged_at: '2026-01-01', head: { ref: 'topic' } };
  const truncated = { pulls: true, heads: {} };
  const calls = [];
  const state = (links, stage = 'implement') => ({ value: { links, stage } });
  const result = await observe({
    readers: {
      ...readers,
      github: ({ closedHorizonDays }) => {
        assert.equal(closedHorizonDays, 7);
        return { value: { pulls: [listed], truncated, lookups: { numbers: { 1: true } } } };
      },
      git: ({ heads }) => {
        assert.deepEqual(heads, [{ ref: 'abc', branch: 'listed' }]);
        calls.push('git');
        return { snapshots: [
          { ref: 'origin/develop', items: {
            linked: state({ pr: 1 }), byBranch: state({ branch: 'topic' }), done: state({ pr: 3 }, 'done'),
          } },
          { ref: 'abc', items: { headOnly: state({ pr: 4 }) } },
        ] };
      },
    },
    runner: { gh: async ([, endpoint]) => {
      calls.push(endpoint);
      return { value: JSON.stringify([historical]) };
    } },
    lookupCachePath: null,
    hubs,
  });
  assert.deepEqual(calls, ['git', 'repos/{owner}/{repo}/pulls?state=all&head={owner}:topic&per_page=10']);
  assert.deepEqual(result.github.value.pulls, [listed, historical]);
  assert.deepEqual(result.github.value.lookups, { branches: { topic: { complete: true, numbers: [2] } }, numbers: { 1: true }, unknown: [] });
  assert.deepEqual(result.github.value.truncated, truncated);
});

test('observe skips overlaid items and replaces a listed pull with its exact read', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'observe-closed-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const closedPath = path.join(dir, 'closed.json');
  const at = '2026-12-16T12:00:00Z';
  const listed = { number: 42, state: 'open', head: { ref: 'listed', sha: 'a'.repeat(40) } };
  const listedBranch = { number: 43, state: 'open', head: { ref: 'topic', sha: 'b'.repeat(40) } };
  const merged = { ...listed, state: 'closed', merged_at: at, merge_commit_sha: 'c'.repeat(40) };
  writeClosed(closedPath, { schema: 1, items: { finished: { pr: 41, mergeSha: merged.merge_commit_sha,
    mergedAt: at, verifiedAt: at } } });
  const calls = [];
  const result = await observe({
    closedPath, lookupCachePath: null, hubs,
    readers: {
      ...readers,
      github: () => ({ value: { pulls: [listed, listedBranch], truncated: { pulls: true } } }),
      git: () => ({ snapshots: [{ ref: 'origin/develop', items: {
        finished: { value: { item: 'finished', stage: 'implement', links: { pr: 41 } } },
        listed: { value: { item: 'listed', stage: 'implement', links: { pr: 42 } } },
        topic: { value: { item: 'topic', stage: 'implement', links: { branch: 'topic' } } },
      } }] }),
    },
    runner: { gh: async ([, endpoint]) => {
      calls.push(endpoint);
      return { value: JSON.stringify(endpoint.endsWith('/42') ? merged : [listedBranch]) };
    } },
  });
  assert.deepEqual(calls, ['repos/{owner}/{repo}/pulls/42', 'repos/{owner}/{repo}/pulls?state=all&head={owner}:topic&per_page=10']);
  assert.deepEqual(result.github.value.lookups, { numbers: { 42: true },
    branches: { topic: { complete: true, numbers: [43] } }, unknown: [] });
  assert.deepEqual(result.github.value.pulls, [merged, listedBranch]);
});
