import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { advance, block, closeOnMerge, gate, init, invalidate, listItems, readState, validateState } from './lib/state.mjs';

const item = 'fixture';
const merge = { pr: 42, mergeSha: 'a'.repeat(40) };
const closedBy = (unmetGates) => ({ ...merge, unmetGates });
const verifiedMerge = { verifyMerge: () => ({ merged: true }) };

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'test-closedby-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true, maxRetries: 5 }));
  fs.writeFileSync(path.join(root, 'proof.txt'), 'Fixture evidence\n');
  init(root, item, 'Fixture', { stage: 'implement', links: { pr: merge.pr } });
  return root;
}

test('closedby-accepted', (t) => {
  const root = fixture(t);
  const state = readState(root, item);
  const { implement, review } = state.stages;
  state.stage = 'review';
  implement.status = 'passed';
  review.status = 'active';
  assert.throws(() => validateState(state), /passed with unmet gates/u);

  implement.closedBy = closedBy(['packets-verified', 'prepush']);
  assert.deepEqual(implement.gates, []);
  assert.equal(validateState(state), state);

  for (const [record, message] of [
    [null, /closedBy must be an object/u],
    [merge, /missing key: unmetGates/u],
    [{ ...closedBy([]), pr: 0 }, /positive integer/u],
    [{ ...closedBy([]), mergeSha: 'not a sha' }, /invalid mergeSha/u],
    [closedBy([' ']), /unmetGates/u],
    [closedBy(['prepush', 'prepush']), /unmetGates/u],
  ]) {
    implement.closedBy = record;
    assert.throws(() => validateState(state), message);
  }
  implement.closedBy = closedBy(['packets-verified', 'prepush']);
  review.closedBy = closedBy([]);
  assert.throws(() => validateState(state), /Stage review must be passed to have closedBy/u);
});

test('done-on-merge-lists-unmet', (t) => {
  const root = fixture(t);
  const evidence = ['proof.txt'];
  gate(root, item, 'packets-verified', 'pass', { evidence });
  gate(root, item, 'prepush', 'pass', { evidence });
  gate(root, item, 'prepush', 'fail', { evidence });
  const before = block(root, item, 'Outstanding follow-up');
  assert.throws(() => advance(root, item), /unmet gates: prepush.*open blockers: B1/u);
  assert.throws(() => closeOnMerge(root, item, { ...merge, pr: 43 }, verifiedMerge), /does not match the linked PR/u);
  assert.deepEqual(readState(root, item), before);

  const done = closeOnMerge(root, item, merge, verifiedMerge);
  assert.equal(done.stage, 'done');
  assert.deepEqual(done.blockers, before.blockers);
  for (const [name, unmet] of [
    ['implement', ['prepush']], ['review', ['merge-sentinel']], ['merge', ['ci-green']],
  ]) {
    assert.equal(done.stages[name].status, 'passed');
    assert.deepEqual(done.stages[name].closedBy, closedBy(unmet));
    assert.deepEqual(done.stages[name].gates, before.stages[name].gates);
  }
  assert.deepEqual(done.stages.spec, before.stages.spec);
  assert.deepEqual(done.stages.prototype, before.stages.prototype);
  assert.deepEqual(readState(root, item), done);
  assert.deepEqual(closeOnMerge(root, item, merge, verifiedMerge), done);
  assert.throws(() => closeOnMerge(root, item, { ...merge, mergeSha: 'b'.repeat(40) }, verifiedMerge), /different merge/u);

  const reopened = invalidate(root, item, 'review', 'Reopened for follow-up');
  assert.equal(reopened.stage, 'review');
  assert.equal(reopened.stages.review.closedBy, undefined);
  assert.equal(reopened.stages.merge.closedBy, undefined);
  assert.deepEqual(reopened.stages.implement.closedBy, closedBy(['prepush']));
  assert.deepEqual(JSON.parse(reopened.history.at(-1).detail).closedBy, {
    review: closedBy(['merge-sentinel']), merge: closedBy(['ci-green']),
  });

  const verifiedRoot = fixture(t);
  for (const names of [['packets-verified', 'prepush'], ['merge-sentinel']]) {
    for (const name of names) gate(verifiedRoot, item, name, 'pass', { evidence, manual: name === 'merge-sentinel' });
    advance(verifiedRoot, item);
  }
  const verified = closeOnMerge(verifiedRoot, item, closedBy([]), verifiedMerge);
  assert.equal(verified.stage, 'done');
  assert.deepEqual(verified.stages.merge.closedBy, closedBy(['ci-green']));
  assert.deepEqual(verified.stages.merge.gates, []);
  assert.equal(verified.stages.implement.closedBy, undefined);
  assert.deepEqual(readState(verifiedRoot, item), verified);

  const observedRoot = fixture(t);
  gate(observedRoot, item, 'packets-verified', 'pass', { evidence });
  gate(observedRoot, item, 'prepush', 'fail', { evidence });
  closeOnMerge(observedRoot, item, merge, verifiedMerge);
  invalidate(observedRoot, item, 'review', 'Recheck review');
  gate(observedRoot, item, 'merge-sentinel', 'pass', { evidence, manual: true });
  closeOnMerge(observedRoot, item, merge, verifiedMerge);
  invalidate(observedRoot, item, 'merge', 'Recheck merge');
  gate(observedRoot, item, 'ci-green', 'pass', { evidence });
  const observed = closeOnMerge(observedRoot, item, closedBy(['prepush']), verifiedMerge);
  assert.deepEqual(observed.stages.implement.closedBy, closedBy(['prepush']));
  assert.deepEqual(observed.stages.review.closedBy, closedBy([]));
  assert.deepEqual(observed.stages.merge.closedBy, closedBy([]));
});

