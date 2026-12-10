import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { makeAnswers } from '../../decisions/lib/answers.mjs';
import { DAILY_CAP, HOURLY_CAP, executeMerge } from './merge.mjs';

const head = 'a'.repeat(40);
const base = 'b'.repeat(40);
const tree = 'c'.repeat(40);
const repository = 'abhinavjp/unravis';
const evidenceDir = 'docs/factory/vision/evidence';
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch',
  'tools/factory/attest', 'tools/factory/merge'];
const gates = ['packets-verified', 'prepush', 'merge-sentinel', 'ci-green'];
const clock = Date.UTC(2027, 0, 1);
const digest = (text) => createHash('sha256').update(text).digest('hex');
const observation = (entries) => ({ head, complete: true, entries });

function fixture(t, level = 3) {
  const root = path.resolve(fs.mkdtempSync(path.join(os.tmpdir(), 'factory-merge-')));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: path.join(root, 'local') };
  const files = new Map([['tools/factory/autonomy.json', JSON.stringify({ level })]]);
  const trees = new Map(paths.map((entry) => [entry, tree]));
  const put = (file, value) => files.set(file, typeof value === 'string' ? value : JSON.stringify(value));
  const subject = (count) => ({ paths: paths.slice(0, count),
    treeHash: Object.fromEntries(paths.slice(0, count).map((entry) => [entry, tree])) });
  const reference = (name, value) => {
    const file = `${evidenceDir}/${name}`;
    const text = typeof value === 'string' ? value : JSON.stringify(value);
    put(file, text);
    return { path: file, sha256: digest(text) };
  };
  const round = JSON.parse(fs.readFileSync(new URL('../../../docs/factory/vision/decisions/R1.round.json', import.meta.url)));
  round.item = 'factory-complete';
  round.roundId = 'R1';
  round.revision = 1;
  round.idOrder = round.idOrder.map((id) => id === 'FAC-Q3' ? 'FAC-L1' : id);
  const question = round.questions.find((entry) => entry.id === 'q-autonomy');
  question.ids = ['FAC-L1'];
  question.choices.find((choice) => choice.id === 'l3').out = 'APPROVED';
  put('.forge/factory-complete/decisions/R1.round.json', round);
  put('.forge/factory-complete/decisions/R1.answers.json',
    makeAnswers(round, { 'q-autonomy': { status: 'answered', selected: ['l3'] } }));
  const shadow = Array.from({ length: 100 }, (_, i) =>
    JSON.stringify({ timestamp: new Date(Date.UTC(2026, 0, 1) + i * 2 * 3600000).toISOString(), falseAdvances: 0 })).join('\n') + '\n';
  put(`${evidenceDir}/shadow-log.jsonl`, shadow);
  put(`${evidenceDir}/shadow-week-report.md`, 'Shadow week report\n');
  put(`${evidenceDir}/autonomy-l1.json`, { subject: subject(2), ownerRound: 'R1', shadowLogSha256: digest(shadow) });
  put(`${evidenceDir}/autonomy-l2.json`, { subject: subject(4),
    dispatcherResult: { ...reference('dispatcher.tap', `TAP version 13\ntree: ${tree}\nok 1 - dispatch\n# pass 1\n# fail 0\n`),
      treeHash: tree } });
  put(`${evidenceDir}/autonomy-l3.json`, { subject: subject(5),
    mergePlans: reference('plans.json', Array.from({ length: 10 }, (_, i) =>
      ({ pr: i + 1, head, plan: 'merge', matched: true }))),
    opusReview: reference('opus.json', { reviewer: 'opus', status: 'approved', treeHash: subject(5).treeHash }) });

  const input = {
    level: 3,
    pr: { number: 42, head, baseSha: base, changedFiles: 1, headBranch: 'claude/task', draft: false, mergeable: true,
      author: 'abhinavjp', headRepo: repository, baseRepo: repository, base: 'develop' },
    files: observation([{ filename: 'src/app.js', status: 'modified' }]),
    labels: observation([]), blockers: observation([]), risk: observation([{ path: 'src/app.js', risky: false }]),
    statuses: observation(gates.map((gate, index) => ({ id: index + 1, context: `factory/${gate}`,
      state: 'success', rev: head, baseSha: base }))),
  };
  const policy = { owner: 'abhinavjp', factory: 'factory-bot[bot]', requiredGates: gates };
  const remote = { number: 42, state: 'open', merged: false, draft: false, mergeable: true, mergeable_state: 'clean', changed_files: 1,
    user: { login: 'abhinavjp' }, labels: [],
    head: { sha: head, ref: 'claude/task', repo: { full_name: repository } },
    base: { sha: base, ref: 'develop', repo: { full_name: repository } } };
  const calls = [];
  const state = { dirty: false, onRead: null, onMerge: null, mergeResponse: { merged: true, sha: 'd'.repeat(40) },
    protection: { enforce_admins: { enabled: true } },
    statuses: { sha: head, total_count: gates.length, statuses: input.statuses.entries.map(({ id, context, state }) =>
      ({ id, context, state })) },
    items: { [base]: { schema: 1, item: 'demo', links: { pr: 42, branch: 'claude/task' }, blockers: [] },
      [head]: { schema: 1, item: 'demo', links: { pr: 42, branch: 'claude/task' }, blockers: [] } } };
  const run = (command, args, cwd) => {
    assert.equal(cwd, root);
    calls.push([command, ...args]);
    let text;
    if (command === 'git') {
      if (args[0] === 'show' && args[1] === '--end-of-options') {
        const [ref] = args[2].split(':');
        text = state.items[ref] ? JSON.stringify(state.items[ref]) : undefined;
      } else if (args[0] === 'show') text = files.get(args[1].replace(/^origin\/develop:/u, ''));
      else if (args[0] === 'ls-tree') text = state.items[args[5]] ? '.forge/demo/state.json\0' : '';
      else if (args[0] === 'rev-parse') text = trees.get(args[1].replace(/^HEAD:/u, ''));
      else if (args[0] === 'status') text = state.dirty ? ' M changed\n' : '';
    } else if (command === 'gh') {
      assert.equal(args[0], 'api');
      if (args.length === 2 && args[1] === `repos/${repository}/pulls/42`) {
        state.onRead?.();
        text = JSON.stringify(remote);
      } else if (args[1] === `repos/${repository}/branches/develop/protection`) {
        text = state.protection === undefined ? undefined : JSON.stringify(state.protection);
      } else if (args[1] === `repos/${repository}/commits/${head}/status?per_page=100`) {
        text = state.statuses === undefined ? undefined : JSON.stringify(state.statuses);
      } else if (args[1] === `repos/${repository}/pulls/42/merge`) {
        state.onMerge?.();
        text = JSON.stringify(args.includes(`sha=${remote.head.sha}`) ? state.mergeResponse
          : { merged: false, message: 'Head branch was modified' });
      } else assert.fail(`unexpected gh call ${JSON.stringify(args)}`);
    } else assert.fail(`unexpected command ${command}`);
    return { status: text === undefined ? 1 : 0, stdout: text ?? '' };
  };
  const options = { root, env, run, repository, now: () => clock, act: true };
  const invoke = (override = {}) => {
    const previous = process.env.LOCALAPPDATA;
    process.env.LOCALAPPDATA = env.LOCALAPPDATA;
    try { return executeMerge({ pr: 42, input, policy }, { ...options, ...override }); }
    finally {
      if (previous === undefined) delete process.env.LOCALAPPDATA;
      else process.env.LOCALAPPDATA = previous;
    }
  };
  const pause = () => {
    const file = path.join(env.LOCALAPPDATA, 'Unravis', 'factory', 'PAUSE');
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, '');
  };
  const log = () => fs.readFileSync(path.join(env.LOCALAPPDATA, 'Unravis', 'factory', 'conductor', 'merges.jsonl'), 'utf8')
    .trim().split('\n').map((line) => JSON.parse(line));
  const writes = () => calls.filter((call) => call[0] === 'gh' && call.includes('PUT'));
  return { root, env, files, trees, input, policy, remote, calls, state, options, invoke, pause, log, writes };
}

