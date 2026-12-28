/** Does the disk cleanup really run (BL-1380)? The storage guard (scheduled task Unravis-StorageGuard, every 5 minutes) writes
 * maint/storage-state.json at each run. The watchdog only reads that file, starts the guard again when it stopped, and tells the owner when
 * that did not help. It never deletes anything and never decides what may be deleted: that stays with the guard.
 * Recovery is never assumed: only a newer state file closes a stopped guard, and only a finished cleanup closes a cleanup problem. Sleep closes nothing. */
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { STORAGE_TASK } from './actions.mjs';

const MIN = 60_000;
export const STALE = 20 * MIN;
// The guard cleans at least once an hour. Its readings can go on while every cleanup is cut off, so that is measured on its own.
export const UNFINISHED = 150 * MIN;
// The watchdog looks every 10 minutes, or skips one while a pass still runs. A longer gap means the PC slept or was off: the guard could not run either.
const GAP = 25 * MIN;
// Synchronous on purpose: a failed write must be seen here, where the ages can still be corrected.
function writeMemory(file, value) {
  const temporary = `${file}.${process.pid}.tmp`;
  try {
    fs.writeFileSync(temporary, JSON.stringify(value) + '\n');
    fs.renameSync(temporary, file);
  } catch (error) {
    fs.rmSync(temporary, { force: true });
    throw error;
  }
}
const AHEAD = 5 * MIN;
const POINTLESS = 6;
const CALM = 2;
const MAX_BYTES = 1024 * 1024;
const RESULTS = ['none', 'ok', 'ineffective', 'failed'];
const LEVELS = ['ok', 'warn', 'critical'];

// What Housekeeping.ps1 -Install copies: installed name, source under tools/.
const INSTALLED = [['Housekeeping.ps1', 'maint/Housekeeping.ps1'], ['Clean-Scratch.ps1', 'maint/Clean-Scratch.ps1'], ['StorageGuard.ps1', 'maint/StorageGuard.ps1'],
  ['HiddenTask.ps1', 'factory/tasklog/HiddenTask.ps1'], ['ci/docker-owner.mjs', 'ci/docker-owner.mjs'], ['factory/dashboard/peer.mjs', 'factory/dashboard/peer.mjs']];
const bytes = (file) => { try { return fs.readFileSync(file); } catch { return null; } };

// Is this file an earlier version of what the runtime has now? Only then may it be replaced: a copy that was changed by hand, or that is newer than
// the runtime, was never in its history. Git compares the content (line endings are its business). No answer from git means no.
export function wasInRuntime(runtimeDir, source, file) {
  const git = (...args) => execFileSync('git', ['-C', runtimeDir, ...args], { encoding: 'utf8', windowsHide: true, timeout: 15_000, stdio: ['ignore', 'pipe', 'ignore'], maxBuffer: 16 * MAX_BYTES });
  try {
    const id = git('hash-object', `--path=tools/${source}`, '--', file).trim();
    return id !== '' && git('log', '--format=', '--raw', '--no-abbrev', '-m', 'HEAD', '--', `tools/${source}`).includes(id);
  } catch { return false; }
}

/** One row when the installed cleanup is not the one in the runtime (develop), else null (BL-1650). A merged fix used to reach the PC only when a
 * person ran the installer. Not installed at all, or a runtime without the scripts, is not this problem. */
