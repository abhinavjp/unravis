import assert from 'node:assert/strict';
import test from 'node:test';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { formatTiming, readHistory, reportTiming } from './timing.mjs';

const run = (secs, scope = 'scoped') => ({ schema: '1', head: 'abcdef123456', base: 'base', testedHead: 'abcdef123456',
  startedAt: '2026-01-01T00:00:00Z', runId: String(secs), secs, scope, dirty: false, verdict: 'pass', required: ['1'],
  failing: null, steps: [{ id: '1', status: 'ok', secs, logFile: '' }, { id: '2', status: 'na', secs: 0, logFile: '' }] });

test('median-and-p90', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'timing-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  for (let i = 1; i <= 10; i++) fs.writeFileSync(path.join(dir, `2026-01-${String(i).padStart(2, '0')}T00-00-00.000Z-abcdef123456.json`), JSON.stringify(run(i)));
  const report = reportTiming(readHistory({ dir }));
  assert.equal(report.runs, 10);
  assert.deepEqual(report.steps, [{ scope: 'scoped', id: '1', n: 10, median: 5.5, p90: 9 }]);
  assert.match(formatTiming(report), /Step 1: median 5\.5s; p90 9s/);
});

test('breaching-step-named', () => {
  const scoped = run(301);
  scoped.steps = [{ id: 'scoped-slow', status: 'ok', secs: 250, logFile: '' }];
  const full = run(901, 'full');
  full.steps = [{ id: 'full-slow', status: 'ok', secs: 800, logFile: '' }];
  const text = formatTiming(reportTiming([scoped, full]));
  assert.match(text, /scoped 5-minute budget.*breaches budget.*top steps in breaching runs: scoped-slow/);
  assert.match(text, /full 15-minute budget.*breaches budget.*top steps in breaching runs: full-slow/);
});

test('no-data-says-no-data', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'timing-empty-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  assert.match(formatTiming(reportTiming(readHistory({ dir }))), /Per-step seconds: no data/);
  const script = fileURLToPath(new URL('./timing.mjs', import.meta.url));
  const result = spawnSync(process.execPath, [script], { env: { ...process.env, LOCALAPPDATA: dir }, encoding: 'utf8' });
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /no data/);
});

test('budget-5-and-15-labelled', () => {
  const text = formatTiming(reportTiming([run(301), run(901, 'full')]));
  assert.match(text, /scoped 5-minute budget \(300s\): total median 301s; p90 301s/);
  assert.match(text, /full 15-minute budget \(900s\): total median 901s; p90 901s/);
});


test('single-sample-and-mixed-scopes', () => {
  const report = reportTiming([run(10), run(100, 'full')]);
  assert.deepEqual(report.steps, [
    { scope: 'full', id: '1', n: 1, median: 100, p90: 100 },
    { scope: 'scoped', id: '1', n: 1, median: 10, p90: 10 },
  ]);
});

test('malformed-and-running-files-are-skipped', (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'timing-bad-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const name = (day) => '2026-01-' + day + 'T00-00-00.000Z-abcdef123456.json';
  fs.writeFileSync(path.join(dir, name('03')), '{');
  fs.writeFileSync(path.join(dir, name('02')), JSON.stringify({ ...run(2), verdict: 'running' }));
  fs.writeFileSync(path.join(dir, name('01')), JSON.stringify(run(1)));
  const history = readHistory({ dir, limit: 3 });
  assert.equal(history.length, 1);
  assert.equal(history.skipped.length, 2);
  const text = formatTiming(reportTiming(history));
  assert.match(text, /latest 3 history files/);
  assert.match(text, /Skipped history files/);
  assert.match(text, /2026-01-03.*json/);
  assert.match(text, /2026-01-02.*unfinished run/);
});

test('interrupted-step-excluded', () => {
  const interrupted = run(500);
  interrupted.steps[0].status = 'ended-early';
  const report = reportTiming([interrupted, run(10)]);
  assert.deepEqual(report.steps, [{ scope: 'scoped', id: '1', n: 1, median: 10, p90: 10 }]);
  assert.equal(report.totals[0].n, 1);
  assert.equal(report.totals[0].median, 10);
});

test('uncertain-only-population', () => {
  const result = { ...run(400), verdict: 'uncertain' };
  const text = formatTiming(reportTiming([result]));
  assert.match(text, /completed runs with pass, fail or uncertain verdicts/);
  assert.match(text, /scoped 5-minute budget.*total median 400s; p90 400s/);
  assert.match(text, /verdicts: pass=0, fail=0, uncertain=1; pass-only: no data/);
  assert.match(text, /top steps in breaching runs: 1/);
});
