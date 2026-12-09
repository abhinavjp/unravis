import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { implement } from './implement.mjs';
import { createStore } from '../dispatch/store.mjs';
import { createHubTransport } from '../dispatch/transport-hub.mjs';

const base = 'a'.repeat(40);
const head = 'b'.repeat(40);
const trees = Object.fromEntries(['tools/factory/lib', 'tools/factory/conduct',
  'tools/factory/dispatch', 'tools/factory/attest'].map((name, i) => [name, String(i + 1).repeat(40)]));
const ok = (stdout = '') => ({ status: 0, stdout });
const failed = () => ({ status: 1, stdout: '' });

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-actor-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: root };
  const factory = path.join(root, 'Unravis', 'factory');
  const worktreeRoot = path.join(factory, 'worktrees');
  fs.mkdirSync(factory, { recursive: true });
  fs.writeFileSync(path.join(factory, 'config.json'), JSON.stringify({ worktreeRoot }));
  const request = {
    id: createHash('sha256').update('direction/implement').digest('hex'),
    actionKey: 'direction/implement', kind: 'implement',
    context: { item: 'factory-complete', packet: 'TSK-11.1', rev: base, writeScope: ['src'],
      proof: 'node --test', threadUrl: 'https://example.org/thread/1', githubLogin: 'builder',
      cause: { kind: 'request', evidence: 'direction/1' } },
  };
  const branch = `claude/${request.context.item}-${request.context.packet}`;
  const worktree = path.join(worktreeRoot, `${request.context.item}-${request.context.packet}`);
  const actor = path.join(factory, 'actors', request.id);
  const calls = [];
  const record = { ...request, status: 'Queued', result: null };
  const patch = { requestId: request.id, rev: base, status: 'done', hubJobId: 'job-1',
    patch: 'diff --git a/src/file b/src/file\n+new\n', hmac: 'signed' };
  const store = { getRequest: async () => record, verify: (value) => value.hmac === 'signed' };
  let level = 2;
  let remote = false;
  let pr = null;
  let removalsFail = false;
  let pushFail = false;
  let createFail = false;
  let addFail = false;
  let commitFail = false;
  let currentHead = base;
  let pauseAfter = null;
  let changed = 'src/file';
  let gateVerdict = 'pass';
  let gateRuns = 0;
  let staleGate = false;
  const events = [];
  const pause = () => fs.writeFileSync(path.join(factory, 'PAUSE'), '');
  const unpause = () => fs.unlinkSync(path.join(factory, 'PAUSE'));
  const checkpoint = () => JSON.parse(fs.readFileSync(path.join(actor, 'checkpoint.json'), 'utf8'));
  const run = (command, args, cwd) => {
    calls.push({ command, args, cwd });
    if (command === 'git' && args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok(JSON.stringify({ level }));
    if (command === 'git' && args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) {
      return ok(JSON.stringify({ subject: { treeHash: trees } }));
    }
    if (command === 'git' && args[0] === 'status') return ok();
    if (command === 'git' && args[0] === 'rev-parse' && args[1]?.startsWith('HEAD:')) return ok(trees[args[1].slice(5)]);
    if (command === 'git' && args[0] === 'rev-parse' && args[1] === 'HEAD') return ok(`${currentHead}\n`);
    if (command === 'git' && args[0] === 'rev-parse' && args[1] === 'HEAD^') return ok(`${base}\n`);
    if (command === 'git' && args[0] === 'rev-parse' && args[1] === '--verify') return ok(`${base}\n`);
    if (command === 'git' && args[0] === 'rev-parse' && args[1] === '--git-path') return ok('.gate-result.json\n');
    if (command === 'git' && args[0] === 'show-ref') return failed();
    if (command === 'git' && args[0] === 'worktree' && args[1] === 'add') {
      events.push('add');
      assert.equal(args[3], branch);
      assert.equal(args[4], worktree);
      fs.mkdirSync(worktree, { recursive: true });
      return addFail ? failed() : ok();
    }
    if (command === 'git' && args[0] === 'worktree' && args[1] === 'list') {
      return ok(`worktree ${worktree}\0HEAD ${base}\0branch refs/heads/${branch}\0\0`);
    }
    if (command === 'git' && args[0] === 'worktree' && args[1] === 'remove') {
      events.push('remove');
      assert.deepEqual(checkpoint().steps, ['pushed', 'pr-created']);
      if (removalsFail) return failed();
      fs.rmSync(worktree, { recursive: true });
      return ok();
    }
    if (command === 'git' && args[0] === 'ls-remote') {
      return ok(remote ? `${head}\trefs/heads/${branch}\n` : '');
    }
    if (command === 'git' && args[0] === 'push') {
      events.push('push');
      assert.deepEqual(checkpoint().steps, []);
      remote = true;
      if (pauseAfter === 'push') pause();
      return pushFail ? failed() : ok();
    }
    if (command === 'git' && args[0] === 'diff') {
      if (args.includes('--check')) return ok();
      if (args.includes('--name-only')) return ok(`${changed}\0`);
      return ok('diff --git a/src/file b/src/file\n+new\n');
    }
    if (command === 'git' && args[0] === 'commit') {
      currentHead = head;
      return commitFail ? failed() : ok();
    }
    if (command === 'git' && ['apply', 'add'].includes(args[0])) return ok();
    if (command === 'bash' && args[0] === '-lc') {
      events.push('proof');
      if (pauseAfter === 'proof') pause();
      return ok();
    }
    if (command === 'bash' && args[0] === 'tools/ci/prepush.sh') {
      events.push('prepush');
      gateRuns++;
      if (!staleGate) fs.writeFileSync(path.join(worktree, '.gate-result.json'), JSON.stringify({
        schema: '1', head, testedHead: head, base, startedAt: '2026-12-09T00:00:00Z', runId: `run-${gateRuns}`,
        secs: 1, dirty: false, scope: 'full', verdict: gateVerdict, failing: null,
        required: Array.from({ length: 13 }, (_, i) => String(i + 1)),
        steps: Array.from({ length: 13 }, (_, i) => ({ id: String(i + 1), status: 'ok', secs: 1, logFile: '' })),
      }));
      if (pauseAfter === 'prepush') pause();
      return ok();
    }
    if (command === 'gh' && args[0] === 'repo') return ok(JSON.stringify({ nameWithOwner: 'example/repo' }));
    if (command === 'gh' && args[0] === 'pr' && args[1] === 'list') return ok(JSON.stringify(pr ? [pr] : []));
    if (command === 'gh' && args[0] === 'pr' && args[1] === 'create') {
      events.push('pr');
      assert.deepEqual(checkpoint().steps, ['pushed']);
      pr = { number: 42, url: 'https://github.com/example/repo/pull/42', headRefName: branch,
        baseRefName: 'develop', headRefOid: head, headRepository: { nameWithOwner: 'example/repo' }, state: 'OPEN',
        body: args[args.indexOf('--body') + 1] };
      if (pauseAfter === 'pr') pause();
      return createFail ? failed() : ok(`${pr.url}\n`);
    }
    throw new Error(`unexpected command ${command} ${args.join(' ')}`);
  };
  let dispatches = 0;
  const dispatch = async () => {
    dispatches++;
    record.status = 'Done';
    record.result = { ...patch };
    return { result: 'done', requestId: request.id };
  };
  const reviewDiff = async ({ request: reviewedRequest, diff }) => {
    assert.equal(reviewedRequest.id, request.id);
    assert.match(diff, /^diff --git /u);
    return true;
  };
  const options = { root, env, run, store, dispatch, reviewDiff };
  return { root, env, request, options, actor, branch, worktree, calls, events, checkpoint, pause, unpause,
    invoke: () => implement(request, options), dispatches: () => dispatches,
    level: (value) => { level = value; }, onPause: (value) => { pauseAfter = value; },
    failRemoval: (value) => { removalsFail = value; }, failPush: (value) => { pushFail = value; },
    failAdd: (value) => { addFail = value; },
    failCommit: (value) => { commitFail = value; },
    failCreate: (value) => { createFail = value; }, changed: (value) => { changed = value; },
    gateVerdict: (value) => { gateVerdict = value; }, staleGate: (value) => { staleGate = value; }, record, patch };
}

