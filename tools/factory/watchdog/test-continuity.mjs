// Controlled interruption tests for BL-1212 (durable jobs, work packets, dependency probes). Real processes, temp folders, stub
// commands: no Docker is stopped, no release runs, nothing is registered. Each test names what it proves and why it would fail
// without the feature.
import { probeDependencies } from './lib/deps.mjs';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { binding, jobStatus, linuxStartMs, pidAlive, processStarts, readJson, startJob, writeAtomic } from './lib/jobs.mjs';
import { addPacket, advancePackets, classifyLimit, commandProblem, InvalidTransition, packetJobPids, resumePacket, settleStep } from './lib/packets.mjs';
import { buildPaths } from './lib/paths.mjs';
import { runWatchdog } from './watchdog.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
const jobCli = path.join(here, 'job.mjs');
const node = process.execPath;
const fast = { delays: [0, 0, 0], staleMs: 1500, startGraceMs: 20_000 };

function sandbox(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'bl1212-'));
  const s = { dir, jobsDir: path.join(dir, 'state', 'jobs'), packetsDir: path.join(dir, 'state', 'packets'), work: path.join(dir, 'work') };
  fs.mkdirSync(s.work, { recursive: true });
  t.after(async () => {
    // Let the last started job finish (its cwd is in the sandbox) before removing the folder.
    const ids = () => (fs.existsSync(s.jobsDir) ? fs.readdirSync(s.jobsDir) : []);
    await waitFor(() => ids().every((id) => {
      const job = readJson(path.join(s.jobsDir, id, 'job.json'));
      return job?.state === 'running' && !pidAlive(job.supervisorPid);
    }), 15_000);
    await new Promise((resolve) => setTimeout(resolve, 300));
    fs.rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 });
  });
  return s;
}

async function waitFor(check, ms = 20_000, every = 100) {
  const end = Date.now() + ms;
  for (;;) {
    const value = await check();
    if (value) return value;
    if (Date.now() > end) return null;
    await new Promise((resolve) => setTimeout(resolve, every));
  }
}

// A kill returns before the process is gone (SIGKILL is delivered asynchronously; taskkill too can return first): wait until it is
// dead (or a zombie), so the next step of a test sees the state it is about.
function untilGone(pid) {
  const until = Date.now() + 10_000;
  const pause = new Int32Array(new SharedArrayBuffer(4));
  while (pidAlive(pid) && Date.now() < until) Atomics.wait(pause, 0, 0, 20);
  assert(!pidAlive(pid), `process ${pid} is still alive 10 s after it was killed`);
}
function killTreeOf(pid) {
  if (process.platform === 'win32') execFileSync('taskkill', ['/PID', String(pid), '/T', '/F'], { stdio: 'ignore', windowsHide: true });
  else try { process.kill(-pid, 'SIGKILL'); } catch { process.kill(pid, 'SIGKILL'); }
  untilGone(pid);
}
function killOnly(pid) {
  if (process.platform === 'win32') execFileSync('taskkill', ['/PID', String(pid), '/F'], { stdio: 'ignore', windowsHide: true });
  else process.kill(pid, 'SIGKILL');
  untilGone(pid);
}

const writeLater = (file, ms) => `setTimeout(()=>require('fs').writeFileSync(${JSON.stringify(file)},'done'),${ms})`;
const sleepForever = 'setInterval(()=>{},1e6)';
// Waits for the test to write `go`, then writes `file`: ordering by an event, not by a timer, so a slow CI machine cannot reorder it.
const writeOnGo = (go, file) => `const fs=require('fs');const t=setInterval(()=>{if(fs.existsSync(${JSON.stringify(go)})){clearInterval(t);fs.writeFileSync(${JSON.stringify(file)},'done')}},20)`;
// Packets may run node only with a script file inside the packet folder (no -e): each step's code is written to one.
let scriptSeq = 0;
const machine = (s, name, code, extra = {}) => {
  const file = `step-${name}-${++scriptSeq}.cjs`;
  fs.writeFileSync(path.join(s.work, file), code);
  return { name, needs: 'machine', command: ['node', file], ...extra };
};
const pass = (s, extra = {}) => advancePackets({ packetsDir: s.packetsDir, jobsDir: s.jobsDir, now: Date.now(), act: true, starts: new Map(), ...fast, ...extra });
const passWithStarts = async (s, extra = {}) => pass(s, { starts: await processStarts(packetJobPids(s.packetsDir, s.jobsDir)), ...extra });
const progress = (s, id) => readJson(path.join(s.packetsDir, id, 'progress.json'));
const jobsOf = (s) => (fs.existsSync(s.jobsDir) ? fs.readdirSync(s.jobsDir).sort() : []);
const doneOf = (s, id) => waitFor(() => readJson(path.join(s.jobsDir, id, 'done.json')));

// 1. The AI session (the starter) is ended while the job runs. On Windows the starter runs in a Job Object with KILL_ON_JOB_CLOSE
//    and the job is closed (how an app session or a Task Scheduler limit ends a whole process family, descendants included); on
//    POSIX its process group is killed. Without the wrapper the command is in that family and dies with it (the control case).
async function runAndEndStarter(s, code, ready) {
  const script = path.join(s.dir, `starter-${path.basename(ready)}.cjs`);
  fs.writeFileSync(script, `${code};require('fs').writeFileSync(${JSON.stringify(ready)},'1');${sleepForever}`);
  if (process.platform === 'win32') {
    const helper = path.join(here, 'fixtures', 'kill-job-object.ps1');
    spawnSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-ExecutionPolicy', 'Bypass', '-File', helper, '-Node', node, '-Script', script, '-Ready', ready],
      { stdio: 'ignore', windowsHide: true, timeout: 60_000 });
  } else {
    const starter = spawn(node, [script], { stdio: 'ignore', detached: true });
    assert(await waitFor(() => fs.existsSync(ready), 30_000), 'starter ready');
    killTreeOf(starter.pid);
  }
  assert(fs.existsSync(ready), 'the starter ran before it was ended');
}

test('starter killed: the job outlives it and writes its done record', { timeout: 120_000 }, async (t) => {
  const s = sandbox(t);
  const state = path.dirname(s.jobsDir);
  const out = path.join(s.work, 'with-wrapper.txt');
  const control = path.join(s.work, 'without-wrapper.txt');
  const go = path.join(s.work, 'go');
  const goControl = path.join(s.work, 'go-control');
  await runAndEndStarter(s, `require('child_process').spawnSync(${JSON.stringify(node)},[${JSON.stringify(jobCli)},'run','--state-dir',${JSON.stringify(state)},'--id','gate-1','--heartbeat-ms','200','--',${JSON.stringify(node)},'-e',${JSON.stringify(writeOnGo(go, out))}],{stdio:'ignore'})`,
    path.join(s.work, 'ready1'));
  assert.equal(fs.existsSync(out), false, 'the starter was ended before the job finished');
  fs.writeFileSync(go, '1');
  const done = await doneOf(s, 'gate-1');
  assert.equal(done?.status, 'passed');
  assert.equal(fs.readFileSync(out, 'utf8'), 'done');

  // Control: the same command as a plain child of the starter (what the AI session's background shell did) dies with it.
  await runAndEndStarter(s, `require('child_process').spawn(${JSON.stringify(node)},['-e',${JSON.stringify(writeOnGo(goControl, control))}],{stdio:'ignore'})`,
    path.join(s.work, 'ready2'));
  fs.writeFileSync(goControl, '1');
  await new Promise((resolve) => setTimeout(resolve, 3000)); // a live child polls every 20 ms; 3 s is ample for it to have written
  assert.equal(fs.existsSync(control), false, 'without the wrapper the work is lost');
});

