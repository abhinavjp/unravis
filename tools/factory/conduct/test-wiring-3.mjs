import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { implement } from '../actors/implement.mjs';
import { createStore } from '../dispatch/store.mjs';
import { main as dispatch } from '../dispatch/dispatch.mjs';
import { main as conduct } from './conduct.mjs';
import { starter } from './starter.mjs';

const rev = 'a'.repeat(40);
const head = 'b'.repeat(40);
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name, index) => [name, String(index + 1).repeat(40)]));
const line = (id = 'BL-1', scope = 'docs/example.md') =>
  `- [ ] ${id} Improve documentation; Write scope: ${scope}; Definition of done: Document the command; Proof: node --test\n`;
const ok = (stdout = '') => ({ status: 0, stdout });

function fixture(t, backlog = line() + line('BL-2', 'docs/other.md')) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-wiring-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, 'docs'), { recursive: true });
  fs.mkdirSync(path.join(root, '.forge'));
  fs.writeFileSync(path.join(root, 'docs', 'BACKLOG.md'), `## Planned now\n${backlog}`);
  const env = { LOCALAPPDATA: path.join(root, 'local'), PATH: process.env.PATH,
    FACTORY_THREAD_URL: 'https://example.test/thread/1', FACTORY_GITHUB_LOGIN: 'builder' };
  const local = path.join(env.LOCALAPPDATA, 'Unravis', 'factory');
  fs.mkdirSync(local, { recursive: true });
  fs.writeFileSync(path.join(local, 'config.json'), JSON.stringify({ worktreeRoot: path.join(local, 'worktrees') }));
  let clock = Date.parse('2026-12-09T12:00:00Z'), level = 2, branches = '', actorActive = false;
  let currentHead = rev, remote = false, pr = null, offline = false;
  const events = [], commands = [], launches = [], polls = [];
  const facts = { generatedAt: new Date(clock).toISOString(), git: { snapshots: [{ ref: 'origin/develop', items: {} }] },
    github: { value: { pulls: [], heads: {}, truncated: { pulls: false } } },
    usage: { value: { label: 'proxy', pct5h: 10, pct7d: 10 }, observedAt: new Date(clock).toISOString() } };
  const store = createStore({ env, now: () => clock });
  const run = (cmd, args, cwd) => {
    commands.push({ cmd, args, actorActive });
    if (cmd === 'git' && args[0] === 'show' && args[1].endsWith('autonomy.json')) return ok(JSON.stringify({ level }));
    if (cmd === 'git' && args[0] === 'show' && /autonomy-l[12]\.json$/u.test(args[1])) return ok(JSON.stringify({ subject: { treeHash: hashes } }));
    if (cmd === 'git' && args[0] === 'status') return ok();
    if (cmd === 'git' && args[0] === 'for-each-ref') return ok(branches);
    if (cmd === 'git' && args[0] === 'ls-remote' && args[3] === 'refs/heads/claude/*') return ok();
    if (cmd === 'git' && args[0] === 'rev-parse' && args[1]?.startsWith('HEAD:')) return ok(hashes[args[1].slice(5)]);
    if (cmd === 'git' && args[0] === 'rev-parse' && args[1] === '--git-path') return ok('.gate-result.json');
    if (cmd === 'git' && args[0] === 'rev-parse' && args[1] === '--verify') return ok(rev);
    if (cmd === 'git' && args[0] === 'rev-parse' && args[1] === 'HEAD') return ok(currentHead);
    if (cmd === 'git' && args[0] === 'rev-parse' && args[1] === 'HEAD^') return ok(rev);
    if (cmd === 'git' && args[0] === 'show-ref') return { status: 1, stdout: '' };
    if (cmd === 'git' && args[0] === 'worktree' && args[1] === 'list') return ok('\0');
    if (cmd === 'git' && args[0] === 'worktree' && args[1] === 'add') {
      fs.mkdirSync(args[4], { recursive: true });
      return ok();
    }
    if (cmd === 'git' && args[0] === 'worktree' && args[1] === 'remove') {
      fs.rmSync(args[2], { recursive: true });
      return ok();
    }
    if (cmd === 'git' && args[0] === 'diff') {
      if (args.includes('--check')) return ok();
      if (args.includes('--name-only')) return ok('docs/example.md\0');
      return ok('diff --git a/docs/example.md b/docs/example.md\n+new\n');
    }
    if (cmd === 'git' && ['apply', 'add'].includes(args[0])) return ok();
    if (cmd === 'git' && args[0] === 'commit') { currentHead = head; return ok(); }
    if (cmd === 'git' && args[0] === 'ls-remote') return ok(remote ? `${head}\trefs/heads/claude/bl-1-BL-1\n` : '');
    if (cmd === 'git' && args[0] === 'push') { events.push('push'); remote = true; return ok(); }
    if (cmd === 'bash' && args[0] === '-c') { events.push('proof'); return ok(); }
    if (cmd === 'bash' && args[0] === 'tools/ci/prepush.sh') {
      events.push('prepush');
      fs.writeFileSync(path.join(cwd, '.gate-result.json'), JSON.stringify({
        schema: '1', head, testedHead: head, base: rev, startedAt: '2026-12-09T00:00:00Z', runId: 'run-1',
        secs: 1, dirty: false, scope: 'full', verdict: 'pass', failing: null,
        required: Array.from({ length: 13 }, (_, i) => String(i + 1)),
        steps: Array.from({ length: 13 }, (_, i) => ({ id: String(i + 1), status: 'ok', secs: 1, logFile: '' })),
      }));
      return ok();
    }
    if (cmd === 'gh' && args[0] === 'repo') return ok(JSON.stringify({ nameWithOwner: 'example/repo' }));
    if (cmd === 'gh' && args[0] === 'pr' && args[1] === 'list') return ok(JSON.stringify(pr ? [pr] : []));
    if (cmd === 'gh' && args[0] === 'pr' && args[1] === 'create') {
      events.push('pr');
      pr = { number: 42, url: 'https://github.com/example/repo/pull/42', headRefName: 'claude/bl-1-BL-1',
        baseRefName: 'develop', headRefOid: head, headRepository: { nameWithOwner: 'example/repo' },
        state: 'OPEN', body: args[args.indexOf('--body') + 1] };
      return ok();
    }
    throw new Error(`unexpected command ${cmd} ${args.join(' ')}`);
  };
  const transport = {
    beginCycle() {},
    canImplement: async () => true,
    ready: async () => true,
    find: async (id) => launches.find((entry) => entry.request.id === id)?.id ?? null,
    async launch(input) {
      assert.equal(input.authorize(), true);
      const id = `job-${launches.length + 1}`;
      launches.push({ ...input, id });
      return id;
    },
    async poll(id) {
      polls.push(id);
      if (offline) throw new Error('offline');
      const request = launches.find((entry) => entry.id === id).request;
      return { status: 'done', lane: 'implement', model: 'sonnet', result: {
        requestId: request.id, gate: 'implement', rev, status: 'done', hubJobId: id,
        patch: 'diff --git a/docs/example.md b/docs/example.md\n+new\n',
      } };
    },
  };
  const options = { root, env, run, store, transport, now: () => clock,
    getFacts: async () => structuredClone(facts), getLedger: async () => [], getRounds: async () => [],
    getUsage: async () => facts.usage, delay: async (ms) => { clock += ms; },
    reviewDiff: async ({ diff }) => diff.includes('+new'),
    actor: async (...args) => {
      actorActive = true;
      try { return await implement(...args); } finally { actorActive = false; }
    } };
  const pass = (act = false) => conduct(['--root', root, ...(act ? ['--act'] : [])], options);
  const dispatchPass = () => dispatch(['--root', root], options);
  const pause = () => fs.writeFileSync(path.join(local, 'PAUSE'), '');
  return { root, env, local, facts, store, run, events, commands, launches, polls, pass, dispatchPass, pause,
    level: (value) => { level = value; }, branches: (value) => { branches = value; },
    offline: (value) => { offline = value; }, advance: (ms) => { clock += ms; } };
}

