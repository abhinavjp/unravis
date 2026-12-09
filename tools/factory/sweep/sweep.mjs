#!/usr/bin/env node
// Deterministic hub-job sweep: records finished hub jobs and their outcomes and writes status.json.
// Never modifies the repo ledger; never throws on hub trouble.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { unlinkedCommits } from '../../ci/check-hub-trailer.mjs';
import { FactoryError, findRoot, parseArgs } from '../lib/cli-util.mjs';
import { appendAutoEntries, readAutoLedger, readLedger, readMergedLedger } from '../lib/ledger.mjs';
import { hubGet, selectJobs, fetchUsage, jobToEntry, knownIndex, loadLocalHub, loadRemoteHub, retryDelay } from './hub-jobs.mjs';
import { deriveEntry, checkMergedRange } from './match-outcome.mjs';
import { buildStatus, writeJsonAtomic, writeStatus } from './status.mjs';

const OPTIONS = {
  'data-dir': 'value', 'git-ref': 'value', 'status-file': 'value', 'no-hub': 'flag', 'dry-run': 'flag', json: 'flag', force: 'flag',
};
const USAGE = 'Usage: sweep.mjs [--root <repo>] [--data-dir <dir>] [--git-ref origin/develop] [--status-file <file>] [--no-hub] [--dry-run] [--json] [--force]';
const DEADLINE_MS = 40000;
const FIRST_RUN_WINDOW_S = 24 * 3600;
const PAGE_SIZE = 60;
const MAX_PAGES = 17;
const RC_TASK = 'Unravis rc slot';

export function shouldSkip({ taskRunning = false, releaseRunning = false } = {}) {
  if (taskRunning) return `scheduled task "${RC_TASK}" is running`;
  if (releaseRunning) return 'a release is running';
  return null;
}

