import { execFileSync, spawnSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { render as renderDiffCover } from '../ci/diff-cover.mjs';
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { configureGitIdentity, gitIdentity } from './git-test-helper.mjs';
import { facts, appendFacts } from './lib/gate-impact.mjs';
import { logPath, validate } from './lib/gate-result.mjs';

const map = { e2e: { ignore: [], sharedPaths: [], areas: { editor: { paths: ['web/editor/**'] } }, specs: { 'editor.spec.ts': ['editor'] } }, uiaudit: { shared: [], areas: {} } };
const impact = { files: ['web/editor/view.ts'], e2e: { specs: ['editor.spec.ts'] } };
const sample = () => ({ schema: '1', head: 'abc', base: 'base', testedHead: 'abc', startedAt: '2026-12-09T00:00:00Z', secs: 1, steps: [], failing: null, verdict: 'pass', required: [], dirty: false, scope: 'full', runId: 'run' });
test('areas-recorded', () => assert.deepEqual(facts({ impact, map }).impact, { areas: ['editor'], specs: ['editor.spec.ts'] }));
test('ratchet-regression-fails', () => assert.equal(facts({ ratchet: { ok: false }, diffCover: { verdict: 'pass' } }).regression.noCoverageLoss, 'fail'));
test('diff-cover-regression-fails', () => assert.equal(facts({ ratchet: { ok: true }, diffCover: { verdict: 'fail' } }).regression.noCoverageLoss, 'fail'));
test('unmeasured-is-unknown', () => { assert.equal(facts().regression.noCoverageLoss, 'unknown'); assert.equal(facts({ ratchet: { ok: true } }).regression.noCoverageLoss, 'unknown'); assert.equal(facts({ ratchet: { ok: true }, diffCover: { verdict: 'pass' } }).regression.noCoverageLoss, 'pass'); });
test('result-still-validates', () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'gate-impact-'));
  try {
    const file = path.join(dir, 'result.json');
    fs.writeFileSync(file, JSON.stringify(sample()));
    appendFacts(file, { impact, map, ratchet: { ok: true }, diffCover: { verdict: 'pass' } });
    const result = JSON.parse(fs.readFileSync(file, 'utf8'));
    assert.deepEqual(validate(result), []);
    assert.deepEqual(result.impact.areas, ['editor']);
    assert.equal(result.regression.noCoverageLoss, 'pass');
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

const root = fileURLToPath(new URL('../..', import.meta.url));
const hook = 'tools/ci/prepush-post/10-impact.sh';
const gitBash = path.join(process.env.ProgramFiles ?? 'C:/Program Files', 'Git', 'bin', 'bash.exe');
const bash = process.platform === 'win32' && fs.existsSync(gitBash) ? gitBash : 'bash';

test('hook-mode-is-executable-in-git', () => {
  // In a clean checkout the index is the committed tree. Before committing, it is the proposed tree.
  assert.match(execFileSync('git', ['ls-files', '--stage', '--', hook], { cwd: root, encoding: 'utf8' }), /^100755 /);
});

test('widened-impact-records-all-areas', () => {
  const specs = ['editor.spec.ts'];
  const unknown = { files: ['unmapped/feature'], e2e: { specs } };
  for (const report of [unknown, { ...impact, widen: true }]) {
    assert.deepEqual(facts({ impact: report, map }).impact, { areas: 'all', specs, widened: true });
  }
});

test('stale-report-head-is-unknown', () => {
  const received = facts({
    impact: { ...impact, head: 'old' }, map, head: 'abc', base: 'base',
    ratchet: { ok: false, head: 'old' }, diffCover: { verdict: 'pass', head: 'old' },
  });
  assert.equal(received.impact.areas, null);
  assert.equal(received.impact.specs, null);
  assert.match(received.impact.reason, /stale.*old/);
  assert.equal(received.regression.ratchet, 'unknown');
  assert.equal(received.regression.diffCover, 'unknown');
  assert.equal(received.regression.noCoverageLoss, 'unknown');
  assert.match(received.regression.ratchetReason, /stale.*old/);
  assert.match(received.regression.diffCoverReason, /stale.*old/);
});

function withGateFixture(run) {
  const cwd = fs.mkdtempSync(path.join(os.tmpdir(), 'gate-impact-hook-'));
  const env = {
    ...Object.fromEntries(Object.entries(process.env).filter(([key]) => !/^(GIT_|GITHUB_|PREPUSH_.*REPORT$|BASH_ENV$|ENV$)/i.test(key))),
    ...gitIdentity,
    GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: path.join(cwd, 'gitconfig'), LOCALAPPDATA: path.join(cwd, 'state'),
  };
  const options = { cwd, env, encoding: 'utf8', windowsHide: true };
  try {
    execFileSync('git', ['init', '-q'], options);
    configureGitIdentity(cwd, env);
    for (const name of [
      hook, 'tools/ci/prepush-lib.sh', 'tools/ci/diff-cover.mjs', 'tools/ci/fast-scope.mjs', 'tools/ci/web-scope.mjs', 'tools/ci/impact-map.json',
      'tools/factory/lib/gate-result.mjs', 'tools/factory/lib/gate-class.mjs', 'tools/factory/lib/gate-impact.mjs',
    ]) {
      const target = path.join(cwd, name);
      fs.mkdirSync(path.dirname(target), { recursive: true });
      fs.copyFileSync(path.join(root, name), target);
    }
    fs.chmodSync(path.join(cwd, hook), 0o755);
    const impactModule = pathToFileURL(path.join(root, 'tools/ci/impact.mjs')).href;
    fs.writeFileSync(path.join(cwd, 'tools/ci/impact.mjs'), `
import fs from 'node:fs';
import { pathToFileURL } from 'node:url';
export { loadMap, selectE2e } from ${JSON.stringify(impactModule)};
if (import.meta.url === pathToFileURL(process.argv[1]).href) {
  const arg = (name) => process.argv[process.argv.indexOf(name) + 1];
  const base = arg('--base');
  const head = arg('--head');
  if (base === 'broken') throw new Error('fixture impact failure');
  fs.writeFileSync(arg('--report'), JSON.stringify({
    base, head, files: [], widen: base === 'custom', e2e: { specs: [base + '.spec.ts'] },
  }));
}
`);
    const file = path.join(cwd, '.git/factory/gate-result.json');
    fs.mkdirSync(path.dirname(file));
    const start = { ...sample(), verdict: 'running' };
    const write = (result = start) => fs.writeFileSync(file, JSON.stringify(result));
    const read = () => JSON.parse(fs.readFileSync(file, 'utf8'));
    const shell = (script) => spawnSync(bash, ['-c', script], options);
    run({ cwd, env, file, write, read, shell, start });
  } finally {
    fs.rmSync(cwd, { recursive: true, force: true, maxRetries: 5 });
  }
}

test('hook-fails-open-for-missing-or-invalid-result', () => withGateFixture(({ file, shell }) => {
  for (const contents of [undefined, '{', '{}']) {
    if (contents !== undefined) fs.writeFileSync(file, contents);
    const result = shell(hook);
    assert.equal(result.status, 0, result.stderr);
    assert.match(result.stderr, /gate-impact: warning: .*impact and regression are unknown/);
    if (contents === undefined) assert.equal(fs.existsSync(file), false);
    else assert.equal(fs.readFileSync(file, 'utf8'), contents);
  }
}));

test('hook-fails-open-when-helper-cannot-start', () => withGateFixture(({ cwd, shell }) => {
  fs.unlinkSync(path.join(cwd, 'tools/factory/lib/gate-impact.mjs'));
  const result = shell(hook);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stderr, /gate-impact: warning: helper failed; impact and regression are unknown/);
}));

