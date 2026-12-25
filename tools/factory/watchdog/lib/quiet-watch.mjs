// Notices when the ten-minute watchdog (Unravis-FactoryWatchdog) has gone quiet (BL-1342). The watchdog watches everything else on this PC, so
// nothing on this PC noticed when it stopped itself. The one-minute pulse task (packet.mjs advance) looks at the last finished pass, starts the
// watchdog task once, and tells the owner with a Windows notification when that did not help. The watchdog in turn reports a quiet pulse.
//
// Limits: both tasks need this PC on, the owner logged on, and node. Nothing here can tell anyone that the PC itself is off.
// Off switch: a file named quiet-watch.off in the state folder. A disabled watchdog task is left disabled, and said once.
import fs from 'node:fs';
import path from 'node:path';
import { powershell, psLiteral, REFRESH_TASK } from './actions.mjs';
import { showToast, withdrawToast } from './alerts.mjs';
import { atomicWrite, withWatchdogLock } from './episodes.mjs';
import { readJson } from './jobs.mjs';
import { readTail } from './transcript-tail.mjs';

const MINUTE = 60_000;
export const WATCHDOG_TASK = 'Unravis-FactoryWatchdog';
/** Three missed ten-minute passes. */
export const QUIET = 30 * MINUTE;
/** A restarted pass takes up to five minutes; after this long without one the owner is told. */
export const RESTART_WAIT = 15 * MINUTE;
/** The pulse runs every minute. A longer hole means this PC slept or was off, so the watchdog gets its full time again. */
const GAP = 10 * MINUTE;
const TRIES = 5;
const CLOCK_SKEW = 2 * MINUTE;
const HISTORY = 20;

/** When the last real pass finished: the newest --act line of watchdog.log. A manual dry run writes there too and proves nothing. */
export function lastPass(file, now) {
  let text;
  try { text = readTail(file).text; } catch (error) { if (error.code === 'ENOENT') return null; throw error; }
  for (const line of text.trimEnd().split('\n').reverse()) {
    let entry;
    try { entry = JSON.parse(line); } catch { continue; }
    const at = Date.parse(entry?.at);
    if (entry?.mode === 'act' && Number.isFinite(at) && at <= now + CLOCK_SKEW) return at;
  }
  return null;
}

/** 'Ready', 'Running', 'Disabled', 'Queued' or 'Missing'. Throws when the scheduler could not be asked: that is not 'Missing'. */
export async function taskState(name, shell = powershell) {
  const out = await shell(`$t=@(Get-ScheduledTask -ErrorAction Stop|Where-Object{$_.TaskName -eq ${psLiteral(name)}});if($t.Count){"$($t[0].State)"}else{'Missing'}`, 30_000);
  return String(out).trim() || 'Missing';
}

/** Only the two tasks this file may start. */
export async function startWatchdog(name, shell = powershell) {
  if (name !== WATCHDOG_TASK && name !== REFRESH_TASK) throw new Error(`not a task the quiet watch may start: ${name}`);
  await shell(`Start-ScheduledTask -TaskName ${psLiteral(name)} -ErrorAction Stop`, 30_000);
}

const clock = (ms) => new Date(ms).toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' });

function notice(episode) {
  const since = clock(episode.quietSince);
  const id = `quiet-watch@${episode.startedAt}`;
  if (episode.taskState === 'Disabled') {
    return { id, title: 'The Unravis Factory watchdog is switched off', text: `No check since ${since}. It stays off until someone switches the task ${WATCHDOG_TASK} on again.` };
  }
  const tried = episode.restartAt ? 'Starting it again did not help' : 'It could not be started again';
  return { id, title: 'The Unravis Factory watchdog has stopped', text: `No check since ${since}. ${tried}. You have nothing to run: a Claude session has to look at it.` };
}

const validState = (s) => s && typeof s === 'object' && Number.isFinite(s.lastSeen) && Number.isFinite(s.watchingSince);

/**
 * One look. Answers what it did: 'ok', 'grace', 'quiet', 'started <task>', 'told', 'recovered', 'off' or 'locked'.
 * Every step is written down before it is taken: a crash never repeats a start, and a notification is tried at most five times in a quiet spell.
 * Only a finished pass ends a spell. Sleep does not: after it the watchdog gets its half hour and one more start, but the owner is not told twice.
 */
