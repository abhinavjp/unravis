import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { createStore } from './store.mjs';
import { main as dispatch } from './dispatch.mjs';
import { conduct } from '../conduct/conduct.mjs';
import { plan } from '../conduct/planner.mjs';
import { judgeLaunchSpec } from '../attest/bundle.mjs';
import { resultPath } from '../attest/attest.mjs';
import { createHubClient, createHubTransport } from './transport-hub.mjs';

const base = 'a'.repeat(40), head = 'b'.repeat(40);
const pr = 'https://github.com/example/repo/pull/42';
const patch = 'diff --git a/docs/a b/docs/a\n--- a/docs/a\n+++ b/docs/a\n@@ -1 +1 @@\n-old\n+new\n';
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, index) => [name, String(index + 1).repeat(40)]));
const ok = (stdout = '') => ({ status: 0, stdout });
const check = 'git --no-optional-locks rev-parse --verify HEAD';

function fixture(t) {
  const root = fs.mkdtempSync(path.resolve(os.tmpdir(), 'dispatch-wiring-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, '.forge'));
  fs.mkdirSync(path.join(root, 'docs'));
  fs.writeFileSync(path.join(root, 'docs', 'BACKLOG.md'), '## Planned now\n- [ ] **BL-1** Check\n');
  const env = { LOCALAPPDATA: path.join(root, 'local'), FACTORY_THREAD_URL: 'https://example.test/thread/1',
    FACTORY_GITHUB_LOGIN: 'builder' };
  const local = path.join(env.LOCALAPPDATA, 'Unravis', 'factory');
  fs.mkdirSync(local, { recursive: true });
  fs.writeFileSync(path.join(local, 'config.json'), JSON.stringify({ worktreeRoot: path.join(local, 'worktrees') }));
  let clock = Date.parse('2025-12-10T12:00:00Z'), level = 2, disconnect = false;
  const now = () => clock;
  const store = createStore({ env, now });
  const events = [], launches = [];
  const pull = { html_url: pr, state: 'open', changed_files: 1,
    head: { sha: head, repo: { full_name: 'example/repo' } },
    base: { sha: base, ref: 'develop', repo: { full_name: 'example/repo' } } };
  const run = (command, args) => {
    if (command === 'git') {
      if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok(JSON.stringify({ level }));
      if (args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) return ok(JSON.stringify({ subject: { treeHash: hashes } }));
      if (args[0] === 'status') return ok();
      if (args[0] === 'rev-parse' && args[1]?.startsWith('HEAD:')) return ok(hashes[args[1].slice(5)]);
      if (args[0] === 'rev-parse' && args[1] === '--verify') return ok(base);
      return { status: 1 };
    }
    if (command === 'gh' && args[0] === 'repo') return ok(JSON.stringify({ nameWithOwner: 'example/repo' }));
    if (command === 'gh' && args[0] === 'api') {
      events.push('observe-pr');
      if (args.includes('-H')) return ok(patch);
      if (args[1].includes('/compare/')) return ok(JSON.stringify({ base_commit: { sha: base },
        merge_base_commit: { sha: base }, total_commits: 1, commits: [{ sha: head }], files: [{ patch }] }));
      return ok(JSON.stringify(pull));
    }
    throw new Error('unexpected command');
  };
  const transport = {
    beginCycle() {},
    canEnforce: async (spec) => { assert.deepEqual(spec, judgeLaunchSpec()); return true; },
    canImplement: async () => true,
    ready: async () => true,
    find: async (id) => { events.push('find'); return launches.find((job) => job.request.id === id)?.id ?? null; },
    async launch(args) {
      events.push('launch');
      assert.equal(args.authorize(), true);
      const id = `job-${launches.length + 1}`;
      launches.push({ ...args, id });
      if (disconnect) throw new Error('lost response');
      return id;
    },
    async poll(id) {
      events.push('poll');
      const request = launches.find((entry) => entry.id === id).request;
      if (request.kind !== 'implement') return { status: 'failed' };
      return { status: 'done', lane: 'builder', model: 'sonnet', result: {
        requestId: request.id, gate: request.context.gate, rev: request.context.rev,
        status: 'done', hubJobId: id, patch,
      } };
    },
  };
  const usage = () => ({ value: { label: 'proxy', pct5h: 10, pct7d: 20 }, observedAt: new Date(clock).toISOString() });
  const facts = () => ({ generatedAt: new Date(clock).toISOString(),
    git: { snapshots: [{ ref: 'origin/develop', items: {} }] },
    github: { value: { pulls: [], heads: {}, truncated: { pulls: false } } }, usage: usage() });
  const options = { root, env, run, store, transport, now, getUsage: async () => usage(),
    delay: async (ms) => { clock += ms; } };
  const pass = () => dispatch(['--root', root], options);
  return { root, env, local, store, run, events, launches, options, facts, usage, pass, pull,
    advance: (ms) => { clock += ms; }, disconnect: (value) => { disconnect = value; },
    level: (value) => { level = value; }, pause: () => fs.writeFileSync(path.join(local, 'PAUSE'), '') };
}

const failedRun = (id, now) => ({ schema: '1', head, testedHead: head, base,
  startedAt: new Date(now - 1000).toISOString(), runId: id, secs: 1, dirty: false, scope: 'full',
  verdict: 'fail', required: ['1'], steps: [{ id: '1', status: 'failed', secs: 1, logFile: 'fail.log' }],
  failing: { step: '1', class: 'lint', tail: ['failed'] } });

test('claude-action-becomes-request', async (t) => {
  const f = fixture(t);
  const time = f.options.now();
  const item = { item: 'item', stage: 'implement', links: { pr: 42 }, blockers: [], stages: {} };
  const pull = { number: 42, state: 'open', html_url: pr, head: { sha: head }, base: { ref: 'develop' } };
  const snapshot = f.facts();
  snapshot.git.snapshots.push({ ref: head, items: { item: { value: item } } });
  snapshot.git.snapshots[0].items.item = { value: item };
  snapshot.github.value.pulls = [pull];
  const dir = path.join(f.local, 'gate-logs');
  fs.mkdirSync(dir);
  const logfile = path.join(dir, 'run-1.log');
  fs.writeFileSync(logfile, `${'x'.repeat(9000)}\nfailure at file:1\n`);
  const failure = failedRun('run', time);
  failure.steps[0].logFile = logfile;
  snapshot.prepush = { result: failure, evidence: 'file:///gate.json' };
  const result = await conduct({ ...f.options, act: true, getFacts: async () => snapshot,
    getLedger: async () => [], getRounds: async () => [], getStarter: async () => ({ items: [] }),
    runActions: async () => [] });
  assert.ok(result.plan.some((entry) => entry.kind === 'claude' && entry.requestTemplate.promptRef === 'diagnose'));
  const [request] = await f.store.listRequests();
  assert.equal(request.kind, 'judge');
  assert.equal(request.context.cause.kind, 'failed-gate');
  assert.equal(request.context.rev, head);
  assert.match(request.context.logs[logfile], /^\[tail only\]/u);
  assert.match(request.context.logs[logfile], /failure at file:1/u);
  assert.equal((await f.pass()).result, 'failed');
  assert.equal(f.launches.length, 1);
  assert.match(f.launches[0].prompt, /Diagnose a failed gate/u);
  await conduct({ ...f.options, act: true, getFacts: async () => snapshot, getLedger: async () => [],
    getRounds: async () => [], getStarter: async () => ({ items: [] }), runActions: async () => [] });
  assert.equal((await f.store.listRequests()).length, 1);
  f.advance(11 * 60_000);
  snapshot.generatedAt = new Date(f.options.now()).toISOString();
  snapshot.usage = f.usage();
  failure.runId = 'run-2';
  failure.startedAt = new Date(f.options.now() - 1000).toISOString();
  const later = await conduct({ ...f.options, act: true, getFacts: async () => snapshot, getLedger: async () => [],
    getRounds: async () => [], getStarter: async () => ({ items: [] }), runActions: async () => [] });
  const requests = await f.store.listRequests();
  assert.equal(requests.length, 2);
  const retry = requests.find((entry) => entry.id !== request.id);
  assert.equal(retry.status, 'Queued');
  assert.equal(retry.context.diagnoseActionKey, request.actionKey);
  assert.equal(retry.context.gateResult.runId, 'run-2');
  assert.equal(later.results.filter((entry) => entry.result === 'queued').length, 1);
  assert.equal((await f.pass()).result, 'failed');
  assert.equal(f.launches.length, 2);
  await conduct({ ...f.options, act: true, getFacts: async () => snapshot, getLedger: async () => [],
    getRounds: async () => [], getStarter: async () => ({ items: [] }), runActions: async () => [] });
  assert.equal((await f.store.listRequests()).length, 2);
  f.advance(60_000);
  snapshot.generatedAt = new Date(f.options.now()).toISOString();
  snapshot.usage = f.usage();
  failure.runId = 'run-3';
  failure.startedAt = new Date(f.options.now() - 1000).toISOString();
  await conduct({ ...f.options, act: true, getFacts: async () => snapshot, getLedger: async () => [],
    getRounds: async () => [], getStarter: async () => ({ items: [] }), runActions: async () => [] });
  const third = (await f.store.listRequests()).find((entry) => entry.context?.gateResult?.runId === 'run-3');
  assert.equal(third.status, 'Queued');
  assert.equal((await f.pass()).result, 'wait');
  assert.match((await f.store.getRequest(third.id)).result.reason, /daily cap|cooldown/iu);
  assert.equal(f.launches.length, 2);
});

test('conductor rechecks active and terminal diagnosis keys after planning', async (t) => {
  for (const status of ['Queued', 'Working', 'Needs you', 'Waiting for usage', 'Done', 'Failed']) {
    const f = fixture(t);
    const key = JSON.stringify(['item', 'prepush', 'lint']);
    const context = { item: 'item', gate: 'prepush', class: 'lint', rev: head,
      gateResult: failedRun('old', f.options.now()), logs: { 'fail.log': 'failed' },
      cause: { kind: 'failed-gate', evidence: `prepush ${head}` } };
    const prior = await f.store.createRequest({ actionKey: key, kind: 'judge', promptRef: 'diagnose', context });
    if (status === 'Waiting for usage') await f.store.setStatus(prior.id, status);
    if (['Working', 'Needs you', 'Done', 'Failed'].includes(status)) {
      const claimed = await f.store.claim(prior.id, 60_000);
      if (status !== 'Working') await f.store.setStatus(prior.id, status, { token: claimed.lease.token });
    }
    const selected = { id: 'diagnosis', key, item: 'item', kind: 'claude', why: 'diagnose',
      since: new Date(f.options.now()).toISOString(), guard: { level: 2 }, evidence: [],
      requestTemplate: { kind: 'judge', promptRef: 'diagnose',
        context: { ...context, gateResult: failedRun('new', f.options.now()) } } };
    const options = { ...f.options, act: true, getFacts: async () => f.facts(), getLedger: async () => [],
      getRounds: async () => [], getStarter: async () => ({ items: [] }),
      makePlan: async () => [selected], runActions: async () => [] };
    const first = await conduct(options);
    const active = ['Queued', 'Working', 'Needs you', 'Waiting for usage'].includes(status);
    assert.equal((await f.store.listRequests()).length, active ? 1 : 2, status);
    assert.equal(first.results.filter((entry) => entry.result === 'queued').length, active ? 0 : 1, status);
    if (!active) {
      const retry = (await f.store.listRequests()).find((request) => request.id !== prior.id);
      assert.equal(retry.context.diagnoseActionKey, key);
      assert.equal(retry.context.gateResult.runId, 'new');
      assert.equal((await conduct(options)).results.filter((entry) => entry.result === 'queued').length, 0);
      assert.equal((await f.store.listRequests()).length, 2);
    }
  }
});

test('implement-result-queues-verifier', async (t) => {
  const f = fixture(t);
  const source = await f.store.createRequest({ actionKey: 'implement', kind: 'implement', promptRef: 'implement',
    context: { item: 'item', gate: 'implement', rev: base, packet: 'packet.md', writeScope: ['docs/a'],
      proof: 'node --test', cause: { kind: 'request', evidence: 'BL-1' }, starter: true,
      title: 'Improve docs', definitionOfDone: 'Document behavior' } });
  f.options.actor = async (request) => ({ result: 'done', requestId: request.id, pr, rev: head });
  const outcome = await f.pass();
  assert.equal(outcome.result, 'done');
  assert.equal(outcome.verification.result, 'queued');
  const review = outcome.verification.request;
  assert.equal(review.context.implementRequestId, source.id);
  assert.equal(review.context.rev, head);
  assert.deepEqual(review.context.mustDifferFrom, { lane: 'builder', model: 'sonnet' });
  assert.equal(review.context.diff.patch, patch);
  assert.ok(f.events.includes('observe-pr'));
  assert.equal((await f.store.listRequests()).length, 2);
});

test('batch-action-in-plan', () => {
  const f = { generatedAt: '2026-12-10T12:00:00.000Z',
    hub: { remote: { value: { truncated: false, duplicates: 0,
      jobs: Array.from({ length: 5 }, (_, i) => ({ id: i + 1, status: 'done',
        created: Date.parse('2026-12-08T00:00:00Z') / 1000, finished: Date.parse('2026-12-09T00:00:00Z') / 1000 })) } } } };
  const actions = plan(f, [], [], [], null, { wiring: true });
  const proposal = actions.find((entry) => entry.requestTemplate?.promptRef === 'hub-outcomes');
  assert.equal(proposal.kind, 'claude');
  assert.equal(proposal.guard.level, 2);
  assert.equal(proposal.requestTemplate.context.jobs.length, 5);
  f.hub.remote.value.truncated = true;
  assert.ok(!plan(f, [], [], [], null, { wiring: true }).some((entry) => entry.requestTemplate?.promptRef === 'hub-outcomes'));
});

test('preventive-action-in-plan', () => {
  const now = Date.parse('2026-12-10T12:00:00Z');
  const facts = { generatedAt: new Date(now).toISOString(),
    failureHistory: { item: 'factory-complete', historyComplete: true,
      history: ['a', 'b', 'c'].map((id) => ({ result: failedRun(id, now), evidence: `file:///${id}.json` })) } };
  const usage = { value: { label: 'proxy', pct5h: 10, pct7d: 20 }, observedAt: facts.generatedAt };
  const proposal = plan(facts, [], [], [], usage, { wiring: true })
    .find((entry) => entry.requestTemplate?.promptRef === 'propose-preventive-check');
  assert.equal(proposal.kind, 'claude');
  assert.equal(proposal.guard.level, 2);
  assert.deepEqual(proposal.requestTemplate.context.failureIds, ['a', 'b', 'c']);
  facts.failureHistory.historyComplete = false;
  assert.ok(!plan(facts, [], [], [], usage, { wiring: true })
    .some((entry) => entry.requestTemplate?.promptRef === 'propose-preventive-check'));
});

test('restart-runs-recovery-first', async (t) => {
  const f = fixture(t);
  const request = await f.store.createRequest({ actionKey: 'one', kind: 'judge', promptRef: 'spec',
    context: { item: 'item', gate: 'spec-complete', rev: head, evidence: 'facts',
      cause: { kind: 'request', evidence: 'BL-1' } } });
  f.disconnect(true);
  assert.equal((await f.pass()).reason, 'submission outcome unknown');
  f.disconnect(false);
  f.advance(60_001);
  f.events.length = 0;
  assert.equal((await f.pass()).result, 'failed');
  assert.equal(f.launches.length, 1);
  assert.equal(f.events[0], 'find');
  assert.equal(f.events.at(-1), 'poll');
  assert.ok(!f.events.includes('launch'));
  assert.equal((await f.store.getRequest(request.id)).jobId, 'job-1');
});

test('no-launch-without-visible-cause', async (t) => {
  const f = fixture(t);
  await f.store.createRequest({ actionKey: 'missing', kind: 'judge', promptRef: 'spec',
    context: { item: 'item', gate: 'spec-complete', rev: head, evidence: 'facts' } });
  assert.match((await f.pass()).reason, /no visible cause/u);
  assert.equal(f.launches.length, 0);
});

test('judge-classes-routed', async (t) => {
  const headings = { spec: 'Prepare a specification', plan: 'Prepare a plan', review: 'Review a pull request',
    diagnosis: 'Diagnose a failed gate', 'round-prep': 'Prepare a decision round' };
  for (const [kind, title] of Object.entries(headings)) {
    const f = fixture(t);
    const context = { item: 'item', gate: 'spec-complete', rev: head, evidence: 'facts',
      diff: { base, head, patch }, gateResult: failedRun('run', f.options.now()), logs: { 'fail.log': 'failed' },
      cause: { kind: 'request', evidence: 'BL-1' } };
    await f.store.createRequest({ actionKey: kind, kind: 'judge', promptRef: kind, context });
    assert.equal((await f.pass()).result, 'failed', kind);
    assert.equal(f.launches.length, 1, kind);
    assert.ok(f.launches[0].prompt.includes(title), kind);
    assert.deepEqual(f.launches[0].spec, judgeLaunchSpec());
  }
});

test('check-request-routed-to-transport-b', async (t) => {
  const f = fixture(t);
  let calls = 0;
  f.options.pcTransport = { kind: 'pc', canEnforce: async (spec) => spec.readOnly && spec.windowsHide,
    run: async (spec) => { calls++; assert.equal(spec.authorize(), true); return { status: 0, stdout: `${head}\n`, stderr: '' }; } };
  const request = await f.store.createRequest({ actionKey: 'check', kind: 'check', promptRef: 'check',
    context: { item: 'item', gate: 'check', rev: head, check, backlog: 'BL-1',
      cause: { kind: 'request', evidence: 'BL-1' } } });
  const outcome = await f.pass();
  assert.equal(outcome.result, 'done');
  assert.equal(calls, 1);
  assert.equal(f.launches.length, 0);
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
  assert.equal(JSON.parse(fs.readFileSync(outcome.evidence.path, 'utf8')).rev, head);
  assert.equal((await f.pass()).result, 'wait');
  assert.equal(calls, 1);
});

test('recovery-not-run-while-paused', async (t) => {
  const f = fixture(t);
  await f.store.createRequest({ actionKey: 'paused', kind: 'judge', promptRef: 'spec',
    context: { item: 'item', gate: 'spec-complete', rev: head, evidence: 'facts',
      cause: { kind: 'request', evidence: 'BL-1' } } });
  f.pause();
  assert.equal((await f.pass()).reason, 'paused');
  assert.deepEqual(f.events, []);
  assert.equal(f.launches.length, 0);
});

test('conductor-reads-history-and-keeps-proposals-unsubmitted', async (t) => {
  const f = fixture(t);
  const dir = path.join(f.local, 'gate-history');
  fs.mkdirSync(dir);
  for (const id of ['a', 'b', 'c']) fs.writeFileSync(path.join(dir, `${id}.json`),
    JSON.stringify(failedRun(id, f.options.now())));
  const facts = f.facts();
  facts.hub = { remote: { value: { truncated: false, duplicates: 0,
    jobs: Array.from({ length: 5 }, (_, i) => ({ id: i + 1, status: 'done',
      created: (f.options.now() - 2 * 86400000) / 1000, finished: (f.options.now() - 86400000) / 1000 })) } } };
  const options = { ...f.options, act: true, getFacts: async () => facts, getLedger: async () => [],
    getRounds: async () => [], getStarter: async () => ({ items: [] }), runActions: async () => [] };
  const result = await conduct(options);
  assert.ok(result.plan.some((entry) => entry.requestTemplate?.promptRef === 'hub-outcomes'));
  assert.ok(result.plan.some((entry) => entry.requestTemplate?.promptRef === 'propose-preventive-check'));
  assert.deepEqual(await f.store.listRequests(), []);
  f.level(1);
  assert.deepEqual((await conduct(options)).results, []);
  assert.deepEqual(await f.store.listRequests(), []);
});

test('verifier-handoff-retries-after-pr-observation-fails', async (t) => {
  const f = fixture(t);
  const source = await f.store.createRequest({ actionKey: 'implement-retry', kind: 'implement', promptRef: 'implement',
    context: { item: 'item', gate: 'implement', rev: base, packet: 'packet.md', writeScope: ['docs/a'],
      proof: 'node --test', cause: { kind: 'request', evidence: 'BL-1' }, starter: true,
      title: 'Improve docs', definitionOfDone: 'Document behavior' } });
  f.options.actor = async (request) => ({ result: 'done', requestId: request.id, pr, rev: head });
  f.options.getVerifierFacts = async () => null;
  const outcome = await f.pass();
  assert.equal(outcome.result, 'done');
  assert.equal(outcome.verification.result, 'wait');
  assert.equal((await f.store.listRequests()).length, 1);
  delete f.options.getVerifierFacts;
  await f.pass();
  const requests = await f.store.listRequests();
  assert.equal(requests.length, 2);
  assert.equal(requests.find((entry) => entry.kind === 'judge').context.implementRequestId, source.id);
  assert.equal(f.launches.length, 1);
});

test('verifier recovery observes at most five recent completions per pass', async (t) => {
  const f = fixture(t);
  const day = 24 * 60 * 60_000;
  const ages = [0, day, 2 * day, 3 * day, 4 * day, 5 * day, 7 * day, 7 * day + 1, -1];
  const sources = [];
  for (const [index, age] of ages.entries()) {
    const queued = await f.store.createRequest({ actionKey: `source-${index}`, kind: 'implement',
      context: { item: `item-${index}`, rev: base } });
    const claimed = await f.store.claim(queued.id, 60_000);
    sources.push(await f.store.setStatus(queued.id, 'Done', { token: claimed.lease.token,
      result: { actor: { result: 'done', pr, rev: head }, finishedAt: new Date(f.options.now() - age).toISOString() } }));
  }
  const seen = [];
  f.options.getVerifierFacts = async (source) => { seen.push(source.id); return null; };
  await f.pass();
  assert.equal(seen.length, 5);
  assert.ok(seen.every((id) => sources.slice(0, 7).some((source) => source.id === id)));
  const first = [...seen];
  seen.length = 0;
  await f.pass();
  assert.equal(seen.length, 5);
  assert.ok(seen.every((id) => sources.slice(0, 7).some((source) => source.id === id)));
  assert.deepEqual(new Set([...first, ...seen]), new Set(sources.slice(0, 7).map((source) => source.id)));
  f.advance(8 * day);
  seen.length = 0;
  await f.pass();
  assert.deepEqual(seen, []);
});

test('immediate handoff shares the five-observation recovery budget', async (t) => {
  const f = fixture(t);
  for (let i = 0; i < 5; i++) {
    const source = await f.store.createRequest({ actionKey: `older-${i}`, kind: 'implement',
      context: { item: `older-${i}`, rev: base } });
    const claimed = await f.store.claim(source.id, 60_000);
    await f.store.setStatus(source.id, 'Done', { token: claimed.lease.token,
      result: { actor: { result: 'done', pr, rev: head }, finishedAt: new Date(f.options.now()).toISOString() } });
  }
  const source = await f.store.createRequest({ actionKey: 'current', kind: 'implement', promptRef: 'implement',
    context: { item: 'item', gate: 'implement', rev: base, packet: 'packet.md', writeScope: ['docs/a'],
      proof: 'node --test', cause: { kind: 'request', evidence: 'BL-1' }, starter: true,
      title: 'Improve docs', definitionOfDone: 'Document behavior' } });
  f.options.actor = async (request) => ({ result: 'done', requestId: request.id, pr, rev: head });
  const seen = [];
  f.options.getVerifierFacts = async (record) => { seen.push(record.id); return null; };
  const outcome = await f.pass();
  assert.equal(outcome.result, 'done');
  assert.equal(outcome.verification.reason, 'verifier observation deferred');
  assert.equal(seen.length, 5);
  assert.ok(!seen.includes(source.id));
  await f.pass();
  assert.ok(seen.includes(source.id));
});

test('default PR observer is bounded at its full API call cost', async (t) => {
  const f = fixture(t);
  for (let i = 0; i < 7; i++) {
    const source = await f.store.createRequest({ actionKey: `observer-${i}`, kind: 'implement',
      context: { item: `item-${i}`, rev: base } });
    const claimed = await f.store.claim(source.id, 60_000);
    await f.store.setStatus(source.id, 'Done', { token: claimed.lease.token,
      result: { actor: { result: 'done', pr, rev: head }, finishedAt: new Date(f.options.now()).toISOString() } });
  }
  await f.pass();
  assert.equal(f.events.filter((event) => event === 'observe-pr').length, 20);
  assert.equal((await f.store.listRequests()).filter((request) => request.context.noVerifier).length, 5);
  await f.pass();
  assert.equal(f.events.filter((event) => event === 'observe-pr').length, 28);
  assert.equal((await f.store.listRequests()).filter((request) => request.context.noVerifier).length, 7);
  await f.pass();
  assert.equal(f.events.filter((event) => event === 'observe-pr').length, 28);
});

test('losing authority during observation does not terminally mark a request', async (t) => {
  const f = fixture(t);
  const source = await f.store.createRequest({ actionKey: 'source-authority', kind: 'implement', promptRef: 'implement',
    context: { item: 'item', gate: 'implement', rev: base, packet: 'packet.md', writeScope: ['docs/a'],
      proof: 'node --test', cause: { kind: 'request', evidence: 'BL-1' }, starter: true,
      title: 'Improve docs', definitionOfDone: 'Document behavior' } });
  f.options.actor = async (request) => ({ result: 'done', requestId: request.id, pr, rev: head });
  f.options.getVerifierFacts = async () => { f.level(1); return { closed: true }; };
  const outcome = await f.pass();
  assert.equal(outcome.verification.reason, 'authority unavailable');
  assert.equal((await f.store.getRequest(source.id)).context.noVerifier, undefined);
  f.level(2);
  delete f.options.getVerifierFacts;
  await f.pass();
  assert.ok((await f.store.listRequests()).some((entry) => entry.context?.implementRequestId === source.id));
});

test('closed PR and refused verifier are terminal observations', async (t) => {
  for (const mode of ['closed', 'merged', 'refused']) {
    const f = fixture(t);
    const source = await f.store.createRequest({ actionKey: `source-${mode}`, kind: 'implement', promptRef: 'implement',
      context: { item: 'item', gate: 'implement', rev: base, packet: 'packet.md', writeScope: ['docs/a'],
        proof: 'node --test', cause: { kind: 'request', evidence: 'BL-1' }, starter: true,
        title: 'Improve docs', definitionOfDone: 'Document behavior' } });
    f.options.actor = async (request) => ({ result: 'done', requestId: request.id, pr, rev: head });
    if (mode === 'closed') f.pull.state = 'closed';
    if (mode === 'merged') f.pull.merged = true;
    let observations = 0;
    if (mode === 'refused') f.options.getVerifierFacts = async () => {
      observations++;
      return { pull: { url: pr, state: 'open', head }, diff: { base, head, patch: 'bad' }, complete: true };
    };
    const outcome = await f.pass();
    assert.equal(outcome.verification.result, 'refused');
    const saved = await f.store.getRequest(source.id);
    assert.equal(saved.context.noVerifier.reason,
      mode === 'refused' ? 'PR head or complete diff unavailable' : 'PR closed or merged');
    assert.equal((await f.store.listRequests()).length, 1);
    const calls = f.events.filter((event) => event === 'observe-pr').length;
    for (let i = 0; i < 3; i++) await f.pass();
    assert.equal(f.events.filter((event) => event === 'observe-pr').length, calls);
    assert.equal(observations, mode === 'refused' ? 1 : 0);
    assert.equal(f.launches.length, 1);
  }
});

test('verifier-result-uses-independent-handoff', async (t) => {
  const f = fixture(t);
  await f.store.createRequest({ actionKey: 'builder', kind: 'implement', promptRef: 'implement',
    context: { item: 'item', gate: 'implement', rev: base, packet: 'packet.md', writeScope: ['docs/a'],
      proof: 'node --test', cause: { kind: 'request', evidence: 'BL-1' }, starter: true,
      title: 'Improve docs', definitionOfDone: 'Document behavior' } });
  f.options.actor = async (request) => ({ result: 'done', requestId: request.id, pr, rev: head });
  const review = (await f.pass()).verification.request;
  f.options.handoff = async () => { throw new Error('ordinary handoff must not be used'); };
  f.options.transport.poll = async (id) => {
    const artifact = JSON.stringify({ rev: head, findings: [] });
    const dir = path.dirname(resultPath(review.id, f.env));
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'findings.json'), artifact);
    return { status: 'done', lane: 'builder', model: 'sonnet', result: {
      requestId: review.id, gate: 'merge-sentinel', rev: head, status: 'done', hubJobId: id,
      attests: ['merge-sentinel'], artifacts: [{ path: 'findings.json',
        sha256: createHash('sha256').update(artifact).digest('hex') }],
    } };
  };
  const outcome = await f.pass();
  assert.equal(outcome.result, 'refused');
  assert.match(outcome.reason, /independent/u);
  assert.equal((await f.store.getRequest(review.id)).consumed, false);
  assert.equal(fs.existsSync(resultPath(review.id, f.env)), false);
});

