import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { makeAnswers } from '../../decisions/lib/answers.mjs';
import { createStore } from '../dispatch/store.mjs';
import { effectiveLevel } from '../lib/control.mjs';
import { request, show, verify } from './autonomy.mjs';

const evidenceDir = 'docs/factory/vision/evidence';
const autonomyFile = 'tools/factory/autonomy.json';
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest', 'tools/factory/merge'];
const counts = [0, 2, 4, 5];
const hash = 'a'.repeat(40);
const digest = (text) => createHash('sha256').update(text).digest('hex');

function fixture(t, level = 0) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-autonomy-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: path.join(root, 'local') };
  const files = new Map([[autonomyFile, JSON.stringify({ level })]]);
  const trees = new Map(paths.map((file) => [file, hash]));
  const state = { dirty: false };
  const run = (command, args) => {
    assert.equal(command, 'git');
    let text;
    if (args[0] === 'show') text = files.get(args[1].replace(/^origin\/develop:/u, ''));
    else if (args[0] === 'rev-parse') text = trees.get(args[1].replace(/^HEAD:/u, ''));
    else if (args[0] === 'status') text = state.dirty ? ' M changed\n' : '';
    else if (args[0] === 'merge-base') text = state.baseOk === false ? undefined : '';
    return { status: text === undefined ? 1 : 0, stdout: text ?? '' };
  };
  const options = { root, env, run };
  const put = (file, value) => files.set(file, typeof value === 'string' ? value : JSON.stringify(value));
  const get = (file) => JSON.parse(files.get(file));
  const evidenceFile = (n) => `${evidenceDir}/autonomy-l${n}.json`;
  const subject = (n) => ({ paths: paths.slice(0, counts[n]),
    treeHash: Object.fromEntries(paths.slice(0, counts[n]).map((file) => [file, hash])) });
  const reference = (name, value) => {
    const file = `${evidenceDir}/${name}`;
    const text = typeof value === 'string' ? value : JSON.stringify(value);
    put(file, text);
    return { path: file, sha256: digest(text) };
  };
  const makeLog = (falseAt = -1) => Array.from({ length: 100 }, (_, i) =>
    JSON.stringify({ timestamp: new Date(Date.UTC(2026, 0, 1) + i * 2 * 3600000).toISOString(),
      falseAdvances: Number(i === falseAt) })).join('\n') + '\n';
  const round = JSON.parse(fs.readFileSync(new URL('../../../.forge/factory-complete/decisions/R1.round.json', import.meta.url)));
  round.idOrder = round.idOrder.map((id) => id === 'FAC-Q3' ? 'FAC-L1' : id);
  const q = round.questions.find((entry) => entry.id === 'q-autonomy');
  q.ids = ['FAC-L1'];
  q.choices.find((choice) => choice.id === 'l3').out = 'APPROVED';
  const answers = makeAnswers(round, { 'q-autonomy': { status: 'answered', selected: ['l3'] } });
  put('.forge/factory-complete/decisions/R1.round.json', round);
  put('.forge/factory-complete/decisions/R1.answers.json', answers);
  function l1(log = makeLog()) {
    put(`${evidenceDir}/shadow-log.jsonl`, log);
    put(`${evidenceDir}/shadow-week-report.md`, 'Shadow week report\n');
    put(evidenceFile(1), { subject: subject(1), ownerRound: 'R1', shadowLogSha256: digest(log),
      falseAdvances: 0, passes: 100, windowDays: 8 });
  }
  function l2() {
    put(evidenceFile(2), { subject: subject(2),
      dispatcherResult: { ...reference('dispatcher.tap', `TAP version 13\ntree: ${hash}\nok 1 - dispatch\n# pass 1\n# fail 0\n`),
        treeHash: hash } });
  }
  function l3() {
    const plans = Array.from({ length: 10 }, (_, i) => ({ pr: i + 1, head: hash, plan: 'merge', matched: true }));
    put(evidenceFile(3), { subject: subject(3), mergePlans: reference('plans.json', plans),
      opusReview: reference('opus.json', { reviewer: 'opus', status: 'approved', treeHash: subject(3).treeHash }) });
  }
  return { root, env, files, trees, state, options, put, get, evidenceFile, makeLog, l1, l2, l3, reference, subject };
}

