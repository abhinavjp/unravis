import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { attest, main as attestMain, resultPath } from '../attest/attest.mjs';
import { signResult } from '../attest/sign.mjs';
import { judgeLaunchSpec } from '../attest/bundle.mjs';
import { dispatch } from '../dispatch/dispatch.mjs';
import { fillPrompt } from '../dispatch/fill.mjs';
import { createStore } from '../dispatch/store.mjs';
import { createHubTransport } from '../dispatch/transport-hub.mjs';
import * as verifier from './verify.mjs';

const { attestVerifier, queueVerifier } = verifier;

const base = 'a'.repeat(40);
const head = 'b'.repeat(40);
const nextHead = 'c'.repeat(40);
const pr = 'https://github.com/example/repo/pull/42';
const patch = 'diff --git a/src/a b/src/a\n--- a/src/a\n+++ b/src/a\n@@ -1 +1 @@\n-old\n+new\n';
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, index) => [name, String(index + 1).repeat(40)]));
const ok = (stdout = '') => ({ status: 0, stdout });

async function fixture(t, implementationMetadata = {}) {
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
  const patchResult = { requestId: source.id, rev: base, status: 'done', patch,
    transport: 'hub', lane: 'builder', model: 'sonnet', hubJobId: 'builder-job', ...implementationMetadata };
  for (const key of ['lane', 'model']) if (patchResult[key] === undefined) delete patchResult[key];
  const signedPatch = signResult(patchResult, store.sign);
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
      const result = { requestId: request.id, gate: 'merge-sentinel', rev: request.context.rev,
        status: 'done', attests: ['merge-sentinel'], artifacts: [{ path: 'findings.json', sha256: digest }],
        transport: 'hub', lane: 'review', model: 'gpt-6', hubJobId: job, ...changes };
      for (const key of ['lane', 'model']) if (result[key] === undefined) delete result[key];
      const value = signResult(result, store.sign);
      fs.writeFileSync(file, JSON.stringify(value));
      return value;
    }
    return { running, write, file, call: () => attestVerifier(request.id, options) };
  }
  return { source, facts, options, queue, store, writes, start, root };
}

