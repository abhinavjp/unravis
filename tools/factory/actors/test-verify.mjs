import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { resultPath } from '../attest/attest.mjs';
import { signResult } from '../attest/sign.mjs';
import { judgeLaunchSpec } from '../attest/bundle.mjs';
import { dispatch } from '../dispatch/dispatch.mjs';
import { fillPrompt } from '../dispatch/fill.mjs';
import { createStore } from '../dispatch/store.mjs';
import { createHubTransport } from '../dispatch/transport-hub.mjs';
import { attestVerifier, queueVerifier } from './verify.mjs';

const base = 'a'.repeat(40);
const head = 'b'.repeat(40);
const nextHead = 'c'.repeat(40);
const pr = 'https://github.com/example/repo/pull/42';
const patch = 'diff --git a/src/a b/src/a\n--- a/src/a\n+++ b/src/a\n@@ -1 +1 @@\n-old\n+new\n';
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, index) => [name, String(index + 1).repeat(40)]));
const ok = (stdout = '') => ({ status: 0, stdout });

async function fixture(t) {
  const root = fs.mkdtempSync(path.resolve(os.tmpdir(), 'factory-verify-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: root };
  const now = () => Date.parse('2026-12-09T12:00:00Z');
  const store = createStore({ env, now });
  const writes = [];
  const run = (command, args) => {
    if (command === 'git') {
      if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok(JSON.stringify({ level: 2 }));
      if (args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) return ok(JSON.stringify({ subject: { treeHash: hashes } }));
      if (args[0] === 'status') return ok();
      if (args[0] === 'rev-parse') return ok(`${hashes[args[1].slice(5)]}\n`);
      return { status: 1, stdout: '' };
    }
    assert.equal(command, 'gh');
    if (args.includes('POST')) { writes.push(args); return ok('{}'); }
    return ok('[[]]');
  };
  let source = await store.createRequest({ actionKey: 'item/implement', kind: 'implement',
    context: { item: 'item', rev: base } });
  source = await store.claim(source.id, 60_000);
  await store.markSubmitting(source.id, source.lease.token);
  source = await store.recordSubmission(source.id, source.lease.token, 'builder-job');
  const signedPatch = signResult({ requestId: source.id, rev: base, status: 'done', patch,
    transport: 'hub', lane: 'builder', model: 'sonnet', hubJobId: 'builder-job' }, store.sign);
  source = await store.setStatus(source.id, 'Done', { token: source.lease.token,
    result: { patch: signedPatch, actor: { result: 'done', pr, rev: head } } });
  fs.writeFileSync(path.join(root, 'Unravis', 'factory', 'dispatch-starts.jsonl'), `${JSON.stringify({
    id: source.id, actionKey: source.actionKey, kind: source.kind,
    context: { item: 'item', gate: 'implement' }, startedAt: now() - 60_000,
  })}\n`);
  const facts = { pull: { url: pr, state: 'open', head }, diff: { base, head, patch }, complete: true };
  const options = { root, env, run, store, now };
  const queue = (changes = {}) => queueVerifier(source.id, { ...options, ...facts, ...changes });

  async function start(request, job = 'review-job') {
    let running = await store.claim(request.id, 60_000);
    await store.markSubmitting(request.id, running.lease.token);
    running = await store.recordSubmission(request.id, running.lease.token, job);
    const file = resultPath(request.id, env);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    function write(changes = {}, findings = { rev: request.context.rev, findings: [] }) {
      const artifact = JSON.stringify(findings);
      fs.writeFileSync(path.join(path.dirname(file), 'findings.json'), artifact);
      const digest = createHash('sha256').update(artifact).digest('hex');
      const value = signResult({ requestId: request.id, gate: 'merge-sentinel', rev: request.context.rev,
        status: 'done', attests: ['merge-sentinel'], artifacts: [{ path: 'findings.json', sha256: digest }],
        transport: 'hub', lane: 'review', model: 'sonnet', hubJobId: job, ...changes }, store.sign);
      fs.writeFileSync(file, JSON.stringify(value));
      return value;
    }
    return { running, write, file, call: () => attestVerifier(request.id, options) };
  }
  return { source, facts, options, queue, store, writes, start, root };
}

async function dispatchReview(f, { jobId = 'review-job', responseRev = head } = {}) {
  let submitted;
  const client = {
    listJobs: async () => ({ complete: true, jobs: [{ id: 'prior', owner: 'claude-code',
      title: `FACTORY-REF: ${'f'.repeat(64)}` }] }),
    canEnforce: async (spec) => JSON.stringify(spec) === JSON.stringify(judgeLaunchSpec()),
    async submit(value) {
      assert.equal(value.authorize(), true);
      assert.deepEqual(value.spec, judgeLaunchSpec());
      submitted = value.request;
      const directory = path.dirname(resultPath(submitted.id, f.options.env));
      fs.mkdirSync(directory, { recursive: true });
      fs.writeFileSync(path.join(directory, 'findings.json'), JSON.stringify({ rev: head, findings: [] }));
      return jobId;
    },
    async poll() {
      const artifact = JSON.stringify({ rev: head, findings: [] });
      return { status: 'done', lane: 'review', model: 'sonnet', result: {
        requestId: submitted.id, gate: 'merge-sentinel', rev: responseRev, status: 'done',
        attests: ['merge-sentinel'], artifacts: [{ path: 'findings.json',
          sha256: createHash('sha256').update(artifact).digest('hex') }], hubJobId: jobId,
      } };
    },
  };
  const transport = createHubTransport({ client, confirmationFile: path.join(f.root, 'hub-confirmation.json') });
  return dispatch({ ...f.options, transport, handoff: attestVerifier,
    getUsage: async () => ({ value: { label: 'proxy', pct5h: 25, pct7d: 25 },
      observedAt: new Date(f.options.now()).toISOString() }) });
}

test('verifier-is-separate-request', async (t) => {
  const f = await fixture(t);
  const result = await f.queue();
  assert.equal(result.result, 'queued');
  const review = result.request;
  assert.notEqual(review.id, f.source.id);
  assert.equal(review.kind, 'judge');
  assert.equal(review.promptRef, 'review');
  assert.equal(review.context.gate, 'merge-sentinel');
  assert.equal(review.context.implementRequestId, f.source.id);
  assert.equal(review.context.rev, head);
  assert.deepEqual(review.context.diff, f.facts.diff);
  assert.equal(review.context.cause.evidence, pr);
  assert.match(fillPrompt('review', review, { env: {} }), /Review the complete supplied diff/u);
  assert.equal((await f.queue()).request.id, review.id);
  assert.equal((await f.store.listRequests()).length, 2);
  const incomplete = await f.store.createRequest({ actionKey: 'incomplete', kind: 'implement',
    context: { item: 'item', rev: base } });
  assert.equal((await queueVerifier(incomplete.id, { ...f.options, ...f.facts })).result, 'refused');
  assert.equal((await f.queue({ complete: false })).result, 'refused');
  assert.equal((await f.queue({ pull: { ...f.facts.pull, head: nextHead } })).result, 'refused');
  assert.equal((await f.queue({ diff: { ...f.facts.diff, patch: `${patch}password=example` } })).result, 'refused');
  const newer = await f.queue({ pull: { ...f.facts.pull, head: nextHead },
    diff: { ...f.facts.diff, head: nextHead } });
  assert.equal(newer.result, 'queued');
  assert.notEqual(newer.request.id, review.id);
  assert.equal(newer.request.context.rev, nextHead);
  assert.equal((await f.queue({ diff: { ...f.facts.diff, patch: `${patch}+changed\n` } })).result, 'refused');
  const pauseFile = path.join(f.root, 'Unravis', 'factory', 'PAUSE');
  fs.writeFileSync(pauseFile, '');
  assert.equal((await f.queue()).reason, 'authority unavailable');
  fs.unlinkSync(pauseFile);
  const running = await f.start(review);
  running.write();
  assert.equal((await running.call()).result, 'written');
  assert.equal(f.writes.length, 1);
  assert.ok(f.writes[0].includes(`repos/{owner}/{repo}/statuses/${head}`));
  assert.ok(f.writes[0].includes('context=factory/merge-sentinel'));

  const integrated = await fixture(t);
  const queued = (await integrated.queue()).request;
  const outcome = await dispatchReview(integrated);
  assert.equal(outcome.result, 'written');
  assert.equal(outcome.verified.requestId, queued.id);
  assert.equal((await integrated.store.getRequest(queued.id)).status, 'Done');
  assert.equal(integrated.writes.length, 1);
});

test('other-sha-refused', async (t) => {
  const f = await fixture(t);
  const review = (await f.queue()).request;
  const running = await f.start(review);
  running.write({ rev: nextHead });
  assert.equal((await running.call()).result, 'refused');
  assert.equal(f.writes.length, 0);
  assert.equal((await f.store.getRequest(review.id)).consumed, false);
  running.write({ requestId: f.source.id });
  assert.equal((await running.call()).result, 'refused');
  running.write({ hubJobId: 'builder-job' });
  assert.equal((await running.call()).result, 'refused');
  assert.equal(f.writes.length, 0);
  running.write({}, { rev: nextHead, findings: [] });
  assert.equal((await running.call()).result, 'refused');
  running.write({}, { rev: head, findings: [{ file: 'src/a', line: 1, description: 'Defect' }] });
  assert.equal((await running.call()).result, 'refused');
  running.write({}, { rev: head, findings: null });
  assert.equal((await running.call()).result, 'refused');
  assert.equal(f.writes.length, 0);
  running.write();
  assert.equal((await running.call()).result, 'written');
  assert.equal(f.writes.length, 1);
  const integrated = await fixture(t);
  await integrated.queue();
  assert.equal((await dispatchReview(integrated, { responseRev: nextHead })).reason, 'invalid hub result');
  assert.equal(integrated.writes.length, 0);
});

test('implementer-cannot-attest-own-pr', async (t) => {
  const f = await fixture(t);
  const review = (await f.queue()).request;
  const running = await f.start(review, 'builder-job');
  running.write();
  assert.equal((await running.call()).result, 'refused');
  assert.equal(f.writes.length, 0);
  assert.equal((await f.store.getRequest(review.id)).consumed, false);
  assert.equal((await attestVerifier(f.source.id, f.options)).result, 'refused');
  assert.equal(f.writes.length, 0);
  const integrated = await fixture(t);
  const queued = (await integrated.queue()).request;
  assert.equal((await dispatchReview(integrated, { jobId: 'builder-job' })).result, 'refused');
  assert.equal((await integrated.store.getRequest(queued.id)).consumed, false);
  assert.equal(integrated.writes.length, 0);
});