// 2. A gate finishes while no AI session exists. Its supervisor treats completion as an event and advances the packet itself, so
//    the next step starts within seconds with no scheduled pass and no AI. Without that, the step stays done-but-unseen until someone looks.
test('job completes with no AI around: the next step starts by itself within seconds, then the packet completes', { timeout: 90_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'two-step', cwd: s.work, inputs: [], steps: [
    machine(s, 'gate', writeOnGo(path.join(s.work, 'go'), path.join(s.work, 'gate.txt')), { check: { exitCode: 0, files: ['gate.txt'] }, heartbeatMs: 200 }),
    machine(s, 'report', writeLater(path.join(s.work, 'report.txt'), 10), { heartbeatMs: 200 }),
  ] });
  let r = await pass(s);
  assert.deepEqual(r.actions.map((a) => a.result), ['started two-step.gate.1']);
  r = await pass(s);
  assert.deepEqual(r.actions.map((a) => a.result), ['running two-step.gate.1'], 'one step at a time: nothing else starts while it runs');
  fs.writeFileSync(path.join(s.work, 'go'), '1');
  // No more passes from here on: only the supervisors act.
  assert(await waitFor(() => progress(s, 'two-step')?.completedAt, 60_000), 'the packet completed with no pass and no AI');
  const p = progress(s, 'two-step');
  const gateDone = Date.parse(readJson(path.join(s.jobsDir, 'two-step.gate.1', 'done.json')).finishedAt);
  const reportCreated = Date.parse(readJson(path.join(s.jobsDir, 'two-step.report.1', 'job.json')).createdAt);
  console.log(`# measured: next step created ${reportCreated - gateDone} ms after the gate's done record`);
  assert(reportCreated - gateDone < 30_000);
  assert.equal(p.steps.gate.evidence.jobId, 'two-step.gate.1');
  assert.equal(typeof p.steps.gate.evidence.inputHash, 'string');
  assert.deepEqual(jobsOf(s), ['two-step.gate.1', 'two-step.report.1'], 'each step ran exactly once');
});

// 3. A worker dies mid-step (its supervisor is killed). The pass sees at once that the supervisor's pid is gone, retries once,
//    and escalates with the reason after the second death. Without the check the step would show "running" forever.
test('worker unresponsive: stale heartbeat -> killed, retried once, then escalated', { timeout: 120_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'hangs', cwd: s.work, steps: [machine(s, 'gate', sleepForever, { maxAttempts: 2, heartbeatMs: 100 })] });
  const orphans = [];
  const hang = async (id) => {
    const record = await waitFor(() => { const j = readJson(path.join(s.jobsDir, id, 'job.json')); return j?.childPid && j; });
    orphans.push(record.childPid);
    killOnly(record.supervisorPid); // the worker stops responding; its command is left behind, hung
    const killedAt = Date.now();
    assert(await waitFor(() => jobStatus(s.jobsDir, id, Date.now(), fast).state === 'stale', 10_000));
    console.log(`# measured: ${id} seen as stale ${Date.now() - killedAt} ms after its supervisor was killed (pid check)`);
  };
  let r = await passWithStarts(s);
  assert.deepEqual(r.actions.map((a) => a.result), ['started hangs.gate.1']);
  await hang('hangs.gate.1');
  r = await passWithStarts(s);
  assert.match(r.actions[0].result, /^stopped hangs\.gate\.1: worker stopped responding/u);
  assert.equal(r.actions[1].result, 'started hangs.gate.2', 'retried once (backoff 0 in the test)');
  await hang('hangs.gate.2');
  const last = await passWithStarts(s);
  const row = last.rows.find((x) => x.class === 'packet-escalated');
  assert.match(row?.reason ?? '', /step gate failed 2 time\(s\); last: worker stopped responding: supervisor process \d+ is gone/u);
  assert.equal(readJson(path.join(s.jobsDir, 'hangs.gate.1', 'done.json')).status, 'killed');
  const alive = await processStarts(orphans);
  assert.equal(alive.size, 0, 'no command of a dead worker is left running');
  const again = await passWithStarts(s);
  assert.deepEqual(jobsOf(s), ['hangs.gate.1', 'hangs.gate.2'], 'escalated: no endless retries');
  assert.equal(again.rows[0].class, 'packet-escalated');
});

// A frozen supervisor (pid there, heartbeat stopped) leaves its command running: the pass kills that command, but only a process
// whose start time matches the record (a reused pid belongs to someone else and is never touched). (A supervisor that dies takes its
// command with it: Node puts children in a kill-on-close job object, so no orphan is left in that case.)
test('frozen worker: seen through the heartbeat age; its command is killed only when pid and start time match', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'frozen', cwd: s.work, steps: [machine(s, 'gate', sleepForever, { maxAttempts: 1 })] });
  const hung = spawn(node, ['-e', sleepForever], { detached: true, stdio: 'ignore' });
  const stranger = spawn(node, ['-e', sleepForever], { detached: true, stdio: 'ignore' });
  t.after(() => { for (const p of [hung, stranger]) try { process.kill(p.pid); } catch { /* gone */ } });
  await new Promise((resolve) => setTimeout(resolve, 500));
  const now = Date.now();
  const old = new Date(now - 5 * 60_000).toISOString();
  const dir = path.join(s.jobsDir, 'frozen.gate.1');
  fs.mkdirSync(dir, { recursive: true });
  // supervisorPid is the stranger with a wrong start time (as if the pid had been reused): alive, so only the heartbeat says stale.
  fs.writeFileSync(path.join(dir, 'job.json'), JSON.stringify({ schema: 1, id: 'frozen.gate.1', kind: 'packet:frozen:gate', command: [node], cwd: s.work,
    createdAt: old, state: 'running', heartbeatMs: 10_000, supervisorPid: stranger.pid, supervisorStartedAt: old,
    childPid: hung.pid, childStartedAt: new Date(now).toISOString() }));
  fs.writeFileSync(path.join(dir, 'heartbeat.json'), JSON.stringify({ at: old }));
  fs.writeFileSync(path.join(s.packetsDir, 'frozen', 'progress.json'), JSON.stringify({ schema: 1, id: 'frozen', history: [],
    steps: { gate: { status: 'running', attempts: 1, runs: 1, externalWaits: 0, jobId: 'frozen.gate.1', nextAttemptAt: 0, reason: null, evidence: null } } }));
  const first = await advancePackets({ packetsDir: s.packetsDir, jobsDir: s.jobsDir, now, act: true,
    starts: await processStarts(packetJobPids(s.packetsDir, s.jobsDir)) });
  // A late heartbeat on a live supervisor is first confirmed (the PC may just have woken up); nothing is killed yet.
  assert.deepEqual(first.actions.map((a) => a.result), ['heartbeat of frozen.gate.1 is late; confirming before acting']);
  assert.equal(fs.existsSync(path.join(dir, 'done.json')), false);
  const r = await advancePackets({ packetsDir: s.packetsDir, jobsDir: s.jobsDir, now: now + 21_000, act: true,
    starts: await processStarts(packetJobPids(s.packetsDir, s.jobsDir)) });
  assert.match(r.rows[0].reason, /worker stopped responding: heartbeat \d+ s old/u);
  assert.deepEqual(readJson(path.join(dir, 'done.json')).killedPids, [hung.pid]);
  const left = await processStarts([hung.pid, stranger.pid]);
  const why = () => {
    let stat = 'gone';
    try { stat = fs.readFileSync(`/proc/${hung.pid}/stat`, 'utf8').trim(); } catch { /* not linux or gone */ }
    return `the hung command was killed: hung pid ${hung.pid} start ${left.get(hung.pid)} recorded ${new Date(now).toISOString()}; stranger ${stranger.pid}; `
      + `done ${JSON.stringify(readJson(path.join(dir, 'done.json')))}; actions ${JSON.stringify(r.actions)}; stat ${stat}`;
  };
  assert.equal(left.has(hung.pid), false, why());
  assert.equal(left.has(stranger.pid), true, 'a process whose start time does not match was left alone');
});

test('hung command past its time limit: the supervisor stops it and the step fails with the reason', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'slow', cwd: s.work, steps: [machine(s, 'gate', sleepForever, { maxAttempts: 1, timeoutMinutes: 0.03, heartbeatMs: 200 })] });
  await pass(s);
  const done = await doneOf(s, 'slow.gate.1');
  assert.equal(done.status, 'timeout');
  const r = await pass(s);
  assert.match(r.rows[0].reason, /timed out after 0.03 minute/u);
});

