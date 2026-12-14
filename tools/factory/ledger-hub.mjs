#!/usr/bin/env node
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { FactoryError, findRoot, nonempty, parseArgs, parseJson, requireAllowed, requireValid } from './lib/cli-util.mjs';
import { addEntry, readLedger, validateEntry } from './lib/ledger.mjs';

const OPTIONS = {
  task: 'value', outcome: 'value', 'first-pass': 'value', item: 'value', 'task-type': 'value',
  'verify-minutes': 'value', 'verify-tokens': 'value', note: 'value', 'dry-run': 'flag', 'job-file': 'value',
};
const USAGE = 'Usage: ledger-hub.mjs <jobId> --task "<text>" --outcome accepted|rejected|reworked|abandoned|pending '
  + '[--first-pass yes|no] [--item X] [--task-type T] [--verify-minutes N] [--verify-tokens N] [--note "<text>"] '
  + '[--dry-run] [--root R] [--job-file <json>]';

export function parseEnvFile(text) {
  const out = {};
  for (const raw of text.split(/\r?\n/u)) {
    const line = raw.trim();
    if (!line || line.startsWith('#')) continue;
    const eq = line.indexOf('=');
    if (eq < 1) continue;
    let value = line.slice(eq + 1).trim();
    if (value.length >= 2 && (value[0] === '"' || value[0] === "'") && value.at(-1) === value[0]) value = value.slice(1, -1);
    out[line.slice(0, eq).trim().replace(/^export\s+/u, '')] = value;
  }
  return out;
}

