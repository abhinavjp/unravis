import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { Worker, isMainThread, parentPort, workerData } from 'node:worker_threads';
import { collect, validateSnapshot } from './collect.mjs';
import { conductForBoard } from '../conduct/conduct.mjs';
import { readDailySnapshot } from '../conduct/snapshot.mjs';
import { readRounds } from '../rounds/read.mjs';
import { findRoot } from '../lib/cli-util.mjs';
import { runCommand } from '../lib/control.mjs';
import { createRunner } from '../observe/lib.mjs';
import { readAutoLedger, readLedger } from '../lib/ledger.mjs';
import { readLiveness } from '../conduct/liveness.mjs';

const maxTime = 60000;
const sourceTime = 30000;
let active;

// Only the conductor's read-only commands are permitted through this runner.
function readCommand(command, args, root) {
  if (command === 'gh' && (args.length !== 2 || args[0] !== 'api' ||
      !args[1].startsWith('repos/{owner}/{repo}/'))) return { status: 1 };
  if (command === 'git' && !['show', 'status', 'rev-parse', 'for-each-ref', 'diff', 'merge-base'].includes(args[0])) return { status: 1 };
  if (!['gh', 'git'].includes(command)) return { status: 1 };
  return runCommand(command, args, root, (name, argv, options) => spawnSync(name, argv, {
    ...options, windowsHide: true, timeout: 2000, maxBuffer: 1024 * 1024,
    env: { ...options.env, GIT_OPTIONAL_LOCKS: '0' },
  }));
}

function localDir(env) {
  return path.join(env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'factory');
}

function boardLedger(root, env) {
  try {
    const repoFile = path.join(root, 'docs', 'factory', 'ledger.jsonl');
    const autoFile = path.join(env.UNRAVIS_FACTORY_DIR || localDir(env), 'ledger-auto.jsonl');
    const repoStat = fs.statSync(repoFile);
    if (!repoStat.isFile() || repoStat.size > 16 * 1024 * 1024) return null;
    const autoStat = fs.statSync(autoFile, { throwIfNoEntry: false });
    if (autoStat && (!autoStat.isFile() || autoStat.size > 16 * 1024 * 1024)) return null;
    const rows = readLedger(root);
    const auto = readAutoLedger(autoFile, { strict: true });
    if (auto.skipped || auto.needsNewline) return null;
    const ids = new Set(rows.map((row) => row.id));
    const jobs = [...rows, ...[...auto.entries.values()].filter((row) => !ids.has(row.id))]
      .filter((row) => row.harness === 'hub');
    return { entries: jobs.length, recent: jobs.slice(-100).reverse() };
  } catch { return null; }
}

function dailyInput(env, now) {
  let snapshot, summary;
  for (let days = 0; days < 90 && (!snapshot || !summary); days++) {
    const day = new Date(now() - days * 86400000).toISOString().slice(0, 10);
    if (!snapshot) {
      const result = readDailySnapshot(day, { env, now });
      if (!result.unknown) snapshot = result.value;
    }
    if (!summary) try {
      const file = path.join(localDir(env), 'board', `summary-${day}.json`);
      const stat = fs.lstatSync(file);
      if (!stat.isFile() || stat.size > 1024 * 1024) throw new Error('invalid summary');
      const value = JSON.parse(fs.readFileSync(file, 'utf8'));
      if (value.date !== day || !Array.isArray(value.decisions) || !Array.isArray(value.health)) throw new Error('invalid summary');
      summary = value;
    } catch { /* Missing or invalid days are not measurements. */ }
  }
  if (snapshot) return { ...snapshot, ...(summary ? { summary } : {}) };
  return summary ? { summary } : null;
}

