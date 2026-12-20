import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash, randomUUID } from 'node:crypto';
import { createStore } from '../dispatch/store.mjs';
import { actorAllowed, effectiveLevel, isPaused, runCommand } from '../lib/control.mjs';

const hex64 = (value) => typeof value === 'string' && /^[a-f0-9]{64}$/u.test(value);
const rev = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const backlogId = (value) => typeof value === 'string' && /^BL-0*[1-9][0-9]*[a-z]?$/u.test(value);
const hash = (value) => createHash('sha256').update(value).digest('hex');
const refused = (reason) => ({ result: 'refused', reason });
const secretKey = /token|secret|key|pass|cred/iu;

// Reject nested repetitions, repeated alternations and backreferences. Besides
// nested quantifiers, repeated ambiguous alternatives can make a regex hang.
function safePattern(pattern) {
  if (typeof pattern !== 'string' || pattern.length > 200 || !pattern.startsWith('^') ||
      !pattern.endsWith('$')) return false;
  try { new RegExp(pattern, 'u'); } catch { return false; }
  const groups = [{ repeated: false, alternate: false }];
  let inClass = false;
  for (let i = 1; i < pattern.length - 1; i++) {
    const char = pattern[i];
    if (char === '\\') {
      if (++i >= pattern.length - 1 || /[1-9k]/u.test(pattern[i])) return false;
      continue;
    }
    if (inClass) {
      if (char === ']') inClass = false;
      continue;
    }
    if (char === '[') { inClass = true; continue; }
    if (char === '(') {
      if (pattern[i + 1] === '?') {
        if (pattern.slice(i + 1, i + 3) !== '?:') return false;
        i += 2;
      }
      groups.push({ repeated: false, alternate: false });
    } else if (char === '|') {
      if (groups.length === 1) return false;
      groups.at(-1).alternate = true;
    } else if (char === ')') {
      const group = groups.pop();
      const repeated = /^(?:[+*?]|\{\d+(?:,\d*)?\})/u.test(pattern.slice(i + 1));
      if (repeated && (group.repeated || group.alternate)) return false;
      if (group.repeated || repeated) groups.at(-1).repeated = true;
      if (group.alternate) groups.at(-1).alternate = true;
    } else if (/[+*?]/u.test(char) || (char === '{' && /^\{\d+(?:,\d*)?\}/u.test(pattern.slice(i)))) {
      groups.at(-1).repeated = true;
    }
  }
  return !inClass && groups.length === 1;
}

function validExpect(expect) {
  if (!expect || typeof expect !== 'object' || Array.isArray(expect)) return false;
  if (expect.type === 'equals-rev') return true;
  if (expect.type === 'exact') return typeof expect.value === 'string';
  if (expect.type === 'regex') return safePattern(expect.pattern);
  if (expect.type === 'json-subset') return Object.hasOwn(expect, 'value');
  return false;
}

function jsonSubset(actual, expected) {
  if (expected === null || typeof expected !== 'object') return actual === expected;
  if (Array.isArray(expected)) return Array.isArray(actual) && actual.length === expected.length &&
    expected.every((value, i) => jsonSubset(actual[i], value));
  return actual !== null && typeof actual === 'object' && !Array.isArray(actual) &&
    Object.keys(expected).every((key) => Object.hasOwn(actual, key) && jsonSubset(actual[key], expected[key]));
}

function matchesOutput(output, command, revision) {
  if (!output || output.status !== 0 || typeof output.stdout !== 'string' ||
      typeof output.stderr !== 'string' ||
      Buffer.byteLength(output.stdout) + Buffer.byteLength(output.stderr) > command.maxBytes ||
      output.stderr !== '') return false;
  const expect = command.expect;
  if (expect.type === 'equals-rev') return output.stdout.length <= 128 && output.stdout.trim() === revision;
  if (expect.type === 'exact') return output.stdout === expect.value;
  if (expect.type === 'regex') {
    const match = new RegExp(expect.pattern, 'u').exec(output.stdout);
    return match !== null && match.index === 0 && match[0].length === output.stdout.length;
  }
  try { return jsonSubset(JSON.parse(output.stdout), expect.value); } catch { return false; }
}

function checkEnvironment(env, extra) {
  const names = ['PATH', 'SystemRoot', 'HOME', 'USERPROFILE', ...extra];
  const allowedNames = new Set(names.map((name) => process.platform === 'win32' ? name.toUpperCase() : name));
  return Object.freeze(Object.fromEntries(Object.entries(env).filter(([key, value]) =>
    !secretKey.test(key) && allowedNames.has(process.platform === 'win32' ? key.toUpperCase() : key) &&
    typeof value === 'string' && !value.includes('\0'))));
}

function directory(env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('invalid local directory');
  return path.join(local, 'Unravis', 'factory', 'checks');
}

function authority(root, env, run) {
  if (isPaused(env)) return 'paused';
  if (effectiveLevel({ root, run }) < 2) return 'effective autonomy below level 2';
  if (!actorAllowed(env, 'check')) return 'switched off (continuity.json levelTwo.check)';
  return isPaused(env) ? 'paused' : null;
}