function readCredentials(env = process.env) {
  const file = env.HUB_ENV || path.join(os.homedir(), '.fjsecrets', 'cloud_hub.env');
  let text;
  try {
    text = fs.readFileSync(file, 'utf8');
  } catch (error) {
    throw new FactoryError(`Cannot read hub credentials file (${error.code ?? 'error'}): ${file}`);
  }
  const values = parseEnvFile(text);
  requireValid(nonempty(values.CLOUD_HUB_URL) && nonempty(values.CLOUD_HUB_TOKEN),
    `Hub credentials file lacks CLOUD_HUB_URL or CLOUD_HUB_TOKEN: ${file}`);
  return { url: values.CLOUD_HUB_URL.replace(/\/+$/u, ''), token: values.CLOUD_HUB_TOKEN };
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function fetchRecord(jobId, env = process.env) {
  const { url, token } = readCredentials(env);
  const base = Number(env.HUB_RETRY_MS) >= 0 && env.HUB_RETRY_MS !== undefined && env.HUB_RETRY_MS !== '' ? Number(env.HUB_RETRY_MS) : 3000;
  const target = `${url}/api/jobs/${encodeURIComponent(jobId)}`;
  for (let attempt = 1; ; attempt++) {
    let response;
    try {
      response = await fetch(target, {
        headers: { Authorization: `Bearer ${token}`, 'User-Agent': 'ClaudeCodeHubClient/1.0' },
        signal: AbortSignal.timeout(30000),
      });
    } catch (error) {
      throw new FactoryError(`Hub request failed: ${error.cause?.code ?? error.name}`, 1);
    }
    if ([502, 503, 504].includes(response.status) && attempt <= 4) {
      await sleep(base * attempt);
      continue;
    }
    requireAllowed(response.ok, `Hub returned HTTP ${response.status} for job ${jobId}`);
    return parseJson(await response.text(), 'Hub response');
  }
}

const num = (value) => (typeof value === 'number' && Number.isFinite(value) && value >= 0 ? Math.round(value) : null);
const str = (value) => (typeof value === 'string' && value !== '' ? value : null);

export function buildEntry(jobId, record, values, now = new Date()) {
  requireValid(record !== null && typeof record === 'object' && !Array.isArray(record), 'Job record must be a JSON object');
  const finished = typeof record.finished === 'number' && Number.isFinite(record.finished) ? record.finished : null;
  const started = typeof record.started === 'number' && Number.isFinite(record.started) ? record.started : null;
  const when = finished === null ? now : new Date(finished * 1000);
  requireValid(Number.isFinite(when.valueOf()), 'Job record has an invalid finished time');
  const at = when.toISOString();

  let model = str(record.model);
  let effort = null;
  const suffix = model && /^(.+)-(medium|low|high)$/u.exec(model);
  if (suffix) [, model, effort] = suffix;

  const status = str(record.status);
  let notes = `Hub job ${jobId}.`;
  if (values.note) notes += ` ${values.note}`;
  if (status !== 'done') {
    notes += ` Hub status: ${status ?? 'unknown'}; error: ${String(record.error ?? 'none').slice(0, 120)}`;
  }

  const firstPass = values['first-pass'];
  return {
    id: `${at.slice(0, 10)}-hub-${jobId}`,
    at,
    item: values.item ?? null,
    task: values.task,
    taskType: values['task-type'] ?? 'implement',
    harness: 'hub',
    lane: str(record.lane),
    model,
    effort,
    outcome: values.outcome,
    firstPassAccepted: firstPass === undefined ? null : firstPass === 'yes',
    // The hub records neither scope checks nor, on older records, retries: unobserved stays null.
    scopeViolations: null,
    retries: num(record.retry_count),
    elapsedSeconds: finished !== null && started !== null && finished >= started ? Math.round(finished - started) : null,
    tokensIn: num(record.tokens_in),
    tokensOut: num(record.tokens_out),
    tokensCached: num(record.tokens_cached),
    tokensTotal: null,
    costUsd: null,
    costBasis: null,
    claudeVerifyMinutes: values['verify-minutes'] === undefined ? null : Number(values['verify-minutes']),
    claudeVerifyTokens: values['verify-tokens'] === undefined ? null : Number(values['verify-tokens']),
    notes,
  };
}

export async function main(args, env = process.env) {
  const { positionals: [jobId], values } = parseArgs(args, OPTIONS, [1]);
  requireValid(/^[A-Za-z0-9_-]+$/u.test(jobId), 'jobId may contain only letters, digits, - and _');
  requireValid(nonempty(values.task), '--task is required');
  requireValid(['accepted', 'rejected', 'reworked', 'abandoned', 'pending'].includes(values.outcome),
    '--outcome is required: accepted|rejected|reworked|abandoned|pending');
  if (values['first-pass'] !== undefined) requireValid(['yes', 'no'].includes(values['first-pass']), '--first-pass must be yes or no');
  if (values['task-type'] !== undefined) {
    requireValid(['implement', 'review', 'analysis', 'probe', 'other'].includes(values['task-type']), 'Invalid --task-type');
  }
  for (const key of ['verify-minutes', 'verify-tokens']) {
    if (values[key] === undefined) continue;
    const n = Number(values[key]);
    requireValid(values[key].trim() !== '' && Number.isFinite(n) && n >= 0, `--${key} must be a nonnegative number`);
    if (key === 'verify-tokens') requireValid(Number.isInteger(n), '--verify-tokens must be an integer');
  }
  const root = findRoot(values.root);

  let record;
  if (values['job-file'] !== undefined) {
    let text;
    try {
      text = fs.readFileSync(values['job-file'], 'utf8');
    } catch (error) {
      throw new FactoryError(`Cannot read --job-file: ${error.code ?? 'error'}`);
    }
    record = parseJson(text, 'Job file');
  } else {
    record = await fetchRecord(jobId, env);
  }

  const entry = validateEntry(buildEntry(jobId, record, values));
  const unfinished = ['queued', 'running'].includes(record.status);
  requireAllowed(!unfinished || ['abandoned', 'pending'].includes(values.outcome),
    `Job ${jobId} is ${record.status}, not finished; use --outcome abandoned or pending`);
  requireAllowed(!readLedger(root).some(({ id }) => id === entry.id), `Duplicate id ${JSON.stringify(entry.id)}: already in ledger`);

  if (values['dry-run']) {
    console.log(JSON.stringify(entry, null, 2));
  } else {
    console.log(addEntry(root, entry));
  }
  return 0;
}

if (process.argv[1] && fs.realpathSync(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    process.exitCode = await main(process.argv.slice(2));
  } catch (error) {
    if (!(error instanceof FactoryError)) throw error;
    console.error(`ledger-hub: ${error.message}`);
    if (error.code === 2) console.error(USAGE);
    process.exitCode = error.code;
  }
}
