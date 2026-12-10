import { createHash, randomUUID } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { shadowDir } from '../conduct/shadow.mjs';
import { runCommand } from '../lib/control.mjs';
import { evaluateGuard } from './guard.mjs';

const paths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch',
  'tools/factory/attest', 'tools/factory/merge'];
const evidenceDir = 'docs/factory/vision/evidence';
const logName = 'merge-plans.jsonl';
const zeroHash = '0'.repeat(64);
const digest = (text) => createHash('sha256').update(text).digest('hex');
const sha = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const time = (value) => typeof value === 'string' && Number.isFinite(Date.parse(value)) &&
  new Date(value).toISOString() === value;
const prNumber = (value) => Number.isSafeInteger(value) && value > 0;
const text = (value) => typeof value === 'string' && Boolean(value.trim());
const missing = (value) => value == null || typeof value === 'string' && !value.trim();
const object = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);
const pair = (row) => JSON.stringify([row.pr, row.head]);

function validPlan(row) {
  return object(row) && row.version === 1 && prNumber(row.pr) && sha(row.head) &&
    sha(row.guardTree) &&
    time(row.timestamp) && ['merge', 'hold'].includes(row.plan) &&
    Array.isArray(row.reasons) && row.reasons.every(text) &&
    (row.plan === 'hold' ? row.reasons.length > 0 : row.reasons.length === 0) &&
    Number.isSafeInteger(row.seq) && row.seq > 0 && /^[a-f0-9]{64}$/u.test(row.prev);
}

function liveLockOwner(lock) {
  let owner;
  try { owner = JSON.parse(fs.readFileSync(lock, 'utf8')); } catch { return false; }
  if (!Number.isSafeInteger(owner?.pid) || owner.pid <= 0) return false;
  try {
    process.kill(owner.pid, 0);
    return true;
  } catch (error) {
    return error.code !== 'ESRCH';
  }
}

function withPlanLock(directory, action) {
  fs.mkdirSync(directory, { recursive: true });
  const lock = path.join(directory, `${logName}.lock`);
  const reaper = `${lock}.reap`;
  const deadline = Date.now() + 35000;
  let fd;
  while (fd === undefined) {
    try {
      fd = fs.openSync(lock, 'wx', 0o600);
    } catch (error) {
      if (error.code !== 'EEXIST') throw error;
      // Serialize stale-lock removal so a second reaper cannot delete a new lock.
      let reaperFd;
      try {
        reaperFd = fs.openSync(reaper, 'wx', 0o600);
        try {
          if (Date.now() - fs.statSync(lock).mtimeMs > 30000 && !liveLockOwner(lock)) fs.unlinkSync(lock);
        } catch (race) {
          if (race.code !== 'ENOENT') throw race;
        }
      } catch (race) {
        if (race.code !== 'EEXIST') throw race;
      } finally {
        if (reaperFd !== undefined) {
          fs.closeSync(reaperFd);
          fs.unlinkSync(reaper);
        }
      }
      if (Date.now() >= deadline) throw new Error('merge shadow lock timed out');
      Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 10);
    }
  }
  try {
    fs.writeFileSync(fd, JSON.stringify({ pid: process.pid }));
    return action();
  } finally {
    fs.closeSync(fd);
    fs.unlinkSync(lock);
  }
}

// Validate the whole chain before repairing a missing or behind checkpoint.
// A checkpoint ahead of the log, or not matching its prefix, signals tampering.
function readPlansLocked(directory) {
  const file = path.join(directory, logName);
  const checkpoint = path.join(directory, `${logName}.tail`);
  let bytes;
  try { bytes = fs.readFileSync(file, 'utf8'); } catch (error) {
    if (error.code === 'ENOENT' && !fs.existsSync(checkpoint)) return { records: [], hash: zeroHash };
    throw error;
  }
  if (!bytes || !bytes.endsWith('\n') || Buffer.byteLength(bytes) > 16 * 1024 * 1024) {
    throw new Error('invalid merge shadow log');
  }
  let tail;
  try { tail = JSON.parse(fs.readFileSync(checkpoint, 'utf8')); } catch (error) {
    if (error.code !== 'ENOENT') throw new Error('invalid merge shadow checkpoint');
  }
  const lines = bytes.slice(0, -1).split('\n');
  const records = [];
  let prev = zeroHash;
  const hashes = [zeroHash];
  for (const [index, line] of lines.entries()) {
    let row;
    try { row = JSON.parse(line); } catch { throw new Error('invalid merge shadow record'); }
    if (!validPlan(row) || row.seq !== index + 1 || row.prev !== prev ||
        index > 0 && row.timestamp < records[index - 1].timestamp) throw new Error('invalid merge shadow chain');
    records.push(row);
    prev = digest(`${line}\n`);
    hashes.push(prev);
  }
  if (tail !== undefined && (!Number.isSafeInteger(tail?.seq) || tail.seq < 0 || tail.seq > records.length ||
      tail.hash !== hashes[tail.seq])) throw new Error('invalid merge shadow checkpoint');
  if (tail === undefined || tail.seq !== records.length) {
    writeAtomic(checkpoint, JSON.stringify({ seq: records.length, hash: prev }));
  }
  return { records, hash: prev };
}

