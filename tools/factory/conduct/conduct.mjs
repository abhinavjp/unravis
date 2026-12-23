import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash, randomUUID } from 'node:crypto';
import { spawn, spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { findRoot, parseArgs } from '../lib/cli-util.mjs';
import { actorAllowed, effectiveLevel, isPaused, runCommand } from '../lib/control.mjs';
import { resultPath as gateResultPath, historyDir, logDir } from '../lib/gate-result.mjs';
import { readAutoLedger, readLedger } from '../lib/ledger.mjs';
import { createStatuses } from '../lib/statuses.mjs';
import { closedFile, isDone, readClosed, verifiedMerge, verifyDevelopAncestor, writeClosed } from '../lib/derived-done.mjs';
import { resultPath as attestResultPath, validResult } from '../attest/attest.mjs';
import { createStore, isWorkRequest } from '../dispatch/store.mjs';
import { fillPrompt } from '../dispatch/fill.mjs';
import { evaluateGuard } from '../dispatch/guard.mjs';
import { observe } from '../observe/index.mjs';
import { createRunner, guard } from '../observe/lib.mjs';
import { readSessions } from '../observe/sessions.mjs';
import { readHubJobs } from '../observe/hub.mjs';
import { readUsage } from '../observe/usage.mjs';
import { readRounds } from '../rounds/read.mjs';
import { readTouches } from '../touch/touch.mjs';
import { evaluateGuard as evaluateMergeGuard } from '../merge/guard.mjs';
import { executeMerge } from '../merge/merge.mjs';
import { comparePlans, readFactoryMerges, readPlans, recordPlan } from '../merge/shadow.mjs';
import { show as showAutonomy } from './autonomy.mjs';
import { deriveItem } from './derive.mjs';
import { execute } from './executor.mjs';
import { plan } from './planner.mjs';
import { readApprovalBuilds } from './approve-actions.mjs';
import { dailySummary, writeDailySummary } from './daily-summary.mjs';
import { recordLiveness } from './liveness.mjs';
import { recordPass, shadowDir } from './shadow.mjs';
import { readDailySnapshot, writeDailySnapshot } from './snapshot.mjs';
import { starter } from './starter.mjs';
import { readLevelTwo, replenish } from './replenish.mjs';

const staleMs = 10 * 60 * 1000;
const maxLockAgeMs = 30 * 60 * 1000;
// Real resource budgets will come from TSK-14.5.
const PLACEHOLDER_BUDGET_MB = 256;
const PLACEHOLDER_BUDGET_SECONDS = 120;
const passDeadlineMs = 150000;
const schedulerLimitMs = 285000;
const usage = 'Usage: factory conduct [--dry-run | --act | --scheduled] [--json] [--telemetry] [--out <file>] [--root <dir>]\n--telemetry includes recorder health, measurements and the touch summary.\nExit codes: 0 success, 1 all actions refused or paused, 2 error, 3 pass already running (skipped)';
const hash = (text) => createHash('sha256').update(text).digest('hex');
const canonical = (value) => JSON.stringify(value, (_, entry) => entry && typeof entry === 'object' && !Array.isArray(entry)
  ? Object.fromEntries(Object.keys(entry).sort().map((key) => [key, entry[key]])) : entry);
const roundVersion = hash(['../rounds/read.mjs', '../../decisions/lib/round.mjs', '../../decisions/lib/answers.mjs']
  .map((file) => fs.readFileSync(new URL(file, import.meta.url), 'utf8')).join('\0'));

// The current observer does not provide base-bound status provenance, a trusted
// author policy, risk classifications or complete merge outcomes. Never infer
// those from a PR or from a successful status. A future observer may supply
// mergeInputs and mergeReality as independent trusted observations.
function mergeInput(pr, facts, level, { root, run }) {
  let details;
  const api = (endpoint) => {
    try {
      const result = run('gh', ['api', endpoint], root);
      return result?.status === 0 && !result.error ? JSON.parse(result.stdout) : null;
    } catch { return null; }
  };
  if (Number.isSafeInteger(pr.number) && pr.number > 0) {
    const value = api(`repos/{owner}/{repo}/pulls/${pr.number}`);
    if (value?.number === pr.number && value.state === 'open' && value.merged_at == null &&
        value.closed_at == null && value.merged !== true && value.head?.sha === pr.head?.sha &&
        value.base?.sha === pr.base?.sha) details = value;
  }
  if (!details) return null;
  const supplied = facts?.mergeInputs?.[pr.number];
  if (supplied?.input?.pr?.number === pr.number && supplied.input.pr.head === pr.head?.sha &&
      supplied.input.pr.baseSha === pr.base?.sha && supplied.input.pr.state === 'open') {
    return { ...supplied, input: { ...supplied.input, level } };
  }
  const known = (value) => value == null || typeof value === 'string' && !value.trim() ? undefined : value;
  const head = pr.head?.sha, baseSha = pr.base?.sha;
  const count = known(details.changed_files);
  let files;
  if (Number.isSafeInteger(count) && count > 0 && count <= 300) {
    const entries = [];
    for (let page = 1; page <= 3 && entries.length < count; page++) {
      const part = api(`repos/{owner}/{repo}/pulls/${pr.number}/files?per_page=100&page=${page}`);
      if (!Array.isArray(part) || !part.length || part.length > 100) break;
      entries.push(...part);
    }
    if (entries.length === count) files = { head, complete: true, entries };
  }
  const input = { level, pr: { number: pr.number, head: known(head), baseSha: known(baseSha), state: details.state,
    mergedAt: details.merged_at, closedAt: details.closed_at, changedFiles: count, headBranch: known(pr.head?.ref),
    draft: known(details.draft), mergeable: known(details.mergeable), author: known(pr.user?.login),
    headRepo: known(pr.head?.repo?.full_name), baseRepo: known(pr.base?.repo?.full_name), base: known(pr.base?.ref) },
  files, labels: Array.isArray(details.labels) ? { head, complete: true, entries: details.labels.map((label) => label?.name) } : undefined };
  return { input, policy: {}, repository: null };
}

function mergeEligibility(facts, directory, mergeLogDirectory, now) {
  try {
    const reality = facts?.mergeReality;
    const clock = new Date(now()).toISOString();
    if (reality?.asOf !== clock || reality.completeThrough !== clock) return false;
    const factoryMerges = readFactoryMerges({ directory: mergeLogDirectory });
    return comparePlans({ plans: readPlans({ directory }), outcomes: reality.outcomes, factoryMerges,
      asOf: clock, completeThrough: clock }).eligible === true;
  } catch { return false; }
}

// Separate, explicit allow-list: ordinary conductor actions cannot route to the
// merge API, and the merge executor never receives a planner-supplied input.
const mergeExecutors = Object.freeze({ merge: executeMerge });

function writeJson(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const tmp = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(tmp, `${JSON.stringify(value, null, 2)}\n`, { flag: 'wx', mode: 0o600, flush: true });
    fs.renameSync(tmp, file);
  } finally {
    fs.rmSync(tmp, { force: true });
  }
}

function removeEmpty(dir) {
  try { fs.rmdirSync(dir); } catch (error) {
    if (!['ENOENT', 'ENOTEMPTY', 'EEXIST'].includes(error.code)) throw error;
  }
}

function alive(pid) {
  if (!Number.isSafeInteger(pid) || pid <= 0) return false;
  try { process.kill(pid, 0); return true; } catch (error) { return error.code !== 'ESRCH'; }
}

