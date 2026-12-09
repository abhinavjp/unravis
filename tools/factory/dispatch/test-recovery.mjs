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
const lane = 'droid-jayeshk-gpt-6-1-terra';

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-recovery-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: root, FACTORY_HUB_IMPLEMENT_LANE: lane, FACTORY_HUB_ALLOWED_LANES: lane };
  const confirmationFile = path.join(root, 'Unravis', 'factory', 'hub-confirmation.json');
  fs.mkdirSync(path.dirname(confirmationFile), { recursive: true });
  fs.writeFileSync(confirmationFile, JSON.stringify({ status: 'confirmed' }));
  let clock = Date.parse('2026-12-09T12:00:00Z');
  let usage = 20;
  let complete = true;
  let submit = 'normal';
  let status = 'done';
  const submissions = [];
  const polls = [];
  const jobs = [{ id: 'prior', owner: 'claude-code', title: `FACTORY-REF: ${'f'.repeat(64)}` }];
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
      assert.equal(payload.authorize(), true);
      if (submit !== 'before') jobs.push({ id, owner: 'claude-code', prompt: payload.prompt });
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
      return { status: 'done', lane, model: 'sonnet', result: {
        requestId, gate: 'implement', rev, status: 'done', hubJobId: id, patch: 'diff --git a/a b/a\n',
      } };
    },
  };
  const options = {
    root, env, run, store, transport: createHubTransport({ client, confirmationFile }), now,
    getUsage: async () => ({ value: { label: 'proxy', pct5h: usage, pct7d: 20 },
      observedAt: new Date(clock).toISOString() }),
    delay: async (ms) => { clock += ms; },
  };
  const enqueue = (item = 'item') => store.createRequest({
    actionKey: `${item}/implement`, kind: 'implement', promptRef: 'implement',
    context: { item, gate: 'implement', rev, packet: 'packet.md', writeScope: ['src/a.js'],
      proof: 'node --test', cause: { kind: 'request', evidence: 'direction/1' } },
  });
  const pause = () => {
    fs.mkdirSync(path.join(root, 'Unravis', 'factory'), { recursive: true });
    fs.writeFileSync(path.join(root, 'Unravis', 'factory', 'PAUSE'), '');
  };
  return { root, env, store, options, enqueue, jobs, submissions, polls, pause, client, confirmationFile,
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

  const defaults = fixture(t);
  const pending = await defaults.enqueue();
  const defaultStoreOptions = { ...defaults.options };
  delete defaultStoreOptions.store;
  defaults.status('offline');
  assert.equal((await dispatchWithRecovery(defaultStoreOptions)).reason, 'hub unavailable');
  defaults.advance(60_001);
  defaults.status('done');
  assert.equal((await dispatchWithRecovery(defaultStoreOptions)).result, 'done');
  assert.equal((await defaults.store.getRequest(pending.id)).status, 'Done');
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

test('expired recovery polls terminal and unreachable jobs before applying the cap', async (t) => {
  for (const terminal of ['done', 'failed', 'offline']) {
    const f = fixture(t);
    const request = await f.enqueue();
    f.status('offline');
    assert.equal((await dispatchWithRecovery(f.options)).reason, 'hub unavailable');
    f.advance(2 * 60 * 60_000);
    f.status(terminal);
    const outcome = await dispatchWithRecovery(f.options);
    const saved = await f.store.getRequest(request.id);
    assert.equal(outcome.result, terminal === 'done' ? 'done' : terminal === 'failed' ? 'failed' : 'wait');
    assert.equal(outcome.reason, terminal === 'failed' ? 'hub job failed' : terminal === 'offline' ? 'hub unavailable' : undefined);
    assert.equal(saved.status, terminal === 'done' ? 'Done' : terminal === 'failed' ? 'Failed' : 'Working');
    assert.deepEqual(f.polls, ['job-1', 'job-1']);
    assert.equal(f.submissions.length, 1);
  }
});

test('oldest ambiguous submission blocks new claims and resolves before later work', async (t) => {
  const f = fixture(t);
  const a = await f.enqueue('a');
  f.submit('before');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'submission outcome unknown');
  f.advance(1);
  const b = await f.enqueue('b');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'older submission unresolved');
  assert.equal((await f.store.getRequest(b.id)).status, 'Queued');
  f.submit('normal');
  for (let i = 0; i < 6; i++) {
    f.advance(60_001);
    await dispatchWithRecovery(f.options);
  }
  assert.equal((await f.store.getRequest(a.id)).status, 'Done');
  assert.equal((await f.store.getRequest(b.id)).status, 'Done');
  assert.equal(f.submissions.length, 3);
});

