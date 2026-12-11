import { test } from 'node:test';
import assert from 'node:assert/strict';
import { deriveItem } from './derive.mjs';
import { observe } from '../observe/index.mjs';
import { observed } from '../observe/lib.mjs';

const head = 'a'.repeat(40), old = 'b'.repeat(40);
const state = { item: 'demo', stage: 'implement', blockers: [] };
const check = { name: 'fast-build', status: 'completed', conclusion: 'success', html_url: 'https://example.test/check' };
const github = { heads: { [head]: { checkRuns: [check], statuses: [] } }, truncated: { heads: { [head]: { checkRuns: false, statuses: false } } } };
const result = { schema: '1', head, testedHead: head, base: old, startedAt: 'now', runId: 'run', secs: 1, dirty: false, scope: 'full', verdict: 'pass', required: ['1'], steps: [{ id: '1', status: 'ok', secs: 1, logFile: 'log' }], failing: null, impact: {}, regression: { ratchet: 'pass', diffCover: 'pass' } };
const input = () => ({ state, head, github, requiredChecks: ['fast-build'], prepush: { result: structuredClone(result), evidence: 'gate-result.json' } });
const attestation = (rev = head) => ({ verified: true, gate: 'goal-recorded', rev, state: 'pass', evidence: 'result.json' });

test('prepush-from-result', () => { const x = input(); assert.equal(deriveItem(x).gates.prepush.state, 'pass'); x.prepush.result.steps[0].status = 'skipped'; assert.equal(deriveItem(x).gates.prepush.state, 'unknown'); });
test('packets-verified-at-head', () => { const x = input(); x.packets = { rev: head, state: 'pass', evidence: 'check.json' }; assert.equal(deriveItem(x).gates['packets-verified'].state, 'pass'); x.packets.rev = old; assert.equal(deriveItem(x).gates['packets-verified'].state, 'unknown'); });
test('ci-green-on-pr-head-squash', () => { const x = input(); x.pr = { state: 'closed', merged_at: 'now', merge_commit_sha: old }; const d = deriveItem(x); assert.equal(d.gates['ci-green'].state, 'pass'); assert.equal(d.gates['ci-green'].rev, head); assert.equal(d.stage, 'done'); });
test('fidelity-attest-zero-diff', () => { const x = input(); x.fidelity = { rev: head, evidence: 'attest.json', differences: [] }; assert.equal(deriveItem(x).gates['fidelity-gate'].state, 'pass'); x.fidelity.differences.push('changed'); assert.equal(deriveItem(x).gates['fidelity-gate'].state, 'fail'); });
test('decisions-answers-latest-revision', () => { const x = input(); x.rounds = [{ item: 'demo', roundId: 'R1', revision: 2, status: 'answered', answers: { revision: 2 } }]; assert.equal(deriveItem(x).gates['decisions-recorded'].state, 'pass'); x.rounds[0].answers.revision = 1; assert.equal(deriveItem(x).gates['decisions-recorded'].state, 'unknown'); });
test('attestation-other-sha-not-counted', () => { const x = input(); x.attestationReader = () => attestation(old); assert.equal(deriveItem(x).gates['goal-recorded'].state, 'unknown'); });
test('degraded-gh-unknown-not-pass', () => { const x = input(); x.github = { unknown: true }; delete x.prepush; assert.equal(deriveItem(x).gates.prepush.state, 'unknown'); assert.equal(deriveItem(x).gates['ci-green'].state, 'unknown'); });
test('forged-carried-note-ignored', () => { const x = input(); x.attestationReader = () => ({ ...attestation(old), note: `carried-from ${old}` }); assert.equal(deriveItem(x).gates['goal-recorded'].state, 'unknown'); });
test('code-change-breaks-carry', () => { const x = input(); x.attestationReader = () => attestation(old); x.carryForward = carry(['src/code.js']); assert.equal(deriveItem(x).gates['goal-recorded'].state, 'unknown'); });
test('no-coverage-loss-fails-on-regression', () => { const x = input(); x.prepush.result.regression.ratchet = 'fail'; assert.equal(deriveItem(x).gates['no-coverage-loss'].state, 'fail'); });
test('no-coverage-loss-unknown-when-unmeasured', () => { const x = input(); x.prepush.result.regression.diffCover = 'unknown'; assert.equal(deriveItem(x).gates['no-coverage-loss'].state, 'unknown'); });
test('pending-round-blocks-clarify', () => { const x = input(); x.state = { ...state, stage: 'clarify' }; x.rounds = [{ item: 'demo', roundId: 'R1', revision: 1, status: 'pending' }]; assert.equal(deriveItem(x).eligible, false); });
test('missing-required-gates-not-eligible', () => { const x = input(); assert.equal(deriveItem(x).eligible, false); x.packets = { rev: head, state: 'pass', evidence: 'check.json' }; assert.equal(deriveItem(x).eligible, true); });
test('carry-forward-recomputed-from-diff-counted', () => { const x = input(); x.attestationReader = () => attestation(old); x.carryForward = carry(['docs/readme.md']); assert.equal(deriveItem(x).gates['goal-recorded'].state, 'pass'); });
import { createStatuses } from '../lib/statuses.mjs';
import os from 'node:os';
import path from 'node:path';

