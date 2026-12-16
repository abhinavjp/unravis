import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { once } from 'node:events';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { makeAnswers } from '../../decisions/lib/answers.mjs';
import { createStore } from '../dispatch/store.mjs';
import { readRounds } from '../rounds/read.mjs';
import { conduct, main } from './conduct.mjs';
import { plan } from './planner.mjs';

const head = 'a'.repeat(40);
const repo = { full_name: 'owner/repo' };
const action = { id: 'restart', key: 'housekeeping', kind: 'auto', item: null,
  why: 'restart', command: { type: 'restart-allowed-task', task: 'Unravis-Housekeeping' }, guard: { level: 2 }, evidence: [] };
const authorityPaths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest', 'tools/factory/merge'];
const sha = (text) => createHash('sha256').update(text).digest('hex');

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'conduct-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, '.forge'));
  const env = { LOCALAPPDATA: path.join(root, 'local') };
  const local = path.join(env.LOCALAPPDATA, 'Unravis', 'factory');
  const calls = [];
  let level = 2, roundReads = 0;
  const run = (cmd, args) => {
    calls.push([cmd, args]);
    if (cmd === 'git' && args[0] === 'show' && args[1] === 'origin/develop:tools/factory/autonomy.json') {
      return { status: 0, stdout: JSON.stringify({ level }) };
    }
    if (cmd === 'git' && args[0] === 'show' && /^origin\/develop:docs\/factory\/vision\/evidence\/autonomy-l[123]\.json$/u.test(args[1])) {
      const n = Number(args[1].match(/-l(\d)/u)[1]);
      return { status: 0, stdout: JSON.stringify({ subject: { treeHash: Object.fromEntries(authorityPaths.slice(0, [0, 2, 4, 5][n]).map((p) => [p, head])) } }) };
    }
    if (cmd === 'git' && args[0] === 'status') return { status: 0, stdout: '' };
    if (cmd === 'git' && args[0] === 'rev-parse') return { status: 0, stdout: head };
    if (cmd === 'git' && args[0] === 'worktree') return { status: 0, stdout: '\0' };
    if (cmd === 'schtasks') return { status: 0, stdout: '' };
    throw new Error(`Unexpected command ${cmd}`);
  };
  const item = { item: 'demo', stage: 'implement', stages: { implement: { updatedAt: '2026-12-09T12:00:00.000Z' } },
    links: { pr: 42, branch: 'demo' }, blockers: [] };
  const pr = { number: 42, state: 'open', head: { sha: head, ref: 'demo', repo }, base: { ref: 'develop', repo },
    html_url: 'https://example.test/pr/42' };
  const check = { name: 'fast-build', status: 'completed', conclusion: 'failure', html_url: 'https://example.test/check' };
  const facts = { generatedAt: '2026-12-09T12:00:00.000Z',
    git: { snapshots: [{ ref: 'origin/develop', items: { demo: { value: item } } },
      { ref: head, items: { demo: { value: item } } }], links: [], divergences: [] },
    github: { value: { pulls: [pr], heads: { [head]: { checkRuns: [check], statuses: [], requiredChecks: [{ name: 'fast-build' }] } },
      truncated: { pulls: false, heads: { [head]: { checkRuns: false, statuses: false } } } } },
    items: { demo: { packets: { state: 'pass', rev: head, evidence: 'https://example.test/packets' } } },
    usage: { value: { label: 'proxy', pct5h: 10, pct7d: 20 }, observedAt: '2026-12-09T12:00:00.000Z' } };
  const options = { root, env, run, getFacts: async () => structuredClone(facts),
    getRounds: (opts) => { roundReads++; return readRounds(opts); } };
  return { root, env, local, facts, check, calls, options, setLevel: (n) => { level = n; },
    roundReads: () => roundReads, restarts: () => calls.filter(([cmd]) => cmd === 'schtasks').length };
}

test('dry-run-default', async (t) => {
  const f = fixture(t);
  const result = await conduct({ ...f.options, makePlan: () => [action] });
  assert.deepEqual(result.plan, [action]);
  assert.deepEqual(result.results, []);
  assert.equal(f.restarts(), 0);
});

