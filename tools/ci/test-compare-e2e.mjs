// Self-test of tools/ci/compare-e2e-failures.mjs. Run: node tools/ci/test-compare-e2e.mjs
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { compare, mergeReports, readReport } from './compare-e2e-failures.mjs';

// Like Playwright's report: every test that was started has one result (a test that skips itself has a "skipped" one).
const test = (file, title, status) => ({ file, title, tests: [{ status, results: [{ status: status === 'expected' ? 'passed' : status === 'unexpected' ? 'failed' : status }] }] });
const report = {
  suites: [
    { file: 'a.spec.ts', title: 'a.spec.ts', specs: [test('a.spec.ts', 'A-01: ok', 'expected'), test('a.spec.ts', 'A-02: bad', 'unexpected')], suites: [
      { title: 'inner', specs: [test('a.spec.ts', 'A-03: nested flaky', 'flaky'), test('a.spec.ts', 'A-04: skipped', 'skipped')] }
    ] },
    { file: 'b.spec.ts', title: 'b.spec.ts', specs: [test('b.spec.ts', 'B-01: ok', 'expected')] }
  ]
};

assert.equal(readReport(report).length, 5, 'nested suites are walked');
assert.ok(readReport(report).some((t) => t.name === 'a.spec.ts > inner > A-03: nested flaky'), 'describe titles are part of the name');
let r = compare(report, '');
assert.deepEqual(r.failures, ['a.spec.ts > A-02: bad', 'a.spec.ts > inner > A-03: nested flaky'], 'unexpected and flaky fail; skipped does not');
assert.deepEqual(r.fresh, r.failures, 'with no baseline every failure is new');
assert.equal(r.skipped, 1);
assert.equal(r.passed, 2);

r = compare(report, '# note\n\na.spec.ts > A-02: bad\n');
assert.deepEqual(r.fresh, ['a.spec.ts > inner > A-03: nested flaky'], 'a listed failure is not new; comments and blank lines are ignored');

r = compare(report, 'a.spec.ts > A-02: bad\na.spec.ts > inner > A-03: nested flaky\nb.spec.ts > B-01: ok\n');
assert.deepEqual(r.fresh, [], 'all failures known');
assert.deepEqual(r.stale, ['b.spec.ts > B-01: ok'], 'a listed test that passes is reported to trim');

// The command line: exit codes.
const here = path.dirname(fileURLToPath(import.meta.url));
const tool = path.join(here, 'compare-e2e-failures.mjs');
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'cmp-e2e-'));
const write = (n, s) => { const p = path.join(dir, n); fs.writeFileSync(p, s); return p; };
const run = (json, base) => spawnSync(process.execPath, [tool, '--json', json, '--baseline', base], { encoding: 'utf8' });
const empty = write('empty.txt', '');
let res = run(write('r.json', JSON.stringify(report)), empty);
assert.equal(res.status, 1); assert.match(res.stdout, /NEW FAILURE a\.spec\.ts > A-02: bad/);
res = run(write('r.json', JSON.stringify(report)), write('b.txt', 'a.spec.ts > A-02: bad\na.spec.ts > inner > A-03: nested flaky\n'));
assert.equal(res.status, 0, res.stdout + res.stderr);
res = run(write('none.json', JSON.stringify({ suites: [] })), empty);
assert.equal(res.status, 2, 'an empty report is an error, not a pass');
res = run(write('bad.json', 'not json'), empty);
assert.equal(res.status, 2);
res = run(path.join(dir, 'missing.json'), empty);
assert.equal(res.status, 2);

