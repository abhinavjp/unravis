// Self-test of the step reporting and lock-wait settings of tools/ci/prepush.sh (helpers in tools/ci/prepush-lib.sh, BL-753).
// Run: node tools/ci/test-prepush-steps.mjs
// The wait/limit logic itself (lock file, holder, limit, stale lock) is tested in Go: internal/localci/exclusive_test.go and
// internal/cicli/exclusive_cmd_test.go.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const read = (f) => fs.readFileSync(path.join(here, f), 'utf8').replace(/\r\n/g, '\n');

function bash(script, env = {}) {
  const r = spawnSync(process.platform === 'win32' ? path.join(process.env.ProgramFiles ?? 'C:/Program Files','Git','bin','bash.exe') : 'bash', ['-c', `. ./prepush-lib.sh\n${script}`], { cwd: here, encoding: 'utf8', env: { ...Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('PREPUSH_LOCK_'))), ...env } });
  if (r.error) { console.log('bash is not available: test skipped'); process.exit(0); }
  return { out: r.stdout.replace(/\r\n/g, '\n'), err: r.stderr.replace(/\r\n/g, '\n'), code: r.status };
}

// 1. Every step number has a start or a skip in prepush.sh, so no step can stay silent (steps 5 and 6 used to print nothing).
const src = read('prepush.sh');
const total = Number(/^PP_TOTAL=(\d+)/m.exec(read('prepush-lib.sh'))[1]);
for (let n = 1; n <= total; n++) {
  const word = (text) => new RegExp(`${text}(?![0-9])`);
  assert.ok(word(`pp_begin ${n}`).test(src), `prepush.sh never begins step ${n}`);
  // every step from 5 on can be skipped: it has pp_skip N, or is in the Go skip loop ("for n in 7 8 9 10 11")
  if (n >= 5 && n < 13) assert.ok(word(`pp_skip ${n}`).test(src) || new RegExp(`for n in [0-9 ]*(?<![0-9])${n}(?![0-9])`).test(src), `prepush.sh has no skip line for step ${n}`);
}
assert.ok(/pp_skip 12 /.test(src) && /finish "prepush: ready to push\."/.test(src));
// The passing words appear once, so a script that searches for them cannot read a failed run as a pass. Read the exit code, not the text.
assert.equal(src.split('\n').filter((line) => !/^\s*#/.test(line) && /ready to push/i.test(line)).length, 1);
// The completeness step (13) is cheap and has no skip line: --skip-tests and --skip-web must not drop it.
const after = src.slice(src.indexOf('pp_begin 13'));
assert.ok(!/pp_skip 13/.test(src) && !/\$tests|\$web/.test(after.slice(0, after.indexOf('pp_end'))), 'step 13 must never be skipped');
// The pull request text answers some screen findings (specs-unchanged:), so the local check must read the same body file CI reads.
assert.match(after, /check-fidelity-attest\.mjs --base "\$base" --head HEAD \$\{PREPUSH_PR_BODY_FILE:\+--pr-body-file "\$PREPUSH_PR_BODY_FILE"\}/);
assert.match(after, /check\.mjs --mode pr --base "\$base" --head HEAD/);
assert.match(after, /check\.mjs --check-baseline --base "\$base"/);
assert.match(after, /fail "completeness: /);
assert.match(after, /check-button-coverage\.mjs >/);
assert.match(after, /check-button-coverage\.mjs --check-allow --base "\$base"/);
assert.match(after, /fail "button coverage: /);
assert.match(after, /check-scope-own\.mjs --base "\$base"/);
assert.match(after, /fail "release list: /);

// 1b. BL-1260: every check that waits for no lock and no slot runs before the first step that does, and a failure there ends the run first.
const at = (text) => { const i = src.indexOf(text); assert.ok(i > 0, `prepush.sh has no ${text}`); return i; };
const firstWait = at('pp_begin 4\n');
for (const n of [1, 2, 3, 13, 5, 6, 7, 11]) assert.ok(at(`pp_begin ${n}\n`) < firstWait, `step ${n} waits for nothing, so it runs before step 4`);
const stop = src.lastIndexOf('\ncheap_stop "');
assert.ok(stop > at('pp_begin 11\n') && stop < firstWait, 'a failed vet or lint must end the run before step 4 waits for a slot');
for (const n of [4, 8, 9, 12]) assert.ok(at(`pp_begin ${n}\n`) >= firstWait);
assert.match(after.slice(0, after.indexOf('\npp_end')), /check-hidden-windows\.mjs tools\/factory\/matrix\/check-matrix\.mjs/);

// 2. ok, FAILED (the failure count grew), ok with a note and a warning, SKIPPED, and a summary that shows what never ran.
let r = bash(`
fails=(); warns=()
pp_begin 1; echo body; pp_end
pp_begin 2; fails+=("x"); pp_end
pp_begin 3; warns+=("w"); pp_note "no risky lines"; pp_end
pp_skip 4 "Go is not affected by this change"
pp_begin 5
pp_summary
`);
assert.equal(r.code, 0, r.err);
assert.match(r.out, /== step 1\/13 branch is current with develop\nbody\nstep 1\/13 branch is current with develop \.\.\. ok\n/);
assert.match(r.out, /step 2\/13 generated web files are not part of the change \.\.\. FAILED\n/);
assert.match(r.out, /step 3\/13 scope \.\.\. ok \(no risky lines; 1 warning\(s\), see WARN above\)\n/);
assert.match(r.out, /step 4\/13 tests of the CI tools \.\.\. SKIPPED \(Go is not affected by this change\)\n/);
const sum = r.out.slice(r.out.indexOf('Steps:'));
assert.equal(sum.split('\n').filter((l) => l.startsWith('  step')).length, 13, 'the summary lists every step');
assert.match(sum, /step  2\/13 .* \.\.\. FAILED/);
assert.match(sum, /step  5\/13 .* \.\.\. NOT FINISHED \(the run ended while this step was running\)/);
assert.match(sum, /step 13\/13 .* \.\.\. NOT RUN \(the run ended before this step\)/);

// 3. pp_skip_rest fills only the steps that have no result.
r = bash(`
fails=(); warns=()
pp_begin 1; pp_end
pp_skip_rest "nothing changed against origin/develop"
pp_summary
`);
assert.match(r.out, /step  1\/13 .* \.\.\. ok\n/);
assert.match(r.out, /step 13\/13 .* \.\.\. SKIPPED \(nothing changed against origin\/develop\)/);
assert.doesNotMatch(r.out, /NOT RUN/);

// 4. The lock wait settings: 45 minutes and a line every 30 s by default; the environment overrides; a bad value is refused loudly.
const args = (env) => bash('pp_lock_args; echo "${PP_LOCK_ARGS[*]}|$PP_LOCK_WAIT_SECS"', env);
r = args({ PREPUSH_LOCK_WAIT_SECS: '', PREPUSH_LOCK_PROGRESS_SECS: '', PREPUSH_LOCK_STATE_DIR: '' });
assert.equal(r.out.trim(), '--max-wait 2700s --progress-every 30s --no-steal|2700');
r = args({ PREPUSH_LOCK_WAIT_SECS: '20', PREPUSH_LOCK_PROGRESS_SECS: '5', PREPUSH_LOCK_STATE_DIR: 'x/state' });
assert.equal(r.out.trim(), '--max-wait 20s --progress-every 5s --no-steal --state x/state|20');
r = args({ PREPUSH_LOCK_WAIT_SECS: '0' });
assert.match(r.out.trim(), /^--max-wait 0s /, 'a wait of 0 means no limit');
r = args({ PREPUSH_LOCK_WAIT_SECS: 'ten minutes', PREPUSH_LOCK_PROGRESS_SECS: '-3' });
assert.equal(r.out.trim(), '--max-wait 2700s --progress-every 30s --no-steal|2700');
assert.match(r.err, /PREPUSH_LOCK_WAIT_SECS='ten minutes' is not a whole number/);
assert.match(r.err, /PREPUSH_LOCK_PROGRESS_SECS='-3' is not a whole number/);

// 5. The lock code the Go command returns is the one the script tells apart from a failed test.
const exitCodes = fs.readFileSync(path.join(here, '..', '..', 'internal', 'cicli', 'exitcodes.go'), 'utf8');
assert.match(exitCodes, /exitLockBusy\s*=\s*75/);
assert.equal(bash('echo "$PP_LOCK_BUSY"').out.trim(), '75');

// Step 8 retains the whole-call lock. Step 9 delegates locking to the desktop runner.
function checkNarrowLock(text) {
  const step8=text.slice(text.indexOf('pp_begin 8'),text.indexOf('pp_begin 9'));
  const step9=text.slice(text.indexOf('pp_begin 9'),text.indexOf('pp_begin 10'));
  assert.match(step8,/desk_lock go test/);
  assert.doesNotMatch(step9,/desk_lock go test/);
  // The heavy slot covers the ordinary packages only; the desktop packages wait for their lock without a slot (BL-1257).
  const calls=step9.split('\n').filter(l=>/^\s*CGO_ENABLED=0 .*go-test-run\.mjs/.test(l));
  assert.equal(calls.length,2);
  assert.match(calls[0],/^\s*CGO_ENABLED=0 heavy "the Go tests" - node tools\/ci\/go-test-run.mjs --only ordinary .*-- -count=1 -timeout 30m -json >"\$tmp\/go-test.json"$/);
  assert.match(calls[1],/UNRAVIS_CI_EXCLUSIVE_CMD="\$UNRAVIS_CI_EXCLUSIVE_CMD" low node tools\/ci\/go-test-run.mjs --only desktop .*-- -count=1 -timeout 30m -json >>"\$tmp\/go-test.json"$/);
  for(const c of calls) assert.match(c,/--desktop-packages tools\/ci\/desktop-packages.json/);
  assert.match(step9,/\[ "\$rc" -gt "\$code" \] && code=\$rc/);
  assert.match(step9,/if \[ "\$code" = "\$PP_LOCK_BUSY" \]; then lock_failed/);
  assert.match(text,/printf -v UNRAVIS_CI_EXCLUSIVE_CMD '%q ' "\$helper" ci exclusive desktop-first-instance "\$\{PP_LOCK_ARGS\[@\]\}" --/);
}
checkNarrowLock(src);
for (const mutate of [
  t=>t.replace('"${PP_LOCK_ARGS[@]}" --\n}', '--\n}'),
  t=>t.replace('node tools/ci/go-test-run.mjs','desk_lock go test'),
  t=>t.replace('if [ "$code" = "$PP_LOCK_BUSY" ]; then lock_failed','if false; then lock_failed'),
  t=>t.replace('low node tools/ci/go-test-run.mjs --only desktop','heavy "the Go tests" - node tools/ci/go-test-run.mjs --only desktop'),
  t=>t.replace('[ "$rc" -gt "$code" ] && code=$rc',':'),
]) {
  const mutant=mutate(src); assert.notEqual(mutant,src); assert.throws(()=>checkNarrowLock(mutant));
}
// Exercise command construction with a fake helper; no desktop tests or real locks.
const { commandWords } = await import('./desktop-packages.mjs');
const buildCommand = src.slice(src.indexOf('desktop_test_command() {'), src.indexOf('\npp_begin 1'));
const command = bash(`
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
printf '#!/bin/sh\\nexit 0\\n' > "$tmp/homestretch.exe"; chmod +x "$tmp/homestretch.exe"
uname() { echo MINGW64_NT; }
${buildCommand}
desktop_test_command
printf '%s\\n' "$UNRAVIS_CI_EXCLUSIVE_CMD"
`, {PREPUSH_LOCK_WAIT_SECS:'17',PREPUSH_LOCK_PROGRESS_SECS:'3',PREPUSH_LOCK_STATE_DIR:'state with spaces'});
assert.equal(command.code,0,command.err);
assert.deepEqual(commandWords(command.out.trim()).slice(1), ['ci','exclusive','desktop-first-instance','--max-wait','17s','--progress-every','3s','--no-steal','--state','state with spaces','--']);
const failed = src.slice(src.indexOf('lock_failed() {'),src.indexOf('\n# Give the package runner'));
r=bash(`fails=(); fail() { echo "$*"; }; ${failed}\nlock_failed 75 'go test of the affected packages'`);
assert.match(r.out,/lock was not free in time/);

// BL-1250: the heavy steps take a machine-wide slot, and a slot that never came free is a failure, not a pass.
for (const step of [/heavy "tool tests" "\$tmp\/t\.out" node tools\/ci\/run-tool-tests\.mjs/, /heavy "web: npm run check and npm test" - /]) assert.match(src, step);
assert.match(src, /elif \[ "\$code" = "\$PP_NO_SLOT" \] \|\| \[ "\$code" = "\$PP_CUT_OFF" \]; then heavy_failed/);
assert.match(read('heavy-slot.mjs'), /NO_SLOT = 76[\s\S]*CUT_OFF = 77/);
assert.match(src, /compare-go-failures\.mjs [^\n]*--packages-file "\$tmp\/test-packages\.txt"/);
const heavy = src.slice(src.indexOf('heavy() {'), src.indexOf('\npp_begin 1'));
const runHeavy = (setup, env) => bash(`
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT; mkdir -p "$tmp/tools/ci"; cd "$tmp"; : > tools/ci/heavy-slot.mjs
printf '#!/bin/sh\\nexit 0\\n' > "$tmp/homestretch.exe"; chmod +x "$tmp/homestretch.exe"
fails=(); fail() { echo "FAIL $*"; }; warn() { echo "WARN $*"; }; PP_SCOPE=full; unset CI
uname() { echo MINGW64_NT; }; node() { echo "slot"; return 76; }; go() { return 1; }
${heavy}
${setup}
heavy "the check" - echo ran || heavy_failed "$?" "the check"
`, env);
const plain = { PREPUSH_HEAVY_SLOTS: '', PREPUSH_HEAVY_SLOT_HELD: '' };
r = runHeavy('', plain);
assert.match(r.out, /^slot\nFAIL the check did not run: it got no heavy-check slot/);
r = runHeavy('node() { echo "slot"; return 77; }', plain);
assert.match(r.out, /^slot\nFAIL the check was cut off before it ended/);
if (process.platform === 'win32') {
  r = runHeavy('node() { echo "$*"; return 0; }', plain);
  assert.match(r.out, / --caller [1-9]\d* -- echo ran\n$/, 'the helper must know which run it works for');
  // It must name the run itself: alive while the helper works, gone once the run has ended.
  const alive = (pid) => { try { process.kill(pid, 0); return true; } catch { return false; } };
  r = runHeavy(`node() { command node -e 'const p=Number(process.argv[process.argv.indexOf("--caller")+1]);process.kill(p,0);console.log("alive "+p)' x "$@"; }`, plain);
  assert.match(r.out, /^alive [1-9]\d*\n$/, r.out);
  assert.equal(alive(Number(r.out.slice(6))), false, 'the caller must be the run, not something that outlives it');
}
for (const direct of ['CI=true', 'PP_SCOPE=scoped', 'PREPUSH_HEAVY_SLOT_HELD=1', 'PREPUSH_HEAVY_SLOTS=0', 'rm tools/ci/heavy-slot.mjs', 'uname() { echo Linux; }']) {
  assert.equal(runHeavy(direct, plain).out, 'ran\n', `${direct} must run the command without a slot`);
}
r = runHeavy('rm "$tmp/homestretch.exe"', plain);
assert.match(r.out, /^WARN could not build the CI lock helper[^\n]*\nran\n$/);

// BL-1370: a new worktree has no web packages. The run installs them beside the project and moves them in, so it never changes a folder that is there.
{
  const repo = fs.mkdtempSync(path.join(os.tmpdir(), 'prepush-web-'));
  const shared = fs.mkdtempSync(path.join(os.tmpdir(), 'prepush-shared-'));
  const modules = path.join(repo, 'web', 'node_modules');
  const left = () => fs.readdirSync(path.join(repo, 'web')).filter((name) => name.endsWith('.tmp'));
  try {
    spawnSync('git', ['init', '-q', repo]);
    fs.mkdirSync(path.join(repo, 'web'));
    for (const file of ['package.json', 'package-lock.json', '.npmrc']) fs.writeFileSync(path.join(repo, 'web', file), '');
    const deps = (npm) => bash(`npm() { echo "npm $*"; ${npm}; }\ncd "$REPO" && pp_web_deps; echo "code $?"`, { REPO: repo });
    const install = 'case "$PWD" in */web/node_modules.*.tmp) ;; *) return 1 ;; esac; test -f package-lock.json && test -f .npmrc && mkdir node_modules && touch node_modules/done';
    assert.match(deps('mkdir node_modules; return 1').out, /npm ci [^\n]*\nnpm ci failed[^\n]*\ncode 1\n$/, 'a failed install must fail the step');
    assert.ok(!fs.existsSync(modules), 'a failed install leaves no half filled folder');
    assert.match(deps(`${install}; mkdir "$REPO/web/node_modules"; touch "$REPO/web/node_modules/other"`).out, /code 0\n$/, 'another run finished first');
    assert.deepEqual(fs.readdirSync(modules), ['other']);
    fs.rmSync(modules, { recursive: true });
    assert.match(deps(install).out, /npm ci [^\n]*\ncode 0\n$/);
    assert.deepEqual(fs.readdirSync(modules), ['done']);
    assert.equal(deps(install).out, 'code 0\n', 'a folder that is there is left alone');
    fs.rmSync(modules, { recursive: true });
    fs.writeFileSync(path.join(shared, 'keep'), '');
    fs.symlinkSync(shared, modules, 'junction');
    assert.equal(deps(install).out, 'code 0\n', 'a link to shared packages is used as it is');
    fs.renameSync(shared, `${shared}-gone`);
    assert.match(deps(install).out, /^web\/node_modules links to a folder that is gone[^\n]*\ncode 1\n$/);
    fs.renameSync(`${shared}-gone`, shared);
    fs.unlinkSync(modules);
    assert.deepEqual(fs.readdirSync(shared), ['keep'], 'the shared folder must not be touched');
    assert.deepEqual(left(), [], 'no install folder may stay behind');
  } finally { for (const dir of [repo, shared]) fs.rmSync(dir, { recursive: true, force: true }); }
}
// Without a temporary folder nothing can be judged: the run stops at once instead of writing to the root of the drive.
assert.match(src, /^tmp="\$\(mktemp -d\)" && \[ -d "\$tmp" \] \|\| \{ [^\n]*exit 2; \}$/m);
// A /tmp that a finished Home Stretch run took away must not stop the gate while the person's own temp folder is there.
{
  const own = fs.mkdtempSync(path.join(os.tmpdir(), 'prepush-temp-'));
  try {
    const probe = 'pp_temp_dir; echo "code=$?"; d="$(mktemp -d)" && [ -d "$d" ] && [ "$(dirname "$d")" = "$TMPDIR" ] && rmdir "$d" && echo made';
    const env = { TMPDIR: '/gone-with-its-run', ORIGINAL_TEMP: '', TMP: '' };
    assert.equal(bash(probe, { ...env, TEMP: own }).out, 'code=0\nmade\n');
    assert.equal(bash('pp_temp_dir; echo "code=$?"', { ...env, TEMP: path.join(own, 'missing') }).out, 'code=1\n', 'no folder anywhere is still a stop');
    const shared = path.join(own, 'run', 'tmp').replaceAll('\\', '/');
    bash('pp_temp_dir "$SHARED"', { ...env, TMPDIR: own, SHARED: shared });
    assert.equal(fs.existsSync(shared), process.platform === 'win32', 'the shared folder of Git Bash is put back, on Windows only');
    assert.equal(bash('pp_temp_dir; [ "$TMPDIR" -ef "$WANT" ] && echo kept', { ...env, TMPDIR: own, WANT: own, TEMP: os.tmpdir() }).out, 'kept\n', 'a folder that works stays');
  } finally { fs.rmSync(own, { recursive: true, force: true }); }
}
assert.match(src, /\npp_temp_dir\ntmp="\$\(mktemp -d\)"/);
assert.match(src, /if pp_web_deps; then\n[\s\S]*npm run check[\s\S]*\n {2}else fail "the web checks did not run/);

console.log('prepush steps: ok');
