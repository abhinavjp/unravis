import { createHash, randomUUID } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { autonomyLevel, effectiveLevel, isPaused, runCommand } from '../lib/control.mjs';
import { findRoot, localPath, withLock } from '../lib/cli-util.mjs';
import { createStore } from '../dispatch/store.mjs';
import { validateRound } from '../../decisions/lib/round.mjs';
import { requireAnswers } from '../../decisions/lib/answers.mjs';

const autonomyFile = 'tools/factory/autonomy.json';
const evidenceDir = 'docs/factory/vision/evidence';
const shadowLog = `${evidenceDir}/shadow-log.jsonl`;
const requiredPaths = [
  [],
  ['tools/factory/lib', 'tools/factory/conduct'],
  ['tools/factory/dispatch', 'tools/factory/attest'],
  ['tools/factory/merge'],
];
const sha256 = (text) => createHash('sha256').update(text).digest('hex');
const validLevel = (level) => Number.isInteger(level) && level >= 0 && level <= 3;
const validPath = (value) => typeof value === 'string' && /^[a-zA-Z0-9._/-]+$/u.test(value) &&
  !value.startsWith('/') && value.split('/').every((part) => part && part !== '.' && part !== '..');
const validHash = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);

function output(run, root, args) {
  try {
    const result = run('git', args, root);
    return result.status === 0 && !result.error && typeof result.stdout === 'string' ? result.stdout : null;
  } catch {
    return null;
  }
}

function committed(run, root, file) {
  return validPath(file) ? output(run, root, ['show', `origin/develop:${file}`]) : null;
}

function json(text) {
  try { return JSON.parse(text); } catch { return null; }
}

function subjectProblem(subject, level, root, run) {
  const paths = subject?.paths;
  const hashes = subject?.treeHash;
  const required = requiredPaths.slice(1, level + 1).flat();
  if (!Array.isArray(paths) || !paths.length || !paths.every(validPath) ||
      new Set(paths).size !== paths.length || !hashes || typeof hashes !== 'object' || Array.isArray(hashes) ||
      required.some((file) => !paths.includes(file)) ||
      Object.keys(hashes).length !== paths.length || paths.some((file) => !validHash(hashes[file]))) {
    return 'invalid evidence subject';
  }
  if (output(run, root, ['status', '--porcelain', '--untracked-files=all', '--', ...paths]) !== '') {
    return 'evidence subject has uncommitted changes or cannot be read';
  }
  for (const file of paths) {
    const hash = output(run, root, ['rev-parse', `HEAD:${file}`])?.trim();
    if (hash !== hashes[file]) return `evidence stale: ${file}`;
  }
  return null;
}

export function approved(roundId, root, run) {
  if (typeof roundId !== 'string' || !/^R[1-9]\d*$/u.test(roundId)) return false;
  const prefix = `.forge/factory-complete/decisions/${roundId}`;
  const round = json(committed(run, root, `${prefix}.round.json`));
  const answers = json(committed(run, root, `${prefix}.answers.json`));
  try {
    if (!round || validateRound(round).problems.length || round.item !== 'factory-complete' || round.roundId !== roundId) return false;
    requireAnswers(answers, round, 'factory-complete');
    return answers.answers.some((answer) => {
      const question = round.questions.find((entry) => entry.id === answer.questionId);
      if (answer.status !== 'answered' || question?.kind !== 'single' ||
          !question.ids?.includes('FAC-L1') || answer.selected.length !== 1) return false;
      return question.choices.find((choice) => choice.id === answer.selected[0])?.out === 'APPROVED';
    });
  } catch {
    return false;
  }
}

function replayProblem(evidence, root, run) {
  const text = committed(run, root, `${evidenceDir}/replay-report.json`);
  if (text === null || !/^[a-f0-9]{64}$/u.test(evidence.replaySha256 ?? '') || sha256(text) !== evidence.replaySha256) {
    return 'replay report missing or tampered';
  }
  const report = json(text);
  const keys = ['matched', 'mismatched', 'unverifiable'];
  const count = (value) => Number.isSafeInteger(value) && value >= 0;
  if (!report || !Number.isSafeInteger(report.requested) || report.requested < 60 || report.reviewed !== report.requested ||
      !keys.every((key) => count(report[key])) || !count(report.synthetic) || report.synthetic > report.matched ||
      report.matched + report.mismatched + report.unverifiable !== report.reviewed ||
      !Array.isArray(report.results) || report.results.length !== report.reviewed ||
      !keys.every((key) => report.results.filter((entry) => entry?.result === key).length === report[key]) ||
      new Set(report.results.map((entry) => entry?.merge)).size !== report.results.length ||
      !report.results.every((entry) => validHash(entry?.merge))) {
    return 'replay report invalid';
  }
  // The replayed merges must be real history of develop: the replay base is an ancestor of origin/develop.
  if (!validHash(report.base)) return 'replay report invalid';
  let ancestor;
  try { ancestor = run('git', ['merge-base', '--is-ancestor', report.base, 'origin/develop'], root); } catch { ancestor = null; }
  if (!ancestor || ancestor.error || ancestor.status !== 0) return 'replay base is not part of develop';
  if (report.mismatched !== 0) return 'replay contains false advances';
  // Unknown is never a pass: at least nine merges in ten must be positively matched.
  if (report.matched * 10 < report.reviewed * 9) return 'replay has too few matched merges';
  return null;
}