test('verified merged item is recorded once before planning', async (t) => {
  const f = fixture(t);
  const github = f.facts.github.value;
  const mergedAt = '2026-12-09T11:00:00.000Z';
  const verifiedAt = f.facts.generatedAt;
  Object.assign(github.pulls[0], { state: 'closed', merged_at: mergedAt, merge_commit_sha: head });
  github.lookups = { numbers: { 42: true } };
  const file = path.join(f.local, 'closed.json');
  let checks = 0;
  const options = { ...f.options, now: () => Date.parse(verifiedAt), verifyAncestor: (sha) => {
    checks++;
    return sha === head;
  } };
  assert.equal((await conduct(options)).plan.some((action) => action.item === 'demo'), false);
  const expected = { schema: 1, items: { demo: { pr: 42, mergeSha: head, mergedAt, verifiedAt } } };
  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')), expected);
  const old = new Date('2026-12-01T00:00:00Z');
  fs.utimesSync(file, old, old);
  const expectedMtime = fs.statSync(file).mtimeMs;
  assert.equal((await conduct(options)).plan.some((action) => action.item === 'demo'), false);
  assert.equal(checks, 1);
  assert.equal(fs.statSync(file).mtimeMs, expectedMtime);
  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')), expected);
});

test('act-needs-flag', async (t) => {
  const f = fixture(t);
  const opts = { ...f.options, makePlan: () => [action] };
  await main(['--root', f.root], opts);
  assert.equal(f.restarts(), 0);
  const result = await main(['--root', f.root, '--act'], opts);
  assert.equal(result.results[0].result, 'written');
  assert.equal(f.restarts(), 1);
  await assert.rejects(main(['--root', f.root, '--plan', '--act'], opts), /Conflicting/u);
});

test('second-pass-same-plan-no-duplicate', async (t) => {
  const f = fixture(t);
  const opts = { ...f.options, makePlan: () => [action], act: true };
  const first = await conduct(opts), second = await conduct(opts);
  assert.deepEqual(first.plan, second.plan);
  assert.equal(first.results[0].result, 'written');
  assert.equal(second.results[0].reason, 'cooldown');
  assert.equal(f.restarts(), 1);
});

test('concurrent-passes-one-runs', async (t) => {
  const f = fixture(t);
  let unblock, entered;
  const ready = new Promise((resolve) => { entered = resolve; });
  const blocked = new Promise((resolve) => { unblock = resolve; });
  const first = conduct({ ...f.options, getFacts: async () => { entered(); await blocked; return f.facts; } });
  await ready;
  await assert.rejects(conduct(f.options), /already running/u);
  unblock();
  assert.ok((await first).plan.length);
  assert.ok((await conduct(f.options)).plan.length);
});

test('stale-lock-expires', async (t) => {
  const f = fixture(t);
  const owner = path.join(f.local, 'conductor.lock', 'owner');
  fs.mkdirSync(owner, { recursive: true });
  const marker = path.join(owner, '2147483647-dead');
  fs.writeFileSync(marker, '');
  const past = new Date(Date.now() - 11 * 60 * 1000);
  fs.utimesSync(marker, past, past);
  assert.ok((await conduct(f.options)).plan.length);
  assert.equal(fs.existsSync(marker), false);
  fs.mkdirSync(owner, { recursive: true });
  const alive = path.join(owner, `${process.pid}-alive`);
  fs.writeFileSync(alive, '');
  fs.utimesSync(alive, past, past);
  await assert.rejects(conduct(f.options), /already running/u);
});

test('corrupt-cache-rebuilt', async (t) => {
  const f = fixture(t);
  await conduct(f.options);
  const cache = path.join(f.local, 'conductor-cache.json');
  fs.writeFileSync(cache, '{broken');
  const result = await conduct(f.options);
  assert.equal(result.cacheHit, false);
  assert.equal(f.roundReads(), 2);
  assert.equal(JSON.parse(fs.readFileSync(cache, 'utf8')).key.length, 64);
  assert.equal((await conduct(f.options)).cacheHit, true);
});

test('duration-recorded', async (t) => {
  const f = fixture(t);
  const result = await conduct(f.options);
  const record = JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8'));
  assert.equal(record.passTime, result.passTime);
  assert.ok(Number.isFinite(Date.parse(record.passTime)));
  assert.ok(Number.isFinite(record.durationMs) && record.durationMs >= 0);
  assert.equal(record.planHash, sha(JSON.stringify(result.plan, (_, x) => x && typeof x === 'object' && !Array.isArray(x)
    ? Object.fromEntries(Object.keys(x).sort().map((key) => [key, x[key]])) : x)));
});

