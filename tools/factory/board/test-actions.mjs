import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createBoardServer } from './server.mjs';
import { collect } from './collect.mjs';
import { plan } from '../conduct/planner.mjs';
import { fillPrompt } from '../dispatch/fill.mjs';
import { createStore, isWorkRequest } from '../dispatch/store.mjs';
import { readRounds } from '../rounds/read.mjs';
import { attest, resultPath } from '../attest/attest.mjs';
import { signResult } from '../attest/sign.mjs';
import { buildJudgeRequest } from '../conduct/conduct.mjs';
import { dispatch } from '../dispatch/dispatch.mjs';
import { runCommand } from '../lib/control.mjs';

const digest = (text) => createHash('sha256').update(text).digest('hex');
const commit = 'a'.repeat(40);
const html = '<html>the shown build</html>';
const build = digest(html);
const round = { ...JSON.parse(fs.readFileSync(fileURLToPath(new URL('../../../docs/factory/vision/decisions/R1.round.json', import.meta.url)), 'utf8').replace(/^\uFEFF/u, '')),
  item: 'factory-complete', roundId: 'R1', revision: 1 };
const proofPaths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(proofPaths.map((name, i) => [name, String(i + 1).repeat(40)]));

function request(address, target, { method = 'GET', headers = {}, payload } = {}) {
  return new Promise((resolve, reject) => {
    const req = http.request({ host: '127.0.0.1', port: address.port, path: target, method, headers }, (res) => {
      const chunks = [];
      res.on('data', (chunk) => chunks.push(chunk));
      res.on('end', () => {
        const bytes = Buffer.concat(chunks);
        resolve({ status: res.statusCode, headers: res.headers, body: bytes.toString(), bytes });
      });
    });
    req.on('error', reject);
    req.end(payload);
  });
}

