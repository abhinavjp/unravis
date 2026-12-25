// Release-stall detector and event-driven rc slot start (docs/factory/RELEASE-STALL.md). Real git repositories, real files, the real watchdog pass;
// only the Windows task lookup, the task start and `gh` are replaced. Run: node tools/factory/watchdog/test-release-stall.mjs
import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { buildPaths } from './lib/paths.mjs';
import { addPacket } from './lib/packets.mjs';
import { buildPacket, REFUSAL_COOLDOWN_MS } from '../../release/rc-cadence.mjs';
import { gitFacts, isProductPath, lastReleaseTag, RC_SLOT_TASK, run, slotLockHeld, SUPERSEDE_COOLDOWN, toolFailed } from './lib/release-stall.mjs';
import { runWatchdog } from './watchdog.mjs';

const MIN = 60_000; const HOUR = 60 * MIN;
const T0 = Date.parse('2026-12-22T10:00:00Z');
const here = path.dirname(new URL(import.meta.url).pathname.replace(/^\/([A-Za-z]:)/u, '$1'));
const iso = (ms) => new Date(ms).toISOString();

function git(cwd, args, date) {
  const r = spawnSync('git', ['-C', cwd, '-c', 'user.name=t', '-c', 'user.email=t@t', ...args], {
    encoding: 'utf8', env: { ...process.env, ...(date ? { GIT_COMMITTER_DATE: iso(date), GIT_AUTHOR_DATE: iso(date) } : {}) },
  });
  assert.equal(r.status, 0, `git ${args.join(' ')}: ${r.stderr}`);
  return r.stdout.trim();
}

// One world: an origin repo with a develop branch and an rc tag, a clone (the "main checkout"), the slot folder, the factory state folder.
function world(t, { tagAgeH = 30, commits = ['docs'], commitAgeH = 1 } = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'release-stall-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const w = { root, now: T0, executed: [], ghGreen: null, merged: {}, taskState: 'Ready', lockHeld: false };
  const origin = path.join(root, 'origin.git'); const repo = path.join(root, 'repo');
  const work = path.join(root, 'work');
  fs.mkdirSync(origin); git(origin, ['init', '--bare', '-b', 'develop']);
  git(root, ['clone', '-q', origin, work]);
  git(work, ['checkout', '-q', '-b', 'develop']);
  fs.mkdirSync(path.join(work, 'internal'), { recursive: true });
  fs.writeFileSync(path.join(work, 'internal', 'a.go'), 'package a\n'); git(work, ['add', '.']);
  git(work, ['commit', '-q', '-m', 'base'], T0 - tagAgeH * HOUR - HOUR);
  git(work, ['tag', 'v0.1.0-rc.97'], T0 - tagAgeH * HOUR);
  git(work, ['push', '-q', 'origin', 'develop', '--tags']);
  w.commit = (kind, n = 1) => {
    for (let i = 0; i < n; i++) {
      const file = kind === 'docs' ? `docs/n${Math.random()}.md` : kind === 'test' ? `internal/t${Math.random()}_test.go` : `internal/p${Math.random()}.go`;
      fs.mkdirSync(path.dirname(path.join(work, file)), { recursive: true }); fs.writeFileSync(path.join(work, file), 'x\n');
      git(work, ['add', '.']); git(work, ['commit', '-q', '-m', kind], T0 - commitAgeH * HOUR);
    }
    git(work, ['push', '-q', 'origin', 'develop']);
    return git(work, ['rev-parse', 'HEAD']);
  };
  for (const kind of commits) w.commit(kind);
  git(root, ['clone', '-q', '-b', 'develop', origin, repo]);
  w.repo = repo;
  for (const d of ['state', 'claude', 'desktop', 'rcslot', 'ci']) fs.mkdirSync(path.join(root, d), { recursive: true });
  w.p = (...x) => path.join(root, ...x);
  w.json = (file, value) => { fs.mkdirSync(path.dirname(file), { recursive: true }); fs.writeFileSync(file, JSON.stringify(value)); };
  w.auto = (enabled = true) => w.json(w.p('rcslot', 'rc-auto.json'), { enabled, mode: 'packet' });
  w.status = (fields = {}) => w.json(w.p('rcslot', 'status.json'), { at: iso(w.now - 30 * MIN), outcome: 'failed', reason: 'promote refused: pre-flight check failed', rc: '', previous: 'v0.1.0-rc.97', gSha: 'old', carries: [], since: iso(w.now - 6 * HOUR), repeats: 3, ...fields });
  // `gh` is faked; git is the real git against the temp repositories.
  const exec = (cmd, args, o) => {
    if (cmd !== 'gh') return run(cmd, args, o);
    if (args[0] === 'run') return Promise.resolve({ code: 0, out: JSON.stringify(w.ghGreen ? [{ databaseId: 1, headSha: w.ghGreen, conclusion: 'success' }] : []) });
    const v = /whatsnew\/(.+)$/u.exec(args[args.indexOf('--head') + 1])?.[1];
    return Promise.resolve({ code: 0, out: JSON.stringify(w.merged[v] ? [{ mergedAt: iso(w.merged[v]) }] : []) });
  };
  w.pass = async ({ act = true, env = {} } = {}) => {
    const paths = buildPaths([...(act ? ['--act'] : []), '--state-dir', w.p('state'), '--claude-home', w.p('claude'), '--desktop-root', w.p('desktop'), '--temp-root', root,
      '--release-repo', repo, '--release-data', w.p('release'), '--rcslot-dir', w.p('rcslot'), '--ci-store', w.p('ci')], env, () => w.now);
    return runWatchdog(paths, {
      checkHub: () => ({ status: 'ok', jobs: [] }),
      lookupWindows: () => ({ starts: new Map(), tasks: w.taskState === null ? [] : [{ name: RC_SLOT_TASK, state: w.taskState, lastRunTime: null, lastTaskResult: 0 }] }),
      rcFacts: gitFacts({ repo, exec }), slotLockHeld: () => w.lockHeld,
      execute: (cmd, args) => { w.executed.push([cmd, ...args]); }, allow: undefined,
    });
  };
  w.stalls = (r) => r.open.filter((e) => e.id.startsWith('rcstall:'));
  w.triggerState = () => JSON.parse(fs.readFileSync(w.p('state', 'rc-trigger.json'), 'utf8'));
  return w;
}

