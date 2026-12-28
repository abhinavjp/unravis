import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { FactoryError } from '../lib/cli-util.mjs';
import { BlockedAction, executeAction, HOUSEKEEPING, recoveryFor, REFRESH_TASK, startTask } from './lib/actions.mjs';
import { classifyHub, classifySession, classifyTasks, iso } from './lib/classify.mjs';
import { ATTEMPT_DELAYS, atomicWrite, escalation, readState, updateEpisodes, withWatchdogLock, writeLog } from './lib/episodes.mjs';
import { buildPaths } from './lib/paths.mjs';
import {
  detectRelease, fileTimeToMs, findMasterWorktree, readLockInfo, releaseHeld, RESUME_TASK,
} from './lib/release-resume.mjs';
import { probeDependencies } from './lib/deps.mjs';
import { bundle, claimedThreads, episodeAlerts, isOver, keepShown, keepUnshown, openPulls, planAlerts, redPullAlerts, showToast, slotAlerts, withdrawToast } from './lib/alerts.mjs';
import { detectReleaseStall, gitFacts, planSlotStart, rcRetriedSince, readSlot, readTriggerState, recordStart, RC_SLOT_TASK, slotLockHeld } from './lib/release-stall.mjs';
import { jobPids, jobStatus, listJobs, readJson } from './lib/jobs.mjs';
import { advancePackets, packetJobPids } from './lib/packets.mjs';
import { quietPulse } from './lib/quiet-watch.mjs';
import { maintRow, storageRow } from './lib/storage-watch.mjs';
import {
  checkHub, filetime, liveness, lookupWindows, readDesktop, readRegistry,
  sessionActivity, taskBuckets, TASK_NAMES,
} from './lib/signals.mjs';

/** GitHub jobs that hung in the checkout, started again once (lost-jobs.mjs). It runs from the factory's copy of develop with its own time limit. */
export function startLostJobs(stateDir, runtimeDir, timeout = 60_000) {
  const script = path.join(runtimeDir, 'tools', 'factory', 'watchdog', 'lost-jobs.mjs');
  if (!fs.existsSync(script)) return [];
  const out = spawnSync(process.execPath, [script, '--state', stateDir], { encoding: 'utf8', timeout, windowsHide: true });
  if (out.status !== 0) throw new Error('lost jobs check failed');
  return JSON.parse(out.stdout);
}

