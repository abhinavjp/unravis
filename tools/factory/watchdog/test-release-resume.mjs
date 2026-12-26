// BL-1207: an interrupted RC release resumes by itself, with no AI. Offline cases (a) to (f) plus a real kill-and-resume run on Windows.
// Run: node tools/factory/watchdog/test-release-resume.mjs
import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { RESUME_TASK, STAGES, detectRelease, findMasterWorktree, lockHeld, runResume } from './lib/release-resume.mjs';
import { BlockedAction, executeAction, recoveryFor } from './lib/actions.mjs';
import { updateEpisodes } from './lib/episodes.mjs';
import { nextRc } from './lib/release-stall.mjs';
import { buildPaths } from './lib/paths.mjs';
import { lookupWindows } from './lib/signals.mjs';
import { main, runWatchdog } from './watchdog.mjs';
import { escalationActions } from '../conduct/escalation.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const stub = path.join(here, 'fixtures', 'stub-release.ps1');
const MIN = 60_000;
const base = Date.parse('2026-12-18T03:05:00Z');   // about when the PC came back after Windows Update restarted it
const VERSION = '0.1.0-rc.96';
const START = `Start-ScheduledTask -TaskName ${RESUME_TASK}`;
const filetime = (ms) => String((BigInt(ms) + 11644473600000n) * 10000n);

// One temporary world: a release data folder, a watchdog state folder, and fakes for everything outside the release files.
function rig(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'release-resume-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const dirs = Object.fromEntries(['data', 'state', 'home', 'repo'].map((name) => [name, path.join(root, name)]));
  for (const dir of Object.values(dirs)) fs.mkdirSync(dir, { recursive: true });
  const world = { ...dirs, now: base, held: new Set(), starts: new Map(), executed: [] };
  const age = (file, minutes) => {
    const time = new Date(world.now - minutes * MIN);
    fs.utimesSync(file, time, time);
  };
  // state.json as Release.ps1 writes it, with its last sign of life `minutes` before `now`
  world.writeState = (fields, minutes = 30) => {
    const file = path.join(dirs.data, 'state.json');
    const state = { version: VERSION, stage: 'Sign', status: 'running', reason: '', updated: new Date(world.now - minutes * MIN).toISOString(), passref: 'pass://Vault/Item/password', ...fields };
    fs.writeFileSync(file, typeof fields === 'string' ? fields : JSON.stringify(state));
    age(file, minutes);
  };
  world.writeRaw = (text, minutes = 30) => {
    const file = path.join(dirs.data, 'state.json');
    fs.writeFileSync(file, text);
    age(file, minutes);
  };
  world.logLine = (minutes) => {
    fs.mkdirSync(path.join(dirs.data, 'logs'), { recursive: true });
    const file = path.join(dirs.data, 'logs', 'run-20261218T000000Z.log');
    fs.writeFileSync(file, 'line\n');
    age(file, minutes);
  };
  world.lockInfo = (pid, minutes = 30) => {
    const file = path.join(dirs.data, 'lock-info.json');
    fs.writeFileSync(file, JSON.stringify({ pid, started: new Date(world.now - minutes * MIN).toISOString(), version: VERSION }));
    age(file, minutes);
  };
  world.watch = async ({ act = true, at = world.now, env = {}, extra = {}, rcslot = null } = {}) => {
    world.now = at;
    const paths = buildPaths(['--state-dir', dirs.state, '--claude-home', dirs.home, '--desktop-root', dirs.home, '--temp-root', dirs.home,
      '--release-repo', dirs.repo, '--release-data', dirs.data, ...(rcslot ? ['--rcslot-dir', rcslot] : []), ...(act ? ['--act'] : [])], env, () => world.now);
    return runWatchdog(paths, {
      lookupWindows: async () => ({ starts: world.starts, tasks: [] }),
      checkHub: async () => ({ status: 'ok', jobs: [], total: 0 }),
      // The only recovery command that may run is the start of the resume task; it is recorded, not run.
      execute: async (cmd, args) => { world.executed.push([cmd, ...args]); },
      releaseProbes: { lockHeld: (file) => world.held.has(path.basename(file)), findRepo: () => dirs.repo },
      ...extra,
    });
  };
  world.open = () => JSON.parse(fs.readFileSync(path.join(dirs.state, 'escalation.json'), 'utf8')).open;
  return world;
}

