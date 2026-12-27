// A release's promote step that stopped is looked up on GitHub and continued by the factory (promote-recovery.mjs, BL-1302). Real job
// processes in temp folders, a stand-in release script and stand-in GitHub answers: nothing is released, no repository is changed.
// The read of GitHub itself is tested in tools/release/test-promote-state.mjs.
import assert from 'node:assert/strict';
import { spawn } from 'node:child_process';
import crypto from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { pidAlive, readJson } from './lib/jobs.mjs';
import { addPacket, advancePackets, settleStep } from './lib/packets.mjs';
import { isReleasePromote, MAX_REARMS, probePromote, promoteRunning } from './lib/promote-recovery.mjs';

const HOUR = 60 * 60_000;
const SHA = 'a'.repeat(40);
const REPO = 'o/r';

async function waitFor(check, ms = 30_000) {
  const end = Date.now() + ms;
  for (;;) {
    const value = await check();
    if (value) return value;
    if (Date.now() > end) return null;
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
}

function sandbox(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'promote-recovery-'));
  const s = { dir, state: path.join(dir, 'factory'), work: path.join(dir, 'work'), rcslotDir: path.join(dir, 'rcslot'), ciStore: path.join(dir, 'ci', 'store'),
    asked: 0, closed: [], verdict: { verdict: 'rearm', reason: 'the build is green' }, base: Date.now(), extra: {} };
  // Not beside the packets: a job's supervisor advances the packets it finds beside its jobs, with the real checks, and would race with this
  // test's own passes (it won on Linux). That event is tested in test-continuity.mjs.
  s.jobsDir = path.join(dir, 'apart', 'jobs'); s.packetsDir = path.join(s.state, 'packets'); s.runtimeRoot = path.join(s.state, 'runtime');
  for (const d of [s.work, s.rcslotDir, s.ciStore, path.join(s.runtimeRoot, 'tools', 'release')]) fs.mkdirSync(d, { recursive: true });
  fs.writeFileSync(path.join(s.rcslotDir, 'rc-auto.json'), JSON.stringify({ enabled: true, mode: 'packet' }));
  // The stand-in release script: each promote run takes the next exit code from exits.json.
  fs.writeFileSync(path.join(s.runtimeRoot, 'tools', 'release', 'rc-cadence.mjs'), `import fs from 'node:fs';
const verb = process.argv[2];
if (verb === 'promote-state') { console.log(fs.readFileSync('answer.txt', 'utf8')); process.exit(0); }
if (verb === 'promote-close') { console.log(JSON.stringify({ closed: [1541] })); process.exit(0); }
if (verb !== 'promote') process.exit(0);
const exits = JSON.parse(fs.readFileSync('exits.json', 'utf8'));
const code = exits.shift() ?? 0; fs.writeFileSync('exits.json', JSON.stringify(exits));
console.log('promote exits ' + code); process.exit(code);`);
  s.pass = (now = Date.now(), extra = {}) => advancePackets({ packetsDir: s.packetsDir, jobsDir: s.jobsDir, now, act: true, starts: new Map(), delays: [0, 0, 0], staleMs: 48 * HOUR,
    startGraceMs: 48 * HOUR, runtimeRoot: s.runtimeRoot, promote: { running: async () => false, probe: () => { s.asked++; return typeof s.verdict === 'function' ? s.verdict() : s.verdict; }, close: (packet) => { s.closed.push(packet.id); return { closed: [1540] }; }, ...s.extra }, ...extra });
  /** A pass every hour, as a running PC makes them more often. Returns the last pass. The stopped run is known to be gone: a process list that
   *  could not be read on a busy PC would cost one of these hours. */
  s.hourly = async (from, to) => { let last; s.extra = { ...s.extra, lookup: async () => new Map() }; for (let h = from; h <= to; h++) last = await s.pass(Date.now() + h * HOUR); return last; };
  s.exits = (...codes) => fs.writeFileSync(path.join(s.work, 'exits.json'), JSON.stringify(codes));
  s.progress = (id) => readJson(path.join(s.packetsDir, id, 'progress.json'));
  s.promote = (id) => s.progress(id).steps.promote;
  s.runs = (id) => (fs.existsSync(s.jobsDir) ? fs.readdirSync(s.jobsDir).filter((j) => j.startsWith(`${id}.promote.`)).length : 0);
  s.ended = (id, n) => waitFor(() => readJson(path.join(s.jobsDir, `${id}.promote.${n}`, 'done.json')));
  t.after(async () => {
    await waitFor(() => (fs.existsSync(s.jobsDir) ? fs.readdirSync(s.jobsDir) : []).every((id) => !pidAlive(readJson(path.join(s.jobsDir, id, 'job.json'))?.supervisorPid)), 15_000);
    await new Promise((resolve) => setTimeout(resolve, 300));
    fs.rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 });
  });
  return s;
}

