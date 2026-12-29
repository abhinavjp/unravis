import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { spawnSync } from 'node:child_process';
import http from 'node:http';
import { collectLive, collectSnapshot, readMetrics } from './live.mjs';
import { main } from './collect-cli.mjs';
import { validateSnapshot } from './collect.mjs';
import { conductForBoard } from '../conduct/conduct.mjs';
import { readRounds } from '../rounds/read.mjs';
import { createStore } from '../dispatch/store.mjs';
import { resultPath } from '../attest/attest.mjs';
import { signResult } from '../attest/sign.mjs';
import { createBoardServer } from './server.mjs';
import { addEntry } from '../lib/ledger.mjs';

const at = '2026-12-10T12:00:00.000Z';
const now = () => Date.parse(at);
const round = { ...JSON.parse(fs.readFileSync(new URL('../../../docs/factory/vision/decisions/R1.round.json', import.meta.url), 'utf8').replace(/^\uFEFF/u, '')),
  item: 'factory-complete', roundId: 'R1', revision: 1 };

test('live board reads ledger jobs and actual conductor liveness without inventing either', async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-ledger-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: root };
  const local = path.join(root, 'Unravis', 'factory');
  fs.mkdirSync(local, { recursive: true });
  fs.writeFileSync(path.join(local, 'liveness.json'), JSON.stringify({ schema: 1,
    passAt: '2026-12-10T09:00:00.000Z', lastSuccessfulAt: '2026-12-10T09:00:00.000Z',
    state: 'success', status: 'written', paused: false }));
  addEntry(root, { id: 'job-42', at, item: 'alpha', task: 'Fix the test', taskType: 'implement',
    harness: 'hub', lane: null, model: null, effort: null, outcome: 'accepted', firstPassAccepted: null,
    scopeViolations: null, retries: null, elapsedSeconds: null, tokensIn: null, tokensOut: null,
    tokensCached: null, tokensTotal: null, costUsd: null, costBasis: null, claudeVerifyMinutes: null,
    claudeVerifyTokens: null, notes: 'Fixed the failed test' });
  const options = { root, env, now, sources: {
    conduct: () => ({ conductor: { plan: [], passTime: at }, facts: { generatedAt: at }, rounds: [] }),
    daily: () => null, metrics: () => ({}),
  } };
  const result = await collectLive(options);
  assert.equal(result.facts.ledger.entries, 1);
  assert.equal(result.facts.ledger.recent[0].item, 'alpha');
  assert.equal(result.facts.ledger.recent[0].notes, 'Fixed the failed test');
  assert.equal(result.sources.conductor.liveness.state, 'stale');
  assert.match(result.state.sentence, /conductor.*stale/u);
  fs.writeFileSync(path.join(local, 'ledger-auto.jsonl'), 'bad data\n');
  const invalid = await collectLive(options);
  assert.equal(invalid.facts.ledger, null);
});

test('live sources project known data and preserve unknowns', async () => {
  const state = { item: 'example', stage: 'implement', stages: {}, links: {}, blockers: [] };
  const facts = { generatedAt: at, git: { snapshots: [{ ref: 'origin/develop', items: { example: { value: state } } }] },
    github: { value: { pulls: [], truncated: { pulls: false } } }, usage: { unknown: true } };
  const rounds = [{ item: round.item, roundId: round.roundId, revision: round.revision, status: 'pending', round }];
  const daily = { generatedAt: at, items: [state], gates: {}, health: [], summary: { date: '2026-12-10', decisions: [], health: [] } };
  const result = await collectLive({ root: process.cwd(), now, sources: {
    conduct: () => ({ conductor: { plan: [], passTime: at }, facts, rounds }),
    daily: () => daily,
    metrics: () => ({ speed: { observedAt: at, pr: { p90: 120, n: 2 }, ci: { p90: 400, n: 3 } } }),
  } });
  assert.deepEqual(validateSnapshot(result), []);
  assert.deepEqual(result.lanes.map((l) => l.count.values), [[0], [1], [0], [0]]);
  assert.equal(result.desk.count.values[0], 1);
  assert.deepEqual(result.numbers.speed.values, [120, 400]);
  assert.equal(result.numbers.handsOff.unknown, true);
  assert.equal(result.details.daily.summary.date, '2026-12-10');
  assert.equal(result.details.hubLoad.fiveHour.unknown, true);
  assert.equal(result.facts.host, os.hostname());
});