test('stage list matches Release.ps1', () => {
  const text = fs.readFileSync(path.join(here, '..', '..', 'release', 'Release.ps1'), 'utf8');
  const order = text.match(/^\$order = (.+)$/mu)?.[1];
  assert.ok(order, 'Release.ps1 has an $order line');
  assert.deepEqual([...order.matchAll(/'([A-Za-z]+)'/gu)].map((match) => match[1]), STAGES);
});

test('(a) a release cut off at Sign is detected and resumed exactly once, never again while its process lives', async (t) => {
  const world = rig(t);
  world.writeState({ stage: 'Sign' }, 30);
  world.lockInfo(999_999, 40);                      // the bootstrap's pid, dead (not in the process list)
  const first = await world.watch({ at: world.now });
  assert.equal(first.counts['interrupted-release'], 1);
  assert.deepEqual(first.actions, [{ command: START, result: 'ran' }]);
  assert.equal(world.executed.length, 1);
  assert.deepEqual(world.executed[0], ['Start-ScheduledTask', '-TaskName', RESUME_TASK]);
  const row = first.classifications.find((candidate) => candidate.class === 'interrupted-release');
  assert.deepEqual([row.release.version, row.release.lastStage, row.release.nextStage], [VERSION, 'Sign', 'Publish']);
  // the resumed process is alive: its locks are held. Even past the 5-minute backoff nothing is started.
  world.held.add('run.lock');
  const alive = await world.watch({ at: world.now + 6 * MIN });
  assert.deepEqual(alive.actions, []);
  assert.equal(world.executed.length, 1);
  // its episode (and attempt count) survives the quiet period
  const state = JSON.parse(fs.readFileSync(path.join(world.state, 'watchdog.json'), 'utf8'));
  assert.equal(state.subjects[`release:${VERSION}`].attempts, 1);
  // and a fresh run log (the resumed run is writing) also means "alive", even before it takes its locks
  world.held.clear();
  world.now += 10 * MIN;
  world.logLine(1);
  const warming = await world.watch({ at: world.now });
  assert.deepEqual(warming.actions, []);
  assert.equal(world.executed.length, 1);
  // it finished
  world.writeState({ stage: 'Verify', status: 'done' }, 0);
  const done = await world.watch({ at: world.now + 20 * MIN });
  assert.deepEqual([done.actions, done.open], [[], []]);
  assert.equal(world.executed.length, 1);
});

test('(a2) dry-run never starts anything', async (t) => {
  const world = rig(t);
  world.writeState({ stage: 'Tag' }, 30);
  const result = await world.watch({ act: false });
  assert.deepEqual(result.actions, [{ command: START, result: 'would run' }]);
  assert.equal(world.executed.length, 0);
});

test('(b) a live holder means no action: locks held, or a live lock-info pid', async (t) => {
  const world = rig(t);
  world.writeState({ stage: 'Sign' }, 30);
  world.held.add('run.lock');
  assert.deepEqual((await world.watch()).actions, []);
  world.held.clear();
  world.held.add('release.lock');                    // a killed bootstrap's run keeps run.lock; a live bootstrap keeps release.lock
  assert.deepEqual((await world.watch({ at: world.now + MIN })).actions, []);
  world.held.clear();
  world.lockInfo(5150, 40);
  world.starts.set(5150, filetime(world.now - 40 * MIN));   // same process that wrote lock-info.json
  assert.deepEqual((await world.watch({ at: world.now + 2 * MIN })).actions, []);
  assert.equal(world.executed.length, 0);
  // the same pid started LATER than lock-info.json: a reused pid, not the release
  world.starts.set(5150, filetime(world.now + 5 * MIN));
  const reused = await world.watch({ at: world.now + 3 * MIN });
  assert.equal(reused.actions.length, 1);
  assert.equal(world.executed.length, 1);
});

test('(c) a stable release is never resumed: it is escalated with the plain reason', async (t) => {
  const world = rig(t);
  world.writeState({ version: '0.2.0', stage: 'Wait' }, 30);
  await world.watch();
  const second = await world.watch({ at: world.now + 10 * MIN });
  assert.deepEqual(second.actions, []);
  assert.equal(world.executed.length, 0);
  const [entry] = world.open();
  assert.equal(entry.class, 'release-needs-person');
  assert.match(entry.evidence[0], /stable release is never resumed by itself/u);
  assert.match(entry.suggestedAction, /Release\.ps1 -Channel stable -Version 0\.2\.0 -Yes/u);
  // the factory conductor's existing path turns that episode into an action for the owner, with the same plain text
  const report = JSON.parse(fs.readFileSync(path.join(world.state, 'escalation.json'), 'utf8'));
  const { actions, findings } = escalationActions({ escalation: { value: report, observedAt: report.generatedAt }, episodes: {} }, report.generatedAt);
  assert.deepEqual(findings, []);
  assert.equal(actions.length, 1);
  assert.equal(actions[0].why, 'Watchdog: release-needs-person');
  assert.match(actions[0].requestTemplate.suggestedAction, /Release\.ps1 -Channel stable/u);
});