// Match the board prototype's populations: PR Fast gate and push CI.
// Local pre-push timings are not full CI timings.
export async function readMetrics({ root, facts, now = Date.now, runner = createRunner({ timeoutMs: 4000 }) }) {
  if (facts?.github?.unknown || facts?.github?.value?.pulls?.unknown) return {};
  const gh = async (endpoint) => {
    const result = await runner.gh(['api', endpoint], { cwd: root, windowsHide: true });
    if (result?.unknown || typeof result?.value !== 'string') {
      const error = new Error('metrics unavailable');
      error.reason = result?.reason;
      throw error;
    }
    return JSON.parse(result.value);
  };
  try {
    const workflows = (await gh('repos/{owner}/{repo}/actions/workflows?per_page=100')).workflows;
    if (!Array.isArray(workflows) || workflows.length >= 100) return {};
    const selected = ['Fast gate', 'CI'].map((name) => workflows.filter((entry) => entry?.name === name && entry.state === 'active'));
    const stats = await Promise.all(selected.map(async (matches, index) => {
      try {
        if (matches.length !== 1 || !Number.isSafeInteger(matches[0].id) || matches[0].id < 1) return null;
        const event = index === 0 ? 'pull_request' : 'push';
        const data = await gh(`repos/{owner}/{repo}/actions/workflows/${matches[0].id}/runs?per_page=12&status=completed&event=${event}`);
        if (!Array.isArray(data.workflow_runs)) return null;
        const runs = data.workflow_runs.filter((r) => r.event === event && ['success', 'failure'].includes(r.conclusion))
          .map((r) => {
            const updated = Date.parse(r.updated_at);
            const ended = Number.isFinite(updated) ? updated : Date.parse(r.created_at);
            return { ended, duration: (ended - Date.parse(r.run_started_at)) / 1000 };
          }).filter((r) => Number.isFinite(r.ended) && r.ended <= now() && Number.isFinite(r.duration) && r.duration >= 0);
        const durations = runs.map((r) => r.duration).sort((a, b) => a - b);
        return durations.length ? { value: { n: durations.length, p90: durations[Math.min(durations.length - 1, Math.floor(0.9 * durations.length))] },
          newest: Math.max(...runs.map((r) => r.ended)) } : null;
      } catch (error) { return error?.reason === 'timeout' ? { reason: 'timeout' } : null; }
    }));
    const newest = stats.filter((stat) => Number.isFinite(stat?.newest)).map((stat) => stat.newest);
    return { speed: { source: 'GitHub Actions, latest 12 Fast gate PR and CI push runs',
      observedAt: newest.length ? new Date(Math.max(...newest)).toISOString() : null,
      pr: stats[0]?.value ?? null, ci: stats[1]?.value ?? null,
      ...(stats.some((stat) => stat?.reason === 'timeout') ? { unknown: true, reason: 'timeout' } : {}) } };
  } catch (error) { return error?.reason === 'timeout' ? { speed: { unknown: true, reason: 'timeout' } } : {}; }
}

function repoPath(root, ref) {
  try {
    if (/^[a-z][a-z\d+.-]*:/iu.test(ref) && !(process.platform === 'win32' && path.isAbsolute(ref)) ||
        path.win32.isAbsolute(ref) && !path.isAbsolute(ref)) return null;
    const relative = path.relative(root, path.resolve(root, ref));
    if (!relative || relative === '..' || relative.startsWith(`..${path.sep}`) || path.isAbsolute(relative)) return null;
    return relative.split(path.sep).join('/');
  } catch { return null; }
}

function resolveEvidence(root, ref, rev, timeout) {
  const file = repoPath(root, ref);
  if (!file || !/^(?:[a-f\d]{40}|[a-f\d]{64})$/iu.test(rev ?? '')) return false;
  const result = spawnSync('git', ['cat-file', '-e', `${rev}:${file}`], {
    cwd: root, windowsHide: true, timeout, stdio: 'ignore',
    env: { ...process.env, GIT_OPTIONAL_LOCKS: '0' },
  });
  return result.status === 0;
}

