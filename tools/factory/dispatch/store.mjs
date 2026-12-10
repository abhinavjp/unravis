import { execFileSync } from 'node:child_process';
import { createHash, createHmac, randomBytes, randomUUID, timingSafeEqual } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { setTimeout } from 'node:timers/promises';

// Board action and audit records are the board's own log, never factory work: capacity, running-job and start counts ignore them.
export const BOARD_RECORD_KINDS = Object.freeze(['board-action', 'board-audit']);
export const isWorkRequest = (entry) => !BOARD_RECORD_KINDS.includes(entry?.kind);

export const REQUEST_STATUSES = Object.freeze([
  'Waiting for usage', 'Queued', 'Working', 'Needs you', 'Done', 'Failed',
]);

const idle = new Set(['Waiting for usage', 'Queued']);
const terminal = new Set(['Needs you', 'Done', 'Failed']);
const requestIdPattern = /^[a-f0-9]{64}$/u;
const requestId = (key) => createHash('sha256').update(key).digest('hex');
const reclaimLimit = (request) => request.clientRef === null ? 1 : 3;
const defaultRenewalMs = 60_000;
const staleLockMs = 60_000;
const sharingError = (error) => process.platform === 'win32' && ['EPERM', 'EACCES', 'EBUSY'].includes(error.code);

async function retrySharing(run) {
  for (const delay of [10, 25, 50, 0]) {
    try {
      return run();
    } catch (error) {
      if (!delay || !sharingError(error)) throw error;
      await setTimeout(delay);
    }
  }
}

function entries(dir) {
  try {
    return fs.readdirSync(dir);
  } catch (error) {
    if (error.code === 'ENOENT') return [];
    throw error;
  }
}

function removeEmpty(dir) {
  try {
    fs.rmdirSync(dir);
  } catch (error) {
    if (!['ENOENT', 'ENOTEMPTY', 'EEXIST'].includes(error.code) && !sharingError(error)) throw error;
  }
}

function processExists(pid) {
  try {
    process.kill(pid, 0);
    return true;
  } catch (error) {
    if (error.code === 'ESRCH') return false;
    if (error.code === 'EPERM') return true;
    throw error;
  }
}

function tryLock(dir) {
  try {
    fs.mkdirSync(dir);
  } catch (error) {
    if (error.code !== 'EEXIST') throw error;
  }
  const owner = path.join(dir, 'owner');
  const [previous] = entries(owner);
  if (previous) {
    const previousMarker = path.join(owner, previous);
    const stat = fs.lstatSync(previousMarker, { throwIfNoEntry: false });
    const pid = Number(previous.match(/^(\d+)(?:-|$)/u)?.[1]);
    if (stat && Date.now() - stat.mtimeMs <= staleLockMs &&
        Number.isInteger(pid) && pid > 0 && pid <= 0x7fffffff && processExists(pid)) return null;
    fs.rmSync(previousMarker, { force: true });
  }
  removeEmpty(owner);

  // Publish a nonempty owner directory in one rename. A contender can remove
  // a stale owner's unique marker or an empty directory, never a new owner.
  const marker = `${process.pid}-${randomUUID()}`;
  let staged;
  try {
    staged = fs.mkdtempSync(path.join(dir, '.owner-'));
    fs.writeFileSync(path.join(staged, marker), '', { flag: 'wx' });
    fs.renameSync(staged, owner);
    staged = undefined;
  } catch (error) {
    if (['ENOENT', 'EEXIST', 'ENOTEMPTY'].includes(error.code)) return null;
    throw error;
  } finally {
    if (staged) fs.rmSync(staged, { recursive: true, force: true, maxRetries: 3, retryDelay: 10 });
  }
  return () => {
    fs.unlinkSync(path.join(owner, marker));
    removeEmpty(owner);
    removeEmpty(dir);
  };
}

async function writeRequest(file, request) {
  const staged = `${file}.${randomUUID()}.tmp`;
  try {
    const json = JSON.stringify(request, null, 2);
    fs.writeFileSync(staged, `${json}\n`, { flag: 'wx', mode: 0o600, flush: true });
    await retrySharing(() => fs.renameSync(staged, file));
    return JSON.parse(json);
  } finally {
    fs.rmSync(staged, { force: true });
  }
}