test('(d) done and withdrawn states do nothing; a stopped release is reported, not resumed', async (t) => {
  const world = rig(t);
  for (const status of ['done', 'withdrawn']) {
    world.writeState({ status }, 300);
    const result = await world.watch({ at: world.now + MIN });
    assert.deepEqual([result.actions, result.open, result.counts], [[], [], {}]);
  }
  {
    const [status, reason] = ['stopped', 'Preflight-Release.ps1 failed (exit 1).'];
    world.writeState({ status, reason }, 30);
    await world.watch({ at: world.now + MIN });
    const result = await world.watch({ at: world.now + 10 * MIN });
    assert.deepEqual(result.actions, []);
    assert.match(world.open()[0].evidence[0], new RegExp(`${status}.*${reason.slice(0, 12)}`, 'u'));
    // stopped is listed for 72 hours, then left to the releases dashboard
    world.writeState({ status, reason }, 80 * 60);
    assert.deepEqual((await world.watch({ at: world.now + MIN })).open, []);
  }
  assert.equal(world.executed.length, 0);
  // withdraw-pending (a cut-off withdraw, or one that failed): re-running only withdraws, so an rc one is resumed like a cut-off run
  world.writeState({ status: 'withdraw-pending', stage: 'Feed', reason: 'verify did not pass' }, 30);
  const withdraw = await world.watch({ at: world.now + 20 * MIN });
  assert.deepEqual(withdraw.actions, [{ command: START, result: 'ran' }]);
  assert.match(withdraw.classifications.find((row) => row.class === 'interrupted-release').reason, /verify did not pass and the withdraw is not finished/u);
  // a stable one, or one older than a day, is listed for a person and never ages out
  for (const fields of [{ version: '0.2.0' }, {}]) {
    world.writeState({ status: 'withdraw-pending', stage: 'Feed', ...fields }, fields.version ? 30 : 100 * 60);
    await world.watch({ at: world.now + MIN });
    const result = await world.watch({ at: world.now + 10 * MIN });
    assert.deepEqual(result.actions, []);
    assert.equal(world.open()[0].class, 'release-needs-person');
    assert.match(world.open()[0].evidence[0], /withdraw is not finished/u);
  }
  assert.equal(world.executed.length, 1);
  assert.equal(fs.existsSync(path.join(world.data, 'no-auto-resume')), false);
});

test('(d3) hiding a stopped rc during a retry keeps its episode: it comes back with the same age', () => {
  const row = { id: `release:${VERSION}`, class: 'release-needs-person', reason: 'stopped' };
  const start = Date.parse('2026-12-26T00:00:00Z');
  let { state } = updateEpisodes({ subjects: {}, history: [] }, [row], start);
  const first = state.subjects[row.id].firstSeen;
  const hidden = updateEpisodes(state, [], start + 10 * MIN, new Set(['release']));
  assert.deepEqual(hidden.open, [], 'not in the open rows, so not in the report');
  const back = updateEpisodes(hidden.state, [row], start + 20 * MIN);
  assert.equal(back.state.subjects[row.id].firstSeen, first);
});

test('nextRc follows the slot: the rc after the newest tag', () => {
  assert.deepEqual(['v0.1.0-rc.105', 'v1.2.3', 'junk', undefined].map(nextRc), ['0.1.0-rc.106', '1.2.4-rc.1', '', '']);
});