const release = (s, id, { frozenAt = new Date().toISOString(), max = 3, ...extra } = {}) => ({
  schema: 1, id, cwd: s.work, tooling: 'runtime', supersede: { group: 'rc-cadence', maxConsecutive: max },
  steps: [
    { name: 'promote', needs: 'machine', mutates: true, command: ['node', 'tools/release/rc-cadence.mjs', 'promote', '--sha', SHA, '--repo', REPO], maxAttempts: 1, timeoutMinutes: 5, refusalExitCodes: [7] },
    { name: 'release', needs: 'machine', command: ['node', 'tools/release/rc-cadence.mjs', 'release'], maxAttempts: 1 },
  ],
  rcCadence: { version: '0.1.0-rc.9', tag: 'v0.1.0-rc.9', sha: SHA, previous: 'v0.1.0-rc.8', releaseOnly: false, repo: REPO, frozenAt }, ...extra,
});

/** Runs the first promote to its end with this exit code. */
async function firstStop(s, id, ...codes) {
  s.exits(...codes);
  await s.pass();
  assert.ok(await s.ended(id, 1), 'the first run ended');
}
const rowsOf = (out, id) => out.rows.filter((r) => r.class === 'packet-escalated' && JSON.stringify(r).includes(id));
const TIMEOUT = { timeout: 120_000 };

test('a stopped promote whose build is green now goes on by itself, in the same pass, and raises no alert', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-green';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1, 0);
  const out = await s.pass();
  assert.equal(rowsOf(out, id).length, 0);
  assert.equal(s.asked, 1);
  assert.ok(await s.ended(id, 2));
  await s.pass();
  assert.equal(s.promote(id).status, 'done');
  assert.equal(s.runs(id), 2);
  assert.equal(s.promote(id).promoteRecovery.count, 1);
  assert.match(JSON.stringify(s.progress(id).history), /the factory checks on GitHub[\s\S]*continued by the factory \(1 of 3\)/u);
});

test('already merged: goes on however old it is, also when a later run refuses, and is never replaced', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-merged';
  addPacket(s.packetsDir, release(s, id, { frozenAt: new Date(Date.now() - 40 * HOUR).toISOString() }));
  await firstStop(s, id, 1, 7, 0);
  s.verdict = { verdict: 'merged', reason: 'the commit is in master' };
  await s.pass();
  assert.ok(await s.ended(id, 2));
  await s.pass();
  assert.equal(s.progress(id).supersededAt, undefined);
  assert.ok(await s.ended(id, 3));
  await s.pass();
  assert.equal(s.promote(id).status, 'done');
});

test('a red build replaces the release once; the same end three releases in a row goes to a person', TIMEOUT, async (t) => {
  const s = sandbox(t);
  s.verdict = { verdict: 'red', reason: 'the build of the promotion failed' };
  for (const [i, id] of ['rc-red-1', 'rc-red-2', 'rc-red-3'].entries()) {
    addPacket(s.packetsDir, release(s, id, { frozenAt: new Date(s.base + i * 1000).toISOString() }));
    await firstStop(s, id, 1);
    const out = await s.pass(Date.now(), { only: id });
    assert.equal(s.runs(id), 1, 'not run again');
    if (i < 2) {
      assert.ok(s.progress(id).supersededAt, id);
      assert.equal(s.closed.at(-1), id, 'its promotion pull request is closed');
      assert.match(JSON.stringify(s.progress(id).history), /closed the replaced release's promotion pull request 1540/u);
      assert.match(s.promote(id).reason, /cannot go on \(the build of the promotion failed\)/u);
      assert.doesNotMatch(s.promote(id).reason, /before changing anything/u);
    } else {
      assert.equal(s.progress(id).supersededAt, undefined);
      assert.equal(s.closed.length, 2, 'left open for the person');
      assert.equal(rowsOf(out, id).length, 1);
      const asked = s.asked;
      await s.pass(Date.now() + HOUR);
      assert.equal(s.asked, asked, 'with a person: not looked at again');
    }
  }
});

test('too old and not merged is replaced; still being merged waits', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-old';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1);
  s.verdict = { verdict: 'wait', reason: 'the checks are still running' };
  await s.pass();
  assert.equal(s.promote(id).status, 'retry-wait');
  await s.pass(Date.now() + 1000);
  assert.equal(s.asked, 1, 'not asked again before its time');
  await s.hourly(1, 23);
  assert.equal(s.promote(id).status, 'retry-wait');
  await s.hourly(24, 26);
  assert.ok(s.progress(id).supersededAt);
  assert.match(s.promote(id).reason, /waited for a day/u);
  assert.equal(s.runs(id), 1);
});