async function fixture(t, { actionOptions = {}, now = Date.now, getSnapshot: overrideSnapshot, wrapStore = (store) => store } = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-actions-'));
  const env = { LOCALAPPDATA: root };
  const roundDir = path.join(root, '.forge', round.item, 'decisions');
  fs.mkdirSync(roundDir, { recursive: true });
  fs.writeFileSync(path.join(roundDir, 'R1.round.json'), JSON.stringify(round));
  const store = createStore({ env });
  const calls = [];
  const attestCalls = [];
  let ownerRequest = await store.createRequest({ actionKey: 'owner-approval', kind: 'judge',
    context: { item: 'example', gate: 'owner-approved', rev: commit } });
  ownerRequest = await store.claim(ownerRequest.id, 60_000);
  await store.markSubmitting(ownerRequest.id, ownerRequest.lease.token);
  ownerRequest = await store.recordSubmission(ownerRequest.id, ownerRequest.lease.token, 'job-1');
  const resultFile = resultPath(ownerRequest.id, env);
  fs.mkdirSync(path.dirname(resultFile), { recursive: true });
  fs.writeFileSync(path.join(path.dirname(resultFile), 'prototype.html'), html);
  fs.writeFileSync(resultFile, JSON.stringify(signResult({
    requestId: ownerRequest.id, gate: 'owner-approved', rev: commit, status: 'done', attests: ['owner-approved'],
    artifacts: [{ path: 'prototype.html', sha256: build }], transport: 'hub', lane: 'review', model: 'opus', hubJobId: 'job-1',
  }, store.sign)));
  let level = 2, file = html;
  const run = (command, args) => {
    calls.push([command, args]);
    const ok = (stdout = '') => ({ status: 0, stdout });
    if (command === 'schtasks') return ok();
    if (command === 'gh') return ok(args.includes('POST') ? '{}' : '[[]]');
    if (command !== 'git') return { status: 1, stdout: '' };
    if (args[0] === 'show' && args[1] === 'origin/develop:tools/factory/autonomy.json') return ok(JSON.stringify({ level }));
    if (args[0] === 'show' && /^origin\/develop:docs\/factory\/vision\/evidence\/autonomy-l[12]\.json$/u.test(args[1])) {
      return ok(JSON.stringify({ subject: { treeHash: hashes } }));
    }
    if (args[0] === 'show' && args[1] === `${commit}:docs/prototypes/example.html`) return ok(file);
    if (args[0] === 'show' && args[1] === `${commit}:docs/prototypes/reviews/report.md`) return ok('Review report');
    if (args[0] === 'status') return ok();
    if (args[0] === 'rev-parse') return ok(`${hashes[args[1].slice(5)] ?? ''}\n`);
    if (args[0] === 'worktree') return ok('');
    return { status: 1, stdout: '' };
  };
  const approval = { id: 'approve', key: 'approval', kind: 'you', item: round.item,
    requestTemplate: { kind: 'approve-prototype', commit, path: 'docs/prototypes/example.html', build,
      requestId: ownerRequest.id } };
  const auto = { id: 'run', key: 'restart', kind: 'auto', item: null,
    command: { type: 'restart-allowed-task', task: 'Unravis-Housekeeping' } };
  const bad = { id: 'bad', kind: 'auto', command: { type: 'execute', command: 'evil' } };
  const judge = { id: 'ask', key: 'judge-key', kind: 'claude', item: 'example', why: 'Prepare a spec',
    requestTemplate: { kind: 'judge', promptRef: 'spec', context: { item: 'example', rev: commit, evidence: 'source',
      cause: { kind: 'request', evidence: 'source' } } } };
  const state = { sample: false, capturedAt: new Date(now()).toISOString(), items: [],
    details: { plan: [approval, auto, judge, bad], rounds: readRounds({ root }) } };
  const getSnapshot = () => {
    const value = structuredClone(state);
    const log = path.join(root, 'Unravis', 'factory', 'touches.jsonl');
    value.touches = fs.existsSync(log) ? fs.readFileSync(log, 'utf8').trim().split('\n').length : 0;
    return value;
  };
  const board = createBoardServer({ root, getSnapshot: overrideSnapshot ? () => overrideSnapshot(getSnapshot()) : getSnapshot, now,
    actionOptions: { env, run, store: wrapStore(store), getFacts: async () => ({}), attestFn: (id, options) => {
      attestCalls.push({ id, options });
      return attest(id, options);
    }, ...actionOptions } });
  const address = await board.listen();
  t.after(async () => { await board.close(); fs.rmSync(root, { recursive: true, force: true }); });
  const page = await request(address, '/');
  const token = page.headers['x-board-token'];
  assert.match(token, /^[a-f0-9]{64}$/u);
  let sequence = 0;
  const snapshot = async () => {
    const response = await request(address, '/api/snapshot');
    assert.equal(response.status, 200);
    return { value: JSON.parse(response.body), revision: response.headers['x-board-revision'] };
  };
  const post = async (type, value, options = {}) => {
    const body = JSON.stringify(value);
    const response = await request(address, `/api/actions/${type}`, { method: 'POST', payload: body,
      headers: { origin: `http://127.0.0.1:${address.port}`, 'content-type': 'application/json',
        'x-board-token': token, ...options.headers } });
    return { ...response, json: response.headers['content-type']?.startsWith('application/json')
      ? JSON.parse(response.body) : null };
  };
  const data = async (extra = {}) => ({ revision: (await snapshot()).revision, key: `key${++sequence}`, ...extra });
  return { root, env, store, calls, attestCalls, ownerRequest, state, board, address, token, post, data, snapshot, run,
    setLevel: (v) => { level = v; }, setFile: (v) => { file = v; },
    pause: () => { fs.mkdirSync(path.join(root, 'Unravis', 'factory'), { recursive: true }); fs.writeFileSync(path.join(root, 'Unravis', 'factory', 'PAUSE'), ''); } };
}

const approvalData = (f) => f.data({ actionId: 'approve', build, confirm: build.slice(0, 8) });

test('exact approval build is revision-bound, hash-checked and sandboxed', async (t) => {
  const f = await fixture(t);
  const { revision } = await f.snapshot();
  const url = `/api/approval-build?id=approve&revision=${revision}`;
  const response = await request(f.address, url);
  assert.equal(response.status, 200);
  assert.equal(response.body, html);
  assert.match(response.headers['content-security-policy'], /sandbox allow-scripts/u);
  assert.equal(response.headers['cross-origin-resource-policy'], 'same-origin');
  assert.equal((await request(f.address, `/api/approval-build?id=approve&revision=${'b'.repeat(64)}`)).status, 409);
  assert.equal((await request(f.address, `/api/approval-build?id=../secret&revision=${revision}`)).status, 400);
  f.setFile('changed');
  assert.equal((await request(f.address, url)).status, 409);
});

test('approval evidence opens only a recorded path at its recorded revision', async (t) => {
  const f = await fixture(t);
  f.state.items = [{ item: round.item, gates: [{ name: 'goldfish-review', rev: commit,
    evidence: ['docs/prototypes/reviews/report.md', '../outside', 'tools/factory/board/actions.mjs'] }] }];
  const { revision } = await f.snapshot();
  const url = `/api/approval-evidence?id=approve&revision=${revision}&gate=goldfish-review&index=0`;
  const response = await request(f.address, url);
  assert.equal(response.status, 200);
  assert.equal(response.body, 'Review report');
  assert.match(response.headers['content-type'], /^text\/plain/u);
  assert.match(response.headers['content-security-policy'], /sandbox/u);
  assert.equal((await request(f.address, url.replace('index=0', 'index=1'))).status, 409);
  // A recorded path outside the evidence and prototype folders is never served, even though the gate lists it.
  assert.equal((await request(f.address, url.replace('index=0', 'index=2'))).status, 409);
  assert.equal((await request(f.address, url.replace('goldfish-review', 'owner-approved'))).status, 400);
  assert.equal((await request(f.address, url.replace(revision, 'b'.repeat(64)))).status, 409);
});