test('source failure does not turn unknown into zero', async () => {
  const result = await collectLive({ root: process.cwd(), now, sources: {
    conduct: () => { throw new Error('offline'); }, rounds: () => { throw new Error('offline'); },
    daily: () => null, metrics: () => { throw new Error('offline'); },
  } });
  assert.equal(result.state.word, 'Cannot tell');
  assert.ok(result.lanes.every((lane) => lane.count.unknown && lane.count.values.length === 0));
  assert.equal(result.desk.count.unknown, true);
  assert.ok(Object.values(result.numbers).every((number) => number.unknown));
});

test('latest available daily data is explicitly last known', async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-daily-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: root };
  const local = path.join(root, 'Unravis', 'factory');
  fs.mkdirSync(path.join(local, 'snapshots'), { recursive: true });
  fs.mkdirSync(path.join(local, 'board'));
  const day = '2026-12-09', generatedAt = `${day}T10:00:00.000Z`;
  fs.writeFileSync(path.join(local, 'snapshots', `${day}.json`), JSON.stringify({ date: day, generatedAt,
    items: [{ item: 'old', stage: 'implement', stages: {}, links: {}, blockers: [] }], gates: {}, health: [] }));
  fs.writeFileSync(path.join(local, 'board', `summary-${day}.json`),
    JSON.stringify({ date: day, decisions: [], health: [] }));
  const result = await collectLive({ root, env, now, sources: { conduct: () => ({}), rounds: () => [], metrics: () => ({}) } });
  assert.equal(result.items[0].item, 'old');
  assert.equal(result.sources.items.source, 'daily snapshot (last known)');
  assert.equal(result.lanes[1].count.unknown, true);
  assert.equal(result.details.daily.summary.date, day);
});

test('actual conductor pipeline uses real rounds without writing real state', async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-live-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const real = path.join(root, 'real'), temporary = path.join(root, 'temporary');
  const dir = path.join(root, '.forge', round.item, 'decisions');
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, `${round.roundId}.round.json`), JSON.stringify(round));
  const facts = { generatedAt: at, git: { snapshots: [{ ref: 'origin/develop', items: {} }] },
    github: { value: { pulls: [], truncated: { pulls: false } } } };
  const calls = [];
  const result = await conductForBoard({ root, env: { LOCALAPPDATA: real }, stateDir: temporary, now,
    getFacts: () => facts, getRounds: readRounds,
    run: (cmd, args) => { calls.push([cmd, args]); return { status: 1, stdout: '' }; } });
  assert.deepEqual(result.conductor.results, []);
  assert.ok(result.conductor.plan.some((row) => row.requestTemplate?.kind === 'answer-round'));
  assert.equal(result.rounds[0].roundId, round.roundId);
  assert.equal(fs.existsSync(real), false);
  assert.ok(fs.existsSync(path.join(temporary, 'Unravis', 'factory', 'conductor.json')));
  assert.ok(calls.every(([cmd, args]) => ['git', 'gh'].includes(cmd) && !args.includes('POST')));
});

