// The cleanup watch (BL-1380): real files and the real watchdog pass; the scheduler and the hub are replaced. Run: node --test tools/factory/watchdog/test-storage-watch.mjs
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { setTimeout as sleep } from 'node:timers/promises';
import { executeAction, executeAllowed, MAINT_INSTALL, maintInstall, recoveryFor, STORAGE_TASK, startTask } from './lib/actions.mjs';
import { episodeAlerts } from './lib/alerts.mjs';
import { withWatchdogLock } from './lib/episodes.mjs';
import { buildPaths } from './lib/paths.mjs';
import { maintRow, storageFile, storageRow } from './lib/storage-watch.mjs';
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
      drives: { C: { freeBytes: 3 * GB, level }, D: { freeBytes: 80 * GB, level: 'ok' } }, cleanup: { result: 'ok', ineffectiveRuns: 0, endedAt: new Date(at).toISOString(), ...cleanup }, ...extra })),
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
  r.guard(T0 + 39 * MIN);
  assert.equal(r.look(40), null);
  // Eight hours asleep do not count; the time awake before and after does.
  const wake = 40 + 480;
  for (const m of [0, 10]) assert.equal(r.look(wake + m), null);
  assert.equal(r.look(wake + 20).class, 'cleanup-stopped');
  // Sleep is no recovery: the problem is still there after the next night.
  assert.equal(r.look(wake + 500).class, 'cleanup-stopped');
  r.guard(T0 + (wake + 509) * MIN);
  assert.equal(r.look(wake + 510), null);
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

const FILES = [['Housekeeping.ps1', 'maint'], ['Clean-Scratch.ps1', 'maint'], ['StorageGuard.ps1', 'maint'], ['HiddenTask.ps1', 'factory/tasklog'], ['docker-owner.mjs', 'ci', 'ci'],
  ['peer.mjs', 'factory/dashboard', 'factory/dashboard']];
// An installed cleanup and a runtime that holds the same files; install() is what the real installer does with them.
function installs(t) {
  const r = rig(t);
  const maint = path.dirname(r.file), runtime = path.join(path.dirname(r.state), 'runtime');
  const put = (file, text) => { fs.mkdirSync(path.dirname(file), { recursive: true }); fs.writeFileSync(file, text); };
  for (const [name, from] of FILES) put(path.join(runtime, 'tools', from, name), `${name} 1`);
  const git = (...a) => { const g = spawnSync('git', ['-C', runtime, '-c', 'user.name=t', '-c', 'user.email=t@t', '-c', 'core.hooksPath=none', ...a], { encoding: 'utf8', windowsHide: true }); assert.equal(g.status, 0, g.stderr); };
  git('init', '-q'); git('add', '-A'); git('commit', '-qm', 'one');
  const install = () => { for (const [name, from, to = ''] of FILES) put(path.join(maint, to, name), fs.readFileSync(path.join(runtime, 'tools', from, name))); };
  return { ...r, maint, runtime, put, install, row: () => maintRow(r.state, runtime) };
}

test('an outdated cleanup is found file by file; none installed or an incomplete runtime is not that problem', (t) => {
  const r = installs(t);
  assert.equal(r.row(), null, 'not installed');
  r.install();
  assert.equal(r.row(), null, 'the same');
  for (const [name, from, to = ''] of FILES) {
    r.put(path.join(r.runtime, 'tools', from, name), 'newer');
    assert.match(r.row().evidence[0], new RegExp(name.replace('.', '\\.'), 'u'));
    r.install();
    assert.equal(r.row(), null);
    if (name === 'Housekeeping.ps1') continue;
    fs.rmSync(path.join(r.maint, to, name));
    assert.equal(r.row()?.class, 'cleanup-outdated', `${name} missing`);
    r.install();
  }
  fs.rmSync(path.join(r.runtime, 'tools', 'maint', 'StorageGuard.ps1'));
  assert.equal(r.row(), null, 'runtime incomplete');
});

async function updates(r, works, minutes) {
  const paths = buildPaths(['--act', '--state-dir', r.state, '--claude-home', path.join(r.maint, 'none'), '--desktop-root', path.join(r.maint, 'none'), '--temp-root', r.maint,
    '--rcslot-dir', path.join(r.maint, 'none'), '--ci-store', path.join(r.maint, 'none')], {}, () => r.now);
  const starts = [], alerts = new Set();
  for (const m of minutes) {
    r.now = T0 + m * MIN;
    r.guard(r.now);
    const result = await runWatchdog(paths, { runtimeDir: r.runtime, checkHub: () => ({ status: 'ok', jobs: [] }), lookupWindows: () => ({ starts: new Map(), tasks: [] }), rcFacts: null,
      slotLockHeld: () => false, execute: (cmd, args) => { starts.push([m, cmd, ...args]); if (works) r.install(); }, allow: undefined });
    for (const a of episodeAlerts(result.open, r.now)) alerts.add(a.title);
  }
  return { starts, alerts: [...alerts] };
}

