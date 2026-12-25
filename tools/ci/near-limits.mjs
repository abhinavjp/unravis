#!/usr/bin/env node
// Which checks are close to their own time limit? A limit that is hit stops a merge or a release for hours, and the run times
// show it coming days before. Reads the job times GitHub recorded for finished runs and the steps of recent release packets,
// and compares them with the limits set now. Of each workflow it reads the --runs newest and the --runs longest runs, not all of them. Read-only.
// Usage: node tools/ci/near-limits.mjs [--summary] [--hours 24] [--runs 12] [--repo owner/name]
// --summary prints at most 5 lines, for the hourly report. Exit 2 when GitHub could not be read.
import { execFile, execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { promisify } from 'node:util';

export const WARN_AT = 0.7;
const MAX_PAGES = 5;
const AT_ONCE = 6;
const WORKFLOWS = ['ci.yml', 'fast-gate.yml', 'release.yml'];
const REPO_ROOT = fileURLToPath(new URL('../../', import.meta.url));
const execFileAsync = promisify(execFile);

// job name as GitHub shows it (without the matrix part) -> minutes. A limit that is an expression is left out.
export function readLimits(text) {
  const limits = new Map();
  let inJobs = false, job = null;
  const keep = () => { if (job?.minutes) limits.set(job.name, job.minutes); };
  for (const line of text.split(/\r?\n/u)) {
    if (/^jobs:\s*(?:#.*)?$/u.test(line)) { inJobs = true; continue; }
    if (!inJobs || /^\s*(?:#.*)?$/u.test(line)) continue;
    if (/^\S/u.test(line)) break;
    const start = /^ {2}([\w-]+):\s*(?:#.*)?$/u.exec(line);
    if (start) { keep(); job = { name: start[1], minutes: null }; continue; }
    if (!job) continue;
    const name = /^ {4}name:\s*['"]?(.+?)['"]?\s*$/u.exec(line);
    if (name) job.name = baseName(name[1]);
    const limit = /^ {4}timeout-minutes:\s*(\d+)\s*(?:#.*)?$/u.exec(line);
    if (limit) job.minutes = Number(limit[1]);
  }
  keep();
  return limits;
}

// "go-tests (3/4)" and "go-tests (${{ matrix.shard }}/4)" are one check with one limit.
export function baseName(name) {
  return name.replace(/\s*\((?:[^()]|\([^()]*\))*\)\s*$/u, '').trim();
}

const minutesBetween = (from, to) => (Date.parse(to) - Date.parse(from)) / 60_000;

// samples: [{ check, minutes, limit }]. One entry per check that went over WARN_AT at least once, the closest first.
export function nearLimits(samples, warnAt = WARN_AT) {
  const checks = new Map();
  for (const { check, minutes, limit } of samples) {
    if (!Number.isFinite(minutes) || minutes < 0 || !(limit > 0)) continue;
    const seen = checks.get(check) ?? { check, limit, runs: 0, near: 0, slowest: 0 };
    seen.runs += 1;
    if (minutes / limit > warnAt) seen.near += 1;
    seen.slowest = Math.max(seen.slowest, minutes);
    checks.set(check, seen);
  }
  return [...checks.values()].filter((c) => c.near).sort((a, b) => b.slowest / b.limit - a.slowest / a.limit || a.check.localeCompare(b.check));
}

export function describe({ check, limit, runs, near, slowest }) {
  const how = slowest >= limit ? 'reached its limit' : `came within ${(limit - slowest).toFixed(1)} min of its limit`;
  return `${check} ${how}: slowest ${slowest.toFixed(1)} of ${limit} min, over ${Math.round(WARN_AT * 100)}% in ${near} of ${runs} read`;
}

// Finished steps of release packets, from the factory's own files. An unreadable packet is left out: this is a hint, not a gate.
export function packetSamples(factoryDir, since) {
  const samples = [];
  let ids = [];
  try { ids = fs.readdirSync(path.join(factoryDir, 'packets')).filter((id) => id.startsWith('rc-')); } catch { return samples; }
  for (const id of ids) {
    try {
      const read = (file) => JSON.parse(fs.readFileSync(path.join(factoryDir, 'packets', id, file), 'utf8'));
      const steps = read('progress.json').steps;
      for (const { name, timeoutMinutes } of read('packet.json').steps) {
        const { startedAt, evidence, reason } = steps[name] ?? {};
        // A step that was stopped at its limit has no finish time in this file, and the packet writes words around the reason
        // ("attempt 1 failed: timed out after 150 minute(s); next try after ..."). Once the next try starts the reason is gone, so a stop
        // followed by a pass counts only as the pass.
        const stopped = Date.parse(startedAt) + timeoutMinutes * 60_000;
        if (/\btimed out after \d+ minute/u.test(reason ?? '') && !evidence?.finishedAt && stopped >= since) samples.push({ check: `release step ${name}`, minutes: timeoutMinutes, limit: timeoutMinutes });
        if (!(Date.parse(evidence?.finishedAt) >= since)) continue;
        samples.push({ check: `release step ${name}`, minutes: minutesBetween(startedAt, evidence.finishedAt), limit: timeoutMinutes });
      }
    } catch { /* unreadable or older shape */ }
  }
  return samples;
}

async function runGh(args) {
  const { stdout } = await execFileAsync('gh', args, { windowsHide: true, encoding: 'utf8', timeout: 30_000, maxBuffer: 1 << 26 });
  return stdout;
}

/** The factory runs this from a work tree that holds only .forge, docs and tools, so a workflow file that is not on disk comes from the commit itself. */
export function workflowText(root, file) {
  try { return fs.readFileSync(path.join(root, '.github', 'workflows', file), 'utf8'); } catch (error) { if (error.code !== 'ENOENT') throw error; }
  return execFileSync('git', ['-C', root, 'show', `HEAD:.github/workflows/${file}`], { encoding: 'utf8', windowsHide: true });
}

export async function githubSamples({ root, repo, since, maxRuns, gh = runGh }) {
  const samples = [];
  for (const file of WORKFLOWS) {
    const limits = readLimits(workflowText(root, file));
    const from = new Date(since).toISOString().slice(0, 19);
    const runs = [];
    for (let page = 1; page <= MAX_PAGES; page += 1) {
      const { workflow_runs: found } = JSON.parse(await gh(['api', `repos/${repo}/actions/workflows/${file}/runs?status=completed&created=>=${from}Z&per_page=100&page=${page}`]));
      runs.push(...found);
      if (found.length < 100) break;
    }
    // A call per run is too many on a busy day. The newest runs show how it is now, the longest ones most often hold a slow check.
    const took = (run) => minutesBetween(run.run_started_at, run.updated_at) || 0;
    const ids = [...new Set([...runs.slice(0, maxRuns), ...[...runs].sort((a, b) => took(b) - took(a)).slice(0, maxRuns)].map((run) => run.id))];
    for (let i = 0; i < ids.length; i += AT_ONCE) {
      const answers = await Promise.all(ids.slice(i, i + AT_ONCE).map((id) => gh(['api', `repos/${repo}/actions/runs/${id}/jobs?per_page=100`])));
      for (const job of answers.flatMap((answer) => JSON.parse(answer).jobs)) {
        const limit = limits.get(baseName(job.name));
        if (!limit || job.conclusion === 'skipped' || !job.started_at || !job.completed_at) continue;
        samples.push({ check: `${file.replace('.yml', '')}: ${baseName(job.name)}`, minutes: minutesBetween(job.started_at, job.completed_at), limit });
      }
    }
  }
  return samples;
}

export async function main(argv, { root = REPO_ROOT, env = process.env, now = Date.now(), gh = runGh, out = console.log } = {}) {
  const opt = (name, fallback) => { const i = argv.indexOf(name); return i >= 0 ? argv[i + 1] : fallback; };
  const since = now - Number(opt('--hours', '24')) * 3_600_000;
  const factoryDir = path.join(env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'factory');
  const samples = [...await githubSamples({ root, repo: opt('--repo', 'abhinavjp/unravis'), since, maxRuns: Number(opt('--runs', '12')), gh }),
    ...packetSamples(factoryDir, since)];
  const near = nearLimits(samples);
  if (argv.includes('--summary')) {
    for (const entry of near.slice(0, 5)) out(`- ${describe(entry)}`);
    if (near.length > 5) out(`- and ${near.length - 5} more: node tools/ci/near-limits.mjs`);
    if (!near.length) out(`- no check used more than ${Math.round(WARN_AT * 100)}% of its time limit (${samples.length} read, from the newest and the longest runs)`);
  } else for (const entry of near) out(describe(entry));
  return near;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  main(process.argv.slice(2)).catch((err) => { console.error(`near-limits: ${err.message}`); process.exitCode = 2; });
}
