import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { collect, validateSnapshot } from './collect.mjs';
import { conduct } from '../conduct/conduct.mjs';
import { deskItems } from '../rounds/desk.mjs';
import { writeClosed } from '../lib/derived-done.mjs';

const at = '2026-12-10T12:00:00.000Z';
const now = () => Date.parse(at);
const head = 'a'.repeat(40);
const ref = 'https://example.test/check';
const round = { ...JSON.parse(fs.readFileSync(new URL('../../../docs/factory/vision/decisions/R1.round.json', import.meta.url), 'utf8').replace(/^\uFEFF/u, '')),
  item: 'factory-complete', roundId: 'R1', revision: 1 };
const stages = ['discover', 'prototype', 'clarify', 'spec', 'plan', 'implement', 'review', 'merge'];
const state = (item, stage = 'implement') => ({
  schema: 1, item, title: item, stage,
  stages: Object.fromEntries(stages.map((name) => [name, {
    status: name === 'implement' ? 'active' : ['discover', 'spec', 'plan'].includes(name) ? 'skipped'
      : ['prototype', 'clarify'].includes(name) ? 'not-needed' : 'pending', gates: [], updatedAt: at,
  }])),
  links: { pr: null, branch: item, thread: null, backlog: [] }, blockers: [], handoff: null,
  history: ['discover', 'spec', 'plan'].map((name) => ({
    event: 'skipped', stage: name, detail: 'started at implement (light work item)', at,
  })), decisions: [],
});

function fixture(states = [state('alpha')]) {
  const pulls = states.map((s, i) => ({
    number: i + 1, state: s.stage === 'done' ? 'closed' : 'open',
    ...(s.stage === 'done' ? { merged_at: at } : {}),
    head: { sha: head, ref: s.item },
  }));
  const base = { ref: 'origin/develop', items: Object.fromEntries(states.map((s) => [s.item, { value: s }])) };
  const heads = pulls.filter((p) => p.state === 'open').map((p) => ({
    ref: head, items: Object.fromEntries(states.map((s) => [s.item, { value: s }])),
  }));
  const check = { name: 'fast-build', status: 'completed', conclusion: 'success', html_url: ref };
  const facts = { generatedAt: at, git: { snapshots: [base, ...heads], links: [], divergences: [] },
    github: { value: { pulls, heads: { [head]: { requiredChecks: [{ name: 'fast-build' }], checkRuns: [check], statuses: [] } },
      truncated: { pulls: false, heads: { [head]: { checkRuns: false, statuses: false } } } } },
    usage: { value: { pct5h: 20, pct7d: 30 }, observedAt: at, source: 'hub usage' },
    hub: { local: { value: { jobs: [], truncated: false } } }, sessions: { episodes: { value: {} }, escalation: { value: { unknown: [], open: [] } } },
    attestationReader: ({ gate }) => ({ verified: true, gate, rev: head, state: 'pass', evidence: ref }),
    items: Object.fromEntries(states.map((s) => [s.item, { packets: { state: 'pass', rev: head, evidence: ref } }])) };
  return { facts, rounds: [], conductor: { plan: [], health: [], passTime: at }, now,
    resolves: (value) => value === ref };
}

function counted(snapshot) {
  return [...snapshot.lanes.map((lane) => lane.count), snapshot.desk.count,
    snapshot.numbers.proven, snapshot.numbers.speed, snapshot.numbers.handsOff]
    .reduce((n, value) => n + value.values.length, 0);
}

test('overlay puts a branch-linked item in the done lane with its PR outside the global list', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-closed-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const closedPath = path.join(root, 'closed.json');
  const input = fixture();
  input.facts.github.value.pulls = [];
  const before = collect({ ...input, closedPath });
  assert.deepEqual(before.lanes.find((lane) => lane.id === 'build').items, ['alpha']);
  assert.equal(before.items[0].pullRequest, null);
  assert.deepEqual(before, collect({ ...input, facts: { ...input.facts, closed: { schema: 1, items: {} } } }));
  writeClosed(closedPath, { schema: 1, items: { alpha: { pr: 42, mergeSha: head, mergedAt: at, verifiedAt: at } } });
  const after = collect({ ...input, closedPath });
  assert.deepEqual(after.lanes.find((lane) => lane.id === 'done').items, ['alpha']);
  assert.equal(after.items[0].merged, true);
  assert.equal(after.items[0].links.pr, 42);
  assert.deepEqual(after.items[0].pullRequest, { number: 42, state: 'closed', mergedAt: at });
  assert.equal(input.facts.git.snapshots[0].items.alpha.value.links.pr, null);
});

