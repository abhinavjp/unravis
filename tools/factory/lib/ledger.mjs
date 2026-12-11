import fs from 'node:fs';
import path from 'node:path';
import { exactKeys, FactoryError, localPath, parseJson, requireValid, utc, withLock } from './cli-util.mjs';

export const LEDGER_KEYS = [
  'id', 'at', 'item', 'task', 'taskType', 'harness', 'lane', 'model', 'effort', 'outcome',
  'firstPassAccepted', 'scopeViolations', 'retries', 'elapsedSeconds', 'tokensIn', 'tokensOut',
  'tokensCached', 'tokensTotal', 'costUsd', 'costBasis', 'claudeVerifyMinutes', 'claudeVerifyTokens', 'notes',
];
const INTEGERS = ['scopeViolations', 'retries', 'tokensIn', 'tokensOut', 'tokensCached', 'tokensTotal', 'claudeVerifyTokens'];
const NUMBERS = ['elapsedSeconds', 'costUsd', 'claudeVerifyMinutes'];
const METRICS = ['firstPassAccepted', ...INTEGERS, ...NUMBERS];
const GROUP_KEYS = ['harness', 'model', 'effort', 'taskType', 'lane'];
const OPTIONAL_KEYS = ['actionId', 'verifyResult', 'basis', 'outcomeBasis'];

export function validateEntry(entry) {
  exactKeys(entry, [...LEDGER_KEYS, ...OPTIONAL_KEYS.filter((key) => Object.hasOwn(entry, key))], 'Ledger entry');
  for (const key of ['actionId', 'verifyResult']) {
    if (Object.hasOwn(entry, key)) requireValid(entry[key] === null || typeof entry[key] === 'string', `${key} must be a string or null`);
  }
  if (Object.hasOwn(entry, 'basis')) requireValid(['derived', 'claude-verified', 'patch-lines', 'pr-closed', 'no-patch', 'unknown'].includes(entry.basis), 'Invalid basis');
  if (Object.hasOwn(entry, 'outcomeBasis')) requireValid(['patch-lines', 'pr-closed', 'no-patch', 'unknown'].includes(entry.outcomeBasis), 'Invalid outcomeBasis');
  for (const key of ['id', 'task']) requireValid(typeof entry[key] === 'string', `${key} must be a string`);
  for (const key of ['item', 'lane', 'model', 'effort', 'notes']) {
    requireValid(entry[key] === null || typeof entry[key] === 'string', `${key} must be a string or null`);
  }
  requireValid(utc(entry.at), 'at must be an ISO UTC timestamp');
  requireValid(['implement', 'review', 'analysis', 'probe', 'other'].includes(entry.taskType), 'Invalid taskType');
  requireValid(['codex', 'cursor', 'droid', 'hub', 'claude-subagent', 'other'].includes(entry.harness), 'Invalid harness');
  requireValid(['accepted', 'rejected', 'reworked', 'abandoned', 'pending', 'unreviewed', 'unknown'].includes(entry.outcome), 'Invalid outcome');
  requireValid(entry.firstPassAccepted === null || typeof entry.firstPassAccepted === 'boolean',
    'firstPassAccepted must be a boolean or null');
  for (const key of INTEGERS) {
    requireValid(entry[key] === null || (Number.isInteger(entry[key]) && entry[key] >= 0),
      `${key} must be a nonnegative integer or null`);
  }
  for (const key of NUMBERS) {
    requireValid(entry[key] === null || (Number.isFinite(entry[key]) && entry[key] >= 0),
      `${key} must be a nonnegative finite number or null`);
  }
  requireValid([null, 'reported', 'estimated'].includes(entry.costBasis), 'Invalid costBasis');
  requireValid((entry.costUsd === null) === (entry.costBasis === null), 'costUsd and costBasis must both be present or both null');
  return entry;
}

function ledgerFile(root) {
  return localPath(root, 'docs', 'factory', 'ledger.jsonl');
}

