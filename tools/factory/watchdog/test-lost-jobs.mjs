// Recovery of GitHub jobs that hung in the checkout (BL-1652), with a fake GitHub and a merge entry in the real packet runner. The job lists
// have the shape GitHub gave for the run that stopped pull request 1611.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { lostJobs, recoverLostJobs, stoppedAtCheckout } from './lost-jobs.mjs';
import { readJson } from './lib/jobs.mjs';
import { advancePackets } from './lib/packets.mjs';
import { PENDING, STOP, buildPacket } from './merge-when-green.mjs';
import { startLostJobs } from './watchdog.mjs';

const HEAD = 'a'.repeat(40);
const T0 = Date.parse('2026-01-05T10:00:00Z');
const MINUTE = 60_000;
const steps = (...list) => list.map(([name, conclusion]) => ({ name, conclusion }));
const done = (id, name, conclusion, list = []) => ({ id, name, status: 'completed', conclusion, steps: list });
const hung = (over = {}) => ({ ...done(11, 'go-tests (1/4)', 'cancelled', steps(['Set up job', 'success'], ['Check out the code', 'cancelled'], ['Set up Go', 'skipped'],
  ['Go - tests of the affected packages', 'skipped'], ['Post Check out the code', 'success'], ['Complete job', 'success'])), ...over });
const lint = done(12, 'lint', 'success');
const gate = done(13, 'fast-build', 'failure', steps(['Set up job', 'success'], ['Everything the fast gate runs passed', 'failure']));
const cover = done(14, 'go-cover', 'failure', steps(['Set up job', 'success'], ['Go - diff coverage (report only)', 'failure']));
const testFailed = done(15, 'go-tests (2/4)', 'failure', steps(['Set up job', 'success'], ['Check out the code', 'success'], ['Go - tests of the affected packages', 'failure']));
const testTimedOut = done(16, 'go-tests (3/4)', 'cancelled', steps(['Set up job', 'success'], ['Check out the code', 'success'], ['Go - tests of the affected packages', 'cancelled']));

test('only a job that ran nothing of ours counts as stopped in the checkout', () => {
  assert.equal(stoppedAtCheckout(hung()), true);
  for (const job of [gate, cover, testFailed, testTimedOut, hung({ conclusion: 'failure' }), hung({ steps: [] }),
    hung({ steps: steps(['Set up job', 'success'], ['Our own step', 'success'], ['Check out the code', 'cancelled']) })]) assert.equal(stoppedAtCheckout(job), false, job.name);
});

test('one real failure, a run somebody cancelled or an unfinished job means nothing is started again', () => {
  const yes = () => true;
  assert.deepEqual(lostJobs([hung(), lint, gate, cover], yes).map((job) => job.id), [11]);
  assert.deepEqual(lostJobs([hung(), lint, gate, cover, testFailed], yes), []);
  assert.deepEqual(lostJobs([hung(), gate, testTimedOut], yes), []);
  assert.deepEqual(lostJobs([hung(), gate], () => false), [], 'cancelled by a person, not by the time limit');
  assert.deepEqual(lostJobs([hung(), gate, { ...lint, status: 'in_progress', conclusion: null }], yes), []);
  assert.deepEqual(lostJobs([lint, gate], yes), []);
  assert.deepEqual(lostJobs([hung(), { ...gate, conclusion: 'cancelled' }], yes), [], 'a person cancelled what was left');
});

async function stopped(t, text = `fast-build ended failure on ${HEAD.slice(0, 9)}`) {
  const state = fs.mkdtempSync(path.join(os.tmpdir(), 'lost-jobs-'));
  t.after(() => fs.rmSync(state, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 }));
  const packetsDir = path.join(state, 'packets');
  const packet = buildPacket({ pr: 7, head: HEAD, reviewedBy: 'reviewer', review: 'approve', cwd: state });
  fs.writeFileSync(path.join(state, 'merge-when-green.mjs'), '');
  const dir = path.join(packetsDir, packet.id);
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, 'packet.json'), JSON.stringify(packet));
  const pass = (now, code = STOP) => advancePackets({ packetsDir, jobsDir: path.join(state, 'jobs'), now, act: true, starts: new Map(),
    poll: () => ({ code, output: text }), launch: () => assert.fail('no merge may start here') });
  for (let i = 0; i < 4; i++) await pass(T0 + i * 10 * MINUTE);
  const green = () => readJson(path.join(dir, 'progress.json')).steps.green;
  assert.equal(green().status, 'escalated');
  return { packetsDir, dir, green, pass, now: T0 + 40 * MINUTE };
}

