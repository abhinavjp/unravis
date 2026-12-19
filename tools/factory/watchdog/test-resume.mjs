// Durable development workers (20 Dec): a resumable AI step (needs: ai, resume: true) whose worker is killed is continued by the
// runner in the same Claude session (--resume <id>), with no manual step, no second writer and its evidence kept. Stub AI commands
// (node scripts) stand in for claude: no model call is made here. Each test names what it proves.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { test } from 'node:test';
import { pidAlive, processStarts, readJson, writeOnce } from './lib/jobs.mjs';
import {
  addPacket, advancePackets, aiOutcomeText, classifyLimit, settleStep, MAX_RESUMES, packetJobPids, stepSessionId, transcriptPath, validatePacket, workerState,
} from './lib/packets.mjs';

const fast = { delays: [0, 0, 0], staleMs: 1500, startGraceMs: 20_000 };

function sandbox(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'resume-'));
  const s = { dir, state: path.join(dir, 'state'), jobsDir: path.join(dir, 'state', 'jobs'), packetsDir: path.join(dir, 'state', 'packets'), work: path.join(dir, 'work') };
  fs.mkdirSync(s.work, { recursive: true });
  t.after(async () => {
    await new Promise((resolve) => setTimeout(resolve, 500));
    fs.rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 300 });
  });
  return s;
}
async function waitFor(check, ms = 20_000) {
  const end = Date.now() + ms;
  for (;;) {
    const value = await check();
    if (value) return value;
    if (Date.now() > end) return null;
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
}
function killTreeOf(pid) {
  if (process.platform === 'win32') execFileSync('taskkill', ['/PID', String(pid), '/T', '/F'], { stdio: 'ignore', windowsHide: true });
  else try { process.kill(-pid, 'SIGKILL'); } catch { process.kill(pid, 'SIGKILL'); }
  const until = Date.now() + 10_000;
  while (pidAlive(pid) && Date.now() < until) Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 20);
}
const progress = (s, id) => readJson(path.join(s.packetsDir, id, 'progress.json'));
const pass = async (s, extra = {}) => advancePackets({ packetsDir: s.packetsDir, jobsDir: s.jobsDir, now: Date.now(), act: true,
  starts: await processStarts(packetJobPids(s.packetsDir, s.jobsDir)), ...fast, ...extra });
// A launcher that starts nothing: the test writes the job's done.json itself (fast, deterministic interruption records).
const noLaunch = async () => 4242;

test('stable session id per packet step, transcript path as Claude Code stores it', () => {
  const a = stepSessionId('doc-fix', 'edit');
  assert.match(a, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/u);
  assert.equal(stepSessionId('doc-fix', 'edit'), a, 'same packet and step, same session: every runner names one conversation');
  assert.notEqual(stepSessionId('doc-fix', 'review'), a);
  const [cwd, folder] = process.platform === 'win32' ? ['D:\\Projects\\x y', 'D--Projects-x-y'] : ['/home/u/x y', '-home-u-x-y'];
  assert.equal(path.basename(path.dirname(transcriptPath(cwd, a, { CLAUDE_CONFIG_DIR: path.resolve('h') }))), folder);
  assert.equal(path.basename(transcriptPath(cwd, a, {})), `${a}.jsonl`);
});

test('validation: resume only on an ai step that is not mutates; lane is product or enablement', () => {
  const base = { schema: 1, id: 'p', cwd: path.resolve('/w'), steps: [] };
  assert.match(validatePacket({ ...base, steps: [{ name: 'm', needs: 'machine', command: ['git', 'status'], resume: true }] }).join(), /resume may only be true/u);
  assert.match(validatePacket({ ...base, steps: [{ name: 'a', needs: 'ai', prompt: 'x', resume: true, mutates: true }] }).join(), /resume may only be true/u);
  assert.deepEqual(validatePacket({ ...base, lane: 'enablement', steps: [{ name: 'a', needs: 'ai', prompt: 'x', resume: true }] }), []);
  assert.match(validatePacket({ ...base, lane: 'other', steps: [{ name: 'a', needs: 'ai', prompt: 'x' }] }).join(), /lane must be/u);
});

