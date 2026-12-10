// Read-only audit of the request store and dispatcher start journal.
// Usage: node tools/factory/dispatch/lint-causes.mjs [factory directory]
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { causeKinds } from './dispatch.mjs';

const statuses = new Set(['Waiting for usage', 'Queued', 'Working', 'Needs you', 'Done', 'Failed']);
const idPattern = /^[a-f0-9]{64}$/u;
const text = (value) => typeof value === 'string' && Boolean(value.trim());
const requestId = (key) => createHash('sha256').update(key).digest('hex');
const timerWords = /cron|timer|every|interval|poll|sleep|retry|schedule|wake|wait\s+for/iu;

function eventUrl(evidence, pullOnly = false) {
  for (const match of evidence.matchAll(/https?:\/\/[^\s<>"']+/giu)) {
    try {
      const url = new URL(match[0].replace(/[.,;!?)]*$/u, ''));
      if (url.username || url.password) continue;
      if (pullOnly) {
        if (url.hostname.toLowerCase() === 'github.com' &&
            /^\/[^/]+\/[^/]+\/pull\/\d+\/?$/u.test(url.pathname)) return true;
      } else if (/^\/(?:[^/]+\/)*(?:issues|pull|pulls|merge_requests)\/\d+\/?$/iu.test(url.pathname) ||
                 /^\/browse\/[A-Z][A-Z0-9]+-\d+\/?$/iu.test(url.pathname)) return true;
    } catch {
      // A malformed URL is not evidence.
    }
  }
  return false;
}

function validEvidence(cause) {
  const evidence = cause?.evidence;
  if (!text(evidence) || timerWords.test(evidence)) return false;
  switch (cause.kind) {
    case 'request':
      return /(?<![A-Za-z0-9])(?:BL-\d+|TSK-\d+\.\d+)(?![A-Za-z0-9]|\.\d)/iu.test(evidence) || eventUrl(evidence);
    case 'decision':
      return /(?<![A-Za-z0-9])(?:R\d+|D-\d+)(?![A-Za-z0-9])/iu.test(evidence);
    case 'failed-gate': {
      const sha = /(?<![A-Za-z0-9])[a-f0-9]{7,40}(?![A-Za-z0-9])/iu.exec(evidence);
      return Boolean(sha && /(?<![A-Za-z0-9_-])[A-Za-z][A-Za-z0-9_-]*(?![A-Za-z0-9_-])/u
        .test(evidence.slice(0, sha.index) + ' ' + evidence.slice(sha.index + sha[0].length)));
    }
    case 'pull-request':
      return /(?<![A-Za-z0-9_.-])[A-Za-z0-9_.-]+\/[A-Za-z0-9_.-]+#\d+(?![A-Za-z0-9])/u.test(evidence) ||
        eventUrl(evidence, true);
    case 'batch-threshold':
      return /(?<![A-Za-z0-9])batch:\d+(?![A-Za-z0-9])/iu.test(evidence);
    default:
      return false;
  }
}

function validTimestamp(value) {
  if (typeof value !== 'string') return false;
  const match = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.\d+)?(Z|[+-]\d{2}:\d{2})$/u.exec(value);
  if (!match || !Number.isFinite(Date.parse(value))) return false;
  const [, year, month, day, hour, minute, second, zone] = match;
  const leap = Number(year) % 4 === 0 && (Number(year) % 100 !== 0 || Number(year) % 400 === 0);
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  return Number(month) >= 1 && Number(month) <= 12 && Number(day) >= 1 && Number(day) <= days[Number(month) - 1] &&
    Number(hour) <= 23 && Number(minute) <= 59 && Number(second) <= 59 &&
    (zone === 'Z' || Number(zone.slice(1, 3)) <= 23 && Number(zone.slice(4, 6)) <= 59);
}

function readOrEmpty(file, read, empty) {
  try {
    return read(file);
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
    // A dangling symlink, including a parent, is not a missing history.
    let probe = file;
    while (true) {
      try {
        fs.lstatSync(probe);
      } catch (statError) {
        if (statError.code !== 'ENOENT') throw statError;
        const parent = path.dirname(probe);
        if (parent === probe) throw error;
        probe = parent;
        continue;
      }
      if (probe === file || !fs.statSync(probe).isDirectory()) throw error;
      return empty;
    }
  }
}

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
    if (!causeKinds.has(cause?.kind)) errors.push(`request ${index}: missing or disallowed cause`);
    if (!validEvidence(cause)) {
      errors.push(`request ${index}: cause evidence is invalid or unknown`);
    }
    if (request.status === 'Waiting for usage' &&
        (!validTimestamp(request.context?.waitUntil) || !text(request.context?.waitAction) ||
         /^(?:unknown|n\/a|none|pending)$/iu.test(request.context.waitAction.trim()))) {
      errors.push(`request ${index}: usage wait reset or action reference is unknown`);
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
    const names = readOrEmpty(folder, (file) => fs.readdirSync(file), []).sort();
    if (names.some((name) => name.includes('.json.bad-'))) throw new Error('quarantined request');
    const requests = names.filter((name) => name.endsWith('.json')).map((name) => {
      const entry = JSON.parse(fs.readFileSync(path.join(folder, name), 'utf8'));
      if (!idPattern.test(name.slice(0, -5)) || entry?.id !== name.slice(0, -5)) throw new Error('invalid request file');
      return entry;
    });
    const starts = readOrEmpty(path.join(dir, 'dispatch-starts.jsonl'), (file) => fs.readFileSync(file, 'utf8'), '')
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
