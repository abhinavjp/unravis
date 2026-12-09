import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import { readGithub } from './github.mjs';
import { createRunner, unknown } from './lib.mjs';

const routingUrl = new URL('../routing.json', import.meta.url);
const routing = JSON.parse(await fs.readFile(routingUrl, 'utf8'));
const [requiredCheck] = routing.requiredChecks;
const runnerByteCap = 1024 * 1024;

function fixture({ pulls = [], checks = {}, statuses = {}, workflows = [], runs = {}, failure } = {}) {
  const calls = [];
  const bounded = createRunner({ maxBytes: runnerByteCap, exec: async (_command, [, url]) => {
    const [path, query] = url.split('?');
    const params = new URLSearchParams(query);
    const page = Number(params.get('page') ?? 1);
    const size = Number(params.get('per_page'));
    let rows;
    let key;
    if (path.endsWith('/pulls')) rows = pulls;
    else if (path.endsWith('/check-runs')) { key = 'check_runs'; rows = checks[path.split('/')[4]] ?? []; }
    else if (path.endsWith('/statuses')) rows = statuses[path.split('/')[4]] ?? [];
    else if (path.endsWith('/actions/workflows')) { key = 'workflows'; rows = workflows; }
    else {
      key = 'workflow_runs';
      rows = runs[path.split('/')[5]] ?? [];
      if (params.has('branch')) rows = rows.filter((run) => run.head_branch === params.get('branch'));
    }
    const slice = rows.slice((page - 1) * size, page * size);
    return { stdout: JSON.stringify(key ? { [key]: slice } : slice) };
  } });
  const runner = { gh: async (args) => {
    const url = args[1];
    calls.push(url);
    const failed = typeof failure === 'function' ? failure(url) : failure && unknown(failure);
    return failed ?? bounded.gh(args);
  } };
  return { runner, calls };
}
const pr = (number, sha, state = 'open') => ({ number, state, merged_at: state === 'closed' ? '2026-01-01' : null, head: { sha } });
const read = (f, options = {}) => readGithub({ runner: f.runner, ...options });