// 4. A dependency is down: the step waits (no attempt used, no job started); once the probe recovers it starts.
test('dependency down then back: the step waits without using attempts, then runs', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'needs-docker', cwd: s.work, steps: [machine(s, 'ci', writeLater(path.join(s.work, 'ci.txt'), 10), { requires: ['docker'] })] });
  for (let i = 0; i < 3; i++) {
    const r = await pass(s, { deps: { docker: { ok: false, reason: 'docker engine is not running' } } });
    assert.equal(r.rows[0].class, 'packet-blocked');
    assert.match(r.rows[0].reason, /waiting for docker \(docker engine is not running\)/u);
  }
  assert.deepEqual(jobsOf(s), []);
  assert.equal(progress(s, 'needs-docker').steps.ci.attempts, 0);
  const r = await pass(s, { deps: { docker: { ok: true, reason: 'engine 29' } } });
  assert.deepEqual(r.actions.map((a) => a.result), ['started needs-docker.ci.1']);
});

test('storage pressure holds a step that names no dependency, and it runs when admitted again', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'no-room', cwd: s.work, steps: [machine(s, 'ci', writeLater(path.join(s.work, 'ci.txt'), 10))] });
  const file = path.join(s.dir, 'maint', 'storage-state.json');
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const capacity = async (admitHeavy, ageMinutes) => {
    fs.writeFileSync(file, `\uFEFF${JSON.stringify({ schema: 1, ts: new Date(Date.now() - ageMinutes * 60_000).toISOString(), admitHeavy })}`);
    return (await probeDependencies(['storage-capacity'], { stateDir: path.join(s.dir, 'state') })).results;
  };
  assert.equal((await capacity(false, 21))['storage-capacity'].ok, true, 'an old "no" does not hold work for ever');
  const held = await pass(s, { deps: await capacity(false, 1) });
  assert.match(held.rows[0].reason, /waiting for storage-capacity/u);
  assert.equal(progress(s, 'no-room').steps.ci.attempts, 0);
  const r = await pass(s, { deps: await capacity(true, 1) });
  assert.deepEqual(r.actions.map((x) => x.result), ['started no-room.ci.1']);
});

test('storage pressure does not hold the GitHub merge of merge-when-green, and holds everything that only looks like it', { timeout: 60_000 }, async (t) => {
  const head = 'a'.repeat(40);
  const mergeWhenGreen = { pr: 7, head, reviewedBy: 'x', review: 'y' };
  const command = ['node', 'merge-when-green.mjs', 'merge', '--pr', '7', '--head', head];
  // One sandbox per case: two packets for one pull request replace each other.
  const run = async (id, fields, change) => {
    const s = sandbox(t);
    fs.writeFileSync(path.join(s.work, 'merge-when-green.mjs'), 'process.exit(0);\n');
    addPacket(s.packetsDir, { schema: 1, id, cwd: s.work, ...fields, steps: [{ name: 'merge', needs: 'machine', mutates: true, maxAttempts: 1, command, ...change }] });
    const r = await pass(s, { deps: { 'storage-capacity': { ok: false, reason: 'storage is under pressure' } }, ai: { command: ['claude', '-p'], allowedRoots: [s.dir] } });
    return { started: r.actions.map((a) => a.result), held: r.rows.map((x) => x.reason) };
  };
  assert.deepEqual(await run('merge-ok', { mergeWhenGreen }, {}), { started: ['started merge-ok.merge.1'], held: [] });
  for (const [id, fields, change] of [
    ['no-marker', {}, {}],
    ['other-pr', { mergeWhenGreen: { ...mergeWhenGreen, pr: 8 } }, {}],
    ['other-head', { mergeWhenGreen: { ...mergeWhenGreen, head: 'b'.repeat(40) } }, {}],
    ['more-arguments', { mergeWhenGreen }, { command: [...command, '--also', 'x'] }],
    ['other-verb', { mergeWhenGreen }, { command: command.map((c) => (c === 'merge' ? 'register' : c)) }],
    ['asks-for-room', { mergeWhenGreen }, { requires: ['storage-capacity'] }],
    ['text-pr', { mergeWhenGreen: { ...mergeWhenGreen, pr: '7' } }, {}],
    ['short-head', { mergeWhenGreen: { ...mergeWhenGreen, head: 'abc' } }, { command: [...command.slice(0, -1), 'abc'] }],
    ['with-poll', { mergeWhenGreen }, { poll: { command: ['node', 'merge-when-green.mjs'] } }],
    ['ai-step', { mergeWhenGreen }, { needs: 'ai', prompt: 'x', mutates: false }],
  ]) {
    const { started, held } = await run(id, fields, change);
    assert.deepEqual(started, [], `${id} must not start`);
    assert.match(held.join(' '), /waiting for storage-capacity/u, `${id} is held for storage`);
  }
});

test('watchdog: Docker and the agent down -> one start of Homestretch-AutoRedeploy per run, verified by the same probe, closed when back', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  const empty = path.join(s.dir, 'empty');
  fs.mkdirSync(empty);
  let up = false;
  const calls = [];
  const probe = () => (up ? { ok: true, reason: 'up' } : { ok: false, reason: 'down' });
  const options = {
    lookupWindows: async () => ({ starts: new Map(), tasks: [] }), checkHub: async () => ({ status: 'ok', jobs: [], total: 0 }),
    deps: { docker: probe, 'homestretch-agent': probe }, execute: async (cmd, args) => { calls.push([cmd, ...args].join(' ')); },
    resourceUsage: () => ({ maxRSS: 1 }),
  };
  let now = Date.parse('2026-12-19T00:00:00Z');
  const runAt = () => runWatchdog(buildPaths(['--act', '--state-dir', path.join(s.dir, 'state'), '--claude-home', empty, '--desktop-root', empty,
    '--temp-root', empty, '--deps', 'docker,homestretch-agent', '--now', new Date(now).toISOString()], {}), options);
  let r = await runAt();
  assert.deepEqual(calls, [], 'one observation is not an outage yet');
  now += 10 * 60_000;
  r = await runAt();
  assert.deepEqual(calls, ['Start-ScheduledTask -TaskName Homestretch-AutoRedeploy'], 'started once for two problems with one remedy');
  assert.deepEqual(r.open.map((o) => o.id).sort(), ['dep:docker', 'dep:homestretch-agent']);
  now += 60_000;
  await runAt();
  assert.equal(calls.length, 1, 'backoff: no second start within 5 minutes');
  up = true;
  now += 10 * 60_000;
  r = await runAt();
  assert.deepEqual(r.open, [], 'the same probe saw it back: episode closed');
  const state = readJson(path.join(s.dir, 'state', 'watchdog.json'));
  assert.deepEqual(state.history.map((h) => h.id).sort(), ['dep:docker', 'dep:homestretch-agent']);
  up = false;
  for (let i = 0; i < 12; i++) { now += 60 * 60_000; r = await runAt(); }
  assert.equal(calls.length, 4, 'three starts per episode, then it stops trying');
  assert.match(r.open.find((o) => o.id === 'dep:docker').suggestedAction, /quit it from the tray/u);
});

test('storage pressure holds packet steps in a whole watchdog pass with the installed dependency list, without a fault row', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  const empty = path.join(s.dir, 'empty');
  fs.mkdirSync(empty);
  addPacket(s.packetsDir, { schema: 1, id: 'no-room', cwd: s.work, steps: [machine(s, 'ci', writeLater(path.join(s.work, 'ci.txt'), 10))] });
  const up = () => ({ ok: true, reason: 'up' });
  fs.mkdirSync(path.join(s.dir, 'maint'));
  fs.writeFileSync(path.join(s.dir, 'maint', 'storage-state.json'), JSON.stringify({ schema: 1, ts: new Date().toISOString(), admitHeavy: false }));
  const r = await runWatchdog(buildPaths(['--state-dir', path.join(s.dir, 'state'), '--claude-home', empty, '--desktop-root', empty, '--temp-root', empty, '--deps', 'docker'], {}), {
    lookupWindows: async () => ({ starts: new Map(), tasks: [] }), checkHub: async () => ({ status: 'ok', jobs: [], total: 0 }),
    deps: { docker: up }, resourceUsage: () => ({ maxRSS: 1 }),
  });
  assert.match(JSON.stringify(r), /waiting for storage-capacity/u);
  assert.doesNotMatch(JSON.stringify(r), /would start no-room|dep:storage-capacity/u);
});