// BL-1388: on 26 Dec the report said rc.106 waited for a person for an hour while the rc slot was already retrying it.
test('(d2) a stopped rc is not raised while a newer attempt works on it, and is raised again when that attempt ends', async (t) => {
  const world = rig(t);
  const slot = path.join(world.state, 'rcslot');
  fs.mkdirSync(slot, { recursive: true });
  const iso = (minutes) => new Date(world.now - minutes * MIN).toISOString();
  const slotSays = (fields) => fs.writeFileSync(path.join(slot, 'status.json'), JSON.stringify({ outcome: 'running', previous: PREVIOUS, gSha: 'b'.repeat(40), at: iso(5), ...fields }));
  const packet = (id, { frozen, version = VERSION, step = 'running', progress = {}, stop = false }) => {
    const dir = path.join(world.state, 'packets', id);
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'packet.json'), JSON.stringify({ schema: 1, id, steps: [{ name: 'gates' }], rcCadence: { version, sha: 'b'.repeat(40), frozenAt: iso(frozen) } }));
    fs.writeFileSync(path.join(dir, 'progress.json'), JSON.stringify({ steps: { gates: { status: step } }, history: [], ...progress }));
    if (stop) fs.writeFileSync(path.join(dir, 'stop'), '');
  };
  const [, base, rc] = /^(.*-rc\.)(\d+)$/u.exec(VERSION);
  const PREVIOUS = `v${base}${Number(rc) - 1}`;
  const clear = () => fs.rmSync(path.join(world.state, 'packets'), { recursive: true, force: true });
  const raised = async (alive) => {
    const result = await world.watch({ act: false, extra: { slotLockHeld: () => alive }, rcslot: slot });
    return result.classifications.some((row) => row.class === 'release-needs-person' && row.id === `release:${VERSION}`);
  };
  world.writeState({ status: 'stopped', stage: '', reason: 'Scope marker check failed' }, 60);

  assert.equal(await raised(false), true, 'nothing retries it');
  assert.deepEqual(detectRelease({ dataDir: world.data, now: world.now, probes: { retried: () => true } }), { rows: [], inProgress: true });
  slotSays({});
  assert.equal(await raised(true), false, 'the slot is on a newer attempt');
  assert.equal(await raised(false), true, 'status.json says running but the slot is dead');
  for (const previous of [`v${VERSION}`, '', undefined, 'garbage']) {
    slotSays({ previous });
    assert.equal(await raised(true), true, `newest tag ${previous}: the slot is not working on this version`);
  }
  slotSays({ at: iso(90) });
  assert.equal(await raised(true), true, 'the slot run began before the stop: it is the attempt that failed');
  slotSays({ gSha: '' });
  assert.equal(await raised(true), true, 'the slot has not chosen a commit');
  slotSays({ at: 'garbage' });
  assert.equal(await raised(true), true, 'no usable time is no proof');
  slotSays({ outcome: 'failed' });
  assert.equal(await raised(true), true, 'the slot run ended without the release');

  packet('rc-new', { frozen: 5 });
  assert.equal(await raised(false), false, 'a newer packet works on it');
  for (const [why, fields] of Object.entries({
    'the packet gave up': { frozen: 5, step: 'escalated' },
    'the packet is older than the stop': { frozen: 90 },
    'the packet is for another version': { frozen: 5, version: '0.1.0-rc.97' },
    'the packet was stopped': { frozen: 5, stop: true },
    'the packet was superseded': { frozen: 5, progress: { supersededAt: iso(1) } },
    'the packet is finished': { frozen: 5, progress: { completedAt: iso(1) } },
    'the packet is dated in the future': { frozen: -60 },
  })) {
    clear();
    packet('rc-new', fields);
    assert.equal(await raised(false), true, why);
  }
  // An unfinished withdraw is never hidden, and neither is a stable release.
  clear();
  packet('rc-new', { frozen: 5 });
  world.writeState({ status: 'withdraw-pending', stage: 'Feed' }, 100 * 60);
  assert.equal(await raised(false), true, 'a withdraw that is not finished');
  world.writeState({ version: '0.2.0', status: 'stopped' }, 60);
  assert.equal(detectRelease({ dataDir: world.data, now: world.now, probes: { retried: () => true } }).rows.length, 1, 'a stable release');
});

test('(e) three failed resumes escalate, and there is no fourth attempt', async (t) => {
  const world = rig(t);
  world.writeState({ stage: 'Sign' }, 30);
  // each start of the task finds the release still cut off (state.json never changes)
  // 5, 15 and 45 minutes between attempts
  const minutes = [0, 4, 6, 20, 22, 66, 68, 200, 400];
  for (const m of minutes) await world.watch({ at: base + m * MIN });
  assert.equal(world.executed.length, 3);
  const [entry] = world.open();
  assert.equal(entry.attempts, 3);
  assert.equal(entry.class, 'interrupted-release');
  assert.match(entry.suggestedAction, /tried 3 times/u);
  assert.match(entry.suggestedAction, /Release\.ps1 -Channel rc -Version 0\.1\.0-rc\.96 -Yes/u);
});

