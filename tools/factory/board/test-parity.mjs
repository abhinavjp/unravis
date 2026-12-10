import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { once } from 'node:events';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { collect, validateSnapshot } from './collect.mjs';
import { collectLive } from './live.mjs';
import { main as cli } from './cli.mjs';
import { createBoardMcp } from './mcp.mjs';
import { createBoardServer } from './server.mjs';
import { readRounds } from '../rounds/read.mjs';

const root = path.resolve(fileURLToPath(new URL('../../../', import.meta.url)));
const factory = fileURLToPath(new URL('../factory.mjs', import.meta.url));
const mcp = fileURLToPath(new URL('./mcp.mjs', import.meta.url));
const collectUrl = new URL('./collect.mjs', import.meta.url).href;
const at = '2026-12-10T12:00:00.000Z';
const now = () => Date.parse(at);
const request = (id, method, params) => ({ jsonrpc: '2.0', id, method, ...(params === undefined ? {} : { params }) });
const call = (id = 1) => request(id, 'tools/call', { name: 'factory_board', arguments: {} });

function fixture() {
  const state = { item: 'alpha', title: 'Alpha', stage: 'implement', stages: {}, links: {}, blockers: [] };
  return collect({ now, conductor: { passTime: at, plan: [{ kind: 'you', item: 'alpha', why: 'Decision needed' }] },
    facts: { repo: 'example/project', host: 'local', generatedAt: at,
      git: { snapshots: [{ ref: 'origin/develop', items: { alpha: { value: state } } }] },
      github: { value: { pulls: [], truncated: { pulls: false } } },
      usage: { value: { pct5h: 20, pct7d: 30 }, observedAt: at } },
    rounds: [], metrics: { speed: { observedAt: at, pr: { n: 2, p90: 42 }, ci: { n: 3, p90: 73 } } } });
}

// Replace only the live collector in child processes, while retaining the real
// schema validator and all CLI and transport code. No external runner is used.
function offlineEnv(snapshot) {
  const loader = `export async function load(url, context, next) {
    if (url === ${JSON.stringify(collectUrl)}) return {
      format: 'module', shortCircuit: true,
      source: "export * from " + JSON.stringify(url + '?actual') +
        "; export async function collectSnapshot({root} = {}) { if (root !== process.env.BOARD_PARITY_ROOT) throw new Error('wrong root'); return JSON.parse(process.env.BOARD_PARITY_FIXTURE); }"
    };
    return next(url, context);
  }`;
  const uri = `data:text/javascript;base64,${Buffer.from(loader).toString('base64')}`;
  return { ...process.env, NODE_OPTIONS: `--no-warnings --experimental-loader=${uri}`,
    BOARD_PARITY_ROOT: root, BOARD_PARITY_FIXTURE: JSON.stringify(snapshot) };
}

// Keep the real collector and conductor, but inject offline observation runners
// and a fixed clock so independent processes can compare the complete snapshot.
function realDataEnv(local) {
  const liveUrl = new URL('./live.mjs', import.meta.url).href;
  const conductUrl = new URL('../conduct/conduct.mjs', import.meta.url).href;
  const runnerUrl = new URL('../observe/lib.mjs', import.meta.url).href;
  const loader = `export async function load(url, context, next) {
    if (url === ${JSON.stringify(liveUrl)}) {
      const loaded = await next(url, context);
      const clock = "const RealDate = Date; globalThis.Date = class extends RealDate { constructor(...args) { super(...(args.length ? args : [" + ${now()} + "])); } static now() { return " + ${now()} + "; } };\\n";
      return { ...loaded, source: clock + loaded.source.toString() };
    }
    if (url === ${JSON.stringify(conductUrl)}) {
      const actual = url + '?actual';
      return { format: 'module', shortCircuit: true, source:
        "export * from " + JSON.stringify(actual) + "; import { conductForBoard as real } from " + JSON.stringify(actual) +
        "; export function conductForBoard(options) { return real({ ...options, run: () => ({ status: 1, stdout: '' }), getFacts: () => ({ generatedAt: " + JSON.stringify(${JSON.stringify(at)}) + ", git: { snapshots: [] }, github: { unknown: true }, usage: { unknown: true }, hub: {}, sessions: { unknown: true } }) }); }" };
    }
    if (url === ${JSON.stringify(runnerUrl)}) {
      const actual = url + '?actual';
      return { format: 'module', shortCircuit: true, source:
        "export * from " + JSON.stringify(actual) +
        "; export function createRunner() { const unavailable = async () => ({ unknown: true, reason: 'offline' }); return { git: unavailable, gh: unavailable, fetch: unavailable }; }" };
    }
    return next(url, context);
  }`;
  const uri = `data:text/javascript;base64,${Buffer.from(loader).toString('base64')}`;
  return { ...process.env, NODE_OPTIONS: `--no-warnings --experimental-loader=${uri}`,
    LOCALAPPDATA: local, UNRAVIS_FACTORY_DIR: path.join(local, 'factory'), HOME: local,
    USERPROFILE: local, HUB_TOKEN_FILE: path.join(local, 'missing-token'), HUB_ENV: path.join(local, 'missing-hub') };
}