test('real attestations are verified without changing real state', async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-proof-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, '.forge'));
  const env = { LOCALAPPDATA: path.join(root, 'real') };
  const store = createStore({ env });
  const head = 'a'.repeat(40);
  let request = await store.createRequest({ actionKey: 'demo/goal', kind: 'judge',
    context: { item: 'demo', gate: 'goal-recorded', rev: head } });
  request = await store.claim(request.id, 60000);
  await store.markSubmitting(request.id, request.lease.token);
  await store.recordSubmission(request.id, request.lease.token, 'job-1');
  await store.markConsumed(request.id);
  const file = resultPath(request.id, env);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const artifact = path.join(path.dirname(file), 'proof.txt');
  fs.writeFileSync(artifact, 'proof');
  const signed = signResult({ requestId: request.id, gate: 'goal-recorded', rev: head, status: 'done',
    attests: ['goal-recorded'], artifacts: [{ path: 'proof.txt', sha256: createHash('sha256').update('proof').digest('hex') }],
    transport: 'hub', lane: 'review', model: 'sonnet', hubJobId: 'job-1' }, store.sign);
  fs.writeFileSync(file, JSON.stringify(signed));
  const state = { item: 'demo', stage: 'discover', stages: {}, links: { pr: 1 }, blockers: [] };
  const facts = { generatedAt: new Date().toISOString(),
    git: { snapshots: [{ ref: 'origin/develop', items: { demo: { value: state } } }, { ref: head, items: { demo: { value: state } } }] },
    github: { value: { pulls: [{ number: 1, state: 'open', head: { sha: head, ref: 'demo' } }],
      heads: { [head]: { statuses: [{ context: 'factory/goal-recorded', state: 'success',
        description: 'attested goal-recorded', target_url: pathToFileURL(file).href }] } },
      truncated: { pulls: false, heads: { [head]: { statuses: false } } } } } };
  const options = { root, env, getFacts: () => facts, run: () => ({ status: 1, stdout: '' }) };
  const first = await conductForBoard({ ...options, stateDir: path.join(root, 'temp1') });
  const input = { item: 'demo', gate: 'goal-recorded', rev: head };
  assert.equal(first.facts.items.demo.attestationReader(input).evidence, pathToFileURL(file).href);
  fs.writeFileSync(artifact, 'tampered');
  const second = await conductForBoard({ ...options, stateDir: path.join(root, 'temp2') });
  assert.equal(second.facts.items.demo.attestationReader(input), undefined);
  assert.equal(fs.existsSync(path.join(env.LOCALAPPDATA, 'Unravis', 'factory', 'conductor.json')), false);
});

test('metrics use real PR workflow durations and do not infer missing values', async () => {
  const calls = [];
  const runner = { gh: async (args, options) => {
    calls.push({ args, options });
    if (args[1].includes('workflows?')) return { value: JSON.stringify({ workflows: [
      { name: 'Fast gate', state: 'active', id: 1 }, { name: 'CI', state: 'active', id: 2 },
    ] }) };
    const pr = args[1].includes('/1/');
    const seconds = pr ? [10, 20] : [100, 200, 300];
    return { value: JSON.stringify({ workflow_runs: seconds.map((n) => ({ event: pr ? 'pull_request' : 'push', conclusion: 'success',
      run_started_at: new Date(now() - n * 1000).toISOString(), updated_at: at })) }) };
  } };
  const metrics = await readMetrics({ root: '/test', facts: {}, now, runner });
  assert.deepEqual(metrics.speed.pr, { n: 2, p90: 20 });
  assert.deepEqual(metrics.speed.ci, { n: 3, p90: 300 });
  assert.ok(calls.every((call) => call.options.windowsHide && call.args[0] === 'api' && call.args.length === 2));
  assert.deepEqual(await readMetrics({ root: '/test', facts: { github: { unknown: true } }, runner }), {});
});

test('metrics timestamp comes from the newest used run, not the read time', async () => {
  const old = now() - 20 * 86400000;
  const runner = { gh: async (args) => ({ value: JSON.stringify(args[1].includes('workflows?')
    ? { workflows: [{ name: 'Fast gate', state: 'active', id: 1 }, { name: 'CI', state: 'active', id: 2 }] }
    : { workflow_runs: [
      { event: args[1].includes('/1/') ? 'pull_request' : 'push', conclusion: 'success',
        run_started_at: new Date(old - 10000).toISOString(), created_at: new Date(old).toISOString() },
      { event: 'ignored', conclusion: 'success', run_started_at: at, updated_at: at },
    ] }) }) };
  const metrics = await readMetrics({ root: process.cwd(), facts: {}, now, runner });
  assert.equal(metrics.speed.observedAt, new Date(old).toISOString());
  const snapshot = await collectLive({ root: process.cwd(), now, sources: {
    conduct: () => ({}), rounds: () => [], daily: () => null, metrics: () => metrics,
  } });
  assert.equal(snapshot.numbers.speed.unknown, true);
  assert.equal(snapshot.numbers.speed.reason, 'stale');
  assert.equal(snapshot.numbers.speed.ageMs, 20 * 86400000);
});

