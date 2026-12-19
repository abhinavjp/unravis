// Controlled interruption tests for BL-1212 (durable jobs, work packets, dependency probes). Real processes, temp folders, stub
// commands: no Docker is stopped, no release runs, nothing is registered. Each test names what it proves and why it would fail
// without the feature.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync, spawn, spawnSync } from 'node:child_process';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { binding, jobStatus, pidAlive, processStarts, readJson, startJob } from './lib/jobs.mjs';
import { addPacket, advancePackets, classifyLimit, packetJobPids, settleStep } from './lib/packets.mjs';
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
    await waitFor(() => ids().every((id) => fs.existsSync(path.join(s.jobsDir, id, 'done.json')) &&
      !pidAlive(readJson(path.join(s.jobsDir, id, 'job.json'))?.supervisorPid)), 15_000);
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

function killTreeOf(pid) {
  if (process.platform === 'win32') execFileSync('taskkill', ['/PID', String(pid), '/T', '/F'], { stdio: 'ignore', windowsHide: true });
  else try { process.kill(-pid, 'SIGKILL'); } catch { process.kill(pid, 'SIGKILL'); }
}
function killOnly(pid) {
  if (process.platform === 'win32') execFileSync('taskkill', ['/PID', String(pid), '/F'], { stdio: 'ignore', windowsHide: true });
  else process.kill(pid, 'SIGKILL');
}

const writeLater = (file, ms) => `setTimeout(()=>require('fs').writeFileSync(${JSON.stringify(file)},'done'),${ms})`;
const sleepForever = 'setInterval(()=>{},1e6)';
const machine = (name, code, extra = {}) => ({ name, needs: 'machine', command: [node, '-e', code], ...extra });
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
  await runAndEndStarter(s, `require('child_process').spawnSync(${JSON.stringify(node)},[${JSON.stringify(jobCli)},'run','--state-dir',${JSON.stringify(state)},'--id','gate-1','--heartbeat-ms','200','--',${JSON.stringify(node)},'-e',${JSON.stringify(writeLater(out, 6000))}],{stdio:'ignore'})`,
    path.join(s.work, 'ready1'));
  assert.equal(fs.existsSync(out), false, 'the starter was ended before the job finished');
  const done = await doneOf(s, 'gate-1');
  assert.equal(done?.status, 'passed');
  assert.equal(fs.readFileSync(out, 'utf8'), 'done');

  // Control: the same command as a plain child of the starter (what the AI session's background shell did) dies with it.
  await runAndEndStarter(s, `require('child_process').spawn(${JSON.stringify(node)},['-e',${JSON.stringify(writeLater(control, 3000))}],{stdio:'ignore'})`,
    path.join(s.work, 'ready2'));
  await new Promise((resolve) => setTimeout(resolve, 4000));
  assert.equal(fs.existsSync(control), false, 'without the wrapper the work is lost');
});

// 2. A gate finishes while no AI session exists. Its supervisor treats completion as an event and advances the packet itself, so
//    the next step starts within seconds with no scheduled pass and no AI. Without that, the step stays done-but-unseen until someone looks.
test('job completes with no AI around: the next step starts by itself within seconds, then the packet completes', { timeout: 90_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'two-step', cwd: s.work, inputs: [], steps: [
    machine('gate', writeLater(path.join(s.work, 'gate.txt'), 800), { check: { exitCode: 0, files: ['gate.txt'] }, heartbeatMs: 200 }),
    machine('report', writeLater(path.join(s.work, 'report.txt'), 10), { heartbeatMs: 200 }),
  ] });
  let r = await pass(s);
  assert.deepEqual(r.actions.map((a) => a.result), ['started two-step.gate.1']);
  r = await pass(s);
  assert.deepEqual(r.actions.map((a) => a.result), ['running two-step.gate.1'], 'one step at a time: nothing else starts while it runs');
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