test('approval evidence serves real git image bytes intact', async (t) => {
  const f = await fixture(t, { actionOptions: { run: runCommand } });
  const git = (args, input) => execFileSync('git', args, { cwd: f.root, input, encoding: 'utf8', windowsHide: true }).trim();
  git(['init', '-q']);
  const image = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0, 0xff, 0xfe]);
  fs.mkdirSync(path.join(f.root, 'docs/prototypes'), { recursive: true });
  fs.writeFileSync(path.join(f.root, 'docs/prototypes/review.png'), image);
  git(['add', 'docs/prototypes/review.png']);
  const tree = git(['write-tree']);
  f.state.items = [{ item: round.item, gates: [{ name: 'goldfish-review', rev: tree, evidence: ['docs/prototypes/review.png'] }] }];
  const { revision } = await f.snapshot();
  const response = await request(f.address, `/api/approval-evidence?id=approve&revision=${revision}&gate=goldfish-review&index=0`);
  assert.equal(response.status, 200);
  assert.equal(response.headers['content-type'], 'image/png');
  assert.deepEqual(response.bytes, image);
});

test('approve-writes-attestation-with-shown-hash', async (t) => {
  const f = await fixture(t);
  const response = await f.post('approve', await approvalData(f));
  assert.equal(response.status, 200);
  assert.equal(response.json.result, 'written');
  assert.equal(response.json.build, build);
  assert.equal((await f.store.getRequest(f.ownerRequest.id)).consumed, true);
  assert.equal(f.calls.filter(([command, args]) => command === 'gh' && args.includes('POST')).length, 1);
});

test('approve-refuses-changed-hash', async (t) => {
  const f = await fixture(t);
  const data = await approvalData(f);
  f.setFile('changed build');
  assert.equal((await f.post('approve', data)).status, 409);
  assert.equal(f.calls.some(([command]) => command === 'gh'), false);
});

test('approve-requires-confirmation-and-level-one', async (t) => {
  const f = await fixture(t);
  const data = await approvalData(f);
  assert.equal((await f.post('approve', { ...data, confirm: '00000000' })).status, 409);
  f.setLevel(0);
  assert.equal((await f.post('approve', data)).status, 403);
  assert.equal(f.calls.some(([command]) => command === 'gh'), false);
  f.setLevel(1);
  const first = await f.post('approve', data);
  assert.equal(first.status, 200);
  assert.equal((await f.post('approve', data)).body, first.body);
  assert.equal(f.calls.filter(([command, args]) => command === 'gh' && args.includes('POST')).length, 1);
});

test('stale-revision-409', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  f.state.items.push({ item: 'changed' });
  assert.equal((await f.post('tell', data)).status, 409);
  assert.equal(fs.existsSync(path.join(f.root, 'Unravis', 'factory', 'touches.jsonl')), false);
});

test('changed-snapshot-time-is-not-stale', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  f.state.capturedAt = new Date(Date.now() + 1000).toISOString();
  assert.equal((await f.post('tell', data)).status, 200);
  assert.equal(fs.existsSync(path.join(f.root, 'Unravis', 'factory', 'touches.jsonl')), true);
});

test('double-click-idempotent', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  const [a, b] = await Promise.all([f.post('tell', data), f.post('tell', data)]);
  assert.equal(a.status, 200);
  assert.equal(b.body, a.body);
  const lines = fs.readFileSync(path.join(f.root, 'Unravis', 'factory', 'touches.jsonl'), 'utf8').trim().split('\n');
  assert.equal(lines.length, 1);
  assert.equal((await f.post('tell', { ...data, text: 'different' })).status, 409);
});

test('missing-token-403', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  assert.equal((await f.post('tell', data, { headers: { 'x-board-token': '' } })).status, 403);
  assert.equal((await f.post('tell', data, { headers: { 'x-board-token': 'f'.repeat(64) } })).status, 403);
});

test('foreign-origin-refused', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  assert.equal((await f.post('tell', data, { headers: { origin: 'http://evil.example' } })).status, 403);
  assert.equal((await f.post('tell', data, { headers: { host: `evil.example:${f.address.port}` } })).status, 403);
});