function readEntries(file) {
  let text;
  try {
    text = fs.readFileSync(file, 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') return [];
    throw error;
  }
  if (text === '') return [];
  const lines = text.split('\n');
  const terminated = lines.at(-1) === '';
  if (terminated) lines.pop();
  const entries = [];
  const ids = new Map();
  const errors = [];
  for (const [index, line] of lines.entries()) {
    const number = index + 1;
    try {
      const entry = validateEntry(parseJson(line, 'Invalid JSON'));
      requireValid(!ids.has(entry.id), `Duplicate id ${JSON.stringify(entry.id)} (first on line ${ids.get(entry.id)})`);
      ids.set(entry.id, number);
      entries.push(entry);
    } catch (error) {
      errors.push(`Line ${number}: ${error.message}`);
    }
  }
  if (!terminated) errors.push(`Line ${lines.length}: missing final LF`);
  if (errors.length) throw new FactoryError(`${file}:\n${errors.join('\n')}`);
  return entries;
}

export function readLedger(root) {
  return readEntries(ledgerFile(root));
}

export function addEntry(root, entry) {
  validateEntry(entry);
  const file = ledgerFile(root);
  fs.mkdirSync(path.dirname(file), { recursive: true });
  return withLock(file, () => {
    const entries = readEntries(file);
    requireValid(!entries.some(({ id }) => id === entry.id),
      `Duplicate id ${JSON.stringify(entry.id)} (new entry on line ${entries.length + 1})`);
    const ordered = Object.fromEntries([...LEDGER_KEYS, ...OPTIONAL_KEYS.filter((key) => Object.hasOwn(entry, key))].map((key) => [key, entry[key]]));
    appendEntries(file, [ordered]);
    return entry.id;
  });
}

function appendEntries(file, entries, needsNewline = false) {
  const data = Buffer.from((needsNewline ? '\n' : '') + entries.map((entry) => JSON.stringify(entry) + '\n').join(''));
  const fd = fs.openSync(file, 'a');
  try {
    if (fs.writeSync(fd, data) !== data.length) throw new FactoryError(`Incomplete write to ${file}`);
  } finally {
    fs.closeSync(fd);
  }
}

export function readAutoLedger(file, { strict = false } = {}) {
  const entries = new Map();
  let skipped = 0;
  let text = '';
  try {
    text = fs.readFileSync(file, 'utf8');
  } catch (error) {
    if (strict && error.code !== 'ENOENT') throw error;
  }
  for (const line of text.split('\n')) {
    if (line.trim() === '') continue;
    try {
      const entry = validateEntry(JSON.parse(line));
      entries.set(entry.id, entry);
    } catch {
      skipped++;
    }
  }
  return { entries, skipped, needsNewline: text !== '' && !text.endsWith('\n') };
}

// Commit only updates based on the current row, so concurrent sweeps cannot overwrite fresher evidence.
export function appendAutoEntries(file, entries, previous) {
  if (!entries.length) return [];
  fs.mkdirSync(path.dirname(file), { recursive: true });
  return withLock(file, () => {
    const current = readAutoLedger(file, { strict: true });
    const appended = entries.filter((entry) => {
      validateEntry(entry);
      const latest = current.entries.get(entry.id);
      return latest?.basis !== 'claude-verified' && JSON.stringify(latest) === JSON.stringify(previous.get(entry.id));
    });
    if (appended.length) appendEntries(file, appended, current.needsNewline);
    return appended;
  });
}

// Repo entries win. For the auto ledger, the last valid line for a job is current.
export function readMergedLedger(root, autoFile) {
  const merged = readLedger(root);
  const ids = new Set(merged.map(({ id }) => id));
  const { entries, skipped } = readAutoLedger(autoFile);
  for (const entry of entries.values()) {
    if (!ids.has(entry.id)) merged.push(entry);
  }
  merged.skipped = skipped;
  return merged;
}

function sumObserved(rows, key) {
  const observed = rows.filter((row) => row[key] !== null);
  return { sum: observed.length ? observed.reduce((sum, row) => sum + row[key], 0) : null, observed: observed.length };
}

function taskTokens(row) {
  if (row.claudeVerifyTokens === null) return null;
  if (row.tokensTotal !== null) return row.tokensTotal + row.claudeVerifyTokens;
  if (row.tokensIn !== null && row.tokensOut !== null) return row.tokensIn + row.tokensOut + row.claudeVerifyTokens;
  return null;
}

function meanComplete(rows, keys, value, requireAll = false, usableRow = (row) => keys.every((key) => row[key] !== null)) {
  const complete = rows.filter(usableRow);
  const usable = complete.length;
  const mean = usable && (!requireAll || usable === rows.length)
    ? complete.reduce((sum, row) => sum + value(row) / usable, 0) : null;
  return { mean, usable, accepted: rows.length };
}

export function reportLedger(entries) {
  const groups = new Map();
  for (const entry of entries) {
    const key = JSON.stringify(GROUP_KEYS.map((name) => entry[name]));
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(entry);
  }
  return [...groups.values()].map((rows) => {
    const dimensions = Object.fromEntries(GROUP_KEYS.map((key) => [key, rows[0][key]]));
    const accepted = rows.filter((row) => row.outcome === 'accepted');
    const firstPass = rows.filter((row) => row.firstPassAccepted !== null);
    return {
      ...dimensions,
      n: rows.length,
      accepted: accepted.length,
      withoutActionId: rows.filter((row) => !row.actionId).length,
      costEstimate: {
        ...meanComplete(accepted, ['costUsd'], (row) => row.costUsd),
        excluded: accepted.filter((row) => row.costUsd === null).length,
        label: 'estimate',
      },
      firstPassRate: firstPass.length ? firstPass.filter((row) => row.firstPassAccepted).length / firstPass.length : null,
      firstPassObserved: firstPass.length,
      retries: sumObserved(rows, 'retries'),
      scopeViolations: sumObserved(rows, 'scopeViolations'),
      unobservable: Object.fromEntries(METRICS.map((key) => [key, rows.filter((row) => row[key] === null).length])),
      perAcceptedTask: {
        tokens: meanComplete(accepted, [], taskTokens, false, (row) => taskTokens(row) !== null),
        minutes: meanComplete(accepted, ['elapsedSeconds', 'claudeVerifyMinutes'],
          (row) => row.elapsedSeconds / 60 + row.claudeVerifyMinutes),
        costUsd: meanComplete(accepted, ['costUsd'], (row) => row.costUsd, true),
      },
    };
  });
}
