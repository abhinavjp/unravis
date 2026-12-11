import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash } from 'node:crypto';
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
  const result = report(directory, [outcome('done', at(9, 13), { actor: 'human' })], { cadence: 24 * 60 * 60 * 1000 });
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
  assert.deepEqual(lines[0].plan, [{ id: move.id, key: move.key, kind: move.kind, item: move.item,
    command: { type: 'advance', from: 'implement', head } }]);
  assert.equal(lines[1].scheduled, false);
  assert.throws(() => recordPass({ plan: [move, move], facts: facts(at(9, 15)) }, { directory }), /invalid shadow pass/u);
  assert.throws(() => report(directory, [outcome('wrong', at(9, 15), { reason: 'derivation-error', evidence: '' })]), /invalid shadow reality/u);
  fs.appendFileSync(file, '{');
  const damaged = report(directory, []);
  assert.equal(damaged.malformedLines.count, 1);
  assert.deepEqual(damaged.malformedLines.lines, [{ file, line: 3 }]);
  assert.equal(damaged.complete, false);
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
  const unknown = report(directory, found.events);
  assert.equal(unknown.correctPlans, 0);
  assert.equal(unknown.unknownMatches, 1);
  assert.equal(unknown.pendingPlans, 1);
  assert.equal(unknown.rows[0].complete, false);
  const missing = fixture(t);
  recordPass({ plan: [], facts: snapshot }, { directory: missing });
  const unattributed = report(missing, found.events);
  assert.equal(unattributed.missedObviousMoves, 0);
  assert.equal(unattributed.incompletePasses, 1);
  later.git.snapshots.forEach((view) => { view.items.example.value.stages.implement.gates[1].rev = otherHead; });
  assert.equal(realityFromFacts(later).events.length, 0);
});

test('partial lines are separated and reported without losing later passes', (t) => {
  const directory = fixture(t);
  const file = path.join(directory, '2026-12-09.jsonl');
  recordPass({ plan: [], facts: facts(at(9)) }, { directory });
  fs.appendFileSync(file, '{"version":');
  recordPass({ plan: [], facts: facts(at(9, 14)) }, { directory });
  const lines = fs.readFileSync(file, 'utf8').split('\n');
  assert.equal(lines.length, 4);
  assert.equal(lines[1], '{"version":');
  assert.equal(JSON.parse(lines[2]).timestamp, at(9, 14));
  const result = report(directory, []);
  assert.equal(result.passes, 2);
  assert.deepEqual(result.malformedLines, { count: 1, lines: [{ file, line: 2 }] });
  assert.equal(result.complete, false);
  assert.throws(() => compactShadowLog(result), /incomplete/u);
});

test('malformed records are counted and the list is capped', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [], facts: facts(at(9)) }, { directory });
  fs.appendFileSync(path.join(directory, '2026-12-09.jsonl'), `${'{\n'.repeat(22)}partial`);
  const result = report(directory, []);
  assert.equal(result.passes, 1);
  assert.equal(result.malformedLines.count, 23);
  assert.equal(result.malformedLines.lines.length, 20);
  assert.equal(result.malformedLines.lines[0].line, 2);
  assert.equal(result.malformedLines.lines[19].line, 21);
  assert.equal(result.complete, false);
});

test('oversized partial lines are reported instead of throwing', (t) => {
  const directory = fixture(t);
  const file = path.join(directory, '2026-12-09.jsonl');
  fs.writeFileSync(file, '');
  fs.truncateSync(file, 32 * 1024 * 1024 + 1);
  const result = report(directory, []);
  assert.equal(result.malformedLines.count, 1);
  assert.deepEqual(result.malformedLines.lines, [{ file, line: 1 }]);
  assert.equal(result.complete, false);
  assert.deepEqual(recordPass({ plan: [], facts: facts(at(9)) }, { directory }),
    { recorded: false, reason: 'day-cap' });
});

