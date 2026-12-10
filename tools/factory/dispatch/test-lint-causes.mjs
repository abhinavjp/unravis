import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';
import { plan } from '../conduct/planner.mjs';
import { createStore } from './store.mjs';
import { causeKinds } from './dispatch.mjs';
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
  const add = (kind, evidence = 'BL-123', key = 'demo') => store.createRequest({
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
  await f.add('request', 'docs/BACKLOG.md#BL-123');
  assert.deepEqual(lintRequestLog({ dir: f.dir }), { ok: true, errors: [] });
  const cli = spawnSync(process.execPath, [script, f.dir], { encoding: 'utf8', windowsHide: true });
  assert.equal(cli.status, 0);
  assert.match(cli.stdout, /causes OK/u);
});

test('failed-gate-ok', async (t) => {
  const f = fixture(t);
  await f.add('failed-gate', `prepush ${'a'.repeat(40)}`);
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
  for (const [kind, evidence] of [['decision', 'R12'], ['pull-request', 'owner/repo#42']]) {
    await f.add(kind, evidence, kind);
  }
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
  const request = await f.add('pull-request', 'https://github.com/owner/repo/pull/42');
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
  assert.equal(lintRequestLog({ dir: f.dir }).ok, true);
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
  assert.equal(lintRequestLog({ dir: f.dir }).ok, true);
  fs.writeFileSync(path.join(f.dir, 'dispatch-starts.jsonl'), '');
  fs.writeFileSync(`${file}.bad-123`, '{}');
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
});

test('evidence-must-reference-an-event-of-its-kind', async (t) => {
  const f = fixture(t);
  const request = await f.add('request');
  const check = (kind, evidence) => lintCauses([{ ...request, context: {
    ...request.context, cause: { kind, evidence },
  } }], []);
  const good = {
    request: ['BL-123', 'TSK-14.6', 'docs/BACKLOG.md#BL-1', 'Complete TSK-14.6.',
      'https://github.com/owner/repo/issues/42', 'https://github.com/owner/repo/pull/42',
      'https://gitlab.com/group/subgroup/repo/-/merge_requests/42', 'https://example.com/issues/42',
      'https://jira.example.com/browse/APP-123'],
    decision: ['R12', 'D-4'],
    'failed-gate': ['prepush abcdef1', 'prepush failed at abcdef1', `fast-build ${'A'.repeat(40)}`],
    'pull-request': ['https://github.com/owner/repo/pull/42', 'See https://github.com/owner/repo/pull/42.',
      'owner/repo#42'],
  };
  for (const [kind, values] of Object.entries(good)) {
    for (const evidence of values) assert.equal(check(kind, evidence).ok, true, `${kind}: ${evidence}`);
  }
  const bad = {
    request: ['anything', 'R12', 'BL-xyz', 'TSK-14', 'TSK-14.6.2', 'https://example.com/something/42'],
    decision: ['BL-123', 'D-', 'Rxyz'],
    'failed-gate': ['prepush', 'abcdef1', 'prepush abcdef', `prepush ${'a'.repeat(41)}`],
    'pull-request': ['#42', 'owner/repo', 'https://github.com/owner/repo/issues/42',
      'https://github.com.evil.test/owner/repo/pull/42'],
  };
  for (const [kind, values] of Object.entries(bad)) {
    for (const evidence of values) assert.equal(check(kind, evidence).ok, false, `${kind}: ${evidence}`);
  }
});

test('timer-words-are-rejected-even-with-valid-event-evidence', async (t) => {
  const f = fixture(t);
  const request = await f.add('request');
  const examples = ['cron every 5 min', 'retry', 'wait for usage reset', 'timer', 'poll',
    'interval', 'sleep', 'every 5 minutes', 'schedule', 'wake', 'CRON', 'polling', 'scheduled'];
  for (const evidence of examples) {
    for (const value of [evidence, `BL-123 ${evidence}`]) {
      const cause = { kind: 'request', evidence: value };
      assert.equal(lintCauses([{ ...request, context: { ...request.context, cause } }], []).ok, false, value);
    }
  }
  for (const [kind, evidence] of [['decision', 'R12'], ['failed-gate', 'prepush abcdef1'],
    ['pull-request', 'owner/repo#42']]) {
    const cause = { kind, evidence: `${evidence} retry` };
    assert.equal(lintCauses([{ ...request, context: { ...request.context, cause } }], []).ok, false, kind);
  }
});

