import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { implement, ownsWorktree, runCommand } from './implement.mjs';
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
  const env = { LOCALAPPDATA: root, PATH: process.env.PATH, GH_TOKEN: 'secret', GITHUB_TOKEN: 'secret',
    AWS_SECRET_ACCESS_KEY: 'secret', NODE_OPTIONS: '--require /secret', LANG: 'C' };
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
  const checkpointStore = createStore({ env });
  const store = { ...checkpointStore, getRequest: async (id) => id === request.id ? record : checkpointStore.getRequest(id),
    verify: (value) => value.hmac === 'signed' };
  let level = 2;
  let remote = false;
  let pr = null;
  let removalsFail = false;
  let pushFail = false;
  let createFail = false;
  let failureHasEffect = true;
  let remoteQueryFail = false;
  let prQueryFail = false;
  let executeProof = false;
  let executePrepush = false;
  let realPatch = false;
  let switchHeadAfterGate = false;
  let inventoryPath = worktree;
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
  const run = (command, args, cwd, options) => {
    calls.push({ command, args, cwd, options });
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
      if (realPatch) assert.equal(runCommand('git', ['init', '-q'], worktree).status, 0);
      if (executePrepush) {
        fs.mkdirSync(path.join(worktree, 'tools', 'ci'), { recursive: true });
        fs.writeFileSync(path.join(worktree, 'tools', 'ci', 'prepush.sh'), 'node src/check.cjs\n');
      }
      return addFail ? failed() : ok();
    }
    if (command === 'git' && args[0] === 'worktree' && args[1] === 'list') {
      return ok(`worktree ${inventoryPath}\0HEAD ${base}\0branch refs/heads/${branch}\0\0`);
    }
    if (command === 'git' && args[0] === 'worktree' && args[1] === 'remove') {
      events.push('remove');
      assert.deepEqual(checkpoint().steps, ['pushed', 'pr-created']);
      if (removalsFail) return failed();
      fs.rmSync(worktree, { recursive: true });
      return ok();
    }
    if (command === 'git' && args[0] === 'ls-remote') {
      if (remoteQueryFail && events.includes('push')) return failed();
      if (switchHeadAfterGate) currentHead = base;
      return ok(remote ? `${head}\trefs/heads/${branch}\n` : '');
    }
    if (command === 'git' && args[0] === 'push') {
      events.push('push');
      assert.deepEqual(checkpoint().steps, []);
      if (!pushFail || failureHasEffect) remote = true;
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
    if (command === 'git' && args[0] === 'apply' && realPatch) return runCommand(command, args, cwd);
    if (command === 'git' && ['apply', 'add'].includes(args[0])) return ok();
    if (command === 'bash' && args[0] === '-c') {
      events.push('proof');
      if (pauseAfter === 'proof') pause();
      return executeProof ? runCommand(command, args, cwd, options) : ok();
    }
    if (command === 'bash' && args[0] === 'tools/ci/prepush.sh') {
      events.push('prepush');
      if (executePrepush) {
        const result = runCommand(command, args, cwd, options);
        if (result.status !== 0) return result;
      }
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
    if (command === 'gh' && args[0] === 'pr' && args[1] === 'list') {
      if (prQueryFail && events.includes('pr')) return failed();
      return ok(JSON.stringify(pr ? [pr] : []));
    }
    if (command === 'gh' && args[0] === 'pr' && args[1] === 'create') {
      events.push('pr');
      assert.deepEqual(checkpoint().steps, ['pushed']);
      if (!createFail || failureHasEffect) {
        pr = { number: 42, url: 'https://github.com/example/repo/pull/42', headRefName: branch,
          baseRefName: 'develop', headRefOid: head, headRepository: { nameWithOwner: 'example/repo' }, state: 'OPEN',
          body: args[args.indexOf('--body') + 1] };
      }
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
    failureHasEffect: (value) => { failureHasEffect = value; },
    failRemoteQuery: (value) => { remoteQueryFail = value; }, failPrQuery: (value) => { prQueryFail = value; },
    executeProof: () => { executeProof = true; }, executePrepush: () => { executePrepush = true; },
    switchHeadAfterGate: (value) => { switchHeadAfterGate = value; if (!value) currentHead = head; },
    realPatch: () => { realPatch = true; },
    inventoryPath: (value) => { inventoryPath = value; }, checkpointStore,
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
  assert.deepEqual(push.args, ['push', 'origin', `${head}:refs/heads/${f.branch}`]);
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
  for (const prCall of f.calls.filter((entry) => entry.command === 'gh' && entry.args[0] === 'pr')) {
    assert.equal(prCall.args[prCall.args.indexOf('--repo') + 1], 'example/repo');
  }
});

test('never-merges', async (t) => {
  const f = fixture(t);
  await f.invoke();
  assert.equal(f.calls.some((call) => call.args.some((arg) =>
    arg.includes('merge') || arg === '-f' || arg.includes('--force'))), false);
});

test('untrusted patch proof and prepush receive only a fresh scrubbed environment', async (t) => {
  const f = fixture(t);
  const source = [
    "const fs = require('node:fs');",
    "if ('GH_TOKEN' in process.env || 'GITHUB_TOKEN' in process.env) process.exit(1);",
    "if (Object.keys(process.env).some(k => /TOKEN|SECRET|KEY|PASSWORD/i.test(k))) process.exit(2);",
    "if (process.env.HOME !== process.env.USERPROFILE || fs.readdirSync(process.env.HOME).length) process.exit(3);",
    "if (fs.existsSync(process.env.HOME + '/.fjsecrets')) process.exit(4);",
  ];
  f.patch.patch = 'diff --git a/src/check.cjs b/src/check.cjs\nnew file mode 100644\n' +
    `--- /dev/null\n+++ b/src/check.cjs\n@@ -0,0 +1,${source.length} @@\n${source.map((line) => `+${line}\n`).join('')}`;
  f.request.context.proof = 'node src/check.cjs';
  f.realPatch();
  f.executeProof();
  f.executePrepush();
  assert.equal((await f.invoke()).result, 'done');
  const scripts = f.calls.filter((call) => call.command === 'bash');
  assert.deepEqual(scripts.map((call) => call.args[0]), ['-c', 'tools/ci/prepush.sh']);
  for (const call of scripts) {
    const vars = call.options.env;
    assert.deepEqual(Object.keys(vars).sort(), ['CI', 'HOME', 'LANG', 'PATH', 'PREPUSH_LOCK_WAIT_SECS', 'TEMP', 'TMP', 'USERPROFILE'].sort());
    assert.equal(vars.CI, '1');
    assert.ok(Number(vars.PREPUSH_LOCK_WAIT_SECS) > 0 && Number(vars.PREPUSH_LOCK_WAIT_SECS) < 1800, 'gives up on the desktop lock before the 30-minute stop');
    assert.equal(vars.HOME, vars.USERPROFILE);
    assert.equal(path.dirname(vars.HOME), path.dirname(f.worktree));
    assert.equal(fs.existsSync(vars.HOME), false);
  }
  assert.notEqual(scripts[0].options.env.HOME, scripts[1].options.env.HOME);
  for (const call of f.calls.filter((entry) => entry.command === 'gh' || entry.command === 'git' && entry.args[0] === 'push')) {
    assert.equal(call.options, undefined);
  }
  const previous = process.env.GH_TOKEN;
  try {
    process.env.GH_TOKEN = 'test-credential';
    const result = runCommand(process.execPath,
      ['-e', "if (process.env.GH_TOKEN !== 'test-credential') process.exit(1)"], f.root);
    assert.equal(result.status, 0);
  } finally {
    if (previous === undefined) delete process.env.GH_TOKEN;
    else process.env.GH_TOKEN = previous;
  }
});

test('denied paths are rejected even when in scope', async (t) => {
  for (const name of ['tools/ci/prepush.sh', '.github/workflows/build.yml', '.githooks/pre-push',
    'tools/factory/actor.mjs', '.claude/settings.json', 'docs/factory/vision/plan.md',
    'web/dist/index.html', 'cmd/unravis-setup/ui/index.html', 'cmd/unravis-lite/ui/index.html']) {
    await t.test(name, async (t) => {
      const f = fixture(t);
      f.request.context.writeScope = [name.split('/')[0]];
      f.changed(name);
      f.patch.patch = `diff --git a/${name} b/${name}\n+new\n`;
      await assert.rejects(f.invoke(), /diff touches denied path/u);
      assert.equal(f.events.includes('proof'), false);
      assert.equal(f.events.includes('push'), false);
    });
  }
});

test('unsafe request names and write scopes are rejected before dispatch', async (t) => {
  for (const [field, values] of Object.entries({
    item: ['-item', '..', 'claude/item', 'item.lock', 'has space', 'é'],
    packet: ['-packet', '..', 'claude/packet', 'packet.lock', 'has space', 'é'],
    writeScope: [['../x'], ['/absolute'], ['C:/drive'], ['C:\\drive'], ['src/../x'], ['src//x']],
  })) {
    for (const value of values) {
      const f = fixture(t);
      f.request.context[field] = value;
      await assert.rejects(f.invoke(), /invalid implement request/u);
      assert.equal(f.dispatches(), 0);
      assert.equal(f.events.includes('push'), false);
    }
  }
});

test('worktree ownership normalizes Windows paths and checks exact ownership', async (t) => {
  const branch = 'claude/item-packet';
  const inventory = `worktree C:/Factory/Worktrees/item-packet\0HEAD ${base}\0branch refs/heads/${branch}\0\0`;
  assert.equal(ownsWorktree(inventory, 'c:\\factory\\worktrees\\item-packet', branch, base, 'win32'), true);
  assert.equal(ownsWorktree(inventory, 'c:\\factory\\worktrees\\item-packet-other', branch, base, 'win32'), false);
  assert.equal(ownsWorktree(inventory, 'c:\\factory\\worktrees\\item-packet', branch, head, 'win32'), false);
  assert.equal(ownsWorktree(inventory.slice(0, -1), 'c:\\factory\\worktrees\\item-packet', branch, base, 'win32'), false);
  const f = fixture(t);
  f.failAdd(true);
  await assert.rejects(f.invoke(), /git failed/u);
  f.inventoryPath(f.worktree.replace(/\//gu, '\\'));
  f.failAdd(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'add').length, 1);
});

test('changed head after remote check cannot be pushed', async (t) => {
  const f = fixture(t);
  f.switchHeadAfterGate(true);
  await assert.rejects(f.invoke(), /head changed/u);
  assert.equal(f.events.includes('push'), false);
  assert.equal(f.checkpoint().pushIntent, false);
  f.switchHeadAfterGate(false);
  assert.equal((await f.invoke()).result, 'done');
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
  const records = await f.checkpointStore.listRequests();
  assert.deepEqual(records.map((record) => record.context.step).sort(), [...f.checkpoint().steps].sort());
  for (const record of records) {
    assert.equal(record.kind, 'actor-checkpoint');
    assert.equal(record.status, 'Done');
    assert.equal(record.context.requestId, f.request.id);
    assert.deepEqual(record.result, record.context);
  }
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
  assert.equal((await f.invoke()).result, 'done');
  f.failCreate(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'pr').length, 1);
});

test('ambiguous-push-reconciles-without-force', async (t) => {
  const f = fixture(t);
  f.failPush(true);
  assert.equal((await f.invoke()).result, 'done');
  f.failPush(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'push').length, 1);
});

