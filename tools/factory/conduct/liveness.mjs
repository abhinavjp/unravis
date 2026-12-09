import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { isPaused, runCommand } from '../lib/control.mjs';
import { createStatuses } from '../lib/statuses.mjs';

const maxBytes = 8192;
const bucketMs = 10 * 60 * 1000;
const shaPattern = /^(?:[a-f0-9]{40}|[a-f0-9]{64})$/u;

function localFile(env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  return path.join(local, 'Unravis', 'factory', 'liveness.json');
}

function readPrevious(file) {
  let fd;
  try {
    if (!fs.lstatSync(file).isFile()) return null;
    fd = fs.openSync(file, 'r');
    const stat = fs.fstatSync(fd);
    if (!stat.isFile() || stat.size > maxBytes) return null;
    const data = Buffer.alloc(maxBytes + 1);
    const length = fs.readSync(fd, data, 0, data.length, 0);
    if (length > maxBytes) return null;
    const value = JSON.parse(data.toString('utf8', 0, length));
    if (value?.schema !== 1 || typeof value.passAt !== 'string' || !Number.isFinite(Date.parse(value.passAt)) ||
        !(value.lastSuccessfulAt === null || typeof value.lastSuccessfulAt === 'string' &&
          Number.isFinite(Date.parse(value.lastSuccessfulAt))) ||
        !(value.status === 'written' && value.lastSuccessfulAt !== null &&
          ['success', 'failure'].includes(value.state) && typeof value.paused === 'boolean' ||
          value.status === 'unknown' && typeof value.reason === 'string' &&
          typeof value.since === 'string' && Number.isFinite(Date.parse(value.since)))) return null;
    return value;
  } catch {
    return null;
  } finally {
    if (fd !== undefined) fs.closeSync(fd);
  }
}

function writeRecord(file, record) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const dir = fs.mkdtempSync(path.join(path.dirname(file), '.liveness-'));
  const tmp = path.join(dir, 'record.tmp');
  try {
    fs.writeFileSync(tmp, `${JSON.stringify(record, null, 2)}\n`, { flag: 'wx', mode: 0o600, flush: true });
    fs.renameSync(tmp, file);
  } finally {
    fs.rmSync(tmp, { force: true });
    fs.rmdirSync(dir);
  }
}

function developHead(root, run) {
  try {
    // Resolve the remote head, not a possibly stale local origin/develop.
    const response = run('gh', ['api', 'repos/{owner}/{repo}/commits/develop',
      '--jq', '{sha: .sha, html_url: .html_url}'], root);
    if (response.error || response.status !== 0 || typeof response.stdout !== 'string' ||
        Buffer.byteLength(response.stdout) > 1024 * 1024) return null;
    const commit = JSON.parse(response.stdout);
    if (!shaPattern.test(commit?.sha)) return null;
    const url = new URL(commit.html_url);
    if (url.protocol !== 'https:' || url.username || url.password || url.search || url.hash ||
        !url.pathname.endsWith(`/commit/${commit.sha}`)) return null;
    return { sha: commit.sha, url: url.href };
  } catch {
    return null;
  }
}

const age = (at, previous) => {
  const time = Date.parse(previous);
  return Number.isFinite(time) && time <= at ? Math.floor((at - time) / 1000) : null;
};

export function readLiveness({ now = Date.now, file, env = process.env, maxAgeMs = 30 * 60 * 1000 } = {}) {
  const unknown = { state: 'unknown', ageSeconds: null, passAt: null };
  const at = now();
  if (!Number.isFinite(at) || !Number.isFinite(maxAgeMs) || maxAgeMs < 0) return unknown;
  let record;
  try { record = readPrevious(file ?? localFile(env)); } catch { return unknown; }
  if (!record) return unknown;
  const pass = Date.parse(record.passAt);
  const success = record.lastSuccessfulAt === null ? NaN : Date.parse(record.lastSuccessfulAt);
  if (!Number.isFinite(success) || pass > at + 60_000 || success > at + 60_000 || success > pass + 60_000) {
    return { ...unknown, passAt: record.passAt };
  }
  const elapsed = Math.max(0, at - success);
  return { state: elapsed > maxAgeMs ? 'stale' : 'alive',
    ageSeconds: Math.floor(elapsed / 1000), passAt: record.passAt };
}