test('below-l3-refused', (t) => {
  for (const level of [0, 1, 2]) {
    const f = fixture(t, level);
    assert.equal(f.invoke().result, 'refused');
    assert.equal(f.writes().length, 0);
    assert.equal(f.log().at(-1).result, 'refused');
  }
});

test('pause-refused', (t) => {
  const f = fixture(t);
  f.pause();
  assert.deepEqual(f.invoke(), { result: 'refused', reason: 'paused' });
  assert.equal(f.writes().length, 0);
  assert.equal(f.log().at(-1).reason, 'paused');
});

test('head-sha-changed-refused', (t) => {
  const f = fixture(t);
  f.remote.head.sha = 'e'.repeat(40);
  assert.equal(f.invoke().result, 'refused');
  assert.equal(f.writes().length, 0);
  assert.match(f.log().at(-1).reason, /rechecked/u);
});

test('guard-hold-refused', (t) => {
  const f = fixture(t);
  f.input.labels.entries.push('hold');
  assert.deepEqual(f.invoke(), { result: 'refused', reason: 'merge guard held' });
  assert.equal(f.calls.some((call) => call[0] === 'gh'), false);
  assert.equal(f.log().at(-1).result, 'refused');
});

test('no-push-path-exists', (t) => {
  const f = fixture(t);
  assert.equal(f.invoke().result, 'merged');
  assert.deepEqual(f.calls.filter((call) => call[0] === 'gh'), [
    ['gh', 'api', `repos/${repository}/branches/develop/protection`],
    ['gh', 'api', `repos/${repository}/pulls/42`],
    ['gh', 'api', `repos/${repository}/commits/${head}/status?per_page=100`],
    ['gh', 'api', `repos/${repository}/pulls/42`],
    ['gh', 'api', `repos/${repository}/pulls/42/merge`, '--method', 'PUT', '-f', `sha=${head}`, '-f', 'merge_method=squash'],
  ]);
  assert.equal(f.calls.some((call) => call[0] === 'git' && call[1] === 'push'), false);
});

