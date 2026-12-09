import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { configureGitIdentity, gitIdentity, installGitIdentity } from '../git-test-helper.mjs';
import { runCommand } from '../lib/control.mjs';
import { readAutoLedger } from '../lib/ledger.mjs';
import { gate, init, link, readState } from '../lib/state.mjs';
import { execute, main, prepareActions, readExecutionLog } from './executor.mjs';
import { plan } from './planner.mjs';

test.after(installGitIdentity());

const hash = 'a'.repeat(40);
const authorityPaths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch',
  'tools/factory/attest', 'tools/factory/merge'];

function fixture(t, level = 1) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-executor-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const local = path.join(root, 'local');
  const env = { LOCALAPPDATA: local };
  const pause = path.join(local, 'Unravis', 'factory', 'PAUSE');
  const log = path.join(local, 'Unravis', 'factory', 'conductor', 'actions.jsonl');
  const calls = [];
  const control = { level };
  const run = (cmd, args, cwd) => {
    calls.push([cmd, args, cwd]);
    if (cmd === 'git' && args[0] === 'show' && args[1] === 'origin/develop:tools/factory/autonomy.json') {
      return { status: 0, stdout: JSON.stringify({ level: control.level }) };
    }
    if (cmd === 'git' && args[0] === 'show' && /^origin\/develop:docs\/factory\/vision\/evidence\/autonomy-l[123]\.json$/u.test(args[1])) {
      const n = Number(args[1].match(/-l(\d)/u)[1]);
      const count = [0, 2, 4, 5][n];
      return { status: 0, stdout: JSON.stringify({ subject: { treeHash: Object.fromEntries(authorityPaths.slice(0, count).map((p) => [p, hash])) } }) };
    }
    if (cmd === 'git' && args[0] === 'status' && args[3] === '--') return { status: 0, stdout: '' };
    if (cmd === 'git' && args[0] === 'rev-parse' && args[1]?.startsWith('HEAD:')) return { status: 0, stdout: hash };
    if (cmd === 'gh' && args.includes('--method')) {
      if (control.onPost) control.onPost();
      return { status: 0, stdout: '{}' };
    }
    if (cmd === 'gh') return { status: 0, stdout: '[[]]' };
    if (cmd === 'schtasks') return { status: 0, stdout: '' };
    return runCommand(cmd, args, cwd);
  };
  const state = { item: 'demo', stage: 'implement', links: { pr: 42, branch: 'item/demo' }, blockers: [] };
  const pr = { number: 42, state: 'open', head: { ref: 'item/demo', sha: hash, repo: { full_name: 'owner/repo' } },
    base: { repo: { full_name: 'owner/repo' } } };
  const facts = { github: { value: { pulls: [pr], truncated: { pulls: false } } },
    items: { demo: { packets: { rev: hash, state: 'pass', evidence: 'https://example.test/packets' } } } };
  const status = (id = 'status') => ({ id, kind: 'auto', item: 'demo',
    command: { type: 'record-observed-gate', gate: 'packets-verified', head: pr.head.sha } });
  const restart = (task = 'Unravis-Housekeeping') => ({ id: 'restart', kind: 'auto', item: null,
    command: { type: 'restart-allowed-task', task } });
  const options = { root, env, run, facts, state: [state] };
  const logs = () => readExecutionLog(log);
  const setPause = () => { fs.mkdirSync(path.dirname(pause), { recursive: true }); fs.writeFileSync(pause, ''); };
  const writes = () => calls.filter(([cmd, args]) => cmd === 'schtasks' || cmd === 'gh' && args.includes('--method') ||
    cmd === 'git' && ['commit', 'worktree'].includes(args[0]) && args[1] !== 'list');
  return { root, env, run, facts, state, pr, status, restart, options, calls, control, logs, log, setPause, writes };
}

function git(f, ...args) {
  const result = runCommand('git', args, f.root);
  assert.equal(result.status, 0, `git ${args[0]} failed`);
  return result.stdout.trim();
}