test('(f) a corrupt or odd state file escalates and never crashes', async (t) => {
  const world = rig(t);
  for (const text of ['{ not json', '[]', 'null', '"x"', '{"version":"../../x","status":"running"}', '']) {
    world.writeRaw(text, 30);
    await world.watch({ at: world.now + MIN });
    const result = await world.watch({ at: world.now + 10 * MIN });
    assert.deepEqual(result.actions, [], text);
    assert.equal(result.error, undefined);
    assert.equal(world.open()[0].class, 'release-needs-person', text);
  }
  assert.equal(world.executed.length, 0);
  // the watchdog's own wrapper reports (not throws) when the detector itself breaks
  world.writeState({}, 30);
  const broken = await world.watch({ extra: { detectRelease: () => { throw new Error('boom'); } } });
  assert.ok(broken.unknown.includes('unknown: release state check failed'));
});

test('guards: hold file, old interruption, unknown stage, missing master checkout, off without --release-repo', async (t) => {
  const world = rig(t);
  const probes = { findRepo: () => world.repo, lockHeld: () => false };
  const run = (extra = {}) => detectRelease({ dataDir: world.data, now: world.now, probes: { ...probes, ...extra } }).rows[0];
  world.writeState({ stage: 'Sign' }, 30);
  assert.equal(run().class, 'interrupted-release');
  fs.writeFileSync(path.join(world.data, 'no-auto-resume'), '');
  assert.match(run().reason, /switched off/u);
  fs.rmSync(path.join(world.data, 'no-auto-resume'));
  world.writeState({ stage: 'Sign' }, 25 * 60);
  assert.match(run().reason, /more than 24 hours/u);
  world.writeState({ stage: 'Bogus' }, 30);
  assert.match(run().reason, /not a known stage/u);
  world.writeState({ stage: 'Verify' }, 30);
  assert.match(run().reason, /never marked done/u);
  world.writeState({ stage: 'Sign' }, 30);
  assert.match(run({ findRepo: () => null }).reason, /master worktree could not be found/u);
  // a stage of '' (cut off in Preflight before anything finished) resumes at Preflight
  world.writeState({ stage: '' }, 30);
  assert.equal(run().release.nextStage, 'Preflight');
  // without --release-repo the whole check is off (an ordinary watchdog run is unchanged)
  const paths = buildPaths(['--state-dir', world.state, '--claude-home', world.home, '--desktop-root', world.home, '--temp-root', world.home], {}, () => base);
  assert.equal(paths.releaseRepo, null);
  const idle = await runWatchdog(paths, { lookupWindows: async () => ({ starts: new Map(), tasks: [] }), checkHub: async () => ({ status: 'ok', jobs: [], total: 0 }) });
  assert.equal(idle.counts['interrupted-release'], undefined);
  // the stub script is honoured only in test mode
  const env = { WATCHDOG_TEST_RELEASE_SCRIPT: stub };
  assert.equal(buildPaths([], env).testScript, null);
  assert.equal(buildPaths([], { ...env, WATCHDOG_TEST_MODE: '1' }).testScript, stub);
});

