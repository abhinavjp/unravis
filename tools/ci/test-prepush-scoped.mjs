import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../../', import.meta.url));
const gitBash = path.join(process.env.ProgramFiles ?? 'C:/Program Files', 'Git', 'bin', 'bash.exe');
const bash = process.platform === 'win32' && fs.existsSync(gitBash) ? gitBash : 'bash';
// The time limit under test starts with the gate, and the fixture has to reach step 7 inside it. How long that takes depends on what else the
// PC does, so a run that never got there is tried again with more time; a gate that ignores its limit still fails (the sleep outlives them all).
const SCOPED_LIMITS_SECS = [10, 40, 160];
function fixture(selection, options = {}) {
  if (!options.sleep) return fixtureOnce(selection, options);
  for (const limit of SCOPED_LIMITS_SECS) {
    const got = fixtureOnce(selection, { ...options, limit });
    if (got.running || limit === SCOPED_LIMITS_SECS.at(-1)) return got;
  }
}
function fixtureOnce(selection, { limit = 0, behind = false, fail = false, sleep = false, leak = false, inherited = '', realImpact = false, impactFails = false } = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'scoped-prepush-'));
  const env = { ...Object.fromEntries(Object.entries(process.env).filter(([k]) => !/^(GIT_|GITHUB_|PREPUSH_|BASH_ENV$|ENV$)/i.test(k))), GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: path.join(dir, 'none'), GIT_AUTHOR_NAME: 'Test', GIT_AUTHOR_EMAIL: 'test@example.invalid', GIT_COMMITTER_NAME: 'Test', GIT_COMMITTER_EMAIL: 'test@example.invalid', BASH_ENV: path.join(dir, 'runner.sh').replaceAll('\\', '/'), LOCALAPPDATA: path.join(dir, 'state'), PREPUSH_SCOPED_CHILD: inherited, ...(sleep ? { PREPUSH_SCOPED_LIMIT_SECS: String(limit) } : {}) };
  const git = (...args) => execFileSync('git', args, { cwd: dir, env, stdio: 'ignore' });
  const write = (file, data) => { const target = path.join(dir, file); fs.mkdirSync(path.dirname(target), { recursive: true }); fs.writeFileSync(target, data); };
  git('init', '-q');
  for (const file of ['tools/ci/prepush.sh', 'tools/ci/prepush-lib.sh', 'tools/factory/lib/gate-result.mjs', 'tools/factory/lib/gate-class.mjs', 'tools/factory/lib/gate-impact.mjs', 'tools/ci/diff-cover.mjs', 'tools/ci/fast-scope.mjs', 'tools/ci/web-scope.mjs', 'tools/ci/impact-map.json', 'tools/ci/prepush-post/10-impact.sh']) write(file, fs.readFileSync(path.join(root, file)));
  write('tools/ci/impact-real.mjs', fs.readFileSync(path.join(root, 'tools/ci/impact.mjs')));
  // Use the production selector on the real diff, with a small, deterministic package graph.
  write('tools/ci/impact.mjs', `
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import { computeImpact, loadMap } from './impact-real.mjs';
export { loadMap, selectE2e } from './impact-real.mjs';
const args = process.argv.slice(2);
const get = (name) => args[args.indexOf(name) + 1];
if (args.includes('--base')) {
  const base = get('--base'), head = get('--head');
  const files = execFileSync('git', ['diff', '--no-renames', '--name-only', base, head], {encoding: 'utf8'}).trim().split('\\n').filter(Boolean);
  const allPackages = ['example/one', 'example/two'];
  const r = computeImpact(files, { map: loadMap(), graph: new Map(allPackages.map(p => [p, []])), dirOf: new Map([['one', allPackages[0]], ['two', allPackages[1]]]), pkgDirs: new Set(['one', 'two']), allPackages, allSpecs: [], weights: {tests: {}, race: {}} });
  if (args.includes('--report')) fs.writeFileSync(get('--report'), JSON.stringify({ ...r, base, head }));
  for (const [k, v] of Object.entries({widen: r.widen, go: r.go, web: r.web, packages: r.widen ? 'all' : r.packages.join(' '), sidecar: r.sidecar, lint: r.lint})) console.log(k + '=' + v);
}
`);
  write('tools/ci/prepush-post/20-other.sh', '#!/usr/bin/env bash\necho unexpected >.git/other-hook-ran\n');
  fs.chmodSync(path.join(dir, 'tools/ci/prepush-post/20-other.sh'), 0o755);
  write('runner.sh', `node() {
  case "$1" in
    --input-type=module) command node "$@" ;;
    tools/ci/impact.mjs) ${realImpact ? 'command node "$@"' : `printf '${selection}\\n'`} ;;
    tools/factory/lib/gate-impact.mjs) ${impactFails ? 'return 1' : 'command node "$@"'} ;;
    tools/ci/go-test-run.mjs) printf 'test packages (%s): ' "$3" >>calls; cat "$5" >>calls; printf 'test output\\n' ;;
    tools/factory/sync.mjs) printf '%s\\n' "$@" >>sync-calls; case " $* " in *" --prepush pass "*) echo 'scoped sync received pass' >&2; return 1 ;; esac ;;
    *) printf '%s\\n' "$1" >> calls; return 0 ;;
  esac
}
go() {
  printf 'go %s\\n' "$*" >> calls
  ${sleep ? `if [ "$1" = vet ]; then cp .git/factory/gate-result.json .git/running.json; ${leak ? '(trap "" TERM; exec sleep 600) & echo $! >.git/leaked-pid;' : ''} sleep 600; fi` : ':'}
  ${fail ? 'if [ "$1" = vet ]; then return 1; fi' : ':'}
}
uname() { printf 'Linux\\n'; }
golangci-lint() { printf 'golangci-lint %s\\n' "$*" >> calls; }
`);
  git('add', '.'); git('commit', '-qm', 'base'); git('branch', 'base');
  write('change.txt', 'change'); git('add', 'change.txt'); git('commit', '-qm', 'change');
  if (behind) {
    git('checkout', '-q', 'base');
    write('base-change.txt', 'base changed'); git('add', 'base-change.txt'); git('commit', '-qm', 'advance base');
    git('checkout', '-q', '-');
  }
  const start = Date.now();
  try {
    // File descriptors measure the gate's exit even if a leaked child still holds its output.
    const out = path.join(dir, '.git/stdout'), err = path.join(dir, '.git/stderr');
    const outFd = fs.openSync(out, 'w'), errFd = fs.openSync(err, 'w');
    let run;
    try {
      run = spawnSync(bash, ['tools/ci/prepush.sh', '--scoped', '--base', 'base', '--no-fetch'], { cwd: dir, env, encoding: 'utf8', timeout: (limit + 180) * 1000, stdio: ['ignore', outFd, errFd] });
    } finally {
      fs.closeSync(outFd); fs.closeSync(errFd);
    }
    run.stdout = fs.readFileSync(out, 'utf8'); run.stderr = fs.readFileSync(err, 'utf8');
    const result = JSON.parse(fs.readFileSync(path.join(dir, '.git/factory/gate-result.json'), 'utf8'));
    const calls = fs.existsSync(path.join(dir, 'calls')) ? fs.readFileSync(path.join(dir, 'calls'), 'utf8') : '';
    const syncCalls = fs.existsSync(path.join(dir, 'sync-calls')) ? fs.readFileSync(path.join(dir, 'sync-calls'), 'utf8') : '';
    const running = fs.existsSync(path.join(dir, '.git/running.json')) ? JSON.parse(fs.readFileSync(path.join(dir, '.git/running.json'), 'utf8')) : null;
    const otherHookRan = fs.existsSync(path.join(dir, '.git/other-hook-ran'));
    return { run, result, calls, syncCalls, running, otherHookRan, limit, elapsed: Date.now() - start };
  } finally {
    const leaked = path.join(dir, '.git/leaked-pid');
    if (fs.existsSync(leaked)) spawnSync(bash, ['-c', 'kill -KILL "$1" 2>/dev/null', 'bash', fs.readFileSync(leaked, 'utf8').trim()]);
    removeFixture(dir);
  }
}
// A value that cannot be a real parent PID (Cygwin reports PPID 1 for a native parent, so '1' would collide on Windows).
const INHERITED_MARKER = '999999999';
// A run stopped by its time limit lets go of its folder a few seconds later on a busy PC: wait longer than the
// default 1.5 s. A folder still in use after about 27 s means something was left running, and that must fail.
function removeFixture(dir) { fs.rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 500 }); }
const selection = 'widen=false\\ngo=true\\nweb=false\\npackages=./internal/example\\nsidecar=false\\nlint=false';
let outcome;
function run() { return outcome ??= fixture(selection); }