function repo(t, level = 2, { localGates = true } = {}) {
  const f = fixture(t, level);
  git(f, 'init', '-b', 'develop');
  configureGitIdentity(f.root);
  fs.writeFileSync(path.join(f.root, 'proof.txt'), 'proof');
  init(f.root, 'demo', 'Demo', { stage: 'implement', links: { branch: 'item/demo' } });
  if (localGates) {
    gate(f.root, 'demo', 'packets-verified', 'pass', { evidence: ['proof.txt'] });
    gate(f.root, 'demo', 'prepush', 'pass', { evidence: ['proof.txt'] });
  }
  git(f, 'add', '--', '.forge/demo/state.json', 'proof.txt');
  git(f, 'commit', '-m', 'fixture');
  git(f, 'branch', 'item/demo');
  const head = git(f, 'rev-parse', 'HEAD');
  const state = readState(f.root, 'demo');
  f.options.state = [state];
  f.pr.head.sha = head;
  f.facts.items.demo.packets.rev = head;
  const prepush = { schema: '1', head, testedHead: head, base: hash, startedAt: 'now', runId: 'run', secs: 1,
    dirty: false, scope: 'full', verdict: 'pass', required: ['test'],
    steps: [{ id: 'test', status: 'ok', secs: 1, logFile: 'log' }], failing: null };
  f.facts.items.demo.prepush = { result: prepush, evidence: 'https://example.test/prepush' };
  f.status = (id = 'status') => ({ id, kind: 'auto', item: 'demo',
    command: { type: 'record-observed-gate', gate: 'packets-verified', head } });
  f.advance = { id: 'advance', kind: 'auto', item: 'demo', command: { type: 'advance', from: 'implement', head } };
  f.link = { id: 'link', kind: 'auto', item: 'demo', command: { type: 'link', pr: 42 } };
  return f;
}

test('pause-blocks-everything', (t) => {
  const f = fixture(t, 2);
  f.setPause();
  const result = execute([f.status(), f.restart(), { id: 'bad', kind: 'auto', command: { type: 'merge' } }],
    { ...f.options, act: true });
  assert.deepEqual(result.map((r) => [r.result, r.reason]), Array(3).fill(['refused', 'paused']));
  assert.equal(f.writes().length, 0);
  assert.deepEqual(f.logs().map((r) => r.reason), ['paused', 'paused', 'paused']);
});

test('pause-created-midway-stops-next-action', (t) => {
  const f = fixture(t);
  f.control.onPost = f.setPause;
  const result = execute([f.status('first'), f.status('second')], { ...f.options, act: true });
  assert.deepEqual(result.map((r) => r.result), ['written', 'refused']);
  assert.equal(result[1].reason, 'paused');
  assert.equal(f.writes().length, 1);
  assert.deepEqual(f.logs().map((r) => r.id), ['first', 'second']);
});

test('not-allow-listed-refused', (t) => {
  const f = fixture(t, 3);
  for (const action of [
    { id: 'merge', kind: 'auto', command: { type: 'merge' } },
    { id: 'shell', kind: 'auto', command: { type: 'sh', args: ['-c', 'anything'] } },
    { id: 'non-auto', kind: 'claude', command: { type: 'advance' } },
  ]) {
    const [result] = execute([action], { ...f.options, act: true });
    assert.equal(result.result, 'refused');
    assert.match(result.reason, /allow-listed/u);
  }
  assert.equal(f.writes().length, 0);
  assert.equal(f.logs().length, 3);
});

test('dry-run-changes-nothing', (t) => {
  const f = repo(t);
  const before = git(f, 'rev-parse', 'item/demo');
  const result = execute([f.status(), f.advance, f.link, f.restart()], f.options);
  assert.deepEqual(result.map((r) => r.result), Array(4).fill('dry-run'));
  assert.equal(git(f, 'rev-parse', 'item/demo'), before);
  assert.equal(f.writes().length, 0);
  assert.equal(f.logs().length, 4);
});

test('develop-commit-refused', (t) => {
  const f = repo(t);
  const before = git(f, 'rev-parse', 'develop');
  f.pr.head.ref = 'develop';
  f.options.state[0].links.branch = 'develop';
  const [result] = execute([f.link], { ...f.options, act: true });
  assert.equal(result.result, 'refused');
  assert.equal(result.reason, 'protected or invalid branch');
  assert.equal(git(f, 'rev-parse', 'develop'), before);
  assert.equal(f.writes().length, 0);
});

test('builder-branch-commit-refused', (t) => {
  const f = repo(t);
  git(f, 'checkout', 'item/demo');
  const before = git(f, 'rev-parse', 'HEAD');
  const [result] = execute([f.link], { ...f.options, act: true });
  assert.equal(result.result, 'refused');
  assert.match(result.reason, /builder/u);
  assert.equal(git(f, 'rev-parse', 'HEAD'), before);
  assert.equal(f.writes().length, 0);
});

test('per-action-log-written', (t) => {
  const f = fixture(t);
  execute([f.status('one'), { id: 'two', kind: 'auto', command: { type: 'not-allowed' } }], { ...f.options, act: true });
  const logs = f.logs();
  assert.deepEqual(logs.map((entry) => [entry.id, entry.result]), [['one', 'written'], ['two', 'refused']]);
  assert.ok(logs.every((entry) => Number.isFinite(entry.durationMs) && entry.durationMs >= 0));
  assert.equal(logs[1].reason, 'not allow-listed auto action');
});

