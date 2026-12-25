import fs from 'node:fs';
import { randomUUID } from 'node:crypto';
import { setTimeout } from 'node:timers/promises';
import { FactoryError } from '../../lib/cli-util.mjs';
import { iso, problemClasses } from './classify.mjs';
import { MINUTE } from './signals.mjs';
import { readTail } from './transcript-tail.mjs';

export const ATTEMPT_DELAYS = [5, 15, 45].map((minutes) => minutes * MINUTE);
// Under the 10 minutes between two watchdog passes, so a lock left by one pass never costs the next one.
const STALE_LOCK = 9 * MINUTE;
const STALE_TAKEOVER = MINUTE;
const LOG_BYTES = 32 * 1024;
const validTime = (value) => Number.isFinite(value) && Math.abs(value) <= 8.64e15;
const counter = (value) => Number.isSafeInteger(value) && value >= 0;

const BUSY = ['EPERM', 'EBUSY', 'EACCES'];
// Windows refuses a file for a moment while its delete is not finished, or while a virus scanner reads it. A refusal that lasts is thrown.
async function patient(action, tries = 40) {
  for (let left = tries; ; left--) {
    try { return action(); } catch (error) { if (!left || !BUSY.includes(error.code)) throw error; }
    await setTimeout(25);
  }
}

export async function atomicWrite(file, text) {
  const temp = `${file}.${randomUUID()}.tmp`;
  const fd = fs.openSync(temp, 'wx');
  try {
    try { fs.writeFileSync(fd, text); } finally { fs.closeSync(fd); }
    for (const wait of [10, 25, 50, 0]) {
      try {
        fs.renameSync(temp, file);
        return;
      } catch (error) {
        if (!wait || !BUSY.includes(error.code)) throw error;
        await setTimeout(wait);
      }
    }
  } finally {
    fs.rmSync(temp, { force: true });
  }
}

export async function withWatchdogLock(file, run) {
  const lock = file + '.lock';
  const owner = JSON.stringify({ pid: process.pid, time: Date.now() });
  for (let attempt = 0; ; attempt++) {
    try {
      const fd = await patient(() => fs.openSync(lock, 'wx'));
      try {
        try { fs.writeFileSync(fd, owner); } finally { fs.closeSync(fd); }
      } catch (error) {
        await patient(() => fs.unlinkSync(lock));
        throw error;
      }
      break;
    } catch (error) {
      if (error.code !== 'EEXIST') throw error;
      const info = fs.lstatSync(lock, { throwIfNoEntry: false });
      if (attempt === 1 || (info && !info.isFile())) return null;
      if (info) {
        try {
          if (!await abandoned(lock) || !await removeAbandoned(lock)) return null;
        } catch (error) { if (error.code !== 'ENOENT') throw error; }
      }
    }
  }
  try {
    return await run();
  } finally {
    try {
      await patient(() => { if (fs.readFileSync(lock, 'utf8') === owner) fs.unlinkSync(lock); });
    } catch (error) {
      if (error.code !== 'ENOENT') throw error;
    }
  }
}

async function abandoned(lock) {
  const content = await patient(() => fs.readFileSync(lock, 'utf8'));
  const created = lockTime(content) ?? fs.lstatSync(lock).mtimeMs;
  return Date.now() - created > STALE_LOCK || holderGone(content);
}

// One process at a time may remove an abandoned lock, and it looks again first. Otherwise a second one that looked earlier
// deletes the lock the first has just taken, and both run. False: another process is busy with it, so this one stands back.
async function removeAbandoned(lock) {
  const guard = `${lock}.takeover`;
  try {
    fs.closeSync(await patient(() => fs.openSync(guard, 'wx')));
  } catch (error) {
    if (error.code !== 'EEXIST') throw error;
    // Left by a process that died in these few milliseconds: cleared for the next try, not used by this one.
    // Clearing it can itself race, but only when a takeover was cut off and several processes then arrive in the same instant.
    const info = fs.lstatSync(guard, { throwIfNoEntry: false });
    if (info?.isFile() && Date.now() - info.mtimeMs > STALE_TAKEOVER) fs.rmSync(guard, { force: true });
    return false;
  }
  try {
    if (!await abandoned(lock)) return false;
    await patient(() => fs.unlinkSync(lock));
    return true;
  } finally {
    await patient(() => fs.rmSync(guard, { force: true }));
  }
}

// A pass that ran out of time ends itself without giving the lock back. The next pass must not wait for the lock to get old.
// Only a certain "no such process" counts: an unreadable lock, a refused question or a reused pid keeps the 9 minute wait.
function holderGone(content) {
  if (lockTime(content) === null) return false;
  const { pid } = JSON.parse(content);
  if (pid < 1) return false;
  try { process.kill(pid, 0); return false; } catch (error) { return error.code === 'ESRCH'; }
}

