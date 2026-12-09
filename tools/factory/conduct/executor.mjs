import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash, randomUUID } from 'node:crypto';
import { isDeepStrictEqual } from 'node:util';
import { pathToFileURL } from 'node:url';
import { effectiveLevel, isPaused, runCommand } from '../lib/control.mjs';
import { appendAutoEntries, readAutoLedger, readLedger } from '../lib/ledger.mjs';
import { createStatuses } from '../lib/statuses.mjs';
import { advance, link, readState } from '../lib/state.mjs';
import { HOUSEKEEPING } from '../watchdog/lib/actions.mjs';
import { TASK_NAMES } from '../watchdog/lib/signals.mjs';
import { deriveEntry } from '../sweep/match-outcome.mjs';
import { observe } from '../observe/index.mjs';
import { deriveItem } from './derive.mjs';
import { plan } from './planner.mjs';

const allowed = new Set(['link', 'record-observed-gate', 'advance', 'close-on-merge', 'derive-hub-outcome', 'restart-allowed-task']);
const observedGates = new Set(['fidelity-gate', 'decisions-recorded', 'packets-verified', 'prepush', 'no-coverage-loss', 'ci-green']);
const stateActions = new Set(['link', 'advance', 'close-on-merge']);
const stages = JSON.parse(fs.readFileSync(new URL('../stages.json', import.meta.url), 'utf8')).order;
const staleMs = 10 * 60 * 1000;
const sha = (value) => typeof value === 'string' && /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/u.test(value);
const itemName = (value) => typeof value === 'string' && /^[a-z0-9][a-z0-9-]*$/u.test(value);
const branchName = (value) => typeof value === 'string' && /^[a-zA-Z0-9][a-zA-Z0-9._/-]*$/u.test(value) &&
  !['develop', 'main', 'master'].includes(value.toLowerCase());
const refused = (reason) => ({ result: 'refused', reason });
const wait = (action) => ({ ...action, kind: 'wait', why: 'no-branch',
  command: { type: 'recheck' }, guard: { ...action.guard, reason: 'no-branch' } });

// Use only an unambiguous, complete observer snapshot, not a branch supplied by an action.
function itemContext(action, facts, states) {
  const github = facts.github?.value ?? facts.github;
  const records = Array.isArray(states) ? states : states && typeof states === 'object' ? Object.values(states)
    : Object.values(facts.git?.snapshots?.find((entry) => entry.ref === 'origin/develop')?.items ?? {}).map((entry) => entry.value);
  if (states == null && Array.isArray(github?.pulls) && !records.some((entry) => entry?.item === action.item)) {
    for (const pr of github.pulls.filter((entry) => entry.state === 'open' && sha(entry.head?.sha))) {
      const value = facts.git?.snapshots?.find((entry) => entry.ref === pr.head.sha)?.items?.[action.item]?.value;
      if (value && (value.links?.pr === pr.number || value.links?.branch === pr.head.ref ||
          facts.git?.links?.some((entry) => entry.item === action.item && entry.branch === pr.head.ref && entry.ref === pr.head.sha))) {
        records.push(value);
      }
    }
  }
  const matching = records.filter((entry) => entry?.item === action.item);
  if (!itemName(action.item) || matching.length !== 1 || github?.unknown ||
      github?.truncated?.pulls !== false || !Array.isArray(github.pulls)) return null;
  const state = matching[0];
  const pulls = github.pulls.filter((pr) => pr.state === 'open' && (
    state.links?.pr != null ? pr.number === state.links.pr :
      state.links?.branch && pr.head?.ref === state.links.branch ||
      facts.git?.links?.some((entry) => entry.item === action.item && entry.branch === pr.head?.ref && entry.ref === pr.head?.sha)));
  if (pulls.length !== 1 || !sha(pulls[0].head?.sha) || typeof pulls[0].head?.ref !== 'string' || !pulls[0].head.ref) return null;
  const pr = pulls[0];
  if (state.links?.branch && state.links.branch !== pr.head.ref) return null;
  const snapshot = facts.git?.snapshots?.find((entry) => entry.ref === pr.head.sha);
  if (states == null && !snapshot?.items?.[action.item]?.value ||
      snapshot?.error || snapshot?.comparison?.unknown || snapshot?.items?.[action.item]?.unknown ||
      facts.git?.divergences?.some((entry) => entry.item === action.item && entry.head === pr.head.sha)) return null;
  const headState = snapshot?.items?.[action.item]?.value ?? state;
  if (headState.item !== action.item || headState.links?.pr != null && headState.links.pr !== pr.number ||
      headState.links?.branch && headState.links.branch !== pr.head.ref) return null;
  const headRepo = pr.head?.repo?.full_name;
  const baseRepo = pr.base?.repo?.full_name;
  return { state: headState, pr, github,
    verifiedRepo: typeof headRepo === 'string' && headRepo.length > 0 && headRepo === baseRepo };
}