test('a file that was changed by hand is never replaced, an older one with other line endings is', async (t) => {
  const r = installs(t);
  r.install();
  const guard = path.join(r.maint, 'StorageGuard.ps1');
  r.put(path.join(r.runtime, 'tools', 'maint', 'StorageGuard.ps1'), 'line\n');
  spawnSync('git', ['-C', r.runtime, '-c', 'user.name=t', '-c', 'user.email=t@t', 'commit', '-qam', 'two'], { windowsHide: true });
  r.put(path.join(r.runtime, 'tools', 'maint', 'StorageGuard.ps1'), 'line 2\n');
  r.put(guard, 'line\n');
  assert.equal(r.row()?.class, 'cleanup-outdated');
  r.put(guard, 'by hand');
  assert.equal(r.row()?.class, 'cleanup-changed');
  r.put(path.join(r.runtime, 'tools', 'maint', 'Clean-Scratch.ps1'), 'fixed');
  const { starts, alerts } = await updates(r, true, every10(60));
  assert.deepEqual([starts, alerts], [[], []]);
  assert.equal(fs.readFileSync(guard, 'utf8'), 'by hand');
  fs.rmSync(path.join(r.runtime, '.git'), { recursive: true, force: true });
  assert.equal(r.row()?.class, 'cleanup-changed', 'no answer from git is not a yes');
});

test('a merged cleanup fix is installed once and then stays quiet', async (t) => {
  const r = installs(t);
  r.install();
  r.put(path.join(r.runtime, 'tools', 'maint', 'Clean-Scratch.ps1'), 'fixed');
  const { starts, alerts } = await updates(r, true, every10(120));
  assert.deepEqual(starts, [[10, 'Install-DiskCleanup']]);
  assert.deepEqual(alerts, []);
  assert.equal(fs.readFileSync(path.join(r.maint, 'Clean-Scratch.ps1'), 'utf8'), 'fixed');
});

test('an install that keeps failing stops after three, leaves the old copy and tells the owner', async (t) => {
  const r = installs(t);
  r.install();
  r.put(path.join(r.runtime, 'tools', 'maint', 'Clean-Scratch.ps1'), 'fixed');
  const { starts, alerts } = await updates(r, false, every10(300));
  assert.equal(starts.length, 3);
  assert.deepEqual(alerts, ['Unravis disk cleanup could not update itself']);
  assert.equal(fs.readFileSync(path.join(r.maint, 'Clean-Scratch.ps1'), 'utf8'), 'Clean-Scratch.ps1 1');
});

test('the installer takes no arguments and never switches on a task that is off', async () => {
  assert.deepEqual(recoveryFor({ class: 'cleanup-outdated' }), MAINT_INSTALL);
  const ran = [];
  const execute = (cmd, args) => executeAllowed(cmd, args, async (...x) => { ran.push(x); return ''; });
  await executeAction(MAINT_INSTALL, execute);
  assert.equal(ran.length, 1);
  await assert.rejects(async () => executeAction([MAINT_INSTALL[0], ['-Repo', 'x']], execute));
  await assert.rejects(async () => execute(MAINT_INSTALL[0], ['-Repo', 'x']));
  const script = maintInstall();
  assert.ok(script.indexOf("-eq 'Disabled') { throw") > 0 && script.indexOf("-eq 'Disabled') { throw") < script.indexOf('Start-Process'));
});

