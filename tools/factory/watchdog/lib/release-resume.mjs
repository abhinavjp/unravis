// Interrupted RC release: a read-only detector and a launcher. No AI, no polling by a person.
//
// The release machinery (tools/release/Release.ps1) is the single source of truth. This module only READS its files in the
// release data directory. When a run was cut off, the watchdog starts the scheduled task Unravis-ReleaseResume (like any other
// recovery); the task runs resume-release.mjs, which starts the same command a person would type again:
//   pwsh -NoProfile -NonInteractive -File tools/release/Release.ps1 -Channel rc -Version <v> -Yes
// Release.ps1 itself continues at the stage after the last one that finished (state.json), takes over its own stale locks and
// fetches the signing passphrase from Proton Pass by the reference it kept in state.json. Nothing secret is read, passed or logged here.
// (A task of its own, not a child of the watchdog task: that one has a 15-minute limit and a release runs for hours.)
//
// Files read (all in the release data dir, see Get-ReleaseDataDir in ReleaseLib.ps1):
//   state.json       { version, stage (last finished stage), status running|stopped|done|withdrawn|withdraw-pending, reason, updated }
//   run.lock         held (FileShare.None) by the running release process for as long as it lives
//   release.lock     held by the bootstrap that started it
//   lock-info.json   { pid, started, ... } of the bootstrap; removed on a clean exit, left behind by a crash or restart
//   logs/run-*.log   the run's own log, flushed per line: the best "last sign of life"
//   no-auto-resume   optional file the owner can create to stop automatic resuming (the watchdog then only reports)
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export const RESUME_TASK = 'Unravis-ReleaseResume';
// Release.ps1's $order. A test compares this list with the script so the two cannot drift apart.
export const STAGES = ['Preflight', 'Tag', 'Wait', 'Sign', 'Publish', 'Feed', 'Verify'];
const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
// No sign of life for this long, and nobody holding the locks: the run was cut off (restart, killed shell, ended session).
export const HEARTBEAT_STALE = 10 * MINUTE;
// An interruption older than this is not resumed by itself: somebody should confirm the release is still wanted.
export const MAX_RESUME_AGE = 24 * HOUR;
// A release that stopped by itself with a reason ('stopped') is reported for this long, then left to the dashboard.
const REPORT_STOPPED_FOR = 72 * HOUR;
export const RC_VERSION = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)-rc\.(0|[1-9]\d*)$/u;
const STABLE_VERSION = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/u;

export function defaultReleaseData(env = process.env, platform = process.platform) {
  if (env.UNRAVIS_RELEASE_DATA) return path.resolve(env.UNRAVIS_RELEASE_DATA);
  if (platform === 'win32') {
    const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
    return path.join(local, 'Unravis', 'release');
  }
  return path.join(os.homedir(), '.local', 'share', 'unravis-release');
}

// Text that came from a file is shown to people: printable characters only, cut short.
const safe = (text, max = 160) => {
  const clean = String(text ?? '').replace(/[^\p{L}\p{N} ._:@/+\-]/gu, '?');
  return clean.length > max ? clean.slice(0, max) + '...' : clean;
};

const mtime = (file) => {
  try { return fs.statSync(file).mtimeMs; } catch { return 0; }
};

