// The quiet watch (BL-1342): real files, the task scheduler and the notification are replaced. Run: node --test tools/factory/watchdog/test-quiet-watch.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { REFRESH_TASK } from './lib/actions.mjs';
import { lastPass, quietPulse, quietWatch, startWatchdog, taskState, WATCHDOG_TASK } from './lib/quiet-watch.mjs';
import { main } from './packet.mjs';

const MIN = 60_000;
const T0 = Date.parse('2026-12-25T09:00:00Z');

function rig(t, { task = 'Ready', shown = 'shown' } = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'quiet-watch-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const calls = { states: 0, starts: [], shows: [], withdrawn: [] };
  const r = { dir, calls, task, shown,
    pass: (at, mode = 'act') => fs.appendFileSync(path.join(dir, 'watchdog.log'), JSON.stringify({ at: new Date(at).toISOString(), mode }) + '\n'),
    read: () => JSON.parse(fs.readFileSync(path.join(dir, 'quiet-watch.json'), 'utf8')),
    look: (now) => quietWatch(dir, { now,
      state: async () => { calls.states++; if (r.task instanceof Error) throw r.task; return r.task; },
      start: async (name) => { calls.starts.push(name); if (r.startFails) throw new Error('no'); },
      show: async (item) => { calls.shows.push(item); return r.shown; },
      withdraw: async (id) => { calls.withdrawn.push(id); return 'withdrawn'; } }),
    // The pulse: one look a minute, both ends included.
    minutes: async (from, to) => { let last; for (let m = from; m <= to; m++) last = await r.look(T0 + m * MIN); return last; } };
  return r;
}

test('a watchdog that keeps passing costs no scheduler call', async (t) => {
  const r = rig(t);
  for (let m = 0; m <= 90; m++) { if (m % 10 === 0) r.pass(T0 + m * MIN); assert.equal(await r.look(T0 + m * MIN), 'ok'); }
  assert.deepEqual(r.calls, { states: 0, starts: [], shows: [], withdrawn: [] });
});

test('a quiet watchdog is started once, and nobody is told when that helps', async (t) => {
  const r = rig(t);
  r.pass(T0);
  assert.equal(await r.minutes(0, 29), 'ok');
  assert.equal(await r.look(T0 + 30 * MIN), `started ${WATCHDOG_TASK}`);
  await r.minutes(31, 34);
  r.pass(T0 + 34 * MIN);
  assert.equal(await r.look(T0 + 35 * MIN), 'recovered');
  assert.deepEqual(r.calls.starts, [WATCHDOG_TASK]);
  assert.deepEqual([r.calls.shows, r.calls.withdrawn], [[], []]);
  assert.equal(r.read().episode, null);
  assert.equal(r.read().history[0].result, 'recovered');
});

test('when the one start does not help the owner is told once, and the notification goes away after the next pass', async (t) => {
  const r = rig(t);
  r.pass(T0);
  await r.minutes(0, 44);
  assert.equal(r.calls.shows.length, 0);
  assert.equal(await r.look(T0 + 45 * MIN), 'told');
  await r.minutes(46, 300);
  assert.deepEqual([r.calls.starts.length, r.calls.shows.length], [1, 1], 'no second start and no second notification');
  assert.match(r.calls.shows[0].text, /did not help/u);
  r.pass(T0 + 300 * MIN);
  assert.equal(await r.look(T0 + 301 * MIN), 'recovered');
  assert.deepEqual(r.calls.withdrawn, [r.calls.shows[0].id]);
  assert.equal(r.read().toWithdraw, null);
});

test('a later quiet spell gets its own start', async (t) => {
  const r = rig(t);
  r.pass(T0);
  await r.minutes(0, 31);
  r.pass(T0 + 32 * MIN);
  await r.minutes(32, 62);
  assert.equal(r.calls.starts.length, 2);
});

test('sleep: time this PC was not running does not count, and a full half hour starts again', async (t) => {
  const r = rig(t);
  r.pass(T0);
  await r.minutes(0, 5);
  assert.equal(await r.look(T0 + 480 * MIN), 'grace');
  assert.equal(await r.minutes(481, 509), 'grace');
  assert.equal(await r.look(T0 + 510 * MIN), `started ${WATCHDOG_TASK}`);
});