test('paging-to-cap', async () => {
  const f = fixture({ pulls: [pr(1, 'a'), pr(2, 'b'), pr(3, 'c')] });
  const result = await read(f, { cap: 3, perPage: 2 });
  assert.deepEqual(result.value.pulls.map((p) => p.number), [1, 2, 3]);
  assert.equal(f.calls.filter((url) => url.includes('/pulls?')).length, 2);
});
test('truncated-flag', async () => {
  const full = await read(fixture({
    pulls: [pr(1, 'a'), pr(2, 'b')],
    checks: { a: [{ name: requiredCheck }, { name: 'lint' }] },
    statuses: { b: [{ context: 'one' }, { context: 'two' }] },
  }), { cap: 2, pullCap: 2 });
  const complete = await read(fixture({ pulls: [pr(1, 'a')] }), { cap: 2, pullCap: 2 });
  assert.equal(full.value.truncated.pulls, true);
  assert.equal(complete.value.truncated.pulls, false);
  assert.equal(full.value.truncated.advisoryWorkflows, false);
  assert.deepEqual(full.value.truncated.heads, {
    a: { checkRuns: true, statuses: false },
    b: { checkRuns: false, statuses: true },
  });
});
test('rate-limit-unknown', async () => {
  const failures = [
    unknown('rate-limit'),
    { ...unknown('command'), stderr: 'gh: HTTP 403' },
    { ...unknown('command'), stderr: 'gh: HTTP 429' },
  ];
  for (const failed of failures) {
    const { value } = await read(fixture({ failure: () => failed }));
    assert.equal(value.pulls.unknown, true);
    assert.equal(value.pulls.reason, 'rate-limit');
    assert.ok(Number.isFinite(Date.parse(value.pulls.since)));
  }
});
test('gh-missing-unknown', async () => {
  const { value } = await read(fixture({ failure: 'command' }));
  assert.equal(value.pulls.unknown, true);
  assert.equal(value.pulls.reason, 'command');

  const failure = () => ({ ...unknown('command'), stderr: 'spawn gh ENOENT' });
  const missing = await read(fixture({ failure }));
  assert.equal(missing.value.pulls.unknown, true);
  assert.equal(missing.value.pulls.reason, 'gh-missing');

  const apiError = await read(fixture({ failure: () => ({ ...unknown('command'), stderr: 'gh: Not Found (HTTP 404)' }) }));
  assert.equal(apiError.value.pulls.reason, 'command');
});
test('advisory-red-workflow-finding', async () => {
  const failure = { conclusion: 'failure', head_branch: 'develop', created_at: '2026-01-02', html_url: 'https://example.test/actions/runs/1' };
  const f = fixture({
    workflows: [{ id: 1, name: 'nightly' }, { id: 2, name: 'Fast gate' }],
    runs: { 1: [
      { conclusion: 'success', head_branch: 'topic', created_at: '2026-01-03' },
      failure,
      { conclusion: 'success', head_branch: 'develop', created_at: '2026-01-01' },
    ], 2: [failure] },
  });
  const result = await read(f);
  assert.equal(result.value.findings[0].workflow, 'nightly');
  assert.equal(result.value.findings[0].run.conclusion, 'failure');
  assert.equal(result.value.advisoryWorkflows.length, 1);
  assert.deepEqual(result.value.findings[0].run, failure);
  assert.deepEqual(f.calls.filter((url) => url.includes('/runs?')), [
    'repos/{owner}/{repo}/actions/workflows/1/runs?branch=develop&per_page=1',
  ]);
});
test('workflow-named-like-a-required-check-is-advisory', async () => {
  const f = fixture({
    workflows: [{ id: 1, name: requiredCheck }],
    runs: { 1: [{ conclusion: 'failure', head_branch: 'develop' }] },
  });
  const { value } = await read(f);
  assert.deepEqual(value.findings.map((finding) => finding.workflow), [requiredCheck]);
});
test('required-check-per-head', async () => {
  const f = fixture({
    pulls: [pr(1, 'a'), pr(2, 'b')],
    checks: {
      a: [{ name: requiredCheck, conclusion: 'success' }],
      b: [{ name: 'Fast gate', conclusion: 'success' }, { name: requiredCheck, conclusion: 'failure' }],
    },
    statuses: { b: [{ context: requiredCheck, state: 'failure' }] },
  });
  const result = await read(f);
  assert.equal(result.value.heads.a.requiredChecks[0].checkRuns[0].conclusion, 'success');
  assert.equal(result.value.heads.b.requiredChecks[0].checkRuns[0].conclusion, 'failure');
  assert.equal(result.value.heads.b.requiredChecks[0].statuses[0].state, 'failure');
  assert.equal(result.value.heads.b.requiredChecks[0].checkRuns.length, 1);
});
test('required-checks-default-to-routing-file', async (t) => {
  const extraCheck = { name: 'another-required-check', status: 'in_progress', conclusion: null };
  const f = fixture({ pulls: [pr(1, 'a')], checks: { a: [extraCheck] } });
  const initial = await read(f);
  assert.deepEqual(initial.value.heads.a.requiredChecks.map((check) => check.name), routing.requiredChecks);

  // Change the contents returned for the real path without writing to routing.json.
  const readFile = fs.readFile;
  const changed = { ...routing, requiredChecks: [...routing.requiredChecks, extraCheck.name] };
  t.mock.method(fs, 'readFile', async (url, ...args) => url.href === routingUrl.href
    ? JSON.stringify(changed)
    : readFile(url, ...args));
  const updated = await read(f);
  const required = updated.value.heads.a.requiredChecks;
  assert.deepEqual(required.map((check) => check.name), changed.requiredChecks);
  assert.deepEqual(required.at(-1).checkRuns, [extraCheck]);
});
test('duplicate-prs-for-item', async () => {
  const f = fixture({ pulls: [pr(1, 'a'), pr(2, 'a')] });
  const result = await read(f);
  assert.deepEqual(result.value.pulls.map((p) => p.number), [1, 2]);
  assert.equal(f.calls.filter((url) => url.includes('/check-runs?')).length, 1);
});

test('default-pr-pages-stay-under-runner-byte-cap', async () => {
  const pulls = Array.from({ length: 100 }, (_, i) => ({ ...pr(i + 1, 'a'), body: 'x'.repeat(15_000) }));
  const f = fixture({ pulls });
  assert.ok(Buffer.byteLength(JSON.stringify(pulls)) > runnerByteCap);
  assert.ok(Buffer.byteLength(JSON.stringify(pulls.slice(0, 20))) < runnerByteCap);
  const oversized = await f.runner.gh(['api', 'repos/{owner}/{repo}/pulls?per_page=100']);
  assert.equal(oversized.reason, 'output-cap');
  f.calls.length = 0;

  const result = await read(f);
  // The live repo has hundreds of PRs: the default list stops at 60 and says so, instead of 25+ pages and ~2 calls per PR.
  assert.equal(result.value.pulls.length, 60);
  assert.equal(result.value.truncated.pulls, true);
  assert.deepEqual(f.calls.filter((url) => url.includes('/pulls?')), Array.from({ length: 3 }, (_, i) =>
    `repos/{owner}/{repo}/pulls?state=all&sort=updated&direction=desc&per_page=20&page=${i + 1}`));
  const clamped = await read(f, { perPage: 100, pullCap: 100 });
  assert.equal(clamped.value.pulls.length, 100);
});

