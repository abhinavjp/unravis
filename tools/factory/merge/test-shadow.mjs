import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { makeAnswers } from '../../decisions/lib/answers.mjs';
import { verify } from '../conduct/autonomy.mjs';
import { comparePlans, readPlans, recordPlan, writeL3Evidence } from './shadow.mjs';

const head = 'a'.repeat(40);
const gates = ['packets-verified', 'prepush', 'merge-sentinel', 'ci-green'];
const policy = { owner: 'owner', factory: 'factory-bot[bot]', requiredGates: gates };
const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch',
  'tools/factory/attest', 'tools/factory/merge'];
const evidenceDir = 'docs/factory/vision/evidence';
const base = Date.UTC(2026, 0, 1);
const at = (ms) => new Date(base + ms).toISOString();
const digest = (text) => createHash('sha256').update(text).digest('hex');

function input(rev = head, file = 'web/app.js') {
  const observed = (entries) => ({ head: rev, complete: true, entries });
  return {
    pr: { head: rev, author: 'owner', headRepo: 'owner/repo', baseRepo: 'owner/repo', base: 'develop' },
    files: observed([{ filename: file, status: 'modified' }]), labels: observed([]),
    blockers: observed([]), risk: observed([{ path: file, risky: false }]),
    statuses: observed(gates.map((gate) => ({ context: `factory/${gate}`, state: 'success', rev }))),
  };
}

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-merge-shadow-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const directory = path.resolve(root, 'shadow');
  let tree = head, dirty = false;
  const run = (command, args) => {
    assert.equal(command, 'git');
    if (args[0] === 'status') return { status: 0, stdout: dirty ? ' M guard.mjs\n' : '' };
    if (args[0] === 'rev-parse') return { status: 0, stdout: tree };
    return { status: 1, stdout: '' };
  };
  const add = (pr, ms, rev = head, file) => {
    const facts = input(rev, file);
    facts.pr.number = pr;
    return recordPlan({ pr, input: facts, policy, timestamp: at(ms) }, { directory, root, run, now: () => base + ms });
  };
  const read = () => readPlans({ directory });
  return { root, directory, add, read, run, setTree: (value) => { tree = value; }, setDirty: (value) => { dirty = value; } };
}

function event(pr, result = 'merged', ms = 100, rev = head, actor = 'owner') {
  return { pr, head: rev, at: at(ms), result, actor, evidence: `observation-${pr}-${result}` };
}

function report(plans, outcomes, extra = {}) {
  return comparePlans({ plans, outcomes, asOf: at(1000), completeThrough: at(1000), ...extra });
}

function series(f, count) {
  for (let i = 1; i <= count; i++) f.add(i, i);
  return Array.from({ length: count }, (_, i) => event(i + 1));
}

test('nine-correct-not-enough', (t) => {
  const f = fixture(t);
  const outcomes = series(f, 9);
  const result = report(f.read(), outcomes);
  assert.equal(result.correctPlans, 9);
  assert.equal(result.streak, 9);
  assert.equal(result.eligible, false);
  assert.ok(result.comparisons.every((row) => row.plan === 'merge' && row.matched));
});

test('ten-correct-enough', (t) => {
  const f = fixture(t);
  const result = report(f.read(), series(f, 0));
  assert.equal(result.correctPlans, 0);
  const outcomes = series(f, 10);
  const complete = report(f.read(), outcomes);
  assert.equal(complete.correctPlans, 10);
  assert.equal(complete.distinctPrs, 10);
  assert.equal(complete.streak, 10);
  assert.equal(complete.eligible, true);
  assert.equal(report(f.read(), outcomes, { completeThrough: null }).eligible, false);
});

test('wrong-plan-resets-streak-not-history', (t) => {
  const f = fixture(t);
  const outcomes = series(f, 5);
  f.add(6, 6);
  outcomes.push(event(6, 'held'));
  for (let i = 7; i <= 11; i++) {
    f.add(i, i);
    outcomes.push(event(i));
  }
  const result = report(f.read(), outcomes);
  assert.equal(result.comparisons[5].result, 'wrong');
  assert.equal(result.correctPlans, 10);
  assert.equal(result.streak, 5);
  assert.equal(result.eligible, true);
});