test('old-states-still-valid', () => {
  const root = fileURLToPath(new URL('../..', import.meta.url));
  const items = listItems(root);
  const legacy = items.map((name) => readState(root, name))
    .find((state) => Object.values(state.stages).some((stage) => stage.status === 'passed' && !Object.hasOwn(stage, 'closedBy')));
  assert.ok(legacy, 'expected a committed item with a passed stage backed by gate records');
  assert.equal(validateState(legacy, legacy.item, root), legacy);
});

test('closure gate lists must match the latest recorded required gates', (t) => {
  const root = fixture(t);
  const evidence = ['proof.txt'];
  gate(root, item, 'packets-verified', 'pass', { evidence });
  gate(root, item, 'prepush', 'pass', { evidence });
  gate(root, item, 'prepush', 'fail', { evidence });
  const state = readState(root, item);
  state.stage = 'review';
  state.stages.implement.status = 'passed';
  state.stages.review.status = 'active';
  const implement = state.stages.implement;
  implement.closedBy = closedBy([]);
  assert.throws(() => validateState(state), /unmet gates/u);
  implement.closedBy = closedBy(['prepush', 'packets-verified']);
  assert.throws(() => validateState(state), /unmet gates/u);
  implement.closedBy = closedBy(['ci-green']);
  assert.throws(() => validateState(state), /required gate/u);
  implement.closedBy = closedBy(['not-a-gate']);
  assert.throws(() => validateState(state), /required gate/u);
  implement.closedBy = closedBy(['prepush']);
  assert.equal(validateState(state), state);
  implement.gates.pop();
  assert.throws(() => validateState(state), /unmet gates/u);
  implement.closedBy = closedBy([]);
  assert.equal(validateState(state), state);
  implement.gates[0].evidence = [];
  assert.throws(() => validateState(state), /unmet gates/u);
  implement.closedBy = closedBy(['packets-verified']);
  assert.equal(validateState(state), state);
  implement.gates[1].result = 'uncertain';
  implement.closedBy = closedBy(['prepush', 'packets-verified']);
  assert.equal(validateState(state), state);
});

