/** Does the disk cleanup really run (BL-1380)? The storage guard (scheduled task Unravis-StorageGuard, every 5 minutes) writes
 * maint/storage-state.json at each run. The watchdog only reads that file, starts the guard again when it stopped, and tells the owner when
 * that did not help. It never deletes anything and never decides what may be deleted: that stays with the guard.
 * Recovery is never assumed: only a newer state file written by a real run of the guard closes the problem. */
import fs from 'node:fs';
import path from 'node:path';
import { STORAGE_TASK } from './actions.mjs';

const MIN = 60_000;
export const STALE = 20 * MIN;
// The watchdog looks every 10 minutes, or skips one while a pass still runs. A longer gap means the PC slept or was off: the guard could not run either.
const GAP = 25 * MIN;
const AHEAD = 5 * MIN;
const POINTLESS = 6;
const RESULTS = ['none', 'ok', 'ineffective', 'failed'];
const LEVELS = ['ok', 'warn', 'critical'];

export const storageFile = (stateDir) => path.join(path.dirname(path.resolve(stateDir)), 'maint', 'storage-state.json');
const memoryFile = (stateDir) => path.join(stateDir, 'storage-watch.json');

/** { missing } | { bad: why } | { state }. A state that cannot be understood is never read as "all is well". */
export function readStorage(file) {
  let text;
  try { text = fs.readFileSync(file, 'utf8'); } catch (e) { return e.code === 'ENOENT' ? { missing: true } : { bad: 'cannot be read' }; }
  let s;
  try { s = JSON.parse(text.replace(/^\uFEFF/u, '')); } catch { return { bad: 'is not valid JSON' }; }
  if (s?.schema !== 1) return { bad: 'has a format this watchdog does not know' };
  const drives = s.drives && typeof s.drives === 'object' && !Array.isArray(s.drives) ? Object.entries(s.drives) : [];
  if (!Number.isFinite(Date.parse(s.ts)) || !drives.length || drives.some(([, d]) => !LEVELS.includes(d?.level)) || !RESULTS.includes(s.cleanup?.result) ||
      (s.cleanup.result === 'ineffective' && !Number.isInteger(s.cleanup.ineffectiveRuns))) return { bad: 'misses facts it must have' };
  return { state: s };
}

function readMemory(file) {
  try {
    const m = JSON.parse(fs.readFileSync(file, 'utf8'));
    return { seen: m?.seen === true, lastLook: Number.isFinite(m?.lastLook) ? m.lastLook : null, awakeSince: Number.isFinite(m?.awakeSince) ? m.awakeSince : null };
  } catch { return { seen: false, lastLook: null, awakeSince: null }; }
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
  const slept = memory.lastLook === null || now - memory.lastLook > GAP || now < memory.lastLook;
  const awakeSince = slept || memory.awakeSince === null ? now : memory.awakeSince;
  if (remember) fs.writeFileSync(memoryFile(stateDir), JSON.stringify({ seen: true, lastLook: now, awakeSince }) + '\n');

  if (read.missing) return stopped('Disk cleanup state file is gone', 2);
  if (read.bad) return stopped(`Disk cleanup state file ${read.bad}`, 2);
  const { ts, drives, cleanup } = read.state;
  const at = Date.parse(ts);
  if (at - now > AHEAD) return stopped('Disk cleanup state file has a time in the future', 2);
  // The guard gets the same 20 minutes after the PC woke up.
  if (now - Math.max(at, awakeSince) > STALE) return stopped(`Disk cleanup last ran ${minutes(now - at)} minutes ago; it runs every 5 minutes`, 1);
  if (now - at > STALE) return null;
  if (cleanup.result === 'failed') return stopped('The last disk cleanup failed', 2);
  const full = Object.entries(drives).filter(([, d]) => d.level === 'critical');
  if (cleanup.result === 'ineffective' && full.length && cleanup.ineffectiveRuns >= POINTLESS) {
    const names = full.map(([k, d]) => `drive ${k.replace(/[^A-Za-z]/gu, '').slice(0, 1)}: has ${gb(d.freeBytes)}`);
    return row('cleanup-ineffective', `Cleanup cannot free more: ${names.join(', ')}`, {
      openAfter: 1, suggestedAction: 'Another cleanup cannot help: the rest is protected or unknown data, so a person has to choose what may go.' });
  }
  return null;
}