// 5. Usage limit: the AI command says so; the step waits for the reset (no retry loop), then runs once more and succeeds.
test('usage limit: classified as an external blocker, resumed after the reset, not hot-looped', { timeout: 90_000 }, async (t) => {
  const s = sandbox(t);
  const stub = path.join(s.work, 'stub-ai.cjs');
  const counter = path.join(s.dir, 'calls');
  const reset = Math.floor(Date.now() / 1000) + 3600;
  fs.writeFileSync(stub, `const fs=require('fs');const n=Number(fs.existsSync(${JSON.stringify(counter)})?fs.readFileSync(${JSON.stringify(counter)},'utf8'):0)+1;fs.writeFileSync(${JSON.stringify(counter)},String(n));
if(n===1){console.log('Claude AI usage limit reached|${reset}');process.exit(1)}console.log('review done');`);
  addPacket(s.packetsDir, { schema: 1, id: 'review', cwd: s.work, steps: [{ name: 'design-review', needs: 'ai', prompt: 'Review the change.', heartbeatMs: 200 }] });
  // A worker runs only in a git worktree under an allowed root.
  execFileSync('git', ['init', '-q', s.work], { windowsHide: true });
  const ai = { command: ['node', 'stub-ai.cjs'], allowedRoots: [s.dir] };
  await pass(s, { ai });
  await doneOf(s, 'review.design-review.1');
  let r = await pass(s, { ai });
  assert.equal(r.rows[0].class, 'packet-blocked');
  assert.match(r.rows[0].reason, new RegExp(`AI usage limit reached; resumes after ${new Date(reset * 1000).toISOString().slice(0, 16)}`, 'u'));
  for (let i = 0; i < 3; i++) await pass(s, { ai, now: Date.now() + i * 60_000 });
  assert.deepEqual(jobsOf(s), ['review.design-review.1'], 'nothing reran before the reset');
  r = await pass(s, { ai, now: reset * 1000 + 1000 });
  assert.deepEqual(r.actions.map((a) => a.result), ['started review.design-review.2']);
  await doneOf(s, 'review.design-review.2');
  r = await pass(s, { ai, now: reset * 1000 + 2000 });
  assert.equal(progress(s, 'review').steps['design-review'].status, 'done');
  assert.equal(progress(s, 'review').steps['design-review'].attempts, 1, 'the limit did not use up the one AI attempt');
});

test('limit and sign-in classification, and AI off by default: waiting for intelligence with the resume prompt', async (t) => {
  const now = Date.parse('2026-12-19T00:00:00Z');
  assert.deepEqual(classifyLimit('Claude AI usage limit reached|1766102400', now), { kind: 'usage-limit', resetAt: 1766102400000 });
  assert.deepEqual(classifyLimit('429 rate limit, try again in 20 minutes', now), { kind: 'usage-limit', resetAt: now + 20 * 60_000 });
  assert.deepEqual(classifyLimit('Error: 401 Unauthorized', now), { kind: 'auth' });
  assert.equal(classifyLimit('test failed: expected 2', now), null);
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'judge', cwd: s.work, steps: [
    { name: 'security-review', needs: 'ai', prompt: 'Review the trust boundary.' },
    machine(s, 'after', writeLater(path.join(s.work, 'after.txt'), 10)),
  ] });
  let r = await pass(s);
  assert.equal(r.rows[0].class, 'packet-waiting-ai');
  const request = fs.readFileSync(path.join(s.packetsDir, 'judge', 'request-security-review.md'), 'utf8');
  assert.match(request, /packet\.mjs complete judge security-review/u);
  assert.deepEqual(jobsOf(s), [], 'no AI command configured: nothing spends usage');
  await settleStep(s.packetsDir, 'judge', 'security-review', 'complete', 'reviewed');
  r = await pass(s);
  assert.deepEqual(r.actions.map((a) => a.result), ['started judge.after.1']);
});

// 6. Restart: the runner's state is reloaded from disk and the processes are gone.
test('restart: a result written while nobody watched is used once; a dead job is retried exactly once; a lost launch starts once', { timeout: 90_000 }, async (t) => {
  const s = sandbox(t);
  // (a) the job finished during the "outage" and its completion event was lost: the next pass reconciles it, no rerun.
  addPacket(s.packetsDir, { schema: 1, id: 'finished-offline', cwd: s.work, steps: [machine(s, 'gate', 'process.exit(0)')] });
  const bound = binding({ cwd: s.work, inputs: [] });
  const offDir = path.join(s.jobsDir, 'finished-offline.gate.1');
  fs.mkdirSync(offDir, { recursive: true });
  fs.writeFileSync(path.join(offDir, 'job.json'), JSON.stringify({ schema: 1, id: 'finished-offline.gate.1', kind: 'packet:finished-offline:gate', command: [node], cwd: s.work, createdAt: new Date().toISOString(), state: 'running', ...bound }));
  fs.writeFileSync(path.join(offDir, 'done.json'), JSON.stringify({ schema: 1, id: 'finished-offline.gate.1', status: 'passed', exitCode: 0, finishedAt: new Date().toISOString(), ...bound }));
  fs.writeFileSync(path.join(s.packetsDir, 'finished-offline', 'progress.json'), JSON.stringify({ schema: 1, id: 'finished-offline', history: [],
    steps: { gate: { status: 'running', attempts: 1, runs: 1, externalWaits: 0, jobId: 'finished-offline.gate.1', nextAttemptAt: 0, reason: null, evidence: null } } }));
  // (b) a job whose processes vanished in the restart: records say running, heartbeat old, no done.json.
  addPacket(s.packetsDir, { schema: 1, id: 'died', cwd: s.work, steps: [machine(s, 'gate', writeLater(path.join(s.work, 'b.txt'), 10), { heartbeatMs: 200 })] });
  const old = new Date(Date.now() - 3600_000).toISOString();
  const deadDir = path.join(s.jobsDir, 'died.gate.1');
  fs.mkdirSync(deadDir, { recursive: true });
  fs.writeFileSync(path.join(deadDir, 'job.json'), JSON.stringify({ schema: 1, id: 'died.gate.1', kind: 'packet:died:gate', command: [node], cwd: s.work,
    createdAt: old, state: 'running', heartbeatMs: 200, supervisorPid: 4_000_001, supervisorStartedAt: old, childPid: 4_000_002, childStartedAt: old }));
  fs.writeFileSync(path.join(deadDir, 'heartbeat.json'), JSON.stringify({ at: old }));
  fs.writeFileSync(path.join(s.packetsDir, 'died', 'progress.json'), JSON.stringify({ schema: 1, id: 'died', history: [],
    steps: { gate: { status: 'running', attempts: 1, externalWaits: 0, jobId: 'died.gate.1', nextAttemptAt: 0, reason: null, evidence: null } } }));
  // (c) the pass died after recording the attempt and before launching it.
  addPacket(s.packetsDir, { schema: 1, id: 'lost-launch', cwd: s.work, steps: [machine(s, 'gate', writeLater(path.join(s.work, 'c.txt'), 10), { heartbeatMs: 200 })] });
  fs.writeFileSync(path.join(s.packetsDir, 'lost-launch', 'progress.json'), JSON.stringify({ schema: 1, id: 'lost-launch', history: [],
    steps: { gate: { status: 'running', attempts: 1, externalWaits: 0, jobId: 'lost-launch.gate.1', nextAttemptAt: 0, reason: null, evidence: null } } }));

  const r = await passWithStarts(s); // a fresh call: everything is read back from disk
  const results = r.actions.map((a) => a.result);
  assert(results.includes('completed finished-offline.gate.1'));
  assert(results.some((x) => /^stopped died\.gate\.1: worker stopped responding/u.test(x)));
  assert(results.includes('started died.gate.2'));
  assert(results.includes('started lost-launch.gate.2'));
  const second = await passWithStarts(s);
  assert(!second.actions.some((a) => a.result.startsWith('started')), 'a second pass starts nothing twice');
  assert.deepEqual(jobsOf(s), ['died.gate.1', 'died.gate.2', 'finished-offline.gate.1', 'lost-launch.gate.2']);
  assert.equal(readJson(path.join(deadDir, 'done.json')).killedPids.length, 0, 'pids that do not match the record are never killed');
});

