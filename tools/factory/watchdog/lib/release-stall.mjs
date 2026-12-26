// Release-stall detector and event-driven slot start, inside the watchdog pass (docs/factory/RELEASE-STALL.md). No AI, no new process.
//
// Detector: three deterministic facts raise an ordinary watchdog episode (class release-stalled, id rcstall:*, one row per episode):
//   age     the newest release tag is older than 12 h while develop holds product commits (same product-path rule as Invoke-RcSlot.ps1)
//   repeat  the slot's status.json shows the same failed outcome 3+ times unchanged (or skipped 3+ times while product commits wait)
//   packet  an rc packet is open or escalated, or was superseded with no newer packet, and shows no progress for over 4 h
// Trigger: when the slot is idle and a precondition changed since its last run, start the existing task 'Unravis rc slot'. The slot runs
// its own gates; nothing is published here. Bounds: 1 start / 20 min, 8 / 24 h, once per distinct precondition key.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { RC_SLOT_TASK } from './actions.mjs';
import { MINUTE } from './signals.mjs';

export { RC_SLOT_TASK };
export const AGE_LIMIT = 12 * 60 * MINUTE;
export const PACKET_LIMIT = 4 * 60 * MINUTE;
export const REPEAT_LIMIT = 3;
// The slot runs every two hours; half an hour more is a late start, not a missed one.
export const SLOT_OVERDUE = 150 * MINUTE;
export const START_COOLDOWN = 20 * MINUTE;
// 24, not 8: on 22 Dec 2026 seven starts were used by noon while develop was busy, and the next morning a failed slot was not started again
// for the green commit that fixed it. A start only runs the slot's own checks (minutes when nothing is due); the 20 min cooldown still spaces them.
export const START_DAILY_CAP = 24;
const DAY = 24 * 60 * MINUTE;
// Equal to REFUSAL_COOLDOWN_MS in tools/release/rc-cadence.mjs (a test asserts it): before that the slot would still refuse to freeze the same commit.
export const SUPERSEDE_COOLDOWN = 60 * MINUTE;
const DESIGNED_SKIP = /Nothing a person can see has changed/iu;

const readJson = (file) => { try { return JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/u, '')); } catch { return null; } };
const mtime = (file) => { try { return fs.statSync(file).mtimeMs; } catch { return null; } };
const time = (value) => { const t = Date.parse(value); return Number.isFinite(t) ? t : null; };
const hours = (ms) => Math.round((ms / (60 * MINUTE)) * 10) / 10;
const one = (text, max = 220) => String(text ?? '').replace(/[\x00-\x1f\x7f]+/gu, ' ').trim().slice(0, max);