test('the resume command: exact argv, no console, no output, no secret, refused while anything runs', async (t) => {
  const world = rig(t);
  const calls = [];
  const fake = (exe, args, options) => {
    calls.push({ exe, args, options });
    const child = new EventEmitter();
    child.pid = 777;
    process.nextTick(() => { child.emit('spawn'); child.emit('exit', 0, null); });
    return child;
  };
  const env = { PWSH: 'C:/pwsh/pwsh.exe', UNRAVIS_KEY_PASSPHRASE: 'must-not-travel', PATH: '' };
  const go = (extra = {}) => runResume({ dataDir: world.data, repoHint: world.repo, now: world.now, env, run: fake, probes: { lockHeld: () => false, findRepo: () => world.repo, ...extra } });
  // nothing interrupted: nothing started
  assert.deepEqual(await go(), { started: false, reason: 'no interrupted release' });
  world.writeState({ stage: 'Sign' }, 30);
  const result = await go();
  assert.deepEqual(result, { started: true, version: VERSION, exitCode: 0 });
  const [{ exe, args, options }] = calls;
  const script = path.join(world.repo, 'tools', 'release', 'Release.ps1');
  assert.equal(exe, 'C:/pwsh/pwsh.exe');
  assert.deepEqual(args, ['-NoProfile', '-NonInteractive', '-File', script, '-Channel', 'rc', '-Version', VERSION, '-Yes']);
  assert.equal(options.windowsHide, true);
  assert.equal(options.stdio, 'ignore');
  assert.equal(options.cwd, world.repo);
  assert.equal(options.env.UNRAVIS_KEY_PASSPHRASE, undefined);
  assert.equal(options.env.UNRAVIS_RELEASE_DATA, world.data);
  assert.equal(options.env.UNRAVIS_RELEASE_REQUESTER, 'auto-resume');
  assert.equal(JSON.stringify(calls).includes('must-not-travel'), false);
  const log = fs.readFileSync(path.join(world.data, 'logs', 'auto-resume.log'), 'utf8');
  assert.match(log, /"version":"0\.1\.0-rc\.96","from":"Publish","pid":777/u);
  assert.match(log, /"exitCode":0/u);
  assert.equal(log.includes('must-not-travel') || log.includes('passref') || log.includes('pass://'), false);
  // refused while a lock is held, while the sign of life is fresh, for stable, and when pwsh cannot start
  calls.length = 0;
  assert.match((await go({ lockHeld: () => true })).reason, /running, or was cut off only minutes ago/u);
  world.logLine(1);
  assert.match((await go()).reason, /running, or was cut off only minutes ago/u);
  world.writeState({ version: '1.0.0', stage: 'Sign' }, 30);
  fs.rmSync(path.join(world.data, 'logs'), { recursive: true });
  assert.match((await go()).reason, /needs a person: .*stable release is never resumed/u);
  assert.deepEqual(calls, []);
  world.writeState({ stage: 'Sign' }, 30);
  const broken = () => { const child = new EventEmitter(); process.nextTick(() => child.emit('error', Object.assign(new Error('x'), { code: 'ENOENT' }))); return child; };
  assert.deepEqual(await runResume({ dataDir: world.data, repoHint: world.repo, now: world.now, env, run: broken, probes: { lockHeld: () => false, findRepo: () => world.repo } }),
    { started: false, reason: 'could not start: ENOENT' });
  // the recovery action is only the start of the resume task, and only for an rc row
  const start = ['Start-ScheduledTask', ['-TaskName', RESUME_TASK]];
  assert.deepEqual(recoveryFor({ class: 'interrupted-release', release: { resume: true, version: VERSION } }), start);
  assert.equal(recoveryFor({ class: 'interrupted-release', release: { resume: true, version: '1.0.0' } }), null);
  assert.equal(recoveryFor({ class: 'release-needs-person', release: { resume: true, version: VERSION } }), null);
  await assert.rejects(executeAction(['Start-ScheduledTask', ['-TaskName', 'Something-Else']]), BlockedAction);
});

test('the checkout to run from: exactly origin/master\'s tools/release, found without any written path', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'release-repo-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const git = (cwd, ...args) => spawnSync('git', ['-C', cwd, '-c', 'user.name=t', '-c', 'user.email=t@example.invalid', '-c', 'commit.gpgsign=false', ...args], { encoding: 'utf8', windowsHide: true });
  const ok = (cwd, ...args) => { const r = git(cwd, ...args); assert.equal(r.status, 0, r.stderr); return r.stdout.trim(); };
  const origin = path.join(root, 'origin.git');
  const main = path.join(root, 'main');
  fs.mkdirSync(origin);
  ok(origin, 'init', '--bare', '-b', 'master');
  ok(root, 'clone', '--quiet', origin, main);
  ok(main, 'checkout', '-B', 'master');
  const release = (cwd) => path.join(cwd, 'tools', 'release', 'Release.ps1');
  const publish = (text) => {
    fs.mkdirSync(path.dirname(release(main)), { recursive: true });
    fs.writeFileSync(release(main), text);
    ok(main, 'add', '-A'); ok(main, 'commit', '-q', '-m', text); ok(main, 'push', '-q', 'origin', 'master');
  };
  publish('v1');
  const stale = path.join(root, 'stale');
  ok(main, 'worktree', 'add', '-q', '--detach', stale, 'HEAD');          // a copy at v1
  publish('v2');                                                          // master moves on; main's own checkout is at v2 here
  ok(main, 'checkout', '-q', 'HEAD~1');                                   // ... then lag behind, like this PC's local master
  assert.equal(findMasterWorktree(main), null, 'nothing equals origin/master (v2) yet');
  const current = path.join(root, 'current');
  ok(main, 'worktree', 'add', '-q', '--detach', current, 'origin/master');
  assert.equal(path.resolve(findMasterWorktree(stale)), path.resolve(current), 'found from any folder of the repository');
  // a modified or extra file in tools/release disqualifies it
  fs.writeFileSync(release(current), 'v2 edited');
  assert.equal(findMasterWorktree(main), null);
  fs.writeFileSync(release(current), 'v2');
  fs.writeFileSync(path.join(current, 'tools', 'release', 'Extra.ps1'), 'x');
  assert.equal(findMasterWorktree(main), null);
  fs.rmSync(path.join(current, 'tools', 'release', 'Extra.ps1'));
  assert.equal(path.resolve(findMasterWorktree(main)), path.resolve(current));
  // origin/master moves: the launcher fetches first and then finds no match; the watchdog (no fetch) still sees the old refs
  const other = path.join(root, 'other');
  ok(root, 'clone', '--quiet', origin, other);
  fs.writeFileSync(release(other), 'v3');
  ok(other, 'add', '-A'); ok(other, 'commit', '-q', '-m', 'v3'); ok(other, 'push', '-q', 'origin', 'master');
  assert.equal(path.resolve(findMasterWorktree(main)), path.resolve(current));
  assert.equal(findMasterWorktree(main, { fetch: true }), null);
});