function repoName(root) {
  const result = spawnSync('git', ['remote', 'get-url', 'origin'], { cwd: root, windowsHide: true,
    timeout: 2000, encoding: 'utf8', maxBuffer: 8192 });
  if (result.status !== 0) return null;
  const remote = result.stdout.trim();
  let pathname;
  try {
    if (/^[a-z][a-z\d+.-]*:\/\//iu.test(remote)) {
      const url = new URL(remote);
      if (!['https:', 'http:', 'ssh:', 'git:'].includes(url.protocol) || !url.hostname) return null;
      pathname = url.pathname;
    } else {
      const match = /^(?:[^/@:\s]+@)?[^/:\s]+:([^/].*)$/u.exec(remote);
      if (!match) return null;
      pathname = match[1];
    }
    const match = /^\/?([a-z\d_.-]+)\/([a-z\d_.-]+?)(?:\.git)?\/?$/iu.exec(pathname);
    return match ? `${match[1]}/${match[2]}` : null;
  } catch { return null; }
}

// Redact profile file URLs everywhere, including nested last-known data.
function redact(value, root, env) {
  const profiles = [env.USERPROFILE, env.HOME, env.LOCALAPPDATA, os.homedir()].filter(Boolean);
  const clean = (text) => text.replace(/file:\/\/[^\s"'<>]+/giu, (ref) => {
    try {
      const url = new URL(ref);
      if (url.protocol !== 'file:' || url.hostname && url.hostname !== 'localhost') return ref;
      let file = decodeURIComponent(url.pathname);
      const windows = /^\/[a-z]:\//iu.test(file);
      if (windows) file = file.slice(1).replaceAll('/', '\\');
      const impl = windows ? path.win32 : path;
      const contained = (dir) => {
        if (!dir || impl.isAbsolute(dir) === false) return false;
        const relative = impl.relative(impl.resolve(dir), impl.resolve(file));
        return relative === '' || relative !== '..' && !relative.startsWith(`..${impl.sep}`) && !impl.isAbsolute(relative);
      };
      if (contained(root)) return impl.relative(impl.resolve(root), impl.resolve(file)).split(impl.sep).join('/') || 'local-state:repo';
      if (profiles.some(contained)) {
        if (profiles.some((dir) => dir && impl.isAbsolute(dir) &&
          impl.relative(impl.resolve(dir), impl.resolve(file)) === '')) return 'local-state:profile';
        const name = impl.basename(file).replace(/[^a-z\d_.-]/giu, '_');
        return `local-state:${name || 'profile'}`;
      }
    } catch { /* Leave unrelated or malformed references unchanged. */ }
    return ref;
  });
  if (typeof value === 'string') return clean(value);
  if (Array.isArray(value)) return value.map((entry) => redact(entry, root, env));
  if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value)
    .map(([key, entry]) => [clean(key), redact(entry, root, env)]));
  return value;
}

async function bounded(fn, ms) {
  let timer;
  try {
    return await Promise.race([Promise.resolve().then(fn),
      new Promise((resolve) => { timer = setTimeout(() => resolve({ unknown: true, reason: 'timeout' }), ms); })]);
  } catch (error) { return { unknown: true, reason: error?.code === 'PASS_DEADLINE' ? 'timeout' : 'error' }; }
  finally { clearTimeout(timer); }
}

function sourceStatus(value, reason) {
  return value?.unknown ? { unknown: true, reason: value.reason === 'budget' ? 'timeout' : value.reason }
    : value ? { unknown: false } : { unknown: true, reason: reason ?? 'unavailable' };
}

function observerStatus(facts, reason) {
  return { github: sourceStatus(facts.github?.value?.pulls?.unknown ? facts.github.value.pulls : facts.github, reason),
    git: sourceStatus(facts.git, reason) };
}

function hubStatus(hub, reason) {
  if (!hub || hub.unknown) return sourceStatus(hub, reason);
  return Object.fromEntries(Object.entries(hub).map(([name, value]) => [name, sourceStatus(value)]));
}