// 3. A worker becomes unresponsive: its supervisor dies, the command hangs on. The pass sees the stale heartbeat, kills the orphan
//    (pid and start time checked), retries once, and escalates with the reason after the second hang. Without the heartbeat the step
//    would show "running" forever.
test('worker unresponsive: stale heartbeat -> killed, retried once, then escalated', { timeout: 120_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'hangs', cwd: s.work, steps: [machine('gate', sleepForever, { maxAttempts: 2, heartbeatMs: 100 })] });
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
  assert.equal(alive.size, 0, 'both orphaned commands were killed');
  const again = await passWithStarts(s);
  assert.deepEqual(jobsOf(s), ['hangs.gate.1', 'hangs.gate.2'], 'escalated: no endless retries');
  assert.equal(again.rows[0].class, 'packet-escalated');
});

test('hung supervisor (pid still there, heartbeat stopped): seen through the heartbeat age alone', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'frozen', cwd: s.work, steps: [machine('gate', sleepForever, { maxAttempts: 1, heartbeatMs: 100 })] });
  await pass(s);
  const record = await waitFor(() => { const j = readJson(path.join(s.jobsDir, 'frozen.gate.1', 'job.json')); return j?.childPid && j; });
  killOnly(record.supervisorPid);
  const stillThere = () => true; // as if the pid were alive but frozen
  assert.equal(jobStatus(s.jobsDir, 'frozen.gate.1', Date.now(), { ...fast, alive: stillThere }).state, 'running');
  assert(await waitFor(() => jobStatus(s.jobsDir, 'frozen.gate.1', Date.now(), { ...fast, alive: stillThere }).state === 'stale', 10_000));
  const r = await passWithStarts(s, { alive: stillThere });
  assert.match(r.rows[0].reason, /worker stopped responding: heartbeat \d+ s old/u);
  assert.equal((await processStarts([record.childPid])).size, 0, 'its hung command was killed');
});

test('hung command past its time limit: the supervisor stops it and the step fails with the reason', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'slow', cwd: s.work, steps: [machine('gate', sleepForever, { maxAttempts: 1, timeoutMinutes: 0.03, heartbeatMs: 200 })] });
  await pass(s);
  const done = await doneOf(s, 'slow.gate.1');
  assert.equal(done.status, 'timeout');
  const r = await pass(s);
  assert.match(r.rows[0].reason, /timed out after 0.03 minute/u);
});

// 4. A dependency is down: the step waits (no attempt used, no job started); once the probe recovers it starts.
test('dependency down then back: the step waits without using attempts, then runs', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'needs-docker', cwd: s.work, steps: [machine('ci', writeLater(path.join(s.work, 'ci.txt'), 10), { requires: ['docker'] })] });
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

