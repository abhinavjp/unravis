import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { execFile, execFileSync } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { promisify } from 'node:util';
import { attest, resultPath } from '../attest/attest.mjs';
import { judgeLaunchSpec } from '../attest/bundle.mjs';
import { createStore } from './store.mjs';
import { dispatch, main } from './dispatch.mjs';
import { createHubClient, createHubTransport } from './transport-hub.mjs';

const rev = 'a'.repeat(40);
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, index) => [name, String(index + 1).repeat(40)]));
const ok = (stdout = '') => ({ status: 0, stdout });

async function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-dispatch-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, '.forge'));
  const env = { LOCALAPPDATA: root };
  let clock = Date.parse('2026-12-09T12:00:00Z');
  let level = 2;
  const now = () => clock;
  const store = createStore({ env, now });
  const run = (command, args) => {
    if (command === 'git') {
      if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok(JSON.stringify({ level }));
      if (args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) return ok(JSON.stringify({ subject: { treeHash: hashes } }));
      if (args[0] === 'status') return ok();
      if (args[0] === 'rev-parse') return ok(`${hashes[args[1].slice(5)]}\n`);
      return { status: 1, stdout: '' };
    }
    assert.equal(command, 'gh');
    return args.includes('POST') ? ok('{}') : ok('[[]]');
  };
  // TSK-12.1 supplies the judge templates. This fixture has the same declared
  // facts and uses the real filler until that dependent task is merged.
  const read = fs.readFileSync;
  t.mock.method(fs, 'readFileSync', (file, ...args) => {
    if (file instanceof URL && file.pathname.endsWith('/actions/review.md')) {
      return '<!-- factory-required: actionKey, item, rev -->\nAction {{actionKey}} item {{item}} rev {{rev}}\n';
    }
    return read(file, ...args);
  });
  const submissions = [];
  const polls = [];
  let beforeSubmit = async () => {};
  let onPoll;
  // A real previously listed factory job proves that this fixture's hub list
  // exposes the first prompt line, even before the new job is submitted.
  const jobs = [{ id: 'prior', title: `FACTORY-REF: ${'f'.repeat(64)}` }];
  const client = {
    listJobs: async () => ({ complete: true, jobs: [...jobs] }),
    canEnforce: async (spec) => JSON.stringify(spec) === JSON.stringify(judgeLaunchSpec()),
    canImplement: async () => true,
    async submit(payload) {
      submissions.push(payload);
      const id = `job-${submissions.length}`;
      jobs.push({ id, prompt: payload.prompt });
      await beforeSubmit(payload);
      const file = resultPath(payload.request.id, env);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(path.join(path.dirname(file), 'evidence.txt'), 'evidence');
      return id;
    },
    async poll(id) {
      polls.push(id);
      const current = await store.getRequest(submissions[Number(id.slice(4)) - 1].request.id);
      assert.equal(current.jobId, id);
      if (onPoll) return onPoll(current);
      return {
        status: 'done', lane: 'review', model: 'opus',
        result: { requestId: current.id, gate: current.context.gate, rev, status: 'done',
          attests: [current.context.gate], artifacts: [{ path: 'evidence.txt',
            sha256: createHash('sha256').update('evidence').digest('hex') }],
          hubJobId: id },
      };
    },
  };
  const transport = createHubTransport({ client });
  const options = {
    root, env, run, store, transport, now,
    getUsage: async () => ({ value: { label: 'proxy', pct5h: 25, pct7d: 25 }, observedAt: new Date(clock).toISOString() }),
    delay: async (ms) => { clock += ms; },
  };
  const enqueue = (changes = {}) => store.createRequest({
    actionKey: 'item/review', kind: 'judge', promptRef: 'review',
    context: { item: 'item', gate: 'goal-recorded', rev, cause: { kind: 'pull-request', evidence: 'pr/42' } },
    ...changes,
  });
  return { root, env, store, client, transport, options, enqueue, submissions, polls, jobs,
    advance: (ms) => { clock += ms; }, level: (value) => { level = value; },
    beforeSubmit: (fn) => { beforeSubmit = fn; }, onPoll: (fn) => { onPoll = fn; },
    pause: () => { fs.mkdirSync(path.join(root, 'Unravis', 'factory'), { recursive: true }); fs.writeFileSync(path.join(root, 'Unravis', 'factory', 'PAUSE'), ''); } };
}

test('job-id-recorded-before-poll', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  assert.equal((await dispatch(f.options)).result, 'written');
  assert.deepEqual(f.polls, ['job-1']);
  const saved = await f.store.getRequest(request.id);
  assert.equal(saved.jobId, 'job-1');
  assert.equal(saved.status, 'Done');
});

test('crash-after-submit-no-second-job', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  f.beforeSubmit(async () => { throw new Error('connection lost after acceptance'); });
  assert.equal((await dispatch(f.options)).reason, 'submission outcome unknown');
  assert.equal((await f.store.getRequest(request.id)).state, 'submitting');
  f.advance(60_001);
  f.onPoll(async () => ({ status: 'failed' }));
  assert.equal((await dispatch(f.options)).reason, 'hub job failed');
  assert.equal(f.submissions.length, 1);
  assert.equal((await f.store.getRequest(request.id)).jobId, 'job-1');
});