// Windows PowerShell reads the real script; the scheduler and the start are stand-ins, so nothing on this PC changes.
test('the install script itself: starts the runtime copy, or nothing when a task is off or gone', { skip: process.platform !== 'win32' }, (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'cleanup install '));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const file = path.join(root, 'Unravis', 'factory', 'runtime', 'tools', 'maint', 'Housekeeping.ps1');
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, '');
  const run = (state) => spawnSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', [
    `function Get-ScheduledTask { param($TaskName) ${state} }`, 'function Get-Command { [pscustomobject]@{ Source = "pwsh.exe" } }',
    'function Start-Process { param($FilePath, $WindowStyle, $ArgumentList) Write-Output ("STARTED " + ($ArgumentList -join " ")) }', maintInstall()].join('\n')],
  { encoding: 'utf8', windowsHide: true, env: { ...process.env, LOCALAPPDATA: root } });
  const good = run("[pscustomobject]@{ State = 'Ready' }");
  assert.equal(good.status, 0, good.stderr);
  assert.ok(good.stdout.includes(`& '${file}' -Install`), good.stdout);
  for (const bad of ["[pscustomobject]@{ State = $(if ($TaskName -like '*Guard') { 'Disabled' } else { 'Ready' }) }", "throw 'no such task'"]) {
    const r = run(bad);
    assert.notEqual(r.status, 0);
    assert.doesNotMatch(r.stdout, /STARTED/u);
  }
});

test('the started installer writes what it said and why it failed to its log, from a folder with a quote in its name', { skip: process.platform !== 'win32' }, async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "owner's cleanup "));
  t.after(() => fs.rmSync(root, { recursive: true, force: true, maxRetries: 20, retryDelay: 200 }));
  const factory = path.join(root, 'Unravis', 'factory'), file = path.join(factory, 'runtime', 'tools', 'maint', 'Housekeeping.ps1');
  fs.mkdirSync(path.dirname(file), { recursive: true });
  fs.writeFileSync(file, "param([switch]$Install) Write-Host \"said $Install\"; throw 'broke here'");
  const r = spawnSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command', `function Get-ScheduledTask { [pscustomobject]@{ State = 'Ready' } }\n${maintInstall()}`],
    { encoding: 'utf8', windowsHide: true, env: { ...process.env, LOCALAPPDATA: root } });
  assert.equal(r.status, 0, r.stderr);
  const log = path.join(factory, 'logs', 'cleanup-install.log');
  const read = () => { try { const b = fs.readFileSync(log); return b.toString(b[1] === 0 ? 'utf16le' : 'utf8'); } catch { return ''; } };
  for (let i = 0; i < 300 && !read().includes('broke here'); i += 1) await new Promise((ok) => setTimeout(ok, 100));
  assert.match(read(), /said True[\s\S]*broke here/u);
});

// Runs passes at the given minutes; before(m) writes what the guard would have written.
async function days(r, minutesAwake, before = () => {}) {
  let told = 0, withdrawn = 0, shown = new Set();
  for (const m of minutesAwake) {
    before(m);
    const { alerts } = await r.pass(m);
    const now = new Set(alerts.map((a) => a.id));
    told += [...now].filter((x) => !shown.has(x)).length;
    withdrawn += [...shown].filter((x) => !now.has(x)).length;
    shown = now;
  }
  return { told, withdrawn, starts: r.started.length };
}
const every10 = (until) => Array.from({ length: until / 10 + 1 }, (_, i) => i * 10);

test('a PC that sleeps often: a dead guard is still told, once, after three starts', async (t) => {
  for (const [awake, asleep] of [[60, 30], [20, 30], [100, 480]]) {
    const r = rig(t);
    r.guard(T0);
    // Within a day: after that every alert of this watchdog leaves the screen and stays on the dashboard.
    const at = every10(1400).filter((m) => m % (awake + asleep) <= awake);
    assert.deepEqual(await days(r, at), { told: 1, withdrawn: 0, starts: 3 }, `${awake}/${asleep}`);
  }
});

test('readings go on but every cleanup is cut off: three starts, then the owner is told', async (t) => {
  const r = rig(t);
  const endedAt = new Date(T0).toISOString();
  const cutOff = (m) => r.guard(T0 + m * MIN, { endedAt }, 'critical');
  assert.deepEqual(await days(r, every10(150), cutOff), { told: 0, withdrawn: 0, starts: 0 });
  assert.deepEqual(await days(r, every10(480).filter((m) => m > 150), cutOff), { told: 1, withdrawn: 0, starts: 3 });
  r.guard(T0 + 490 * MIN, { endedAt: new Date(T0 + 490 * MIN).toISOString() });
  assert.deepEqual((await r.pass(490)).open, []);
});

test('the same finish time written in a shorter form is not a second cleanup', async (t) => {
  const r = rig(t);
  const at = new Date(T0).toISOString().slice(0, 19);
  const guard = (m) => r.guard(T0 + m * MIN, { endedAt: `${at}.${m < 100 ? '1234560' : '123456'}Z` });
  assert.deepEqual(await days(r, every10(150), guard), { told: 0, withdrawn: 0, starts: 0 });
  guard(160);
  assert.equal((await r.pass(160)).open[0].class, 'cleanup-stopped');
});