test('merged-logged', (t) => {
  const f = fixture(t);
  const result = f.invoke();
  assert.deepEqual(result, { result: 'merged', sha: 'd'.repeat(40) });
  const records = f.log();
  assert.deepEqual(records.map((row) => row.event), ['intent', 'outcome']);
  assert.equal(records[0].invocation, records[1].invocation);
  assert.equal(records[1].result, 'merged');
  assert.equal(records[1].sha, result.sha);
  assert.equal(records[1].head, head);
  assert.equal(records[1].pr, 42);
});

test('level-3-without-evidence-refuses', (t) => {
  const f = fixture(t);
  f.files.delete(`${evidenceDir}/autonomy-l3.json`);
  assert.match(f.invoke().reason, /evidence missing/u);
  assert.equal(f.writes().length, 0);
  assert.equal(f.log().at(-1).result, 'refused');
});

test('stale-evidence-refuses', (t) => {
  const f = fixture(t);
  f.trees.set('tools/factory/merge', 'f'.repeat(40));
  assert.match(f.invoke().reason, /stale/u);
  assert.equal(f.writes().length, 0);
  assert.equal(f.log().at(-1).result, 'refused');
});

test('dry-run-default-never-reads-or-merges', (t) => {
  const f = fixture(t);
  assert.deepEqual(f.invoke({ act: undefined }), { result: 'dry-run', reason: 'act required' });
  assert.deepEqual(f.calls, []);
  assert.equal(f.log().at(-1).result, 'dry-run');
});

test('pause-during-head-read-refuses', (t) => {
  const f = fixture(t);
  f.state.onRead = f.pause;
  assert.deepEqual(f.invoke(), { result: 'refused', reason: 'paused' });
  assert.equal(f.writes().length, 0);
});