test('failed push with absent remote clears intent and retries', async (t) => {
  const f = fixture(t);
  f.failPush(true);
  f.failureHasEffect(false);
  await assert.rejects(f.invoke(), /git failed/u);
  assert.equal(f.checkpoint().pushIntent, false);
  assert.equal(f.events.filter((event) => event === 'push').length, 1);
  f.failPush(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'push').length, 2);
});

test('failed PR creation with no PR clears intent and retries', async (t) => {
  const f = fixture(t);
  f.failCreate(true);
  f.failureHasEffect(false);
  await assert.rejects(f.invoke(), /gh failed/u);
  assert.equal(f.checkpoint().prIntent, false);
  assert.equal(f.events.filter((event) => event === 'pr').length, 1);
  f.failCreate(false);
  assert.equal((await f.invoke()).result, 'done');
  assert.equal(f.events.filter((event) => event === 'pr').length, 2);
});

test('failed reconciliation retains intent and waits', async (t) => {
  const f = fixture(t);
  f.failPush(true);
  f.failureHasEffect(false);
  f.failRemoteQuery(true);
  assert.equal((await f.invoke()).reason, 'push outcome unknown');
  assert.equal(f.checkpoint().pushIntent, true);
  f.failRemoteQuery(false);
  assert.equal((await f.invoke()).reason, 'push outcome unknown');
  assert.equal(f.events.filter((event) => event === 'push').length, 1);

  const g = fixture(t);
  g.failCreate(true);
  g.failureHasEffect(false);
  g.failPrQuery(true);
  assert.equal((await g.invoke()).reason, 'PR outcome unknown');
  assert.equal(g.checkpoint().prIntent, true);
  g.failPrQuery(false);
  assert.equal((await g.invoke()).reason, 'PR outcome unknown');
  assert.equal(g.events.filter((event) => event === 'pr').length, 1);
});

test('checkpoint store failure recovers at every step without repeating side effects', async (t) => {
  for (const step of ['pushed', 'pr-created', 'worktree-removed', 'result-published']) {
    await t.test(step, async (t) => {
      const f = fixture(t);
      const original = f.options.store.createRequest;
      let fail = true;
      f.options.store.createRequest = async (...args) => {
        if (fail && args[0].context.step === step) throw new Error('store unavailable');
        return original(...args);
      };
      await assert.rejects(f.invoke(), /store unavailable/u);
      assert.equal(f.events.filter((event) => event === 'push').length, 1);
      assert.equal(f.checkpoint().steps.includes(step), false);
      fail = false;
      assert.equal((await f.invoke()).result, 'done');
      assert.equal(f.events.filter((event) => event === 'push').length, 1);
      assert.equal(f.events.filter((event) => event === 'pr').length, 1);
      assert.equal(f.events.filter((event) => event === 'remove').length, 1);
      assert.equal((await f.checkpointStore.listRequests()).length, 4);
    });
  }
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