test('l1-refused-without-report', (t) => {
  const f = fixture(t);
  f.l1();
  f.files.delete(`${evidenceDir}/shadow-week-report.md`);
  assert.match(verify(1, f.options).reason, /report missing/u);
});

test('l1-accepted-with-clean-week', async (t) => {
  const f = fixture(t);
  f.l1();
  assert.equal(verify(1, f.options).valid, true);
  const result = await request(1, f.options);
  assert.equal(result.result, 'raised');
  assert.equal(JSON.parse(fs.readFileSync(path.join(f.root, autonomyFile))).level, 1);
  assert.equal(effectiveLevel(f.options), 0);
});

test('l1-refused-with-false-advance', (t) => {
  const f = fixture(t);
  f.l1(f.makeLog(7));
  assert.match(verify(1, f.options).reason, /false advances/u);
});

test('l2-needs-dispatcher-evidence', (t) => {
  const f = fixture(t);
  f.l1();
  assert.equal(verify(2, f.options).level, 1);
  f.l2();
  assert.equal(verify(2, f.options).valid, true);
  f.put(`${evidenceDir}/dispatcher.tap`, 'TAP version 13\nnot ok 1 - dispatch\n# pass 1\n# fail 0\n');
  assert.equal(verify(2, f.options).level, 1);
});

test('l3-needs-ten-plans-and-opus', (t) => {
  const f = fixture(t);
  f.l1(); f.l2(); f.l3();
  assert.equal(verify(3, f.options).valid, true);
  const evidence = f.get(f.evidenceFile(3));
  evidence.mergePlans = f.reference('plans-short.json', Array(10).fill({ pr: 1, head: hash, plan: 'merge', matched: true }));
  f.put(f.evidenceFile(3), evidence);
  assert.match(verify(3, f.options).reason, /ten correct/u);
  f.l3();
  f.files.delete(`${evidenceDir}/opus.json`);
  assert.match(verify(3, f.options).reason, /Opus/u);
});

test('level-4-unrepresentable', async (t) => {
  const f = fixture(t);
  assert.equal(verify(4, f.options).valid, false);
  assert.equal((await request(4, f.options)).result, 'refused');
});

test('lowering-always-allowed', async (t) => {
  const f = fixture(t, 3);
  const result = await request(0, f.options);
  assert.equal(result.result, 'lowered');
  assert.equal(JSON.parse(fs.readFileSync(path.join(f.root, autonomyFile))).level, 0);
});

test('pause-overrides-level', async (t) => {
  const f = fixture(t, 1);
  f.l1();
  assert.equal(show(f.options).level, 1);
  const pause = path.join(f.env.LOCALAPPDATA, 'Unravis', 'factory', 'PAUSE');
  fs.mkdirSync(path.dirname(pause), { recursive: true });
  fs.writeFileSync(pause, '');
  assert.deepEqual([show(f.options).level, show(f.options).reason], [0, 'paused']);
  const lower = await request(0, f.options);
  assert.equal(lower.result, 'lowered');
  assert.equal((await request(1, f.options)).reason, 'paused');
});

test('tampered-evidence-drops-level', (t) => {
  const f = fixture(t, 2);
  f.l1(); f.l2();
  assert.equal(show(f.options).level, 2);
  f.put(`${evidenceDir}/dispatcher.tap`, 'tampered');
  assert.equal(show(f.options).level, 1);
});

test('evidence-stale-after-code-change', (t) => {
  const f = fixture(t, 2);
  f.l1(); f.l2();
  f.trees.set('tools/factory/dispatch', 'b'.repeat(40));
  const result = show(f.options);
  assert.equal(result.level, 1);
  assert.match(result.reason, /stale: tools\/factory\/dispatch/u);
});

test('evidence-matching-tree-accepted', (t) => {
  const f = fixture(t, 3);
  f.l1(); f.l2(); f.l3();
  assert.equal(show(f.options).level, 3);
  f.state.dirty = true;
  assert.equal(show(f.options).level, 0);
});