// 124: the gate ended on timeout's TERM. 137 (2304 under Git Bash): on a busy PC its cleanup outlasted the 3 s grace and timeout
// killed it. Both are a stop at the limit; the written result below is what shows the run was not passed.
const TIMED_OUT = [124, 137, 2304];
test('scoped-selects-from-impact', () => {
  const { run: command, calls, result } = run();
  assert.equal(command.status, 0, command.stderr);
  assert.match(calls, /go vet \.\/internal\/example/);
  assert.doesNotMatch(calls, /go build -tags tauri_sidecar/);
  assert.equal(result.steps.find((s) => s.id === '12').status, 'na');
});
test('scoped-never-full-pass', () => assert.equal(run().result.verdict, 'uncertain'));
test('scoped-under-300s-on-fixture', () => assert.ok(run().elapsed < 300000));
test('no-coverage-removed', () => {
  const full = fs.readFileSync(path.join(root, 'tools/ci/prepush.sh'), 'utf8');
  assert.match(full, /check-matrix\.mjs/);
  assert.match(full, /compare-go-failures\.mjs/);
  assert.match(full, /check-button-coverage\.mjs --check-allow/);
});
test('scoped-run-marks-scope-scoped', () => assert.equal(run().result.scope, 'scoped'));

test('scoped-sync-never-records-pass', () => {
  const { syncCalls, run: command } = run();
  assert.doesNotMatch(syncCalls, /(?:^|\n)--prepush\npass(?:\n|$)/);
  assert.match(command.stdout, /sync.*skipped.*scoped/i);
});
test('unknown-file-widens-and-runs-all-packages', () => {
  const { run: command, calls, result } = fixture('', { realImpact: true });
  assert.equal(command.status, 0, command.stderr);
  assert.match(command.stdout, /widen=true/);
  assert.match(command.stdout, /packages=all/);
  assert.equal(result.steps.find((s) => s.id === '4').status, 'ok');
  assert.match(calls, /go vet \.\/\.\.\./);
  assert.match(calls, /test packages \(ordinary\): \.\/\.\.\.\s+test packages \(desktop\): \.\/\.\.\./);
  assert.doesNotMatch(calls, /go vet all/);
  assert.match(calls, /tools\/ci\/prepush-tool-list\.mjs[\s\S]*tools\/ci\/run-tool-tests\.mjs/); // step 4 builds its list, then runs the pool
});
test('scoped-failed-step-exits-nonzero', () => {
  const { run: command, result } = fixture(selection, { fail: true });
  assert.equal(command.status, 1, command.stderr);
  assert.equal(result.verdict, 'fail');
  assert.equal(result.steps.find((s) => s.id === '7').status, 'failed');
});
test('scoped-behind-base-exits-nonzero', () => {
  const { run: command, result } = fixture(selection, { behind: true });
  assert.equal(command.status, 1, command.stderr);
  assert.match(command.stdout, /behind base/);
  assert.equal(result.steps.find((s) => s.id === '1').status, 'failed');
});
test('scoped-timeout-writes-ended-early-result', () => {
  const { run: command, result, running } = fixture(selection, { sleep: true });
  assert.ok(TIMED_OUT.includes(command.status), `${command.status}\n${command.stdout}\n${command.stderr}`);
  assert.equal(running.verdict, 'running');
  assert.equal(running.runId, result.runId);
  assert.equal(result.verdict, 'uncertain', `${command.stdout}\n${command.stderr}`);
  assert.equal(result.reason, 'ended-early');
  assert.equal(result.steps.find((s) => s.id === '7').status, 'ended-early');
});
test('inherited-child-marker-does-not-disable-timeout', () => {
  const { run: command, result } = fixture(selection, { sleep: true, inherited: INHERITED_MARKER });
  assert.ok(TIMED_OUT.includes(command.status), `${command.status}\n${command.stdout}\n${command.stderr}`);
  assert.equal(result.reason, 'ended-early');
});
test('scoped-time-limit-default-and-upper-bound', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'scoped-limit-'));
  try {
    const shim = path.join(dir, 'timeout'), capture = path.join(dir, 'args');
    fs.writeFileSync(shim, '#!/usr/bin/env bash\nprintf "%s\\n" "$@" >"$CAPTURE"\nexit 42\n', { mode: 0o755 });
    // Put the shim first on PATH from inside bash: the parent's PATH may be POSIX or Windows style, so path.delimiter is unreliable.
    const posix = (p) => p.replaceAll('\\', '/');
    const rc = path.join(dir, 'path.sh');
    fs.writeFileSync(rc, `PATH="$(cd "${posix(dir)}" && pwd):$PATH"\n`);
    const env = { ...Object.fromEntries(Object.entries(process.env).filter(([k]) => !/^(PREPUSH_|BASH_ENV$|ENV$)/i.test(k))), BASH_ENV: posix(rc), CAPTURE: posix(capture) };
    const invoke = (extra) => spawnSync(bash, ['tools/ci/prepush.sh', '--scoped'], { cwd: root, env: { ...env, ...extra }, encoding: 'utf8' });
    assert.equal(invoke({}).status, 42);
    assert.match(fs.readFileSync(capture, 'utf8'), /^-k\n3s\n295s\nbash\n/);
    const bad = invoke({ PREPUSH_SCOPED_LIMIT_SECS: '296' });
    assert.equal(bad.status, 2);
    assert.match(bad.stderr, /between 1 and 295/);
  } finally { removeFixture(dir); }
});
test('scoped-timeout-closes-leaked-logs-and-writes-result', () => {
  const { run: command, result, elapsed, limit } = fixture(selection, { sleep: true, leak: true });
  assert.ok(TIMED_OUT.includes(command.status), `${command.status}\n${command.stdout}\n${command.stderr}`);
  assert.equal(result.reason, 'ended-early');
  assert.notEqual(result.verdict, 'pass');
  assert.equal(result.steps.find((s) => s.id === '7').status, 'ended-early');
  // The leaked child lives for ten minutes: waiting for it would take far longer than this.
  assert.ok(elapsed < (limit + 120) * 1000, `gate and cleanup took too long: ${elapsed}ms`);
});
test('scoped-records-impact-and-regression-facts', () => {
  const { result, otherHookRan } = run();
  assert.equal(result.steps.find((s) => s.id === 'post/10-impact.sh').status, 'ok');
  assert.equal(otherHookRan, false);
  assert.deepEqual(result.impact, { areas: 'all', specs: [], widened: true });
  assert.equal(result.regression.noCoverageLoss, 'unknown');
  assert.match(result.regression.ratchetReason, /missing/);
});
test('scoped-impact-hook-fails-open-with-unknown-facts', () => {
  const { run: command, result } = fixture(selection, { impactFails: true });
  assert.equal(command.status, 0, command.stderr);
  assert.equal(result.steps.find((s) => s.id === 'post/10-impact.sh').status, 'ok');
  assert.match(result.impact.reason, /no impact or regression evidence/);
  assert.equal(result.regression.noCoverageLoss, 'unknown');
});
