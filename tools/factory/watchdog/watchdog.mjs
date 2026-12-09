import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { FactoryError } from '../lib/cli-util.mjs';
import { BlockedAction, executeAction, HOUSEKEEPING, recoveryFor } from './lib/actions.mjs';
import { classifyHub, classifySession, classifyTasks, iso } from './lib/classify.mjs';
import { ATTEMPT_DELAYS, atomicWrite, escalation, readState, updateEpisodes, withWatchdogLock, writeLog } from './lib/episodes.mjs';
import { buildPaths } from './lib/paths.mjs';
import {
  checkHub, dockerStatus, filetime, liveness, lookupWindows, readDesktop, readRegistry,
  sessionActivity, taskBuckets, TASK_NAMES,
} from './lib/signals.mjs';

async function observe(paths, now, probes) {
  const { sessions, invalid } = readRegistry(paths.claudeHome);
  const desktop = readDesktop(paths.desktopRoot, now);
  const buckets = taskBuckets(paths.tempRoot);
  const candidates = sessions.filter((session) => session.pidDomain === paths.hostDomain).map((session) => session.pid);
  const names = [probes.housekeeping, ...TASK_NAMES.slice(1)];
  // One PowerShell process answers both lookups; a failed lookup yields null parts.
  const [lookup, hub] = await Promise.all([
    Promise.resolve().then(() => probes.lookupWindows([...new Set(candidates)], names)).catch(() => null),
    probes.checkHub(paths, now),
  ]);
  const starts = lookup?.starts instanceof Map ? lookup.starts : null;
  const tasks = Array.isArray(lookup?.tasks) ? lookup.tasks : null;
  const unknown = [];
  const unknownKinds = new Set();
  const deadPids = new Set();
  const rows = new Map();
  if (starts === null) { unknown.push('unknown: process start lookup failed'); unknownKinds.add('session'); }
  if (tasks === null) { unknown.push('unknown: scheduled task lookup failed'); unknownKinds.add('task'); }
  const docker = hub.status === 'unknown'
    ? await Promise.resolve().then(() => probes.dockerStatus()).catch(() => 'unknown') : null;
  if (hub.status === 'unknown') { unknown.push('unknown: local Runner Hub unreachable'); unknownKinds.add('job'); }
  if (docker === 'unknown') unknown.push('unknown: fj-hub container lookup failed');
  const jobs = hub.jobs.filter((job) => !job.stalled && job.deadline !== null);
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
  for (const row of classifyHub(hub, docker)) rows.set(row.id, row);
  for (const row of classifyTasks((tasks ?? []).filter((task) => names.includes(task?.name)), now, probes.housekeeping)) {
    rows.set(row.id, row);
  }
  return {
    rows: [...rows.values()].sort((a, b) => a.id < b.id ? -1 : Number(a.id > b.id)),
    hub: { status: hub.status, total: hub.total ?? null, docker }, unknown, unknownKinds, invalid, deadRecords: deadPids.size,
  };
}

const writeJson = (file, value) => atomicWrite(file, JSON.stringify(value) + '\n');