test('result-handed-to-attest', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  const outcome = await dispatch(f.options);
  assert.equal(outcome.result, 'written');
  assert.equal((await f.store.getRequest(request.id)).consumed, true);
  assert.equal(outcome.verified.requestId, request.id);
});

test('paused-no-launch', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  f.pause();
  assert.equal((await dispatch(f.options)).reason, 'paused');
  assert.equal(f.submissions.length, 0);
  assert.equal((await f.store.getRequest(request.id)).status, 'Queued');
});

test('level-below-2-no-launch', async (t) => {
  const f = await fixture(t);
  await f.enqueue();
  f.level(1);
  assert.match((await dispatch(f.options)).reason, /below level 2/u);
  assert.equal(f.submissions.length, 0);
});

test('downgrade-cancels-queued', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  const original = f.client.canEnforce;
  f.client.canEnforce = async (spec) => { f.level(1); return original(spec); };
  assert.match((await dispatch(f.options)).reason, /below level 2/u);
  const saved = await f.store.getRequest(request.id);
  assert.equal(saved.status, 'Failed');
  assert.equal(saved.result.reason, 'cancelled-by-level');
  assert.equal(f.submissions.length, 0);
});

test('judge-launched-with-spec', async (t) => {
  const f = await fixture(t);
  await f.enqueue();
  assert.equal((await dispatch(f.options)).result, 'written');
  assert.deepEqual(f.submissions[0].spec, judgeLaunchSpec());
  const second = await fixture(t);
  await second.enqueue();
  second.client.canEnforce = () => false;
  await dispatch(second.options);
  assert.equal(second.submissions.length, 0);
});

test('timeout-is-failed', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  f.onPoll(async () => ({ status: 'running' }));
  const delays = [];
  const outcome = await dispatch({ ...f.options, capMs: 3500, delay: async (ms) => { delays.push(ms); f.advance(ms); } });
  assert.deepEqual(delays, [1000, 2000, 500]);
  assert.equal(outcome.reason, 'timeout');
  const saved = await f.store.getRequest(request.id);
  assert.equal(saved.status, 'Failed');
  assert.equal(saved.result.reason, 'timeout');
});

test('job-prompt-starts-with-client-ref', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  await dispatch(f.options);
  assert.equal(f.submissions[0].prompt.split('\n')[0], `FACTORY-REF: ${request.id}`);
  const other = await fixture(t);
  await other.enqueue();
  other.jobs.length = 0;
  assert.equal((await dispatch(other.options)).result, 'wait');
  assert.equal(other.submissions.length, 0);
});

test('result-signed-before-attest', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  let seen = false;
  const handoff = async (id, options) => {
    const signed = JSON.parse(fs.readFileSync(options.file, 'utf8'));
    assert.equal(id, request.id);
    assert.equal(f.store.verify(signed), true);
    assert.equal(signed.lane, 'review');
    assert.equal(signed.model, 'opus');
    seen = true;
    return attest(id, options);
  };
  assert.equal((await dispatch({ ...f.options, handoff })).result, 'written');
  assert.equal(seen, true);
});

test('request-without-visible-cause-refused', async (t) => {
  const f = await fixture(t);
  await f.enqueue({ context: { item: 'item', gate: 'merge-sentinel', rev } });
  assert.equal((await dispatch(f.options)).reason, 'request has no visible cause');
  assert.equal(f.submissions.length, 0);
});

test('two-dispatchers-one-claim', async (t) => {
  const f = await fixture(t);
  await f.enqueue();
  let release;
  let submitted;
  const ready = new Promise((resolve) => { submitted = resolve; });
  f.beforeSubmit(async () => { submitted(); await new Promise((resolve) => { release = resolve; }); });
  const first = dispatch(f.options);
  await ready;
  assert.equal((await dispatch(f.options)).reason, 'dispatcher busy');
  release();
  assert.equal((await first).result, 'written');
  assert.equal(f.submissions.length, 1);
});

test('guard-and-history-block-unsafe-launches', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  const high = { ...f.options, getUsage: async () => ({ value: { label: 'proxy', pct5h: 90, pct7d: 0 },
    observedAt: new Date(f.options.now()).toISOString() }) };
  assert.equal((await dispatch(high)).result, 'wait');
  assert.equal((await f.store.getRequest(request.id)).result.decision, 'wait');
  assert.equal(f.submissions.length, 0);
  assert.equal((await dispatch(f.options)).result, 'written');
  await f.enqueue({ actionKey: 'item/review-2' });
  assert.equal((await dispatch(f.options)).result, 'written');
  const another = await f.enqueue({ actionKey: 'item/review-3' });
  assert.equal((await dispatch(f.options)).result, 'wait');
  assert.equal((await f.store.getRequest(another.id)).result.reason, 'Daily cap reached for this item and gate class');
});