test('metrics command timeout remains a timeout even after partial results', async () => {
  const runner = { gh: async (args) => {
    if (args[1].includes('workflows?')) return { value: JSON.stringify({ workflows: [
      { name: 'Fast gate', state: 'active', id: 1 }, { name: 'CI', state: 'active', id: 2 },
    ] }) };
    if (args[1].includes('/2/')) return { unknown: true, reason: 'timeout' };
    return { value: JSON.stringify({ workflow_runs: [{ event: 'pull_request', conclusion: 'success',
      run_started_at: new Date(now() - 10000).toISOString(), updated_at: at }] }) };
  } };
  const metrics = await readMetrics({ root: process.cwd(), now, runner });
  assert.equal(metrics.speed.reason, 'timeout');
  assert.deepEqual(metrics.speed.pr, { n: 1, p90: 10 });
  const result = await collectLive({ root: process.cwd(), now, sources: {
    conduct: () => ({}), rounds: () => [], daily: () => null, metrics: () => metrics,
  } });
  assert.equal(result.sources.metrics.reason, 'timeout');
  assert.equal(result.numbers.speed.reason, 'timeout');
  assert.deepEqual(result.numbers.speed.values, []);
});

test('evidence is resolved at the gate revision and external references remain unverified', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'board-rev-test-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const root = path.join(dir, 'repo');
  const git = (cwd, args) => {
    const result = spawnSync('git', args, { cwd, encoding: 'utf8', windowsHide: true });
    assert.equal(result.status, 0, result.stderr);
    return result.stdout.trim();
  };
  // A small repository of its own. A clone of this one reads its objects where they are, and on a slow disk git needs longer
  // than the 500 ms the board allows it, so the answer depended on the PC.
  const tracked = 'tools/factory/board/collect.mjs';
  fs.mkdirSync(path.dirname(path.join(root, tracked)), { recursive: true });
  fs.writeFileSync(path.join(root, tracked), 'export {}\n');
  git(root, ['init', '-q']);
  git(root, ['add', '.']);
  git(root, ['-c', 'user.name=t', '-c', 'user.email=t@example.test', '-c', 'commit.gpgsign=false', 'commit', '-q', '-m', 'evidence']);
  const head = git(root, ['rev-parse', 'HEAD']);
  git(root, ['remote', 'add', 'origin', 'https://dummy:secret@example.test/owner/project.git']); // made-up login, trufflehog:ignore
  fs.rmSync(path.join(root, ...tracked.split('/')));
  fs.writeFileSync(path.join(root, 'untracked.txt'), 'not in the commit');
  const state = { item: 'demo', stage: 'implement', stages: {}, links: { pr: 1 }, blockers: [] };
  const facts = { generatedAt: at, git: { snapshots: [
    { ref: 'origin/develop', items: { demo: { value: state } } },
    { ref: head, items: { demo: { value: state } } },
  ] }, github: { value: { pulls: [{ number: 1, state: 'open', head: { sha: head, ref: 'demo' } }],
    truncated: { pulls: false }, heads: {} } }, items: { demo: { packets: { state: 'pass', rev: head, evidence: tracked } } } };
  const options = { root, now, sources: { conduct: () => ({ facts, conductor: { plan: [], passTime: at } }),
    rounds: () => [], daily: () => null, metrics: () => ({}) } };
  const gate = async (ref) => {
    facts.items.demo.packets.evidence = ref;
    return (await collectLive(options)).items[0].gates.find((g) => g.name === 'packets-verified');
  };
  assert.equal((await gate(tracked)).status, 'proven');
  assert.equal((await gate(path.join(root, ...tracked.split('/')))).status, 'proven');
  for (const ref of ['untracked.txt', 'https://example.test/proof', path.join(dir, 'outside.txt')]) {
    const result = await gate(ref);
    assert.equal(result.status, 'unproven');
    assert.deepEqual(result.evidenceStatus, [{ ref, status: 'unverified' }]);
  }
  const fileUrlGate = await gate(pathToFileURL(path.join(root, ...tracked.split('/'))).href);
  assert.equal(fileUrlGate.status, 'unproven');
  assert.equal(fileUrlGate.evidenceStatus[0].status, 'unverified');
  const result = await collectLive(options);
  assert.equal(result.repo, 'owner/project');
  assert.equal(result.host, 'local');
  assert.equal(JSON.stringify(result).includes('secret'), false);
});