const root = path.resolve(here, '..', '..', '..');
// A schema-valid rc packet (the one the slot freezes: buildPacket + addPacket) whose first step is escalated, so advancePackets rewrites its
// progress.json on every act pass but starts nothing. All content times are `at`.
function openPacket(w, letter, at, status = 'escalated') {
  const sha = letter.repeat(40);
  const packet = buildPacket({ sha, previous: 'v0.1.0-rc.97', workTree: root, now: new Date(at) });
  const dir = addPacket(w.p('state', 'packets'), packet);
  const step = { status, attempts: 1, runs: 1, externalWaits: 0, jobId: null, nextAttemptAt: 0, reason: 'snapshot ended unknown', evidence: null, startedAt: iso(at) };
  w.json(path.join(dir, 'progress.json'), { schema: 1, id: packet.id, steps: { snapshot: step }, history: [{ at: iso(at), step: 'snapshot', text: 'started' }] });
  w.packetId = packet.id;
  return dir;
}
function superseded(w, letter, at) {
  const dir = openPacket(w, letter, at - HOUR, 'escalated');
  const p = JSON.parse(fs.readFileSync(path.join(dir, 'progress.json'), 'utf8'));
  w.json(path.join(dir, 'progress.json'), { ...p, supersededAt: iso(at), superseded: { step: 'promote', fingerprint: 'f' } });
}

test('stalled develop with a failing slot raises one episode per cause, never one per pass, and recovery clears it', async (t) => {
  const w = world(t, { tagAgeH: 30, commits: ['docs', 'product'], commitAgeH: 26 });
  w.auto(); w.status(); w.taskState = 'Disabled'; // not running (a running slot suppresses the age episode); disabled keeps the trigger out of this test
  const first = await w.pass();
  const ids = w.stalls(first).map((e) => e.id).sort();
  assert.deepEqual(ids, ['rcstall:age', 'rcstall:repeat']);
  const age = w.stalls(first).find((e) => e.id === 'rcstall:age');
  assert.equal(age.class, 'release-stalled');
  assert.match(age.evidence[0], /^cause class: recoverable$/u);
  assert.match(age.evidence.join('\n'), /product work has waited 2\d(\.\d)? h since v0\.1\.0-rc\.97 .*tag cut 3\d(\.\d)? h ago.*1 product file/u);
  assert.match(age.evidence.join('\n'), /status\.json: outcome failed .*unchanged since .*3 slots: promote refused/u);
  assert.match(age.suggestedAction, /rc-slot\.log/u);
  const since = age.since;
  for (let i = 0; i < 4; i++) {
    w.now += 10 * MIN;
    const again = await w.pass();
    assert.deepEqual(w.stalls(again).map((e) => e.id).sort(), ids, 'same two rows, no duplicates');
    assert.equal(w.stalls(again).find((e) => e.id === 'rcstall:age').since, since, 'one episode, its start does not move');
  }
  const state = JSON.parse(fs.readFileSync(w.p('state', 'watchdog.json'), 'utf8'));
  assert.equal(Object.keys(state.subjects).filter((k) => k.startsWith('rcstall:')).length, 2);
  // Recovery: a fresh release is cut and the slot reports it. The next pass closes both episodes and keeps them in history.
  git(w.repo, ['tag', 'v0.1.0-rc.98'], w.now - 5 * MIN);
  w.status({ outcome: 'released', reason: 'rc.98', repeats: 1, since: undefined });
  const done = await w.pass();
  assert.deepEqual(w.stalls(done), []);
  assert.ok(JSON.parse(fs.readFileSync(w.p('state', 'watchdog.json'), 'utf8')).history.some((h) => h.id === 'rcstall:age'));
});