test('several sleeps: one new start after each, one notification in all, withdrawn after the next pass', async (t) => {
  const r = rig(t);
  r.pass(T0);
  for (let day = 0; day < 4; day++) await r.minutes(day * 1440, day * 1440 + 120);
  assert.deepEqual([r.calls.starts.length, r.calls.shows.length, r.calls.withdrawn.length], [4, 1, 0]);
  r.pass(T0 + 4 * 1440 * MIN);
  assert.equal(await r.look(T0 + 4 * 1440 * MIN), 'recovered');
  assert.deepEqual(r.calls.withdrawn, [r.calls.shows[0].id]);
});

test('several sleeps with the task switched off: said once, never started, and few scheduler calls', async (t) => {
  const r = rig(t, { task: 'Disabled' });
  r.pass(T0);
  for (let day = 0; day < 4; day++) await r.minutes(day * 1440, day * 1440 + 120);
  assert.deepEqual([r.calls.starts.length, r.calls.shows.length, r.calls.withdrawn.length, r.calls.states], [0, 1, 0, 4]);
});

test('told as switched off, then switched on but still not running: started, and told as stopped', async (t) => {
  const r = rig(t, { task: 'Disabled' });
  r.pass(T0);
  await r.minutes(0, 60);
  r.task = 'Ready';
  await r.minutes(1440, 1500);
  assert.equal(r.calls.starts.length, 1);
  assert.deepEqual(r.calls.shows.map((s) => /switched off/u.test(s.title)), [true, false]);
});

test('told as switched off, switched on after a sleep, and it runs: the notification goes away', async (t) => {
  const r = rig(t, { task: 'Disabled' });
  r.pass(T0);
  await r.minutes(0, 40);
  await r.minutes(600, 629);
  r.task = 'Ready';
  assert.equal(await r.look(T0 + 630 * MIN), `started ${WATCHDOG_TASK}`);
  r.pass(T0 + 631 * MIN);
  assert.equal(await r.look(T0 + 631 * MIN), 'recovered');
  assert.deepEqual(r.calls.withdrawn, [r.calls.shows[0].id]);
});

test('after a sleep, one failed look at the scheduler does not cost the new start, and the tries are limited', async (t) => {
  const r = rig(t);
  r.pass(T0);
  await r.minutes(0, 60);
  r.task = new Error('busy');
  await r.minutes(600, 630);
  r.task = 'Ready';
  assert.equal(await r.look(T0 + 631 * MIN), `started ${WATCHDOG_TASK}`);
  r.task = new Error('busy');
  const before = r.calls.states;
  await r.minutes(1200, 1300);
  assert.equal(r.calls.states - before, 5);
  assert.equal(r.calls.shows.length, 1);
});

test('a pass that began before the quiet spell and finished in it counts as recovery', async (t) => {
  const r = rig(t);
  r.pass(T0);
  await r.minutes(0, 30);
  r.pass(T0 + 29 * MIN);
  assert.equal(await r.look(T0 + 31 * MIN), 'recovered');
});

test('a switched-off task is never started, and is said once', async (t) => {
  const r = rig(t, { task: 'Disabled' });
  r.pass(T0);
  await r.minutes(0, 120);
  assert.deepEqual([r.calls.starts, r.calls.shows.length], [[], 1]);
  assert.match(r.calls.shows[0].title, /switched off/u);
});

test('a missing task is registered again through the refresh task', async (t) => {
  const r = rig(t, { task: 'Missing' });
  r.pass(T0);
  assert.equal(await r.minutes(0, 30), `started ${REFRESH_TASK}`);
});

test('a hanging pass is not started twice at the same time; it is started when it has ended', async (t) => {
  const r = rig(t, { task: 'Running' });
  r.pass(T0);
  await r.minutes(0, 40);
  assert.deepEqual(r.calls.starts, []);
  r.task = 'Ready';
  assert.equal(await r.look(T0 + 41 * MIN), `started ${WATCHDOG_TASK}`);
});

test('an unreadable scheduler starts nothing, and the owner still hears about it', async (t) => {
  const r = rig(t, { task: new Error('access denied') });
  r.pass(T0);
  assert.equal(await r.minutes(0, 45), 'told');
  assert.deepEqual(r.calls.starts, []);
  assert.match(r.calls.shows[0].text, /could not be started/u);
});