test('hook-fails-open-when-impact-command-errors', () => withGateFixture(({ write, read, shell, start }) => {
  write({ ...start, base: 'broken' });
  const result = shell(hook);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stderr, /gate-impact: warning: .*Command failed/);
  assert.equal(read().impact.areas, null);
  assert.match(read().impact.reason, /Command failed/);
  const regression = read().regression;
  assert.equal(regression.noCoverageLoss, 'unknown');
  assert.match(regression.ratchetReason, /missing/);
  assert.match(regression.diffCoverReason, /local gate/);
}));

test('post-hook-executes-and-final-write-preserves-facts', () => withGateFixture(({ env, write, read, shell, cwd }) => {
  write();
  const matrixLog = logPath('run', '4', env);
  fs.mkdirSync(path.dirname(matrixLog), { recursive: true });
  fs.writeFileSync(matrixLog, '\n== step 4/13 tests of the CI tools\nok\n');
  env.GITHUB_SHA = 'abc';
  env.GITHUB_STEP_SUMMARY = path.join(cwd, 'summary.md');
  fs.writeFileSync(env.GITHUB_STEP_SUMMARY, renderDiffCover({
    measurable: 10, covered: 7, percent: 70, files: [],
  }, { min: 80, minLines: 10, reportOnly: true }));
  const result = shell(`
    set -uo pipefail
    . tools/ci/prepush-lib.sh
    fails=(); warns=()
    fail() { fails+=("$1"); }
    PP_TESTED_HEAD=abc; PP_STARTED_AT=2026-12-09T00:00:00Z; PP_RUN_START=$SECONDS; PP_RUN_ID=run; PP_SCOPE=full
    PP_RESULT_PATH=.git/factory/gate-result.json
    pp_post
    cp "$PP_RESULT_PATH" hook-result.json
    base=base; pp_write_result final || exit
    cp "$PP_RESULT_PATH" final-result.json
    cp hook-result.json "$PP_RESULT_PATH"
    base=custom; pp_write_result final
  `);
  assert.equal(result.status, 0, result.stderr);
  assert.match(result.stdout, /step 14\/14 post\/10-impact\.sh \.\.\. ok/);
  const hookResult = JSON.parse(fs.readFileSync(path.join(cwd, 'hook-result.json'), 'utf8'));
  const final = JSON.parse(fs.readFileSync(path.join(cwd, 'final-result.json'), 'utf8'));
  assert.notEqual(final.verdict, 'running');
  assert.equal(final.steps.at(-1).id, 'post/10-impact.sh');
  assert.deepEqual(final.impact, { areas: [], specs: ['base.spec.ts'] });
  assert.deepEqual(final.regression, { ratchet: 'pass', diffCover: 'fail', noCoverageLoss: 'fail' });
  assert.deepEqual(final.impact, hookResult.impact);
  assert.deepEqual(final.regression, hookResult.regression);
  assert.deepEqual(read().impact, { areas: 'all', specs: ['custom.spec.ts'], widened: true });
}));