test('invalid chain metadata makes a record malformed and excludes its metrics', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [move], facts: facts(at(9)) }, { directory });
  const file = path.join(directory, '2026-12-09.jsonl');
  const row = JSON.parse(fs.readFileSync(file, 'utf8'));
  row.seq = '1';
  fs.writeFileSync(file, `${JSON.stringify(row)}\n`);
  const result = report(directory, [outcome('done', at(9, 13), { actor: 'human' })]);
  assert.equal(result.malformedLines.count, 1);
  assert.equal(result.passes, 0);
  assert.equal(result.correctPlans, 0);
  assert.ok(result.chainBreaks.length);
  assert.equal(result.complete, false);
});

test('daily chains link exact line bytes and detect edits and deletions', (t) => {
  const directory = fixture(t);
  for (const time of [at(9), at(9, 13), at(9, 14), at(10)]) {
    recordPass({ plan: [], facts: facts(time) }, { directory });
  }
  const first = path.join(directory, '2026-12-09.jsonl');
  const second = path.join(directory, '2026-12-10.jsonl');
  const original = fs.readFileSync(first, 'utf8');
  const lines = original.match(/[^\n]*\n/gu);
  const hash = (line) => createHash('sha256').update(line).digest('hex');
  assert.equal(JSON.parse(lines[0]).seq, 1);
  assert.equal(JSON.parse(lines[0]).prev, '0'.repeat(64));
  assert.equal(JSON.parse(lines[1]).seq, 2);
  assert.equal(JSON.parse(lines[1]).prev, hash(lines[0]));
  assert.equal(JSON.parse(fs.readFileSync(second, 'utf8')).prev, hash(lines[2]));
  const options = { from: at(9, 0), to: at(11, 0), asOf: at(11, 0), realityCompleteThrough: at(11, 0),
    cadence: 48 * 60 * 60 * 1000 };
  assert.equal(report(directory, [], options).complete, true);
  for (const altered of [
    original.replace('"scheduled":false', '"scheduled":true'),
    lines.slice(1).join(''),
    [lines[0], lines[2]].join(''),
    lines.slice(0, 2).join(''),
  ]) {
    fs.writeFileSync(first, altered);
    const result = report(directory, [], options);
    assert.ok(result.chainBreaks.length > 0);
    assert.equal(result.complete, false);
  }
  // Appending must not overwrite the checkpoint and hide a deleted final line.
  fs.writeFileSync(first, lines.slice(0, 2).join(''));
  recordPass({ plan: [], facts: facts(at(9, 15)) }, { directory });
  assert.ok(report(directory, [], options).chainBreaks.length > 0);
  fs.writeFileSync(first, original);
  fs.writeFileSync(second, fs.readFileSync(second, 'utf8').replace(/"prev":"[a-f0-9]{64}"/u, `"prev":"${'0'.repeat(64)}"`));
  assert.ok(report(directory, [], options).chainBreaks.some((entry) => entry.day === '2026-12-10' && entry.seq === 1));
});

test('missing days and deleted day files make a report incomplete', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [], facts: facts(at(9)) }, { directory });
  recordPass({ plan: [], facts: facts(at(11)) }, { directory });
  const options = { from: at(9, 0), to: at(12, 0), asOf: at(12, 0), realityCompleteThrough: at(12, 0), cadence: 3 * 86400000 };
  const result = report(directory, [], options);
  assert.deepEqual(result.gapDays, ['2026-12-10']);
  assert.equal(result.complete, false);
  fs.unlinkSync(path.join(directory, '2026-12-11.jsonl'));
  assert.deepEqual(report(directory, [], options).gapDays, ['2026-12-10', '2026-12-11']);
});

