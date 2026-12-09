import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { action, actionKey } from './actions.mjs';
import { plan } from './planner.mjs';
import { compactShadowLog, formatShadowReport, realityFromFacts, recordPass, reportShadow, shadowDir } from './shadow.mjs';

const head = 'a'.repeat(40);
const otherHead = 'b'.repeat(40);
const key = actionKey('example', 'advance', 'implement');
const move = action({ key, kind: 'auto', item: 'example', why: 'All gates passed', since: '2026-12-09T12:00:00.000Z',
  command: { type: 'advance', from: 'implement', head }, guard: { level: 1, head }, evidence: [] });
const wait = action({ key: actionKey('example', 'prepush', 'unknown'), kind: 'wait', item: 'example', why: 'unknown',
  since: '2026-12-09T12:00:00.000Z', command: { type: 'recheck' }, guard: {}, evidence: [] });
const at = (day, hour = 12) => `2026-12-${String(day).padStart(2, '0')}T${String(hour).padStart(2, '0')}:00:00.000Z`;

function fixture(t) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-shadow-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  return directory;
}

function facts(timestamp, states = ['success', 'success']) {
  const item = { item: 'example', stage: 'implement', links: { pr: 42, branch: 'example' }, blockers: [] };
  const pr = { number: 42, state: 'open', head: { sha: head, ref: 'example' } };
  return { generatedAt: timestamp,
    git: { snapshots: [{ ref: 'origin/develop', items: { example: { value: item } } },
      { ref: head, items: { example: { value: item } } }], links: [], divergences: [] },
    github: { value: { pulls: [pr], heads: { [head]: { statuses: [
      { context: 'factory/packets-verified', state: states[0], target_url: 'https://example.test/packets' },
      { context: 'factory/prepush', state: states[1], target_url: 'https://example.test/prepush' },
    ] } }, truncated: { pulls: false, heads: { [head]: { statuses: false } } } } } };
}

function outcome(result, timestamp, extra = {}) {
  return { at: timestamp, key, result, item: 'example', from: 'implement', head,
    evidence: 'https://example.test/history', ...extra };
}

function report(directory, reality, extra = {}) {
  return reportShadow({ directory, from: at(9, 0), to: at(10, 0), asOf: at(11, 0),
    realityCompleteThrough: at(11, 0), reality, ...extra });
}

test('false-advance-counted', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [move], facts: facts(at(9), ['failure', 'success']), scheduled: true }, { directory });
  const result = report(directory, [outcome('wrong', at(9, 13), { reason: 'derivation-error' })]);
  assert.equal(result.falseAdvances, 1);
  assert.equal(result.wrongPlans, 1);
  assert.equal(result.correctPlans, 0);
  assert.equal(result.scheduledPasses, 1);
  assert.equal(result.rows[0].comparisons[0].evidence, 'https://example.test/history');
});

test('missed-obvious-move-counted', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [wait], facts: facts(at(9)) }, { directory });
  const done = outcome('done', at(9, 13), { actor: 'human' });
  const result = report(directory, [done]);
  assert.equal(result.missedObviousMoves, 1);
  assert.equal(result.pendingPlans, 1);
  assert.equal(result.rows[0].comparisons[1].result, 'missed-obvious-move');
  assert.equal(report(directory, [{ ...done, actor: 'factory' }]).missedObviousMoves, 0);
  assert.equal(report(directory, [{ ...done, head: otherHead }]).missedObviousMoves, 0);
  assert.equal(report(directory, [{ ...done, at: at(9, 11) }]).missedObviousMoves, 0);
});