export function readPlans({ directory = shadowDir() } = {}) {
  return withPlanLock(directory, () => readPlansLocked(directory).records);
}

// An absent, incomplete or unresolved log cannot establish that a merge was
// human. The executor writes an intent before issuing the merge request.
export function readFactoryMerges({ directory = path.join(process.env.LOCALAPPDATA ||
  path.join(os.homedir(), 'AppData', 'Local'), 'Unravis', 'factory', 'conductor') } = {}) {
  const present = (file) => {
    try { fs.lstatSync(file); return true; } catch (error) {
      if (error.code === 'ENOENT') return false;
      throw error;
    }
  };
  const busy = () => present(path.join(directory, 'merges.lock')) ||
    present(path.join(directory, 'merges-unlogged.jsonl'));
  try {
    if (!path.isAbsolute(directory)) throw new Error('invalid merge log directory');
    if (busy()) throw new Error('unresolved merge activity');
    const file = path.join(directory, 'merges.jsonl');
    const stat = fs.statSync(file);
    if (!stat.isFile() || stat.size > 16 * 1024 * 1024) throw new Error('invalid merge log');
    const contents = fs.readFileSync(file, 'utf8');
    if (contents && !contents.endsWith('\n')) throw new Error('incomplete merge log');
    const pending = new Map(), seen = new Set(), merges = [];
    for (const line of contents ? contents.slice(0, -1).split('\n') : []) {
      const row = JSON.parse(line);
      if (!object(row) || !text(row.invocation) || !['intent', 'outcome'].includes(row.event)) {
        throw new Error('invalid merge log record');
      }
      if (row.event === 'intent') {
        if (seen.has(row.invocation)) throw new Error('duplicate merge intent');
        seen.add(row.invocation);
        pending.set(row.invocation, row);
      } else {
        const intent = pending.get(row.invocation);
        if (!intent || row.pr !== intent.pr || row.head !== intent.head ||
            !['merged', 'merged-unlogged', 'refused', 'dry-run', 'unknown'].includes(row.result)) {
          throw new Error('invalid merge outcome');
        }
        pending.delete(row.invocation);
        if (row.result === 'unknown') throw new Error('unknown merge outcome');
        if (row.result === 'merged' || row.result === 'merged-unlogged') {
          if (!prNumber(row.pr) || !sha(row.head)) throw new Error('invalid factory merge');
          merges.push({ pr: row.pr, head: row.head });
        }
      }
    }
    if (pending.size || busy()) throw new Error('unresolved merge activity');
    return merges;
  } catch { throw new Error('merge log unreadable or activity unknown'); }
}

// input and policy have exactly the trust requirements of evaluateGuard.
// Only the guard's actual decision is recorded, never a caller-supplied verdict.
export function recordPlan({ pr, input, policy, timestamp }, {
  directory = shadowDir(), root = process.cwd(), run = runCommand, now = Date.now,
} = {}) {
  if (!prNumber(pr) || input?.pr?.number !== pr || !sha(input?.pr?.head)) {
    throw new Error('invalid merge shadow pass');
  }
  // Do not manufacture missing guard facts. Invalid but present facts are left
  // to the guard, so its hold and reasons remain part of the shadow record.
  if (missing(input.level) ||
      ['baseSha', 'changedFiles', 'headBranch', 'headRepo', 'baseRepo', 'draft', 'mergeable']
        .some((field) => missing(input.pr[field])) ||
      Array.isArray(input.statuses?.entries) &&
        input.statuses.entries.some((status) => object(status) && missing(status.baseSha))) {
    throw new Error('missing merge guard inputs');
  }
  if (input.pr.state !== 'open' || input.pr.mergedAt != null || input.pr.closedAt != null) {
    throw new Error('pull request already decided');
  }
  return withPlanLock(directory, () => {
    const { records, hash: prev } = readPlansLocked(directory);
    const tree = guardTree(run, root);
    if (!tree) throw new Error('merge guard tree is dirty or unreadable');
    const decision = evaluateGuard(input, policy);
    if (guardTree(run, root) !== tree) throw new Error('merge guard tree changed during evaluation');
    // Record when the decision has actually finished, not when evaluation began.
    const recordedAt = new Date(now()).toISOString();
    if (timestamp !== undefined && timestamp !== recordedAt) throw new Error('merge shadow timestamp does not match recording clock');
    if (records.length && recordedAt < records.at(-1).timestamp) throw new Error('non-increasing merge shadow timestamp');
    const record = { version: 1, timestamp: recordedAt, pr, head: input.pr.head, guardTree: tree, plan: decision.decision,
      reasons: decision.reasons, seq: records.length + 1, prev };
    const line = `${JSON.stringify(record)}\n`;
    fs.appendFileSync(path.join(directory, logName), line, { mode: 0o600 });
    writeAtomic(path.join(directory, `${logName}.tail`), JSON.stringify({ seq: record.seq, hash: digest(line) }));
    return record;
  });
}

