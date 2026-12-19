// Work packets (BL-1212): a machine-readable list of ordered steps per work item, advanced by the scheduled watchdog pass one step
// at a time. No AI keeps this going: a step that needs judgment asks for it (a request file and an escalation row) and waits.
//
// <state>/packets/<id>/packet.json   the plan (written once by `packet.mjs add`):
//   { schema: 1, id, title, cwd, inputs: [paths], steps: [{ name, needs: machine|ai|owner, command: [exe, ...args],
//     check: { exitCode: 0, files: [paths] }, maxAttempts, timeoutMinutes, requires: [dependency names], prompt }] }
// <state>/packets/<id>/progress.json what happened (written only by the pass, under a lock, atomically).
//
// Rules: a step runs only as a durable job (lib/jobs.mjs) with a fresh id per attempt, so it never runs twice at once. A step's
// evidence is bound to the packet's revision and input hash; a result from another revision or other inputs is refused and the step
// runs again (a later step whose earlier evidence went stale is reopened too). Failures retry with the watchdog's 5/15/45 minute
// backoff up to maxAttempts, then escalate with the reason. A usage limit or sign-in failure is an external blocker: it waits for the
// reset (no attempt used, at most MAX_EXTERNAL waits) instead of retrying in a loop.
import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { ATTEMPT_DELAYS, withWatchdogLock } from './episodes.mjs';