async function observe(paths, now, probes, known = {}) {
  const { sessions, invalid } = readRegistry(paths.claudeHome);
  const desktop = readDesktop(paths.desktopRoot, now);
  const buckets = taskBuckets(paths.tempRoot);
  const candidates = sessions.filter((session) => session.pidDomain === paths.hostDomain).map((session) => session.pid);
  // The release bootstrap's pid (lock-info.json) is looked up in the same PowerShell call as the sessions.
  const releaseLock = paths.releaseRepo ? readLockInfo(paths.releaseData) : null;
  if (releaseLock) candidates.push(releaseLock.pid);
  // BL-1212: the pids of running packet steps and loose jobs ride on the same single process lookup.
  const jobsDir = path.join(paths.stateDir, 'jobs');
  const packetsDir = path.join(paths.stateDir, 'packets');
  const looseJobs = listJobs(jobsDir).map((id) => ({ id, record: readJson(path.join(jobsDir, id, 'job.json')) }))
    .filter(({ record }) => record && !String(record.kind ?? '').startsWith('packet:'));
  candidates.push(...packetJobPids(packetsDir, jobsDir), ...jobPids(looseJobs.map(({ record }) => record)));
  const names = [probes.housekeeping, ...TASK_NAMES.slice(1)];
  // One PowerShell process answers both lookups; a failed lookup yields null parts.
  const [lookup, hub, deps] = await Promise.all([
    Promise.resolve().then(() => probes.lookupWindows([...new Set(candidates)], names)).catch(() => null),
    probes.checkHub(paths, now),
    paths.deps?.length ? probeDependencies(paths.deps, { now, probes: probes.deps }) : { results: {}, rows: [] },
  ]);
  const starts = lookup?.starts instanceof Map ? lookup.starts : null;
  const tasks = Array.isArray(lookup?.tasks) ? lookup.tasks : null;
  const unknown = [];
  const unknownKinds = new Set();
  const deadPids = new Set();
  const rows = new Map();
  if (starts === null) { unknown.push('unknown: process start lookup failed'); unknownKinds.add('session'); }
  if (tasks === null) { unknown.push('unknown: scheduled task lookup failed'); unknownKinds.add('task'); }
  if (hub.status === 'unknown') { unknown.push('unknown: remote Runner Hub unreachable'); unknownKinds.add('job'); }
  const jobs = hub.jobs.filter((job) => !job.stalled && job.deadline !== null);
  let rcTask;
  if (paths.rcslotDir) rcTask = tasks === null ? undefined : (tasks.find((t) => t?.name === RC_SLOT_TASK)?.state ?? null);
  const slotRunning = () => rcTask === 'Running' || (probes.slotLockHeld ?? slotLockHeld)(paths.rcslotDir);
  if (paths.releaseRepo) {
    try {
      // A pid counts as the release's holder only if it started no later than the bootstrap wrote lock-info.json (a reused pid starts later).
      const holderAlive = (info) => {
        const actual = info ? starts?.get(info.pid) : undefined;
        return filetime(actual) && fileTimeToMs(actual) <= info.started + 10_000;
      };
      const retried = ({ version, stoppedAt }) => rcRetriedSince({
        rcslotDir: paths.rcslotDir, packetsDir, jobsDir, version, stoppedAt, now, slotRunning: Boolean(paths.rcslotDir) && slotRunning(),
      });
      const found = (probes.detectRelease ?? detectRelease)({
        dataDir: paths.releaseData, now, testScript: paths.testScript,
        probes: { holderAlive, retried, findRepo: () => findMasterWorktree(paths.releaseRepo), ...probes.releaseProbes },
      });
      for (const row of found.rows) rows.set(row.id, row);
      // A release that runs (or was only just cut off) leaves its open episode exactly as it was: no close, no new attempt.
      if (found.inProgress) unknownKinds.add('release');
    } catch {
      unknown.push('unknown: release state check failed');
      unknownKinds.add('release');
    }
  }
  for (const session of sessions) {
    const metadata = desktop.get(session.sessionId);
    // Without process starts a live local session cannot be told from a dead one: keep its episode untouched.
    if (starts === null && session.pidDomain === paths.hostDomain && filetime(session.procStart)) continue;
    const dead = liveness(session, starts ?? new Map(), paths.hostDomain);
    if (dead) deadPids.add(session.pid);
    const activity = dead ? null : sessionActivity(session, metadata, paths.claudeHome, buckets, now, paths.stallMinutes);
    const row = classifySession({ session, desktop: metadata, dead, activity, jobs, now, stallMinutes: paths.stallMinutes });
    const existing = rows.get(row.id);
    if (!existing || (!dead && (existing.class === 'dead-record' ||
        (row.activityAgeMinutes ?? Infinity) < (existing.activityAgeMinutes ?? Infinity)))) rows.set(row.id, row);
  }
  for (const row of classifyHub(hub)) rows.set(row.id, row);
  for (const row of deps.rows) rows.set(row.id, row);
  // Work packets: one step at a time, only the --act run starts or stops anything (a dry run reports what it would do).
  const startMs = starts === null ? null : new Map([...starts].filter(([, value]) => filetime(value)).map(([pid, value]) => [pid, fileTimeToMs(value)]));
  let lostJobs = [];
  if (paths.act && probes.runtimeDir) {
    try { lostJobs = (probes.startLostJobs ?? startLostJobs)(paths.stateDir, probes.runtimeDir); } catch { unknown.push('unknown: lost GitHub jobs check failed'); }
  }
  let packets = { rows: [], actions: [] };
  try {
    let ai = null;
    try { ai = JSON.parse(fs.readFileSync(path.join(paths.stateDir, 'continuity.json'), 'utf8')).ai ?? null; } catch { /* off by default */ }
    // Heavy-work capacity holds packet steps but is not a dependency row: a hold is normal, not a fault to recover.
    const capacity = paths.deps?.length ? (await probeDependencies(['storage-capacity'], { now, probes: probes.deps, stateDir: paths.stateDir })).results : {};
    packets = await advancePackets({ packetsDir, jobsDir, now, act: paths.act, starts: startMs, deps: { ...deps.results, ...capacity }, ai, ...probes.packets });
    // A packet another pass was working on was not read: its episode is kept, not closed.
    if (packets.skipped) unknownKinds.add('packet');
  } catch {
    unknown.push('unknown: packet pass failed');
    unknownKinds.add('packet');
  }
  for (const row of packets.rows) rows.set(row.id, row);
  // A loose job (started by hand with job.mjs run, no packet) that lost its worker is reported with its command; nothing reruns it.
  for (const { id } of looseJobs) {
    const status = jobStatus(jobsDir, id, now);
    if (status.state !== 'stale') continue;
    rows.set(`job:${id}`, {
      id: `job:${id}`, kind: 'job', subject: { id, dir: path.join(jobsDir, id) }, class: 'job-interrupted', reason: status.reason,
      // The command line is not copied into the report (it may carry arguments that should not travel); the job folder has it.
      evidence: [status.reason], openAfter: 1,
      suggestedAction: `job ${id} stopped without a result; see ${path.join(jobsDir, id, 'log.txt')} and start it again under a new id`,
    });
  }
  // Release stalled (age, repeated slot failure, packet without progress): deterministic facts from the slot's own files and git.
  if (paths.rcslotDir) {
    try {
      const stall = await detectReleaseStall({
        rcslotDir: paths.rcslotDir, packetsDir, jobsDir, ciStore: paths.ciStore, now,
        facts: probes.rcFacts ?? null, slotRunning: slotRunning(), known,
      });
      for (const row of stall.rows) rows.set(row.id, row);
      unknown.push(...stall.unknown);
      if (stall.unknown.length) unknownKinds.add('rcstall');
    } catch {
      unknown.push('unknown: release stall check failed');
      unknownKinds.add('rcstall');
    }
  }
  for (const row of classifyTasks((tasks ?? []).filter((task) => names.includes(task?.name)), now, probes.housekeeping)) {
    rows.set(row.id, row);
  }
  return {
    rows: [...rows.values()].sort((a, b) => a.id < b.id ? -1 : Number(a.id > b.id)),
    packetActions: [...lostJobs, ...packets.actions], dependencies: deps.results, rcTask,
    hub: { status: hub.status, total: hub.total ?? null }, unknown, unknownKinds, invalid, deadRecords: deadPids.size,
  };
}

