import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { readState, STATE_KEYS, validateState } from './lib/state.mjs';
import { LEDGER_KEYS, reportLedger, validateEntry } from './lib/ledger.mjs';

const cli = fileURLToPath(new URL('./factory.mjs', import.meta.url));
const root = fs.mkdtempSync(path.join(os.tmpdir(), 'test-factory-'));
const forge = path.join(root, '.forge');
const statePath = path.join(forge, 'alpha', 'state.json');
const ledgerPath = path.join(root, 'docs', 'factory', 'ledger.jsonl');

function run(args, code = 0, expected, options = {}) {
  const result = spawnSync(process.execPath, [cli, '--root', root, ...args], { encoding: 'utf8', ...options });
  if (result.error) throw result.error;
  assert.equal(result.status, code, `${args.join(' ')}\n${result.stdout}${result.stderr}`);
  if (expected) assert.match(code ? result.stderr : result.stdout, expected);
  return result.stdout;
}

const gate = (name, result = 'pass', ...refs) =>
  run(['gate', 'alpha', name, result, ...refs.flatMap((ref) => ['--evidence', ref]),
    ...(['goal-recorded', 'spec-complete', 'plan-complete', 'merge-sentinel'].includes(name) ? ['--manual'] : [])]);
const gate_for = (item, name, ref) => run(['gate', item, name, 'pass', '--evidence', ref]);
const advance = (code, expected) => run(['advance', 'alpha'], code, expected);

