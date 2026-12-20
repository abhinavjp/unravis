import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { configureGitIdentity, installGitIdentity } from '../git-test-helper.mjs';
import { attest, resultPath } from '../attest/attest.mjs';
import { signResult } from '../attest/sign.mjs';
import { createStore } from '../dispatch/store.mjs';
import { gate, init, readState } from '../lib/state.mjs';
import { readSessions } from '../observe/sessions.mjs';
import { validate as validateGateResult } from '../lib/gate-result.mjs';
import { conduct } from './conduct.mjs';
import { plan } from './planner.mjs';

test.after(installGitIdentity());

const head = 'a'.repeat(40);
const other = 'b'.repeat(40);
const runner = fileURLToPath(new URL('./fixtures/wiring/runner.mjs', import.meta.url));
const digest = (value) => createHash('sha256').update(value).digest('hex');
const repo = { full_name: 'owner/repo' };
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(paths.map((name) => [name, head]));

function fixture(t, stage = 'discover') {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'conduct-wiring-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true, maxRetries: 5 }));
  const git = spawnSync('git', ['init', '-q', root], { encoding: 'utf8', windowsHide: true });
  assert.equal(git.status, 0, git.stderr);
  configureGitIdentity(root);
  const env = { LOCALAPPDATA: path.join(root, 'local') };
  const local = path.join(env.LOCALAPPDATA, 'Unravis', 'factory');
  fs.mkdirSync(local, { recursive: true });
  fs.writeFileSync(path.join(root, 'evidence.txt'), 'manual proof');
  init(root, 'demo', 'Fixture', { stage, links: { pr: 42, branch: 'demo', thread: null, backlog: [] } });
  const statuses = [];
  let currentHead = head, diff = '';
  const run = (command, args) => {
    if (command === 'git' && args[0] === 'show') {
      return { status: 0, stdout: args[1].endsWith('autonomy.json') ? '{"level":2}' : JSON.stringify({ subject: { treeHash: hashes } }) };
    }
    if (command === 'git' && args[0] === 'status') return { status: 0, stdout: '' };
    if (command === 'git' && args[0] === 'diff') return { status: 0, stdout: diff };
    if (command === 'git' && args[0] === 'rev-parse' && args[1] === '--git-path') {
      return { status: 0, stdout: '.git/factory/gate-result.json\n' };
    }
    if (command === 'git' && args[0] === 'rev-parse') return { status: 0, stdout: `${head}\n` };
    if (command === 'gh' && args.includes('POST')) {
      const field = (name) => args.find((arg) => arg.startsWith(`${name}=`))?.slice(name.length + 1);
      statuses.unshift({ context: field('context'), state: field('state'), description: field('description'), target_url: field('target_url') });
      return { status: 0, stdout: '{}' };
    }
    if (command === 'gh') return { status: 0, stdout: JSON.stringify([statuses]) };
    throw new Error(`Unexpected command: ${command}`);
  };
  const store = createStore({ env });
  const getFacts = () => {
    const state = readState(root, 'demo');
    const now = new Date().toISOString();
    const pr = { number: 42, state: 'open', head: { sha: currentHead, ref: 'demo', repo },
      base: { ref: 'develop', repo }, html_url: 'https://example.test/pr/42' };
    const check = { name: 'fast-build', status: 'completed', conclusion: 'success', html_url: 'https://example.test/check' };
    return { generatedAt: now, fixtureHead: currentHead, fixtureDiff: diff,
      git: { snapshots: [{ ref: 'origin/develop', items: { demo: { value: state } } },
        { ref: currentHead, items: { demo: { value: state } } }], links: [], divergences: [] },
      github: { value: { pulls: [pr], heads: { [currentHead]: { statuses, checkRuns: [check], requiredChecks: [{ name: 'fast-build' }] } },
        truncated: { pulls: false, heads: { [currentHead]: { statuses: false, checkRuns: false } } }, findings: [] } },
      sessions: readSessions({ stateDir: local }),
      items: { demo: { packets: { rev: head, state: 'pass', evidence: 'https://example.test/packets' } } },
      usage: { value: { label: 'proxy', pct5h: 10, pct7d: 10 }, observedAt: now } };
  };
  const pass = async () => {
    fs.writeFileSync(path.join(root, 'observation.json'), JSON.stringify(getFacts()));
    const result = spawnSync(process.execPath, [runner, '--root', root, '--dry-run', '--json'], {
      env: { ...process.env, ...env }, encoding: 'utf8', windowsHide: true,
    });
    assert.equal(result.status, 0, result.stderr);
    assert.equal(result.stderr, '');
    const output = JSON.parse(result.stdout);
    assert.deepEqual(output.results, []);
    return output.plan;
  };
  async function prepare() {
    let request = await store.createRequest({ actionKey: 'demo/goal-recorded', kind: 'judge',
      context: { item: 'demo', gate: 'goal-recorded', rev: head } });
    request = await store.claim(request.id, 60000);
    await store.markSubmitting(request.id, request.lease.token);
    request = await store.recordSubmission(request.id, request.lease.token, 'job-1');
    const file = resultPath(request.id, env);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    const artifact = path.join(path.dirname(file), 'proof.txt');
    fs.writeFileSync(artifact, 'verified evidence');
    const value = { requestId: request.id, gate: 'goal-recorded', rev: head, status: 'done',
      attests: ['goal-recorded'], artifacts: [{ path: 'proof.txt', sha256: digest('verified evidence') }],
      transport: 'hub', lane: 'review', model: 'sonnet', hubJobId: 'job-1' };
    const write = (signed) => fs.writeFileSync(file, JSON.stringify(signed));
    write(signResult(value, store.sign));
    return { request, file, artifact, value, write,
      publish: () => attest(request.id, { root, env, run, store }) };
  }
  const gateFile = path.join(root, '.git', 'factory', 'gate-result.json');
  const writePrepush = (result) => {
    fs.mkdirSync(path.dirname(gateFile), { recursive: true });
    fs.writeFileSync(gateFile, JSON.stringify(result));
  };
  return { root, env, local, statuses, store, pass, prepare, writePrepush, gateFile, run, getFacts,
    changeHead: (value, files) => { currentHead = value; diff = files; } };
}