// Unique markers keep an expired owner's eventual release from removing its successor.
function lockPass(dir, { now = Date.now, maxAgeMs = maxLockAgeMs } = {}) {
  if (!Number.isFinite(maxAgeMs) || maxAgeMs <= 0) throw new Error('Invalid maximum lock age');
  const at = now();
  if (!Number.isFinite(at)) throw new Error('Invalid lock clock');
  fs.mkdirSync(dir, { recursive: true });
  const owner = path.join(dir, 'owner');
  let expired = false;
  try {
    const entries = fs.readdirSync(owner);
    if (entries.length === 1) {
      const marker = path.join(owner, entries[0]);
      const stat = fs.lstatSync(marker);
      const pid = Number(entries[0].match(/^(\d+)-/u)?.[1]);
      let startedAt = stat.mtimeMs;
      try {
        const data = JSON.parse(fs.readFileSync(marker, 'utf8'));
        if (data.pid === pid && typeof data.startedAt === 'string' && Number.isFinite(Date.parse(data.startedAt))) {
          startedAt = Date.parse(data.startedAt);
        }
      } catch { /* Legacy or corrupt markers use their modification time. */ }
      const age = at - startedAt;
      if (age >= maxAgeMs || Math.max(age, at - stat.mtimeMs) >= staleMs && !alive(pid)) {
        try { fs.unlinkSync(marker); expired = age >= maxAgeMs; } catch (error) {
          if (error.code !== 'ENOENT') throw error;
        }
      }
    }
    removeEmpty(owner);
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
  }
  const marker = `${process.pid}-${randomUUID()}`;
  let staged = fs.mkdtempSync(path.join(dir, '.owner-'));
  try {
    fs.writeFileSync(path.join(staged, marker), JSON.stringify({ pid: process.pid, startedAt: new Date(at).toISOString() }),
      { flag: 'wx', mode: 0o600 });
    try { fs.renameSync(staged, owner); staged = null; } catch (error) {
      if (['EEXIST', 'ENOTEMPTY', 'EPERM', 'EACCES'].includes(error.code)) return null;
      throw error;
    }
  } finally {
    if (staged) fs.rmSync(staged, { recursive: true, force: true });
  }
  const release = () => {
    try { fs.unlinkSync(path.join(owner, marker)); } catch (error) { if (error.code !== 'ENOENT') throw error; }
    removeEmpty(owner);
    removeEmpty(dir);
  };
  return { release, expired };
}

function localDir(env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  return path.join(local, 'Unravis', 'factory');
}

// Do not use the store's repairing reader here: a corrupt or unreadable
// request must leave dispatch history unknown, not silently disappear.
function readRequests(dir) {
  try {
    const names = fs.readdirSync(dir).filter((name) => name.endsWith('.json')).sort();
    return names.map((name) => {
      const entry = JSON.parse(fs.readFileSync(path.join(dir, name), 'utf8'));
      if (!/^[a-f0-9]{64}\.json$/u.test(name) || entry?.id !== name.slice(0, -5) ||
          typeof entry.actionKey !== 'string' || hash(entry.actionKey) !== entry.id ||
          !['Waiting for usage', 'Queued', 'Working', 'Needs you', 'Done', 'Failed'].includes(entry.status) ||
          !Number.isFinite(Date.parse(entry.createdAt)) || !Number.isInteger(entry.reclaims) ||
          entry.reclaims < 0 || entry.reclaims > (entry.clientRef === null ? 1 : 3) ||
          typeof entry.consumed !== 'boolean' || !(entry.clientRef === null || entry.clientRef === entry.id) ||
          (entry.status === 'Working' ? typeof entry.lease?.token !== 'string' || !Number.isSafeInteger(entry.lease.expiresAt) ||
            !(entry.state === 'running' || entry.state === 'submitting' && entry.clientRef === entry.id)
            : entry.lease !== null || entry.state !== null)) throw new Error('invalid request');
      return entry;
    });
  } catch (error) {
    return error.code === 'ENOENT' && !fs.existsSync(dir) ? [] : null;
  }
}

// A consumed request alone is not proof of publication: attest consumes before
// writing the status. Require the observed status as well as the signed result,
// request binding and unchanged artifacts, without replaying attest or writing.
function verifiedAttestations(requests, facts, env, root, run, cachedArtifacts) {
  const github = facts?.github?.value ?? facts?.github;
  const store = createStore({ env });
  const verified = new Map();
  const previous = cachedArtifacts && store.verify(cachedArtifacts) ? cachedArtifacts.entries : {};
  const entries = {};
  const heads = new Set((Array.isArray(github?.pulls) ? github.pulls : [])
    .filter((pr) => pr?.state === 'open' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(pr.head?.sha ?? ''))
    .map((pr) => pr.head.sha));
  // A carried status explicitly identifies the old revision and result file.
  const carried = new Set();
  for (const head of heads) {
    if (github?.truncated?.heads?.[head]?.statuses !== false) continue;
    for (const status of Array.isArray(github?.heads?.[head]?.statuses) ? github.heads[head].statuses : []) {
      const match = typeof status?.description === 'string' && status.description.match(/^carried-from ([a-f0-9]{40}|[a-f0-9]{64}): attested ([a-z0-9-]+)$/u);
      if (match && status.state === 'success' && status.context === `factory/${match[2]}` && typeof status.target_url === 'string') {
        carried.add(JSON.stringify([match[1], match[2], status.target_url]));
      }
    }
  }
  const candidates = (Array.isArray(requests) ? requests : []).filter((request) => {
    const { rev, gate } = request?.context ?? {};
    if (!request?.consumed || !Number.isFinite(Date.parse(request.createdAt))) return false;
    if (heads.has(rev)) return true;
    try { return carried.has(JSON.stringify([rev, gate, pathToFileURL(attestResultPath(request.id, env)).href])); } catch { return false; }
  }).sort((a, b) => Date.parse(b.createdAt) - Date.parse(a.createdAt) || String(a.id).localeCompare(String(b.id))).slice(0, 50);
  for (const request of candidates) {
    try {
      const { item, gate, rev } = request.context ?? {};
      if (!request.consumed || typeof item !== 'string' || !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(rev ?? '')) continue;
      const file = attestResultPath(request.id, env);
      const stat = fs.lstatSync(file);
      const created = Date.parse(request.createdAt);
      if (!Number.isFinite(created) || !stat.isFile() || stat.size > 1024 * 1024 || stat.mtimeMs < created) continue;
      const value = JSON.parse(fs.readFileSync(file, 'utf8'));
      if (!validResult(value) || value.status !== 'done' || value.requestId !== request.id ||
          value.gate !== gate || value.rev !== rev || !store.verify(value)) continue;
      if (request.jobId == null
        ? !['local', 'session'].includes(value.transport) || !value.sessionId
        : request.jobId !== (value.hubJobId ?? value.sessionId)) continue;
      const directory = path.dirname(file);
      const matches = value.artifacts.every((artifact) => {
        const parts = artifact.path.split('/');
        if (artifact.path.includes('\\') || parts.some((part) => !part || part === '.' || part === '..' || part.includes(':'))) return false;
        let name = directory;
        for (const part of parts) {
          name = path.join(name, part);
          if (fs.lstatSync(name).isSymbolicLink()) return false;
        }
        const fd = fs.openSync(name, 'r');
        try {
          const info = fs.fstatSync(fd);
          if (!info.isFile() || info.size > 64 * 1024 * 1024) return false;
          const key = JSON.stringify([name, info.mtimeMs, info.size, info.ctimeMs, info.ino, info.dev]);
          if (typeof previous?.[key] === 'string' && /^[a-f0-9]{64}$/u.test(previous[key])) {
            entries[key] = previous[key];
            return previous[key] === artifact.sha256;
          }
          const digest = createHash('sha256');
          const buffer = Buffer.allocUnsafe(64 * 1024);
          let total = 0, bytes;
          while ((bytes = fs.readSync(fd, buffer, 0, buffer.length, null)) !== 0) {
            total += bytes;
            if (total > 64 * 1024 * 1024) return false;
            digest.update(buffer.subarray(0, bytes));
          }
          const after = fs.fstatSync(fd);
          if (after.mtimeMs !== info.mtimeMs || after.ctimeMs !== info.ctimeMs || after.size !== info.size) return false;
          entries[key] = digest.digest('hex');
          return entries[key] === artifact.sha256;
        } finally { fs.closeSync(fd); }
      });
      if (!matches) continue;
      for (const [head, data] of Object.entries(github?.heads ?? {})) {
        if (!heads.has(head) ||
            github?.truncated?.heads?.[head]?.statuses !== false || !Array.isArray(data?.statuses)) continue;
        const status = data.statuses.find((entry) => entry.context === `factory/${gate}`);
        const description = head === rev ? `attested ${gate}` : `carried-from ${rev}: attested ${gate}`;
        if (status?.state !== 'success' || status.description !== description ||
            status.target_url !== pathToFileURL(file).href) continue;
        let carryForward;
        if (head !== rev) {
          // Run the shared carry policy against the verified source and observed
          // target in a read-only simulation; no status is published here.
          const simulatedRun = (command, args, cwd) => {
            if (command !== 'gh') return run(command, args, cwd);
            if (args.includes('POST')) return { status: 0, stdout: '{}' };
            if (args[1]?.includes(`/commits/${rev}/statuses`)) return { status: 0, stdout: JSON.stringify([[{
              context: `factory/${gate}`, state: 'success', description: `attested ${gate}`, target_url: status.target_url,
            }]]) };
            if (args[1]?.includes(`/commits/${head}/statuses`)) return { status: 0, stdout: '[[]]' };
            return { status: 1, stdout: '' };
          };
          const policy = createStatuses({ root, run: simulatedRun, env, act: true }).carryForward(rev, head);
          if (policy.result !== 'ok' || !policy.carried.includes(`factory/${gate}`)) continue;
          carryForward = { ...policy, oldSha: rev, newSha: head };
        }
        const key = JSON.stringify([item, gate, head]);
        if (!verified.has(key)) verified.set(key, {
          verified: true, gate, rev, state: 'pass', evidence: pathToFileURL(file).href,
          ...(carryForward ? { carryForward } : {}),
        });
      }
    } catch { /* Unreadable or invalid evidence is never an attestation. */ }
  }
  return { reader: ({ item, gate, rev }) => verified.get(JSON.stringify([item, gate, rev])),
    fingerprint: [...verified.entries()].sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0),
    artifacts: Object.keys(entries).length ? { entries, hmac: store.sign({ entries }) } : null };
}