// ---- the real thing, against the stub: kill a running release mid-stage, let the watchdog resume it ---------------------------------
const pwsh = process.env.PWSH || (spawnSync('pwsh', ['-NoProfile', '-Command', '$PSVersionTable.PSVersion.Major'], { encoding: 'utf8' }).status === 0 ? 'pwsh' : null);

test('lock probe sees a real FileShare.None holder and drops it when the holder is killed', { skip: process.platform !== 'win32' || !pwsh }, async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'lock-probe-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const lock = path.join(dir, 'run.lock');
  assert.equal(lockHeld(lock), false, 'no file: not held');
  const holder = spawn(pwsh, ['-NoProfile', '-Command', `$f=[IO.File]::Open('${lock.replaceAll("'", "''")}','OpenOrCreate','ReadWrite','None'); Start-Sleep 60`], { stdio: 'ignore', windowsHide: true });
  try {
    await waitFor(() => lockHeld(lock), 20_000);
    assert.equal(lockHeld(lock), true);
  } finally {
    holder.kill();
  }
  await new Promise((resolve) => holder.once('exit', resolve));
  assert.equal(lockHeld(lock), false, 'the OS dropped the lock with the process');
});

async function waitFor(check, ms, step = 150) {
  const end = Date.now() + ms;
  while (Date.now() < end) {
    if (check()) return true;
    await new Promise((resolve) => setTimeout(resolve, step));
  }
  throw new Error('timed out waiting');
}

