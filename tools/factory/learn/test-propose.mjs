import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { proposeChecks } from './propose.mjs';
import { reportFailures } from './report.mjs';

const sunday = Date.parse('2026-12-13T12:00:00.000Z');
const day = 86400000;
const failure = (id, at = sunday - day, cls = 'lint', step = '1') => ({
  result: { schema: '1', head: `head-${id}`, testedHead: `head-${id}`, base: 'base',
    startedAt: new Date(at).toISOString(), runId: id, secs: 60, steps: [], required: [],
    dirty: false, scope: 'full', verdict: 'fail', failing: { step, class: cls, tail: [] } },
  evidence: path.resolve('history', `${id}.json`),
});
const input = (history, now = sunday) => ({
  history, historyComplete: true, item: 'factory-complete', now, requests: [], starts: [], running: [],
  usage: { value: { label: 'proxy', pct5h: 10, pct7d: 20 }, observedAt: new Date(now).toISOString() },
});
const sample = () => [failure('c', sunday - day), failure('a', sunday - 5 * day), failure('b', sunday - 10 * day)];
const starts = (now, item = 'factory-complete', gate = 'prepush') => [1, 2].map((n) => ({
  actionKey: `old-${n}`, kind: 'judge', context: { item, gate }, startedAt: now - n * 1000,
}));
const proposal = (args) => proposeChecks(args).actions.find((entry) => entry.kind === 'claude');

test('two-in-14-days-no-action', () => {
  const args = input([...sample().slice(0, 2), failure('old', sunday - 14 * day - 1),
    failure('future', sunday + 1), { ...failure('pass'), result: { ...failure('pass').result, verdict: 'pass', failing: null } }]);
  assert.deepEqual(proposeChecks(args), { actions: [], findings: [] });
});

test('three-in-14-days-one-action', () => {
  const args = input(sample());
  const result = proposeChecks(args);
  assert.deepEqual(result.findings, []);
  assert.equal(result.actions.length, 1);
  const [entry] = result.actions;
  const ids = ['a', 'b', 'c'];
  const digest = createHash('sha256').update(JSON.stringify(ids)).digest('hex');
  assert.deepEqual(JSON.parse(entry.key), ['preventive-check', 'lint', digest]);
  assert.equal(entry.id, createHash('sha256').update(entry.key).digest('hex'));
  assert.equal(entry.kind, 'claude');
  assert.equal(entry.item, 'factory-complete');
  assert.equal(entry.why, 'Propose a preventive check');
  assert.deepEqual(entry.requestTemplate, { kind: 'judge', promptRef: 'propose-preventive-check',
    context: { item: 'factory-complete', gate: 'prepush', class: 'lint', failureIds: ids } });
  assert.deepEqual(entry.guard, { level: 2, gate: 'prepush', class: 'lint' });
  assert.deepEqual(entry.evidence, args.history.map((row) => row.evidence).sort());
  assert.deepEqual(proposeChecks({ ...args, history: [...args.history].reverse() }), result);
});

test('cap-honoured', () => {
  const args = input(sample());
  const capped = proposeChecks({ ...args, starts: starts(sunday) }).actions;
  assert.equal(capped.length, 1);
  assert.equal(capped[0].kind, 'wait');
  assert.match(capped[0].why, /daily cap/iu);
  assert.equal(capped[0].guard.recheckAt, new Date(sunday - 2000 + day).toISOString());
  assert.ok(proposal({ ...args, starts: starts(sunday, 'another-item') }));
  assert.ok(proposal({ ...args, starts: starts(sunday, 'factory-complete', 'another-gate') }));
  assert.ok(proposal({ ...args, starts: starts(sunday - day) }));
  assert.equal(proposeChecks({ ...args, starts: undefined }).findings.length, 1);
  assert.equal(proposeChecks({ ...args, usage: null }).actions[0].kind, 'wait');
  const queued = { actionKey: 'queued', kind: 'judge', status: 'Queued',
    context: { item: args.item, gate: 'prepush' }, createdAt: new Date(sunday - 500).toISOString() };
  assert.match(proposeChecks({ ...args, requests: [queued], starts: starts(sunday).slice(0, 1) }).actions[0].why, /daily cap/iu);
});