const advances = (plan) => plan.filter((entry) => entry.command?.type === 'advance');
const waiting = (plan, reason) => plan.some((entry) => entry.kind === 'wait' && entry.why.includes(reason));

test('attested-gate-counted-after-verified-result', async (t) => {
  const f = fixture(t);
  const prepared = await f.prepare();
  assert.equal(advances(await f.pass()).length, 0);
  f.statuses.push({ context: 'factory/goal-recorded', state: 'success', description: 'attested goal-recorded',
    target_url: pathToFileURL(prepared.file).href });
  assert.equal(advances(await f.pass()).length, 0, 'an unconsumed result is not proof');
  f.statuses.length = 0;
  assert.equal((await prepared.publish()).result, 'written');
  const plan = await f.pass();
  assert.equal(advances(plan).length, 1);
  assert.deepEqual(advances(plan)[0].evidence, [pathToFileURL(prepared.file).href]);
  f.statuses.length = 0;
  assert.equal(advances(await f.pass()).length, 0, 'consumption without publication is not proof');
});

test('forged-result-not-counted', async (t) => {
  const f = fixture(t);
  const prepared = await f.prepare();
  assert.equal((await prepared.publish()).result, 'written');
  prepared.write(signResult(prepared.value, Buffer.alloc(32, 9)));
  let plan = await f.pass();
  assert.equal(advances(plan).length, 0);
  assert.ok(waiting(plan, 'goal-recorded is unknown'));
  prepared.write(signResult({ ...prepared.value, rev: other }, f.store.sign));
  assert.equal(advances(await f.pass()).length, 0);
  prepared.write(signResult({ ...prepared.value, requestId: 'c'.repeat(64) }, f.store.sign));
  assert.equal(advances(await f.pass()).length, 0);
  prepared.write(signResult({ ...prepared.value, gate: 'plan-complete', attests: ['plan-complete'] }, f.store.sign));
  assert.equal(advances(await f.pass()).length, 0);
  prepared.write(signResult(prepared.value, f.store.sign));
  fs.utimesSync(prepared.file, new Date('2000-01-01T00:00:00Z'), new Date('2000-01-01T00:00:00Z'));
  assert.equal(advances(await f.pass()).length, 0);
  prepared.write(signResult(prepared.value, f.store.sign));
  fs.writeFileSync(prepared.artifact, 'changed');
  assert.equal(advances(await f.pass()).length, 0);
});