// Outcomes are independent observations {pr, head, at, result, actor, evidence}.
// For merged/closed outcomes, at is GitHub's merge/close timestamp, not observation time.
// "held" means the owner explicitly agreed, not merely that the PR stayed open.
// Coverage through asOf is required to establish that a later revert is absent.
export function comparePlans({ plans, outcomes, factoryMerges = [], asOf, completeThrough = null } = {}) {
  if (!Array.isArray(plans) || !Array.isArray(outcomes) || !Array.isArray(factoryMerges) ||
      factoryMerges.some((row) => !object(row) || !prNumber(row.pr) || !sha(row.head)) || !time(asOf) ||
      completeThrough !== null && (!time(completeThrough) || completeThrough > asOf) ||
      plans.some((row, index) => !validPlan(row) || row.timestamp > asOf ||
        index > 0 && row.timestamp < plans[index - 1].timestamp)) throw new Error('invalid merge shadow report');
  for (const event of outcomes) {
    if (!object(event) || !prNumber(event.pr) || !sha(event.head) || !time(event.at) ||
        !['merged', 'reverted', 'held', 'excluded', 'closed'].includes(event.result) ||
        !['owner', 'ci', 'unknown'].includes(event.actor) || !text(event.evidence)) {
      throw new Error('invalid merge shadow outcome');
    }
  }
  const complete = completeThrough === asOf;
  const factoryPairs = new Set(factoryMerges.map(pair));
  const byPair = new Map();
  for (const event of outcomes) {
    if (event.at > asOf) continue;
    const key = pair(event);
    if (!byPair.has(key)) byPair.set(key, []);
    byPair.get(key).push(event);
  }
  for (const events of byPair.values()) events.sort((a, b) => a.at.localeCompare(b.at));
  const comparisons = plans.map((plan) => {
    const events = (byPair.get(pair(plan)) ?? []).filter((event) => event.at > plan.timestamp);
    const merged = events.find((event) => event.result === 'merged');
    const reverted = merged && events.find((event) => event.result === 'reverted' && event.at >= merged.at);
    const held = events.find((event) => event.result === 'held' && event.actor === 'owner');
    const excluded = events.find((event) => event.result === 'excluded' && event.actor !== 'unknown');
    const closed = events.find((event) => event.result === 'closed' && event.actor !== 'unknown');
    let result = 'pending';
    const factoryDecision = events.length > 0 && factoryPairs.has(pair(plan));
    if (factoryDecision) result = 'wrong';
    else if (plan.plan === 'merge') {
      if (reverted || closed || !merged && (held || excluded)) result = 'wrong';
      else if (complete && merged?.actor === 'owner' && !events.some((event) => event.actor === 'unknown')) result = 'correct';
    } else if (merged && merged.actor !== 'unknown') result = 'wrong';
    else if (complete && (held || excluded || closed) && !merged && !events.some((event) => event.actor === 'unknown')) result = 'correct';
    return { ...plan, result, matched: result === 'correct',
      ...(factoryDecision ? { reason: 'factory merge is not a human decision' } : {}),
      outcomes: events.map(({ pr, head, at, result, actor, evidence }) =>
      ({ pr, head, at, result, actor, evidence })) };
  });
  const correct = new Set();
  const streakPrs = new Set();
  for (const row of comparisons) {
    if (row.result === 'wrong' || row.result === 'pending') streakPrs.clear();
    else if (row.plan === 'merge') {
      correct.add(pair(row));
      streakPrs.add(row.pr);
    }
  }
  const distinctPrs = new Set(comparisons.filter((row) => row.plan === 'merge' && row.matched).map((row) => row.pr));
  return { asOf, complete, comparisons, correctPlans: correct.size, streak: streakPrs.size, distinctPrs: distinctPrs.size,
    eligible: complete && streakPrs.size >= 10 &&
      comparisons.every((row) => row.head.length === 40) };
}