function readPrepush(root, run) {
  try {
    const file = gateResultPath({ cwd: root, runner: (command, args) => {
      const result = run(command, args, root);
      if (result.error || result.status !== 0 || typeof result.stdout !== 'string' || !result.stdout.trim()) throw new Error('git path unavailable');
      return result.stdout;
    } });
    try {
      const stat = fs.lstatSync(file);
      if (!stat.isFile() || stat.size > 1024 * 1024) throw new Error('invalid gate result');
      const result = JSON.parse(fs.readFileSync(file, 'utf8'));
      if (!result || typeof result !== 'object' || Array.isArray(result) ||
          !/^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(result.head ?? '')) throw new Error('invalid gate result');
      return { result, evidence: pathToFileURL(file).href };
    } catch (error) {
      if (error.code === 'ENOENT') return null;
      // A broken local result must not turn into the cloud-check fallback.
      const current = run('git', ['rev-parse', 'HEAD'], root);
      const head = current.status === 0 && typeof current.stdout === 'string' ? current.stdout.trim() : null;
      return { result: { head }, evidence: pathToFileURL(file).href };
    }
  } catch { return null; }
}

function failureHistory(env) {
  const dir = historyDir(env);
  let entries;
  try {
    entries = fs.readdirSync(dir, { withFileTypes: true }).filter((entry) => entry.name.endsWith('.json'));
  } catch (error) {
    return { item: 'factory-complete', historyComplete: error.code === 'ENOENT', history: [] };
  }
  try {
    if (entries.length > 4096 || entries.some((entry) => !entry.isFile())) throw new Error('incomplete history');
    let bytes = 0;
    return { item: 'factory-complete', historyComplete: true, history: entries.sort((a, b) => a.name.localeCompare(b.name))
      .map((entry) => {
        const file = path.resolve(dir, entry.name);
        const size = fs.statSync(file).size;
        bytes += size;
        if (size > 1024 * 1024 || bytes > 8 * 1024 * 1024) throw new Error('history too large');
        return { result: JSON.parse(fs.readFileSync(file, 'utf8')), evidence: pathToFileURL(file).href };
      }) };
  } catch {
    return { item: 'factory-complete', historyComplete: false, history: [] };
  }
}

function prepushLogs(prepush, env) {
  try {
    const result = prepush?.result;
    const step = result?.steps?.find((entry) => entry.id === result.failing?.step);
    if (!step?.logFile || !path.isAbsolute(step.logFile)) return prepush;
    const file = path.resolve(step.logFile);
    if (path.dirname(file) !== path.resolve(logDir(env)) || !fs.lstatSync(file).isFile()) return prepush;
    const fd = fs.openSync(file, 'r');
    try {
      const size = fs.fstatSync(fd).size;
      const length = Math.min(size, 3000);
      const buffer = Buffer.alloc(length);
      const count = fs.readSync(fd, buffer, 0, length, size - length);
      if (count !== length) return prepush;
      const content = `${size > length ? '[tail only]\n' : ''}${buffer.toString('utf8')}`;
      return { ...prepush, logs: { [step.logFile]: content } };
    } finally { fs.closeSync(fd); }
  } catch { return prepush; }
}

function ledger(root, file) {
  try {
    if (!path.isAbsolute(file)) return null;
    const rows = readLedger(root);
    const auto = readAutoLedger(file, { strict: true });
    const raw = ledgerInput(file);
    if (auto.skipped || raw === null || raw && !raw.endsWith('\n')) return null;
    const ids = new Set(rows.map((row) => row.id));
    return [...rows, ...[...auto.entries.values()].filter((row) => !ids.has(row.id))];
  } catch { return null; }
}

function ledgerInput(file) {
  try { return fs.readFileSync(file, 'utf8'); } catch (error) {
    return error.code === 'ENOENT' ? '' : null;
  }
}

// Collect the raw inputs before reusing the validated round derivation. The
// listing includes filenames as well as contents, including archived rounds.
function roundInputs(root) {
  const forge = path.join(root, '.forge');
  try {
    const result = {};
    for (const entry of fs.readdirSync(forge, { withFileTypes: true }).filter((item) => item.isDirectory()).sort((a, b) => a.name.localeCompare(b.name))) {
      const dir = path.join(forge, entry.name, 'decisions');
      let names;
      try { names = fs.readdirSync(dir).sort(); } catch (error) {
        if (error.code === 'ENOENT') continue;
        throw error;
      }
      result[entry.name] = Object.fromEntries(names.filter((name) => name.endsWith('.json')).map((name) => [name, fs.readFileSync(path.join(dir, name), 'utf8')]));
    }
    return result;
  } catch { return null; }
}

function readCache(file) {
  try {
    const cached = JSON.parse(fs.readFileSync(file, 'utf8'));
    if (cached.version !== 2 || !/^[a-f0-9]{64}$/u.test(cached.key) || !/^[a-f0-9]{64}$/u.test(cached.roundKey) || !Array.isArray(cached.rounds) ||
        cached.digest !== hash(canonical(cached.rounds))) return null;
    return cached;
  } catch { return null; }
}

// The planner runs every time with the original clock and timestamps. The key
// only describes reusable observations, not timestamps generated by the reader.
function observationKey(value) {
  if (Array.isArray(value)) return value.map(observationKey);
  if (!value || typeof value !== 'object') return value;
  const envelope = Object.hasOwn(value, 'value') && Object.hasOwn(value, 'observedAt');
  const unknown = value.unknown === true && typeof value.reason === 'string';
  return Object.fromEntries(Object.entries(value)
    .filter(([key]) => !(envelope && key === 'observedAt') && !(unknown && key === 'since') &&
      !((envelope || unknown) && Object.hasOwn(value, 'stale') && key === 'ageMs'))
    .map(([key, entry]) => [key, observationKey(entry)]));
}

function cacheFacts(facts) {
  const { generatedAt: _generatedAt, ...observations } = facts ?? {};
  const normalized = observationKey(observations);
  // The hub reader derives ageMs anew from each job's persistent created time.
  for (const hub of Object.values(normalized.hub ?? {})) {
    if (Array.isArray(hub?.value?.jobs)) {
      hub.value.jobs = hub.value.jobs.map((job) => {
        if (!job || typeof job !== 'object' || Array.isArray(job)) return job;
        const { ageMs: _ageMs, ...rest } = job;
        return rest;
      });
    }
  }
  return normalized;
}

// TSK-14.5's separate measurement module is not present in this tree. Record
// the same process-wide high-water mark and elapsed wall time in the pass.
export function measurePass(started, { clock = () => performance.now(), resourceUsage = () => process.resourceUsage() } = {}) {
  const durationMs = Math.max(0, clock() - started);
  const peakMemoryBytes = resourceUsage().maxRSS * 1024;
  if (!Number.isFinite(durationMs) || !Number.isFinite(peakMemoryBytes) || peakMemoryBytes < 0) throw new Error('measurement unavailable');
  return { durationMs, seconds: durationMs / 1000, peakMemoryBytes,
    overBudget: durationMs > PLACEHOLDER_BUDGET_SECONDS * 1000 || peakMemoryBytes > PLACEHOLDER_BUDGET_MB * 1024 * 1024 };
}