test('lowering-during-head-read-refuses', (t) => {
  const f = fixture(t);
  f.state.onRead = () => {
    const file = path.join(f.root, 'tools/factory/autonomy.json');
    fs.mkdirSync(path.dirname(file), { recursive: true });
    fs.writeFileSync(file, JSON.stringify({ level: 2 }));
  };
  assert.match(f.invoke().reason, /below L3/u);
  assert.equal(f.writes().length, 0);
});

test('head-race-is-rejected-by-api-sha-precondition', (t) => {
  const f = fixture(t);
  f.state.onMerge = () => { f.remote.head.sha = 'e'.repeat(40); };
  assert.equal(f.invoke().result, 'unknown');
  assert.equal(f.writes().length, 1);
  assert.ok(f.writes()[0].includes(`sha=${head}`));
  assert.equal(f.log().at(-1).result, 'unknown');
});

test('base-labels-and-repository-rechecked', (t) => {
  for (const change of [
    (f) => { f.remote.base.sha = 'e'.repeat(40); },
    (f) => { f.remote.labels.push({ name: 'hold' }); },
    (f) => { f.remote.base.ref = 'master'; },
    (f) => { f.remote.head.repo.full_name = 'other/repo'; },
    (f) => { f.remote.mergeable = null; },
    (f) => { f.remote.changed_files = 2; },
    (f) => { f.input.pr.number = 43; },
  ]) {
    const f = fixture(t);
    change(f);
    assert.equal(f.invoke().result, 'refused');
    assert.equal(f.writes().length, 0);
  }
});

test('api-rejection-is-unknown-and-never-retried', (t) => {
  const f = fixture(t);
  f.state.mergeResponse = { merged: false, message: 'Head branch was modified' };
  assert.equal(f.invoke().result, 'unknown');
  assert.equal(f.writes().length, 1);
  assert.equal(f.log().at(-1).result, 'unknown');
});

test('missing-audit-log-prevents-api-calls', (t) => {
  const f = fixture(t);
  const dir = path.join(f.env.LOCALAPPDATA, 'Unravis', 'factory', 'conductor');
  fs.mkdirSync(dir, { recursive: true });
  fs.mkdirSync(path.join(dir, 'merges.jsonl'));
  assert.throws(() => f.invoke());
  assert.equal(f.calls.length, 0);
});

test('incomplete-audit-log-prevents-api-calls', (t) => {
  const f = fixture(t);
  const dir = path.join(f.env.LOCALAPPDATA, 'Unravis', 'factory', 'conductor');
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, 'merges.jsonl'), '{"event":"intent"');
  assert.throws(() => f.invoke(), /incomplete merge log/u);
  assert.equal(f.calls.length, 0);
});

test('fresh gate statuses fail closed and retain base provenance', (t) => {
  for (const change of [
    (f) => { f.state.statuses.statuses[0].state = 'failure'; },
    (f) => { f.state.statuses.statuses[0].state = 'pending'; },
    (f) => { f.state.statuses.statuses[0].id = 99; },
    (f) => { delete f.input.statuses.entries[0].id; },
    (f) => { f.state.statuses.statuses.pop(); },
    (f) => { f.state.statuses.sha = 'e'.repeat(40); },
    (f) => { f.state.statuses = undefined; },
    (f) => { f.state.statuses.statuses.push({ ...f.state.statuses.statuses[0] }); f.state.statuses.total_count++; },
  ]) {
    const f = fixture(t);
    change(f);
    assert.equal(f.invoke().reason, 'merge guard held');
    assert.equal(f.writes().length, 0);
    assert.ok(f.log().at(-1).decisionReasons.length > 0);
  }
});

test('fresh blockers from base, head and working state hold the merge', (t) => {
  for (const place of ['base', 'head', 'working']) {
    const f = fixture(t);
    const blocker = { id: 'B1', resolvedAt: null };
    if (place === 'working') {
      const file = path.join(f.root, '.forge', 'demo', 'state.json');
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(file, JSON.stringify({ ...f.state.items[head], blockers: [blocker] }));
    } else f.state.items[place === 'base' ? base : head].blockers.push(blocker);
    assert.equal(f.invoke().reason, 'merge guard held');
    assert.equal(f.writes().length, 0);
    assert.ok(f.log().at(-1).decisionReasons.includes('Open blocker: B1'));
  }
});