test('capacity-and-item-locks-are-enforced', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  const other = await f.store.createRequest({ actionKey: 'other', kind: 'judge', context: { item: ' ITEM ' } });
  await f.store.claim(other.id, 60_000);
  await dispatch(f.options);
  assert.match((await f.store.getRequest(request.id)).result.reason, /already running/u);
  for (const item of ['second', 'third']) {
    const queued = await f.store.createRequest({ actionKey: item, kind: 'judge', context: { item } });
    await f.store.claim(queued.id, 60_000);
  }
  await dispatch(f.options);
  assert.match((await f.store.getRequest(request.id)).result.reason, /parallel job cap/iu);
  assert.equal(f.submissions.length, 0);
});

test('usage-is-rechecked-before-claim', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  let reads = 0;
  const getUsage = async () => ({ value: { label: 'proxy', pct5h: ++reads === 1 ? 20 : 90, pct7d: 10 },
    observedAt: new Date(f.options.now()).toISOString() });
  assert.equal((await dispatch({ ...f.options, getUsage })).result, 'wait');
  assert.equal((await f.store.getRequest(request.id)).status, 'Waiting for usage');
  assert.equal(f.submissions.length, 0);
});

test('dispatcher-never-starts-above-guard-over-1000-trials', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  let seed = 23;
  const random = () => { seed = (seed * 1664525 + 1013904223) >>> 0; return seed / 0x100000000; };
  let usage;
  const getUsage = async () => ({ value: { label: 'proxy', ...usage }, observedAt: new Date(f.options.now()).toISOString() });
  for (let i = 0; i < 1000; i++) {
    const limited = 90 + random() * 10;
    const other = random() * 100;
    usage = i % 2 ? { pct5h: limited, pct7d: other } : { pct5h: other, pct7d: limited };
    assert.equal((await dispatch({ ...f.options, getUsage })).result, 'wait');
  }
  assert.equal(f.submissions.length, 0);
  assert.equal((await f.store.getRequest(request.id)).status, 'Waiting for usage');
});

test('authority-rechecked-at-submit-boundary', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  let checks = 0;
  f.client.canEnforce = async () => { if (++checks === 2) f.level(1); return true; };
  assert.match((await dispatch(f.options)).reason, /below level 2/u);
  assert.equal(f.submissions.length, 0);
  assert.equal((await f.store.getRequest(request.id)).result.reason, 'cancelled-by-level');
});

test('restart-resumes-recorded-job', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  f.onPoll(async () => { throw new Error('offline'); });
  assert.equal((await dispatch(f.options)).reason, 'hub unavailable');
  assert.equal((await f.store.getRequest(request.id)).jobId, 'job-1');
  f.advance(60_001);
  f.onPoll(async () => ({ status: 'failed' }));
  assert.equal((await dispatch(f.options)).reason, 'hub job failed');
  assert.equal(f.submissions.length, 1);
});

test('restart-before-submission-resumes-once', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  assert.ok(await f.store.claim(request.id, 60_000));
  f.advance(60_001);
  assert.equal((await dispatch(f.options)).result, 'written');
  assert.equal(f.submissions.length, 1);
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
});

test('incomplete-lists-and-stock-sandbox-fail-closed', async (t) => {
  const f = await fixture(t);
  await f.enqueue();
  f.client.listJobs = async () => ({ complete: false, jobs: f.jobs });
  await dispatch(f.options);
  assert.equal(f.submissions.length, 0);
  assert.equal(await createHubClient({ env: f.env }).canEnforce(judgeLaunchSpec()), false);
  assert.equal((await main(['--help'])).help, 'Usage: factory dispatch [--root <dir>]');
});

test('implementation-patch-is-signed-not-attested', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue({ actionKey: 'item/implement', kind: 'implement', promptRef: 'implement',
    context: { item: 'item', rev, packet: 'packet.md', writeScope: ['src/a.js'], proof: 'node --test',
      cause: { kind: 'request', evidence: 'direction/1' } } });
  let capability;
  f.client.canImplement = async (spec) => { capability = spec; return true; };
  f.onPoll(async (current) => ({ status: 'done', lane: 'implement', model: 'sonnet',
    result: { requestId: current.id, rev, status: 'done', hubJobId: 'job-1', patch: 'diff --git a/src/a.js b/src/a.js\n' } }));
  const outcome = await dispatch(f.options);
  assert.deepEqual(outcome, { result: 'done', verification: 'pending', requestId: request.id });
  assert.deepEqual(capability, { executor: 'hub-delegate', worktree: 'isolated', network: false,
    secrets: false, push: false, merge: false });
  assert.match(f.submissions[0].prompt, /Use hub-delegate/u);
  assert.doesNotMatch(f.submissions[0].prompt, /then\s+push and open/u);
  assert.match(f.submissions[0].prompt, /Do not push/u);
  const saved = await f.store.getRequest(request.id);
  assert.equal(saved.status, 'Done');
  assert.equal(saved.consumed, false);
  assert.equal(f.store.verify(saved.result), true);
  assert.match(saved.result.patch, /^diff --git/u);
});

const implementation = (changes = {}) => ({ actionKey: 'item/implement', kind: 'implement', promptRef: 'implement',
  context: { item: 'item', rev, packet: 'packet.md', writeScope: ['src/a.js'], proof: 'node --test',
    cause: { kind: 'request', evidence: 'direction/1' } }, ...changes });