test('level-0-shows-ready-item-to-owner', async (t) => {
  const f = fixture(t);
  f.level(0);
  const result = await f.pass(true);
  assert.match(result.plan.find((entry) => entry.item === 'bl-1' && entry.kind === 'you').why, /ready to start.*BL-1/iu);
  assert.deepEqual(await f.store.listRequests(), []);
  f.level(1);
  assert.ok((await f.pass(true)).plan.some((entry) => entry.item === 'bl-1' && entry.kind === 'you'));
});

test('level-2-creates-one-implement-request', async (t) => {
  const f = fixture(t);
  const result = await f.pass(true);
  const requests = await f.store.listRequests();
  assert.equal(requests.length, 1);
  assert.equal(requests[0].kind, 'implement');
  assert.deepEqual(requests[0].context.writeScope, ['docs/example.md']);
  assert.equal(requests[0].context.cause.evidence, 'docs/BACKLOG.md#BL-1');
  assert.equal(result.plan.filter((entry) => entry.kind === 'claude' && entry.requestTemplate.kind === 'implement').length, 1);
  assert.equal(requests[0].context.rev, rev);
});

test('capacity-and-unknown-facts-fail-closed', async (t) => {
  const f = fixture(t, line());
  for (let n = 0; n < 3; n++) {
    await f.store.createRequest({ actionKey: `other-${n}`, kind: 'implement', context: { item: `other-${n}` } });
  }
  const result = await f.pass(true);
  assert.equal((await f.store.listRequests()).length, 3);
  assert.ok(result.plan.some((entry) => /parallel job cap/iu.test(entry.why)));
  f.facts.github.value.truncated.pulls = true;
  const unknown = await f.pass(true);
  assert.ok(unknown.plan.some((entry) => entry.command?.content?.health?.some((h) => h.kind === 'starter-unknown')));
  assert.equal((await f.store.listRequests()).length, 3);
});