test('run-uses-allow-list', async (t) => {
  const f = await fixture(t);
  const response = await f.post('run', await f.data({ actionId: 'run' }));
  assert.equal(response.status, 200);
  assert.equal(response.json.result.result, 'written');
  assert.ok(f.calls.some(([command, args]) => command === 'schtasks' && args.join(' ') === '/run /tn Unravis-Housekeeping'));
  const lines = fs.readFileSync(path.join(f.root, 'Unravis', 'factory', 'conductor', 'actions.jsonl'), 'utf8');
  assert.match(lines, /"event":"outcome"/u);
  const bad = await f.post('run', await f.data({ actionId: 'bad' }));
  assert.equal(bad.status, 403);
  assert.equal(f.calls.some(([command]) => command === 'evil'), false);
});

test('run-refused-when-paused', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ actionId: 'run' });
  f.pause();
  const response = await f.post('run', data);
  assert.equal(response.status, 403);
  assert.match(response.json.error, /paused/u);
  assert.equal(f.calls.some(([command]) => command === 'schtasks'), false);
});

test('ask-needs-second-confirm', async (t) => {
  const f = await fixture(t);
  const actionId = 'ask';
  const first = await f.post('ask-preview', await f.data({ actionId }));
  assert.equal(first.status, 200);
  const expected = fillPrompt('spec', { actionKey: 'judge-key', context: f.state.details.plan[2].requestTemplate.context }, { env: f.env });
  assert.equal(first.json.prompt, expected);
  assert.equal((await f.store.listRequests()).some((r) => r.actionKey === 'judge-key'), false);
  const bad = await f.post('ask-confirm', { revision: first.json.revision, key: 'badconfirm', actionId, preview: 'a'.repeat(64) });
  assert.equal(bad.status, 409);
  const second = await f.post('ask-confirm', { revision: first.json.revision, key: 'confirm', actionId, preview: first.json.preview });
  assert.equal(second.status, 200);
  assert.equal((await f.store.getRequest(second.json.requestId)).actionKey, 'judge-key');
});

test('answer-opens-round-link', async (t) => {
  const f = await fixture(t);
  const response = await f.post('answer', await f.data({ item: round.item, round: 'R1' }));
  assert.equal(response.status, 200);
  assert.match(response.json.url, /^http:\/\/127\.0\.0\.1:\d+\/$/u);
  const url = new URL(response.json.url);
  const page = await request({ port: Number(url.port) }, '/');
  assert.equal(page.status, 200);
  assert.match(page.body, /<html/iu);
});

test('response-contains-new-snapshot', async (t) => {
  const f = await fixture(t);
  const before = await f.snapshot();
  const response = await f.post('tell', { revision: before.revision, key: 'touch', reason: 'direction', text: 'hello' });
  assert.equal(response.status, 200);
  assert.equal(before.value.touches, 0);
  assert.equal(response.json.snapshot.touches, 1);
  const { capturedAt: _capturedAt, ...stable } = response.json.snapshot;
  assert.equal(response.json.revision, digest(JSON.stringify(stable)));
  assert.equal(response.json.revision, (await f.snapshot()).revision);
});

test('real-server-accepts-approve', async (t) => {
  const f = await fixture(t);
  const response = await f.post('approve', await approvalData(f));
  assert.equal(response.status, 200);
  assert.equal(response.json.result, 'written');
});

test('real-server-rejects-write-without-token', async (t) => {
  const f = await fixture(t);
  const response = await f.post('approve', await approvalData(f), { headers: { 'x-board-token': '' } });
  assert.equal(response.status, 403);
  assert.equal(f.calls.some(([command]) => command === 'gh'), false);
});

test('tell-writes-touch-log', async (t) => {
  const f = await fixture(t);
  const response = await f.post('tell', await f.data({ reason: 'nudge', text: 'Please inspect this' }));
  assert.equal(response.status, 200);
  const entry = JSON.parse(fs.readFileSync(path.join(f.root, 'Unravis', 'factory', 'touches.jsonl'), 'utf8'));
  assert.equal(entry.reason, 'nudge');
  assert.equal(entry.actor, 'human');
  const records = await f.store.listRequests();
  assert.equal(records.find((r) => r.kind === 'board-action').context.text, 'Please inspect this');
  const audit = records.filter((r) => r.kind === 'board-audit');
  assert.ok(audit.length > 0);
  assert.ok(audit.every((r) => r.context.actor === 'board' && r.status === 'Done'));
  assert.equal(JSON.stringify(audit).includes('Please inspect this'), false);
});