const defaultRun = (cmd, args) => spawnSync(cmd, args, { encoding: 'utf8', timeout: 8000, maxBuffer: 8 * 1024 * 1024, windowsHide: true });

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
export function materialize(repo, ref, { fetchedAt = 0, now = Date.now(), fetchEvery = 3600_000, allowFetch = true } = {}) {
  const git = (args, timeout = 30000) => spawnSync('git', ['-C', repo, ...args], { encoding: 'utf8', timeout, windowsHide: true });
  let fetched = false;
  const remote = /^([^/]+)\/(.+)$/u.exec(ref);
  if (allowFetch && remote && now - fetchedAt >= fetchEvery) {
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

// The hub lists jobs newest first. Fall back to one page for legacy responses without a total.
export async function collectPagedJobs(hub, { since, deadline, retryMs, get = hubGet, isKnown = () => false, startOffset = 0 }) {
  const jobs = [];
  const seen = new Set();
  let newest = null;
  let offset = startOffset;
  for (let pageCount = 0; pageCount < MAX_PAGES; pageCount++) {
    const route = `/api/jobs?limit=${PAGE_SIZE}${offset ? `&offset=${offset}` : ''}`;
    const res = await get(hub, route, { deadline, retryMs });
    if (!res.ok) return res;
    const page = Array.isArray(res.data) ? res.data : res.data?.items;
    const total = res.data?.total;
    if (!Array.isArray(page) || page.length > PAGE_SIZE || (total !== undefined && (!Number.isSafeInteger(total) || total < 0))) return { ok: false, reason: 'malformed page' };
    const selected = selectJobs(page, { owners: hub.owners, since });
    for (const job of selected.jobs) {
      const id = String(job.id);
      if (seen.has(id)) continue;
      seen.add(id);
      if (isKnown(id)) {
        if (!startOffset) return { ok: true, jobs, newest, boundary: job };
        continue;
      }
      newest = Math.max(newest ?? 0, job.finished);
      jobs.push(job);
    }
    offset += page.length;
    // Test the watermark after the page, since finishes can be out of order within it.
    const latestFinish = selectJobs(page).newest;
    if (offset >= total || page.length < PAGE_SIZE || (latestFinish !== null && latestFinish < since)) return { ok: true, jobs, newest };
    if (total === undefined) return { ok: true, jobs, newest, truncated: true };
  }
  return { ok: true, jobs, newest, truncated: true, nextOffset: offset };
}

async function readPatch(hub, id, deadline) {
  const left = deadline - Date.now();
  if (left <= 0 || !hub.url) return undefined;
  try {
    const response = await fetch(`${hub.url}/api/jobs/${encodeURIComponent(id)}/patch`, {
      headers: { Authorization: `Bearer ${hub.token}`, 'User-Agent': 'ClaudeCodeHubClient/1.0' },
      signal: AbortSignal.timeout(Math.min(left, 8000)),
    });
    if (response.ok) return await response.text();
    if (response.status === 404) return '';
  } catch {
    // An unavailable patch leaves the outcome unresolved.
  }
}

function createOutcomeEvidence(repo, ref, { run, patchRead, trailerRun, deadline }) {
  function git(args) {
    if (Date.now() >= deadline) return undefined;
    try {
      const result = run('git', ['-C', repo, ...args]);
      if (!result?.error && result?.status === 0) return String(result.stdout ?? '');
    } catch {
      // Missing git evidence is inconclusive.
    }
  }

  let commits;
  let firstParents;
  const merges = new Map();
  return async (job, hub) => {
    if (commits === undefined) {
      // CI accepts legacy prose links too. Only exact Git trailers can supply outcome evidence.
      const log = git(['log', '-z', '--format=%H%x00%B%x00%(trailers:key=Hub-Job,valueonly,separator=%x2C)',
        '--regexp-ignore-case', '--grep=^[[:space:]]*Hub-Job:', '--topo-order', ref, '--']);
      commits = log === undefined ? null : new Map();
      const fields = log?.split('\0') ?? [];
      for (let i = 0; i + 2 < fields.length; i += 3) {
        const [sha, message, trailers] = fields.slice(i, i + 3);
        if (!sha || unlinkedCommits(`${sha}\0${message}\0`).length) continue;
        for (const value of trailers.split(',')) {
          const id = value.trim();
          if (/^\d+$/u.test(id) && !commits.has(id)) commits.set(id, sha);
        }
      }
    }
    if (!commits) return undefined;
    const sha = commits.get(String(job.id));
    if (!sha) return { unlinkedJob: true };
    if (firstParents === undefined) {
      const parents = git(['rev-list', '--first-parent', ref, '--']);
      firstParents = parents === undefined ? null : new Set(parents.trim().split(/\s+/u));
    }
    const merge = firstParents?.has(sha) ? sha : firstParents
      ? git(['rev-list', '--first-parent', '--ancestry-path', '--reverse', `${sha}..${ref}`, '--'])?.trim().split(/\s+/u)[0]
      : undefined;
    if (!merge) return { pr: { merged: true } };
    if (!merges.has(merge)) {
      const mergeDiff = git(['show', '--format=', '--patch', '--diff-merges=first-parent', '--no-ext-diff',
        '--no-textconv', '--no-color', '--default-prefix', merge, '--']);
      let unlinked = [];
      try {
        unlinked = checkMergedRange(`${merge}^1..${merge}`, { run: trailerRun });
      } catch {
        // Unlinked commits are advisory.
      }
      merges.set(merge, { mergeDiff, unlinked });
    }
    const merged = merges.get(merge);
    const patch = await patchRead(hub, job.id, deadline);
    return { ...merged, patch, pr: { merged: true } };
  };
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

  const repo = root;
  const prev = readJsonFile(stateFile);
  let fetchedAt = typeof prev.fetchedAt === 'number' ? prev.fetchedAt : 0;
  if (values['git-ref']) {
    try {
      const m = materialize(root, values['git-ref'], { fetchedAt, now: nowMs, allowFetch: !dryRun });
      if (m.fetched) fetchedAt = nowMs;
      root = m.dir;
      process.on('exit', () => fs.rmSync(m.dir, { recursive: true, force: true }));
    } catch (error) {
      console.error(`sweep: ${error.message}; using the working tree`);
    }
  }
  const auto = readAutoLedger(autoFile).entries;
  let repoEntries = [];
  try {
    repoEntries = readLedger(root);
  } catch {
    // Unreadable repo ledger: dedupe against auto entries only.
  }
  const repoKnown = knownIndex(repoEntries);
  const known = knownIndex([...repoEntries, ...auto.values()]);

  const candidates = new Map();
  const unlinked = new Set();
  const unlinkedJobs = new Set();
  const hubResults = [];
  const hubMarks = { ...prev.hubs };
  const backlogs = { ...prev.backlogs };
  let remoteOk = false;
  if (!noHub) {
    const remote = loadRemoteHub(env);
    const local = loadLocalHub(env);
    const targets = [remote.hub ?? { name: 'remote', failed: remote.reason }];
    if (local) targets.push(local);
    const hubs = new Map(targets.map((hub) => [hub.name, hub]));
    for (const entry of auto.values()) {
      const match = /^hub-(remote|local)-(.+)$/u.exec(entry.id);
      if (!match || repoKnown.has(match[1], match[2]) || entry.basis === 'claude-verified') continue;
      const [, name, id] = match;
      candidates.set(entry.id, { hub: hubs.get(name) ?? { name }, job: { id, finished: Date.parse(entry.at) / 1000 }, entry });
    }

    for (const hub of targets) {
      let result;
      try {
        const backlog = backlogs[hub.name];
        const since = backlog?.since ?? hubMarks[hub.name] ?? prev.sweptUntil ?? nowSec - FIRST_RUN_WINDOW_S;
        result = hub.failed ? { ok: false, reason: hub.failed } : await collectPagedJobs(hub, {
          since, deadline, retryMs, get: ctx.hubGet ?? hubGet,
          isKnown: (id) => known.has(hub.name, id),
          startOffset: backlog?.offset ?? 0,
        });
        if (result.ok) {
          const boundary = result.boundary && candidates.get(`hub-${hub.name}-${result.boundary.id}`);
          if (boundary) boundary.job = result.boundary;
          for (const job of [...result.jobs].sort((a, b) => a.finished - b.finished)) {
            try {
              const entry = jobToEntry(hub.name, job);
              candidates.set(entry.id, { job, hub, entry });
            } catch {
              // A record that cannot be mapped is skipped.
            }
          }
          const newest = backlog ? backlog.newest : result.newest;
          if (result.nextOffset) {
            backlogs[hub.name] = { since, offset: result.nextOffset, newest };
          } else if (!result.truncated) {
            delete backlogs[hub.name];
            if (newest !== null) hubMarks[hub.name] = Math.max(hubMarks[hub.name] ?? 0, newest);
          }
        }
      } catch (error) {
        result = { ok: false, reason: `error ${error?.name ?? ''}`.trim() };
      }
      // A local hub that is not running is skipped silently.
      if (hub.name === 'local' && !result.ok && result.reason.startsWith('network')) continue;
      if (hub.name === 'remote') remoteOk = result.ok;
      hubResults.push({ name: hub.name, ok: result.ok, reason: result.ok ? (result.truncated ? 'truncated' : null) : result.reason,
        jobs: result.ok ? result.jobs.length : 0, truncated: Boolean(result.truncated) });
    }
  }
  const attempted = hubResults.length;
  const okCount = hubResults.filter((h) => h.ok).length;
  const lastResult = noHub ? 'no-hub' : okCount === 0 ? 'unknown'
    : okCount === attempted && !hubResults.some((h) => h.truncated) ? 'ok' : 'partial';

  const usage = !noHub && remoteOk ? await fetchUsage({ env, deadline, retryMs }) : null;
  const run = ctx.run ?? defaultRun;
  const trailerRun = ctx.trailerRun ?? ((cmd, args) => run(cmd, ['-C', repo, ...args]));
  const readEvidence = ctx.outcomeEvidence ?? createOutcomeEvidence(repo, 'origin/develop', {
    run, patchRead: ctx.patchRead ?? readPatch, trailerRun, deadline,
  });
  const changes = [];
  const outcomes = { checked: candidates.size, known: 0, unknown: 0, byOutcome: {} };
  for (const [id, { job, hub, entry }] of candidates) {
    let resolved = entry;
    try {
      const evidence = await readEvidence(job, hub);
      if (evidence) {
        if (evidence.unlinkedJob) unlinkedJobs.add(id);
        for (const sha of evidence.unlinked ?? []) unlinked.add(sha);
        if (evidence.pr?.merged && evidence.range) {
          try {
            for (const sha of checkMergedRange(evidence.range, { run: trailerRun })) unlinked.add(sha);
          } catch {
            // A missing range is advisory.
          }
        }
        resolved = deriveEntry(entry, { ...evidence, finished: job.finished }, nowMs);
      }
    } catch {
      // Evidence failures leave the current outcome intact.
    }
    if (['unknown', 'unreviewed', 'pending'].includes(resolved.outcome)) outcomes.unknown++;
    else outcomes.known++;
    outcomes.byOutcome[resolved.outcome] = (outcomes.byOutcome[resolved.outcome] ?? 0) + 1;
    if (!auto.has(id) || entry !== resolved) changes.push(resolved);
  }

  const marks = Object.values(hubMarks).filter((n) => typeof n === 'number');
  const sweptUntil = marks.length ? Math.max(...marks, prev.sweptUntil ?? 0) : prev.sweptUntil ?? null;
  const lastRunAt = new Date(nowMs).toISOString();
  let applied;
  try {
    applied = dryRun ? changes : appendAutoEntries(autoFile, changes, auto);
  } catch (error) {
    console.error(`sweep: write failed (${error.code ?? error.name})`);
    return 1;
  }
  const added = applied.filter(({ id }) => !auto.has(id)).length;
  let merged;
  try {
    merged = readMergedLedger(root, autoFile);
  } catch {
    merged = [...readAutoLedger(autoFile).entries.values()];
  }
  if (dryRun) {
    const preview = new Map(merged.map((entry) => [entry.id, entry]));
    for (const entry of applied) preview.set(entry.id, entry);
    merged = [...preview.values()];
  }
  const status = buildStatus({
    root, now: new Date(nowMs), ledgerEntries: merged, usage,
    sweep: { lastRunAt, lastResult, sweptUntil, addedLastRun: added },
  });

  if (!dryRun) {
    try {
      writeJsonAtomic(stateFile, { sweptUntil, lastRunAt, lastResult, hubs: hubMarks, backlogs, fetchedAt });
      writeStatus(statusFile, status);
    } catch (error) {
      console.error(`sweep: write failed (${error.code ?? error.name})`);
      return 1;
    }
  }

  const { total, blocked, stale } = status.items;
  const line = `sweep: +${added} ledger entries, items ${total} (blocked ${blocked.length}, stale ${stale.length}), `
    + `usage ${pctText(status.usage.fiveHourPct)}/${pctText(status.usage.sevenDayPct)}%`
    + (lastResult === 'unknown' ? ' [hub unknown]' : lastResult === 'partial' ? ' [hub partial]' : '');
  if (values.json) out(JSON.stringify({ added, updated: applied.length - added, lastResult, hubs: hubResults, unlinked: [...unlinked], unlinkedJobs: [...unlinkedJobs], outcomes, dryRun, status }, null, 2));
  else {
    out(line + (dryRun ? ' (dry run)' : ''));
    for (const sha of unlinked) out(`unlinked: ${sha}`);
    for (const id of unlinkedJobs) out(`unlinked job: ${id}`);
  }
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