test('already wedged unresolved requests reconcile in creation order', async (t) => {
  const f = fixture(t);
  const a = await f.enqueue('a');
  f.submit('before');
  await dispatchWithRecovery(f.options);
  f.advance(1);
  const b = await f.enqueue('b');
  // Reproduce a checkpoint created by the old recovery adapter: B acquired a
  // submission intent but its launch was blocked before reaching the hub.
  const original = f.options.transport.launch;
  f.options.transport.launch = async () => { throw new Error('unresolved submission'); };
  await dispatch(f.options);
  f.options.transport.launch = original;
  assert.equal((await f.store.getRequest(b.id)).state, 'submitting');
  f.submit('normal');
  for (let i = 0; i < 6; i++) {
    f.advance(60_001);
    await dispatchWithRecovery(f.options);
  }
  assert.equal((await f.store.getRequest(a.id)).status, 'Done');
  assert.equal((await f.store.getRequest(b.id)).status, 'Done');
  assert.equal(f.submissions.length, 3);
});

test('unstarted reference without an intent does not block another request', async (t) => {
  const f = fixture(t);
  const a = await f.enqueue('a');
  const claimed = await f.store.claim(a.id, 60_000);
  await f.store.markSubmitting(a.id, claimed.lease.token);
  const file = path.join(f.root, 'Unravis', 'factory', 'requests', `${a.id}.json`);
  const checkpoint = JSON.parse(fs.readFileSync(file, 'utf8'));
  checkpoint.context.cause = null;
  fs.writeFileSync(file, JSON.stringify(checkpoint));
  const b = await f.enqueue('b');
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal((await f.store.getRequest(a.id)).status, 'Queued');
  assert.equal((await f.store.getRequest(b.id)).status, 'Done');
  assert.equal(f.submissions.length, 1);
  assert.equal(f.submissions[0].request.id, b.id);
});

test('equal creation times reconcile the lowest request id first', async (t) => {
  const f = fixture(t);
  const a = await f.enqueue('a');
  f.submit('before');
  await dispatchWithRecovery(f.options);
  const b = await f.enqueue('b');
  assert.equal(a.createdAt, b.createdAt);
  assert.ok(b.id < a.id);
  const launch = f.options.transport.launch;
  f.options.transport.launch = async () => { throw new Error('old blocked intent'); };
  await dispatch(f.options);
  f.options.transport.launch = launch;
  f.submit('normal');
  f.advance(60_001);
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal(f.submissions[1].request.id, b.id);
  f.advance(60_001);
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal((await f.store.getRequest(a.id)).status, 'Done');
  assert.equal((await f.store.getRequest(b.id)).status, 'Done');
  assert.equal(f.submissions.length, 3);
});

test('definite pre-submit retry failure releases marker but ambiguous failure retains it', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.submit('before');
  await dispatchWithRecovery(f.options);
  f.advance(60_001);
  f.submit('normal');
  const launch = f.options.transport.launch;
  f.options.transport.launch = async () => {
    throw Object.assign(new Error('not submitted'), { code: 'FACTORY_NOT_SUBMITTED' });
  };
  await dispatchWithRecovery(f.options);
  f.options.transport.launch = launch;
  f.advance(60_001);
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
  assert.equal(f.submissions.length, 2);

  const unknown = fixture(t);
  await unknown.enqueue();
  unknown.submit('before');
  await dispatchWithRecovery(unknown.options);
  unknown.advance(60_001);
  await dispatchWithRecovery(unknown.options);
  unknown.advance(60_001);
  unknown.submit('normal');
  await dispatchWithRecovery(unknown.options);
  assert.equal(unknown.submissions.length, 2);
});