test('killed worker: the runner resumes the same session with no manual step, no attempt used, evidence of both runs kept', { timeout: 90_000 }, async (t) => {
  const s = sandbox(t);
  const calls = path.join(s.dir, 'calls.jsonl');
  // The stub "AI": records its arguments; a first run (--session-id) works forever (killed by the test), a resumed run finishes.
  fs.writeFileSync(path.join(s.work, 'stub-ai.cjs'), `const fs=require('fs');fs.appendFileSync(${JSON.stringify(calls)},JSON.stringify(process.argv.slice(2))+'\\n');
if(process.argv.includes('--session-id')){setInterval(()=>{},1e6)}else{fs.writeFileSync('fixed.md','fixed');}`);
  addPacket(s.packetsDir, { schema: 1, id: 'doc-fix', lane: 'enablement', cwd: s.work, steps: [
    { name: 'edit', needs: 'ai', resume: true, prompt: 'Fix the typo.', heartbeatMs: 200, check: { files: ['fixed.md'] } }] });
  const ai = { command: ['node', 'stub-ai.cjs'] };
  const transcriptExists = () => fs.existsSync(calls); // the first run "wrote" its transcript
  let r = await pass(s, { ai, transcriptExists });
  assert.deepEqual(r.actions.map((a) => a.result), ['started doc-fix.edit.1']);
  const session = progress(s, 'doc-fix').steps.edit.sessionId;
  assert.equal(session, stepSessionId('doc-fix', 'edit'), 'the claim names its session before the launch');
  const job = await waitFor(() => { const j = readJson(path.join(s.jobsDir, 'doc-fix.edit.1', 'job.json')); return j?.state === 'running' && fs.existsSync(calls) && j; });
  assert(job, 'worker running');
  killTreeOf(job.supervisorPid); // the controlled interruption: supervisor and worker die, no done.json is written
  r = await pass(s, { ai, transcriptExists });
  assert.match(r.actions[0].result, /^stopped doc-fix\.edit\.1: worker stopped responding/u);
  assert.equal(r.actions[1].result, 'started doc-fix.edit.2', 'resumed in the same pass, no person involved');
  await waitFor(() => fs.readFileSync(calls, 'utf8').trim().split('\n').length === 2);
  const [first, second] = fs.readFileSync(calls, 'utf8').trim().split('\n').map((line) => JSON.parse(line));
  assert.deepEqual(first.slice(0, 2), ['--session-id', session]);
  assert.deepEqual(second.slice(0, 2), ['--resume', session], 'continued the same conversation, not a fresh one');
  assert.match(second[2], /You were interrupted/u);
  await waitFor(() => readJson(path.join(s.jobsDir, 'doc-fix.edit.2', 'done.json')));
  await pass(s, { ai, transcriptExists });
  const step = progress(s, 'doc-fix').steps.edit;
  assert.equal(step.status, 'done');
  assert.equal(step.attempts, 1, 'the interruption did not use the one AI attempt');
  assert.equal(step.resumes, 1);
  assert.deepEqual(step.recoveries.map((entry) => [entry.jobId, entry.resumedBy]), [['doc-fix.edit.1', 'doc-fix.edit.2']]);
  assert.equal(readJson(path.join(s.jobsDir, 'doc-fix.edit.1', 'done.json')).status, 'killed', 'evidence of the killed run kept');
  assert.equal(readJson(path.join(s.jobsDir, 'doc-fix.edit.2', 'done.json')).status, 'passed');
  assert.equal(fs.readdirSync(s.jobsDir).length, 2, 'exactly two runs: no duplicate');
  const workers = workerState(s.state, Date.now(), ai);
  assert.equal(workers.counts.recovered, 1);
  assert.equal(workers.workers[0].complete, true);
  assert.equal(workers.workers[0].recoveries[0].resumedBy, 'doc-fix.edit.2');
});

test('resumes are bounded: after MAX_RESUMES interruptions the step escalates instead of looping', { timeout: 30_000 }, async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'loop', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const ai = { command: ['claude', '-p'] };
  for (let i = 1; i <= MAX_RESUMES + 1; i++) {
    const r = await pass(s, { ai, launch: noLaunch, transcriptExists: () => i > 1 });
    assert.equal(r.actions.at(-1).result, `started loop.edit.${i}`);
    const record = readJson(path.join(s.jobsDir, `loop.edit.${i}`, 'job.json'));
    assert.equal(record.command.includes(i > 1 ? '--resume' : '--session-id'), true);
    writeOnce(path.join(s.jobsDir, `loop.edit.${i}`, 'done.json'), { schema: 1, id: `loop.edit.${i}`, status: 'killed', exitCode: null, error: 'killed by test' });
  }
  const r = await pass(s, { ai, launch: noLaunch });
  assert.equal(r.rows[0].class, 'packet-escalated');
  assert.match(r.rows[0].reason, new RegExp(`interrupted ${MAX_RESUMES + 1} times`, 'u'));
  assert.equal(fs.readdirSync(s.jobsDir).length, MAX_RESUMES + 1);
});