test('revert-marks-incorrect', (t) => {
  const f = fixture(t);
  const outcomes = series(f, 10);
  assert.equal(report(f.read(), outcomes).eligible, true);
  outcomes.push(event(3, 'reverted', 200, head, 'ci'));
  const result = report(f.read(), outcomes);
  assert.equal(result.comparisons[2].result, 'wrong');
  assert.equal(result.correctPlans, 9);
  assert.equal(result.eligible, false);
  assert.equal(report(f.read(), outcomes, { asOf: at(150), completeThrough: at(150) }).correctPlans, 10);
  assert.equal(report(f.read(), [...outcomes.slice(0, 10), event(3, 'reverted', 100)]).correctPlans, 9);
});

test('ten-observations-of-one-pr-count-once', (t) => {
  const f = fixture(t);
  for (let i = 1; i <= 10; i++) f.add(1, i);
  const result = report(f.read(), [event(1)]);
  assert.equal(result.comparisons.filter((row) => row.matched).length, 10);
  assert.equal(result.correctPlans, 1);
  assert.equal(result.streak, 1);
  assert.equal(result.eligible, false);
});

function authority(f) {
  const files = new Map();
  const trees = Object.fromEntries(paths.map((name) => [name, head]));
  const subject = (count) => ({ paths: paths.slice(0, count),
    treeHash: Object.fromEntries(paths.slice(0, count).map((name) => [name, trees[name]])) });
  const put = (name, value) => files.set(name, typeof value === 'string' ? value : JSON.stringify(value));
  const ref = (name, value) => {
    const file = `${evidenceDir}/${name}`;
    put(file, value);
    return { path: file, sha256: digest(files.get(file)) };
  };
  const round = JSON.parse(fs.readFileSync(new URL('../../../.forge/factory-complete/decisions/R1.round.json', import.meta.url)));
  round.idOrder = round.idOrder.map((id) => id === 'FAC-Q3' ? 'FAC-L1' : id);
  const question = round.questions.find((entry) => entry.id === 'q-autonomy');
  question.ids = ['FAC-L1'];
  question.choices.find((choice) => choice.id === 'l3').out = 'APPROVED';
  put('.forge/factory-complete/decisions/R1.round.json', round);
  put('.forge/factory-complete/decisions/R1.answers.json',
    makeAnswers(round, { 'q-autonomy': { status: 'answered', selected: ['l3'] } }));
  const log = Array.from({ length: 100 }, (_, i) =>
    JSON.stringify({ timestamp: new Date(base - (100 - i) * 2 * 3600000).toISOString(), falseAdvances: 0 })).join('\n') + '\n';
  put(`${evidenceDir}/shadow-log.jsonl`, log);
  put(`${evidenceDir}/shadow-week-report.md`, 'report');
  put(`${evidenceDir}/autonomy-l1.json`, { subject: subject(2), ownerRound: 'R1', shadowLogSha256: digest(log) });
  const dispatcherResult = ref('dispatcher.tap', `tree: ${head}\nok 1 - dispatch\n# pass 1\n# fail 0\n`);
  put(`${evidenceDir}/autonomy-l2.json`, { subject: subject(4), dispatcherResult: { ...dispatcherResult, treeHash: head } });
  put(`${evidenceDir}/opus.json`, { reviewer: 'opus', status: 'approved', treeHash: trees });
  let dirty = false;
  const run = (command, args) => {
    assert.equal(command, 'git');
    let result;
    if (args[0] === 'status') result = dirty ? ' M file\n' : '';
    if (args[0] === 'rev-parse') result = trees[args[1].replace(/^HEAD:/u, '')];
    if (args[0] === 'show') {
      const name = args[1].replace(/^origin\/develop:/u, '');
      result = files.get(name);
    }
    return { status: result === undefined ? 1 : 0, stdout: result ?? '' };
  };
  const commitOutput = (name) => put(`${evidenceDir}/${name}`, fs.readFileSync(path.join(f.root, evidenceDir, name), 'utf8'));
  return { files, trees, run, commitOutput, setDirty: (value) => { dirty = value; } };
}