test('a start that fails is not tried again in the same spell', async (t) => {
  const r = rig(t);
  r.startFails = true;
  r.pass(T0);
  assert.equal(await r.minutes(0, 45), 'told');
  assert.equal(r.calls.starts.length, 1);
});

test('a notification that cannot be shown is tried five times', async (t) => {
  const r = rig(t, { shown: 'not shown (off)' });
  r.pass(T0);
  await r.minutes(0, 90);
  assert.equal(r.calls.shows.length, 5);
  r.pass(T0 + 91 * MIN);
  await r.look(T0 + 91 * MIN);
  assert.equal(r.calls.withdrawn.length, 1, 'one of them may be up');
});

test('a notification that timed out may be up: it is not shown again, and it is withdrawn', async (t) => {
  const r = rig(t, { shown: 'not shown (timed out)' });
  r.pass(T0);
  await r.minutes(0, 90);
  assert.equal(r.calls.shows.length, 1);
  r.pass(T0 + 91 * MIN);
  await r.look(T0 + 91 * MIN);
  assert.equal(r.calls.withdrawn.length, 1);
});

test('a dry run, a future time and a broken line are not a pass', (t) => {
  const r = rig(t);
  const log = path.join(r.dir, 'watchdog.log');
  assert.equal(lastPass(log, T0), null);
  r.pass(T0 - 40 * MIN);
  r.pass(T0 - MIN, 'dry-run');
  r.pass(T0 + 60 * MIN);
  fs.appendFileSync(log, '{"at":"2026-12\n');
  assert.equal(lastPass(log, T0), T0 - 40 * MIN);
});

test('a damaged state file starts the watch afresh', async (t) => {
  const r = rig(t);
  fs.writeFileSync(path.join(r.dir, 'quiet-watch.json'), '{');
  assert.equal(await r.look(T0), 'grace');
  assert.equal(r.read().watchingSince, T0);
});

test('the off switch stops the watch in both directions', async (t) => {
  const r = rig(t);
  await r.look(T0);
  fs.writeFileSync(path.join(r.dir, 'quiet-watch.off'), '');
  assert.equal(await r.look(T0 + 60 * MIN), 'off');
  assert.equal(quietPulse(r.dir, T0 + 60 * MIN), null);
});

test('the watchdog reports a quiet pulse, but not on a PC where it never ran', async (t) => {
  const r = rig(t);
  assert.equal(quietPulse(r.dir, T0), null);
  await r.look(T0);
  assert.equal(quietPulse(r.dir, T0 + 29 * MIN), null);
  assert.equal(quietPulse(r.dir, T0 + 30 * MIN).class, 'pulse-quiet');
});

test('only the two watchdog tasks can be started, and names are quoted', async () => {
  const scripts = [];
  const shell = async (script) => { scripts.push(script); return 'Ready\r\n'; };
  assert.equal(await taskState(WATCHDOG_TASK, shell), 'Ready');
  await startWatchdog(WATCHDOG_TASK, shell);
  assert.match(scripts[1], /^Start-ScheduledTask -TaskName 'Unravis-FactoryWatchdog' -ErrorAction Stop$/u);
  await assert.rejects(startWatchdog('Unravis-Worker', shell), /may start/u);
  assert.equal(scripts.length, 2);
});

test('the pulse looks before it advances packets, not for one named packet, and a failing look never stops them', async (t) => {
  const r = rig(t);
  const lines = [];
  const run = (args, quiet) => main(['advance', ...args, '--state-dir', r.dir], { print: (l) => lines.push(l), env: {}, quiet });
  let looked = 0;
  assert.equal(await run([], async (dir) => { looked++; assert.equal(dir, r.dir); return 'ok'; }), 0);
  assert.equal(await run(['--packet', 'x'], async () => { looked++; return 'ok'; }), 0);
  assert.equal(looked, 1);
  assert.equal(await run([], async () => { throw new Error('disk full'); }), 0);
  assert.ok(lines.some((l) => /quiet watch: failed \(disk full\)/u.test(l)));
  assert.equal(lines.filter((l) => l.startsWith('pass ')).length, 3);
});