const startTaskName = (name) => `Start-ScheduledTask -TaskName ${name}`;
const writeJson = (file, value) => atomicWrite(file, JSON.stringify(value) + '\n');

// The manifest is produced only by the installer. An ordinary repository
// invocation has no installed copy to check.
function installCheck(file, runtimeDir) {
  if (!file) return { drift: [], runtimeHead: null };
  let runtimeExists = false;
  try { fs.statSync(runtimeDir); runtimeExists = true; } catch (error) { runtimeExists = error.code !== 'ENOENT'; }
  let runtimeHead = null;
  if (runtimeExists) {
    const git = spawnSync('git', ['-C', runtimeDir, 'rev-parse', '--verify', 'HEAD'], {
      encoding: 'utf8', timeout: 5000, windowsHide: true,
    });
    if (git.status === 0 && /^[a-f0-9]{40,64}$/iu.test(git.stdout.trim())) runtimeHead = git.stdout.trim().toLowerCase();
  }
  try {
    const manifest = JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/u, ''));
    if (manifest?.schema !== 1 || !Array.isArray(manifest.files) || !manifest.files.length) throw new Error('invalid manifest');
    const drift = [];
    for (const entry of manifest.files) {
      if (!path.isAbsolute(entry.source ?? '') || !path.isAbsolute(entry.installed ?? '') ||
          !/^[a-f0-9]{64}$/u.test(entry.sha256 ?? '')) throw new Error('invalid manifest');
      // Schema 1 manifests from older installers have only an absolute source.
      const legacyPath = entry.source.replaceAll('\\', '/').match(/(?:^|\/)(tools\/(?:factory|ci)\/.+)$/u)?.[1];
      const repoPath = entry.repoPath ?? legacyPath;
      if (repoPath !== undefined && (typeof repoPath !== 'string' ||
          !/^[^/\\:]+(?:\/[^/\\:]+)*$/u.test(repoPath) || repoPath.split('/').some((part) => part === '..' || part === '.'))) {
        throw new Error('invalid manifest');
      }
      try {
        const installedHash = createHash('sha256').update(fs.readFileSync(entry.installed)).digest('hex');
        const expectedHash = runtimeExists
          ? createHash('sha256').update(fs.readFileSync(path.join(runtimeDir, repoPath ?? ''))).digest('hex')
          : entry.sha256;
        if (installedHash !== expectedHash) drift.push(entry.installed);
      } catch { drift.push(entry.installed); }
    }
    return { drift, runtimeHead };
  } catch {
    return { drift: ['manifest missing or invalid'], runtimeHead };
  }
}