export function prepareActions(actions, { facts = {}, state } = {}) {
  return actions.map((entry) => {
    if (entry?.kind === 'wait' && entry.guard?.reason === 'No verified open pull request branch') {
      return { ...entry, why: 'no-branch', guard: { ...entry.guard, reason: 'no-branch' } };
    }
    return entry?.kind === 'auto' && entry.item != null &&
      allowed.has(entry.command?.type) && !itemContext(entry, facts, state) ? wait(entry) : entry;
  });
}

function derived(context, facts) {
  const { state, pr, github } = context;
  const inputs = facts.items?.[state.item] ?? {};
  const requiredChecks = inputs.requiredChecks ?? github.heads?.[pr.head.sha]?.requiredChecks?.map((check) => check.name);
  return deriveItem({ ...inputs, requiredChecks, rounds: inputs.rounds ?? facts.rounds ?? [],
    state, pr, head: pr.head.sha, github });
}

function commandOutput(run, root, command, args) {
  try {
    const result = run(command, args, root);
    return !result.error && result.status === 0 && typeof result.stdout === 'string' ? result.stdout : null;
  } catch {
    return null;
  }
}

function appendLog(fd, record) {
  const line = Buffer.from(JSON.stringify(record) + '\n');
  if (line.length > 2048 || fs.writeSync(fd, line) !== line.length) throw new Error('Incomplete action log');
}

// Pair by invocation, not action id: retries and overlapping executions can share an id.
export function readExecutionLog(file) {
  let text;
  try { text = fs.readFileSync(file, 'utf8'); } catch (error) {
    if (error.code === 'ENOENT') return [];
    throw error;
  }
  const lines = text.split('\n');
  const pending = new Map();
  const records = [];
  for (let i = 0; i < lines.length; i++) {
    if (!lines[i]) continue;
    let row;
    try { row = JSON.parse(lines[i]); } catch (error) {
      records.push({ result: 'unfinished', reason: 'incomplete log record' });
      continue;
    }
    if (!row || typeof row !== 'object' || Array.isArray(row)) {
      records.push({ result: 'unfinished', reason: 'invalid log record' });
      continue;
    }
    if (row.event === 'intent') {
      const entry = { ...row, result: 'unfinished' };
      records.push(entry);
      pending.set(row.invocation, entry);
    } else if (row.event === 'restart-start' && pending.has(row.invocation)) {
      Object.assign(pending.get(row.invocation), { restartStartedAt: row.ts, cooldownKey: row.cooldownKey });
    } else if (row.event === 'outcome' && pending.has(row.invocation)) {
      Object.assign(pending.get(row.invocation), row);
      pending.delete(row.invocation);
    } else if (row.event !== 'restart-start') records.push(row);
  }
  return records;
}

function worktreeInventory(run, root) {
  const output = commandOutput(run, root, 'git', ['worktree', 'list', '--porcelain', '-z']);
  if (output === null || !output.endsWith('\0')) return null;
  const entries = output.split('\0\0').filter(Boolean).map((entry) => {
    const fields = entry.split('\0');
    return { path: fields.find((field) => field.startsWith('worktree '))?.slice(9),
      prunable: fields.some((field) => field.startsWith('prunable')) };
  });
  return entries.every((entry) => entry.path) ? entries : null;
}

function ownedWorktree(worktree, local) {
  if (!worktree) return false;
  const relative = path.relative(local, worktree);
  const parts = relative.split(path.sep);
  return parts.length === 2 && /^executor-[a-zA-Z0-9]{6}$/u.test(parts[0]) && parts[1] === 'worktree';
}

function pruneWorktrees(run, root, worktree) {
  const inventory = worktreeInventory(run, root);
  // Git prune is global: never prune any other missing or newly-created worktree.
  const safe = inventory && !inventory.some((entry) => entry.prunable &&
    (!entry.path || path.resolve(entry.path) !== path.resolve(worktree)));
  commandOutput(run, root, 'git', ['worktree', 'prune', `--expire=${safe ? 'now' : 'never'}`]);
}

