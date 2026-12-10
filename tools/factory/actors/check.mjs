import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash, randomUUID } from 'node:crypto';
import { createStore } from '../dispatch/store.mjs';
import { effectiveLevel, isPaused, runCommand } from '../lib/control.mjs';

const hex64 = (value) => typeof value === 'string' && /^[a-f0-9]{64}$/u.test(value);
const rev = (value) => typeof value === 'string' && /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u.test(value);
const backlogId = (value) => typeof value === 'string' && /^BL-0*[1-9][0-9]*[a-z]?$/u.test(value);
const hash = (value) => createHash('sha256').update(value).digest('hex');
const refused = (reason) => ({ result: 'refused', reason });

function directory(env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('invalid local directory');
  return path.join(local, 'Unravis', 'factory', 'checks');
}

function authority(root, env, run) {
  if (isPaused(env)) return 'paused';
  if (effectiveLevel({ root, run }) < 2) return 'effective autonomy below level 2';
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
    const matches = list.commands.filter((entry) => entry?.check === check &&
      typeof entry.command === 'string' && /^[a-zA-Z0-9._-]+$/u.test(entry.command) &&
      Array.isArray(entry.args) && entry.args.every((arg) => typeof arg === 'string' && !/[\0\r\n]/u.test(arg)));
    return matches.length === 1 ? matches[0] : null;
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
  const spec = Object.freeze({ command: command.command, args: Object.freeze([...command.args]), cwd: path.resolve(root),
    shell: false, readOnly: true, writeTools: false });
  try {
    if (await transport.canEnforce(spec) !== true) return reject('PC transport cannot enforce read-only check');
    const current = authority(root, env, run);
    if (current) return reject(current);
    if (!log(env, now, request, 'started')) return refused('check log unavailable');
    const output = await transport.run({ ...spec, args: [...spec.args],
      authorize: () => authority(root, env, run) === null });
    const after = authority(root, env, run);
    if (after) return reject(after);
    // The sole allowed check returns the requested revision, not a mere exit 0.
    if (!output || output.status !== 0 || typeof output.stdout !== 'string' || output.stdout.length > 128 ||
        output.stdout.trim() !== request.context.rev || typeof output.stderr !== 'string' ||
        output.stderr !== '') return reject('check failed or output unknown');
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
    if (!validRequest(request) || !allowed(request.context.check) || !openBacklog(root, request.context.backlog) ||
        typeof assess !== 'function' || typeof tick !== 'function' || !hex64(evidence?.sha256) ||
        typeof evidence?.path !== 'string') return reject('evidence unavailable');
    if (!await ownsRequest(request, store, now)) return reject('request is not running');
    const dir = directory(env);
    const file = path.resolve(evidence.path);
    if (path.dirname(file) !== dir || !/^[a-f0-9-]{36}\.json$/u.test(path.basename(file)) ||
        !fs.lstatSync(file).isFile()) return reject('evidence unavailable');
    const data = fs.readFileSync(file, 'utf8');
    if (Buffer.byteLength(data) > 16384 || hash(data) !== evidence.sha256) return reject('evidence unavailable');
    const record = JSON.parse(data);
    const c = request.context;
    if (!store.verify(record) || record.requestId !== request.id || record.item !== c.item ||
        record.backlog !== c.backlog || record.rev !== c.rev || record.check !== c.check ||
        record.status !== 0 || typeof record.stdout !== 'string' || record.stdout.trim() !== c.rev) {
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
