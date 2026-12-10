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
  return { root, env, local, store, run, events, launches, options, facts, usage, pass,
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