// The manifest is produced only by the installer. An ordinary repository
// invocation has no installed copy to check.
function installCheck(file) {
  if (!file) return { drift: [], unknown: [] };
  try {
    const manifest = JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/u, ''));
    if (manifest?.schema !== 1 || !Array.isArray(manifest.files) || !manifest.files.length) throw new Error('invalid manifest');
    const drift = [];
    const unknown = [];
    for (const entry of manifest.files) {
      if (!path.isAbsolute(entry.source ?? '') || !path.isAbsolute(entry.installed ?? '') ||
          !/^[a-f0-9]{64}$/u.test(entry.sha256 ?? '')) throw new Error('invalid manifest');
      let differs = false;
      for (const name of [entry.source, entry.installed]) {
        try {
          const digest = createHash('sha256').update(fs.readFileSync(name)).digest('hex');
          differs = differs || digest !== entry.sha256;
        } catch {
          unknown.push('unknown: installed task or repository file unavailable');
        }
      }
      if (differs) drift.push(entry.source);
    }
    return { drift, unknown: [...new Set(unknown)] };
  } catch {
    return { drift: [], unknown: ['unknown: installed task hash manifest unavailable or invalid'] };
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
    evidence, suggestedAction: classification === 'hash-drift'
      ? 'Review and reinstall the watchdog task from the repository.'
      : 'Investigate the scheduled task resource budget.',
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
  const probes = { lookupWindows, dockerStatus, checkHub, housekeeping: HOUSEKEEPING, ...options };
  // A manual dry-run never touches the state or escalation view of the scheduled --act run.
  const suffix = paths.act ? '' : '.dryrun';
  const stateFile = path.join(paths.stateDir, `watchdog${suffix}.json`);
  const moduleDir = path.dirname(fileURLToPath(import.meta.url));
  const installedDir = path.dirname(moduleDir);
  const installed = path.basename(moduleDir) === 'watchdog' && path.basename(installedDir) === 'watchdog';
  const manifestFile = options.manifestFile ?? (installed ? path.join(installedDir, 'install-hashes.json') : null);
  const taskLogIndex = options.taskLogIndex ?? (installed ? path.join(path.dirname(installedDir), 'logs', 'index.json') : null);
  const conductorFile = options.conductorFile ?? (installed ? path.join(path.dirname(installedDir), 'conductor.json') : null);
  fs.mkdirSync(paths.stateDir, { recursive: true });
  const result = await withWatchdogLock(stateFile, async () => {
    const { state: old, quarantined } = readState(stateFile);
    const { rows, unknown, unknownKinds, deadRecords, invalid, hub } = await observe(paths, now, probes);
    const { state, open } = updateEpisodes(old, rows, now, unknownKinds);
    const unknownRuns = state.subjects.hub?.unknownRuns ?? 0;
    const classifications = rows.filter((row) => row.class !== 'hub-unreachable' || unknownRuns >= 3);
    const counts = {};
    for (const row of classifications) counts[row.class] = (counts[row.class] ?? 0) + 1;
    if (deadRecords) counts['dead-record'] = deadRecords;
    const actions = [];
    for (const { row, entry } of open) {
      const action = recoveryFor(row, hub.docker);
      if (!action || entry.attempts >= ATTEMPT_DELAYS.length || now < entry.nextAttemptAt) continue;
      const name = action.flat().join(' ');
      if (!paths.act) {
        actions.push({ command: name, result: 'would run' });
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
    const checked = installCheck(manifestFile);
    unknown.push(...checked.unknown);
    const reportFile = path.join(paths.stateDir, `escalation${suffix}.json`);
    let previous = [];
    try { previous = JSON.parse(fs.readFileSync(reportFile, 'utf8')).open; } catch { /* first run */ }
    if (!Array.isArray(previous)) previous = [];
    const watchdogPeakBytes = (options.resourceUsage ?? process.resourceUsage)().maxRSS * 1024;
    const seconds = elapsed() / 1000;
    const task = previousTaskMeasurement(taskLogIndex, conductorFile);
    const taskSeconds = task.seconds;
    const measurement = { watchdogSeconds: seconds, watchdogPeakBytes, previousTaskSeconds: taskSeconds,
      previousConductorPeakBytes: task.conductorPeakBytes, taskPeakBytes: null };
    if (taskLogIndex) {
      if (taskSeconds === null) unknown.push('unknown: previous scheduled task duration unavailable');
      unknown.push('unknown: scheduled task peak memory unavailable');
    }
    const findings = [];
    if (checked.drift.length) findings.push(finding('task:watchdog-hash', 'hash-drift',
      [`${checked.drift.length} installed task file(s) differ from the installation hash`], generatedAt, previous));
    if (taskLogIndex && (seconds > 120 || taskSeconds > 120 || watchdogPeakBytes > 100 * 1024 * 1024 ||
        task.conductorPeakBytes > 100 * 1024 * 1024)) {
      findings.push(finding('task:watchdog-budget', 'resource-budget',
        [`watchdog ${seconds}s, peak ${watchdogPeakBytes} bytes; previous task ${taskSeconds ?? 'unknown'}s, conductor peak ${task.conductorPeakBytes ?? 'unknown'} bytes`], generatedAt, previous));
    }
    const report = { ...base, open: [...escalation(open), ...findings], deadRecords, unknown, measurement };
    await writeJson(stateFile, state);
    await writeJson(reportFile, report);
    await writeLog(path.join(paths.stateDir, 'watchdog.log'), JSON.stringify({
      at: generatedAt, mode, counts, open: report.open.length, actions, unknown, measurement,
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
  // A hung probe must not hold the lock: the run ends itself after 150 s (the task also has a 5 minute limit).
  setTimeout(() => { console.error('Watchdog exceeded 150 s and stopped'); process.exit(1); }, 150_000).unref();
  try {
    const result = await main(process.argv.slice(2));
    if (result.error) process.exitCode = 1;
  } catch (error) {
    console.error(error instanceof FactoryError ? error.message : 'Watchdog could not complete the run');
    process.exitCode = error instanceof FactoryError ? 2 : 1;
  }
}