function github(over = {}) {
  const g = { attempt: 1, status: 'completed', startedAt: T0 - 20 * MINUTE, jobs: [hung(), lint, gate, cover], head: HEAD, open: true, note: 'The job has exceeded the maximum execution time of 8m0s',
    checks: 1, refuse: false, posts: [], ...over };
  g.gh = (args) => {
    const url = args.at(-1);
    const ok = (body) => ({ code: 0, stdout: JSON.stringify(body), stderr: '' });
    if (args.includes('POST')) {
      g.posts.push(url);
      if (g.refuse) return { code: 1, stdout: '', stderr: 'HTTP 403: Resource not accessible' };
      Object.assign(g, { attempt: g.attempt + 1, status: 'in_progress', startedAt: T0 + 41 * MINUTE, checks: 0 });
      return ok({});
    }
    if (url.includes('/annotations')) return ok([{ message: g.note }, { message: 'The operation was canceled.' }]);
    if (url.includes('/check-runs?')) return ok({ check_runs: Array.from({ length: g.checks }, () => ({ name: 'fast-build', app: { id: 15368 }, head_sha: HEAD, details_url: 'https://github.com/x/y/actions/runs/900/job/13' })) });
    if (url.includes('/pulls/')) return ok({ state: g.open ? 'open' : 'closed', head: { sha: g.head } });
    if (url.includes('/attempts/1/jobs')) return ok({ total_count: g.jobs.length, jobs: g.jobs });
    if (url.includes('/actions/runs?')) return ok({ workflow_runs: [{ id: 900, path: '.github/workflows/fast-gate.yml' }, { id: 901, path: '.github/workflows/release-scope.yml' }] });
    if (url.endsWith('/actions/runs/900')) return ok({ id: 900, run_attempt: g.attempt, status: g.status, run_started_at: new Date(g.startedAt).toISOString() });
    return assert.fail(`unexpected call ${url}`);
  };
  return g;
}

test('a job lost in the checkout is started again once, and the merge entry waits for the new result', async (t) => {
  const e = await stopped(t);
  const g = github();
  const [action] = await recoverLostJobs({ packetsDir: e.packetsDir, now: e.now, gh: g.gh });
  assert.match(action.result, /^started \(go-tests \(1\/4\), run 900\)$/u);
  assert.deepEqual(g.posts, ['repos/abhinavjp/unravis/actions/runs/900/rerun-failed-jobs']);
  assert.equal(e.green().status, 'pending');
  await e.pass(e.now + MINUTE, PENDING);
  assert.equal(e.green().status, 'waiting-event');
  // The second attempt is red as well: that is the answer, and it stays with a person.
  for (let i = 1; i < 5; i++) await e.pass(e.now + i * 10 * MINUTE);
  assert.equal(e.green().status, 'escalated');
  Object.assign(g, { status: 'completed', checks: 1 });
  assert.deepEqual(await recoverLostJobs({ packetsDir: e.packetsDir, now: e.now + 60 * MINUTE, gh: g.gh }), []);
  assert.equal(g.posts.length, 1);
  assert.equal(e.green().status, 'escalated');
});

test('the watchdog died between starting the run and re-arming the entry: the next pass only re-arms it', async (t) => {
  const e = await stopped(t);
  const g = github({ attempt: 2, status: 'in_progress', startedAt: T0 + 39 * MINUTE, checks: 0 });
  assert.equal((await recoverLostJobs({ packetsDir: e.packetsDir, now: e.now, gh: g.gh })).length, 1);
  assert.equal(g.posts.length, 0);
  assert.equal(e.green().status, 'pending');
});

test('nothing is started for a real failure, a cancelled run, a third attempt, a moved or closed pull request, or an owner stop', async (t) => {
  const e = await stopped(t);
  for (const [name, over] of [['a test failed', { jobs: [hung(), testFailed, gate] }], ['cancelled by a person', { note: 'The run was canceled by @someone.' }],
    ['third attempt', { attempt: 3 }], ['moved', { head: 'b'.repeat(40) }], ['closed', { open: false }], ['still running', { status: 'in_progress' }]]) {
    const g = github(over);
    assert.deepEqual(await recoverLostJobs({ packetsDir: e.packetsDir, now: e.now, gh: g.gh }), [], name);
    assert.equal(g.posts.length, 0, name);
    assert.equal(e.green().status, 'escalated', name);
  }
  fs.writeFileSync(path.join(e.dir, 'stop'), '');
  assert.deepEqual(await recoverLostJobs({ packetsDir: e.packetsDir, now: e.now, gh: () => assert.fail('GitHub was asked') }), []);
});

test('an entry that stopped for another reason is left alone', async (t) => {
  const e = await stopped(t, '#7 conflicts with develop');
  assert.deepEqual(await recoverLostJobs({ packetsDir: e.packetsDir, now: e.now, gh: () => assert.fail('GitHub was asked') }), []);
});

test('GitHub refuses or does not answer: it is reported and the entry stays stopped', async (t) => {
  const e = await stopped(t);
  for (const gh of [github({ refuse: true }).gh, () => ({ code: 1, stdout: '', stderr: 'HTTP 503' })]) {
    const [action] = await recoverLostJobs({ packetsDir: e.packetsDir, now: e.now, gh });
    assert.match(action.result, /^failed: /u);
    assert.equal(e.green().status, 'escalated');
  }
});

test('the watchdog runs it from the factory copy: a missing copy is nothing to do, a broken or hanging one is reported', (t) => {
  const state = fs.mkdtempSync(path.join(os.tmpdir(), 'lost-jobs-run-'));
  t.after(() => fs.rmSync(state, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 }));
  assert.deepEqual(startLostJobs(state, path.join(state, 'no-copy')), []);
  assert.deepEqual(startLostJobs(state, fileURLToPath(new URL('../../..', import.meta.url))), []);
  const copy = path.join(state, 'copy');
  const script = path.join(copy, 'tools', 'factory', 'watchdog', 'lost-jobs.mjs');
  fs.mkdirSync(path.dirname(script), { recursive: true });
  fs.writeFileSync(script, 'process.exit(1);');
  assert.throws(() => startLostJobs(state, copy), /lost jobs check failed/u);
  fs.writeFileSync(script, 'setInterval(() => {}, 1000);');
  assert.throws(() => startLostJobs(state, copy, 300), /lost jobs check failed/u);
});
