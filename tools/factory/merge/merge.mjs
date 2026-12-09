import { randomUUID } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { show } from '../conduct/autonomy.mjs';
import { isPaused, runCommand } from '../lib/control.mjs';
import { evaluateGuard } from './guard.mjs';

const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const repoName = (value) => typeof value === 'string' &&
  /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\/[a-z0-9_.-]+$/iu.test(value) &&
  !['.', '..'].includes(value.split('/')[1]);
const refused = (reason) => ({ result: 'refused', reason });

function append(fd, record) {
  const line = `${JSON.stringify(record)}\n`;
  if (fs.writeSync(fd, line) !== Buffer.byteLength(line)) throw new Error('incomplete merge log');
  fs.fsyncSync(fd);
}

function api(run, root, args) {
  try {
    const response = run('gh', ['api', ...args], root);
    if (response?.status !== 0 || response.error || typeof response.stdout !== 'string') return null;
    return JSON.parse(response.stdout);
  } catch {
    return null;
  }
}

// The working ceiling may be lowered without waiting for a Git read.
function localAllowsMerge(root) {
  try {
    const file = path.join(root, 'tools/factory/autonomy.json');
    if (!fs.lstatSync(file, { throwIfNoEntry: false })) return true;
    return JSON.parse(fs.readFileSync(file, 'utf8'))?.level === 3;
  } catch {
    return false;
  }
}

// input and policy must be complete, trusted observations as required by the
// guard; repository is trusted configuration, not a value taken from the PR.
// This entry point is deliberately not wired into the conductor.
export function executeMerge({ pr, input, policy } = {}, {
  root = process.cwd(), run = runCommand, env = process.env, now = Date.now,
  repository, act = false,
} = {}) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  const directory = path.join(local, 'Unravis', 'factory', 'conductor');
  fs.mkdirSync(directory, { recursive: true });
  const log = path.join(directory, 'merges.jsonl');
  const fd = fs.openSync(log, 'a+', 0o600);
  const common = { invocation: randomUUID(), pr: Number.isSafeInteger(pr) && pr > 0 ? pr : null,
    head: sha(input?.pr?.head) ? input.pr.head : null };
  try {
    const size = fs.fstatSync(fd).size;
    if (size) {
      const last = Buffer.alloc(1);
      if (fs.readSync(fd, last, 0, 1, size - 1) !== 1 || last[0] !== 10) throw new Error('incomplete merge log');
    }
    append(fd, { event: 'intent', ...common, ts: new Date(now()).toISOString() });
    let outcome;
    try {
      if (isPaused(env)) outcome = refused('paused');
      else if (act !== true) outcome = { result: 'dry-run', reason: 'act required' };
      else if (!Number.isSafeInteger(pr) || pr < 1 || input?.pr?.number !== pr ||
          !repoName(repository) || typeof input?.pr?.baseRepo !== 'string' ||
          input.pr.baseRepo.toLowerCase() !== repository.toLowerCase()) {
        outcome = refused('invalid PR or trusted repository');
      } else {
        const authority = show({ root, run, env, now: now() });
        if (authority.level !== 3) outcome = refused(authority.reason ?? 'autonomy below L3');
        else {
          const decision = evaluateGuard(input, policy);
          if (decision.decision !== 'merge' || decision.reasons.length !== 0) {
            outcome = refused('merge guard held');
          } else {
            // Revalidate evidence and the requested ceiling immediately before
            // the API read, then check PAUSE again after that read.
            const current = show({ root, run, env, now: now() });
            if (current.level !== 3) outcome = refused(current.reason ?? 'autonomy below L3');
            else {
              const endpoint = `repos/${repository}/pulls/${pr}`;
              const observed = api(run, root, [endpoint]);
              const expected = input.pr;
              if (!observed || observed.number !== pr || observed.state !== 'open' || observed.merged !== false ||
                  observed.draft !== false || observed.mergeable !== true ||
                  observed.head?.sha !== expected.head || observed.base?.sha !== expected.baseSha ||
                  observed.head?.ref !== expected.headBranch || observed.base?.ref !== 'develop' ||
                  observed.head?.repo?.full_name?.toLowerCase() !== repository.toLowerCase() ||
                  observed.base?.repo?.full_name?.toLowerCase() !== repository.toLowerCase() ||
                  observed.user?.login?.toLowerCase() !== expected.author.toLowerCase() ||
                  observed.changed_files !== expected.changedFiles ||
                  !Array.isArray(observed.labels) ||
                  observed.labels.some((label) => typeof label?.name !== 'string') ||
                  JSON.stringify(observed.labels.map((label) => label.name).sort()) !==
                    JSON.stringify([...input.labels.entries].sort())) {
                outcome = refused('PR changed or could not be rechecked');
              } else if (isPaused(env)) outcome = refused('paused');
              else if (!localAllowsMerge(root)) outcome = refused('autonomy below L3');
              else {
                // The API enforces this SHA even if the head changes after GET.
                const merged = api(run, root, [endpoint + '/merge', '--method', 'PUT',
                  '-f', `sha=${expected.head}`, '-f', 'merge_method=squash']);
                outcome = merged?.merged === true && sha(merged.sha)
                  ? { result: 'merged', sha: merged.sha }
                  : { result: 'unknown', reason: 'merge API outcome unavailable or rejected' };
              }
            }
          }
        }
      }
    } catch {
      outcome = refused('merge decision failed');
    }
    append(fd, { event: 'outcome', ...common, ...outcome, ts: new Date(now()).toISOString() });
    return outcome;
  } finally {
    fs.closeSync(fd);
  }
}