function shadowProblem(evidence, root, run, now) {
  const text = committed(run, root, shadowLog);
  if (text === null || !/^[a-f0-9]{64}$/u.test(evidence.shadowLogSha256 ?? '') ||
      sha256(text) !== evidence.shadowLogSha256) return 'shadow log missing or tampered';
  if (committed(run, root, `${evidenceDir}/shadow-week-report.md`) === null) return 'shadow report missing';
  const lines = text.split('\n');
  if (lines.at(-1) === '') lines.pop();
  const rows = lines.map(json);
  if (!rows.length || rows.some((row) => !row || typeof row.timestamp !== 'string' ||
      !Number.isFinite(Date.parse(row.timestamp)) || new Date(row.timestamp).toISOString() !== row.timestamp ||
      !Number.isSafeInteger(row.falseAdvances) || row.falseAdvances < 0)) return 'invalid shadow log';
  const times = rows.map((row) => Date.parse(row.timestamp));
  if (new Set(times).size !== times.length || times.some((time) => time > now)) return 'invalid shadow timestamps';
  const days = new Set(rows.map((row) => row.timestamp.slice(0, 10)));
  const range = times.reduce((acc, time) => ({ min: Math.min(acc.min, time), max: Math.max(acc.max, time) }),
    { min: Infinity, max: -Infinity });
  // Owner decision (nachi, 10 Dec 2026): the 7-day shadow clock may be replaced by 24 hours plus a replay of the
  // last 60 merged pull requests. The rule is named in the evidence file; an unnamed rule keeps the seven days.
  if (evidence.rule === 'replay-24h') {
    if (rows.length < 100 || range.max - range.min < 86400000) return 'shadow period incomplete';
    if (!Number.isSafeInteger(evidence.advancePlans) || evidence.advancePlans < 0 || typeof evidence.realityRequired !== 'boolean' ||
        (!evidence.realityRequired && evidence.advancePlans !== 0)) return 'advance plan evidence missing or inconsistent';
    if (!Number.isSafeInteger(evidence.incompleteRows) || evidence.incompleteRows < 0 ||
        (evidence.incompleteRows > 0 && (evidence.realityRequired !== false || evidence.advancePlans !== 0))) {
      return 'incomplete rows evidence missing or inconsistent';
    }
    const problem = replayProblem(evidence, root, run);
    if (problem) return problem;
  } else if (rows.length < 100 || days.size < 7 || range.max - range.min < 7 * 86400000) {
    return 'shadow week incomplete';
  }
  if (rows.some((row) => row.falseAdvances !== 0)) return 'shadow log contains false advances';
  if (!approved(evidence.ownerRound, root, run)) return 'owner approval missing or invalid';
  return null;
}

function referenced(ref, root, run) {
  if (!ref || !validPath(ref.path) || !ref.path.startsWith(`${evidenceDir}/`) ||
      !/^[a-f0-9]{64}$/u.test(ref.sha256 ?? '')) return null;
  const text = committed(run, root, ref.path);
  return text !== null && sha256(text) === ref.sha256 ? text : null;
}

function dispatcherProblem(evidence, root, run) {
  const text = referenced(evidence.dispatcherResult, root, run);
  // treeHash is a path-to-tree map; the dispatcher subtree is the tested tree.
  const tree = evidence.subject.treeHash['tools/factory/dispatch'];
  const trees = text?.split(/\r?\n/u).filter((line) => line.startsWith('tree:'));
  if (text === null || !/^# pass [1-9]\d*\s*$/mu.test(text) || !/^# fail 0\s*$/mu.test(text) ||
      /^not ok\b/mu.test(text) || /#\s*(?:SKIP|TODO)\b/iu.test(text) ||
      !/^ok \d+ - /mu.test(text) || evidence.dispatcherResult.treeHash !== tree ||
      trees.length !== 1 || trees[0] !== `tree: ${tree}`) return 'dispatcher test result missing or invalid';
  return null;
}