test('carry-forward-rechecks-changed-files', async (t) => {
  const f = fixture(t);
  const prepared = await f.prepare();
  assert.equal((await prepared.publish()).result, 'written');
  f.statuses[0].description = `carried-from ${head}: attested goal-recorded`;
  f.changeHead(other, 'docs/readme.md\0');
  let plan = await f.pass();
  assert.equal(advances(plan).length, 1);
  assert.match(advances(plan)[0].why, new RegExp(`carried-from ${head}`, 'u'));
  for (const files of ['src/code.js\0', '.forge/demo/state.json\0', 'docs/ci/policy.md\0', 'docs/readme.md']) {
    f.changeHead(other, files);
    plan = await f.pass();
    assert.equal(advances(plan).length, 0, files);
  }
});

test('changed-attestation-invalidates-pass-cache', async (t) => {
  const f = fixture(t);
  const prepared = await f.prepare();
  assert.equal((await prepared.publish()).result, 'written');
  const options = { root: f.root, env: f.env, run: f.run, getFacts: f.getFacts, getLedger: () => [] };
  assert.equal((await conduct(options)).cacheHit, false);
  assert.equal((await conduct(options)).cacheHit, true);
  fs.writeFileSync(prepared.artifact, 'tampered');
  const changed = await conduct(options);
  assert.equal(changed.cacheHit, false);
  assert.equal(advances(changed.plan).length, 0);
  assert.equal((await conduct(options)).cacheHit, true);
});

test('hand-recorded-labelled-in-plan', async (t) => {
  const f = fixture(t);
  gate(f.root, 'demo', 'goal-recorded', 'pass', { rev: head, evidence: ['evidence.txt'], manual: true });
  let plan = await f.pass();
  assert.ok(waiting(plan, 'goal-recorded (hand-recorded): pass'));
  assert.equal(advances(plan).length, 0);
  gate(f.root, 'demo', 'goal-recorded', 'fail', { rev: head, evidence: ['evidence.txt'], manual: true });
  plan = await f.pass();
  assert.ok(waiting(plan, 'goal-recorded (hand-recorded): fail'));
  assert.equal(waiting(plan, 'goal-recorded (hand-recorded): pass'), false);
  f.statuses.unshift({ context: 'factory/goal-recorded', state: 'success', description: 'owner (hand-recorded)',
    target_url: 'https://example.test/manual' });
  plan = await f.pass();
  assert.ok(waiting(plan, 'goal-recorded (hand-recorded): success'));
  assert.equal(advances(plan).length, 0);
});

test('escalation-in-plan', async (t) => {
  const f = fixture(t);
  const now = new Date().toISOString();
  fs.writeFileSync(path.join(f.local, 'watchdog.json'), JSON.stringify({ schema: 1, generatedAt: now, subjects: {}, history: [] }));
  const episode = { id: 'session:one', class: 'stalled', since: now, suggestedAction: 'check session' };
  fs.writeFileSync(path.join(f.local, 'escalation.json'), JSON.stringify({ schema: 1, generatedAt: now, open: [episode], unknown: [] }));
  const plan = await f.pass();
  const action = plan.find((entry) => entry.requestTemplate?.kind === 'watchdog-escalation');
  assert.equal(action?.kind, 'you');
  assert.equal(action.requestTemplate.episodeId, episode.id);
  assert.deepEqual(action.evidence, [path.join(f.local, 'escalation.json')]);
  fs.writeFileSync(path.join(f.local, 'escalation.json'), JSON.stringify({ schema: 1, generatedAt: now, open: [], unknown: [] }));
  assert.equal((await f.pass()).some((entry) => entry.requestTemplate?.kind === 'watchdog-escalation'), false);
  fs.writeFileSync(path.join(f.local, 'escalation.json'), '{bad');
  const degraded = await f.pass();
  assert.ok(degraded.some((entry) => entry.command?.content?.health.some((row) => row.kind === 'watchdog-unknown')));
});

