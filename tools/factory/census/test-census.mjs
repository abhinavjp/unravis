import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { readCensus, writeCensus } from './census.mjs';

const threads = [{ title: 'Work', state: 'active', lastActivity: '2026-12-08T12:00:00Z' }];
function temp(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'census-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

test('writes-with-timestamp', (t) => {
  const dir = temp(t);
  const result = spawnSync(process.execPath, [fileURLToPath(new URL('./census.mjs', import.meta.url)), '--from', 'stdin'], {
    input: JSON.stringify(threads), encoding: 'utf8', env: { ...process.env, LOCALAPPDATA: dir },
  });
  assert.equal(result.status, 0, result.stderr);
  const stored = JSON.parse(fs.readFileSync(path.join(dir, 'Unravis', 'factory', 'thread-census.json'), 'utf8'));
  assert.deepEqual(stored.threads, threads);
  assert.ok(Number.isFinite(Date.parse(stored.at)));
  assert.ok(Math.abs(Date.now() - Date.parse(stored.at)) < 5000);
});

test('invalid-list-rejected', (t) => {
  const file = path.join(temp(t), 'census.json');
  for (const value of [{}, [{ title: 'x', state: 'active' }], [{ ...threads[0], lastActivity: 'bad' }]]) {
    assert.throws(() => writeCensus(value, { file }));
  }
  assert.equal(fs.existsSync(file), false);
});

test('missing-file-unknown', (t) => {
  assert.deepEqual(readCensus({ file: path.join(temp(t), 'missing') }), { status: 'unknown', at: null, ageMs: null, threads: [], threadCount: null });
});

test('factory-census-registered', (t) => {
  const dir = temp(t);
  const input = path.join(dir, 'threads.json');
  fs.writeFileSync(input, JSON.stringify(threads));
  const factory = fileURLToPath(new URL('../factory.mjs', import.meta.url));
  const result = spawnSync(process.execPath, [factory, 'census', '--from', input], { encoding: 'utf8', env: { ...process.env, LOCALAPPDATA: dir } });
  assert.equal(result.status, 0, result.stderr);
  assert.deepEqual(JSON.parse(fs.readFileSync(path.join(dir, 'Unravis', 'factory', 'thread-census.json'), 'utf8')).threads, threads);
});

test('census-is-not-unknown-command', (t) => {
  const result = spawnSync(process.execPath, [fileURLToPath(new URL('../factory.mjs', import.meta.url)), '--root', temp(t), 'census', '--from', '-'], {
    input: '[]', encoding: 'utf8', env: { ...process.env, LOCALAPPDATA: temp(t) },
  });
  assert.doesNotMatch(result.stderr, /unknown command/i);
  assert.equal(result.status, 0, result.stderr);
});

test('empty-and-invalid-timestamps', (t) => {
  const file = path.join(temp(t), 'census.json');
  const now = new Date('2026-12-08T12:00:00Z');
  writeCensus([], { file, now });
  const stored = JSON.parse(fs.readFileSync(file, 'utf8'));
  assert.match(stored.emptyListMeaning, /list call returned nothing/i);
  assert.equal(readCensus({ file, now }).threadCount, 0);
  for (const at of ['bad', '2026-12-08T12:05:01Z']) {
    fs.writeFileSync(file, JSON.stringify({ ...stored, at }));
    const result = readCensus({ file, now });
    assert.equal(result.status, 'unknown');
    assert.equal(result.reason, at === 'bad' ? 'invalid timestamp' : 'timestamp in the future');
    assert.equal(result.ageMs, null);
  }
});

test('default-stdin', (t) => {
  const dir = temp(t);
  const result = spawnSync(process.execPath, [fileURLToPath(new URL('./census.mjs', import.meta.url))], {
    input: '[]', encoding: 'utf8', env: { ...process.env, LOCALAPPDATA: dir },
  });
  assert.equal(result.status, 0, result.stderr);
  assert.equal(readCensus({ file: path.join(dir, 'Unravis', 'factory', 'thread-census.json') }).threadCount, 0);
});

test('age-computed', (t) => {
  const file = path.join(temp(t), 'census.json');
  writeCensus(threads, { file, now: new Date('2026-12-08T12:00:00Z') });
  const result = readCensus({ file, now: new Date('2026-12-08T12:01:30Z') });
  assert.equal(result.ageMs, 90000);
  assert.equal(result.status, 'seen');
  assert.deepEqual(result.threads, threads);
});