// Log only a digest of the supplied command, never its untrusted contents.
function log(env, now, request, reason) {
  try {
    const dir = directory(env);
    fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
    fs.appendFileSync(path.join(dir, 'checks.jsonl'), `${JSON.stringify({
      at: new Date(now()).toISOString(), requestId: hex64(request?.id) ? request.id : null,
      checkHash: typeof request?.context?.check === 'string' ? hash(request.context.check) : null, reason,
    })}\n`, { mode: 0o600, flush: true });
    return true;
  } catch { return false; }
}

function allowed(check) {
  try {
    const list = JSON.parse(fs.readFileSync(new URL('./check-allow.json', import.meta.url), 'utf8'));
    if (!Array.isArray(list.commands)) return null;
    const matches = list.commands.filter((entry) => entry?.check === check);
    if (matches.length !== 1) return null;
    const entry = matches[0];
    const timeoutMs = entry.timeoutMs === undefined ? 30000 : entry.timeoutMs;
    const maxBytes = entry.maxBytes === undefined ? 16384 : entry.maxBytes;
    const envKeys = entry.envKeys === undefined ? [] : entry.envKeys;
    if (entry.enabled === false || (entry.enabled !== undefined && entry.enabled !== true) ||
      !Number.isSafeInteger(timeoutMs) || timeoutMs < 1 || timeoutMs > 120000 ||
      !Number.isSafeInteger(maxBytes) || maxBytes < 1 || maxBytes > 65536 ||
      !Array.isArray(envKeys) || !envKeys.every((key) => typeof key === 'string' &&
        /^[a-zA-Z_][a-zA-Z0-9_]*$/u.test(key) && !secretKey.test(key)) ||
      !validExpect(entry.expect)) return null;
    if (typeof entry.command !== 'string' || !/^[a-zA-Z0-9._-]+$/u.test(entry.command) ||
      !Array.isArray(entry.args) || !entry.args.every((arg) => typeof arg === 'string' && !/[\0\r\n]/u.test(arg))) return null;
    return { ...entry, timeoutMs, maxBytes, envKeys };
  } catch { return null; }
}

function validRequest(request) {
  const c = request?.context;
  return hex64(request?.id) && typeof request.actionKey === 'string' &&
    hash(request.actionKey) === request.id && request.kind === 'check' &&
    typeof c?.item === 'string' && /^[a-z0-9][a-z0-9-]*$/u.test(c.item) &&
    rev(c.rev) && backlogId(c.backlog) && typeof c.check === 'string' && c.check.length <= 8192;
}

async function ownsRequest(request, store, now) {
  const current = await store.getRequest(request.id);
  return current?.status === 'Working' && current.state === 'running' && !current.consumed &&
    typeof request.lease?.token === 'string' && current.lease?.token === request.lease.token &&
    Number.isSafeInteger(current.lease.expiresAt) && current.lease.expiresAt > now() &&
    current.actionKey === request.actionKey && current.kind === request.kind &&
    ['item', 'rev', 'check', 'backlog'].every((key) => current.context?.[key] === request.context[key]);
}