test('hours in which nobody looked do not count as waiting', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-off';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1);
  s.verdict = { verdict: 'wait', reason: 'the checks are still running' };
  await s.pass();
  for (const h of [30, 60, 90]) await s.pass(Date.now() + h * HOUR);
  assert.equal(s.promote(id).status, 'retry-wait');
  assert.ok(!s.progress(id).supersededAt);
});

test('an old freeze that is still being merged waits first; merged but not visible never ends in a replacement', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-late';
  addPacket(s.packetsDir, release(s, id, { frozenAt: new Date(Date.now() - 25 * HOUR).toISOString() }));
  await firstStop(s, id, 1);
  s.verdict = { verdict: 'wait', reason: 'pull request 5 is merged but master does not show it yet', mergedPull: true };
  await s.pass();
  assert.equal(s.promote(id).status, 'retry-wait');
  assert.equal(rowsOf(await s.hourly(1, 25), id).length, 1);
  assert.ok(!s.progress(id).supersededAt);
  assert.match(s.promote(id).reason, /needs a person: a day later still/u);
});

test('a later run that refused waits too while something may still land', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-refused-wait';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1, 7);
  await s.pass();
  assert.ok(await s.ended(id, 2));
  s.verdict = { verdict: 'wait', reason: 'the build is still running' };
  await s.pass();
  assert.equal(s.promote(id).status, 'retry-wait');
  assert.ok(!s.progress(id).supersededAt);
});

test('a release script that outlived its worker is waited for', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-orphan';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1);
  for (const answer of [true, null]) { s.extra = { running: async () => answer }; await s.pass(Date.now() + HOUR * (answer ? 1 : 2)); assert.equal(s.promote(id).status, 'retry-wait'); assert.equal(s.asked, 0); }
  s.extra = {};
  await s.pass(Date.now() + 3 * HOUR);
  assert.ok(await s.ended(id, 2));
});

test('the limit: three times more, then one escalation that stays; a restart does not reset the count', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-limit';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1, 1, 1, 1, 1, 1);
  for (let n = 2; n <= MAX_REARMS + 1; n++) {
    assert.equal(rowsOf(await s.pass(), id).length, 0);
    assert.equal(s.promote(id).promoteRecovery.count, n - 1, 'kept in progress.json before the run ends');
    assert.ok(await s.ended(id, n));
  }
  assert.equal(rowsOf(await s.pass(), id).length, 1);
  assert.match(s.promote(id).reason, /needs a person: it was continued 3 time/u);
  const asked = s.asked;
  await s.pass(Date.now() + HOUR);
  assert.equal(s.asked, asked);
  assert.equal(s.runs(id), MAX_REARMS + 1);
  await assert.rejects(settleStep(s.packetsDir, id, 'promote', 'retry', 'looked'), /owner's confirmation/u, 'the by-hand retry still needs the owner');
});