function previousTaskMeasurement(file, conductorFile) {
  const unknown = { seconds: null, conductorPeakBytes: null };
  if (!file) return unknown;
  try {
    const index = JSON.parse(fs.readFileSync(file, 'utf8'));
    const run = index.tasks['factory-watchdog'].runs.at(-1);
    const seconds = Number.isFinite(run.durationMs) && run.durationMs >= 0 ? run.durationMs / 1000 : null;
    let conductorPeakBytes = null;
    try {
      const record = JSON.parse(fs.readFileSync(conductorFile, 'utf8'));
      const at = Date.parse(record.passTime);
      const start = Date.parse(run.start);
      const end = Date.parse(run.end);
      if (Number.isFinite(at) && Number.isFinite(start) && Number.isFinite(end) && at >= start && at <= end &&
          Number.isFinite(record.peakMemoryBytes) && record.peakMemoryBytes >= 0) {
        conductorPeakBytes = record.peakMemoryBytes;
      }
    } catch { /* The conductor may not have written a record for this run. */ }
    return { seconds, conductorPeakBytes };
  } catch {
    return unknown;
  }
}

function finding(id, classification, evidence, at, previous) {
  const since = previous?.find((entry) => entry.id === id && Number.isFinite(Date.parse(entry.since)))?.since ?? at;
  return {
    id, kind: 'task', subject: { name: 'Unravis-FactoryWatchdog' }, class: classification, since,
    evidence, suggestedAction: 'Investigate the scheduled task resource budget.',
    attempts: 0, lastAttemptAt: null, escalations: 1, lastEscalatedAt: at,
  };
}