function removeWorktree(run, root, dir) {
  const worktree = path.join(dir, 'worktree');
  commandOutput(run, root, 'git', ['worktree', 'remove', '--force', worktree]);
  pruneWorktrees(run, root, worktree);
  const inventory = worktreeInventory(run, root);
  if (inventory && !inventory.some((entry) => path.resolve(entry.path) === path.resolve(worktree))) {
    fs.rmSync(dir, { recursive: true, force: true });
  }
}

function processAlive(pid) {
  if (!Number.isSafeInteger(pid) || pid <= 0) return false;
  try { process.kill(pid, 0); return true; } catch (error) { return error.code !== 'ESRCH'; }
}

function acquireRestartLock(lock, now) {
  for (let attempt = 0; attempt < 2; attempt++) {
    try {
      const fd = fs.openSync(lock, 'wx', 0o600);
      try { fs.writeFileSync(fd, String(process.pid)); } finally { fs.closeSync(fd); }
      return true;
    } catch (error) {
      if (error.code !== 'EEXIST') throw error;
      try {
        const stat = fs.lstatSync(lock);
        if (!stat.isFile() || now - stat.mtimeMs < staleMs || processAlive(Number(fs.readFileSync(lock, 'utf8')))) return false;
        fs.unlinkSync(lock);
      } catch (inner) {
        if (inner.code !== 'ENOENT') return false;
      }
    }
  }
  return false;
}

function sweepWorktrees(run, root, local, now, mayClean) {
  let entries;
  try { entries = fs.readdirSync(local, { withFileTypes: true }); } catch (error) {
    if (error.code === 'ENOENT') entries = [];
    else throw error;
  }
  const inventory = worktreeInventory(run, root);
  if (!inventory) return;
  const missing = inventory.filter((entry) => entry.prunable && ownedWorktree(entry.path, local) &&
    !fs.existsSync(path.dirname(entry.path)));
  if (missing.length) {
    const gitPath = commandOutput(run, root, 'git', ['rev-parse', '--git-path', 'worktrees'])?.trim();
    try {
      const metadata = path.resolve(root, gitPath);
      for (const name of fs.readdirSync(metadata)) {
        try {
          const file = path.join(metadata, name, 'gitdir');
          const stat = fs.lstatSync(file);
          if (!stat.isFile() || now - stat.mtimeMs < staleMs) continue;
          const checkout = path.dirname(fs.readFileSync(file, 'utf8').trim());
          const entry = missing.find((item) => path.resolve(item.path) === path.resolve(checkout));
          if (entry && mayClean()) removeWorktree(run, root, path.dirname(entry.path));
        } catch {
          // Leave this registration for a later pass.
        }
      }
    } catch {
      // Unknown registration age or metadata leaves the worktree untouched.
    }
  }
  for (const entry of entries) {
    if (!entry.isDirectory() || !/^executor-[a-zA-Z0-9]{6}$/u.test(entry.name)) continue;
    const dir = path.join(local, entry.name);
    try {
      if (now - fs.lstatSync(dir).mtimeMs < staleMs) continue;
      const owner = path.join(dir, 'owner');
      if (fs.existsSync(owner) && processAlive(Number(fs.readFileSync(owner, 'utf8')))) continue;
      if (!mayClean()) return;
      const worktree = path.join(dir, 'worktree');
      if (inventory.some((item) => item.path && path.resolve(item.path) === path.resolve(worktree))) {
        removeWorktree(run, root, dir);
      } else if (!fs.existsSync(path.join(worktree, '.git'))) {
        // An unregistered checkout can belong to another repository sharing LOCALAPPDATA.
        fs.rmSync(dir, { recursive: true, force: true });
      }
    } catch {
      // Leave anything that cannot be verified or removed for a later recovery pass.
    }
  }
}