test('a hold, or a packet stop file set during the check, waits without using a try', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-hold';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1, 0);
  fs.writeFileSync(path.join(s.rcslotDir, 'stop'), '');
  await s.pass();
  assert.equal(s.asked, 0);
  assert.equal(s.promote(id).status, 'retry-wait');
  assert.equal(s.promote(id).promoteRecovery.count, 0);
  fs.rmSync(path.join(s.rcslotDir, 'stop'));
  s.verdict = () => { fs.writeFileSync(path.join(s.packetsDir, id, 'stop'), ''); return { verdict: 'rearm', reason: 'green' }; };
  await s.pass(Date.now() + 6 * 60_000);
  assert.equal(s.asked, 1);
  assert.equal(s.runs(id), 1);
  assert.equal(s.promote(id).promoteRecovery.count, 0);
});

test('left alone: automatic releases off, an older release packet, a stopped packet, an owner stop, a dry run', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-new';
  addPacket(s.packetsDir, release(s, 'rc-older', { frozenAt: new Date(Date.now() - HOUR).toISOString() }));
  await firstStop(s, 'rc-older', 1);
  addPacket(s.packetsDir, release(s, id));
  await s.pass(Date.now(), { only: 'rc-older' });
  assert.equal(s.promote('rc-older').status, 'escalated');
  fs.writeFileSync(path.join(s.packetsDir, 'rc-older', 'stop'), '');
  await firstStop(s, id, 1);
  fs.writeFileSync(path.join(s.rcslotDir, 'rc-auto.json'), JSON.stringify({ enabled: false }));
  assert.equal(rowsOf(await s.pass(), id).length, 1);
  fs.writeFileSync(path.join(s.rcslotDir, 'rc-auto.json'), JSON.stringify({ enabled: true, mode: 'packet' }));
  await s.pass(Date.now(), { act: false });
  const file = path.join(s.packetsDir, id, 'progress.json');
  const p = readJson(file); p.steps.promote.ownerStopJob = p.steps.promote.jobId; fs.writeFileSync(file, JSON.stringify(p));
  await s.pass();
  assert.equal(s.asked, 0);
  assert.equal(s.runs(id), 1);
  delete p.steps.promote.ownerStopJob; fs.writeFileSync(file, JSON.stringify(p));
  await s.pass();
  assert.equal(s.asked, 1, 'switched on again and not stopped by the owner: it goes on');
  assert.ok(await s.ended(id, 2));
});

test('a person is asked for a changed promotion; unreadable GitHub waits and asks after a day', TIMEOUT, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, release(s, 'rc-closed'));
  await firstStop(s, 'rc-closed', 1);
  s.verdict = { verdict: 'person', reason: 'someone closed the pull request' };
  assert.equal(rowsOf(await s.pass(), 'rc-closed').length, 1);
  addPacket(s.packetsDir, release(s, 'rc-dark', { frozenAt: new Date(s.base + 1000).toISOString() }));
  await firstStop(s, 'rc-dark', 1);
  s.verdict = { verdict: 'made-up', reason: 'x' };
  await s.pass();
  assert.equal(s.promote('rc-dark').status, 'retry-wait');
  assert.equal(rowsOf(await s.hourly(1, 25), 'rc-dark').length, 1);
  assert.equal(s.runs('rc-dark'), 1);
});

test('a run that may still be alive, or cannot be looked up, is waited for', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-alive';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1, 0);
  const job = readJson(path.join(s.jobsDir, `${id}.promote.1`, 'job.json'));
  s.extra = { lookup: async () => new Map([[job.childPid, Date.parse(job.childStartedAt)]]) };
  await s.pass();
  s.extra = { lookup: async () => null };
  await s.pass(Date.now() + 6 * 60_000);
  assert.equal(s.asked, 0);
  s.extra = { lookup: async () => new Map([[job.childPid, Date.parse(job.childStartedAt) + HOUR]]) };
  await s.pass(Date.now() + 12 * 60_000);
  assert.equal(s.asked, 1, 'the number now belongs to another program');
  assert.ok(await s.ended(id, 2));
});

test('closing asks the runtime rc-cadence.mjs and reads its answer', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-realclose';
  s.verdict = { verdict: 'red', reason: 'the build of the promotion failed' };
  s.extra = { close: undefined };
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1);
  await s.pass();
  assert.match(JSON.stringify(s.progress(id).history), /closed the replaced release's promotion pull request 1541/u);
});

