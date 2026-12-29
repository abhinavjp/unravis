// The status page answers only the Windows account it runs as: another local account shares 127.0.0.1 but gets no data, token or button.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { clientPid, createPeerCheck, guardConnections, listenerIsMine, listenerPids, taskIsListed } from './peer.mjs';
import { createDashboard } from './server.mjs';

const SOCKET = { remoteAddress: '127.0.0.1', remotePort: 5000, localPort: 8791 };
const NETSTAT = (pid) => `\r\nAktive Verbindungen\r\n\r\n  Proto  Lokale Adresse  Remoteadresse  Status  PID\r\n  TCP    127.0.0.1:8791   127.0.0.1:5000   HERGESTELLT  10\r\n  TCP    127.0.0.1:5000   127.0.0.1:8791   HERGESTELLT  ${pid}\r\n  TCP    127.0.0.1:50001  127.0.0.1:8791   HERGESTELLT  99\r\n`;
const LISTED = '"msedge.exe","42","Console","1","66,776 K"\r\n';
const NONE = 'INFO: No tasks are running which match the specified criteria.\r\n';
const check = (answers, more = {}) => {
  const left = [...answers];
  return createPeerCheck({ platform: 'win32', account: 'PC\\owner', run: async () => { const a = left.shift(); if (a instanceof Error) throw a; return a; }, ...more });
};

test('the client end of the connection is found by its exact ports', () => {
  assert.equal(clientPid(NETSTAT(42), 5000, 8791), '42');
  assert.equal(clientPid(NETSTAT(0), 5000, 8791), null, 'process 0 is a closed connection');
  assert.equal(clientPid(NETSTAT(42), 5001, 8791), null);
  assert.equal(clientPid(`${NETSTAT(42)}  TCP 127.0.0.1:5000 127.0.0.1:8791 X 43\r\n`, 5000, 8791), null, 'two holders is unknown');
  assert.equal(taskIsListed(LISTED, '42'), true);
  assert.equal(taskIsListed(LISTED, '4'), false);
  assert.equal(taskIsListed(NONE, '42'), false);
});

test('only a process of this account that still holds the connection passes; anything unknown is refused', async () => {
  assert.equal(await check([NETSTAT(42), LISTED, NETSTAT(42)])(SOCKET), true);
  assert.equal(await check([NETSTAT(42), NONE])(SOCKET), false, 'another account');
  assert.equal(await check([NETSTAT(42), LISTED, NETSTAT(43)])(SOCKET), false, 'the connection changed hands');
  assert.equal(await check(['', LISTED, NETSTAT(42)])(SOCKET), false);
  assert.equal(await check([new Error('timed out')])(SOCKET), false);
  assert.equal(await check([NETSTAT(42), new Error('timed out')])(SOCKET), false);
  assert.equal(await check([NETSTAT(42), LISTED, NETSTAT(42)], { account: null })(SOCKET), false);
  assert.equal(await check([NETSTAT(42), LISTED, NETSTAT(42)], { platform: 'linux' })(SOCKET), false);
  assert.equal(await check([NETSTAT(42), LISTED, NETSTAT(42)])({ ...SOCKET, remoteAddress: '10.0.0.5' }), false);
});

test('a flood of connections is refused past the queue and never runs more than four checks at once', async () => {
  let running = 0; let most = 0; const open = [];
  const same = createPeerCheck({ platform: 'win32', account: 'PC\\owner', run: () => { running++; most = Math.max(most, running); return new Promise((resolve) => open.push(() => { running--; resolve(''); })); } });
  const all = Array.from({ length: 50 }, () => same(SOCKET));
  let done = false; const end = Promise.all(all).then((r) => { done = true; return r; });
  while (!done) { await new Promise((r) => setImmediate(r)); open.splice(0).forEach((f) => f()); }
  assert.deepEqual(await end, Array(50).fill(false));
  assert.equal(most, 4);
});

const ask = (port, url, { method = 'GET', headers = {}, agent } = {}) => new Promise((resolve, reject) => {
  const req = http.request({ host: '127.0.0.1', port, path: url, method, agent, headers }, (res) => { let body = ''; res.on('data', (c) => { body += c; }); res.on('end', () => resolve({ status: res.statusCode, body })); });
  req.on('error', reject); req.end();
});

test('another account gets the page files and health, and no data, token, decision page or button', async () => {
  const roundsDir = fs.mkdtempSync(path.join(os.tmpdir(), 'dash-peer-'));
  for (const ext of ['html', 'json']) fs.writeFileSync(path.join(roundsDir, `r1.${ext}`), '{}');
  let answer = async () => false; let acted = 0; let asked = 0;
  const dash = createDashboard({ ctx: { roundsDir }, collector: async () => ({ secret: 'data' }), stamp: () => 'x', actions: async () => { acted++; return { status: 200, body: {} }; }, sameAccount: (s) => { asked++; return answer(s); } });
  const { port } = await dash.listen();
  const agent = new http.Agent({ keepAlive: true, maxSockets: 1 });
  try {
    for (const url of ['/', '/home', '/home.js', '/status', '/healthz', '/api/version']) assert.equal((await ask(port, url)).status, 200, url);
    const closed = ['/api/snapshot', '/api/item', '/api/item/BL-1', '/api/session', '/round/r1', '/api/snapshot?x=/healthz', '/nothing'];
    for (const url of closed) { const r = await ask(port, url); assert.equal(r.status, 403, url); assert.doesNotMatch(r.body, /secret|token/u); }
    const headers = { origin: `http://127.0.0.1:${port}`, 'content-type': 'application/json' };
    assert.equal((await ask(port, '/api/action/homestretch.open', { method: 'POST', headers })).status, 403);
    answer = async () => { throw new Error('lookup broke'); };
    assert.equal((await ask(port, '/api/session')).status, 403, 'a broken lookup is a refusal');
    assert.equal(acted, 0);
    answer = async () => true; asked = 0;
    const { token } = JSON.parse((await ask(port, '/api/session', { agent })).body);
    assert.equal((await ask(port, '/round/r1', { agent })).status, 200);
    assert.equal((await ask(port, '/api/action/homestretch.open', { method: 'POST', agent, headers: { ...headers, 'x-factory-token': token } })).status, 200);
    assert.equal(acted, 1);
    assert.equal(asked, 1, 'one kept connection is checked once');
  } finally { agent.destroy(); await dash.close(); fs.rmSync(roundsDir, { recursive: true, force: true }); }
});

