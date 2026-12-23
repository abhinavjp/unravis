// node --test tools/factory/learn/test-ci-lessons.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { analyse, causesOf, collect, judgeFix, main, redHours, stages, summary } from './ci-lessons.mjs';

const H = 3600000, T = Date.parse('2026-12-23T12:00:00Z');
const stamp = (lines) => lines.map((l) => `2026-12-23T07:50:25.0384468Z ${l}`).join('\n');
const END = '##[error]Process completed with exit code 1.';
const job = (step, workflow = 'Fast gate', name = 'ci-tools') => ({ workflow, job: name, steps: [step] });
const run = (at, result, causes, more = {}) => ({ id: at, workflow: 'Fast gate', event: 'pull_request', branch: 'b', at, result, minutes: 7, attempt: 1, ...(causes ? { causes } : {}), ...more });

test('real log shapes give a cause that is the same from run to run', () => {
  assert.deepEqual(causesOf(job('Checks that always run (tests of the CI tools, action pins)'), stamp(['Failed commands:', '  node --test tools/x.mjs (exit 1, signal none)', 'tool tests: 1 ok', END])), ['tool test: node --test tools/x.mjs']);
  // Notes that look like errors come before the real failure.
  assert.deepEqual(causesOf(job('Go - tests of the affected packages (Linux)'), stamp(['##[error]internal/store/a.go: read by internal/leakcheck', 'NEW FAILURE api-audit-explorer/internal/bbsql.TestNamed', '    | --- FAIL: TestNamed (0.00s)', END])), ['test: TestNamed']);
  assert.deepEqual(causesOf(job('Go - lint (only code changed since develop)'), stamp(['##[error]internal/a_test.go:362:27: G202: SQL string concatenation (gosec)', END])), ['lint: gosec']);
  assert.deepEqual(causesOf(job('Release scripts - checksum self-test', 'CI'), stamp(['FAIL scope marker: exe containing marker is ok Scope marker check failed for rc.99 (exit 1):', END])), ['release self-test: scope marker: exe containing marker is ok']);
});

test('the pull request text step: new form, old form, and a matrix rule that is not about the text', () => {
  const now = 'Pull request text (backlog id, reuse map)', old = 'Parity (UI change needs CLI, MCP and Code mode)';
  assert.deepEqual(causesOf(job(now), stamp(['ok   Parity', 'FAIL Backlog id', 'FAIL Parity', END])).map((c) => c.split(':')[0]), ['Backlog id', 'Parity']);
  assert.match(causesOf(job(old), stamp(['R5: FAIL', END]))[0], /^Blackbox matrix and reuse map:/);
  assert.match(causesOf(job(old), stamp(['R3: FAIL', END]))[0], /^Blackbox matrix R3:/);
});

test('an unknown log still names the job and the step, and a deleted log does not throw', () => {
  assert.deepEqual(causesOf(job('Something new', 'CI', 'web (1/4)'), ''), ['CI / web: Something new']);
});

test('red hours: from the first failure to the next success, cut to the window, still open at the end', () => {
  const r = (h, result) => ({ at: T - h * H, result });
  assert.equal(redHours([r(10, 'success'), r(8, 'failure'), r(6, 'failure'), r(5, 'success')], T - 24 * H, T), 3);
  assert.equal(redHours([r(30, 'failure'), r(20, 'success'), r(1, 'failure')], T - 24 * H, T), 5);
  assert.equal(redHours([r(3, 'cancelled')], T - 24 * H, T), 0);
});

test('a fix is judged on enough runs, and a cause that comes back is said', () => {
  const fix = { id: 'F', cause: '^Parity:', mergedAt: new Date(T - 100 * H).toISOString() };
  const before = Array.from({ length: 40 }, (_, i) => run(T - (101 + i) * H, i < 10 ? 'failure' : 'success', i < 10 ? ['Parity: x'] : null));
  const after = (hits, n = 40) => Array.from({ length: n }, (_, i) => run(T - (1 + i) * H, i < hits ? 'failure' : 'success', i < hits ? ['Parity: x'] : null));
  assert.equal(judgeFix(fix, [...before, ...after(0, 5)], T).verdict, 'too early');
  assert.equal(judgeFix(fix, [...before, ...after(0)], T).verdict, 'working');
  assert.equal(judgeFix(fix, [...before, ...after(2)], T).verdict, 'better');
  assert.equal(judgeFix(fix, [...before, ...after(9)], T).verdict, 'not working');
  assert.equal(judgeFix({ ...fix, mergedAt: null }, before, T).verdict, 'not merged');
});

