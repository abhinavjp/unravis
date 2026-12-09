// Read-only audit of the request store and dispatcher start journal.
// Usage: node tools/factory/dispatch/lint-causes.mjs [factory directory]
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const causes = new Set(['request', 'decision', 'failed-gate', 'pull-request', 'batch-threshold']);
const statuses = new Set(['Waiting for usage', 'Queued', 'Working', 'Needs you', 'Done', 'Failed']);
const idPattern = /^[a-f0-9]{64}$/u;
const text = (value) => typeof value === 'string' && Boolean(value.trim());
const requestId = (key) => createHash('sha256').update(key).digest('hex');

function validRequest(request) {
  if (!idPattern.test(request?.id ?? '') || !text(request.actionKey) || requestId(request.actionKey) !== request.id ||
      !text(request.kind) || !statuses.has(request.status) || !Number.isFinite(Date.parse(request.createdAt)) ||
      !Number.isInteger(request.reclaims) || request.reclaims < 0 ||
      request.reclaims > (request.clientRef === null ? 1 : 3) || typeof request.consumed !== 'boolean' ||
      !(request.clientRef === null || request.clientRef === request.id) ||
      !(request.jobId === null || text(request.jobId) && request.clientRef === request.id)) return false;
  if (request.status !== 'Working') return request.lease === null && request.state === null;
  return text(request.lease?.token) && Number.isSafeInteger(request.lease.expiresAt) &&
    (request.state === 'running' || request.state === 'submitting' && request.clientRef === request.id);
}

// Starts contain no cause: bind each journal entry to its durable request.
// Check queued requests too, so an invalid cause cannot be hidden by status.
export function lintCauses(requests, starts) {
  const errors = [];
  if (!Array.isArray(requests) || !Array.isArray(starts)) {
    return { ok: false, errors: ['request or start history is unknown'] };
  }
  const byId = new Map();
  for (const [index, request] of requests.entries()) {
    if (!validRequest(request) || byId.has(request.id)) {
      errors.push(`request ${index}: invalid or duplicate request`);
      continue;
    }
    byId.set(request.id, request);
    const cause = request.context?.cause;
    if (!causes.has(cause?.kind)) errors.push(`request ${index}: missing or disallowed cause`);
    if (!text(cause?.evidence) || /^(?:unknown|n\/a|none|pending)$/iu.test(cause.evidence.trim())) {
      errors.push(`request ${index}: cause evidence is unknown`);
    }
  }
  const started = new Set();
  for (const [index, start] of starts.entries()) {
    if (!idPattern.test(start?.id ?? '') || !text(start.actionKey) || !text(start.kind) ||
        !text(start.context?.item) || !Number.isSafeInteger(start.startedAt)) {
      errors.push(`start ${index}: invalid journal entry`);
      continue;
    }
    const request = byId.get(start.id);
    if (!request || start.actionKey !== request.actionKey || start.kind !== request.kind ||
        start.context.item !== request.context?.item) {
      errors.push(`start ${index}: request binding is unknown`);
      continue;
    }
    started.add(start.id);
  }
  for (const [index, request] of requests.entries()) {
    if (request?.clientRef && (request.clientRef !== request.id || !started.has(request.id))) {
      errors.push(`request ${index}: start history is unknown`);
    }
  }
  return { ok: errors.length === 0, errors };
}

export function lintRequestLog({ dir } = {}) {
  if (dir === undefined) {
    const local = process.env.LOCALAPPDATA ?? path.join(os.homedir(), 'AppData', 'Local');
    if (typeof local !== 'string' || !path.isAbsolute(local)) return { ok: false, errors: ['local directory is unknown'] };
    dir = path.join(local, 'Unravis', 'factory');
  }
  if (typeof dir !== 'string' || !path.isAbsolute(dir)) return { ok: false, errors: ['factory directory is unknown'] };
  try {
    const folder = path.join(dir, 'requests');
    const names = fs.readdirSync(folder).sort();
    if (names.some((name) => name.includes('.json.bad-'))) throw new Error('quarantined request');
    const requests = names.filter((name) => name.endsWith('.json')).map((name) => {
      const entry = JSON.parse(fs.readFileSync(path.join(folder, name), 'utf8'));
      if (!idPattern.test(name.slice(0, -5)) || entry?.id !== name.slice(0, -5)) throw new Error('invalid request file');
      return entry;
    });
    const starts = fs.readFileSync(path.join(dir, 'dispatch-starts.jsonl'), 'utf8')
      .split(/\r?\n/u).filter((line) => line.trim()).map((line) => JSON.parse(line));
    return lintCauses(requests, starts);
  } catch {
    return { ok: false, errors: ['request or start history is unreadable'] };
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const args = process.argv.slice(2);
  if (args.length > 1 || args.some((arg) => arg.startsWith('-'))) {
    process.stderr.write('usage: lint-causes.mjs [factory directory]\n');
    process.exitCode = 2;
  } else {
    const result = lintRequestLog({ dir: args.length ? path.resolve(args[0]) : undefined });
    if (result.ok) process.stdout.write('lint: causes OK\n');
    else {
      for (const error of result.errors) process.stderr.write(`lint: ${error}\n`);
      process.exitCode = 1;
    }
  }
}