function carry(files) {
  let written = false;
  const run = (cmd, args) => {
    let stdout = '';
    if (cmd === 'git' && args[0] === 'show') {
      stdout = args[1].includes('autonomy.json') ? '{"level":1}' : args[1].includes('autonomy-l1.json') ? JSON.stringify({ subject: { treeHash: { 'tools/factory/lib': 'hash', 'tools/factory/conduct': 'hash' } } }) : '{}';
    } else if (cmd === 'git' && args[0] === 'rev-parse') stdout = 'hash';
    else if (cmd === 'git' && args[0] === 'diff') stdout = files.map((file) => `${file}\0`).join('');
    else if (cmd === 'gh' && args.includes('POST')) { written = true; stdout = '{}'; }
    else if (cmd === 'gh') stdout = JSON.stringify([args[1].includes(old) ? [{ context: 'factory/goal-recorded', state: 'success', target_url: 'result.json', description: '' }] : written ? [{ context: 'factory/goal-recorded', state: 'success' }] : []]);
    return { status: 0, stdout };
  };
  const statuses = createStatuses({ root: path.join(os.tmpdir(), 'derive-nonexistent-root'), run, act: true, env: { LOCALAPPDATA: os.tmpdir() } });
  return { ...statuses.carryForward(old, head), oldSha: old, newSha: head };
}

test('carry-forward-uses-statuses-diff', () => {
  assert.equal(carry(['src/code.js']).result, 'refused');
  assert.deepEqual(carry(['docs/readme.md']).carried, ['factory/goal-recorded']);
});

const requiredBeforeDone = [
  'goal-recorded', 'goldfish-review', 'fidelity-gate', 'owner-approved',
  'decisions-recorded', 'spec-complete', 'plan-complete', 'packets-verified',
  'prepush', 'merge-sentinel', 'ci-green',
];

function allPassing() {
  const x = input();
  x.pr = { state: 'closed', merged_at: 'now', head: { sha: head } };
  x.attestationReader = ({ gate }) => ({ verified: true, gate, rev: head, state: 'pass', evidence: 'attestation.json' });
  x.lint = Object.fromEntries(['spec-complete', 'plan-complete'].map((name) => [name, { rev: head, state: 'pass', evidence: 'lint.json' }]));
  x.packets = { rev: head, state: 'pass', evidence: 'packets.json' };
  x.fidelity = { rev: head, evidence: 'fidelity.json', differences: [] };
  x.rounds = [{ item: 'demo', roundId: 'R1', revision: 1, status: 'answered', answers: { revision: 1 } }];
  return x;
}

