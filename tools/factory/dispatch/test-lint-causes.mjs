import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import { plan } from '../conduct/planner.mjs';
import { createStore } from './store.mjs';
import { lintCauses, lintRequestLog } from './lint-causes.mjs';

const now = Date.parse('2026-12-09T12:00:00Z');
const script = fileURLToPath(new URL('./lint-causes.mjs', import.meta.url));

function fixture(t) {
  const local = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-causes-'));
  t.after(() => fs.rmSync(local, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: local };
  const dir = path.join(local, 'Unravis', 'factory');
  fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, 'dispatch-starts.jsonl'), '');
  const store = createStore({ env, now: () => now });
  const add = (kind, evidence = 'owner-visible/42', key = 'demo') => store.createRequest({
    actionKey: key, kind: 'judge', context: { item: 'demo', gate: 'prepush', cause: { kind, evidence } },
  });
  return { dir, store, add };
}

test('timer-cause-violation', async (t) => {
  const f = fixture(t);
  const request = await f.add('timer');
  const claimed = await f.store.claim(request.id, 60_000);
  await f.store.markSubmitting(request.id, claimed.lease.token);
  fs.writeFileSync(path.join(f.dir, 'dispatch-starts.jsonl'), `${JSON.stringify({
    id: request.id, actionKey: request.actionKey, kind: request.kind, context: { item: 'demo' }, startedAt: now,
  })}\n`);
  const result = lintRequestLog({ dir: f.dir });
  assert.equal(result.ok, false);
  assert.ok(result.errors.some((error) => error.includes('disallowed cause')));
  const cli = spawnSync(process.execPath, [script, f.dir], { encoding: 'utf8', windowsHide: true });
  assert.equal(cli.status, 1);
  assert.match(cli.stderr, /disallowed cause/u);
});

test('owner-request-ok', async (t) => {
  const f = fixture(t);
  await f.add('request', 'direction/1');
  assert.deepEqual(lintRequestLog({ dir: f.dir }), { ok: true, errors: [] });
  const cli = spawnSync(process.execPath, [script, f.dir], { encoding: 'utf8', windowsHide: true });
  assert.equal(cli.status, 0);
  assert.match(cli.stdout, /causes OK/u);
});

test('failed-gate-ok', async (t) => {
  const f = fixture(t);
  await f.add('failed-gate', 'gate-result/42');
  assert.deepEqual(lintRequestLog({ dir: f.dir }), { ok: true, errors: [] });
});

test('missing-cause-violation', async (t) => {
  const f = fixture(t);
  await f.store.createRequest({ actionKey: 'demo', kind: 'judge', context: { item: 'demo' } });
  const result = lintRequestLog({ dir: f.dir });
  assert.equal(result.ok, false);
  assert.ok(result.errors.some((error) => error.includes('missing or disallowed cause')));
});

test('other-visible-causes-and-evidence', async (t) => {
  const f = fixture(t);
  for (const kind of ['decision', 'pull-request', 'batch-threshold']) await f.add(kind, `${kind}/1`, kind);
  assert.equal(lintRequestLog({ dir: f.dir }).ok, true);
  for (const evidence of ['', '   ', 'unknown', 'N/A']) {
    const request = await f.add('request', evidence, `bad-${evidence}`);
    assert.equal(lintCauses([request], []).ok, false);
  }
  const request = await f.add('schedule', 'decision/1', 'schedule');
  assert.equal(lintCauses([request], []).ok, false);
});

test('journal-binds-to-durable-request', async (t) => {
  const f = fixture(t);
  const request = await f.add('pull-request', 'pr/42');
  const claimed = await f.store.claim(request.id, 60_000);
  await f.store.markSubmitting(request.id, claimed.lease.token);
  const saved = await f.store.getRequest(request.id);
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  const start = { id: saved.id, actionKey: saved.actionKey, kind: saved.kind,
    context: { item: 'demo', gate: 'prepush' }, startedAt: now };
  const journal = path.join(f.dir, 'dispatch-starts.jsonl');
  fs.writeFileSync(journal, `${JSON.stringify(start)}\n`);
  assert.equal(lintRequestLog({ dir: f.dir }).ok, true);
  for (const changed of [{ id: 'f'.repeat(64) }, { actionKey: 'other' }, { kind: 'implement' },
    { context: { item: 'other' } }, { startedAt: null }]) {
    fs.writeFileSync(journal, `${JSON.stringify({ ...start, ...changed })}\n`);
    assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  }
  fs.writeFileSync(journal, '{invalid\n');
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
});

test('unknown-and-corrupt-history-fails-closed', async (t) => {
  const f = fixture(t);
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  assert.equal(lintCauses(null, []).ok, false);
  assert.equal(lintCauses([], null).ok, false);
  const request = await f.add('request');
  assert.equal(lintCauses([{ ...request, clientRef: undefined }], []).ok, false);
  const file = path.join(f.dir, 'requests', `${request.id}.json`);
  fs.writeFileSync(file, '{bad');
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  assert.equal(fs.readFileSync(file, 'utf8'), '{bad');
  fs.writeFileSync(file, JSON.stringify(request));
  fs.unlinkSync(path.join(f.dir, 'dispatch-starts.jsonl'));
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  fs.writeFileSync(path.join(f.dir, 'dispatch-starts.jsonl'), '');
  fs.writeFileSync(`${file}.bad-123`, '{}');
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
});

test('usage-exhaustion-plans-wait-at-reset', () => {
  const head = 'a'.repeat(40);
  const repo = { full_name: 'owner/repo' };
  const item = { item: 'demo', stage: 'implement', stages: { implement: {} },
    links: { pr: 42, branch: 'demo', backlog: [] }, blockers: [] };
  const pr = { number: 42, state: 'open', head: { sha: head, ref: 'demo', repo },
    base: { ref: 'develop', repo }, html_url: 'https://example.test/pr/42' };
  const facts = { generatedAt: new Date(now).toISOString(),
    usageResetAt: { pct7d: now + 7200000 },
    github: { value: { pulls: [pr], heads: { [head]: { checkRuns: [], statuses: [] } },
      truncated: { pulls: false, heads: { [head]: { checkRuns: false, statuses: false } } } } },
    items: { demo: { prepush: { result: { schema: '1', head, testedHead: head, base: 'b'.repeat(40),
      startedAt: 'now', runId: 'run', secs: 1, dirty: false, scope: 'full', verdict: 'fail',
      required: ['test'], steps: [{ id: 'test', status: 'failed', secs: 1, logFile: 'log' }],
      failing: { step: 'test', tail: ['failed'], class: 'assertion' } }, evidence: 'gate/42' },
    packets: { state: 'pass', rev: head, evidence: 'packets/42' }, requiredChecks: ['fast-build'] } } };
  const usage = { value: { label: 'proxy', pct5h: 10, pct7d: 95 }, observedAt: facts.generatedAt };
  const actions = plan(facts, [item], [], [], usage);
  assert.equal(actions.length, 1);
  assert.equal(actions[0].kind, 'wait');
  assert.match(actions[0].why, /reserve/iu);
  assert.equal(actions[0].command.at, new Date(now + 7200000).toISOString());
  assert.equal(actions[0].guard.recheckAt, actions[0].command.at);
  assert.equal(actions.some((action) => action.kind === 'claude'), false);
});