// Failure rows use the shadow reader's gap format, including its hash chain.
// Only fixed, non-sensitive reasons are persisted.
function recordFailedShadow({ timestamp, scheduled, reason }, { directory }) {
  fs.mkdirSync(directory, { recursive: true });
  const day = timestamp.slice(0, 10);
  const file = path.join(directory, `${day}.jsonl`);
  const tail = path.join(directory, `${day}.tail`);
  const previousDay = new Date(Date.parse(`${day}T00:00:00.000Z`) - 86400000).toISOString().slice(0, 10);
  const read = (name) => {
    try {
      const stat = fs.statSync(name);
      if (!stat.isFile() || stat.size > 32 * 1024 * 1024) throw new Error('invalid shadow log');
      return fs.readFileSync(name);
    } catch (error) {
      if (error.code === 'ENOENT') return Buffer.alloc(0);
      throw error;
    }
  };
  const data = read(file);
  const lastLine = (bytes) => {
    if (!bytes.length) return null;
    const end = bytes.at(-1) === 10 ? bytes.length - 1 : bytes.length;
    const start = bytes.lastIndexOf(10, end - 1) + 1;
    return bytes.subarray(start);
  };
  const previous = data.length ? lastLine(data) : lastLine(read(path.join(directory, `${previousDay}.jsonl`)));
  const repair = data.length && data.at(-1) !== 10 ? '\n' : '';
  const prev = previous ? createHash('sha256').update(previous).update(repair).digest('hex') : '0'.repeat(64);
  let seq = 1 + (repair ? 1 : 0);
  for (const byte of data) if (byte === 10) seq++;
  let checkpoint = null;
  try { checkpoint = JSON.parse(fs.readFileSync(tail, 'utf8')); } catch (error) {
    if (error.code && error.code !== 'ENOENT') throw error;
  }
  const oldHash = data.length ? hash(lastLine(data)) : null;
  const safeTail = data.length ? checkpoint?.seq === seq - 1 && checkpoint.hash === oldHash : !fs.existsSync(tail);
  const row = { version: 1, type: 'gap', timestamp, scheduled, plan: null, failed: true, reason, seq, prev };
  const line = `${JSON.stringify(row)}\n`;
  if (data.length + Buffer.byteLength(repair + line) > 32 * 1024 * 1024) return { recorded: false };
  fs.appendFileSync(file, repair + line, { mode: 0o600 });
  if (safeTail) fs.writeFileSync(tail, JSON.stringify({ seq, hash: hash(line) }), { mode: 0o600 });
  return row;
}

// Preserve unknowns for incomplete or ambiguous observations rather than
// claiming that a missing item or gate passed.
function snapshotData(facts, actions, findings, at) {
  const unknown = (reason) => ({ unknown: true, reason, since: at });
  const git = facts?.git;
  const github = facts?.github?.value ?? facts?.github;
  const base = git?.snapshots?.find((entry) => entry.ref === 'origin/develop');
  const summary = actions.find((entry) => entry.command?.type === 'write-daily-summary');
  const health = [...(summary?.command?.content?.health ?? []), ...findings];
  if (!base?.items || base.error || git?.headsUnknown || !Array.isArray(github?.pulls) ||
      github.unknown || github.truncated?.pulls !== false) {
    const missing = [(!base?.items || base.error) && 'origin/develop could not be read', git?.headsUnknown && 'branch heads could not be read',
      (!Array.isArray(github?.pulls) || github.unknown) ? 'pull requests could not be read' : github.truncated?.pulls !== false && 'the pull request list was cut short'].filter(Boolean);
    return { items: unknown('item observations incomplete'), gates: unknown('gate observations incomplete'), health, missing };
  }
  const missing = [];
  const states = new Map();
  for (const [name, observed] of Object.entries(base.items)) {
    if (observed?.unknown || !observed?.value?.item) missing.push(`item ${name} on develop`);
    else states.set(observed.value.item, observed.value);
  }
  for (const pr of github.pulls.filter((entry) => entry.state === 'open')) {
    const head = git.snapshots.find((entry) => entry.ref === pr.head?.sha);
    if (!head?.items || head.error || head.comparison?.unknown) { missing.push(`head of PR ${pr.number}`); continue; }
    for (const [name, observed] of Object.entries(head.items)) {
      const state = observed?.value;
      if (observed?.unknown || !state?.item) { missing.push(`item ${name} on PR ${pr.number}`); continue; }
      if (state.links?.pr === pr.number || state.links?.branch === pr.head?.ref ||
          (git.links ?? []).some((link) => link.item === state.item && link.branch === pr.head?.ref && link.ref === pr.head?.sha)) {
        states.set(state.item, state);
      }
    }
  }
  const items = [], gates = {};
  for (const state of states.values()) {
    const matches = github.pulls.filter((pr) => state.links?.pr != null ? pr.number === state.links.pr
      : state.links?.branch && state.links.branch === pr.head?.ref ||
        (git.links ?? []).some((link) => link.item === state.item && link.branch === pr.head?.ref && link.ref === pr.head?.sha));
    const pr = matches.length === 1 ? matches[0] : null;
    const head = pr?.state === 'open' ? git.snapshots.find((entry) => entry.ref === pr.head?.sha) : null;
    const observed = head?.items?.[state.item];
    const invalidHead = pr?.state === 'open' && (!observed?.value || observed.unknown || head.error || head.comparison?.unknown ||
      (git.divergences ?? []).some((entry) => entry.item === state.item && entry.head === pr.head?.sha));
    const current = invalidHead ? state : observed?.value ?? state;
    items.push(current);
    if (!pr || invalidHead) {
      gates[state.item] = unknown('item head unavailable or ambiguous');
      continue;
    }
    const supplied = facts.items?.[state.item] ?? {};
    try {
      const derived = deriveItem({ ...supplied, state: current, pr, head: pr.head?.sha, github,
        requiredChecks: supplied.requiredChecks ?? github.heads?.[pr.head?.sha]?.requiredChecks?.map((check) => check.name),
        prepush: supplied.prepush ?? (facts.prepush?.result?.head === pr.head?.sha ? facts.prepush : undefined),
        attestationReader: supplied.attestationReader ?? facts.attestationReader, rounds: supplied.rounds ?? facts.rounds });
      gates[state.item] = derived.gates;
    } catch {
      gates[state.item] = unknown('gate derivation unavailable');
    }
  }
  return { items: missing.length ? unknown('item observations incomplete') : items,
    gates: missing.length ? unknown('gate observations incomplete') : gates, health, missing };
}

export function buildJudgeRequest(selected) {
  const template = selected.requestTemplate;
  const context = { ...template.context };
  if (template.promptRef === 'diagnose' && context.gateResult && context.logs) {
    context.cause = { kind: 'failed-gate', evidence: `${context.gate} ${context.rev}` };
  }
  return { actionKey: selected.key, kind: template.kind, context,
    title: selected.why, promptRef: template.promptRef };
}

function recordVerifiedMerges(facts, closed, file, verifiedAt, verifyAncestor) {
  const github = facts?.github?.value ?? facts?.github;
  const snapshots = facts?.git?.snapshots;
  const base = Array.isArray(snapshots) && snapshots.find((snapshot) => snapshot?.ref === 'origin/develop');
  if (!base || base.error || facts?.github?.unknown) return closed;
  const items = Object.create(null);
  for (const entry of Object.values(base.items ?? {})) {
    const state = entry?.value;
    if (entry?.unknown || !state?.item || isDone(state, closed)) continue;
    const merge = verifiedMerge(state, github, { verifyAncestor });
    if (merge) items[state.item] = { ...merge, verifiedAt };
  }
  if (!Object.keys(items).length) return closed;
  const stored = writeClosed(file, { schema: 1, items });
  return { schema: 1, items: { ...closed.items, ...stored.items } };
}