function alreadyApplied(action, context, facts, options, localHead) {
  const { state, pr } = context;
  const type = action.command.type;
  if (!sha(localHead) || !['link', 'advance'].includes(type) ||
      commandOutput(options.run, options.root, 'git', ['merge-base', '--is-ancestor', pr.head.sha, localHead]) === null) return false;
  if (type === 'link' && action.command.pr !== pr.number ||
      type === 'advance' && (action.command.head !== pr.head.sha || action.command.from !== state.stage || !derived(context, facts).eligible)) return false;
  let actual;
  try {
    actual = JSON.parse(commandOutput(options.run, options.root, 'git',
      ['show', `${localHead}:.forge/${action.item}/state.json`]));
  } catch { return false; }
  const expected = structuredClone(state);
  const event = actual?.history?.at(-1);
  if (!event || typeof event.at !== 'string' || !Array.isArray(expected.history)) return false;
  if (type === 'link') {
    expected.links = { pr: null, branch: null, thread: null, backlog: [], ...expected.links, pr: pr.number };
    expected.history.push({ at: event.at, event: 'linked', stage: state.stage, detail: JSON.stringify(expected.links) });
  } else {
    const index = stages.indexOf(state.stage);
    if (index < 0 || !expected.stages?.[state.stage]) return false;
    expected.stages[state.stage].status = 'passed';
    expected.stages[state.stage].updatedAt = event.at;
    expected.stage = stages.slice(index + 1).find((name) => expected.stages[name]?.status !== 'not-needed') ?? 'done';
    if (expected.stage !== 'done') {
      if (!expected.stages[expected.stage]) return false;
      expected.stages[expected.stage].status = 'active';
      expected.stages[expected.stage].updatedAt = event.at;
    }
    expected.history.push({ at: event.at, event: 'advanced', stage: state.stage, detail: `Advanced to ${expected.stage}` });
  }
  return isDeepStrictEqual(actual, expected);
}

// A temporary attached worktree reserves the branch against other Git worktrees.
// A branch already checked out by a builder is never touched.
function writeState(action, context, facts, options, check) {
  const { root, run, local } = options;
  const { state, pr } = context;
  const branch = pr.head.ref;
  const ref = `refs/heads/${branch}`;
  const file = `.forge/${action.item}/state.json`;
  if (commandOutput(run, root, 'git', ['check-ref-format', ref]) === null) {
    return refused('branch head is unavailable or changed');
  }
  const localHead = commandOutput(run, root, 'git', ['rev-parse', '--verify', '--end-of-options', `${ref}^{commit}`])?.trim();
  if (localHead !== pr.head.sha) return alreadyApplied(action, context, facts, options, localHead)
    ? { result: 'already-applied', reason: 'state change already exists on the local branch' }
    : refused('branch head is unavailable or changed');
  const worktrees = commandOutput(run, root, 'git', ['worktree', 'list', '--porcelain', '-z']);
  if (worktrees === null || !worktrees.endsWith('\0')) return refused('worktree inventory unknown');
  if (worktrees.split('\0').includes(`branch ${ref}`)) return refused('branch is checked out by a builder');
  if (action.command.type === 'advance' &&
      (action.command.head !== pr.head.sha || action.command.from !== state.stage || !derived(context, facts).eligible)) {
    return refused('advance no longer eligible');
  }
  if (action.command.type === 'link' && action.command.pr !== pr.number) return refused('pull request does not match');
  // Close-on-merge fails closed until a state-branch write path exists.
  if (action.command.type === 'close-on-merge') return refused('merge has no safe state branch');
  const blocked = check();
  if (blocked) return blocked;
  let dir;
  try {
    fs.mkdirSync(local, { recursive: true });
    dir = fs.mkdtempSync(path.join(local, 'executor-'));
    fs.writeFileSync(path.join(dir, 'owner'), String(process.pid));
    const worktree = path.join(dir, 'worktree');
    if (commandOutput(run, root, 'git', ['worktree', 'add', '--no-guess', worktree, branch]) === null) {
      return refused('branch is unavailable or checked out');
    }
    if (commandOutput(run, worktree, 'git', ['rev-parse', 'HEAD'])?.trim() !== pr.head.sha ||
        commandOutput(run, worktree, 'git', ['status', '--porcelain', '--untracked-files=all']) !== '') {
      return refused('branch head or worktree changed');
    }
    let current;
    try { current = readState(worktree, action.item); } catch { return refused('item state unavailable'); }
    if (JSON.stringify(current) !== JSON.stringify(state)) return refused('item state changed');
    const before = check();
    if (before) return before;
    try {
      if (action.command.type === 'link') link(worktree, action.item, { pr: pr.number });
      else advance(worktree, action.item);
    } catch {
      return refused('state change rejected by factory');
    }
    const beforeCommit = check();
    if (beforeCommit) return beforeCommit;
    if (commandOutput(run, worktree, 'git', ['rev-parse', '--abbrev-ref', 'HEAD'])?.trim() !== branch ||
        commandOutput(run, worktree, 'git', ['rev-parse', 'HEAD'])?.trim() !== pr.head.sha) {
      return refused('branch head or checkout changed');
    }
    const result = commandOutput(run, worktree, 'git', ['commit', '--only', '-m',
      `factory: ${action.command.type} ${action.item}`, '--', file]);
    return result === null ? refused('state commit failed') : {
      result: 'committed-local', reason: 'commit is local; a later conductor step must push it' };
  } finally {
    if (dir) {
      try { removeWorktree(run, root, dir); } catch {
        // Preserve the action's outcome and leave failed cleanup for the next sweep.
      }
      try { fs.rmSync(path.join(dir, 'owner'), { force: true }); } catch {
        // A surviving owner marker is safer than removing an active checkout.
      }
    }
  }
}