test('a skipped slot is only an episode while product commits wait; docs-only develop raises nothing and starts nothing', async (t) => {
  const w = world(t, { tagAgeH: 30, commits: ['docs', 'test'], commitAgeH: 26 });
  w.auto(); w.status({ outcome: 'skipped', reason: 'only docs/tests changed since v0.1.0-rc.97', repeats: 9 });
  w.ghGreen = git(w.repo, ['rev-parse', 'origin/develop']);
  const r = await w.pass();
  assert.deepEqual(w.stalls(r), [], 'nothing a release would carry waits');
  assert.deepEqual(w.executed, [], 'a docs-only develop never starts the slot');
  w.commit('product');
  w.ghGreen = git(w.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0];
  w.taskState = 'Disabled';
  const r2 = await w.pass();
  assert.deepEqual(w.stalls(r2).map((e) => e.id).sort(), ['rcstall:age', 'rcstall:repeat']);
});

test('rc packet without progress (by content) for over 4 h raises an episode although the watchdog rewrites progress.json every pass', async (t) => {
  const w = world(t, { tagAgeH: 1, commits: ['product'] });
  w.auto(); w.status({ outcome: 'failed', reason: 'rc packet needs a person', repeats: 1 }); w.taskState = 'Disabled';
  const dir = openPacket(w, 'c', w.now - 5 * HOUR);
  const before = fs.statSync(path.join(dir, 'progress.json')).mtimeMs;
  const r = await w.pass();
  const after = fs.statSync(path.join(dir, 'progress.json')).mtimeMs;
  assert.ok(after > before, 'advancePackets rewrote progress.json in this pass (a valid packet), so its file time is no evidence of progress');
  const row = w.stalls(r).find((e) => e.id === `rcstall:packet:${w.packetId}`);
  assert.ok(row, 'raised from content times, not file times');
  assert.match(row.evidence[0], /cause class: permanent/u);
  assert.match(row.evidence[1], /no progress .* for 5 h/u);
  assert.match(row.suggestedAction, new RegExp(`packet\\.mjs status ${w.packetId}`, 'u'));
  for (let i = 0; i < 3; i++) { w.now += 10 * MIN; assert.ok(w.stalls(await w.pass()).some((e) => e.id === `rcstall:packet:${w.packetId}`), 'still raised after repeated passes'); }
  // real progress: the step starts again (content changes)
  const p = JSON.parse(fs.readFileSync(path.join(dir, 'progress.json'), 'utf8'));
  p.steps.snapshot.startedAt = iso(w.now - 10 * MIN); p.history.push({ at: iso(w.now - 10 * MIN), step: 'snapshot', text: 'retry' });
  w.json(path.join(dir, 'progress.json'), p);
  assert.deepEqual(w.stalls(await w.pass()).filter((e) => e.id.startsWith('rcstall:packet')), []);
});

test('superseded packet: stuck only while no newer rc packet was frozen; age is measured from the product work; a running slot, the designed skip and a failed fetch raise nothing', async (t) => {
  const w = world(t, { tagAgeH: 30, commits: ['product'], commitAgeH: 26 });
  w.auto(); w.status({ outcome: 'skipped', reason: 'waiting', repeats: 1 }); w.taskState = 'Disabled';
  superseded(w, 'd', w.now - 6 * HOUR);
  assert.ok(w.stalls(await w.pass()).some((e) => e.id.startsWith('rcstall:packet:')), 'no newer packet: stuck');
  const w2 = world(t, { tagAgeH: 30, commits: ['product'], commitAgeH: 26 });
  w2.auto(); w2.status({ outcome: 'skipped', reason: 'waiting', repeats: 1 }); w2.taskState = 'Disabled';
  superseded(w2, 'd', w2.now - 6 * HOUR);
  const fresh = openPacket(w2, 'e', w2.now - 2 * HOUR, 'done'); // a newer packet was frozen after it and has since completed
  const p = JSON.parse(fs.readFileSync(path.join(fresh, 'progress.json'), 'utf8')); w2.json(path.join(fresh, 'progress.json'), { ...p, completedAt: iso(w2.now - HOUR) });
  assert.deepEqual(w2.stalls(await w2.pass()).filter((e) => e.id.startsWith('rcstall:packet')), [], 'recovered: a newer packet exists');
  // age counts from the product commit, not from an old tag
  const w3 = world(t, { tagAgeH: 30, commits: ['product'], commitAgeH: 2 });
  w3.auto(); w3.status({ outcome: 'skipped', reason: 'waiting', repeats: 1 }); w3.taskState = 'Disabled';
  assert.deepEqual(w3.stalls(await w3.pass()), [], 'the tag is 30 h old but the product work only 2 h');
  // running slot, lock held, designed skip
  const w4 = world(t, { tagAgeH: 30, commits: ['product'], commitAgeH: 26 });
  w4.auto(); w4.status({ outcome: 'failed', reason: 'x', repeats: 5 });
  w4.taskState = 'Running'; assert.equal(w4.stalls(await w4.pass()).some((e) => e.id === 'rcstall:age'), false, 'slot task running');
  w4.taskState = 'Disabled'; w4.lockHeld = true; assert.equal(w4.stalls(await w4.pass()).some((e) => e.id === 'rcstall:age'), false, 'slot lock held'); w4.lockHeld = false;
  assert.equal(w4.stalls(await w4.pass()).some((e) => e.id === 'rcstall:age'), true);
  w4.status({ outcome: 'skipped', reason: 'Nothing a person can see has changed since v0.1.0-rc.97; no release cut.', repeats: 9 });
  assert.deepEqual(w4.stalls(await w4.pass()), [], 'the designed skip is exempt from both episodes');
  // a failed git fetch is unknown, never a judgement on stale refs
  const exec = (cmd, args, o) => (args.includes('fetch') ? Promise.resolve({ code: 1, out: '' }) : run(cmd, args, o));
  assert.equal(await gitFacts({ repo: w4.repo, exec })(), null);
});