export async function quietWatch(dir, { now = Date.now(), state: readTask = taskState, start = startWatchdog, show = showToast, withdraw = withdrawToast } = {}) {
  if (fs.existsSync(path.join(dir, 'quiet-watch.off'))) return 'off';
  const file = path.join(dir, 'quiet-watch.json');
  return await withWatchdogLock(file, async () => {
    const read = readJson(file);
    const old = validState(read) ? read : null;
    const s = { schema: 1, lastSeen: now, watchingSince: old?.watchingSince ?? now, episode: old?.episode ?? null, toWithdraw: old?.toWithdraw ?? null, history: Array.isArray(old?.history) ? old.history : [] };
    const save = () => atomicWrite(file, JSON.stringify(s, null, 2) + '\n');
    const close = (result) => {
      const e = s.episode;
      s.history = [...s.history, { ...e, closedAt: now, result }].slice(-HISTORY);
      // Tried counts too: a notification can be up although showing it was not confirmed.
      if (e.tried) s.toWithdraw = { id: notice(e).id, tries: 0 };
      s.episode = null;
    };
    if (old && (now - old.lastSeen > GAP || old.lastSeen > now + CLOCK_SKEW)) {
      s.watchingSince = now;
      if (s.episode) Object.assign(s.episode, { restartAt: null, asked: false, unread: 0 });
    }
    const pass = lastPass(path.join(dir, 'watchdog.log'), now);
    const quietSince = Math.max(pass ?? 0, s.watchingSince);
    let answer = now - quietSince < QUIET ? (pass !== null && now - pass < QUIET ? 'ok' : 'grace') : 'quiet';
    if (s.episode && pass !== null && pass > s.episode.quietSince) { close('recovered'); answer = 'recovered'; }
    if (s.toWithdraw) {
      const { id, tries } = s.toWithdraw;
      s.toWithdraw = tries + 1 < TRIES ? { id, tries: tries + 1 } : null;
      await save();
      let result;
      try { result = await withdraw(id); } catch { result = 'not withdrawn (failed)'; }
      if (result === 'withdrawn') s.toWithdraw = null;
    }
    if (answer !== 'quiet') { await save(); return answer; }

    s.episode ??= { startedAt: now, quietSince: pass ?? s.watchingSince, taskState: null, restartAt: null, restarted: null, error: null, asked: false, unread: 0, tried: false, tries: 0, shownAt: null };
    const e = s.episode;
    const told = () => e.shownAt || e.tries >= TRIES;
    if (told() && e.asked) { await save(); return answer; }
    if (!e.restartAt) {
      const before = e.taskState;
      try { e.taskState = await readTask(WATCHDOG_TASK); e.error = null; } catch { e.taskState = null; e.error = 'the task scheduler could not be read'; e.unread++; }
      e.asked = e.taskState ? e.taskState !== 'Running' : e.unread >= TRIES;
      // Told as switched off, and it is on again: that it still does not run is news.
      if (before === 'Disabled' && e.taskState && e.taskState !== 'Disabled') Object.assign(e, { shownAt: null, tries: 0 });
      // Running: the task ends itself after 15 minutes, so a pass that hangs is started again by the next look after that.
      const target = { Ready: WATCHDOG_TASK, Missing: REFRESH_TASK }[e.taskState];
      if (target) {
        e.restartAt = now;
        e.restarted = target;
        await save();
        try { await start(target); answer = `started ${target}`; } catch { e.error = `${target} could not be started`; }
        await save();
        return answer;
      }
    }
    const waitedFrom = e.restartAt ?? Math.max(e.startedAt, s.watchingSince + QUIET);
    if (!told() && (e.taskState === 'Disabled' || now - waitedFrom >= RESTART_WAIT)) {
      e.tries++;
      e.tried = true;
      await save();
      let result;
      try { result = await show(notice(e)); } catch { result = 'not shown (failed)'; }
      // Timed out: Windows was asked and may well have shown it.
      if (result === 'shown' || result.includes('timed out')) { e.shownAt = now; answer = 'told'; } else e.error = result;
    }
    await save();
    return answer;
  }) ?? 'locked';
}

/** The other direction, for the watchdog pass: the pulse has not looked for half an hour. A PC where it never looked says nothing. */
export function quietPulse(dir, now) {
  const seen = readJson(path.join(dir, 'quiet-watch.json'))?.lastSeen;
  if (!Number.isFinite(seen) || now - seen < QUIET || fs.existsSync(path.join(dir, 'quiet-watch.off'))) return null;
  return {
    id: 'task:factory-pulse', kind: 'task', subject: { name: 'Unravis-FactoryPulse' }, class: 'pulse-quiet',
    evidence: [`the one-minute Factory task has not run since ${clock(seen)}`],
    suggestedAction: 'Read its task log (factory-pulse) and tools/factory/watchdog/Install-Watchdog.ps1 -Status; -Install from the runtime registers it again.',
  };
}