test('correct-plan-counted', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [move], facts: facts(at(9)) }, { directory });
  const result = report(directory, [outcome('done', at(9, 13), { actor: 'human' })]);
  assert.equal(result.correctPlans, 1);
  assert.equal(result.falseAdvances, 0);
  assert.equal(result.missedObviousMoves, 0);
  assert.equal(result.rows[0].complete, true);
  assert.deepEqual(JSON.parse(compactShadowLog(result).trim()),
    { timestamp: at(9), scheduled: false, falseAdvances: 0 });
  assert.equal(report(directory, [outcome('done', at(9, 13), { head: otherHead })]).pendingPlans, 1);
  assert.equal(report(directory, [outcome('done', at(9, 13))], { realityCompleteThrough: at(10, 0) }).complete, false);
});

test('owner-invalidation-not-false-advance', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [move], facts: facts(at(9)) }, { directory });
  const result = report(directory, [outcome('owner-invalidation', at(9, 13))]);
  assert.equal(result.ownerInvalidations, 1);
  assert.equal(result.falseAdvances, 0);
  assert.equal(result.wrongPlans, 0);
  assert.equal(result.correctPlans, 0);
  const independentlyWrong = report(directory, [
    outcome('owner-invalidation', at(9, 13)),
    outcome('wrong', at(9, 14), { reason: 'derivation-error', passTimestamp: at(9) }),
  ]);
  assert.equal(independentlyWrong.falseAdvances, 1);
  assert.equal(independentlyWrong.ownerInvalidations, 0);
});

test('week-report-totals', (t) => {
  const directory = fixture(t);
  const realities = [];
  for (let day = 9; day <= 15; day++) {
    const plan = day === 11 ? [wait] : [move];
    recordPass({ plan, facts: facts(at(day), day === 9 ? ['failure', 'success'] : undefined),
      scheduled: day !== 15 }, { directory });
    if (day === 9) realities.push(outcome('wrong', at(day, 13), { reason: 'derivation-error' }));
    else if (day === 10 || day === 11) realities.push(outcome('done', at(day, 13), { actor: 'human' }));
    else if (day === 12) realities.push(outcome('owner-invalidation', at(day, 13)));
    else if (day === 13) realities.push(outcome('wrong', at(day, 13), { reason: 'wrong-plan' }));
  }
  const result = reportShadow({ directory, from: at(9, 0), to: at(16, 0), asOf: at(16, 0),
    realityCompleteThrough: at(16, 0), reality: realities });
  assert.equal(result.passes, 7);
  assert.equal(result.scheduledPasses, 6);
  assert.equal(result.falseAdvances, 1);
  assert.equal(result.wrongPlans, 2);
  assert.equal(result.correctPlans, 1);
  assert.equal(result.missedObviousMoves, 1);
  assert.equal(result.ownerInvalidations, 1);
  assert.equal(result.pendingPlans, 3);
  assert.equal(result.incompletePasses, 3);
  assert.match(formatShadowReport(result), /^False advances: 1$/mu);
  assert.match(formatShadowReport(result), /^Incomplete passes: 3$/mu);
  assert.equal(result.rows.length, 7);
});

test('unknown-observations-never-prove-a-move', (t) => {
  const directory = fixture(t);
  const snapshot = facts(at(9));
  snapshot.github.value.truncated.heads[head].statuses = true;
  recordPass({ plan: [], facts: snapshot }, { directory });
  const result = report(directory, [outcome('done', at(9, 13), { actor: 'human' })]);
  assert.equal(result.missedObviousMoves, 0);
  assert.equal(result.incompletePasses, 1);
  assert.equal(result.rows[0].complete, false);
  const incompleteHistory = report(directory, [], { realityCompleteThrough: null });
  assert.equal(incompleteHistory.incompletePasses, 1);
  assert.throws(() => compactShadowLog(incompleteHistory), /incomplete/u);
});

