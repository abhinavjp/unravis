import { test } from 'node:test';
import assert from 'node:assert/strict';
import { evaluateGuard } from './guard.mjs';

const head = 'a'.repeat(40);
const old = 'b'.repeat(40);
const gates = ['packets-verified', 'prepush', 'merge-sentinel', 'ci-green'];
const policy = { owner: 'abhinavjp', factory: 'factory-bot[bot]', requiredGates: gates };
const observation = (entries, rev = head) => ({ head: rev, complete: true, entries });
const review = () => ({ verified: true, gate: 'merge-sentinel', state: 'pass', rev: head,
  model: 'claude-opus-5-5', modelSource: 'transport', evidence: 'review.json' });

function scenario(path = 'web/src/app.js') {
  return {
    pr: { head, author: 'abhinavjp', headRepo: 'abhinavjp/unravis', baseRepo: 'abhinavjp/unravis', base: 'develop' },
    files: observation([{ filename: path, status: 'modified' }]),
    labels: observation([]),
    blockers: observation([]),
    risk: observation([{ path, risky: false }]),
    statuses: observation(gates.map((gate) => ({ context: `factory/${gate}`, state: 'success', rev: head }))),
  };
}

function held(input, reason, rules = policy) {
  const result = evaluateGuard(input, rules);
  assert.equal(result.decision, 'hold');
  assert.ok(result.reasons.some((entry) => entry.includes(reason)), JSON.stringify(result.reasons));
}

function excluded(path) {
  held(scenario(path), `Excluded path: ${path}`);
}

test('excl-factory-tools', () => excluded('tools/factory/lib/control.mjs'));
test('excl-github', () => excluded('.github/workflows/ci.yml'));
test('excl-ci', () => excluded('tools/ci/prepush.sh'));
test('excl-routing', () => excluded('routing.json'));
test('excl-fidelity', () => excluded('docs/prototypes/fidelity/screen.json'));
test('excl-prototype-tools', () => excluded('tools/prototypes/gate.mjs'));

test('risky-needs-opus-at-head', () => {
  const input = scenario('internal/auth/token.go');
  input.risk.entries[0].risky = true;
  held(input, 'need a verified Opus');
  input.opus = { ...review(), rev: old };
  held(input, 'need a verified Opus');
  for (const bad of [
    { verified: false }, { gate: 'goal-recorded' }, { state: 'fail' },
    { model: 'claude-sonnet-5-5' }, { model: 'fake-opus' }, { modelSource: 'result' }, { evidence: '' },
  ]) {
    input.opus = { ...review(), ...bad };
    held(input, 'need a verified Opus');
  }
  input.opus = review();
  assert.deepEqual(evaluateGuard(input, policy), { decision: 'merge', reasons: [] });
});

test('author-not-owner-held', () => {
  const input = scenario();
  input.pr.author = 'dependabot[bot]';
  held(input, 'author');
  input.pr.author = 'factory-bot[bot]';
  assert.equal(evaluateGuard(input, policy).decision, 'merge');
});

test('hold-label-held', () => {
  const input = scenario();
  input.labels.entries.push('HOLD');
  held(input, 'hold label');
});

test('open-blocker-held', () => {
  const input = scenario();
  input.blockers.entries.push({ id: 'B1', resolvedAt: null });
  held(input, 'Open blocker: B1');
  input.blockers.entries[0].resolvedAt = '2026-12-09T12:00:00Z';
  assert.equal(evaluateGuard(input, policy).decision, 'merge');
});

test('gate-not-success-held', () => {
  for (const state of ['failure', 'error', 'pending', 'neutral', null, undefined]) {
    const input = scenario();
    input.statuses.entries[0].state = state;
    held(input, 'packets-verified is not success');
  }
});

test('gate-on-old-sha-held', () => {
  const input = scenario();
  input.statuses.entries[0].rev = old;
  held(input, 'packets-verified is not at head');
  input.statuses = observation(input.statuses.entries, old);
  held(input, 'Gate statuses are unknown or incomplete at head');
});

test('all-clear-merges', () => {
  const input = scenario();
  const before = structuredClone(input);
  assert.deepEqual(evaluateGuard(input, policy), { decision: 'merge', reasons: [] });
  assert.deepEqual(input, before);
  assert.deepEqual(evaluateGuard(input, policy), evaluateGuard(input, policy));
});

test('decisions-tool-excluded', () => excluded('tools/decisions/validate.mjs'));

test('missing-required-gates-held', () => {
  const input = scenario();
  input.statuses.entries.pop();
  held(input, 'Missing required gate: ci-green');
  input.statuses.entries = [];
  held(input, 'Gate statuses are unknown or incomplete at head');
  held(scenario(), 'required gate list', { ...policy, requiredGates: ['ci-green'] });
  held(scenario(), 'Missing required gate: decisions-recorded',
    { ...policy, requiredGates: [...gates, 'decisions-recorded'] });
});