test('summary-in-plan', async (t) => {
  const f = fixture(t);
  const now = new Date().toISOString();
  fs.writeFileSync(path.join(f.local, 'watchdog.json'), JSON.stringify({ schema: 1, generatedAt: now, subjects: {}, history: [] }));
  fs.writeFileSync(path.join(f.local, 'escalation.json'), JSON.stringify({ schema: 1, generatedAt: now,
    open: [{ id: 's', class: 'stalled', since: now }], unknown: [] }));
  const plan = await f.pass();
  const summary = plan.find((entry) => entry.command?.type === 'write-daily-summary');
  assert.equal(summary.kind, 'note');
  assert.equal(summary?.key, `summary-${now.slice(0, 10)}`);
  assert.ok(summary.command.content.health.some((entry) => entry.kind === 'watchdog-escalation' && entry.episodeId === 's'));
  assert.equal(fs.existsSync(path.join(f.local, summary.command.filename)), false);
  assert.equal((await f.pass()).find((entry) => entry.command?.type === 'write-daily-summary').key, summary.key);
});

test('no-coverage-loss-fact-used', async (t) => {
  const f = fixture(t, 'implement');
  const result = { schema: '1', head, testedHead: head, base: other, startedAt: '2026-12-09T12:00:00.000Z', runId: '2026-12-09T12-00-00',
    secs: 1, dirty: false, scope: 'full', verdict: 'pass', required: ['1'],
    steps: [{ id: '1', status: 'ok', secs: 1, logFile: 'gate-logs/2026-12-09T12-00-00-1.log' }], failing: null,
    impact: { areas: ['web'], specs: ['example'] }, regression: { ratchet: 'pass', diffCover: 'pass' } };
  assert.deepEqual(validateGateResult(result), []);
  f.writePrepush(result);
  assert.equal(advances(await f.pass()).length, 1);
  for (const field of ['ratchet', 'diffCover']) {
    const broken = structuredClone(result);
    broken.regression[field] = 'fail';
    f.writePrepush(broken);
    const plan = await f.pass();
    assert.equal(advances(plan).length, 0);
    assert.ok(waiting(plan, 'no-coverage-loss is fail'));
    assert.ok(plan.some((entry) => entry.command?.content?.health.some((row) => row.kind === 'no-coverage-loss')));
  }
  result.regression.diffCover = 'unknown';
  f.writePrepush(result);
  const unknown = await f.pass();
  assert.ok(waiting(unknown, 'no-coverage-loss is unknown'));
  assert.equal(advances(unknown).length, 0);
  result.regression.diffCover = 'fail';
  result.dirty = true;
  f.writePrepush(result);
  const dirty = await f.pass();
  assert.ok(waiting(dirty, 'no-coverage-loss is unknown'));
  assert.equal(advances(dirty).length, 0);
  result.dirty = false;
  result.testedHead = other;
  f.writePrepush(result);
  const stale = await f.pass();
  assert.ok(waiting(stale, 'no-coverage-loss is unknown'));
  assert.equal(advances(stale).length, 0);
  fs.writeFileSync(f.gateFile, '{bad');
  const malformed = await f.pass();
  assert.equal(advances(malformed).length, 0);
  assert.ok(waiting(malformed, 'prepush is unknown'));
  assert.ok(waiting(malformed, 'no-coverage-loss is unknown'));
});

