// merge-when-green.mjs with a fake GitHub (nothing is merged anywhere), then the real packet runner with a stub gh on PATH.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { readJson } from './lib/jobs.mjs';
import { advancePackets, settleStep, validatePacket } from './lib/packets.mjs';
import { BASE, PENDING, READY, REPO, STOP, check, main, merge, register } from './merge-when-green.mjs';

const HEAD = 'a'.repeat(40);
const OTHER = 'b'.repeat(40);
const run = (over = {}) => ({ name: 'fast-build', app: { id: 15368 }, head_sha: HEAD, status: 'completed', conclusion: 'success', ...over });

// state.onMerge: 'ok', 'lost' (merged, but the answer was a 503), 'down' (503, not merged), 'refuse'
function github(over = {}) {
  const state = { merged: false, open: true, head: HEAD, base: BASE, repo: REPO, draft: false, mergeable: true, runs: [run()], reviews: [], onMerge: ['ok'], apiErrors: [], calls: [], ...over };
  state.apiErrors = [...state.apiErrors];
  state.onMerge = [...state.onMerge];
  state.gh = (args) => {
    state.calls.push(args);
    if (args[0] === 'pr') {
      const how = state.onMerge.length > 1 ? state.onMerge.shift() : state.onMerge[0];
      if (how === 'ok' || how === 'lost') state.merged = true;
      return how === 'ok' ? { code: 0, stdout: '', stderr: '' } : { code: 1, stdout: '', stderr: how === 'refuse' ? 'the base branch policy prohibits the merge' : 'HTTP 503: Service Unavailable' };
    }
    const error = state.apiErrors.shift();
    if (error) return { code: 1, stdout: '', stderr: error };
    const url = args.at(-1);
    const body = url.includes('/reviews') ? state.reviews : url.includes('/check-runs') ? { check_runs: state.runs }
      : { merged: state.merged, state: state.open && !state.merged ? 'open' : 'closed', draft: state.draft, mergeable: state.mergeable, merge_commit_sha: 'c'.repeat(40),
        head: { sha: state.head, repo: { full_name: state.repo } }, base: { ref: state.base } };
    return { code: 0, stdout: JSON.stringify(body), stderr: '' };
  };
  state.merges = () => state.calls.filter((c) => c[0] === 'pr');
  return state;
}
const quiet = { print() {}, sleep: async () => {} };
const args = (g) => ({ pr: 7, head: HEAD, gh: g.gh, ...quiet });

const cases = [
  ['green', {}, READY],
  ['required check missing', { runs: [] }, PENDING],
  ['required check running', { runs: [run({ status: 'in_progress', conclusion: null })] }, PENDING],
  ['same name from another app does not count', { runs: [run({ app: { id: 1 } })] }, PENDING],
  ['local/fast-build does not count', { runs: [run({ name: 'local/fast-build' })] }, PENDING],
  ['green on another commit does not count', { runs: [run({ head_sha: OTHER })] }, PENDING],
  ['red', { runs: [run({ conclusion: 'failure' })] }, STOP],
  ['cancelled is not green', { runs: [run({ conclusion: 'cancelled' })] }, STOP],
  ['skipped is not green', { runs: [run({ conclusion: 'skipped' })] }, STOP],
  ['one green and one red run', { runs: [run(), run({ conclusion: 'failure' })] }, STOP],
  ['a commit after the review', { head: OTHER }, STOP],
  ['closed', { open: false }, STOP],
  ['draft', { draft: true }, STOP],
  ['targets master', { base: 'master' }, STOP],
  ['from a fork', { repo: 'someone/unravis' }, STOP],
  ['conflict', { mergeable: false }, STOP],
  ['mergeable not known yet', { mergeable: null }, PENDING],
  ['changes requested', { reviews: [{ user: { login: 'x' }, state: 'CHANGES_REQUESTED' }] }, STOP],
  ['changes requested, then a comment', { reviews: [{ user: { login: 'x' }, state: 'CHANGES_REQUESTED' }, { user: { login: 'x' }, state: 'COMMENTED' }] }, STOP],
  ['changes requested, then approved', { reviews: [{ user: { login: 'x' }, state: 'CHANGES_REQUESTED' }, { user: { login: 'x' }, state: 'APPROVED' }] }, READY],
  ['GitHub 503', { apiErrors: ['gh: HTTP 503'] }, PENDING],
  ['not signed in', { apiErrors: ['gh: HTTP 401: Bad credentials'] }, STOP],
  ['merged at the reviewed commit', { merged: true }, READY],
  ['merged at another commit', { merged: true, head: OTHER }, STOP],
];
for (const [name, over, code] of cases) test(`check: ${name}`, () => {
  const g = github(over);
  assert.equal(check(args(g)), code);
  assert.equal(g.merges().length, 0, 'check never merges');
});