test('usage-wait-requires-reset-and-action-reference', async (t) => {
  const f = fixture(t);
  const request = await f.add('request');
  const check = (context) => lintCauses([{ ...request, status: 'Waiting for usage',
    context: { ...request.context, ...context } }], []);
  const waitAction = 'a'.repeat(64);
  assert.equal(check({ waitUntil: '2026-12-09T14:00:00Z', waitAction }).ok, true);
  assert.equal(check({ waitUntil: '2000-01-01T00:00:00.000Z', waitAction }).ok, true);
  assert.equal(check({ waitUntil: '2026-12-09T15:00:00+01:00', waitAction }).ok, true);
  for (const waitUntil of [undefined, null, '', 'tomorrow', '2026-02-30T12:00:00Z',
    '2026-12-09', '2026-12-09T12:00:00', 1796810400000]) {
    assert.equal(check({ waitUntil, waitAction }).ok, false, String(waitUntil));
  }
  for (const action of [undefined, null, '', '  ', 'unknown']) {
    assert.equal(check({ waitUntil: '2026-12-09T14:00:00Z', waitAction: action }).ok, false, String(action));
  }
  assert.equal(lintCauses([request], []).ok, true);
  const waiting = await f.store.createRequest({ actionKey: 'wait', kind: 'judge', status: 'Waiting for usage',
    context: { ...request.context, waitUntil: '2026-12-09T14:00:00Z', waitAction } });
  assert.equal(lintRequestLog({ dir: f.dir }).ok, true);
  const file = path.join(f.dir, 'requests', `${waiting.id}.json`);
  fs.writeFileSync(file, JSON.stringify({ ...waiting, context: { ...waiting.context, waitAction: null } }));
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  const cli = spawnSync(process.execPath, [script, f.dir], { encoding: 'utf8', windowsHide: true });
  assert.equal(cli.status, 1);
  assert.match(cli.stderr, /usage wait/u);
});

test('missing-history-is-empty-but-unreadable-history-fails', async (t) => {
  const f = fixture(t);
  const journal = path.join(f.dir, 'dispatch-starts.jsonl');
  fs.unlinkSync(journal);
  assert.deepEqual(lintRequestLog({ dir: f.dir }), { ok: true, errors: [] });
  assert.deepEqual(lintRequestLog({ dir: path.join(f.dir, 'not-created') }), { ok: true, errors: [] });
  const cli = spawnSync(process.execPath, [script, f.dir], { encoding: 'utf8', windowsHide: true });
  assert.equal(cli.status, 0);
  const defaultCli = spawnSync(process.execPath, [script], { encoding: 'utf8', windowsHide: true,
    env: { ...process.env, LOCALAPPDATA: path.dirname(path.dirname(f.dir)) } });
  assert.equal(defaultCli.status, 0);
  const request = await f.add('request');
  assert.equal(lintRequestLog({ dir: f.dir }).ok, true);
  const claimed = await f.store.claim(request.id, 60_000);
  await f.store.markSubmitting(request.id, claimed.lease.token);
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  fs.mkdirSync(journal);
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  fs.rmdirSync(journal);
  fs.writeFileSync(journal, '');
  const folder = path.join(f.dir, 'requests');
  const original = fs.readdirSync;
  try {
    fs.readdirSync = (...args) => {
      if (args[0] === folder) throw Object.assign(new Error('access denied'), { code: 'EACCES' });
      return original(...args);
    };
    assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  } finally {
    fs.readdirSync = original;
  }
  const originalRead = fs.readFileSync;
  try {
    fs.readFileSync = (...args) => {
      if (args[0] === journal) throw Object.assign(new Error('access denied'), { code: 'EACCES' });
      return originalRead(...args);
    };
    assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  } finally {
    fs.readFileSync = originalRead;
  }
  const originalStat = fs.lstatSync;
  try {
    fs.readdirSync = (...args) => {
      if (args[0] === folder) throw Object.assign(new Error('dangling link'), { code: 'ENOENT' });
      return original(...args);
    };
    fs.lstatSync = (...args) => args[0] === folder ? {} : originalStat(...args);
    assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  } finally {
    fs.readdirSync = original;
    fs.lstatSync = originalStat;
  }
});

test('dispatcher-incompatible-batch-threshold-is-rejected', async (t) => {
  const f = fixture(t);
  await f.add('batch-threshold', 'batch:3');
  const result = lintRequestLog({ dir: f.dir });
  assert.equal(result.ok, false);
  assert.ok(result.errors.some((error) => error.includes('disallowed cause')));
  assert.equal(causeKinds.has('batch-threshold'), false);
  // Demonstrate that the lint tracks the dispatcher's set, including future additions.
  try {
    causeKinds.add('batch-threshold');
    assert.equal(lintRequestLog({ dir: f.dir }).ok, true);
    const request = await f.add('batch-threshold', 'batch:three', 'invalid-batch');
    assert.equal(lintCauses([request], []).ok, false);
  } finally {
    causeKinds.delete('batch-threshold');
  }
});

test('usage-exhaustion-plans-wait-at-reset', async (t) => {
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
  const f = fixture(t);
  const request = await f.add('request');
  await f.store.setStatus(request.id, 'Waiting for usage', {
    result: { decision: 'wait', recheckAt: now + 7200000 },
  });
  assert.equal(lintRequestLog({ dir: f.dir }).ok, false);
  const waiting = await f.store.getRequest(request.id);
  waiting.context.waitUntil = actions[0].command.at;
  waiting.context.waitAction = actions[0].id;
  fs.writeFileSync(path.join(f.dir, 'requests', `${waiting.id}.json`), JSON.stringify(waiting));
  assert.equal(lintRequestLog({ dir: f.dir }).ok, true);
});