test('unknown blocker source never implies no blockers', (t) => {
  for (const change of [
    (f) => { delete f.state.items[head]; },
    (f) => { f.state.items[head].links = {}; f.state.items[base].links = {}; },
    (f) => { delete f.state.items[head].blockers; },
    (f) => { fs.mkdirSync(path.join(f.root, '.forge', 'demo', 'state.json'), { recursive: true }); },
  ]) {
    const f = fixture(t);
    change(f);
    assert.equal(f.invoke().reason, 'merge guard held');
    assert.equal(f.writes().length, 0);
    assert.ok(f.log().at(-1).decisionReasons.includes('Blockers are unknown or incomplete at head'));
  }
});

test('only clean mergeability is accepted', (t) => {
  for (const value of ['blocked', 'behind', 'dirty', 'unstable', 'unknown', null, undefined]) {
    const f = fixture(t);
    f.remote.mergeable_state = value;
    if (value === 'dirty') f.remote.mergeable = false;
    assert.deepEqual(f.invoke(), { result: 'refused', reason: `not clean: ${value ?? 'unknown'}` });
    assert.equal(f.writes().length, 0);
  }
});

test('protection must positively enforce admins', (t) => {
  for (const value of [undefined, null, {}, { enforce_admins: {} },
    { enforce_admins: { enabled: false } }, { enforce_admins: { enabled: 'true' } }]) {
    const f = fixture(t);
    f.state.protection = value;
    assert.deepEqual(f.invoke(), { result: 'refused', reason: 'branch protection unknown' });
    assert.equal(f.writes().length, 0);
    assert.equal(f.log().at(-1).branchProtection, value?.enforce_admins?.enabled === false ? false : null);
  }
});

function seedMerges(f, ages) {
  const dir = path.join(f.env.LOCALAPPDATA, 'Unravis', 'factory', 'conductor');
  fs.mkdirSync(dir, { recursive: true });
  const records = ages.map((age, index) => JSON.stringify({ event: 'outcome', invocation: `seed-${index}`,
    result: 'merged', ts: new Date(clock - age).toISOString() }));
  fs.writeFileSync(path.join(dir, 'merges.jsonl'), records.join('\n') + (records.length ? '\n' : ''));
}

test('hourly and daily caps count successful merges at rolling boundaries', (t) => {
  assert.equal(HOURLY_CAP, 3);
  assert.equal(DAILY_CAP, 10);
  for (const [ages, expected, hourly, daily] of [
    [[1, 2, 3], 'refused', 3, 3],
    [[1, 2, 3600000], 'merged', 2, 3],
    [Array(10).fill(3600000), 'refused', 0, 10],
    [[...Array(9).fill(3600000), 86400000], 'merged', 0, 9],
  ]) {
    const f = fixture(t);
    seedMerges(f, ages);
    assert.equal(f.invoke().result, expected);
    assert.deepEqual(f.log().at(-1).rates, { hourly, daily });
    assert.equal(f.writes().length, expected === 'merged' ? 1 : 0);
  }
});

test('caps can only be lowered and count repeated real invocations', (t) => {
  const f = fixture(t);
  assert.equal(f.invoke({ hourlyCap: 2 }).result, 'merged');
  assert.equal(f.invoke({ hourlyCap: 2 }).result, 'merged');
  assert.equal(f.invoke({ hourlyCap: 2 }).reason, 'merge rate cap');
  assert.equal(f.writes().length, 2);
  for (const override of [{ hourlyCap: 4 }, { dailyCap: 11 }, { hourlyCap: -1 }, { dailyCap: 1.5 }]) {
    const g = fixture(t);
    assert.equal(g.invoke(override).reason, 'invalid rate cap');
    assert.equal(g.writes().length, 0);
  }
  const g = fixture(t);
  seedMerges(g, [3600000]);
  assert.equal(g.invoke({ dailyCap: 1 }).reason, 'merge rate cap');
});