// A never-started test, an interrupted result, a report error and too many skips all fail the run, even with every failure listed.
const ok = { suites: [{ file: 'c.spec.ts', title: 'c.spec.ts', specs: [test('c.spec.ts', 'C-01: ok', 'expected')] }] };
const withTest = (t) => ({ suites: [{ file: 'c.spec.ts', title: 'c.spec.ts', specs: [...ok.suites[0].specs, { file: 'c.spec.ts', title: 'C-02', tests: [t] }] }] });
assert.equal(compare(withTest({ status: 'skipped', results: [] }), '').failures.length, 1, 'no result at all: never ran');
assert.equal(compare(withTest({ status: 'skipped', results: [{ status: 'skipped' }] }), '').failures.length, 0, 'a test that skips itself is only skipped');
assert.equal(compare(withTest({ status: 'skipped', results: [{ status: 'interrupted' }] }), '').failures.length, 1, 'interrupted');
res = run(write('err.json', JSON.stringify({ ...ok, errors: [{ message: 'Error: demo did not stop\n at x' }] })), empty);
assert.equal(res.status, 1); assert.match(res.stdout, /RUN ERROR Error: demo did not stop/);
const skipping = write('skip.json', JSON.stringify(withTest({ status: 'skipped', results: [{ status: 'skipped' }] })));
res = spawnSync(process.execPath, [tool, '--json', skipping, '--baseline', empty, '--max-skipped', '0'], { encoding: 'utf8' });
assert.equal(res.status, 1); assert.match(res.stdout, /TOO MANY SKIPPED/);
res = spawnSync(process.execPath, [tool, '--json', skipping, '--baseline', empty, '--max-skipped', '1'], { encoding: 'utf8' });
assert.equal(res.status, 0, res.stdout);

// Sharded run (nightly-e2e.yml): one report per shard, merged into ONE verdict. The tool is given every shard's file, so a report that is not there is exit 2.
const shardFile = (n, title, status = 'expected') => write(`results-shard${n}.json`, JSON.stringify({ suites: [{ file: `s${n}.spec.ts`, title: `s${n}.spec.ts`, specs: [test(`s${n}.spec.ts`, title, status), test(`s${n}.spec.ts`, `${title} two`, 'expected')] }] }));
const shards = (over = {}) => [1, 2, 3, 4].map((n) => over[n] ?? shardFile(n, `S${n}-01: ok`));
const runShards = (files, extra = []) => spawnSync(process.execPath, [tool, ...files.flatMap((f) => ['--json', f]), '--baseline', empty, '--max-skipped', '31', ...extra], { encoding: 'utf8' });
assert.equal(mergeReports([report, ok]).suites.length, 3, 'merging joins the suites of the reports');
assert.equal(readReport(mergeReports([report, ok])).length, readReport(report).length + readReport(ok).length);
res = runShards(shards());
assert.equal(res.status, 0, 'four clean shards pass: ' + res.stdout + res.stderr);
assert.match(res.stdout, /8 tests, 0 failing/, 'the tests of all shards are counted together');
// Mutant: a failing test in shard 3 must fail the verdict, named in full.
res = runShards(shards({ 3: shardFile(3, 'S3-01: broken', 'unexpected') }));
assert.equal(res.status, 1, 'a failing test in shard 3 fails the merged verdict');
assert.match(res.stdout, /NEW FAILURE s3\.spec\.ts > S3-01: broken/);
// ...and a failure the baseline lists is known, whichever shard it is in.
res = spawnSync(process.execPath, [tool, ...shards({ 3: shardFile(3, 'S3-01: broken', 'unexpected') }).flatMap((f) => ['--json', f]), '--baseline', write('b3.txt', 's3.spec.ts > S3-01: broken\n')], { encoding: 'utf8' });
assert.equal(res.status, 0, 'a listed failure in a shard is known: ' + res.stdout);
// Mutant: a shard report that is missing is exit 2, never a pass (the other three are clean).
for (const missing of [1, 2, 3, 4]) {
  const files = shards();
  files[missing - 1] = path.join(dir, `no-such-shard${missing}.json`);
  res = runShards(files);
  assert.equal(res.status, 2, `shard ${missing} report missing must fail`);
  assert.match(res.stderr, /cannot read .*no-such-shard/);
}
res = runShards(shards({ 2: write('garbled.json', '{"suites": [') }));
assert.equal(res.status, 2, 'an unreadable shard report fails');
res = runShards(shards({ 4: write('hollow.json', JSON.stringify({ suites: [] })) }));
assert.equal(res.status, 2, 'a shard report with no tests means that shard did not run');
assert.match(res.stderr, /hollow\.json has no tests/);
res = runShards(shards({ 4: write('hollow.json', JSON.stringify({ suites: [] })) }), ['--allow-empty-inputs']);
assert.equal(res.status, 0, 'by-hand title filter: a shard with nothing to run is allowed: ' + res.stdout + res.stderr);
res = runShards([write('h1.json', '{"suites":[]}'), write('h2.json', '{"suites":[]}')], ['--allow-empty-inputs']);
assert.equal(res.status, 2, 'all shards empty is still "the run did not happen"');
// A run error in one shard fails the merged run; the skips of the shards are added before the limit.
res = runShards(shards({ 1: write('err1.json', JSON.stringify({ suites: ok.suites, errors: [{ message: 'Error: demo did not stop' }] })) }));
assert.equal(res.status, 1); assert.match(res.stdout, /RUN ERROR Error: demo did not stop/);
const skipper = (n, count) => write(`skip${n}.json`, JSON.stringify({ suites: [{ file: `k${n}.spec.ts`, title: `k${n}.spec.ts`, specs: [test(`k${n}.spec.ts`, 'K: ok', 'expected'), ...Array.from({ length: count }, (_, i) => test(`k${n}.spec.ts`, `K-${i}: skips`, 'skipped'))] }] }));
res = runShards([skipper(1, 8), skipper(2, 8), skipper(3, 8), skipper(4, 8)]);
assert.equal(res.status, 1, '32 total skips exceed the limit of 31 while each shard is under it');
assert.match(res.stdout, /TOO MANY SKIPPED 32 tests skipped, the limit is 31/);
res = runShards([skipper(1, 8), skipper(2, 8), skipper(3, 8), skipper(4, 7)]);
assert.equal(res.status, 0, '31 total skips pass: ' + res.stdout);
res = runShards([shardFile(1, 'S1-01: ok'), shardFile(1, 'S1-01: ok')]);
assert.equal(res.status, 2, 'the same report twice (a shard counted double, another missing) fails');
res = spawnSync(process.execPath, [tool, '--json', '--baseline', empty], { encoding: 'utf8' });
assert.equal(res.status, 2, '--json with no file is a usage error');

