// What happens after a release's promote step stopped (BL-1302). Every other step that changes the repository still waits for a person at
// the console; the promote step of a release packet is the one exception, because what it did can be read back exactly:
//   - it only ever moves ONE frozen commit into master, through one pull request with a known branch name, and merges with
//     --match-head-commit, so running it again on the same commit either continues or finds the work done;
//   - tools/release/promote-state.mjs reads from GitHub (read only) which of those is true.
// So the factory looks first, and then does one of four things: runs the step again (nothing merged yet, or already merged and only the
// record is missing), waits, replaces the release with a newer commit (this one really is red, or too old), or leaves it to a person.
// Running it again skips no gate: the step itself asks for a valid gate pass, a green build on the exact commit, and the release lock.
//
// Bounds: MAX_REARMS runs again (MAX_REARMS_MERGED when the commit is already in master), counted before the job starts and kept in
// progress.json, so a restart cannot reset them. An owner's stop or hold, or automatic releases switched off, always wins.
import { execFile, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { promisify } from 'node:util';
import { processStarts, readJson } from './jobs.mjs';
import { autoEnabled, ownerStop, rcPackets } from './release-stall.mjs';

export const MAX_REARMS = 3;
export const MAX_REARMS_MERGED = 6;
export const RECOVERY_MAX_AGE_MS = 24 * 60 * 60_000;
const POSTPONE_MS = 5 * 60_000;
/** The most that one look may add to a waiting time: hours in which nobody looked (PC off, a hold) are not waiting. */
const LOOK_GAP_MS = 60 * 60_000;
const PROBE_TIMEOUT_MS = 90_000;
const VERDICTS = new Set(['merged', 'rearm', 'wait', 'red', 'person', 'unreadable']);
const oneLine = (value, max = 300) => String(value ?? '').replace(/[^\x20-\x7e]+/gu, ' ').trim().slice(0, max);

/** Exactly the promote step rc-cadence.mjs writes into a release packet, run with the factory's own tooling. Nothing else qualifies. */
export function isReleasePromote(packet, step) {
  const rc = packet?.rcCadence;
  if (!rc || packet.tooling !== 'runtime' || !packet.supersede || step?.name !== 'promote' || step.mutates !== true) return false;
  if (!/^[0-9a-f]{40}$/u.test(rc.sha ?? '') || !/^v[0-9A-Za-z.-]{1,40}$/u.test(rc.tag ?? '') || typeof rc.repo !== 'string') return false;
  const want = ['node', 'tools/release/rc-cadence.mjs', 'promote', '--sha', rc.sha, '--repo', rc.repo];
  return Array.isArray(step.command) && step.command.length === want.length && want.every((part, i) => step.command[i] === part);
}

/** Runs the read-only check from the runtime checkout. Anything but one clear answer is "unreadable", which never starts anything. */
export function probePromote(packet, resolve) {
  const { sha, tag, repo } = packet.rcCadence;
  const mapped = resolve(['node', 'tools/release/rc-cadence.mjs', 'promote-state', '--sha', sha, '--tag', tag, '--repo', repo]);
  if (mapped.error) return { verdict: 'unreadable', reason: mapped.error };
  const out = spawnSync(process.execPath, mapped.command.slice(1), { cwd: packet.cwd, encoding: 'utf8', windowsHide: true, timeout: PROBE_TIMEOUT_MS, maxBuffer: 1024 * 1024 });
  if (out.status !== 0) return { verdict: 'unreadable', reason: `the check ended with ${out.error?.code ?? out.signal ?? `exit ${out.status}`}` };
  try { return JSON.parse(out.stdout.trim().split('\n').at(-1)); } catch { return { verdict: 'unreadable', reason: 'the check gave no readable answer' }; }
}

/** Closes the replaced release's promotion pull request. {closed} or {error}; never throws for an answer it cannot read. */
export function closePromote(packet, resolve) {
  const { sha, repo } = packet.rcCadence;
  const mapped = resolve(['node', 'tools/release/rc-cadence.mjs', 'promote-close', '--sha', sha, '--repo', repo]);
  if (mapped.error) return { error: mapped.error };
  const out = spawnSync(process.execPath, mapped.command.slice(1), { cwd: packet.cwd, encoding: 'utf8', windowsHide: true, timeout: PROBE_TIMEOUT_MS, maxBuffer: 1024 * 1024 });
  if (out.status !== 0) return { error: `the command ended with ${out.error?.code ?? out.signal ?? `exit ${out.status}`}` };
  try { return JSON.parse(out.stdout.trim().split('\n').at(-1)); } catch { return { error: 'the command gave no readable answer' }; }
}

/** Is a Promote-Develop.ps1 for this commit still running, for example one that outlived its killed node worker? null: not known. */
export async function promoteRunning(sha) {
  if (process.platform !== 'win32') return false;
  try {
    const { stdout } = await promisify(execFile)('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command',
      "$ErrorActionPreference='Stop'; $n=@(Get-CimInstance Win32_Process -Filter \"Name='pwsh.exe' OR Name='powershell.exe'\" | Where-Object { $_.CommandLine -and $_.CommandLine.Contains('Promote-Develop.ps1') -and $_.CommandLine.Contains($env:PROMOTE_SHA) }).Count; \"count=$n\""],
    { windowsHide: true, timeout: 30_000, env: { ...process.env, PROMOTE_SHA: sha } });
    const count = /^count=(\d+)\s*$/u.exec(stdout)?.[1];
    return count === undefined ? null : Number(count) > 0;
  } catch { return null; }
}