test('a drive that moves around its limit is one message, and it ends when the pressure ends', async (t) => {
  const r = rig(t);
  const stuck = { result: 'ineffective', ineffectiveRuns: 7 };
  assert.deepEqual(await days(r, every10(130), (m) => r.guard(T0 + m * MIN, stuck, m % 20 ? 'warn' : 'critical')), { told: 1, withdrawn: 0, starts: 0 });
  r.guard(T0 + 140 * MIN, stuck, 'ok');
  assert.deepEqual((await r.pass(140)).open, []);
});

test('failures with a useless cleanup between them stay one problem', async (t) => {
  for (const level of ['warn', 'critical']) for (const cycle of [4, 2]) {
    const r = rig(t);
    const found = await days(r, every10(600), (m) => {
      const n = m / 10;
      const result = n % cycle === cycle - 1 ? 'ineffective' : 'failed';
      r.guard(T0 + m * MIN, { result, ineffectiveRuns: n + 1, endedAt: new Date(T0 + m * MIN).toISOString() }, level);
    });
    assert.equal(found.told <= 2 && found.told >= 1, true, JSON.stringify([level, cycle, found]));
    assert(found.starts <= 3, JSON.stringify([level, cycle, found]));
  }
});

test('one failure, then cleanups that find little: one start, no message, and it ends', async (t) => {
  const r = rig(t);
  const found = await days(r, every10(300), (m) => {
    const run = Math.floor(m / 30);
    r.guard(T0 + m * MIN, { result: run ? 'ineffective' : 'failed', ineffectiveRuns: run + 1, endedAt: new Date(T0 + run * 30 * MIN).toISOString() }, 'warn');
  });
  assert.equal(found.told, 0);
  assert(found.starts <= 2, String(found.starts));
  assert.deepEqual((await r.pass(310)).open, []);
});

test('a memory that cannot be saved or read does not stop the pass or hide a dead guard', async (t) => {
  const r = rig(t);
  const file = path.join(r.state, 'storage-watch.json');
  fs.mkdirSync(path.join(file, 'x'), { recursive: true }); // nothing can be written there
  r.guard(T0);
  assert.equal((await r.pass(10)).open.length, 0);
  assert.equal((await r.pass(30)).open[0].class, 'cleanup-stopped');
  fs.rmSync(file, { recursive: true });
  fs.writeFileSync(file, '{"seen":tr');
  fs.rmSync(r.file);
  assert.equal(r.look(40).class, 'cleanup-stopped');
});

test('an enormous state file is refused unread', (t) => {
  const r = rig(t);
  r.guard(T0);
  fs.appendFileSync(r.file, ' '.repeat(1024 * 1024));
  assert.match(r.look(0).evidence[0], /far too large/u);
});

test('the lock of a process that is gone is taken over at once; a live, empty or unreadable one is respected', async (t) => {
  const file = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'dead-lock-')), 'state.json');
  t.after(() => fs.rmSync(path.dirname(file), { recursive: true, force: true }));
  // A real pass that ends itself while it holds the lock, as the 150 s limit does.
  const lib = new URL('./lib/episodes.mjs', import.meta.url).href;
  const dead = spawnSync(process.execPath, ['--input-type=module', '-e',
    `import { withWatchdogLock } from ${JSON.stringify(lib)}; await withWatchdogLock(process.env.LOCKED_FILE, () => process.exit(1));`],
  { env: { ...process.env, LOCKED_FILE: file }, windowsHide: true, encoding: 'utf8' });
  assert.equal(dead.status, 1, dead.stderr);
  assert.equal(JSON.parse(fs.readFileSync(`${file}.lock`, 'utf8')).pid, dead.pid, 'the lock was left behind');
  assert.equal(await withWatchdogLock(file, () => 'done'), 'done');
  assert.equal(fs.existsSync(`${file}.lock`), false);
  for (const content of [JSON.stringify({ pid: process.pid, time: Date.now() }), JSON.stringify({ pid: 0, time: Date.now() }), '', '{']) {
    fs.writeFileSync(`${file}.lock`, content);
    assert.equal(await withWatchdogLock(file, () => 'done'), null, content);
  }
});