// Evidence binding: a result from other inputs is refused, and a later input change reopens finished steps.
test('stale evidence is refused; a completed packet is final', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  fs.writeFileSync(path.join(s.work, 'input.txt'), 'v1');
  addPacket(s.packetsDir, { schema: 1, id: 'bound', cwd: s.work, inputs: ['input.txt'], steps: [
    machine(s, 'gate', writeOnGo(path.join(s.dir, 'go'), path.join(s.work, 'g.txt')), { heartbeatMs: 200 }),
  ] });
  await pass(s);
  fs.writeFileSync(path.join(s.work, 'input.txt'), 'v2'); // changed while the gate ran
  fs.writeFileSync(path.join(s.dir, 'go'), '1');
  assert(await waitFor(() => progress(s, 'bound').steps.gate.status === 'done', 30_000));
  const history = progress(s, 'bound').history.map((h) => h.text);
  assert(history.some((text) => /refused the result of bound\.gate\.1: inputs changed while it ran/u.test(text)), history.join('\n'));
  assert.equal(progress(s, 'bound').steps.gate.evidence.jobId, 'bound.gate.2', 'only the run on the current inputs counts');
  // Once a packet is complete it is final: a later change in its folder never runs its steps (a merge, a release) again.
  fs.writeFileSync(path.join(s.work, 'input.txt'), 'v3');
  const r = await pass(s);
  assert.deepEqual(r.actions.map((a) => a.result), ['complete']);
  assert.deepEqual(jobsOf(s), ['bound.gate.1', 'bound.gate.2']);
});

test('inputs that keep changing are bounded: a step that writes its own inputs, and a later step that dirties an earlier one', { timeout: 120_000 }, async (t) => {
  const s = sandbox(t);
  const input = path.join(s.work, 'input.txt');
  fs.writeFileSync(input, 'x');
  const append = `require('fs').appendFileSync(${JSON.stringify(input)},'+')`;
  addPacket(s.packetsDir, { schema: 1, id: 'self', cwd: s.work, inputs: ['input.txt'], steps: [machine(s, 'gate', append, { heartbeatMs: 200 })] });
  addPacket(s.packetsDir, { schema: 1, id: 'later', cwd: s.work, inputs: ['input.txt'], steps: [
    machine(s, 'a', 'process.exit(0)', { heartbeatMs: 200 }), machine(s, 'b', append, { heartbeatMs: 200 }),
  ] });
  // Driven by state, not by a count of passes: the jobs' own completion events also advance the packets, so how many passes it takes
  // depends on timing. The bound is on jobs (asserted below), and the time limit only stops a test that would loop.
  const escalatedIds = () => ['later', 'self'].filter((id) => Object.values(progress(s, id)?.steps ?? {}).some((x) => x.status === 'escalated'));
  const deadline = Date.now() + 90_000;
  while (escalatedIds().length < 2 && Date.now() < deadline) {
    await waitFor(() => jobsOf(s).every((id) => fs.existsSync(path.join(s.jobsDir, id, 'done.json'))), 10_000);
    await pass(s);
  }
  assert.deepEqual(escalatedIds(), ['later', 'self'], `both end with a person, not a loop: ${jobsOf(s).join(', ')}`);
  const rows = (await pass(s)).rows.filter((row) => row.class === 'packet-escalated').map((row) => row.subject.id).sort();
  assert.deepEqual(rows, ['later', 'self'], 'and the pass reports both');
  assert.equal(jobsOf(s).filter((id) => id.startsWith('self.')).length, 2, 'a step changing its own inputs: two tries');
  assert(jobsOf(s).filter((id) => id.startsWith('later.')).length <= 12, `bounded: ${jobsOf(s).join(', ')}`);
});

test('a machine step whose output says 401 or 429 is a plain failure, not a sign-in or usage wait', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'routes', cwd: s.work, steps: [machine(s, 'go-test', "console.log('--- FAIL: TestRoute (401 Unauthorized, 429 rate limit)');process.exit(1)", { maxAttempts: 1, heartbeatMs: 200 })] });
  await pass(s);
  await doneOf(s, 'routes.go-test.1');
  const r = await pass(s);
  assert.equal(r.rows[0].class, 'packet-escalated');
  assert.match(r.rows[0].reason, /exit code 1 \(wanted 0\)/u);
});

test('a job id runs once: a second start is refused', async (t) => {
  const s = sandbox(t);
  const launched = [];
  const launch = async (argv) => { launched.push(argv); return 1; };
  await startJob({ jobsDir: s.jobsDir, id: 'once', command: [node, '-e', '1'], cwd: s.work, launch });
  await assert.rejects(startJob({ jobsDir: s.jobsDir, id: 'once', command: [node, '-e', '1'], cwd: s.work, launch }), /already exists/u);
  assert.equal(launched.length, 1);
});

// Invalid transitions are refused at the moment they are attempted, not reported afterwards.
test('refused transitions: skipped step, duplicate completion, missing evidence, evidence for another revision', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  execFileSync('git', ['init', '-q', s.work]);
  execFileSync('git', ['-C', s.work, '-c', 'user.email=t@t', '-c', 'user.name=t', 'commit', '-q', '--allow-empty', '-m', 'one']);
  addPacket(s.packetsDir, { schema: 1, id: 'gated', cwd: s.work, steps: [
    { name: 'design', needs: 'owner', prompt: 'Approve the design.' },
    { name: 'review', needs: 'ai', prompt: 'Review it.' },
  ] });
  await pass(s);
  await assert.rejects(settleStep(s.packetsDir, 'gated', 'review', 'complete', 'done early'), InvalidTransition, 'review before design is a skipped step');
  const owner = { ownerConfirmed: true };
  await assert.rejects(settleStep(s.packetsDir, 'gated', 'design', 'complete', '', Date.now(), null, owner), /missing evidence refused/u);
  await assert.rejects(settleStep(s.packetsDir, 'gated', 'design', 'complete', 'ok', Date.now(), 'f'.repeat(40), owner), /evidence for revision f+ refused/u);
  await settleStep(s.packetsDir, 'gated', 'design', 'complete', 'approved by owner', Date.now(), null, owner);
  await assert.rejects(settleStep(s.packetsDir, 'gated', 'design', 'complete', 'again', Date.now(), null, owner), /duplicate completion refused/u);
  await assert.rejects(settleStep(s.packetsDir, 'gated', 'review', 'complete', 'not asked yet'), /only a step waiting/u, 'the pass has not asked for it yet');
  // A new commit makes the owner's approval stale: the review cannot be completed on top of it.
  await pass(s);
  execFileSync('git', ['-C', s.work, '-c', 'user.email=t@t', '-c', 'user.name=t', 'commit', '-q', '--allow-empty', '-m', 'two']);
  await assert.rejects(settleStep(s.packetsDir, 'gated', 'review', 'complete', 'reviewed'), /cannot be completed before design/u);
});

// Approval holds and intentional stops: a step that needs the owner never runs by itself; a packet with a stop file is left alone,
// even when its job died.
test('approval holds and intentional stops are respected', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'held', cwd: s.work, steps: [
    { name: 'approve-release', needs: 'owner', prompt: 'Approve the release.' }, machine(s, 'release', writeLater(path.join(s.work, 'r.txt'), 10)),
  ] });
  for (let i = 0; i < 3; i++) {
    const r = await pass(s);
    assert.equal(r.rows[0].class, 'packet-waiting-owner');
  }
  assert.deepEqual(jobsOf(s), [], 'held: nothing ran without the approval');
  addPacket(s.packetsDir, { schema: 1, id: 'stopped', cwd: s.work, steps: [machine(s, 'gate', sleepForever, { heartbeatMs: 100 })] });
  await pass(s, { only: 'stopped' });
  const record = await waitFor(() => { const j = readJson(path.join(s.jobsDir, 'stopped.gate.1', 'job.json')); return j?.childPid && j; });
  fs.writeFileSync(path.join(s.packetsDir, 'stopped', 'stop'), 'owner stopped this on purpose');
  killTreeOf(record.supervisorPid);
  const r = await passWithStarts(s, { only: 'stopped' });
  assert.deepEqual(r.actions.map((a) => a.result), ['stopped by the owner (stop file); nothing started']);
  assert.deepEqual(jobsOf(s), ['stopped.gate.1'], 'an intentionally stopped packet is not restarted');
});

