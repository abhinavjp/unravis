import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { createBoardServer } from './server.mjs';
import { fillPrompt } from '../dispatch/fill.mjs';
import { createStore } from '../dispatch/store.mjs';
import { readRounds } from '../rounds/read.mjs';

const digest = (text) => createHash('sha256').update(text).digest('hex');
const commit = 'a'.repeat(40);
const html = '<html>the shown build</html>';
const build = digest(html);
const round = JSON.parse(fs.readFileSync(fileURLToPath(new URL('../../../.forge/factory-complete/decisions/R1.round.json', import.meta.url)), 'utf8').replace(/^\uFEFF/u, ''));
const proofPaths = ['tools/factory/lib', 'tools/factory/conduct', 'tools/factory/dispatch', 'tools/factory/attest'];
const hashes = Object.fromEntries(proofPaths.map((name, i) => [name, String(i + 1).repeat(40)]));

function request(address, target, { method = 'GET', headers = {}, payload } = {}) {
  return new Promise((resolve, reject) => {
    const req = http.request({ host: '127.0.0.1', port: address.port, path: target, method, headers }, (res) => {
      const chunks = [];
      res.on('data', (chunk) => chunks.push(chunk));
      res.on('end', () => resolve({ status: res.statusCode, headers: res.headers, body: Buffer.concat(chunks).toString() }));
    });
    req.on('error', reject);
    req.end(payload);
  });
}

async function fixture(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'board-actions-'));
  const env = { LOCALAPPDATA: root };
  const roundDir = path.join(root, '.forge', round.item, 'decisions');
  fs.mkdirSync(roundDir, { recursive: true });
  fs.writeFileSync(path.join(roundDir, 'R1.round.json'), JSON.stringify(round));
  const store = createStore({ env });
  const calls = [];
  let level = 2, file = html;
  const run = (command, args) => {
    calls.push([command, args]);
    const ok = (stdout = '') => ({ status: 0, stdout });
    if (command === 'schtasks') return ok();
    if (command !== 'git') return { status: 1, stdout: '' };
    if (args[0] === 'show' && args[1] === 'origin/develop:tools/factory/autonomy.json') return ok(JSON.stringify({ level }));
    if (args[0] === 'show' && /^origin\/develop:docs\/factory\/vision\/evidence\/autonomy-l[12]\.json$/u.test(args[1])) {
      return ok(JSON.stringify({ subject: { treeHash: hashes } }));
    }
    if (args[0] === 'show' && args[1] === `${commit}:docs/prototypes/example.html`) return ok(file);
    if (args[0] === 'status') return ok();
    if (args[0] === 'rev-parse') return ok(`${hashes[args[1].slice(5)] ?? ''}\n`);
    if (args[0] === 'worktree') return ok('');
    return { status: 1, stdout: '' };
  };
  const approval = { id: 'approve', key: 'approval', kind: 'you', item: round.item,
    requestTemplate: { kind: 'approve-prototype', commit, path: 'docs/prototypes/example.html', build,
      requestId: 'b'.repeat(64) } };
  const auto = { id: 'run', key: 'restart', kind: 'auto', item: null,
    command: { type: 'restart-allowed-task', task: 'Unravis-Housekeeping' } };
  const bad = { id: 'bad', kind: 'auto', command: { type: 'execute', command: 'evil' } };
  const judge = { id: 'ask', key: 'judge-key', kind: 'claude', item: 'example', why: 'Prepare a spec',
    requestTemplate: { kind: 'judge', promptRef: 'spec', context: { item: 'example', rev: commit, evidence: 'source' } } };
  const state = { sample: false, capturedAt: '2026-12-10T12:00:00.000Z', items: [],
    details: { plan: [approval, auto, judge, bad], rounds: readRounds({ root }) } };
  const getSnapshot = () => {
    const value = structuredClone(state);
    const log = path.join(root, 'Unravis', 'factory', 'touches.jsonl');
    value.touches = fs.existsSync(log) ? fs.readFileSync(log, 'utf8').trim().split('\n').length : 0;
    return value;
  };
  const board = createBoardServer({ root, getSnapshot, actionOptions: { env, run, store, getFacts: async () => ({}) } });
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
  return { root, env, store, calls, state, board, address, token, post, data, snapshot,
    setLevel: (v) => { level = v; }, setFile: (v) => { file = v; },
    pause: () => { fs.mkdirSync(path.join(root, 'Unravis', 'factory'), { recursive: true }); fs.writeFileSync(path.join(root, 'Unravis', 'factory', 'PAUSE'), ''); } };
}

const approvalData = (f) => f.data({ actionId: 'approve', build, confirm: build.slice(0, 8) });

test('approve-writes-attestation-with-shown-hash', async (t) => {
  const f = await fixture(t);
  const response = await f.post('approve', await approvalData(f));
  assert.equal(response.status, 200);
  assert.equal(response.json.result, 'written');
  assert.equal(response.json.build, build);
});

test('approve-refuses-changed-hash', async (t) => {
  const f = await fixture(t);
  const data = await approvalData(f);
  f.setFile('changed build');
  assert.equal((await f.post('approve', data)).status, 409);
  assert.equal(f.calls.some(([command]) => command === 'gh'), false);
});

test('stale-revision-409', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  f.state.items.push({ item: 'changed' });
  assert.equal((await f.post('tell', data)).status, 409);
  assert.equal(fs.existsSync(path.join(f.root, 'Unravis', 'factory', 'touches.jsonl')), false);
});

test('changed-snapshot-time-is-stale', async (t) => {
  const f = await fixture(t);
  const data = await f.data({ reason: 'feedback', text: 'hello' });
  f.state.capturedAt = '2026-12-10T12:00:01.000Z';
  assert.equal((await f.post('tell', data)).status, 409);
  assert.equal(fs.existsSync(path.join(f.root, 'Unravis', 'factory', 'touches.jsonl')), false);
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
  assert.equal(response.json.revision, digest(JSON.stringify(response.json.snapshot)));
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
  assert.ok(f.calls.some(([, args]) => args.includes('--confirm-token')));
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

test('ask-refused-when-paused', async (t) => {
  const f = await fixture(t);
  const first = await f.post('ask-preview', await f.data({ actionId: 'ask' }));
  assert.equal(first.status, 200);
  f.pause();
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