test('raw facts retain recorded gates and leave unavailable sources unknown', () => {
  const item = state('alpha');
  item.stages.implement.gates.push({ name: 'prepush', result: 'pass', at, rev: head,
    note: 'recorded', evidence: [ref] });
  item.blockers.push({ id: 'b', text: 'Needs attention', since: at });
  const input = fixture([item]);
  input.metrics = { speed: { observedAt: at, pr: { n: 2, p90: 12 }, ci: { n: 3, p90: 30 } } };
  const result = collect(input);
  assert.deepEqual(result.facts.items[0].gates, [{ ...item.stages.implement.gates[0], stage: 'implement' }]);
  assert.deepEqual(result.facts.items[0].blockers, item.blockers);
  assert.equal(result.facts.items[0].stages.implement, 'active');
  assert.equal(result.facts.prState[1].state, 'OPEN');
  assert.equal(result.facts.gateTimes.measured['Fast gate|pull_request'].p90, 12);
  assert.equal(result.facts.gateTimes.measured['Fast gate|pull_request'].median, null);
  assert.equal(result.facts.gateTimes.measured['Fast gate|pull_request'].samples, null);
  assert.equal(result.facts.ledger, null);
  assert.equal(result.facts.runsNow, null);
  assert.equal(result.facts.watchdogLastRun, null);
  assert.equal(result.facts.gateRecording, null);
  assert.deepEqual(validateSnapshot(result), []);
  const empty = collect({ now });
  assert.equal(empty.facts.openPrs, null);
  assert.equal(empty.facts.prState, null);
  assert.equal(empty.facts.hubs, null);
  assert.equal(empty.facts.gateTimes.measured['CI|push'], null);
  assert.equal(empty.facts.sources.itemsComplete, false);
  assert.equal(collect({ now, facts: { generatedAt: at } }).facts.sources.items, null);
  const daily = collect({ now, facts: { generatedAt: at }, daily: { generatedAt: at, items: [state('older')] } });
  assert.equal(daily.facts.sources.items, 'daily snapshot (last known)');
  const partial = fixture([state('alpha')]);
  partial.facts.github.unknown = true;
  const unknownGithub = collect(partial);
  assert.equal(unknownGithub.facts.sourceStatus.gh, 'error');
  assert.equal(unknownGithub.sources.items.complete, false);
  delete partial.facts.github.unknown;
  partial.facts.github.value.truncated.pulls = true;
  partial.facts.github.value.pulls[0].state = 'closed';
  const partialFacts = collect(partial).facts;
  assert.equal(partialFacts.sourceStatus.gh, null);
  assert.equal(partialFacts.openPrs, null);
  assert.equal(partialFacts.prState[1].state, 'UNKNOWN');
  partial.facts.github.value.truncated.pulls = false;
  partial.facts.github.value.pulls[0].merged_at = 'invalid';
  const malformedPull = collect(partial).facts;
  assert.equal(malformedPull.sourceStatus.gh, null);
  assert.equal(malformedPull.openPrs, null);
  assert.equal(malformedPull.prState[1].state, 'UNKNOWN');
  const malformed = structuredClone(empty);
  delete malformed.facts.runsNow;
  assert.ok(validateSnapshot(malformed).some((error) => error.includes('facts.runsNow')));
});