test('real-client-uploads-commit-bundle-and-submits', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hub-client-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const creds = path.join(dir, 'hub.env');
  const git = (...args) => execFileSync('git', args, { cwd: process.cwd(), encoding: 'utf8' }).trim();
  const revision = git('rev-parse', 'HEAD');
  const id = 'a'.repeat(64);
  const request = { id, kind: 'implement', context: { rev: revision } };
  let bundle;
  let posted;
  let lists = 0;
  const server = http.createServer(async (req, res) => {
    const route = new URL(req.url, 'http://localhost');
    const chunks = [];
    for await (const chunk of req) chunks.push(chunk);
    assert.equal(req.headers.authorization, 'Bearer private-test-token');
    res.setHeader('Content-Type', 'application/json');
    if (route.pathname === '/api/jobs' && req.method === 'GET') {
      lists++;
      res.end(JSON.stringify({ items: posted ? [{ id: 41, owner: 'claude-code', prompt: posted.prompt }] : [] }));
      return;
    }
    if (route.pathname === '/api/uploads') {
      assert.equal(req.headers['content-type'], 'application/octet-stream');
      bundle = Buffer.concat(chunks);
      res.end(JSON.stringify({ id: 'upload-1' }));
      return;
    }
    assert.equal(route.pathname, '/api/jobs');
    posted = JSON.parse(Buffer.concat(chunks).toString());
    res.end(JSON.stringify({ id: 41 }));
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise((resolve) => server.close(resolve)));
  fs.writeFileSync(creds, `CLOUD_HUB_URL=http://127.0.0.1:${server.address().port}/\nCLOUD_HUB_TOKEN=private-test-token\n`);
  const env = { HUB_ENV: creds };
  const client = createHubClient({ env, root: process.cwd() });
  assert.equal(client.canImplement(), true);
  assert.equal(client.canEnforce(judgeLaunchSpec()), false);
  const transport = createHubTransport({ client, confirmationFile: path.join(dir, 'confirmation.json') });
  assert.equal(await transport.ready({ allowProbe: true, running: 0 }), true);
  assert.equal(await transport.launch({ request, prompt: `FACTORY-REF: ${id}\nImplement`, timeoutMs: 123000,
    authorize: () => true }), '41');
  assert.deepEqual(posted, { lane: 'droid-jayeshk-gpt-6-1-terra', prompt: `FACTORY-REF: ${id}\nFACTORY-PROBE: true\nImplement`,
    repo: 'upload:upload-1', timeout: 123, owner: 'claude-code', remote_id: id });
  assert.equal(lists, 2);
  const file = path.join(dir, 'snapshot.bundle');
  fs.writeFileSync(file, bundle);
  const clone = path.join(dir, 'clone');
  // Asynchronous, like the client's own git runs: a clone that blocked the loop for seconds left a pooled
  // connection that the test hub had closed for the restarted transport's first call.
  await promisify(execFile)('git', ['clone', '-q', file, clone]);
  const clonedTree = execFileSync('git', ['-C', clone, 'rev-parse', 'HEAD^{tree}'], { encoding: 'utf8' }).trim();
  const parents = execFileSync('git', ['-C', clone, 'rev-list', '--parents', '-1', 'HEAD'], { encoding: 'utf8' }).trim().split(' ');
  assert.equal(clonedTree, git('rev-parse', `${revision}^{tree}`));
  assert.equal(parents.length, 1);
  const restarted = createHubTransport({ client, confirmationFile: path.join(dir, 'confirmation.json') });
  assert.equal(await restarted.ready(), true);
  assert.equal(lists, 3);
  let checks = 0;
  await assert.rejects(client.submit({ request, prompt: 'unused', timeoutMs: 1000,
    authorize: () => ++checks === 1 }), (error) => error.code === 'FACTORY_NOT_SUBMITTED');
  assert.equal(checks, 2);
  assert.equal(posted.remote_id, id);
});