test('closure rejects short hashes, unlinked PRs and unverified merges', (t) => {
  for (const short of ['abcd', 'a'.repeat(39), 'a'.repeat(41), 'a'.repeat(63), 'a'.repeat(65)]) {
    const root = fixture(t);
    assert.throws(() => closeOnMerge(root, item, { ...merge, mergeSha: short }, verifiedMerge), /invalid mergeSha/u);
    const state = readState(root, item);
    state.stage = 'review';
    state.stages.implement.status = 'passed';
    state.stages.review.status = 'active';
    state.stages.implement.closedBy = { ...closedBy(['packets-verified', 'prepush']), mergeSha: short };
    assert.throws(() => validateState(state), /invalid mergeSha/u);
  }
  const root = fixture(t);
  const file = path.join(root, '.forge', item, 'state.json');
  const unlinked = readState(root, item);
  unlinked.links.pr = null;
  fs.writeFileSync(file, `${JSON.stringify(unlinked, null, 2)}\n`);
  let called = false;
  const options = { verifyMerge: () => { called = true; return { merged: true }; } };
  assert.throws(() => closeOnMerge(root, item, merge, options), /linked PR/u);
  assert.equal(called, false);
  delete unlinked.links;
  fs.writeFileSync(file, `${JSON.stringify(unlinked, null, 2)}\n`);
  assert.throws(() => closeOnMerge(root, item, merge, options), /linked PR/u);

  const linked = fixture(t);
  const before = fs.readFileSync(path.join(linked, '.forge', item, 'state.json'), 'utf8');
  for (const verifyMerge of [
    () => ({ merged: false }), () => ({}), () => null, () => true,
    () => { throw new Error('unavailable'); }, () => Promise.resolve({ merged: true }),
  ]) {
    assert.throws(() => closeOnMerge(linked, item, merge, { verifyMerge }), /(?:not merged|unknown)/u);
    assert.equal(fs.readFileSync(path.join(linked, '.forge', item, 'state.json'), 'utf8'), before);
  }
  let input;
  const sha64 = { ...merge, mergeSha: 'A'.repeat(64) };
  closeOnMerge(linked, item, sha64, { verifyMerge: (value) => { input = value; return { merged: true }; } });
  assert.deepEqual(input, sha64);
});

test('schema narrows only closure hashes, not legacy gate revisions', () => {
  const schema = JSON.parse(fs.readFileSync(new URL('work-item-state.schema.json', import.meta.url), 'utf8'));
  const closureSha = new RegExp(schema.$defs.closedBy.properties.mergeSha.pattern, 'u');
  const gateRev = new RegExp(schema.$defs.gate.properties.rev.anyOf[0].pattern, 'u');
  for (const length of [4, 39, 41, 63, 65]) assert.equal(closureSha.test('a'.repeat(length)), false);
  for (const length of [40, 64]) assert.equal(closureSha.test('A'.repeat(length)), true);
  assert.equal(gateRev.test('abcd'), true);
  assert.equal(gateRev.test('a'.repeat(64)), true);
});

test('done requires closure or passed required gates', (t) => {
  const root = fixture(t);
  const state = readState(root, item);
  state.stage = 'done';
  for (const entry of Object.values(state.stages)) {
    if (entry.status === 'active' || entry.status === 'pending') entry.status = 'passed';
  }
  assert.throws(() => validateState(state), /passed with unmet gates/u);

  const evidence = ['proof.txt'];
  for (const names of [['packets-verified', 'prepush'], ['merge-sentinel'], ['ci-green']]) {
    for (const name of names) gate(root, item, name, 'pass', { evidence, manual: name === 'merge-sentinel' });
    if (names[0] !== 'ci-green') advance(root, item);
  }
  const verified = closeOnMerge(root, item, closedBy([]), verifiedMerge);
  assert.deepEqual(verified.stages.merge.closedBy, closedBy([]));
  delete verified.stages.merge.closedBy;
  assert.equal(validateState(verified), verified);
});