test('oversized-pr-page-leaves-workflows-observed', async () => {
  const pulls = Array.from({ length: 21 }, (_, i) => pr(i + 1, 'a'));
  pulls[20].body = 'x'.repeat(runnerByteCap);
  const f = fixture({ pulls, workflows: [{ id: 1, name: 'nightly' }] });
  const { value } = await read(f);
  assert.equal(value.pulls.unknown, true);
  assert.equal(value.pulls.reason, 'output-cap');
  assert.deepEqual(value.heads, value.pulls);
  assert.deepEqual(value.truncated.pulls, value.pulls);
  assert.deepEqual(value.truncated.heads, value.pulls);
  assert.equal(value.advisoryWorkflows[0].workflow.name, 'nightly');
  assert.equal(value.truncated.advisoryWorkflows, false);
});

test('one-head-check-failure-leaves-other-results-observed', async () => {
  const f = fixture({
    pulls: [pr(1, 'a'), pr(2, 'b')],
    checks: { b: [{ name: requiredCheck, conclusion: 'success' }] },
    statuses: { a: [{ context: requiredCheck, state: 'success' }] },
    workflows: [{ id: 1, name: 'nightly' }],
    failure: (url) => {
      if (url.includes('/commits/a/check-runs?')) throw Object.assign(new Error('gh failed'), { stderr: 'gh: HTTP 401' });
    },
  });
  const { value } = await read(f);
  assert.equal(value.pulls.length, 2);
  assert.equal(value.heads.a.checkRuns.unknown, true);
  assert.equal(value.heads.a.checkRuns.reason, 'auth');
  assert.deepEqual(value.heads.a.requiredChecks[0].checkRuns, value.heads.a.checkRuns);
  assert.equal(value.heads.a.requiredChecks[0].statuses[0].state, 'success');
  assert.deepEqual(value.truncated.heads.a.checkRuns, value.heads.a.checkRuns);
  assert.equal(value.truncated.heads.a.statuses, false);
  assert.equal(value.heads.b.requiredChecks[0].checkRuns[0].conclusion, 'success');
  assert.equal(value.advisoryWorkflows[0].workflow.name, 'nightly');
});

test('workflow-list-failure-leaves-pulls-and-heads-observed', async () => {
  const f = fixture({
    pulls: [pr(1, 'a')],
    checks: { a: [{ name: requiredCheck, conclusion: 'success' }] },
    failure: (url) => url.includes('/actions/workflows?') ? unknown('timeout') : undefined,
  });
  const { value } = await read(f);
  assert.equal(value.pulls.length, 1);
  assert.equal(value.heads.a.requiredChecks[0].checkRuns[0].conclusion, 'success');
  assert.equal(value.advisoryWorkflows.unknown, true);
  assert.equal(value.advisoryWorkflows.reason, 'timeout');
  assert.deepEqual(value.findings, value.advisoryWorkflows);
  assert.deepEqual(value.truncated.advisoryWorkflows, value.advisoryWorkflows);
});

test('one-workflow-run-failure-keeps-other-red-findings', async () => {
  const f = fixture({
    workflows: [{ id: 1, name: 'nightly' }, { id: 2, name: 'audit' }],
    runs: { 2: [{ conclusion: 'failure', head_branch: 'develop' }] },
    failure: (url) => url.includes('/1/runs?') ? unknown('output-cap') : undefined,
  });
  const { value } = await read(f);
  assert.equal(value.advisoryWorkflows[0].latest.unknown, true);
  assert.equal(value.advisoryWorkflows[0].latest.reason, 'output-cap');
  assert.equal(value.advisoryWorkflows[1].latest.conclusion, 'failure');
  assert.equal(value.findings.unknown, true);
  assert.equal(value.findings.reason, 'output-cap');
  assert.deepEqual(value.findings.partial.map((finding) => finding.workflow), ['audit']);
});

test('merged-pr-heads-are-not-read', async () => {
  const f = fixture({ pulls: [pr(1, 'a'), { ...pr(2, 'b', 'closed'), merged_at: '2026-12-01T00:00:00Z' }], checks: { a: [{ name: requiredCheck }] } });
  const result = await read(f);
  assert.equal(result.value.pulls.length, 2);
  assert.deepEqual(Object.keys(result.value.heads), ['a']);
  assert.equal(f.calls.some((url) => url.includes('/commits/b/')), false);
});