test('run(): a hung git whose wrapper dies but whose child keeps stdout open ends at the timeout and the process tree is killed', async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hang-')); t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const pidFile = path.join(dir, 'pid');
  const child = `require('fs').writeFileSync(${JSON.stringify(pidFile)}, String(process.pid)); setInterval(() => {}, 1000)`;
  const parent = `require('child_process').spawn(process.execPath, ['-e', ${JSON.stringify(child)}], { stdio: ['ignore', 'inherit', 'ignore'] }); setInterval(() => {}, 1000)`;
  const started = Date.now();
  const r = await run(process.execPath, ['-e', parent], { timeout: 800 });
  assert.equal(r.timedOut, true); assert.ok(Date.now() - started < 5000, 'returned at the timeout, not when the pipe closed');
  let pid = null;
  for (let i = 0; i < 20 && !pid; i++) { try { pid = Number(fs.readFileSync(pidFile, 'utf8')); } catch { await new Promise((r2) => setTimeout(r2, 100)); } }
  if (process.platform === 'win32' && pid) {
    let alive = true;
    for (let i = 0; i < 30 && alive; i++) { try { process.kill(pid, 0); await new Promise((r2) => setTimeout(r2, 100)); } catch { alive = false; } }
    assert.equal(alive, false, 'the grandchild was killed with the tree');
  }
});

test('age: an old branch commit merged minutes ago (merge commit) is not a stalled release', async (t) => {
  const w = world(t, { tagAgeH: 72, commits: ['docs'], commitAgeH: 70 });
  w.auto(); w.status({ outcome: 'skipped', reason: 'waiting', repeats: 1 }); w.taskState = 'Disabled';
  const work = path.join(w.root, 'work');
  git(work, ['checkout', '-q', '-b', 'feat']);
  fs.writeFileSync(path.join(work, 'internal', 'feat.go'), 'package a\n'); git(work, ['add', '.']); git(work, ['commit', '-q', '-m', 'feat'], T0 - 40 * HOUR);
  git(work, ['checkout', '-q', 'develop']); git(work, ['merge', '-q', '--no-ff', 'feat', '-m', 'Merge feat'], T0 - 5 * MIN); git(work, ['push', '-q', 'origin', 'develop']);
  assert.deepEqual(w.stalls(await w.pass()), [], 'product work reached develop 5 min ago');
});

test('age: an open episode stays while the slot runs, so its since does not reset; a running slot only stops a new one opening', async (t) => {
  const w = world(t, { tagAgeH: 30, commits: ['product'], commitAgeH: 26 });
  w.auto(); w.status({ outcome: 'skipped', reason: 'waiting', repeats: 1 }); w.taskState = 'Running';
  assert.deepEqual(w.stalls(await w.pass()), [], 'no new episode while the slot runs');
  w.taskState = 'Disabled'; const first = w.stalls(await w.pass()).find((e) => e.id === 'rcstall:age'); assert.ok(first);
  w.now += 10 * MIN; w.taskState = 'Running';
  const during = w.stalls(await w.pass()).find((e) => e.id === 'rcstall:age');
  assert.ok(during, 'kept while the slot runs'); assert.equal(during.since, first.since);
});

