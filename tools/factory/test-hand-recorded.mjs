import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { advance, gate, handRecordedGates, init, listItems, readState, validateState } from './lib/state.mjs';
import { buildQueue, formatText } from './queue.mjs';

const cli = fileURLToPath(new URL('./factory.mjs', import.meta.url));
const repo = fileURLToPath(new URL('../..', import.meta.url));
const attested = ['goal-recorded', 'goldfish-review', 'owner-approved', 'spec-complete', 'plan-complete', 'merge-sentinel'];

function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'hand-recorded-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true, maxRetries: 5 }));
  fs.writeFileSync(path.join(root, 'proof.txt'), 'evidence\n');
  init(root, 'item', 'Fixture');
  return root;
}

function run(root, ...args) {
  const env = { ...process.env };
  delete env.FACTORY_EVIDENCE_ENFORCED_FROM;
  return spawnSync(process.execPath, [cli, '--root', root, ...args], { encoding: 'utf8', env, windowsHide: true });
}

test('attested-gate-needs-manual', (t) => {
  const root = fixture(t);
  const before = readState(root, 'item');
  for (const name of attested) {
    const result = run(root, 'gate', 'item', name, 'pass', '--evidence', 'proof.txt');
    assert.equal(result.status, 1, result.stderr);
    assert.match(result.stderr, /request an attestation.*factory\.mjs attest <request-id>.*--manual/iu);
    assert.deepEqual(readState(root, 'item'), before);
    assert.throws(() => gate(root, 'item', name, 'pass', { evidence: ['proof.txt'] }), /--manual/u);
  }
  const next = run(root, 'next', 'item');
  assert.equal(next.status, 0, next.stderr);
  assert.match(next.stdout, /request an attestation.*attest <request-id>/u);
  assert.doesNotMatch(next.stdout, /gate item goal-recorded pass/u);
  const observed = run(root, 'gate', 'item', 'fidelity-gate', 'pass', '--evidence', 'proof.txt');
  assert.equal(observed.status, 0, observed.stderr);
  assert.equal(readState(root, 'item').stages.discover.gates[0].manual, false);
});

test('manual-flag-stored', (t) => {
  const root = fixture(t);
  const result = run(root, 'gate', 'item', 'goal-recorded', 'pass', '--evidence', 'proof.txt', '--manual');
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /goal-recorded: pass \(hand-recorded\)/u);
  assert.equal(readState(root, 'item').stages.discover.gates[0].manual, true);
  assert.match(run(root, 'status', 'item').stdout, /goal-recorded \(hand-recorded\)/u);
  const summary = JSON.parse(run(root, 'status', '--json').stdout)[0];
  assert.equal(summary.stage, 'discover');
  assert.deepEqual(summary.handRecorded, [{ stage: 'discover', name: 'goal-recorded', result: 'pass' }]);
  advance(root, 'item');
  assert.equal(readState(root, 'item').stages.discover.gates[0].manual, true);
  assert.match(run(root, 'status', 'item').stdout, /goal-recorded \(hand-recorded\)/u);
  assert.equal(run(root, 'gate', 'item', 'fidelity-gate', 'fail', '--manual=false').status, 2);
});

test('invalidation-archives-manual-and-legacy-gates', (t) => {
  const root = fixture(t);
  const state = readState(root, 'item');
  const old = { name: 'goal-recorded', result: 'fail', evidence: [], rev: null, at: '2026-12-08T23:59:59.999Z', note: null };
  state.stages.discover.gates.push(old);
  fs.writeFileSync(path.join(root, '.forge', 'item', 'state.json'), JSON.stringify(state));
  gate(root, 'item', 'goal-recorded', 'pass', { evidence: ['proof.txt'], manual: true });
  gate(root, 'item', 'fidelity-gate', 'pass', { evidence: ['proof.txt'] });
  advance(root, 'item');
  gate(root, 'item', 'goldfish-review', 'pass', { evidence: ['proof.txt'], manual: true });
  const before = readState(root, 'item');
  assert.deepEqual(before.stages.discover.gates.map((entry) => entry.manual), [undefined, true, false]);
  const result = run(root, 'invalidate', 'item', '--from', 'discover', '--reason', 'Feedback');
  assert.equal(result.status, 0, result.stderr);
  const after = readState(root, 'item');
  const archive = JSON.parse(after.history.at(-1).detail);
  assert.equal(archive.reason, 'Feedback');
  for (const stage of ['discover', 'prototype']) {
    assert.deepEqual(archive.stages[stage], before.stages[stage].gates);
    assert.deepEqual(after.stages[stage].gates, []);
  }
  assert.equal(Object.hasOwn(archive.stages.discover[0], 'manual'), false);
  assert.equal(archive.stages.discover[1].manual, true);
  assert.equal(archive.stages.discover[2].manual, false);
  assert.equal(archive.stages.prototype[0].manual, true);
  gate(root, 'item', 'goal-recorded', 'pass', { evidence: ['proof.txt'], manual: true });
  assert.equal(run(root, 'invalidate', 'item', '--from', 'discover', '--reason', 'Again').status, 0);
  const repeated = readState(root, 'item');
  assert.deepEqual(JSON.parse(repeated.history.at(-3).detail), archive);
  assert.equal(JSON.parse(repeated.history.at(-1).detail).stages.discover[0].manual, true);
});