test('the bottleneck is the slowest median step, and a pull request without a green run is left out', () => {
  const p = (a, b, c) => ({ firstCommitAt: T, openedAt: T + a * 60000, greenAt: T + (a + b) * 60000, mergedAt: T + (a + b + c) * 60000 });
  const s = stages([p(60, 9, 3), p(50, 8, 2), p(40, 7, 1), { ...p(1, 1, 999), greenAt: null }]);
  assert.equal(s.pulls, 3);
  assert.match(s.bottleneck, /^writing and checks/);
  assert.equal(stages([]).bottleneck, null);
});

test('only new things are read: a second call reads no log twice; the cap leaves the rest for the next call', async () => {
  const at = new Date(T - H).toISOString();
  const calls = [];
  const api = async (route) => {
    calls.push(route);
    if (route.includes('/actions/runs?')) return { workflow_runs: route.includes(new Date(T).toISOString().slice(0, 19)) ? [1, 2, 3].map((id) => ({ id, name: 'Fast gate', event: 'pull_request', head_branch: `b${id}`, head_sha: 's', status: 'completed', conclusion: 'failure', created_at: at, updated_at: at, run_started_at: at, run_attempt: 1 })) : [] };
    if (route.includes('/jobs?')) return { jobs: [{ id: 9, name: 'ci-tools', conclusion: 'failure', steps: [{ name: 'S', conclusion: 'failure' }] }, { id: 8, name: 'fast-build', conclusion: 'failure', steps: [] }] };
    if (route.includes('/logs')) return stamp(['Failed commands:', '  node a.mjs (exit 1, signal none)', END]);
    return [];
  };
  const state = { v: 1, cursor: 0, runs: {}, pulls: {} };
  await collect(state, { now: T, cap: 2, api });
  assert.equal(calls.filter((c) => c.includes('/logs')).length, 2);
  assert.equal(analyse(state, { now: T }).unread, 1);
  await collect(state, { now: T, cap: 2, api });
  await collect(state, { now: T, cap: 2, api });
  assert.equal(calls.filter((c) => c.includes('/logs')).length, 3);
  const text = summary(analyse(state, { now: T }));
  assert.match(text, /tool test: node a\.mjs: 3 runs, 3 branch\(es\)/);
  assert.doesNotMatch(summary(analyse(state, { now: T, fixes: [{ id: 'X', title: 't', cause: 'node a', mergedAt: null }] })), /^- tool test/m);
});

test('GitHub away: exit 2 and the saved state stays as it was', async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'ci-lessons-'));
  try {
    const file = path.join(dir, 's.json');
    fs.writeFileSync(file, '{"v":1,"cursor":5,"runs":{},"pulls":{}}');
    const out = [];
    assert.equal(await main(['--state', file], { out: (l) => out.push(l), now: T, api: async () => { throw new Error('offline'); } }), 2);
    assert.match(out[0], /could not be read: offline/);
    assert.equal(JSON.parse(fs.readFileSync(file, 'utf8')).cursor, 5);
  } finally { fs.rmSync(dir, { recursive: true, force: true }); }
});

test('the list of fixes is valid: known form, a working pattern, a backlog id', () => {
  const fixes = JSON.parse(fs.readFileSync(new URL('./ci-fixes.json', import.meta.url), 'utf8'));
  const backlog = fs.readFileSync(new URL('../../../docs/BACKLOG.md', import.meta.url), 'utf8');
  for (const f of fixes) {
    assert.ok(new RegExp(f.cause) && f.title);
    assert.ok(f.mergedAt === null || Number.isFinite(Date.parse(f.mergedAt)), f.id);
    assert.ok(backlog.includes(f.id), `${f.id} is not in docs/BACKLOG.md`);
  }
});
