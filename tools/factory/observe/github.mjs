import fs from 'node:fs/promises';
import { randomUUID } from 'node:crypto';
import os from 'node:os';
import path from 'node:path';
import { Budget, createRunner, guard, observed, unknown } from './lib.mjs';
import { exactMatch } from '../lib/derived-done.mjs';

const PAGE_SIZE = 20;
// 100 rows of pull-request JSON exceed the runner output cap (measured: output-cap on this repo), so pages stay at 60.
const PULL_PAGE_SIZE = 60;
const PULL_PATH = 'repos/{owner}/{repo}/pulls';
const BRANCH_PAGE_SIZE = 10;
const LOOKUP_CAP = 200;
const READ_CONCURRENCY = 4;
const ROUTING_URL = new URL('../routing.json', import.meta.url);
// routing.json lists required job/check names. Workflow display names are mapped here.
const REQUIRED_WORKFLOW_FOR_CHECK = { 'fast-build': 'Fast gate' };
const RED_CONCLUSIONS = ['failure', 'timed_out', 'action_required', 'startup_failure'];

// Limit actual runner calls, rather than whole lists, so paginated reads can share the pool.
function createPool(concurrency) {
  let active = 0;
  let budgetFailure;
  const queue = [];
  function drain() {
    while (queue.length && (budgetFailure || queue[0].cancelled() || active < concurrency)) {
      const { fn, resolve, reject, cancelled } = queue.shift();
      if (budgetFailure || cancelled()) {
        resolve(budgetFailure ?? unknown('cancelled'));
        continue;
      }
      active++;
      Promise.resolve().then(() => cancelled() ? unknown('cancelled') : fn()).then((result) => {
        if (result?.unknown && result.reason === 'budget') budgetFailure ??= result;
        resolve(result);
      }, reject).finally(() => {
        active--;
        drain();
      });
    }
  }
  return (fn, cancelled = () => false) => new Promise((resolve, reject) => {
    queue.push({ fn, resolve, reject, cancelled });
    drain();
  });
}

