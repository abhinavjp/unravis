#!/usr/bin/env node
import { spawnSync } from 'node:child_process';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const maxAgeMs = 2 * 60 * 60 * 1000;
const shaPattern = /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u;
const repoPattern = /^[a-z0-9_.-]+\/[a-z0-9_.-]+$/iu;
const unknown = (reason) => ({ result: 'unknown', reason });

// Resolve develop once, so all status pages refer to the same head.
export function checkLiveness({ repo = process.env.GITHUB_REPOSITORY, now = Date.now, run = spawnSync } = {}) {
  if (typeof repo !== 'string' || !repoPattern.test(repo) || repo.split('/').some((part) => part === '.' || part === '..')) {
    return unknown('invalid repository');
  }
  let at;
  try { at = now(); } catch { return unknown('invalid clock'); }
  if (!Number.isFinite(at)) return unknown('invalid clock');
  const options = {
    encoding: 'utf8', timeout: 30000, maxBuffer: 16 * 1024 * 1024, windowsHide: true,
    env: { ...process.env, GH_PROMPT_DISABLED: '1' },
  };
  const api = (args) => {
    try {
      const response = run('gh', ['api', ...args], options);
      if (response.error || response.status !== 0 || typeof response.stdout !== 'string') return null;
      return JSON.parse(response.stdout);
    } catch {
      // Do not print command errors or stderr, which can contain credentials.
      return null;
    }
  };
  const base = `repos/${repo}`;
  const commit = api([`${base}/commits/develop`]);
  if (!shaPattern.test(commit?.sha ?? '')) return unknown('could not read develop head');
  const pages = api([`${base}/commits/${commit.sha}/statuses?per_page=100`, '--paginate', '--slurp']);
  if (!Array.isArray(pages) || pages.length === 0 || !pages.every(Array.isArray)) {
    return unknown('could not read commit statuses');
  }
  // GitHub returns statuses newest first, including across page boundaries.
  for (const page of pages) {
    for (const status of page) {
      if (!status || typeof status.context !== 'string') return unknown('invalid commit status response');
      if (status.context !== 'factory/conductor') continue;
      const time = typeof status.created_at === 'string' ? Date.parse(status.created_at) : NaN;
      if (!Number.isFinite(time) || time > at || !['success', 'failure', 'error', 'pending'].includes(status.state)) {
        return unknown('invalid factory/conductor status');
      }
      const ageSeconds = Math.floor((at - time) / 1000);
      if (at - time > maxAgeMs) return { result: 'stale', reason: `factory/conductor is older than 2 hours (${ageSeconds}s)`, ageSeconds };
      if (status.state !== 'success') return { result: 'failure', reason: `factory/conductor status is ${status.state}`, ageSeconds };
      return { result: 'ok', reason: `factory/conductor is fresh (${ageSeconds}s)`, ageSeconds };
    }
  }
  return { result: 'missing', reason: 'factory/conductor status missing on develop head' };
}

export function main({ out = console.log, error = console.error, ...options } = {}) {
  const outcome = checkLiveness(options);
  if (outcome.result === 'ok') {
    out(outcome.reason);
    return 0;
  }
  error(`${outcome.result}: ${outcome.reason}`);
  return 1;
}

if (process.argv[1] && fileURLToPath(import.meta.url) === resolve(process.argv[1])) process.exitCode = main();