test('level-0-refuses-act', (t) => {
  const f = fixture(t, 0);
  const [result] = execute([f.status()], { ...f.options, act: true });
  assert.equal(result.result, 'refused');
  assert.match(result.reason, /level 1/u);
  assert.equal(f.writes().length, 0);
  assert.equal(f.logs()[0].reason, result.reason);
});

test('level-1-allows-statuses-only', (t) => {
  const f = repo(t, 1);
  const develop = git(f, 'rev-parse', 'develop');
  const result = execute([f.status(), f.restart(), f.link, f.advance], { ...f.options, act: true });
  assert.deepEqual(result.map((r) => r.result), ['written', 'refused', 'refused', 'committed-local']);
  assert.match(result[1].reason, /level 2/u);
  assert.match(result[2].reason, /level 2/u);
  assert.equal(git(f, 'rev-parse', 'develop'), develop);
  assert.notEqual(git(f, 'rev-parse', 'item/demo'), develop);
  assert.equal(git(f, 'show', '--format=', '--name-only', 'item/demo'), '.forge/demo/state.json');
  assert.equal(JSON.parse(git(f, 'show', 'item/demo:.forge/demo/state.json')).stage, 'review');
});

test('pause-refuses-act', (t) => {
  const f = repo(t);
  f.setPause();
  const result = execute([f.advance, f.link], { ...f.options, act: true });
  assert.deepEqual(result.map((r) => r.reason), ['paused', 'paused']);
  assert.equal(f.writes().length, 0);
  assert.deepEqual(f.logs().map((r) => r.reason), ['paused', 'paused']);
});

test('cli-act-flag-cannot-override', async (t) => {
  const f = fixture(t, 0);
  const options = { ...f.options, getFacts: async () => f.facts, makePlan: () => [f.status()] };
  assert.equal((await main(['--act'], options))[0].reason, 'effective autonomy below level 1');
  f.control.level = 1;
  f.setPause();
  assert.equal((await main(['--act'], options))[0].reason, 'paused');
  assert.equal(f.writes().length, 0);
  await assert.rejects(main(['--act', '--level=3'], options), /Usage/u);
});

test('no-branch-item-waits', (t) => {
  const f = fixture(t, 2);
  for (const pr of [null, { ...f.pr, state: 'closed', merged_at: '2026-12-08T00:00:00Z' }]) {
    f.facts.github.value.pulls = pr ? [pr] : [];
    const action = { id: 'close', kind: 'auto', item: 'demo', command: { type: 'close-on-merge', pr: 42 } };
    const [planned] = prepareActions([action], f.options);
    assert.equal(planned.kind, 'wait');
    assert.equal(planned.guard.reason, 'no-branch');
    const [result] = execute([action], { ...f.options, act: true });
    assert.equal(result.result, 'wait');
    assert.equal(result.reason, 'no-branch');
  }
  assert.equal(f.writes().length, 0);
});

test('restart-task-only-from-allow-list', (t) => {
  const f = fixture(t, 2);
  const result = execute([f.restart('Unravis-Housekeeping'), f.restart('DiskSweep'),
    f.restart('Unravis-Housekeeping & bad'), f.restart('Unravis rc slot')], { ...f.options, act: true });
  assert.deepEqual(result.map((r) => r.result), ['written', 'refused', 'refused', 'refused']);
  assert.deepEqual(f.calls.filter(([cmd]) => cmd === 'schtasks').map(([, args]) => args),
    [['/run', '/tn', 'Unravis-Housekeeping']]);
  assert.deepEqual(f.logs().slice(1).map((r) => r.reason), Array(3).fill('task not in watchdog allow-list'));
});

test('link-commits-only-the-item-state', (t) => {
  const f = repo(t, 2);
  const env = { ...process.env };
  for (const key of Object.keys(gitIdentity)) delete env[key];
  const ident = spawnSync('git', ['var', 'GIT_AUTHOR_IDENT'], { cwd: f.root, env, encoding: 'utf8' });
  assert.equal(ident.status, 0, ident.stderr);
  assert.match(ident.stdout, /^Factory Test <factory-test@example\.invalid> /u);
  assert.equal(git(f, 'config', '--local', 'commit.gpgsign'), 'false');
  git(f, 'config', '--local', 'user.name', 'Different Local Name');
  git(f, 'config', '--local', 'user.email', 'local@example.invalid');
  const develop = git(f, 'rev-parse', 'develop');
  const [result] = execute([f.link], { ...f.options, act: true });
  assert.equal(result.result, 'committed-local');
  assert.equal(git(f, 'rev-parse', 'develop'), develop);
  assert.equal(git(f, 'show', '--format=', '--name-only', 'item/demo'), '.forge/demo/state.json');
  assert.equal(git(f, 'show', '-s', '--format=%an <%ae>|%cn <%ce>', 'item/demo'),
    'Factory Test <factory-test@example.invalid>|Factory Test <factory-test@example.invalid>');
  assert.equal(JSON.parse(git(f, 'show', 'item/demo:.forge/demo/state.json')).links.pr, 42);
});