test('approve-passes-confirm-token', async (t) => {
  const f = await fixture(t);
  const response = await f.post('approve', await approvalData(f));
  assert.equal(response.status, 200);
  assert.equal(f.attestCalls.length, 1);
  const { id, options } = f.attestCalls[0];
  assert.equal(id, f.ownerRequest.id);
  assert.equal(options.by, 'owner-desk');
  assert.equal(options.confirmToken, f.token);
  assert.equal(options.confirmOwner({ token: 'f'.repeat(64), request: f.ownerRequest, build }), false);
  assert.equal(options.confirmOwner({ token: f.token, request: f.ownerRequest, build }), true);
  f.setFile('changed');
  assert.equal(options.confirmOwner({ token: f.token, request: f.ownerRequest, build }), false);
});

test('body-and-authority-guards', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  assert.equal((await f.post('tell', data, { headers: { 'content-type': 'text/plain' } })).status, 415);
  assert.equal((await f.post('tell', { ...data, text: 'x'.repeat(17000) })).status, 413);
  assert.equal((await f.post('answer', await f.data({ item: '../escape', round: 'R1' }))).status, 400);
  f.setLevel(0);
  assert.equal((await f.post('tell', data)).status, 403);
  f.setLevel(1);
  assert.equal((await f.post('ask-preview', await f.data({ actionId: 'ask' }))).status, 403);
});

for (const level of [0, 1]) {
  test(`ask is refused in plain words and queues nothing at autonomy level ${level}`, async (t) => {
    const f = await fixture(t);
    f.setLevel(level);
    const before = (await f.store.listRequests()).filter(isWorkRequest).length;
    const preview = await f.post('ask-preview', await f.data({ actionId: 'ask' }));
    assert.equal(preview.status, 403);
    assert.match(JSON.stringify(preview.json), /autonomy level 2 or higher/u);
    assert.equal((await f.store.listRequests()).filter(isWorkRequest).length, before);
  });
}

test('ask queues and can start at autonomy level 2', async (t) => {
  const f = await fixture(t);
  f.setLevel(2);
  const preview = await f.post('ask-preview', await f.data({ actionId: 'ask' }));
  assert.equal(preview.status, 200);
  assert.equal(preview.json.autonomyLevel, 2);
  assert.equal(preview.json.startsWhen, 'now');
  const confirmed = await f.post('ask-confirm', { revision: preview.json.revision, key: 'confirm-2',
    actionId: 'ask', preview: preview.json.preview });
  assert.equal(confirmed.status, 200);
  assert.equal((await f.store.getRequest(confirmed.json.requestId)).status, 'Queued');
});

test('ask-refused-when-paused', async (t) => {
  const f = await fixture(t);
  const first = await f.post('ask-preview', await f.data({ actionId: 'ask' }));
  assert.equal(first.status, 200);
  f.pause();
  const pausedPreview = await f.post('ask-preview', await f.data({ actionId: 'ask' }));
  assert.equal(pausedPreview.status, 403);
  assert.match(pausedPreview.json.error, /paused/u);
  const confirmed = await f.post('ask-confirm', {
    revision: first.json.revision, key: 'paused-confirm', actionId: 'ask', preview: first.json.preview,
  });
  assert.equal(confirmed.status, 403);
  assert.match(confirmed.json.error, /paused/u);
  assert.equal((await f.store.listRequests()).some((r) => r.actionKey === 'judge-key'), false);
});

test('idempotency-survives-server-restart', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  const first = await f.post('tell', data);
  assert.equal(first.status, 200);
  const secondBoard = createBoardServer({ root: f.root, getSnapshot: () => structuredClone(f.state),
    actionOptions: { env: f.env, store: f.store, run: (command, args) => {
      if (command !== 'git') return { status: 1, stdout: '' };
      if (args[0] === 'show' && args[1].endsWith('tools/factory/autonomy.json')) return { status: 0, stdout: '{"level":2}' };
      if (args[0] === 'show') return { status: 0, stdout: JSON.stringify({ subject: { treeHash: hashes } }) };
      if (args[0] === 'status') return { status: 0, stdout: '' };
      return { status: 0, stdout: `${hashes[args[1]?.slice(5)] ?? ''}\n` };
    } } });
  const address = await secondBoard.listen();
  t.after(() => secondBoard.close());
  const page = await request(address, '/');
  assert.notEqual(page.headers['x-board-token'], f.token);
  const replay = await request(address, '/api/actions/tell', { method: 'POST', payload: JSON.stringify(data),
    headers: { origin: `http://127.0.0.1:${address.port}`, 'content-type': 'application/json',
      'x-board-token': page.headers['x-board-token'] } });
  assert.equal(replay.status, 200);
  assert.equal(replay.body, first.body);
  const lines = fs.readFileSync(path.join(f.root, 'Unravis', 'factory', 'touches.jsonl'), 'utf8').trim().split('\n');
  assert.equal(lines.length, 1);
});