test('end to end: kill a release mid-stage, the watchdog resumes it from the recorded stage and it finishes', { skip: process.platform !== 'win32' || !pwsh, timeout: 180_000 }, async (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'release-e2e-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const [data, stateDir, home] = ['data', 'state', 'home'].map((name) => path.join(root, name));
  for (const dir of [data, stateDir, home]) fs.mkdirSync(dir);
  const out = [];
  const say = (line) => { out.push(line); console.log(`DEMO ${line}`); };
  const env = { ...process.env, UNRAVIS_RELEASE_DATA: data, STUB_STAGE_SECONDS: '3' };
  const state = () => { try { return JSON.parse(fs.readFileSync(path.join(data, 'state.json'), 'utf8')); } catch { return null; } };
  const argsLog = () => { try { return fs.readFileSync(path.join(data, 'stub-args.log'), 'utf8').trim().split('\n'); } catch { return []; } };

  // 1. start the stub release by hand, like a person typing the command
  const release = spawn(pwsh, ['-NoProfile', '-File', stub, '-Channel', 'rc', '-Version', VERSION, '-Yes'], { env, stdio: 'ignore', windowsHide: true });
  say(`started stub release pid ${release.pid}`);
  const runLog = path.join(data, 'logs', 'run-stub.log');
  await waitFor(() => state()?.stage === 'Sign' && fs.readFileSync(runLog, 'utf8').includes('stage Publish started'), 90_000);
  say(`state.json: stage ${state().stage} status ${state().status} (stage Publish is running)`);
  // 2. kill it mid-stage (what a restart or a killed shell does: no cleanup runs)
  process.kill(release.pid);
  await new Promise((resolve) => release.once('exit', resolve));
  say(`killed pid ${release.pid}; state.json still stage ${state().stage} status ${state().status}`);
  assert.equal(lockHeld(path.join(data, 'run.lock')), false, 'the OS dropped run.lock with the process');
  assert.equal(fs.existsSync(path.join(data, 'lock-info.json')), true, 'a killed run leaves lock-info.json behind');
  assert.equal(argsLog().length, 1);

  // 3. the watchdog, 20 minutes later (the sign-of-life window has passed), acts. Its recovery command is the start of the scheduled
  // task Unravis-ReleaseResume; here that one hop is replaced by starting the task's own program (resume-release.mjs) detached.
  const realNow = Date.now();
  const testEnv = { ...process.env, WATCHDOG_TEST_MODE: '1', WATCHDOG_TEST_RELEASE_SCRIPT: stub, ...env };
  const watch = async (offsetMinutes) => {
    const at = new Date(realNow + offsetMinutes * MIN).toISOString();
    return main(['--act', '--json', '--state-dir', stateDir, '--claude-home', home, '--desktop-root', home, '--temp-root', home,
      '--release-repo', root, '--release-data', data, '--now', at], {
      env: testEnv,
      print: () => {},
      lookupWindows: (pids) => lookupWindows(pids, []),
      checkHub: async () => ({ status: 'ok', jobs: [], total: 0 }),
      execute: async (cmd, args) => {
        assert.deepEqual([cmd, ...args], ['Start-ScheduledTask', '-TaskName', RESUME_TASK]);
        spawn(process.execPath, [path.join(here, 'resume-release.mjs'), '--release-repo', root, '--release-data', data, '--now', at],
          { env: testEnv, detached: true, stdio: 'ignore', windowsHide: true }).unref();
      },
    });
  };
  const first = await watch(20);
  say(`watchdog --act: ${first.actions.map((a) => `${a.result} | ${a.command}`).join('; ') || 'no action'}`);
  assert.deepEqual(first.actions, [{ command: START, result: 'ran' }]);
  say(`escalation open: ${JSON.stringify(first.open.map((o) => ({ id: o.id, class: o.class, attempts: o.attempts })))}`);

  // 4. while the resumed process lives, a later watchdog run (past the 5-minute backoff) does nothing
  await waitFor(() => lockHeld(path.join(data, 'run.lock')), 60_000);
  const second = await watch(26);
  say(`watchdog --act while resumed run alive: ${second.actions.length ? JSON.stringify(second.actions) : 'no action'}`);
  assert.deepEqual(second.actions, []);

  // 5. it finishes from the recorded stage
  await waitFor(() => state()?.status === 'done', 120_000);
  const lines = argsLog();
  say(`stub invocations: ${lines.length}`);
  for (const line of lines) say(`  ${line.replace(/ pid=\d+$/u, '')}`);
  assert.equal(lines.length, 2, 'started once by hand, resumed exactly once');
  assert.match(lines[0], /from=Preflight requester=unnamed/u);
  assert.match(lines[1], /-Channel rc -Version 0\.1\.0-rc\.96 -Yes:True from=Publish requester=auto-resume/u);
  const log = fs.readFileSync(path.join(data, 'logs', 'run-stub.log'), 'utf8');
  const started = [...log.matchAll(/stage (\w+) started/gu)].map((match) => match[1]);
  const finished = [...log.matchAll(/stage (\w+) finished/gu)].map((match) => match[1]);
  // The stage that was running when the process died is run again (resume continues after the last FINISHED stage); no finished stage is.
  assert.deepEqual(started, ['Preflight', 'Tag', 'Wait', 'Sign', 'Publish', 'Publish', 'Feed', 'Verify']);
  assert.deepEqual(finished, STAGES.slice(0, 4).concat(STAGES.slice(4)));
  say(`state.json after: stage ${state().stage} status ${state().status}; stage runs: ${started.join(' > ')} (the killed Publish ran again, no finished stage did)`);
  // 'done' is written a moment before the process ends: wait for the lock, then for the resumer's last line, or the clean-up races with it
  await waitFor(() => !lockHeld(path.join(data, 'run.lock')), 30_000);
  const resumeLog = () => { try { return fs.readFileSync(path.join(data, 'logs', 'auto-resume.log'), 'utf8'); } catch { return ''; } };
  await waitFor(() => /"exitCode":[^\n]*\}\n$/u.test(resumeLog()), 30_000);
  assert.match(resumeLog(), /"exitCode":0\}\n$/u);
  const third = await watch(40);
  say(`watchdog --act after it finished: ${third.actions.length ? JSON.stringify(third.actions) : 'no action'}; open ${third.open.length}`);
  assert.deepEqual([third.actions, third.open], [[], []]);
  assert.equal(argsLog().length, 2);
});