test('downgrade-cancels-queued', async (t) => {
  const f = fixture(t, 2);
  const store = createStore({ env: f.env });
  const queued = await store.createRequest({ actionKey: 'one', kind: 'claude: implement' });
  const working = await store.createRequest({ actionKey: 'two', kind: 'claude: implement' });
  const judge = await store.createRequest({ actionKey: 'judge', kind: 'judge' });
  const waiting = await store.createRequest({ actionKey: 'waiting', kind: 'judge', status: 'Waiting for usage' });
  await store.claim(working.id, 60000);
  const result = await request(1, { ...f.options, store });
  assert.equal(result.cancellation, 'complete');
  const cancelled = await store.getRequest(queued.id);
  assert.equal(cancelled.result?.reason, 'cancelled-by-level');
  assert.equal(cancelled.status, 'Failed');
  assert.equal((await store.getRequest(judge.id)).result?.reason, 'cancelled-by-level');
  assert.equal((await store.getRequest(working.id)).status, 'Working');
  // Waiting for usage is idle too, so a downgrade must cancel it rather than retain it.
  assert.equal((await store.getRequest(waiting.id)).status, 'Failed');
  assert.equal((await store.getRequest(waiting.id)).result?.reason, 'cancelled-by-level');

  const higher = fixture(t, 3);
  const higherStore = createStore({ env: higher.env });
  const retained = await higherStore.createRequest({ actionKey: 'retained', kind: 'judge' });
  assert.equal((await request(2, { ...higher.options, store: higherStore })).cancellation, 'complete');
  assert.equal((await higherStore.getRequest(retained.id)).status, 'Queued');

  const failed = fixture(t, 2);
  const failedStore = createStore({ env: failed.env });
  const bad = await failedStore.createRequest({ actionKey: 'bad', kind: 'judge' });
  const good = await failedStore.createRequest({ actionKey: 'good', kind: 'judge' });
  const failingStore = { ...failedStore, async setStatus(id, ...args) {
    if (id === bad.id) throw new Error('write failed');
    return failedStore.setStatus(id, ...args);
  } };
  assert.equal((await request(1, { ...failed.options, store: failingStore })).cancellation, 'partial');
  assert.equal((await failedStore.getRequest(good.id)).result?.reason, 'cancelled-by-level');
  assert.equal((await failedStore.getRequest(bad.id)).status, 'Working');

  const raced = fixture(t, 2);
  const racedStore = createStore({ env: raced.env });
  const racing = await racedStore.createRequest({ actionKey: 'race', kind: 'judge' });
  const racingStore = { ...racedStore, async claim(id, timeout) {
    await racedStore.claim(id, timeout);
    return null;
  } };
  assert.equal((await request(1, { ...raced.options, store: racingStore })).cancellation, 'partial');
  assert.equal((await racedStore.getRequest(racing.id)).status, 'Working');

  const reclaimed = fixture(t, 2);
  let now = Date.now();
  const reclaimedStore = createStore({ env: reclaimed.env, now: () => now });
  const abandoned = await reclaimedStore.createRequest({ actionKey: 'abandoned', kind: 'judge' });
  const reclaimingStore = { ...reclaimedStore, async claim(id, timeout) {
    await reclaimedStore.claim(id, 1);
    now += 2;
    return reclaimedStore.claim(id, timeout);
  } };
  assert.equal((await request(0, { ...reclaimed.options, store: reclaimingStore })).cancellation, 'partial');
  assert.equal((await reclaimedStore.getRequest(abandoned.id)).status, 'Working');

  const unavailable = fixture(t, 2);
  assert.equal((await request(1, { ...unavailable.options, env: { LOCALAPPDATA: 'relative' } })).cancellation,
    'unavailable');
});

test('missing-evidence-keeps-level', async (t) => {
  const f = fixture(t, 1);
  f.l1();
  assert.equal((await request(2, f.options)).result, 'refused');
  assert.equal(f.files.get(autonomyFile), '{"level":1}');
  assert.equal(fs.existsSync(path.join(f.root, autonomyFile)), false);
});

test('counts-recomputed-from-shadow-log', (t) => {
  const f = fixture(t);
  f.l1(f.makeLog(3));
  const evidence = f.get(f.evidenceFile(1));
  evidence.falseAdvances = 0;
  f.put(f.evidenceFile(1), evidence);
  assert.match(verify(1, f.options).reason, /false advances/u);
});

test('owner-approval-read-from-round-answers', (t) => {
  const f = fixture(t);
  f.l1();
  assert.equal(verify(1, f.options).valid, true);
  const answerFile = '.forge/factory-complete/decisions/R1.answers.json';
  const answers = f.get(answerFile);
  answers.answers.find((entry) => entry.questionId === 'q-autonomy').status = 'unanswered';
  f.put(answerFile, answers);
  assert.match(verify(1, f.options).reason, /owner approval/u);
});