try {
  fs.mkdirSync(forge);
  run(['init', 'alpha', '--title', 'Work item']);
  run(['init', 'alpha', '--title', 'Duplicate'], 1, /already exists/);
  run(['init', '../outside', '--title', 'Invalid'], 2, /Invalid item/);
  assert.equal(readState(root, 'alpha').stage, 'discover');
  advance(1, /unmet gates: goal-recorded/);
  for (const result of ['skipped', 'uncertain', 'fail', 'error', 'pass']) {
    gate('goal-recorded', result, '');
    advance(1, /goal-recorded/);
  }
  gate('goal-recorded', 'pass', 'docs/goal.md');
  gate('goal-recorded', 'fail', 'docs/new-feedback.md');
  advance(1, /goal-recorded/);
  gate('goal-recorded', 'pass', '', 'docs/revised-goal.md');
  gate('extra-gate', 'error');
  assert.equal(readState(root, 'alpha').stages.discover.gates.length, 9);

  run(['skip', 'alpha', 'missing', '--reason', 'Typo'], 2, /Unknown stage/);
  run(['skip', 'alpha', 'spec', '--reason', 'Bypass'], 1, /required/);
  run(['invalidate', 'alpha', '--from', 'spec', '--reason', 'Future stage'], 1, /unfinished earlier stages/);
  run(['block', 'alpha', 'Waiting for feedback'], 0, /B1/);
  advance(1, /open blockers: B1/);
  run(['unblock', 'alpha', 'B1']);
  run(['unblock', 'alpha', 'B1'], 1, /No open blocker/);
  run(['skip', 'alpha', 'prototype'], 2, /reason is required/);
  run(['skip', 'alpha', 'prototype', '--reason', 'No UI work']);
  advance(0, /alpha clarify/);
  for (const [stage, gates] of [
    ['clarify', ['decisions-recorded']], ['spec', ['spec-complete']], ['plan', ['plan-complete']],
    ['implement', ['packets-verified', 'prepush']], ['review', ['merge-sentinel']], ['merge', ['ci-green']],
  ]) {
    assert.equal(readState(root, 'alpha').stage, stage);
    for (const name of gates) gate(name, 'pass', 'artifact');
    advance();
  }
  const done = readState(root, 'alpha');
  assert.equal(done.stage, 'done');
  assert.equal(done.stages.prototype.status, 'not-needed');
  run(['gate', 'alpha', 'ci-green', 'pass'], 1, /No current stage/);
  run(['skip', 'alpha', 'clarify', '--reason', 'Already passed'], 1, /already passed/);
  run(['handoff', 'alpha', '--summary', 'Accepted', '--next', 'Wait for feedback']);
  assert.equal(readState(root, 'alpha').handoff.next, 'Wait for feedback');

  run(['invalidate', 'alpha', '--from', 'spec', '--reason', 'Feedback']);
  const invalidated = readState(root, 'alpha');
  assert.equal(invalidated.stage, 'spec');
  assert.deepEqual(invalidated.history.slice(0, done.history.length), done.history);
  assert.equal(invalidated.history.at(-1).event, 'invalidated');
  const archive = JSON.parse(invalidated.history.at(-1).detail);
  assert.equal(archive.reason, 'Feedback');
  assert.deepEqual(Object.keys(archive.stages), ['spec', 'plan', 'implement', 'review', 'merge']);
  for (const [stage, gates] of Object.entries(archive.stages)) {
    assert.deepEqual(gates, done.stages[stage].gates);
    assert.deepEqual(invalidated.stages[stage].gates, []);
    assert.equal(invalidated.stages[stage].status, stage === 'spec' ? 'active' : 'invalidated');
  }
  advance(1, /spec-complete/);
  run(['init', 'beta', '--title', 'Other item'], 0);
  const status = run(['status']);
  assert.match(status, /^alpha spec .*unmet gates 1 .*open blockers 0\r?\nbeta discover /);
  run(['validate'], 0, /Validated 2/);
  const stored = fs.readFileSync(statePath, 'utf8');
  assert.equal(stored, JSON.stringify(invalidated, null, 2) + '\n');
  const corrupt = structuredClone(invalidated);
  corrupt.stages.discover.gates.pop();
  corrupt.stages.discover.gates.pop();
  assert.throws(() => validateState(corrupt), /passed with unmet gates/);
  fs.writeFileSync(statePath, JSON.stringify(corrupt));
  run(['status', 'alpha'], 2, /passed with unmet gates/);
  fs.writeFileSync(statePath, '{');
  run(['validate'], 2, /Invalid JSON/);
  fs.writeFileSync(statePath, stored);
  const discovered = spawnSync(process.execPath, [cli, 'status'], {
    cwd: path.join(forge, 'alpha'), env: { ...process.env, FACTORY_ROOT: root }, encoding: 'utf8',
  });
  assert.equal(discovered.status, 0, discovered.stderr);
  assert.equal(discovered.stdout, status);
  const env = { ...process.env };
  delete env.FACTORY_ROOT;
  const walked = spawnSync(process.execPath, [cli, 'status'], { cwd: forge, env, encoding: 'utf8' });
  assert.equal(walked.status, 0, walked.stderr);
  assert.equal(walked.stdout, status);

  // start, link, next
  const bin = 'node tools/factory/factory.mjs';
  const started = run(['start', 'gamma', '--title', 'Gamma', '--pr', '7', '--branch', 'feat/g', '--bl', 'OPS-P4,BL-123,BL-123']);
  assert.match(started, /^started gamma at discover\r?\ngamma discover \| required gates: goal-recorded\r?\n/);
  assert.deepEqual(readState(root, 'gamma').links,
    { pr: 7, branch: 'feat/g', thread: null, backlog: ['BL-123', 'OPS-P4'] });
  run(['start', 'gamma', '--title', 'Again'], 1, /already exists/);
  run(['start', 'delta', '--title', 'D', '--bl', 'bl-1'], 2, /Invalid --bl/);
  run(['start', 'delta', '--title', 'D', '--bl', 'BL-1,'], 2, /Invalid --bl/);
  for (const pr of ['0', '-1', '1.5', 'x']) run(['start', 'delta', '--title', 'D', '--pr', pr], 2, /Invalid --pr/);
  assert.equal(fs.existsSync(path.join(forge, 'delta')), false);
  const light = run(['start', 'light', '--title', 'Light', '--stage', 'implement', '--thread', 't-1']);
  assert.match(light, /^started light at implement\r?\nlight implement \| required gates: packets-verified, prepush\r?\n/);
  assert.match(light, new RegExp(`packets-verified: ${bin} gate light packets-verified pass --evidence <path>`));
  assert.match(light, new RegExp(`then: ${bin} advance light\\s*$`));
  const lightState = readState(root, 'light');
  assert.deepEqual(Object.values(lightState.stages).map((entry) => entry.status),
    ['skipped', 'not-needed', 'not-needed', 'skipped', 'skipped', 'active', 'pending', 'pending']);
  assert.equal(lightState.history.filter((e) => e.event === 'skipped' && /started at implement \(light work item\)/.test(e.detail)).length, 5);
  assert.match(run(['status', 'light']), /Skipped stages \(not passed\): discover, spec, plan/);
  run(['start', 'bad-stage', '--title', 'X', '--stage', 'review'], 2, /Unsupported --stage/);

  run(['link', 'gamma'], 2, /at least one/);
  run(['link', 'gamma', '--pr', '9', '--thread', 'th', '--bl', 'BL-5,BL-123'], 0, /linked/);
  assert.deepEqual(readState(root, 'gamma').links,
    { pr: 9, branch: 'feat/g', thread: 'th', backlog: ['BL-123', 'BL-5', 'OPS-P4'] });
  assert.equal(readState(root, 'gamma').history.at(-1).event, 'linked');
  run(['link', 'beta', '--bl', 'REACH-2']);
  assert.deepEqual(readState(root, 'beta').links, { pr: null, branch: null, thread: null, backlog: ['REACH-2'] });
  run(['link', 'gamma', '--bl', 'nope'], 2, /Invalid --bl/);
  run(['link', 'missing', '--pr', '1'], 2, /not found/);
  assert.equal(JSON.parse(fs.readFileSync(path.join(forge, 'alpha', 'state.json'), 'utf8')).links, undefined);

  const nextOut = run(['next', 'light']);
  assert.match(nextOut, /packets-verified: .*prepush: /s);
  gate_for('light', 'prepush', 'proof.txt');
  const nextAfter = run(['next', 'light']);
  assert.doesNotMatch(nextAfter, /prepush pass/);
  assert.match(nextAfter, /packets-verified pass --evidence <path>/);
  const nextJson = JSON.parse(run(['next', 'light', '--json']));
  assert.deepEqual(nextJson.gates.map((g) => g.gate), ['packets-verified']);
  assert.equal(nextJson.then, `${bin} advance light`);
  gate_for('light', 'packets-verified', 'proof.txt');
  assert.match(run(['next', 'light']), /all required gates passed/);
  run(['next', 'nope'], 2, /not found|ENOENT/);

  // old state without links validates
  const legacy = JSON.parse(fs.readFileSync(statePath, 'utf8'));
  assert.equal(Object.hasOwn(legacy, 'links'), false);
  validateState(legacy);
  assert.throws(() => validateState({ ...legacy, links: { pr: 0, branch: null, thread: null, backlog: [] } }), /pr/);
  assert.throws(() => validateState({ ...legacy, links: { pr: null, branch: null, thread: null, backlog: ['B', 'A-1'] } }), /backlog/);
  assert.throws(() => validateState({ ...legacy, links: { pr: null, branch: null, thread: null, backlog: ['A-2', 'A-1'] } }), /sorted/);
  assert.match(fs.readFileSync(new URL('work-item-state.schema.json', import.meta.url), 'utf8'), /"links"/);
  run(['validate'], 0, /Validated 4/);

  for (const [file, keys] of [
    ['work-item-state.schema.json', STATE_KEYS], ['ledger-entry.schema.json', LEDGER_KEYS],
  ]) {
    const schema = JSON.parse(fs.readFileSync(new URL(file, import.meta.url), 'utf8'));
    assert.equal(schema.$schema, 'https://json-schema.org/draft/2020-12/schema');
    assert.deepEqual(schema.required, keys);
  }

  const add = (entry, code, expected) => run(['ledger', 'add', '--json', JSON.stringify(entry)], code, expected);
  const unknown = {
    id: 'job-1', at: '2026-01-01T00:00:00Z', item: null, task: 'Inspect a packet', taskType: 'review',
    harness: 'codex', lane: null, model: null, effort: null, outcome: 'accepted', firstPassAccepted: null,
    scopeViolations: null, retries: null, elapsedSeconds: null, tokensIn: null, tokensOut: null, tokensCached: null, tokensTotal: null,
    costUsd: null, costBasis: null, claudeVerifyMinutes: null, claudeVerifyTokens: null, notes: null,
  };
  run(['ledger', 'report'], 0, /^no entries/);
  assert.throws(() => validateEntry({ ...unknown, tokensIn: NaN }), /tokensIn/);
  for (const bad of [-1, 1.5, '3', NaN]) assert.throws(() => validateEntry({ ...unknown, tokensTotal: bad }), /tokensTotal/);
  assert.throws(() => validateEntry({ ...unknown, elapsedSeconds: Infinity }), /elapsedSeconds/);
  const { notes, ...missing } = unknown;
  add(missing, 2, /missing key: notes/);
  add({ ...unknown, surprise: notes }, 2, /unknown key: surprise/);
  add({ ...unknown, retries: -1 }, 2, /retries/);
  add({ ...unknown, costUsd: 1 }, 2, /costBasis/);
  add({ ...unknown, costBasis: 'reported' }, 2, /costUsd/);
  add(unknown, 0, /^job-1/);
  add(unknown, 2, /Duplicate id.*line 2/);
  const measured = {
    ...unknown, id: 'job-2', firstPassAccepted: true, scopeViolations: 0, retries: 1,
    elapsedSeconds: 120, tokensIn: 10, tokensOut: 5, tokensCached: 2,
    costUsd: 0.5, costBasis: 'reported', claudeVerifyMinutes: 1, claudeVerifyTokens: 3,
  };
  const input = path.join(root, 'entry.json');
  fs.writeFileSync(input, JSON.stringify(measured));
  run(['ledger', 'add', '--file', input], 0, /^job-2/);
  run(['ledger', 'validate'], 0, /Validated 2/);
  const report = run(['ledger', 'report'], 0, /unobservable \(1 of 2 rows have cost\)/);
  assert.match(report, /mean tokens per accepted task: 18 \(1 of 2 accepted rows usable\)/);
  assert.match(report, /mean minutes per accepted task: 3 \(1 of 2 accepted rows usable\)/);
  const [group] = JSON.parse(run(['ledger', 'report', '--json']));
  assert.equal(group.firstPassRate, 1);
  assert.equal(group.firstPassObserved, 1);
  assert.deepEqual(group.retries, { sum: 1, observed: 1 });
  assert.deepEqual(group.scopeViolations, { sum: 0, observed: 1 });
  assert.equal(group.unobservable.elapsedSeconds, 1);
  assert.deepEqual(group.perAcceptedTask.costUsd, { mean: null, usable: 1, accepted: 2 });
  assert.equal(reportLedger([unknown])[0].perAcceptedTask.tokens.mean, null);
  assert.equal(reportLedger([measured])[0].perAcceptedTask.costUsd.mean, 0.5);
  const tokenMean = (row) => reportLedger([{ ...unknown, claudeVerifyTokens: 3, ...row }])[0].perAcceptedTask.tokens;
  assert.deepEqual(tokenMean({ tokensTotal: 100 }), { mean: 103, usable: 1, accepted: 1 });
  assert.deepEqual(tokenMean({ tokensIn: 10, tokensOut: 5 }), { mean: 18, usable: 1, accepted: 1 });
  assert.deepEqual(tokenMean({ tokensTotal: 100, tokensIn: 10, tokensOut: 5 }), { mean: 103, usable: 1, accepted: 1 });
  assert.deepEqual(tokenMean({}), { mean: null, usable: 0, accepted: 1 });
  assert.deepEqual(tokenMean({ tokensTotal: 100, claudeVerifyTokens: null }), { mean: null, usable: 0, accepted: 1 });
  assert.equal(reportLedger([{ ...unknown, tokensTotal: 7 }])[0].unobservable.tokensTotal, 0);
  assert.equal(reportLedger([unknown])[0].unobservable.tokensTotal, 1);
  add({ ...unknown, id: 'job-neg', tokensTotal: -1 }, 2, /tokensTotal/);
  add({ ...unknown, id: 'job-frac', tokensTotal: 1.5 }, 2, /tokensTotal/);

  fs.appendFileSync(ledgerPath, JSON.stringify(unknown) + '\n{\n');
  const invalidLedger = spawnSync(process.execPath, [cli, 'ledger', 'validate', '--root', root], { encoding: 'utf8' });
  assert.equal(invalidLedger.status, 2);
  assert.match(invalidLedger.stderr, /Line 3: Duplicate id.*line 1/);
  assert.match(invalidLedger.stderr, /Line 4: Invalid JSON/);
} finally {
  fs.rmSync(root, { recursive: true, force: true });
}

console.log('test-factory ok');
