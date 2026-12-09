import assert from 'node:assert/strict';
import test from 'node:test';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { formatRouter, reportRouter } from './router.mjs';

const row = (changes = {}) => ({ taskType: 'implement', lane: 'a', effort: 'medium', firstPassAccepted: true, outcome: 'accepted', costUsd: 2, ...changes });
const result = (rows) => reportRouter(rows).find((entry) => entry.taskType === 'implement');

test('zero-rows-insufficient', () => {
  assert.match(formatRouter(reportRouter([])), /implement: insufficient data \(n=0\)/u);
});

test('four-rows-insufficient', () => {
  assert.equal(result(Array.from({ length: 4 }, () => row())).recommendation, null);
});

test('five-rows-recommends', () => {
  const rows = [row({ lane: 'b', costUsd: 1 }), row({ lane: 'b', costUsd: 1 }), row({ lane: 'b', costUsd: 1 }), row(), row({ firstPassAccepted: false })];
  assert.equal(result(rows).recommendation.lane, 'b');
  const twenty = Array.from({ length: 20 }, (_, i) => row({ lane: i < 10 ? 'a' : 'b', costUsd: i < 10 ? 3 : 1 }));
  assert.equal(result(twenty).recommendation.lane, 'b');
  assert.equal(result(Array.from({ length: 5 }, () => row({ firstPassAccepted: null }))).recommendation, null);
});

test('shows-n', () => {
  const report = formatRouter(reportRouter([row(), row(), row(), row(), row({ lane: 'b' })]));
  assert.match(report, /implement: a \/ medium \(n=4; type n=5;/u);
});

test('never-writes-config', () => {
  const rows = Array.from({ length: 5 }, () => Object.freeze(row()));
  const before = JSON.stringify(rows);
  const first = formatRouter(reportRouter(Object.freeze(rows)));
  assert.equal(JSON.stringify(rows), before);
  assert.equal(formatRouter(reportRouter(rows)), first);
});

test('low-support-candidate-and-unknown-cost', () => {
  const rows = [
    ...Array.from({ length: 3 }, () => row({ lane: 'a', costUsd: null })),
    ...Array.from({ length: 3 }, () => row({ lane: 'b', costUsd: 4 })),
    ...Array.from({ length: 2 }, () => row({ lane: 'c', costUsd: 0 })),
    row({ lane: 'b', outcome: 'rejected', costUsd: 100 }),
  ];
  const report = result(rows);
  assert.equal(report.recommendation.lane, 'b');
  assert.equal(report.recommendation.costUsd, 4);
  assert.equal(report.candidates.find((candidate) => candidate.lane === 'a').costUsd, null);
  assert.match(formatRouter([report]), /c \/ medium: low n \(n=2; known=2/u);
  assert.match(formatRouter([report]), /mean cost of accepted rows USD=4/u);
});

test('fixture-ledger-null-values-and-missing-ledger', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'router-test-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  fs.mkdirSync(path.join(root, '.forge'));
  fs.mkdirSync(path.join(root, 'docs', 'factory'), { recursive: true });
  const script = fileURLToPath(new URL('./router.mjs', import.meta.url));
  const env = { ...process.env, FACTORY_ROOT: root, UNRAVIS_FACTORY_DIR: path.join(root, 'auto') };
  const run = () => spawnSync(process.execPath, [script], { cwd: root, env, encoding: 'utf8' });
  const missing = run();
  assert.notEqual(missing.status, 0);
  assert.match(missing.stderr, /ledger\.jsonl/u);
  const entry = (i) => ({ id: String(i), at: '2026-01-01T00:00:00Z', item: null, task: 'test',
    taskType: 'implement', harness: 'other', lane: 'a', model: null, effort: null, outcome: 'unreviewed',
    firstPassAccepted: i < 2 ? true : null, scopeViolations: null, retries: null, elapsedSeconds: null,
    tokensIn: null, tokensOut: null, tokensCached: null, tokensTotal: null, costUsd: null, costBasis: null,
    claudeVerifyMinutes: null, claudeVerifyTokens: null, notes: null });
  fs.writeFileSync(path.join(root, 'docs', 'factory', 'ledger.jsonl'), Array.from({ length: 10 }, (_, i) => JSON.stringify(entry(i))).join('\n') + '\n');
  const result = run();
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /no candidate has 3 known outcomes \(rows=10, known=2, unknown outcome=8\)/u);
  assert.match(result.stdout, /a \/ unknown: low n \(n=10; known=2; unknown outcome=8\)/u);
});