test('usage recovery submits a new reference instead of polling the failed job', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.status('usage');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'usage');
  f.usage(90);
  await dispatchWithRecovery(f.options);
  assert.equal((await f.store.getRequest(request.id)).status, 'Failed');
  assert.equal(f.submissions.length, 1);
  f.usage(20);
  await dispatchWithRecovery(f.options);
  assert.equal((await f.store.getRequest(request.id)).status, 'Failed');
  assert.equal(f.submissions.length, 1);
  f.advance(600_001);
  const poll = f.client.poll;
  f.client.poll = async (id) => {
    if (id === 'job-1') return poll(id);
    f.status('done');
    return poll(id);
  };
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
  assert.deepEqual(f.polls, ['job-1', 'job-2']);
  assert.equal(f.submissions.length, 2);
  assert.notEqual(f.submissions[0].request.id, f.submissions[1].request.id);
});

test('usage retry with an accepted but unrecorded job is found by its new reference', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.status('usage');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'usage');
  f.advance(600_001);
  f.submit('after');
  assert.equal((await dispatchWithRecovery(f.options)).result, 'wait');
  assert.equal(f.submissions.length, 2);
  const saved = await f.store.getRequest(request.id);
  assert.equal(saved.state, 'submitting');
  assert.notEqual(saved.recoveryRef, request.id);
  f.advance(60_001);
  f.status('done');
  f.options.transport = createHubTransport({ client: f.client, confirmationFile: f.confirmationFile });
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal((await f.store.getRequest(request.id)).jobId, 'job-2');
  assert.deepEqual(f.polls, ['job-1', 'job-2']);
  assert.equal(f.submissions.length, 2);
});

test('usage retry preserves ambiguous attempts and rolls back definite pre-submit failures', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.status('usage');
  await dispatchWithRecovery(f.options);
  f.advance(600_001);
  const launch = f.options.transport.launch;
  f.options.transport.launch = async () => {
    throw Object.assign(new Error('not submitted'), { code: 'FACTORY_NOT_SUBMITTED' });
  };
  assert.equal((await dispatchWithRecovery(f.options)).result, 'wait');
  const ref = (await f.store.getRequest(request.id)).recoveryRef;
  const dir = path.join(f.root, 'Unravis', 'factory');
  assert.equal(fs.existsSync(path.join(dir, 'recovery-retries', ref)), false);
  assert.equal(fs.readFileSync(path.join(dir, 'dispatch-starts.jsonl'), 'utf8').trim().split('\n').length, 1);
  f.options.transport.launch = launch;
  f.advance(60_001);
  f.status('done');
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal(f.submissions.length, 2);
  assert.equal(f.submissions[1].request.id, ref);
  assert.equal(fs.readFileSync(path.join(dir, 'dispatch-starts.jsonl'), 'utf8').trim().split('\n').length, 2);

  const unknown = fixture(t);
  const pending = await unknown.enqueue();
  unknown.status('usage');
  await dispatchWithRecovery(unknown.options);
  unknown.advance(600_001);
  unknown.submit('before');
  await dispatchWithRecovery(unknown.options);
  const ambiguousRef = (await unknown.store.getRequest(pending.id)).recoveryRef;
  unknown.advance(60_001);
  unknown.submit('normal');
  assert.equal((await dispatchWithRecovery(unknown.options)).reason, 'submission outcome unknown');
  assert.equal((await unknown.store.getRequest(pending.id)).recoveryRef, ambiguousRef);
  assert.equal(unknown.submissions.length, 2);
});