// Sources are injectable for offline tests. Missing or failing sources stay
// missing; neither a partial plan nor an empty metric is presented as measured.
export async function collectLive({ root, env = process.env, stateDir, sources = {}, now = Date.now,
  sourceTimeoutMs = sourceTime, onProgress } = {}) {
  const getPlan = sources.conduct ?? ((options) => conductForBoard({ ...options, run: readCommand }));
  const repo = repoName(root);
  let partialFacts, progressInput, progressRounds, progressDaily, progressMetrics, progressLedger;
  const liveness = readLiveness({ env, now });
  const conductorWithLiveness = (conductor) => conductor ? { ...conductor, liveness } : conductor;
  const progress = () => {
    if (!onProgress) return;
    try {
      const facts = { ...(progressInput?.facts ?? partialFacts), ledger: progressLedger, repo, host: 'local', rawHost: os.hostname() };
      const result = collect({ conductor: conductorWithLiveness(progressInput?.conductor), facts,
        rounds: progressInput?.rounds ?? progressRounds,
        daily: progressDaily, metrics: progressMetrics ?? { speed: { unknown: true, reason: 'pending' } }, now });
      if (!progressInput?.conductor) result.sources.conductor = { unknown: true, reason: progressInput?.reason ?? 'pending' };
      result.sources.observer = partialFacts || progressInput?.facts
        ? observerStatus(facts, progressInput?.reason) : { unknown: true, reason: 'pending' };
      result.sources.hub = hubStatus(facts.hub, progressInput?.reason ?? 'pending');
      result.sources.usage = sourceStatus(facts.usage, progressInput?.reason ?? 'pending');
      result.sources.metrics = progressMetrics?.speed?.unknown ? { unknown: true, reason: progressMetrics.speed.reason }
        : progressMetrics ? { unknown: false } : { unknown: true, reason: 'pending' };
      onProgress(redact(result, root, env));
    } catch { /* A later source can still supply a usable snapshot. */ }
  };
  const roundsPromise = bounded(() => (sources.rounds ?? readRounds)({ root }), sourceTimeoutMs)
    .then((value) => { if (Array.isArray(value)) { progressRounds = value; progress(); } return value; });
  const dailyPromise = bounded(() => (sources.daily ?? dailyInput)(env, now), sourceTimeoutMs)
    .then((value) => { if (value && !value.unknown) { progressDaily = value; progress(); } return value; });
  const metricsPromise = bounded(() => (sources.metrics ?? readMetrics)({ root, env, now }), sourceTimeoutMs)
    .then((value) => { if (value && !value.unknown) { progressMetrics = value; progress(); } return value; });
  const ledgerPromise = bounded(() => (sources.ledger ?? boardLedger)(root, env), sourceTimeoutMs)
    .then((value) => { if (value && !value.unknown) { progressLedger = value; progress(); } return value; });
  const inputPromise = bounded(() => getPlan({ root, env, stateDir, deadlineMs: sourceTimeoutMs,
    observerMs: Math.min(25000, sourceTimeoutMs * 0.8), hubMs: Math.min(9000, sourceTimeoutMs * 0.6),
    onFacts: (facts) => { partialFacts = facts; progress(); } }), sourceTimeoutMs)
    .then((value) => { progressInput = value; progress(); return value; });
  const [inputResult, fallbackRounds, dailyResult, metricsResult, ledgerResult] = await Promise.all([
    inputPromise, roundsPromise, dailyPromise, metricsPromise, ledgerPromise,
  ]);
  const input = inputResult?.unknown ? { facts: partialFacts } : inputResult ?? {};
  const rounds = Array.isArray(input.rounds) ? input.rounds : Array.isArray(fallbackRounds) ? fallbackRounds : undefined;
  const daily = dailyResult?.unknown ? null : dailyResult;
  const metrics = metricsResult?.unknown ? { speed: metricsResult } : metricsResult ?? {};
  const facts = { ...input.facts, ledger: ledgerResult?.unknown ? null : ledgerResult, repo, host: 'local', rawHost: os.hostname() };
  const evidenceDeadline = performance.now() + 5000;
  const evidenceCache = new Map();
  const resolves = sources.resolves ?? ((ref, rev) => {
    const key = JSON.stringify([ref, rev]);
    if (!evidenceCache.has(key)) {
      const remaining = Math.floor(evidenceDeadline - performance.now());
      evidenceCache.set(key, remaining > 0 && resolveEvidence(root, ref, rev, Math.min(500, remaining)));
    }
    return evidenceCache.get(key);
  });
  const snapshot = collect({ conductor: conductorWithLiveness(input.conductor), facts, rounds, daily, metrics, now,
    resolves });
  if (inputResult?.unknown) snapshot.sources.conductor = inputResult;
  snapshot.sources.metrics = metricsResult?.unknown ? metricsResult
    : metricsResult?.speed?.unknown ? { unknown: true, reason: metricsResult.speed.reason } : { unknown: false };
  snapshot.sources.hub = hubStatus(facts.hub, inputResult?.reason);
  snapshot.sources.usage = sourceStatus(facts.usage, inputResult?.reason);
  if (snapshot.sources.usage.unknown) {
    snapshot.details.hubLoad.fiveHour.reason = snapshot.sources.usage.reason;
    snapshot.details.hubLoad.sevenDay.reason = snapshot.sources.usage.reason;
  }
  snapshot.sources.observer = observerStatus(facts, inputResult?.reason);
  const sanitized = redact(snapshot, root, env);
  if (validateSnapshot(sanitized).length) throw new Error('invalid board snapshot');
  return sanitized;
}