test('malformed, future and unfinished audit records fail closed', (t) => {
  for (const text of ['not json\n', '{"event":"outcome","invocation":"x","result":"merged","ts":"invalid"}\n',
    '{"event":"outcome","invocation":"x","result":"mergd"}\n',
    JSON.stringify({ event: 'outcome', invocation: 'x', result: 'merged', ts: new Date(clock + 1).toISOString() }) + '\n',
    '{"event":"intent","invocation":"x"}\n']) {
    const f = fixture(t);
    const dir = path.join(f.env.LOCALAPPDATA, 'Unravis', 'factory', 'conductor');
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'merges.jsonl'), text);
    assert.throws(() => f.invoke());
    assert.equal(f.calls.length, 0);
  }
});

test('outcome audit binds canonical inputs, authority and evidence', (t) => {
  const f = fixture(t);
  f.policy.metadata = { 2: 'second', 10: 'first' };
  assert.equal(f.invoke().result, 'merged');
  const row = f.log().at(-1);
  const stable = (value) => {
    if (Array.isArray(value)) return value.map(stable);
    if (value && typeof value === 'object') return Object.fromEntries(Object.keys(value).sort().map((key) => [key, stable(value[key])]));
    return value;
  };
  assert.equal(row.repo, repository);
  assert.equal(row.baseSha, base);
  assert.equal(row.guardInputSha256, digest(JSON.stringify(stable(f.input))));
  assert.equal(row.policySha256, digest('{"factory":"factory-bot[bot]","metadata":{"10":"first","2":"second"},' +
    '"owner":"abhinavjp","requiredGates":["packets-verified","prepush","merge-sentinel","ci-green"]}'));
  assert.match(row.freshGuardInputSha256, /^[a-f0-9]{64}$/u);
  assert.deepEqual(row.authority, { requested: 3, level: 3 });
  assert.deepEqual(row.evidenceTreeHash, Object.fromEntries(paths.map((entry) => [entry, tree])));
  assert.equal(row.branchProtection, true);
  assert.deepEqual(row.rates, { hourly: 0, daily: 0 });
  assert.deepEqual(row.decisionReasons, []);
});

test('successful merge with failed outcome write returns merged-unlogged and preserves a marker', (t) => {
  const f = fixture(t);
  const write = fs.writeSync;
  let failed = false;
  fs.writeSync = function (...args) {
    if (!failed && typeof args[1] === 'string' && args[1].includes('"event":"outcome"')) {
      failed = true;
      throw new Error('disk error');
    }
    return write.apply(this, args);
  };
  let result;
  try { result = f.invoke(); } finally { fs.writeSync = write; }
  assert.deepEqual(result, { result: 'merged-unlogged', sha: 'd'.repeat(40) });
  assert.equal(f.writes().length, 1);
  const backup = path.join(f.env.LOCALAPPDATA, 'Unravis', 'factory', 'conductor', 'merges-unlogged.jsonl');
  const rows = fs.readFileSync(backup, 'utf8').trim().split('\n').map(JSON.parse);
  assert.equal(rows.at(-1).result, 'merged-unlogged');
  assert.deepEqual(f.invoke(), { result: 'refused', reason: 'unlogged merge requires reconciliation' });
});

test('even a failed emergency write leaves reconciliation required', (t) => {
  const f = fixture(t);
  const write = fs.writeSync;
  fs.writeSync = function (...args) {
    if (typeof args[1] === 'string' && args[1].includes('"event":"outcome"')) throw new Error('disk error');
    return write.apply(this, args);
  };
  try { assert.equal(f.invoke().result, 'merged-unlogged'); } finally { fs.writeSync = write; }
  assert.equal(f.invoke().reason, 'unlogged merge requires reconciliation');
  assert.equal(f.writes().length, 1);
});

test('post-merge audit preparation failure still reports merged-unlogged', (t) => {
  const f = fixture(t);
  let merged = false;
  f.state.onMerge = () => { merged = true; };
  assert.deepEqual(f.invoke({ now: () => merged ? NaN : clock }), { result: 'merged-unlogged', sha: 'd'.repeat(40) });
  assert.equal(f.invoke().reason, 'unlogged merge requires reconciliation');
  assert.equal(f.writes().length, 1);
});