test('attestation-reads-are-bounded-and-artifacts-cached', async (t) => {
  const f = fixture(t);
  const prepared = await f.prepare();
  assert.equal((await prepared.publish()).result, 'written');
  const request = await f.store.getRequest(prepared.request.id);
  const stale = Array.from({ length: 500 }, (_, index) => ({
    ...request, id: digest(`stale-${index}`), context: { ...request.context, rev: other },
  }));
  const opts = { root: f.root, env: f.env, run: f.run, getFacts: f.getFacts, getLedger: () => [],
    getRequests: () => [...stale, request] };
  const originalLstat = fs.lstatSync, originalOpen = fs.openSync, originalRead = fs.readSync, originalClose = fs.closeSync;
  let resultReads = [], artifactReads = 0;
  const artifactFds = new Set();
  fs.lstatSync = function (file, ...args) {
    if (typeof file === 'string' && file.endsWith(`${path.sep}result.json`)) resultReads.push(file);
    return originalLstat.call(this, file, ...args);
  };
  fs.openSync = function (file, ...args) {
    const fd = originalOpen.call(this, file, ...args);
    if (file === prepared.artifact) artifactFds.add(fd);
    return fd;
  };
  fs.readSync = function (fd, ...args) {
    if (artifactFds.has(fd)) artifactReads++;
    return originalRead.call(this, fd, ...args);
  };
  fs.closeSync = function (fd, ...args) {
    artifactFds.delete(fd);
    return originalClose.call(this, fd, ...args);
  };
  try {
    assert.equal(advances((await conduct(opts)).plan).length, 1);
    assert.deepEqual(resultReads, [prepared.file]);
    assert.ok(artifactReads > 0);
    resultReads = []; artifactReads = 0; artifactFds.clear();
    assert.equal(advances((await conduct(opts)).plan).length, 1);
    assert.deepEqual(resultReads, [prepared.file]);
    assert.equal(artifactReads, 0, 'unchanged artifacts are not hashed again');
    const cacheFile = path.join(f.local, 'conductor-cache.json');
    const uncacheableRounds = JSON.parse(fs.readFileSync(cacheFile, 'utf8'));
    uncacheableRounds.roundsValid = false;
    fs.writeFileSync(cacheFile, JSON.stringify(uncacheableRounds));
    const degraded = { ...opts, getRounds: () => [{ unknown: true, reason: 'rounds unreadable' }] };
    artifactReads = 0;
    assert.equal(advances((await conduct(degraded)).plan).length, 1);
    assert.equal(advances((await conduct(degraded)).plan).length, 1);
    assert.equal(artifactReads, 0, 'unreadable rounds do not disable artifact caching');
    fs.writeFileSync(prepared.artifact, 'tampered evidence');
    const cache = JSON.parse(fs.readFileSync(cacheFile, 'utf8'));
    const stat = fs.statSync(prepared.artifact);
    const forgedKey = JSON.stringify([prepared.artifact, stat.mtimeMs, stat.size, stat.ctimeMs, stat.ino, stat.dev]);
    cache.artifacts.entries[forgedKey] = digest('verified evidence');
    fs.writeFileSync(cacheFile, JSON.stringify(cache));
    artifactFds.clear(); artifactReads = 0;
    assert.equal(advances((await conduct(opts)).plan).length, 0);
    assert.ok(artifactReads > 0, 'changed artifacts and a forged cache are not trusted');

    const matching = Array.from({ length: 60 }, (_, index) => ({
      ...request, id: digest(`matching-${index}`), createdAt: new Date(Date.parse(request.createdAt) + index * 1000).toISOString(),
    }));
    resultReads = [];
    await conduct({ ...opts, getRequests: () => [...stale, ...matching] });
    assert.equal(resultReads.length, 50);
    assert.deepEqual(new Set(resultReads), new Set(matching.slice(10).map((entry) => resultPath(entry.id, f.env))));
  } finally {
    fs.lstatSync = originalLstat; fs.openSync = originalOpen; fs.readSync = originalRead; fs.closeSync = originalClose;
  }
});