test('one AI worker slot: the product packet claims it before an engineering-enablement packet', async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'a-factory', lane: 'enablement', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  addPacket(s.packetsDir, { schema: 1, id: 'z-unravis', lane: 'product', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const ai = { command: ['claude', '-p'], maxConcurrent: 1 };
  let r = await pass(s, { ai, launch: noLaunch, transcriptExists: () => false });
  assert.deepEqual(r.actions.map((a) => `${a.packet} ${a.result}`), ['z-unravis started z-unravis.edit.1', 'a-factory waiting for an AI worker slot (1 of 1 in use)']);
  // The next pass still sees the slot taken (counted from progress, not from memory of the last pass).
  r = await pass(s, { ai, launch: noLaunch, transcriptExists: () => false });
  assert.equal(r.actions.find((a) => a.packet === 'a-factory').result, 'waiting for an AI worker slot (1 of 1 in use)');
  const state = workerState(s.state, Date.now(), ai);
  assert.deepEqual(state.aiSlots, { max: 1, used: 1, headless: true });
  assert.deepEqual(state.workers.map((w) => [w.packet, w.lane, w.actor, w.status]),
    [['a-factory', 'enablement', 'ai-worker', 'pending'], ['z-unravis', 'product', 'ai-worker', 'running']]);
});

test('stream-json rate-limit status on a normal run is not a usage limit; a real limit in the result line still is', () => {
  const now = Date.parse('2026-12-20T00:00:00Z');
  const normal = [
    '{"type":"rate_limit_event","rate_limit_info":{"status":"allowed","resetsAt":1797733200,"rateLimitType":"five_hour"}}',
    '{"type":"result","subtype":"error_during_execution","is_error":true,"result":"Edit failed"}',
  ].join('\n');
  assert.equal(classifyLimit(normal, now)?.kind, 'usage-limit', 'read whole, this ordinary failure looks like a usage limit (the filter is needed)');
  assert.equal(classifyLimit(aiOutcomeText(normal), now), null);
  const limited = '{"type":"result","is_error":true,"result":"Claude AI usage limit reached|1797733200"}';
  assert.deepEqual(classifyLimit(aiOutcomeText(limited), now), { kind: 'usage-limit', resetAt: 1797733200000 });
  assert.match(aiOutcomeText('plain text: 401 Unauthorized'), /401/u);
});

test('the AI slot holds across two passes running at the same moment on different packets', async (t) => {
  const s = sandbox(t);
  for (const id of ['p-one', 'p-two']) addPacket(s.packetsDir, { schema: 1, id, cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const ai = { command: ['claude', '-p'], maxConcurrent: 1 };
  const slow = async () => { await new Promise((resolve) => setTimeout(resolve, 200)); return 4242; };
  // Two passes started together, each limited to one packet (as a pulse and a completion event would be).
  const [a, b] = await Promise.all(['p-one', 'p-two'].map((only) => pass(s, { ai, only, launch: slow, transcriptExists: () => false })));
  const started = [...a.actions, ...b.actions].filter((x) => x.result.startsWith('started'));
  assert.equal(started.length, 1, `exactly one worker started: ${JSON.stringify([...a.actions, ...b.actions])}`);
});

test('a re-armed step gets its resumes back', async (t) => {
  const s = sandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'rearm', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const ai = { command: ['claude', '-p'] };
  for (let i = 1; i <= MAX_RESUMES + 1; i++) {
    await pass(s, { ai, launch: noLaunch, transcriptExists: () => i > 1 });
    writeOnce(path.join(s.jobsDir, `rearm.edit.${i}`, 'done.json'), { schema: 1, id: `rearm.edit.${i}`, status: 'killed', exitCode: null, error: 'killed' });
  }
  await pass(s, { ai, launch: noLaunch });
  assert.equal(progress(s, 'rearm').steps.edit.status, 'escalated');
  await settleStep(s.packetsDir, 'rearm', 'edit', 'retry', 'checked the worker log');
  assert.equal(progress(s, 'rearm').steps.edit.resumes, 0);
  const r = await pass(s, { ai, launch: noLaunch, transcriptExists: () => true });
  assert.equal(r.actions.at(-1).result, `started rearm.edit.${MAX_RESUMES + 2}`);
  assert(readJson(path.join(s.jobsDir, `rearm.edit.${MAX_RESUMES + 2}`, 'job.json')).command.includes('--resume'), 'still the same session');
});