test('an older unresolved request prevents a usage failure from being marked submitting', async (t) => {
  const f = fixture(t);
  const a = await f.enqueue('a');
  const file = path.join(f.root, 'Unravis', 'factory', 'requests', `${a.id}.json`);
  const checkpoint = JSON.parse(fs.readFileSync(file, 'utf8'));
  checkpoint.context.cause = null;
  fs.writeFileSync(file, JSON.stringify(checkpoint));
  f.advance(1);
  const b = await f.enqueue('b');
  f.status('usage');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'usage');
  checkpoint.context.cause = { kind: 'request', evidence: 'direction/1' };
  fs.writeFileSync(file, JSON.stringify(checkpoint));
  f.submit('before');
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'submission outcome unknown');
  const active = await f.store.getRequest(a.id);
  assert.ok(await f.store.renew(a.id, active.lease.token, 1_000_000));
  f.advance(600_001);
  assert.equal((await dispatchWithRecovery(f.options)).reason, 'older submission unresolved');
  const saved = await f.store.getRequest(b.id);
  assert.equal(saved.status, 'Failed');
  assert.equal(saved.jobId, 'job-1');
  assert.equal(f.submissions.length, 2);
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

  const capped = fixture(t);
  const cappedRequest = await capped.enqueue();
  capped.status('running');
  assert.deepEqual(await dispatchWithRecovery({ ...capped.options, capMs: 2500 }),
    { result: 'failed', reason: 'timeout' });
  assert.equal(capped.options.now(), Date.parse('2026-12-09T12:00:02.500Z'));
  assert.deepEqual((await capped.store.getRequest(cappedRequest.id)).result, { reason: 'timeout' });
  assert.equal(capped.submissions[0].timeoutMs, 2500);
});

