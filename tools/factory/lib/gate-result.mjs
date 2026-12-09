import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { classify as scopeClassify } from '../../ci/fast-scope.mjs';
import { touchesWeb } from '../../ci/web-scope.mjs';

export { classify } from './gate-class.mjs';
const statuses = ['ok', 'failed', 'skipped', 'na', 'ended-early'];
const classes = ['flaky', 'stale-branch', 'windows-lock', 'assertion', 'lint', 'timeout', 'other'];
const object = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const string = (v) => typeof v === 'string' && v.length > 0;
const seconds = (v) => typeof v === 'number' && Number.isFinite(v) && v >= 0;

// Returns errors, so callers can display every malformed field at once.
export function validate(result) {
  const errors = [];
  if (!object(result)) return ['result must be an object'];
  for (const key of ['schema', 'head', 'base', 'startedAt', 'testedHead', 'runId']) {
    if (!string(result[key])) errors.push(`${key} must be a non-empty string`);
  }
  if (!seconds(result.secs)) errors.push('secs must be non-negative');
  if (typeof result.dirty !== 'boolean') errors.push('dirty must be boolean');
  if (!['full', 'scoped'].includes(result.scope)) errors.push('invalid scope');
  if (!['running', 'pass', 'fail', 'uncertain'].includes(result.verdict)) errors.push('invalid verdict');
  if (!Array.isArray(result.required) || result.required.some((id) => !string(id)) || new Set(result.required).size !== result.required.length) errors.push('invalid required');
  if (!Array.isArray(result.steps)) errors.push('steps must be an array');
  else {
    const ids = new Set();
    for (const step of result.steps) {
      if (!object(step) || !string(step.id) || ids.has(step.id) || !statuses.includes(step.status) || !seconds(step.secs) || typeof step.logFile !== 'string') errors.push('invalid step');
      if (object(step)) ids.add(step.id);
    }
  }
  if (result.failing !== null && (!object(result.failing) || !string(result.failing.step) || !Array.isArray(result.failing.tail) || result.failing.tail.length > 40 || result.failing.tail.some((line) => typeof line !== 'string') || !classes.includes(result.failing.class))) errors.push('invalid failing');
  for (const key of ['impact', 'regression']) if (key in result && !object(result[key])) errors.push(`${key} must be an object`);
  return errors;
}

export function summarise(result) {
  const errors = validate(result);
  if (errors.length) throw new Error(errors.join('; '));
  return { steps: result.steps.map(({ id, secs }) => ({ id, secs })), total: result.secs };
}

export function resultPath({ cwd = process.cwd(), runner = execFileSync } = {}) {
  return path.resolve(cwd, runner('git', ['rev-parse', '--git-path', 'factory/gate-result.json'], { cwd, encoding: 'utf8' }).trim());
}
function stateDir(env = process.env) {
  return env.LOCALAPPDATA ? path.join(env.LOCALAPPDATA, 'Unravis', 'factory') : path.join(env.HOME || os.homedir(), '.local', 'state', 'unravis', 'factory');
}
export function logDir(env = process.env) { return path.join(stateDir(env), 'gate-logs'); }
export function historyDir(env = process.env) { return path.join(stateDir(env), 'gate-history'); }
export function logPath(runId, step, env = process.env) {
  if (![runId, step].every((s) => string(s) && /^[\w.-]+$/.test(s) && s !== '.' && s !== '..')) throw new Error('invalid log name');
  return path.join(logDir(env), `${runId}-${step}.log`);
}

// Write finished evidence and expire only history JSON files older than 90 days.
export function writeHistory(result, { env = process.env, now = new Date() } = {}) {
  const errors = validate(result);
  if (errors.length) throw new Error(errors.join('; '));
  if (result.verdict === 'running') throw new Error('cannot archive a running result');
  if (!/^[a-f\d]{12,}$/i.test(result.head)) throw new Error('invalid history head');
  const dir = historyDir(env);
  fs.mkdirSync(dir, { recursive: true });
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (!entry.isFile() || !/^\d{4}-\d\d-\d\dT[\d-]+\.\d{3}Z-[a-f\d]{12}\.json$/i.test(entry.name)) continue;
    const file = path.join(dir, entry.name);
    if (fs.statSync(file).mtimeMs < now.getTime() - 90 * 86400000) fs.unlinkSync(file);
  }
  const stamp = now.toISOString().replace(/:/g, '-');
  const file = path.join(dir, `${stamp}-${result.head.slice(0, 12)}.json`);
  fs.writeFileSync(file, `${JSON.stringify(result, null, 2)}\n`, { flag: 'wx' });
  return file;
}

// prepush identifies steps by the numeric ids passed to pp_begin / pp_skip.
export function requiredSteps(changedFiles) {
  const files = changedFiles.map((f) => f.replace(/\\/g, '/'));
  const required = new Set(['1', '2', '3', '4', '13']);
  if (files.some((f) => f.endsWith('.go'))) { required.add('5'); required.add('6'); }
  // With no package graph, unknown paths widen to all Go packages, matching fast-scope's safe fallback.
  const scope = scopeClassify(files, new Set());
  if (files.length === 0 || scope.all || scope.dirs.size) for (const n of ['7', '8', '9', '11']) required.add(n);
  if (files.some((f) => /^go\.(mod|sum)$/.test(f))) required.add('10');
  if (files.length === 0 || scope.all || scope.web || files.some(touchesWeb)) required.add('12');
  return [...required].sort((a, b) => Number(a) - Number(b));
}

function main() {
  if (process.argv.length !== 4 || process.argv[2] !== 'summary') throw new Error('usage: gate-result.mjs summary <file>');
  const result = JSON.parse(fs.readFileSync(process.argv[3], 'utf8'));
  console.log(JSON.stringify(summarise(result), null, 2));
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try { main(); } catch (err) { console.error(err.message); process.exitCode = 1; }
}