// 5. Usage limit: the AI command says so; the step waits for the reset (no retry loop), then runs once more and succeeds.
test('usage limit: classified as an external blocker, resumed after the reset, not hot-looped', { timeout: 90_000 }, async (t) => {
  const s = sandbox(t);
  const stub = path.join(s.dir, 'stub-ai.cjs');
  const counter = path.join(s.dir, 'calls');
  const reset = Math.floor(Date.now() / 1000) + 3600;
  fs.writeFileSync(stub, `const fs=require('fs');const n=Number(fs.existsSync(${JSON.stringify(counter)})?fs.readFileSync(${JSON.stringify(counter)},'utf8'):0)+1;fs.writeFileSync(${JSON.stringify(counter)},String(n));
if(n===1){console.log('Claude AI usage limit reached|${reset}');process.exit(1)}console.log('review done');`);
  addPacket(s.packetsDir, { schema: 1, id: 'review', cwd: s.work, steps: [{ name: 'design-review', needs: 'ai', prompt: 'Review the change.', heartbeatMs: 200 }] });
  const ai = { command: [node, stub] };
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
    machine('after', writeLater(path.join(s.work, 'after.txt'), 10)),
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
  addPacket(s.packetsDir, { schema: 1, id: 'finished-offline', cwd: s.work, steps: [machine('gate', 'process.exit(0)')] });
  const bound = binding({ cwd: s.work, inputs: [] });
  const offDir = path.join(s.jobsDir, 'finished-offline.gate.1');
  fs.mkdirSync(offDir, { recursive: true });
  fs.writeFileSync(path.join(offDir, 'job.json'), JSON.stringify({ schema: 1, id: 'finished-offline.gate.1', kind: 'packet:finished-offline:gate', command: [node], cwd: s.work, createdAt: new Date().toISOString(), state: 'running', ...bound }));
  fs.writeFileSync(path.join(offDir, 'done.json'), JSON.stringify({ schema: 1, id: 'finished-offline.gate.1', status: 'passed', exitCode: 0, finishedAt: new Date().toISOString(), ...bound }));
  fs.writeFileSync(path.join(s.packetsDir, 'finished-offline', 'progress.json'), JSON.stringify({ schema: 1, id: 'finished-offline', history: [],
    steps: { gate: { status: 'running', attempts: 1, runs: 1, externalWaits: 0, jobId: 'finished-offline.gate.1', nextAttemptAt: 0, reason: null, evidence: null } } }));
  // (b) a job whose processes vanished in the restart: records say running, heartbeat old, no done.json.
  addPacket(s.packetsDir, { schema: 1, id: 'died', cwd: s.work, steps: [machine('gate', writeLater(path.join(s.work, 'b.txt'), 10), { heartbeatMs: 200 })] });
  const old = new Date(Date.now() - 3600_000).toISOString();
  const deadDir = path.join(s.jobsDir, 'died.gate.1');
  fs.mkdirSync(deadDir, { recursive: true });
  fs.writeFileSync(path.join(deadDir, 'job.json'), JSON.stringify({ schema: 1, id: 'died.gate.1', kind: 'packet:died:gate', command: [node], cwd: s.work,
    createdAt: old, state: 'running', heartbeatMs: 200, supervisorPid: 4_000_001, supervisorStartedAt: old, childPid: 4_000_002, childStartedAt: old }));
  fs.writeFileSync(path.join(deadDir, 'heartbeat.json'), JSON.stringify({ at: old }));
  fs.writeFileSync(path.join(s.packetsDir, 'died', 'progress.json'), JSON.stringify({ schema: 1, id: 'died', history: [],
    steps: { gate: { status: 'running', attempts: 1, externalWaits: 0, jobId: 'died.gate.1', nextAttemptAt: 0, reason: null, evidence: null } } }));
  // (c) the pass died after recording the attempt and before launching it.
  addPacket(s.packetsDir, { schema: 1, id: 'lost-launch', cwd: s.work, steps: [machine('gate', writeLater(path.join(s.work, 'c.txt'), 10), { heartbeatMs: 200 })] });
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
test('stale evidence is refused and finished steps are reopened when inputs change', { timeout: 60_000 }, async (t) => {
  const s = sandbox(t);
  fs.writeFileSync(path.join(s.work, 'input.txt'), 'v1');
  addPacket(s.packetsDir, { schema: 1, id: 'bound', cwd: s.work, inputs: ['input.txt'], steps: [
    machine('gate', writeLater(path.join(s.work, 'g.txt'), 1500), { heartbeatMs: 200 }),
  ] });
  await pass(s);
  fs.writeFileSync(path.join(s.work, 'input.txt'), 'v2'); // changed while the gate ran
  assert(await waitFor(() => progress(s, 'bound').steps.gate.status === 'done', 30_000));
  const history = progress(s, 'bound').history.map((h) => h.text);
  assert(history.some((text) => /^refused the result of bound\.gate\.1/u.test(text)), history.join('\n'));
  assert.equal(progress(s, 'bound').steps.gate.evidence.jobId, 'bound.gate.2', 'only the run on the current inputs counts');
  fs.writeFileSync(path.join(s.work, 'input.txt'), 'v3');
  const r = await pass(s);
  assert.deepEqual(r.actions.map((a) => a.result), ['started bound.gate.3'], 'old evidence is not reused for new inputs');
});

test('a job id runs once: a second start is refused', async (t) => {
  const s = sandbox(t);
  const launched = [];
  const launch = async (argv) => { launched.push(argv); return 1; };
  await startJob({ jobsDir: s.jobsDir, id: 'once', command: [node, '-e', '1'], cwd: s.work, launch });
  await assert.rejects(startJob({ jobsDir: s.jobsDir, id: 'once', command: [node, '-e', '1'], cwd: s.work, launch }), /already exists/u);
  assert.equal(launched.length, 1);
});