// The nightly matrix, the spec shard planner and the verdict must use the same shard count.
const wf = fs.readFileSync(path.join(here, '..', '..', '.github', 'workflows', 'nightly-e2e.yml'), 'utf8').replace(/\r\n/g, '\n');
const matrix = /matrix:\n\s+shard: \[([0-9, ]+)\]/.exec(wf);
assert.ok(matrix, 'nightly-e2e.yml has a shard matrix');
const count = matrix[1].split(',').length;
assert.deepEqual(matrix[1].split(',').map((x) => Number(x)), Array.from({ length: count }, (_, i) => i + 1), 'the shards are numbered 1..N');
const checkPlan = `node tools/ci/shard-e2e-specs.mjs --check --of ${count}\n`;
assert.ok(wf.includes(checkPlan) && wf.indexOf(checkPlan) < wf.indexOf('- name: Run the e2e suite'), 'check the whole shard plan before running e2e');
assert.ok(wf.includes(`node ../ci/shard-e2e-specs.mjs --shard "\${{ matrix.shard }}" --of ${count})`), 'select the matrix shard from the same plan');
const playwrightRuns = wf.match(/^\s+npx playwright test .+$/gm) ?? [];
assert.deepEqual(playwrightRuns.map((cmd) => cmd.trim()), [
  'npx playwright test --trace off --grep "$GREP" --pass-with-no-tests "${specs[@]}"',
  'npx playwright test --trace off "${specs[@]}"',
], 'both Playwright runs use the planned files and a title filter may match nothing in one shard');
assert.ok(wf.includes(`seq 1 ${count})`), `the verdict reads the reports of shards 1 to ${count}`);
assert.match(wf, /E2E_REPORT: .*results-shard\$\{\{ matrix\.shard \}\}\.json/, 'each shard writes its own report file');
assert.match(wf, /name: e2e-report-shard\$\{\{ matrix\.shard \}\}/, 'each shard uploads its own artifact');
assert.match(wf, /fail-fast: false/, 'one failed shard does not cancel the others');
const verdictJob = wf.slice(wf.indexOf('\n  verdict:'));
assert.match(verdictJob, /name: e2e \(ubuntu-24\.04\)\n/, 'the verdict job keeps the old job name');
assert.match(verdictJob, /needs: e2e\n/);
assert.match(verdictJob, /if: \$\{\{ !cancelled\(\) \}\}/, 'the verdict runs after a failed shard');
assert.match(verdictJob, /--baseline tools\/ci\/e2e-linux-known-failures\.txt .*--max-skipped 31/, 'nightly verdict uses the configured baseline and skip limit');
assert.match(verdictJob, /needs\.e2e\.result/, 'a shard job that did not succeed fails the verdict');
assert.ok(!/compare-e2e-failures[^\n]*results\.json/.test(wf), 'no compare of a single unsharded report is left');

