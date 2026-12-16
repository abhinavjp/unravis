import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { collect } from '../board/collect.mjs';
import { plan } from '../conduct/planner.mjs';
import { readGithub, readPullLookups } from './github.mjs';
import { observe } from './index.mjs';
import { Budget, createRunner, unknown } from './lib.mjs';

const routingUrl = new URL('../routing.json', import.meta.url);
const routing = JSON.parse(await fs.readFile(routingUrl, 'utf8'));
const [requiredCheck] = routing.requiredChecks;
const runnerByteCap = 1024 * 1024;

function fixture(options = {}) {
  const { pulls = [], checks = {}, statuses = {}, workflows = [], runs = {}, failure } = options;
  const calls = [];
  const requests = [];
  const bounded = createRunner({ maxBytes: runnerByteCap, exec: async (_command, [, url]) => {
    const [path, query] = url.split('?');
    const params = new URLSearchParams(query);
    const page = Number(params.get('page') ?? 1);
    const size = Number(params.get('per_page'));
    let rows;
    let key;
    if (path.endsWith('/pulls')) {
      rows = pulls.filter((pull) => !params.has('state') || pull.state === params.get('state'));
      if (params.get('sort') === 'updated') rows = [...rows].sort((a, b) => Date.parse(b.updated_at) - Date.parse(a.updated_at));
    }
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
    requests.push(args);
    const failed = typeof failure === 'function' ? failure(url) : failure && unknown(failure);
    return failed ?? bounded.gh(args);
  } };
  return { runner, calls, requests, clone: () => fixture(options) };
}
const pr = (number, sha, state = 'open') => ({
  number, state, updated_at: '2026-12-01T00:00:00Z', merged_at: state === 'closed' ? '2026-01-01' : null, head: { sha },
});
const now = () => Date.parse('2026-12-10T12:00:00Z');
// Observation and failure timestamps are generated per read, not fixture data.
function comparable(value) {
  return JSON.parse(JSON.stringify(value, (key, entry) =>
    key === 'observedAt' || key === 'since' ? '<timestamp>' : entry));
}
const read = async (f, options = {}) => {
  const sequential = await readGithub({ runner: f.runner, now, ...options, concurrency: 1 });
  const parallel = await readGithub({ runner: f.clone().runner, now, ...options, concurrency: 4 });
  assert.deepEqual(comparable(parallel), comparable(sequential));
  return sequential;
};

test('890-pulls-with-bounded-reads', async () => {
  const open = [1, 446, 890].map((number) => pr(number, `sha-${number}`));
  open[0].updated_at = '2020-01-01T00:00:00Z';
  const closedNumbers = Array.from({ length: 890 }, (_, i) => i + 1).filter((number) => ![1, 446, 890].includes(number));
  const recent = closedNumbers.slice(0, 20).map((number) => pr(number, `recent-${number}`, 'closed'));
  const unmerged = closedNumbers.slice(20, 87).map((number) => ({ ...pr(number, `unmerged-${number}`, 'closed'), merged_at: null }));
  const old = closedNumbers.slice(87).map((number) => ({
    ...pr(number, `old-${number}`, 'closed'), updated_at: '2026-01-01T00:00:00Z',
  }));
  const pulls = [...open, ...recent, ...unmerged, ...old];
  const f = fixture({ pulls });
  const { value } = await read(f);
  assert.deepEqual(value.pulls, [open[1], open[2], open[0], ...recent]);
  assert.equal(value.truncated.pulls, false);
  assert.deepEqual(Object.keys(value.heads), ['sha-446', 'sha-890', 'sha-1']);
  assert.equal(f.calls.filter((url) => url.includes('/pulls?')).length, 3);
  assert.equal(f.calls.filter((url) => url.includes('/check-runs?')).length, 3);
  assert.equal(f.calls.filter((url) => url.includes('/statuses?')).length, 3);
  assert.equal(f.calls.length, 10);
  assert.ok(f.calls.filter((url) => url.includes('/pulls?')).length < 8);
  const requests = f.requests.filter((args) => args[1].includes('/pulls?'));
  assert.ok(requests.every((args) => args[2] === '--jq' && args[3] === requests[0][3] && args[3].includes('map(del(')));
});

test('complete-pulls-unblock-conductor-and-board', async () => {
  const at = '2026-12-10T12:00:00.000Z';
  const repo = { full_name: 'owner/repo' };
  const open = new Set([1, 446, 890]);
  const pulls = Array.from({ length: 890 }, (_, i) => {
    const number = i + 1;
    const pull = pr(number, number.toString(16).padStart(40, '0'), open.has(number) ? 'open' : 'closed');
    pull.head.ref = number === 2 ? 'delivered' : `branch-${number}`;
    pull.head.repo = repo;
    pull.base = { ref: 'develop', repo };
    pull.merge_commit_sha = 'a'.repeat(40);
    if (number > 81 && pull.state === 'closed') pull.updated_at = '2026-01-01T00:00:00Z';
    return pull;
  });
  const states = ['planning', 'building', 'checking', 'delivered'].map((item, i) => ({
    item, stage: ['discover', 'implement', 'review', 'implement'][i], stages: {},
    links: { pr: null, branch: item, thread: null, backlog: [] }, blockers: [],
  }));
  const snapshots = [
    { ref: 'origin/develop', items: Object.fromEntries(states.map((state) => [state.item, { value: state }])) },
    ...pulls.filter((pull) => pull.state === 'open').map((pull) => ({ ref: pull.head.sha, items: {} })),
  ];
  const board = (github) => {
    const facts = { generatedAt: at, github, git: { snapshots, links: [], divergences: [] } };
    const actions = plan(facts, [states[3]], [], []);
    return { actions, snapshot: collect({ facts, conductor: { plan: actions, passTime: at }, rounds: [], now: () => Date.parse(at) }) };
  };
  const incomplete = board(await read(fixture({ pulls }), { pullCap: 60 }));
  assert.ok(incomplete.actions.some((action) => action.why === 'Pull list is incomplete, so the merged branch match is unverified'));
  assert.ok(incomplete.snapshot.lanes.every((lane) => lane.count.unknown));

  const complete = board(await read(fixture({ pulls })));
  assert.ok(complete.actions.some((action) => action.command?.type === 'link' && action.command.pr === 2));
  assert.equal(complete.actions.some((action) => action.why === 'Pull list is incomplete, so the merged branch match is unverified'), false);
  assert.deepEqual(complete.snapshot.lanes.map((lane) => lane.count.values), [[1], [1], [1], [1]]);
  assert.ok(complete.snapshot.lanes.every((lane) => !lane.count.unknown));
});

test('pull-cap-boundaries', async () => {
  const pulls = Array.from({ length: 1500 }, (_, i) => pr(i + 1, `sha-${i + 1}`, 'closed'));
  for (const [count, pullCap, truncated, pages] of [
    [950, 950, false, 16], // Exact cap, short final page.
    [1020, undefined, true, 17], // Default cap, full final page cannot prove the end.
    [1000, undefined, false, 17], // Exact default cap, short final page proves the end.
    [960, 960, true, 16], // Exact cap, full final page cannot prove the end.
    [960, 1000, false, 17], // Full page below the cap, then an empty page.
    [960, 961, false, 17], // A spare slot permits the empty page to prove the end.
    [951, 950, true, 16], // A short page can still contain rows beyond the cap.
    [1500, undefined, true, 17],
  ]) {
    const f = fixture({ pulls: pulls.slice(0, count) });
    const { value } = await read(f, { pullCap });
    assert.deepEqual(value.pulls, pulls.slice(0, Math.min(count, pullCap ?? 1000)));
    assert.equal(value.truncated.pulls, truncated, `${count} pulls, cap ${pullCap}`);
    assert.equal(f.calls.filter((url) => url.includes('/pulls?')).length, pages + 1);
  }
});

test('open-cap-boundaries-do-not-limit-closed-list', async () => {
  const open = Array.from({ length: 61 }, (_, i) => pr(i + 1, 'shared'));
  const closed = [pr(100, 'merged', 'closed')];
  for (const [count, cap, truncated, pages] of [[60, 60, true, 1], [60, 61, false, 2], [61, 60, true, 1], [60, 59, true, 1]]) {
    const f = fixture({ pulls: [...open.slice(0, count), ...closed] });
    const { value } = await read(f, { pullCap: cap });
    assert.equal(value.truncated.pulls, truncated);
    assert.equal(value.pulls.length, Math.min(count, cap) + 1);
    assert.deepEqual(value.pulls.at(-1), closed[0]);
    assert.equal(f.calls.filter((url) => url.includes('/pulls?state=open')).length, pages);
    assert.equal(f.calls.filter((url) => url.includes('/pulls?state=closed')).length, 1);
  }
});

test('closed-horizon-reached-including-cap-boundary', async () => {
  const recent = Array.from({ length: 60 }, (_, i) => pr(i + 1, 'merged', 'closed'));
  const atHorizon = { ...pr(61, 'edge', 'closed'), updated_at: '2026-11-10T12:00:00Z' };
  const stale = { ...pr(62, 'stale', 'closed'), updated_at: '2026-11-10T11:59:59Z' };
  const older = Array.from({ length: 300 }, (_, i) => ({ ...pr(i + 63, 'old', 'closed'), updated_at: '2026-01-01T00:00:00Z' }));
  const f = fixture({ pulls: [...recent, atHorizon, stale, ...older] });
  const { value } = await read(f, { pullCap: 62 });
  assert.deepEqual(value.pulls, [...recent, atHorizon]);
  assert.equal(value.truncated.pulls, false);
  assert.equal(f.calls.filter((url) => url.includes('/pulls?state=closed')).length, 2);

  // A stale row beyond the cap cannot prove that all recent rows were retained.
  const capped = await read(fixture({ pulls: [...recent, atHorizon, stale, ...older] }), { pullCap: 60 });
  assert.equal(capped.value.truncated.pulls, true);
  const insidePage = await read(fixture({ pulls: [...recent.slice(0, 3), stale] }), { pullCap: 2 });
  assert.equal(insidePage.value.truncated.pulls, true);
  const wider = await read(fixture({ pulls: [atHorizon, stale] }), { closedHorizonDays: 31 });
  assert.deepEqual(wider.value.pulls, [atHorizon, stale]);
});

test('invalid-pagination-and-horizon-fail-closed', async () => {
  for (const options of [{ pullCap: 0 }, { closedHorizonDays: -1 }, { closedHorizonDays: NaN }, { now: () => NaN }]) {
    const f = fixture();
    assert.equal((await read(f, options)).unknown, true);
    assert.equal(f.calls.length, 0);
  }
});

test('invalid-concurrency-fails-closed', async () => {
  for (const concurrency of [0, -1, 1.5, NaN, Infinity, Number.MAX_SAFE_INTEGER + 1]) {
    const f = fixture();
    assert.equal((await readGithub({ runner: f.runner, concurrency })).unknown, true);
    assert.equal(f.calls.length, 0);
  }
});

test('invalid-closed-updated-at-fails-closed', async () => {
  for (const updated_at of [undefined, 'not-a-date']) {
    const f = fixture({ pulls: [pr(1, 'open'), { ...pr(2, 'closed', 'closed'), updated_at }], workflows: [{ id: 1, name: 'nightly' }] });
    const { value } = await read(f);
    assert.equal(value.pulls.reason, 'invalid response');
    assert.deepEqual(value.heads, value.pulls);
    assert.deepEqual(value.truncated.pulls, value.pulls);
    assert.equal(value.advisoryWorkflows.length, 1);
  }
});

test('failed-later-pull-page-remains-unknown', async () => {
  const pulls = Array.from({ length: 150 }, (_, i) => pr(i + 1, `sha-${i + 1}`, 'closed'));
  const f = fixture({
    pulls,
    failure: (url) => url.includes('/pulls?state=closed') && url.endsWith('&page=2') ? unknown('rate-limit') : undefined,
  });
  const { value } = await read(f);
  assert.equal(value.pulls.unknown, true);
  assert.equal(value.pulls.reason, 'rate-limit');
  assert.deepEqual(value.truncated.pulls, value.pulls);
  assert.deepEqual(value.heads, value.pulls);
  assert.deepEqual(value.truncated.heads, value.pulls);
  assert.equal(f.calls.filter((url) => url.includes('/pulls?')).length, 3);

  const firstClosed = fixture({
    pulls: [pr(1, 'open')],
    failure: (url) => url.includes('/pulls?state=closed') ? unknown('timeout') : undefined,
  });
  const firstResult = await read(firstClosed);
  assert.equal(firstResult.value.pulls.reason, 'timeout');
  assert.deepEqual(firstResult.value.heads, firstResult.value.pulls);
  assert.deepEqual(firstResult.value.truncated.pulls, firstResult.value.pulls);
  assert.equal(firstClosed.calls.some((url) => url.includes('/commits/')), false);

  const probe = fixture({
    pulls: Array.from({ length: 960 }, (_, i) => pr(i + 1, `sha-${i + 1}`, 'closed')),
    failure: (url) => url.includes('/pulls?') && url.endsWith('&page=17') ? unknown('timeout') : undefined,
  });
  const probeResult = await read(probe, { pullCap: 961 });
  assert.equal(probeResult.value.pulls.unknown, true);
  assert.equal(probeResult.value.pulls.reason, 'timeout');
  assert.deepEqual(probeResult.value.truncated.pulls, probeResult.value.pulls);
  assert.equal(probe.calls.filter((url) => url.includes('/pulls?')).length, 18);
});

test('paging-to-cap', async () => {
  const pulls = [pr(1, 'a'), pr(2, 'b'), pr(3, 'c'),
    ...Array.from({ length: 60 }, (_, i) => pr(i + 4, `merged-${i}`, 'closed'))];
  const f = fixture({ pulls });
  const result = await read(f, { cap: 3, perPage: 2 });
  assert.deepEqual(result.value.pulls.map((p) => p.number), pulls.map((p) => p.number));
  assert.equal(f.calls.filter((url) => url.includes('/pulls?')).length, 3);
  assert.ok(f.calls.filter((url) => url.includes('/pulls?')).every((url) => url.includes('per_page=60')));
  assert.ok(f.calls.filter((url) => url.includes('/check-runs?') || url.includes('/statuses?')
    || url.includes('/actions/workflows?')).every((url) => url.includes('per_page=2')));
});
test('truncated-flag', async () => {
  const full = await read(fixture({
    pulls: [pr(1, 'a'), pr(2, 'b'),
      ...Array.from({ length: 58 }, (_, i) => pr(i + 3, `merged-${i}`, 'closed'))],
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

test('default-pr-pages-and-runner-byte-cap', async () => {
  const pulls = Array.from({ length: 100 }, (_, i) => ({ ...pr(i + 1, 'a'), body: 'x'.repeat(15_000) }));
  assert.ok(Buffer.byteLength(JSON.stringify(pulls)) > runnerByteCap);
  assert.ok(Buffer.byteLength(JSON.stringify(pulls.slice(0, 60))) < runnerByteCap);
  const oversized = await fixture({ pulls }).runner.gh(['api', 'repos/{owner}/{repo}/pulls?per_page=100']);
  assert.equal(oversized.reason, 'output-cap');

  const smallPulls = pulls.map((pull) => ({ ...pull, body: 'x'.repeat(5_000) }));
  assert.ok(Buffer.byteLength(JSON.stringify(smallPulls.slice(0, 60))) < runnerByteCap);
  const f = fixture({ pulls: smallPulls });
  const result = await read(f);
  assert.equal(result.value.pulls.length, 100);
  assert.equal(result.value.truncated.pulls, false);
  assert.deepEqual(f.calls.filter((url) => url.includes('/pulls?')), [
    ...Array.from({ length: 2 }, (_, i) =>
      `repos/{owner}/{repo}/pulls?state=open&sort=updated&direction=desc&per_page=60&page=${i + 1}`),
    'repos/{owner}/{repo}/pulls?state=closed&sort=updated&direction=desc&per_page=60&page=1',
  ]);
  const clamped = await read(f, { perPage: 100, pullCap: 100 });
  assert.equal(clamped.value.pulls.length, 100);
});

test('oversized-pr-page-leaves-workflows-observed', async () => {
  const pulls = Array.from({ length: 61 }, (_, i) => pr(i + 1, 'a'));
  pulls[60].body = 'x'.repeat(runnerByteCap);
  const f = fixture({ pulls, workflows: [{ id: 1, name: 'nightly' }] });
  const { value } = await read(f);
  assert.equal(value.pulls.unknown, true);
  assert.equal(value.pulls.reason, 'output-cap');
  assert.deepEqual(value.heads, value.pulls);
  assert.deepEqual(value.truncated.pulls, value.pulls);
  assert.deepEqual(value.truncated.heads, value.pulls);
  assert.equal(value.advisoryWorkflows[0].workflow.name, 'nightly');
  assert.equal(value.truncated.advisoryWorkflows, false);
  assert.equal(f.calls.filter((url) => url.includes('/pulls?')).length, 2);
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

test('parallel-pool-reduces-seven-day-observer-time', async () => {
  const current = Date.now();
  const recent = Array.from({ length: 840 }, (_, i) => ({
    ...pr(i + 10, `merged-${i}`, 'closed'), updated_at: new Date(current - 86400000).toISOString(),
  }));
  const stale = Array.from({ length: 60 }, (_, i) => ({
    ...pr(i + 1000, `old-${i}`, 'closed'), updated_at: new Date(current - 40 * 86400000).toISOString(),
  }));
  const workflows = Array.from({ length: 4 }, (_, i) => ({ id: i + 1, name: `workflow-${i}` }));
  const data = { pulls: [...[1, 2, 3].map((n) => pr(n, `head-${n}`)), ...recent, ...stale], workflows };
  const delay = Number(process.env.GITHUB_TEST_DELAY_MS ?? 30);

  async function measure(concurrency, throughObserver = false) {
    const f = fixture(data);
    let active = 0;
    let maxActive = 0;
    const started = [];
    const runner = { gh: async (args) => {
      started.push(args[1]);
      maxActive = Math.max(maxActive, ++active);
      try {
        await new Promise((resolve) => setTimeout(resolve, delay));
        return await f.runner.gh(args);
      } finally {
        active--;
      }
    } };
    const start = performance.now();
    const result = throughObserver
      ? (await observe({
        runner, budgetMs: 12000, hubs: {},
        readers: { git: ({ heads }) => ({ value: heads }), usage: () => ({}), sessions: () => ({}) },
      })).github
      : await readGithub({ runner, now: () => current, ...(concurrency === 4 ? {} : { concurrency }), closedHorizonDays: 7 });
    return { result, elapsed: performance.now() - start, maxActive, started };
  }

  const sequential = await measure(1);
  const parallel = await measure(4);
  const observer = await measure(4, true);
  assert.deepEqual(comparable(parallel.result), comparable(sequential.result));
  assert.deepEqual(comparable(observer.result), comparable(sequential.result));
  assert.equal(sequential.maxActive, 1);
  assert.equal(parallel.maxActive, 4);
  assert.equal(observer.maxActive, 4);
  assert.ok(parallel.elapsed < sequential.elapsed * 0.65, `${parallel.elapsed} vs ${sequential.elapsed} ms`);
  if (delay === 1000) assert.ok(observer.elapsed < 12000, `observer took ${observer.elapsed} ms`);
  assert.equal(sequential.started.length, 27);
  assert.equal(parallel.started.length, 29); // Two bounded speculative closed pages.
  assert.ok(parallel.started[0].includes('state=open'));
  assert.ok(parallel.started[1].includes('state=closed'));
  for (const part of ['/check-runs?', '/statuses?', '/actions/workflows?', '/runs?']) {
    assert.equal(parallel.started.filter((url) => url.includes(part)).length,
      sequential.started.filter((url) => url.includes(part)).length);
  }
  assert.ok(parallel.started.filter((url) => url.includes('state=closed')).every((url) =>
    Number(new URLSearchParams(url.split('?')[1]).get('page')) <= 17));
  console.log(`  delayed calls: sequential ${sequential.elapsed.toFixed(0)}ms, parallel ${parallel.elapsed.toFixed(0)}ms, observe ${observer.elapsed.toFixed(0)}ms`);
});

test('speculative-pages-stop-in-order-and-ignore-later-failures', async () => {
  const recent = Array.from({ length: 60 }, (_, i) => pr(i + 1, `recent-${i}`, 'closed'));
  const stale = Array.from({ length: 60 }, (_, i) => ({
    ...pr(i + 61, `stale-${i}`, 'closed'), updated_at: '2020-01-01T00:00:00Z',
  }));
  for (const [failurePage, reason, expected] of [[3, 'timeout', null], [2, 'rate-limit', 'rate-limit']]) {
    const f = fixture({
      pulls: [...recent, ...stale],
      failure: (url) => url.includes('state=closed') && url.endsWith(`&page=${failurePage}`) ? unknown(reason) : undefined,
    });
    const runner = { gh: async (args) => {
      if (args[1].includes('state=closed') && args[1].endsWith('&page=2')) await new Promise((r) => setTimeout(r, 20));
      return f.runner.gh(args);
    } };
    const result = await readGithub({ runner, now, concurrency: 4 });
    assert.ok(f.calls.some((url) => url.includes('state=closed') && url.endsWith('&page=3')));
    if (expected) assert.equal(result.value.pulls.reason, expected);
    else {
      assert.deepEqual(result.value.pulls, recent);
      assert.equal(result.value.truncated.pulls, false);
    }
  }

  const bothFail = fixture({
    pulls: recent,
    failure: (url) => url.includes('state=closed') && url.endsWith('&page=2') ? unknown('timeout')
      : url.includes('state=closed') && url.endsWith('&page=3') ? unknown('rate-limit') : undefined,
  });
  assert.equal((await readGithub({ runner: bothFail.runner, now, concurrency: 4 })).value.pulls.reason, 'timeout');

  // A short second page also terminates before a failed speculative third page.
  const short = fixture({
    pulls: [...recent, pr(61, 'recent', 'closed')],
    failure: (url) => url.includes('state=closed') && url.endsWith('&page=3') ? unknown('timeout') : undefined,
  });
  const shortResult = await readGithub({ runner: short.runner, now, concurrency: 4 });
  assert.equal(shortResult.value.pulls.length, 61);
  assert.equal(shortResult.value.truncated.pulls, false);
});

test('slow-speculative-failure-does-not-delay-stop', async () => {
  const pulls = [
    ...Array.from({ length: 60 }, (_, i) => pr(i + 1, 'recent', 'closed')),
    ...Array.from({ length: 60 }, (_, i) => ({ ...pr(i + 61, 'old', 'closed'), updated_at: '2020-01-01' })),
  ];
  const f = fixture({ pulls });
  let finish;
  const blocked = new Promise((resolve) => { finish = resolve; });
  let started = false;
  const runner = { gh: async (args) => {
    if (args[1].includes('state=closed') && args[1].endsWith('&page=3')) {
      started = true;
      await blocked;
      return unknown('timeout');
    }
    return f.runner.gh(args);
  } };
  try {
    const result = await Promise.race([
      readGithub({ runner, now, concurrency: 4 }),
      new Promise((resolve) => setTimeout(() => resolve(null), 500)),
    ]);
    assert.ok(started);
    assert.ok(result, 'a discarded page blocked the result');
    assert.equal(result.value.pulls.length, 60);
    assert.equal(result.value.truncated.pulls, false);
  } finally {
    finish();
  }
});

test('open-failure-does-not-wait-for-closed-pages', async () => {
  const f = fixture({ pulls: Array.from({ length: 180 }, (_, i) => pr(i + 1, 'merged', 'closed')) });
  let release;
  const blocked = new Promise((resolve) => { release = resolve; });
  const runner = { gh: async (args) => {
    if (args[1].includes('state=open')) return unknown('rate-limit');
    if (args[1].includes('state=closed')) await blocked;
    return f.runner.gh(args);
  } };
  try {
    const result = await Promise.race([
      readGithub({ runner, now, concurrency: 4 }),
      new Promise((resolve) => setTimeout(() => resolve(null), 500)),
    ]);
    assert.ok(result);
    assert.equal(result.value.pulls.reason, 'rate-limit');
    assert.deepEqual(result.value.advisoryWorkflows, []);
  } finally {
    release();
  }
});

test('out-of-order-head-and-workflow-completions-preserve-order', async () => {
  const f = fixture({
    pulls: [pr(1, 'a'), pr(2, 'b'), pr(3, 'a'), pr(4, 'c')],
    workflows: [{ id: 1, name: 'one' }, { id: 2, name: 'two' }, { id: 3, name: 'three' }],
    runs: { 1: [{ conclusion: 'failure', head_branch: 'develop' }], 3: [{ conclusion: 'failure', head_branch: 'develop' }] },
    failure: (url) => url.includes('/2/runs?') ? unknown('timeout') : undefined,
  });
  const runner = { gh: async (args) => {
    if (args[1].includes('/commits/a/') || args[1].includes('/1/runs?')) await new Promise((r) => setTimeout(r, 20));
    return f.runner.gh(args);
  } };
  const { value } = await readGithub({ runner, now, concurrency: 4 });
  assert.deepEqual(Object.keys(value.heads), ['a', 'b', 'c']);
  assert.deepEqual(value.advisoryWorkflows.map(({ workflow }) => workflow.name), ['one', 'two', 'three']);
  assert.equal(value.findings.reason, 'timeout');
  assert.deepEqual(value.findings.partial.map(({ workflow }) => workflow), ['one', 'three']);
  assert.equal(f.calls.filter((url) => url.includes('/check-runs?')).length, 3);
  assert.equal(f.calls.filter((url) => url.includes('/statuses?')).length, 3);
});

test('spent-runner-budget-stops-queued-reads', async () => {
  let clock = 0;
  let calls = 0;
  const budget = new Budget(10, () => clock);
  const base = fixture({ pulls: [pr(1, 'a'), pr(2, 'b'), pr(3, 'c')] });
  const runner = createRunner({ budget, exec: async (_command, args) => {
    calls++;
    const result = await base.runner.gh(args);
    if (args[1].includes('/commits/')) clock = 10;
    return { stdout: result.value };
  } });
  const { value } = await readGithub({ runner, now, concurrency: 4 });
  assert.equal(value.advisoryWorkflows.reason, 'budget');
  assert.ok(Object.values(value.heads).some((head) => head.checkRuns.reason === 'budget' || head.statuses.reason === 'budget'));
  assert.ok(calls <= 6);
});

const exactPr = (number, branch, state) => ({ ...pr(number, `head-${number}`, state), head: { ref: branch } });
const jsonResult = (value) => ({ value: JSON.stringify(value) });

async function lookupCache(t) {
  const dir = await fs.mkdtemp(path.join(os.tmpdir(), 'factory-pull-lookups-'));
  t.after(() => fs.rm(dir, { recursive: true, force: true }));
  return path.join(dir, 'cache.json');
}

test('exact branch lookup distinguishes empty, short and full pages', async () => {
  const branch = 'topic/a+b';
  const short = [exactPr(11, branch, 'closed')];
  const full = Array.from({ length: 10 }, (_, i) => exactPr(20 + i, 'full', 'closed'));
  const replies = [short, full, []];
  const calls = [];
  const runner = { gh: async (args) => { calls.push(args); return jsonResult(replies.shift()); } };
  const result = await readPullLookups({ runner, cachePath: null, links: [{ branch }, { branch: 'full' }, { branch: 'empty' }] });
  assert.deepEqual(calls[0].slice(0, 3), ['api', 'repos/{owner}/{repo}/pulls?state=all&head={owner}:topic%2Fa%2Bb&per_page=10', '--jq']);
  assert.ok(calls[0][3].startsWith('map(del('));
  assert.deepEqual(result.lookups, { branches: { [branch]: { complete: true, numbers: [11] },
    full: { complete: false, numbers: full.map((row) => row.number) }, empty: { complete: true, numbers: [] } }, numbers: {}, unknown: [] });
  assert.deepEqual(result.pulls, [...short, ...full]);
});

test('exact number lookup takes precedence, coalesces requests and deduplicates pulls', async () => {
  const row = exactPr(42, 'topic', 'closed');
  const calls = [];
  const runner = { gh: async (args) => {
    calls.push(args);
    return jsonResult(args[1].endsWith('/42') ? row : [row]);
  } };
  const listed = exactPr(7, 'listed', 'open');
  const result = await readPullLookups({ runner, pulls: [listed], cachePath: null,
    lookups: { numbers: { 7: true }, branches: { listed: { complete: true, numbers: [7] } } },
    links: [{ pr: 42, branch: 'unused' }, { pr: 42 }, { branch: 'topic' }, { pr: 7 }, { branch: 'listed' }] });
  assert.equal(calls.length, 2);
  assert.deepEqual(calls[0].slice(0, 3), ['api', 'repos/{owner}/{repo}/pulls/42', '--jq']);
  assert.equal(calls[1][3], `map(${calls[0][3]})`);
  assert.deepEqual(result.pulls, [listed, row]);
  assert.deepEqual(result.lookups.numbers, { 7: true, 42: true });
  assert.deepEqual(result.lookups.branches.listed, { complete: true, numbers: [7] });
});

test('merged branch result is reused by number while branch membership is read again', async (t) => {
  const cachePath = await lookupCache(t);
  const row = exactPr(42, 'topic', 'closed');
  const later = exactPr(43, 'topic', 'open');
  const calls = [];
  let rows = [row];
  const runner = { gh: async (args) => { calls.push(args[1]); return jsonResult(rows); } };
  const lookup = (links) => readPullLookups({ runner, links, cachePath });
  await lookup([{ branch: 'topic' }]);
  const hit = await lookup([{ pr: 42 }]);
  assert.equal(calls.length, 1);
  assert.deepEqual(hit.lookups.numbers, { 42: true });
  assert.deepEqual(hit.pulls, [row]);
  rows = [row, later];
  assert.deepEqual((await lookup([{ branch: 'topic' }])).lookups.branches.topic, { complete: true, numbers: [42, 43] });
  assert.equal(calls.length, 2);
  assert.deepEqual(JSON.parse(await fs.readFile(cachePath, 'utf8')), [row]);
});

test('open and missing pull lookups are read every pass', async (t) => {
  const cachePath = await lookupCache(t);
  const calls = [];
  const runner = { gh: async (args) => {
    calls.push(args[1]);
    if (args[1].endsWith('/42')) return jsonResult(exactPr(42, 'topic', 'open'));
    if (args[1].endsWith('/43')) return unknown('http 404');
    return jsonResult([]);
  } };
  const lookup = () => readPullLookups({ runner, cachePath, links: [{ pr: 42 }, { pr: 43 }, { branch: 'missing' }] });
  for (let pass = 0; pass < 2; pass++) {
    const { lookups } = await lookup();
    assert.deepEqual(lookups.numbers, { 42: true });
    assert.deepEqual(lookups.unknown, [{ number: 43, reason: 'http 404' }]);
    assert.deepEqual(lookups.branches.missing, { complete: true, numbers: [] });
  }
  assert.equal(calls.length, 6);
  await assert.rejects(fs.readFile(cachePath), { code: 'ENOENT' });
});

test('corrupt merged cache is ignored and rewritten', async (t) => {
  const cachePath = await lookupCache(t);
  const row = exactPr(42, 'topic', 'closed');
  await fs.writeFile(cachePath, '{broken');
  let calls = 0;
  const runner = { gh: async () => { calls++; return jsonResult(row); } };
  const result = await readPullLookups({ runner, cachePath, links: [{ pr: 42 }] });
  assert.equal(calls, 1);
  assert.deepEqual(result.pulls, [row]);
  assert.deepEqual(JSON.parse(await fs.readFile(cachePath, 'utf8')), [row]);
});

test('failed and mismatched exact lookups stay unknown', async () => {
  const runner = { gh: async ([, endpoint]) => endpoint.endsWith('/42') ? jsonResult(exactPr(43, 'topic', 'closed')) : unknown('rate-limit') };
  const result = await readPullLookups({ runner, cachePath: null, links: [{ branch: 'topic' }, { pr: 42 }] });
  assert.deepEqual(result, { pulls: [], lookups: { branches: {}, numbers: {}, unknown: [
    { branch: 'topic', reason: 'rate-limit' }, { number: 42, reason: 'invalid response' },
  ] } });
});

test('exact lookups cap reads at 200 and run at most four at a time', async () => {
  let calls = 0, active = 0, peak = 0;
  const runner = { gh: async () => {
    calls++;
    peak = Math.max(peak, ++active);
    await new Promise((resolve) => setImmediate(resolve));
    active--;
    return jsonResult([]);
  } };
  const links = Array.from({ length: 203 }, (_, i) => ({ branch: `topic-${i}` }));
  const { lookups } = await readPullLookups({ runner, links, cachePath: null });
  assert.equal(calls, 200);
  assert.equal(peak, 4);
  assert.equal(Object.keys(lookups.branches).length, 200);
  assert.deepEqual(lookups.unknown, links.slice(200).map((link) => ({ ...link, reason: 'lookup cap' })));
});

test('exact lookup budget stops stalled and queued reads while preserving completed rows', async () => {
  const budget = new Budget(100);
  const row = exactPr(1, 'topic', 'closed');
  const calls = [];
  const runner = { gh: async ([, endpoint]) => {
    const number = Number(endpoint.split('/').at(-1));
    calls.push(number);
    return number === 1 ? jsonResult(row) : new Promise(() => {});
  } };
  const links = Array.from({ length: 8 }, (_, i) => ({ pr: i + 1 }));
  const { pulls, lookups } = await readPullLookups({ runner, budget, links, cachePath: null });
  assert.deepEqual(calls, [1, 2, 3, 4, 5]);
  assert.deepEqual(pulls, [row]);
  assert.deepEqual(lookups.numbers, { 1: true });
  assert.deepEqual(lookups.unknown, links.slice(1).map(({ pr }) => ({ number: pr, reason: 'budget' })));
});
