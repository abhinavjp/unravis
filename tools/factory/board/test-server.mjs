import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { createBoardServer } from './server.mjs';

const fixture = JSON.parse(fs.readFileSync(new URL('../../../docs/prototypes/factory-board/capture/snapshot.json', import.meta.url), 'utf8'));
const factory = fileURLToPath(new URL('../factory.mjs', import.meta.url));

async function start(t, options = {}) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-board-'));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  const ui = path.join(dir, 'ui');
  fs.mkdirSync(ui);
  fs.writeFileSync(path.join(ui, 'index.html'), '<h1>Board</h1>');
  fs.writeFileSync(path.join(dir, 'secret.txt'), 'outside');
  const board = createBoardServer({ staticDir: ui, getSnapshot: () => fixture, ...options });
  const address = await board.listen();
  t.after(() => board.close());
  return { board, address, dir, ui };
}

function request(address, target = '/', { method = 'GET', headers = {} } = {}) {
  return new Promise((resolve, reject) => {
    const req = http.request({ host: '127.0.0.1', port: address.port, path: target, method, headers }, (res) => {
      const chunks = [];
      res.on('data', (chunk) => chunks.push(chunk));
      res.on('end', () => resolve({ status: res.statusCode, headers: res.headers, body: Buffer.concat(chunks).toString() }));
      res.on('error', reject);
    });
    req.on('error', reject);
    req.end();
  });
}

test('binds-loopback-only', async (t) => {
  const { address } = await start(t);
  assert.equal(address.address, '127.0.0.1');
  assert.equal(address.family, 'IPv4');
  assert.equal((await request(address)).body, '<h1>Board</h1>');
  assert.equal((await request(address, '/', { headers: { host: `attacker.example:${address.port}` } })).status, 403);
  const run = spawnSync(process.execPath, [factory, 'board', 'serve', '--bogus'], { encoding: 'utf8', windowsHide: true });
  assert.equal(run.status, 2);
  assert.match(run.stderr, /Unknown option: --bogus/u);
});

test('post-refused', async (t) => {
  const { address } = await start(t);
  for (const method of ['POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS', 'HEAD']) {
    for (const target of ['/', '/api/snapshot', '/api/approve', '/%2e%2e/secret']) {
      const response = await request(address, target, { method, headers: { origin: 'https://attacker.example' } });
      assert.equal(response.status, 405, `${method} ${target}`);
      assert.equal(response.headers['access-control-allow-origin'], undefined);
      assert.equal(response.headers['access-control-allow-methods'], undefined);
    }
  }
});

test('path-traversal-refused', async (t) => {
  const { address, dir, ui } = await start(t);
  for (const target of ['/../secret.txt', '/%2e%2e/secret.txt', '/a/%2e%2e%2fsecret.txt',
    '/%252e%252e/secret.txt', '/..%5csecret.txt', '//secret.txt', '/%00', '/C:/secret.txt']) {
    const response = await request(address, target);
    assert.ok(response.status >= 400, `${target}: ${response.status}`);
    assert.notEqual(response.body, 'outside');
  }
  try {
    fs.symlinkSync(path.join(dir, 'secret.txt'), path.join(ui, 'link.txt'), 'file');
    assert.equal((await request(address, '/link.txt')).status, 403);
  } catch (error) {
    // Windows may not grant the process permission to create a symlink.
    if (!['EPERM', 'EACCES'].includes(error.code)) throw error;
  }
});

test('snapshot-endpoint-valid', async (t) => {
  let calls = 0;
  const { address } = await start(t, { getSnapshot: async () => ({ ...fixture, capturedAt: `request-${++calls}` }) });
  const first = await request(address, '/api/snapshot');
  const second = await request(address, '/api/snapshot?fresh=1');
  assert.equal(first.status, 200);
  assert.match(first.headers['content-type'], /^application\/json/u);
  assert.equal(first.headers['cache-control'], 'no-store');
  assert.equal(first.headers['access-control-allow-origin'], undefined);
  assert.deepEqual(JSON.parse(first.body), { ...fixture, capturedAt: 'request-1' });
  assert.deepEqual(JSON.parse(second.body), { ...fixture, capturedAt: 'request-2' });
  assert.equal(calls, 2);
  assert.ok(Array.isArray(JSON.parse(first.body).items));
});

test('no-write-endpoint', async (t) => {
  const { board, address } = await start(t);
  for (const target of ['/api/tell', '/api/approve', '/api/run', '/api/ask', '/api/answer']) {
    assert.equal((await request(address, target, { method: 'POST' })).status, 405);
    assert.equal((await request(address, target)).status, 404);
  }
  assert.throws(() => board.register('GET', '/api/snapshot', () => {}), /already registered/u);
  assert.throws(() => board.register('POST', '/../outside', () => {}), /Invalid route/u);
  let called = 0;
  board.register('POST', '/api/future', (_req, res) => { called++; res.writeHead(204); res.end(); });
  assert.equal((await request(address, '/api/future', { method: 'POST' })).status, 204);
  assert.equal(called, 1);
  assert.equal((await request(address, '/api/future', { method: 'DELETE' })).status, 405);
  board.register('POST', '/api/error', () => { throw new Error('sensitive detail'); });
  const failed = await request(address, '/api/error', { method: 'POST' });
  assert.equal(failed.status, 500);
  assert.equal(failed.body, 'Route unavailable');
});

test('snapshot-failure-is-unavailable', async (t) => {
  const { address } = await start(t, { getSnapshot: () => { throw new Error('sensitive detail'); } });
  const response = await request(address, '/api/snapshot');
  assert.equal(response.status, 503);
  assert.equal(response.body, 'Snapshot unavailable');
});