function sameTrees(actual, expected) {
  return actual && typeof actual === 'object' && !Array.isArray(actual) &&
    Object.keys(actual).length === Object.keys(expected).length &&
    Object.keys(expected).every((key) => Object.hasOwn(actual, key) && actual[key] === expected[key]);
}

function mergeProblem(evidence, root, run) {
  const plans = json(referenced(evidence.mergePlans, root, run));
  const review = json(referenced(evidence.opusReview, root, run));
  if (!Array.isArray(plans) || plans.some((entry) =>
    typeof entry?.head !== 'string' || !/^[a-f0-9]{40}$/u.test(entry.head))) return 'merge plans missing or invalid';
  const prs = new Set();
  for (const entry of plans) {
    if (entry.matched !== true || entry.result !== undefined && entry.result !== 'correct' ||
        !['merge', 'hold'].includes(entry.plan) || !Number.isSafeInteger(entry.pr) || entry.pr <= 0) {
      prs.clear();
    } else if (entry.plan === 'merge') prs.add(entry.pr);
  }
  if (prs.size < 10) return 'fewer than ten correct merge plans';
  if (review?.reviewer !== 'opus' || review?.status !== 'approved' ||
      !sameTrees(review.treeHash, evidence.subject.treeHash)) return 'Opus review missing or invalid';
  return null;
}

// The verifier reads only committed authority data. A lower level must validate
// independently, even when a higher-level evidence file has matching hashes.
export function verify(level, { root = process.cwd(), run = runCommand, now = Date.now() } = {}) {
  if (!validLevel(level)) return { valid: false, level: 0, reason: 'invalid level' };
  let valid = 0;
  for (let current = 1; current <= level; current++) {
    const evidence = json(committed(run, root, `${evidenceDir}/autonomy-l${current}.json`));
    const reason = !evidence ? 'evidence missing or invalid'
      : subjectProblem(evidence.subject, current, root, run) ??
        (current === 1 ? shadowProblem(evidence, root, run, now)
          : current === 2 ? dispatcherProblem(evidence, root, run) : mergeProblem(evidence, root, run));
    if (reason) return { valid: false, level: valid, reason: `L${current}: ${reason}` };
    valid = current;
  }
  return { valid: true, level: valid, reason: null };
}

export function show({ root = process.cwd(), run = runCommand, env = process.env, now = Date.now() } = {}) {
  const requested = autonomyLevel({ root, run });
  const checked = verify(requested, { root, run, now });
  const paused = isPaused(env);
  return { requested, level: paused ? 0 : Math.min(checked.level, effectiveLevel({ root, run })),
    paused, reason: paused ? 'paused' : checked.reason };
}