test('a slot verdict about a packet that went on afterwards is out of date: no repeat, no person', async (t) => {
  const w = world(t, { tagAgeH: 30, commits: ['product'], commitAgeH: 26 });
  w.auto(); w.taskState = 'Disabled';
  const dir = openPacket(w, 'a', T0 - 2 * HOUR);
  const said = (at) => w.status({ at: iso(at), outcome: 'failed', repeats: 4, reason: `rc packet ${w.packetId} (0.1.0-rc.98) needs a person at step promote: x` });
  said(T0 - HOUR);
  const before = w.stalls(await w.pass({ act: false }));
  assert.ok(before.some((e) => e.id === 'rcstall:repeat'), 'still escalated: told');
  const file = path.join(dir, 'progress.json');
  const p = JSON.parse(fs.readFileSync(file, 'utf8'));
  const write = (at, more) => w.json(file, { ...p, ...more, history: [...p.history, { at: iso(at), step: 'snapshot', text: 'continued' }] });
  write(T0 - 30 * MIN, { steps: { snapshot: { ...p.steps.snapshot, status: 'waiting-retry', nextAttemptAt: T0 + HOUR, reason: 'continued' } } });
  const after = w.stalls(await w.pass({ act: false }));
  assert.ok(!after.some((e) => e.id === 'rcstall:repeat'));
  const age = after.find((e) => e.id === 'rcstall:age');
  if (age) { assert.match(age.evidence[0], /transient/u); assert.match(age.evidence.join(' '), /went on after that/u); assert.doesNotMatch(age.suggestedAction, /A person reads/u); }
  said(T0 - MIN);
  assert.ok(w.stalls(await w.pass({ act: false })).some((e) => e.id === 'rcstall:repeat'), 'said after the progress: still counts');
});

test('a release that really stands still is never told "No action", however the packet the slot named ended (BL-1305)', async (t) => {
  const w = world(t, { tagAgeH: 60, commits: ['product'], commitAgeH: 40 });
  w.auto(); w.taskState = 'Disabled';
  const dir = openPacket(w, 'a', T0 - 6 * HOUR);
  const file = path.join(dir, 'progress.json');
  const p = JSON.parse(fs.readFileSync(file, 'utf8'));
  const check = async (slotAt, change, repeats = 4) => {
    w.status({ at: iso(slotAt), outcome: 'failed', repeats, reason: `rc packet ${w.packetId} (0.1.0-rc.98) needs a person at step promote: x` });
    w.json(file, { ...p, ...change });
    const rows = w.stalls(await w.pass({ act: false }));
    const age = rows.find((e) => e.id === 'rcstall:age');
    assert.ok(age);
    for (const row of rows) { assert.doesNotMatch(row.suggestedAction, /No action/u, row.id); assert.doesNotMatch(row.evidence[0], /transient/u, row.id); }
    assert.match(age.suggestedAction, /has not run since/u);
    assert.ok(rows.some((e) => e.id === 'rcstall:repeat'), 'the repeat is told too');
  };
  await check(T0 - 5 * HOUR - 10 * MIN, { supersededAt: iso(T0 - 5 * HOUR), superseded: { step: 'promote', fingerprint: 'f' } });
  await check(T0 - 40 * HOUR, { completedAt: iso(T0 - 39 * HOUR) });
  // Still open and working, but the slot is overdue.
  const step = { ...p.steps.snapshot, status: 'waiting-retry', nextAttemptAt: T0 + HOUR };
  await check(T0 - 4 * HOUR, { steps: { snapshot: step }, history: [...p.history, { at: iso(T0 - 20 * MIN), step: 'snapshot', text: 'continued' }] });
});

test('run(): real git against a silent socket is killed with its whole tree (Git\\cmd wrapper first on PATH)', { skip: process.platform !== 'win32' || !fs.existsSync('C:\\Program Files\\Git\\cmd\\git.exe') }, async (t) => {
  const net = await import('node:net');
  const server = net.createServer((socket) => { socket.on('error', () => {}); }); // accepts, never answers
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const port = server.address().port;
  const oldPath = process.env.PATH;
  process.env.PATH = `C:\\Program Files\\Git\\cmd;${oldPath}`;
  t.after(() => { process.env.PATH = oldPath; server.close(); });
  const started = Date.now();
  const r = await run('git', ['ls-remote', `http://127.0.0.1:${port}/x.git`], { timeout: 1500 });
  assert.equal(r.timedOut, true); assert.ok(Date.now() - started < 6000);
  const survivors = () => spawnSync('powershell.exe', ['-NoProfile', '-Command',
    `(Get-CimInstance Win32_Process | Where-Object { $_.Name -in 'git.exe','git-remote-http.exe' -and $_.CommandLine -like '*127.0.0.1:${port}*' } | Measure-Object).Count`], { encoding: 'utf8' }).stdout.trim();
  let left = survivors();
  for (let i = 0; i < 20 && left !== '0'; i++) { await new Promise((r2) => setTimeout(r2, 250)); left = survivors(); }
  assert.equal(left, '0', 'no git.exe or git-remote-http.exe survives the timeout');
});

