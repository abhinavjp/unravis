// Offline tests for tools/release/promote-state.mjs (BL-1302): what GitHub's answers mean for a promotion that stopped.
// Run: node --test tools/release/test-promote-state.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { closePromotion, masterContains, promoteState, RELEASE_LOCK_BRANCH } from './promote-state.mjs';

const G = 'a'.repeat(40); const HEAD = 'b'.repeat(40);
const NOW = Date.parse('2026-12-23T18:00:00Z');
const lock = (over = {}) => ({ content: Buffer.from(JSON.stringify({ state: 'held', holdMerges: true, heartbeat: '2026-12-23T17:59:00Z', lease_minutes: 30, ...over })).toString('base64') });
const NOT_FOUND = { code: 1, out: '{"message":"Not Found","status":"404"}', err: 'gh: Not Found (HTTP 404)' };

/** GitHub as rc.100 left it: branch and pull request open, the first build red, the second green. `over` replaces one answer. */
function github(over = {}) {
  const a = {
    compare: { status: 'diverged' }, tags: [], lock: NOT_FOUND, branch: [{ ref: 'refs/heads/promote/aaaaaaa', object: { sha: HEAD } }],
    pulls: [{ number: 5, state: 'open', merged_at: null, head: { sha: HEAD } }], pull: { mergeable: true },
    runs: { workflow_runs: [{ id: 9, head_sha: HEAD, status: 'completed' }] }, jobs: { jobs: [{ name: 'build', conclusion: 'success' }, { name: 'other', conclusion: 'failure' }] }, ...over,
  };
  const calls = [];
  const gh = (args) => {
    assert.deepEqual(args.slice(0, 3), ['api', '--method', 'GET'], 'read only');
    const route = args[3]; calls.push(route);
    const key = route.includes('/compare/') ? 'compare' : route.includes('matching-refs/tags/') ? 'tags' : route.includes('lock.json') ? 'lock'
      : route.includes('matching-refs/heads/') ? 'branch' : route.includes('/pulls?') ? 'pulls' : /\/pulls\/\d+$/u.test(route) ? 'pull' : route.includes('/jobs') ? 'jobs' : 'runs';
    const v = a[key];
    return typeof v?.code === 'number' ? v : { code: 0, out: JSON.stringify(v), err: '' };
  };
  return { gh, calls };
}
const ask = (over) => promoteState({ sha: G, repo: 'o/r', tag: 'v0.1.0-rc.100' }, { gh: github(over).gh, now: () => NOW });

test('each state of a stopped promotion gets its one verdict', () => {
  const cases = [
    ['green on a second build (rc.100)', {}, 'rearm'],
    ['cut off after the merge', { compare: { status: 'ahead' }, tags: [{ ref: 'refs/tags/v0.1.0-rc.100' }] }, 'merged'],
    ['master is exactly the commit', { compare: { status: 'identical' } }, 'merged'],
    ['stopped before the branch', { branch: [], pulls: [] }, 'rearm'],
    ['merged and its branch deleted, master not caught up', { branch: [], pulls: [{ number: 5, state: 'closed', merged_at: '2026-12-23T17:59:00Z', head: { sha: HEAD } }] }, 'wait'],
    ['closed and its branch deleted', { branch: [], pulls: [{ number: 5, state: 'closed', merged_at: null, head: { sha: HEAD } }] }, 'person'],
    ['stopped before the pull request', { pulls: [] }, 'rearm'],
    ['no build yet', { runs: { workflow_runs: [] } }, 'rearm'],
    ['build still running', { runs: { workflow_runs: [{ id: 9, head_sha: HEAD, status: 'in_progress' }] } }, 'wait'],
    ['a push GitHub has not shown yet', { pulls: [{ number: 5, state: 'open', merged_at: null, head: { sha: G } }] }, 'wait'],
    ['merged, master not caught up', { pulls: [{ number: 5, state: 'closed', merged_at: '2026-12-23T17:59:00Z', head: { sha: HEAD } }] }, 'wait'],
    ['release lock held', { lock: lock() }, 'wait'],
    ['release lock without a readable sign of life', { lock: lock({ heartbeat: 'x' }) }, 'wait'],
    ['build really red', { jobs: { jobs: [{ name: 'build', conclusion: 'failure' }] } }, 'red'],
    ['build timed out', { jobs: { jobs: [{ name: 'build', conclusion: 'timed_out' }] } }, 'red'],
    ['conflict with master', { pull: { mergeable: false } }, 'red'],
    ['someone closed the pull request', { pulls: [{ number: 5, state: 'closed', merged_at: null, head: { sha: HEAD } }] }, 'person'],
    ['the tag exists without the merge', { tags: [{ ref: 'refs/tags/v0.1.0-rc.100' }] }, 'person'],
  ];
  for (const [name, over, verdict] of cases) assert.equal(ask(over).verdict, verdict, name);
});