function run(file, args, snapshot, input) {
  const result = spawnSync(process.execPath, [file, ...args], {
    cwd: root, env: offlineEnv(snapshot), input, encoding: 'utf8', windowsHide: true, timeout: 15000,
  });
  assert.ifError(result.error);
  return result;
}

async function api(t, snapshot) {
  const board = createBoardServer({ root, getSnapshot: ({ root: requested }) => {
    assert.equal(requested, root);
    return snapshot;
  } });
  const address = await board.listen();
  t.after(() => board.close());
  const response = await new Promise((resolve, reject) => {
    http.get({ host: '127.0.0.1', port: address.port, path: '/api/snapshot' }, (res) => {
      let body = '';
      res.setEncoding('utf8');
      res.on('data', (part) => { body += part; });
      res.on('end', () => resolve({ status: res.statusCode, body }));
      res.on('error', reject);
    }).on('error', reject);
  });
  assert.equal(response.status, 200);
  return JSON.parse(response.body);
}

function mcpProcess(snapshot, messages) {
  const result = run(mcp, ['--root', root], snapshot, `${messages.join('\n')}\n`);
  assert.equal(result.status, 0, result.stderr);
  assert.equal(result.stderr, '');
  return result.stdout.trim().split('\n').map((line) => JSON.parse(line));
}

const snapshotFrom = (response) => {
  assert.equal(response.result.isError, undefined);
  assert.deepEqual(response.result.content.map((entry) => entry.type), ['text']);
  return JSON.parse(response.result.content[0].text);
};

test('api-cli-mcp-equal', async (t) => {
  for (const snapshot of [fixture(), collect({ now })]) {
    assert.deepEqual(validateSnapshot(snapshot), []);
    const apiData = await api(t, snapshot);
    const cliRun = run(factory, ['board', '--json', '--root', root], snapshot);
    assert.equal(cliRun.status, 0, cliRun.stderr);
    assert.equal(cliRun.stderr, '');
    const [response] = mcpProcess(snapshot, [JSON.stringify(call())]);
    assert.deepEqual(JSON.parse(cliRun.stdout), snapshot);
    assert.deepEqual(apiData, snapshot);
    assert.deepEqual(snapshotFrom(response), snapshot);
  }
  const defaultRun = run(factory, ['--root', root, 'board'], fixture());
  assert.equal(defaultRun.status, 0, defaultRun.stderr);
  assert.deepEqual(JSON.parse(defaultRun.stdout), fixture());
});

test('mcp-tool-read-only', async () => {
  let calls = 0;
  const handle = createBoardMcp({ root, collector: () => { calls++; return fixture(); } });
  const initialized = await handle(request(1, 'initialize', { protocolVersion: '2024-11-05',
    capabilities: {}, clientInfo: { name: 'test', version: '1' } }));
  assert.equal(initialized.result.protocolVersion, '2024-11-05');
  assert.deepEqual(initialized.result.capabilities, { tools: {} });
  const listing = await handle(request(2, 'tools/list'));
  assert.equal(listing.result.tools.length, 1);
  const [tool] = listing.result.tools;
  assert.equal(tool.name, 'factory_board');
  assert.equal(tool.annotations.readOnlyHint, true);
  assert.equal(tool.annotations.destructiveHint, false);
  assert.deepEqual(tool.inputSchema, { type: 'object', properties: {}, additionalProperties: false });
  assert.equal(calls, 0);
  assert.equal((await handle(request(3, 'tools/call', { name: tool.name, arguments: { write: true } }))).error.code, -32602);
  assert.equal(calls, 0);
});

