// Dependency probes (BL-1212): Docker engine, the Home Stretch CI agent, the Home Stretch app and the Factory dashboard
// (and, for packet steps, whether storage has room). Each probe
// is cheap, has its own deadline and answers { ok, reason }. A probe that is down becomes a `dependency-down` row; the watchdog's
// episodes (two observations, then 5/15/45 minute backoff, three tries) start the existing scheduled task that brings it back, and
// the next run checks it with the same probe. What has no supported start mechanism is reported, never started by hand.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import http from 'node:http';
import { execFile } from 'node:child_process';
import { promisify } from 'node:util';
import { listenerIsMine } from '../../dashboard/peer.mjs';

export const REDEPLOY_TASK = 'Homestretch-AutoRedeploy';
export const DASHBOARD_TASK = 'Unravis-FactoryDashboard';
const AGENT_FRESH_MS = 5 * 60_000;
const run = promisify(execFile);

const local = (env) => env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');

export async function probeDocker({ env = process.env } = {}) {
  const exe = ['C:\\Program Files\\Docker\\Docker\\resources\\bin\\docker.exe'].find((file) => fs.existsSync(file)) ?? 'docker';
  try {
    const { stdout } = await run(exe, ['version', '--format', '{{.Server.Version}}'], { windowsHide: true, timeout: 15_000, env });
    return stdout.trim() ? { ok: true, reason: `engine ${stdout.trim()}` } : { ok: false, reason: 'docker answered without a server version' };
  } catch (error) {
    return { ok: false, reason: error.killed ? 'docker engine did not answer in 15 s' : 'docker engine is not running' };
  }
}

// The agent rewrites local.json (lastSeen) every few seconds while it runs; lastPost is legitimately old when it is idle.
export function probeAgent({ env = process.env, now = Date.now(), file } = {}) {
  file ??= path.join(local(env), 'Unravis', 'ci', 'store', 'agents', 'local.json');
  let record;
  try { record = JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/u, '')); } catch { return { ok: false, reason: `no agent record at ${file}` }; }
  const seen = Date.parse(record?.lastSeen ?? '');
  if (!Number.isFinite(seen)) return { ok: false, reason: 'agent record has no lastSeen' };
  const age = now - seen;
  if (age > AGENT_FRESH_MS) return { ok: false, reason: `agent last seen ${Math.round(age / 60_000)} min ago (${record.lastSeen})` };
  if (record.pausedBy) return { ok: true, reason: `agent paused by ${record.pausedBy}` };
  return { ok: true, reason: `agent ${record.state ?? 'up'}, seen ${Math.round(age / 1000)} s ago` };
}

// May heavy work start now? tools/maint/StorageGuard.ps1 writes the file. As in Home Stretch, only a fresh "no" holds: an old or
// missing file must not stop work for ever (noticing a stopped guard is lib/storage-watch.mjs's job).
export function probeStorageCapacity({ env = process.env, now = Date.now(), stateDir } = {}) {
  // maint/ sits beside the Factory state folder, so a sandboxed state folder never reads this PC's real file.
  const home = stateDir ? path.dirname(path.resolve(stateDir)) : path.join(local(env), 'Unravis');
  const file = path.join(home, 'maint', 'storage-state.json');
  let state = null;
  try { state = JSON.parse(fs.readFileSync(file, 'utf8').replace(/^\uFEFF/u, '')); } catch { /* no state holds nothing */ }
  const age = now - Date.parse(state?.ts ?? '');
  return state?.schema === 1 && state.admitHeavy === false && age <= 20 * 60_000 && age >= -AGENT_FRESH_MS
    ? { ok: false, reason: 'storage is under pressure: heavy work is held' } : { ok: true, reason: 'heavy work admitted' };
}

// homestretch.exe running and listening on a loopback port (the port changes between starts, so it is found by pid).
export async function probeHomestretchApp() {
  if (process.platform !== 'win32') return { ok: false, reason: 'Windows only' };
  try {
    const { stdout: list } = await run('tasklist.exe', ['/FI', 'IMAGENAME eq homestretch.exe', '/FO', 'CSV', '/NH'], { windowsHide: true, timeout: 10_000 });
    const pids = [...list.matchAll(/^"homestretch\.exe","(\d+)"/gimu)].map((m) => m[1]);
    if (!pids.length) return { ok: false, reason: 'homestretch.exe is not running' };
    const { stdout: net } = await run('netstat.exe', ['-ano', '-p', 'TCP'], { windowsHide: true, timeout: 10_000, maxBuffer: 4 * 1024 * 1024 });
    const port = net.split(/\r?\n/u).map((line) => line.trim().split(/\s+/u))
      .find((parts) => parts[3] === 'LISTENING' && pids.includes(parts[4]))?.[1]?.split(':').at(-1);
    return port ? { ok: true, reason: `listening on ${port}` } : { ok: false, reason: 'homestretch.exe runs but listens on no port' };
  } catch {
    return { ok: false, reason: 'could not list processes or ports' };
  }
}