test('revision-keeps-plan-and-round-changes', async (t) => {
  for (const change of [
    (state) => { state.details.plan[0].requestTemplate.build = 'f'.repeat(64); },
    (state) => { state.details.plan[2].requestTemplate.context.generatedAt = '2026-12-01T00:00:00Z'; },
    (state) => { state.details.plan[2].requestTemplate.context.since = '2026-12-01T00:00:00Z'; },
    (state) => { state.details.plan[2].requestTemplate.context.observedAt = '2026-12-01T00:00:00Z'; },
    (state) => { state.details.rounds[0].revision++; },
    (state) => { state.details.rounds[0].round.generatedAt = '2026-12-01T00:00:00Z'; },
    (state) => { state.items.push({ item: 'new', stages: { plan: 'done' } }); },
    (state) => { state.facts = { items: [{ item: 'alpha', gates: [{ name: 'prepush', result: 'fail' }] }] }; },
  ]) {
    const f = await fixture(t);
    const data = await f.data({ reason: 'feedback', text: 'hello' });
    change(f.state);
    assert.equal((await f.post('tell', data)).status, 409);
  }
});

test('revision-retains-raw-gate-and-action-payload', async (t) => {
  for (const change of [
    (state) => { state.facts.items[0].gates[0].result = 'fail'; },
    (state) => { state.facts.items[0].gates[0].observedAt = '2026-12-02T00:00:00Z'; },
    (state) => { state.details.plan[0].command.capturedAt = '2026-12-02T00:00:00Z'; },
  ]) {
    const f = await fixture(t);
    f.state.facts = { sources: { itemsObservedAt: '2026-12-01T00:00:00Z' },
      items: [{ item: 'alpha', gates: [{ name: 'prepush', result: 'pass', observedAt: '2026-12-01T00:00:00Z' }] }] };
    f.state.details.plan[0].command = { type: 'run', capturedAt: '2026-12-01T00:00:00Z' };
    const data = await f.data({ reason: 'feedback', text: 'hello' });
    change(f.state);
    assert.equal((await f.post('tell', data)).status, 409);
  }
});

test('revision-ignores-observation-times-but-not-semantic-times', async (t) => {
  let count = 0;
  const f = await fixture(t, { getSnapshot: (value) => {
    count++;
    value.capturedAt = new Date(1700000000000 + count * 1000).toISOString();
    value.sources = { items: { observedAt: value.capturedAt } };
    value.sources.conductor = { liveness: { state: 'alive', passAt: '2026-12-01T00:00:00Z', ageSeconds: count } };
    value.numbers = { proven: { ageMs: count, observedAt: value.capturedAt } };
    value.details.plan[0].since = value.capturedAt;
    value.details.plan.push({ id: 'wait', kind: 'wait', since: value.capturedAt,
      command: { type: 'recheck', at: value.capturedAt }, guard: { recheckAt: value.capturedAt } });
    value.details.daily = { generatedAt: value.capturedAt, item: 'unchanged' };
    return value;
  } });
  const first = await f.snapshot();
  assert.equal((await f.post('tell', { revision: first.revision, key: 'time', reason: 'feedback', text: 'hello' })).status, 200);
  assert.ok(count >= 3);
  const before = await f.data({ reason: 'feedback', text: 'again' });
  f.state.details.rounds[0].round.build = 'changed semantic date';
  assert.equal((await f.post('tell', before)).status, 409);
});

test('revision-stable-for-real-collector-and-planner', async (t) => {
  let clock = Date.now();
  const f = await fixture(t, { now: () => clock, getSnapshot: () => {
    const at = new Date(clock).toISOString();
    const facts = { generatedAt: at, git: { unknown: true, reason: 'unavailable', since: at },
      github: { unknown: true, reason: 'unavailable', since: at } };
    const actions = plan(facts, [], [], [], null, { wiring: true });
    return collect({ facts, conductor: { plan: actions, passTime: at }, rounds: [], now: () => clock });
  } });
  const first = await f.snapshot();
  clock += 21_000;
  const second = await f.snapshot();
  assert.notEqual(first.value.capturedAt, second.value.capturedAt);
  assert.notDeepEqual(first.value.details.plan, second.value.details.plan);
  assert.equal(first.revision, second.revision);
  assert.equal((await f.post('tell', { revision: first.revision, key: 'live', reason: 'feedback', text: 'hello' })).status, 200);
});