// Dispatcher requests are L2 jobs, regardless of their kind. Claiming each
// idle request prevents a dispatcher from starting it while it is cancelled.
export async function request(level, { root = process.cwd(), run = runCommand, env = process.env,
  store = createStore({ env }), now = Date.now() } = {}) {
  if (!validLevel(level)) return { result: 'refused', reason: 'invalid level' };
  const file = localPath(root, ...autonomyFile.split('/'));
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const update = (lowerOnly = false) => {
    const current = autonomyLevel({ root, run });
    let previous = {};
    try {
      const parsed = JSON.parse(fs.readFileSync(file, 'utf8'));
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) previous = parsed;
    } catch {
      // A missing or malformed local file must not prevent lowering.
    }
    if (lowerOnly && level > current && (!validLevel(previous.level) || previous.level <= level)) {
      return { result: 'refused', reason: 'level changed while lock was held' };
    }
    if (level > current && !lowerOnly) {
      if (isPaused(env)) return { result: 'refused', reason: 'paused' };
      const checked = verify(level, { root, run, now });
      if (!checked.valid) return { result: 'refused', reason: checked.reason };
    }
    if (level === current && (!validLevel(previous.level) || previous.level <= level)) return { result: 'unchanged', level };
    if (!lowerOnly && level > current && isPaused(env)) return { result: 'refused', reason: 'paused' };
    if (!lowerOnly && level > current && autonomyLevel({ root, run }) < current) {
      return { result: 'refused', reason: 'level lowered during verification' };
    }
    const tmp = `${file}.${randomUUID()}.tmp`;
    try {
      fs.writeFileSync(tmp, `${JSON.stringify({ ...previous, level }, null, 2)}\n`, { flag: 'wx', mode: 0o600 });
      fs.renameSync(tmp, file);
    } finally {
      fs.rmSync(tmp, { force: true });
    }
    // An increase is only a request; control trusts the committed ceiling.
    return { result: !lowerOnly && level > current ? 'raised' : 'lowered', level };
  };
  let result;
  try {
    result = withLock(file, () => update());
  } catch (error) {
    if (error.message !== `File is locked: ${file}`) throw error;
    let previous;
    try { previous = JSON.parse(fs.readFileSync(file, 'utf8')); } catch { /* no local ceiling */ }
    if (level >= autonomyLevel({ root, run }) && (!validLevel(previous?.level) || previous.level <= level)) throw error;
    const lock = `${file}.lock`;
    let broken = false;
    try {
      const stat = fs.lstatSync(lock);
      if (stat.isDirectory() && now - stat.mtimeMs > 300000) {
        fs.rmdirSync(lock);
        broken = true;
      }
    } catch {
      // Never remove another owner's data; lowering can bypass the lock.
    }
    if (broken) {
      try {
        result = withLock(file, () => update(true));
      } catch (retryError) {
        if (retryError.message !== `File is locked: ${file}`) throw retryError;
        result = update(true);
      }
    } else {
      result = update(true);
    }
    result.lock = broken ? 'stale-broken' : 'bypassed';
  }
  if (result.result === 'refused' || result.result === 'raised') return result;
  if (level >= 2) return { ...result, cancellation: 'complete' };
  let requests;
  try {
    requests = await store.listRequests();
  } catch {
    return { ...result, cancellation: 'unavailable' };
  }
  let complete = true;
  for (const queued of requests.filter((entry) => ['Queued', 'Waiting for usage'].includes(entry.status))) {
    let claimed;
    try {
      if (queued.status === 'Waiting for usage') {
        const ready = await store.setStatus(queued.id, 'Queued');
        if (ready?.status !== 'Queued') {
          complete = false;
          continue;
        }
      }
      claimed = await store.claim(queued.id, 60000);
      // A concurrent dispatcher may have claimed and then abandoned this job.
      // Never cancel a reclaimed job that was already in progress.
      if (!claimed || claimed.reclaims !== queued.reclaims || claimed.clientRef !== queued.clientRef ||
          claimed.jobId !== queued.jobId || claimed.consumed !== queued.consumed) {
        complete = false;
        continue;
      }
      const cancelled = await store.setStatus(queued.id, 'Failed', {
        token: claimed.lease.token, result: { reason: 'cancelled-by-level' },
      });
      if (cancelled?.status !== 'Failed' || cancelled.result?.reason !== 'cancelled-by-level') {
        throw new Error('cancellation not recorded');
      }
    } catch {
      complete = false;
      if (claimed?.lease?.token) {
        try {
          await store.setStatus(queued.id, 'Failed', {
            token: claimed.lease.token, result: { reason: 'cancelled-by-level' },
          });
        } catch {
          // The store is unavailable; report partial rather than hiding the failure.
        }
      }
    }
  }
  return { ...result, cancellation: complete ? 'complete' : 'partial' };
}

class UsageError extends Error {}

export async function main(args, options = {}) {
  const [command, ...rest] = args;
  let level, root = options.root;
  for (let i = 0; i < rest.length; i++) {
    if (rest[i] === '--level' && level === undefined && /^[0-3]$/u.test(rest[i + 1] ?? '')) {
      level = Number(rest[++i]);
    } else if (rest[i] === '--root' && root === undefined && rest[i + 1] && !rest[i + 1].startsWith('--')) {
      root = rest[++i];
    } else throw new UsageError('Usage: autonomy.mjs show|verify|request [--level 0..3] [--root PATH]');
  }
  if (!(command === 'show' && level === undefined ||
      ['verify', 'request'].includes(command) && validLevel(level))) {
    throw new UsageError('Usage: autonomy.mjs show|verify|request [--level 0..3] [--root PATH]');
  }
  const opts = { ...options, root: findRoot(root) };
  if (command === 'show') return show(opts);
  if (command === 'verify') return verify(level, opts);
  return request(level, opts);
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((result) => {
    process.stdout.write(`${JSON.stringify(result)}\n`);
    if (result.valid === false || result.result === 'refused' ||
        ['unavailable', 'partial'].includes(result.cancellation)) process.exitCode = 1;
  }).catch((error) => {
    process.stdout.write(`${JSON.stringify({ result: 'refused', reason: error instanceof UsageError
      ? error.message : 'unavailable data' })}\n`);
    process.exitCode = error instanceof UsageError ? 2 : 1;
  });
}