test('unknown API outcome requires reconciliation before another merge', (t) => {
  const f = fixture(t);
  f.state.mergeResponse = { merged: false };
  assert.equal(f.invoke().result, 'unknown');
  assert.equal(f.invoke().reason, 'unlogged merge requires reconciliation');
  assert.equal(f.writes().length, 1);
});

test('live runs use real environment, dry runs may use injected environment', (t) => {
  const f = fixture(t);
  const injected = { LOCALAPPDATA: path.join(f.root, 'injected'), GH_TOKEN: 'injected-token' };
  const oldToken = process.env.GH_TOKEN;
  process.env.GH_TOKEN = 'real-token';
  f.state.onRead = () => assert.equal(process.env.GH_TOKEN, 'real-token');
  try {
    assert.equal(f.invoke({ env: injected }).result, 'merged');
    assert.equal(fs.existsSync(injected.LOCALAPPDATA), false);
    f.pause();
    assert.deepEqual(f.invoke({ env: injected }), { result: 'refused', reason: 'paused' });
    assert.deepEqual(f.invoke({ act: false, env: injected }), { result: 'dry-run', reason: 'act required' });
    assert.ok(fs.existsSync(path.join(injected.LOCALAPPDATA, 'Unravis', 'factory', 'conductor', 'merges.jsonl')));
    fs.writeFileSync(path.join(injected.LOCALAPPDATA, 'Unravis', 'factory', 'PAUSE'), '');
    assert.deepEqual(f.invoke({ act: false, env: injected }), { result: 'refused', reason: 'paused' });
  } finally {
    if (oldToken === undefined) delete process.env.GH_TOKEN;
    else process.env.GH_TOKEN = oldToken;
  }
});

test('concurrent attempts cannot bypass the rate lock', (t) => {
  const f = fixture(t);
  let inner;
  f.state.onMerge = () => { inner = f.invoke(); };
  assert.equal(f.invoke().result, 'merged');
  assert.deepEqual(inner, { result: 'refused', reason: 'merge lock unavailable' });
  assert.equal(f.writes().length, 1);
});

test('PR state is rechecked after fresh evidence reads', (t) => {
  const f = fixture(t);
  let reads = 0;
  f.state.onRead = () => { if (++reads === 2) f.remote.mergeable_state = 'blocked'; };
  assert.deepEqual(f.invoke(), { result: 'refused', reason: 'not clean: blocked' });
  assert.equal(f.writes().length, 0);
});

test('blocker reads use real Git trees and the live working state', (t) => {
  const f = fixture(t);
  const git = (...args) => execFileSync('git', ['-C', f.root, ...args], { encoding: 'utf8', windowsHide: true }).trim();
  git('init', '-q');
  const file = path.join(f.root, '.forge', 'demo', 'state.json');
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, JSON.stringify(f.state.items[head]));
  git('add', '-f', '--', '.forge/demo/state.json');
  const treeId = git('write-tree');
  const run = (command, args, cwd) => {
    if (command === 'git' && args[0] === 'ls-tree') {
      return { status: 0, stdout: execFileSync('git', ['-C', cwd, ...args.map((arg) =>
        arg === head || arg === base ? treeId : arg)], { encoding: 'utf8', windowsHide: true }) };
    }
    if (command === 'git' && args[0] === 'show' && args[1] === '--end-of-options') {
      return { status: 0, stdout: execFileSync('git', ['-C', cwd, 'show', '--end-of-options',
        `${treeId}:${args[2].split(':')[1]}`], { encoding: 'utf8', windowsHide: true }) };
    }
    return f.options.run(command, args, cwd);
  };
  assert.equal(f.invoke({ run }).result, 'merged');
  fs.writeFileSync(file, JSON.stringify({ ...f.state.items[head], blockers: [{ id: 'B1', resolvedAt: null }] }));
  assert.equal(f.invoke({ run }).reason, 'merge guard held');
  assert.equal(f.writes().length, 1);
});
