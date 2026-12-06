#!/usr/bin/env node
// Deterministic hub-job sweep: records finished hub jobs as unreviewed ledger entries and writes status.json.
// Never modifies the repo ledger; never throws on hub trouble.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { FactoryError, findRoot, parseArgs } from '../lib/cli-util.mjs';
import { readLedger, readMergedLedger } from '../lib/ledger.mjs';
import { collectJobs, fetchUsage, jobToEntry, knownIndex, loadLocalHub, loadRemoteHub, retryDelay } from './hub-jobs.mjs';
import { buildStatus, writeJsonAtomic, writeStatus } from './status.mjs';

const OPTIONS = {
  'data-dir': 'value', 'git-ref': 'value', 'status-file': 'value', 'no-hub': 'flag', 'dry-run': 'flag', json: 'flag', force: 'flag',
};
const USAGE = 'Usage: sweep.mjs [--root <repo>] [--data-dir <dir>] [--git-ref origin/develop] [--status-file <file>] [--no-hub] [--dry-run] [--json] [--force]';
const DEADLINE_MS = 40000;
const FIRST_RUN_WINDOW_S = 24 * 3600;
const RC_TASK = 'Unravis rc slot';

export function shouldSkip({ taskRunning = false, releaseRunning = false } = {}) {
  if (taskRunning) return `scheduled task "${RC_TASK}" is running`;
  if (releaseRunning) return 'a release is running';
  return null;
}

const defaultRun = (cmd, args) => spawnSync(cmd, args, { encoding: 'utf8', timeout: 8000, windowsHide: true });

// Windows only. Any error means "not busy".
export function detectBusy({ run = defaultRun, platform = process.platform } = {}) {
  const busy = { taskRunning: false, releaseRunning: false };
  if (platform !== 'win32') return busy;
  try {
    const task = run('schtasks', ['/Query', '/TN', RC_TASK, '/FO', 'CSV', '/NH']);
    busy.taskRunning = task?.status === 0 && /Running/u.test(String(task.stdout ?? ''));
  } catch {
    // Not busy.
  }
  try {
    const script = 'Get-CimInstance Win32_Process | Where-Object { $_.ProcessId -ne $PID -and $_.CommandLine -match '
      + "'Release\\.ps1|Promote-Develop\\.ps1' } | Select-Object -First 1 -ExpandProperty ProcessId";
    const proc = run('powershell', ['-NoProfile', '-Command', script]);
    busy.releaseRunning = proc?.status === 0 && String(proc.stdout ?? '').trim() !== '';
  } catch {
    // Not busy.
  }
  return busy;
}

// Read work items and the ledger from a git ref instead of the working tree (the scheduled task must not depend on which branch is
// checked out). Extracts only .forge and the ledger into a temp dir; fetches the ref at most once an hour. Returns { dir, fetched }.
export function materialize(repo, ref, { fetchedAt = 0, now = Date.now(), fetchEvery = 3600_000 } = {}) {
  const git = (args, timeout = 30000) => spawnSync('git', ['-C', repo, ...args], { encoding: 'utf8', timeout, windowsHide: true });
  let fetched = false;
  const remote = /^([^/]+)\/(.+)$/u.exec(ref);
  if (remote && now - fetchedAt >= fetchEvery) {
    fetched = git(['fetch', '-q', remote[1], remote[2]], 60000).status === 0;
  }
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-sweep-'));
  const tar = path.join(dir, 'x.tar');
  const archive = git(['archive', '--format=tar', '-o', tar, ref, '--', '.forge', 'docs/factory/ledger.jsonl']);
  if (archive.status !== 0) { fs.rmSync(dir, { recursive: true, force: true }); throw new Error(`git archive ${ref} failed`); }
  const unpack = spawnSync('tar', ['-xf', 'x.tar'], { cwd: dir, encoding: 'utf8', timeout: 30000, windowsHide: true });
  fs.rmSync(tar, { force: true });
  if (unpack.status !== 0) { fs.rmSync(dir, { recursive: true, force: true }); throw new Error('tar failed'); }
  return { dir, fetched };
}

function defaultDataDir(env) {
  const base = env.LOCALAPPDATA || path.join(os.homedir(), '.local', 'share');
  return path.join(base, 'Unravis', 'factory');
}

function readJsonFile(file) {
  try {
    const value = JSON.parse(fs.readFileSync(file, 'utf8'));
    return value && typeof value === 'object' ? value : {};
  } catch {
    return {};
  }
}

function readAutoRaw(file) {
  let text = '';
  try {
    text = fs.readFileSync(file, 'utf8');
  } catch {
    return { entries: [], text: '' };
  }
  const entries = [];
  for (const line of text.split('\n')) {
    try {
      const entry = JSON.parse(line);
      if (entry && typeof entry === 'object') entries.push(entry);
    } catch {
      // Skip a bad line.
    }
  }
  return { entries, text };
}

const pctText = (value) => (typeof value === 'number' ? String(Math.round(value)) : '?');