// Building the bundle once blocked the event loop (synchronous git) for seconds on a large tree. fetch could
// not retire the keep-alive connection an earlier hub call had pooled, the hub closed it meanwhile, and the
// upload went out on it: "fetch failed" (ECONNRESET), in every run of four tool-test processes at once. A slow
// `git bundle` stands in for the large tree: the event loop must keep running while the bundle is built.
test('hub-client-keeps-the-event-loop-running-while-it-builds-the-bundle', { skip: process.platform === 'win32' && 'uses a POSIX sh stand-in for git' }, async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hub-slow-bundle-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const realGit = execFileSync('sh', ['-c', 'command -v git'], { encoding: 'utf8' }).trim();
  const bin = path.join(dir, 'bin');
  fs.mkdirSync(bin);
  fs.writeFileSync(path.join(bin, 'git'), `#!/bin/sh\n[ "$1" = bundle ] && sleep 3\nexec "${realGit}" "$@"\n`, { mode: 0o755 });
  const originalPath = process.env.PATH;
  process.env.PATH = `${bin}${path.delimiter}${originalPath}`;
  t.after(() => { process.env.PATH = originalPath; });
  const revision = execFileSync(realGit, ['rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
  const id = 'b'.repeat(64);
  let ticks = 0, ticksAtUpload = null;
  const server = http.createServer(async (req, res) => {
    for await (const chunk of req) void chunk;
    res.setHeader('Content-Type', 'application/json');
    if (req.url === '/api/uploads') { ticksAtUpload = ticks; res.end(JSON.stringify({ id: 'upload-2' })); }
    else res.end(JSON.stringify({ id: 42 }));
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise((resolve) => { server.closeAllConnections(); server.close(resolve); }));
  const creds = path.join(dir, 'hub.env');
  fs.writeFileSync(creds, `CLOUD_HUB_URL=http://127.0.0.1:${server.address().port}/\nCLOUD_HUB_TOKEN=private-test-token\n`);
  const client = createHubClient({ env: { HUB_ENV: creds }, root: process.cwd() });
  const timer = setInterval(() => { ticks++; }, 100);
  t.after(() => clearInterval(timer));
  const job = await client.submit({ request: { id, kind: 'implement', context: { rev: revision } },
    prompt: `FACTORY-REF: ${id}\nImplement`, timeoutMs: 60000, authorize: () => true });
  assert.equal(job, 42);
  // About 30 ticks in the 3 s the bundle takes; a blocked loop gives at most one before the upload arrives.
  assert.ok(ticksAtUpload >= 5, `the event loop ran ${ticksAtUpload} times while the bundle was built`);
});

test('lane-allowlist-and-credentials-fail-closed', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hub-lanes-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, 'credentials');
  const env = { HUB_ENV: file };
  assert.equal(createHubClient({ env }).canImplement(), false);
  fs.writeFileSync(file, 'CLOUD_HUB_URL=https://example.invalid\nCLOUD_HUB_TOKEN=fixture\n');
  for (const lane of ['droid-jayeshk-gpt-6-1-terra', 'droid-jayeshk2-gpt-6-1-terra',
    'droid-jayeshk-kimi-k3-1-pro', 'droid-jayeshk2-kimi-k3-1-pro']) {
    assert.equal(createHubClient({ env: { ...env, FACTORY_HUB_IMPLEMENT_LANE: lane } }).canImplement(), true);
  }
  for (const lane of ['arbitrary', 'BATTLE-SONNET', 'Master-Opus', 'FEEDBACK-HAIKU', 'bad/lane']) {
    assert.equal(createHubClient({ env: { ...env, FACTORY_HUB_IMPLEMENT_LANE: lane,
      FACTORY_HUB_ALLOWED_LANES: lane } }).canImplement(), !['BATTLE-SONNET', 'Master-Opus', 'FEEDBACK-HAIKU', 'bad/lane'].includes(lane));
    assert.equal(createHubClient({ env: { ...env, FACTORY_HUB_IMPLEMENT_LANE: lane } }).canImplement(), false);
  }
  assert.equal(createHubClient({ env: { ...env, FACTORY_HUB_IMPLEMENT_LANE: 'arbitrary',
    FACTORY_HUB_ALLOWED_LANES: 'arbitrary, Master-Opus' } }).canImplement(), false);
});

test('real client selects an independent judge lane from the configured list', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hub-independent-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const creds = path.join(dir, 'hub.env');
  fs.writeFileSync(creds, 'CLOUD_HUB_URL=https://hub.invalid\nCLOUD_HUB_TOKEN=fixture\n');
  const posted = [];
  t.mock.method(globalThis, 'fetch', async (url, options) => {
    if (new URL(url).pathname === '/api/uploads') return Response.json({ id: 'upload' });
    posted.push(JSON.parse(options.body));
    return Response.json({ id: 'review-job' });
  });
  const gpt = 'droid-jayeshk-gpt-6-1-terra';
  const sameFamily = 'droid-jayeshk2-gpt-6-1-terra';
  const kimi = 'droid-jayeshk-kimi-k3-1-pro';
  const env = { HUB_ENV: creds, FACTORY_HUB_IMPLEMENT_LANE: gpt,
    FACTORY_HUB_ALLOWED_LANES: [gpt, sameFamily, kimi].join(','),
    FACTORY_HUB_JUDGE_LANE: [gpt, sameFamily, kimi].join(',') };
  const revision = execFileSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
  const client = createHubClient({ env, root: process.cwd() });
  const request = { id: 'a'.repeat(64), context: { rev: revision,
    mustDifferFrom: { lane: gpt, model: 'gpt-6-1-terra' } } };
  assert.equal(await client.submit({ request, prompt: 'review', timeoutMs: 1000, authorize: () => true }), 'review-job');
  assert.equal(posted.length, 1);
  assert.equal(posted[0].lane, kimi);
  env.FACTORY_HUB_JUDGE_LANE = sameFamily;
  await assert.rejects(client.submit({ request, prompt: 'review', timeoutMs: 1000, authorize: () => true }),
    (error) => error.code === 'FACTORY_NOT_SUBMITTED' && error.message === 'no independent lane');
  assert.equal(posted.length, 1);
  env.FACTORY_HUB_JUDGE_LANE = kimi;
  request.context.mustDifferFrom.model = 'unknown';
  await assert.rejects(client.submit({ request, prompt: 'review', timeoutMs: 1000, authorize: () => true }),
    (error) => error.code === 'FACTORY_NOT_SUBMITTED' && error.message === 'no independent lane');
  assert.equal(posted.length, 1);
});