test('empty observed gates do not hide missing records', (t) => {
  const root = fixture(t);
  const closed = closeOnMerge(root, item, closedBy([]), verifiedMerge);
  assert.deepEqual(closed.stages.implement.closedBy.unmetGates, ['packets-verified', 'prepush']);
  assert.deepEqual(closed.stages.review.closedBy.unmetGates, ['merge-sentinel']);
  assert.deepEqual(closed.stages.merge.closedBy.unmetGates, ['ci-green']);
  assert.equal(validateState(closed), closed);
  closed.stages.review.closedBy.unmetGates = [];
  assert.throws(() => validateState(closed), /unmet gates/u);

  const passedRoot = fixture(t);
  gate(passedRoot, item, 'packets-verified', 'pass', { evidence: ['proof.txt'] });
  gate(passedRoot, item, 'prepush', 'pass', { evidence: ['proof.txt'] });
  advance(passedRoot, item);
  const passed = closeOnMerge(passedRoot, item, closedBy(['prepush']), verifiedMerge);
  assert.equal(passed.stages.implement.closedBy, undefined);
  assert.deepEqual(passed.stages.review.closedBy.unmetGates, ['merge-sentinel']);
  assert.deepEqual(passed.stages.merge.closedBy.unmetGates, ['ci-green']);
});

test('default verifier uses git ancestry and fails closed', (t) => {
  const root = fixture(t);
  const env = {
    ...Object.fromEntries(Object.entries(process.env).filter(([key]) => !/^GIT_/i.test(key))),
    GIT_CONFIG_GLOBAL: process.platform === 'win32' ? 'NUL' : '/dev/null',
    GIT_CONFIG_SYSTEM: process.platform === 'win32' ? 'NUL' : '/dev/null',
  };
  function git(args, input) {
    const result = spawnSync('git', args, { cwd: root, env, input, encoding: 'utf8' });
    assert.equal(result.status, 0, result.stderr);
    return result.stdout.trim();
  }
  git(['init', '-q']);
  git(['config', 'user.name', 'Fixture']);
  git(['config', 'user.email', 'fixture@example.invalid']);
  git(['config', 'commit.gpgsign', 'false']);
  git(['commit', '-q', '--allow-empty', '-m', 'A']);
  git(['commit', '-q', '--allow-empty', '-m', 'B']);
  const sha = git(['rev-parse', 'HEAD']);
  const file = path.join(root, '.forge', item, 'state.json');
  const before = fs.readFileSync(file, 'utf8');
  assert.throws(() => closeOnMerge(root, item, { pr: merge.pr, mergeSha: sha }), /unknown/u);
  assert.equal(fs.readFileSync(file, 'utf8'), before);
  git(['update-ref', 'refs/remotes/origin/develop', sha]);
  const raw = git(['cat-file', 'commit', sha]);
  const other = git(['hash-object', '-t', 'commit', '-w', '--stdin'], `${raw}\nother root\n`);
  assert.throws(() => closeOnMerge(root, item, { pr: merge.pr, mergeSha: other }), /not merged/u);
  assert.throws(() => closeOnMerge(root, item, merge), /unknown/u);
  assert.equal(fs.readFileSync(file, 'utf8'), before);
  const done = closeOnMerge(root, item, { pr: merge.pr, mergeSha: sha });
  assert.equal(done.stage, 'done');
  assert.equal(done.stages.merge.closedBy.mergeSha, sha);
});

test('idempotent closure skips writes while other mutations still write', (t) => {
  const root = fixture(t);
  const file = path.join(root, '.forge', item, 'state.json');
  const done = closeOnMerge(root, item, merge, verifiedMerge);
  const bytes = fs.readFileSync(file, 'utf8');
  const ino = fs.statSync(file).ino;
  assert.deepEqual(closeOnMerge(root, item, merge, verifiedMerge), done);
  assert.throws(() => closeOnMerge(root, item, merge, { verifyMerge: () => ({ merged: null }) }), /unknown/u);
  assert.equal(fs.readFileSync(file, 'utf8'), bytes);
  assert.equal(fs.statSync(file).ino, ino);
  const blocked = block(root, item, 'Still tracked after closure');
  assert.equal(blocked.blockers.at(-1).text, 'Still tracked after closure');
  assert.equal(blocked.history.at(-1).event, 'blocked');
  assert.deepEqual(readState(root, item), blocked);
  assert.notEqual(fs.readFileSync(file, 'utf8'), bytes);
});
