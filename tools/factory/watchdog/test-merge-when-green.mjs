// merge-when-green.mjs with a fake GitHub (nothing is merged anywhere), then its packet in the real packet runner with the poll result and
// the job launch faked, then the queued copy of the script run by the runner's real poll (no GitHub call).
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { readJson } from './lib/jobs.mjs';
import { advancePackets, runPoll, settleStep, validatePacket } from './lib/packets.mjs';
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
        head: { sha: state.head, ref: state.ref ?? 'claude/some-work', repo: { full_name: state.repo } }, base: { ref: state.base } };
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
  ['made by the unattended worker', { ref: 'claude/bl-11-factory' }, STOP],
  ['made by the unattended worker, other letter case', { ref: 'claude/BL-11-Factory' }, STOP],
  ['conflict', { mergeable: false }, STOP],
  ['conflict, so GitHub started no check', { mergeable: false, runs: [] }, STOP],
  ['more reviews than one page', { reviews: Array.from({ length: 100 }, () => ({ user: { login: 'x' }, state: 'COMMENTED' })) }, STOP],
  ['connection reset on Windows', { apiErrors: ['read tcp 10.0.0.1:1->1.1.1.1:443: wsarecv: An existing connection was forcibly closed by the remote host.'] }, PENDING],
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

test('register: a packet that will not go on is not reported as registered', async (t) => {
  const state = sandbox(t);
  const again = () => register({ ...mine, state, gh: github().gh, print() {} });
  assert.equal(await again(), READY);
  const dir = path.join(state, 'packets', fs.readdirSync(path.join(state, 'packets'))[0]);
  const progress = path.join(dir, 'progress.json');
  fs.writeFileSync(progress, JSON.stringify({ steps: { green: { status: 'polling' } } }));
  assert.equal(await again(), READY);
  fs.writeFileSync(progress, JSON.stringify({ steps: { green: { status: 'escalated', reason: 'red' } } }));
  assert.equal(await again(), STOP);
  fs.rmSync(progress);
  fs.writeFileSync(path.join(dir, 'stop'), '');
  assert.equal(await again(), STOP);
  fs.rmSync(path.join(dir, 'stop'));
  fs.rmSync(path.join(dir, 'packet.json'));
  assert.equal(await again(), STOP);
});

test('the queued copy runs by itself, also through a link: it never exits 0 without having looked', async (t) => {
  const state = sandbox(t);
  await register({ ...mine, state, gh: github().gh, print() {} });
  const link = path.join(sandbox(t), 'link');
  fs.symlinkSync(state, link, 'junction');
  const name = fs.readdirSync(path.join(state, 'merge-when-green'))[0];
  for (const root of [state, link]) {
    const out = runPoll(['node', 'merge-when-green.mjs', 'check', '--pr', '7', '--head', 'not-a-sha'], path.join(root, 'merge-when-green', name));
    assert.equal(out.code, STOP, root);
    assert.match(out.output, /^usage:/u, root);
  }
});

test('runner: waits while pending, then starts the merge once when green', async (t) => {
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
  await assert.rejects(async () => settleStep(path.join(state, 'packets'), id, 'merge', 'retry', 'x'), 'a merge step is not re-armed without the owner');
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

test('runner: a newer reviewed commit replaces the older registration, unless its merge was ever started', async (t) => {
  const state = sandbox(t);
  const packets = path.join(state, 'packets');
  const add = async (pr, head) => {
    await register({ ...mine, pr, head, state, gh: github({ head, runs: [] }).gh, print() {} });
    return path.join(packets, `merge-pr-${pr}-${head.slice(0, 9)}`);
  };
  const age = (dir, minutes) => { const at = new Date(Date.now() - minutes * 60_000); fs.utimesSync(path.join(dir, 'packet.json'), at, at); };
  const [old, started, otherPr] = [await add(7, HEAD), await add(8, HEAD), await add(9, HEAD)];
  for (const dir of [old, started, otherPr]) age(dir, 60);
  const step = (over) => ({ status: 'pending', attempts: 0, runs: 0, externalWaits: 0, jobId: null, nextAttemptAt: 0, reason: null, evidence: null, ...over });
  const stuck = (dir, merge) => fs.writeFileSync(path.join(dir, 'progress.json'), JSON.stringify({ schema: 1, id: path.basename(dir), history: [],
    steps: { green: step({ status: 'escalated', reason: 'moved' }), merge: step(merge) } }));
  stuck(old, {});
  stuck(started, { status: 'escalated', runs: 1, reason: 'gave up' });
  const pass = () => advancePackets({ packetsDir: packets, jobsDir: path.join(state, 'jobs'), now: Date.now(), act: true, starts: new Map(),
    poll: () => ({ code: PENDING, output: 'x' }), launch: () => assert.fail('nothing starts') });
  assert.ok((await pass()).rows.some((r) => r.subject.id === path.basename(old)), 'alone, it waits for a person');
  const newer = await add(7, OTHER);
  await add(8, OTHER);
  fs.writeFileSync(path.join(newer, 'stop'), '');
  assert.ok((await pass()).rows.some((r) => r.subject.id === path.basename(old)), 'a stopped registration replaces nothing');
  fs.rmSync(path.join(newer, 'stop'));
  const record = fs.readFileSync(path.join(old, 'progress.json'));
  fs.writeFileSync(path.join(old, 'progress.json'), '{');
  await pass();
  assert.notEqual(readJson(path.join(old, 'progress.json'))?.superseded?.step, 'green', 'an unreadable record may hide a started merge');
  fs.writeFileSync(path.join(old, 'progress.json'), record);
  const out = await pass();
  const ended = (dir) => readJson(path.join(dir, 'progress.json')).superseded?.reason;
  assert.match(ended(old), /^replaced by merge-pr-7-bbbbbbbbb:/u);
  assert.deepEqual([ended(newer), ended(started), ended(otherPr)], [undefined, undefined, undefined]);
  assert.deepEqual([...new Set(out.rows.map((r) => r.subject.id))], [path.basename(started)]);
  assert.match((await pass()).actions.find((a) => a.packet === path.basename(old)).result, /^superseded \(replaced by/u);
  age(old, -60);
  await pass();
  assert.equal(ended(newer), undefined, 'a replaced packet with a later file time replaces nothing');
  assert.equal(await register({ ...mine, state, gh: github().gh, print() {} }), STOP, 'a replaced packet is not reported as registered');
});