export function probeHttp(url, timeoutMs = 3000) {
  return new Promise((resolve) => {
    const request = http.get(url, { timeout: timeoutMs }, (response) => {
      response.resume();
      resolve(response.statusCode === 200 ? { ok: true, reason: `${url} answered 200` } : { ok: false, reason: `${url} answered ${response.statusCode}` });
    });
    request.on('timeout', () => { request.destroy(); resolve({ ok: false, reason: `${url} did not answer in ${timeoutMs} ms` }); });
    request.on('error', () => resolve({ ok: false, reason: `${url} is not listening` }));
  });
}

// The status page must answer and be a build that reports its version: an older process left on the port is not the merged page.
export async function probeDashboard({ env = process.env, http: probe = probeHttp, mine = listenerIsMine } = {}) {
  const port = env?.UNRAVIS_DASHBOARD_PORT ?? 8791;
  const base = `http://127.0.0.1:${port}`;
  const health = await probe(`${base}/healthz`);
  if (!health.ok) return health;
  if (!await mine(port)) return { ok: false, reason: `the program answering on ${base} was not started by this Windows account` };
  const version = await probe(`${base}/api/version`);
  return version.ok ? health : { ok: false, reason: `an older status page build answers on ${base} (no /api/version)` };
}

// What each dependency is, how to probe it and what (if anything) restarts it. REDEPLOY_TASK runs auto-redeploy.ps1, which starts
// Docker Desktop when it is not running and restarts the agent; DASHBOARD_TASK (Start-Dashboard.ps1 -Install) serves the status page.
export const DEPENDENCIES = {
  docker: {
    probe: (ctx) => probeDocker(ctx), recovery: REDEPLOY_TASK,
    exhausted: 'Docker engine still down after 3 starts of Homestretch-AutoRedeploy. auto-redeploy.ps1 starts Docker Desktop only when its process is absent: if "Docker Desktop" runs with a dead engine, quit it from the tray and start it again.',
  },
  'homestretch-agent': {
    probe: (ctx) => probeAgent(ctx), recovery: REDEPLOY_TASK,
    exhausted: 'Home Stretch agent still silent after 3 starts of Homestretch-AutoRedeploy: read D:\\Projects\\unravis-ci-live\\auto-redeploy.log and serve.err.log.',
  },
  'homestretch-app': {
    probe: () => probeHomestretchApp(), recovery: null,
    exhausted: null, manual: 'Home Stretch app is not running: start it with D:\\Projects\\unravis-ci-live\\open-homestretch.ps1 (no scheduled task starts it).',
  },
  'storage-capacity': {
    probe: (ctx) => probeStorageCapacity(ctx), recovery: null, exhausted: null,
    manual: 'Storage is under pressure: heavy work waits until the storage guard admits it again.',
  },
  'factory-dashboard': {
    probe: (ctx) => probeDashboard(ctx), recovery: DASHBOARD_TASK,
    exhausted: 'Factory dashboard still not the merged build after 3 starts of Unravis-FactoryDashboard: run Start-Dashboard.ps1 -Status (it names an older process holding the port); -Install registers the task when it is missing.',
  },
};

/** Probes the named dependencies at once. Returns { results: { name: { ok, reason } }, rows }. */
export async function probeDependencies(names, { env = process.env, now = Date.now(), probes = {}, stateDir } = {}) {
  const results = {};
  await Promise.all(names.map(async (name) => {
    const spec = DEPENDENCIES[name];
    if (!spec) { results[name] = { ok: false, reason: 'unknown dependency' }; return; }
    try { results[name] = await (probes[name] ?? spec.probe)({ env, now, stateDir }); } catch { results[name] = { ok: false, reason: 'probe failed' }; }
  }));
  const rows = [];
  for (const name of names) {
    const result = results[name];
    if (result.ok) continue;
    const spec = DEPENDENCIES[name] ?? {};
    rows.push({
      id: `dep:${name}`, kind: 'dep', subject: { name }, class: 'dependency-down', reason: result.reason,
      evidence: [`${name}: ${result.reason}`], recoveryTask: spec.recovery ?? null,
      suggestedAction: spec.recovery ? `the watchdog starts scheduled task ${spec.recovery} and checks again` : spec.manual,
      exhaustedAction: spec.exhausted ?? spec.manual,
    });
  }
  return { results, rows };
}