test('typed-counts-ignored', (t) => {
  const f = fixture(t);
  const short = f.makeLog().split('\n').slice(0, 2).join('\n') + '\n';
  f.l1(short);
  const evidence = f.get(f.evidenceFile(1));
  Object.assign(evidence, { passes: 10000, distinctDays: 30, windowDays: 30, falseAdvances: 0, ownerDecision: 'approved' });
  f.put(f.evidenceFile(1), evidence);
  assert.match(verify(1, f.options).reason, /week incomplete/u);
});

test('executor-control-must-enforce-shadow-evidence', (t) => {
  const f = fixture(t, 1);
  f.l1(f.makeLog(1));
  // evidence-cutover.json keeps control.mjs's shadow evidence enforcement inactive.
  const cutover = JSON.parse(fs.readFileSync(new URL('../evidence-cutover.json', import.meta.url)));
  assert.equal(cutover.enforcedFrom, null);
  assert.equal(effectiveLevel(f.options), 1);
  assert.equal(verify(1, f.options).valid, false);
  assert.match(verify(1, f.options).reason, /false advances/u);
  f.files.delete(f.evidenceFile(1));
  assert.equal(verify(1, f.options).valid, false);
});

test('factory-autonomy-entrypoint', (t) => {
  const f = fixture(t);
  const cli = fileURLToPath(new URL('./autonomy.mjs', import.meta.url));
  const invoke = (...args) => spawnSync(process.execPath, [cli, ...args],
    { encoding: 'utf8', env: { ...process.env, ...f.env } });
  const result = invoke('show', '--root', f.root);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(JSON.parse(result.stdout).level, 0);
  const valid = invoke('verify', '--level', '0', '--root', f.root);
  assert.equal(valid.status, 0, valid.stderr);
  assert.equal(JSON.parse(valid.stdout).valid, true);
  const invalid = invoke('verify', '--level', '1', '--root', f.root);
  assert.equal(invalid.status, 1, invalid.stderr);
  assert.equal(JSON.parse(invalid.stdout).valid, false);
  const refused = invoke('request', '--level', '1', '--root', f.root);
  assert.equal(refused.status, 1, refused.stderr);
  assert.equal(JSON.parse(refused.stdout).result, 'refused');
  const unchanged = invoke('request', '--level', '0', '--root', f.root);
  assert.equal(unchanged.status, 0, unchanged.stderr);
  assert.equal(JSON.parse(unchanged.stdout).result, 'unchanged');
  const unavailable = spawnSync(process.execPath, [cli, 'request', '--level', '0', '--root', f.root],
    { encoding: 'utf8', env: { ...process.env, LOCALAPPDATA: 'relative' } });
  assert.equal(unavailable.status, 1, unavailable.stderr);
  assert.equal(JSON.parse(unavailable.stdout).cancellation, 'unavailable');
  for (const args of [[], ['show', '--root'], ['verify', '--level', ''], ['verify', '--level', '4'],
    ['show', '--level', '0'], ['request', '--root', f.root]]) {
    const usage = invoke(...args);
    assert.equal(usage.status, 2, usage.stderr);
    assert.match(JSON.parse(usage.stdout).reason, /Usage/u);
  }
});

test('dispatcher-result-is-bound-to-subject-tree', (t) => {
  const f = fixture(t);
  f.l1(); f.l2();
  const valid = f.get(f.evidenceFile(2));
  const check = (ref) => {
    f.put(f.evidenceFile(2), { ...valid, dispatcherResult: ref });
    assert.equal(verify(2, f.options).level, 1);
  };
  const tap = (tree) => `TAP version 13\n${tree}ok 1 - dispatch\n# pass 1\n# fail 0\n`;
  check(f.reference('no-tree.tap', tap('')));
  check({ ...f.reference('wrong-tree.tap', tap(`tree: ${'b'.repeat(40)}\n`)), treeHash: hash });
  check({ ...f.reference('no-binding.tap', tap(`tree: ${hash}\n`)) });
  check({ ...f.reference('wrong-binding.tap', tap(`tree: ${hash}\n`)), treeHash: 'b'.repeat(40) });
  check({ ...f.reference('conflicting-trees.tap', tap(`tree: ${hash}\ntree: ${'b'.repeat(40)}\n`)), treeHash: hash });
  f.put(f.evidenceFile(2), valid);
  assert.equal(verify(2, f.options).valid, true);
  const dispatchHash = 'b'.repeat(40);
  f.trees.set('tools/factory/dispatch', dispatchHash);
  valid.subject.treeHash['tools/factory/dispatch'] = dispatchHash;
  f.put(f.evidenceFile(2), valid);
  assert.equal(verify(2, f.options).level, 1);
  valid.dispatcherResult = { ...f.reference('new-tree.tap', tap(`tree: ${dispatchHash}\n`)), treeHash: dispatchHash };
  f.put(f.evidenceFile(2), valid);
  assert.equal(verify(2, f.options).valid, true);
});