test('stale-head-and-ineligible-advance-are-refused', (t) => {
  const f = repo(t, 1);
  const before = git(f, 'rev-parse', 'item/demo');
  f.facts.items.demo.packets.state = 'fail';
  assert.equal(execute([f.advance], { ...f.options, act: true })[0].reason, 'advance no longer eligible');
  f.facts.items.demo.packets.state = 'pass';
  f.pr.head.sha = 'b'.repeat(40);
  assert.equal(execute([f.advance], { ...f.options, act: true })[0].reason, 'branch head is unavailable or changed');
  assert.equal(git(f, 'rev-parse', 'item/demo'), before);
});

test('gate-writes-require-observed-evidence-at-head', (t) => {
  const f = fixture(t);
  const status = f.status();
  for (const gateName of ['owner-approved', 'merge-sentinel', 'not-a-gate']) {
    assert.equal(execute([{ ...status, command: { ...status.command, gate: gateName } }], { ...f.options, act: true })[0].result, 'refused');
  }
  f.facts.items.demo.packets.rev = 'b'.repeat(40);
  assert.equal(execute([status], { ...f.options, act: true })[0].reason, 'observed gate evidence unavailable');
  assert.equal(f.writes().length, 0);
});

test('pause-during-authority-check-blocks-write', (t) => {
  const f = fixture(t);
  const run = (cmd, args, root) => {
    const result = f.run(cmd, args, root);
    if (cmd === 'git' && args[0] === 'show' && args[1] === 'origin/develop:tools/factory/autonomy.json') f.setPause();
    return result;
  };
  assert.equal(execute([f.status()], { ...f.options, run, act: true })[0].reason, 'paused');
  assert.equal(f.writes().length, 0);
});

test('pause-after-worktree-reservation-blocks-state-commit', (t) => {
  const f = repo(t, 1);
  const before = git(f, 'rev-parse', 'item/demo');
  const run = (cmd, args, root) => {
    const result = f.run(cmd, args, root);
    if (cmd === 'git' && args[0] === 'worktree' && args[1] === 'add' && result.status === 0) f.setPause();
    return result;
  };
  assert.equal(execute([f.advance], { ...f.options, run, act: true })[0].reason, 'paused');
  assert.equal(git(f, 'rev-parse', 'item/demo'), before);
  assert.equal(f.calls.some(([cmd, args]) => cmd === 'git' && args[0] === 'commit'), false);
  assert.equal(git(f, 'worktree', 'list', '--porcelain').includes('refs/heads/item/demo'), false);
});

test('level-reduction-stops-next-action', (t) => {
  const f = fixture(t, 1);
  f.control.onPost = () => { f.control.level = 0; };
  const results = execute([f.status('one'), f.status('two')], { ...f.options, act: true });
  assert.deepEqual(results.map((entry) => entry.result), ['written', 'refused']);
  assert.equal(results[1].reason, 'effective autonomy below level 1');
  assert.equal(f.writes().length, 1);
});

test('advance-without-local-gate-records-fails-closed', (t) => {
  const f = repo(t, 1, { localGates: false });
  const before = git(f, 'rev-parse', 'item/demo');
  const [result] = execute([f.advance], { ...f.options, act: true });
  assert.equal(result.result, 'refused');
  assert.equal(result.reason, 'state change rejected by factory');
  assert.equal(git(f, 'rev-parse', 'item/demo'), before);
});

test('open-head-only-items-use-observer-snapshot', (t) => {
  const f = fixture(t);
  f.facts.git = { snapshots: [{ ref: 'origin/develop', items: {} },
    { ref: hash, items: { demo: { value: f.state } } }] };
  const [result] = execute([f.status()], { ...f.options, state: undefined, act: true });
  assert.equal(result.result, 'written');
  f.facts.git.snapshots[1].items.demo = { unknown: true };
  assert.equal(execute([f.status()], { ...f.options, state: undefined, act: true })[0].reason, 'no-branch');
});

test('planner-no-branch-wait-is-normalized', (t) => {
  const f = fixture(t);
  f.facts.generatedAt = '2026-12-09T00:00:00Z';
  f.facts.github.value.pulls = [];
  const planned = plan(f.facts, [f.state], [], [], null);
  const [result] = execute(planned, f.options);
  assert.equal(result.action.kind, 'wait');
  assert.equal(result.action.guard.reason, 'no-branch');
  assert.equal(result.reason, 'no-branch');
});

