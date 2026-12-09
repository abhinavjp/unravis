import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { createStore } from './store.mjs';
import { createHubTransport } from './transport-hub.mjs';
import { dispatch } from './dispatch.mjs';
import { dispatchWithRecovery } from './checkpoint.mjs';

const rev = 'a'.repeat(40);
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, index) => [name, String(index + 1).repeat(40)]));
const ok = (stdout = '') => ({ status: 0, stdout });

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-recovery-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: root };
  let clock = Date.parse('2026-12-09T12:00:00Z');
  let usage = 20;
  let complete = true;
  let submit = 'normal';
  let status = 'done';
  const submissions = [];
  const polls = [];
  const jobs = [{ id: 'prior', title: `FACTORY-REF: ${'f'.repeat(64)}` }];
  const now = () => clock;
  const store = createStore({ env, now });
  const run = (command, args) => {
    if (command === 'git') {
      if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok(JSON.stringify({ level: 2 }));
      if (args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) return ok(JSON.stringify({ subject: { treeHash: hashes } }));
      if (args[0] === 'status') return ok();
      if (args[0] === 'rev-parse') return ok(`${hashes[args[1].slice(5)]}\n`);
    }
    return { status: 1, stdout: '' };
  };
  const client = {
    listJobs: async () => ({ complete, jobs: [...jobs] }),
    canImplement: async () => true,
    async submit(payload) {
      submissions.push(payload);
      const id = `job-${submissions.length}`;
      if (submit !== 'before') jobs.push({ id, prompt: payload.prompt });
      if (submit !== 'normal') throw new Error('connection lost');
      return id;
    },
    async poll(id) {
      polls.push(id);
      const job = jobs.find((entry) => entry.id === id);
      const requestId = job.prompt.split('\n')[0].slice('FACTORY-REF: '.length);
      if (status === 'offline') throw new Error('offline');
      if (status === 'usage') return { status: 'failed', error_class: 'usage' };
      if (status !== 'done') return { status };
      return { status: 'done', lane: 'implement', model: 'sonnet', result: {
        requestId, gate: 'implement', rev, status: 'done', hubJobId: id, patch: 'diff --git a/a b/a\n',
      } };
    },
  };
  const options = {
    root, env, run, store, transport: createHubTransport({ client }), now,
    getUsage: async () => ({ value: { label: 'proxy', pct5h: usage, pct7d: 20 },
      observedAt: new Date(clock).toISOString() }),
    delay: async (ms) => { clock += ms; },
  };
  const enqueue = () => store.createRequest({
    actionKey: 'item/implement', kind: 'implement', promptRef: 'implement',
    context: { item: 'item', gate: 'implement', rev, packet: 'packet.md', writeScope: ['src/a.js'],
      proof: 'node --test', cause: { kind: 'request', evidence: 'direction/1' } },
  });
  const pause = () => {
    fs.mkdirSync(path.join(root, 'Unravis', 'factory'), { recursive: true });
    fs.writeFileSync(path.join(root, 'Unravis', 'factory', 'PAUSE'), '');
  };
  return { root, env, store, options, enqueue, jobs, submissions, polls, pause,
    advance: (ms) => { clock += ms; },
    usage: (value) => { usage = value; },
    complete: (value) => { complete = value; },
    submit: (value) => { submit = value; },
    status: (value) => { status = value; } };
}

test('pc-restart-resumes', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.status('offline');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'hub unavailable');
  assert.equal((await f.store.getRequest(request.id)).jobId, 'job-1');
  f.advance(60_001);
  f.status('done');
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
  assert.equal(f.submissions.length, 1);
});

test('hub-job-done-while-offline-collected', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.status('offline');
  await dispatchWithRecovery(f.options);
  f.advance(60_001);
  f.status('done');
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  const saved = await f.store.getRequest(request.id);
  assert.equal(saved.result.patch, 'diff --git a/a b/a\n');
  assert.equal(f.store.verify(saved.result), true);
  assert.deepEqual(f.polls, ['job-1', 'job-1']);
});

test('usage-exhausted-waits-not-fails', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.usage(90);
  const reset = f.options.now() + 120_000;
  await dispatchWithRecovery({ ...f.options, usageResetAt: { pct5h: reset } });
  const saved = await f.store.getRequest(request.id);
  assert.equal(saved.status, 'Waiting for usage');
  assert.equal(saved.result.recheckAt, reset);
  assert.equal(f.submissions.length, 0);

  const interrupted = fixture(t);
  await interrupted.enqueue();
  interrupted.submit('before');
  await dispatchWithRecovery(interrupted.options);
  interrupted.advance(60_001);
  interrupted.usage(90);
  interrupted.submit('normal');
  await dispatchWithRecovery(interrupted.options);
  assert.equal(interrupted.submissions.length, 1);
  interrupted.advance(60_001);
  interrupted.usage(20);
  assert.equal((await dispatchWithRecovery(interrupted.options)).result, 'done');
  assert.equal(interrupted.submissions.length, 2);
});