test('merged-closing-record-includes-all-unmet-gates', () => {
  const x = { state, head, pr: { state: 'closed', merged_at: 'now', head: { sha: head } } };
  const d = deriveItem(x);
  assert.equal(d.stage, 'done');
  assert.equal(d.eligible, false);
  assert.deepEqual(d.unmet, requiredBeforeDone);
  const passed = deriveItem(allPassing());
  assert.deepEqual(passed.unmet, []);
  const partial = allPassing();
  partial.packets.state = 'fail';
  partial.rounds = null;
  assert.deepEqual(deriveItem(partial).unmet, ['decisions-recorded', 'packets-verified']);
});

test('head-bound-gates-require-valid-full-sha', () => {
  const empty = deriveItem();
  assert.equal(empty.gates['packets-verified'].state, 'unknown');
  assert.equal(empty.gates['fidelity-gate'].state, 'unknown');
  for (const invalid of [undefined, null, 'abc', 'A'.repeat(40), 'a'.repeat(41), 'g'.repeat(40)]) {
    const x = allPassing();
    x.head = invalid;
    x.pr.head.sha = invalid;
    x.attestationReader = ({ gate }) => ({ verified: true, gate, state: 'pass', evidence: 'attestation.json' });
    x.packets.rev = invalid;
    x.fidelity.rev = invalid;
    const d = deriveItem(x);
    for (const [name, value] of Object.entries(d.gates)) {
      if (name !== 'decisions-recorded') assert.equal(value.state, 'unknown', `${name}, head ${invalid}`);
    }
    assert.equal(d.gates['decisions-recorded'].state, 'pass');
  }
  const x = allPassing();
  x.attestationReader = ({ gate }) => ({ verified: true, gate, state: 'pass', evidence: 'attestation.json' });
  x.carryForward = { result: 'ok', oldSha: undefined, newSha: head, carried: ['factory/goal-recorded'] };
  assert.equal(deriveItem(x).gates['goal-recorded'].state, 'unknown');
  const sha256 = 'c'.repeat(64);
  x.head = sha256;
  x.pr.head.sha = sha256;
  x.packets.rev = sha256;
  assert.equal(deriveItem(x).gates['packets-verified'].state, 'pass');
});

test('prepush-na-is-not-skipped', () => {
  const x = input();
  x.prepush.result.steps.push({ id: 'go', status: 'na', secs: 0, logFile: '' });
  assert.equal(deriveItem(x).gates.prepush.state, 'pass');
  x.prepush.result.steps[1].status = 'skipped';
  assert.equal(deriveItem(x).gates.prepush.state, 'unknown');
  x.prepush.result.steps[1].status = 'ended-early';
  assert.equal(deriveItem(x).gates.prepush.state, 'unknown');
  x.prepush.result.steps[1].status = 'na';
  x.prepush.result.required.push('go');
  assert.equal(deriveItem(x).gates.prepush.state, 'unknown');
});

test('coverage-requires-clean-matching-result', () => {
  const x = input();
  assert.equal(deriveItem(x).gates['no-coverage-loss'].state, 'pass');
  x.prepush.result.dirty = true;
  assert.equal(deriveItem(x).gates['no-coverage-loss'].state, 'unknown');
  x.prepush.result.regression.ratchet = 'fail';
  assert.equal(deriveItem(x).gates['no-coverage-loss'].state, 'unknown');
  x.prepush.result.dirty = false;
  x.prepush.result.head = old;
  assert.equal(deriveItem(x).gates['no-coverage-loss'].state, 'unknown');
  x.prepush.result.head = head;
  x.prepush.result.testedHead = old;
  assert.equal(deriveItem(x).gates['no-coverage-loss'].state, 'unknown');
});

