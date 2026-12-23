#!/usr/bin/env node
// The owner or installer sets the repository variable FACTORY_LIVENESS_WATCH
// to "on" after the scheduled conductor task is installed; otherwise the job skips.
import { spawnSync } from 'node:child_process';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const maxAgeMs = 2 * 60 * 60 * 1000;
const commitWindowMs = 3 * 60 * 60 * 1000;
const shaPattern = /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u;
const repoPattern = /^[a-z0-9_.-]+\/[a-z0-9_.-]+$/iu;
const unknown = (reason) => ({ result: 'unknown', reason });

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
  // One snapshot fixes the develop ordering even if the branch moves mid-check.
  const commits = api([`${base}/commits?sha=develop&per_page=100`]);
  if (!Array.isArray(commits) || commits.length === 0 || commits.length > 100) return unknown('could not read develop head or commits');
  const listed = new Map();
  let newestAge;
  for (const commit of commits) {
    const date = commit?.commit?.committer?.date;
    const time = typeof date === 'string' ? Date.parse(date) : NaN;
    if (!shaPattern.test(commit?.sha ?? '') || !Number.isFinite(time) || time > at) return unknown('invalid develop commit');
    const age = at - time;
    newestAge ??= age;
    listed.set(commit.sha, { sha: commit.sha, age, before: commit.parents?.[0]?.sha });
  }
  // The heartbeat is written on the head of develop, so only the commits that were its head count: the first parents, not a merged
  // branch's own commits. A quiet head can be old while its heartbeat is fresh, so the first one outside the window is looked at too.
  const recent = [];
  for (let next = commits[0].sha; shaPattern.test(next ?? '') && recent.length < 10;) {
    const head = listed.get(next) ?? { sha: next, age: Infinity };
    recent.push(head);
    if (head.age > commitWindowMs && recent.length > 1) break;
    next = head.before;
  }
  const classify = (status) => {
    const time = typeof status.created_at === 'string' ? Date.parse(status.created_at) : NaN;
    if (!Number.isFinite(time) || time > at || !['success', 'failure', 'error', 'pending'].includes(status.state)) {
      return unknown('invalid factory/conductor status');
    }
    const ageSeconds = Math.floor((at - time) / 1000);
    if (at - time > maxAgeMs) return { result: 'stale', reason: `factory/conductor is older than 2 hours (${ageSeconds}s)`, ageSeconds };
    if (status.state !== 'success') return { result: 'failure', reason: `factory/conductor status is ${status.state}`, ageSeconds };
    return { result: 'ok', reason: `factory/conductor is fresh (${ageSeconds}s)`, ageSeconds };
  };
  const missing = () => ({
    result: 'missing',
    reason: `factory/conductor status missing${recent[0]?.sha === commits[0].sha ? ' on develop head and recent commits' : ' in 3-hour window'} (newest commit ${Math.floor(newestAge / 1000)}s old)`,
  });
  const pages = api([`${base}/commits/${recent[0].sha}/statuses?per_page=100`, '--paginate', '--slurp']);
  if (!Array.isArray(pages) || pages.length === 0 || !pages.every(Array.isArray)) {
    return unknown('could not read commit statuses');
  }
  // GitHub returns statuses newest first, including across page boundaries.
  for (const page of pages) {
    for (const status of page) {
      if (!status || typeof status.context !== 'string') return unknown('invalid commit status response');
      if (status.context !== 'factory/conductor') continue;
      return classify(status);
    }
  }
  // The remaining nine fit in three read-only GraphQL calls, three commits per
  // call. Examine each batch in develop order and never request another after a hit.
  const [owner, name] = repo.split('/');
  for (let i = 1; i < recent.length; i += 3) {
    const batch = recent.slice(i, i + 3);
    const fields = batch.map(({ sha }, index) =>
      `c${index}: object(expression: "${sha}") { __typename ... on Commit { oid status { context(name: "factory/conductor") { context state createdAt } } } }`).join('\n');
    const query = `query { repository(owner: "${owner}", name: "${name}") { ${fields} } }`;
    const response = api(['graphql', '-f', `query=${query}`]);
    if (!response || response.errors || !response.data?.repository) return unknown('could not read commit statuses');
    for (let index = 0; index < batch.length; index++) {
      const object = response.data.repository[`c${index}`];
      if (!object || object.__typename !== 'Commit' || object.oid !== batch[index].sha ||
          !Object.hasOwn(object, 'status')) return unknown('invalid commit status response');
      if (object.status === null) continue;
      if (!object.status || !Object.hasOwn(object.status, 'context')) return unknown('invalid commit status response');
      const status = object.status.context;
      if (status === null) continue;
      if (!status || status.context !== 'factory/conductor' || typeof status.state !== 'string') {
        return unknown('invalid factory/conductor status');
      }
      return classify({ created_at: status.createdAt, state: status.state.toLowerCase() });
    }
  }
  if (recent.some(({ age }) => age > maxAgeMs && age <= commitWindowMs)) {
    return unknown('no factory/conductor status found; a commit in the window is older than 2 hours');
  }
  return missing();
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
