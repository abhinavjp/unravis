import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { Worker, isMainThread, parentPort, workerData } from 'node:worker_threads';
import { fileURLToPath } from 'node:url';
import { collect, validateSnapshot } from './collect.mjs';
import { conductForBoard } from '../conduct/conduct.mjs';
import { readDailySnapshot } from '../conduct/snapshot.mjs';
import { readRounds } from '../rounds/read.mjs';
import { findRoot } from '../lib/cli-util.mjs';
import { runCommand } from '../lib/control.mjs';
import { createRunner } from '../observe/lib.mjs';

const maxTime = 55000;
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
    if (result?.unknown || typeof result?.value !== 'string') throw new Error('metrics unavailable');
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
        const durations = data.workflow_runs.filter((r) => r.event === event && ['success', 'failure'].includes(r.conclusion) &&
          Date.parse(r.updated_at) <= now())
          .map((r) => (Date.parse(r.updated_at) - Date.parse(r.run_started_at)) / 1000)
          .filter((n) => Number.isFinite(n) && n >= 0).sort((a, b) => a - b);
        return durations.length ? { n: durations.length, p90: durations[Math.min(durations.length - 1, Math.floor(0.9 * durations.length))] } : null;
      } catch { return null; }
    }));
    return { speed: { source: 'GitHub Actions, latest 12 Fast gate PR and CI push runs',
      observedAt: new Date(now()).toISOString(), pr: stats[0], ci: stats[1] } };
  } catch { return {}; }
}

// Sources are injectable for offline tests. Missing or failing sources stay
// missing; neither a partial plan nor an empty metric is presented as measured.
export async function collectLive({ root, env = process.env, stateDir, sources = {}, now = Date.now } = {}) {
  const getPlan = sources.conduct ?? ((options) => conductForBoard({ ...options, run: readCommand }));
  let input;
  try { input = await getPlan({ root, env, stateDir }); } catch { input = {}; }
  let rounds = input.rounds;
  if (!Array.isArray(rounds)) {
    try { rounds = await (sources.rounds ?? readRounds)({ root }); } catch { rounds = undefined; }
  }
  let daily;
  try { daily = await (sources.daily ?? dailyInput)(env, now); } catch { /* unknown */ }
  let metrics;
  try { metrics = await (sources.metrics ?? readMetrics)({ root, env, facts: input.facts, now }); } catch { /* unknown */ }
  const snapshot = collect({ conductor: input.conductor, facts: input.facts, rounds, daily, metrics: metrics ?? {}, now,
    resolves: sources.resolves ?? ((ref) => {
      try {
        // Only local evidence whose file currently exists is independently resolved.
        const file = ref.startsWith('file:') ? fileURLToPath(ref) : path.resolve(root, ref);
        if (!ref.startsWith('file:') && (ref.includes(':') || path.isAbsolute(ref) ||
            ref.split(/[\\/]/u).includes('..'))) return false;
        return fs.statSync(file).isFile();
      } catch { return false; }
    }) });
  if (validateSnapshot(snapshot).length) throw new Error('invalid board snapshot');
  return snapshot;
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
    let settled = false;
    const finish = (error, value) => {
      if (settled) return;
      settled = true;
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
    worker.once('message', (message) => {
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
  collectLive(workerData).then((snapshot) => parentPort.postMessage({ snapshot }),
    () => parentPort.postMessage({ error: true }));
}
