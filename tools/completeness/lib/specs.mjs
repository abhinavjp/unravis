import { createHash, randomUUID } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { tmpdir } from 'node:os';
import { dirname, join, posix } from 'node:path';
import { escapeRegExp, mentions, specKind } from './backlog.mjs';

export const cacheFile = join(tmpdir(), 'unravis-completeness-cache.json');
// One named spec file can hold a dozen browser tests: BBST-1 needs 52 s on a quiet PC and went over the old 90 s limit on a busy one, which
// stopped rc.99 after its promotion. The limit is for a hang, not for speed. Go gets less, so it normally
// stops first and prints its own report.
export const SPEC_TIMEOUT_SECONDS = 300;
export const GO_TIMEOUT_SECONDS = 240;
export const TIMED_OUT = `timed out after ${SPEC_TIMEOUT_SECONDS} seconds`;

// annotated: also accept a Test function whose own doc comment (the // lines directly above it) names the ID.
function goPlan(file, id, content, annotated = false) {
  const nameId = new RegExp(escapeRegExp(id.replaceAll('-', '')) + '(?!\\d)', 'i');
  const names = [...content.replaceAll('\r\n', '\n').matchAll(/^((?:\/\/.*\n)*)func\s+(Test[\p{L}\p{N}_]*)\s*\(\s*\w+\s+\*testing\.T\s*\)/gmu)]
    .filter((match) => nameId.test(match[2]) || (annotated && mentions(match[1], id)))
    .map((match) => match[2]).sort();
  if (!names.length) return undefined;
  const folder = posix.dirname(file);
  return { file, names, args: ['test', '-json', '-count=1', folder === '.' ? '.' : './' + folder,
    '-run', '^(' + names.map(escapeRegExp).join('|') + ')$', '-timeout', GO_TIMEOUT_SECONDS + 's'] };
}