test('mcp-unknown-tool-error', async () => {
  let calls = 0;
  const handle = createBoardMcp({ root, collector: () => { calls++; return fixture(); } });
  const response = await handle(request('unknown', 'tools/call', { name: 'factory_write', arguments: {} }));
  assert.deepEqual(response, { jsonrpc: '2.0', id: 'unknown', error: { code: -32602, message: 'Unknown tool' } });
  assert.equal(calls, 0);
  assert.equal((await handle(request(2, 'tools/delete'))).error.code, -32601);
  assert.equal(calls, 0);
});

test('same-data-via-api-and-cli', async (t) => {
  // Exercise local round files without relying on an ignored .forge checkout.
  const roundRoot = fs.mkdtempSync(path.join(os.tmpdir(), 'board-rounds-'));
  t.after(() => fs.rmSync(roundRoot, { recursive: true, force: true }));
  const dir = path.join(roundRoot, '.forge', 'factory-complete', 'decisions');
  fs.mkdirSync(dir, { recursive: true });
  const round = JSON.parse(fs.readFileSync(path.join(root, 'docs/factory/vision/decisions/R1.round.json'), 'utf8'));
  fs.writeFileSync(path.join(dir, 'R1.round.json'), JSON.stringify({ ...round, item: 'factory-complete', roundId: 'R1', revision: 1 }));
  const rounds = readRounds({ root: roundRoot });
  assert.ok(rounds.length > 0);
  const snapshot = await collectLive({ root, now, sources: {
    conduct: () => ({ conductor: { passTime: at, plan: [] }, facts: { generatedAt: at }, rounds }),
    rounds: () => rounds, daily: () => null, metrics: () => ({}),
  } });
  assert.deepEqual(snapshot.details.rounds, rounds);
  assert.deepEqual(await api(t, snapshot), snapshot);
  let output = '';
  await cli(['--json', '--root', root], { collector: ({ root: requested }) => {
    assert.equal(requested, root);
    return snapshot;
  }, output: { write: (text) => { output += text; } } });
  assert.deepEqual(JSON.parse(output), snapshot);
  const handle = createBoardMcp({ root, collector: ({ root: requested }) => {
    assert.equal(requested, root);
    return snapshot;
  } });
  assert.deepEqual(snapshotFrom(await handle(call())), snapshot);
  output = '';
  await assert.rejects(cli(['--json', '--root', root], { collector: () => ({}),
    output: { write: (text) => { output += text; } } }), /Invalid snapshot/u);
  assert.equal(output, '');
  let message;
  const log = console.log;
  console.log = (text) => { message = text; };
  let board;
  try { board = await cli(['serve', '--port', '0', '--root', root], { getSnapshot: () => snapshot }); }
  finally { console.log = log; }
  t.after(() => board.close());
  const match = /^Factory board: http:\/\/127\.0\.0\.1:(\d+)\/$/u.exec(message);
  assert.ok(match);
  const data = await new Promise((resolve, reject) => {
    http.get({ host: '127.0.0.1', port: Number(match[1]), path: '/api/snapshot' }, (res) => {
      let body = '';
      res.setEncoding('utf8');
      res.on('data', (part) => { body += part; });
      res.on('end', () => resolve({ status: res.statusCode, body }));
      res.on('error', reject);
    }).on('error', reject);
  });
  assert.equal(data.status, 200);
  assert.deepEqual(JSON.parse(data.body), snapshot);
  const local = fs.mkdtempSync(path.join(os.tmpdir(), 'board-parity-'));
  t.after(() => fs.rmSync(local, { recursive: true, force: true }));
  const env = realDataEnv(local);
  const serverUrl = new URL('./server.mjs', import.meta.url).href;
  const script = `(async () => { const { createBoardServer } = await import(${JSON.stringify(serverUrl)});
    const server = createBoardServer({ root: ${JSON.stringify(roundRoot)} });
    const address = await server.listen();
    console.log(address.port);
    process.stdin.resume();
    process.stdin.on('end', () => server.close()); })().catch(() => { process.exitCode = 1; });`;
  const child = spawn(process.execPath, ['-e', script], {
    cwd: root, env, stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true,
  });
  t.after(() => { if (child.exitCode === null) child.kill(); });
  const exit = once(child, 'exit');
  const port = await new Promise((resolve, reject) => {
    let text = '';
    const timer = setTimeout(() => reject(new Error('Board server did not start')), 10000);
    child.stdout.setEncoding('utf8');
    child.stdout.on('data', (part) => {
      text += part;
      if (text.includes('\n')) { clearTimeout(timer); resolve(Number(text.split('\n')[0])); }
    });
    child.once('error', (error) => { clearTimeout(timer); reject(error); });
    child.once('exit', () => { clearTimeout(timer); reject(new Error('Board server exited before starting')); });
  });
  assert.ok(Number.isInteger(port) && port > 0);
  const productionApi = await new Promise((resolve, reject) => {
    http.get({ host: '127.0.0.1', port, path: '/api/snapshot' }, (res) => {
      let body = '';
      res.setEncoding('utf8');
      res.on('data', (part) => { body += part; });
      res.on('end', () => resolve({ status: res.statusCode, body }));
      res.on('error', reject);
    }).on('error', reject);
  });
  assert.equal(productionApi.status, 200);
  const productionSnapshot = JSON.parse(productionApi.body);
  assert.deepEqual(productionSnapshot.details.rounds, rounds);
  const productionCli = spawnSync(process.execPath, [factory, 'board', '--json', '--root', roundRoot],
    { cwd: root, env, encoding: 'utf8', windowsHide: true, timeout: 30000 });
  assert.ifError(productionCli.error);
  assert.equal(productionCli.status, 0, productionCli.stderr);
  assert.deepEqual(JSON.parse(productionCli.stdout), productionSnapshot);
  const productionMcp = spawnSync(process.execPath, [mcp, '--root', roundRoot], {
    cwd: root, env, input: `${JSON.stringify(call())}\n`, encoding: 'utf8', windowsHide: true, timeout: 30000,
  });
  assert.ifError(productionMcp.error);
  assert.equal(productionMcp.status, 0, productionMcp.stderr);
  assert.deepEqual(snapshotFrom(JSON.parse(productionMcp.stdout)), productionSnapshot);
  child.stdin.end();
  assert.deepEqual(await exit, [0, null]);
});