test('no independent lane fails once, including expired submission recovery', async (t) => {
  for (const expired of [false, true]) {
    const f = fixture(t);
    await f.store.createRequest({ actionKey: 'builder', kind: 'implement', promptRef: 'implement',
      context: { item: 'item', gate: 'implement', rev: base, packet: 'packet.md', writeScope: ['docs/a'],
        proof: 'node --test', cause: { kind: 'request', evidence: 'BL-1' }, starter: true,
        title: 'Improve docs', definitionOfDone: 'Document behavior' } });
    f.options.actor = async (request) => ({ result: 'done', requestId: request.id, pr, rev: head });
    const review = (await f.pass()).verification.request;
    const credentials = path.join(f.root, 'hub.env');
    fs.writeFileSync(credentials, 'CLOUD_HUB_URL=https://hub.invalid\nCLOUD_HUB_TOKEN=fixture\n');
    Object.assign(f.env, { HUB_ENV: credentials, FACTORY_HUB_ALLOWED_LANES: 'droid-sonnet-5,droid-sonnet-6',
      FACTORY_HUB_JUDGE_LANE: 'droid-sonnet-5,droid-sonnet-6' });
    const real = createHubClient({ env: f.env, root: f.root });
    let attempts = 0;
    const client = { ...real, canEnforce: async () => true,
      listJobs: async () => ({ complete: true, jobs: [{ id: 'prior', title: `FACTORY-REF: ${'f'.repeat(64)}` }] }),
      submit: async (args) => { attempts++; return real.submit(args); } };
    f.options.transport = createHubTransport({ client });
    if (expired) {
      const claimed = await f.store.claim(review.id, 60_000);
      await f.store.markSubmitting(review.id, claimed.lease.token);
      fs.appendFileSync(path.join(f.local, 'dispatch-starts.jsonl'), `${JSON.stringify({
        id: review.id, actionKey: review.actionKey, kind: review.kind, context: { item: 'item', gate: 'merge-sentinel' },
        startedAt: f.options.now(),
      })}\n`);
      f.advance(60_001);
    }
    assert.deepEqual(await f.pass(), { result: 'refused', reason: 'no independent lane' });
    assert.equal((await f.store.getRequest(review.id)).status, 'Failed');
    assert.equal((await f.store.getRequest(review.id)).result.reason, 'no independent lane');
    for (let i = 0; i < 5; i++) {
      f.advance(60_001);
      await f.pass();
    }
    assert.equal(attempts, 1);
    assert.equal(f.launches.length, 1);
  }
});