function validRequest(request, id) {
  if (request?.id !== id || typeof request.actionKey !== 'string' || requestId(request.actionKey) !== id ||
      !REQUEST_STATUSES.includes(request.status) || !Number.isFinite(Date.parse(request.createdAt)) ||
      !Number.isInteger(request.reclaims) || request.reclaims < 0 || request.reclaims > reclaimLimit(request) ||
      typeof request.consumed !== 'boolean' ||
      (request.clientRef !== null && request.clientRef !== id)) return false;
  if (request.status !== 'Working') return request.lease === null && request.state === null;
  return typeof request.lease?.token === 'string' && Number.isSafeInteger(request.lease.expiresAt) &&
    (request.state === 'running' || request.state === 'submitting' && request.clientRef === id);
}

function readRequest(file, id) {
  let json;
  try {
    json = fs.readFileSync(file, 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') return null;
    throw error;
  }
  try {
    const request = JSON.parse(json);
    if (validRequest(request, id)) return request;
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
  }
  return undefined;
}

function restrictWindowsKey(file) {
  const system = path.join(process.env.SystemRoot || 'C:\\Windows', 'System32');
  const options = { encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] };
  const identity = execFileSync(path.join(system, 'whoami.exe'), ['/user', '/fo', 'csv', '/nh'], options);
  const sid = identity.match(/,"(S-1-[\d-]+)"\s*$/u)?.[1];
  if (!sid) throw new Error('Cannot identify the dispatch key owner');
  execFileSync(path.join(system, 'icacls.exe'), [file, '/inheritance:r', '/grant:r', `*${sid}:F`], options);
}

function isPlainObject(value) {
  if (value === null || typeof value !== 'object' || Array.isArray(value)) return false;
  const prototype = Object.getPrototypeOf(value);
  return prototype === Object.prototype || prototype === null;
}

function canonicalProperty(value, key) {
  const property = Object.getOwnPropertyDescriptor(value, key);
  if (!property?.enumerable || !Object.hasOwn(property, 'value')) {
    throw new TypeError('Dispatch results must contain JSON data properties');
  }
  return canonicalJson(property.value);
}

function canonicalJson(value, omitHmac = false) {
  if (value === null || typeof value === 'string' || typeof value === 'boolean') return JSON.stringify(value);
  if (typeof value === 'number') {
    if (!Number.isFinite(value) || Number.isInteger(value) && !Number.isSafeInteger(value)) {
      throw new TypeError('Dispatch results require finite numbers and safe integers');
    }
    return JSON.stringify(value);
  }
  if (Array.isArray(value) && Object.getPrototypeOf(value) === Array.prototype) {
    if (Reflect.ownKeys(value).length !== value.length + 1) {
      throw new TypeError('Dispatch results require dense JSON arrays without extra properties');
    }
    const items = [];
    for (let index = 0; index < value.length; index++) items.push(canonicalProperty(value, index));
    return `[${items.join(',')}]`;
  }
  if (isPlainObject(value)) {
    const keys = Reflect.ownKeys(value).filter((key) => !omitHmac || key !== 'hmac');
    if (keys.some((key) => typeof key !== 'string')) {
      throw new TypeError('Dispatch results require string property keys');
    }
    keys.sort();
    return `{${keys.map((key) => `${JSON.stringify(key)}:${canonicalProperty(value, key)}`).join(',')}}`;
  }
  throw new TypeError('Dispatch results must contain only JSON values and plain objects');
}

function resultPayload(result) {
  if (!isPlainObject(result)) throw new TypeError('A dispatch result must be a plain object');
  return canonicalJson(result, true);
}

function readKey(file) {
  const key = fs.readFileSync(file);
  if (key.length !== 32) throw new Error('Invalid dispatch key');
  return key;
}

function validateTimeout(timeoutMs) {
  if (!Number.isSafeInteger(timeoutMs) || timeoutMs <= 0) throw new TypeError('A lease requires a positive timeout');
}

