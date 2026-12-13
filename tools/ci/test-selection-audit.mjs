// Tests for tools/ci/selection-audit.mjs (fixtures only, `gh` is injected, no network).
//   node --test --test-reporter=tap tools/ci/test-selection-audit.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import { parseFailedTests, networkCause, classify, summarize, renderMarkdown, renderJson, main } from './selection-audit.mjs';

const run = (id, created, o = {}) => ({
  id, sha: `sha${id}`, createdAt: created, updatedAt: created, conclusion: 'failure', failedJobs: [], tests: [], network: false, ...o,
});

test('parseFailedTests ignores echoed commands and strips timings', () => {
  const log = [
    "+ echo '--- FAIL: TestEchoed (0.00s)'",
    'run: echo "--- FAIL: TestQuoted"',
    '--- FAIL: TestA (0.98s)',
    '    --- FAIL: TestA/sub_one (0.10s)',
    'go-test\tRun tests\t2026-12-01T10:00:00.1234567Z --- FAIL: TestB (1.50s)',
    '--- FAIL: TestA (0.98s)',
  ].join('\n');
  assert.deepEqual(parseFailedTests(log), ['TestA', 'TestA/sub_one', 'TestB']);
});

test('networkCause needs a network error and no FAIL lines', () => {
  assert.equal(networkCause('Get "https://proxy.golang.org/x": net/http: TLS handshake timeout'), true);
  assert.equal(networkCause('dial tcp: i/o timeout\n--- FAIL: TestX (0.1s)'), false);
  assert.equal(networkCause('compile error: undefined: foo'), false);
});

test('the same test in two failing runs within 24 h is escape-suspect', () => {
  const runs = [run(2, '2026-12-02T09:00:00Z', { tests: ['TestA'] }), run(1, '2026-12-01T20:00:00Z', { tests: ['TestA', 'TestB'] })];
  const { classified } = classify(runs, { quarantined: new Set() });
  assert.deepEqual(classified.map((r) => r.class), ['escape-suspect', 'escape-suspect']);
});

test('the same test 3 days apart is flake-suspect', () => {
  const runs = [run(2, '2026-12-04T09:00:00Z', { tests: ['TestA'] }), run(1, '2026-12-01T09:00:00Z', { tests: ['TestA'] })];
  const { classified } = classify(runs, { quarantined: new Set() });
  assert.deepEqual(classified.map((r) => r.class), ['flake-suspect', 'flake-suspect']);
});

test('quarantined wins over repeat, network wins over both', () => {
  const runs = [
    run(3, '2026-12-02T10:00:00Z', { tests: ['TestQ'] }),
    run(2, '2026-12-02T09:00:00Z', { tests: ['TestQ'] }),
    run(1, '2026-12-02T08:00:00Z', { network: true }),
  ];
  const { classified } = classify(runs, { quarantined: new Set(['TestQ']) });
  assert.deepEqual(classified.map((r) => r.class), ['quarantined', 'quarantined', 'network']);
});

test('cancelled runs are counted as superseded and never classified', () => {
  const runs = [run(3, '2026-12-03T09:00:00Z', { conclusion: 'cancelled', tests: ['TestA'] }), run(2, '2026-12-02T09:00:00Z', { conclusion: 'success' }), run(1, '2026-12-01T09:00:00Z', { tests: ['TestA'] })];
  const { classified, superseded } = classify(runs, { quarantined: new Set() });
  assert.equal(superseded, 1);
  assert.deepEqual(classified.map((r) => [r.id, r.class]), [[1, 'flake-suspect']]);
});