// A packet's lock is held for one advance (milliseconds, or a few seconds while a job is launched). A pass or a completion event that
// finds it busy waits for it instead of skipping: a skipped completion event would leave the next step unstarted until the next pulse,
// and a skipped pass reports nothing for that packet. A holder that died leaves a stale lock, which withWatchdogLock clears.
export const PACKET_LOCK_WAIT_MS = 30_000;
async function withPacketLock(file, run, waitMs = PACKET_LOCK_WAIT_MS) {
  const until = Date.now() + waitMs;
  for (;;) {
    const result = await withWatchdogLock(file, async () => ({ value: await run() }));
    if (result !== null) return result.value;
    if (Date.now() >= until) return null;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
}
import {
  binding as bindingOf, finishStale, jobPids, jobStatus, logTail, processStarts, readJson, startJob,
} from './jobs.mjs';
import { probeDependencies } from './deps.mjs';

export const PACKET_ID = /^[a-z0-9][a-z0-9-]{0,60}$/u;
const STEP_NAME = /^[a-z0-9][a-z0-9-]{0,40}$/u;
const NEEDS = new Set(['machine', 'ai', 'owner']);
export const MAX_EXTERNAL = 6;
export const MAX_REOPENS = 3;
const UNKNOWN_RESET_MS = 60 * 60_000;
const HOUR = 60 * 60_000;

// What a packet may run (packets run unattended, later, from files): no shell, no inline code. node with a script file inside the
// packet's folder; git with an allow-listed subcommand and no option that runs another program; gh pr/run read and merge
// subcommands. Anything else is refused when the packet is added and again on every pass. (The repository's own git hooks still run
// on commit or merge: they are the repository's code, like the node scripts.)
export const ALLOWED_EXES = new Set(['node', 'git', 'gh']);
const GIT_SUBCOMMANDS = new Set(['add', 'commit', 'merge', 'pull', 'fetch', 'push', 'status', 'diff', 'log', 'rev-parse', 'show', 'switch', 'checkout', 'tag']);
const GIT_REFUSED_ARG = /^(?:-c$|--config|--exec|--upload-pack|--receive-pack|--git-dir|--work-tree|--template|-u$)|ext::|^!/u;
const GH_SUBCOMMANDS = new Set(['pr checks', 'pr merge', 'pr view', 'pr status', 'run view', 'run watch', 'run list']);
export function commandProblem(command, cwd, { exes = ALLOWED_EXES } = {}) {
  if (!Array.isArray(command) || !command.length || command.some((part) => typeof part !== 'string')) return 'must be a non-empty string array';
  const exe = command[0] === process.execPath ? 'node' : command[0];
  if (!exes.has(exe)) return `runs ${JSON.stringify(command[0])}; only ${[...exes].join(', ')} by name are allowed`;
  if (exe === 'node') {
    const script = command[1] ?? '';
    if (!script || script.startsWith('-')) return 'node must run a script file (no -e, -p or other flags first)';
    const root = path.resolve(cwd);
    const file = path.resolve(root, script);
    const rel = path.relative(root, file);
    // Drive-relative (D:x.mjs), rooted (\\x.mjs) and absolute paths are refused, not only ones that climb with ..
    if (/^[a-z]:|^[\\/]/iu.test(script) || path.isAbsolute(script) || !rel || rel.startsWith('..') || path.isAbsolute(rel) || !/\.(?:mjs|cjs|js)$/u.test(file)) {
      return `node script ${JSON.stringify(script)} must be a .mjs, .cjs or .js file given relative to the packet folder`;
    }
  }
  if (exe === 'git') {
    if (!GIT_SUBCOMMANDS.has(command[1])) return `git ${JSON.stringify(command[1] ?? '')} is not allowed; allowed: ${[...GIT_SUBCOMMANDS].join(', ')} (no options before the subcommand)`;
    const bad = command.slice(2).find((arg) => GIT_REFUSED_ARG.test(arg));
    if (bad) return `git option ${JSON.stringify(bad)} is not allowed (it can run another program or change the configuration)`;
  }
  if (exe === 'gh' && !GH_SUBCOMMANDS.has(`${command[1]} ${command[2]}`)) {
    return `gh ${JSON.stringify(`${command[1] ?? ''} ${command[2] ?? ''}`)} is not allowed; allowed: ${[...GH_SUBCOMMANDS].join(', ')}`;
  }
  return null;
}

export function validatePacket(packet) {
  const errors = [];
  if (packet?.schema !== 1) errors.push('schema must be 1');
  if (!PACKET_ID.test(packet?.id ?? '')) errors.push('id must be lowercase letters, digits and hyphens');
  if (typeof packet?.cwd !== 'string' || !path.isAbsolute(packet.cwd)) errors.push('cwd must be an absolute path');
  if (packet?.inputs !== undefined && (!Array.isArray(packet.inputs) || packet.inputs.some((i) => typeof i !== 'string' || path.isAbsolute(i) || i.split(/[\\/]/u).includes('..')))) {
    errors.push('inputs must be relative paths inside cwd');
  }
  if (!Array.isArray(packet?.steps) || !packet.steps.length) errors.push('steps must be a non-empty list');
  const names = new Set();
  for (const [index, step] of (packet?.steps ?? []).entries()) {
    const at = `steps[${index}]`;
    if (!STEP_NAME.test(step?.name ?? '')) errors.push(`${at}.name invalid`);
    if (names.has(step?.name)) errors.push(`${at}.name repeated`);
    names.add(step?.name);
    if (!NEEDS.has(step?.needs)) errors.push(`${at}.needs must be machine, ai or owner`);
    const isCommand = (value) => Array.isArray(value) && value.length && value.every((p) => typeof p === 'string');
    if (step?.needs === 'machine' && !isCommand(step.command) && !isCommand(step.poll?.command)) {
      errors.push(`${at}.command (or poll.command) must be a non-empty string array`);
    }
    for (const [field, command] of [['command', step?.command], ['poll.command', step?.poll?.command]]) {
      if (command === undefined || typeof packet?.cwd !== 'string') continue;
      const problem = commandProblem(command, packet.cwd);
      if (problem) errors.push(`${at}.${field} ${problem}`);
    }
    if (step?.mutates !== undefined && typeof step.mutates !== 'boolean') errors.push(`${at}.mutates must be true or false`);
    if (step?.poll !== undefined && (step.needs !== 'machine' || !isCommand(step.poll?.command) ||
        (step.poll.pendingExitCodes !== undefined && (!Array.isArray(step.poll.pendingExitCodes) || !step.poll.pendingExitCodes.every(Number.isSafeInteger))))) {
      errors.push(`${at}.poll needs a command and integer pendingExitCodes, on a machine step`);
    }
    if (step?.needs !== 'machine' && typeof step?.prompt !== 'string') errors.push(`${at}.prompt is required for ${step?.needs} steps`);
    if (step?.maxAttempts !== undefined && !(Number.isSafeInteger(step.maxAttempts) && step.maxAttempts >= 1 && step.maxAttempts <= 5)) {
      errors.push(`${at}.maxAttempts must be 1 to 5`);
    }
    if (step?.requires !== undefined && (!Array.isArray(step.requires) || step.requires.some((r) => typeof r !== 'string'))) errors.push(`${at}.requires must be strings`);
  }
  return errors;
}

// Usage-limit and sign-in failures of an AI command, from the tail of its log.
export function classifyLimit(text, now) {
  if (!text) return null;
  if (/usage.?limit|rate.?limit|quota (?:exceeded|reached)|\b429\b|limit reached|out of (?:extra )?usage/iu.test(text)) {
    let resetAt = null;
    const epoch = /limit reached\|(\d{10})\b/iu.exec(text) ?? /resets?(?:At|_at)?["']?\s*[:=]\s*(\d{10})\b/iu.exec(text);
    const isoMatch = /reset[^\n]{0,40}?(\d{4}-\d\d-\d\dT\d\d:\d\d(?::\d\d(?:\.\d+)?)?(?:Z|[+-]\d\d:\d\d))/iu.exec(text);
    const rel = /(?:try again|resets?) in (\d+)\s*(minute|min|hour|hr)s?/iu.exec(text);
    if (epoch) resetAt = Number(epoch[1]) * 1000;
    else if (isoMatch) resetAt = Date.parse(isoMatch[1]);
    else if (rel) resetAt = now + Number(rel[1]) * (/^h/iu.test(rel[2]) ? HOUR : 60_000);
    return { kind: 'usage-limit', resetAt: Number.isFinite(resetAt) ? resetAt : null };
  }
  if (/\b401\b|unauthori[sz]ed|invalid (?:api )?key|not (?:logged|signed) in|please (?:log|sign) in|authentication (?:failed|required|error)/iu.test(text)) {
    return { kind: 'auth' };
  }
  return null;
}

const freshStep = () => ({ status: 'pending', attempts: 0, runs: 0, externalWaits: 0, jobId: null, nextAttemptAt: 0, reason: null, evidence: null });

function readProgress(dir, packet) {
  const progress = readJson(path.join(dir, 'progress.json'));
  const valid = progress?.schema === 1 && progress.id === packet.id && progress.steps && typeof progress.steps === 'object';
  const steps = {};
  for (const step of packet.steps) steps[step.name] = valid && progress.steps[step.name] ? progress.steps[step.name] : freshStep();
  return { schema: 1, id: packet.id, steps, history: valid && Array.isArray(progress.history) ? progress.history : [],
    ...(valid && typeof progress.completedAt === 'string' ? { completedAt: progress.completedAt } : {}) };
}

function writeProgress(dir, progress) {
  const file = path.join(dir, 'progress.json');
  const temp = `${file}.${process.pid}.${Date.now()}.tmp`;
  progress.history = progress.history.slice(-100);
  fs.writeFileSync(temp, JSON.stringify(progress, null, 2) + '\n');
  fs.renameSync(temp, file);
}

export function listPackets(packetsDir) {
  try { return fs.readdirSync(packetsDir).filter((name) => PACKET_ID.test(name)); } catch { return []; }
}

/** Job records of running packet steps, so the caller can look their pids up in its one process lookup. */
export function packetJobPids(packetsDir, jobsDir) {
  const records = [];
  for (const id of listPackets(packetsDir)) {
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    for (const step of Object.values(progress?.steps ?? {})) {
      if (step?.status === 'running' && step.jobId) records.push(readJson(path.join(jobsDir, step.jobId, 'job.json')));
    }
  }
  return jobPids(records);
}

export const resumePrompt = (packet, step, dir) => [
  `Factory packet "${packet.id}" (${packet.title ?? packet.id}) is waiting at step "${step.name}" (needs ${step.needs}).`,
  step.prompt,
  `Work in ${packet.cwd}. When the step is done, record it with:`,
  `  node tools/factory/watchdog/packet.mjs complete ${packet.id} ${step.name} --note "<what you did>"`,
  `The scheduled watchdog pass then runs the remaining steps by itself. Packet folder: ${dir}`,
].join('\n');

/**
 * One pass over every packet. Options:
 *   act (false = report only, writes nothing), now, starts (pid -> start ms map or null when the process lookup failed),
 *   deps ({ name: { ok, reason } }), ai ({ command: [exe, ...args] } or null: the headless AI command; off by default),
 *   delays (retry backoff, default the watchdog's 5/15/45 minutes), staleMs, startGraceMs, launch (job launcher, tests).
 * Returns { rows, actions }: rows are escalation rows for the watchdog's episodes; actions say what ran.
 */
export async function advancePackets({ packetsDir, jobsDir, now, act = false, starts = null, deps = {}, ai = null,
  delays = ATTEMPT_DELAYS, staleMs, startGraceMs, launch, kill, only = null, alive, poll } = {}) {
  const rows = [];
  const actions = [];
  for (const id of listPackets(packetsDir)) {
    if (only && id !== only) continue;
    const dir = path.join(packetsDir, id);
    // The owner's stop: nothing is started, retried or restarted for this packet until the file is removed.
    if (fs.existsSync(path.join(dir, 'stop'))) { actions.push({ packet: id, result: 'stopped by the owner (stop file); nothing started' }); continue; }
    const packet = readJson(path.join(dir, 'packet.json'));
    const errors = validatePacket(packet);
    if (errors.length || packet.id !== id) {
      rows.push(row(id, 'packet-escalated', `packet.json is invalid: ${errors[0] ?? 'id does not match its folder'}`, 'fix or remove the packet folder', dir));
      continue;
    }
    const run = async () => {
      const progress = readProgress(dir, packet);
      const out = await advanceOne({ packet, dir, progress, jobsDir, now, act, starts, deps, ai, delays, staleMs, startGraceMs, launch, kill, alive, poll });
      if (act) writeProgress(dir, progress);
      rows.push(...out.rows);
      actions.push(...out.actions);
    };
    // The lock makes a second pass (a manual run during the scheduled one) skip this packet rather than start the step twice.
    if (act) { if ((await withPacketLock(path.join(dir, 'progress.json'), async () => { await run(); return true; })) === null) actions.push({ packet: id, result: 'skipped: another pass held the lock for 30 s' }); }
    else await run();
  }
  return { rows, actions };
}

function row(packetId, classification, reason, suggestedAction, dir, extra = {}) {
  return {
    id: `packet:${packetId}${extra.step ? ':' + extra.step : ''}`, kind: 'packet', subject: { id: packetId, step: extra.step ?? null, dir },
    class: classification, reason, evidence: [reason, ...(extra.evidence ?? [])], suggestedAction, openAfter: 1,
  };
}

async function advanceOne({ packet, dir, progress, jobsDir, now, act, starts, deps, ai, delays, staleMs, startGraceMs, launch, kill, alive, poll = runPoll }) {
  const rows = [];
  const actions = [];
  // A completed packet is final: a later commit in its folder must never run its merge or release step again.
  if (progress.completedAt) return { rows, actions: [{ packet: packet.id, result: 'complete' }] };
  const current = bindingOf({ cwd: packet.cwd, inputs: packet.inputs ?? [] });
  const note = (step, text) => progress.history.push({ at: new Date(now).toISOString(), step, text });
  const sameBinding = (evidence) => evidence && evidence.revision === current.revision && evidence.inputHash === current.inputHash;
  const reopenFrom = (index, why) => {
    for (const later of packet.steps.slice(index)) {
      const s = progress.steps[later.name];
      // runs survives: job ids are never reused, so an old record can never be mistaken for the new run.
      if (s.status === 'done' || s.status === 'escalated') { Object.assign(s, freshStep(), { runs: s.runs ?? 0, reopens: s.reopens ?? 0 }); s.reason = why; }
    }
    delete progress.completedAt;
  };

  // An interruption (the worker died, a restart) is not the step's fault: the first retry is immediate, later ones back off.
  const fail = (step, s, reason, interrupted = false) => {
    const max = step.maxAttempts ?? (step.needs === 'ai' ? 1 : 2);
    const wait = interrupted ? [0, ...delays] : delays;
    if (s.attempts >= max) {
      s.status = 'escalated';
      s.reason = `step ${step.name} failed ${s.attempts} time(s); last: ${reason}`;
    } else {
      s.status = 'retry-wait';
      s.nextAttemptAt = now + wait[Math.min(s.attempts - 1, wait.length - 1)];
      s.reason = `attempt ${s.attempts} failed: ${reason}; next try after ${new Date(s.nextAttemptAt).toISOString()}`;
    }
    note(step.name, s.reason);
  };

  // A step that changes the repository (commit, merge, pull, release) is not repeated by the factory: if it did not finish cleanly,
  // what it already did is unknown, so a person looks first.
  const failOrHold = (step, s, reason, interrupted = false) => {
    if (!step.mutates) { fail(step, s, reason, interrupted); return; }
    s.status = 'escalated';
    s.reason = `${step.name} changes the repository and did not finish cleanly (${reason}); it is not run again by itself. Check what it did, then packet.mjs retry ${packet.id} ${step.name}`;
    note(step.name, s.reason);
  };

  // Once a step that changes the repository has started, the steps before it are sealed: their evidence was valid for the revision
  // they ran on, and the new revision is that step's own product, not a reason to run them again.
  let sealedThrough = -1;
  // A finished repository-changing step is itself sealed too: it is never reopened and run again.
  packet.steps.forEach((step, index) => {
    const state = progress.steps[step.name];
    if (step.mutates && state.status === 'done') sealedThrough = index;
    else if (step.mutates && (state.runs ?? 0) > 0) sealedThrough = index - 1;
  });

  const external = (step, s, reason, resumeAt) => {
    s.attempts = Math.max(0, s.attempts - 1); // an external blocker is not the step's failure
    s.externalWaits++;
    if (s.externalWaits > MAX_EXTERNAL) {
      s.status = 'escalated';
      s.reason = `external blocker persisted through ${MAX_EXTERNAL} waits: ${reason}`;
    } else {
      s.status = 'blocked-external';
      s.nextAttemptAt = resumeAt;
      s.reason = `${reason}; resumes after ${new Date(resumeAt).toISOString()}`;
    }
    note(step.name, s.reason);
  };

  for (const [index, step] of packet.steps.entries()) {
    const s = progress.steps[step.name];
    if (s.status === 'done') {
      if (index <= sealedThrough || sameBinding(s.evidence)) continue;
      const why = `evidence of ${step.name} is stale: recorded for ${s.evidence?.revision ?? 'unknown'} / ${s.evidence?.inputHash?.slice(0, 12) ?? '-'}, now ${current.revision} / ${current.inputHash.slice(0, 12)}`;
      note(step.name, why);
      reopenFrom(index, why);
      // Inputs that keep changing (a later step writing an earlier step's inputs) must not loop: three reopens, then a person.
      s.reopens = (s.reopens ?? 0) + 1;
      if (s.reopens > MAX_REOPENS) {
        s.status = 'escalated';
        s.reason = `inputs keep changing: ${step.name} was reopened ${s.reopens - 1} times; last: ${why}`;
        note(step.name, s.reason);
      }
    }

    if (s.status === 'running') {
      const status = jobStatus(jobsDir, s.jobId, now, { staleMs, startGraceMs, ...(alive ? { alive } : {}) });
      if (status.state === 'starting' || status.state === 'running') {
        delete s.suspect;
        actions.push({ packet: packet.id, step: step.name, result: `running ${s.jobId}` });
        return { rows, actions };
      }
      if (status.state === 'missing') {
        // The pass stopped between recording the attempt and launching it: that attempt never ran.
        s.status = 'pending';
        s.reason = `job ${s.jobId} was never created; starting again`;
        note(step.name, s.reason);
      } else if (status.state === 'stale') {
        // A supervisor that is still there but whose heartbeat is late (the PC slept, the clock jumped) is confirmed on a later pass:
        // only a heartbeat that has not moved for two of its intervals since this pass first saw it counts.
        if (status.cause === 'heartbeat') {
          const confirmMs = 2 * (status.record?.heartbeatMs ?? 10_000);
          if (!(s.suspect && s.suspect.beatAt === status.heartbeatAt && now - s.suspect.seenAt >= confirmMs)) {
            if (!(s.suspect && s.suspect.beatAt === status.heartbeatAt)) s.suspect = { beatAt: status.heartbeatAt, seenAt: now };
            actions.push({ packet: packet.id, step: step.name, result: `heartbeat of ${s.jobId} is late; confirming before acting` });
            return { rows, actions };
          }
        }
        if (starts === null) {
          rows.push(row(packet.id, 'packet-blocked', `cannot tell whether ${s.jobId} still runs (process lookup failed)`, 'nothing to do; the next pass looks again', dir, { step: step.name }));
          return { rows, actions };
        }
        if (act) finishStale(jobsDir, s.jobId, status, starts, kill ? { kill, now } : { now });
        actions.push({ packet: packet.id, step: step.name, result: `${act ? 'stopped' : 'would stop'} ${s.jobId}: ${status.reason}` });
        delete s.suspect;
        failOrHold(step, s, status.reason, true);
      } else {
        const done = status.done;
        // A step that changes the repository is bound to the revision it produced, not the one it started on.
        if (!step.mutates && (done.revision !== current.revision || done.inputHash !== current.inputHash)) {
          // Counted as an attempt: a step that changes its own inputs is retried a bounded number of times, then escalated.
          fail(step, s, `refused the result of ${s.jobId}: inputs changed while it ran (it ran on ${done.revision ?? 'unknown'} / ${String(done.inputHash).slice(0, 12)}, the packet is now at ${current.revision} / ${current.inputHash.slice(0, 12)})`, true);
        } else {
          const want = step.check?.exitCode ?? 0;
          const missing = (step.check?.files ?? []).filter((file) => !fs.existsSync(path.resolve(packet.cwd, file)));
          if (done.status !== 'killed' && done.status !== 'timeout' && done.exitCode === want && !missing.length) {
            s.status = 'done';
            s.reason = null;
            s.evidence = step.mutates
              ? { jobId: s.jobId, startedOn: done.revision, revision: current.revision, inputHash: current.inputHash, exitCode: done.exitCode, finishedAt: done.finishedAt, produced: true }
              : { jobId: s.jobId, revision: done.revision, inputHash: done.inputHash, exitCode: done.exitCode, finishedAt: done.finishedAt };
            note(step.name, `passed (${s.jobId}, exit ${done.exitCode})`);
            actions.push({ packet: packet.id, step: step.name, result: `completed ${s.jobId}` });
            continue;
          }
          // Only an AI command's output is read for usage limits and sign-in failures: a failing test that prints 401 is a failure.
          const limit = step.needs === 'ai' ? classifyLimit(logTail(jobsDir, s.jobId), now) : null;
          const reason = done.status === 'timeout' ? `timed out after ${step.timeoutMinutes} minute(s)`
            : done.status === 'killed' ? done.error ?? 'killed'
              : missing.length ? `completion check failed: ${missing.join(', ')} missing` : `exit code ${done.exitCode} (wanted ${want})`;
          if (limit?.kind === 'usage-limit' && step.mutates) failOrHold(step, s, 'AI usage limit reached');
          else if (limit?.kind === 'usage-limit') external(step, s, 'AI usage limit reached', limit.resetAt ?? now + UNKNOWN_RESET_MS);
          else if (limit?.kind === 'auth') {
            s.status = 'escalated';
            s.reason = `sign-in needed: the ${step.needs === 'ai' ? 'AI' : ''} command reported an authentication failure (${s.jobId}); sign in, then run packet.mjs retry ${packet.id} ${step.name}`;
            note(step.name, s.reason);
          } else failOrHold(step, s, reason);
        }
      }
    }

    if (s.status === 'waiting-event') {
      // Asynchronous hand-over: nothing occupies a worker while CI or Home Stretch runs. Each pass checks the real state once
      // (reconciling a missed event), and only then moves on.
      if (now < (s.nextAttemptAt ?? 0)) {
        actions.push({ packet: packet.id, step: step.name, result: `waiting for ${step.name} (next check ${new Date(s.nextAttemptAt).toISOString()})` });
        return { rows, actions };
      }
      // A dry run executes nothing, not even a read-only check.
      if (!act) { actions.push({ packet: packet.id, step: step.name, result: `would check ${step.name}` }); return { rows, actions }; }
      const result = poll(step.poll.command, packet.cwd);
      const pending = step.poll.pendingExitCodes ?? [8];
      if (result.code === 0) {
        s.status = 'done';
        s.reason = null;
        s.evidence = { poll: step.poll.command.join(' '), outputHash: createHash('sha256').update(result.output).digest('hex'),
          revision: s.waitRevision, inputHash: s.waitInputHash, finishedAt: new Date(now).toISOString() };
        if (!sameBinding(s.evidence)) {
          fail(step, s, `refused: ${step.name} passed for ${s.waitRevision}, the packet is now at ${current.revision}`, true);
        } else {
          note(step.name, `passed (check of ${step.name})`);
          actions.push({ packet: packet.id, step: step.name, result: `completed ${step.name} (event)` });
          continue;
        }
      } else if (pending.includes(result.code)) {
        const limit = (step.poll.maxWaitMinutes ?? 240) * 60_000;
        if (now - s.waitSince > limit) {
          s.status = 'escalated';
          s.reason = `${step.name} still pending after ${step.poll.maxWaitMinutes ?? 240} minutes`;
          note(step.name, s.reason);
        } else {
          s.nextAttemptAt = now + (step.poll.everyMinutes ?? 2) * 60_000;
          actions.push({ packet: packet.id, step: step.name, result: `waiting for ${step.name} (pending)` });
          return { rows, actions };
        }
      } else {
        // The reason names the step, not the command line: it reaches escalation rows and reports.
        fail(step, s, `the check for ${step.name} exited ${result.code}: ${result.output.trim().split('\n').at(-1) ?? ''}`);
      }
    }

    if (s.status === 'waiting-ai' || s.status === 'waiting-owner') {
      const who = s.status === 'waiting-ai' ? 'intelligence' : 'the owner';
      rows.push(row(packet.id, s.status === 'waiting-ai' ? 'packet-waiting-ai' : 'packet-waiting-owner',
        `step ${step.name} is waiting for ${who}`, `resume prompt in ${path.join(dir, `request-${step.name}.md`)}`, dir, { step: step.name }));
      return { rows, actions };
    }
    if (s.status === 'escalated') {
      rows.push(row(packet.id, 'packet-escalated', s.reason, `look at ${dir}, then: node tools/factory/watchdog/packet.mjs retry ${packet.id} ${step.name}`, dir, { step: step.name }));
      return { rows, actions };
    }
    if (s.status === 'running') return { rows, actions };

    // pending, retry-wait or blocked-external
    if (now < (s.nextAttemptAt ?? 0)) {
      if (s.status === 'blocked-external') rows.push(row(packet.id, 'packet-blocked', s.reason, 'nothing to do; it resumes by itself', dir, { step: step.name }));
      else actions.push({ packet: packet.id, step: step.name, result: `waiting until ${new Date(s.nextAttemptAt).toISOString()}` });
      return { rows, actions };
    }
    const down = (step.requires ?? []).filter((name) => deps[name] && deps[name].ok === false);
    const unknownDeps = (step.requires ?? []).filter((name) => !deps[name]);
    if (down.length || unknownDeps.length) {
      const reason = down.length ? `waiting for ${down.map((name) => `${name} (${deps[name].reason})`).join(', ')}` : `dependency not probed: ${unknownDeps.join(', ')}`;
      if (s.status !== 'blocked-external' || s.reason !== reason) { s.status = 'blocked-external'; s.reason = reason; note(step.name, reason); }
      rows.push(row(packet.id, 'packet-blocked', reason, 'the watchdog restarts what it can; the step starts once the dependency is back', dir, { step: step.name }));
      return { rows, actions };
    }

    // The headless AI command runs only when the owner configured one and it passes the same command rules (claude by name, or
    // node with a script in the packet folder).
    const aiProblem = step.needs !== 'ai' ? null : !ai?.command?.length ? 'not configured'
      : commandProblem(ai.command, packet.cwd, { exes: new Set(['claude', 'node']) });
    if (step.needs === 'owner' || aiProblem) {
      if (aiProblem && aiProblem !== 'not configured') note(step.name, `headless AI command refused: ${aiProblem}`);
      if (act) fs.writeFileSync(path.join(dir, `request-${step.name}.md`), resumePrompt(packet, step, dir) + '\n');
      s.status = step.needs === 'owner' ? 'waiting-owner' : 'waiting-ai';
      s.reason = `waiting for ${step.needs === 'owner' ? 'the owner' : 'intelligence'}; request-${step.name}.md holds the resume prompt`;
      note(step.name, s.reason);
      rows.push(row(packet.id, s.status === 'waiting-ai' ? 'packet-waiting-ai' : 'packet-waiting-owner', s.reason,
        `resume prompt in ${path.join(dir, `request-${step.name}.md`)}`, dir, { step: step.name }));
      return { rows, actions };
    }

    if (step.poll && !step.command) {
      s.attempts++;
      Object.assign(s, { status: 'waiting-event', waitSince: now, nextAttemptAt: now, waitRevision: current.revision, waitInputHash: current.inputHash, reason: null });
      note(step.name, `waiting for the check of ${step.name}`);
      if (act) writeProgress(dir, progress);
      return advanceOne({ packet, dir, progress, jobsDir, now, act, starts, deps, ai, delays, staleMs, startGraceMs, launch, kill, alive, poll });
    }
    // 'node' is this Node (a scheduled task's PATH may not have one); the command was checked against the rules above.
    const named = step.needs === 'ai' ? [...ai.command, resumePrompt(packet, step, dir)] : step.command;
    const command = named[0] === 'node' ? [process.execPath, ...named.slice(1)] : named;
    s.attempts++;
    s.runs = Math.max(s.runs ?? 0, s.attempts - 1 + (s.externalWaits ?? 0)) + 1;
    s.jobId = `${packet.id}.${step.name}.${s.runs}`;
    s.status = 'running';
    s.reason = null;
    note(step.name, `starting ${s.jobId}`);
    if (!act) { actions.push({ packet: packet.id, step: step.name, result: `would start ${s.jobId}` }); return { rows, actions }; }
    // Recorded before the launch: a pass that dies in between finds the job missing and starts it again, never twice.
    writeProgress(dir, progress);
    try {
      await startJob({ jobsDir, id: s.jobId, command, cwd: packet.cwd, ...current, kind: `packet:${packet.id}:${step.name}`,
        timeoutMs: step.timeoutMinutes ? step.timeoutMinutes * 60_000 : null, heartbeatMs: step.heartbeatMs, artifacts: step.check?.files ?? [],
        ...(launch ? { launch } : {}) });
      actions.push({ packet: packet.id, step: step.name, result: `started ${s.jobId}` });
    } catch (error) {
      failOrHold(step, s, `could not start: ${error.message}`);
    }
    return { rows, actions };
  }
  if (!progress.completedAt) { progress.completedAt = new Date(now).toISOString(); note('*', 'all steps done'); }
  actions.push({ packet: packet.id, result: 'complete' });
  return { rows, actions };
}

/** Marks a waiting (ai/owner) step done, bound to the packet's current revision and inputs; or re-arms an escalated step. */
export class InvalidTransition extends Error {}

// ownerConfirmed: the owner's own confirmation (packet.mjs asks for it on an interactive console and refuses without one). It is
// required to complete a needs:owner step and to re-arm a step that changes the repository.
export async function settleStep(packetsDir, id, stepName, verb, note = '', now = Date.now(), revision = null, { ownerConfirmed = false } = {}) {
  const dir = path.join(packetsDir, id);
  const packet = readJson(path.join(dir, 'packet.json'));
  if (validatePacket(packet).length) throw new Error(`packet ${id} is missing or invalid`);
  const step = packet.steps.find((entry) => entry.name === stepName);
  if (!step) throw new Error(`packet ${id} has no step ${stepName}`);
  const result = await withPacketLock(path.join(dir, 'progress.json'), async () => {
    const progress = readProgress(dir, packet);
    const s = progress.steps[stepName];
    if (verb === 'complete') {
      // Invalid transitions are refused, not reported afterwards.
      if (s.status === 'done') throw new InvalidTransition(`step ${stepName} is already done (duplicate completion refused)`);
      const current = bindingOf({ cwd: packet.cwd, inputs: packet.inputs ?? [] });
      const index = packet.steps.indexOf(step);
      let sealed = -1;
      packet.steps.forEach((entry, i) => { if (i < index && entry.mutates && progress.steps[entry.name].status === 'done') sealed = i; });
      const open = packet.steps.slice(0, index).filter((earlier, i) => {
        const e = progress.steps[earlier.name];
        return e.status !== 'done' || (i > sealed && (e.evidence?.revision !== current.revision || e.evidence?.inputHash !== current.inputHash));
      });
      if (open.length) throw new InvalidTransition(`step ${stepName} cannot be completed before ${open.map((e) => e.name).join(', ')} (skipped steps refused)`);
      if (s.status !== 'waiting-ai' && s.status !== 'waiting-owner') throw new InvalidTransition(`step ${stepName} is ${s.status}; only a step waiting for a person or AI is completed by hand`);
      if (step.needs === 'owner' && !ownerConfirmed) throw new InvalidTransition(`step ${stepName} is the owner's approval: it needs the owner's confirmation on an interactive console (packet.mjs complete, run by the owner)`);
      if (!note.trim()) throw new InvalidTransition('a completion needs --note with what was done (missing evidence refused)');
      if (revision && revision !== current.revision) throw new InvalidTransition(`evidence for revision ${revision} refused: the packet is at ${current.revision}`);
      Object.assign(s, { status: 'done', reason: null, evidence: { by: 'person-or-ai', note, ...current, finishedAt: new Date(now).toISOString() } });
    } else {
      if (!['escalated', 'blocked-external'].includes(s.status)) throw new Error(`step ${stepName} is ${s.status}, not escalated or blocked`);
      if (step.mutates && !ownerConfirmed) throw new InvalidTransition(`step ${stepName} changes the repository: running it again needs the owner's confirmation on an interactive console`);
      Object.assign(s, { status: 'pending', attempts: 0, externalWaits: 0, nextAttemptAt: 0, reason: `re-armed by hand: ${note}` });
    }
    progress.history.push({ at: new Date(now).toISOString(), step: stepName, text: `${verb}: ${note}` });
    writeProgress(dir, progress);
    return s;
  });
  if (result === null) throw new Error('another pass holds the packet lock; try again in a minute');
  return result;
}

export function addPacket(packetsDir, packet) {
  const errors = validatePacket(packet);
  if (errors.length) throw new Error(`invalid packet: ${errors.join('; ')}`);
  const dir = path.join(packetsDir, packet.id);
  fs.mkdirSync(packetsDir, { recursive: true });
  try { fs.mkdirSync(dir); } catch (error) {
    if (error.code === 'EEXIST') throw new Error(`packet ${packet.id} exists; packets are written once`);
    throw error;
  }
  fs.writeFileSync(path.join(dir, 'packet.json'), JSON.stringify(packet, null, 2) + '\n', { flag: 'wx' });
  return dir;
}

export function runPoll(command, cwd) {
  const result = spawnSync(command[0] === 'node' ? process.execPath : command[0], command.slice(1), {
    cwd, encoding: 'utf8', windowsHide: true, timeout: 30_000, maxBuffer: 1024 * 1024,
  });
  return { code: result.status ?? (result.error ? 127 : 1), output: `${result.stdout ?? ''}${result.stderr ?? ''}` };
}

/**
 * The light pass (packet.mjs advance, the one-minute Unravis-FactoryPulse task, and every supervisor when its job ends): packets
 * only, dependencies probed only when a waiting step needs them, process start times looked up only when a step is running.
 */
export async function advanceNow({ stateDir, only = null, act = true, now = Date.now(), env = process.env } = {}) {
  const packetsDir = path.join(stateDir, 'packets');
  const jobsDir = path.join(stateDir, 'jobs');
  const ids = listPackets(packetsDir).filter((id) => !only || id === only);
  if (!ids.length) return { rows: [], actions: [] };
  const required = new Set();
  for (const id of ids) {
    const packet = readJson(path.join(packetsDir, id, 'packet.json'));
    const progress = readJson(path.join(packetsDir, id, 'progress.json'));
    for (const step of packet?.steps ?? []) if (progress?.steps?.[step.name]?.status !== 'done') for (const name of step.requires ?? []) required.add(name);
  }
  const deps = required.size ? (await probeDependencies([...required], { env, now })).results : {};
  const pids = packetJobPids(packetsDir, jobsDir);
  const starts = pids.length ? await processStarts(pids) : new Map();
  let ai = null;
  try { ai = JSON.parse(fs.readFileSync(path.join(stateDir, 'continuity.json'), 'utf8')).ai ?? null; } catch { /* off by default */ }
  return advancePackets({ packetsDir, jobsDir, now, act, starts, deps, ai, only });
}

/** Lifts the owner's stop. Only with the owner's confirmation (see settleStep). */
export function resumePacket(packetsDir, id, { ownerConfirmed = false } = {}) {
  if (!ownerConfirmed) throw new InvalidTransition(`packet ${id} was stopped by the owner: resuming it needs the owner's confirmation on an interactive console`);
  fs.rmSync(path.join(packetsDir, id, 'stop'), { force: true });
}