test('redacted-backlog-and-damaged-history-fail-closed', async (t) => {
  const f = fixture(t, line());
  f.env.FAKE_TOKEN = 'documentation';
  let result = await f.pass(true);
  assert.equal((await f.store.listRequests()).length, 0);
  assert.ok(result.plan.some((entry) => entry.command?.content?.health?.some((h) => /cannot be disclosed/u.test(h.reason))));
  delete f.env.FAKE_TOKEN;
  const dir = path.join(f.local, 'requests');
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, `${'a'.repeat(64)}.json.bad-1`), '{}');
  result = await f.pass(true);
  assert.equal((await f.store.listRequests()).length, 0);
  assert.ok(result.plan.some((entry) => entry.command?.content?.health?.some((h) => /history is incomplete/u.test(h.reason))));
});

test('repeated-pass-creates-no-second-request', async (t) => {
  const f = fixture(t, line());
  await f.pass(true);
  const first = await f.store.listRequests();
  await f.pass(true);
  assert.deepEqual(await f.store.listRequests(), first);
});

test('non-stage-a-item-is-not-started', async (t) => {
  const f = fixture(t, line('BL-1', 'web/src/main.ts') + line('BL-2', 'tools/security/check.mjs') +
    line('BL-3', 'docs/releases/notes.md') + '- [ ] BL-4 No scope or proof\n' +
    '- [ ] BL-5 Unsafe command; Write scope: docs/a.md; Definition of done: Check it; Proof: node --test; rm -rf data\n');
  const result = await f.pass(true);
  assert.deepEqual(await f.store.listRequests(), []);
  assert.ok(result.plan.some((entry) => entry.command?.content?.health?.some((h) => h.kind === 'starter-unknown')));
  f.facts.github.value.truncated.pulls = true;
  assert.equal(starter({ root: f.root, facts: f.facts, requests: [], run: f.run }).items.length, 0);
});

test('started-item-is-not-started-again', async (t) => {
  const f = fixture(t, line());
  f.branches('origin/claude/bl-1-existing\n');
  assert.equal(starter({ root: f.root, facts: f.facts, requests: [], run: f.run }).items.length, 0);
  f.branches('');
  f.facts.github.value.pulls = [{ state: 'closed', merged_at: '2026-12-01', title: 'Old', body: null,
    head: { ref: 'claude/bl-1-old' } }];
  assert.equal(starter({ root: f.root, facts: f.facts, requests: [], run: f.run }).items.length, 0);
  f.facts.github.value.pulls = [];
  await f.store.createRequest({ actionKey: 'old', kind: 'implement', context: { item: 'bl-1' } });
  assert.equal(starter({ root: f.root, facts: f.facts, requests: await f.store.listRequests(), run: f.run }).items.length, 0);
});

test('dry-run-changes-nothing', async (t) => {
  const f = fixture(t, line());
  assert.ok((await f.pass()).plan.some((entry) => entry.kind === 'claude' && entry.item === 'bl-1'));
  assert.deepEqual(await f.store.listRequests(), []);
  assert.equal(f.launches.length, 0);
});