// Asynchronous hand-over: CI runs while no worker waits on it; independent packets keep moving; a pass checks the real CI state
// (stub gh: pending twice, then green) and the change advances to the merge step with no AI.
test('CI hand-over: independent work continues while CI runs, green CI advances with no AI, a red one is bounded', { timeout: 90_000 }, async (t) => {
  const s = sandbox(t);
  const gh = path.join(s.work, 'gh-stub.cjs');
  const calls = path.join(s.dir, 'gh-calls.log');
  fs.writeFileSync(gh, `const fs=require('fs');fs.appendFileSync(${JSON.stringify(calls)},process.argv.slice(2).join(' ')+'\\n');
const n=fs.readFileSync(${JSON.stringify(calls)},'utf8').split('\\n').filter(l=>l.startsWith('pr checks 101')).length;
if(process.argv[3]==='checks'&&process.argv[4]==='101'){console.log(n<3?'fast-gate pending':'fast-gate pass');process.exit(n<3?8:0)}
if(process.argv[3]==='checks'&&process.argv[4]==='102'){console.log('fast-gate fail');process.exit(1)}
if(process.argv[3]==='merge'){console.log('auto-merge enabled');process.exit(0)}`);
  const stubGh = (...args) => ['node', 'gh-stub.cjs', ...args];
  addPacket(s.packetsDir, { schema: 1, id: 'pr-101', cwd: s.work, steps: [
    { name: 'ci', needs: 'machine', poll: { command: stubGh('pr', 'checks', '101'), pendingExitCodes: [8], everyMinutes: 0 } },
    machine(s, 'merge', `require('child_process').execFileSync(${JSON.stringify(node)},[${JSON.stringify(gh)},'pr','merge','101','--auto','--merge'],{stdio:'inherit'})`, { heartbeatMs: 200 }),
  ] });
  addPacket(s.packetsDir, { schema: 1, id: 'other-work', cwd: s.work, steps: [
    machine(s, 'a', writeLater(path.join(s.work, 'a.txt'), 10), { heartbeatMs: 200 }), machine(s, 'b', writeLater(path.join(s.work, 'b.txt'), 10), { heartbeatMs: 200 }),
  ] });
  addPacket(s.packetsDir, { schema: 1, id: 'pr-102', cwd: s.work, steps: [
    { name: 'ci', needs: 'machine', maxAttempts: 2, poll: { command: stubGh('pr', 'checks', '102'), everyMinutes: 0 } },
  ] });
  const r1 = await pass(s);
  assert(r1.actions.some((a) => a.packet === 'pr-101' && /waiting for ci \(pending\)/u.test(a.result)));
  assert(r1.actions.some((a) => a.result === 'started other-work.a.1'), 'independent work started while CI runs');
  assert(await waitFor(() => progress(s, 'other-work')?.completedAt, 30_000), 'independent work finished while CI was still pending');
  await pass(s); // still pending (second check)
  assert.notEqual(progress(s, 'pr-101').steps.ci.status, 'done');
  const r3 = await pass(s); // green
  assert(r3.actions.some((a) => a.result === 'completed ci (event)'));
  assert(r3.actions.some((a) => a.result === 'started pr-101.merge.1'));
  assert(await waitFor(() => progress(s, 'pr-101')?.completedAt, 30_000), 'merged with no AI');
  assert.match(fs.readFileSync(calls, 'utf8'), /pr merge 101 --auto --merge/u);
  for (let i = 0; i < 3; i++) await pass(s, { delays: [0, 0, 0] });
  assert.equal(progress(s, 'pr-102').steps.ci.status, 'escalated', 'red CI: two tries, then a person');
  assert.match(progress(s, 'pr-102').steps.ci.reason, /exited 1: fast-gate fail/u);
  assert.doesNotMatch(JSON.stringify(progress(s, 'pr-102').history) + progress(s, 'pr-102').steps.ci.reason, /gh-stub|checks 102/u, 'no command line in reasons');
  assert.equal(fs.readFileSync(calls, 'utf8').split('\n').filter((l) => l.startsWith('pr checks 102')).length, 2, 'no endless retries');
});

// Recovery latency with the production defaults (no test shortcuts): a killed worker is seen on the very next pass and its step
// starts again in that same pass. With the one-minute pulse that is detection within 60 s and the restart in the same pass.
test('production defaults: a killed worker is detected and its step restarted in the same pass', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'resume', cwd: s.work, steps: [machine(s, 'gate', writeLater(path.join(s.work, 'x.txt'), 20_000))] });
  await advancePackets({ packetsDir: s.packetsDir, jobsDir: s.jobsDir, now: Date.now(), act: true, starts: new Map() });
  const record = await waitFor(() => { const j = readJson(path.join(s.jobsDir, 'resume.gate.1', 'job.json')); return j?.childPid && j; });
  killTreeOf(record.supervisorPid);
  const killedAt = Date.now();
  const started = performance.now();
  const r = await advancePackets({ packetsDir: s.packetsDir, jobsDir: s.jobsDir, now: Date.now(), act: true,
    starts: await processStarts(packetJobPids(s.packetsDir, s.jobsDir)) });
  const passMs = Math.round(performance.now() - started);
  assert.match(r.actions[0].result, /^stopped resume\.gate\.1: worker stopped responding: supervisor process \d+ is gone/u);
  assert.equal(r.actions[1].result, 'started resume.gate.2');
  console.log(`# measured: detected and restarted ${Date.now() - killedAt} ms after the kill, in one pass of ${passMs} ms`);
  killTreeOf((await waitFor(() => readJson(path.join(s.jobsDir, 'resume.gate.2', 'job.json'))?.supervisorPid)));
});