test('cache-miss-when-check-turns-green', async (t) => {
  const f = fixture(t);
  const before = await conduct(f.options);
  assert.ok(before.plan.some((entry) => entry.kind === 'claude'));
  f.check.conclusion = 'success';
  const after = await conduct(f.options);
  assert.equal(after.cacheHit, false);
  assert.ok(after.plan.some((entry) => entry.command?.type === 'advance'));
  assert.equal(after.plan.some((entry) => entry.kind === 'claude'), false);
});

test('cache-hit-when-all-facts-equal', async (t) => {
  const f = fixture(t);
  let plans = 0;
  const opts = { ...f.options, makePlan: (...args) => { plans++; return plan(...args); } };
  const first = await conduct(opts), second = await conduct(opts);
  assert.equal(first.cacheHit, false);
  assert.equal(second.cacheHit, true);
  assert.equal(f.roundReads(), 1);
  assert.equal(plans, 2);
  assert.deepEqual(second.plan, first.plan);
});

test('round-derivation-reused-with-new-observation-time', async (t) => {
  const f = fixture(t);
  const first = await conduct(f.options);
  f.facts.generatedAt = '2026-12-09T12:01:00.000Z';
  f.facts.usage.value.pct5h = 11;
  const second = await conduct(f.options);
  assert.equal(second.cacheHit, false);
  assert.equal(second.roundsHit, true);
  assert.equal(f.roundReads(), 1);
  assert.notDeepEqual(second.plan, first.plan);
  assert.equal((await conduct(f.options)).cacheHit, true);
});

test('cache-miss-when-request-added', async (t) => {
  const f = fixture(t);
  const before = await conduct(f.options);
  const diagnosis = before.plan.find((entry) => entry.kind === 'claude');
  assert.ok(diagnosis);
  const store = createStore({ env: f.env });
  await store.createRequest({ actionKey: diagnosis.key, kind: 'judge', context: { item: 'demo', gate: 'prepush' } });
  const after = await conduct(f.options);
  assert.equal(after.cacheHit, false);
  assert.equal(after.plan.some((entry) => entry.key === diagnosis.key), false);
});

test('scheduled-level-0-is-shadow', async (t) => {
  const f = fixture(t);
  f.setLevel(0);
  const opts = { ...f.options, makePlan: () => [action] };
  const shadow = await main(['--root', f.root, '--scheduled'], opts);
  assert.deepEqual(shadow.plan, [action]);
  assert.equal(f.restarts(), 0);
  f.setLevel(2);
  const active = await main(['--root', f.root, '--scheduled'], opts);
  assert.equal(active.results[0].result, 'written');
  assert.equal(f.restarts(), 1);
});