test('profile file URLs are redacted throughout the live snapshot', async () => {
  const win = 'file:///C:/Users/Alice/AppData/Local/Unravis/factory/results/proof.json';
  const home = path.join(os.tmpdir(), 'board-profile-alice');
  const unix = pathToFileURL(path.join(home, 'private', 'proof.json')).href;
  const result = await collectLive({ root: process.cwd(), env: { USERPROFILE: 'C:\\Users\\Alice', HOME: home }, now,
    sources: { conduct: () => ({}), rounds: () => [], metrics: () => ({}),
      daily: () => ({ summary: { evidence: [win, unix, 'file:///C:/Users/Alice'] } }) } });
  assert.deepEqual(result.details.daily.summary.evidence, ['local-state:proof.json', 'local-state:proof.json', 'local-state:profile']);
  assert.equal(JSON.stringify(result).includes('Alice'), false);
  assert.equal(JSON.stringify(result).includes(home), false);
});

test('completed sources publish partial snapshots before a stalled source', async () => {
  const progress = [];
  const result = await collectLive({ root: process.cwd(), now, sourceTimeoutMs: 30,
    onProgress: (snapshot) => progress.push(snapshot), sources: {
      conduct: () => new Promise(() => {}), rounds: () => [], daily: () => null,
      metrics: () => ({ speed: { observedAt: at, pr: { n: 1, p90: 5 }, ci: { n: 1, p90: 9 } } }),
    } });
  assert.ok(progress.some((snapshot) => snapshot.numbers.speed.values.join(',') === '5,9'));
  assert.deepEqual(result.numbers.speed.values, [5, 9]);
  assert.equal(result.sources.conductor.reason, 'timeout');
});

test('worker deadline returns completed partial sources', { skip: process.platform === 'win32' }, async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-slow-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const bin = path.join(root, 'bin');
  fs.mkdirSync(bin);
  fs.mkdirSync(path.join(root, '.forge'));
  fs.writeFileSync(path.join(bin, 'git'), '#!/bin/sh\nexit 1\n', { mode: 0o755 });
  fs.writeFileSync(path.join(bin, 'gh'), '#!/bin/sh\nexec sleep 30\n', { mode: 0o755 });
  const changes = { PATH: `${bin}${path.delimiter}${process.env.PATH}`, LOCALAPPDATA: path.join(root, 'local'),
    HUB_TOKEN_FILE: path.join(root, 'missing-token'), HUB_ENV: path.join(root, 'missing-hub') };
  const original = Object.fromEntries(Object.keys(changes).map((key) => [key, process.env[key]]));
  Object.assign(process.env, changes);
  t.after(() => { for (const [key, value] of Object.entries(original)) {
    if (value === undefined) delete process.env[key]; else process.env[key] = value;
  } });
  // The deadline must outlast the worker's start (the local sources then report progress) and fall inside the
  // stalled gh. 500 ms with a 2 s stall failed in every run of fifteen test processes at once: the worker had not
  // reported anything yet, so there was no partial snapshot to return.
  const result = await collectSnapshot({ root, timeoutMs: 3000 });
  assert.deepEqual(validateSnapshot(result), []);
  assert.equal(result.sources.conductor.reason, 'timeout');
  assert.equal(result.sources.metrics.reason, 'timeout');
  assert.notEqual(result.sources.items?.reason, 'timeout'); // the partial snapshot really completed one source
  assert.equal(result.numbers.speed.reason, 'timeout');
});