// The planner owns gate derivation and always runs again. Only validated
// decision-round parsing is cached, never an action list or an ACT result.
export async function conduct({ root = process.cwd(), env = process.env, act = false, scheduled = false, out,
  closedPath = closedFile(env), initialClosed, verifyAncestor,
  getFacts, getLedger = ledger, getRequests = readRequests, getRounds = readRounds,
  readers = {}, hubs, makePlan = plan, runActions = execute, run = runCommand, now = Date.now, lockMaxAgeMs = maxLockAgeMs,
  getStarter = starter, getReplenish = replenish, getFailureHistory = failureHistory, recordShadow = recordPass, heartbeat = recordLiveness,
  snapshotDay = writeDailySnapshot, measure = measurePass, touches = readTouches, deadlineMs = passDeadlineMs, onDeadline } = {}) {
  const started = performance.now();
  const passStart = now();
  if (!Number.isFinite(deadlineMs) || deadlineMs <= 0) throw new Error('invalid pass deadline');
  const passTime = new Date(passStart).toISOString();
  const local = localDir(env);
  const lock = lockPass(path.join(local, 'conductor.lock'), { now: () => passStart, maxAgeMs: lockMaxAgeMs });
  if (!lock) {
    const error = new Error('conductor pass already running');
    error.code = 'CONDUCTOR_RUNNING';
    throw error;
  }
  let planHash = null, failure, failed = false, result, snapshot, actions, touchReport, acting = false;
  let phase = 'observation', deadlineReported = false;
  const health = [];
  const controller = new AbortController();
  const finding = (kind, reason, evidence = []) => health.push({ kind, reason, since: passTime, evidence });
  const remaining = () => Math.max(0, Math.min(deadlineMs - (now() - passStart), deadlineMs - (performance.now() - started)));
  const deadline = () => {
    if (!deadlineReported) {
      finding('pass-deadline', 'conductor pass deadline exceeded; remaining recorders skipped');
      controller.abort();
      try { onDeadline?.(); } catch { /* notification is advisory */ }
    }
    deadlineReported = true;
    const error = new Error('conductor pass deadline exceeded');
    error.code = 'PASS_DEADLINE';
    return error;
  };
  const bounded = async (fn) => {
    const ms = remaining();
    if (ms <= 0) throw deadline();
    let timer;
    try {
      const value = await Promise.race([
        Promise.resolve().then(fn),
        new Promise((_, reject) => { timer = setTimeout(() => reject(deadline()), ms); }),
      ]);
      if (remaining() <= 0) throw deadline();
      return value;
    } finally { clearTimeout(timer); }
  };
  const originalRun = run;
  run = (command, args, cwd) => {
    const ms = remaining();
    if (ms <= 0) throw deadline();
    if (originalRun !== runCommand) return originalRun(command, args, cwd);
    return runCommand(command, args, cwd, (name, argv, options) =>
      spawnSync(name, argv, { ...options, windowsHide: true, timeout: Math.max(1, Math.min(options.timeout, ms)) }));
  };
  try {
    let closed = initialClosed ?? readClosed(closedPath);
    if (!getFacts) {
      const runner = createRunner();
      getFacts = () => observe({ runner: {
        git: (args) => runner.git(args, { cwd: root, windowsHide: true }),
        gh: (args) => runner.gh(args, { cwd: root, windowsHide: true }),
        fetch: runner.fetch,
      }, hubs, closed, readers: { sessions: () => readSessions({ stateDir: local }), ...readers } });
    }
    const facts = await bounded(() => getFacts({ signal: controller.signal }));
    closed = recordVerifiedMerges(facts, closed, closedPath, passTime,
      verifyAncestor ?? ((mergeSha) => verifyDevelopAncestor(mergeSha, { root, run })));
    const autoFile = path.join(env.UNRAVIS_FACTORY_DIR || local, 'ledger-auto.jsonl');
    const rows = await bounded(() => getLedger(root, autoFile));
    const requests = await bounded(async () => { const value = await getRequests(path.join(local, 'requests')); return Array.isArray(value) ? value.filter(isWorkRequest) : value; });
    const prepush = prepushLogs(facts?.prepush ?? readPrepush(root, run), env);
    const cacheFile = path.join(local, 'conductor-cache.json');
    const cached = readCache(cacheFile);
    const verified = verifiedAttestations(requests, facts, env, root, run, cached?.artifacts);
    const attestationReader = verified.reader;
    const rawRounds = roundInputs(root);
    const input = { root: path.resolve(root), facts: cacheFacts(facts), state: null, ledger: rows,
      ledgerFiles: [ledgerInput(path.join(root, 'docs', 'factory', 'ledger.jsonl')), ledgerInput(autoFile)],
      requests, prepush, attestations: verified.fingerprint, usage: observationKey(facts?.usage), rounds: rawRounds, roundVersion };
    const key = hash(canonical(input));
    const roundKey = hash(canonical({ root: path.resolve(root), rounds: rawRounds, roundVersion }));
    const roundsHit = rawRounds !== null && cached?.roundsValid !== false && cached?.roundKey === roundKey;
    const cacheHit = roundsHit && cached.key === key;
    let rounds = roundsHit ? cached.rounds : null;
    if (!roundsHit) {
      rounds = await bounded(() => getRounds({ root, signal: controller.signal }));
      const after = roundInputs(root);
      if (rawRounds !== null && canonical(rawRounds) === canonical(after) && Array.isArray(rounds) && !rounds.some((entry) => entry?.unknown || entry?.answersStale?.unknown)) {
        writeJson(cacheFile, { version: 2, key, roundKey, rounds, digest: hash(canonical(rounds)), artifacts: verified.artifacts });
      } else {
        // Artifact verification remains reusable even when rounds are unreadable.
        writeJson(cacheFile, { version: 2, key, roundKey, rounds: [], roundsValid: false,
          digest: hash(canonical([])), artifacts: verified.artifacts });
      }
    } else if (!cacheHit || canonical(cached.artifacts ?? null) !== canonical(verified.artifacts)) {
      writeJson(cacheFile, { ...cached, key, artifacts: verified.artifacts });
    }
    const items = facts?.items && typeof facts.items === 'object' && !Array.isArray(facts.items) ? { ...facts.items } : {};
    for (const observed of Array.isArray(facts?.git?.snapshots) ? facts.git.snapshots : []) {
      for (const entry of Object.values(observed?.items ?? {})) {
        const item = entry?.value?.item;
        if (typeof item !== 'string') continue;
        const supplied = items[item] ?? {};
        items[item] = { ...supplied, attestationReader: supplied.attestationReader ?? attestationReader,
          ...(supplied.prepush || prepush?.result?.head !== observed.ref ? {} : { prepush }) };
      }
    }
    phase = 'starter';
    const ready = await bounded(() => getStarter({ root, env, facts, requests, run, signal: controller.signal }));
    try { touchReport = await bounded(() => touches({ env, now, signal: controller.signal })); } catch (error) {
      if (error.code === 'PASS_DEADLINE') throw error;
      touchReport = { unknown: true, reason: 'touch log unavailable', since: passTime, sampleSize: null, perReason: null, perWeek: null };
    }
    const history = await bounded(() => getFailureHistory(env));
    const approvalBuilds = readApprovalBuilds(requests, { root, run });
    snapshot = { ...facts, closed, rounds, items, prepush, attestationReader, touches: touchReport, approvalBuilds,
      failureHistory: facts?.failureHistory ?? history,
      starter: { ...ready, level: effectiveLevel({ root, run }) } };
    // Manual plans must not publish the scheduled shadow-week directory.
    // Acting/scheduled plans use the comparator's default evidence directory.
    const mergeDirectory = act || scheduled ? shadowDir(env) : path.join(local, 'merge-shadow');
    const mergeLogDirectory = path.join(local, 'conductor');
    const github = facts?.github?.value ?? facts?.github;
    const pulls = Array.isArray(github?.pulls) ? github.pulls.filter((pr) => pr?.state === 'open') : [];
    const mergeContexts = new Map();
    const mergePlans = [];
    const authority = showAutonomy({ root, run, env, now: now() });
    const mergeReadDeadline = performance.now() + Math.min(10000, remaining());
    const mergeRead = (command, args, cwd) => {
      const ms = Math.min(mergeReadDeadline - performance.now(), remaining());
      if (ms <= 0) return { status: 1 };
      if (originalRun !== runCommand) return originalRun(command, args, cwd);
      return runCommand(command, args, cwd, (name, argv, options) =>
        spawnSync(name, argv, { ...options, windowsHide: true, timeout: Math.max(1, Math.min(2000, ms)) }));
    };
    for (const pr of pulls) {
      const context = mergeInput(pr, facts, authority.level, { root, run: mergeRead });
      if (!context) {
        mergePlans.push({ pr: pr.number, head: pr.head?.sha,
          verdict: { decision: 'hold', reasons: ['merge plan skipped: read failed'] },
          recorded: false, level: authority.level, eligible: false });
        continue;
      }
      const verdict = evaluateMergeGuard(context.input, context.policy);
      let recorded = false;
      try {
        recordPlan({ pr: pr.number, input: context.input, policy: context.policy },
          { directory: mergeDirectory, root, run, now });
        recorded = true;
        mergeContexts.set(pr.number, context);
      } catch { /* The plan explicitly reports that recording failed. */ }
      mergePlans.push({ pr: pr.number, head: pr.head?.sha, verdict, recorded, level: authority.level, eligible: false });
    }
    if (authority.level === 3 && github?.truncated?.pulls === false && !github?.unknown &&
        mergeEligibility(facts, mergeDirectory, mergeLogDirectory, now)) {
      for (const entry of mergePlans) entry.eligible = true;
    }
    snapshot.mergePlans = mergePlans;
    phase = 'planning';
    actions = await bounded(() => makePlan(snapshot, undefined, rows, requests, facts?.usage, { wiring: true }));
    acting = act || scheduled && effectiveLevel({ root, run }) > 0;
    // The opt-in count is informational, not a change in actionable work.
    const hashActions = actions.flatMap((entry) => {
      if (entry.command?.type !== 'write-daily-summary') return [entry];
      const content = entry.command.content;
      const health = content.health.filter((row) => row.kind !== 'starter-info');
      if (!health.length && !content.decisions.length) return [];
      return [{ ...entry, command: { ...entry.command, content: { ...content, health } } }];
    });
    planHash = hash(canonical(hashActions));
    if (out) writeJson(path.resolve(out), actions);
    phase = 'execution';
    const claudeActions = actions.filter((entry) => entry.kind === 'claude');
    const implementActions = claudeActions.filter((entry) => entry.requestTemplate?.kind === 'implement');
    const results = acting ? await bounded(() => runActions(actions.filter((entry) =>
      entry.kind !== 'note' && entry.kind !== 'claude' && entry.command?.type !== 'merge'),
      { root, env, run, act: true, facts: snapshot, signal: controller.signal })) : [];
    if (act && actorAllowed(env, 'merge') && !isPaused(env) && !isPaused(process.env) && local === localDir(process.env)) {
      for (const selected of actions.filter((entry) => entry.kind === 'auto' && entry.command?.type === 'merge')) {
        const planned = mergePlans.find((entry) => entry.pr === selected.command.pr && entry.head === selected.command.head);
        const original = mergeContexts.get(selected.command.pr);
        if (!planned?.recorded || !planned.eligible || planned.verdict.decision !== 'merge' || !original) continue;
        const freshFacts = await bounded(() => getFacts({ signal: controller.signal }));
        const freshGithub = freshFacts?.github?.value ?? freshFacts?.github;
        const matches = Array.isArray(freshGithub?.pulls) ? freshGithub.pulls.filter((pr) =>
          pr?.state === 'open' && pr.number === planned.pr && pr.head?.sha === planned.head) : [];
        const current = showAutonomy({ root, run, env, now: now() });
        if (current.level !== 3 || isPaused(env) || isPaused(process.env) || freshGithub?.unknown ||
            freshGithub?.truncated?.pulls !== false || matches.length !== 1 ||
            !mergeEligibility(freshFacts, mergeDirectory, mergeLogDirectory, now)) continue;
        const fresh = mergeInput(matches[0], freshFacts, current.level, { root, run: mergeRead });
        if (!fresh) continue;
        const verdict = evaluateMergeGuard(fresh.input, fresh.policy);
        if (verdict.decision !== 'merge' || verdict.reasons.length ||
            fresh.input.pr.baseSha !== original.input.pr.baseSha ||
            canonical(fresh.policy) !== canonical(original.policy) || fresh.repository !== original.repository ||
            isPaused(env) || isPaused(process.env) || showAutonomy({ root, run, env, now: now() }).level !== 3) continue;
        const outcome = mergeExecutors.merge({ pr: planned.pr, input: fresh.input, policy: fresh.policy },
          { root, env, run, now, repository: fresh.repository, act: true });
        results.push({ action: selected, ...outcome });
      }
    }
    // The owner's per-actor L2 switches (continuity.json levelTwo) narrow level 2; they never raise it.
    const levelTwo = readLevelTwo(env);
    if (acting && levelTwo.claudeRequests && !isPaused(env) && effectiveLevel({ root, run }) >= 2 && !isPaused(env)) {
      for (const selected of claudeActions.filter((entry) => !implementActions.includes(entry))) {
        const template = selected.requestTemplate;
        // Batch and preventive actions remain proposals until dedicated templates exist.
        if (!template || ['hub-outcomes', 'propose-preventive-check'].includes(template.promptRef)) continue;
        const { title, promptRef, ...candidate } = buildJudgeRequest(selected);
        const context = candidate.context;
        if (!['request', 'decision', 'failed-gate', 'pull-request'].includes(context.cause?.kind) ||
            typeof context.cause.evidence !== 'string' || !context.cause.evidence.trim()) continue;
        try {
          const latest = await bounded(async () => { const value = await getRequests(path.join(local, 'requests')); return Array.isArray(value) ? value.filter(isWorkRequest) : value; });
          if (!Array.isArray(latest) || !Array.isArray(rows)) throw new Error('request history unknown');
          const starts = rows.map((record) => {
            if (record?.context && Number.isSafeInteger(record.startedAt)) return record.context.diagnoseActionKey
              ? { ...record, actionKey: record.context.diagnoseActionKey } : record;
            const request = latest.find((value) => value.id === record?.actionId);
            return request ? { actionKey: request.context?.diagnoseActionKey ?? request.actionKey, kind: request.kind, context: request.context,
              startedAt: Date.parse(record.at) } : record;
          });
          const reserved = latest.filter((request) => ['Queued', 'Waiting for usage', 'Working'].includes(request.status));
          for (const request of reserved) {
            if (!starts.some((start) => start?.actionKey === request.actionKey)) {
              starts.push({ actionKey: request.actionKey, kind: request.kind, context: request.context,
                startedAt: Date.parse(request.createdAt) });
            }
          }
          const sameAction = (request) => request.actionKey === selected.key ||
            request.context?.diagnoseActionKey === selected.key;
          if (latest.some((request) => sameAction(request) &&
              ['Queued', 'Working', 'Needs you', 'Waiting for usage'].includes(request.status))) continue;
          const decision = evaluateGuard({ request: candidate, usage: facts?.usage, running: reserved, starts,
            now: Date.parse(facts.generatedAt), usageResetAt: facts.usageResetAt });
          if (decision.decision !== 'start') continue;
          fillPrompt(template.promptRef === 'diagnose' ? 'diagnosis' : template.promptRef, candidate, { env });
          if (isPaused(env) || effectiveLevel({ root, run }) < 2 || isPaused(env)) break;
          let actionKey = selected.key;
          if (template.promptRef === 'diagnose' && latest.some(sameAction)) {
            // Store ids are hashes of actionKey. Bind a subsequent diagnosis
            // to its failure evidence while retaining the logical key for deduplication.
            if (!context.gateResult) continue;
            if (latest.some((request) => sameAction(request) &&
                canonical(request.context?.gateResult) === canonical(context.gateResult))) continue;
            actionKey = JSON.stringify(['diagnose-retry', selected.key, hash(canonical(context.gateResult))]);
            context.diagnoseActionKey = selected.key;
          }
          const request = await bounded(() => createStore({ env, now }).createRequest({ ...candidate, actionKey,
            title, promptRef }));
          if (request.status === 'Queued') results.push({ action: selected, result: 'queued', requestId: request.id });
        } catch (error) {
          if (error.code === 'PASS_DEADLINE') throw error;
          results.push({ action: selected, result: 'refused', reason: 'request facts or store unavailable' });
        }
      }
    }
    if (acting && levelTwo.implement && implementActions.length && !isPaused(env) && effectiveLevel({ root, run }) >= 2 && !isPaused(env)) {
      const selected = implementActions[0];
      const entry = ready.items?.find((candidate) => candidate.item === selected.item &&
        selected.key === JSON.stringify(['backlog', candidate.id, 'implement']));
      const template = selected.requestTemplate;
      if (entry && canonical(template) === canonical({ kind: 'implement', item: entry.item, packet: entry.packet,
        writeScope: entry.writeScope, proof: entry.proof, cause: entry.cause, rev: entry.rev,
        title: entry.title, definitionOfDone: entry.definitionOfDone })) {
        const latest = await bounded(async () => { const value = await getRequests(path.join(local, 'requests')); return Array.isArray(value) ? value.filter(isWorkRequest) : value; });
        const rechecked = await bounded(() => getStarter({ root, env, facts, requests: latest, run, signal: controller.signal }));
        const current = rechecked.items?.find((candidate) => canonical(candidate) === canonical(entry));
        const context = { item: entry.item, packet: entry.packet, writeScope: entry.writeScope, proof: entry.proof,
          cause: entry.cause, rev: entry.rev, gate: 'implement', backlog: entry.id, starter: true,
          title: entry.title, definitionOfDone: entry.definitionOfDone };
        const candidate = { actionKey: selected.key, kind: 'implement', context };
        const reserved = Array.isArray(latest) ? latest.filter((request) => request.status === 'Working' ||
          request.kind === 'implement' && ['Queued', 'Waiting for usage'].includes(request.status)) : null;
        const starts = Array.isArray(rows) ? rows.map((record) => {
          if (record?.context && Number.isSafeInteger(record.startedAt)) return record;
          const request = latest?.find((value) => value.id === record?.actionId);
          return request ? { actionKey: request.actionKey, kind: request.kind, context: request.context,
            startedAt: Date.parse(record.at) } : record;
        }) : null;
        const decision = evaluateGuard({ request: candidate, usage: facts?.usage, running: reserved, starts,
          now: Date.parse(facts.generatedAt), usageResetAt: facts.usageResetAt });
        if (current && decision.decision === 'start' && !isPaused(env) && effectiveLevel({ root, run }) >= 2 && !isPaused(env)) {
          try {
            fillPrompt('implement', candidate, { env });
            const request = await bounded(() => createStore({ env, now }).createRequest({ ...candidate, title: entry.title, promptRef: 'implement' }));
            results.push({ action: selected, result: 'queued', requestId: request.id });
          } catch (error) {
            if (error.code === 'PASS_DEADLINE') throw error;
            results.push({ action: selected, result: 'refused', reason: 'request facts or store unavailable' });
          }
        }
      }
    }
    // Product replenishment (BL-1236): the scheduled pass fills free durable-worker slots from the queue. Off unless continuity.json
    // enables it; it creates packets only while this pass acts at level 2 or more and nothing is paused, and never merges.
    let replenished = null;
    if (scheduled || act) {
      try {
        const allowed = acting && !isPaused(env) && effectiveLevel({ root, run }) >= 2;
        replenished = await bounded(() => getReplenish({ root, env, run, facts, act: allowed, now: now() }));
      } catch (error) {
        if (error.code === 'PASS_DEADLINE') throw error;
        finding('replenish-unknown', 'product replenishment could not run this pass');
      }
    }
    result = { plan: actions, results, cacheHit, roundsHit, ...(replenished ? { replenish: replenished } : {}),
      notes: lock.expired ? ['Expired conductor lock replaced (maximum age exceeded)'] : [] };
  } catch (error) {
    failure = error;
    failed = true;
    throw error;
  } finally {
    const optional = async (fn, kind, reason) => {
      if (remaining() <= 0 || deadlineReported) { deadline(); return; }
      try { await bounded(fn); } catch (error) {
        if (error.code !== 'PASS_DEADLINE') finding(kind, reason);
      }
    };
    if (scheduled || act) {
      await optional(async () => {
        const input = failed
          ? { plan: null, failed: true, reason: `conductor ${phase} failed`, timestamp: passTime, scheduled }
          : { plan: actions, facts: snapshot, timestamp: passTime, scheduled };
        const recorder = failed && recordShadow === recordPass ? recordFailedShadow : recordShadow;
        const recorded = await recorder(input, { directory: shadowDir(env), signal: controller.signal });
        if (!recorded || recorded.recorded === false) throw new Error('shadow unavailable');
      }, 'shadow-unknown', 'shadow plan was not recorded');
      await optional(async () => {
        const status = await heartbeat({ root, env, run, now, signal: controller.signal,
          failureReason: failed ? 'conductor pass failed' : null });
        if (status?.result !== 'written') throw new Error('heartbeat unavailable');
      }, 'liveness-unknown', 'conductor heartbeat was not published');
    }
    if (!failed && actions && remaining() > 0 && !deadlineReported) {
      let data;
      try { data = snapshotData(snapshot, actions, health, passTime); } catch { /* incomplete observations */ }
      if (!data || data.items?.unknown || data.gates?.unknown || Object.values(data.gates).some((gate) => gate?.unknown)) {
        const gates = data?.gates && !data.gates.unknown ? Object.entries(data.gates).filter(([, gate]) => gate?.unknown).map(([item, gate]) => `${item}: ${gate.reason}`) : [];
        const missing = [...(data?.missing ?? ['the observations could not be combined']), ...gates];
        finding('snapshot-skipped', 'daily snapshot skipped because item or gate observations are incomplete',
          [`not readable (${missing.length}): ${missing.slice(0, 8).join('; ')}${missing.length > 8 ? '; ...' : ''}`]);
      } else {
        await optional(async () => {
          const saved = await snapshotDay(data, { env, now, signal: controller.signal });
          if (!saved || typeof saved.written !== 'boolean' ||
              !saved.written && readDailySnapshot(new Date(now()).toISOString().slice(0, 10), { env, now }).unknown) {
            throw new Error('snapshot unavailable');
          }
        }, 'snapshot-unknown', 'daily snapshot was not recorded');
      }
    } else if (failed || !actions) {
      finding('snapshot-skipped', 'daily snapshot skipped because item or gate observations are incomplete');
    } else deadline();
    let measurement;
    await optional(async () => {
      const measured = await measure(started, { signal: controller.signal });
      if (!measured || !Number.isFinite(measured.durationMs) || measured.durationMs < 0 ||
          !Number.isFinite(measured.peakMemoryBytes) || measured.peakMemoryBytes < 0) throw new Error('invalid measurement');
      if (controller.signal.aborted) return;
      measurement = measured;
      if (measurement.overBudget) finding('resource-budget', 'conductor pass exceeded its resource budget');
    }, 'measurement-unknown', 'conductor resource measurement unavailable');
    measurement ??= { durationMs: Math.max(0, performance.now() - started), seconds: null, peakMemoryBytes: null, overBudget: null };
    const record = { passTime, ...measurement, planHash, health, touches: touchReport ?? {
      unknown: true, reason: 'touch log unavailable', since: passTime, sampleSize: null, perReason: null, perWeek: null },
      ...(failed ? { error: String(failure?.message ?? failure) } : {}) };
    try {
      try { writeJson(path.join(local, 'conductor.json'), record); } catch {
        finding('measurement-unknown', 'conductor pass record unavailable');
      }
      if (result) {
        Object.assign(result, record);
        const original = actions.find((entry) => entry.kind === 'note' && entry.command?.type === 'write-daily-summary')
          ?? dailySummary(actions, snapshot);
        const summary = original && health.length ? { ...original, kind: 'note', command: { ...original.command,
          content: { ...original.command.content, health: [...original.command.content.health, ...health] } } }
          : original ?? (health.length ? dailySummary([], { generatedAt: snapshot.generatedAt, health }) : null);
        if (health.length && summary) result.recorderSummary = { ...summary, kind: 'note' };
        if (acting && summary) writeDailySummary(summary, { directory: path.join(local, 'board'), act: true, env });
      }
    } finally {
      lock.release();
    }
  }
  return result;
}