test('output-is-written-before-acting-and-failure-is-recorded', async (t) => {
  const f = fixture(t);
  let acted = 0;
  const opts = { ...f.options, act: true, makePlan: () => [action], runActions: () => { acted++; return []; } };
  const blocked = path.join(f.root, 'not-a-directory');
  fs.writeFileSync(blocked, 'file');
  await assert.rejects(conduct({ ...opts, out: path.join(blocked, 'plan.json') }));
  assert.equal(acted, 0);
  let record = JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8'));
  assert.ok(record.error);
  assert.equal(record.planHash.length, 64);

  const out = path.join(f.root, 'plan.json');
  await assert.rejects(conduct({ ...opts, out, runActions: () => {
    assert.deepEqual(JSON.parse(fs.readFileSync(out, 'utf8')), [action]);
    acted++;
    throw new Error('action failed after starting');
  } }), /action failed after starting/u);
  assert.equal(acted, 1);
  record = JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8'));
  assert.equal(record.error, 'action failed after starting');
  assert.equal(record.planHash.length, 64);
  assert.ok(record.durationMs >= 0);
  const success = await conduct(opts);
  assert.equal(success.planHash, record.planHash);
  assert.equal(Object.hasOwn(JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8')), 'error'), false);
});

test('partial-action-failure-records-a-conductor-pass', async (t) => {
  const f = fixture(t);
  let acted = 0;
  await assert.rejects(conduct({ ...f.options, act: true, makePlan: () => [action], runActions: () => {
    acted++;
    throw new Error('partial action failure');
  } }), /partial action failure/u);
  assert.equal(acted, 1);
  const record = JSON.parse(fs.readFileSync(path.join(f.local, 'conductor.json'), 'utf8'));
  assert.equal(record.error, 'partial action failure');
  assert.equal(record.planHash.length, 64);
  assert.ok(Number.isFinite(Date.parse(record.passTime)));
  assert.ok(record.durationMs >= 0);
});

test('hard-lock-age-expires-live-owner-with-safe-release', async (t) => {
  const f = fixture(t);
  let time = Date.parse('2026-12-09T12:00:00.000Z');
  let unblockFirst, enteredFirst, unblockSecond, enteredSecond;
  const readyFirst = new Promise((resolve) => { enteredFirst = resolve; });
  const readySecond = new Promise((resolve) => { enteredSecond = resolve; });
  const blockedFirst = new Promise((resolve) => { unblockFirst = resolve; });
  const blockedSecond = new Promise((resolve) => { unblockSecond = resolve; });
  const opts = { ...f.options, now: () => time, lockMaxAgeMs: 1000 };
  const first = conduct({ ...opts, getFacts: async () => { enteredFirst(); await blockedFirst; return f.facts; } });
  await readyFirst;
  const owner = path.join(f.local, 'conductor.lock', 'owner');
  const marker = path.join(owner, fs.readdirSync(owner)[0]);
  assert.deepEqual(JSON.parse(fs.readFileSync(marker, 'utf8')), { pid: process.pid, startedAt: new Date(time).toISOString() });
  time += 999;
  await assert.rejects(conduct(opts), /already running/u);
  time++;
  const second = conduct({ ...opts, getFacts: async () => { enteredSecond(); await blockedSecond; return f.facts; } });
  await readySecond;
  assert.equal(fs.existsSync(marker), false);
  unblockFirst();
  await first;
  await assert.rejects(conduct(opts), /already running/u);
  unblockSecond();
  const result = await second;
  assert.match(result.notes.join(' '), /expired.*lock/iu);
  assert.ok((await conduct(opts)).plan.length);
});

test('default-hard-lock-age-expires-live-pid-and-prints-note', (t) => {
  const f = fixture(t);
  const owner = path.join(f.local, 'conductor.lock', 'owner');
  fs.mkdirSync(owner, { recursive: true });
  const marker = path.join(owner, `${process.pid}-old`);
  fs.writeFileSync(marker, JSON.stringify({ pid: process.pid, startedAt: new Date(Date.now() - 30 * 60 * 1000 - 1000).toISOString() }));
  const child = runCli(f, [], { plan: [], results: [] });
  assert.equal(child.status, 0, child.stderr);
  assert.match(child.stdout, /expired.*lock/iu);
  assert.equal(fs.existsSync(marker), false);
});

test('running-pass-cli-skips-with-code-three-and-help-documents-it', (t) => {
  const f = fixture(t);
  const owner = path.join(f.local, 'conductor.lock', 'owner');
  fs.mkdirSync(owner, { recursive: true });
  fs.writeFileSync(path.join(owner, `${process.pid}-live`),
    JSON.stringify({ pid: process.pid, startedAt: new Date().toISOString() }));
  const file = fileURLToPath(new URL('../factory.mjs', import.meta.url));
  const env = { ...process.env, ...f.env };
  const skipped = spawnSync(process.execPath, [file, 'conduct', '--root', f.root], { encoding: 'utf8', env });
  assert.equal(skipped.status, 3, skipped.stderr);
  assert.equal(skipped.stdout, '');
  assert.equal(skipped.stderr, 'conduct: conductor pass already running\n');
  const help = spawnSync(process.execPath, [file, 'conduct', '--help'], { encoding: 'utf8', env });
  assert.equal(help.status, 0, help.stderr);
  assert.match(help.stdout, /3.*already running.*skipped/iu);
});

test('observation-timestamps-do-not-rewrite-round-cache', async (t) => {
  const f = fixture(t);
  f.facts.github.observedAt = f.facts.generatedAt;
  f.facts.git.problem = { unknown: true, reason: 'unavailable', since: f.facts.generatedAt };
  f.facts.sessions = { episodes: { value: { generatedAt: '2026-12-09T10:00:00.000Z' },
    observedAt: f.facts.generatedAt, stale: false, ageMs: 100 } };
  f.facts.hub = { local: { value: { jobs: [{ id: 'job', created: 1000, ageMs: 100 }] },
    observedAt: f.facts.generatedAt, source: 'local' } };
  const first = await conduct(f.options);
  const cache = path.join(f.local, 'conductor-cache.json');
  const past = new Date('2020-01-01T00:00:00.000Z');
  fs.utimesSync(cache, past, past);
  const before = fs.statSync(cache);
  f.facts.generatedAt = '2026-12-09T12:01:00.000Z';
  f.facts.usage.observedAt = f.facts.generatedAt;
  f.facts.github.observedAt = f.facts.generatedAt;
  f.facts.git.problem.since = f.facts.generatedAt;
  f.facts.sessions.episodes.observedAt = f.facts.generatedAt;
  f.facts.sessions.episodes.ageMs += 60000;
  f.facts.hub.local.observedAt = f.facts.generatedAt;
  f.facts.hub.local.value.jobs[0].ageMs += 60000;
  const second = await conduct(f.options);
  assert.equal(second.cacheHit, true);
  assert.equal(second.roundsHit, true);
  assert.equal(f.roundReads(), 1);
  assert.notDeepEqual(second.plan, first.plan);
  assert.equal(fs.statSync(cache).mtimeMs, before.mtimeMs);
  f.facts.sessions.episodes.value.generatedAt = '2026-12-09T10:01:00.000Z';
  assert.equal((await conduct(f.options)).cacheHit, false);
  assert.equal(f.roundReads(), 1);
  f.facts.hub.local.value.jobs[0].created++;
  assert.equal((await conduct(f.options)).cacheHit, false);
});

function runCli(f, args, { plan: actions, results, actual = false }) {
  const script = `
    import { cli } from ${JSON.stringify(new URL('./conduct.mjs', import.meta.url).href)};
    const actions = ${JSON.stringify(actions)}, results = ${JSON.stringify(results)};
    process.exitCode = await cli(${JSON.stringify(['--root', f.root, ...args])}, {
      env: ${JSON.stringify(f.env)}, getFacts: () => ({}), getLedger: () => [], getRequests: () => [],
      getRounds: () => [], makePlan: () => actions,
      ${actual ? '' : 'runActions: () => results,'}
    });
  `;
  return spawnSync(process.execPath, ['--input-type=module', '-e', script], { encoding: 'utf8' });
}

test('cli-prints-execution-outcomes-and-exit-status', (t) => {
  const f = fixture(t);
  const other = { ...action, id: 'second', key: 'second' };
  const third = { ...action, id: 'third', key: 'third' };
  const actions = [action, other, third];
  const results = [{ action, result: 'written' }, { action: other, result: 'refused', reason: 'not allowed' },
    { action: third, result: 'refused', reason: 'paused' }];
  const text = runCli(f, ['--act'], { plan: actions, results });
  assert.equal(text.status, 0, text.stderr);
  assert.match(text.stdout, /result \| restart \| executed/u);
  assert.match(text.stdout, /result \| second \| refused \| not allowed/u);
  assert.match(text.stdout, /result \| third \| refused \| paused/u);
  const json = runCli(f, ['--act', '--json'], { plan: actions, results });
  assert.equal(json.status, 0, json.stderr);
  assert.deepEqual(JSON.parse(json.stdout), { plan: actions, results, notes: [] });

  const refused = results.slice(1);
  for (const args of [['--act'], ['--act', '--json']]) {
    const child = runCli(f, args, { plan: [other, third], results: refused });
    assert.equal(child.status, 1, child.stderr);
    if (args.includes('--json')) assert.deepEqual(JSON.parse(child.stdout).results, refused);
    else assert.match(child.stdout, /refused \| paused/u);
  }
  assert.equal(runCli(f, ['--act'], { plan: [], results: [] }).status, 0);
  assert.equal(runCli(f, [], { plan: [action], results: refused }).status, 0);
  const wait = { ...action, kind: 'wait' };
  assert.equal(runCli(f, ['--act'], { plan: [wait], results: refused }).status, 0);
  assert.equal(runCli(f, ['--act'], { plan: [action], results: [{ action, result: 'skipped', reason: 'cooldown' }] }).status, 0);
  assert.equal(runCli(f, ['--act'], { plan: [action], results: [{ action, result: 'paused', reason: 'paused' }] }).status, 1);

  fs.writeFileSync(path.join(f.local, 'PAUSE'), '');
  const paused = runCli(f, ['--act', '--json'], { plan: [action], results: [], actual: true });
  assert.equal(paused.status, 1, paused.stderr);
  assert.deepEqual(JSON.parse(paused.stdout).results, [{ action, result: 'refused', reason: 'paused' }]);
  const pausedText = runCli(f, ['--act'], { plan: [action], results: [], actual: true });
  assert.equal(pausedText.status, 1, pausedText.stderr);
  assert.match(pausedText.stdout, /result \| restart \| refused \| paused/u);
});

test('out-flag-writes-plan-json', async (t) => {
  const f = fixture(t);
  const out = path.join(f.root, 'output', 'plan.json');
  const result = await main(['--root', f.root, '--json', '--out', out], f.options);
  assert.deepEqual(JSON.parse(fs.readFileSync(out, 'utf8')), result.plan);
  assert.ok(result.plan.some((entry) => entry.kind === 'claude'));
  assert.equal(f.restarts(), 0);
});

test('decision-file-change-invalidates-cache', async (t) => {
  const f = fixture(t);
  const dir = path.join(f.root, '.forge', 'factory-complete', 'decisions');
  fs.mkdirSync(dir, { recursive: true });
  const round = JSON.parse(fs.readFileSync(new URL('../../../.forge/factory-complete/decisions/R1.round.json', import.meta.url), 'utf8').replace(/^\uFEFF/u, ''));
  fs.writeFileSync(path.join(dir, 'R1.round.json'), JSON.stringify(round));
  const before = await conduct(f.options);
  assert.ok(before.plan.some((entry) => entry.requestTemplate?.kind === 'answer-round'));
  const selections = Object.fromEntries(round.questions.map((question) => [question.id, { status: 'custom', custom: 'yes' }]));
  fs.writeFileSync(path.join(dir, 'R1.answers.json'), JSON.stringify(makeAnswers(round, selections, '2026-12-09T12:00:00.000Z')));
  const after = await conduct(f.options);
  assert.equal(after.cacheHit, false);
  assert.equal(after.plan.some((entry) => entry.requestTemplate?.kind === 'answer-round'), false);
});

test('usage-and-ledger-change-invalidate-cache', async (t) => {
  const f = fixture(t);
  let rows = [];
  const opts = { ...f.options, getLedger: () => rows };
  await conduct(opts);
  f.facts.usage.value.pct5h = 95;
  const usage = await conduct(opts);
  assert.equal(usage.cacheHit, false);
  assert.ok(usage.plan.some((entry) => entry.why === 'Usage proxy has reached the reserve'));
  rows = [{ actionKey: 'another', kind: 'judge', context: { item: 'demo', gate: 'prepush' }, startedAt: 0 }];
  assert.equal((await conduct(opts)).cacheHit, false);
});

test('pause-stops-explicit-act', async (t) => {
  const f = fixture(t);
  fs.mkdirSync(f.local, { recursive: true });
  fs.writeFileSync(path.join(f.local, 'PAUSE'), '');
  const result = await conduct({ ...f.options, act: true, makePlan: () => [action] });
  assert.equal(result.results[0].reason, 'paused');
  assert.equal(f.restarts(), 0);
});

test('malformed-request-history-fails-closed', async (t) => {
  const f = fixture(t);
  const before = await conduct(f.options);
  assert.ok(before.plan.some((entry) => entry.kind === 'claude'));
  const requests = path.join(f.local, 'requests');
  fs.mkdirSync(requests, { recursive: true });
  const key = 'incomplete', id = sha(key);
  fs.writeFileSync(path.join(requests, `${id}.json`), JSON.stringify({ id, actionKey: key, status: 'Done' }));
  const after = await conduct(f.options);
  assert.equal(after.cacheHit, false);
  assert.equal(after.plan.some((entry) => entry.kind === 'claude'), false);
  assert.ok(after.plan.some((entry) => entry.why === 'Running jobs are unknown'));
});

test('ledger-tail-bytes-invalidate-cache', async (t) => {
  const f = fixture(t);
  const opts = { ...f.options, getLedger: () => [] };
  await conduct(opts);
  const file = path.join(f.local, 'ledger-auto.jsonl');
  fs.writeFileSync(file, 'changed tail\n');
  assert.equal((await conduct(opts)).cacheHit, false);
});

test('interrupted-pass-replans-unfinished-actions', { timeout: 10000 }, async (t) => {
  const f = fixture(t);
  const second = { ...action, id: 'second', key: 'second' };
  const script = `
    import { conduct } from ${JSON.stringify(new URL('./conduct.mjs', import.meta.url).href)};
    import { execute } from ${JSON.stringify(new URL('./executor.mjs', import.meta.url).href)};
    const root = process.argv[1], local = process.argv[2];
    const actions = ${JSON.stringify([action, second])};
    const paths = ${JSON.stringify(authorityPaths)};
    const hash = ${JSON.stringify(head)};
    const run = (cmd, args) => {
      if (cmd === 'git' && args[0] === 'show' && args[1].endsWith('autonomy.json')) return { status: 0, stdout: '{"level":2}' };
      if (cmd === 'git' && args[0] === 'show') {
        const n = Number(args[1].match(/-l(\\d)/)[1]);
        return { status: 0, stdout: JSON.stringify({ subject: { treeHash: Object.fromEntries(paths.slice(0, [0, 2, 4, 5][n]).map((p) => [p, hash])) } }) };
      }
      if (cmd === 'git' && args[0] === 'status') return { status: 0, stdout: '' };
      if (cmd === 'git' && args[0] === 'rev-parse') return { status: 0, stdout: hash };
      if (cmd === 'git' && args[0] === 'worktree') return { status: 0, stdout: '\\0' };
      if (cmd === 'schtasks') return { status: 0, stdout: '' };
      throw new Error('unexpected runner call');
    };
    await conduct({ root, env: { LOCALAPPDATA: local }, run, act: true,
      getFacts: () => ({ generatedAt: '2026-12-09T12:00:00.000Z' }),
      makePlan: () => actions,
      runActions: (list, opts) => {
        execute([list[0]], opts);
        process.stdout.write('first-complete\\n');
        return new Promise(() => { setInterval(() => {}, 1000); });
      } });
  `;
  const child = spawn(process.execPath, ['--input-type=module', '-e', script, f.root, f.env.LOCALAPPDATA], { stdio: ['ignore', 'pipe', 'pipe'] });
  t.after(() => { if (child.exitCode === null && child.signalCode === null) child.kill(); });
  const [message] = await once(child.stdout, 'data');
  assert.match(message.toString(), /first-complete/u);
  await assert.rejects(conduct(f.options), /already running/u);
  child.kill('SIGKILL');
  await once(child, 'close');
  const owner = path.join(f.local, 'conductor.lock', 'owner');
  const marker = path.join(owner, fs.readdirSync(owner)[0]);
  const past = new Date(Date.now() - 11 * 60 * 1000);
  fs.utimesSync(marker, past, past);
  const result = await conduct({ ...f.options, act: true, makePlan: () => [action, second] });
  assert.deepEqual(result.results.map((entry) => entry.result), ['skipped', 'written']);
  assert.equal(result.results[0].reason, 'cooldown');
  assert.equal(f.restarts(), 1);
});

test('only-owner-actions-do-not-fail-cli', (t) => {
  const f = fixture(t);
  const you = { id: 'decision', key: 'decision', kind: 'you', item: 'demo', why: 'Answer decision',
    since: f.facts.generatedAt, requestTemplate: { kind: 'answer-round', roundId: 'R1', revision: 1 }, guard: { owner: true }, evidence: [] };
  const child = runCli(f, ['--act', '--json'], { plan: [you], results: [], actual: true });
  assert.equal(child.status, 0, child.stderr);
  assert.deepEqual(JSON.parse(child.stdout).plan, [you]);
  assert.equal(JSON.parse(child.stdout).results.some((entry) => entry.action.command?.type === 'write-daily-summary'), false);
});