test('evidence-binds-tree', (t) => {
  const f = fixture(t);
  const outcomes = series(f, 10);
  const a = authority(f);
  const options = { root: f.root, directory: f.directory, run: a.run, now: () => base + 1000,
    verifyCoverage: ({ asOf, completeThrough, recordedAt }) => recordedAt === asOf && completeThrough === asOf,
    verifyOutcome: (entry) => outcomes.includes(entry) };
  const produce = () => writeL3Evidence({ outcomes, completeThrough: at(1000),
    reviewPath: `${evidenceDir}/opus.json` }, options);
  const result = produce();
  assert.equal(result.report.eligible, true);
  assert.deepEqual(result.evidence.subject.paths, paths);
  assert.deepEqual(result.evidence.subject.treeHash, a.trees);
  assert.equal(result.evidence.subject.treeHash['tools/factory/merge'], head);
  a.commitOutput('merge-shadow-plans.json');
  a.commitOutput('autonomy-l3.json');
  assert.equal(verify(3, { ...options, now: base + 1000 }).valid, true);
  const savedPlans = JSON.parse(fs.readFileSync(path.join(f.root, evidenceDir, 'merge-shadow-plans.json'), 'utf8'));
  assert.equal(savedPlans[0].outcomes[0].evidence, 'observation-1-merged');
  a.trees['tools/factory/merge'] = 'b'.repeat(40);
  assert.match(verify(3, { ...options, now: base + 1000 }).reason, /stale/u);
  assert.throws(produce, /Opus review/u);
  assert.deepEqual(JSON.parse(fs.readFileSync(path.join(f.root, evidenceDir, 'merge-shadow-plans.json'), 'utf8')), []);
  a.trees['tools/factory/merge'] = head;
  assert.throws(() => writeL3Evidence({ outcomes, completeThrough: at(1000), reviewPath: `${evidenceDir}/opus.json` },
    { ...options, verifyOutcome: undefined }), /unverified merge reality/u);
  assert.throws(() => writeL3Evidence({ outcomes, completeThrough: at(1000), reviewPath: `${evidenceDir}/opus.json` },
    { ...options, verifyCoverage: () => false }), /unverified merge reality/u);
  assert.throws(() => writeL3Evidence({ outcomes, completeThrough: at(1000), reviewPath: `${evidenceDir}/opus.json` },
    { ...options, verifyOutcome: () => false }), /unverified merge reality/u);
  const observed = [...outcomes, event(1, 'reverted', 200)];
  assert.throws(() => writeL3Evidence({ outcomes, completeThrough: at(1000), reviewPath: `${evidenceDir}/opus.json` },
    { ...options, verifyCoverage: ({ outcomes: rows }) => observed.every((entry) => rows.includes(entry)) }),
  /unverified merge reality/u);
  assert.throws(() => writeL3Evidence({ outcomes: [...outcomes, event(1, 'reverted', 1100)],
    completeThrough: at(1000), reviewPath: `${evidenceDir}/opus.json` }, options), /observation time/u);
  assert.throws(() => writeL3Evidence({ outcomes, completeThrough: at(999), reviewPath: `${evidenceDir}/opus.json` },
    options), /unverified merge reality/u);
  a.setDirty(true);
  assert.throws(produce, /uncommitted/u);
  a.setDirty(false);
  outcomes.push(event(1, 'reverted', 200));
  assert.equal(produce().report.eligible, false);
  a.commitOutput('merge-shadow-plans.json');
  a.commitOutput('autonomy-l3.json');
  assert.match(verify(3, { ...options, now: base + 1000 }).reason, /ten correct/u);
});

test('guard-identity-and-unknowns-fail-closed', (t) => {
  const f = fixture(t);
  const facts = input();
  facts.pr.number = 2;
  assert.throws(() => recordPlan({ pr: 1, input: facts, policy, timestamp: at(1) },
    { directory: f.directory, run: f.run, now: () => base + 1 }), /invalid merge shadow pass/u);
  facts.pr.number = 1;
  facts.statuses.complete = false;
  assert.throws(() => recordPlan({ pr: 1, input: facts, policy, timestamp: at(1) },
    { directory: f.directory, run: f.run, now: () => base + 2 }), /recording clock/u);
  const row = recordPlan({ pr: 1, input: facts, policy, timestamp: at(1) },
    { directory: f.directory, run: f.run, now: () => base + 1 });
  assert.equal(row.plan, 'hold');
  assert.ok(row.reasons.some((reason) => reason.includes('unknown or incomplete')));
  assert.equal(report(f.read(), []).eligible, false);
  f.setDirty(true);
  assert.throws(() => f.add(2, 2), /dirty or unreadable/u);
});