test('only-approve-can-reach-github', async (t) => {
  const attempts = [];
  const f = await fixture(t, { actionOptions: { runActions: (_actions, { run }) => {
    attempts.push(run('gh', ['api', 'repos/example/statuses', '--method', 'POST']));
    attempts.push(run('git', ['push', 'origin', 'HEAD']));
    return [{ result: 'written' }];
  } } });
  assert.equal((await f.post('run', await f.data({ actionId: 'run' }))).status, 200);
  assert.deepEqual(attempts.map((result) => result.status), [1, 1]);
  assert.equal((await f.post('tell', await f.data({ reason: 'feedback', text: 'hello' }))).status, 200);
  assert.equal((await f.post('answer', await f.data({ item: round.item, round: 'R1' }))).status, 200);
  const preview = await f.post('ask-preview', await f.data({ actionId: 'ask' }));
  assert.equal(preview.status, 200);
  assert.equal((await f.post('ask-confirm', { revision: preview.json.revision, key: 'ask-confirm',
    actionId: 'ask', preview: preview.json.preview })).status, 200);
  assert.equal(f.calls.some(([command]) => command === 'gh'), false);
});

test('approval-rechecks-hash-and-validates-request-id', async (t) => {
  let f;
  f = await fixture(t, { actionOptions: { attestFn: (id, options) => {
    f.setFile('changed after initial check');
    return attest(id, options);
  } } });
  assert.equal((await f.post('approve', await approvalData(f))).status, 409);
  assert.equal((await f.store.getRequest(f.ownerRequest.id)).consumed, false);
  assert.equal(f.calls.some(([command]) => command === 'gh'), false);
  const g = await fixture(t);
  g.state.details.plan[0].requestTemplate.requestId = 'not-a-hash';
  assert.equal((await g.post('approve', await approvalData(g))).status, 409);
  assert.equal(g.attestCalls.length, 0);
  assert.equal((await g.post('approve', await g.data({ actionId: 'approve', build, confirm: '00000000' }))).status, 409);
});

test('ask-uses-conductor-builder-and-refuses-unsafe-kinds', async (t) => {
  let clock = Date.now();
  const f = await fixture(t, { now: () => clock });
  const selected = f.state.details.plan[2];
  const first = await f.post('ask-preview', await f.data({ actionId: 'ask' }));
  assert.equal(first.status, 200);
  const second = await f.post('ask-confirm', { revision: first.json.revision, key: 'shared', actionId: 'ask', preview: first.json.preview });
  assert.equal(second.status, 200);
  const saved = await f.store.getRequest(second.json.requestId);
  const expected = buildJudgeRequest(selected);
  for (const key of ['actionKey', 'kind', 'title', 'promptRef', 'context']) assert.deepEqual(saved[key], expected[key]);
  for (const template of [
    { kind: 'implement', item: 'example', writeScope: ['.'], cause: { kind: 'request', evidence: 'task' } },
    { kind: 'judge', promptRef: 'diagnose', context: { item: 'example', gate: 'ci', rev: commit,
      gateResult: { result: 'fail' }, logs: ['failure'] } },
    { kind: 'judge', promptRef: 'spec', context: { item: 'example', rev: commit } },
  ]) {
    selected.requestTemplate = template;
    clock += 21_000;
    const response = await f.post('ask-preview', await f.data({ actionId: 'ask' }));
    assert.equal(response.status, 400);
    assert.equal(response.json.error, 'Request unavailable');
  }
});

test('action-outcome-survives-refresh-and-audit-failure', async (t) => {
  let calls = 0, fail = true;
  const f = await fixture(t, { getSnapshot: (value) => {
    if (++calls === 3 && fail) { fail = false; throw new TypeError('secret'); }
    return value;
  } });
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  assert.equal((await f.post('tell', data)).status, 503);
  const record = await f.store.getRequest(digest('board-action:' + data.key));
  assert.equal(record.status, 'Done');
  assert.equal(record.result.data.result, 'recorded');
  assert.equal((await f.post('tell', data)).status, 200);
  assert.equal(fs.readFileSync(path.join(f.root, 'Unravis', 'factory', 'touches.jsonl'), 'utf8').trim().split('\n').length, 1);

  let auditCalls = 0;
  const g = await fixture(t, { wrapStore: (store) => ({ ...store, createRequest: async (input) => {
    if (input.kind === 'board-audit' && ++auditCalls === 3) throw new TypeError('secret');
    return store.createRequest(input);
  } }) });
  const other = await g.data({ reason: 'nudge', text: 'hello' });
  assert.equal((await g.post('tell', other)).status, 503);
  assert.equal((await g.store.getRequest(digest('board-action:' + other.key))).status, 'Done');
  assert.equal((await g.post('tell', other)).status, 200);
});