test('lanes-match-prototype', () => {
  const names = [...stages, 'done'];
  const input = fixture(names.map((name) => state(name, name)));
  const result = collect(input);
  assert.deepEqual(result.lanes.map((lane) => [lane.id, lane.label]), [
    ['plan', 'Planning'], ['build', 'Building'], ['check', 'Checking'], ['done', 'Delivered'],
  ]);
  assert.deepEqual(result.lanes.map((lane) => lane.items), [
    names.slice(0, 5), ['implement'], ['review', 'merge'], ['done'],
  ]);
  assert.equal(result.items.find((item) => item.item === 'merge').stageTag, 'Merge: waiting for the pull request');
  assert.equal(result.items.find((item) => item.item === 'done').stageTag, '');
  // A merge stage is not delivery; an actual merged PR is, even before state closes.
  input.facts.github.value.pulls[0].merged_at = at;
  input.facts.github.value.pulls[0].state = 'closed';
  assert.equal(collect(input).items[0].lane, 'done');
  input.facts.git.snapshots[0].items.discover.value.absorbedBy = 'other';
  const folded = collect(input).items[0];
  assert.equal(folded.lane, 'plan');
  assert.equal(folded.stageTag, 'Folded');
});

test('unknown-not-zero', () => {
  const empty = collect({ now });
  assert.equal(empty.state.word, 'Cannot tell');
  for (const n of [...empty.lanes.map((lane) => lane.count), empty.desk.count, ...Object.values(empty.numbers)]) {
    assert.equal(n.unknown, true);
    assert.equal(n.text, 'not measured yet');
    assert.deepEqual(n.values, []);
  }
  const f = fixture();
  f.facts.github.value.truncated.pulls = true;
  const partial = collect(f);
  assert.equal(partial.lanes[1].count.unknown, true);
  assert.equal(partial.numbers.proven.unknown, true);
  assert.equal(partial.state.word, 'Cannot tell');
  const stale = fixture();
  stale.conductor.passTime = '2026-12-10T09:59:59.000Z';
  assert.equal(collect(stale).state.word, 'Cannot tell');
  const unknownGate = fixture();
  delete unknownGate.facts.items.alpha.packets;
  assert.equal(collect(unknownGate).state.word, 'Cannot tell');
  const unprovenGate = fixture();
  unprovenGate.resolves = () => false;
  assert.equal(collect(unprovenGate).state.word, 'Cannot tell');
  const partialHub = fixture();
  partialHub.facts.hub.local.value.truncated = true;
  assert.equal(collect(partialHub).state.word, 'Cannot tell');
  stale.conductor.passTime = at;
  stale.facts.generatedAt = '2026-12-10T09:59:59.000Z';
  assert.equal(collect(stale).state.word, 'Cannot tell');
  stale.facts.generatedAt = at;
  stale.facts.sessions.episodes = { unknown: true, reason: 'watchdog missing', since: at };
  assert.equal(collect(stale).state.word, 'Cannot tell');
  stale.facts.sessions.episodes = { value: {} };
  stale.facts.github.value.heads[head].checkRuns = { unknown: true, reason: 'unreadable' };
  assert.equal(collect(stale).state.word, 'Cannot tell');
  assert.deepEqual(collect(fixture([])).numbers.proven.values, [0, 0]);
  const partialItems = fixture();
  partialItems.facts.github = { unknown: true, reason: 'offline', since: at };
  const partialSnapshot = collect(partialItems);
  assert.equal(partialSnapshot.items[0].lane, 'build');
  assert.equal(partialSnapshot.items[0].merged, null);
  assert.equal(partialSnapshot.items[0].truth, 'unknown');
  assert.equal(partialSnapshot.lanes[1].count.unknown, true);
  const missingHead = fixture();
  missingHead.facts.git.snapshots[1].items = {};
  const incompleteHead = collect(missingHead);
  assert.equal(incompleteHead.lanes[1].count.unknown, true);
  assert.equal(incompleteHead.state.word, 'Cannot tell');
  const openEpisode = fixture();
  openEpisode.facts.sessions.escalation.value.open.push({ id: 'episode' });
  assert.notEqual(collect(openEpisode).state.word, 'Healthy');
});