test('decision-clock-follows-guard-evaluation', (t) => {
  const f = fixture(t);
  const facts = input();
  facts.pr.number = 1;
  let clock = base + 1;
  const rules = { ...policy, get owner() { clock = base + 3; return 'owner'; } };
  const row = recordPlan({ pr: 1, input: facts, policy: rules },
    { directory: f.directory, run: f.run, now: () => clock });
  assert.equal(row.timestamp, at(3));
  assert.equal(report(f.read(), [event(1, 'merged', 2)]).correctPlans, 0);
});

test('old-guard-plans-do-not-authorize-new-tree', (t) => {
  const f = fixture(t);
  const a = authority(f);
  f.setTree('b'.repeat(40));
  const outcomes = series(f, 10);
  const options = { root: f.root, directory: f.directory, run: a.run, now: () => base + 1000,
    verifyCoverage: () => true, verifyOutcome: () => true };
  const produce = () => writeL3Evidence({ outcomes, completeThrough: at(1000),
    reviewPath: `${evidenceDir}/opus.json` }, options);
  assert.equal(produce().report.correctPlans, 0);
  for (let i = 11; i <= 20; i++) {
    f.setTree(head);
    f.add(i, i);
    outcomes.push(event(i));
  }
  const result = produce();
  assert.equal(result.report.correctPlans, 10);
  assert.equal(result.report.eligible, true);
  assert.equal(f.read().length, 20);
});

test('hold-outcomes-and-unknowns', (t) => {
  const f = fixture(t);
  f.add(1, 1, head, 'tools/factory/merge/guard.mjs');
  assert.equal(f.read()[0].plan, 'hold');
  assert.equal(report(f.read(), [event(1, 'held')]).comparisons[0].result, 'correct');
  assert.equal(report(f.read(), [event(1, 'excluded', 100, head, 'ci')]).comparisons[0].result, 'correct');
  assert.equal(report(f.read(), [event(1)]).comparisons[0].result, 'wrong');
  assert.equal(report(f.read(), []).comparisons[0].result, 'pending');
  assert.equal(report(f.read(), [event(1, 'held', 100, head, 'unknown')]).comparisons[0].result, 'pending');
  assert.equal(report(f.read(), [event(1, 'held')], { completeThrough: null }).comparisons[0].result, 'pending');
  assert.throws(() => report(f.read(), [{ ...event(1), evidence: '' }]), /outcome/u);
});

test('outcomes-bind-head-and-time', (t) => {
  const f = fixture(t);
  f.add(1, 10);
  assert.equal(report(f.read(), [event(1, 'merged', 5)]).correctPlans, 0);
  assert.equal(report(f.read(), [event(1, 'merged', 100, 'b'.repeat(40))]).correctPlans, 0);
  assert.equal(report(f.read(), [event(1, 'merged', 100, head, 'unknown')]).correctPlans, 0);
  assert.equal(report(f.read(), [event(1, 'merged', 100, head, 'ci')]).correctPlans, 0);
});

test('different-heads-count-as-pairs-but-verifier-requires-distinct-prs', (t) => {
  const f = fixture(t);
  const outcomes = [];
  for (let i = 1; i <= 10; i++) {
    const rev = i.toString(16).padStart(40, '0');
    f.add(1, i, rev);
    outcomes.push(event(1, 'merged', 100, rev));
  }
  const result = report(f.read(), outcomes);
  assert.equal(result.correctPlans, 10);
  assert.equal(result.distinctPrs, 1);
  assert.equal(result.eligible, false);
});

test('tampered-or-truncated-log-fails-closed', (t) => {
  const f = fixture(t);
  f.add(1, 1);
  f.add(2, 2);
  const file = path.join(f.directory, 'merge-plans.jsonl');
  const original = fs.readFileSync(file, 'utf8');
  fs.writeFileSync(file, original.replace('"pr":1', '"pr":3'));
  assert.throws(f.read, /chain/u);
  fs.writeFileSync(file, original.slice(0, original.indexOf('\n') + 1));
  assert.throws(f.read, /checkpoint/u);
  fs.unlinkSync(file);
  assert.throws(f.read);
});