test('action-status-failure-is-terminal-and-short-lived', async (t) => {
  let fail = true, claimedMs;
  const f = await fixture(t, { wrapStore: (store) => ({ ...store,
    claim: async (id, ms) => {
      if ((await store.getRequest(id))?.kind === 'board-action') claimedMs = ms;
      return store.claim(id, ms);
    },
    setStatus: async (id, status, options) => {
      if (fail && status === 'Done' && (await store.getRequest(id))?.kind === 'board-action') {
        fail = false;
        throw new TypeError('private details');
      }
      return store.setStatus(id, status, options);
    },
  }) });
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  assert.equal((await f.post('tell', data)).status, 503);
  const record = await f.store.getRequest(digest('board-action:' + data.key));
  assert.equal(claimedMs, 120_000);
  assert.equal(record.status, 'Failed');
  assert.deepEqual(record.result, { error: 'TypeError' });
  assert.equal((await f.post('tell', data)).status, 409);
  assert.equal(fs.readFileSync(path.join(f.root, 'Unravis', 'factory', 'touches.jsonl'), 'utf8').trim().split('\n').length, 1);
});

test('preview-expiry-and-cap', async (t) => {
  let clock = Date.now();
  const f = await fixture(t, { now: () => clock });
  const tickets = [];
  for (let i = 0; i < 51; i++) {
    const preview = await f.post('ask-preview', await f.data({ actionId: 'ask' }));
    assert.equal(preview.status, 200);
    tickets.push(preview.json);
  }
  const confirm = (ticket, key) => f.post('ask-confirm', {
    revision: ticket.revision, key, actionId: 'ask', preview: ticket.preview,
  });
  assert.equal((await confirm(tickets[0], 'evicted')).status, 409);
  clock += 10 * 60_000 - 1;
  assert.equal((await confirm(tickets[1], 'still-valid')).status, 200);
  clock++;
  assert.equal((await confirm(tickets[2], 'expired')).status, 409);
});

test('oversized-stream-gets-413-and-is-destroyed', async (t) => {
  const f = await fixture(t);
  const result = await new Promise((resolve, reject) => {
    const req = http.request({ host: '127.0.0.1', port: f.address.port, path: '/api/actions/tell', method: 'POST',
      headers: { origin: `http://127.0.0.1:${f.address.port}`, 'content-type': 'application/json',
        'x-board-token': f.token } });
    let status, closed = false;
    req.on('response', (res) => { status = res.statusCode; res.resume(); });
    req.on('close', () => { closed = true; resolve({ status, closed }); });
    req.on('error', reject);
    req.write('x'.repeat(17_000));
  });
  assert.deepEqual(result, { status: 413, closed: true });
});

test('dispatcher-ignores-board-records', async (t) => {
  const f = await fixture(t);
  await f.store.setStatus(f.ownerRequest.id, 'Done', { token: f.ownerRequest.lease.token });
  fs.writeFileSync(path.join(f.root, 'Unravis', 'factory', 'dispatch-starts.jsonl'), `${JSON.stringify({
    id: f.ownerRequest.id, actionKey: f.ownerRequest.actionKey, kind: f.ownerRequest.kind,
    context: f.ownerRequest.context, startedAt: Date.now() - 2 * 86400_000,
  })}\n`);
  const records = [];
  for (const kind of ['board-action', 'board-audit']) {
    const entry = await f.store.createRequest({ actionKey: `stuck-${kind}`, kind, context: {} });
    records.push(await f.store.claim(entry.id, 1));
  }
  const request = await f.store.createRequest({ actionKey: 'real-judge', kind: 'judge', promptRef: 'review',
    context: { item: 'example', gate: 'review', rev: commit, cause: { kind: 'pull-request', evidence: 'pr/1' } } });
  const transport = { ready: async () => false, canEnforce: async () => true, canImplement: async () => false,
    reason: () => 'transport unavailable' };
  await dispatch({ root: f.root, env: f.env, run: f.run, store: f.store, transport,
    getUsage: async () => ({ value: { label: 'proxy', pct5h: 25, pct7d: 25 }, observedAt: new Date().toISOString() }) });
  assert.equal((await f.store.getRequest(request.id)).result.reason, 'transport unavailable');
  for (const record of records) assert.equal((await f.store.getRequest(record.id)).status, 'Working');
  const queued = await f.store.createRequest({ actionKey: 'queued-board', kind: 'board-action', context: {} });
  f.setLevel(1);
  await dispatch({ root: f.root, env: f.env, run: f.run, store: f.store, transport });
  assert.equal((await f.store.getRequest(queued.id)).status, 'Queued');
});