test('stale conductor, unreachable hub and partial timing retain their reasons', () => {
  const f = fixture([]);
  f.conductor.passTime = '2026-12-10T09:00:00.000Z';
  f.facts.hub = { unknown: true, reason: 'unreachable' };
  f.metrics = { speed: { unknown: true, reason: 'timeout', observedAt: at,
    pr: { n: 7, p90: 240 }, ci: { n: 8, p90: 840 } } };
  const result = collect(f);
  assert.match(result.state.sentence, /conductor.*stale.*180 min/u);
  assert.notEqual(result.state.word, 'Healthy');
  assert.equal(result.desk.count.unknown, true);
  assert.deepEqual(result.desk.count.values, []);
  assert.deepEqual(result.sources.hub, { unknown: true, reason: 'unreachable' });
  assert.equal(result.numbers.speed.unknown, true);
  assert.equal(result.details.timing.pr, null);
  assert.equal(result.details.timing.ci, null);
  f.conductor.passTime = at;
  f.conductor.liveness = { state: 'stale', ageSeconds: 10800, passAt: at };
  assert.match(collect(f).state.sentence, /conductor.*stale.*180 min/u);
  f.conductor.liveness = { state: 'unknown', ageSeconds: null, passAt: null };
  assert.equal(collect(f).state.word, 'Cannot tell');
});

test('unproven-not-passed', () => {
  const f = fixture([state('delivered', 'done')]);
  const proven = collect(f);
  assert.equal(proven.items[0].truth, 'verified');
  assert.deepEqual(proven.numbers.proven.values, [1, 1]);
  const observedMerged = fixture([state('delivered', 'done')]);
  observedMerged.facts.github.value.heads = {};
  observedMerged.facts.github.value.truncated.heads = {};
  const noMergedChecks = collect(observedMerged);
  assert.equal(noMergedChecks.items[0].truth, 'merged-unverified');
  assert.equal(noMergedChecks.numbers.proven.unknown, true);
  assert.equal(noMergedChecks.state.word, 'Cannot tell');
  f.resolves = () => false;
  let result = collect(f);
  assert.equal(result.items[0].truth, 'merged-unverified');
  assert.ok(result.items[0].gates.every((gate) => gate.status === 'unproven'));
  assert.deepEqual(result.numbers.proven.values, [0, 1]);
  assert.equal(result.state.word, 'Cannot tell');
  f.resolves = () => true;
  f.facts.items.delivered.packets.rev = 'b'.repeat(40);
  result = collect(f);
  assert.equal(result.items[0].truth, 'merged-unverified');
  assert.ok(result.items[0].unmet.includes('packets-verified'));
  assert.equal(result.numbers.proven.unknown, true);
  f.facts.github.value.heads[head].checkRuns[0].conclusion = 'failure';
  result = collect(f);
  assert.equal(result.items[0].truth, 'merged-unverified');
  assert.ok(result.items[0].gates.some((gate) => gate.status === 'failed'));
  assert.equal(result.state.word, 'Problem');
  const missingSkipReason = fixture([state('delivered', 'done')]);
  missingSkipReason.facts.git.snapshots[0].items.delivered.value.history = [];
  const unverified = collect(missingSkipReason);
  assert.equal(unverified.items[0].truth, 'merged-unverified');
  assert.ok(unverified.items[0].unmet.includes('goal-recorded') === false); // attestation is actually present
  assert.ok(unverified.items[0].unmet.includes('spec-complete'));
  // A daily gate can be shown as last known, but cannot establish a current pass.
  const daily = { generatedAt: at, items: [state('old', 'implement')],
    gates: { old: { prepush: { state: 'pass', rev: head, evidence: [ref], derivedFrom: 'github' } } }, health: [] };
  const lastKnown = collect({ daily, now });
  const old = lastKnown.items[0].gates.find((gate) => gate.name === 'prepush');
  assert.equal(old.status, 'unproven');
  assert.equal(old.lastKnown.state, 'pass');
  assert.equal(lastKnown.numbers.proven.unknown, true);
  assert.equal(lastKnown.sources.items.source, 'daily snapshot (last known)');
});