function openBacklog(root, id) {
  try {
    const lines = fs.readFileSync(path.join(root, 'docs', 'BACKLOG.md'), 'utf8').split(/\r?\n/u);
    let deferred = false;
    let matches = 0;
    for (const line of lines) {
      if (/^## /u.test(line)) deferred = /^## Backlog \(deferred\)/iu.test(line);
      if (line.includes(`**${id}**`) && /^- \[ \] /u.test(line) && !deferred &&
          !/\bdeferred\b/iu.test(line)) matches++;
    }
    return matches === 1;
  } catch { return false; }
}

// Transport B is deliberately not constructed here. The dispatcher must supply
// a PC transport adapter that enforces this exact command without a shell or
// write tools; no hub transport or unguarded child-process fallback is used.
// run(spec) must honour timeoutMs, maxBytes, windowsHide and the exact env.
export async function runCheck(request, { root = process.cwd(), env = process.env, run = runCommand,
  store = createStore({ env }), transport, now = Date.now } = {}) {
  const reject = (reason) => {
    if (!log(env, now, request, reason)) return refused('check log unavailable');
    return refused(reason);
  };
  const blocked = authority(root, env, run);
  if (blocked) return reject(blocked);
  if (!validRequest(request)) return reject('invalid check request');
  const command = allowed(request.context.check);
  if (!command) return reject('command not allow-listed');
  if (!openBacklog(root, request.context.backlog)) return reject('backlog item unavailable');
  try {
    if (!await ownsRequest(request, store, now)) return reject('request is not running');
  } catch { return reject('request unavailable'); }
  if (!transport || transport.kind !== 'pc' || typeof transport.canEnforce !== 'function' ||
      typeof transport.run !== 'function') return reject('PC transport unavailable');
  let active = false;
  let deadline = Infinity;
  const spec = Object.freeze({ command: command.command, args: Object.freeze([...command.args]), cwd: path.resolve(root),
    shell: false, readOnly: true, writeTools: false, timeoutMs: command.timeoutMs, maxBytes: command.maxBytes,
    windowsHide: true, env: checkEnvironment(env, command.envKeys),
    authorize: () => active && Date.now() < deadline && authority(root, env, run) === null });
  try {
    if (await transport.canEnforce(spec) !== true) return reject('PC transport cannot enforce read-only check');
    const current = authority(root, env, run);
    if (current) return reject(current);
    if (!log(env, now, request, 'started')) return refused('check log unavailable');
    let timer;
    let output;
    try {
      deadline = Date.now() + spec.timeoutMs;
      active = true;
      const timeout = Symbol('timeout');
      output = await Promise.race([
        new Promise((resolve) => {
          timer = setTimeout(() => resolve(timeout), spec.timeoutMs);
        }),
        Promise.resolve().then(() => transport.run(spec)),
      ]);
      if (output === timeout || Date.now() >= deadline) return reject('check timed out');
    } finally {
      active = false;
      clearTimeout(timer);
    }
    const after = authority(root, env, run);
    if (after) return reject(after);
    if (!matchesOutput(output, command, request.context.rev)) return reject('check failed or output unknown');
    if (!await ownsRequest(request, store, now)) return reject('request is not running');
    const evidence = { requestId: request.id, item: request.context.item, backlog: request.context.backlog,
      rev: request.context.rev, check: request.context.check, status: 0,
      stdout: output.stdout, stderr: output.stderr, observedAt: new Date(now()).toISOString() };
    evidence.hmac = store.sign(evidence);
    const data = `${JSON.stringify(evidence, null, 2)}\n`;
    const dir = directory(env);
    fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
    const file = path.join(dir, `${randomUUID()}.json`);
    fs.writeFileSync(file, data, { flag: 'wx', mode: 0o600, flush: true });
    if (!log(env, now, request, 'evidence attached')) return refused('check log unavailable');
    return { result: 'done', evidence: { path: file, sha256: hash(data) } };
  } catch { return reject('check or evidence unavailable'); }
}

// The caller supplies the authorized tick path and an independent assessment.
// Neither is installed by default, and this module never rewrites BACKLOG.md.
export async function tickWithEvidence(request, evidence, { root = process.cwd(), env = process.env,
  run = runCommand, store = createStore({ env }), assess, tick, now = Date.now } = {}) {
  const reject = (reason) => {
    if (!log(env, now, request, reason)) return refused('check log unavailable');
    return refused(reason);
  };
  try {
    const blocked = authority(root, env, run);
    if (blocked) return reject(blocked);
    const command = validRequest(request) ? allowed(request.context.check) : null;
    if (!command || !openBacklog(root, request.context.backlog) ||
        typeof assess !== 'function' || typeof tick !== 'function' || !hex64(evidence?.sha256) ||
        typeof evidence?.path !== 'string') return reject('evidence unavailable');
    if (!await ownsRequest(request, store, now)) return reject('request is not running');
    const dir = directory(env);
    const file = path.resolve(evidence.path);
    if (path.dirname(file) !== dir || !/^[a-f0-9-]{36}\.json$/u.test(path.basename(file)) ||
        !fs.lstatSync(file).isFile()) return reject('evidence unavailable');
    const data = fs.readFileSync(file, 'utf8');
    if (Buffer.byteLength(data) > 6 * (command.maxBytes + 8192) + 4096 ||
        hash(data) !== evidence.sha256) return reject('evidence unavailable');
    const record = JSON.parse(data);
    const c = request.context;
    if (!store.verify(record) || record.requestId !== request.id || record.item !== c.item ||
        record.backlog !== c.backlog || record.rev !== c.rev || record.check !== c.check ||
        !matchesOutput(record, command, c.rev)) {
      return reject('evidence unavailable');
    }
    if (await assess({ request, record, evidence }) !== true) return reject('evidence does not prove backlog item');
    const current = authority(root, env, run);
    if (current) return reject(current);
    if (!await ownsRequest(request, store, now)) return reject('request is not running');
    if (!openBacklog(root, c.backlog)) return reject('backlog item unavailable');
    // An uncertain callback must not be retried: it might already have ticked.
    // Exclusive creation also prevents two overlapping calls for one request.
    const marker = path.join(dir, `${request.id}.tick`);
    try {
      fs.writeFileSync(marker, `${evidence.sha256}\n`, { flag: 'wx', mode: 0o600, flush: true });
    } catch { return reject('tick already attempted or unavailable'); }
    if (await tick({ backlog: c.backlog, evidence,
      authorize: () => authority(root, env, run) === null && openBacklog(root, c.backlog) }) !== true) {
      return reject('tick unavailable');
    }
    if (!log(env, now, request, 'tick accepted')) return refused('check log unavailable');
    return { result: 'ticked', backlog: c.backlog, evidence };
  } catch { return reject('evidence or tick unavailable'); }
}