test('hub-outcome-uses-existing-ledger-and-is-idempotent', (t) => {
  const f = fixture(t, 2);
  const file = path.join(f.env.LOCALAPPDATA, 'Unravis', 'factory', 'ledger-auto.jsonl');
  const entry = { id: 'job-1', at: '2026-12-08T00:00:00Z', item: null, task: 'job',
    taskType: 'implement', harness: 'hub', lane: null, model: null, effort: null, outcome: 'pending',
    firstPassAccepted: null, scopeViolations: null, retries: null, elapsedSeconds: null, tokensIn: null,
    tokensOut: null, tokensCached: null, tokensTotal: null, costUsd: null, costBasis: null,
    claudeVerifyMinutes: null, claudeVerifyTokens: null, notes: null };
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(entry) + '\n');
  f.facts.generatedAt = '2026-12-09T00:00:00Z';
  f.facts.hubOutcomes = [{ id: 'job-1', entry: { ...entry, outcome: 'accepted' },
    evidence: { pr: { closed: true, merged: false } } }];
  const action = { id: 'derive', kind: 'auto', item: null, command: { type: 'derive-hub-outcome', job: 'job-1' } };
  assert.equal(execute([action], { ...f.options, act: true })[0].result, 'written');
  const actual = readAutoLedger(file).entries.get('job-1');
  assert.equal(actual.outcome, 'rejected');
  assert.equal(actual.basis, 'derived');
  assert.equal(execute([action], { ...f.options, act: true })[0].result, 'unchanged');
  assert.equal(fs.readFileSync(file, 'utf8').trim().split('\n').length, 2);
});

test('timed-out-worktree-add-is-unregistered-and-pruned', (t) => {
  const f = repo(t);
  const before = git(f, 'rev-parse', 'item/demo');
  const run = (cmd, args, cwd) => {
    const result = f.run(cmd, args, cwd);
    if (cmd === 'git' && args[0] === 'worktree' && args[1] === 'add' && result.status === 0) {
      return { status: null, error: Object.assign(new Error('timeout'), { code: 'ETIMEDOUT' }) };
    }
    return result;
  };
  const [result] = execute([f.link], { ...f.options, run, act: true });
  assert.equal(result.reason, 'branch is unavailable or checked out');
  assert.equal(git(f, 'rev-parse', 'item/demo'), before);
  assert.ok(f.calls.some(([cmd, args]) => cmd === 'git' && args[0] === 'worktree' && args[1] === 'remove' && args[2] === '--force'));
  assert.ok(f.calls.some(([cmd, args]) => cmd === 'git' && args[0] === 'worktree' && args[1] === 'prune'));
  assert.ok(!git(f, 'worktree', 'list', '--porcelain').includes('refs/heads/item/demo'));
  assert.deepEqual(fs.readdirSync(path.dirname(f.log)).filter((name) => name.startsWith('executor-')), []);
});

test('failed-cleanup-preserves-commit-outcome-and-can-be-retried', (t) => {
  const f = repo(t);
  const run = (cmd, args, cwd) => {
    if (cmd === 'git' && args[0] === 'worktree' && args[1] === 'remove') return { status: 1, stdout: '' };
    return f.run(cmd, args, cwd);
  };
  assert.equal(execute([f.link], { ...f.options, run, act: true })[0].result, 'committed-local');
  const local = path.dirname(f.log);
  const name = fs.readdirSync(local).find((entry) => entry.startsWith('executor-'));
  assert.ok(name);
  const dir = path.join(local, name);
  assert.ok(!fs.existsSync(path.join(dir, 'owner')));
  const aged = new Date(Date.now() - 11 * 60 * 1000);
  fs.utimesSync(dir, aged, aged);
  execute([], { ...f.options, act: true });
  assert.ok(!fs.existsSync(dir));
  assert.ok(!git(f, 'worktree', 'list', '--porcelain').includes('refs/heads/item/demo'));
});