export function maintRow(stateDir, runtimeDir, known = wasInRuntime) {
  const installed = path.dirname(storageFile(stateDir));
  if (!bytes(path.join(installed, 'Housekeeping.ps1'))) return null;
  const pairs = INSTALLED.map(([name, source]) => [name, bytes(path.join(installed, name)), bytes(path.join(runtimeDir, 'tools', source))]);
  if (pairs.some(([, , source]) => !source)) return null;
  const old = pairs.filter(([, have, source]) => !have?.equals(source)).map(([name]) => name);
  if (!old.length) return null;
  const foreign = pairs.filter(([name, have, source]) => have && !have.equals(source) && !known(runtimeDir, INSTALLED.find(([n]) => n === name)[1], path.join(installed, name))).map(([name]) => name);
  if (foreign.length) return { id: 'task:storage-install', kind: 'task', subject: { name: 'Unravis-Housekeeping' }, class: 'cleanup-changed',
    evidence: [`the installed disk cleanup was changed by hand or is newer than the merged one (${foreign.join(', ')}), so it is not replaced`],
    suggestedAction: 'merge the change, or run Housekeeping.ps1 -Install from the runtime to drop it' };
  return { id: 'task:storage-install', kind: 'task', subject: { name: 'Unravis-Housekeeping' }, class: 'cleanup-outdated',
    evidence: [`the installed disk cleanup is older than the merged one (${old.join(', ')})`],
    suggestedAction: 'the watchdog runs Housekeeping.ps1 -Install from the runtime and compares the files again',
    exhaustedAction: 'The installed disk cleanup still differs after 3 installs; the old copy keeps working. watchdog.log in the factory folder says why a start failed, logs/cleanup-install.log what the installer said.' };
}

export const storageFile = (stateDir) => path.join(path.dirname(path.resolve(stateDir)), 'maint', 'storage-state.json');
const memoryFile = (stateDir) => path.join(stateDir, 'storage-watch.json');

/** { missing } | { bad: why } | { state }. A state that cannot be understood is never read as "all is well". */
export function readStorage(file) {
  let text;
  try {
    if (fs.statSync(file).size > MAX_BYTES) return { bad: 'is far too large' };
    text = fs.readFileSync(file, 'utf8');
  } catch (e) { return e.code === 'ENOENT' ? { missing: true } : { bad: 'cannot be read' }; }
  let s;
  try { s = JSON.parse(text.replace(/^\uFEFF/u, '')); } catch { return { bad: 'is not valid JSON' }; }
  if (s?.schema !== 1) return { bad: 'has a format this watchdog does not know' };
  const drives = s.drives && typeof s.drives === 'object' && !Array.isArray(s.drives) ? Object.entries(s.drives) : [];
  if (!Number.isFinite(Date.parse(s.ts)) || !drives.length || drives.some(([, d]) => !LEVELS.includes(d?.level)) || !RESULTS.includes(s.cleanup?.result) ||
      (s.cleanup.result === 'ineffective' && !Number.isInteger(s.cleanup.ineffectiveRuns))) return { bad: 'misses facts it must have' };
  return { state: s };
}

const count = (n) => (Number.isFinite(n) && n >= 0 ? n : 0);
/** idle, unfinished: how long the PC was awake since the guard last wrote, and since a cleanup last finished. hold: a problem that is not solved yet. */
function readMemory(file) {
  let m = null;
  // A damaged memory still proves that the guard was installed.
  try { m = JSON.parse(fs.readFileSync(file, 'utf8')); } catch (e) { if (e.code === 'ENOENT') return { seen: false, lastLook: null, idle: 0, unfinished: 0, hold: null, calm: 0 }; }
  return { seen: true, lastLook: Number.isFinite(m?.lastLook) ? m.lastLook : null, ts: m?.ts, ended: m?.ended, idle: count(m?.idle), unfinished: count(m?.unfinished),
    hold: ['failed', 'full'].includes(m?.hold) ? m.hold : null, calm: count(m?.calm) };
}

const minutes = (ms) => Math.max(0, Math.round(ms / MIN));
const gb = (bytes) => (Number.isFinite(bytes) ? `${Math.round(bytes / 2 ** 30)} GB free` : 'too little space');
const row = (classification, evidence, extra) => ({ id: 'task:storage-cleanup', kind: 'task', subject: { name: STORAGE_TASK }, class: classification, evidence: [evidence], ...extra });
const stopped = (evidence, openAfter) => row('cleanup-stopped', evidence, { openAfter,
  suggestedAction: `the watchdog starts scheduled task ${STORAGE_TASK} and waits for a new state file from it`,
  exhaustedAction: `Disk cleanup still does not work after 3 starts of ${STORAGE_TASK}: look at its last result in Task Scheduler and at maint/storage-state.json.` });