function output(run, root, args) {
  try {
    const result = run('git', args, root);
    return result.status === 0 && !result.error && typeof result.stdout === 'string' ? result.stdout : null;
  } catch { return null; }
}

function guardTree(run, root) {
  const file = 'tools/factory/merge';
  if (output(run, root, ['status', '--porcelain', '--untracked-files=all', '--', file]) !== '') return null;
  const hash = output(run, root, ['rev-parse', `HEAD:${file}`])?.trim();
  return sha(hash) ? hash : null;
}

function writeAtomic(file, content) {
  const temporary = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(temporary, content, { mode: 0o600, flag: 'wx' });
    fs.renameSync(temporary, file);
  } finally {
    if (fs.existsSync(temporary)) fs.unlinkSync(temporary);
  }
}

// The verifier callbacks must independently check the observation against the
// trusted source and establish complete coverage through the recording clock,
// including reverts after asOf. Merely resolving a reference is not enough.
// Missing checks fail closed.
// The referenced review is already on origin/develop. This does not approve a
// level: the existing verifier also checks L1, L2, the review and the evidence.
// Rewriting the plan artifact even below ten invalidates any older L3 evidence.
export function writeL3Evidence({ outcomes, completeThrough, asOf = completeThrough, reviewPath }, {
  root = process.cwd(), directory = shadowDir(), mergeLogDirectory, run = runCommand, now = Date.now, verifyOutcome, verifyCoverage,
} = {}) {
  root = path.resolve(root);
  const planPath = `${evidenceDir}/merge-shadow-plans.json`;
  const planFile = path.join(root, ...planPath.split('/'));
  // Invalidate a previous working artifact before any read can fail. Committed
  // evidence still changes only when the operator commits the new artifacts.
  if (fs.existsSync(planFile)) writeAtomic(planFile, '[]\n');
  const clock = now();
  if (!Number.isFinite(clock) || !time(asOf) || Date.parse(asOf) > clock ||
      Array.isArray(outcomes) && outcomes.some((event) => time(event?.at) && event.at > asOf)) {
    throw new Error('invalid merge observation time');
  }
  const hashes = {};
  if (output(run, root, ['status', '--porcelain', '--untracked-files=all', '--', ...paths]) !== '') {
    throw new Error('evidence subject has uncommitted changes or cannot be read');
  }
  for (const file of paths) {
    const hash = output(run, root, ['rev-parse', `HEAD:${file}`])?.trim();
    if (!sha(hash)) throw new Error(`cannot read evidence subject: ${file}`);
    hashes[file] = hash;
  }
  const plans = readPlans({ directory }).filter((row) => row.guardTree === hashes['tools/factory/merge']);
  const factoryMerges = readFactoryMerges({ directory: mergeLogDirectory });
  const report = comparePlans({ plans, outcomes, factoryMerges, asOf, completeThrough });
  if (!report.complete) throw new Error('merge outcome coverage is incomplete');
  if (typeof verifyOutcome !== 'function' || typeof verifyCoverage !== 'function' ||
      verifyCoverage({ plans, outcomes, asOf, completeThrough, recordedAt: new Date(clock).toISOString() }) !== true ||
      outcomes.some((event) => verifyOutcome(event) !== true)) throw new Error('unverified merge reality');
  if (typeof reviewPath !== 'string' || !new RegExp(`^${evidenceDir}/[a-zA-Z0-9._-]+\\.json$`, 'u').test(reviewPath)) {
    throw new Error('invalid Opus review path');
  }
  const reviewText = output(run, root, ['show', `origin/develop:${reviewPath}`]);
  let review;
  try { review = JSON.parse(reviewText); } catch { /* invalid review */ }
  if (review?.reviewer !== 'opus' || review?.status !== 'approved' || !object(review.treeHash) ||
      Object.keys(review.treeHash).length !== paths.length ||
      paths.some((file) => review.treeHash[file] !== hashes[file])) throw new Error('Opus review missing or invalid');
  const planText = `${JSON.stringify(report.comparisons.map(({ pr, head, guardTree, plan, matched, timestamp, reasons, result, reason, outcomes }) =>
    ({ pr, head, guardTree, plan, matched, timestamp, reasons, result, ...(reason ? { reason } : {}), outcomes })))}\n`;
  const evidence = { subject: { paths, treeHash: hashes }, mergePlans: { path: planPath, sha256: digest(planText) },
    opusReview: { path: reviewPath, sha256: digest(reviewText) } };
  const target = path.join(root, ...evidenceDir.split('/'));
  fs.mkdirSync(target, { recursive: true });
  writeAtomic(planFile, planText);
  writeAtomic(path.join(target, 'autonomy-l3.json'), `${JSON.stringify(evidence, null, 2)}\n`);
  return { report, evidence };
}