test('default endpoint survives stalled GitHub and caches the partial snapshot', { skip: process.platform === 'win32' }, async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-slow-endpoint-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const bin = path.join(root, 'bin');
  fs.mkdirSync(bin);
  fs.mkdirSync(path.join(root, '.forge'));
  fs.writeFileSync(path.join(bin, 'git'), '#!/bin/sh\nexit 1\n', { mode: 0o755 });
  fs.writeFileSync(path.join(bin, 'gh'), '#!/bin/sh\nexec sleep 15\n', { mode: 0o755 });
  const changes = { PATH: `${bin}${path.delimiter}${process.env.PATH}`, LOCALAPPDATA: path.join(root, 'local'),
    HUB_TOKEN_FILE: path.join(root, 'missing-token'), HUB_ENV: path.join(root, 'missing-hub') };
  const original = Object.fromEntries(Object.keys(changes).map((key) => [key, process.env[key]]));
  Object.assign(process.env, changes);
  t.after(() => { for (const [key, value] of Object.entries(original)) {
    if (value === undefined) delete process.env[key]; else process.env[key] = value;
  } });
  const board = createBoardServer({ root });
  const address = await board.listen();
  t.after(() => board.close());
  const request = () => new Promise((resolve, reject) => {
    http.get(`http://127.0.0.1:${address.port}/api/snapshot`, (res) => {
      let body = '';
      res.on('data', (chunk) => { body += chunk; });
      res.on('end', () => resolve({ status: res.statusCode, body }));
    }).on('error', reject);
  });
  let start = performance.now();
  const first = await request();
  const firstMs = performance.now() - start;
  assert.equal(first.status, 200);
  assert.ok(firstMs < 30000, `first request took ${firstMs} ms`);
  const snapshot = JSON.parse(first.body);
  assert.equal(snapshot.sources.observer.github.reason, 'timeout');
  assert.equal(snapshot.sources.metrics.reason, 'timeout');
  start = performance.now();
  const second = await request();
  const secondMs = performance.now() - start;
  assert.equal(second.body, first.body);
  assert.ok(secondMs < 1000, `cached request took ${secondMs} ms`);
  t.diagnostic(`stalled GitHub: first ${firstMs.toFixed(0)} ms, cached ${secondMs.toFixed(0)} ms`);
});

test('source timeouts preserve other parts and partial observations', async () => {
  const facts = { generatedAt: at, git: { snapshots: [{ ref: 'origin/develop', items: {} }] },
    github: { value: { pulls: [], truncated: { pulls: false } } }, hub: { unknown: true, reason: 'timeout' } };
  const never = () => new Promise(() => {});
  const progress = [];
  const result = await collectLive({ root: process.cwd(), now, sourceTimeoutMs: 30, sources: {
    conduct: ({ onFacts }) => { onFacts(facts); return never(); }, rounds: () => [], daily: () => null, metrics: never,
  }, onProgress: (snapshot) => progress.push(snapshot) });
  assert.equal(result.sources.conductor.reason, 'timeout');
  assert.equal(result.sources.hub.reason, 'timeout');
  assert.equal(result.sources.metrics.reason, 'timeout');
  assert.equal(result.numbers.speed.reason, 'timeout');
  assert.deepEqual(result.lanes[0].count.values, [0]);
  assert.ok(progress.some((snapshot) => snapshot.lanes[0].count.values[0] === 0 &&
    snapshot.sources.hub.reason === 'timeout'));
  assert.deepEqual(validateSnapshot(result), []);
});

test('a slow hub does not discard healthy observer facts', async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-hub-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  let observed;
  const result = await conductForBoard({ root, env: { LOCALAPPDATA: path.join(root, 'real') }, stateDir: path.join(root, 'temp'),
    deadlineMs: 3000, observerMs: 1000, hubMs: 20, hubs: { local: { name: 'local' }, remote: { name: 'remote' } },
    onFacts: (facts) => { observed = facts; }, run: () => ({ status: 1, stdout: '' }),
    boardReaders: {
      github: async () => ({ value: { pulls: [], truncated: { pulls: false } } }),
      git: async () => ({ snapshots: [{ ref: 'origin/develop', items: {} }] }),
      hub: async (hub) => hub.name === 'local' ? { value: { jobs: [], truncated: false } } : new Promise(() => {}),
      usage: async () => ({ value: { pct5h: 10, pct7d: 20 } }),
      sessions: async () => ({ episodes: {}, escalation: {} }),
    } });
  assert.equal(observed.hub.remote.reason, 'timeout');
  assert.equal(observed.hub.local.value.truncated, false);
  assert.deepEqual(result.facts.github.value.pulls, []);
  const snapshot = await collectLive({ root, sources: {
    conduct: () => result, rounds: () => [], daily: () => null, metrics: () => ({}),
  } });
  assert.equal(snapshot.sources.hub.remote.reason, 'timeout');
  assert.equal(snapshot.sources.hub.local.unknown, false);
  assert.equal(snapshot.sources.observer.github.unknown, false);
});