// The wiring of .github/workflows/ui-audit.yml: the matrix, `--shard N/M` and `--expect` must name the same number of shards, and the merge must not be skippable.
const ua = fs.readFileSync(path.join(here, '..', '..', '.github', 'workflows', 'ui-audit.yml'), 'utf8').replace(/\r\n/g, '\n');
const uaMatrix = /\n  shard:\n[\s\S]*?matrix:\n\s+os: \[[^\]]+\]\n\s+shard: \[([0-9, ]+)\]/.exec(ua);
assert.ok(uaMatrix, 'ui-audit.yml has a shard matrix on the shard job');
const uaCount = uaMatrix[1].split(',').length;
assert.deepEqual(uaMatrix[1].split(',').map((x) => Number(x)), Array.from({ length: uaCount }, (_, i) => i + 1), 'the audit shards are numbered 1..N');
assert.ok(uaCount >= 2, 'the audit is really split');
assert.ok(ua.includes(`node run-audit.mjs --shard \${{ matrix.shard }}/${uaCount}\n`), `the audit run says --shard \${{ matrix.shard }}/${uaCount}`);
assert.ok(ua.includes(`--expect ${uaCount} `), `the merge expects ${uaCount} shard reports`);
assert.ok(ua.includes(`for n in ${Array.from({ length: uaCount }, (_, i) => i + 1).join(' ')}; do`), `the merge reads the reports of shards 1 to ${uaCount}`);
assert.match(ua, /name: ui-audit-shard-\$\{\{ matrix\.os \}\}-\$\{\{ matrix\.shard \}\}/, 'each shard uploads its own artifact');
assert.match(ua, /pattern: ui-audit-shard-\$\{\{ matrix\.os \}\}-\*/, 'the merge downloads the shard artifacts of its own system');
assert.equal((ua.match(/fail-fast: false/g) || []).length, 2, 'one failed shard or system does not cancel the others');
assert.match(ua, /\n    name: audit \(\$\{\{ matrix\.os \}\}\)\n/, 'the merge job keeps the old job name "audit (<os>)"');
const uaMerge = ua.slice(ua.indexOf('\n  merge:'));
assert.match(uaMerge, /needs: shard\n/);
assert.match(uaMerge, /if: \$\{\{ !cancelled\(\) \}\}/, 'the merge runs after a failed shard');
assert.match(uaMerge, /needs\.shard\.result/, 'a shard job that did not succeed fails the merge');
assert.match(uaMerge, /merge-shards\.mjs --out report /);
assert.match(uaMerge, /name: ui-audit-report-\$\{\{ matrix\.os \}\}/, 'the merged report keeps its old artifact name');
// Checker tests once (shard 1), strict-CSP run once (shard 2), as in the single job; the audit step runs in every shard.
assert.match(ua, /name: Checker tests\n\s+[^\n]*\n\s+if: \$\{\{ matrix\.shard == 1 \}\}/);
assert.match(ua, /name: Strict-CSP run \(BL-323\)\n\s+[^\n]*\n[^\n]*\n\s+if: \$\{\{ matrix\.shard == 2 \}\}/);
assert.equal((ua.match(/npm run csp/g) || []).length, 1, 'the strict-CSP run is in one shard only');
assert.equal((ua.match(/npm run selftest/g) || []).length, 1, 'the self-test is in one shard only');

fs.rmSync(dir, { recursive: true, force: true });
console.log('compare-e2e-failures: all checks passed');