test('speed is unknown when the newest measured run is over fourteen days old', () => {
  const f = fixture();
  const age = 14 * 86400000;
  f.metrics = { speed: { observedAt: new Date(now() - age).toISOString(),
    pr: { p90: 10, n: 2 }, ci: { p90: 20, n: 3 } } };
  assert.deepEqual(collect(f).numbers.speed.values, [10, 20]);
  f.metrics.speed.observedAt = new Date(now() - age - 1).toISOString();
  const speed = collect(f).numbers.speed;
  assert.equal(speed.unknown, true);
  assert.equal(speed.reason, 'stale');
  assert.equal(speed.text, 'unknown-stale');
  assert.equal(speed.ageMs, age + 1);
  assert.deepEqual(speed.values, []);
});

test('sample-data-tagged', () => {
  const f = fixture([state('sample', 'done')]);
  f.facts.git.snapshots[0].items.sample.value.sample = true;
  f.metrics = { speed: { source: 'sample timing', observedAt: at, sample: true,
    pr: { p90: 300, n: 3 }, ci: { p90: 900, n: 3 } } };
  let result = collect(f);
  assert.equal(result.sample, true);
  assert.equal(result.items[0].sample, true);
  assert.ok(result.items[0].gates.every((gate) => gate.sample));
  assert.equal(result.numbers.proven.sample, true);
  assert.equal(result.numbers.speed.sample, true);
  result = collect({ ...fixture(), sample: true });
  assert.equal(result.state.sample, true);
  assert.ok(result.lanes.every((lane) => lane.count.sample));
  assert.equal(result.details.hubLoad.fiveHour.sample, true);
  f.rounds = [{ item: round.item, roundId: round.roundId, revision: round.revision, status: 'pending', round, sample: true }];
  result = collect(f);
  assert.equal(result.desk.items[0].sample, true);
  assert.equal(result.desk.count.sample, true);
});

test('hub-load-labelled-proxy', () => {
  const f = fixture();
  let result = collect(f).details.hubLoad;
  assert.match(result.label, /proxy, not your Claude quota/u);
  assert.deepEqual(result.fiveHour.values, [20]);
  assert.equal(result.fiveHour.source, 'hub usage');
  assert.equal(result.fiveHour.ageMs, 0);
  f.facts.usage = { unknown: true, reason: 'unreadable', since: at };
  result = collect(f).details.hubLoad;
  assert.equal(result.fiveHour.unknown, true);
  assert.deepEqual(result.fiveHour.values, []);
  assert.match(result.label, /not your Claude quota/u);
});

test('at-most-14-counted-numbers', () => {
  const f = fixture(Array.from({ length: 70 }, (_, i) => state(`item-${i}`)));
  f.metrics = { speed: { source: 'timing', observedAt: at, pr: { p90: 350, n: 3 }, ci: { p90: 910, n: 5 } },
    handsOff: { source: 'action log', observedAt: at, automatic: 3, total: 4 } };
  const result = collect(f);
  assert.equal(result.items.length, 70);
  assert.equal(counted(result), 10);
  assert.ok(counted(result) <= 14);
  assert.deepEqual(result.numbers.speed.values, [350, 910]);
  assert.deepEqual(result.numbers.handsOff.values, [75]);
});

test('schema-valid', () => {
  const f = fixture();
  f.rounds = [{ item: round.item, roundId: round.roundId, revision: round.revision, status: 'pending', round, answers: null }];
  f.conductor.plan = [{ kind: 'you', item: round.item, why: 'Decision round needs an answer',
    requestTemplate: { kind: 'answer-round', roundId: round.roundId, revision: round.revision } }];
  const result = collect(f);
  assert.deepEqual(validateSnapshot(result), []);
  assert.deepEqual(result.desk.items.map(({ sample, ...row }) => row), deskItems(f.rounds));
  assert.equal(result.state.word, 'Needs you');
  for (const mutate of [
    (s) => { delete s.items; },
    (s) => { s.lanes[0].count.values = [-1]; },
    (s) => { s.details.hubLoad.label = 'quota'; },
    (s) => { s.items[0].gates[0].status = 'passed'; },
    (s) => { s.lanes.pop(); },
  ]) {
    const bad = structuredClone(result); mutate(bad);
    assert.notDeepEqual(validateSnapshot(bad), []);
  }
});