// The same rule as Test-ProductPath in tools/release/Invoke-RcSlot.ps1 (test-release-stall.mjs compares the two on a path list).
export function isProductPath(file) {
  const p = String(file ?? '').trim().replace(/^"|"$/gu, '').replaceAll('\\', '/');
  if (!p) return false;
  if (/\.md$/u.test(p)) return false;
  if (/_test\.go$|\.test\.ts$|\.spec\.ts$|\.test\.js$/u.test(p)) return false;
  if (/(^|\/)(testdata|tests|__tests__)\//u.test(p)) return false;
  if (/^tools\/release\/Test-[^/]*\.ps1$/u.test(p)) return false;
  if (/^(internal|cmd|web\/src|tools\/release)\//u.test(p)) return true;
  if (/^go\.(mod|sum)$/u.test(p)) return true;
  return /^[^/]+\.go$/u.test(p);
}

// SemVer order of release tags, as Get-LastReleaseTag: version first; a stable tag is above any rc of its version; rcs by number.
export function lastReleaseTag(tags) {
  let best = null;
  for (const raw of tags) {
    const m = /^v(\d+)\.(\d+)\.(\d+)(?:-rc\.(\d+))?$/u.exec(String(raw).trim());
    if (!m) continue;
    const key = [Number(m[1]), Number(m[2]), Number(m[3]), m[4] === undefined ? Infinity : Number(m[4])];
    if (!best) { best = { tag: String(raw).trim(), key }; continue; }
    for (let i = 0; i < 4; i++) {
      if (key[i] === best.key[i]) continue;
      if (key[i] > best.key[i]) best = { tag: String(raw).trim(), key };
      break;
    }
  }
  return best?.tag ?? null;
}

// A hung child (git behind the Git\cmd wrapper keeps stdout open after the wrapper dies) must not hold the watchdog pass: at the timeout the answer
// is given at once, the pipes are destroyed and the whole process tree is killed.
export function run(cmd, args, { cwd, env, timeout = 30_000 } = {}) {
  return new Promise((resolve) => {
    let out = '';
    let done = false;
    let child;
    const finish = (value) => { if (!done) { done = true; clearTimeout(timer); resolve(value); } };
    const timer = setTimeout(() => {
      try { child.stdout.destroy(); } catch { /* closed */ }
      // The tree first (taskkill /T needs the wrapper still alive to walk its children); the wrapper itself only afterwards.
      const kill = () => { try { child.kill('SIGKILL'); } catch { /* gone */ } };
      if (process.platform === 'win32' && child?.pid) {
        try { spawn('taskkill', ['/T', '/F', '/PID', String(child.pid)], { windowsHide: true, stdio: 'ignore' }).on('error', kill).on('close', kill); } catch { kill(); }
      } else kill();
      finish({ code: -1, out: '', timedOut: true });
    }, timeout);
    try { child = spawn(cmd, args, { cwd, env, windowsHide: true, stdio: ['ignore', 'pipe', 'ignore'] }); } catch { finish({ code: -1, out: '' }); return; }
    child.stdout.on('data', (chunk) => { if (out.length < 400_000) out += chunk; });
    child.on('error', () => finish({ code: -1, out: '' }));
    child.on('close', (code) => finish({ code: code ?? -1, out }));
  });
}

// Reads git and GitHub like the slot's steps 3, 4 and 5. Any failed read makes the whole answer null (unknown: nothing is raised or started).
export function gitFacts({ repo, ghRepo = 'abhinavjp/unravis', exec = run }) {
  let memo;
  const git = (...args) => exec('git', ['--no-optional-locks', '-c', 'core.fsmonitor=false', '-C', repo, ...args]);
  const load = async () => {
    // A failed fetch means the refs may be stale: the answer is unknown, never a judgement on old refs.
    if ((await git('fetch', '--quiet', '--tags', '--force', 'origin')).code !== 0) return null;
    const tags = await git('tag', '--list', 'v*');
    const tag = tags.code === 0 ? lastReleaseTag(tags.out.split(/\r?\n/u)) : null;
    if (!tag) return null;
    const at = await git('for-each-ref', '--format=%(creatordate:iso-strict)', `refs/tags/${tag}`);
    const tip = await git('rev-parse', '--verify', 'origin/develop');
    const tagAt = at.code === 0 ? time(at.out.trim()) : null;
    if (tagAt === null || tip.code !== 0) return null;
    const products = async (ref) => {
      const d = await git('-c', 'core.quotepath=off', 'diff', '--name-only', '--no-renames', `${tag}...${ref}`);
      return d.code === 0 ? d.out.split(/\r?\n/u).filter(isProductPath) : null;
    };
    const developProducts = await products(tip.out.trim());
    if (developProducts === null) return null;
    // When product work started waiting: the committer time of the oldest commit after the tag that changes a product file.
    const log = await git('-c', 'core.quotepath=off', 'log', '--first-parent', '-m', '--reverse', '--no-renames', '--name-only', '--format=%x01%cI', `${tag}..${tip.out.trim()}`);
    if (log.code !== 0) return null;
    let firstProductAt = null;
    for (const chunk of log.out.split('\x01').slice(1)) {
      const [stamp, ...files] = chunk.split(/\r?\n/u);
      if (files.some(isProductPath)) { firstProductAt = time(stamp.trim()); break; }
    }
    const green = async () => {
      const r = await exec('gh', ['run', 'list', '-R', ghRepo, '--workflow', 'ci.yml', '--branch', 'develop', '--event', 'push', '--status', 'completed', '--limit', '30', '--json', 'databaseId,headSha,conclusion']);
      try {
        const ok = JSON.parse(r.out).filter((x) => x.conclusion === 'success' && /^[0-9a-f]{40}$/u.test(x.headSha ?? '')).sort((a, b) => b.databaseId - a.databaseId);
        return ok[0]?.headSha ?? null;
      } catch { return null; }
    };
    return {
      tag, tagAt, firstProductAt, developTip: tip.out.trim(), developProducts, productsAt: products, green
    };
  };
  return () => (memo ??= load().catch(() => null));
}

// Owner stop or hold: a stop file in the slot folder, or a Home Stretch hold that covers Unravis.
export function ownerStop({ rcslotDir, ciStore, packetsDir, now }) {
  if (fs.existsSync(path.join(rcslotDir, 'stop'))) return `owner stop file ${path.join(rcslotDir, 'stop')}`;
  const holds = ciStore ? readJson(path.join(ciStore, 'holds.json'))?.holds : null;
  for (const h of Array.isArray(holds) ? holds : []) {
    const start = time(h.start); const end = h.end ? time(h.end) : null;
    if (['unravis', 'all'].includes(String(h.project).toLowerCase()) && !h.liftedAt && start !== null && start <= now && (end === null || end > now)) return `hold ${one(h.id, 40)} (${one(h.reason, 80)})`;
  }
  // A packet's own stop file ends that packet only (the slot and rc-cadence treat it as closed); it is not a global stop.
  return null;
}
const safeDir = (dir) => { try { return fs.readdirSync(dir); } catch { return []; } };

export function autoEnabled(rcslotDir) {
  const j = readJson(path.join(rcslotDir, 'rc-auto.json'));
  return j?.enabled === true && ['packet', 'inline'].includes(j.mode || 'packet');
}

// The slot holds rc-slot.lock open exclusively while it runs (Enter-SlotLock): on Windows any other open then fails.
export function slotLockHeld(rcslotDir) {
  const file = path.join(rcslotDir, 'rc-slot.lock');
  if (!fs.existsSync(file)) return false;
  try { fs.closeSync(fs.openSync(file, 'r+')); return false; } catch (error) { return ['EBUSY', 'EPERM', 'EACCES'].includes(error.code); }
}

// Every rc packet with its last sign of progress, read from CONTENT: the watchdog rewrites progress.json on every --act pass, so its file time
// proves nothing. Progress = a step's startedAt/resumedAt/interruption, evidence finishedAt, the newest history line, the packet's frozenAt, and
// the step job's own heartbeat and log (written by the job, not by the pass).
export function rcPackets(packetsDir, jobsDir) {
  const out = [];
  for (const id of safeDir(packetsDir).filter((n) => /^rc-[a-z0-9-]+$/u.test(n))) {
    const dir = path.join(packetsDir, id);
    const packet = readJson(path.join(dir, 'packet.json'));
    if (!packet?.rcCadence) continue;
    const progress = readJson(path.join(dir, 'progress.json'));
    const frozenAt = time(packet.rcCadence.frozenAt);
    const times = [frozenAt, time(progress?.completedAt), time(progress?.supersededAt)];
    for (const h of Array.isArray(progress?.history) ? progress.history.slice(-5) : []) times.push(time(h?.at));
    for (const s of Object.values(progress?.steps ?? {})) {
      times.push(time(s?.startedAt), time(s?.resumedAt), time(s?.lastInterruption?.at), time(s?.evidence?.finishedAt));
      if (!s?.jobId || !/^[\w.-]+$/u.test(s.jobId)) continue;
      for (const f of ['heartbeat.json', 'log.txt']) times.push(mtime(path.join(jobsDir, s.jobId, f)));
    }
    const steps = (packet.steps ?? []).map((s) => ({ name: s.name, ...(progress?.steps?.[s.name] ?? { status: 'pending' }) }));
    const stuck = steps.find((s) => s.status === 'escalated');
    const at = stuck ?? steps.find((s) => s.status !== 'done') ?? steps.at(-1);
    out.push({
      id, version: String(packet.rcCadence.version ?? ''), sha: packet.rcCadence.sha ?? null, step: at?.name ?? null, status: at?.status ?? 'pending', reason: at?.reason ?? null,
      stopped: fs.existsSync(path.join(dir, 'stop')), completed: Boolean(progress?.completedAt), frozenAt,
      supersededAt: progress?.supersededAt && !progress.superseded?.closedAt ? time(progress.supersededAt) : null, // One closed afterwards (closePacket) starts no cooldown.
      lastProgress: Math.max(0, ...times.filter((t) => t !== null)) || null,
    });
  }
  return out;
}

// The rc the slot releases after `tag`: the same rule as Get-NextRcVersion in tools/release/Invoke-RcSlot.ps1. No usable tag: ''.
export function nextRc(tag) {
  const [, x, y, z, rc] = /^v(\d+)\.(\d+)\.(\d+)(?:-rc\.(\d+))?$/u.exec(String(tag ?? '')) ?? [];
  if (x === undefined) return '';
  return rc === undefined ? `${x}.${y}.${Number(z) + 1}-rc.1` : `${x}.${y}.${z}-rc.${Number(rc) + 1}`;
}

// BL-1388: is automation working on `version` in an attempt that began after it stopped? Two proofs, both newer than the stop:
//   the rc slot is running now on a chosen develop commit (its status.json says so AND its task or lock proves it is alive), and the rc
//   after its newest tag is this one: a version that is already tagged is never retried by the slot, it moves on to the next number; or
//   an open rc packet for this version, frozen later, that no step has given up on.
// Anything unreadable or undated is no proof, so the alert stays.
export function rcRetriedSince({ rcslotDir, packetsDir, jobsDir, version, stoppedAt, slotRunning, now }) {
  const newer = (value) => value !== null && value > stoppedAt && value <= now;
  const status = rcslotDir ? readSlot(rcslotDir).status : null;
  if (slotRunning && status?.outcome === 'running' && status.gSha && nextRc(status.previous) === version && newer(time(status.at))) return true;
  return openOf(rcPackets(packetsDir, jobsDir)).some((p) => p.version === version && p.status !== 'escalated' && newer(p.frozenAt));
}

const openOf = (packets) => packets.filter((p) => !p.completed && p.supersededAt === null && !p.stopped);

export function readSlot(rcslotDir) {
  const status = readJson(path.join(rcslotDir, 'status.json'));
  let logLine = null;
  try { logLine = fs.readFileSync(path.join(rcslotDir, 'rc-slot.log'), 'utf8').trimEnd().split(/\r?\n/u).at(-1) ?? null; } catch { /* no log */ }
  return { status, logLine, file: path.join(rcslotDir, 'status.json') };
}

// Cause class per docs/factory/DURABLE-DEVELOPMENT.md: transient, recoverable, approval-dependent, permanent.
function causeOf({ slot, auto, stopped }) {
  const s = slot.status;
  if (!auto) return { cause: 'approval-dependent', next: 'Automatic rc is OFF (rc-auto.json does not say enabled: true). The owner decides: set it on in %LOCALAPPDATA%\\Unravis\\rcslot\\rc-auto.json, or accept that releases are manual.' };
  if (stopped) return { cause: 'approval-dependent', next: `${stopped}: the owner lifts it (the factory never lifts a hold or stop).` };
  const reason = String(s?.reason ?? '');
  if (/needs a person|escalated/iu.test(reason)) return { cause: 'permanent', next: 'An rc packet escalated after a step ended in an unknown state. A person reads node tools/factory/watchdog/packet.mjs status <packet> and decides retry or supersede (a stopped promote is first looked up on GitHub and continued by the factory itself; it is here because that was not safe or its limit was reached).' };
  if (s?.outcome === 'failed') return { cause: 'recoverable', next: 'Read the failing gate in rc-slot.log and last-output.txt, repair it by pull request; the slot reruns by itself on the next green develop commit (this watchdog starts it once per new commit).' };
  return { cause: 'transient', next: 'No action: the slot is waiting on a gate (green CI, notes pull request, release lock). If this episode does not clear within a day it is a permanent fault: read rc-slot.log.' };
}

// The slot's last words name a packet that "needs a person", but the packet went on after that (BL-1302 continues a stopped promote by itself).
// Only the slot writes status.json, so its verdict stays there until the next slot run, up to two hours later (BL-1305).
// live: the packet is still working and the slot is not overdue, so nobody has to act. Otherwise the verdict is only out of date: the packet ended
// or stands still, or the slot has not run when it should have, and somebody must look.
export function wentOn(slot, packets, now) {
  const s = slot.status;
  if (s?.outcome !== 'failed' || !/needs a person|escalated/iu.test(String(s.reason ?? ''))) return null;
  const p = packets.find((x) => String(s.reason).includes(`rc packet ${x.id} `));
  const at = time(s.at);
  if (!p || p.stopped || at === null || p.lastProgress === null || p.lastProgress <= at) return null;
  const ended = p.completed || p.supersededAt !== null;
  if (!ended && p.status === 'escalated') return null;
  const state = p.completed ? 'complete' : p.supersededAt !== null ? 'superseded' : `at step ${p.step} (${p.status})`;
  return { id: p.id, state, live: !ended && now - at <= SLOT_OVERDUE && now - p.lastProgress <= PACKET_LIMIT };
}

export async function detectReleaseStall({ rcslotDir, packetsDir, jobsDir, ciStore, now, facts, slotRunning = false, known = {} }) {
  const rows = [];
  const unknown = [];
  const slot = readSlot(rcslotDir);
  const auto = autoEnabled(rcslotDir);
  const stopped = ownerStop({ rcslotDir, ciStore, packetsDir, now });
  const row = (id, subject, evidence, suggestedAction, cause) => rows.push({
    id, kind: 'rcstall', subject, class: 'release-stalled', openAfter: 1, cause,
    evidence: [`cause class: ${cause}`, ...evidence], suggestedAction,
  });
  const f = facts ? await facts() : null;
  const s = slot.status;
  const packets = rcPackets(packetsDir, jobsDir);
  const went = auto && !stopped ? wentOn(slot, packets, now) : null;
  const slotEvidence = went ? `the rc slot said at ${one(s.at, 30)} that rc packet ${went.id} needs a person; the packet went on after that and is now ${went.state}${went.live ? '' : '; the slot has not run since'}` : s ? `${slot.file}: outcome ${one(s.outcome, 20)} at ${one(s.at, 30)}${s.repeats > 1 ? `, unchanged since ${one(s.since, 30)}, ${s.repeats} slots` : ''}: ${one(s.reason)}` : `${slot.file} is missing or unreadable`;
  const next = went && !went.live ? { cause: 'recoverable', next: `The release slot has not run since rc packet ${went.id} went on. Check that the task "${RC_SLOT_TASK}" is enabled and runs every two hours, read rc-slot.log, and start it if it did not run. For the packet: node tools/factory/watchdog/packet.mjs status ${went.id}.` } : went ? { cause: 'transient', next: `No action: the factory continued rc packet ${went.id} by itself. If this episode does not clear within a day, read node tools/factory/watchdog/packet.mjs status ${went.id}.` } : causeOf({ slot, auto, stopped });
  const open = openOf(packets);
  const moving = open.some((p) => p.lastProgress !== null && now - p.lastProgress <= PACKET_LIMIT);
  const designedSkip = DESIGNED_SKIP.test(String(s?.reason ?? ''));
  if (f) {
    const waiting = f.developProducts.length;
    // How long product work has waited: from the later of the tag and the oldest product commit after it (a tag cut long ago with product work
    // that landed an hour ago is not a stalled release).
    const waitingSince = Math.max(f.tagAt, f.firstProductAt ?? f.tagAt);
    const age = now - waitingSince;
    // A running slot or a moving packet only keeps a NEW episode from opening; one already open stays (so its `since` does not reset around every slot run).
    const quiet = (slotRunning || moving) && !known['rcstall:age'];
    if (age > AGE_LIMIT && waiting > 0 && !quiet && !designedSkip) {
      row('rcstall:age', { name: f.tag }, [
        `product work has waited ${hours(age)} h since ${f.tag} (limit ${hours(AGE_LIMIT)} h; tag cut ${hours(now - f.tagAt)} h ago): origin/develop holds ${waiting} product file(s), e.g. ${f.developProducts.slice(0, 3).join(', ')}`,
        slotEvidence, ...(slot.logLine && !went?.live ? [`${path.join(rcslotDir, 'rc-slot.log')} last line: ${one(slot.logLine, 260)}`] : [])], next.next, next.cause);
    }
    if (s && !went?.live && Number(s.repeats) >= REPEAT_LIMIT && !designedSkip && (s.outcome === 'failed' || (s.outcome === 'skipped' && waiting > 0))) {
      row('rcstall:repeat', { name: 'rc slot' }, [slotEvidence, `${waiting} product file(s) wait since ${f.tag}`], next.next, next.cause);
    }
  } else {
    unknown.push('unknown: release facts (git, gh) unavailable');
    // Without git the failed-repeat fact is still the slot's own file.
    if (s && !went?.live && Number(s.repeats) >= REPEAT_LIMIT && s.outcome === 'failed') row('rcstall:repeat', { name: 'rc slot' }, [slotEvidence], next.next, next.cause);
  }

  for (const p of open) {
    if (p.lastProgress !== null && now - p.lastProgress > PACKET_LIMIT) {
      const escalated = p.status === 'escalated';
      row(`rcstall:packet:${p.id}`, { id: p.id }, [
        `rc packet ${p.id} (${p.version}) step ${p.step} is ${p.status}; no progress (progress.json, job heartbeat, log) for ${hours(now - p.lastProgress)} h (limit ${hours(PACKET_LIMIT)} h)`,
        `reason: ${one(p.reason)}`], escalated
        ? `node tools/factory/watchdog/packet.mjs status ${p.id}; a person decides retry (a refused promote is superseded by the factory itself) or stop. The factory continues a stopped promote by itself when GitHub shows that is safe; this one was not, or its limit was reached.`
        : `node tools/factory/watchdog/packet.mjs status ${p.id}; the packet's own step is not moving: read the step's job log.`, escalated ? 'permanent' : 'recoverable');
    }
  }
  // A superseded packet should be followed by a fresh freeze; with none open after 4 h the chain is stuck.
  const newestSuper = packets.filter((p) => p.supersededAt !== null).sort((a, b) => b.supersededAt - a.supersededAt)[0];
  if (newestSuper && open.length === 0 && now - newestSuper.supersededAt > PACKET_LIMIT && !packets.some((p) => (p.frozenAt ?? 0) > newestSuper.supersededAt) && (!s || (time(s.at) ?? 0) <= newestSuper.supersededAt + PACKET_LIMIT || s.outcome !== 'frozen')) {
    row(`rcstall:packet:${newestSuper.id}`, { id: newestSuper.id }, [
      `rc packet ${newestSuper.id} was superseded ${hours(now - newestSuper.supersededAt)} h ago and no newer rc packet exists`, slotEvidence],
    next.next, next.cause === 'transient' ? 'recoverable' : next.cause);
  }
  return { rows, unknown, slot, auto, stopped, packets, open };
}

// ---- trigger -----------------------------------------------------------------------------------------------------------------------

export function readTriggerState(file) {
  const j = readJson(file);
  return j?.schema === 1 && Array.isArray(j.starts) ? j : { schema: 1, starts: [], keys: {} };
}

// First lines Invoke-RcSlot.ps1 writes when a tool gave no usable answer. A gate that refused never starts like this.
const TOOL_FAILED = /^(?:rolling scope could not run|gh (?:run|pr) list gave unreadable output)/u;
// The promote check's table when every row that failed only ran out of time ("<check> | FAIL | timed out after 120 s on a busy machine").
const TIMED_OUT_ROW = /\| FAIL \| timed out after \d+ s on a busy machine/gu;
export function toolFailed(reason) {
  const line = String(reason ?? '').split('\n')[0];
  if (TOOL_FAILED.test(line)) return true;
  return line.startsWith('promote check: ') && (line.match(TIMED_OUT_ROW)?.length ?? 0) > 0 && line.match(TIMED_OUT_ROW).length === line.match(/\| FAIL\b/gu).length;
}

// Decides whether to start the slot now. Pure with respect to the machine: every read is a parameter.
export async function planSlotStart({ rcslotDir, packetsDir, jobsDir, ciStore, now, facts, taskState, lockHeld, trigger }) {
  const no = (why) => ({ start: false, why });
  if (!autoEnabled(rcslotDir)) return no('automatic rc is off (rc-auto.json)');
  const stopped = ownerStop({ rcslotDir, ciStore, packetsDir, now });
  if (stopped) return no(stopped);
  if (taskState === undefined || taskState === null) return no(`task "${RC_SLOT_TASK}" not installed or unreadable`);
  if (taskState === 'Running') return no('slot task is running');
  if (taskState !== 'Ready') return no(`slot task is ${taskState}`);
  if (lockHeld) return no('slot lock is held');
  const packets = rcPackets(packetsDir, jobsDir);
  if (openOf(packets).length) return no('an rc packet is open (the packet advances through the watchdog; the slot would only say busy)');
  const recent = trigger.starts.filter((x) => now - x.at < DAY);
  const last = trigger.starts.at(-1);
  if (last && now - last.at < START_COOLDOWN) return no(`cooldown: last start ${hours(now - last.at) * 60} min ago (limit ${START_COOLDOWN / MINUTE})`);
  if (recent.length >= START_DAILY_CAP) return no(`daily cap: ${recent.length} starts in 24 h`);
  const { status } = readSlot(rcslotDir);
  const lastRun = time(status?.at) ?? 0;
  const fresh = (reason, key) => (trigger.keys?.[reason] === key ? null : { start: true, reason, key });
  // 1. a superseded packet's cooldown elapsed and the slot has not run since
  const sup = packets.filter((p) => p.supersededAt !== null).sort((a, b) => b.supersededAt - a.supersededAt)[0];
  if (sup && now >= sup.supersededAt + SUPERSEDE_COOLDOWN && lastRun < sup.supersededAt + SUPERSEDE_COOLDOWN) {
    const go = fresh('superseded-cooldown', sup.id);
    if (go) return go;
  }
  const f = facts ? await facts() : null;
  if (!f) return no('release facts unavailable');
  // (The notes pull request merging is covered by the next one: the freeze needs a green commit that contains it.)
  // 2. a newer green develop commit than the slot saw, with product commits waiting since the last tag (docs/tests only never triggers)
  const green = await f.green();
  if (green && green !== status?.gSha && (await f.productsAt(green))?.length) {
    const go = fresh('new-green-sha', green);
    if (go) return go;
  }
  // 3. the slot's own tool broke (no answer, so nothing was refused): one more try per commit (per 24 h when no commit was read), after the
  // cooldown. Judged on the recorded starts, not the last key: two failures taking turns would otherwise make each other look new.
  if (status?.outcome === 'failed' && toolFailed(status.reason) && lastRun && now - lastRun >= START_COOLDOWN) {
    const key = status.gSha || 'no commit';
    if (!trigger.starts.some((x) => x.reason === 'tool-failed' && x.key === key && (status.gSha || now - x.at < DAY))) return { start: true, reason: 'tool-failed', key };
  }
  return no('no precondition changed since the last slot run');
}

export function recordStart(trigger, now, plan, result) {
  const starts = [...trigger.starts, { at: now, reason: plan.reason, key: plan.key, result }].slice(-50);
  return { schema: 1, starts, keys: { ...trigger.keys, [plan.reason]: plan.key } };
}