const jobKey = (s) => s.jobId ?? 'never-started';

/** Marks the stopped step as being looked after by the factory. `refused`: a run after the first ended with a declared refusal. */
export function openPromoteRecovery(step, s, { now, delays, note, refused = false }) {
  const count = s.promoteRecovery?.count ?? 0;
  const wait = refused || count === 0 ? 0 : delays[Math.min(count, delays.length - 1)] ?? 0;
  s.promoteRecovery = { count, open: true, since: new Date(now).toISOString(), stopped: s.reason, ...(refused ? { refused: true } : {}) };
  s.status = 'retry-wait';
  s.nextAttemptAt = now + wait;
  s.reason = `${step.name} stopped; the factory checks on GitHub what it did and continues by itself (continued ${count} time(s) so far)`;
  note(step.name, `${s.reason}. It stopped with: ${oneLine(s.promoteRecovery.stopped)}`);
}

/**
 * One look at a stopped promote step. Returns null (not ours, or its time has not come: the normal handling goes on), 'launch' (run the
 * step now), 'person' (status is escalated again) or 'stop' (nothing more for this packet in this pass).
 */
export async function recoverPromote({ packet, dir, step, s, jobsDir, now, act, delays, resolve, note, refuse, actions, options = {} }) {
  if (!isReleasePromote(packet, step)) return null;
  const packetsDir = path.dirname(dir);
  const root = path.dirname(path.dirname(packetsDir)); // <Unravis>/factory/packets, with <Unravis>/rcslot and <Unravis>/ci beside it
  const rcslotDir = options.rcslotDir ?? path.join(root, 'rcslot');
  const ciStore = options.ciStore ?? (process.env.UNRAVIS_CI_STORE || path.join(root, 'ci', 'store'));
  const say = (result) => actions.push({ packet: packet.id, step: step.name, result });
  const auto = () => autoEnabled(rcslotDir);

  if (s.status === 'escalated') {
    if (s.ownerStopJob && s.ownerStopJob === s.jobId) return null; // a person stopped it while it ran
    if (s.refusal && s.refusal.jobId === s.jobId) return null; // the limit of replaced releases is reached
    if (s.promoteRecovery?.gaveUp === jobKey(s) || !auto()) return null;
    const newest = rcPackets(packetsDir, jobsDir).sort((a, b) => (b.frozenAt ?? 0) - (a.frozenAt ?? 0))[0];
    if (newest?.id !== packet.id) return null;
    if (!act) { say(`would check on GitHub what the stopped ${step.name} did`); return null; }
    openPromoteRecovery(step, s, { now, delays, note });
  }
  const rec = s.promoteRecovery;
  if (s.status !== 'retry-wait' || !rec?.open || now < (s.nextAttemptAt ?? 0)) return null;
  if (!act) { say(`would check on GitHub what the stopped ${step.name} did`); return 'stop'; }

  const postpone = (reason) => {
    s.nextAttemptAt = now + POSTPONE_MS;
    if (rec.waiting !== reason) { rec.waiting = reason; s.reason = `${step.name} stopped; waiting: ${reason}`; note(step.name, s.reason); }
    say(`${step.name} recovery waits: ${reason}`);
    return 'stop';
  };
  const giveUp = (reason, final = true) => {
    rec.open = false;
    if (final) rec.gaveUp = jobKey(s);
    s.status = 'escalated';
    s.nextAttemptAt = 0;
    s.reason = `${step.name} needs a person: ${reason}. It stopped with: ${oneLine(rec.stopped)}`;
    note(step.name, s.reason);
    return 'person';
  };
  const replace = (kind, reason) => {
    rec.open = false;
    const done = s.jobId ? readJson(path.join(jobsDir, s.jobId, 'done.json')) : null;
    refuse(step, s, { exitCode: done?.exitCode ?? null }, rec.refused ? null : { kind, reason });
    if (s.status !== 'refused') return 'person'; // at the limit: the pull request stays for the person who looks
    const result = (options.close ?? closePromote)(packet, resolve);
    if (result?.error) note(step.name, `the promotion pull request of the replaced release was not closed (${oneLine(result.error)}); later releases wait until a person closes it`);
    else if (result?.closed?.length) note(step.name, `closed the replaced release's promotion pull request ${result.closed.join(', ')}; its branch is kept`);
    return 'stop';
  };
  const held = () => (fs.existsSync(path.join(dir, 'stop')) ? 'the packet has a stop file' : ownerStop({ rcslotDir, ciStore, packetsDir, now }));

  if (!rec.refused && !auto()) return giveUp('automatic releases are switched off', false);
  const hold = held();
  if (hold) return postpone(oneLine(hold));
  // The stopped run's own process must be gone. Only the worker is checked: its supervisor may be the very process running this pass.
  const job = s.jobId ? readJson(path.join(jobsDir, s.jobId, 'job.json')) : null;
  if (job?.childPid) {
    const starts = await (options.lookup ?? processStarts)([job.childPid]);
    if (!starts) return postpone('it is not known whether the stopped run has ended');
    const started = starts.get(job.childPid);
    const recorded = Date.parse(job.childStartedAt ?? '');
    if (Number.isFinite(started) && !(Math.abs(started - recorded) > 15_000)) return postpone('the stopped run is still ending');
  }

  const running = await (options.running ?? promoteRunning)(packet.rcCadence.sha);
  if (running !== false) return postpone(running ? 'its release script is still running' : 'it is not known whether its release script has ended');

  const answer = (options.probe ?? probePromote)(packet, resolve);
  const verdict = VERDICTS.has(answer?.verdict) ? answer.verdict : 'unreadable';
  const reason = oneLine(answer?.reason) || 'no reason given';
  // Asked again after the check: a stop or hold set meanwhile counts.
  const holdNow = held();
  if (holdNow) return postpone(oneLine(holdNow));

  // How long this answer has been seen, counted only while the factory was looking.
  const waited = (key) => {
    const last = rec[key];
    rec[key] = { ms: last ? last.ms + Math.min(Math.max(now - last.at, 0), LOOK_GAP_MS) : 0, at: now };
    return rec[key].ms;
  };
  if (verdict === 'unreadable') {
    if (waited('unreadable') > RECOVERY_MAX_AGE_MS) return giveUp(`GitHub could not be read for a day (${reason})`);
    return postpone(`GitHub's state could not be read (${reason})`);
  }
  delete rec.unreadable;
  if (verdict === 'person') return giveUp(reason);
  // A wait is never taken as a refusal or as too old at first sight: something may still land. It has its own limit of a day.
  if (verdict === 'wait') {
    if (waited('undecided') <= RECOVERY_MAX_AGE_MS) return postpone(reason);
    if (answer.mergedPull) return giveUp(`a day later still: ${reason}`);
    return replace('too-old', `it waited for a day (${reason})`);
  }
  delete rec.undecided;
  if (verdict !== 'merged') {
    if (rec.refused) return replace('refused', reason);
    if (verdict === 'red') return replace('red', reason);
    const frozen = Date.parse(packet.rcCadence.frozenAt ?? '');
    if (!(now - frozen <= RECOVERY_MAX_AGE_MS)) return replace('too-old', `it was frozen more than a day ago and is not in master (${reason})`);
  }
  const max = verdict === 'merged' ? MAX_REARMS_MERGED : MAX_REARMS;
  if (rec.count >= max) return giveUp(`it was continued ${rec.count} time(s) and stopped again (${reason})`);
  rec.count++;
  rec.open = false;
  delete rec.waiting;
  s.status = 'pending';
  s.nextAttemptAt = 0;
  s.reason = `continued by the factory (${rec.count} of ${max}): ${reason}`;
  note(step.name, s.reason);
  return 'launch';
}