test('worktree-created-and-removed', async (t) => {
  const f = fixture(t);
  assert.equal((await f.invoke()).result, 'done');
  assert.deepEqual(f.events, ['add', 'proof', 'prepush', 'push', 'pr', 'remove']);
  assert.equal(fs.existsSync(f.worktree), false);
});

test('branch-name-convention', async (t) => {
  const f = fixture(t);
  await f.invoke();
  const push = f.calls.find((call) => call.command === 'git' && call.args[0] === 'push');
  assert.deepEqual(push.args, ['push', 'origin', `HEAD:refs/heads/${f.branch}`]);
  assert.equal(f.branch, 'claude/factory-complete-TSK-11.1');
});

test('prepush-must-pass-before-push', async (t) => {
  const f = fixture(t);
  f.gateVerdict('uncertain');
  await assert.rejects(f.invoke(), /prepush evidence/u);
  assert.equal(f.events.includes('push'), false);
  const g = fixture(t);
  g.changed('elsewhere/unsafe');
  await assert.rejects(g.invoke(), /diff outside scope/u);
  assert.equal(g.events.includes('prepush'), false);
});

test('pr-body-has-attribution', async (t) => {
  const f = fixture(t);
  await f.invoke();
  const call = f.calls.find((entry) => entry.command === 'gh' && entry.args[1] === 'create');
  const body = call.args[call.args.indexOf('--body') + 1];
  assert.ok(body.startsWith('_Requested by **@builder** · [project thread](https://example.org/thread/1)_\n' +
    '🤖 Generated with [Claude Code](https://claude.com/claude-code)\n'));
  assert.ok(body.includes(head));
  assert.equal(call.args[call.args.indexOf('--base') + 1], 'develop');
});