test('exclusions-resist-renames-and-path-tricks', () => {
  for (const path of ['tools/factory/x', '.github/x', 'tools/ci/x', 'routing.json',
    'docs/prototypes/fidelity/x', 'tools/prototypes/x', 'tools/decisions/x']) {
    const input = scenario();
    input.files.entries = [{ filename: 'safe.txt', status: 'renamed', previous_filename: path }];
    input.risk.entries = [{ path: 'safe.txt', risky: false }, { path, risky: false }];
    held(input, `Excluded path: ${path}`);
    input.files.entries[0].status = 'copied';
    held(input, `Excluded path: ${path}`);
    input.files.entries = [{ filename: path.toUpperCase(), status: 'removed' }];
    held(input, 'Excluded path:');
  }
  for (const path of ['tools/ci/../factory/x', './tools/ci/x', '/tools/ci/x', 'tools\\ci\\x',
    'tools//ci/x', 'tools/ci/x\0.txt', 'C:/tools/ci/x', 'tools/ci./x', '.github /x']) {
    held(scenario(path), 'Changed file entry is invalid');
  }
  const renamed = scenario();
  renamed.files.entries[0].status = 'renamed';
  held(renamed, 'Changed file entry is invalid');
  for (const safe of ['tools/factory-extra/x', '.github-extra/x', 'tools/ci-extra/x',
    'docs/prototypes/fidelity-extra/x', 'tools/prototypes-extra/x', 'tools/decisions-extra/x', 'routing.json.txt']) {
    assert.equal(evaluateGuard(scenario(safe), policy).decision, 'merge', safe);
  }
});

test('unknown-inputs-and-partial-observations-hold', () => {
  for (const field of ['files', 'labels', 'blockers', 'risk', 'statuses']) {
    for (const value of [undefined, null, { unknown: true }, observation([], old), { ...observation([]), complete: false }]) {
      const input = scenario();
      input[field] = value;
      assert.equal(evaluateGuard(input, policy).decision, 'hold', `${field}: ${JSON.stringify(value)}`);
    }
  }
  assert.equal(evaluateGuard(null, policy).decision, 'hold');
  assert.equal(evaluateGuard(scenario(), null).decision, 'hold');
  const input = scenario();
  input.pr.head = old;
  held(input, 'incomplete at head');
  input.pr.head = 'x';
  held(input, 'head is unknown or invalid');
});

test('risk-classification-covers-every-changed-path', () => {
  const input = scenario();
  input.files.entries.push({ filename: 'auth/new.go', status: 'added' });
  held(input, 'Risk classification missing: auth/new.go');
  input.risk.entries.push({ path: 'auth/new.go', risky: true });
  held(input, 'need a verified Opus');
  input.opus = review();
  assert.equal(evaluateGuard(input, policy).decision, 'merge');
  input.risk.entries.push({ path: 'auth/new.go', risky: false });
  held(input, 'Risk classification entry is invalid');
  input.risk.entries = [{ path: 'web/src/app.js', risky: false }, { path: 'auth/new.go', risky: 'false' }];
  held(input, 'Risk classification entry is invalid');
});

test('invalid-or-ambiguous-security-facts-hold', () => {
  const tests = [
    [(x) => { x.pr.headRepo = 'someone/fork'; }, 'fork'],
    [(x) => { x.pr.base = 'master'; }, 'develop'],
    [(x) => { x.labels.entries.push(null); }, 'Label is invalid'],
    [(x) => { x.blockers.entries.push({ id: 'B1' }); }, 'Blocker is invalid'],
    [(x) => { x.blockers.entries.push({ id: 'B1', resolvedAt: 'not-a-date' }); }, 'Blocker is invalid'],
    [(x) => { x.statuses.entries.push({ ...x.statuses.entries[0], state: 'failure' }); }, 'Duplicate gate'],
    [(x) => { x.statuses.entries.push({ context: 'factory/other', state: 'pending', rev: head }); }, 'not success'],
    [(x) => { x.statuses.entries[0].context = 'other/prepush'; }, 'Gate status is invalid'],
    [(x) => { delete x.statuses.entries[0].rev; }, 'not at head'],
  ];
  for (const [mutate, reason] of tests) {
    const input = scenario();
    mutate(input);
    held(input, reason);
  }
  held(scenario(), 'author policy', { ...policy, factory: '' });
  const sparse = [...gates];
  sparse.length++;
  held(scenario(), 'required gate list', { ...policy, requiredGates: sparse });
});

test('reports-independent-hold-reasons', () => {
  const input = scenario('tools/factory/guard.mjs');
  input.pr.author = 'stranger';
  input.labels.entries.push('hold');
  input.blockers.entries.push({ id: 'B2', resolvedAt: null });
  input.statuses.entries[0].state = 'pending';
  const result = evaluateGuard(input, policy);
  for (const reason of ['Excluded path', 'author', 'hold label', 'Open blocker', 'not success']) {
    assert.ok(result.reasons.some((entry) => entry.includes(reason)), reason);
  }
});