function commandFailure(failure) {
  if (failure?.reason && failure.reason !== 'command') {
    return failure.unknown ? failure : unknown(failure.reason);
  }
  const stderr = String(failure?.stderr ?? '');
  if (/\b(?:403|429)\b|rate limit/i.test(stderr)) return unknown('rate-limit');
  if (/\b401\b/i.test(stderr)) return unknown('auth');
  if (/\bspawn gh(?:\.exe)? ENOENT\b|\bgh(?:\.exe)?: (?:command not found|not found|no such file or directory)\s*$|\bcommand not found: gh\b|['"]gh(?:\.exe)?['"] is not recognized/im.test(stderr)) {
    return unknown('gh-missing');
  }
  // The shared runner drops stderr on command errors, so its generic reason stays command.
  return failure?.unknown ? failure : unknown('command');
}

// The pull list is projected server-side with gh --jq: full PR JSON is about 20 KB a row and overflows the runner output cap.
// Only fields the factory reads are kept (body for item matching; head/base repo names for the fork checks).
const PULL_FIELDS = 'del(._links,.head.user,.base.user,.requested_reviewers,.requested_teams,.assignees,.assignee,.milestone) | .head.repo |= (if . then {full_name,fork} else . end) | .base.repo |= (if . then {full_name} else . end)';
const PULL_PROJECTION = `map(${PULL_FIELDS})`;
const emptyLookups = () => ({ branches: {}, numbers: {}, unknown: [] });

async function readRows(runner, path, key, jq, single = false) {
  let result;
  try {
    result = await runner.gh(jq ? ['api', path, '--jq', jq] : ['api', path]);
  } catch (error) {
    return commandFailure(error);
  }
  if (result?.unknown) return commandFailure(result);

  let data;
  try {
    data = JSON.parse(result?.value);
  } catch {
    return unknown('invalid json');
  }
  const rows = single ? [data] : key ? data?.[key] : data;
  if (!Array.isArray(rows) || !rows.every((row) => row && typeof row === 'object' && !Array.isArray(row))) {
    return unknown('invalid response');
  }
  return rows;
}

const pullNumber = (number) => Number.isSafeInteger(number) && number > 0;
const merged = (pr) => pullNumber(pr?.number) && pr.state === 'closed' && Number.isFinite(Date.parse(pr.merged_at));

function defaultLookupCache() {
  const local = process.env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  return path.isAbsolute(local) ? path.join(local, 'Unravis', 'factory', 'merged-pulls.json') : null;
}

async function loadLookupCache(file) {
  try {
    const rows = JSON.parse(await fs.readFile(file, 'utf8'));
    if (Array.isArray(rows) && rows.every(merged)) return { rows, rewrite: false };
  } catch (error) {
    if (error.code === 'ENOENT') return { rows: [], rewrite: false };
  }
  return { rows: [], rewrite: true };
}

async function saveLookupCache(file, rows) {
  const temp = `${file}.${randomUUID()}.tmp`;
  await fs.mkdir(path.dirname(file), { recursive: true });
  try {
    await fs.writeFile(temp, JSON.stringify([...rows]));
    await fs.rename(temp, file);
  } finally {
    await fs.rm(temp, { force: true });
  }
}

export async function readPullLookups({ runner, budget = new Budget(), pulls = [], links = [],
  lookups: priorLookups, cachePath = defaultLookupCache() }) {
  const lookups = { numbers: { ...priorLookups?.numbers }, branches: { ...priorLookups?.branches },
    unknown: [...(priorLookups?.unknown ?? [])] };
  const prior = { lookups: priorLookups };
  const requests = new Map();
  for (const link of links) {
    const { pr, branch } = link;
    if (pulls.some((row) => exactMatch(link, row, prior))) continue;
    if (pr != null) {
      delete lookups.numbers[pr];
      requests.set(`number:${pr}`, { number: pr });
    } else if (typeof branch === 'string' && branch) {
      delete lookups.branches[branch];
      requests.set(`branch:${branch}`, { branch });
    }
  }
  if (!requests.size) return { pulls, lookups };

  const cached = cachePath ? await guard(() => loadLookupCache(cachePath), { budget }) : null;
  const cache = new Map(cached?.rows?.map((pr) => [pr.number, pr]));
  const listedRepo = pulls.find((pr) => pr.base?.repo?.full_name)?.base.repo.full_name;
  const pool = createPool(READ_CONCURRENCY);
  const pending = [...requests.values()];
  let reads = 0;
  const results = await Promise.all(pending.map(async (request) => {
    const { number, branch } = request;
    const byNumber = number != null;
    if (byNumber && !pullNumber(number)) return unknown('invalid pull number');
    // The merged PR row is immutable, but the set of PRs for its branch can change.
    const hit = byNumber && cache.get(number);
    if (hit && (!listedRepo || hit.base?.repo?.full_name === listedRepo)) return [hit];
    if (reads >= LOOKUP_CAP) return unknown('lookup cap');
    reads++;
    return pool(() => guard(async () => {
      const endpoint = byNumber ? `${PULL_PATH}/${number}`
        : `${PULL_PATH}?state=all&head={owner}:${encodeURIComponent(branch)}&per_page=${BRANCH_PAGE_SIZE}`;
      const rows = await readRows(runner, endpoint, undefined, byNumber ? PULL_FIELDS : PULL_PROJECTION, byNumber);
      if (rows.unknown) return rows;
      if (!rows.every((pr) => pullNumber(pr.number) && (byNumber ? pr.number === number : pr.head?.ref === branch))) {
        return unknown('invalid response');
      }
      return rows;
    }, { budget, timeoutMs: budget.remaining() }));
  }));

  let rewrite = cached?.rewrite;
  const pullsByNumber = new Map(pulls.map((pr) => [pr.number, pr]));
  const branches = new Map(Object.entries(lookups.branches));
  for (const [index, request] of pending.entries()) {
    const rows = results[index];
    if (rows.unknown) {
      lookups.unknown.push({ ...request, reason: rows.reason });
      continue;
    }
    if (request.number != null) lookups.numbers[request.number] = true;
    else branches.set(request.branch, {
      complete: rows.length < BRANCH_PAGE_SIZE, numbers: [...new Set(rows.map((pr) => pr.number))],
    });
    for (const pr of rows) {
      if (request.number != null || lookups.numbers[pr.number] !== true) pullsByNumber.set(pr.number, pr);
      if (merged(pr) && (!cache.has(pr.number) || cache.get(pr.number).base?.repo?.full_name !== pr.base?.repo?.full_name)) {
        cache.set(pr.number, pr);
        rewrite = true;
      }
    }
  }
  lookups.branches = Object.fromEntries(branches);
  if (cachePath && rewrite) await guard(() => saveLookupCache(cachePath, cache.values()), { budget });
  return { pulls: [...pullsByNumber.values()], lookups };
}

// pullCap bounds each PR list (newest first); only open PRs need head reads.
export async function readGithub({ runner = createRunner(), cap = 100, pullCap = 1000, perPage = PAGE_SIZE,
  closedHorizonDays = 30, now = Date.now, requiredChecks, concurrency = READ_CONCURRENCY } = {}) {
  try {
    if (!Number.isInteger(cap) || cap < 1 || !Number.isInteger(pullCap) || pullCap < 1
      || !Number.isInteger(perPage) || perPage < 1
      || !Number.isSafeInteger(concurrency) || concurrency < 1) return unknown('invalid pagination');
    const horizon = now() - closedHorizonDays * 86400000;
    if (!Number.isFinite(closedHorizonDays) || closedHorizonDays < 0 || !Number.isFinite(horizon)) return unknown('invalid horizon');
    const required = requiredChecks ?? JSON.parse(await fs.readFile(ROUTING_URL, 'utf8')).requiredChecks;
    if (!Array.isArray(required)) return unknown('invalid required checks');
    const requiredWorkflows = new Set(Object.entries(REQUIRED_WORKFLOW_FOR_CHECK)
      .filter(([check]) => required.includes(check)).map(([, workflow]) => workflow));
    const pageSize = Math.min(PAGE_SIZE, perPage, cap);
    const pool = createPool(concurrency);
    const read = (path, key, jq, cancelled) => pool(() => readRows(runner, path, key, jq), cancelled);

    async function list(path, key, limit = cap, size = pageSize, pullPages = false, cutoff, batchPages = false, cancelled = () => false) {
      const items = [];
      const join = path.includes('?') ? '&' : '?';
      for (let page = 1; items.length < limit;) {
        let stopped = false;
        const finish = (result) => { stopped = true; return result; };
        const skip = () => stopped || cancelled();
        // The first page establishes whether another page is needed. Subsequent closed
        // pages are speculative, but never go beyond the page containing the cap.
        const count = batchPages && page > 1 ? Math.min(concurrency, Math.ceil(limit / size) - page + 1) : 1;
        const pages = Array.from({ length: count }, (_, i) =>
          read(`${path}${join}per_page=${size}&page=${page + i}`, key, pullPages ? PULL_PROJECTION : undefined, skip)
            .catch((error) => error?.unknown ? error : unknown(error?.reason ?? 'error')));
        page += count;
        for (const pending of pages) {
          const rows = await pending;
          if (cancelled()) {
            const failure = unknown('cancelled');
            return finish({ items: failure, truncated: failure });
          }
          if (rows.unknown) return finish({ items: rows, truncated: rows });
          const remaining = limit - items.length;
          const kept = rows.slice(0, remaining);
          if (cutoff !== undefined && kept.some((row) => !Number.isFinite(Date.parse(row.updated_at)))) {
            const failure = unknown('invalid response');
            return finish({ items: failure, truncated: failure });
          }
          items.push(...kept);
          // A stale retained row proves all newer rows were read, even at the cap.
          if (cutoff !== undefined && kept.length && Date.parse(kept.at(-1).updated_at) < cutoff) {
            return finish({ items, truncated: false });
          }
          if (pullPages && (items.length >= limit || rows.length < size)) {
            // A short page proves the end only if it did not contain rows beyond the cap.
            return finish({ items, truncated: rows.length > remaining || (items.length >= limit && rows.length === size) });
          }
          // Reaching the cap cannot establish that this list is complete.
          if (items.length >= limit || rows.length < size) return finish({ items, truncated: items.length >= limit });
        }
      }
      return { items, truncated: items.length >= limit };
    }

    const pullPath = `${PULL_PATH}?state=`;
    const pullSuffix = '&sort=updated&direction=desc';
    const openRead = list(`${pullPath}open${pullSuffix}`, undefined, pullCap, PULL_PAGE_SIZE, true);
    let cancelClosed = false;
    const readClosed = () => list(`${pullPath}closed${pullSuffix}`, undefined, pullCap, PULL_PAGE_SIZE, true, horizon, true, () => cancelClosed);
    const closedRead = concurrency > 1 ? readClosed().catch((error) => {
      const failure = error?.unknown ? error : unknown(error?.reason ?? 'error');
      return { items: failure, truncated: failure };
    }) : null;
    const openList = await openRead;
    if (openList.items.unknown) cancelClosed = true;
    const closedList = openList.items.unknown ? openList : await (closedRead ?? readClosed());
    const pullFailure = openList.items.unknown ? openList.items : closedList.items.unknown ? closedList.items : null;
    const pulls = pullFailure ?? [
      ...openList.items.filter((pr) => pr.state === 'open'),
      ...closedList.items.filter((pr) => pr.merged_at && Date.parse(pr.updated_at) >= horizon),
    ];
    const heads = pulls.unknown ? pulls : {};
    const truncated = { pulls: pullFailure ?? (openList.truncated || closedList.truncated), heads: pulls.unknown ? pulls : {} };
    if (!pulls.unknown) {
      // Only open PRs still have gates to read; a merged PR's head checks no longer matter.
      const shas = [...new Set(pulls.filter((pr) => pr.state === 'open').map((pr) => pr.head?.sha).filter(Boolean))];
      const readHead = async (sha) => {
        const commit = `repos/{owner}/{repo}/commits/${encodeURIComponent(sha)}`;
        if (concurrency === 1) {
          const checks = await list(`${commit}/check-runs`, 'check_runs');
          const statuses = await list(`${commit}/statuses`);
          return { checks, statuses };
        }
        const [checks, statuses] = await Promise.all([
          list(`${commit}/check-runs`, 'check_runs'),
          list(`${commit}/statuses`),
        ]);
        return { checks, statuses };
      };
      let results;
      if (concurrency === 1) {
        results = [];
        for (const sha of shas) results.push(await readHead(sha));
      } else {
        results = await Promise.all(shas.map(readHead));
      }
      for (const [index, sha] of shas.entries()) {
        const { checks, statuses } = results[index];
        heads[sha] = {
          checkRuns: checks.items,
          statuses: statuses.items,
          requiredChecks: required.map((name) => ({
            name,
            checkRuns: checks.items.unknown ? checks.items : checks.items.filter((check) => check.name === name),
            statuses: statuses.items.unknown ? statuses.items : statuses.items.filter((status) => status.context === name),
          })),
        };
        truncated.heads[sha] = { checkRuns: checks.truncated, statuses: statuses.truncated };
      }
    }

    const workflows = await list('repos/{owner}/{repo}/actions/workflows', 'workflows');
    truncated.advisoryWorkflows = workflows.truncated;
    if (workflows.items.unknown) {
      return observed({ pulls, heads, advisoryWorkflows: workflows.items, findings: workflows.items, truncated, lookups: emptyLookups() }, 'github');
    }

    const advisoryWorkflows = [];
    const findings = [];
    let runFailure;
    const advisory = workflows.items.filter((workflow) => !requiredWorkflows.has(workflow.name));
    const workflowRuns = await Promise.all(advisory.map((workflow) => {
      const path = `repos/{owner}/{repo}/actions/workflows/${encodeURIComponent(workflow.id)}/runs`;
      return read(`${path}?branch=develop&per_page=1`, 'workflow_runs');
    }));
    for (const [index, workflow] of advisory.entries()) {
      const runs = workflowRuns[index];
      const latest = runs.unknown ? runs : runs[0] ?? null;
      advisoryWorkflows.push({ workflow, latest });
      if (latest?.unknown) {
        runFailure ??= latest;
      } else if (RED_CONCLUSIONS.includes(latest?.conclusion)) {
        findings.push({ kind: 'advisory-red-workflow', workflow: workflow.name, run: latest });
      }
    }
    return observed({
      pulls, heads, advisoryWorkflows, findings: runFailure ? { ...runFailure, partial: findings } : findings, truncated, lookups: emptyLookups(),
    }, 'github');
  } catch (error) {
    return error?.unknown ? error : unknown(error?.reason ?? 'error');
  }
}