test('appends-and-refuses-incomplete-or-invalid-history', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [move], facts: facts(at(9)), scheduled: true }, { directory });
  recordPass({ plan: [], facts: facts(at(9, 14)), scheduled: false }, { directory });
  const file = path.join(directory, '2026-12-09.jsonl');
  const lines = fs.readFileSync(file, 'utf8').trim().split('\n').map(JSON.parse);
  assert.equal(lines.length, 2);
  assert.deepEqual(lines[0].plan, [move]);
  assert.equal(lines[1].scheduled, false);
  assert.throws(() => recordPass({ plan: [move, move], facts: facts(at(9, 15)) }, { directory }), /invalid shadow pass/u);
  assert.throws(() => report(directory, [outcome('wrong', at(9, 15), { reason: 'derivation-error', evidence: '' })]), /invalid shadow reality/u);
  fs.appendFileSync(file, '{');
  assert.throws(() => report(directory, []), /incomplete shadow record/u);
  assert.throws(() => shadowDir({ LOCALAPPDATA: 'relative' }), /absolute/u);
});

test('missing-reality-and-unmatched-head-stay-pending', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [move], facts: facts(at(9)) }, { directory });
  const noHistory = report(directory, [], { realityCompleteThrough: null });
  assert.equal(noHistory.pendingPlans, 1);
  assert.equal(noHistory.incompletePasses, 1);
  assert.equal(noHistory.correctPlans, 0);
  assert.equal(report(directory, [outcome('wrong', at(9, 13), { reason: 'derivation-error', head: otherHead })]).falseAdvances, 0);
  assert.equal(report(directory, [outcome('done', at(11, 1))]).pendingPlans, 1);
  const failed = fixture(t);
  recordPass({ plan: [move], facts: facts(at(9), ['failure', 'success']) }, { directory: failed });
  assert.equal(report(failed, [outcome('done', at(9, 13), { actor: 'human' })]).pendingPlans, 1);
});

test('planner-and-observer-history-feed-the-report', (t) => {
  const directory = fixture(t);
  const snapshot = facts(at(9));
  const item = snapshot.git.snapshots[0].items.example.value;
  item.stages = { implement: { updatedAt: at(9) } };
  const github = snapshot.github.value;
  github.heads[head].checkRuns = [{ name: 'fast-build', status: 'completed', conclusion: 'success',
    html_url: 'https://example.test/ci' }];
  github.heads[head].requiredChecks = [{ name: 'fast-build' }];
  github.truncated.heads[head].checkRuns = false;
  snapshot.items = { example: { packets: { state: 'pass', rev: head, evidence: 'https://example.test/packets' } } };
  const actual = plan(snapshot, undefined, [], [], undefined, { wiring: true }).filter((entry) => entry.command?.type === 'advance');
  assert.equal(actual.length, 1);
  recordPass({ plan: actual, facts: snapshot, scheduled: true }, { directory });

  const advancedAt = at(9, 13);
  const later = structuredClone(snapshot);
  for (const view of later.git.snapshots) {
    const entry = view.items.example;
    entry.source = `${view.ref}:.forge/example/state.json`;
    entry.value.stage = 'review';
    entry.value.history = [{ at: advancedAt, event: 'advanced', stage: 'implement', detail: 'Advanced to review' }];
    entry.value.stages.implement = { status: 'passed', updatedAt: advancedAt, gates: [
      { name: 'packets-verified', result: 'pass', rev: head, evidence: ['packets.json'] },
      { name: 'prepush', result: 'pass', rev: head, evidence: ['prepush.json'] },
    ] };
  }
  const found = realityFromFacts(later);
  assert.equal(found.complete, false);
  assert.equal(found.events.length, 1);
  assert.equal(found.events[0].actor, 'unknown');
  assert.equal(report(directory, found.events).correctPlans, 1);
  const missing = fixture(t);
  recordPass({ plan: [], facts: snapshot }, { directory: missing });
  const unattributed = report(missing, found.events);
  assert.equal(unattributed.missedObviousMoves, 0);
  assert.equal(unattributed.incompletePasses, 1);
  later.git.snapshots.forEach((view) => { view.items.example.value.stages.implement.gates[1].rev = otherHead; });
  assert.equal(realityFromFacts(later).events.length, 0);
});