test('default-dispatcher-starts-real-http-hub-job', async (t) => {
  const f = await fixture(t);
  let submitted;
  let uploads = 0;
  const server = http.createServer(async (req, res) => {
    const chunks = [];
    for await (const chunk of req) chunks.push(chunk);
    const route = new URL(req.url, 'http://localhost').pathname;
    res.setHeader('Content-Type', 'application/json');
    if (route === '/api/uploads') {
      uploads++;
      res.end(JSON.stringify({ id: 'upload' }));
    } else if (route === '/api/jobs' && req.method === 'POST') {
      submitted = JSON.parse(Buffer.concat(chunks).toString());
      res.end(JSON.stringify({ id: 'job-live' }));
    } else if (route === '/api/jobs') {
      res.end(JSON.stringify({ items: submitted ? [{ id: 'job-live', prompt: submitted.prompt, owner: submitted.owner }] : [] }));
    } else {
      assert.equal(route, '/api/jobs/job-live');
      res.end(JSON.stringify({ status: 'failed' }));
    }
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise((resolve) => server.close(resolve)));
  f.env.HUB_ENV = path.join(f.root, 'hub.env');
  fs.writeFileSync(f.env.HUB_ENV, `CLOUD_HUB_URL=http://127.0.0.1:${server.address().port}\nCLOUD_HUB_TOKEN=fixture\n`);
  const revision = execFileSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
  const request = await f.enqueue(implementation({ context: { ...implementation().context, rev: revision } }));
  const { transport: unused, ...options } = f.options;
  const outcome = await dispatch({ ...options, root: process.cwd() });
  assert.equal(outcome.reason, 'hub job failed');
  assert.equal(uploads, 1);
  assert.equal(submitted.remote_id, request.id);
  assert.equal(submitted.owner, 'claude-code');
  assert.match(submitted.prompt, new RegExp(`^FACTORY-REF: ${request.id}\\nFACTORY-PROBE: true\\n`, 'u'));
  assert.equal((await f.store.getRequest(request.id)).jobId, 'job-live');
  assert.equal(JSON.parse(fs.readFileSync(path.join(f.root, 'Unravis', 'factory', 'hub-confirmation.json'))).status, 'confirmed');
});

test('judge-refusal-is-visible', async (t) => {
  const f = await fixture(t);
  f.jobs.length = 0;
  f.client.canEnforce = () => false;
  const request = await f.enqueue();
  await dispatch(f.options);
  assert.equal((await f.store.getRequest(request.id)).result.reason,
    'judge jobs need a transport that enforces the no-tools spec');
  assert.equal(f.submissions.length, 0);
});

test('bootstrap-one-probe-persists-failure-and-refuses-further-launches', async (t) => {
  const f = await fixture(t);
  f.jobs.length = 0;
  let lists = 0;
  f.client.listJobs = async () => { lists++; return { complete: true, jobs: [] }; };
  const file = path.join(f.root, 'confirmation.json');
  const transport = createHubTransport({ client: f.client, confirmationFile: file, delay: async () => {} });
  const request = await f.enqueue(implementation());
  f.onPoll(async () => ({ status: 'running' }));
  const first = await dispatch({ ...f.options, transport, capMs: 1, delay: async (ms) => f.advance(ms) });
  assert.equal(first.reason, 'timeout');
  assert.equal(f.submissions.length, 1);
  assert.equal(f.submissions[0].probe, true);
  assert.match(f.submissions[0].prompt, /^FACTORY-REF: [a-f0-9]{64}\nFACTORY-PROBE: true\n/u);
  assert.equal(lists, 4);
  assert.equal(JSON.parse(fs.readFileSync(file)).status, 'unconfirmed');
  const next = await f.enqueue(implementation({ actionKey: 'another', context: { ...request.context, item: 'another' } }));
  const restarted = createHubTransport({ client: f.client, confirmationFile: file, delay: async () => {} });
  assert.equal((await dispatch({ ...f.options, transport: restarted })).result, 'wait');
  assert.match((await f.store.getRequest(next.id)).result.reason, /unconfirmed/u);
  assert.equal(f.submissions.length, 1);
});

test('probe-respects-cap-and-confirms-only-the-new-job', async (t) => {
  const id = 'b'.repeat(64);
  let submits = 0;
  let lists = 0;
  const jobs = [];
  const client = { listJobs: async () => { lists++; return { complete: true, jobs: [...jobs] }; },
    canImplement: () => true,
    submit: async ({ prompt }) => { submits++; jobs.push({ id: 'different', prompt }); return 'actual'; } };
  const transport = createHubTransport({ client, delay: async () => {} });
  assert.equal(await transport.ready({ allowProbe: true, running: 1 }), false);
  assert.equal(await transport.ready({ allowProbe: true, running: 0 }), true);
  assert.equal(await transport.launch({ request: { id, kind: 'implement' }, prompt: `FACTORY-REF: ${id}\nhello`,
    timeoutMs: 1000, authorize: () => true }), 'actual');
  assert.equal(lists, 4);
  assert.equal(submits, 1);
  assert.equal(await transport.ready({ allowProbe: true, running: 0 }), false);
});

test('paging-repeats-truncation-owner-and-cycle-cache', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hub-pages-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, 'hub.env');
  fs.writeFileSync(file, 'CLOUD_HUB_URL=https://hub.invalid\nCLOUD_HUB_TOKEN=fixture\n');
  let calls = 0;
  let mode = 'repeat';
  t.mock.method(globalThis, 'fetch', async (url) => {
    const query = new URL(url).searchParams;
    assert.equal(query.get('owner'), 'claude-code');
    assert.equal(query.get('limit'), '60');
    const offset = Number(query.get('offset'));
    calls++;
    if (mode === 'incomplete') return Response.json({ items: [], complete: false });
    return Response.json({ items: Array.from({ length: 60 }, (_, i) => ({
      id: String((mode === 'repeat' ? 0 : offset) + i), owner: 'claude-code' })) });
  });
  const client = createHubClient({ env: { HUB_ENV: file } });
  assert.equal((await client.listJobs()).complete, true);
  assert.equal(calls, 2);
  calls = 0;
  mode = 'truncated';
  const transport = createHubTransport({ client });
  assert.equal(await transport.ready(), false);
  assert.deepEqual(await transport.find('a'.repeat(64)), { kind: 'unknown' });
  assert.equal(calls, 5);
  mode = 'incomplete';
  transport.beginCycle();
  assert.equal(await transport.ready(), false);
  assert.deepEqual(await transport.find('a'.repeat(64)), { kind: 'unknown' });
  assert.equal(calls, 6);
});

