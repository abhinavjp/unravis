import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash, randomUUID } from 'node:crypto';
import { pathToFileURL } from 'node:url';
import { findRoot, parseArgs } from '../lib/cli-util.mjs';
import { effectiveLevel, runCommand } from '../lib/control.mjs';
import { readAutoLedger, readLedger } from '../lib/ledger.mjs';
import { observe } from '../observe/index.mjs';
import { createRunner } from '../observe/lib.mjs';
import { readRounds } from '../rounds/read.mjs';
import { execute } from './executor.mjs';
import { plan } from './planner.mjs';

const staleMs = 10 * 60 * 1000;
const maxLockAgeMs = 30 * 60 * 1000;
const usage = 'Usage: factory conduct [--dry-run | --act | --scheduled] [--json] [--out <file>] [--root <dir>]\nExit codes: 0 success, 1 all actions refused or paused, 2 error, 3 pass already running (skipped)';
const hash = (text) => createHash('sha256').update(text).digest('hex');
const canonical = (value) => JSON.stringify(value, (_, entry) => entry && typeof entry === 'object' && !Array.isArray(entry)
  ? Object.fromEntries(Object.keys(entry).sort().map((key) => [key, entry[key]])) : entry);
const roundVersion = hash(['../rounds/read.mjs', '../../decisions/lib/round.mjs', '../../decisions/lib/answers.mjs']
  .map((file) => fs.readFileSync(new URL(file, import.meta.url), 'utf8')).join('\0'));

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

// The planner owns gate derivation and always runs again. Only validated
// decision-round parsing is cached, never an action list or an ACT result.
export async function conduct({ root = process.cwd(), env = process.env, act = false, scheduled = false, out,
  getFacts, getLedger = ledger, getRequests = readRequests, getRounds = readRounds,
  makePlan = plan, runActions = execute, run = runCommand, now = Date.now, lockMaxAgeMs = maxLockAgeMs } = {}) {
  const local = localDir(env);
  const lock = lockPass(path.join(local, 'conductor.lock'), { now, maxAgeMs: lockMaxAgeMs });
  if (!lock) {
    const error = new Error('conductor pass already running');
    error.code = 'CONDUCTOR_RUNNING';
    throw error;
  }
  const started = performance.now();
  const passTime = new Date().toISOString();
  let planHash = null, failure, failed = false, result;
  try {
    if (!getFacts) {
      const runner = createRunner();
      getFacts = () => observe({ runner: {
        git: (args) => runner.git(args, { cwd: root }),
        gh: (args) => runner.gh(args, { cwd: root }),
        fetch: runner.fetch,
      } });
    }
    const facts = await getFacts();
    const autoFile = path.join(env.UNRAVIS_FACTORY_DIR || local, 'ledger-auto.jsonl');
    const rows = await getLedger(root, autoFile);
    const requests = await getRequests(path.join(local, 'requests'));
    const rawRounds = roundInputs(root);
    const input = { root: path.resolve(root), facts: cacheFacts(facts), state: null, ledger: rows,
      ledgerFiles: [ledgerInput(path.join(root, 'docs', 'factory', 'ledger.jsonl')), ledgerInput(autoFile)],
      requests, usage: observationKey(facts?.usage), rounds: rawRounds, roundVersion };
    const key = hash(canonical(input));
    const roundKey = hash(canonical({ root: path.resolve(root), rounds: rawRounds, roundVersion }));
    const cacheFile = path.join(local, 'conductor-cache.json');
    const cached = rawRounds === null ? null : readCache(cacheFile);
    const roundsHit = cached?.roundKey === roundKey;
    const cacheHit = roundsHit && cached.key === key;
    let rounds = roundsHit ? cached.rounds : null;
    if (!roundsHit) {
      rounds = await getRounds({ root });
      const after = roundInputs(root);
      if (rawRounds !== null && canonical(rawRounds) === canonical(after) && Array.isArray(rounds) && !rounds.some((entry) => entry?.unknown || entry?.answersStale?.unknown)) {
        writeJson(cacheFile, { version: 2, key, roundKey, rounds, digest: hash(canonical(rounds)) });
      }
    } else if (!cacheHit) {
      writeJson(cacheFile, { ...cached, key });
    }
    const snapshot = { ...facts, rounds };
    const actions = makePlan(snapshot, undefined, rows, requests, facts?.usage);
    const acting = act || scheduled && effectiveLevel({ root, run }) > 0;
    planHash = hash(canonical(actions));
    if (out) writeJson(path.resolve(out), actions);
    const results = acting ? await runActions(actions, { root, env, run, act: true, facts: snapshot }) : [];
    result = { plan: actions, results, cacheHit, roundsHit,
      notes: lock.expired ? ['Expired conductor lock replaced (maximum age exceeded)'] : [] };
  } catch (error) {
    failure = error;
    failed = true;
    throw error;
  } finally {
    const record = { passTime, durationMs: Math.max(0, performance.now() - started), planHash,
      ...(failed ? { error: String(failure?.message ?? failure) } : {}) };
    try {
      writeJson(path.join(local, 'conductor.json'), record);
      if (result) Object.assign(result, record);
    } finally {
      lock.release();
    }
  }
  return result;
}

export async function main(args, options = {}) {
  const { values } = parseArgs(args, { plan: 'flag', 'dry-run': 'flag', act: 'flag', scheduled: 'flag', json: 'flag', out: 'value', help: 'flag' }, [0]);
  if (values.help) return { help: usage };
  if (values.act && (values['dry-run'] || values.scheduled || values.plan) || values['dry-run'] && values.scheduled || values.plan && values.scheduled) {
    throw new Error('Conflicting conductor modes');
  }
  if (values.out !== undefined && !values.out.trim()) throw new Error('Missing output file');
  const root = findRoot(values.root, options.env?.FACTORY_ROOT);
  const result = await conduct({ ...options, root, act: values.act === true, scheduled: values.scheduled === true, out: values.out });
  return { ...result, json: values.json === true, explicitAct: values.act === true };
}

export async function cli(args, options = {}) {
  try {
    const { plan: actions, results, notes, json, explicitAct, help } = await main(args, options);
    if (help) {
      process.stdout.write(`${help}\n`);
      return 0;
    }
    if (json) process.stdout.write(`${JSON.stringify({ plan: actions, results, notes }, null, 2)}\n`);
    else {
      const lines = [...notes, ...(actions.length ? actions.map((entry) => `${entry.kind} | ${entry.item ?? '-'} | ${entry.why}`) : ['No actions']),
        ...results.map((entry) => `result | ${entry.action?.id ?? '-'} | ${entry.result === 'written' ? 'executed' : entry.result}${entry.reason ? ` | ${entry.reason}` : ''}`)];
      process.stdout.write(`${lines.join('\n')}\n`);
    }
    return explicitAct && actions.some((entry) => entry.kind === 'auto') && results.length > 0 &&
      results.every((entry) => entry.result === 'refused' || entry.result === 'paused') ? 1 : 0;
  } catch (error) {
    process.stderr.write(`conduct: ${error.message}\n`);
    return error.code === 'CONDUCTOR_RUNNING' ? 3 : 2;
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  cli(process.argv.slice(2)).then((code) => { process.exitCode = code; });
}