// Run the actual dry-run pipeline with disposable bookkeeping, while reading
// requests, ledger, sessions and other inputs from the real state directory.
export async function conductForBoard({ root = process.cwd(), env = process.env, stateDir,
  run = runCommand, getFacts, getRounds = readRounds, now = Date.now, deadlineMs = 45000,
  observerMs = 25000, hubMs = 9000, onFacts, boardReaders = {}, hubs } = {}) {
  if (!path.isAbsolute(stateDir ?? '')) throw new Error('temporary state directory required');
  const local = localDir(env);
  const tempEnv = { ...env, LOCALAPPDATA: stateDir, UNRAVIS_FACTORY_DIR: path.join(stateDir, 'factory') };
  const requests = readRequests(path.join(local, 'requests'));
  const closed = readClosed(closedFile(env));
  let observedSnapshot;
  const result = await conduct({ root, env: tempEnv, run, now, deadlineMs, initialClosed: closed,
    getFacts: async () => {
      const runner = createRunner({ timeoutMs: 10000 });
      const facts = getFacts ? await getFacts() : await observe({ budgetMs: Math.min(deadlineMs, observerMs), hubs, closed, runner: {
        git: (args) => runner.git(args, { cwd: root, windowsHide: true, env: { ...process.env, GIT_OPTIONAL_LOCKS: '0' } }),
        gh: (args) => runner.gh(args, { cwd: root, windowsHide: true }),
        fetch: runner.fetch,
      }, readers: { ...boardReaders, sessions: boardReaders.sessions ?? (() => readSessions({ stateDir: local })),
        hub: (hub) => guard(() => (boardReaders.hub ?? readHubJobs)(hub, { timeoutMs: hubMs }), { timeoutMs: hubMs }),
        usage: () => guard(() => (boardReaders.usage ?? readUsage)({ timeoutMs: hubMs }), { timeoutMs: hubMs }) } });
      const prepush = prepushLogs(facts?.prepush ?? readPrepush(root, run), env);
      let attestationReader;
      try {
        // Give the existing verifier a private key copy and a read-only view
        // of the real results. Its signed cache can then only touch temp.
        const keyFile = path.join(local, 'dispatch.key');
        const info = fs.lstatSync(keyFile);
        if (!info.isFile() || info.size !== 32 || !Array.isArray(requests)) throw new Error('no verification key');
        const temporaryLocal = localDir(tempEnv);
        fs.mkdirSync(temporaryLocal, { recursive: true, mode: 0o700 });
        fs.copyFileSync(keyFile, path.join(temporaryLocal, 'dispatch.key'), fs.constants.COPYFILE_EXCL);
        fs.symlinkSync(path.join(local, 'results'), path.join(temporaryLocal, 'results'), 'junction');
        const urls = new Map();
        for (const request of requests.filter((entry) => entry?.consumed)) {
          try {
            urls.set(pathToFileURL(attestResultPath(request.id, env)).href,
              pathToFileURL(attestResultPath(request.id, tempEnv)).href);
          } catch { /* Invalid request cannot be verified. */ }
        }
        const github = facts?.github?.value ?? facts?.github;
        const heads = Object.fromEntries(Object.entries(github?.heads ?? {}).map(([head, value]) => [head, {
          ...value, statuses: Array.isArray(value?.statuses) ? value.statuses.map((status) => ({
            ...status, target_url: urls.get(status.target_url) ?? status.target_url,
          })) : value?.statuses,
        }]));
        const adjusted = { ...github, heads };
        const verificationFacts = { ...facts, github: facts?.github?.value ? { ...facts.github, value: adjusted } : adjusted };
        const verified = verifiedAttestations(requests, verificationFacts, tempEnv, root, run);
        const originalUrls = new Map([...urls].map(([original, temporary]) => [temporary, original]));
        attestationReader = (input) => {
          const value = verified.reader(input);
          if (!value || !originalUrls.has(value.evidence)) return undefined;
          // A paused real conductor must not carry an old attestation.
          if (value.carryForward && isPaused(env)) return undefined;
          return { ...value, evidence: originalUrls.get(value.evidence) };
        };
      } catch { /* Unavailable proof remains unknown. */ }
      const items = { ...facts?.items };
      for (const observed of Array.isArray(facts?.git?.snapshots) ? facts.git.snapshots : []) {
        for (const entry of Object.values(observed?.items ?? {})) {
          const item = entry?.value?.item;
          if (typeof item !== 'string' || !attestationReader) continue;
          items[item] = { ...items[item], attestationReader: items[item]?.attestationReader ?? attestationReader };
        }
      }
      const enriched = { ...facts, closed, items, prepush };
      onFacts?.(enriched);
      return enriched;
    },
    getLedger: () => ledger(root, path.join(env.UNRAVIS_FACTORY_DIR || local, 'ledger-auto.jsonl')),
    getRequests: () => requests,
    getRounds,
    getStarter: (options) => starter({ ...options, env }),
    getFailureHistory: () => failureHistory(env),
    touches: (options) => readTouches({ ...options, env }),
    snapshotDay: () => ({ written: true }),
    makePlan: (facts, ...args) => {
      observedSnapshot = facts;
      return plan(facts, ...args);
    },
  });
  return { conductor: result, facts: observedSnapshot, rounds: observedSnapshot?.rounds };
}

