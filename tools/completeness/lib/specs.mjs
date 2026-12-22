import { createHash, randomUUID } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join, posix } from 'node:path';
import { escapeRegExp, mentions, specKind } from './backlog.mjs';

export const cacheFile = join(tmpdir(), 'unravis-completeness-cache.json');
const TIMEOUT = 90_000;

export function specEvidence(item, read) {
  const file = item.fields.Test;
  const kind = specKind(file);
  const content = kind ? read(file) : undefined;
  if (content === undefined) return { problem: 'name an existing Playwright spec or Go test file' };
  if (!mentions(content, item.id)) return { problem: file + ' must contain ' + item.id };
  if (kind === 'e2e') {
    const grep = '(?<![\\w-])' + escapeRegExp(item.id) + '(?![\\w-])';
    return { file, kind, args: ['test', '--config', 'playwright.config.ts', '(?:^|[/\\\\])'
      + escapeRegExp(file.slice('tools/e2e/'.length)).replaceAll('/', '[/\\\\]') + '$', '--grep', grep] };
  }
  const nameId = new RegExp(escapeRegExp(item.id.replaceAll('-', '')) + '(?!\\d)', 'i');
  const names = [...content.matchAll(/^func\s+(Test[\p{L}\p{N}_]*)\s*\(\s*\w+\s+\*testing\.T\s*\)/gmu)]
    .map((match) => match[1]).filter((name) => nameId.test(name)).sort();
  // A comment can contain the literal ID, but Go also needs a runnable test name for the ID.
  if (!names.length) return { problem: file + ' must have a Go Test function named for ' + item.id };
  const folder = posix.dirname(file);
  return { file, kind, names, args: ['test', '-json', '-count=1', folder === '.' ? '.' : './' + folder,
    '-run', '^(' + names.map(escapeRegExp).join('|') + ')$', '-timeout', '90s'] };
}

export function testKey(plan, spec, changedDigest) {
  const hash = createHash('sha256');
  hash.update(JSON.stringify(['v1', plan.file, plan.args, changedDigest]));
  return hash.update(spec).digest('hex');
}

export function changedDigest(files, read) {
  const hash = createHash('sha256');
  for (const file of [...files].sort()) {
    const content = read(file);
    const digest = content === undefined ? null : createHash('sha256').update(content).digest('hex');
    hash.update(JSON.stringify([file, digest]));
  }
  return hash.digest('hex');
}

export function readCache(file = cacheFile) {
  try {
    const data = JSON.parse(readFileSync(file, 'utf8'));
    return data?.schema === 1 && data.results && typeof data.results === 'object' ? data.results : {};
  } catch (error) {
    if (error.code === 'ENOENT' || error instanceof SyntaxError) return {};
    throw error;
  }
}

export function saveCache(results, file = cacheFile) {
  const temporary = file + '.' + randomUUID();
  try {
    writeFileSync(temporary, JSON.stringify({ schema: 1, results: { ...readCache(file), ...results } }) + '\n');
    renameSync(temporary, file);
  } finally {
    rmSync(temporary, { force: true });
  }
}

// Offline (GOPROXY=off) but not GOTOOLCHAIN=local: go.mod can need a newer Go than the first go on PATH (rc.98 froze with
// 1.27.4 on PATH and go.mod at 1.27.5, so all 37 named Go tests "failed" with "go.mod requires go >= 1.27.5"). 'auto' uses the
// toolchain already in the module cache. GOSUMDB stays default: GOSUMDB=off makes go refuse to verify that toolchain.
export function specEnv(base) {
  const env = { ...base, GOPROXY: 'off', GOTOOLCHAIN: 'auto' };
  delete env.GOSUMDB;
  return env;
}

const TAIL_LINES = 40;
const TAIL_LINE_CHARS = 300;
export const SYSTEMIC_FAILURES = 5;