function leaseExpiry(time, timeoutMs) {
  const expiresAt = time + timeoutMs;
  if (!Number.isSafeInteger(expiresAt)) throw new RangeError('Invalid lease expiration');
  return expiresAt;
}

export function createStore({ env = process.env, now = Date.now } = {}) {
  function rootFolder() {
    const local = env.LOCALAPPDATA ?? path.join(os.homedir(), 'AppData', 'Local');
    if (typeof local !== 'string' || !path.isAbsolute(local)) {
      throw new TypeError('LOCALAPPDATA must be a non-empty absolute path');
    }
    return path.join(local, 'Unravis', 'factory');
  }

  const requestFolder = () => path.join(rootFolder(), 'requests');
  const keyPath = () => path.join(rootFolder(), 'dispatch.key');

  async function withLock(id, run) {
    const requests = requestFolder();
    fs.mkdirSync(requests, { recursive: true, mode: 0o700 });
    const lock = path.join(requests, `${id}.lock`);
    const deadline = performance.now() + 5000;
    for (;;) {
      let release;
      try {
        release = tryLock(lock);
      } catch (error) {
        // A competing directory can disappear before a sharing error is observed.
        if (!sharingError(error)) throw error;
      }
      if (release) {
        let succeeded = false;
        try {
          const result = await run(path.join(requests, `${id}.json`));
          succeeded = true;
          return result;
        } finally {
          try {
            await retrySharing(release);
          } catch (error) {
            // A cleanup failure must not make the caller repeat a completed operation.
            if (!succeeded) throw error;
          }
        }
      }
      if (performance.now() >= deadline) throw new Error(`Request store lock busy for ${id}`);
      await setTimeout(10);
    }
  }

  async function readLocked(file, id) {
    const request = readRequest(file, id);
    if (request !== undefined) return request;
    const bad = `${file}.bad-${randomUUID()}`;
    await retrySharing(() => fs.renameSync(file, bad));
    return null;
  }

  async function createRequest({ actionKey, kind = null, title = null, promptRef = null, context = null, status = 'Queued' }) {
    if (typeof actionKey !== 'string' || !actionKey.trim()) throw new TypeError('A request requires an action key');
    const id = requestId(actionKey);
    return withLock(id, async (file) => {
      const existing = await readLocked(file, id);
      if (existing) return existing;
      if (!idle.has(status)) throw new TypeError('Invalid initial request status');
      return writeRequest(file, {
        id, actionKey, kind, title, promptRef, context, createdAt: new Date(now()).toISOString(), status,
        result: null, lease: null, reclaims: 0, state: null, clientRef: null, jobId: null, consumed: false,
      });
    });
  }

  async function getRequest(id) {
    if (typeof id !== 'string' || !requestIdPattern.test(id)) return null;
    const request = readRequest(path.join(requestFolder(), `${id}.json`), id);
    return request === undefined ? withLock(id, (file) => readLocked(file, id)) : request;
  }

  async function listRequests() {
    const files = entries(requestFolder()).filter((file) => file.endsWith('.json')).sort();
    const records = await Promise.all(files.map((file) => getRequest(file.slice(0, -5))));
    return records.filter(Boolean);
  }

  async function findByClientRef(ref) {
    const request = await getRequest(ref);
    return request?.clientRef === ref ? request : null;
  }

  async function changeRequest(id, change) {
    if (typeof id !== 'string' || !requestIdPattern.test(id)) return null;
    return withLock(id, async (file) => {
      const request = await readLocked(file, id);
      const next = request && change(request);
      return next ? writeRequest(file, next) : null;
    });
  }

  const ownsLease = (request, token, time = now()) => request.status === 'Working' && typeof token === 'string' &&
    request.lease?.token === token && request.lease.expiresAt > time;

  async function claim(id, timeoutMs) {
    validateTimeout(timeoutMs);
    const request = await changeRequest(id, (current) => {
      const time = now();
      const expired = current.status === 'Working' && current.lease?.expiresAt <= time;
      if (expired && (current.consumed || current.reclaims >= reclaimLimit(current))) {
        const reason = current.consumed ? 'lease expired after attestation consumed' : 'Lease expired after retry';
        return { ...current, status: 'Failed', state: null, lease: null, result: { reason } };
      }
      if (current.consumed || (current.status !== 'Queued' && !expired)) return null;
      return {
        ...current, status: 'Working', state: current.state ?? 'running',
        lease: { token: randomUUID(), expiresAt: leaseExpiry(time, timeoutMs) },
        reclaims: current.reclaims + Number(expired),
      };
    });
    return request?.lease ? request : null;
  }

  async function renew(id, token, timeoutMs = defaultRenewalMs) {
    validateTimeout(timeoutMs);
    const request = await changeRequest(id, (current) => {
      const time = now();
      if (!ownsLease(current, token, time)) return null;
      const expiresAt = Math.max(current.lease.expiresAt, leaseExpiry(time, timeoutMs));
      return { ...current, lease: { ...current.lease, expiresAt } };
    });
    return request?.lease.expiresAt ?? null;
  }

  // Only the caller that persists this transition may submit the job. On
  // restart, a submitting request must be reconciled by clientRef instead.
  async function markSubmitting(id, token) {
    return changeRequest(id, (request) => ownsLease(request, token) && !request.consumed && !request.clientRef &&
      { ...request, state: 'submitting', clientRef: id });
  }

  async function recordSubmission(id, token, jobId) {
    if (!(typeof jobId === 'string' && jobId.trim()) && !Number.isSafeInteger(jobId)) {
      throw new TypeError('A submission requires a job id');
    }
    return changeRequest(id, (request) => ownsLease(request, token) && request.state === 'submitting' &&
      { ...request, state: 'running', jobId: String(jobId) });
  }

  async function setStatus(id, status, { token, result = null } = {}) {
    if (!idle.has(status) && !terminal.has(status)) throw new TypeError('Invalid request status transition');
    return changeRequest(id, (request) => {
      if (idle.has(status) && idle.has(request.status) || terminal.has(status) && ownsLease(request, token)) {
        return { ...request, status, state: null, lease: null, result };
      }
      return null;
    });
  }

  async function markConsumed(id) {
    const request = await changeRequest(id, (current) => current.state === 'running' && !current.consumed &&
      { ...current, consumed: true });
    return Boolean(request);
  }

  function ensureKeyFile(keyFile) {
    if (fs.existsSync(keyFile)) return;
    fs.mkdirSync(path.dirname(keyFile), { recursive: true, mode: 0o700 });
    const staged = `${keyFile}.${randomUUID()}.tmp`;
    try {
      fs.writeFileSync(staged, '', { flag: 'wx', mode: 0o600 });
      if (process.platform === 'win32') restrictWindowsKey(staged);
      fs.writeFileSync(staged, randomBytes(32), { flag: 'r+', flush: true });
      try {
        fs.linkSync(staged, keyFile);
      } catch (error) {
        if (error.code !== 'EEXIST') throw error;
      }
    } finally {
      fs.rmSync(staged, { force: true });
    }
  }

  function ensureKey() {
    ensureKeyFile(keyPath());
  }

  function sign(result) {
    const payload = resultPayload(result);
    const keyFile = keyPath();
    ensureKeyFile(keyFile);
    return createHmac('sha256', readKey(keyFile)).update(payload).digest('hex');
  }

  function verify(result) {
    try {
      const hmac = Object.getOwnPropertyDescriptor(result, 'hmac')?.value;
      if (typeof hmac !== 'string' || !/^[a-f0-9]{64}$/iu.test(hmac)) return false;
      const payload = resultPayload(result);
      const expected = createHmac('sha256', readKey(keyPath())).update(payload).digest();
      const supplied = Buffer.from(hmac, 'hex');
      return supplied.length === expected.length && timingSafeEqual(supplied, expected);
    } catch {
      return false;
    }
  }

  return {
    createRequest, getRequest, listRequests, findByClientRef, claim, renew, markSubmitting, recordSubmission,
    setStatus, markConsumed, ensureKey, sign, verify,
  };
}

export const {
  createRequest, getRequest, listRequests, findByClientRef, claim, renew, markSubmitting, recordSubmission,
  setStatus, markConsumed, ensureKey, sign, verify,
} = createStore();
