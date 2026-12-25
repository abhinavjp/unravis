// The cleanup watch (BL-1380): real files and the real watchdog pass; the scheduler and the hub are replaced. Run: node --test tools/factory/watchdog/test-storage-watch.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { executeAction, executeAllowed, recoveryFor, STORAGE_TASK, startTask } from './lib/actions.mjs';
import { episodeAlerts } from './lib/alerts.mjs';
import { buildPaths } from './lib/paths.mjs';
import { storageFile, storageRow } from './lib/storage-watch.mjs';
import { runWatchdog } from './watchdog.mjs';

const MIN = 60_000;
const T0 = Date.parse('2026-12-25T09:00:00Z');
const GB = 2 ** 30;

function rig(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'storage-watch-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const p = (...x) => path.join(root, ...x);
  for (const d of ['factory', 'maint', 'claude', 'desktop', 'rcslot', 'ci']) fs.mkdirSync(p(d));
  const state = p('factory');
  const r = { state, file: storageFile(state), started: [], guardWorks: false, now: T0,
    // What the storage guard writes (tools/maint/StorageGuard.ps1, schema 1).
    guard: (at, cleanup = {}, level = 'ok', extra = {}) => fs.writeFileSync(r.file, JSON.stringify({
      schema: 1, ts: new Date(at).toISOString(), taskName: STORAGE_TASK, admitHeavy: level !== 'critical',
      drives: { C: { freeBytes: 3 * GB, level }, D: { freeBytes: 80 * GB, level: 'ok' } }, cleanup: { result: 'ok', ineffectiveRuns: 0, ...cleanup }, ...extra })),
    look: (min, o) => storageRow(state, T0 + min * MIN, o),
    // One watchdog pass, as the scheduled task runs it.
    pass: async (min, act = true) => {
      r.now = T0 + min * MIN;
      const paths = buildPaths([...(act ? ['--act'] : []), '--state-dir', state, '--claude-home', p('claude'), '--desktop-root', p('desktop'), '--temp-root', root,
        '--rcslot-dir', p('rcslot'), '--ci-store', p('ci')], {}, () => r.now);
      const result = await runWatchdog(paths, {
        checkHub: () => ({ status: 'ok', jobs: [] }), lookupWindows: () => ({ starts: new Map(), tasks: [] }), rcFacts: null, slotLockHeld: () => false,
        execute: (command, args) => { r.started.push([min, command, ...args]); if (r.guardWorks) r.guard(r.now + 1000); }, allow: undefined });
      const open = result.open.filter((e) => e.id === 'task:storage-cleanup');
      return { open, alerts: episodeAlerts(open, r.now), actions: result.actions };
    } };
  return r;
}

test('the state file is the sibling of the factory folder', () => {
  assert.equal(storageFile(path.join('x', 'Unravis', 'factory')), path.resolve('x', 'Unravis', 'maint', 'storage-state.json'));
});

test('not installed yet is no problem; a file that was there and is gone is one', (t) => {
  const r = rig(t);
  assert.equal(r.look(0), null);
  assert.equal(fs.existsSync(path.join(r.state, 'storage-watch.json')), false);
  r.guard(T0);
  assert.equal(r.look(1), null);
  fs.rmSync(r.file);
  assert.equal(r.look(10).class, 'cleanup-stopped');
});

test('stale after 20 minutes awake, not at 20 and not because the PC slept', (t) => {
  const r = rig(t);
  r.guard(T0);
  assert.equal(r.look(0), null);
  assert.equal(r.look(10), null);
  assert.equal(r.look(20), null);
  assert.match(r.look(30).evidence[0], /last ran 30 minutes ago/u);
  // Eight hours asleep: the guard gets 20 minutes after the first look, then it counts.
  const wake = 30 + 480;
  assert.equal(r.look(wake), null);
  assert.equal(r.look(wake + 10), null);
  assert.equal(r.look(wake + 20), null);
  assert.equal(r.look(wake + 30).class, 'cleanup-stopped');
  r.guard(T0 + (wake + 39) * MIN);
  assert.equal(r.look(wake + 40), null);
});

test('a watchdog that skips one pass still sees a dead guard', (t) => {
  const r = rig(t);
  r.guard(T0);
  r.look(0);
  assert.equal(r.look(20), null);
  assert.equal(r.look(40).class, 'cleanup-stopped');
});