test('merge: one pinned merge commit, never admin or auto', async () => {
  const g = github();
  assert.equal(await merge(args(g)), READY);
  assert.deepEqual(g.merges(), [['pr', 'merge', '7', '--repo', REPO, '--merge', '--match-head-commit', HEAD]]);
});
test('merge: refuses everything check stops on, without sending a merge', async () => {
  for (const [name, over, code] of cases.filter((c) => c[2] === STOP)) {
    const g = github(over);
    assert.equal(await merge(args(g)), code, name);
    assert.equal(g.merges().length, 0, name);
  }
});
test('merge: 503 before it landed is tried again', async () => {
  const g = github({ onMerge: ['down', 'ok'] });
  assert.equal(await merge(args(g)), READY);
  assert.equal(g.merges().length, 2);
});
test('merge: landed but the answer was lost: seen as merged, not sent twice', async () => {
  const g = github({ onMerge: ['lost'] });
  assert.equal(await merge(args(g)), READY);
  assert.equal(g.merges().length, 1);
});
test('merge: a commit that arrives between tries stops it', async () => {
  const g = github({ onMerge: ['down'] });
  assert.equal(await merge({ ...args(g), sleep: async () => { g.head = OTHER; } }), STOP);
  assert.equal(g.merges().length, 1);
});
test('merge: gives up after a bounded number of tries', async () => {
  const g = github({ onMerge: ['refuse'] });
  assert.equal(await merge({ ...args(g), delays: [1, 1] }), STOP);
  assert.equal(g.merges().length, 3);
});

test('main: needs a number and a full sha', async () => {
  const g = github();
  for (const bad of [['merge', '--pr', '7'], ['merge', '--pr', '7', '--head', 'abc123'], ['merge', '--pr', 'x', '--head', HEAD], ['force', '--pr', '7', '--head', HEAD]]) {
    assert.equal(await main(bad, { gh: g.gh, print() {} }), STOP);
  }
  assert.equal(g.calls.length, 0);
});

function sandbox(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'merge-green-'));
  t.after(async () => { await new Promise((r) => setTimeout(r, 500)); fs.rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 }); });
  return dir;
}
const mine = { pr: 7, head: HEAD, reviewedBy: 'reviewer', review: 'approve, no findings' };

test('register: needs review evidence, refuses a stopped PR, is written once, and queues its own copy', async (t) => {
  const state = sandbox(t);
  const packets = path.join(state, 'packets');
  assert.equal(await register({ ...mine, review: ' ', state, gh: github().gh, print() {} }), STOP);
  assert.equal(await register({ ...mine, state, gh: github({ head: OTHER }).gh, print() {} }), STOP);
  assert.equal(fs.existsSync(packets), false);
  const g = github({ runs: [] });
  assert.equal(await register({ ...mine, state, gh: g.gh, print() {} }), READY);
  assert.equal(await register({ ...mine, state, gh: g.gh, print() {} }), READY);
  const [id] = fs.readdirSync(packets);
  const packet = readJson(path.join(packets, id, 'packet.json'));
  assert.deepEqual(validatePacket(packet), []);
  assert.deepEqual(packet.mergeWhenGreen, mine);
  assert.equal(packet.steps[1].mutates, true, 'a merge that ended badly is never re-run by the factory');
  assert.equal(fs.readFileSync(path.join(packet.cwd, 'merge-when-green.mjs'), 'utf8'), fs.readFileSync(fileURLToPath(new URL('./merge-when-green.mjs', import.meta.url)), 'utf8'));
});

// The real runner and the real queued script; only gh is a stub. Pending, then green, then merged, with nothing but passes of the runner.
test('runner: waits while pending, merges when green, and is final', async (t) => {
  const state = sandbox(t);
  await register({ ...mine, state, gh: github({ runs: [] }).gh, print() {} });
  const id = fs.readdirSync(path.join(state, 'packets'))[0];
  const cwd = readJson(path.join(state, 'packets', id, 'packet.json')).cwd;
  let now = Date.now();
  let code = PENDING;
  const launched = [];
  const pass = () => advancePackets({ packetsDir: path.join(state, 'packets'), jobsDir: path.join(state, 'jobs'), now, act: true, starts: new Map(), delays: [0, 0, 0],
    poll: (command, dir) => { assert.equal(dir, cwd); assert.deepEqual(command, ['node', 'merge-when-green.mjs', 'check', '--pr', '7', '--head', HEAD]); return { code, output: 'x' }; },
    launch: (...a) => { launched.push(a); return 999999; } });
  await pass();
  now += 3 * 60_000; await pass();
  assert.equal(launched.length, 0, 'pending: no merge');
  code = READY; now += 3 * 60_000; await pass();
  assert.equal(launched.length, 1, 'green: the merge step started');
  await assert.rejects(settleStep(path.join(state, 'packets'), id, 'merge', 'retry', 'x'), 'a merge step is not re-armed without the owner');
});

test('runner: a red check escalates and never merges', async (t) => {
  const state = sandbox(t);
  await register({ ...mine, state, gh: github({ runs: [] }).gh, print() {} });
  const id = fs.readdirSync(path.join(state, 'packets'))[0];
  const launched = [];
  let now = Date.now();
  for (let i = 0; i < 5; i++, now += 60 * 60_000) await advancePackets({ packetsDir: path.join(state, 'packets'), jobsDir: path.join(state, 'jobs'), now, act: true, starts: new Map(),
    poll: () => ({ code: STOP, output: 'fast-build ended failure' }), launch: (...a) => { launched.push(a); return 1; } });
  const progress = readJson(path.join(state, 'packets', id, 'progress.json'));
  assert.equal(progress.steps.green.status, 'escalated');
  assert.match(progress.steps.green.reason, /fast-build ended failure/u);
  assert.equal(launched.length, 0);
});