test('approval-dependent causes say what the owner must do: automatic rc off, and a hold', async (t) => {
  const w = world(t, { tagAgeH: 30, commits: ['product'], commitAgeH: 26 });
  w.status({ outcome: 'off', reason: 'automatic rc is off', repeats: 1 }); w.auto(false); w.taskState = 'Disabled';
  let r = await w.pass();
  const age = w.stalls(r).find((e) => e.id === 'rcstall:age');
  assert.match(age.evidence[0], /approval-dependent/u); assert.match(age.suggestedAction, /rc-auto\.json/u);
  w.auto(true);
  w.json(w.p('ci', 'holds.json'), { holds: [{ id: 'h1', project: 'unravis', reason: 'freeze', start: iso(w.now - MIN), end: iso(w.now + HOUR) }] });
  r = await w.pass();
  assert.match(w.stalls(r).find((e) => e.id === 'rcstall:age').suggestedAction, /hold h1.*owner lifts/u);
});

test('trigger: starts the existing task once per new green commit, within cooldown, daily cap, lock, switch and hold', async (t) => {
  const w = world(t, { tagAgeH: 3, commits: ['product'] });
  w.auto(); w.status({ outcome: 'skipped', reason: 'waiting for a green develop run', repeats: 1, gSha: 'old' });
  w.ghGreen = git(w.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0];
  // dry run: would, never does
  let r = await w.pass({ act: false });
  assert.match(r.actions.at(-1).result, /would run \(new-green-sha\)/u); assert.deepEqual(w.executed, []);
  assert.equal(fs.existsSync(w.p('state', 'rc-trigger.json')), false, 'a dry run records nothing');
  // act: one start, recorded with its reason
  r = await w.pass();
  assert.deepEqual(w.executed, [['Start-ScheduledTask', '-TaskName', RC_SLOT_TASK]]);
  assert.match(r.actions.at(-1).result, /^ran \(new-green-sha: [0-9a-f]{40}\)$/u);
  assert.equal(w.triggerState().starts.length, 1); assert.equal(w.triggerState().starts[0].reason, 'new-green-sha');
  // cooldown, then same key after the cooldown: still nothing
  w.now += 5 * MIN; await w.pass(); assert.equal(w.executed.length, 1, 'cooldown 20 min');
  w.now += 30 * MIN; await w.pass(); assert.equal(w.executed.length, 1, 'the same green commit never starts the slot twice');
  // lock held, switch off, hold, task Running: no start even with a new commit
  const next = () => { w.commit('product'); w.ghGreen = git(w.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0]; w.now += 30 * MIN; };
  next(); w.lockHeld = true; await w.pass(); assert.equal(w.executed.length, 1, 'slot lock held'); w.lockHeld = false;
  w.auto(false); await w.pass(); assert.equal(w.executed.length, 1, 'rc-auto off'); w.auto(true);
  w.json(w.p('ci', 'holds.json'), { holds: [{ id: 'h', project: 'all', reason: 'x', start: iso(w.now - MIN), end: iso(w.now + HOUR) }] });
  await w.pass(); assert.equal(w.executed.length, 1, 'owner hold'); fs.rmSync(w.p('ci', 'holds.json'));
  w.taskState = 'Running'; await w.pass(); assert.equal(w.executed.length, 1, 'task running'); w.taskState = 'Ready';
  fs.writeFileSync(w.p('rcslot', 'stop'), ''); await w.pass(); assert.equal(w.executed.length, 1, 'owner stop file'); fs.rmSync(w.p('rcslot', 'stop'));
  // all gates open again: the new commit starts it
  await w.pass(); assert.equal(w.executed.length, 2);
  // daily cap
  const st = w.triggerState(); st.starts = Array.from({ length: 24 }, (_, i) => ({ at: w.now - (30 + i) * MIN, reason: 'new-green-sha', key: 'k' + i }));
  w.json(w.p('state', 'rc-trigger.json'), st); next(); await w.pass(); assert.equal(w.executed.length, 2, 'daily cap 24');
  w.now += 24 * HOUR; await w.pass(); assert.equal(w.executed.length, 3, 'the window rolls');
});

test('trigger: a promote check that only ran out of time counts as a broken tool; one real refusal in the table does not', () => {
  // the reason rcslot/status.json really had on 23 Dec 2026, 11:11 UTC
  const real = 'promote check: Completeness static | FAIL | timed out after 120 s on a busy machine; rerun: node D:\\Scratch\\rc-ca... | node tools/completeness/check.mjs --mode release --static --head d286f3a9';
  assert.equal(toolFailed(real), true);
  assert.equal(toolFailed(`${real}; Drift gate | FAIL | timed out after 120 s on a busy machine; rerun`), true);
  assert.equal(toolFailed(`${real}; Release scope | FAIL | 3 blockers are open`), false);
  assert.equal(toolFailed('promote check: Release scope | FAIL | 3 blockers are open'), false);
  assert.equal(toolFailed(undefined), false);
  const ps = fs.readFileSync(new URL('../../release/Preflight-Release.ps1', import.meta.url), 'utf8');
  assert.ok(ps.includes('timed out after $TimeoutSec s on a busy machine'), 'the wording is the preflight script\'s own');
});

