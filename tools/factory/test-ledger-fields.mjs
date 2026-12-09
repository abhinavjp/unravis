import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { addEntry, readLedger, reportLedger, validateEntry } from './lib/ledger.mjs';

const rows = readLedger(process.cwd());
const row = (changes = {}) => ({ ...rows[0], outcome: 'accepted', lane: 'lane-a', costUsd: null, costBasis: null, ...changes });

test('old-rows-valid', () => {
  assert.ok(rows.length >= 12);
  for (const entry of rows) assert.equal(validateEntry(entry), entry);
  assert.doesNotThrow(() => validateEntry(row({ actionId: 'action-1', verifyResult: 'passed' })));
  assert.throws(() => validateEntry(row({ verifyResult: 42 })), /verifyResult/);
});

test('unknown-cost-null-not-zero', () => {
  const result = reportLedger([row()])[0].costEstimate;
  assert.equal(result.mean, null);
  assert.equal(result.excluded, 1);
  assert.throws(() => validateEntry(row({ costUsd: 0 })), /costBasis/);
});

test('report-excludes-null-and-counts', () => {
  const result = reportLedger([row(), row({ costUsd: 4, costBasis: 'estimated' })])[0];
  assert.equal(result.lane, 'lane-a');
  assert.deepEqual(result.costEstimate, { mean: 4, usable: 1, accepted: 2, excluded: 1, label: 'estimate' });
  assert.equal(reportLedger([row(), row({ lane: 'lane-b' })]).length, 2);
});

test('cost-labelled-estimate', () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'ledger-fields-'));
  try {
    addEntry(root, row({ actionId: 'a1', verifyResult: 'passed', costUsd: 2, costBasis: 'estimated' }));
    assert.equal(readLedger(root)[0].verifyResult, 'passed');
    const cli = path.resolve('tools/factory/factory.mjs');
    const result = spawnSync(process.execPath, [cli, 'ledger', 'report', '--root', root], { encoding: 'utf8' });
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stdout, /lane lane-a cost estimate per accepted outcome: 2 \(0 rows excluded; 1 included\)/u);
  } finally {
    fs.rmSync(root, { recursive: true, force: true });
  }
});

test('row-without-action-id-counted', () => {
  const result = reportLedger([row(), row({ actionId: null }), row({ actionId: 'a1' })])[0];
  assert.equal(result.withoutActionId, 2);
});