test('crash-after-accept-before-record-finds-job-by-ref', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.submit('after');
  f.jobs.push({ id: 'other-owner', owner: 'other', prompt: `FACTORY-REF: ${request.id}\n` });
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

  const restarted = fixture(t);
  const accepted = await restarted.enqueue();
  restarted.submit('after');
  await dispatchWithRecovery(restarted.options);
  restarted.advance(60_001);
  restarted.options.transport = createHubTransport({ client: restarted.client, confirmationFile: restarted.confirmationFile });
  assert.equal((await dispatchWithRecovery(restarted.options)).result, 'done');
  assert.equal((await restarted.store.getRequest(accepted.id)).jobId, 'job-1');
  assert.equal(restarted.submissions.length, 1);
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

  const acceptedRetry = fixture(t);
  const pendingRetry = await acceptedRetry.enqueue();
  acceptedRetry.submit('before');
  await dispatchWithRecovery(acceptedRetry.options);
  acceptedRetry.advance(60_001);
  acceptedRetry.submit('after');
  await dispatchWithRecovery(acceptedRetry.options);
  acceptedRetry.advance(60_001);
  assert.equal((await dispatchWithRecovery(acceptedRetry.options)).result, 'done');
  assert.equal((await acceptedRetry.store.getRequest(pendingRetry.id)).jobId, 'job-2');
  assert.equal(acceptedRetry.submissions.length, 2);

  const running = fixture(t);
  const orphan = await running.enqueue();
  running.submit('before');
  await dispatchWithRecovery(running.options);
  const file = path.join(running.root, 'Unravis', 'factory', 'requests', `${orphan.id}.json`);
  const checkpoint = JSON.parse(fs.readFileSync(file, 'utf8'));
  fs.writeFileSync(file, JSON.stringify({ ...checkpoint, state: 'running' }));
  running.advance(60_001);
  running.submit('normal');
  assert.equal((await dispatchWithRecovery(running.options)).result, 'done');
  assert.equal((await running.store.getRequest(orphan.id)).jobId, 'job-2');
  assert.equal(running.submissions.length, 2);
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
  assert.deepEqual(f.polls, ['job-1']);
  assert.equal((await f.store.getRequest(request.id)).status, 'Failed');
  f.usage(20);
  f.advance(600_001);
  await dispatchWithRecovery(f.options);
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
  assert.deepEqual(f.polls, ['job-1', 'job-2']);
  assert.equal(f.submissions.length, 2);

  const paused = fixture(t);
  const pending = await paused.enqueue();
  paused.status('usage');
  await dispatchWithRecovery(paused.options);
  paused.status('done');
  paused.pause();
  assert.equal((await dispatchWithRecovery(paused.options)).reason, 'paused');
  assert.equal((await paused.store.getRequest(pending.id)).status, 'Failed');
  assert.deepEqual(paused.polls, ['job-1']);

  const delayed = fixture(t);
  const delayedRequest = await delayed.enqueue();
  delayed.status('usage');
  await dispatchWithRecovery(delayed.options);
  delayed.usage(90);
  delayed.advance(2_400_001);
  await dispatchWithRecovery(delayed.options);
  delayed.status('done');
  delayed.usage(20);
  assert.equal((await dispatchWithRecovery(delayed.options)).result, 'done');
  assert.equal((await delayed.store.getRequest(delayedRequest.id)).status, 'Done');
  assert.equal(delayed.submissions.length, 2);

  const elapsed = fixture(t);
  const elapsedRequest = await elapsed.enqueue();
  elapsed.status('running');
  const elapsedOptions = { ...elapsed.options, capMs: 2500, delay: async (ms) => {
    elapsed.advance(ms);
    elapsed.status('usage');
  } };
  assert.equal((await dispatchWithRecovery(elapsedOptions)).reason, 'usage');
  elapsed.advance(10_000);
  elapsed.advance(600_001);
  elapsed.status('running');
  assert.deepEqual(await dispatchWithRecovery({ ...elapsedOptions, delay: async (ms) => elapsed.advance(ms) }),
    { result: 'failed', reason: 'timeout' });
  assert.equal(elapsed.options.now(), Date.parse('2026-12-09T12:10:12.501Z'));
  assert.deepEqual((await elapsed.store.getRequest(elapsedRequest.id)).result, { reason: 'timeout' });
  assert.equal(elapsed.submissions.length, 2);

  const legacy = fixture(t);
  const legacyRequest = await legacy.enqueue();
  legacy.status('usage');
  await dispatchWithRecovery(legacy.options);
  const file = path.join(legacy.root, 'Unravis', 'factory', 'requests', `${legacyRequest.id}.json`);
  const checkpoint = JSON.parse(fs.readFileSync(file, 'utf8'));
  delete checkpoint.recoveryClock;
  fs.writeFileSync(file, JSON.stringify(checkpoint));
  legacy.status('done');
  legacy.advance(600_001);
  assert.equal((await dispatchWithRecovery(legacy.options)).result, 'done');
  assert.equal(legacy.submissions.length, 2);

  const repeated = fixture(t);
  const repeatedRequest = await repeated.enqueue();
  repeated.status('usage');
  assert.equal((await dispatchWithRecovery(repeated.options)).reason, 'usage');
  repeated.advance(1_300_000);
  assert.equal((await dispatchWithRecovery(repeated.options)).reason, 'usage');
  repeated.advance(1_300_000);
  repeated.status('done');
  await dispatchWithRecovery(repeated.options);
  assert.equal((await repeated.store.getRequest(repeatedRequest.id)).status, 'Failed');
  assert.equal(repeated.submissions.length, 2);
  repeated.advance(86_400_000 - 2_600_000);
  assert.equal((await dispatchWithRecovery(repeated.options)).result, 'done');
  assert.equal((await repeated.store.getRequest(repeatedRequest.id)).status, 'Done');
  assert.equal(repeated.submissions.length, 3);
});

test('truncated-hub-list-never-resubmits', async (t) => {
  const f = fixture(t);
  const request = await f.enqueue();
  f.submit('before');
  await dispatchWithRecovery(f.options);
  f.advance(60_001);
  f.complete(false);
  for (let i = 0; i < 5; i++) {
    await dispatchWithRecovery(f.options);
    f.advance(60_001);
  }
  assert.equal(f.submissions.length, 1);
  assert.equal((await f.store.getRequest(request.id)).state, 'submitting');
  assert.equal((await f.store.getRequest(request.id)).reclaims, 0);
  f.complete(true);
  f.submit('normal');
  assert.equal((await dispatchWithRecovery(f.options)).result, 'done');
  assert.equal(f.submissions.length, 2);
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