// Runner injection follows lib/control.mjs. The caller supplies the observer snapshot;
// action commands never supply executables, branch destinations or authority levels.
export function execute(actions, { root = process.cwd(), run = runCommand, env = process.env,
  act = false, facts = {}, state, now = Date.now, cooldownMs = 10 * 60 * 1000 } = {}) {
  if (!Array.isArray(actions)) throw new TypeError('Actions must be an array');
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  const dir = path.join(local, 'Unravis', 'factory', 'conductor');
  const options = { root, run, local: dir };
  const prepared = prepareActions(actions, { facts, state });
  if (act === true && !isPaused(env)) sweepWorktrees(run, root, dir, now(),
    () => !isPaused(env) && effectiveLevel({ root, run }) >= 1 && !isPaused(env));
  return prepared.map((action) => {
    const started = performance.now();
    const id = typeof action?.id === 'string' && /^[a-zA-Z0-9_-]{1,128}$/u.test(action.id) ? action.id : 'invalid';
    // Open the log before any action; a missing audit trail must not allow writes.
    fs.mkdirSync(dir, { recursive: true });
    const log = path.join(dir, 'actions.jsonl');
    const fd = fs.openSync(log, 'a', 0o600);
    const type = typeof action?.command?.type === 'string' && /^[a-z0-9-]{1,64}$/u.test(action.command.type)
      ? action.command.type : 'invalid';
    const item = itemName(action?.item) && action.item.length <= 128 ? action.item : null;
    const contextForLog = item ? itemContext(action, facts, state) : null;
    const head = sha(contextForLog?.pr?.head?.sha) ? contextForLog.pr.head.sha
      : sha(action?.command?.head) ? action.command.head : null;
    const invocation = randomUUID();
    const common = { id, type, item, head, invocation };
    try {
      const stat = fs.fstatSync(fd);
      if (stat.size) {
        const input = fs.openSync(log, 'r');
        try {
          const last = Buffer.alloc(1);
          fs.readSync(input, last, 0, 1, stat.size - 1);
          if (last[0] !== 10 && fs.writeSync(fd, '\n') !== 1) throw new Error('Incomplete action log');
        } finally { fs.closeSync(input); }
      }
      appendLog(fd, { event: 'intent', ...common, ts: new Date(now()).toISOString() });
    } catch (error) {
      fs.closeSync(fd);
      throw error;
    }
    let outcome;
    const check = (minimum = 1) => {
      if (isPaused(env)) return refused('paused');
      if (act !== true) return { result: 'dry-run', reason: 'act required' };
      if (effectiveLevel({ root, run }) < minimum) return refused(`effective autonomy below level ${minimum}`);
      if (isPaused(env)) return refused('paused');
      return null;
    };
    try {
      if (isPaused(env)) outcome = refused('paused');
      else if (action?.kind === 'wait') outcome = { result: 'wait', reason: action.guard?.reason === 'no-branch' ? 'no-branch' : 'planned wait' };
      else if (action?.kind !== 'auto' || !allowed.has(action.command?.type)) outcome = refused('not allow-listed auto action');
      else {
        const minimum = ['record-observed-gate', 'advance'].includes(type) ? 1 : 2;
        outcome = check(minimum);
        if (!outcome) {
          const context = action.item == null ? null : itemContext(action, facts, state);
          if (type === 'restart-allowed-task') {
            const name = action.command.task;
            if (name !== HOUSEKEEPING || !TASK_NAMES.includes(name)) outcome = refused('task not in watchdog allow-list');
            else {
              const key = typeof action.key === 'string' && action.key.length ? action.key : id;
              const cooldownKey = createHash('sha256').update(key).digest('hex');
              const lock = path.join(dir, `restart-${cooldownKey}.lock`);
              let locked = false;
              try {
                locked = acquireRestartLock(lock, Date.now());
                if (!locked) outcome = { result: 'skipped', reason: 'cooldown' };
                if (locked) {
                  const at = now();
                  if (!Number.isFinite(at) || !Number.isFinite(cooldownMs) || cooldownMs < 0) throw new Error('Invalid cooldown clock');
                  const previous = readExecutionLog(log).filter((row) => row.cooldownKey === cooldownKey)
                    .map((row) => Date.parse(row.restartStartedAt)).filter(Number.isFinite);
                  if (previous.some((time) => at - time < cooldownMs)) outcome = { result: 'skipped', reason: 'cooldown' };
                  else {
                    outcome = check(2);
                    if (!outcome) {
                      appendLog(fd, { event: 'restart-start', ...common, cooldownKey, ts: new Date(at).toISOString() });
                      outcome = commandOutput(run, root, 'schtasks', ['/run', '/tn', name]) === null
                        ? refused('task restart failed') : { result: 'written' };
                    }
                  }
                }
              } finally {
                if (locked) fs.unlinkSync(lock);
              }
            }
          } else if (type === 'derive-hub-outcome') {
            const job = facts.hubOutcomes?.find((entry) => entry.id === action.command.job);
            const at = Date.parse(facts.generatedAt);
            if (!job || !job.evidence || !Number.isFinite(at)) outcome = refused('hub outcome evidence unavailable');
            else {
              const file = path.join(env.UNRAVIS_FACTORY_DIR || path.join(local, 'Unravis', 'factory'), 'ledger-auto.jsonl');
              if (!path.isAbsolute(file)) outcome = refused('ledger path unavailable');
              else {
                const auto = readAutoLedger(file, { strict: true });
                const entry = auto.entries.get(job.id);
                if (auto.skipped || !entry || action.item != null && entry.item !== action.item ||
                    readLedger(root).some((row) => row.id === job.id)) outcome = refused('hub ledger entry unavailable');
                else {
                  const value = deriveEntry(entry, job.evidence, at);
                  if (JSON.stringify(value) === JSON.stringify(entry)) outcome = { result: 'unchanged' };
                  else {
                    outcome = check(2);
                    if (!outcome) outcome = appendAutoEntries(file, [value], auto.entries).length
                      ? { result: 'written' } : refused('hub ledger entry changed');
                  }
                }
              }
            }
          } else if (!context) outcome = { result: 'wait', reason: 'no-branch' };
          else if (!context.verifiedRepo) outcome = refused('pull request head repository is unverified or a fork');
          else if (!branchName(context.pr.head.ref)) outcome = refused('protected or invalid branch');
          else if (type === 'record-observed-gate') {
            const name = action.command.gate;
            const gate = derived(context, facts).gates[name];
            if (!observedGates.has(name) || !gate || !['pass', 'fail'].includes(gate.state) ||
                gate.rev !== context.pr.head.sha || !gate.evidence.length || action.command.head !== gate.rev) {
              outcome = refused('observed gate evidence unavailable');
            } else {
              outcome = check();
              if (!outcome) outcome = createStatuses({ root, run, env, act: true }).setStatus(gate.rev, name,
                gate.state === 'pass' ? 'success' : 'failure', `observed ${name}`, gate.evidence[0]);
            }
          } else if (stateActions.has(type)) outcome = writeState(action, context, facts, options, () => check(minimum));
        }
      }
    } catch {
      outcome = refused('action failed');
    }
    try {
      const record = { event: 'outcome', ...common, result: outcome.result,
        ...(outcome.reason ? { reason: String(outcome.reason).slice(0, 200) } : {}),
        durationMs: Math.max(0, performance.now() - started) };
      appendLog(fd, record);
    } finally {
      fs.closeSync(fd);
    }
    return { action, ...outcome };
  });
}

export async function main(args, { getFacts = observe, makePlan = plan, ...options } = {}) {
  if (args.some((arg) => arg !== '--act') || args.filter((arg) => arg === '--act').length > 1) throw new Error('Usage: executor.mjs [--act]');
  const facts = await getFacts();
  return execute(makePlan(facts), { ...options, facts, act: args.includes('--act') });
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).then((result) => {
    process.stdout.write(JSON.stringify(result) + '\n');
  }).catch(() => {
    process.stderr.write('executor: observation, planning or log unavailable\n');
    process.exitCode = 2;
  });
}