test('evidence-grandfathering-binds-manual-label', (t) => {
  const root = fixture(t);
  const state = init(root, 'bl1000-flaky-tests', 'Fixture', { stage: 'implement' });
  const old = {
    name: 'prepush', result: 'pass', evidence: ['prepush:dba47d5'], rev: 'dba47d5846b87ac1ee1d0c92fd5a0e7ca3b3e578',
    at: '2026-12-08T01:57:50.343Z', note: 'recorded by tools/ci/prepush.sh',
  };
  state.stages.implement.gates.push(old);
  const previous = process.env.FACTORY_EVIDENCE_ENFORCED_FROM;
  t.after(() => {
    if (previous === undefined) delete process.env.FACTORY_EVIDENCE_ENFORCED_FROM;
    else process.env.FACTORY_EVIDENCE_ENFORCED_FROM = previous;
  });
  process.env.FACTORY_EVIDENCE_ENFORCED_FROM = '2000-01-01';
  assert.equal(validateState(state, state.item, root), state);
  for (const manual of [false, true]) {
    old.manual = manual;
    assert.throws(() => validateState(state, state.item, root), /unresolved evidence/u);
  }
});

test('old-records-valid', (t) => {
  const root = fixture(t);
  const state = readState(root, 'item');
  const old = { name: 'goal-recorded', result: 'pass', evidence: ['proof.txt'], rev: null, at: '2026-12-08T23:59:59.999Z', note: null };
  state.stages.discover.gates.push(old);
  assert.equal(validateState(state, 'item', root), state);
  assert.deepEqual(handRecordedGates(state), []);
  fs.writeFileSync(path.join(root, '.forge', 'item', 'state.json'), JSON.stringify(state));
  gate(root, 'item', 'fidelity-gate', 'pass', { evidence: ['proof.txt'] });
  assert.deepEqual(readState(root, 'item').stages.discover.gates[0], old);
  assert.equal(Object.hasOwn(readState(root, 'item').stages.discover.gates[0], 'manual'), false);
  old.at = '2026-12-09T00:00:00.000Z';
  assert.throws(() => validateState(state, 'item', root), /manual must be a boolean/u);
  old.manual = false;
  assert.equal(validateState(state, 'item', root), state);
  for (const name of listItems(repo)) assert.doesNotThrow(() => readState(repo, name), name);
});

test('hand-recorded-schema-valid', (t) => {
  const root = fixture(t);
  gate(root, 'item', 'goal-recorded', 'pass', { evidence: ['proof.txt'], manual: true });
  const record = readState(root, 'item').stages.discover.gates[0];
  const schema = JSON.parse(fs.readFileSync(new URL('./work-item-state.schema.json', import.meta.url), 'utf8')).$defs.gate;
  assert.equal(schema.additionalProperties, false);
  assert.equal(schema.properties.manual.type, 'boolean');
  assert.equal(schema.properties.manual.default, false);
  assert.ok(Object.keys(record).every((key) => Object.hasOwn(schema.properties, key)));
  assert.ok(schema.required.every((key) => Object.hasOwn(record, key)));
  const oldPattern = new RegExp(schema.if.allOf[1].not.properties.at.pattern, 'u');
  assert.ok(oldPattern.test('2026-12-08T23:59:59Z'));
  assert.ok(!oldPattern.test('2026-12-09T00:00:00Z'));
  assert.deepEqual(schema.if.allOf[0].properties.name.enum, attested);
  assert.ok(schema.then.required.includes('manual'));
  for (const bad of [null, 'true', 1]) {
    record.manual = bad;
    assert.throws(() => validateState(readStateWithGate(root, record), 'item', root), /manual must be a boolean/u);
  }
});

function readStateWithGate(root, entry) {
  const state = readState(root, 'item');
  state.stages.discover.gates[0] = entry;
  return state;
}

test('manual-shown-in-queue', (t) => {
  const root = fixture(t);
  gate(root, 'item', 'goal-recorded', 'pass', { evidence: ['proof.txt'], manual: true });
  const state = readState(root, 'item');
  const queue = buildQueue({ items: [state] });
  assert.deepEqual(queue.workItems[0].handRecorded, [{ stage: 'discover', name: 'goal-recorded', result: 'pass' }]);
  assert.match(formatText(queue), /goal-recorded \(hand-recorded\)/u);
  const text = run(root, 'queue');
  assert.equal(text.status, 0, text.stderr);
  assert.match(text.stdout, /goal-recorded \(hand-recorded\)/u);
  const json = run(root, 'queue', '--json');
  assert.equal(json.status, 0, json.stderr);
  assert.deepEqual(JSON.parse(json.stdout).workItems[0].handRecorded, queue.workItems[0].handRecorded);
  gate(root, 'item', 'goal-recorded', 'fail', { evidence: ['proof.txt'], manual: true });
  assert.equal(buildQueue({ items: [readState(root, 'item')] }).workItems[0].handRecorded[0].result, 'fail');
  gate(root, 'item', 'fidelity-gate', 'pass', { evidence: ['proof.txt'], manual: true });
  gate(root, 'item', 'fidelity-gate', 'pass', { evidence: ['proof.txt'] });
  assert.deepEqual(handRecordedGates(readState(root, 'item')).map(({ name }) => name), ['goal-recorded']);
});