test('merge-plans-distinct-prs-and-reviewed-subject', (t) => {
  const f = fixture(t);
  f.l1(); f.l2(); f.l3();
  const valid = f.get(f.evidenceFile(3));
  const plan = (pr, head) => ({ pr, head, plan: 'merge', matched: true });
  const checkPlans = (plans) => {
    f.put(f.evidenceFile(3), { ...valid, mergePlans: f.reference('alternate-plans.json', plans) });
    assert.match(verify(3, f.options).reason, /ten correct|merge plans missing or invalid/u);
  };
  checkPlans(Array.from({ length: 10 }, (_, i) => plan(1, i.toString(16).padStart(40, '0'))));
  checkPlans(Array.from({ length: 10 }, (_, i) => plan(i + 1, 'a'.repeat(64))));
  checkPlans([...Array.from({ length: 9 }, (_, i) => plan(i + 1, hash)), plan(10, 'not-a-sha')]);
  checkPlans([...Array.from({ length: 10 }, (_, i) => plan(i + 1, hash)), plan(11, 'not-a-sha')]);
  const checkReview = (treeHash) => {
    f.put(f.evidenceFile(3), { ...valid,
      opusReview: f.reference('alternate-review.json', { reviewer: 'opus', status: 'approved', treeHash }) });
    assert.match(verify(3, f.options).reason, /Opus/u);
  };
  checkReview(undefined);
  checkReview({ ...f.subject(3).treeHash, 'tools/factory/merge': 'b'.repeat(40) });
  checkReview({ ...f.subject(3).treeHash, extra: hash });
  f.put(f.evidenceFile(3), valid);
  assert.equal(verify(3, f.options).valid, true);
});

test('merge-evidence-requires-trailing-distinct-agreements', (t) => {
  const f = fixture(t);
  f.l1(); f.l2(); f.l3();
  const evidence = f.get(f.evidenceFile(3));
  const row = (pr, result = 'correct', plan = 'merge') => ({
    pr, head: hash, guardTree: hash, plan, matched: result === 'correct',
    timestamp: '2026-01-01T00:00:00.000Z', reasons: plan === 'hold' ? ['excluded path'] : [],
    result, outcomes: [{ pr, head: hash, at: '2026-01-01T00:01:00.000Z',
      result: 'merged', actor: 'owner', evidence: 'observation' }],
  });
  const check = (plans, valid) => {
    f.put(f.evidenceFile(3), { ...evidence, mergePlans: f.reference('shadow-plans.json', plans) });
    const result = verify(3, f.options);
    assert.equal(result.valid, valid, result.reason);
    if (!valid) assert.match(result.reason, /ten correct/u);
  };
  const ten = Array.from({ length: 10 }, (_, i) => row(i + 1));
  check(ten, true);
  check([...ten, row(11, 'wrong', 'hold')], false);
  check([...ten, row(11, 'pending')], false);
  check([...ten, { ...row(11), result: 'wrong' }], false);
  check([...ten, ...Array.from({ length: 5 }, (_, i) => row(i + 12)), row(11, 'wrong', 'hold'),
    ...Array.from({ length: 9 }, (_, i) => row(i + 17)), row(17)], false);
  check([...ten, row(11, 'wrong', 'hold'), ...Array.from({ length: 10 }, (_, i) => row(i + 12))], true);
  check([...ten, row(11, 'correct', 'hold')], true);
});

