import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { randomUUID } from 'node:crypto';
import { isPaused, runCommand } from '../lib/control.mjs';
import { createStatuses } from '../lib/statuses.mjs';

const maxBytes = 8192;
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
    if (value?.schema !== 1 || !Number.isFinite(Date.parse(value.passAt)) ||
        !(value.lastSuccessfulAt === null || Number.isFinite(Date.parse(value.lastSuccessfulAt)))) return null;
    return value;
  } catch {
    return null;
  } finally {
    if (fd !== undefined) fs.closeSync(fd);
  }
}

function writeRecord(file, record) {
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const tmp = `${file}.${randomUUID()}.tmp`;
  try {
    fs.writeFileSync(tmp, `${JSON.stringify(record, null, 2)}\n`, { flag: 'wx', mode: 0o600, flush: true });
    fs.renameSync(tmp, file);
  } finally {
    fs.rmSync(tmp, { force: true });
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
    ? Array.from(failureReason.replace(/[\u0000-\u001f\u007f]/gu, ' ').trim()).slice(0, 110).join('') : null;
  const description = failure ?? (ageSeconds === null ? 'last pass unknown' : `last pass ${ageSeconds}s ago`);
  let outcome = { result: 'unknown', reason: 'develop head unavailable' };
  const head = developHead(root, run);
  if (head) {
    // The statuses writer deduplicates identical writes, including the fixed
    // "paused" description. A unique fragment keeps the real commit link while
    // ensuring GitHub receives a fresh status on every pass.
    const url = `${head.url}#factory-conductor-${randomUUID()}`;
    try {
      outcome = createStatuses({ root, run, env }).setStatus(head.sha, 'conductor',
        failure ? 'failure' : 'success', description, url);
    } catch {
      outcome = { result: 'unknown', reason: 'could not write commit status' };
    }
  }
  const written = outcome.result === 'written';
  const record = {
    schema: 1, passAt, ageSeconds, heartbeatAgeSeconds,
    lastSuccessfulAt: written ? passAt : previous?.lastSuccessfulAt ?? null,
    status: written ? 'written' : 'unknown',
    ...(written ? { state: failure ? 'failure' : 'success', paused: isPaused(env) }
      : { reason: outcome.reason ?? 'commit status not written',
        since: previous?.status === 'unknown' && Number.isFinite(Date.parse(previous.since)) ? previous.since : passAt }),
  };
  try {
    writeRecord(file, record);
  } catch {
    return { ...record, status: 'unknown', result: 'unknown', reason: 'liveness record unavailable', since: passAt };
  }
  return { ...record, result: record.status };
}