test('trigger: a slot whose own tool broke gets one more try per commit; a refusal does not', async (t) => {
  const w = world(t, { tagAgeH: 3, commits: ['product'] });
  w.auto(); w.ghGreen = git(w.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0];
  const broke = 'rolling scope could not run (tools/release/rc-roll.mjs ensure): }  Node.js v22\nrelease scope is not reconciled: x';
  const slot = (reason, at = w.now) => w.status({ outcome: 'failed', reason, repeats: 1, gSha: w.ghGreen, at: iso(at) });
  // a gate said no, also when a later line mentions a broken tool
  slot('release scope is not reconciled: x\nrolling scope could not run', w.now - HOUR); await w.pass(); assert.equal(w.executed.length, 0, 'a refusal waits for a new commit');
  slot(broke); await w.pass(); assert.equal(w.executed.length, 0, 'not straight away');
  w.now += 21 * MIN; const r = await w.pass(); assert.equal(w.executed.length, 1); assert.match(r.actions.at(-1).result, /tool-failed/u);
  // it broke again on the same commit: no loop
  slot(broke); w.now += HOUR; await w.pass(); assert.equal(w.executed.length, 1, 'once per commit');
  // it stopped before it had a commit: once in 24 h, and the two failures taking turns do not make each other look new
  const early = () => w.status({ outcome: 'failed', reason: 'gh run list gave unreadable output', repeats: 1, gSha: '', at: iso(w.now) });
  early(); w.now += HOUR; await w.pass(); assert.equal(w.triggerState().starts.at(-1).reason, 'new-green-sha', 'the green commit it never saw comes first');
  early(); w.now += HOUR; await w.pass(); assert.equal(w.executed.length, 3); assert.equal(w.triggerState().starts.at(-1).reason, 'tool-failed');
  early(); w.now += HOUR; await w.pass(); assert.equal(w.executed.length, 3, 'not twice in 24 h');
  slot(broke); w.now += HOUR; await w.pass(); assert.equal(w.executed.length, 3, 'the same commit again after another failure');
  early(); w.now += 24 * HOUR; await w.pass(); assert.equal(w.executed.length, 4, 'a day later');
  // a status without a readable time says nothing about the cooldown
  w.status({ outcome: 'failed', reason: broke, repeats: 1, gSha: 'f'.repeat(40), at: 'x' }); w.ghGreen = 'f'.repeat(40);
  w.now += HOUR; await w.pass(); assert.equal(w.executed.length, 4, 'no readable time');
  // the wording is the slot's own
  const ps = fs.readFileSync(new URL('../../release/Invoke-RcSlot.ps1', import.meta.url), 'utf8');
  for (const text of ["'rolling scope could not run (", "'gh run list gave unreadable output'", "'gh pr list gave unreadable output'"]) assert.ok(ps.includes(text), text);
});

test('trigger: a superseded packet waits out the refusal cooldown (60 min, as rc-cadence), then one start', async (t) => {
  assert.equal(SUPERSEDE_COOLDOWN, REFUSAL_COOLDOWN_MS, 'the one-shot start must not be spent before the slot may freeze the same commit again');
  const w2 = world(t, { tagAgeH: 3, commits: ['product'] });
  w2.auto(); w2.ghGreen = git(w2.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0]; w2.status({ outcome: 'failed', reason: 'x', repeats: 1, gSha: w2.ghGreen, at: iso(w2.now - 2 * HOUR) });
  superseded(w2, 'a', w2.now - 5 * MIN);
  await w2.pass(); assert.equal(w2.executed.length, 0, 'cooldown not elapsed');
  w2.now += 40 * MIN; await w2.pass(); assert.equal(w2.executed.length, 0, '45 min is not 60');
  w2.now += 20 * MIN; const r2 = await w2.pass(); assert.equal(w2.executed.length, 1); assert.match(r2.actions.at(-1).result, /superseded-cooldown/u);
  w2.now += 25 * MIN; await w2.pass(); assert.equal(w2.executed.length, 1, 'once per superseded packet');
  // One the follow-up closed afterwards is bookkeeping: it starts nothing.
  const w3 = world(t, { tagAgeH: 3, commits: ['product'] });
  w3.auto(); w3.ghGreen = git(w3.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0]; w3.status({ outcome: 'failed', reason: 'x', repeats: 1, gSha: w3.ghGreen, at: iso(w3.now - 2 * HOUR) });
  superseded(w3, 'a', w3.now - 5 * MIN);
  const file = path.join(w3.p('state', 'packets'), w3.packetId, 'progress.json'); const p = JSON.parse(fs.readFileSync(file, 'utf8'));
  w3.json(file, { ...p, superseded: { ...p.superseded, closedAt: p.supersededAt } });
  w3.now += 70 * MIN; await w3.pass(); assert.equal(w3.executed.length, 0, 'closed: no start');
});