test('what cannot be understood is a failure, never "all is well"', (t) => {
  const r = rig(t);
  r.guard(T0);
  r.look(0);
  const good = JSON.parse(fs.readFileSync(r.file, 'utf8'));
  for (const bad of ['', '{', 'null', '[]', '{"schema":2}', JSON.stringify({ ...good, schema: 2 }), JSON.stringify({ ...good, ts: 'soon' }), JSON.stringify({ ...good, drives: {} }),
    JSON.stringify({ ...good, drives: { C: { level: 'fine' } } }), JSON.stringify({ ...good, cleanup: null }), JSON.stringify({ ...good, cleanup: { result: 'great' } }),
    JSON.stringify({ ...good, cleanup: { result: 'ineffective' } }), JSON.stringify({ ...good, ts: new Date(T0 + 60 * MIN).toISOString() })]) {
    fs.writeFileSync(r.file, bad);
    assert.equal(r.look(1)?.class, 'cleanup-stopped', bad);
  }
  fs.writeFileSync(r.file, '\uFEFF' + JSON.stringify(good)); // Windows PowerShell writes a byte order mark
  assert.equal(r.look(1), null);
});

test('a dry run writes no memory', (t) => {
  const r = rig(t);
  r.guard(T0);
  r.look(0, { remember: false });
  assert.equal(fs.existsSync(path.join(r.state, 'storage-watch.json')), false);
});

test('a stopped guard is started by the watchdog; only its new file closes the problem, and the owner hears nothing', async (t) => {
  const r = rig(t);
  r.guard(T0);
  for (const m of [0, 10, 20]) assert.deepEqual((await r.pass(m)).open, []);
  assert.deepEqual(r.started, []);
  r.guardWorks = true;
  const found = await r.pass(30);
  assert.equal(found.open[0].class, 'cleanup-stopped');
  assert.deepEqual(r.started, [[30, 'Start-ScheduledTask', '-TaskName', STORAGE_TASK]]);
  assert.deepEqual(found.alerts, []);
  assert.deepEqual((await r.pass(40)).open, []);
  assert.equal(r.started.length, 1);
});

test('a guard that stays dead: three starts, then the owner is told once, then recovery ends it', async (t) => {
  const r = rig(t);
  r.guard(T0);
  const told = new Set();
  let first = null;
  for (let m = 0; m <= 240; m += 10) {
    const { alerts } = await r.pass(m);
    for (const a of alerts) { told.add(a.id); first ??= { m, starts: r.started.length, a }; }
  }
  assert.equal(r.started.length, 3);
  assert.equal(told.size, 1);
  assert.equal(first.starts, 3);
  assert(first.m >= r.started[2][0] + 10, 'the last start had its time');
  assert.equal(first.a.title, 'Unravis disk cleanup has stopped');
  r.guard(T0 + 249 * MIN);
  const after = await r.pass(250);
  assert.deepEqual([after.open, after.alerts], [[], []]);
});

test('a failed cleanup is started again and ends with a good one', async (t) => {
  const r = rig(t);
  for (const m of [0, 10]) { r.guard(T0 + m * MIN, { result: 'failed', ineffectiveRuns: 1 }, 'critical'); await r.pass(m); }
  assert.equal(r.started.length, 1);
  r.guard(T0 + 20 * MIN);
  assert.deepEqual((await r.pass(20)).open, []);
});

test('cleanup that cannot free more on a full drive is told at once and starts nothing', async (t) => {
  const r = rig(t);
  r.guard(T0, { result: 'ineffective', ineffectiveRuns: 5 }, 'critical');
  assert.deepEqual((await r.pass(0)).open, []);
  r.guard(T0 + 10 * MIN, { result: 'ineffective', ineffectiveRuns: 6 }, 'warn');
  assert.deepEqual((await r.pass(10)).open, []);
  r.guard(T0 + 20 * MIN, { result: 'ineffective', ineffectiveRuns: 6 }, 'critical');
  const full = await r.pass(20);
  assert.equal(full.alerts[0].title, 'A drive is nearly full');
  assert.match(full.alerts[0].text, /drive C: has 3 GB free\. You choose what may go/u);
  assert.deepEqual(r.started, []);
});

test('the watchdog may start this one task and nothing like it', async () => {
  assert.deepEqual(recoveryFor({ class: 'cleanup-stopped' }), startTask(STORAGE_TASK));
  assert.equal(recoveryFor({ class: 'cleanup-ineffective' }), null);
  const ran = [];
  // The real way to PowerShell, with only the last step replaced.
  const execute = (cmd, args) => executeAllowed(cmd, args, async (...x) => { ran.push(JSON.stringify(x)); return ''; });
  await executeAction(startTask(STORAGE_TASK), execute);
  assert.equal(ran.length, 1);
  assert.match(ran[0], /Start-ScheduledTask.*Unravis-StorageGuard/u);
  for (const action of [startTask('Unravis-StorageGuard2'), ['Stop-ScheduledTask', ['-TaskName', STORAGE_TASK]]]) {
    await assert.rejects(async () => executeAction(action, execute));
    await assert.rejects(async () => execute(...action));
  }
  assert.equal(ran.length, 1);
});