test('summarize counts minutes and ranks top tests', () => {
  const runs = [
    run(4, '2026-12-04T10:00:00Z', { conclusion: 'success' }),
    run(3, '2026-12-03T10:00:00Z', { updatedAt: '2026-12-03T10:30:00Z', tests: ['TestA', 'TestB'] }),
    run(2, '2026-12-03T08:00:00Z', { updatedAt: '2026-12-03T08:15:00Z', tests: ['TestA'] }),
    run(1, '2026-11-20T08:00:00Z', { conclusion: 'cancelled' }),
  ];
  const { classified } = classify(runs, { quarantined: new Set() });
  const s = summarize(classified, runs);
  assert.deepEqual(s.totals, { runs: 4, success: 1, failure: 2, cancelled: 1 });
  assert.equal(s.failureRate, 0.6667);
  assert.equal(s.failingMinutes, 45);
  assert.deepEqual(s.classes, { network: 0, quarantined: 0, 'escape-suspect': 2, 'flake-suspect': 0 });
  assert.deepEqual(s.topTests[0], { test: 'TestA', failingRuns: 2, classes: ['escape-suspect'] });
  assert.equal(s.topTests[1].test, 'TestB');
  assert.equal(renderJson(s), renderJson(summarize(classified, runs)));
  assert.ok(renderMarkdown(s).includes('66.7%'));
});

test('the CLI with an injected gh prints Markdown with the failure rate', async () => {
  const calls = [];
  const gh = (args) => {
    calls.push(args);
    const a = args.join(' ');
    if (a.startsWith('run list')) return JSON.stringify([
      { databaseId: 2, conclusion: 'failure', headSha: 'bbbbbbbb', createdAt: '2026-12-02T09:00:00Z', updatedAt: '2026-12-02T09:10:00Z' },
      { databaseId: 1, conclusion: 'success', headSha: 'aaaaaaaa', createdAt: '2026-12-01T09:00:00Z', updatedAt: '2026-12-01T09:10:00Z' },
    ]);
    if (a.includes('--json jobs')) return JSON.stringify({ jobs: [{ name: 'go-tests', conclusion: 'failure' }, { name: 'lint', conclusion: 'success' }] });
    if (a.includes('--log-failed')) return '--- FAIL: TestZ (0.5s)\n';
    throw new Error(`unexpected gh call: ${a}`);
  };
  let out = '', err = '';
  const code = await main(['--repo', 'o/r', '--quarantine', '/nonexistent/flaky.txt'], { gh, stdout: (s) => { out += s; }, stderr: (s) => { err += s; } });
  assert.equal(code, 0, err);
  assert.ok(out.includes('Failure rate: 50.0%'), out);
  assert.ok(out.includes('TestZ') && out.includes('go-tests'));
  assert.ok(calls.every((c) => !c.includes('repo view')), 'explicit --repo skips repo view');
});

test('usage error exits 2', async () => {
  let err = '';
  const code = await main(['--bogus'], { gh: () => { throw new Error('must not run'); }, stdout: () => {}, stderr: (s) => { err += s; } });
  assert.equal(code, 2);
  assert.ok(err.includes('usage'));
  assert.equal(await main(['--limit', 'abc'], { gh: () => '', stdout: () => {}, stderr: () => {} }), 2);
});

test('indented go test lines and NEW FAILURE lines count; a GOPROXY echo is not a network error', () => {
  const log = [
    "go-race (4/4)\tUNKNOWN STEP\t2026-12-12T01:21:10.5751740Z GOPROXY='https://proxy.golang.org,direct'",
    'go-race (4/4)\tUNKNOWN STEP\t2026-12-12T01:25:18.1775166Z NEW FAILURE api-audit-explorer/internal/blackbox.TestDiskBudgetPollBetweenReadsAllocatesNothing',
    'go-race (4/4)\tUNKNOWN STEP\t2026-12-12T01:25:18.1777311Z     | --- FAIL: TestDiskBudgetPollBetweenReadsAllocatesNothing (0.00s)',
  ].join('\n');
  assert.deepEqual(parseFailedTests(log), ['TestDiskBudgetPollBetweenReadsAllocatesNothing']);
  assert.equal(networkCause(log), false);
  assert.equal(networkCause('pkg\tSTEP\t2026-12-11T13:37:39.5Z ##[error]read "https://proxy.golang.org/x/@v/y.zip": EOF'), true);
});