test('cadence coverage counts occupied slots and reports bounded timestamp gaps', (t) => {
  const directory = fixture(t);
  const timestamp = (minutes) => new Date(Date.parse(at(9, 0)) + minutes * 60000).toISOString();
  for (const minutes of [0, 10, 20, 50, 60, 70, 80, 90]) {
    recordPass({ plan: [], facts: facts(timestamp(minutes)) }, { directory });
  }
  const options = { from: timestamp(0), to: timestamp(100), asOf: timestamp(100),
    realityCompleteThrough: timestamp(100) };
  const result = report(directory, [], options);
  assert.equal(result.expectedPasses, 10);
  assert.equal(result.missedPasses.count, 2);
  assert.deepEqual(result.missedPasses.gaps, [{ from: timestamp(20), to: timestamp(50) }]);
  assert.equal(result.complete, false);
  assert.equal(report(directory, [], { ...options, minCoverage: 0.8 }).complete, true);
  recordPass({ plan: [], facts: facts(timestamp(91)) }, { directory });
  assert.equal(report(directory, [], options).missedPasses.count, 2);
  assert.equal(report(directory, [], options).complete, false);
});

test('gap-free irregular log is steady but not complete; a gap breaks steady', (t) => {
  const timestamp = (minutes) => new Date(Date.parse(at(9, 0)) + minutes * 60000).toISOString();
  const options = { from: timestamp(0), to: timestamp(160), asOf: timestamp(160), realityCompleteThrough: timestamp(160) };
  const free = fixture(t);
  for (let minutes = 0; minutes <= 150; minutes += 15) recordPass({ plan: [], facts: facts(timestamp(minutes)) }, { directory: free });
  const result = report(free, [], options);
  assert.ok(result.coverage < 0.9);
  assert.equal(result.missedPasses.gaps.length, 0);
  assert.equal(result.steady, true);
  assert.equal(result.complete, false);
  assert.match(formatShadowReport(result), /Coverage: /);
  const gapped = fixture(t);
  for (const minutes of [0, 15, 30, 75, 90, 105, 120, 135, 150]) recordPass({ plan: [], facts: facts(timestamp(minutes)) }, { directory: gapped });
  const broken = report(gapped, [], options);
  assert.ok(broken.coverage < 0.9);
  assert.equal(broken.missedPasses.gaps.length, 1);
  assert.equal(broken.steady, false);
});

test('missed-pass gap examples are capped without capping the count', (t) => {
  const directory = fixture(t);
  const timestamp = (minutes) => new Date(Date.parse(at(9, 0)) + minutes * 60000).toISOString();
  for (let minutes = 0; minutes < 660; minutes += 30) {
    recordPass({ plan: [], facts: facts(timestamp(minutes)) }, { directory });
  }
  const result = report(directory, [], { from: timestamp(0), to: timestamp(660), asOf: timestamp(660),
    realityCompleteThrough: timestamp(660) });
  assert.equal(result.expectedPasses, 66);
  assert.equal(result.missedPasses.count, 44);
  assert.equal(result.missedPasses.gaps.length, 20);
  assert.deepEqual(result.missedPasses.gaps[0], { from: timestamp(0), to: timestamp(30) });
  assert.equal(result.complete, false);
});

test('duplicate and out-of-order passes are refused without changing the log', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [], facts: facts(at(9, 12)) }, { directory });
  const file = path.join(directory, '2026-12-09.jsonl');
  const before = fs.readFileSync(file, 'utf8');
  for (const time of [at(9, 12), at(9, 11)]) {
    const refusal = recordPass({ plan: [], facts: facts(time) }, { directory });
    assert.equal(refusal.recorded, false);
    assert.match(refusal.reason, /timestamp/u);
    assert.equal(fs.readFileSync(file, 'utf8'), before);
  }
});