/** One row for the watchdog, or null when cleanup works or is not installed on this PC yet. `remember` false = a dry run: nothing is written. */
export function storageRow(stateDir, now, { remember = true } = {}) {
  const memory = readMemory(memoryFile(stateDir));
  const read = readStorage(storageFile(stateDir));
  // Not installed yet. Once a state file was there, its absence is a failure like any other.
  if (read.missing && !memory.seen) return null;
  const awake = memory.lastLook === null || now - memory.lastLook > GAP || now < memory.lastLook ? 0 : now - memory.lastLook;
  const next = { ...memory, seen: true, lastLook: now };
  const at = Date.parse(read.state?.ts);
  const ended = Date.parse(read.state?.cleanup.endedAt);
  if (read.state) {
    const { ts, cleanup } = read.state;
    // Compared as times: the guard drops a trailing zero when it saves the same time again.
    const finished = (Date.parse(memory.ended) || 0) !== (ended || 0);
    next.ts = ts;
    next.ended = cleanup.endedAt ?? null;
    next.idle = Math.min((memory.ts === ts ? memory.idle : 0) + awake, Math.max(0, now - at));
    next.unfinished = (finished ? 0 : memory.unfinished) + awake;
    settle(next, read.state, finished);
  }
  if (remember) {
    // Without a memory the time asleep cannot be told apart: count all of it. A needless start of the guard is harmless, silence is not.
    try { writeMemory(memoryFile(stateDir), next); } catch {
      next.idle = now - at;
      if (Number.isFinite(ended)) next.unfinished = now - ended;
    }
  }

  if (read.missing) return stopped('Disk cleanup state file is gone', 2);
  if (read.bad) return stopped(`Disk cleanup state file ${read.bad}`, 2);
  if (at - now > AHEAD) return stopped('Disk cleanup state file has a time in the future', 2);
  if (next.idle > STALE) return stopped(`Disk cleanup last ran ${minutes(now - at)} minutes ago; it runs every 5 minutes`, 1);
  if (next.unfinished > UNFINISHED) return stopped('The storage guard runs, but no disk cleanup has finished for hours', 1);
  if (next.hold === 'full') {
    const names = Object.entries(read.state.drives).filter(([, d]) => d.level !== 'ok').map(([k, d]) => `drive ${k.replace(/[^A-Za-z]/gu, '').slice(0, 1)}: has ${gb(d.freeBytes)}`);
    return row('cleanup-ineffective', `Cleanup cannot free more: ${names.join(', ')}`, {
      openAfter: 1, suggestedAction: 'Another cleanup cannot help: the rest is protected or unknown data, so a person has to choose what may go.' });
  }
  // Between two failures a cleanup may free a little. That is no recovery, but it is no reason for another start either.
  if (next.hold === 'failed') return { ...stopped('Disk cleanup keeps failing', 2), waiting: read.state.cleanup.result !== 'failed' };
  return null;
}

/** What is still wrong after the last cleanup. A drive that moves around its limit, or a cleanup that fails every other time, stays one problem. */
function settle(next, { drives, cleanup }, finished) {
  const levels = Object.values(drives).map((d) => d.level);
  if (cleanup.result === 'ok' || cleanup.result === 'none') next.hold = null;
  else if (next.hold === 'full' && levels.some((l) => l !== 'ok')) return;
  else if (cleanup.result === 'ineffective' && levels.includes('critical') && cleanup.ineffectiveRuns >= POINTLESS) next.hold = 'full';
  else if (cleanup.result === 'failed') { next.hold = 'failed'; next.calm = 0; }
  else if (next.hold === 'full') next.hold = null;
  else if (next.hold === 'failed' && finished && ++next.calm >= CALM) next.hold = null;
}