test('find-rejects-another-owner-and-shares-the-cycle-list', async () => {
  const id = 'a'.repeat(64);
  let calls = 0;
  const client = { listJobs: async () => { calls++; return { complete: true, jobs: [
    { id: 'wrong', owner: 'someone-else', prompt: `FACTORY-REF: ${id}\nother` },
    { id: 'right', owner: 'claude-code', title: `FACTORY-REF: ${id}` },
  ] }; } };
  const transport = createHubTransport({ client });
  assert.equal(await transport.ready(), true);
  assert.equal(await transport.find(id), 'right');
  assert.equal(await transport.find('b'.repeat(64)), null);
  assert.equal(calls, 1);
  transport.beginCycle();
  await transport.find(id);
  assert.equal(calls, 2);
});

test('dispatch-shares-one-list-across-candidates', async (t) => {
  const f = await fixture(t);
  await f.enqueue(implementation({ actionKey: 'broken', context: { item: 'broken', rev,
    cause: { kind: 'request', evidence: 'direction/1' } } }));
  f.advance(1);
  await f.enqueue(implementation());
  let calls = 0;
  const original = f.client.listJobs;
  f.client.listJobs = async () => { calls++; return original(); };
  f.onPoll(async (current) => ({ status: 'done', lane: 'implement', model: 'sonnet',
    result: { requestId: current.id, rev, status: 'done', hubJobId: 'job-1', patch: 'diff --git a/a b/a\n' } }));
  assert.equal((await dispatch(f.options)).result, 'done');
  assert.equal(calls, 1);
  assert.equal(f.submissions.length, 1);
});

test('incomplete-reconciliation-never-fails-or-resubmits', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  f.beforeSubmit(async () => { throw new Error('lost after acceptance'); });
  assert.equal((await dispatch(f.options)).reason, 'submission outcome unknown');
  f.client.listJobs = async () => ({ complete: false, jobs: [] });
  for (let attempt = 0; attempt < 5; attempt++) {
    f.advance(60_001);
    assert.equal((await dispatch(f.options)).reason, 'submission outcome unknown');
    assert.equal((await f.store.getRequest(request.id)).status, 'Working');
  }
  assert.equal(f.submissions.length, 1);
});

test('authority-cached-on-polls-but-refreshed-at-handoff', async (t) => {
  const f = await fixture(t);
  await f.enqueue();
  let reads = 0;
  const run = (command, args, root) => {
    if (command === 'git' && args[0] === 'show' && args[1].endsWith('autonomy.json')) reads++;
    return f.options.run(command, args, root);
  };
  let polls = 0;
  f.onPoll(async (request) => {
    if (++polls < 5) return { status: 'running' };
    f.level(1);
    return { status: 'done', lane: 'review', model: 'opus', result: {
      requestId: request.id, gate: request.context.gate, rev, status: 'done',
      attests: [request.context.gate], artifacts: [{ path: 'evidence.txt',
        sha256: createHash('sha256').update('evidence').digest('hex') }], hubJobId: 'job-1' } };
  });
  let handed = false;
  const outcome = await dispatch({ ...f.options, run, handoff: async () => { handed = true; } });
  assert.equal(outcome.reason, 'authority unavailable');
  assert.equal(polls, 5);
  assert.equal(handed, false);
  assert.equal(reads, 5); // initial, preclaim, prelaunch, submit, handoff
});