test('never-merges', async (t) => {
  const f = fixture(t);
  await f.invoke();
  assert.equal(f.calls.some((call) => call.args.includes('merge') || call.args.some((arg) => arg.startsWith('--force'))), false);
});

test('result-json-bound-to-request', async (t) => {
  const f = fixture(t);
  const outcome = await f.invoke();
  assert.deepEqual(JSON.parse(fs.readFileSync(outcome.file, 'utf8')), {
    requestId: f.request.id, pr: 'https://github.com/example/repo/pull/42', rev: head,
  });
  const g = fixture(t);
  g.record.status = 'Done';
  g.record.result = { ...g.patch, requestId: '0'.repeat(64) };
  await assert.rejects(g.invoke(), /invalid signed patch/u);
  assert.equal(g.events.includes('push'), false);
});

test('checkpoint-after-pr-created-no-second-pr', async (t) => {
  const f = fixture(t);
  f.failRemoval(true);
  await assert.rejects(f.invoke(), /git failed/u);
  assert.deepEqual(f.checkpoint().steps, ['pushed', 'pr-created']);
  f.failRemoval(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'pr').length, 1);
  assert.equal(f.dispatches(), 1);
});

test('retry-after-result-lost-republishes', async (t) => {
  const f = fixture(t);
  const first = await f.invoke();
  fs.unlinkSync(first.file);
  const second = await f.invoke();
  assert.equal(second.file, first.file);
  assert.equal(JSON.parse(fs.readFileSync(second.file, 'utf8')).rev, head);
  assert.equal(f.events.filter((event) => event === 'pr').length, 1);
});

test('checkpoints-in-order', async (t) => {
  const f = fixture(t);
  await f.invoke();
  assert.deepEqual(f.checkpoint().steps, ['pushed', 'pr-created', 'worktree-removed', 'result-published']);
});

test('paused-no-push-no-pr', async (t) => {
  const f = fixture(t);
  f.pause();
  assert.equal((await f.invoke()).result, 'refused');
  assert.equal(f.dispatches(), 0);
  f.unpause();
  f.onPause('prepush');
  assert.equal((await f.invoke()).result, 'wait');
  assert.equal(f.events.includes('push'), false);
  assert.equal(f.events.includes('pr'), false);
  f.unpause();
  f.onPause('push');
  assert.equal((await f.invoke()).result, 'wait');
  assert.equal(f.events.filter((event) => event === 'push').length, 1);
  assert.equal(f.events.includes('pr'), false);
  f.unpause();
  f.onPause(null);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'push').length, 1);
});

test('level-below-2-no-launch', async (t) => {
  const f = fixture(t);
  f.level(1);
  assert.equal((await f.invoke()).result, 'refused');
  assert.equal(f.dispatches(), 0);
  assert.equal(f.events.length, 0);
});

test('ambiguous-pr-create-reconciles-without-duplicate', async (t) => {
  const f = fixture(t);
  f.failCreate(true);
  await assert.rejects(f.invoke(), /gh failed/u);
  f.failCreate(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'pr').length, 1);
});

test('ambiguous-push-reconciles-without-force', async (t) => {
  const f = fixture(t);
  f.failPush(true);
  await assert.rejects(f.invoke(), /git failed/u);
  f.failPush(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'push').length, 1);
});