export async function runWatchdog(paths, options = {}) {
  const monotonicNow = options.monotonicNow ?? (() => performance.now());
  const started = monotonicNow();
  const elapsed = () => Math.round(monotonicNow() - started);
  const mode = paths.act ? 'act' : 'dry-run';
  const now = paths.now();
  const generatedAt = iso(now);
  const base = { schema: 1, host: paths.hostDomain, generatedAt };
  const probes = { lookupWindows, checkHub, housekeeping: HOUSEKEEPING, ...options };
  // ONE facts reader per pass: git and gh are asked once, by the detector and the trigger alike.
  if (!probes.rcFacts && paths.rcslotDir && paths.releaseRepo) probes.rcFacts = gitFacts({ repo: paths.releaseRepo });
  // A manual dry-run never touches the state or escalation view of the scheduled --act run.
  const suffix = paths.act ? '' : '.dryrun';
  const stateFile = path.join(paths.stateDir, `watchdog${suffix}.json`);
  const moduleDir = path.dirname(fileURLToPath(import.meta.url));
  const installedDir = path.dirname(moduleDir);
  const installed = path.basename(moduleDir) === 'watchdog' && path.basename(installedDir) === 'watchdog';
  const manifestFile = options.manifestFile ?? (installed ? path.join(installedDir, 'install-hashes.json') : null);
  const runtimeDir = options.runtimeDir ?? path.join(path.dirname(installedDir), 'runtime');
  const taskLogIndex = options.taskLogIndex ?? (installed ? path.join(path.dirname(installedDir), 'logs', 'index.json') : null);
  const conductorFile = options.conductorFile ?? (installed ? path.join(path.dirname(installedDir), 'conductor.json') : null);
  fs.mkdirSync(paths.stateDir, { recursive: true });
  const result = await withWatchdogLock(stateFile, async () => {
    const { state: old, quarantined } = readState(stateFile);
    // Read before this pass can start the slot again: the new run overwrites the failure the owner has to hear about.
    const slotStatus = paths.rcslotDir ? readSlot(paths.rcslotDir).status : null;
    const { rows, unknown, unknownKinds, deadRecords, invalid, hub, packetActions, dependencies, rcTask } = await observe(paths, now, { ...probes, runtimeDir }, old.subjects);
    // Hash drift is a repair episode like a dependency that is down: opened at once (it is reported from the first run, as before), started
    // through Unravis-WatchdogRefresh with the usual backoff and three-start limit, then left for a person; the next run re-hashes.
    const checked = installCheck(manifestFile, runtimeDir);
    if (checked.drift.length) rows.push({ id: 'task:watchdog-hash', kind: 'task', subject: { name: 'Unravis-FactoryWatchdog' }, class: 'hash-drift', openAfter: 1,
      evidence: [checked.drift[0] === 'manifest missing or invalid' ? checked.drift[0] : `${checked.drift.length} installed task file(s) differ or are unavailable`],
      suggestedAction: `the watchdog starts scheduled task ${REFRESH_TASK} (Install-Watchdog.ps1 -Install from the runtime) and checks the hashes again`,
      exhaustedAction: `Installed watchdog files still differ after 3 starts of ${REFRESH_TASK}: run tools/factory/watchdog/Install-Watchdog.ps1 -Status, then -Install from the runtime, and read its task log (watchdog-refresh).` });
    const pulse = quietPulse(paths.stateDir, now);
    if (pulse) rows.push(pulse);
    const storage = storageRow(paths.stateDir, now, { remember: paths.act });
    if (storage) rows.push(storage);
    const outdated = maintRow(paths.stateDir, runtimeDir);
    if (outdated) rows.push(outdated);
    const { state, open } = updateEpisodes(old, rows, now, unknownKinds);
    const unknownRuns = state.subjects.hub?.unknownRuns ?? 0;
    const classifications = rows.filter((row) => row.class !== 'hub-unreachable' || unknownRuns >= 3);
    const counts = {};
    for (const row of classifications) counts[row.class] = (counts[row.class] ?? 0) + 1;
    if (deadRecords) counts['dead-record'] = deadRecords;
    const actions = [...packetActions];
    const ran = new Set();
    for (const { row, entry } of open) {
      const action = recoveryFor(row);
      if (!action || entry.attempts >= ATTEMPT_DELAYS.length || now < entry.nextAttemptAt) continue;
      const name = action.flat().join(' ');
      // Two problems with one remedy (Docker and the agent both restart through the redeploy task) start it once per run; the
      // start counts as an attempt for each of them, so their backoff and three-try limit stay in step.
      if (ran.has(name)) {
        if (paths.act) {
          entry.nextAttemptAt = now + ATTEMPT_DELAYS[entry.attempts++];
          entry.lastAttemptAt = now;
          entry.lastAttemptResult = `${name} (shared start)`;
        }
        continue;
      }
      ran.add(name);
      const resuming = action[1][1] === RESUME_TASK;
      if (!paths.act) {
        actions.push({ command: name, result: 'would run' });
        continue;
      }
      // Something already runs the release: do nothing and do not use up an attempt.
      if (resuming && releaseHeld(row.release.dataDir, options.releaseProbes)) {
        actions.push({ command: name, result: 'skipped: a release already runs' });
        continue;
      }
      entry.nextAttemptAt = now + ATTEMPT_DELAYS[entry.attempts++];
      entry.lastAttemptAt = now;
      entry.lastAttemptResult = `Attempted ${name}`;
      await writeJson(stateFile, state);
      let result = 'ran';
      try {
        await executeAction(action, options.execute, options.allow);
      } catch (error) {
        result = error instanceof BlockedAction ? 'blocked by allowlist' : 'failed';
      }
      entry.lastAttemptResult = `${name} ${result}`;
      actions.push({ command: name, result });
    }
    // Event-driven slot start: the same scheduled task, the same gates; only the 2 h wait is skipped when something changed.
    if (paths.rcslotDir) {
      try {
        const triggerFile = path.join(paths.stateDir, 'rc-trigger.json');
        const trigger = readTriggerState(triggerFile);
        const plan = await planSlotStart({
          rcslotDir: paths.rcslotDir, packetsDir: path.join(paths.stateDir, 'packets'), jobsDir: path.join(paths.stateDir, 'jobs'),
          ciStore: paths.ciStore, now, taskState: rcTask, lockHeld: (probes.slotLockHeld ?? slotLockHeld)(paths.rcslotDir),
          facts: probes.rcFacts ?? null, trigger,
        });
        const command = startTaskName(RC_SLOT_TASK);
        if (plan.start && !paths.act) actions.push({ command, result: `would run (${plan.reason})` });
        else if (plan.start) {
          // Recorded before the start, so a crash after it still counts against the bounds.
          await writeJson(triggerFile, recordStart(trigger, now, plan, 'starting'));
          let result = 'ran';
          try { await executeAction(startTask(RC_SLOT_TASK), options.execute, options.allow); } catch (error) { result = error instanceof BlockedAction ? 'blocked by allowlist' : 'failed'; }
          await writeJson(triggerFile, recordStart(trigger, now, plan, result));
          actions.push({ command, result: `${result} (${plan.reason}: ${plan.key})` });
        }
      } catch { unknown.push('unknown: rc slot trigger check failed'); }
    }
    const reportFile = path.join(paths.stateDir, `escalation${suffix}.json`);
    let previous = [];
    try { previous = JSON.parse(fs.readFileSync(reportFile, 'utf8')).open; } catch { /* first run */ }
    if (!Array.isArray(previous)) previous = [];
    const watchdogPeakBytes = (options.resourceUsage ?? process.resourceUsage)().maxRSS * 1024;
    const seconds = elapsed() / 1000;
    const task = previousTaskMeasurement(taskLogIndex, conductorFile);
    const taskSeconds = task.seconds;
    const measurement = { watchdogSeconds: seconds, watchdogPeakBytes, previousTaskSeconds: taskSeconds,
      previousConductorPeakBytes: task.conductorPeakBytes,
      ...(task.conductorPeakBytes === null ? {} : { taskPeakBytes: Math.max(watchdogPeakBytes, task.conductorPeakBytes) }) };
    if (taskLogIndex) {
      if (taskSeconds === null) unknown.push('unknown: previous scheduled task duration unavailable');
    }
    const findings = [];
    // Enforcement beyond the scheduled task's fifteen-minute ExecutionTimeLimit belongs to TSK-14.5. The previous task is the whole chain
    // (watchdog, sweep, runtime refresh, conductor, report: about 270 s), so it is told at ten of its fifteen minutes; the conductor has its
    // own memory budget (conduct.mjs, PLACEHOLDER_BUDGET_MB). The old 120 s and 100 MB for both were over on every pass (BL-1305).
    if (taskLogIndex && (seconds > 120 || taskSeconds > 600 || watchdogPeakBytes > 100 * 1024 * 1024 ||
        task.conductorPeakBytes > 256 * 1024 * 1024)) {
      findings.push(finding('task:watchdog-budget', 'resource-budget',
        [`watchdog ${seconds}s, peak ${watchdogPeakBytes} bytes; previous task ${taskSeconds ?? 'unknown'}s, conductor peak ${task.conductorPeakBytes ?? 'unknown'} bytes`], generatedAt, previous));
    }
    const report = { ...base, runtimeHead: checked.runtimeHead, open: [...escalation(open), ...findings], deadRecords, unknown, measurement,
      ...(Object.keys(dependencies).length ? { dependencies } : {}) };
    await writeJson(stateFile, state);
    await writeJson(reportFile, report);
    // Only the script itself brings a notifier (the last lines of this file): a test or a dry run never shows anything. Remembered before it is shown, so a crash
    // in between costs one notification instead of repeating it every ten minutes.
    if (paths.act && paths.rcslotDir && options.notify) {
      try {
        const alertFile = path.join(paths.stateDir, 'alerts.json');
        const pulls = await openPulls(options.alertExec);
        const before = readJson(alertFile);
        // A slot that stopped early names no earlier release: then the last one it named still counts.
        const latest = (slotStatus?.outcome === 'released' ? slotStatus.rc : slotStatus?.previous) || before?.latest || null;
        if (pulls === null) unknown.push('unknown: open pull requests could not be read');
        const plan = planAlerts(before, [...slotAlerts(slotStatus, now), ...episodeAlerts(report.open, now, latest), ...redPullAlerts({ now, pulls, claims: claimedThreads(paths.releaseRepo) })], now,
          { slotPassed: ['frozen', 'released'].includes(slotStatus?.outcome), over: (id) => isOver(id, { status: slotStatus, subjects: state.subjects, pulls, latest }) });
        const send = bundle(plan.send);
        const alertState = { ...keepShown(plan.state, send, now), latest };
        await writeJson(alertFile, alertState);
        const unshown = [];
        for (const item of send) {
          let result;
          try { result = await options.notify(item); } catch { result = 'not shown (failed)'; }
          actions.push({ command: `alert ${item.id}`, result });
          if (result === 'shown') continue;
          unshown.push(...(item.covers ?? [item]));
          delete alertState.shown[item.id];
        }
        const after = keepUnshown(alertState, unshown);
        if (unshown.length) await writeJson(alertFile, after);
        // New ones first: this run ends itself after 150 s, and a withdrawal is tried again at the next pass anyway.
        for (const id of plan.withdraw) {
          let result;
          try { result = await options.withdraw(id); } catch { result = 'not withdrawn (failed)'; }
          actions.push({ command: `withdraw alert ${id}`, result });
          if (result === 'withdrawn') delete after.shown[id];
        }
        if (plan.withdraw.length) await writeJson(alertFile, after);
      } catch { unknown.push('unknown: alerts could not be sent'); }
    }
    await writeLog(path.join(paths.stateDir, 'watchdog.log'), JSON.stringify({
      at: generatedAt, mode, runtimeHead: checked.runtimeHead, counts, open: report.open.length, actions, unknown, measurement,
      ...(quarantined ? { stateReset: `${path.basename(stateFile)} was invalid; moved to ${path.basename(quarantined)}` } : {}),
      elapsedMs: elapsed(),
    }));
    return { ...report, mode, classifications, counts, invalidRegistry: invalid, ...(quarantined ? { stateReset: true } : {}), hub: { ...hub, unknownRuns }, actions, elapsedMs: elapsed() };
  });
  return result ?? {
    ...base, mode, skipped: 'locked', classifications: [], counts: {}, open: [], actions: [], elapsedMs: elapsed(),
  };
}

