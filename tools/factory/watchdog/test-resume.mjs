// Durable development workers (20 Dec): a resumable AI step (needs: ai, resume: true) whose worker is killed is continued by the
// runner in the same Claude session (--resume <id>), with no manual step, no second writer and its evidence kept. Stub AI commands
// (node scripts) stand in for claude: no model call is made here. Each test names what it proves.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { test } from 'node:test';
import { killTree, pidAlive, processStarts, readJson, writeOnce } from './lib/jobs.mjs';
import {
  addPacket, advancePackets, aiCommandProblem, aiOutcomeText, AI_DENIED_TOOLS, classifyLimit, settleStep, MAX_RESUMES, packetJobPids, stepSessionId, transcriptPath, validatePacket, workerCwdProblem, workerState,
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
const SAFE_AI = ['claude', '-p', '--permission-mode', 'acceptEdits', '--allowedTools', 'Read', 'Edit', 'Bash(git status:*)'];
function repoSandbox(t) {
  const s = sandbox(t);
  execFileSync('git', ['init', '-q', s.work], { windowsHide: true });
  s.ai = (extra = {}) => ({ command: SAFE_AI, allowedRoots: [s.dir], ...extra });
  return s;
}
const jobCommand = (s, id) => readJson(path.join(s.jobsDir, id, 'job.json')).command;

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
  const s = repoSandbox(t);
  const calls = path.join(s.dir, 'calls.jsonl');
  // The stub "AI": records its arguments; a first run (--session-id) works forever (killed by the test), a resumed run finishes.
  fs.writeFileSync(path.join(s.work, 'stub-ai.cjs'), `const fs=require('fs');fs.appendFileSync(${JSON.stringify(calls)},JSON.stringify(process.argv.slice(2))+'\\n');
if(process.argv.includes('--session-id')){setInterval(()=>{},1e6)}else{fs.writeFileSync('fixed.md','fixed');}`);
  addPacket(s.packetsDir, { schema: 1, id: 'doc-fix', lane: 'enablement', cwd: s.work, steps: [
    { name: 'edit', needs: 'ai', resume: true, prompt: 'Fix the typo.', heartbeatMs: 200, check: { files: ['fixed.md'] } }] });
  // Killed by hand here, which looks like a crash: resumed because the owner opted in (resumeOnInterruption).
  const ai = s.ai({ command: ['node', 'stub-ai.cjs'], resumeOnInterruption: true });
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
  const s = repoSandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'loop', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const ai = s.ai({ resumeOnInterruption: true });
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
  const s = repoSandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'a-factory', lane: 'enablement', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  addPacket(s.packetsDir, { schema: 1, id: 'z-unravis', lane: 'product', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const ai = s.ai({ maxConcurrent: 1 });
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

test('BL-1269: a release packet is advanced before product work, and product work before factory work', async (t) => {
  const s = repoSandbox(t);
  const step = [{ name: 'edit', needs: 'ai', prompt: 'x' }];
  addPacket(s.packetsDir, { schema: 1, id: 'a-factory', lane: 'enablement', cwd: s.work, steps: step });
  addPacket(s.packetsDir, { schema: 1, id: 'b-product', lane: 'product', cwd: s.work, steps: step });
  addPacket(s.packetsDir, { schema: 1, id: 'z-release', cwd: s.work, rcCadence: { version: '0.1.0-rc.1' }, steps: step });
  const r = await pass(s, { ai: s.ai({ maxConcurrent: 1 }), launch: noLaunch, transcriptExists: () => false });
  assert.deepEqual(r.actions.map((a) => a.packet), ['z-release', 'b-product', 'a-factory']);
  assert.equal(r.actions[0].result, 'started z-release.edit.1');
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
  const s = repoSandbox(t);
  for (const id of ['p-one', 'p-two']) addPacket(s.packetsDir, { schema: 1, id, cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const ai = s.ai({ maxConcurrent: 1 });
  const slow = async () => { await new Promise((resolve) => setTimeout(resolve, 200)); return 4242; };
  // Two passes started together, each limited to one packet (as a pulse and a completion event would be).
  const [a, b] = await Promise.all(['p-one', 'p-two'].map((only) => pass(s, { ai, only, launch: slow, transcriptExists: () => false })));
  const started = [...a.actions, ...b.actions].filter((x) => x.result.startsWith('started'));
  assert.equal(started.length, 1, `exactly one worker started: ${JSON.stringify([...a.actions, ...b.actions])}`);
});

test('a re-armed step gets its resumes back', async (t) => {
  const s = repoSandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'rearm', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const ai = s.ai({ resumeOnInterruption: true });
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

// ---- Review hardening (20 Dec): the AI worker's command, folder, stops and prompt. Each test fails without its fix. ----

test('finding 1: the AI command takes only allow-listed claude flags, an explicit permission mode and allowed tools', async (t) => {
  assert.equal(aiCommandProblem(SAFE_AI, '/w'), null);
  assert.equal(aiCommandProblem(['claude', '--print', '--permission-mode=plan', '--allowed-tools', 'Read Grep Glob', '--model', 'haiku', '--output-format', 'stream-json', '--verbose'], '/w'), null);
  for (const [command, why] of [
    [['claude', '-p'], /permission-mode/u],
    [['claude', '-p', '--permission-mode', 'acceptEdits'], /allowedTools/u],
    [['claude', '--permission-mode', 'acceptEdits', '--allowedTools', 'Read'], /-p/u],
    [[...SAFE_AI, '--dangerously-skip-permissions'], /not allowed/u],
    [[...SAFE_AI, '--allow-dangerously-skip-permissions'], /not allowed/u],
    [['claude', '-p', '--permission-mode', 'bypassPermissions', '--allowedTools', 'Read'], /permission mode/u],
    [['claude', '-p', '--permission-mode', 'auto', '--allowedTools', 'Read'], /permission mode/u],
    [['claude', '-p', '--permission-mode=bypassPermissions', '--allowedTools', 'Read'], /permission mode/u],
    [['claude', '-p', '--permission-mode', 'acceptEdits', '--allowedTools', 'Bash'], /tool/u],
    [['claude', '-p', '--permission-mode', 'acceptEdits', '--allowedTools', 'Bash(git push:*)'], /tool/u],
    [['claude', '-p', '--permission-mode', 'acceptEdits', '--allowedTools', 'Bash(git:*)'], /tool/u],
    [['claude', '-p', '--permission-mode', 'acceptEdits', '--allowedTools', 'Bash(gh pr merge:*)'], /tool/u],
    [['claude', '-p', '--permission-mode', 'acceptEdits', '--allowedTools', 'mcp__github__merge'], /tool/u],
    [[...SAFE_AI, '--add-dir', 'C:/'], /not allowed/u],
    [[...SAFE_AI, '--settings', 'x.json'], /not allowed/u],
    [[...SAFE_AI, '--mcp-config', 'x.json'], /not allowed/u],
    [[...SAFE_AI, '--resume', 'x'], /not allowed/u],
    [[...SAFE_AI, 'free prompt text'], /tool|not allowed/u],
    [['claude', '-p', '--permission-mode', 'acceptEdits', '--permission-mode', 'plan', '--allowedTools', 'Read'], /twice/u],
    [['powershell', '-c', 'x'], /only node/u],
  ]) assert.match(aiCommandProblem(command, '/w') ?? 'accepted', why, JSON.stringify(command));
  // End to end: a dangerous configuration starts nothing; the step waits for a person.
  const s = repoSandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'danger', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const r = await pass(s, { ai: s.ai({ command: ['claude', '-p', '--dangerously-skip-permissions'] }), launch: noLaunch, transcriptExists: () => false });
  assert.equal(r.rows[0]?.class, 'packet-waiting-ai', JSON.stringify(r));
  assert.equal(fs.existsSync(s.jobsDir) ? fs.readdirSync(s.jobsDir).length : 0, 0, 'no worker started');
});

test('finding 1: the launched worker always gets the runner\'s deny list (push, merge, tag, release, gh) and a minimal environment', async (t) => {
  const s = repoSandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'deny', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  await pass(s, { ai: s.ai(), launch: noLaunch, transcriptExists: () => false });
  const command = jobCommand(s, 'deny.edit.1');
  const deny = command.slice(command.indexOf('--disallowedTools') + 1);
  for (const rule of ['Bash(git push:*)', 'Bash(git merge:*)', 'Bash(git tag:*)', 'Bash(gh:*)']) assert(deny.includes(rule), `${rule} denied: ${JSON.stringify(command)}`);
  assert(command.includes('--strict-mcp-config'), 'no MCP servers from settings');
  assert.equal(command[command.indexOf('--setting-sources') + 1], 'user', 'the repository\'s project settings (allow Bash) are not loaded');
  assert(deny.includes('Bash(git -C:*)'));
  const record = readJson(path.join(s.jobsDir, 'deny.edit.1', 'job.json'));
  assert.equal(record.inheritEnv, false);
  assert.deepEqual([record.env.GIT_CONFIG_COUNT, record.env.GIT_CONFIG_KEY_0, record.env.GIT_CONFIG_VALUE_0], ['1', 'credential.helper', ''], 'no git credential helper');
  assert.equal(JSON.stringify(record).includes('GH_TOKEN'), false);
});

test('finding 1: an AI worker process sees only the allow-listed environment (no GH_TOKEN, no GITHUB_TOKEN)', { timeout: 60_000 }, async (t) => {
  const s = repoSandbox(t);
  const seen = path.join(s.dir, 'env.json');
  fs.writeFileSync(path.join(s.work, 'stub-ai.cjs'), `require('fs').writeFileSync(${JSON.stringify(seen)},JSON.stringify(Object.keys(process.env)))`);
  addPacket(s.packetsDir, { schema: 1, id: 'envp', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', prompt: 'x', heartbeatMs: 200 }] });
  // The supervisor is started with a plain spawn carrying secrets (a WMI launch would not inherit the test's environment at all).
  const { spawn } = await import('node:child_process');
  const launch = async (argv, cwd) => {
    const child = spawn(argv[0], argv.slice(1), { cwd, stdio: 'ignore', windowsHide: true, env: { ...process.env, GH_TOKEN: 'secret-gh', GITHUB_TOKEN: 'secret-github' } });
    return child.pid;
  };
  await pass(s, { ai: s.ai({ command: ['node', 'stub-ai.cjs'] }), launch });
  const keys = await waitFor(() => fs.existsSync(seen) && JSON.parse(fs.readFileSync(seen, 'utf8')));
  assert(keys, 'worker ran');
  const upper = keys.map((k) => k.toUpperCase());
  assert(!upper.includes('GH_TOKEN') && !upper.includes('GITHUB_TOKEN'), `no tokens: ${keys.join(',')}`);
  assert(upper.includes('PATH'));
});

test('finding 2: the worker folder must be a repository worktree under an allowed root', async (t) => {
  const s = repoSandbox(t);
  const outside = fs.mkdtempSync(path.join(os.tmpdir(), 'outside-'));
  t.after(() => fs.rmSync(outside, { recursive: true, force: true }));
  execFileSync('git', ['init', '-q', outside], { windowsHide: true });
  const sub = path.join(s.work, 'sub');
  fs.mkdirSync(sub);
  const plain = path.join(s.dir, 'plain');
  fs.mkdirSync(plain);
  const cases = [['no-roots', s.work, { allowedRoots: undefined }], ['outside', outside, {}], ['subdir', sub, {}], ['not-repo', plain, {}]];
  for (const [id, cwd, extra] of cases) {
    addPacket(s.packetsDir, { schema: 1, id, cwd, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
    const r = await pass(s, { only: id, ai: s.ai(extra), launch: noLaunch, transcriptExists: () => false });
    assert.equal(r.rows[0]?.class, 'packet-waiting-ai', `${id}: ${JSON.stringify(r)}`);
    assert.match(progress(s, id).history.map((h) => h.text).join('\n'), /headless AI command refused/u, id);
  }
  assert.equal(fs.existsSync(s.jobsDir) ? fs.readdirSync(s.jobsDir).length : 0, 0, 'nothing started outside a worktree under a root');
  assert.equal(workerCwdProblem(s.work, [s.dir]), null);
  addPacket(s.packetsDir, { schema: 1, id: 'good', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const r = await pass(s, { only: 'good', ai: s.ai(), launch: noLaunch, transcriptExists: () => false });
  assert.equal(r.actions.at(-1).result, 'started good.edit.1');
});

// A job record as a dead worker leaves it: running, a heartbeat, a supervisor that is gone.
function deadJob(s, id, startedAt) {
  const file = path.join(s.jobsDir, id, 'job.json');
  const record = readJson(file);
  fs.writeFileSync(file, JSON.stringify({ ...record, state: 'running', supervisorPid: 999_999, supervisorStartedAt: startedAt, childPid: 999_998, childStartedAt: startedAt }));
  fs.writeFileSync(path.join(s.jobsDir, id, 'heartbeat.json'), JSON.stringify({ at: startedAt, pid: 999_999 }));
}

test('finding 3: a worker that vanished without a detectable cause is not resumed unless the owner configured it', async (t) => {
  const s = repoSandbox(t);
  const ai = (extra = {}) => s.ai({ maxConcurrent: 5, ...extra });
  addPacket(s.packetsDir, { schema: 1, id: 'gone', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const startedAt = new Date().toISOString();
  await pass(s, { ai: ai(), launch: noLaunch, transcriptExists: () => false });
  deadJob(s, 'gone.edit.1', startedAt);
  // Killed by hand in Task Manager or crashed: the machine did not restart, the supervisor is simply gone.
  let r = await pass(s, { ai: ai(), launch: noLaunch, alive: () => false, bootAt: Date.parse(startedAt) - 3_600_000, transcriptExists: () => true });
  assert.equal(progress(s, 'gone').steps.edit.status, 'escalated', JSON.stringify(r));
  assert.match(progress(s, 'gone').steps.edit.reason, /not resumed by itself/u);
  assert.equal(fs.readdirSync(s.jobsDir).length, 1, 'no second run');
  // The same stop after a restart of the PC (boot later than the worker's start) is a crash, not a person: resumed.
  addPacket(s.packetsDir, { schema: 1, id: 'reboot', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  await pass(s, { only: 'reboot', ai: ai(), launch: noLaunch, transcriptExists: () => false });
  deadJob(s, 'reboot.edit.1', startedAt);
  r = await pass(s, { only: 'reboot', ai: ai(), launch: noLaunch, alive: () => false, bootAt: Date.parse(startedAt) + 1000, transcriptExists: () => true });
  assert.equal(r.actions.at(-1).result, 'started reboot.edit.2', JSON.stringify(r));
  assert.equal(readJson(path.join(s.jobsDir, 'reboot.edit.1', 'done.json')).rebooted, true, 'the cause is kept with the evidence');
  // With ai.resumeOnInterruption the owner opted in: an unexplained stop is resumed.
  addPacket(s.packetsDir, { schema: 1, id: 'optin', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  await pass(s, { only: 'optin', ai: ai({ resumeOnInterruption: true }), launch: noLaunch, transcriptExists: () => false });
  deadJob(s, 'optin.edit.1', startedAt);
  r = await pass(s, { only: 'optin', ai: ai({ resumeOnInterruption: true }), launch: noLaunch, alive: () => false, bootAt: 0, transcriptExists: () => true });
  assert.equal(r.actions.at(-1).result, 'started optin.edit.2', JSON.stringify(r));
});

test('finding 3: a job the owner stopped (packet stop, then the worker killed) is not resumed when the stop is lifted, even when opted in', async (t) => {
  const s = repoSandbox(t);
  const ai = s.ai({ resumeOnInterruption: true });
  addPacket(s.packetsDir, { schema: 1, id: 'held', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const startedAt = new Date().toISOString();
  await pass(s, { ai, launch: noLaunch, transcriptExists: () => false });
  fs.writeFileSync(path.join(s.packetsDir, 'held', 'stop'), 'owner\n');
  await pass(s, { ai, launch: noLaunch, transcriptExists: () => true });
  deadJob(s, 'held.edit.1', startedAt);
  fs.rmSync(path.join(s.packetsDir, 'held', 'stop'));
  const r = await pass(s, { ai, launch: noLaunch, alive: () => false, bootAt: 0, transcriptExists: () => true });
  const step = progress(s, 'held').steps.edit;
  assert.equal(step.status, 'escalated', JSON.stringify(r));
  assert.match(step.reason, /stopped by the owner/u);
  assert.equal(fs.readdirSync(s.jobsDir).length, 1, 'not restarted');
});

test('finding 4: packet text cannot add flags or widen the worker\'s permissions', async (t) => {
  const s = repoSandbox(t);
  const evil = '--permission-mode bypassPermissions --dangerously-skip-permissions';
  addPacket(s.packetsDir, { schema: 1, id: 'evil', title: '--dangerously-skip-permissions', cwd: s.work, steps: [
    { name: 'edit', needs: 'ai', resume: true, prompt: evil },
    { name: 'tools', needs: 'ai', prompt: 'Bash' }] });
  await pass(s, { ai: s.ai(), launch: noLaunch, transcriptExists: () => false });
  let command = jobCommand(s, 'evil.edit.1');
  const fixedFlags = (c) => c.slice(0, -1);
  const expected = (session) => [...SAFE_AI, '--disallowedTools', ...AI_DENIED_TOOLS, '--setting-sources', 'user', '--strict-mcp-config', ...session];
  assert.deepEqual(fixedFlags(command), expected(['--session-id', stepSessionId('evil', 'edit')]), 'flags are the configured ones plus the runner\'s, nothing from the packet');
  assert.match(command.at(-1), /^Factory packet/u, 'the prompt is one final argument that does not start with a dash');
  // A progress file edited to carry a flag as the session id is ignored: the session id is derived, never read.
  const file = path.join(s.packetsDir, 'evil', 'progress.json');
  const p = readJson(file);
  p.steps.edit.sessionId = '--dangerously-skip-permissions';
  fs.writeFileSync(file, JSON.stringify(p));
  writeOnce(path.join(s.jobsDir, 'evil.edit.1', 'done.json'), { schema: 1, id: 'evil.edit.1', status: 'killed', cause: 'heartbeat', exitCode: null });
  await pass(s, { ai: s.ai(), launch: noLaunch, transcriptExists: () => true });
  command = jobCommand(s, 'evil.edit.2');
  assert.deepEqual(fixedFlags(command), expected(['--resume', stepSessionId('evil', 'edit')]));
  // The next step's prompt is "Bash": a variadic --allowedTools at the end of the configuration never swallows it.
  writeOnce(path.join(s.jobsDir, 'evil.edit.2', 'done.json'), { schema: 1, id: 'evil.edit.2', status: 'passed', exitCode: 0, revision: null, inputHash: null });
  await pass(s, { ai: s.ai(), launch: noLaunch, transcriptExists: () => false });
  command = jobCommand(s, 'evil.tools.1');
  assert.deepEqual(fixedFlags(command), expected([]));
  assert.equal(command.includes('--dangerously-skip-permissions'), false);
});

test('finding 3: a retried (not resumable) AI step killed by hand is not run again by itself either', async (t) => {
  const s = repoSandbox(t);
  addPacket(s.packetsDir, { schema: 1, id: 'retry2', cwd: s.work, steps: [{ name: 'review', needs: 'ai', prompt: 'x', maxAttempts: 2 }] });
  const startedAt = new Date().toISOString();
  await pass(s, { ai: s.ai(), launch: noLaunch });
  deadJob(s, 'retry2.review.1', startedAt);
  const r = await pass(s, { ai: s.ai(), launch: noLaunch, alive: () => false, bootAt: Date.parse(startedAt) - 3_600_000 });
  assert.equal(progress(s, 'retry2').steps.review.status, 'escalated', JSON.stringify(r));
  assert.equal(fs.readdirSync(s.jobsDir).length, 1, 'no second run');
});

test('finding 3: packet.mjs stop marks the running step at once; a worker the owner then kills (supervisor survives) is not retried', async (t) => {
  const s = repoSandbox(t);
  const { main } = await import('./packet.mjs');
  addPacket(s.packetsDir, { schema: 1, id: 'killed', cwd: s.work, steps: [{ name: 'review', needs: 'ai', prompt: 'x', maxAttempts: 3 }] });
  await pass(s, { ai: s.ai(), launch: noLaunch });
  assert.equal(await main(['stop', 'killed', '--state-dir', s.state, '--note', 'owner'], { print: () => {} }), 0);
  assert.equal(progress(s, 'killed').steps.review.ownerStopJob, 'killed.review.1', 'marked by the stop itself, before any pass');
  // Task Manager ends claude.exe; the supervisor lives on and records an ordinary failure. The stop is lifted before the next pass.
  writeOnce(path.join(s.jobsDir, 'killed.review.1', 'done.json'), { schema: 1, id: 'killed.review.1', status: 'failed', exitCode: 1, revision: null, inputHash: null });
  fs.rmSync(path.join(s.packetsDir, 'killed', 'stop'));
  const r = await pass(s, { ai: s.ai({ resumeOnInterruption: true }), launch: noLaunch });
  const step = progress(s, 'killed').steps.review;
  assert.equal(step.status, 'escalated', JSON.stringify(r));
  assert.match(step.reason, /stopped by the owner/u);
  assert.equal(fs.readdirSync(s.jobsDir).length, 1, 'not retried');
});

// CI race (Linux runner, PR 1217): the worker died from the test's group kill after the pass looked its pid up but was reaped
// before the pass's own kill, so the kill failed with ESRCH, "could not be stopped" escalated, and the resume never started.
test('race: a worker that exits between the process lookup and the kill counts as stopped, and the step is resumed', async (t) => {
  const s = repoSandbox(t);
  const { spawn } = await import('node:child_process');
  const child = spawn(process.execPath, ['-e', ''], { stdio: 'ignore', windowsHide: true });
  const startedAt = new Date().toISOString();
  await new Promise((resolve) => child.on('exit', resolve));
  await waitFor(() => !pidAlive(child.pid));
  assert.equal(killTree(child.pid), true, 'a process that is already gone is stopped');
  addPacket(s.packetsDir, { schema: 1, id: 'race', cwd: s.work, steps: [{ name: 'edit', needs: 'ai', resume: true, prompt: 'x' }] });
  const ai = s.ai({ resumeOnInterruption: true });
  await pass(s, { ai, launch: noLaunch, transcriptExists: () => false });
  const file = path.join(s.jobsDir, 'race.edit.1', 'job.json');
  fs.writeFileSync(file, JSON.stringify({ ...readJson(file), state: 'running', supervisorPid: 999_999, supervisorStartedAt: startedAt, childPid: child.pid, childStartedAt: startedAt }));
  fs.writeFileSync(path.join(s.jobsDir, 'race.edit.1', 'heartbeat.json'), JSON.stringify({ at: startedAt, pid: 999_999 }));
  // The stale lookup: it still lists the worker with its recorded start time.
  const r = await advancePackets({ packetsDir: s.packetsDir, jobsDir: s.jobsDir, now: Date.now(), act: true, ...fast, ai, launch: noLaunch,
    alive: (pid) => pid !== 999_999 && pidAlive(pid), starts: new Map([[child.pid, Date.parse(startedAt)]]), transcriptExists: () => true });
  assert.equal(r.actions[1]?.result, 'started race.edit.2', JSON.stringify(r));
});
