import { createHash, randomUUID } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { show } from '../conduct/autonomy.mjs';
import { isPaused, runCommand } from '../lib/control.mjs';
import { evaluateGuard } from './guard.mjs';

export const HOURLY_CAP = 3;
export const DAILY_CAP = 10;

const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const repoName = (value) => typeof value === 'string' &&
  /^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\/[a-z0-9_.-]+$/iu.test(value) &&
  !['.', '..'].includes(value.split('/')[1]);
const refused = (reason) => ({ result: 'refused', reason });
function canonical(value) {
  const normalized = JSON.parse(JSON.stringify(value));
  const encode = (entry) => Array.isArray(entry) ? `[${entry.map(encode).join(',')}]`
    : entry && typeof entry === 'object'
      ? `{${Object.keys(entry).sort().map((key) => `${JSON.stringify(key)}:${encode(entry[key])}`).join(',')}}`
      : JSON.stringify(entry);
  return encode(normalized);
}
const hash = (value) => createHash('sha256').update(canonical(value)).digest('hex');

function append(fd, record) {
  const line = `${JSON.stringify(record)}\n`;
  if (fs.writeSync(fd, line) !== Buffer.byteLength(line)) throw new Error('incomplete merge log');
  fs.fsyncSync(fd);
}

function output(run, root, command, args) {
  try {
    const response = run(command, args, root);
    return response?.status === 0 && !response.error && typeof response.stdout === 'string' ? response.stdout : null;
  } catch { return null; }
}

function api(run, root, args) {
  try { return JSON.parse(output(run, root, 'gh', ['api', ...args])); } catch { return null; }
}

function localAllowsMerge(root) {
  try {
    const file = path.join(root, 'tools/factory/autonomy.json');
    if (!fs.lstatSync(file, { throwIfNoEntry: false })) return true;
    return JSON.parse(fs.readFileSync(file, 'utf8'))?.level === 3;
  } catch { return false; }
}

// Never invent base provenance for a fresh status: it must be the exact status
// represented by the caller's trusted, base-bound observation.
function freshStatuses(run, root, repository, input) {
  const head = input.pr.head;
  const combined = api(run, root, [`repos/${repository}/commits/${head}/status?per_page=100`]);
  if (combined?.sha !== head || !Number.isSafeInteger(combined.total_count) ||
      !Array.isArray(combined.statuses) || combined.total_count !== combined.statuses.length) return null;
  const statuses = combined.statuses.filter((entry) => typeof entry?.context === 'string' && entry.context.startsWith('factory/'));
  const entries = statuses.map((status) => {
    const original = input.statuses.entries.filter((entry) => entry.context === status.context);
    const bound = original.length === 1 && Number.isSafeInteger(status.id) && status.id > 0 &&
      original[0].id === status.id ? original[0] : null;
    return { context: status.context, state: status.state, rev: head, baseSha: bound?.baseSha };
  });
  return { head, complete: true, entries };
}