test('same-data-via-mcp', async (t) => {
  const snapshot = fixture();
  const messages = [
    JSON.stringify(request(1, 'initialize', { protocolVersion: '2025-06-18', capabilities: {},
      clientInfo: { name: 'test', version: '1' } })),
    JSON.stringify({ jsonrpc: '2.0', method: 'notifications/initialized' }),
    JSON.stringify(request(2, 'tools/list')),
    JSON.stringify(call(3)),
    JSON.stringify(request(4, 'tools/call', { name: 'missing' })),
    'not json',
    JSON.stringify(call(5)),
  ];
  const responses = mcpProcess(snapshot, messages);
  assert.equal(responses.length, 6);
  assert.equal(responses[0].result.protocolVersion, '2025-06-18');
  assert.equal(responses[1].result.tools[0].name, 'factory_board');
  assert.deepEqual(snapshotFrom(responses[2]), snapshot);
  assert.equal(responses[3].error.code, -32602);
  assert.equal(responses[4].error.code, -32700);
  assert.deepEqual(snapshotFrom(responses[5]), snapshot);
  const broken = createBoardMcp({ root, collector: () => { throw new Error('private detail'); } });
  assert.deepEqual((await broken(call())).result, {
    content: [{ type: 'text', text: 'Snapshot unavailable' }], isError: true,
  });
  const invalid = createBoardMcp({ root, collector: () => ({}) });
  assert.equal((await invalid(call())).result.isError, true);
  const child = spawn(process.execPath, [mcp, '--root', root], {
    cwd: root, env: offlineEnv(snapshot), stdio: ['pipe', 'pipe', 'pipe'], windowsHide: true,
  });
  t.after(() => { if (child.exitCode === null) child.kill(); });
  const exit = once(child, 'exit');
  child.stdin.write(`${JSON.stringify(call(9))}\n`);
  const line = await new Promise((resolve, reject) => {
    let text = '';
    const timer = setTimeout(() => reject(new Error('MCP did not respond while stdin was open')), 5000);
    child.stdout.setEncoding('utf8');
    child.stdout.on('data', (part) => {
      text += part;
      if (text.includes('\n')) { clearTimeout(timer); resolve(text.split('\n')[0]); }
    });
    child.once('error', (error) => { clearTimeout(timer); reject(error); });
    child.once('exit', () => { clearTimeout(timer); reject(new Error('MCP exited before responding')); });
  });
  assert.deepEqual(snapshotFrom(JSON.parse(line)), snapshot);
  child.stdin.end();
  assert.deepEqual(await exit, [0, null]);
});