test('a stopped rc packet is closed, not a global owner stop: the trigger still works (live state of rc-0-1-0-rc-98-f746141)', async (t) => {
  const w = world(t, { tagAgeH: 3, commits: ['product'] });
  w.auto(); w.status({ outcome: 'failed', reason: 'rc packet needs a person', repeats: 1, gSha: 'old' });
  w.ghGreen = git(w.repo, ['ls-remote', 'origin', 'develop']).split(/\s/u)[0];
  const dir = openPacket(w, 'b', w.now - 9 * HOUR, 'escalated');
  fs.writeFileSync(path.join(dir, 'stop'), '');
  const r = await w.pass();
  assert.equal(w.executed.length, 1, 'the stop file ends that packet only');
  assert.doesNotMatch(JSON.stringify(w.stalls(r)), /owner lifts/u);
});

test('the slot lock probe sees a real exclusive hold (Windows) and a free file', { skip: process.platform !== 'win32' }, async (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'slotlock-')); t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  assert.equal(slotLockHeld(dir), false);
  fs.writeFileSync(path.join(dir, 'rc-slot.lock'), 'x');
  assert.equal(slotLockHeld(dir), false, 'a lock file nobody holds is free (a crash leaves it behind)');
  const holder = spawn('pwsh', ['-NoProfile', '-Command', `$f=[IO.FileStream]::new('${path.join(dir, 'rc-slot.lock')}','OpenOrCreate','ReadWrite','None'); 'held'; Start-Sleep 20`], { stdio: ['ignore', 'pipe', 'ignore'] });
  const closed = new Promise((resolve) => holder.once('close', resolve));
  try {
    await new Promise((resolve) => holder.stdout.once('data', resolve));
    assert.equal(slotLockHeld(dir), true);
  } finally { holder.kill(); await closed; }
  assert.equal(slotLockHeld(dir), false, 'released with the process');
});

test('product-path rule and release-tag order match Invoke-RcSlot.ps1', { skip: process.platform !== 'win32' }, () => {
  const script = path.resolve(here, '..', '..', 'release', 'Invoke-RcSlot.ps1');
  const paths = ['internal/a.go', 'internal/a_test.go', 'docs/x.md', 'web/src/App.svelte', 'web/src/a.test.ts', 'web/dist/x.js', 'tools/release/Foo.ps1', 'tools/release/Test-Foo.ps1',
    'go.mod', 'go.sum', 'main.go', 'cmd/x/main.go', 'internal/testdata/a.json', 'tools/ci/a.mjs', 'README.md', 'internal\\win\\a.go'];
  const tags = ['v0.1.0-rc.9', 'v0.1.0-rc.10', 'v0.1.0', 'v0.1.1-rc.1', 'v0.1.0-rc.97', 'junk'];
  const ps = `
$ast = [Management.Automation.Language.Parser]::ParseFile('${script}', [ref]$null, [ref]$null)
foreach ($n in 'Test-ProductPath','Get-ReleaseKey','Compare-ReleaseKey','Get-LastReleaseTag') { . ([scriptblock]::Create(($ast.FindAll({ param($a) $a -is [Management.Automation.Language.FunctionDefinitionAst] -and $a.Name -eq $n }, $true)[0].Extent.Text))) }
$p = @(${paths.map((x) => `'${x.replaceAll('\\', '\\\\')}'`).join(',')})
($p | ForEach-Object { [string](Test-ProductPath $_) }) -join ','
Get-LastReleaseTag @(${tags.map((x) => `'${x}'`).join(',')})`;
  const r = spawnSync('pwsh', ['-NoProfile', '-Command', ps], { encoding: 'utf8' });
  assert.ok(!r.error && r.status === 0, `pwsh could not run the slot functions: ${r.error ?? r.stderr}`);
  const [flags, tag] = r.stdout.trim().split(/\r?\n/u);
  assert.equal(flags, paths.map((x) => (isProductPath(x) ? 'True' : 'False')).join(','));
  assert.equal(tag, lastReleaseTag(tags)); assert.equal(tag, 'v0.1.1-rc.1');
});

test('the start is only possible through the allowlisted task (real executor refuses anything else)', async () => {
  const { executeAction, BlockedAction, startTask } = await import('./lib/actions.mjs');
  await assert.rejects(() => executeAction(startTask('Some other task')), BlockedAction);
  await executeAction(startTask(RC_SLOT_TASK), () => {}); // allowed, nothing executed
});