// onlyInComments: a title may be built in a variable, so this looks at all code instead of parsing titles.
// Strings are matched first and kept: a route such as '**/api/*' does not open a comment.
const STRING_OR_COMMENT = /("(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|`(?:\\.|[^`\\])*`)|\/\*[\s\S]*?\*\/|(?<=^|\s)\/\/.*$/gm;
function onlyInComments(content, id) {
  return !mentions(content.replaceAll('\r\n', '\n').replace(STRING_OR_COMMENT, (_, string) => string ?? ''), id);
}

export function specEvidence(item, read, files = []) {
  const file = item.fields.Test;
  const kind = specKind(file);
  const content = kind ? read(file) : undefined;
  if (content === undefined) return { problem: 'name an existing Playwright spec or Go test file' };
  if (!mentions(content, item.id)) return { problem: file + ' must contain ' + item.id };
  if (kind === 'e2e') {
    // The run below picks tests by title, so an ID that is only in a comment finds no test. Say so on the pull request,
    // not in the middle of a release (BL-1240 stopped the slot of 23 Dec). A caller with its own title pattern sets ownTitles.
    if (!item.ownTitles && onlyInComments(content, item.id)) return { problem: file + ' names ' + item.id
      + ' only in a comment; put it in the title of the test that proves it' };
    const grep = '(?<![\\w-])' + escapeRegExp(item.id) + '(?![\\w-])';
    return { file, kind, args: ['test', '--config', 'playwright.config.ts', '(?:^|[/\\\\])'
      + escapeRegExp(file.slice('tools/e2e/'.length)).replaceAll('/', '[/\\\\]') + '$', '--grep', grep] };
  }
  const own = goPlan(file, item.id, content);
  // A comment can contain the literal ID, but Go also needs a runnable test name for the ID.
  if (!own) return { problem: file + ' must have a Go Test function named for ' + item.id };
  // Other test files of the same package that also prove the ID. A file whose build constraints exclude it on this
  // GOOS/GOARCH proves nothing here, so another file for the same ID (e.g. _windows_test.go next to a !windows one) can.
  const folder = posix.dirname(file);
  const siblings = files.filter((other) => other !== file && posix.dirname(other) === folder && specKind(other) === 'go')
    .map((other) => { const text = read(other); const plan = text !== undefined && mentions(text, item.id) ? goPlan(other, item.id, text, true) : undefined;
      // The digest is part of testKey: an edited sibling must not reuse a cached pass.
      return plan && { ...plan, digest: createHash('sha256').update(text).digest('hex') }; })
    .filter(Boolean).sort((a, b) => (a.file < b.file ? -1 : 1));
  return { file, kind, names: own.names, args: own.args, siblings };
}

export function testKey(plan, spec, changedDigest) {
  const hash = createHash('sha256');
  hash.update(JSON.stringify(['v3', plan.file, plan.args, plan.siblings ?? [], changedDigest]));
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
  if (plan.kind === 'go') return runGoSpecs(plan, root);
  const result = spawnSync(command, args, { ...spawnOptions(cwd), windowsHide: true });
  if (result.error?.code === 'ETIMEDOUT') return { verdict: TIMED_OUT, tail: tailOf(result.stderr) || tailOf(result.stdout) };
  if (result.error) return { verdict: 'runner unavailable (' + result.error.code + ')' };
  if (result.status !== 0) return { verdict: 'failed', tail: tailOf(result.stderr) || tailOf(result.stdout) };
  return { verdict: 'passed' };
}

const spawnOptions = (cwd) => ({
  cwd, timeout: SPEC_TIMEOUT_SECONDS * 1000, stdio: ['ignore', 'pipe', 'pipe'],
  encoding: 'utf8', maxBuffer: 16 * 1024 * 1024, windowsHide: true, env: specEnv(process.env),
});

const GO_OS = new Set(['aix', 'android', 'darwin', 'dragonfly', 'freebsd', 'illumos', 'ios', 'js', 'linux', 'netbsd', 'openbsd', 'plan9', 'solaris', 'wasip1', 'windows']);
const GO_ARCH = new Set(['386', 'amd64', 'arm', 'arm64', 'loong64', 'mips', 'mips64', 'mips64le', 'mipsle', 'ppc64', 'ppc64le', 'riscv64', 's390x', 'wasm']);
const releaseTag = (tag) => tag === 'windows' || tag === 'amd64' || tag === 'gc' || tag === 'cgo' || /^go1\.\d+$/.test(tag);

/**
 * Whether a Go test file is built where a release proves its items: Windows, amd64, no extra tags. Read from the file name and its
 * //go:build line, so it needs no toolchain and works on the Linux gate too. A line it cannot read counts as built: the release run decides.
 */
export function builtForRelease(file, text) {
  const parts = posix.basename(file).replace(/_test\.go$/, '').split('_').slice(1);
  const last = parts.at(-1);
  if (GO_ARCH.has(last) && (last !== 'amd64' || (GO_OS.has(parts.at(-2)) && parts.at(-2) !== 'windows'))) return false;
  if (GO_OS.has(last) && last !== 'windows') return false;
  const line = /^\/\/go:build[ \t]+(.+)$/m.exec(String(text ?? '').replaceAll('\r\n', '\n').split(/^package\s/m)[0])?.[1];
  if (!line) return true;
  const tokens = line.match(/&&|\|\||[!()]|[\w.]+/g) ?? [];
  let at = 0;
  const not = () => {
    const token = tokens[at++];
    if (token === '!') return !not();
    if (token === '(') { const value = or(); if (tokens[at++] !== ')') throw new Error('unbalanced'); return value; }
    if (!/^[\w.]+$/.test(token ?? '')) throw new Error('unexpected ' + token);
    return releaseTag(token);
  };
  const and = () => { let value = not(); while (tokens[at] === '&&') { at++; value = not() && value; } return value; };
  const or = () => { let value = and(); while (tokens[at] === '||') { at++; value = and() || value; } return value; };
  try { const value = or(); return at === tokens.length ? value : true; } catch { return true; }
}

/** The problem of an item whose every Go test file is left out of the Windows build a release tests with, or undefined. */
export function wrongPlatform(plan, read) {
  if (plan?.kind !== 'go') return undefined;
  const all = [plan.file, ...(plan.siblings ?? []).map((spec) => spec.file)];
  if (all.some((file) => builtForRelease(file, read(file)))) return undefined;
  return 'no test that names this ID is built on Windows, where a release proves it (' + all.join(', ')
    + '); add one that is, in the same folder, or name one in the Test field';
}

/** Test files of the folder's package that the Go toolchain compiles on this GOOS/GOARCH (build constraints applied). */
function applicableFiles(folderArg, root) {
  const result = spawnSync('go', ['list', '-e', '-f', '{{range .TestGoFiles}}{{.}}\n{{end}}{{range .XTestGoFiles}}{{.}}\n{{end}}', folderArg],
    { ...spawnOptions(root), windowsHide: true });
  if (result.error || result.status !== 0) return undefined; // unknown: run every candidate and let go test report the truth
  return new Set(String(result.stdout).split(/\r?\n/).filter(Boolean));
}

function runGoSpec(spec, root) {
  const result = spawnSync('go', spec.args, { ...spawnOptions(root), windowsHide: true });
  if (result.error?.code === 'ETIMEDOUT') return { verdict: TIMED_OUT, tail: tailOf(result.stderr) || tailOf(goOutput(result.stdout)) };
  if (result.error) return { verdict: 'runner unavailable (' + result.error.code + ')' };
  const tail = () => tailOf(result.stderr) || tailOf(goOutput(result.stdout));
  if (result.status !== 0) return { verdict: 'failed', tail: tail() };
  const events = String(result.stdout).split(/\r?\n/).filter(Boolean).map((line) => JSON.parse(line));
  const acted = (action) => new Set(events.filter((event) => event.Action === action).map((event) => event.Test));
  const passed = acted('pass');
  const skipped = acted('skip');
  if (spec.names.some((name) => !passed.has(name))) {
    return { verdict: 'did not pass every named test', tail: tail(), allSkipped: spec.names.every((name) => skipped.has(name)) };
  }
  return { verdict: 'passed' };
}

/** Proven only if at least one spec applicable on this platform passes with all its named tests run and no applicable spec fails. */
function runGoSpecs(plan, root) {
  const all = [{ file: plan.file, names: plan.names, args: plan.args }, ...(plan.siblings ?? [])];
  const folder = posix.dirname(plan.file);
  const applicable = applicableFiles(folder === '.' ? '.' : './' + folder, root);
  const runnable = applicable ? all.filter((spec) => applicable.has(posix.basename(spec.file))) : all;
  if (!runnable.length) {
    return { verdict: 'no applicable spec on ' + goPlatform(root) + ' (every spec file naming this ID is excluded by its build constraints: '
      + all.map((spec) => spec.file).join(', ') + ')' };
  }
  let proven = false;
  let idle;
  for (const spec of runnable) {
    const { allSkipped, ...run } = runGoSpec(spec, root);
    if (run.verdict === 'passed') { proven = true; continue; }
    const failure = runnable.length > 1 ? { ...run, tail: spec.file + '\n' + (run.tail ?? '') } : run;
    // A sibling whose named tests all skip (opt-in live tests) proves nothing, like an excluded file. The named spec may not.
    if (allSkipped && spec.file !== plan.file) { idle ??= failure; continue; }
    return failure;
  }
  return proven ? { verdict: 'passed' } : idle;
}

function goPlatform(root) {
  const result = spawnSync('go', ['env', 'GOOS', 'GOARCH'], { ...spawnOptions(root), windowsHide: true });
  return result.status === 0 ? String(result.stdout).trim().split(/\s+/).join('/') : process.platform;
}

export function runNamedSpec(plan, root) {
  return runNamedSpecDetailed(plan, root).verdict;
}

const normalize = (run) => (typeof run === 'string' ? { verdict: run } : run);
// A timeout is as often the busy PC as the test, so it gets the same single retry; a second one is an open question like any failure.
const retryable = (run) => run.verdict === TIMED_OUT || run.verdict === 'failed' || run.verdict === 'did not pass every named test';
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
  // Saved at once, not at the end: a run cut off by its caller's limit keeps the passes it already has.
  // A cache that cannot be written (Windows refuses a rename while another run reads the file) costs time later, never the verdict.
  const remember = (key) => {
    updates[key] = 'passed';
    try { saveCache({ [key]: 'passed' }, file); } catch (error) { console.error('completeness cache not saved: ' + error.message); }
  };
  const verdicts = new Map();
  const first = [];
  for (const [id, plan] of plans) {
    const key = testKey(plan, repository.bytes(plan.file), changes);
    let verdict = updates[key] ?? cache[key];
    if (execute && !verdict) {
      const run = normalize(runner(plan, repository.diskRoot()));
      verdict = run.verdict;
      // Only a pass is remembered: a failure or timeout may be the machine's (no demo app, a busy PC), so it is run again next time.
      if (verdict === 'passed') remember(key);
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
      verdicts.set(id, run.verdict + '; environment suspected (' + first.length + ' specs failed in this run, common first line: '
        + evidence.environmentSuspected.commonFirstLine + ')\n' + withTail(run).split('\n').slice(1).join('\n'));
      continue;
    }
    const retry = normalize(runner(plan, repository.diskRoot()));
    if (retry.verdict === 'passed') {
      remember(key);
      verdicts.set(id, 'passed');
      evidence.passedOnRetry.push({ id, firstFailure: run.verdict, tail: run.tail ?? '' });
    } else verdicts.set(id, withTail(retry.tail ? retry : { ...retry, tail: run.tail }).replace(/\n$/, ''));
  }
  Object.defineProperty(verdicts, 'evidence', { value: evidence });
  return verdicts;
}