test('CLI validates before printing and accepts once', async () => {
  let text = '';
  const output = { write: (s) => { text += s; } };
  assert.equal(await main(['--once'], { collector: () => ({}), output }), 1);
  assert.equal(text, '');
  const snapshot = await collectLive({ root: process.cwd(), now, sources: {
    conduct: () => ({}), rounds: () => [], daily: () => null, metrics: () => ({}),
  } });
  assert.equal(await main([], { collector: () => snapshot, output }), 0);
  assert.deepEqual(JSON.parse(text), snapshot);
});

test('default server and CLI use the live pipeline offline', { skip: process.platform === 'win32' }, async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-entry-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const bin = path.join(root, 'bin');
  fs.mkdirSync(bin);
  fs.mkdirSync(path.join(root, '.forge'));
  const state = JSON.stringify({ schema: 1, item: 'alpha', title: 'Alpha', stage: 'implement',
    stages: {}, links: {}, blockers: [], history: [], decisions: [] });
  fs.writeFileSync(path.join(bin, 'git'), `#!/bin/sh
case "$1" in
  ls-tree) printf '.forge/alpha/state.json\\0' ;;
  show) case "$*" in *state.json*) printf '%s' '${state}' ;; *) printf '%s' '{"level":0}' ;; esac ;;
  *) exit 1 ;;
esac
`, { mode: 0o755 });
  fs.writeFileSync(path.join(bin, 'gh'), `#!/bin/sh
case "$2" in
  *pulls*) printf '%s' '[]' ;;
  *workflows*) printf '%s' '{"workflows":[]}' ;;
  *) exit 1 ;;
esac
`, { mode: 0o755 });
  const changes = { PATH: bin, LOCALAPPDATA: path.join(root, 'local'), HOME: root,
    HUB_TOKEN_FILE: path.join(root, 'missing-token'), HUB_ENV: path.join(root, 'missing-hub') };
  const original = Object.fromEntries(Object.keys(changes).map((key) => [key, process.env[key]]));
  Object.assign(process.env, changes);
  t.after(() => { for (const [key, value] of Object.entries(original)) {
    if (value === undefined) delete process.env[key]; else process.env[key] = value;
  } });
  const cli = spawnSync(process.execPath, [fileURLToPath(new URL('./collect-cli.mjs', import.meta.url)), '--root', root, '--once'],
    { encoding: 'utf8', windowsHide: true, timeout: 10000 });
  assert.equal(cli.status, 0, cli.stderr);
  const result = JSON.parse(cli.stdout);
  assert.deepEqual(result.lanes[1].count.values, [1]);
  assert.deepEqual(result.lanes[1].items, ['alpha']);
  await assert.rejects(collectSnapshot({ root, timeoutMs: 1 }), /deadline/u);
  const board = createBoardServer({ root });
  const address = await board.listen();
  t.after(() => board.close());
  const response = await new Promise((resolve, reject) => {
    http.get(`http://127.0.0.1:${address.port}/api/snapshot`, (res) => {
      let body = '';
      res.on('data', (chunk) => { body += chunk; });
      res.on('end', () => resolve({ status: res.statusCode, body }));
    }).on('error', reject);
  });
  assert.equal(response.status, 200);
  assert.deepEqual(JSON.parse(response.body).lanes[1].count.values, [1]);
  assert.equal(fs.existsSync(changes.LOCALAPPDATA), false);
});
