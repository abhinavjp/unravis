import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { main, readTouches, reasons, recordTouch, touchPath } from './touch.mjs';

const factory = fileURLToPath(new URL('../factory.mjs', import.meta.url));
const clock = (at) => () => Date.parse(at);

function fixture(t) {
  const local = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-touch-'));
  t.after(() => fs.rmSync(local, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: local };
  return { env, file: touchPath(env) };
}

function run(env, ...args) {
  return spawnSync(process.execPath, [factory, 'touch', ...args], {
    env: { ...process.env, ...env }, encoding: 'utf8', windowsHide: true,
  });
}

test('touch-recorded', (t) => {
  const { env, file } = fixture(t);
  const at = '2026-12-09T12:00:00.000Z';
  assert.deepEqual(reasons, ['decision', 'approval', 'live check', 'direction', 'feedback', 'nudge', 'routine approval']);
  assert.deepEqual(main(['--reason', 'decision'], { env, now: clock(at) }), { at, reason: 'decision' });
  assert.equal(fs.readFileSync(file, 'utf8'), '{"at":"2026-12-09T12:00:00.000Z","reason":"decision"}\n');
  for (const reason of reasons) {
    assert.deepEqual(recordTouch(reason, { env, now: clock(at) }), { at, reason });
  }
  const cli = run(env, 'live check');
  assert.equal(cli.status, 0, cli.stderr);
  assert.equal(JSON.parse(cli.stdout).reason, 'live check');
  const summary = run(env, '--summary');
  assert.equal(summary.status, 0, summary.stderr);
  assert.equal(JSON.parse(summary.stdout).sampleSize, reasons.length + 2);
});

test('unknown-reason-refused', (t) => {
  const { env, file } = fixture(t);
  for (const reason of [undefined, '', 'Decision', 'unknown', 'feedback ', 'routine']) {
    assert.throws(() => recordTouch(reason, { env, now: clock('2026-12-09T12:00:00Z') }), /Unknown touch reason/);
  }
  assert.throws(() => main(['decision', '--reason', 'nudge'], { env }), /one reason/);
  const cli = run(env, 'unknown');
  assert.notEqual(cli.status, 0);
  assert.match(cli.stderr, /Unknown touch reason/);
  assert.equal(fs.existsSync(file), false);
});

test('append-only-never-rewritten', async (t) => {
  const { env, file } = fixture(t);
  recordTouch('direction', { env, now: clock('2026-12-08T23:59:59Z') });
  const original = fs.readFileSync(file);
  recordTouch('nudge', { env, now: clock('2026-12-09T00:00:00Z') });
  const second = fs.readFileSync(file);
  assert.deepEqual(second.subarray(0, original.length), original);
  assert.deepEqual(JSON.parse(second.subarray(original.length).toString()), { at: '2026-12-09T00:00:00.000Z', reason: 'nudge' });
  assert.throws(() => recordTouch('not-a-reason', { env }), /Unknown touch reason/);
  assert.deepEqual(fs.readFileSync(file), second);
  const processes = Array.from({ length: 8 }, () => new Promise((resolve, reject) => {
    const child = spawn(process.execPath, [factory, 'touch', 'nudge'], {
      env: { ...process.env, ...env }, stdio: 'ignore', windowsHide: true,
    });
    child.on('error', reject);
    child.on('exit', (code) => code === 0 ? resolve() : reject(new Error(`touch exited ${code}`)));
  }));
  await Promise.all(processes);
  assert.deepEqual(fs.readFileSync(file).subarray(0, second.length), second);
  const report = readTouches({ env, now: clock('2026-12-09T12:00:00Z') });
  assert.equal(report.sampleSize, 10);
  assert.equal(report.perReason.nudge, 9);
});

test('counts-per-reason-and-week', (t) => {
  const { env } = fixture(t);
  const rows = [
    ['decision', '2020-12-28T00:00:00Z'],
    ['nudge', '2021-01-03T23:59:59Z'],
    ['nudge', '2021-01-04T00:00:00Z'],
    ['routine approval', '2021-01-05T12:00:00Z'],
    ['feedback', '2021-01-11T00:00:00Z'],
  ];
  for (const [reason, at] of rows) recordTouch(reason, { env, now: clock(at) });
  const result = readTouches({ env, now: clock('2021-01-12T00:00:00Z') });
  assert.equal(result.unknown, false);
  assert.equal(result.source, 'touches.jsonl');
  assert.equal(result.observedAt, '2021-01-12T00:00:00.000Z');
  assert.equal(result.sampleSize, 5);
  assert.deepEqual(result.perReason, { decision: 1, approval: 0, 'live check': 0, direction: 0, feedback: 1, nudge: 2, 'routine approval': 1 });
  assert.deepEqual(Object.keys(result.perWeek), ['2020-W53', '2021-W01', '2021-W02']);
  assert.equal(result.perWeek['2020-W53'].sampleSize, 2);
  assert.equal(result.perWeek['2020-W53'].perReason.decision, 1);
  assert.equal(result.perWeek['2020-W53'].perReason.nudge, 1);
  assert.equal(result.perWeek['2021-W01'].sampleSize, 2);
  assert.equal(result.perWeek['2021-W01'].perReason['routine approval'], 1);
  assert.equal(result.perWeek['2021-W02'].perReason.feedback, 1);
});

test('empty-log-is-unknown-not-zero', (t) => {
  const { env, file } = fixture(t);
  const options = { env, now: clock('2026-12-09T12:00:00Z') };
  const missing = readTouches(options);
  assert.equal(missing.unknown, true);
  assert.equal(missing.reason, 'missing log');
  assert.equal(missing.since, '2026-12-09T12:00:00.000Z');
  assert.equal(missing.sampleSize, null);
  assert.equal(missing.perReason, null);
  assert.equal(missing.perWeek, null);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, '');
  assert.equal(readTouches(options).reason, 'empty log');
  recordTouch('decision', options);
  fs.appendFileSync(file, '{"at":');
  assert.equal(readTouches(options).unknown, true);
  assert.equal(readTouches(options).sampleSize, null);
  assert.equal(readTouches({ ...options, limit: 1 }).reason, 'log exceeds read limit');
  fs.writeFileSync(file, '{"at":"2026-12-09T12:00:00.000Z","reason":"unknown"}\n');
  assert.equal(readTouches(options).unknown, true);
  fs.writeFileSync(file, '{"at":broken}\n');
  assert.equal(readTouches(options).reason, 'invalid log entry');
  fs.writeFileSync(file, '{"at":"2026-12-09T12:00:00.000Z","reason":"decision"}\n'.repeat(1000));
  assert.equal(readTouches(options).sampleSize, 1000);
});