test('attestation-refuses-malformed-request-time', async (t) => {
  const f = fixture(t);
  const prepared = await f.prepare();
  assert.equal((await prepared.publish()).result, 'written');
  const request = await f.store.getRequest(prepared.request.id);
  const opts = { root: f.root, env: f.env, run: f.run, getFacts: f.getFacts, getLedger: () => [],
    getRequests: () => [request] };
  assert.equal(advances((await conduct(opts)).plan).length, 1);
  assert.equal(advances((await conduct({ ...opts, getRequests: () => [{ ...request, createdAt: 'not-a-date' }] })).plan).length, 0);
});

test('carry-forward-honours-pause-and-autonomy', async (t) => {
  const f = fixture(t);
  const prepared = await f.prepare();
  assert.equal((await prepared.publish()).result, 'written');
  f.statuses[0].description = `carried-from ${head}: attested goal-recorded`;
  f.changeHead(other, 'docs/readme.md\0');
  const opts = { root: f.root, env: f.env, run: f.run, getFacts: f.getFacts, getLedger: () => [] };
  assert.equal(advances((await conduct(opts)).plan).length, 1);
  fs.writeFileSync(path.join(f.local, 'PAUSE'), '');
  assert.equal(advances((await conduct(opts)).plan).length, 0);
  fs.unlinkSync(path.join(f.local, 'PAUSE'));
  const levelZero = (command, args, root) => command === 'git' && args[0] === 'show' && args[1].endsWith('autonomy.json')
    ? { status: 0, stdout: '{"level":0}' } : f.run(command, args, root);
  assert.equal(advances((await conduct({ ...opts, run: levelZero })).plan).length, 0);
});

test('summary-written-by-conduct-not-refused', async (t) => {
  const f = fixture(t);
  const now = new Date().toISOString();
  fs.writeFileSync(path.join(f.local, 'watchdog.json'), JSON.stringify({ schema: 1, generatedAt: now, subjects: {}, history: [] }));
  fs.writeFileSync(path.join(f.local, 'escalation.json'), JSON.stringify({ schema: 1, generatedAt: now,
    open: [{ id: 's', class: 'stalled', since: now }], unknown: [] }));
  const summaryFile = path.join(f.local, 'board', `summary-${now.slice(0, 10)}.json`);
  const opts = { root: f.root, env: f.env, run: f.run, getFacts: f.getFacts, getLedger: () => [] };
  const dry = await conduct(opts);
  assert.ok(dry.plan.some((entry) => entry.kind === 'note' && entry.command?.type === 'write-daily-summary'));
  assert.equal(fs.existsSync(summaryFile), false);
  const acted = await conduct({ ...opts, act: true });
  assert.equal(acted.results.some((entry) => entry.action.command?.type === 'write-daily-summary'), false);
  const summary = JSON.parse(fs.readFileSync(summaryFile, 'utf8'));
  assert.ok(summary.health.some((entry) => entry.kind === 'watchdog-escalation' && entry.episodeId === 's'));
  assert.deepEqual(JSON.parse(fs.readFileSync(summaryFile, 'utf8')), summary);
  await conduct({ ...opts, act: true });
  assert.deepEqual(JSON.parse(fs.readFileSync(summaryFile, 'utf8')), summary);
  fs.writeFileSync(path.join(f.root, 'observation.json'), JSON.stringify(f.getFacts()));
  const child = spawnSync(process.execPath, [runner, '--root', f.root, '--act', '--json'], {
    env: { ...process.env, ...f.env }, encoding: 'utf8', windowsHide: true,
  });
  assert.equal(child.status, 0, child.stderr);
  const cliResult = JSON.parse(child.stdout);
  assert.ok(cliResult.plan.some((entry) => entry.kind === 'you'));
  assert.equal(cliResult.plan.some((entry) => entry.kind === 'auto'), false);
  assert.equal(cliResult.results.some((entry) => entry.action.command?.type === 'write-daily-summary'), false);
});