test('names that only start the same, expired and free locks do not count', () => {
  assert.equal(ask({ tags: [{ ref: 'refs/tags/v0.1.0-rc.1001' }] }).verdict, 'rearm');
  assert.equal(ask({ branch: [{ ref: 'refs/heads/promote/aaaaaaab', object: { sha: G } }], pulls: [] }).reason, 'there is no promote/aaaaaaa branch, so nothing was started');
  assert.equal(ask({ lock: lock({ heartbeat: '2026-12-23T17:00:00Z' }) }).verdict, 'rearm', 'the next run takes over a lock past its lease');
  assert.equal(ask({ lock: lock({ state: 'free' }) }).verdict, 'rearm');
  assert.equal(ask({ lock: lock({ holdMerges: false }) }).verdict, 'rearm');
});

test('the newest pull request and the newest run decide', () => {
  const old = { number: 4, state: 'closed', merged_at: null, head: { sha: HEAD } };
  assert.equal(ask({ pulls: [old, { number: 5, state: 'open', merged_at: null, head: { sha: HEAD } }] }).verdict, 'rearm');
  assert.equal(ask({ runs: { workflow_runs: [{ id: 9, head_sha: HEAD, status: 'completed' }, { id: 10, head_sha: HEAD, status: 'queued' }] } }).verdict, 'wait');
});

test('anything GitHub did not clearly say is unreadable, never a go', () => {
  const down = { code: 1, out: '', err: 'gh: Bad Gateway (HTTP 502)' };
  for (const key of ['compare', 'tags', 'lock', 'branch', 'pulls', 'pull', 'runs', 'jobs']) {
    assert.equal(ask({ [key]: down }).verdict, 'unreadable', `${key} down`);
    assert.equal(ask({ [key]: { code: 0, out: '<html>', err: '' } }).verdict, 'unreadable', `${key} not JSON`);
  }
  for (const key of ['compare', 'tags', 'branch', 'pulls', 'pull', 'runs', 'jobs']) assert.equal(ask({ [key]: NOT_FOUND }).verdict, 'unreadable', `${key} 404`);
  assert.equal(ask({ compare: {} }).verdict, 'unreadable');
  assert.equal(ask({ jobs: { jobs: [] } }).verdict, 'unreadable', 'a run without a build job');
  assert.equal(masterContains({ sha: G, repo: 'o/r' }, github({ compare: down }).gh), null);
});

test('contract: the lock branch is the one ReleaseLib.ps1 writes', () => {
  const lib = fs.readFileSync(new URL('./ReleaseLib.ps1', import.meta.url), 'utf8');
  assert.equal(/\$script:ReleaseLockBranch = '([^']+)'/u.exec(lib)[1], RELEASE_LOCK_BRANCH);
});

test('closing a replaced promotion touches only the open promote/<sha7> pull request of an unmerged commit', () => {
  const run = (answers) => {
    const calls = [];
    const gh = (args) => {
      calls.push(args.join(' '));
      if (args[2] === 'PATCH') return answers.patch ?? { code: 0, out: '{}' };
      return { code: 0, out: JSON.stringify(args[3].includes('/compare/') ? answers.compare ?? { status: 'diverged' } : answers.pulls) };
    };
    return { result: closePromotion({ sha: G, repo: 'o/r' }, { gh }), patched: calls.filter((c) => c.includes('PATCH')) };
  };
  const ours = { number: 5, head: { ref: 'promote/aaaaaaa' } };
  const one = run({ pulls: [ours, { number: 6, head: { ref: 'promote/bbbbbbb' } }] });
  assert.deepEqual(one.result, { closed: [5] });
  assert.deepEqual(one.patched, ['api --method PATCH repos/o/r/pulls/5 -f state=closed']);
  assert.deepEqual(run({ pulls: [] }).result, { closed: [] });
  const merged = run({ compare: { status: 'ahead' }, pulls: [ours] });
  assert.ok(merged.result.error);
  assert.equal(merged.patched.length, 0);
  assert.match(run({ pulls: [ours], patch: { code: 1, out: '' } }).result.error, /could not be closed/u);
});