test('same-failures-across-week-boundary-one-action', () => {
  const history = sample();
  const sun = proposal(input(history));
  const monArgs = input([...history].reverse(), sunday + day);
  const mon = proposal(monArgs);
  assert.equal(mon.key, sun.key);
  assert.equal(mon.id, sun.id);
  for (const status of ['Queued', 'Working', 'Done', 'Failed']) {
    assert.deepEqual(proposeChecks({ ...monArgs, requests: [{ actionKey: sun.key, status }] }).actions, []);
  }
  const start = { actionKey: sun.key, kind: 'judge', context: sun.requestTemplate.context, startedAt: sunday };
  assert.deepEqual(proposeChecks({ ...monArgs, starts: [start] }).actions, []);
});

test('new-failure-new-key', () => {
  const args = input(sample());
  const first = proposal(args);
  const fourth = failure('d', sunday);
  const next = proposal({ ...args, history: [...args.history, fourth], requests: [{ actionKey: first.key, status: 'Done' }] });
  assert.notEqual(next.key, first.key);
  assert.deepEqual(next.requestTemplate.context.failureIds, ['a', 'b', 'c', 'd']);
  assert.equal(JSON.parse(next.key)[2], createHash('sha256').update(JSON.stringify(['a', 'b', 'c', 'd'])).digest('hex'));
});

test('history-validation-and-distinct-ids', () => {
  const args = input(sample());
  assert.equal(proposeChecks({ ...args, history: [args.history[0], args.history[0], args.history[1]] }).actions.length, 0);
  const conflict = failure('c', sunday - day, 'assertion');
  assert.match(proposeChecks({ ...args, history: [...args.history, conflict] }).findings[0].reason, /conflicting/iu);
  for (const bad of [null, { result: { verdict: 'fail' }, evidence: 'file' }, { ...args.history[0], evidence: null }]) {
    const outcome = proposeChecks({ ...args, history: [...args.history, bad] });
    assert.deepEqual(outcome.actions, []);
    assert.equal(outcome.findings.length, 1);
  }
  assert.equal(proposeChecks({ ...args, requests: [{ actionKey: 'x', status: 'unknown' }] }).findings.length, 1);
  assert.equal(proposeChecks({ ...args, historyComplete: false }).findings.length, 1);
  assert.equal(proposeChecks({ ...args, historyComplete: undefined }).findings.length, 1);
});

test('window-and-classes', () => {
  const history = [failure('a', sunday - 14 * day, 'lint', '1'), failure('b', sunday, 'lint', '2'),
    failure('c', sunday - day, 'lint', '3'), failure('d', sunday - day, 'assertion'),
    failure('e', sunday - day, 'assertion')];
  const result = proposeChecks(input(history));
  assert.equal(result.actions.length, 1);
  assert.equal(result.actions[0].requestTemplate.context.class, 'lint');
  assert.deepEqual(result.actions[0].requestTemplate.context.failureIds, ['a', 'b', 'c']);
  assert.equal(proposeChecks(input(history, sunday + 1)).actions.length, 0);
  const more = proposeChecks(input([...history, failure('f', sunday, 'assertion')]));
  assert.equal(more.actions.length, 2);
  assert.equal(more.actions.filter((entry) => entry.kind === 'claude').length, 1);
  assert.equal(more.actions.filter((entry) => entry.kind === 'wait').length, 1);
});

test('same-history-as-failure-report', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'preventive-check-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const history = sample().map(({ result }) => {
    const evidence = path.resolve(dir, `${result.runId}.json`);
    fs.writeFileSync(evidence, JSON.stringify(result));
    return { result: JSON.parse(fs.readFileSync(evidence, 'utf8')), evidence };
  });
  const report = reportFailures({ dir, now: new Date(sunday), days: 14 });
  assert.equal(report.counts.fail, 3);
  assert.equal(report.rows[0].class, 'lint');
  assert.equal(report.rows[0].count, 3);
  assert.equal(proposal(input(history)).requestTemplate.context.failureIds.length, report.rows[0].count);
});