test('on Windows the real lookup accepts this account and refuses another', { skip: process.platform !== 'win32' }, async () => {
  const server = net.createServer(() => {}); await new Promise((r) => server.listen(0, '127.0.0.1', r));
  const client = net.connect(server.address().port, '127.0.0.1'); await new Promise((r) => client.once('connect', r));
  try {
    const socket = { remoteAddress: '127.0.0.1', remotePort: client.localPort, localPort: server.address().port };
    assert.equal(await createPeerCheck()(socket), true);
    assert.equal(await createPeerCheck({ account: 'NT AUTHORITY\\SYSTEM' })(socket), false);
  } finally { client.destroy(); server.close(); }
});

test('a program of another account that listens on the port is not ours, whatever address it took', { skip: process.platform !== 'win32' }, async (t) => {
  const net = ['  TCP    127.0.0.1:8791   0.0.0.0:0   LISTENING   42', '  TCP    [::]:8791   [::]:0   LISTENING   43', '  TCP    127.0.0.1:8791   127.0.0.1:5000   ESTABLISHED   44'].join('\r\n');
  assert.deepEqual(listenerPids(net, 8791), ['42', '43']);
  const check = (mine) => listenerIsMine(8791, { account: 'PC\\owner', run: async (tool, args) => (tool === 'netstat.exe' ? net : mine.includes(args[1].slice(7)) ? `"node.exe","${args[1].slice(7)}","x"` : 'INFO: none')});
  assert.equal(await check(['42', '43']), true);
  assert.equal(await check(['42']), false);
  const server = http.createServer(); await new Promise((r) => server.listen(0, '127.0.0.1', r)); t.after(() => server.close());
  assert.equal(await listenerIsMine(server.address().port), true);
  assert.equal(await listenerIsMine(server.address().port, { account: 'NT AUTHORITY\\SYSTEM' }), false);
});

test('a guarded server asks once per connection and refuses another account', async (t) => {
  let asked = 0; let mine = true;
  const server = http.createServer(async (req, res) => { res.statusCode = await allowed(req) ? 200 : 403; res.end(); });
  const allowed = guardConnections(server, { platform: 'win32', sameAccount: async () => { asked++; return mine; } });
  await new Promise((r) => server.listen(0, '127.0.0.1', r)); t.after(() => { server.closeAllConnections(); server.close(); });
  const agent = new http.Agent({ keepAlive: true, maxSockets: 1 }); t.after(() => agent.destroy());
  const get = (use) => new Promise((resolve, reject) => http.get({ port: server.address().port, host: '127.0.0.1', agent: use }, (res) => { res.resume(); res.on('end', () => resolve(res.statusCode)); }).on('error', reject));
  assert.deepEqual([await get(agent), await get(agent), asked], [200, 200, 1]);
  mine = false;
  assert.equal(await get(false), 403);
});

// Five reviews in a row found one more port that any account of this PC could reach. A new listener is refused here until it checks the account
// or its reason not to is written down. Limits: it reads the tools folder only, sees that a check is there and not that every route uses it, and
// does not look at programs that connect to somebody else's port (Docker: tools/ci/test-docker-owner.mjs).
const LISTENERS_WITHOUT_CHECK = {
  'tools/blackbox-reliability/Lib.ps1': 'finds a free port or stands in for a test target, records nothing for the owner',
  'tools/decide/lib/server.mjs': 'every request must carry the unguessable address of one decision, kept in this account\'s own folder',
  'tools/factory/conduct/cli-usage.mjs': 'one connection that must start with a random nonce',
  'tools/factory/dashboard/homestretch.mjs': 'only finds a free port',
  'tools/live-verify/lib.mjs': 'emulated Redis with made-up data',
};
test('every server the tools open checks who connects, or says why not', () => {
  const root = path.resolve(import.meta.dirname, '../../..');
  const found = [];
  const walk = (dir) => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const file = path.join(dir, entry.name); const rel = path.relative(root, file).replaceAll('\\', '/');
      if (entry.isDirectory()) { if (!['node_modules', 'tests', 'specs', 'fixtures', 'dist'].includes(entry.name)) walk(file); continue; }
      if (!/\.(?:mjs|cjs|js|ts|ps1|py)$/u.test(entry.name) || /^test[-_]|\.(?:test|spec)\./iu.test(entry.name)) continue;
      const text = fs.readFileSync(file, 'utf8');
      if (/createServer\(|HttpListener|TcpListener|HTTPServer|http\.server|NamedPipeServerStream/u.test(text)) found.push([rel, /guardConnections\(server|createPeerCheck\(\)/u.test(text)]);
    }
  };
  walk(path.join(root, 'tools'));
  assert.deepEqual(found.filter(([, checked]) => checked).map(([file]) => file).sort(), ['tools/decisions/lib/serve.mjs', 'tools/factory/board/server.mjs', 'tools/factory/dashboard/server.mjs']);
  assert.deepEqual(found.filter(([, checked]) => !checked).map(([file]) => file).sort(), Object.keys(LISTENERS_WITHOUT_CHECK));
});