// Called once per pass by the conductor integration. The file records attempts
// separately from successful publications, so a failed write never looks alive.
export function recordLiveness({ root = process.cwd(), env = process.env, run = runCommand,
  now = Date.now, failureReason = null } = {}) {
  const at = now();
  if (!Number.isFinite(at) || !Number.isFinite(new Date(at).getTime())) return { result: 'unknown', reason: 'invalid clock' };
  let file;
  try { file = localFile(env); } catch { return { result: 'unknown', reason: 'local directory unavailable' }; }
  const previous = readPrevious(file);
  const passAt = new Date(at).toISOString();
  const ageSeconds = age(at, previous?.passAt);
  const heartbeatAgeSeconds = age(at, previous?.lastSuccessfulAt);
  const failure = typeof failureReason === 'string' && failureReason.trim()
    ? failureReason.replace(/[^A-Za-z0-9 .:_/-]/gu, '').trim().slice(0, 200) : null;
  const description = failure ?? (ageSeconds === null ? 'last pass unknown' : `last pass ${ageSeconds}s ago`);
  let outcome = { result: 'unknown', reason: 'develop head unavailable' };
  const head = developHead(root, run);
  const bucket = Math.floor(at / bucketMs);
  const state = failureReason && typeof failureReason === 'string' && failureReason.trim() ? 'failure' : 'success';
  let lastStatus = previous?.lastStatus;
  if (head) {
    const url = `${head.url}#factory-conductor-${bucket}`;
    try {
      if (lastStatus?.sha === head.sha && lastStatus.bucket === bucket && lastStatus.state === state) {
        outcome = { result: 'unchanged' };
      } else {
        // Reuse the reader's response when setStatus checks the same SHA.
        let cached;
        const statusesPath = `repos/{owner}/{repo}/commits/${head.sha}/statuses?per_page=100`;
        const cachedRun = (command, args, cwd) => {
          if (command === 'gh' && args[0] === 'api' && args[1] === statusesPath) {
            cached ??= run(command, args, cwd);
            return cached;
          }
          return run(command, args, cwd);
        };
        const client = createStatuses({ root, run: cachedRun, env });
        const current = client.getStatuses(head.sha);
        if (current.result !== 'ok') outcome = current;
        else {
          const status = current.statuses.find((entry) => entry.context === 'factory/conductor');
          outcome = status?.state === state && status.target_url === url
            ? { result: 'unchanged' }
            : client.setStatus(head.sha, 'conductor', state, description, url);
        }
      }
    } catch {
      outcome = { result: 'unknown', reason: 'could not write commit status' };
    }
  }
  const written = outcome.result === 'written' || outcome.result === 'unchanged';
  if (written) lastStatus = { sha: head.sha, bucket, state };
  const record = {
    schema: 1, passAt, ageSeconds, heartbeatAgeSeconds,
    lastSuccessfulAt: outcome.result === 'written' || (written && !previous?.lastSuccessfulAt)
      ? passAt : previous?.lastSuccessfulAt ?? null,
    ...(lastStatus ? { lastStatus } : {}),
    status: written ? 'written' : 'unknown',
    ...(written ? { state, paused: isPaused(env) }
      : { reason: outcome.reason ?? 'commit status not written',
        since: previous?.status === 'unknown' && Number.isFinite(Date.parse(previous.since)) ? previous.since : passAt }),
  };
  try {
    writeRecord(file, record);
  } catch {
    return { ...record, status: 'unknown', result: 'unknown', reason: 'liveness record unavailable', since: passAt };
  }
  return { ...record, result: written ? outcome.result : record.status };
}