test('check-without-pc-transport-waits', async (t) => {
  const f = fixture(t);
  const request = await f.store.createRequest({ actionKey: 'check-no-pc', kind: 'check', promptRef: 'check',
    context: { item: 'item', gate: 'check', rev: head, check, backlog: 'BL-1',
      cause: { kind: 'request', evidence: 'BL-1' } } });
  assert.equal((await f.pass()).result, 'wait');
  assert.equal((await f.store.getRequest(request.id)).result.reason, 'PC transport unavailable');
  assert.equal(f.launches.length, 0);
});

test('unknown-cause-and-level-one-never-launch', async (t) => {
  const f = fixture(t);
  await f.store.createRequest({ actionKey: 'unknown', kind: 'judge', promptRef: 'spec',
    context: { item: 'item', gate: 'spec-complete', rev: head, evidence: 'facts',
      cause: { kind: 'request', evidence: 'unknown' } } });
  assert.match((await f.pass()).reason, /no visible cause/u);
  f.level(1);
  assert.match((await f.pass()).reason, /below level 2/u);
  assert.equal(f.launches.length, 0);
});

test('level zero neither queues nor dispatches wired actions', async (t) => {
  const f = fixture(t);
  const request = await f.store.createRequest({ actionKey: 'already-queued', kind: 'judge', promptRef: 'spec',
    context: { item: 'item', gate: 'spec-complete', rev: head, evidence: 'facts',
      cause: { kind: 'request', evidence: 'BL-1' } } });
  f.level(0);
  const before = await f.store.getRequest(request.id);
  const selected = { id: 'diagnosis', key: 'diagnosis', kind: 'claude', item: 'item', why: 'diagnose',
    since: new Date(f.options.now()).toISOString(), guard: { level: 2 }, evidence: [],
    requestTemplate: { kind: 'judge', promptRef: 'diagnose', context: { item: 'item', gate: 'prepush',
      class: 'lint', rev: head, gateResult: failedRun('new', f.options.now()), logs: { 'fail.log': 'failed' } } } };
  const outcome = await conduct({ ...f.options, act: true, getFacts: async () => f.facts(),
    getLedger: async () => [], getRounds: async () => [], getStarter: async () => ({ items: [] }),
    makePlan: async () => [selected], runActions: async () => [] });
  assert.equal(outcome.results.length, 0);
  assert.match((await f.pass()).reason, /below level 2/u);
  assert.deepEqual(await f.store.listRequests(), [before]);
  assert.equal(f.launches.length, 0);
});