function readJsonFile(file) {
  let text;
  try {
    text = fs.readFileSync(file, 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') return { missing: true };
    return { error: `cannot be read (${error.code ?? 'error'})` };
  }
  try {
    return { value: JSON.parse(text.replace(/^\uFEFF/u, '')) };
  } catch {
    return { error: 'is not valid JSON' };
  }
}

// True when another process has the file open without sharing (Release.ps1 opens its locks with FileShare.None). Windows reports that as a
// sharing violation; where the OS has no such rule this reads false and the pid check below is what remains.
export function lockHeld(file) {
  let fd;
  try {
    fd = fs.openSync(file, 'r');
  } catch (error) {
    return error.code !== 'ENOENT' && ['EBUSY', 'EPERM', 'EACCES'].includes(error.code);
  }
  fs.closeSync(fd);
  return false;
}

const FILETIME_EPOCH = 11644473600000n;
export const fileTimeToMs = (value) => Number(BigInt(value) / 10000n - FILETIME_EPOCH);

// The bootstrap's pid and start time from lock-info.json, for the caller to look the process up (the watchdog does one lookup for all).
export function readLockInfo(dataDir) {
  const { value } = readJsonFile(path.join(dataDir, 'lock-info.json'));
  const started = Date.parse(value?.started);
  return Number.isSafeInteger(value?.pid) && value.pid > 0 && Number.isFinite(started) ? { pid: value.pid, started } : null;
}

// Last sign of life: the newest of state.json (its own `updated` and file time), lock-info.json and the run logs.
export function lastSignOfLife(dataDir, state) {
  let latest = Math.max(mtime(path.join(dataDir, 'state.json')), mtime(path.join(dataDir, 'lock-info.json')));
  const updated = Date.parse(state?.updated);
  if (Number.isFinite(updated)) latest = Math.max(latest, updated);
  try {
    for (const entry of fs.readdirSync(path.join(dataDir, 'logs'), { withFileTypes: true })) {
      if (entry.isFile() && /^run-.*\.log$/u.test(entry.name)) latest = Math.max(latest, mtime(path.join(dataDir, 'logs', entry.name)));
    }
  } catch { /* no logs folder yet */ }
  return latest;
}

// A checked-out copy of the release tools to run the bootstrap from. Release.ps1 pins a commit of master by itself and re-runs the
// script of THAT commit from a private worktree for everything that matters (keys, signing); only the small bootstrap runs from this
// copy, and it dot-sources ReleaseLib.ps1 and ProtonPass.ps1. So the copy must be exactly master's tools/release: the tree at its HEAD
// equals origin/master's, and nothing there is modified or untracked. The first such worktree of the repository wins, a worktree on
// `master` first. (This PC's own `master` can lag far behind origin/master, so the branch name alone is not enough.) `start` is any
// folder inside the repository (the installer passes the main checkout); no path is written down anywhere. `fetch` refreshes
// origin/master first (the launcher does; the watchdog reads the refs as they are).
export function findMasterWorktree(start, { run = spawnSync, fetch = false } = {}) {
  const git = (cwd, args, extra = {}) => run('git', ['-C', cwd, ...args], { encoding: 'utf8', timeout: 30_000, windowsHide: true, ...extra });
  if (fetch) git(start, ['fetch', '--quiet', 'origin', 'master']);
  const listed = git(start, ['worktree', 'list', '--porcelain']);
  if (listed.status !== 0 || typeof listed.stdout !== 'string') return null;
  const trees = [];
  for (const block of listed.stdout.split(/\r?\n\r?\n/u)) {
    const lines = block.split(/\r?\n/u);
    const tree = lines.find((line) => line.startsWith('worktree '))?.slice(9);
    const head = lines.find((line) => line.startsWith('HEAD '))?.slice(5);
    if (!tree || !/^[0-9a-f]{40,64}$/u.test(head ?? '') || lines.includes('prunable') || lines.some((line) => line.startsWith('prunable'))) continue;
    trees.push({ tree, head, master: lines.includes('branch refs/heads/master') });
  }
  trees.sort((a, b) => Number(b.master) - Number(a.master));
  const want = git(start, ['rev-parse', '--verify', '--quiet', 'origin/master:tools/release']);
  if (want.status !== 0) return null;
  // One git call answers for every worktree: what is tools/release at each HEAD?
  const have = git(start, ['cat-file', '--batch-check'], { input: trees.map((entry) => `${entry.head}:tools/release\n`).join('') });
  if (have.status !== 0 || typeof have.stdout !== 'string') return null;
  const answers = have.stdout.split(/\r?\n/u);
  for (const [index, entry] of trees.entries()) {
    if (answers[index]?.split(' ')[0] !== want.stdout.trim()) continue;
    if (!fs.existsSync(path.join(entry.tree, 'tools', 'release', 'Release.ps1'))) continue;
    const same = git(entry.tree, ['diff', '--quiet', 'origin/master', '--', 'tools/release']);
    const dirty = git(entry.tree, ['status', '--porcelain', '--untracked-files=all', '--', 'tools/release']);
    if (same.status === 0 && dirty.status === 0 && dirty.stdout.trim() === '') return entry.tree;
  }
  return null;
}

function holdFile(dataDir) { return path.join(dataDir, 'no-auto-resume'); }

// Decides what the release files say. Pure apart from reading files and the injected probes:
//   probes.lockHeld(file) -> boolean         probes.holderAlive({ pid, started }) -> boolean   probes.findRepo() -> folder | null
//   probes.retried({ version, stoppedAt }) -> boolean: automation began a newer attempt at this rc after it stopped, and is still on it (BL-1388)
// Returns { rows, inProgress }. `inProgress` means a release is (or may just have been) running: the caller must keep any open
// episode for it exactly as it is (neither close it nor count an attempt).
export function detectRelease({ dataDir, now, probes = {}, testScript = null }) {
  const held = probes.lockHeld ?? lockHeld;
  const read = readJsonFile(path.join(dataDir, 'state.json'));
  if (read.missing) return { rows: [], inProgress: false };
  const person = (id, reason, extra = {}) => ({
    id: `release:${id}`, kind: 'release', subject: { name: 'release', version: extra.version ?? null }, class: 'release-needs-person',
    reason, evidence: [reason], suggestedAction: extra.action ?? 'A person must look at this release (Release.ps1 -Status).', activityAgeMinutes: null,
  });
  if (read.error || read.value === null || typeof read.value !== 'object' || Array.isArray(read.value)) {
    const reason = `release state.json ${read.error ?? 'is not an object'}; nothing was resumed`;
    return { rows: [person('state', reason, { action: 'Run: pwsh tools/release/Release.ps1 -Status, then fix or remove state.json in the release data folder.' })], inProgress: false };
  }
  const state = read.value;
  const version = typeof state.version === 'string' ? state.version : '';
  const status = typeof state.status === 'string' ? state.status : '';
  const stage = typeof state.stage === 'string' ? state.stage : '';
  if (!RC_VERSION.test(version) && !STABLE_VERSION.test(version)) {
    return { rows: [person('state', `release state.json has no usable version (${safe(version, 40) || 'none'}); nothing was resumed`)], inProgress: false };
  }
  if (status === 'done' || status === 'withdrawn') return { rows: [], inProgress: false };
  const at = Date.parse(state.updated);
  const last = lastSignOfLife(dataDir, state);
  const age = now - last;
  const ageText = `${Math.floor(age / MINUTE)} min`;
  const command = `pwsh tools/release/Release.ps1 -Channel ${RC_VERSION.test(version) ? 'rc' : 'stable'} -Version ${version} -Yes`;

  // withdraw-pending: the verify did not pass and the withdraw is not finished. Re-running it only withdraws (Release.ps1 never verifies
  // that release again), which is what the first run does by itself with -Yes, so it is resumed like a cut-off run. It is never aged out.
  const withdrawing = status === 'withdraw-pending';
  // Stopped by itself with a reason (Fail in Release.ps1): that is a decision for a person, not an interruption.
  if (status !== 'running' && !withdrawing) {
    if (Number.isFinite(at) && now - at > REPORT_STOPPED_FOR) return { rows: [], inProgress: false };
    // A plain stop that a newer attempt already took over needs nobody now. `inProgress` keeps the episode (its age and counts), so the row
    // comes back as the same problem, not as a new notification, when that attempt ends without this release.
    if (status === 'stopped' && RC_VERSION.test(version) && Number.isFinite(at) && probes.retried?.({ version, stoppedAt: at })) return { rows: [], inProgress: true };
    const why = safe(state.reason, 200);
    return {
      rows: [person(version, `release ${version} stopped at stage ${safe(stage, 20) || 'start'} (${safe(status, 30) || 'no status'})${why ? `: ${why}` : ''}; it is not resumed by itself`, {
        version, action: `Fix the cause, then run: ${command}`,
      })],
      inProgress: false,
    };
  }
  if (age < HEARTBEAT_STALE) return { rows: [], inProgress: true };   // fresh: running now, or only just cut off

  // Stale. Is anything holding the release? (Both locks are probed; a killed bootstrap can leave its run alive.)
  const live = held(path.join(dataDir, 'run.lock')) || held(path.join(dataDir, 'release.lock')) ||
    (probes.holderAlive ? probes.holderAlive(readLockInfo(dataDir)) : false);
  if (live) return { rows: [], inProgress: true };

  const base = withdrawing
    ? `release ${version}: its verify did not pass and the withdraw is not finished (no sign of life for ${ageText}, nothing holds its locks)`
    : `release ${version} was cut off at stage ${safe(stage, 20) || 'start'} (no sign of life for ${ageText}, nothing holds its locks)`;
  const channelRc = RC_VERSION.test(version);
  const needs = (reason, action) => ({ rows: [person(version, `${base}; ${reason}`, { version, action })], inProgress: false });
  if (!channelRc) return needs('a stable release is never resumed by itself', `A person must decide, then run: ${command}`);
  if (fs.existsSync(holdFile(dataDir))) return needs('automatic resuming is switched off (the no-auto-resume file exists)', `Delete ${holdFile(dataDir)} to allow it, or run: ${command}`);
  if (stage !== '' && !STAGES.includes(stage)) return needs(`its last finished stage "${safe(stage, 20)}" is not a known stage`, `A person must look: pwsh tools/release/Release.ps1 -Status`);
  if (!withdrawing && stage === STAGES.at(-1)) return needs('every stage finished but it was never marked done', `A person must look: pwsh tools/release/Release.ps1 -Status`);
  if (!Number.isFinite(at) || now - at > MAX_RESUME_AGE) {
    return needs('it has been cut off for more than 24 hours, so a person should confirm it is still wanted', `If it is, run: ${command}`);
  }
  const next = withdrawing ? 'Verify' : STAGES[STAGES.indexOf(stage) + 1];
  const repo = testScript ? path.dirname(testScript) : (probes.findRepo ?? (() => null))();
  if (!repo) return needs('the checked-out master worktree could not be found', `Run from the master checkout: ${command}`);
  const release = {
    resume: true, version, channel: 'rc', dataDir, lastStage: stage || null, nextStage: next, repo,
    script: testScript ?? path.join(repo, 'tools', 'release', 'Release.ps1'),
  };
  return {
    rows: [{
      id: `release:${version}`, kind: 'release', subject: { name: 'release', version, stage: stage || null, channel: 'rc' },
      class: 'interrupted-release', reason: base, evidence: [base, withdrawing ? 'the next run only withdraws the release' : `the next stage to run is ${next}`],
      suggestedAction: `Automatic resume (up to 3 tries). By hand: ${command}`,
      exhaustedAction: `Automatic resume was tried 3 times and the release is still cut off. Run: ${command}`,
      activityAgeMinutes: Math.floor(age / MINUTE), openAfter: 1, release,
    }],
    inProgress: false,
  };
}

function findPwsh(env = process.env) {
  if (env.PWSH) return env.PWSH;
  const names = process.platform === 'win32' ? ['pwsh.exe'] : ['pwsh'];
  const fixed = process.platform === 'win32' && env.ProgramFiles ? [path.join(env.ProgramFiles, 'PowerShell', '7', 'pwsh.exe')] : [];
  const onPath = (env.PATH ?? env.Path ?? '').split(path.delimiter).filter(Boolean).flatMap((dir) => names.map((name) => path.join(dir, name)));
  // A Store alias (WindowsApps\pwsh.exe) cannot be stat'ed as a file but starts fine by name, so the bare name is the last resort.
  return [...fixed, ...onPath].find((file) => { try { return fs.statSync(file).isFile(); } catch { return false; } }) ?? names[0];
}

// True when the release's own locks are held by a process (a release is running).
export const releaseHeld = (dataDir, probes = {}) => {
  const held = probes.lockHeld ?? lockHeld;
  return held(path.join(dataDir, 'run.lock')) || held(path.join(dataDir, 'release.lock'));
};

const note = (dataDir, entry) => {
  try {
    const logDir = path.join(dataDir, 'logs');
    fs.mkdirSync(logDir, { recursive: true });
    fs.appendFileSync(path.join(logDir, 'auto-resume.log'), JSON.stringify(entry) + '\n');
  } catch { /* the note is a courtesy */ }
};

// The body of the scheduled task. Looks at the release files again (so a stale start, or a manual start of the task, can do no harm),
// refuses while anything holds the release, then runs Release.ps1 and waits for it. It has no console and no output of its own:
// Release.ps1 keeps its own redacted run log in <data>\logs, and only a short note goes to <data>\logs\auto-resume.log.
export async function runResume({ dataDir, repoHint, now = Date.now(), probes = {}, testScript = null, env = process.env, run = spawn }) {
  const found = detectRelease({ dataDir, now, testScript, probes: { findRepo: () => findMasterWorktree(repoHint, { fetch: true }), ...probes } });
  const row = found.rows.find((candidate) => candidate.class === 'interrupted-release');
  if (!row) {
    const reason = found.inProgress ? 'a release is running, or was cut off only minutes ago'
      : found.rows[0] ? `needs a person: ${found.rows[0].reason}` : 'no interrupted release';
    return { started: false, reason };
  }
  const release = row.release;
  if (releaseHeld(dataDir, probes)) return { started: false, reason: 'a release already runs' };
  const exe = probes.pwsh ?? findPwsh(env);
  const args = ['-NoProfile', '-NonInteractive', '-File', release.script, '-Channel', 'rc', '-Version', release.version, '-Yes'];
  const childEnv = { ...env, UNRAVIS_RELEASE_DATA: dataDir, UNRAVIS_RELEASE_REQUESTER: 'auto-resume' };
  delete childEnv.UNRAVIS_KEY_PASSPHRASE;
  const child = run(exe, args, { cwd: release.repo, windowsHide: true, stdio: 'ignore', env: childEnv });
  const outcome = await new Promise((resolve) => {
    child.once('error', (error) => resolve({ started: false, reason: `could not start: ${error.code ?? 'error'}` }));
    child.once('spawn', () => note(dataDir, { at: new Date(now).toISOString(), version: release.version, from: release.nextStage, pid: child.pid }));
    child.once('exit', (code, signal) => resolve({ started: true, version: release.version, exitCode: code ?? (signal ? 1 : 0) }));
  });
  note(dataDir, { at: new Date().toISOString(), version: release.version, ...(outcome.started ? { exitCode: outcome.exitCode } : { failed: outcome.reason }) });
  return outcome;
}
