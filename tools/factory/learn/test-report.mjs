import assert from 'node:assert/strict';
import test from 'node:test';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { formatReport, reportFailures } from './report.mjs';

const now = new Date('2026-12-09T12:00:00Z');
function history(t, results) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'failure-report-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  results.forEach((result, i) => fs.writeFileSync(path.join(dir, `${i}.json`), JSON.stringify(result)));
  return dir;
}
const valid = (overrides = {}) => ({ schema: '1', head: 'head-a', base: 'base', testedHead: 'head-a', startedAt: now.toISOString(), secs: 60, steps: [], failing: null, verdict: 'pass', required: [], dirty: false, scope: 'full', runId: 'run', ...overrides });
const failed = (head, step, secs, cls = 'lint', overrides = {}) => valid({ head, testedHead: head, verdict: 'fail', secs, failing: { step, class: cls, tail: [] }, ...overrides });

test('ranked-by-lost-minutes', (t) => {
  const dir = history(t, [failed('a', '1', 60), failed('b', '1', 180, 'assertion'), failed('c', '1', 180), failed('d', '1', 999, 'timeout', { startedAt: '2026-11-01T00:00:00Z' }), valid()]);
  const report = reportFailures({ dir, now });
  assert.equal(report.runs, 4);
  assert.deepEqual(report.rows.map(({ class: cls, step, count, seconds }) => ({ class: cls, step, count, seconds })), [{ class: 'lint', step: '1', count: 2, seconds: 240 }, { class: 'assertion', step: '1', count: 1, seconds: 180 }]);
  assert.match(formatReport(report), /lint \| 1 \| 2 \| 4\.00/u);
  assert.deepEqual(reportFailures({ dir, now }), report);
});

test('no-data-says-no-data', (t) => {
  const dir = history(t, []);
  assert.match(formatReport(reportFailures({ dir, now })), /no data/iu);
  fs.writeFileSync(path.join(dir, 'pass.json'), JSON.stringify(valid()));
  assert.match(formatReport(reportFailures({ dir, now })), /no failures/iu);
  fs.writeFileSync(path.join(dir, 'bad.json'), '{');
  const report = reportFailures({ dir, now });
  assert.equal(report.runs, 1);
  assert.equal(report.skipped.length, 1);
  assert.equal(report.skipped[0].file, 'bad.json');
  assert.ok(report.skipped[0].reason);
  assert.match(formatReport(report), /Warning: skipped 1 file/u);
  assert.ok(formatReport(report).includes('bad.json: ' + report.skipped[0].reason));
});

test('unknown-class-row', (t) => {
  const dir = history(t, [failed('a', '1', 60, 'other'), failed('b', '1', 120, 'future-class')]);
  const report = reportFailures({ dir, now });
  assert.equal(report.runs, 2);
  assert.match(formatReport(report), /unknown \(unlisted class: future-class\) \| 1 \| 1 \| 2\.00/u);
  assert.match(formatReport(report), /other \| 1 \| 1 \| 1\.00/u);
});

test('verdicts-and-unproven-time', (t) => {
  const dir = history(t, [valid({ verdict: 'uncertain', secs: 120, steps: [{ id: '1', status: 'skipped', secs: 0, logFile: '' }] }), valid({ verdict: 'uncertain', reason: 'ended-early' }), valid({ verdict: 'running' }), valid()]);
  const report = reportFailures({ dir, now });
  assert.deepEqual(report.counts, { pass: 1, fail: 0, uncertain: 1, running: 1, 'ended-early': 1 });
  assert.doesNotMatch(formatReport(report), /no failures/iu);
  assert.match(formatReport(report), /skipped steps \| 1 \| 2\.00/u);
  assert.match(formatReport(report), /Unproven time/u);
});

test('skips-invalid-history', (t) => {
  const dir = history(t, [valid(), null, { verdict: 'pass' }]);
  fs.writeFileSync(path.join(dir, 'truncated.json'), '{');
  const report = reportFailures({ dir, now });
  assert.equal(report.runs, 1);
  assert.equal(report.skipped.length, 3);
  assert.match(formatReport(report), /Warning: skipped 3 file/u);
  assert.match(formatReport(report), /truncated\.json/u);
});

test('failure-step-and-head-deduplication', (t) => {
  const dir = history(t, [failed('a', '1', 60), failed('a', '1', 120), failed('b', '1', 30), failed('a', '2', 90)]);
  const report = reportFailures({ dir, now });
  assert.deepEqual(report.rows.map(({ step, count, seconds }) => ({ step, count, seconds })), [{ step: '1', count: 3, seconds: 150 }, { step: '2', count: 1, seconds: 90 }]);
  assert.match(formatReport(report), /lint \| 1 \| 3 \| 2\.50/u);
});

test('unlisted-class-and-window', (t) => {
  const dir = history(t, [failed('a', '1', 60, 'future-class'), valid({ startedAt: '2026-12-07T12:00:00Z' })]);
  const report = reportFailures({ dir, now, days: 1 });
  assert.equal(report.runs, 1);
  assert.match(formatReport(report), /unknown \(unlisted class: future-class\)/u);
  assert.throws(() => reportFailures({ dir, now, days: 0 }));
});