test('stale-executor-worktrees-are-swept-without-touching-others', (t) => {
  const f = repo(t);
  const local = path.dirname(f.log);
  fs.mkdirSync(local, { recursive: true });
  const old = path.join(local, 'executor-ABC123');
  const fresh = path.join(local, 'executor-DEF456');
  const other = path.join(local, 'builder-ABC123');
  const active = path.join(local, 'executor-GHI789');
  const orphan = path.join(local, 'executor-JKL012');
  for (const [dir, branch] of [[old, 'item/demo'], [fresh, 'fresh'], [other, 'other'], [active, 'active']]) {
    if (branch !== 'item/demo') git(f, 'branch', branch);
    fs.mkdirSync(dir);
    git(f, 'worktree', 'add', path.join(dir, 'worktree'), branch);
  }
  fs.writeFileSync(path.join(active, 'owner'), String(process.pid));
  fs.mkdirSync(orphan);
  const aged = new Date(Date.now() - 11 * 60 * 1000);
  for (const dir of [old, other, active, orphan]) fs.utimesSync(dir, aged, aged);
  execute([], f.options);
  assert.ok(fs.existsSync(old), 'dry-run must not clean worktrees');
  f.setPause();
  execute([], { ...f.options, act: true });
  assert.ok(fs.existsSync(old), 'pause must not clean worktrees');
  fs.unlinkSync(path.join(f.env.LOCALAPPDATA, 'Unravis', 'factory', 'PAUSE'));
  execute([], { ...f.options, act: true });
  assert.ok(!fs.existsSync(old));
  assert.ok(!fs.existsSync(orphan));
  for (const dir of [fresh, other, active]) assert.ok(fs.existsSync(path.join(dir, 'worktree')));
  const inventory = git(f, 'worktree', 'list', '--porcelain');
  assert.ok(!inventory.includes('refs/heads/item/demo'));
  for (const branch of ['fresh', 'other', 'active']) assert.ok(inventory.includes(`refs/heads/${branch}`));
  assert.ok(f.calls.some(([cmd, args]) => cmd === 'git' && args[0] === 'worktree' && args[1] === 'prune'));
});

test('prune-preserves-unrelated-missing-worktrees', (t) => {
  const f = repo(t);
  const local = path.dirname(f.log);
  const other = path.join(f.root, 'builder-worktree');
  git(f, 'branch', 'builder');
  git(f, 'worktree', 'add', other, 'builder');
  fs.rmSync(other, { recursive: true });
  const fresh = path.join(local, 'executor-VWX234');
  fs.mkdirSync(fresh, { recursive: true });
  git(f, 'branch', 'fresh-missing');
  git(f, 'worktree', 'add', path.join(fresh, 'worktree'), 'fresh-missing');
  fs.rmSync(fresh, { recursive: true });
  const stale = path.join(local, 'executor-ABC123');
  fs.mkdirSync(stale, { recursive: true });
  git(f, 'worktree', 'add', path.join(stale, 'worktree'), 'item/demo');
  const aged = new Date(Date.now() - 11 * 60 * 1000);
  fs.utimesSync(stale, aged, aged);
  execute([], { ...f.options, act: true });
  const inventory = git(f, 'worktree', 'list', '--porcelain');
  assert.ok(inventory.includes('refs/heads/builder'));
  assert.ok(inventory.includes('refs/heads/fresh-missing'));
  assert.ok(!inventory.includes('refs/heads/item/demo'));
  assert.ok(f.calls.some(([cmd, args]) => cmd === 'git' && args[0] === 'worktree' && args[1] === 'prune' && args.includes('--expire=never')));
});

test('sweep-unregisters-aged-checkout-whose-directory-is-gone', (t) => {
  const f = repo(t);
  const dir = path.join(path.dirname(f.log), 'executor-STU901');
  fs.mkdirSync(dir, { recursive: true });
  git(f, 'worktree', 'add', path.join(dir, 'worktree'), 'item/demo');
  fs.rmSync(dir, { recursive: true });
  const metadata = path.resolve(f.root, git(f, 'rev-parse', '--git-path', 'worktrees'));
  const registration = fs.readdirSync(metadata).map((name) => path.join(metadata, name, 'gitdir'))
    .find((file) => path.resolve(fs.readFileSync(file, 'utf8').trim()) === path.resolve(dir, 'worktree', '.git'));
  assert.ok(registration);
  execute([], { ...f.options, act: true });
  assert.ok(git(f, 'worktree', 'list', '--porcelain').includes('refs/heads/item/demo'), 'fresh registrations remain');
  const aged = new Date(Date.now() - 11 * 60 * 1000);
  fs.utimesSync(registration, aged, aged);
  execute([], { ...f.options, act: true });
  assert.ok(!git(f, 'worktree', 'list', '--porcelain').includes('refs/heads/item/demo'));
});

test('sweep-does-not-delete-other-repositories-checkouts', (t) => {
  const f = repo(t);
  const other = repo(t);
  const parent = path.dirname(f.log);
  const dir = path.join(parent, 'executor-MNO345');
  fs.mkdirSync(dir, { recursive: true });
  git(other, 'worktree', 'add', path.join(dir, 'worktree'), 'item/demo');
  const aged = new Date(Date.now() - 11 * 60 * 1000);
  fs.utimesSync(dir, aged, aged);
  const orphan = path.join(parent, 'executor-PQR678');
  fs.mkdirSync(path.join(orphan, 'worktree'), { recursive: true });
  fs.utimesSync(orphan, aged, aged);
  execute([], { ...f.options, act: true });
  assert.ok(fs.existsSync(path.join(dir, 'worktree', '.git')));
  assert.ok(git(other, 'worktree', 'list', '--porcelain').includes('refs/heads/item/demo'));
  assert.ok(!fs.existsSync(orphan));
});