test('interrupted-job-requeued-once', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  await f.store.claim(request.id, 60_000);
  f.advance(60_001);
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
  await dispatchWithRecovery(f.options);
  assert.equal(f.submissions.length, 1);
});

test('finished-work-not-redone', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  await dispatchWithRecovery(f.options);
  await dispatchWithRecovery(f.options);
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
  assert.equal(f.submissions.length, 1);
  assert.equal(f.polls.length, 1);
});

test('unknown-hub-state-stays-unknown', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.status('unrecognised');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'unknown hub status');
  assert.equal((await f.store.getRequest(request.id)).status, 'Working');
  assert.equal(f.submissions.length, 1);

  const timed = fixture(t);
  const other = await timed.enqueue();
  timed.status('timeout');
  assert.equal((await dispatchWithRecovery(timed.options)).reason, 'timeout');
  assert.deepEqual((await timed.store.getRequest(other.id)).result, { reason: 'timeout' });
  await dispatchWithRecovery(timed.options);
  assert.equal(timed.submissions.length, 1);
});

test('crash-after-accept-before-record-finds-job-by-ref', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.submit('after');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'submission outcome unknown');
  assert.equal((await f.store.getRequest(request.id)).state, 'submitting');
  f.advance(60_001);
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal((await f.store.getRequest(request.id)).jobId, 'job-1');
  assert.equal(f.submissions.length, 1);

  const running = fixture(t);
  const orphan = await running.enqueue();
  running.submit('after');
  await dispatchWithRecovery(running.options);
  const file = path.join(running.root, 'Unravis', 'factory', 'requests', `${orphan.id}.json`);
  const checkpoint = JSON.parse(fs.readFileSync(file, 'utf8'));
  fs.writeFileSync(file, JSON.stringify({ ...checkpoint, state: 'running' }));
  running.advance(60_001);
  assert.equal((await dispatchWithRecovery(running.options)).result, 'done');
  assert.equal((await running.store.getRequest(orphan.id)).jobId, 'job-1');
  assert.equal(running.submissions.length, 1);
});

test('no-match-resubmits-once', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.submit('before');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'submission outcome unknown');
  f.advance(60_001);
  f.submit('normal');
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal((await f.store.getRequest(request.id)).jobId, 'job-2');
  await dispatchWithRecovery(f.options);
  assert.equal(f.submissions.length, 2);

  const uncertain = fixture(t);
  await uncertain.enqueue();
  uncertain.submit('before');
  await dispatchWithRecovery(uncertain.options);
  uncertain.advance(60_001);
  await dispatchWithRecovery(uncertain.options);
  uncertain.advance(60_001);
  await dispatchWithRecovery(uncertain.options);
  assert.equal(uncertain.submissions.length, 2);

  // The registered dispatcher entry point must use recovery too.
  const entry = fixture(t);
  const pending = await entry.enqueue();
  entry.submit('before');
  await dispatch(entry.options);
  entry.advance(60_001);
  entry.submit('normal');
  assert.equal((await dispatch(entry.options)).result, 'done');
  assert.equal((await entry.store.getRequest(pending.id)).status, 'Done');
});

test('mid-job-usage-exhaustion-failed-resumable', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.status('usage');
  assert.deepEqual(await dispatchWithRecovery(f.options), { result: 'failed', reason: 'usage', resumable: true });
  assert.deepEqual((await f.store.getRequest(request.id)).result, { reason: 'usage', resumable: true });
  f.usage(90);
  f.status('done');
  await dispatchWithRecovery(f.options);
  assert.equal(f.submissions.length, 1);
  assert.equal((await f.store.getRequest(request.id)).status, 'Failed');
  f.usage(20);
  await dispatchWithRecovery(f.options);
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
});

test('truncated-hub-list-never-resubmits', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.submit('before');
  await dispatchWithRecovery(f.options);
  f.advance(60_001);
  f.complete(false);
  await dispatchWithRecovery(f.options);
  assert.equal(f.submissions.length, 1);
  assert.equal((await f.store.getRequest(request.id)).state, 'submitting');
});

test('recovery-respects-pause', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.submit('before');
  await dispatchWithRecovery(f.options);
  f.advance(60_001);
  f.pause();
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'paused');
  assert.equal(f.submissions.length, 1);
  assert.equal((await f.store.getRequest(request.id)).state, 'submitting');
});