test('authority-cache-expires-after-sixty-seconds', async (t) => {
  const f = await fixture(t);
  await f.enqueue();
  let polls = 0;
  f.onPoll(async () => {
    if (++polls === 1) f.level(1);
    return { status: 'running' };
  });
  const outcome = await dispatch({ ...f.options, capMs: 180_000,
    delay: async () => f.advance(30_000) });
  assert.equal(outcome.reason, 'authority unavailable');
  assert.equal(polls, 2);
});

test('known-not-submitted-rolls-back-pause-and-downgrade', async (t) => {
  for (const mode of ['pause-after-intent', 'downgrade-after-intent', 'pause-at-submit', 'downgrade-at-submit']) {
    const f = await fixture(t);
    const request = await f.enqueue();
    if (mode.endsWith('after-intent')) {
      const original = f.store.markSubmitting;
      let first = true;
      f.store.markSubmitting = async (...args) => {
        const value = await original(...args);
        if (first) {
          first = false;
          if (mode.startsWith('pause')) f.pause(); else f.level(1);
        }
        return value;
      };
    } else {
      let calls = 0;
      f.client.canEnforce = async () => {
        if (++calls === 3) { if (mode.startsWith('pause')) f.pause(); else f.level(1); }
        return true;
      };
    }
    assert.equal((await dispatch(f.options)).result, 'refused', mode);
    const saved = await f.store.getRequest(request.id);
    assert.equal(saved.status, 'Queued', mode);
    assert.equal(saved.clientRef, null, mode);
    assert.equal(saved.lease, null, mode);
    assert.equal(fs.readFileSync(path.join(f.root, 'Unravis', 'factory', 'dispatch-starts.jsonl'), 'utf8'), '', mode);
    assert.equal(f.submissions.length, 0, mode);
    if (mode.startsWith('pause')) fs.unlinkSync(path.join(f.root, 'Unravis', 'factory', 'PAUSE'));
    f.level(2);
    assert.equal((await dispatch(f.options)).result, 'written', mode);
    assert.equal(f.submissions.length, 1, mode);
  }
});

test('interrupted-known-refusal-is-recovered-before-retry', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue();
  const original = f.store.markSubmitting;
  let first = true;
  f.store.markSubmitting = async (...args) => {
    const value = await original(...args);
    if (first) { first = false; f.pause(); }
    return value;
  };
  const journal = path.join(f.root, 'Unravis', 'factory', 'dispatch-starts.jsonl');
  const rename = fs.renameSync;
  let interrupted = false;
  t.mock.method(fs, 'renameSync', (from, to) => {
    if (!interrupted && to === path.join(f.root, 'Unravis', 'factory', 'requests', `${request.id}.json`) &&
        fs.existsSync(journal) && fs.readFileSync(journal, 'utf8').includes('"cancelled":true')) {
      interrupted = true;
      throw new Error('interrupted rollback');
    }
    return rename(from, to);
  });
  assert.equal((await dispatch(f.options)).result, 'wait');
  assert.equal((await f.store.getRequest(request.id)).state, 'submitting');
  fs.unlinkSync(path.join(f.root, 'Unravis', 'factory', 'PAUSE'));
  assert.equal((await dispatch(f.options)).result, 'written');
  assert.equal(f.submissions.length, 1);
  assert.equal((await f.store.getRequest(request.id)).status, 'Done');
});

test('hub-json-response-limit-applies-to-streams-and-posts', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hub-size-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, 'hub.env');
  fs.writeFileSync(file, 'CLOUD_HUB_URL=https://hub.invalid\nCLOUD_HUB_TOKEN=fixture\n');
  let response;
  t.mock.method(globalThis, 'fetch', async () => response());
  const client = createHubClient({ env: { HUB_ENV: file }, root: process.cwd() });
  response = () => new Response('x', { headers: { 'content-length': String(1024 * 1024 + 1) } });
  await assert.rejects(client.listJobs(), /too large/u);
  response = () => new Response(new ReadableStream({ start(controller) {
    controller.enqueue(new Uint8Array(1024 * 1024));
    controller.enqueue(new Uint8Array(1));
    controller.close();
  } }));
  await assert.rejects(client.poll('1'), /too large/u);
  const revision = execFileSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
  await assert.rejects(client.submit({ request: { id: 'a'.repeat(64), context: { rev: revision } },
    prompt: 'test', timeoutMs: 1000, authorize: () => true }), /too large/u);
});

test('implementation-handoff-does-not-accept-other-refusals', async (t) => {
  const f = await fixture(t);
  const request = await f.enqueue(implementation());
  f.onPoll(async (current) => ({ status: 'done', lane: 'implement', model: 'sonnet',
    result: { requestId: current.id, rev, status: 'done', hubJobId: 'job-1', patch: 'diff --git a/a b/a\n' } }));
  const outcome = await dispatch({ ...f.options, handoff: async () => ({ result: 'refused', reason: 'paused' }) });
  assert.equal(outcome.reason, 'implementation handoff unavailable');
  assert.equal((await f.store.getRequest(request.id)).status, 'Working');
});
