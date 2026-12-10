import fs from 'node:fs/promises';
import { createRunner, observed, unknown } from './lib.mjs';

const PAGE_SIZE = 20;
// 100 rows of pull-request JSON exceed the runner output cap (measured: output-cap on this repo), so pages stay at 60.
const PULL_PAGE_SIZE = 60;
const ROUTING_URL = new URL('../routing.json', import.meta.url);
// routing.json lists required job/check names. Workflow display names are mapped here.
const REQUIRED_WORKFLOW_FOR_CHECK = { 'fast-build': 'Fast gate' };
const RED_CONCLUSIONS = ['failure', 'timed_out', 'action_required', 'startup_failure'];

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
const PULL_PROJECTION = 'map(del(._links,.head.user,.base.user,.requested_reviewers,.requested_teams,.assignees,.assignee,.milestone) | .head.repo |= (if . then {full_name,fork} else . end) | .base.repo |= (if . then {full_name} else . end))';

async function readRows(runner, path, key, jq) {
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
  const rows = key ? data?.[key] : data;
  if (!Array.isArray(rows) || !rows.every((row) => row && typeof row === 'object' && !Array.isArray(row))) {
    return unknown('invalid response');
  }
  return rows;
}

// pullCap bounds each PR list (newest first); only open PRs need head reads.
export async function readGithub({ runner = createRunner(), cap = 100, pullCap = 1000, perPage = PAGE_SIZE,
  closedHorizonDays = 30, now = Date.now, requiredChecks } = {}) {
  try {
    if (!Number.isInteger(cap) || cap < 1 || !Number.isInteger(pullCap) || pullCap < 1
      || !Number.isInteger(perPage) || perPage < 1) return unknown('invalid pagination');
    const horizon = now() - closedHorizonDays * 86400000;
    if (!Number.isFinite(closedHorizonDays) || closedHorizonDays < 0 || !Number.isFinite(horizon)) return unknown('invalid horizon');
    const required = requiredChecks ?? JSON.parse(await fs.readFile(ROUTING_URL, 'utf8')).requiredChecks;
    if (!Array.isArray(required)) return unknown('invalid required checks');
    const requiredWorkflows = new Set(Object.entries(REQUIRED_WORKFLOW_FOR_CHECK)
      .filter(([check]) => required.includes(check)).map(([, workflow]) => workflow));
    const pageSize = Math.min(PAGE_SIZE, perPage, cap);

    async function list(path, key, limit = cap, size = pageSize, pullPages = false, cutoff) {
      const items = [];
      const join = path.includes('?') ? '&' : '?';
      for (let page = 1; items.length < limit; page++) {
        const rows = await readRows(runner, `${path}${join}per_page=${size}&page=${page}`, key, pullPages ? PULL_PROJECTION : undefined);
        if (rows.unknown) return { items: rows, truncated: rows };
        const remaining = limit - items.length;
        const kept = rows.slice(0, remaining);
        if (cutoff !== undefined && kept.some((row) => !Number.isFinite(Date.parse(row.updated_at)))) {
          const failure = unknown('invalid response');
          return { items: failure, truncated: failure };
        }
        items.push(...kept);
        // A stale retained row proves all newer rows were read, even at the cap.
        if (cutoff !== undefined && kept.length && Date.parse(kept.at(-1).updated_at) < cutoff) {
          return { items, truncated: false };
        }
        if (pullPages && (items.length >= limit || rows.length < size)) {
          // A short page proves the end only if it did not contain rows beyond the cap.
          return { items, truncated: rows.length > remaining || (items.length >= limit && rows.length === size) };
        }
        // Reaching the cap cannot establish that this list is complete.
        if (items.length >= limit || rows.length < size) break;
      }
      return { items, truncated: items.length >= limit };
    }

    const pullPath = 'repos/{owner}/{repo}/pulls?state=';
    const pullSuffix = '&sort=updated&direction=desc';
    const openList = await list(`${pullPath}open${pullSuffix}`, undefined, pullCap, PULL_PAGE_SIZE, true);
    const closedList = openList.items.unknown ? openList
      : await list(`${pullPath}closed${pullSuffix}`, undefined, pullCap, PULL_PAGE_SIZE, true, horizon);
    const pullFailure = openList.items.unknown ? openList.items : closedList.items.unknown ? closedList.items : null;
    const pulls = pullFailure ?? [
      ...openList.items.filter((pr) => pr.state === 'open'),
      ...closedList.items.filter((pr) => pr.merged_at && Date.parse(pr.updated_at) >= horizon),
    ];
    const heads = pulls.unknown ? pulls : {};
    const truncated = { pulls: pullFailure ?? (openList.truncated || closedList.truncated), heads: pulls.unknown ? pulls : {} };
    if (!pulls.unknown) {
      // Only open PRs still have gates to read; a merged PR's head checks no longer matter.
      for (const sha of new Set(pulls.filter((pr) => pr.state === 'open').map((pr) => pr.head?.sha).filter(Boolean))) {
        const commit = `repos/{owner}/{repo}/commits/${encodeURIComponent(sha)}`;
        const checks = await list(`${commit}/check-runs`, 'check_runs');
        const statuses = await list(`${commit}/statuses`);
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
      return observed({ pulls, heads, advisoryWorkflows: workflows.items, findings: workflows.items, truncated }, 'github');
    }

    const advisoryWorkflows = [];
    const findings = [];
    let runFailure;
    for (const workflow of workflows.items) {
      if (requiredWorkflows.has(workflow.name)) continue;
      const path = `repos/{owner}/{repo}/actions/workflows/${encodeURIComponent(workflow.id)}/runs`;
      const runs = await readRows(runner, `${path}?branch=develop&per_page=1`, 'workflow_runs');
      const latest = runs.unknown ? runs : runs[0] ?? null;
      advisoryWorkflows.push({ workflow, latest });
      if (latest?.unknown) {
        runFailure ??= latest;
      } else if (RED_CONCLUSIONS.includes(latest?.conclusion)) {
        findings.push({ kind: 'advisory-red-workflow', workflow: workflow.name, run: latest });
      }
    }
    return observed({
      pulls, heads, advisoryWorkflows, findings: runFailure ? { ...runFailure, partial: findings } : findings, truncated,
    }, 'github');
  } catch (error) {
    return error?.unknown ? error : unknown(error?.reason ?? 'error');
  }
}