export async function main(args, { env, clock, print = console.log, table = console.table, ...options } = {}) {
  const started = performance.now();
  const paths = buildPaths(args, env, clock);
  let result;
  try {
    result = await runWatchdog(paths, options);
  } catch (error) {
    if (error instanceof FactoryError) throw error;
    result = { error: 'Watchdog could not complete the run', elapsedMs: Math.round(performance.now() - started) };
  }
  if (paths.json) print(JSON.stringify(result));
  else if (result.error) print(`${result.error} | ${result.elapsedMs} ms`);
  else {
    table(result.classifications.map(({ subject, class: classification, activityAgeMinutes, reason }) => ({
      subject: subject.sessionId ?? subject.name ?? subject.id, class: classification, activityAgeMinutes, reason,
    })));
    print(`${result.mode} | ${result.skipped ?? `${result.classifications.length} subjects, ${result.open.length} open, ${result.invalidRegistry} invalid registry files`} | ${result.elapsedMs} ms`);
    for (const action of result.actions) print(`${action.result} | ${action.command}`);
  }
  return result;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  // A hung probe must not hold the lock: the run ends itself after 150 s (the task also has a 15 minute limit).
  setTimeout(() => { console.error('Watchdog exceeded 150 s and stopped'); process.exit(1); }, 150_000).unref();
  try {
    const result = await main(process.argv.slice(2), { notify: showToast, withdraw: withdrawToast });
    if (result.error) process.exitCode = 1;
  } catch (error) {
    console.error(error instanceof FactoryError ? error.message : 'Watchdog could not complete the run');
    process.exitCode = error instanceof FactoryError ? 2 : 1;
  }
}
