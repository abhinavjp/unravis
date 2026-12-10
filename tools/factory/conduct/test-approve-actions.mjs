import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { attest, resultPath } from '../attest/attest.mjs';
import { signResult } from '../attest/sign.mjs';
import { createStore } from '../dispatch/store.mjs';
import { runCommand } from '../lib/control.mjs';
import { actionKey } from './actions.mjs';
import { readApprovalBuilds } from './approve-actions.mjs';
import { conduct, conductForBoard } from './conduct.mjs';
import { plan } from './planner.mjs';

const root = fileURLToPath(new URL('../../../', import.meta.url));
const git = (...args) => {
  const result = spawnSync('git', args, { cwd: root, maxBuffer: 16 * 1024 * 1024 });
  assert.equal(result.status, 0, result.stderr.toString());
  return result.stdout;
};
const commit = git('rev-parse', 'HEAD').toString().trim();
const file = 'docs/prototypes/homestretch-covers/homestretch-covers-prototype.html';
const bytes = git('show', `${commit}:${file}`);
const hash = (bytes) => createHash('sha256').update(bytes).digest('hex');
const build = hash(bytes);
const id = 'a'.repeat(64);
const facts = { generatedAt: '2026-12-10T12:00:00.000Z',
  github: { pulls: [], truncated: { pulls: false } } };
const request = (context = {}, extra = {}) => ({ id, status: 'Working',
  context: { item: 'demo', gate: 'owner-approved', rev: commit, path: file, ...context }, ...extra });
const observe = (requests, run = runCommand) => readApprovalBuilds(requests, { root, run });
const approvals = (requests, builds = observe(requests)) =>
  plan({ ...facts, approvalBuilds: builds }, [], [], requests).filter((entry) => entry.requestTemplate?.kind === 'approve-prototype');

test('working request produces a stable action for the committed bytes', () => {
  const requests = [request()];
  const result = approvals(requests);
  assert.equal(result.length, 1);
  const action = result[0];
  assert.equal(action.kind, 'you');
  assert.equal(action.item, 'demo');
  assert.equal(action.key, actionKey('approve-prototype', id));
  assert.equal(action.id, hash(action.key));
  assert.deepEqual(action.requestTemplate, { kind: 'approve-prototype', requestId: id, commit, path: file, build });
  assert.match(action.why, /approve the prototype/u);
  assert.deepEqual(approvals(requests), result);
  assert.deepEqual(approvals([request({ build, sha256: build })])[0].requestTemplate, action.requestTemplate);
  const without = plan(facts, [], [], requests);
  const withApproval = plan({ ...facts, approvalBuilds: observe(requests) }, [], [], requests);
  assert.deepEqual(withApproval.filter((entry) => entry.requestTemplate?.kind !== 'approve-prototype'), without);
});

test('unknown, unsafe, stale and mismatched inputs fail closed', () => {
  for (const bad of [
    request({ rev: 'f'.repeat(commit.length) }),
    request({ rev: 'HEAD' }),
    request({ path: 'docs/other/a.html' }),
    request({ path: 'docs/prototypes/file.txt' }),
    request({ path: 'docs/prototypes/../other/a.html' }),
    request({ path: 'docs/prototypes/x/../../a.html' }),
    request({ path: 'docs/prototypes/x\\a.html' }),
    request({ path: 'docs/prototypes/missing.html' }),
    request({ build: 'f'.repeat(64) }),
    request({ sha256: 'f'.repeat(64) }),
    request({ commit: 'f'.repeat(commit.length) }),
    request({ gate: 'goldfish-review' }),
    request({}, { status: 'Queued' }),
    request({}, { status: 'Done' }),
    request({}, { id: 'short' }),
  ]) assert.deepEqual(approvals([bad]), [], JSON.stringify(bad));
  assert.deepEqual(approvals([request()], []), []);
  assert.deepEqual(approvals([request()], [{ requestId: id, commit, path: file, build: 'bad' }]), []);
  const proof = observe([request()]);
  assert.deepEqual(approvals([request()], [...proof, ...proof]), []);
  assert.deepEqual(approvals([request(), request({ path: 'docs/prototypes/other.html' })]), []);
});

test('Git errors, damaged bytes and non-regular files cannot produce a digest', () => {
  const requests = [request()];
  for (const replacement of [
    () => { throw new Error('unavailable'); },
    () => ({ status: 1, stdout: '' }),
    () => ({ status: 0, error: new Error('truncated'), stdout: '' }),
    () => ({ status: 0, stdout: 'different bytes' }),
  ]) {
    const run = (command, args, cwd) => args[0] === 'show' ? replacement() : runCommand(command, args, cwd);
    assert.deepEqual(observe(requests, run), []);
  }
  const symlink = (command, args, cwd) => {
    const result = runCommand(command, args, cwd);
    return args[0] === 'diff' && result.status === 0
      ? { ...result, stdout: result.stdout.replace('100644', '120000') } : result;
  };
  assert.deepEqual(observe(requests, symlink), []);
});