// Work-item blockers are stored in .forge, not in the GitHub status API.
// Inspect both immutable PR commits and any local work-item state; unknown or
// ambiguous links must not be treated as an empty blocker list.
function freshBlockers(run, root, input) {
  const snapshots = [];
  for (const ref of [input.pr.baseSha, input.pr.head]) {
    const listing = output(run, root, 'git',
      ['ls-tree', '-r', '-z', '--name-only', '--end-of-options', ref, '--', '.forge']);
    if (listing === null || listing && !listing.endsWith('\0')) return null;
    const states = new Map();
    for (const file of listing.split('\0').filter((name) => /^\.forge\/[^/]+\/state\.json$/u.test(name))) {
      const item = file.split('/')[1];
      const text = output(run, root, 'git', ['show', '--end-of-options', `${ref}:${file}`]);
      let state;
      try { state = JSON.parse(text); } catch { return null; }
      if (!state || state.schema !== 1 || state.item !== item || !Array.isArray(state.blockers)) return null;
      states.set(item, state);
    }
    snapshots.push(states);
  }
  const local = new Map();
  try {
    const forge = path.join(root, '.forge');
    let forgeStat;
    try { forgeStat = fs.lstatSync(forge); } catch (error) { if (error.code !== 'ENOENT') throw error; }
    if (forgeStat) {
      if (!forgeStat.isDirectory()) return null;
      for (const entry of fs.readdirSync(forge, { withFileTypes: true })) {
        if (entry.isSymbolicLink()) return null;
        if (!entry.isDirectory()) continue;
        const file = path.join(forge, entry.name, 'state.json');
        let stat;
        try { stat = fs.lstatSync(file); } catch (error) { if (error.code !== 'ENOENT') throw error; }
        if (!stat) continue;
        if (!stat.isFile()) return null;
        const state = JSON.parse(fs.readFileSync(file, 'utf8'));
        if (!state || state.schema !== 1 || state.item !== entry.name || !Array.isArray(state.blockers)) return null;
        local.set(entry.name, state);
      }
    }
  } catch { return null; }
  const all = [...snapshots, local];
  const matches = new Set();
  for (const states of all) for (const [item, state] of states) {
    if (state.links?.pr === input.pr.number || state.links?.branch === input.pr.headBranch) matches.add(item);
  }
  if (matches.size !== 1) return null;
  const item = [...matches][0];
  if (!snapshots[1].has(item)) return null;
  const entries = all.flatMap((states) => states.get(item)?.blockers ?? []);
  return { head: input.pr.head, complete: true, entries };
}

function rateCounts(fd, timestamp) {
  if (!Number.isFinite(timestamp)) throw new Error('invalid merge timestamp');
  const stat = fs.fstatSync(fd);
  if (!stat.isFile()) throw new Error('invalid merge log');
  const bytes = Buffer.alloc(stat.size);
  let read = 0;
  while (read < bytes.length) {
    const count = fs.readSync(fd, bytes, read, bytes.length - read, read);
    if (!count) throw new Error('incomplete merge log');
    read += count;
  }
  const text = bytes.toString('utf8');
  if (text && !text.endsWith('\n')) throw new Error('incomplete merge log');
  const pending = new Set();
  let hourly = 0, daily = 0;
  for (const line of text ? text.slice(0, -1).split('\n') : []) {
    let row;
    try { row = JSON.parse(line); } catch { throw new Error('invalid merge log'); }
    if (!row || !['intent', 'outcome'].includes(row.event) || typeof row.invocation !== 'string') {
      throw new Error('invalid merge log');
    }
    if (row.event === 'outcome' && !['merged', 'merged-unlogged', 'refused', 'dry-run', 'unknown'].includes(row.result)) {
      throw new Error('invalid merge outcome');
    }
    if (row.event === 'intent') pending.add(row.invocation);
    else pending.delete(row.invocation);
    if (row.event === 'outcome' && (row.result === 'merged' || row.result === 'merged-unlogged')) {
      const at = Date.parse(row.ts);
      if (!Number.isFinite(at) || at > timestamp) throw new Error('invalid merge timestamp');
      if (timestamp - at < 86400000) daily++;
      if (timestamp - at < 3600000) hourly++;
    }
  }
  if (pending.size) throw new Error('unfinished merge intent');
  return { hourly, daily };
}

function prProblem(observed, pr, input, repository) {
  const expected = input.pr;
  if (!observed || observed.number !== pr || observed.state !== 'open' || observed.merged !== false ||
      observed.draft !== false || observed.head?.sha !== expected.head || observed.base?.sha !== expected.baseSha ||
      observed.head?.ref !== expected.headBranch || observed.base?.ref !== 'develop' ||
      observed.head?.repo?.full_name?.toLowerCase() !== repository.toLowerCase() ||
      observed.base?.repo?.full_name?.toLowerCase() !== repository.toLowerCase() ||
      observed.user?.login?.toLowerCase() !== expected.author.toLowerCase() ||
      observed.changed_files !== expected.changedFiles || !Array.isArray(observed.labels) ||
      observed.labels.some((label) => typeof label?.name !== 'string') ||
      JSON.stringify(observed.labels.map((label) => label.name).sort()) !==
        JSON.stringify([...input.labels.entries].sort())) return 'PR changed or could not be rechecked';
  if (observed.mergeable_state !== 'clean') return `not clean: ${observed.mergeable_state ?? 'unknown'}`;
  if (observed.mergeable !== true) return 'PR changed or could not be rechecked';
  return null;
}