test('a promotion pull request that cannot be closed is recorded and the release is still replaced', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-noclose';
  s.verdict = { verdict: 'red', reason: 'the build of the promotion failed' };
  s.extra = { close: () => ({ error: 'GitHub did not answer' }) };
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1);
  await s.pass();
  assert.ok(s.progress(id).supersededAt);
  assert.match(JSON.stringify(s.progress(id).history), /was not closed \(GitHub did not answer\)/u);
});

test('a refusal on the first run is replaced without asking GitHub, as before', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-refused';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 7);
  await s.pass();
  assert.ok(s.progress(id).supersededAt);
  assert.match(s.promote(id).reason, /refused \(exit 7\) before changing anything/u);
  assert.equal(s.asked, 0);
});

test('a refusal on a later run asks GitHub first: not merged means replaced', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-refused-later';
  addPacket(s.packetsDir, release(s, id));
  await firstStop(s, id, 1, 7);
  await s.pass();
  assert.ok(await s.ended(id, 2));
  await s.pass();
  assert.equal(s.asked, 2);
  assert.ok(s.progress(id).supersededAt);
  assert.equal(s.runs(id), 2);
});

test('only the exact promote step of a release packet qualifies', (t) => {
  const s = sandbox(t);
  const ok = release(s, 'rc-x');
  const step = ok.steps[0];
  assert.equal(isReleasePromote(ok, step), true);
  assert.equal(isReleasePromote({ ...ok, tooling: undefined }, step), false);
  assert.equal(isReleasePromote({ ...ok, rcCadence: undefined }, step), false);
  assert.equal(isReleasePromote({ ...ok, supersede: undefined }, step), false);
  for (const change of [{ name: 'merge' }, { mutates: false }, { command: [...step.command, '--force'] }, { command: ['node', 'tools/release/other.mjs', ...step.command.slice(2)] },
    { command: step.command.map((c) => (c === SHA ? 'b'.repeat(40) : c)) }]) assert.equal(isReleasePromote(ok, { ...step, ...change }), false, JSON.stringify(change));
});

test('another step that changes the repository still waits for the owner', TIMEOUT, async (t) => {
  const s = sandbox(t); const id = 'rc-other';
  const packet = release(s, id); packet.steps[0].name = 'merge';
  addPacket(s.packetsDir, packet);
  s.exits(1);
  await s.pass();
  assert.ok(await waitFor(() => readJson(path.join(s.jobsDir, `${id}.merge.1`, 'done.json'))));
  assert.equal(rowsOf(await s.pass(), id).length, 1);
  await s.pass(Date.now() + HOUR);
  assert.equal(s.asked, 0);
});

test('the check runs the runtime script; anything but one clear answer is unreadable', (t) => {
  const s = sandbox(t);
  const packet = release(s, 'rc-probe');
  const resolve = (command) => ({ command: [command[0], path.join(s.runtimeRoot, ...command[1].split('/')), ...command.slice(2)] });
  fs.writeFileSync(path.join(s.work, 'answer.txt'), '{"verdict":"merged","reason":"in master"}');
  assert.deepEqual(probePromote(packet, resolve), { verdict: 'merged', reason: 'in master' });
  fs.writeFileSync(path.join(s.work, 'answer.txt'), 'oops');
  assert.equal(probePromote(packet, resolve).verdict, 'unreadable');
  fs.rmSync(path.join(s.work, 'answer.txt'));
  assert.equal(probePromote(packet, resolve).verdict, 'unreadable');
  assert.equal(probePromote(packet, () => ({ error: 'no script' })).verdict, 'unreadable');
});

test('the real look at running programs finds a script by name and commit, and not itself', { ...TIMEOUT, skip: process.platform !== 'win32' }, async (t) => {
  const sha = crypto.randomUUID().replaceAll('-', '').padEnd(40, '0');
  assert.equal(await promoteRunning(sha), false);
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'promote-running-'));
  const file = path.join(dir, 'Promote-Develop.ps1'); fs.writeFileSync(file, 'Start-Sleep 60');
  const child = spawn('powershell.exe', ['-NoProfile', '-NonInteractive', '-File', file, '-UpTo', sha], { windowsHide: true, stdio: 'ignore' });
  t.after(async () => { const gone = new Promise((r) => child.once('exit', r)); child.kill(); await gone; fs.rmSync(dir, { recursive: true, force: true }); });
  assert.equal(await waitFor(() => promoteRunning(sha)), true);
});