test('summary-respects-pause-and-scheduled-shadow', async (t) => {
  const f = fixture(t);
  const opts = { root: f.root, env: f.env, run: f.run, getFacts: f.getFacts, getLedger: () => [] };
  const filename = path.join(f.local, 'board', `summary-${new Date().toISOString().slice(0, 10)}.json`);
  const levelZero = (command, args, root) => command === 'git' && args[0] === 'show' && args[1].endsWith('autonomy.json')
    ? { status: 0, stdout: '{"level":0}' } : f.run(command, args, root);
  await conduct({ ...opts, scheduled: true, run: levelZero });
  assert.equal(fs.existsSync(filename), false);
  fs.writeFileSync(path.join(f.local, 'PAUSE'), '');
  await conduct({ ...opts, act: true });
  assert.equal(fs.existsSync(filename), false);
  fs.unlinkSync(path.join(f.local, 'PAUSE'));
  await conduct({ ...opts, act: true });
  assert.equal(fs.existsSync(filename), true);
});

test('default-observe-with-unknown-github-never-plans-auto', async (t) => {
  const f = fixture(t);
  const source = f.getFacts();
  const at = source.generatedAt;
  let gitHeads, snapshot;
  const observed = (value, source) => ({ value, observedAt: at, source });
  const readers = {
    github: () => ({ unknown: true, reason: 'gh-missing', since: at }),
    git: ({ heads }) => {
      gitHeads = heads;
      const state = source.git.snapshots[0].items.demo.value;
      return { snapshots: [{ ref: 'origin/develop', items: { demo: {
        ...observed(state, 'origin/develop:.forge/demo/state.json'), content: JSON.stringify(state),
      } } }], links: [{ branch: 'demo', item: 'demo', ref: 'origin/develop' }], divergences: [] };
    },
    hub: () => observed({ jobs: [], duplicates: 0, truncated: false }, 'hub'),
    usage: () => observed({ label: 'proxy', pct5h: 10, pct7d: 10 }, 'usage'),
    sessions: () => ({ episodes: { unknown: true, reason: 'watchdog.json missing', since: at },
      escalation: { unknown: true, reason: 'escalation.json missing', since: at } }),
  };
  const result = await conduct({ root: f.root, env: f.env, run: f.run, readers, hubs: { local: {} }, getLedger: () => [],
    makePlan: (...args) => { [snapshot] = args; return plan(...args); } });
  assert.deepEqual(gitHeads, []);
  assert.equal(snapshot.git.headsUnknown.reason, 'github unreadable');
  assert.equal(snapshot.github.reason, 'gh-missing');
  assert.equal(snapshot.hub.local.value.truncated, false);
  assert.ok(waiting(result.plan, 'GitHub is unknown'));
  assert.equal(result.plan.some((entry) => entry.kind === 'auto'), false);
});

test('replenish-runs-only-in-scheduled-or-acting-passes-and-never-acts-below-level-2-or-paused', async (t) => {
  const f = fixture(t);
  const calls = [];
  const getReplenish = async (options) => { calls.push(options.act); return { enabled: false }; };
  const opts = { root: f.root, env: f.env, run: f.run, getFacts: f.getFacts, getLedger: () => [], getReplenish };
  await conduct(opts);
  assert.deepEqual(calls, [], 'a manual plan does not replenish');
  const levelZero = (command, args, root) => command === 'git' && args[0] === 'show' && args[1].endsWith('autonomy.json')
    ? { status: 0, stdout: '{"level":0}' } : f.run(command, args, root);
  const scheduled = await conduct({ ...opts, scheduled: true, run: levelZero });
  assert.deepEqual(calls, [false], 'level 0: plan only');
  assert.deepEqual(scheduled.replenish, { enabled: false });
  fs.writeFileSync(path.join(f.local, 'PAUSE'), '');
  await conduct({ ...opts, act: true });
  assert.deepEqual(calls, [false, false], 'paused: plan only');
  fs.unlinkSync(path.join(f.local, 'PAUSE'));
  const failing = await conduct({ ...opts, act: true, getReplenish: async () => { throw new Error('boom'); } });
  assert.ok(failing.health.some((entry) => entry.kind === 'replenish-unknown'), 'a replenish failure is reported, not fatal');
});