test('old-prepush-result-is-not-reused', async (t) => {
  const f = fixture(t);
  f.onPause('prepush');
  assert.equal((await f.invoke()).result, 'wait');
  f.unpause();
  f.onPause(null);
  f.staleGate(true);
  await assert.rejects(f.invoke(), /prepush evidence/u);
  assert.equal(f.events.includes('push'), false);
});

test('published-result-is-never-overwritten', async (t) => {
  const f = fixture(t);
  const outcome = await f.invoke();
  fs.writeFileSync(outcome.file, JSON.stringify({ pr: 'existing work' }));
  await assert.rejects(f.invoke(), /existing result differs/u);
  assert.deepEqual(JSON.parse(fs.readFileSync(outcome.file, 'utf8')), { pr: 'existing work' });
});

test('worktree-creation-reconciles-after-interruption', async (t) => {
  const f = fixture(t);
  f.failAdd(true);
  await assert.rejects(f.invoke(), /git failed/u);
  assert.equal(fs.existsSync(f.worktree), true);
  assert.equal(f.checkpoint().worktreeIntent, true);
  f.failAdd(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'add').length, 1);
});

test('dead-actor-lock-is-recovered', async (t) => {
  const f = fixture(t);
  const owner = path.join(f.actor, 'lock', 'owner');
  fs.mkdirSync(owner, { recursive: true });
  fs.writeFileSync(path.join(owner, '2147483647-dead'), '');
  assert.equal((await f.invoke()).result, 'done');
});

test('pause-after-proof-preserves-and-resumes-patch', async (t) => {
  const f = fixture(t);
  f.onPause('proof');
  assert.equal((await f.invoke()).result, 'wait');
  assert.equal(f.checkpoint().patchApplied, true);
  assert.equal(f.calls.some((call) => call.command === 'git' && call.args[0] === 'commit'), false);
  f.unpause();
  f.onPause(null);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.calls.filter((call) => call.command === 'git' && call.args[0] === 'apply' && !call.args.includes('--check')).length, 1);
});

test('committed-work-is-recovered-without-reapplying', async (t) => {
  const f = fixture(t);
  f.failCommit(true);
  await assert.rejects(f.invoke(), /git failed/u);
  assert.equal(f.checkpoint().commitIntent, true);
  f.failCommit(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.calls.filter((call) => call.command === 'git' && call.args[0] === 'commit').length, 1);
});

test('unreviewed-diff-is-never-pushed', async (t) => {
  const f = fixture(t);
  const outcome = await implement(f.request, { ...f.options, reviewDiff: undefined });
  assert.equal(outcome.reason, 'diff review unavailable');
  assert.equal(f.calls.some((call) => call.command === 'git' && call.args[0] === 'commit'), false);
  assert.equal(f.events.includes('push'), false);
  assert.equal(fs.existsSync(f.worktree), true);
});

test('actual-dispatcher-produces-the-signed-patch', async (t) => {
  const f = fixture(t);
  const store = createStore({ env: f.env });
  const request = await store.createRequest({ actionKey: f.request.actionKey, kind: 'implement',
    promptRef: 'implement', title: 'Packet', context: f.request.context });
  const jobs = [{ id: 'prior', title: `FACTORY-REF: ${'f'.repeat(64)}` }];
  let submitted;
  const client = {
    listJobs: async () => ({ complete: true, jobs }),
    canImplement: async () => true,
    async submit(value) {
      submitted = value;
      jobs.push({ id: 'job-1', prompt: value.prompt });
      return 'job-1';
    },
    async poll() {
      return { status: 'done', lane: 'allowed', model: 'model', result: {
        requestId: request.id, rev: base, status: 'done', hubJobId: 'job-1',
        patch: 'diff --git a/src/file b/src/file\n+new\n',
      } };
    },
  };
  const transport = createHubTransport({ client });
  const outcome = await implement(request, { root: f.root, env: f.env, run: f.options.run, store,
    reviewDiff: f.options.reviewDiff,
    dispatchOptions: { transport, getUsage: async () => ({ value: { label: 'proxy', pct5h: 10, pct7d: 10 },
      observedAt: new Date().toISOString() }), delay: async () => {} } });
  assert.equal(outcome.result, 'done');
  assert.match(submitted.prompt, new RegExp(`^FACTORY-REF: ${request.id}\\n`, 'u'));
  assert.match(submitted.prompt, /hub-delegate/u);
  assert.equal(store.verify((await store.getRequest(request.id)).result), true);
  assert.equal(outcome.requestId, request.id);
});