/** The last lines of untrusted tool output: control characters (ANSI escapes, NUL, CR) stripped, bounded in count and width. */
export function tailOf(text, lines = TAIL_LINES) {
  return String(text ?? '').replace(/\r\n?/g, '\n').replace(/\u001b\[[0-9;?]*[ -/]*[@-~]/g, '')
    .replace(/[\u0000-\u0009\u000b-\u001f\u007f-\u009f]/g, '').split('\n')
    .map((line) => line.trimEnd().slice(0, TAIL_LINE_CHARS)).filter(Boolean).slice(-lines).join('\n');
}

function goOutput(stdout) {
  return String(stdout ?? '').split(/\r?\n/).filter(Boolean).map((line) => {
    try { return JSON.parse(line).Output ?? ''; } catch { return line; }
  }).join('');
}

/** Like runNamedSpec but a failure also carries the tail of what the run printed: { verdict, tail }. */
export function runNamedSpecDetailed(plan, root) {
  let cwd = root;
  let command = 'go';
  let args = plan.args;
  if (plan.kind === 'e2e') {
    cwd = join(root, 'tools/e2e');
    const require = createRequire(join(cwd, 'package.json'));
    let playwright;
    try {
      playwright = require.resolve('@playwright/test/package.json');
    } catch (error) {
      if (error.code === 'MODULE_NOT_FOUND') return { verdict: 'runner unavailable (local Playwright is missing)' };
      throw error;
    }
    // Same Playwright runner and config as tools/e2e. Resolve the local binary without npm installing anything.
    command = process.execPath;
    args = [join(dirname(playwright), JSON.parse(readFileSync(playwright, 'utf8')).bin.playwright), ...args];
  }
  const result = spawnSync(command, args, {
    cwd, timeout: TIMEOUT, stdio: ['ignore', 'pipe', 'pipe'],
    encoding: 'utf8', maxBuffer: 16 * 1024 * 1024, windowsHide: true,
    env: specEnv(process.env),
  });
  if (result.error?.code === 'ETIMEDOUT') return { verdict: 'timed out after 90 seconds' };
  if (result.error) return { verdict: 'runner unavailable (' + result.error.code + ')' };
  const tail = () => tailOf(result.stderr) || tailOf(plan.kind === 'go' ? goOutput(result.stdout) : result.stdout);
  if (result.status !== 0) return { verdict: 'failed', tail: tail() };
  if (plan.kind === 'go') {
    const passed = new Set(String(result.stdout).split(/\r?\n/).filter(Boolean).map((line) => JSON.parse(line))
      .filter((event) => event.Action === 'pass').map((event) => event.Test));
    if (plan.names.some((name) => !passed.has(name))) return { verdict: 'did not pass every named test', tail: tail() };
  }
  return { verdict: 'passed' };
}

export function runNamedSpec(plan, root) {
  return runNamedSpecDetailed(plan, root).verdict;
}

const normalize = (run) => (typeof run === 'string' ? { verdict: run } : run);
const retryable = (run) => run.verdict === 'failed' || run.verdict === 'did not pass every named test';
const withTail = (run) => run.verdict + (run.tail ? '\n' + run.tail.split('\n').map((line) => '  | ' + line).join('\n') : '');

function commonFirstLine(runs) {
  const counts = new Map();
  for (const run of runs) {
    const line = (run.tail ?? '').split('\n')[0];
    if (line) counts.set(line, (counts.get(line) ?? 0) + 1);
  }
  return [...counts].sort((a, b) => b[1] - a[1])[0]?.[0] ?? '(no output captured)';
}

export function testVerdicts(plans, repository, { execute, useCache, runner = runNamedSpecDetailed, file = cacheFile }) {
  if (!plans.length || (!execute && !useCache)) return new Map();
  const cache = readCache(file);
  const changes = changedDigest(repository.changedFiles(), (path) => repository.bytes(path));
  const updates = {};
  const verdicts = new Map();
  const first = [];
  for (const [id, plan] of plans) {
    const key = testKey(plan, repository.bytes(plan.file), changes);
    let verdict = updates[key] ?? cache[key];
    if (execute && !verdict) {
      const run = normalize(runner(plan, repository.diskRoot()));
      verdict = run.verdict;
      // Only a pass is remembered: a failure or timeout may be the machine's (no demo app, a busy PC), so it is run again next time.
      if (verdict === 'passed') updates[key] = verdict;
      else if (retryable(run)) { first.push({ id, plan, key, run }); continue; }
    }
    if (verdict) verdicts.set(id, verdict);
  }
  // Evidence for the output and the JSON: which specs only passed on retry, and whether many failed together.
  const evidence = { passedOnRetry: [], environmentSuspected: undefined };
  const systemic = first.length > SYSTEMIC_FAILURES;
  if (systemic) evidence.environmentSuspected = { failed: first.length, commonFirstLine: commonFirstLine(first.map((f) => f.run)) };
  for (const { id, plan, key, run } of first) {
    if (systemic) {
      verdicts.set(id, 'failed; environment suspected (' + first.length + ' specs failed in this run, common first line: '
        + evidence.environmentSuspected.commonFirstLine + ')\n' + withTail(run).split('\n').slice(1).join('\n'));
      continue;
    }
    const retry = normalize(runner(plan, repository.diskRoot()));
    if (retry.verdict === 'passed') {
      updates[key] = 'passed';
      verdicts.set(id, 'passed');
      evidence.passedOnRetry.push({ id, firstFailure: run.verdict, tail: run.tail ?? '' });
    } else verdicts.set(id, withTail(retry.tail ? retry : { ...retry, tail: run.tail }).replace(/\n$/, ''));
  }
  Object.defineProperty(verdicts, 'evidence', { value: evidence });
  if (Object.keys(updates).length) saveCache(updates, file);
  return verdicts;
}
