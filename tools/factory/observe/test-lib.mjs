import test from 'node:test';
import assert from 'node:assert/strict';
import { Budget, createRunner, guard, observed } from './lib.mjs';

test('throw-becomes-unknown', async () => {
  const result = await guard(() => { throw new Error('failed'); });
  assert.equal(result.unknown, true);
  assert.equal(result.reason, 'error');
  assert.ok(Number.isFinite(Date.parse(result.since)));
});

test('timeout-becomes-unknown', async () => {
  const result = await guard(() => new Promise(() => {}), { timeoutMs: 5 });
  assert.equal(result.unknown, true);
  assert.equal(result.reason, 'timeout');
});

test('budget-exceeded-unknown', async () => {
  let now = 0;
  const budget = new Budget(10, () => now);
  now = 10;
  let called = false;
  const result = await guard(() => { called = true; }, { budget });
  assert.equal(budget.remaining(), 0);
  assert.equal(result.reason, 'budget');
  assert.equal(called, false);
});

test('output-cap-unknown', async () => {
  const runner = createRunner({ maxBytes: 3, exec: async () => ({ stdout: 'four', stderr: '' }) });
  const result = await runner.git(['status']);
  assert.equal(result.unknown, true);
  assert.equal(result.reason, 'output-cap');
});

test('empty-is-not-unknown-when-ok', async () => {
  const runner = createRunner({ exec: async () => ({ stdout: '', stderr: '' }) });
  const result = await runner.gh(['status']);
  assert.equal(result.value, '');
  assert.equal(result.source, 'gh');
  assert.ok(Number.isFinite(Date.parse(result.observedAt)));
  assert.equal(result.unknown, undefined);
  assert.equal(observed([], 'fixture').value.length, 0);
});