// input and policy must be complete, trusted observations as required by the
// guard; repository is trusted configuration, not a value taken from the PR.
// This entry point is deliberately not wired into the conductor.
export function executeMerge({ pr, input, policy } = {}, {
  root = process.cwd(), run = runCommand, env = process.env, now = Date.now,
  repository, act = false, hourlyCap = HOURLY_CAP, dailyCap = DAILY_CAP,
} = {}) {
  if (act === true) env = process.env;
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  const directory = path.join(local, 'Unravis', 'factory', 'conductor');
  fs.mkdirSync(directory, { recursive: true });
  const lock = path.join(directory, 'merges.lock');
  // A stale lock requires human reconciliation; silently deleting it can race a merge.
  try { fs.mkdirSync(lock); } catch { return refused('merge lock unavailable'); }
  try {
    const log = path.join(directory, 'merges.jsonl');
    const emergency = path.join(directory, 'merges-unlogged.jsonl');
    if (fs.existsSync(emergency)) return refused('unlogged merge requires reconciliation');
    const fd = fs.openSync(log, 'a+', 0o600);
    try {
      const timestamp = now();
      const rates = rateCounts(fd, timestamp);
      const common = { invocation: randomUUID(), pr: Number.isSafeInteger(pr) && pr > 0 ? pr : null,
        repo: repoName(repository) ? repository : null, head: sha(input?.pr?.head) ? input.pr.head : null,
        baseSha: sha(input?.pr?.baseSha) ? input.pr.baseSha : null };
      append(fd, { event: 'intent', ...common, ts: new Date(timestamp).toISOString() });
      const audit = { guardInputSha256: null, policySha256: null, authority: null,
        evidenceTreeHash: null, branchProtection: null, rates, decisionReasons: [] };
      let outcome;
      let emergencyCreated = false;
      try {
        audit.guardInputSha256 = hash(input);
        audit.policySha256 = hash(policy);
        if (isPaused(env)) outcome = refused('paused');
        else if (act !== true) outcome = { result: 'dry-run', reason: 'act required' };
        else if (!Number.isSafeInteger(hourlyCap) || hourlyCap < 0 || hourlyCap > HOURLY_CAP ||
            !Number.isSafeInteger(dailyCap) || dailyCap < 0 || dailyCap > DAILY_CAP) outcome = refused('invalid rate cap');
        else if (rates.hourly >= hourlyCap || rates.daily >= dailyCap) outcome = refused('merge rate cap');
        else if (!Number.isSafeInteger(pr) || pr < 1 || input?.pr?.number !== pr ||
            !repoName(repository) || typeof input?.pr?.baseRepo !== 'string' ||
            input.pr.baseRepo.toLowerCase() !== repository.toLowerCase()) {
          outcome = refused('invalid PR or trusted repository');
        } else {
          const authority = show({ root, run, env, now: now() });
          audit.authority = { requested: authority.requested, level: authority.level };
          if (authority.level !== 3) outcome = refused(authority.reason ?? 'autonomy below L3');
          else {
            try {
              const evidence = JSON.parse(output(run, root, 'git',
                ['show', 'origin/develop:docs/factory/vision/evidence/autonomy-l3.json']));
              audit.evidenceTreeHash = evidence?.subject?.treeHash ?? null;
            } catch { /* Authority verification already handles missing evidence. */ }
            const decision = evaluateGuard(input, policy);
            audit.decisionReasons = decision.reasons;
            if (decision.decision !== 'merge' || decision.reasons.length !== 0) outcome = refused('merge guard held');
            else {
              const current = show({ root, run, env, now: now() });
              audit.authority = { requested: current.requested, level: current.level };
              if (current.level !== 3) outcome = refused(current.reason ?? 'autonomy below L3');
              else {
                // A dedicated non-admin token is better; choosing credentials is the owner's call.
                const protection = api(run, root, [`repos/${repository}/branches/develop/protection`]);
                audit.branchProtection = typeof protection?.enforce_admins?.enabled === 'boolean'
                  ? protection.enforce_admins.enabled : null;
                if (audit.branchProtection !== true) outcome = refused('branch protection unknown');
                else {
                  const endpoint = `repos/${repository}/pulls/${pr}`;
                  const observed = api(run, root, [endpoint]);
                  const expected = input.pr;
                  const problem = prProblem(observed, pr, input, repository);
                  if (problem) outcome = refused(problem);
                  else {
                    const statuses = freshStatuses(run, root, repository, input);
                    const blockers = freshBlockers(run, root, input);
                    const fresh = { ...input, pr: { ...input.pr, draft: observed.draft, mergeable: observed.mergeable },
                      labels: { head: expected.head, complete: true, entries: observed.labels.map((label) => label.name) },
                      statuses, blockers };
                    audit.freshGuardInputSha256 = hash(fresh);
                    const checked = evaluateGuard(fresh, policy);
                    audit.decisionReasons = checked.reasons;
                    if (checked.decision !== 'merge' || checked.reasons.length) outcome = refused('merge guard held');
                    else {
                      const finalProblem = prProblem(api(run, root, [endpoint]), pr, input, repository);
                      if (finalProblem) outcome = refused(finalProblem);
                      else if (isPaused(env)) outcome = refused('paused');
                      else if (!localAllowsMerge(root)) outcome = refused('autonomy below L3');
                      else {
                        // An unresolved marker survives crashes or even a failed fallback write.
                        const backup = fs.openSync(emergency, 'wx', 0o600);
                        emergencyCreated = true;
                        try { append(backup, { event: 'intent', ...common, ts: new Date(now()).toISOString() }); }
                        finally { fs.closeSync(backup); }
                        const merged = api(run, root, [endpoint + '/merge', '--method', 'PUT',
                          '-f', `sha=${expected.head}`, '-f', 'merge_method=squash']);
                        outcome = merged?.merged === true
                          ? sha(merged.sha) ? { result: 'merged', sha: merged.sha }
                            : { result: 'merged', reason: 'merge SHA unavailable' }
                          : { result: 'unknown', reason: 'merge API outcome unavailable or rejected' };
                      }
                    }
                  }
                }
              }
            }
          }
        }
      } catch { outcome = refused('merge decision failed'); }
      if (outcome.reason && !audit.decisionReasons.includes(outcome.reason)) audit.decisionReasons.push(outcome.reason);
      let record;
      try {
        record = { event: 'outcome', ...common, ...audit, ...outcome, ts: new Date(now()).toISOString() };
        append(fd, record);
        if (emergencyCreated && outcome.result !== 'unknown') {
          try { fs.unlinkSync(emergency); } catch { /* The marker continues to block merges. */ }
        }
      } catch (error) {
        if (outcome.result !== 'merged') throw error;
        outcome = { ...outcome, result: 'merged-unlogged' };
        try {
          const backup = fs.openSync(emergency, 'a', 0o600);
          try {
            append(backup, { ...(record ?? { event: 'outcome', ...common, ...audit,
              ts: new Date(timestamp).toISOString() }), ...outcome });
          } finally { fs.closeSync(backup); }
        } catch { /* Best effort; the incomplete intent blocks subsequent merges. */ }
      }
      return outcome;
    } finally { fs.closeSync(fd); }
  } finally { fs.rmdirSync(lock); }
}