test('paused-creates-nothing', async (t) => {
  const f = fixture(t, line());
  f.pause();
  await f.pass(true);
  assert.deepEqual(await f.store.listRequests(), []);
  assert.equal((await f.dispatchPass()).reason, 'paused');
  assert.equal(f.launches.length, 0);
});

test('dispatch-runs-recovery-first', async (t) => {
  const f = fixture(t, line());
  await f.pass(true);
  f.offline(true);
  assert.equal((await f.dispatchPass()).reason, 'hub unavailable');
  const original = (await f.store.listRequests())[0];
  assert.equal(original.jobId, 'job-1');
  await f.store.createRequest({ actionKey: 'later', kind: 'implement', context: { item: 'later' } });
  f.advance(60_001);
  f.offline(false);
  assert.equal((await f.dispatchPass()).result, 'done');
  assert.equal(f.launches.length, 1);
  assert.deepEqual(f.polls, ['job-1', 'job-1']);
  assert.equal((await f.store.getRequest(original.id)).result.actor.pr, 'https://github.com/example/repo/pull/42');
});

test('dispatch-below-level-2-reports-and-does-nothing', async (t) => {
  const f = fixture(t, line());
  await f.pass(true);
  const before = await f.store.listRequests();
  f.level(1);
  assert.match((await f.dispatchPass()).reason, /below level 2/u);
  assert.deepEqual(await f.store.listRequests(), before);
  assert.equal(f.launches.length, 0);
});

test('implement-result-goes-to-actor-and-records-pr', async (t) => {
  const f = fixture(t, line());
  await f.pass(true);
  const id = (await f.store.listRequests())[0].id;
  const result = await f.dispatchPass();
  assert.equal(result.result, 'done');
  const saved = await f.store.getRequest(id);
  assert.equal(saved.status, 'Done');
  assert.equal(f.store.verify(saved.result.patch), true);
  assert.deepEqual(saved.result.actor, { result: 'done', pr: 'https://github.com/example/repo/pull/42', rev: head });
  assert.match(f.launches[0].prompt, /Improve documentation/u);
  assert.match(f.launches[0].prompt, /Document the command/u);
  assert.deepEqual(f.events, ['proof', 'prepush', 'push', 'pr']);
});

test('actor-failure-is-recorded-without-publishing', async (t) => {
  const f = fixture(t, line());
  delete f.env.FACTORY_THREAD_URL;
  await f.pass(true);
  const id = (await f.store.listRequests())[0].id;
  assert.equal((await f.dispatchPass()).result, 'failed');
  const saved = await f.store.getRequest(id);
  assert.equal(saved.status, 'Failed');
  assert.equal(saved.result.actor.result, 'failed');
  assert.equal(f.store.verify(saved.result.patch), true);
  assert.deepEqual(f.events, []);
});

test('no-diff-reviewer-never-publishes', async (t) => {
  const f = fixture(t, line());
  await f.pass(true);
  const id = (await f.store.listRequests())[0].id;
  // The real actor requires an independent review callback; the CLI has none by default.
  const result = await dispatch(['--root', f.root], {
    root: f.root, env: f.env, run: f.run, store: f.store,
    transport: { beginCycle() {}, canImplement: async () => true, ready: async () => true,
      find: async () => null,
      launch: async ({ request }) => { f.launches.push({ request, id: 'job-1' }); return 'job-1'; },
      poll: async () => ({ status: 'done', lane: 'implement', model: 'sonnet',
        result: { requestId: id, gate: 'implement', rev, status: 'done', hubJobId: 'job-1',
          patch: 'diff --git a/docs/example.md b/docs/example.md\n+new\n' } }) },
    now: () => Date.parse(f.facts.generatedAt), getUsage: async () => f.facts.usage,
  });
  assert.equal(result.reason, 'diff review unavailable');
  assert.equal((await f.store.getRequest(id)).status, 'Working');
  assert.deepEqual(f.events, ['proof']);
});

test('nothing-merges-or-pushes-outside-the-actor', async (t) => {
  const f = fixture(t, line());
  await f.pass(true);
  await f.dispatchPass();
  const pushes = f.commands.filter((entry) => entry.cmd === 'git' && entry.args[0] === 'push');
  assert.equal(pushes.length, 1);
  assert.equal(pushes[0].actorActive, true);
  assert.equal(f.commands.some((entry) => entry.args.includes('merge')), false);
  assert.match(f.launches[0].prompt, /Do not push, open a pull request, merge/u);
});
