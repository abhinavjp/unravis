import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'ledger-hub.mjs');
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'ledger-hub-'));
const TOKEN = 'sekret-token-XYZ-12345';
const outputs = [];

function run(args, env = {}) {
  return new Promise((resolve) => {
    execFile(process.execPath, [script, ...args], { env: { ...process.env, ...env }, timeout: 120000 }, (error, stdout, stderr) => {
      outputs.push(stdout, stderr);
      resolve({ code: error ? error.code : 0, stdout, stderr });
    });
  });
}

function newRoot(name) {
  const root = path.join(tmp, name);
  fs.mkdirSync(path.join(root, 'docs', 'factory'), { recursive: true });
  fs.writeFileSync(path.join(root, 'docs', 'factory', 'ledger.jsonl'), '');
  return root;
}
const ledger = (root) => fs.readFileSync(path.join(root, 'docs', 'factory', 'ledger.jsonl'), 'utf8');
const writeJob = (name, record) => {
  const file = path.join(tmp, name + '.json');
  fs.writeFileSync(file, JSON.stringify(record));
  return file;
};

const done = {
  id: 'abc123', status: 'done', lane: 'codex-lane', runner: 'r1', model: 'gpt-x-medium',
  started: 1790000000.2, finished: 1790000125.9, tokens_in: 1000, tokens_out: 250, tokens_cached: 400,
  retry_count: 2, error: null,
};
const base = (root, file, extra = []) => ['abc123', '--task', 'Do thing', '--outcome', 'accepted', '--root', root, '--job-file', file, ...extra];

try {
  // Full mapping.
  const root = newRoot('a');
  const file = writeJob('done', done);
  let r = await run(base(root, file, ['--first-pass', 'yes', '--item', 'my-item', '--task-type', 'review',
    '--verify-minutes', '3.5', '--verify-tokens', '900', '--note', 'Looked fine.']));
  assert.equal(r.code, 0, r.stderr);
  const entry = JSON.parse(ledger(root));
  assert.deepEqual(entry, {
    id: '2026-09-21-hub-abc123', at: '2026-09-21T14:15:25.900Z', item: 'my-item', task: 'Do thing', taskType: 'review',
    harness: 'hub', lane: 'codex-lane', model: 'gpt-x', effort: 'medium', outcome: 'accepted', firstPassAccepted: true,
    scopeViolations: null, retries: 2, elapsedSeconds: 126, tokensIn: 1000, tokensOut: 250, tokensCached: 400, tokensTotal: null,
    costUsd: null, costBasis: null, claudeVerifyMinutes: 3.5, claudeVerifyTokens: 900, notes: 'Hub job abc123. Looked fine.',
  });

  // Duplicate refused.
  r = await run(base(root, file));
  assert.equal(r.code, 1);
  assert.match(r.stderr, /Duplicate id/u);
  assert.equal(ledger(root).trim().split('\n').length, 1);

  // Nulls stay null, no effort suffix, defaults.
  const root2 = newRoot('b');
  const sparse = writeJob('sparse', { id: 'n1', status: 'done', model: 'plain-model', finished: 1790000000 });
  r = await run(['n1', '--task', 't', '--outcome', 'pending', '--root', root2, '--job-file', sparse]);
  assert.equal(r.code, 0, r.stderr);
  const s = JSON.parse(ledger(root2));
  for (const key of ['lane', 'elapsedSeconds', 'tokensIn', 'tokensOut', 'tokensCached', 'tokensTotal', 'effort', 'firstPassAccepted',
    'item', 'claudeVerifyMinutes', 'claudeVerifyTokens', 'costUsd', 'costBasis', 'scopeViolations', 'retries']) assert.equal(s[key], null, key);
  assert.equal(s.model, 'plain-model');
  assert.equal(s.taskType, 'implement');

  // Queued refused unless abandoned/pending; non-done status noted.
  const root3 = newRoot('c');
  const queued = writeJob('queued', { id: 'q1', status: 'queued', error: 'e'.repeat(300) });
  r = await run(['q1', '--task', 't', '--outcome', 'accepted', '--root', root3, '--job-file', queued]);
  assert.equal(r.code, 1);
  assert.equal(ledger(root3), '');
  r = await run(['q1', '--task', 't', '--outcome', 'abandoned', '--root', root3, '--job-file', queued]);
  assert.equal(r.code, 0, r.stderr);
  const q = JSON.parse(ledger(root3));
  assert.equal(q.notes, `Hub job q1. Hub status: queued; error: ${'e'.repeat(120)}`);
  assert.match(q.id, new RegExp(`^${new Date().toISOString().slice(0, 10)}-hub-q1$`, 'u'));

  // Dry run writes nothing.
  const root4 = newRoot('d');
  r = await run(base(root4, file, ['--dry-run']));
  assert.equal(r.code, 0);
  assert.equal(JSON.parse(r.stdout).id, '2026-09-21-hub-abc123');
  assert.equal(ledger(root4), '');

  // Usage errors.
  r = await run(['abc123', '--root', root4, '--job-file', file]);
  assert.equal(r.code, 2);
  r = await run(base(root4, file, ['--first-pass', 'maybe']));
  assert.equal(r.code, 2);

  // HTTP path: 502 twice then 200.
  let hits = 0;
  let seen;
  const server = http.createServer((req, res) => {
    hits++;
    seen = req.headers;
    if (hits <= 2) { res.writeHead(502); res.end('bad gateway'); return; }
    if (req.url !== '/api/jobs/abc123') { res.writeHead(404); res.end(); return; }
    res.writeHead(200, { 'content-type': 'application/json' });
    res.end(JSON.stringify(done));
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  const envFile = path.join(tmp, 'hub.env');
  fs.writeFileSync(envFile, `# comment\nCLOUD_HUB_URL="http://127.0.0.1:${server.address().port}/"\nCLOUD_HUB_TOKEN='${TOKEN}'\n`);
  const root5 = newRoot('e');
  r = await run(['abc123', '--task', 't', '--outcome', 'accepted', '--root', root5], { HUB_ENV: envFile, HUB_RETRY_MS: '20' });
  assert.equal(r.code, 0, r.stderr);
  assert.equal(hits, 3);
  assert.equal(seen.authorization, `Bearer ${TOKEN}`);
  assert.equal(seen['user-agent'], 'ClaudeCodeHubClient/1.0');
  assert.equal(JSON.parse(ledger(root5)).tokensIn, 1000);

  // Persistent 503 gives up (5 attempts) with exit 1.
  hits = -100;
  server.removeAllListeners('request');
  server.on('request', (req, res) => { hits++; res.writeHead(503); res.end(); });
  hits = 0;
  r = await run(['zzz', '--task', 't', '--outcome', 'accepted', '--root', root5], { HUB_ENV: envFile, HUB_RETRY_MS: '5' });
  assert.equal(r.code, 1);
  assert.equal(hits, 5);
  assert.match(r.stderr, /HTTP 503/u);
  await new Promise((resolve) => server.close(resolve));

  // Token never leaks.
  for (const text of outputs) assert.ok(!text.includes(TOKEN), 'token leaked');
  console.log('test-ledger-hub ok');
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}