test('installer: installs the new files, passes the dependency list, registers the one-minute pulse', () => {
  const installer = fs.readFileSync(path.join(here, 'Install-Watchdog.ps1'), 'utf8');
  for (const file of ['job.mjs', 'packet.mjs', 'lib\\\\jobs.mjs', 'lib\\\\packets.mjs', 'lib\\\\deps.mjs']) assert.match(installer, new RegExp(`'${file}'`, 'u'));
  assert.match(installer, /\$pulseTaskName = 'Unravis-FactoryPulse'/u);
  assert.match(installer, /packet\.mjs'\), 'advance'\)/u);
  assert.match(installer, /\$pulseTrigger = New-ScheduledTaskTrigger -Once -At \(Get-Date\)\.AddMinutes\(1\) -RepetitionInterval \(New-TimeSpan -Minutes 1\)/u);
  assert.match(installer, /'--deps', \$depsList/u);
});

// Review fix 1: an owner hold or an owner stop cannot be lifted by a worker or AI process. The library refuses without the owner's
// confirmation, and the CLI gives that confirmation only on an interactive console (a piped or scheduled process is refused).
// Residual: the same Windows user can still edit the packet files directly.
test('owner holds and stops: an AI or worker process cannot approve or resume', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  const state = path.dirname(s.jobsDir);
  addPacket(s.packetsDir, { schema: 1, id: 'held', cwd: s.work, steps: [
    { name: 'approve', needs: 'owner', prompt: 'Approve the release.' }, machine(s, 'release', writeLater(path.join(s.work, 'r.txt'), 10)),
  ] });
  await pass(s);
  await assert.rejects(settleStep(s.packetsDir, 'held', 'approve', 'complete', 'approved, honest'), /owner's confirmation/u);
  const cli = (...args) => spawnSync(node, [path.join(here, 'packet.mjs'), ...args, '--state-dir', state], { encoding: 'utf8', input: 'held\n', windowsHide: true });
  const complete = cli('complete', 'held', 'approve', '--note', 'approved by me');
  assert.equal(complete.status, 1);
  assert.match(complete.stdout + complete.stderr, /needs the owner's confirmation on an interactive console/u);
  assert.equal(progress(s, 'held').steps.approve.status, 'waiting-owner', 'the hold stands');
  fs.writeFileSync(path.join(s.packetsDir, 'held', 'stop'), 'stopped on purpose');
  assert.throws(() => resumePacket(s.packetsDir, 'held'), InvalidTransition);
  const resume = cli('resume', 'held');
  assert.equal(resume.status, 1);
  assert.equal(fs.existsSync(path.join(s.packetsDir, 'held', 'stop')), true, 'the stop stands');
  assert.deepEqual(jobsOf(s), []);
});

// Review fix 2: a step that changes the repository (here a commit) is bound to the revision it produced; it runs exactly once, the
// steps before it are not reopened by its own commit, and if it is interrupted it is held for a person instead of being run again.
test('a step that commits runs once, its new revision is accepted, earlier steps stay done', { timeout: 90_000 }, async (t) => {
  const s = sandbox(t);
  const git = (...args) => execFileSync('git', ['-C', s.work, '-c', 'user.email=t@t', '-c', 'user.name=t', ...args], { encoding: 'utf8' });
  execFileSync('git', ['init', '-q', s.work]);
  fs.writeFileSync(path.join(s.work, '.gitignore'), 'step-*\ngate-runs.txt\n');
  git('add', '.gitignore'); git('commit', '-q', '-m', 'one');
  execFileSync('git', ['-C', s.work, 'config', 'user.email', 't@t']);
  execFileSync('git', ['-C', s.work, 'config', 'user.name', 't']);
  const runs = path.join(s.work, 'gate-runs.txt');
  addPacket(s.packetsDir, { schema: 1, id: 'commits', cwd: s.work, steps: [
    machine(s, 'gate', `require('fs').appendFileSync(${JSON.stringify(runs)},'x')`, { heartbeatMs: 200 }),
    { name: 'commit', needs: 'machine', mutates: true, heartbeatMs: 200, command: ['git', 'commit', '-q', '--allow-empty', '-m', 'made by the packet'] },
    machine(s, 'after', writeLater(path.join(s.work, 'after.txt'), 10), { heartbeatMs: 200 }),
  ] });
  await pass(s);
  assert(await waitFor(() => progress(s, 'commits')?.completedAt, 40_000), 'the packet completed');
  for (let i = 0; i < 2; i++) await pass(s);
  assert.equal(git('rev-list', '--count', 'HEAD').trim(), '2', 'exactly one commit');
  assert.equal(fs.readFileSync(runs, 'utf8'), 'x', 'the gate before the commit ran once');
  assert.deepEqual(jobsOf(s), ['commits.after.1', 'commits.commit.1', 'commits.gate.1']);
  assert.equal(progress(s, 'commits').steps.commit.evidence.revision, git('rev-parse', 'HEAD').trim());

  // Interrupted: a mutating step whose worker died is not started again by itself.
  addPacket(s.packetsDir, { schema: 1, id: 'merge-dies', cwd: s.work, steps: [
    { ...machine(s, 'merge', sleepForever, { heartbeatMs: 100 }), mutates: true, maxAttempts: 3 },
  ] });
  await pass(s, { only: 'merge-dies' });
  const record = await waitFor(() => { const j = readJson(path.join(s.jobsDir, 'merge-dies.merge.1', 'job.json')); return j?.childPid && j; });
  killTreeOf(record.supervisorPid);
  await waitFor(() => !pidAlive(record.supervisorPid));
  const r = await passWithStarts(s, { only: 'merge-dies' });
  await pass(s, { only: 'merge-dies' });
  assert.equal(progress(s, 'merge-dies').steps.merge.status, 'escalated');
  assert.match(r.rows[0].reason, /changes the repository and did not finish cleanly/u);
  assert.deepEqual(jobsOf(s).filter((id) => id.startsWith('merge-dies')), ['merge-dies.merge.1'], 'not run again');
  await assert.rejects(settleStep(s.packetsDir, 'merge-dies', 'merge', 'retry', 'looked'), /owner's confirmation/u);

  // A launch that fails is not retried either: whether it started anything is unknown.
  addPacket(s.packetsDir, { schema: 1, id: 'launch-fails', cwd: s.work, steps: [{ ...machine(s, 'push', '1'), mutates: true, maxAttempts: 3 }] });
  let launches = 0;
  const failing = { only: 'launch-fails', launch: () => { launches++; throw new Error('launcher unavailable'); } };
  await pass(s, failing);
  await pass(s, failing);
  assert.equal(launches, 1);
  assert.equal(progress(s, 'launch-fails').steps.push.status, 'escalated');
});

// Review fix 3: after sleep or hibernation the supervisor is alive but its last heartbeat looks old. The pass does not kill it on
// sight; it waits until the heartbeat has stayed unchanged for two of its intervals, and a heartbeat that moves clears the suspicion.
test('sleep/resume: a live job with an old heartbeat is not killed on the first look', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'sleepy', cwd: s.work, steps: [machine(s, 'gate', writeOnGo(path.join(s.dir, 'go'), path.join(s.dir, 'slept.txt')), { heartbeatMs: 1000 })] });
  await pass(s);
  const dir = path.join(s.jobsDir, 'sleepy.gate.1');
  const record = await waitFor(() => { const j = readJson(path.join(dir, 'job.json')); return j?.childPid && j; });
  // As if the clock jumped forward ten minutes while the PC slept.
  const r = await passWithStarts(s, { now: Date.now() + 10 * 60_000, staleMs: 60_000 });
  assert.deepEqual(r.actions.map((a) => a.result), ['heartbeat of sleepy.gate.1 is late; confirming before acting']);
  assert(pidAlive(record.supervisorPid), 'the supervisor was not killed');
  fs.writeFileSync(path.join(s.dir, 'go'), '1');
  const done = await doneOf(s, 'sleepy.gate.1');
  assert.equal(done?.status, 'passed', 'the job finished normally');
  await pass(s);
  assert.equal(progress(s, 'sleepy').steps.gate.status, 'done');
});