function lockTime(content) {
  try {
    const { pid, time } = JSON.parse(content);
    return counter(pid) && validTime(time) ? time : null;
  } catch {
    return null;
  }
}

const fresh = () => ({ schema: 1, subjects: {}, history: [] });

function validState(state) {
  if (state?.schema !== 1 || !state.subjects || typeof state.subjects !== 'object' ||
      Array.isArray(state.subjects) || !Array.isArray(state.history)) return false;
  return Object.values(state.subjects).every((entry) => problemClasses.has(entry?.class) &&
    [entry.firstSeen, entry.lastSeen, entry.nextAttemptAt, entry.nextEscalationAt].every(validTime) &&
    [entry.lastAttemptAt, entry.lastEscalatedAt].every((time) => time === null || validTime(time)) &&
    [entry.consecutive, entry.attempts, entry.escalations, entry.unknownRuns].every(counter));
}

// An invalid state file is moved to <file>.bad (replacing an older one) and the run starts fresh.
export function readState(file) {
  let text;
  try {
    text = fs.readFileSync(file, 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') return { state: fresh(), quarantined: null };
    throw new FactoryError('Unreadable watchdog state');
  }
  try {
    const state = JSON.parse(text);
    if (validState(state)) return { state, quarantined: null };
  } catch { /* Fall through to quarantine. */ }
  const bad = file + '.bad';
  try {
    fs.rmSync(bad, { force: true });
    fs.renameSync(file, bad);
  } catch {
    throw new FactoryError('Unreadable watchdog state could not be set aside');
  }
  return { state: fresh(), quarantined: bad };
}

const subjectKind = (id) => id === 'hub' ? 'hub' : id.slice(0, id.indexOf(':'));

// unknownKinds lists subject kinds whose probe failed: their previous entries are kept as they were.
export function updateEpisodes(state, rows, now, unknownKinds = new Set()) {
  const subjects = {};
  const open = [];
  for (const row of rows) {
    if (!problemClasses.has(row.class) || Object.hasOwn(subjects, row.id)) continue;
    const previous = state.subjects[row.id];
    const entry = previous?.class === row.class ? { ...previous } : {
      class: row.class, firstSeen: now, consecutive: 0, attempts: 0, lastAttemptAt: null,
      nextAttemptAt: now, escalations: 0, lastEscalatedAt: null, nextEscalationAt: now, unknownRuns: 0,
    };
    entry.lastSeen = now;
    entry.consecutive++;
    subjects[row.id] = entry;
    if (row.class === 'hub-unreachable') entry.unknownRuns++;
    // A row may say it is already confirmed (openAfter): an interrupted release has waited out its own 10-minute sign-of-life window.
    if (entry.consecutive < (row.openAfter ?? (row.class === 'hub-unreachable' ? 3 : 2))) continue;
    if (now >= entry.nextEscalationAt || entry.escalations === 0) {
      entry.nextEscalationAt = now + Math.min(360, 30 * 2 ** entry.escalations) * MINUTE;
      entry.escalations++;
      entry.lastEscalatedAt = now;
    }
    open.push({ row, entry });
  }
  const history = [...state.history];
  for (const [id, entry] of Object.entries(state.subjects)) {
    if (!Object.hasOwn(subjects, id) && unknownKinds.has(subjectKind(id))) {
      subjects[id] = entry;
      continue;
    }
    if (!entry.escalations || entry.class === subjects[id]?.class) continue;
    const { class: classification, firstSeen, attempts, escalations } = entry;
    history.push({ id, class: classification, firstSeen, closedAt: now, attempts, escalations });
  }
  return { state: { schema: 1, subjects, history: history.slice(-50) }, open };
}

export function escalation(open) {
  return open.map(({ row, entry }) => {
    const { id, kind, subject, class: classification, evidence } = row;
    const { firstSeen, attempts, lastAttemptAt, escalations, lastEscalatedAt, lastAttemptResult } = entry;
    const suggestedAction = row.exhaustedAction && attempts >= ATTEMPT_DELAYS.length ? row.exhaustedAction : lastAttemptResult ?? row.suggestedAction;
    return {
      id, kind, subject, class: classification, since: iso(firstSeen), evidence, suggestedAction, attempts,
      lastAttemptAt: lastAttemptAt === null ? null : iso(lastAttemptAt), escalations, lastEscalatedAt: iso(lastEscalatedAt),
    };
  });
}

export function writeLog(file, line) {
  let previous = '';
  try { previous = readTail(file, LOG_BYTES).text; } catch (error) { if (error.code !== 'ENOENT') throw error; }
  const lines = [...previous.trimEnd().split('\n').filter(Boolean), line].slice(-300);
  let size = lines.reduce((bytes, entry) => bytes + Buffer.byteLength(entry) + 1, 0);
  while (size > LOG_BYTES) size -= Buffer.byteLength(lines.shift()) + 1;
  return atomicWrite(file, lines.length ? lines.join('\n') + '\n' : '');
}