test('local-state-commits-are-idempotent-on-replan', (t) => {
  for (const type of ['link', 'advance']) {
    const f = repo(t);
    f.facts.generatedAt = '2026-12-09T00:00:00Z';
    const action = type === 'advance'
      ? plan(f.facts, f.options.state, [], [], null).find((entry) => entry.command?.type === 'advance')
      : f.link;
    assert.ok(action);
    const [first] = execute([action], { ...f.options, act: true });
    assert.equal(first.result, 'committed-local');
    assert.match(first.reason, /local.*later conductor step.*push/u);
    const commit = git(f, 'rev-parse', 'item/demo');
    const repeated = type === 'advance'
      ? plan(f.facts, f.options.state, [], [], null).find((entry) => entry.command?.type === 'advance')
      : { ...f.link };
    assert.deepEqual(repeated, action);
    assert.equal(execute([repeated], { ...f.options, act: true })[0].result, 'already-applied');
    assert.equal(git(f, 'rev-parse', 'item/demo'), commit);
    assert.equal(f.calls.filter(([cmd, args]) => cmd === 'git' && args[0] === 'commit').length, 1);
    assert.equal(f.calls.some(([cmd, args]) => cmd === 'git' && args[0] === 'push'), false);
  }
});

test('changed-local-state-is-not-mistaken-for-idempotent-action', (t) => {
  const f = repo(t);
  assert.equal(execute([f.link], { ...f.options, act: true })[0].result, 'committed-local');
  const worktree = path.join(f.root, 'manual-worktree');
  git(f, 'worktree', 'add', worktree, 'item/demo');
  link(worktree, 'demo', { thread: 'different' });
  const result = runCommand('git', ['commit', '-am', 'unrelated state change'], worktree);
  assert.equal(result.status, 0);
  git(f, 'worktree', 'remove', worktree);
  assert.equal(execute([f.link], { ...f.options, act: true })[0].reason, 'branch head is unavailable or changed');
});

test('intents-precede-mutations-and-unfinished-attempts-are-visible', (t) => {
  const f = fixture(t);
  f.control.onPost = () => {
    const raw = fs.readFileSync(f.log, 'utf8').trim().split('\n').map(JSON.parse);
    assert.equal(raw.length, 1);
    assert.deepEqual([raw[0].event, raw[0].id, raw[0].type, raw[0].item, raw[0].head],
      ['intent', 'status', 'record-observed-gate', 'demo', hash]);
    assert.ok(Number.isFinite(Date.parse(raw[0].ts)));
    assert.equal(readExecutionLog(f.log)[0].result, 'unfinished');
  };
  assert.equal(execute([f.status()], { ...f.options, act: true })[0].result, 'written');
  const lines = fs.readFileSync(f.log, 'utf8').trim().split('\n').map(JSON.parse);
  assert.deepEqual(lines.map((row) => row.event), ['intent', 'outcome']);
  assert.deepEqual([lines[1].type, lines[1].item, lines[1].head], [lines[0].type, lines[0].item, lines[0].head]);
  assert.equal(lines[1].invocation, lines[0].invocation);
  const unfinished = { ...lines[0], invocation: 'interrupted' };
  fs.appendFileSync(f.log, JSON.stringify(unfinished) + '\n');
  assert.deepEqual(readExecutionLog(f.log).map((row) => row.result), ['written', 'unfinished']);
  assert.ok(fs.readFileSync(f.log, 'utf8').split('\n').every((line) => Buffer.byteLength(line) < 2048));
});

test('partial-log-line-recovers-without-concatenating-the-next-intent', (t) => {
  const f = fixture(t);
  fs.mkdirSync(path.dirname(f.log), { recursive: true });
  fs.writeFileSync(f.log, '{"event":"intent","id":"partial"');
  assert.equal(readExecutionLog(f.log)[0].result, 'unfinished');
  assert.equal(execute([f.status()], { ...f.options, act: true })[0].result, 'written');
  const records = readExecutionLog(f.log);
  assert.deepEqual(records.map((entry) => entry.result), ['unfinished', 'written']);
  assert.equal(records[1].id, 'status');
});

test('fork-and-unverified-head-repositories-are-refused', (t) => {
  const f = repo(t);
  const before = git(f, 'rev-parse', 'item/demo');
  for (const [head, base] of [['fork/repo', 'owner/repo'], [null, 'owner/repo'], ['owner/repo', null]]) {
    f.pr.head.repo = head ? { full_name: head } : null;
    f.pr.base.repo = base ? { full_name: base } : null;
    for (const action of [f.link, f.advance, f.status()]) {
      const [result] = execute([action], { ...f.options, act: true });
      assert.equal(result.result, 'refused');
      assert.match(result.reason, /repository.*fork/u);
    }
  }
  assert.equal(git(f, 'rev-parse', 'item/demo'), before);
  assert.equal(f.writes().length, 0);
});