export async function main(args, options = {}) {
  const { values } = parseArgs(args, { plan: 'flag', 'dry-run': 'flag', act: 'flag', scheduled: 'flag', json: 'flag',
    telemetry: 'flag', out: 'value', help: 'flag' }, [0]);
  if (values.help) return { help: usage };
  if (values.act && (values['dry-run'] || values.scheduled || values.plan) || values['dry-run'] && values.scheduled || values.plan && values.scheduled) {
    throw new Error('Conflicting conductor modes');
  }
  if (values.out !== undefined && !values.out.trim()) throw new Error('Missing output file');
  const root = findRoot(values.root, options.env?.FACTORY_ROOT);
  const result = await conduct({ ...options, root, act: values.act === true, scheduled: values.scheduled === true, out: values.out });
  return { ...result, json: values.json === true, telemetry: values.telemetry === true, explicitAct: values.act === true };
}

export async function cli(args, options = {}) {
  try {
    const { plan: actions, results, notes, json, telemetry, explicitAct, help, health, touches, recorderSummary,
      durationMs, seconds, peakMemoryBytes, overBudget } = await main(args, options);
    if (help) {
      process.stdout.write(`${help}\n`);
      return 0;
    }
    const instrumentation = { health, touches, measurement: { durationMs, seconds, peakMemoryBytes, overBudget } };
    if (json) process.stdout.write(`${JSON.stringify({ plan: actions, results, notes,
      ...(recorderSummary ? { recorderSummary, health } : {}), ...(telemetry ? instrumentation : {}) }, null, 2)}\n`);
    else {
      const lines = [...notes, ...(actions.length ? actions.map((entry) => `${entry.kind} | ${entry.item ?? '-'} | ${entry.why}`) : ['No actions']),
        ...results.map((entry) => `result | ${entry.action?.id ?? '-'} | ${entry.result === 'written' ? 'executed' : entry.result}${entry.reason ? ` | ${entry.reason}` : ''}`),
        ...(recorderSummary ? health.map((entry) => `health | ${entry.kind} | ${entry.reason}`) : []),
        ...(telemetry ? [`telemetry | ${JSON.stringify(instrumentation)}`] : [])];
      process.stdout.write(`${lines.join('\n')}\n`);
    }
    return explicitAct && actions.some((entry) => entry.kind === 'auto') && results.length > 0 &&
      results.every((entry) => entry.result === 'refused' || entry.result === 'paused') ? 1 : 0;
  } catch (error) {
    process.stderr.write(`conduct: ${error.message}\n`);
    return error.code === 'CONDUCTOR_RUNNING' ? 3 : 2;
  }
}

// A separate process can enforce the scheduler limit even if synchronous I/O
// blocks the event loop. It exits when its original parent exits.
export function startDeadlineWatchdog(delay = schedulerLimitMs) {
  const program = `
    const parent = Number(process.argv[1]), delay = Number(process.argv[2]);
    const timer = setTimeout(() => {
      if (process.ppid === parent) { try { process.kill(parent, 'SIGKILL'); } catch {} }
      process.exit(0);
    }, delay);
    setInterval(() => { if (process.ppid !== parent) { clearTimeout(timer); process.exit(0); } }, 1000);
  `;
  const child = spawn(process.execPath, ['-e', program, String(process.pid), String(delay)],
    { stdio: 'ignore', windowsHide: true });
  child.on('error', () => {});
  child.unref();
  return child;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  // A non-cooperative async dependency must not keep the scheduled process alive.
  let expired = false;
  const watchdog = startDeadlineWatchdog();
  process.on('exit', () => { try { watchdog.kill(); } catch { /* already exited */ } });
  cli(process.argv.slice(2), { onDeadline: () => { expired = true; } }).then((code) => {
    process.exitCode = code;
    if (expired) process.stdout.write('', () => process.stderr.write('', () => process.exit(code)));
  });
}