export async function main(args, ctx = {}) {
  const env = ctx.env ?? process.env;
  const out = ctx.out ?? ((line) => console.log(line));
  let values;
  let root;
  try {
    ({ values } = parseArgs(args, OPTIONS, [0]));
    if (!values.force) {
      const reason = shouldSkip((ctx.detectBusy ?? detectBusy)());
      if (reason) {
        out(`sweep: skipped (${reason})`);
        return 0;
      }
    }
    root = findRoot(values.root, env.FACTORY_ROOT);
  } catch (error) {
    if (!(error instanceof FactoryError)) throw error;
    console.error(`sweep: ${error.message}`);
    console.error(USAGE);
    return 2;
  }
  try {
    os.setPriority(process.pid, os.constants.priority.PRIORITY_BELOW_NORMAL);
  } catch {
    // Priority is best effort.
  }

  const deadline = Date.now() + (ctx.deadlineMs ?? DEADLINE_MS);
  const retryMs = retryDelay(env);
  const dryRun = Boolean(values['dry-run']);
  const noHub = Boolean(values['no-hub']);
  const dataDir = values['data-dir'] ?? env.UNRAVIS_FACTORY_DIR ?? defaultDataDir(env);
  const autoFile = path.join(dataDir, 'ledger-auto.jsonl');
  const stateFile = path.join(dataDir, 'sweep.json');
  const statusFile = values['status-file'] ?? path.join(dataDir, 'status.json');
  const nowMs = ctx.now ?? Date.now();
  const nowSec = nowMs / 1000;

  const prev = readJsonFile(stateFile);
  let fetchedAt = typeof prev.fetchedAt === 'number' ? prev.fetchedAt : 0;
  if (values['git-ref']) {
    try {
      const m = materialize(root, values['git-ref'], { fetchedAt, now: nowMs });
      if (m.fetched) fetchedAt = nowMs;
      root = m.dir;
      process.on('exit', () => fs.rmSync(m.dir, { recursive: true, force: true }));
    } catch (error) {
      console.error(`sweep: ${error.message}; using the working tree`);
    }
  }
  const auto = readAutoRaw(autoFile);
  let repoEntries = [];
  try {
    repoEntries = readLedger(root);
  } catch {
    // Unreadable repo ledger: dedupe against auto entries only.
  }
  const known = knownIndex([...repoEntries, ...auto.entries]);

  const added = [];
  const hubResults = [];
  const hubMarks = { ...(typeof prev.hubs === 'object' && prev.hubs ? prev.hubs : {}) };
  let remoteOk = false;
  if (!noHub) {
    const remote = loadRemoteHub(env);
    const local = loadLocalHub(env);
    const targets = [remote.hub ?? { name: 'remote', failed: remote.reason }];
    if (local) targets.push(local);
    for (const hub of targets) {
      let result;
      try {
        const since = hubMarks[hub.name] ?? prev.sweptUntil ?? nowSec - FIRST_RUN_WINDOW_S;
        result = hub.failed ? { ok: false, reason: hub.failed } : await collectJobs(hub, { since, deadline, retryMs });
        if (result.ok) {
          for (const job of [...result.jobs].sort((a, b) => a.finished - b.finished)) {
            if (known.has(hub.name, job.id)) continue;
            try {
              added.push(jobToEntry(hub.name, job));
              known.add(hub.name, job.id);
            } catch {
              // A record that cannot be mapped is skipped.
            }
          }
          if (result.newest !== null) hubMarks[hub.name] = Math.max(hubMarks[hub.name] ?? 0, result.newest);
        }
      } catch (error) {
        result = { ok: false, reason: `error ${error?.name ?? ''}`.trim() };
      }
      // A local hub that is not running is skipped silently.
      if (hub.name === 'local' && !result.ok && result.reason.startsWith('network')) continue;
      if (hub.name === 'remote') remoteOk = result.ok;
      hubResults.push({ name: hub.name, ok: result.ok, reason: result.ok ? null : result.reason, jobs: result.ok ? result.jobs.length : 0 });
    }
  }
  const attempted = hubResults.length;
  const okCount = hubResults.filter((h) => h.ok).length;
  const lastResult = noHub ? 'no-hub' : okCount === attempted && attempted > 0 ? 'ok' : okCount === 0 ? 'unknown' : 'partial';

  const usage = !noHub && remoteOk ? await fetchUsage({ env, deadline, retryMs }) : null;
  const marks = Object.values(hubMarks).filter((n) => typeof n === 'number');
  const sweptUntil = marks.length ? Math.max(...marks, prev.sweptUntil ?? 0) : prev.sweptUntil ?? null;
  const lastRunAt = new Date(nowMs).toISOString();

  let merged = [];
  try {
    merged = readMergedLedger(root, autoFile);
  } catch {
    merged = auto.entries;
  }
  const ledgerEntries = [...merged, ...added];
  const status = buildStatus({
    root, now: new Date(nowMs), ledgerEntries, usage,
    sweep: { lastRunAt, lastResult, sweptUntil, addedLastRun: added.length },
  });

  if (!dryRun) {
    try {
      fs.mkdirSync(dataDir, { recursive: true });
      if (added.length) {
        const lead = auto.text !== '' && !auto.text.endsWith('\n') ? '\n' : '';
        fs.appendFileSync(autoFile, lead + added.map((e) => JSON.stringify(e)).join('\n') + '\n');
      }
      writeJsonAtomic(stateFile, { sweptUntil, lastRunAt, lastResult, hubs: hubMarks, fetchedAt });
      writeStatus(statusFile, status);
    } catch (error) {
      console.error(`sweep: write failed (${error.code ?? error.name})`);
      return 1;
    }
  }

  const { total, blocked, stale } = status.items;
  const line = `sweep: +${added.length} ledger entries, items ${total} (blocked ${blocked.length}, stale ${stale.length}), `
    + `usage ${pctText(status.usage.fiveHourPct)}/${pctText(status.usage.sevenDayPct)}%`
    + (lastResult === 'unknown' ? ' [hub unknown]' : lastResult === 'partial' ? ' [hub partial]' : '');
  if (values.json) out(JSON.stringify({ added: added.length, lastResult, hubs: hubResults, dryRun, status }, null, 2));
  else out(line + (dryRun ? ' (dry run)' : ''));
  return 0;
}

if (process.argv[1] && fs.realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    process.exitCode = await main(process.argv.slice(2));
  } catch (error) {
    console.error(`sweep: ${error?.message ?? error}`);
    process.exitCode = 2;
  }
}