test('failed-cancellation-retries-without-leaving-its-lease', async (t) => {
  for (const [status, response] of [['Queued', 'throw'], ['Waiting for usage', 'throw'], ['Queued', 'null']]) {
    const f = fixture(t, 2);
    const store = createStore({ env: f.env });
    const item = await store.createRequest({ actionKey: status, status });
    let failures = 0;
    const flaky = { ...store, async setStatus(id, next, options) {
      if (next === 'Failed' && failures++ === 0) {
        if (response === 'throw') throw new Error('temporary failure');
        return null;
      }
      return store.setStatus(id, next, options);
    } };
    const result = await request(1, { ...f.options, store: flaky });
    const final = await store.getRequest(item.id);
    assert.equal(result.cancellation, 'partial');
    assert.equal(final.status, 'Failed');
    assert.equal(final.result?.reason, 'cancelled-by-level');
    assert.equal(final.lease, null);
    assert.equal(await store.claim(item.id, 60000), null);
  }
});

test('lowering-bypasses-live-lock-and-breaks-stale-lock', async (t) => {
  const time = Date.now();
  for (const stale of [false, true]) {
    const f = fixture(t, 2);
    const file = path.join(f.root, autonomyFile);
    const lock = `${file}.lock`;
    fs.mkdirSync(lock, { recursive: true });
    const mtime = new Date(time - (stale ? 301000 : 299000));
    fs.utimesSync(lock, mtime, mtime);
    const result = await request(1, { ...f.options, now: time });
    assert.equal(result.result, 'lowered');
    assert.equal(JSON.parse(fs.readFileSync(file)).level, 1);
    assert.equal(result.lock, stale ? 'stale-broken' : 'bypassed');
    assert.equal(fs.existsSync(lock), !stale);
  }
  const f = fixture(t, 2);
  const lock = `${path.join(f.root, autonomyFile)}.lock`;
  fs.mkdirSync(lock, { recursive: true });
  fs.writeFileSync(path.join(lock, 'keep'), 'other owner');
  fs.utimesSync(lock, new Date(time - 300001), new Date(time - 300001));
  const result = await request(0, { ...f.options, now: time });
  assert.equal(result.result, 'lowered');
  assert.equal(result.lock, 'bypassed');
  assert.equal(fs.readFileSync(path.join(lock, 'keep'), 'utf8'), 'other owner');
  const raise = fixture(t);
  fs.mkdirSync(`${path.join(raise.root, autonomyFile)}.lock`, { recursive: true });
  await assert.rejects(request(1, { ...raise.options, now: time }), /File is locked/u);
});

test('concurrent-lowering-during-verification-is-not-overwritten', async (t) => {
  const f = fixture(t, 2);
  f.l1(); f.l2(); f.l3();
  const file = path.join(f.root, autonomyFile);
  let lowered = false;
  const run = (command, args) => {
    if (!lowered && args[0] === 'show' && args[1] === `origin/develop:${f.evidenceFile(3)}`) {
      fs.writeFileSync(file, '{"level":1}\n');
      lowered = true;
    }
    return f.options.run(command, args);
  };
  const result = await request(3, { ...f.options, run });
  assert.equal(lowered, true);
  assert.equal(result.result, 'refused');
  assert.equal(JSON.parse(fs.readFileSync(file)).level, 1);
});

// Owner decision 10 Dec 2026: 24 hours plus a 60-merge replay may replace the seven-day shadow week.
function dayLog(rows = 100, hours = 25, falseAt = -1) {
  return Array.from({ length: rows }, (_, i) => JSON.stringify({
    timestamp: new Date(Date.UTC(2026, 0, 1) + Math.round(i * hours * 3600000 / (rows - 1))).toISOString(),
    falseAdvances: Number(i === falseAt) })).join('\n') + '\n';
}
function replayL1(f, { log = dayLog(), report = {}, tamper = false } = {}) {
  f.l1(log);
  const results = [...Array(58).fill('matched'), 'unverifiable', 'unverifiable'].map((result, i) => ({ merge: i.toString(16).padStart(40, 'a'), result }));
  const body = { requested: 60, reviewed: 60, matched: 58, mismatched: 0, unverifiable: 2, synthetic: 50, base: 'b'.repeat(40), results, ...report };
  const text = JSON.stringify(body);
  f.put(`${evidenceDir}/replay-report.json`, text);
  f.put(f.evidenceFile(1), { ...f.get(f.evidenceFile(1)), rule: 'replay-24h', advancePlans: 0, realityRequired: false, incompleteRows: 0,
    replaySha256: digest(tamper ? 'other' : text) });
}