test('pr-head-mismatch-invalidates-all-head-bound-gates', () => {
  const x = allPassing();
  x.pr.head.sha = old;
  const d = deriveItem(x);
  for (const [name, value] of Object.entries(d.gates)) {
    if (name === 'decisions-recorded') {
      assert.equal(value.state, 'pass');
    } else {
      assert.equal(value.state, 'unknown', name);
      assert.equal(value.reason, 'head differs from PR head', name);
    }
  }
  assert.deepEqual(d.unmet, requiredBeforeDone.filter((name) => name !== 'decisions-recorded'));
  delete x.prepush;
  assert.equal(deriveItem(x).gates.prepush.reason, 'head differs from PR head');
  x.pr.head.sha = head;
  assert.equal(deriveItem(x).gates['ci-green'].state, 'pass');
  delete x.pr.head;
  assert.equal(deriveItem(x).gates['ci-green'].state, 'pass');
});

test('required-check-run-conclusions', () => {
  const x = input();
  x.github = structuredClone(github);
  for (const conclusion of ['success', 'skipped', 'neutral']) {
    x.github.heads[head].checkRuns[0].conclusion = conclusion;
    assert.equal(deriveItem(x).gates['ci-green'].state, 'pass', conclusion);
  }
  for (const conclusion of ['failure', 'cancelled', 'timed_out']) {
    x.github.heads[head].checkRuns[0].conclusion = conclusion;
    assert.equal(deriveItem(x).gates['ci-green'].state, 'fail', conclusion);
  }
  x.github.heads[head].checkRuns[0].status = 'in_progress';
  assert.equal(deriveItem(x).gates['ci-green'].state, 'unknown');
});

test('rounds-null-and-ci-fallback-are-independent', () => {
  const x = input();
  x.rounds = null;
  delete x.prepush;
  const d = deriveItem(x);
  assert.equal(d.gates['decisions-recorded'].state, 'unknown');
  assert.equal(d.gates['decisions-recorded'].rev, null);
  assert.notStrictEqual(d.gates.prepush, d.gates['ci-green']);
  assert.notStrictEqual(d.gates.prepush.evidence, d.gates['ci-green'].evidence);
  d.gates.prepush.evidence.push('separate');
  assert.deepEqual(d.gates['ci-green'].evidence, [check.html_url]);
  const passing = deriveItem(allPassing());
  assert.equal(passing.gates['decisions-recorded'].state, 'pass');
  assert.equal(passing.gates['decisions-recorded'].rev, null);
});

function deepFreeze(value) {
  if (value && typeof value === 'object' && !Object.isFrozen(value)) {
    Object.values(value).forEach(deepFreeze);
    Object.freeze(value);
  }
  return value;
}

test('deep-frozen-input-is-not-mutated', () => {
  const x = allPassing();
  x.github = structuredClone(github);
  const before = structuredClone({ ...x, attestationReader: undefined });
  deepFreeze(x);
  const first = deriveItem(x);
  assert.deepEqual(deriveItem(x), first);
  assert.deepEqual({ ...x, attestationReader: undefined }, before);
  assert.deepEqual(first.unmet, []);
});

test('observer-github-value-envelope', async () => {
  const observedGithub = { pulls: [{ state: 'open', head: { sha: head, ref: 'feature' } }], ...structuredClone(github), advisoryWorkflows: [], findings: [] };
  const snapshot = await observe({
    readers: {
      github: async () => observed(observedGithub, 'github'),
      git: async () => ({ snapshots: [] }),
      usage: async () => ({}),
      sessions: async () => ({}),
    },
    hubs: {},
  });
  const x = input();
  x.pr = snapshot.github.value.pulls[0];
  x.github = snapshot.github.value;
  assert.equal(deriveItem(x).gates['ci-green'].state, 'pass');
  x.github = { unknown: true, reason: 'auth' };
  assert.equal(deriveItem(x).gates['ci-green'].state, 'unknown');
});
