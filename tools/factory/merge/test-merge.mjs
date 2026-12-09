import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { makeAnswers } from '../../decisions/lib/answers.mjs';
import { executeMerge } from './merge.mjs';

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
  const round = JSON.parse(fs.readFileSync(new URL('../../../.forge/factory-complete/decisions/R1.round.json', import.meta.url)));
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
    statuses: observation(gates.map((gate) => ({ context: `factory/${gate}`, state: 'success', rev: head, baseSha: base }))),
  };
  const policy = { owner: 'abhinavjp', factory: 'factory-bot[bot]', requiredGates: gates };
  const remote = { number: 42, state: 'open', merged: false, draft: false, mergeable: true, changed_files: 1,
    user: { login: 'abhinavjp' }, labels: [],
    head: { sha: head, ref: 'claude/task', repo: { full_name: repository } },
    base: { sha: base, ref: 'develop', repo: { full_name: repository } } };
  const calls = [];
  const state = { dirty: false, onRead: null, onMerge: null, mergeResponse: { merged: true, sha: 'd'.repeat(40) } };
  const run = (command, args, cwd) => {
    assert.equal(cwd, root);
    calls.push([command, ...args]);
    let text;
    if (command === 'git') {
      if (args[0] === 'show') text = files.get(args[1].replace(/^origin\/develop:/u, ''));
      else if (args[0] === 'rev-parse') text = trees.get(args[1].replace(/^HEAD:/u, ''));
      else if (args[0] === 'status') text = state.dirty ? ' M changed\n' : '';
    } else if (command === 'gh') {
      assert.equal(args[0], 'api');
      if (args.length === 2 && args[1] === `repos/${repository}/pulls/42`) {
        state.onRead?.();
        text = JSON.stringify(remote);
      } else if (args[1] === `repos/${repository}/pulls/42/merge`) {
        state.onMerge?.();
        text = JSON.stringify(args.includes(`sha=${remote.head.sha}`) ? state.mergeResponse
          : { merged: false, message: 'Head branch was modified' });
      } else assert.fail(`unexpected gh call ${JSON.stringify(args)}`);
    } else assert.fail(`unexpected command ${command}`);
    return { status: text === undefined ? 1 : 0, stdout: text ?? '' };
  };
  const options = { root, env, run, repository, now: () => clock, act: true };
  const invoke = (override = {}) => executeMerge({ pr: 42, input, policy }, { ...options, ...override });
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