test('l1-replay-24h-accepted', (t) => {
  const f = fixture(t);
  replayL1(f);
  f.put(f.evidenceFile(1), { ...f.get(f.evidenceFile(1)), advancePlans: 0, realityRequired: false, incompleteRows: 0 });
  assert.equal(verify(1, f.options).valid, true);
});

test('l1-replay-24h-accepts-optional-windowFrom', (t) => {
  const f = fixture(t);
  replayL1(f);
  f.put(f.evidenceFile(1), { ...f.get(f.evidenceFile(1)), advancePlans: 0, realityRequired: false, incompleteRows: 0,
    windowFrom: '2026-01-01T00:00:00.000Z' });
  assert.equal(verify(1, f.options).valid, true);
});

test('l1-replay-24h-incomplete-rows-rules', (t) => {
  const base = { advancePlans: 0, realityRequired: false };
  const check = (extra, valid) => {
    const f = fixture(t);
    replayL1(f);
    f.put(f.evidenceFile(1), { ...f.get(f.evidenceFile(1)), ...base, ...extra });
    assert.equal(verify(1, f.options).valid, valid, JSON.stringify(extra));
  };
  check({ incompleteRows: 5 }, true);
  check({ incompleteRows: 0 }, true);
  check({ incompleteRows: undefined }, false);
  check({ incompleteRows: -1 }, false);
  check({ incompleteRows: 1.5 }, false);
  check({ incompleteRows: '3' }, false);
  check({ incompleteRows: 5, advancePlans: 1 }, false);
  check({ incompleteRows: 5, realityRequired: true }, false);
  check({ incompleteRows: 0, advancePlans: 3, realityRequired: true }, true);
});

test('l1-replay-24h-refuses-inconsistent-or-missing-advance-plans', (t) => {
  for (const extra of [{ advancePlans: 2, realityRequired: false }, { advancePlans: undefined, realityRequired: undefined },
    { advancePlans: undefined, realityRequired: true },
    { advancePlans: -1, realityRequired: true }, { advancePlans: 1.5, realityRequired: true }]) {
    const f = fixture(t);
    replayL1(f);
    f.put(f.evidenceFile(1), { incompleteRows: 0, ...f.get(f.evidenceFile(1)), ...extra });
    assert.equal(verify(1, f.options).valid, false);
  }
  const f = fixture(t);
  replayL1(f);
  f.put(f.evidenceFile(1), { ...f.get(f.evidenceFile(1)), advancePlans: 3, realityRequired: true, incompleteRows: 0 });
  assert.equal(verify(1, f.options).valid, true);
});

test('l1-replay-24h-refuses-short-period-few-rows-and-false-advances', (t) => {
  for (const log of [dayLog(100, 23), dayLog(99, 30), dayLog(100, 30, 5)]) {
    const f = fixture(t);
    replayL1(f, { log });
    assert.equal(verify(1, f.options).valid, false);
  }
});

test('l1-replay-24h-refuses-bad-replay', (t) => {
  const cases = [{ tamper: true }, { report: { mismatched: 1, matched: 57 } },
    { report: { reviewed: 59, matched: 57, results: Array(59).fill({ result: 'matched' }) } },
    { report: { matched: 50, unverifiable: 10, results: [...Array(50).fill('matched'), ...Array(10).fill('unverifiable')].map((result) => ({ result })) } }];
  for (const options of cases) {
    const f = fixture(t);
    replayL1(f, options);
    assert.equal(verify(1, f.options).valid, false, JSON.stringify(options).slice(0, 80));
  }
});

test('l1-without-named-rule-still-needs-seven-days', (t) => {
  const f = fixture(t);
  f.l1(dayLog());
  assert.match(verify(1, f.options).reason, /shadow week incomplete/u);
});

test('l1-replay-24h-refuses-foreign-base-and-duplicate-merges', (t) => {
  const foreign = fixture(t);
  replayL1(foreign);
  foreign.state.baseOk = false;
  assert.match(verify(1, foreign.options).reason, /replay base is not part of develop/u);
  const duplicate = fixture(t);
  replayL1(duplicate, { report: { results: Array(60).fill({ merge: 'a'.repeat(40), result: 'matched' }), matched: 60, unverifiable: 0 } });
  assert.match(verify(1, duplicate.options).reason, /replay report invalid/u);
});