test('several processes that find the same abandoned lock never run at the same time', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'lock-race-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, 'state.json');
  const lib = new URL('./lib/episodes.mjs', import.meta.url).href;
  const gone = spawnSync(process.execPath, ['-e', ''], { windowsHide: true }).pid;
  const rounds = 40;
  // Each round starts all three at the same instant on a fresh abandoned lock. "inside" can be created only while nobody else is in.
  const code = `import fs from 'node:fs'; import { withWatchdogLock } from ${JSON.stringify(lib)};
    const { DIR: dir, FILE: file, ME: me } = process.env; let overlaps = 0, runs = 0;
    for (let round = 0; round < ${rounds}; round++) {
      fs.writeFileSync(dir + '/ready-' + round + '-' + me, '');
      while (!fs.existsSync(dir + '/go-' + round)) ;
      await withWatchdogLock(file, async () => {
        runs++; let mine = false;
        try { fs.closeSync(fs.openSync(dir + '/inside', 'wx')); mine = true; } catch { overlaps++; }
        await new Promise((resolve) => setTimeout(resolve, 15));
        if (mine) fs.rmSync(dir + '/inside');
      });
      fs.writeFileSync(dir + '/done-' + round + '-' + me, '');
    }
    console.log(JSON.stringify({ overlaps, runs }));`;
  const names = ['a', 'b', 'c'];
  const results = names.map((ME) => new Promise((resolve) => {
    const child = spawn(process.execPath, ['--input-type=module', '-e', code], { env: { ...process.env, DIR: dir, FILE: file, ME }, windowsHide: true });
    let out = ''; child.stdout.on('data', (part) => { out += part; }); child.stderr.on('data', (part) => { out += part; });
    child.on('close', (status) => resolve({ status, out }));
  }));
  let failed = false;
  for (const result of results) result.then(({ status }) => { failed ||= status !== 0; });
  const all = async (kind, round) => { while (!failed && !names.every((me) => fs.existsSync(path.join(dir, `${kind}-${round}-${me}`)))) await sleep(2); };
  for (let round = 0; round < rounds && !failed; round++) {
    await all('ready', round);
    fs.writeFileSync(`${file}.lock`, JSON.stringify({ pid: gone, time: Date.now() }));
    fs.writeFileSync(path.join(dir, `go-${round}`), '');
    await all('done', round);
  }
  const ended = await Promise.all(results);
  assert.deepEqual(ended.map((r) => r.status), [0, 0, 0], JSON.stringify(ended));
  const counts = ended.map((r) => JSON.parse(r.out));
  assert.equal(counts.reduce((sum, c) => sum + c.overlaps, 0), 0, 'two processes held the lock at once');
  assert(counts.reduce((sum, c) => sum + c.runs, 0) >= rounds, 'an abandoned lock was taken over in every round');
  assert.deepEqual(fs.readdirSync(dir).filter((name) => /lock/u.test(name)), []);
});

test('a takeover that was itself cut off is cleared, and the next try gets the lock', async (t) => {
  const file = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'cut-takeover-')), 'state.json');
  t.after(() => fs.rmSync(path.dirname(file), { recursive: true, force: true }));
  const gone = spawnSync(process.execPath, ['-e', ''], { windowsHide: true }).pid;
  fs.writeFileSync(`${file}.lock`, JSON.stringify({ pid: gone, time: Date.now() }));
  fs.writeFileSync(`${file}.lock.takeover`, '');
  assert.equal(await withWatchdogLock(file, () => 'done'), null, 'another process may be busy with it');
  fs.utimesSync(`${file}.lock.takeover`, new Date(Date.now() - 120_000), new Date(Date.now() - 120_000));
  assert.equal(await withWatchdogLock(file, () => 'done'), null);
  assert.equal(await withWatchdogLock(file, () => 'done'), 'done');
});

test('a lock file that Windows refuses for a moment is waited for; a refusal that lasts is an error, and the lock is always given back', async (t) => {
  const file = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'busy-lock-')), 'state.json');
  t.after(() => fs.rmSync(path.dirname(file), { recursive: true, force: true }));
  const real = { openSync: fs.openSync, unlinkSync: fs.unlinkSync };
  const refuse = (name, times) => t.mock.method(fs, name, (...args) => {
    if (args[0] === `${file}.lock` && times-- > 0) throw Object.assign(new Error('refused'), { code: 'EPERM' });
    return real[name](...args);
  });
  refuse('openSync', 3); refuse('unlinkSync', 3);
  assert.equal(await withWatchdogLock(file, () => 'done'), 'done');
  assert.equal(fs.existsSync(`${file}.lock`), false);
  refuse('openSync', Infinity);
  await assert.rejects(withWatchdogLock(file, () => 'done'), { code: 'EPERM' });
});