test('close-on-merge-fails-closed-with-open-branch', (t) => {
  const f = repo(t);
  const before = git(f, 'rev-parse', 'item/demo');
  const action = { id: 'close', kind: 'auto', item: 'demo', command: { type: 'close-on-merge', pr: 42 } };
  const [result] = execute([action], { ...f.options, act: true });
  assert.equal(result.result, 'refused');
  assert.equal(result.reason, 'merge has no safe state branch');
  assert.equal(git(f, 'rev-parse', 'item/demo'), before);
});

test('restart-cooldown-persists-by-action-key-and-expires', (t) => {
  const f = fixture(t, 2);
  let now = Date.parse('2026-12-09T00:00:00Z');
  const options = { ...f.options, act: true, now: () => now };
  const action = { ...f.restart(), key: 'task-key' };
  assert.equal(execute([action], options)[0].result, 'written');
  assert.deepEqual(execute([{ ...action, id: 'new-id' }], options).map((row) => [row.result, row.reason]), [['skipped', 'cooldown']]);
  assert.equal(execute([{ ...action, key: 'another-key' }], options)[0].result, 'written');
  now += 10 * 60 * 1000 - 1;
  assert.equal(execute([action], options)[0].reason, 'cooldown');
  now++;
  assert.equal(execute([action], options)[0].result, 'written');
  assert.equal(f.calls.filter(([cmd]) => cmd === 'schtasks').length, 3);
  assert.equal(f.logs().filter((row) => row.restartStartedAt).length, 3);
});

test('restart-cooldown-survives-interruption-and-overlap', (t) => {
  const f = fixture(t, 2);
  const now = Date.parse('2026-12-09T00:00:00Z');
  const options = { ...f.options, act: true, now: () => now };
  const action = f.restart();
  let overlapping;
  const run = (cmd, args, cwd) => {
    if (cmd === 'schtasks') {
      overlapping = execute([action], options)[0];
      throw new Error('interrupted restart');
    }
    return f.run(cmd, args, cwd);
  };
  assert.equal(execute([action], { ...options, run })[0].reason, 'task restart failed');
  assert.deepEqual([overlapping.result, overlapping.reason], ['skipped', 'cooldown']);
  assert.deepEqual(execute([action], options).map((row) => [row.result, row.reason]), [['skipped', 'cooldown']]);
  assert.equal(f.calls.filter(([cmd]) => cmd === 'schtasks').length, 0);
  const rows = f.logs();
  assert.ok(rows[0].restartStartedAt);
  assert.deepEqual(rows.map((row) => row.result), ['refused', 'skipped', 'skipped']);
});

test('process-crash-leaves-unfinished-intent-and-persistent-cooldown', (t) => {
  const f = fixture(t, 2);
  const start = Date.now();
  const source = `
    import { execute } from ${JSON.stringify(new URL('./executor.mjs', import.meta.url).href)};
    const paths = ${JSON.stringify(authorityPaths)};
    const hash = ${JSON.stringify(hash)};
    const run = (cmd, args) => {
      if (cmd === 'schtasks') process.exit(73);
      if (args[0] === 'show' && args[1].endsWith('autonomy.json')) return { status: 0, stdout: '{"level":2}' };
      if (args[0] === 'show') return { status: 0, stdout: JSON.stringify({ subject: { treeHash: Object.fromEntries(paths.map(p => [p, hash])) } }) };
      if (args[0] === 'status') return { status: 0, stdout: '' };
      if (args[0] === 'rev-parse') return { status: 0, stdout: hash };
      return { status: 1 };
    };
    execute([${JSON.stringify(f.restart())}], { root: ${JSON.stringify(f.root)},
      env: ${JSON.stringify(f.env)}, run, act: true, now: () => ${start} });
  `;
  const child = spawnSync(process.execPath, ['--input-type=module', '-e', source], { encoding: 'utf8' });
  assert.equal(child.status, 73, child.stderr);
  assert.equal(f.logs()[0].result, 'unfinished');
  assert.ok(f.logs()[0].restartStartedAt);
  assert.equal(execute([f.restart()], { ...f.options, act: true, now: () => start + 1 })[0].reason, 'cooldown');
  const lock = fs.readdirSync(path.dirname(f.log)).find((name) => name.endsWith('.lock'));
  assert.ok(lock);
  const aged = new Date(Date.now() - 11 * 60 * 1000);
  fs.utimesSync(path.join(path.dirname(f.log), lock), aged, aged);
  assert.equal(execute([f.restart()], { ...f.options, act: true, now: () => start + 10 * 60 * 1000 })[0].result, 'written');
});