test('hand-recorded-labelled', () => {
  const s = state('alpha');
  s.stages.implement.gates.push({ name: 'packets-verified', result: 'pass', manual: true,
    rev: head, evidence: [ref], at, note: null });
  const f = fixture([s]);
  f.facts.github.value.heads[head].statuses.push({ context: 'factory/prepush', state: 'success', description: 'ok (hand-recorded)' });
  const result = collect(f);
  for (const gate of result.items[0].gates.filter((entry) => ['packets-verified', 'prepush'].includes(entry.name))) {
    assert.equal(gate.manual, true);
    assert.match(gate.label, /hand-recorded/u);
  }
  f.resolves = () => false;
  assert.match(collect(f).items[0].gates.find((g) => g.name === 'packets-verified').label, /Recorded, unproven \(hand-recorded\)/u);
});

test('at-most-12-counted-numbers', () => {
  const f = fixture([state('delivered', 'done'), state('open')]);
  f.rounds = [{ item: round.item, roundId: round.roundId, revision: round.revision, status: 'pending', round }];
  f.metrics = { speed: { source: 'timing', observedAt: at, pr: { p90: 0, n: 1 }, ci: { p90: 0, n: 1 } },
    handsOff: { source: 'action log', observedAt: at, automatic: 0, total: 1 } };
  const result = collect(f);
  assert.equal(counted(result), 10);
  assert.ok(counted(result) <= 12);
  assert.deepEqual(result.numbers.handsOff.values, [0]);
  assert.equal(result.numbers.handsOff.sampleSize, 1);
  assert.deepEqual(result.desk.count.values, [1]);
});

test('conductor-output-and-rounds', async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-collect-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, '.forge'));
  const f = fixture();
  const rounds = [{ item: round.item, roundId: round.roundId, revision: round.revision, status: 'pending', round }];
  const calls = [];
  const result = await conduct({ root, env: { LOCALAPPDATA: root }, now,
    run: (command, args) => { calls.push([command, args]); return { status: 1, stdout: '' }; },
    getFacts: async () => f.facts, getRounds: async () => rounds, getLedger: async () => [],
    getRequests: async () => [], getStarter: async () => ({ items: [] }), getFailureHistory: async () => [],
    touches: async () => ({ unknown: true, reason: 'not measured', since: at }),
    snapshotDay: async () => ({ written: true }),
    measure: async () => ({ durationMs: 1, peakMemoryBytes: 1, overBudget: false }) });
  const snapshot = collect({ conductor: result, facts: f.facts, rounds, now });
  assert.ok(result.plan.some((action) => action.kind === 'you' && action.requestTemplate?.kind === 'answer-round'));
  assert.equal(snapshot.desk.items.filter((row) => row.kind === 'decision').length, 1);
  assert.equal(snapshot.items[0].item, 'alpha');
  assert.equal(snapshot.items[0].lane, 'build');
  assert.deepEqual(result.results, []);
  assert.ok(calls.some(([command]) => command === 'gh'));
  assert.ok(calls.every(([command, args]) => ['git', 'gh'].includes(command) &&
    !args.includes('POST') && !args.includes('--method')));
});

test('production snapshot carries no frozen context', () => {
  const f = fixture();
  const snap = collect({ ...f, now });
  assert.equal('context' in snap, false);
});

test('a state with a hostile item name is dropped and the snapshot is incomplete', () => {
  const f = fixture();
  const bad = 'x"><img src=x>';
  f.facts.git.snapshots.find((s) => s.ref === 'origin/develop').items[bad] = { value: state(bad) };
  const snap = collect({ ...f, now });
  assert.equal(snap.items.some((i) => i.item === bad), false);
  assert.equal(JSON.stringify(snap.items).includes('<img'), false);
  assert.equal(snap.sources.items.complete, false);
});