// Isolate synchronous readers and heap allocations so the HTTP server retains
// a hard deadline even if a reader blocks. External command output is capped.
export async function collectSnapshot({ root, timeoutMs = maxTime } = {}) {
  if (!isMainThread) throw new Error('nested board collector');
  root = findRoot(root);
  if (!Number.isFinite(timeoutMs) || timeoutMs <= 0 || timeoutMs > maxTime) throw new Error('invalid collector deadline');
  if (active) {
    if (active.root !== root) throw new Error('board collector busy');
    return active.promise;
  }
  const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-board-'));
  const rssLimit = process.memoryUsage.rss() + 192 * 1024 * 1024;
  let worker;
  try {
    worker = new Worker(new URL('./live.mjs', import.meta.url), {
      workerData: { root, stateDir: temp },
      resourceLimits: { maxOldGenerationSizeMb: 128, maxYoungGenerationSizeMb: 16, stackSizeMb: 4 },
    });
  } catch (error) {
    fs.rmSync(temp, { recursive: true, force: true });
    throw error;
  }
  const promise = new Promise((resolve, reject) => {
    let settled = false, partial;
    const finish = (error, value) => {
      if (settled) return;
      settled = true;
      if (error && partial) {
        value = partial;
        const reason = /deadline/u.test(error.message) ? 'timeout' : 'unavailable';
        for (const source of Object.values(value.sources)) {
          if (source?.reason === 'pending') source.reason = reason;
        }
        if (value.numbers.speed.reason === 'pending') value.numbers.speed.reason = reason;
        error = null;
      }
      clearTimeout(timer);
      clearInterval(memoryWatch);
      const cleanup = () => {
        try { fs.rmSync(temp, { recursive: true, force: true }); }
        catch { error ??= new Error('board temporary state cleanup failed'); }
        if (error) reject(error); else resolve(value);
      };
      worker.terminate().then(cleanup, cleanup);
    };
    const timer = setTimeout(() => finish(new Error('board collector deadline exceeded')), timeoutMs);
    const memoryWatch = setInterval(() => {
      if (process.memoryUsage.rss() > rssLimit) finish(new Error('board collector memory limit exceeded'));
    }, 100);
    worker.on('message', (message) => {
      if (message.progress) {
        if (!validateSnapshot(message.progress).length) partial = message.progress;
        return;
      }
      if (message.error) return finish(new Error('board collection unavailable'));
      const errors = validateSnapshot(message.snapshot);
      finish(errors.length ? new Error('invalid board snapshot') : null, message.snapshot);
    });
    worker.once('error', () => finish(new Error('board collection unavailable')));
    worker.once('exit', () => finish(new Error('board collection unavailable')));
  }).finally(() => { active = undefined; });
  active = { root, promise };
  return promise;
}

if (!isMainThread && workerData?.stateDir && parentPort) {
  collectLive({ ...workerData, onProgress: (progress) => parentPort.postMessage({ progress }) })
    .then((snapshot) => parentPort.postMessage({ snapshot }),
    () => parentPort.postMessage({ error: true }));
}