// Review fix 4: packet files cannot run arbitrary commands. Only node with a script inside the packet folder, git or gh by name;
// no shell, no inline code. A headless AI command runs only when configured and only if it passes the same rules.
test('commands are allow-listed: no shell, no inline code, no scripts outside the packet folder', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  const bad = [
    [['node', '-e', '1'], /no -e/u], [[node, '-e', '1'], /no -e/u], [['cmd', '/c', 'echo'], /only node, git, gh/u],
    [['powershell', '-c', 'x'], /only node, git, gh/u], [['bash', '-c', 'x'], /only node, git, gh/u],
    [['node', path.join(os.tmpdir(), 'x.mjs')], /relative to the packet folder/u], [['node', '../x.mjs'], /relative to the packet folder/u],
    [['node', 'x.txt'], /\.mjs, \.cjs or \.js/u], [['claude', '-p', 'x'], /only node, git, gh/u],
    [['node', 'D:evil.mjs'], /relative to the packet folder/u], [['node', '\\evil.mjs'], /relative to the packet folder/u],
    [['git', '-c', 'alias.x=!echo pwned', 'x'], /git "-c" is not allowed/u], [['git', 'config', 'alias.x', '!echo'], /git "config" is not allowed/u],
    [['git', 'x'], /git "x" is not allowed/u], [['git', 'status', '-c', 'core.fsmonitor=evil'], /option "-c"/u],
    [['git', 'fetch', '--upload-pack=evil', 'origin'], /option "--upload-pack=evil"/u], [['git', 'pull', 'ext::sh -c evil'], /option "ext::sh -c evil"/u],
    [['git', 'push', '--receive-pack', 'evil'], /option "--receive-pack"/u], [['git', 'commit', '--template=x'], /option "--template=x"/u],
    [['gh', 'alias', 'set', 'x', '--shell', 'evil'], /gh "alias set" is not allowed/u], [['gh', 'extension', 'install', 'x'], /not allowed/u],
    [['gh', 'api', '-X', 'DELETE', 'repos/x'], /not allowed/u],
  ];
  for (const ok of [['node', 'a.mjs'], ['node', 'sub/a.cjs'], ['git', 'commit', '-m', 'x'], ['gh', 'pr', 'checks', '1'], ['gh', 'pr', 'merge', '1', '--merge']]) {
    assert.equal(commandProblem(ok, s.work), null, JSON.stringify(ok));
  }
  for (const [i, [command, why]] of bad.entries()) {
    assert.match(commandProblem(command, s.work) ?? '', why, JSON.stringify(command));
    assert.throws(() => addPacket(s.packetsDir, { schema: 1, id: `bad-${i}`, cwd: s.work, steps: [{ name: 'x', needs: 'machine', command }] }), /invalid|must/u);
  }
  assert.throws(() => addPacket(s.packetsDir, { schema: 1, id: 'bad-poll', cwd: s.work, steps: [{ name: 'ci', needs: 'machine', poll: { command: ['cmd', '/c', 'x'] } }] }));
  assert.throws(() => addPacket(s.packetsDir, { schema: 1, id: 'bad-input', cwd: s.work, inputs: ['../secret'], steps: [machine(s, 'x', '1')] }));
  // A packet file edited after it was added is refused on the pass, and nothing runs.
  const marker = path.join(s.dir, 'ran.txt');
  addPacket(s.packetsDir, { schema: 1, id: 'edited', cwd: s.work, steps: [machine(s, 'x', '1')] });
  const file = path.join(s.packetsDir, 'edited', 'packet.json');
  const packet = readJson(file);
  packet.steps[0].command = [node, '-e', `require('fs').writeFileSync(${JSON.stringify(marker)},'1')`];
  fs.writeFileSync(file, JSON.stringify(packet));
  await pass(s);
  assert.deepEqual(jobsOf(s), []);
  // An AI command that is not claude or a node script in the packet folder is refused: the step waits for intelligence instead.
  addPacket(s.packetsDir, { schema: 1, id: 'ai', cwd: s.work, steps: [{ name: 'fix', needs: 'ai', prompt: 'Fix it.' }] });
  const r = await pass(s, { only: 'ai', ai: { command: ['cmd', '/c', `echo 1 > ${marker}`] } });
  assert.equal(r.rows[0].class, 'packet-waiting-ai');
  assert.deepEqual(jobsOf(s), []);
  await new Promise((resolve) => setTimeout(resolve, 500));
  assert.equal(fs.existsSync(marker), false, 'nothing ran');
});

// Review fix 5: a dry run executes nothing, not even the CI check.
test('dry run executes nothing', { timeout: 30_000 }, async (t) => {
  const s = sandbox(t);
  const marker = path.join(s.dir, 'polled.txt');
  fs.writeFileSync(path.join(s.work, 'check.cjs'), `require('fs').appendFileSync(${JSON.stringify(marker)},'x')`);
  addPacket(s.packetsDir, { schema: 1, id: 'dry', cwd: s.work, steps: [{ name: 'ci', needs: 'machine', poll: { command: ['node', 'check.cjs'], everyMinutes: 0 } }, machine(s, 'next', '1')] });
  const r = await pass(s, { act: false });
  assert(r.actions.some((a) => a.result === 'would check ci'), JSON.stringify(r.actions));
  assert.equal(fs.existsSync(marker), false, 'the poll did not run');
  assert.deepEqual(jobsOf(s), []);
});

// Review fix 6: an interrupted loose job is reported without its command line or working folder (they may carry arguments that
// should not travel into reports); the report names the job folder instead.
test('watchdog report: an interrupted job is reported without its command line', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  const empty = path.join(s.dir, 'empty');
  fs.mkdirSync(empty);
  const gone = spawnSync(node, ['-e', 'process.exit(0)']).pid;
  const dir = path.join(s.jobsDir, 'loose-1');
  fs.mkdirSync(dir, { recursive: true });
  const at = new Date(Date.now() - 5 * 60_000).toISOString();
  fs.writeFileSync(path.join(dir, 'job.json'), JSON.stringify({ schema: 1, id: 'loose-1', kind: 'job', command: ['tool', '--token', 'SECRET-ARG-123'],
    cwd: path.join(s.dir, 'private-folder'), createdAt: at, state: 'running', heartbeatMs: 10_000, supervisorPid: gone, supervisorStartedAt: at }));
  fs.writeFileSync(path.join(dir, 'heartbeat.json'), JSON.stringify({ at }));
  const r = await runWatchdog(buildPaths(['--state-dir', path.join(s.dir, 'state'), '--claude-home', empty, '--desktop-root', empty, '--temp-root', empty], {}), {
    lookupWindows: async () => ({ starts: new Map(), tasks: [] }), checkHub: async () => ({ status: 'ok', jobs: [], total: 0 }), resourceUsage: () => ({ maxRSS: 1 }),
  });
  const text = JSON.stringify(r);
  assert.match(text, /job:loose-1/u, 'the interrupted job is reported');
  assert.doesNotMatch(text, /SECRET-ARG-123/u);
  assert.doesNotMatch(text, /private-folder/u);
});

// Linux start times come from the boot clock (/proc/uptime and the stat starttime), not /proc/stat btime: on GitHub's hosted runners
// (VMs restored from snapshots) btime is off from the wall clock by more than the 15 s match window, so every process looked like a
// reused pid and a dead worker's command was never killed.
test('Linux process start time: from uptime, not btime, and matches this process', { timeout: 30_000 }, async () => {
  const stat = (state, ticks) => `123 (node (x) y) ${state} ${Array.from({ length: 18 }, () => '0').join(' ')} ${ticks} 0 0`;
  const now = Date.parse('2026-12-19T10:00:00Z');
  assert.equal(linuxStartMs(stat('S', 50_000), '1000.50 900.00', now), now - (1_000_500 - 500_000));
  assert.equal(linuxStartMs(stat('Z', 50_000), '1000.50 900.00', now), null);
  if (process.platform === 'linux') {
    const starts = await processStarts([process.pid]);
    const expected = Date.now() - process.uptime() * 1000;
    assert(Math.abs(starts.get(process.pid) - expected) < 5_000, `start ${starts.get(process.pid)} vs ${expected}`);
  }
});

// A pass or a completion event that finds the packet lock busy (another advance is launching a job) waits for it instead of
// skipping the packet. Skipping lost completion events and made a polling loop spin through its passes (test 12 on CI).
test('a busy packet lock is waited for, not skipped', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'busy', cwd: s.work, steps: [{ name: 'approve', needs: 'owner', prompt: 'Approve.' }] });
  const { withWatchdogLock } = await import('./lib/episodes.mjs');
  let release;
  const held = withWatchdogLock(path.join(s.packetsDir, 'busy', 'progress.json'), () => new Promise((resolve) => { release = resolve; }));
  await waitFor(() => release);
  setTimeout(() => release(true), 700);
  const started = Date.now();
  const r = await pass(s);
  await held;
  assert(Date.now() - started >= 600, 'the pass waited for the lock');
  assert.equal(r.rows[0]?.class, 'packet-waiting-owner', JSON.stringify(r));
});

test('a record another program holds open for a moment is written after a short wait, and a held one fails without a leftover', (t) => {
  const s = sandbox(t);
  const file = path.join(s.dir, 'record.json');
  const rename = fs.renameSync;
  let refused = 0;
  const mock = t.mock.method(fs, 'renameSync', (...args) => {
    if (refused < 25) { refused += 1; throw Object.assign(new Error('held'), { code: 'EPERM' }); }
    return rename(...args);
  });
  writeAtomic(file, { n: 1 });
  assert.equal(readJson(file).n, 1);
  mock.mock.mockImplementation(() => { throw Object.assign(new Error('held'), { code: 'EPERM' }); });
  assert.throws(() => writeAtomic(file, { n: 2 }), /held/u);
  assert.equal(readJson(file).n, 1);
  assert.deepEqual(fs.readdirSync(s.dir).filter((name) => name.endsWith('.tmp')), []);
});