test('size and day-cap refusals leave gap markers when space permits', (t) => {
  const directory = fixture(t);
  const refusal = recordPass({ plan: [{ key: 'x'.repeat(1024 * 1024) }], facts: facts(at(9)) }, { directory });
  assert.deepEqual(refusal, { recorded: false, reason: 'size-limit' });
  assert.equal(JSON.parse(fs.readFileSync(path.join(directory, '2026-12-09.jsonl'), 'utf8')).type, 'gap');
  assert.equal(report(directory, []).gapRecords, 1);
  assert.equal(report(directory, []).complete, false);

  const file = path.join(directory, '2026-12-10.jsonl');
  fs.writeFileSync(file, '');
  fs.truncateSync(file, 32 * 1024 * 1024 - 300);
  const capped = recordPass({ plan: [], facts: facts(at(10)) }, { directory });
  assert.deepEqual(capped, { recorded: false, reason: 'day-cap' });
  const ending = fs.readFileSync(file).subarray(-300).toString('utf8');
  assert.match(ending, /"type":"gap"/u);
  assert.match(ending, /"reason":"day-cap"/u);
  fs.truncateSync(file, 32 * 1024 * 1024);
  assert.deepEqual(recordPass({ plan: [], facts: facts(at(10, 13)) }, { directory }),
    { recorded: false, reason: 'day-cap' });
});

test('done events are consumed once by the earliest eligible pass', (t) => {
  const directory = fixture(t);
  recordPass({ plan: [move], facts: facts(at(9, 12)) }, { directory });
  recordPass({ plan: [move], facts: facts(at(9, 13)) }, { directory });
  const event = outcome('done', at(9, 14), { actor: 'human' });
  const result = report(directory, [event]);
  assert.equal(result.correctPlans, 1);
  assert.equal(result.pendingPlans, 1);
  assert.equal(result.rows[0].comparisons[0].result, 'done');
  assert.equal(result.rows[1].comparisons[0].result, 'pending');
  assert.equal(report(directory, [event, { ...event }]).correctPlans, 1);
  for (const actor of [undefined, '', ' Unknown ']) {
    const unknown = report(directory, [{ ...event, actor }]);
    assert.equal(unknown.unknownMatches, 1);
    assert.equal(unknown.correctPlans, 0);
    assert.equal(unknown.pendingPlans, 2);
    assert.equal(unknown.rows[0].complete, false);
  }
  const bound = report(directory, [{ ...event, passTimestamp: at(9, 13) }]);
  assert.equal(bound.rows[0].pendingPlans, 1);
  assert.equal(bound.rows[1].correctPlans, 1);
  const late = report(directory, [outcome('done', at(10, 14), { actor: 'human' })]);
  assert.equal(late.correctPlans, 0);
  assert.equal(late.pendingPlans, 2);
  const boundary = report(directory, [outcome('done', at(10, 12), { actor: 'human' })]);
  assert.equal(boundary.rows[0].correctPlans, 1);
  assert.equal(boundary.rows[1].pendingPlans, 1);
  const shortened = report(directory, [event], { matchWindow: 30 * 60 * 1000 });
  assert.equal(shortened.correctPlans, 0);
  const correction = report(directory, [outcome('wrong', at(10, 13), {
    reason: 'derivation-error', passTimestamp: at(9, 12),
  })]);
  assert.equal(correction.falseAdvances, 1);
  assert.equal(correction.rows[0].wrongPlans, 1);
});

test('stored records exclude plan free text and gate URLs', (t) => {
  const directory = fixture(t);
  const sensitive = { ...move, why: 'secret explanation', evidence: ['https://secret.test/evidence'],
    command: { ...move.command, detail: 'secret command', target_url: 'https://secret.test/command' },
    guard: { target_url: 'https://secret.test/guard' } };
  recordPass({ plan: [sensitive], facts: facts(at(9)) }, { directory });
  const text = fs.readFileSync(path.join(directory, '2026-12-09.jsonl'), 'utf8');
  assert.doesNotMatch(text, /secret|https:|target_url|evidence|why|guard/u);
  const stored = JSON.parse(text);
  assert.deepEqual(stored.plan, [{ id: move.id, key: move.key, kind: move.kind, item: move.item,
    command: { type: 'advance', from: 'implement', head } }]);
  assert.deepEqual(stored.opportunities.items[0].gates.map((gate) => Object.keys(gate)), [['name', 'state'], ['name', 'state']]);
});