test('ordering and keys are independent of request order and build changes', () => {
  const other = request({}, { id: 'b'.repeat(64) });
  const requests = [other, request()];
  assert.deepEqual(approvals(requests), approvals(requests.reverse()));
  const result = approvals(requests);
  assert.equal(result.length, 2);
  assert.deepEqual(result.map((entry) => entry.key), [...result.map((entry) => entry.key)].sort());
  const alternate = 'docs/prototypes/factory-board/src/index.html';
  const changed = approvals([request({ path: alternate })])[0];
  assert.equal(changed.id, result.find((entry) => entry.requestTemplate.requestId === id).id);
  assert.notEqual(changed.requestTemplate.build, build);
});

test('conductor supplies Git evidence to the pure planner', async (t) => {
  const local = fs.mkdtempSync(path.join(os.tmpdir(), 'approve-conduct-'));
  t.after(() => fs.rmSync(local, { recursive: true, force: true }));
  const result = await conduct({ root, env: { LOCALAPPDATA: local }, getFacts: () => facts,
    getLedger: () => [], getRequests: () => [request()], getRounds: () => [],
    getStarter: () => ({ items: [], findings: [] }), getFailureHistory: () => null,
    touches: () => null, snapshotDay: () => ({ written: true }) });
  assert.deepEqual(result.plan.filter((entry) => entry.requestTemplate?.kind === 'approve-prototype'), approvals([request()]));
});

test('board conductor reads a real working request through its restricted runner', async (t) => {
  const local = fs.mkdtempSync(path.join(os.tmpdir(), 'approve-board-'));
  t.after(() => fs.rmSync(local, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: local };
  const store = createStore({ env });
  let job = await store.createRequest({ actionKey: 'board/owner-approved', kind: 'judge',
    context: { item: 'demo', gate: 'owner-approved', rev: commit, path: file } });
  job = await store.claim(job.id, 60000);
  const run = (command, args, cwd) => {
    if (command !== 'git' || !['show', 'status', 'rev-parse', 'for-each-ref', 'diff', 'merge-base'].includes(args[0]))
      return { status: 1 };
    return runCommand(command, args, cwd, (name, argv, options) =>
      spawnSync(name, argv, { ...options, timeout: 2000, maxBuffer: 1024 * 1024 }));
  };
  const { conductor } = await conductForBoard({ root, env, stateDir: path.join(local, 'board-temp'),
    run, getFacts: () => facts, getRounds: () => [] });
  assert.deepEqual(conductor.plan.filter((entry) => entry.requestTemplate?.kind === 'approve-prototype'), approvals([job]));
});

test('an oversized board runner response remains unknown rather than a partial hash', () => {
  const large = request({ path: 'docs/prototypes/factory-board/factory-board-prototype.html' });
  const limited = (command, args, cwd) => runCommand(command, args, cwd, (name, argv, options) =>
    spawnSync(name, argv, { ...options, maxBuffer: 1024 * 1024 }));
  assert.equal(observe([large]).length, 1);
  assert.deepEqual(observe([large], limited), []);
});

test('the produced template satisfies owner attestation checks', async (t) => {
  const local = fs.mkdtempSync(path.join(os.tmpdir(), 'approve-attest-'));
  t.after(() => fs.rmSync(local, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: local };
  const store = createStore({ env });
  let job = await store.createRequest({ actionKey: 'demo/owner-approved', kind: 'judge',
    context: { item: 'demo', gate: 'owner-approved', rev: commit, path: file } });
  job = await store.claim(job.id, 60000);
  await store.markSubmitting(job.id, job.lease.token);
  job = await store.recordSubmission(job.id, job.lease.token, 'job-1');
  const template = approvals([job])[0].requestTemplate;
  const resultFile = resultPath(job.id, env);
  fs.mkdirSync(path.dirname(resultFile), { recursive: true });
  fs.writeFileSync(path.join(path.dirname(resultFile), 'prototype.html'), bytes);
  const result = signResult({ requestId: job.id, gate: 'owner-approved', rev: commit, status: 'done',
    attests: ['owner-approved'], artifacts: [{ path: 'prototype.html', sha256: build }],
    transport: 'hub', lane: 'review', model: 'opus', hubJobId: 'job-1' }, store.sign);
  fs.writeFileSync(resultFile, JSON.stringify(result));
  const paths = ['tools/factory/lib', 'tools/factory/conduct'];
  const fakeRun = (command, args) => {
    if (command === 'gh') return { status: 0, stdout: args.includes('POST') ? '{}' : '[[]]' };
    if (args[0] === 'show' && args[1] === 'origin/develop:tools/factory/autonomy.json')
      return { status: 0, stdout: '{"level":1}' };
    if (args[0] === 'show' && args[1] === 'origin/develop:docs/factory/vision/evidence/autonomy-l1.json')
      return { status: 0, stdout: JSON.stringify({ subject: { treeHash: Object.fromEntries(paths.map((p) => [p, commit])) } }) };
    if (args[0] === 'status') return { status: 0, stdout: '' };
    if (args[0] === 'rev-parse') return { status: 0, stdout: commit };
    return { status: 1, stdout: '' };
  };
  assert.equal(template.commit, job.context.rev);
  assert.equal(template.path, job.context.path);
  const outcome = await attest(template.requestId, { root: local, env, store, run: fakeRun,
    by: 'owner-desk', build: template.build, confirmToken: 'confirmation',
    confirmOwner: ({ token, request: checked, build: checkedBuild }) =>
      token === 'confirmation' && checked.id === template.requestId && checkedBuild === template.build });
  assert.equal(outcome.result, 'written');
});