async function dispatchReview(f, { jobId = 'review-job', responseRev = head,
  lane = 'review', model = 'gpt-6', rawMetadata = {} } = {}) {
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
      return { status: 'done', lane, model, result: {
        requestId: submitted.id, gate: 'merge-sentinel', rev: responseRev, status: 'done',
        attests: ['merge-sentinel'], artifacts: [{ path: 'findings.json',
          sha256: createHash('sha256').update(artifact).digest('hex') }], hubJobId: jobId, ...rawMetadata,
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
  assert.deepEqual(review.context.mustDifferFrom, { lane: 'builder', model: 'sonnet' });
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

test('queue-requires-signed-implementation-metadata', async (t) => {
  for (const metadata of [
    { lane: undefined }, { model: undefined }, { lane: '' }, { model: '' },
    { lane: 'unknown' }, { model: 'unknown' }, { lane: 'bad/lane' }, { model: 'unknown-model' },
  ]) {
    const f = await fixture(t, metadata);
    const result = await f.queue();
    assert.equal(result.result, 'refused', JSON.stringify(metadata));
    assert.match(result.reason, /lane|model|metadata/iu);
    assert.equal((await f.store.listRequests()).length, 1);
  }
});

test('verifier-requires-independent-signed-metadata', async (t) => {
  const f = await fixture(t, { lane: 'droid-sonnet-5', model: 'sonnet-5' });
  const review = (await f.queue()).request;
  const running = await f.start(review);
  for (const changes of [
    { lane: 'droid-sonnet-5', model: 'gpt-6' },
    { lane: 'other-lane', model: 'sonnet-5' },
    { lane: 'another-sonnet-5', model: 'sonnet-6' },
    { lane: 'another-lane', model: 'claude-sonnet-6' },
    { lane: 'another-sonnet-5', model: 'other-6' },
    { lane: undefined }, { model: undefined }, { lane: 'unknown' }, { model: 'unknown' },
    { lane: 'unknown', model: 'gpt-6' }, { lane: 'another-lane', model: 'unknown-model' },
    { lane: 'DROID-SONNET-5', model: 'gpt-6' },
  ]) {
    running.write(changes);
    const result = await running.call();
    assert.equal(result.result, 'refused', JSON.stringify(changes));
    assert.match(result.reason, /lane|model|metadata|independen/iu);
    assert.equal(f.writes.length, 0);
    assert.equal((await f.store.getRequest(review.id)).consumed, false);
  }
  running.write({ lane: 'droid-gpt-6', model: 'gpt-6' });
  assert.equal((await running.call()).result, 'written');
  assert.equal(f.writes.length, 1);
});

test('model-prefix-and-lane-tokens-identify-families', async (t) => {
  const f = await fixture(t, { lane: 'claude-first-sonnet-5', model: 'sonnet-5' });
  const review = (await f.queue()).request;
  const running = await f.start(review);
  running.write({ lane: 'claude-second-gpt-6', model: 'gpt-6' });
  assert.equal((await running.call()).result, 'written');

  const prefix = await fixture(t, { lane: 'builder', model: 'example-1' });
  const prefixReview = (await prefix.queue()).request;
  const prefixRunning = await prefix.start(prefixReview);
  prefixRunning.write({ lane: 'different', model: 'example-2' });
  const result = await prefixRunning.call();
  assert.equal(result.result, 'refused');
  assert.match(result.reason, /lane|model|metadata|independen/iu);
  assert.equal(prefix.writes.length, 0);
  assert.equal((await prefix.store.getRequest(prefixReview.id)).consumed, false);
  prefixRunning.write({ lane: 'different', model: 'other-2' });
  assert.equal((await prefixRunning.call()).result, 'written');
});

test('reviewer-metadata-cannot-be-changed-after-signing', async (t) => {
  const f = await fixture(t);
  const review = (await f.queue()).request;
  const running = await f.start(review);
  const signed = running.write({ model: 'sonnet' });
  fs.writeFileSync(running.file, JSON.stringify({ ...signed, model: 'gpt-6' }));
  assert.equal((await running.call()).result, 'refused');
  assert.equal((await f.store.getRequest(review.id)).consumed, false);
  assert.equal(f.writes.length, 0);
  running.write();
  assert.equal((await running.call()).result, 'written');
});

test('independence-is-bound-to-current-signed-source-and-request-context', async (t) => {
  const f = await fixture(t);
  const review = (await f.queue()).request;
  const running = await f.start(review);
  running.write();
  for (const metadata of [
    { lane: undefined }, { model: 'unknown' }, { lane: 'other', model: 'gpt-6' },
  ]) {
    const patchResult = { ...f.source.result.patch, ...metadata };
    delete patchResult.hmac;
    for (const key of ['lane', 'model']) if (patchResult[key] === undefined) delete patchResult[key];
    const altered = { ...f.source, result: { ...f.source.result, patch: signResult(patchResult, f.store.sign) } };
    const store = { ...f.store, getRequest: async (id) => id === f.source.id ? altered : f.store.getRequest(id) };
    const result = await attestVerifier(review.id, { ...f.options, store });
    assert.equal(result.result, 'refused');
    assert.match(result.reason, /lane|model|metadata|independen/iu);
    assert.equal(f.writes.length, 0);
    assert.equal((await f.store.getRequest(review.id)).consumed, false);
  }
  const store = { ...f.store, getRequest: async (id) => {
    const request = await f.store.getRequest(id);
    return id === review.id ? { ...request, context: { ...request.context, mustDifferFrom: { lane: 'fake', model: 'gpt-6' } } } : request;
  } };
  const result = await attestVerifier(review.id, { ...f.options, store });
  assert.equal(result.result, 'refused');
  assert.match(result.reason, /lane|model|metadata|independen/iu);
  assert.equal(f.writes.length, 0);
  assert.equal((await f.store.getRequest(review.id)).consumed, false);
  assert.equal((await running.call()).result, 'written');
});

test('dispatch-uses-transport-metadata-not-result-json', async (t) => {
  const same = await fixture(t);
  const review = (await same.queue()).request;
  const refused = await dispatchReview(same, { lane: 'review', model: 'sonnet-6',
    rawMetadata: { lane: 'fake-gpt', model: 'gpt-6' } });
  assert.equal(refused.result, 'refused');
  assert.match(refused.reason, /lane|model|metadata|independen/iu);
  assert.equal((await same.store.getRequest(review.id)).consumed, false);
  assert.equal(fs.existsSync(resultPath(review.id, same.options.env)), false);
  assert.equal(same.writes.length, 0);

  const different = await fixture(t);
  await different.queue();
  const written = await dispatchReview(different, { lane: 'review', model: 'gpt-6',
    rawMetadata: { lane: 'builder', model: 'sonnet' } });
  assert.equal(written.result, 'written');
  assert.equal(written.verified.lane, 'review');
  assert.equal(written.verified.model, 'gpt-6');
  assert.equal(different.writes.length, 1);
});

test('plain-attest-and-cli-cannot-bypass-verifier-independence', async (t) => {
  const f = await fixture(t);
  const review = (await f.queue()).request;
  const running = await f.start(review);
  running.write({ lane: 'builder', model: 'sonnet' });
  assert.deepEqual(await attest(review.id, f.options),
    { result: 'refused', reason: 'verifier request: use attestVerifier' });
  assert.deepEqual(await attestMain([review.id], f.options),
    { result: 'refused', reason: 'verifier request: use attestVerifier' });
  assert.equal((await f.store.getRequest(review.id)).consumed, false);
  assert.equal(f.writes.length, 0);
  assert.match((await running.call()).reason, /independent/u);
  running.write({ lane: 'review', model: 'gpt-6' });
  assert.equal((await running.call()).result, 'written');
  assert.equal(f.writes.length, 1);
});

test('identifies-verifier-requests-for-attest-routing', async (t) => {
  const f = await fixture(t);
  const request = (await f.queue()).request;
  assert.equal(typeof verifier.isVerifierRequest, 'function');
  assert.equal(verifier.isVerifierRequest(request), true);
  assert.equal(verifier.isVerifierRequest(f.source), false);
  assert.equal(verifier.isVerifierRequest(null), false);
  assert.equal(verifier.isVerifierRequest({ kind: 'judge', promptRef: 'review',
    context: { gate: 'other-gate' } }), false);
});
