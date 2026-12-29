// The page host: one small server on 127.0.0.1 for all open decisions of this account. It starts when a decision is
// opened, keeps the same port (so an open page finds it again after a restart) and stops when nothing is open.
// Each decision has its own unguessable address, so no other site and no other account on the computer can read or answer it.
import fs from 'node:fs';
import http from 'node:http';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { timingSafeEqual } from 'node:crypto';
import { fileURLToPath } from 'node:url';
import { createOnce, DecideError, digest, parseJson, readJsonIf, requireAllowed, sleep, token, writeJson } from './util.mjs';
import { renderRound } from './render.mjs';
import * as store from './store.mjs';

export const VERSION = JSON.parse(fs.readFileSync(new URL('../package.json', import.meta.url), 'utf8')).version;
// Tells a server started from this very code from one left over from another install.
const KIT = fileURLToPath(new URL('..', import.meta.url));
export const BUILD = digest(['lib', 'page', 'bin'].flatMap((d) => fs.readdirSync(path.join(KIT, d)).filter((f) => /\.(?:mjs|html)$/u.test(f)).sort().map((f) => fs.readFileSync(path.join(KIT, d, f), 'utf8'))).join('\0')).slice(0, 16);
const BODY_LIMIT = 1024 * 1024;
const CLI = fileURLToPath(new URL('../bin/decide.mjs', import.meta.url));
const TYPES = { '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.webp': 'image/webp', '.gif': 'image/gif', '.svg': 'image/svg+xml', '.avif': 'image/avif', '.html': 'text/html; charset=utf-8' };
const hostFile = () => path.join(store.home(), 'host.json');
const same = (a, b) => { const x = Buffer.from(String(a)), y = Buffer.from(String(b)); return x.length === y.length && timingSafeEqual(x, y); };

export const pageUrl = (host, meta) => `http://127.0.0.1:${host.port}/${meta.id}/${meta.key}/`;

// What the page starts from: the answers so far or, when it was closed right after Send, the answers that were sent.
function draftOf(meta) {
  const { dir, last } = store.outcome(meta.id), kept = readJsonIf(path.join(dir, 'draft.json'));
  if (kept || !last) return kept;
  const prints = store.prints(meta.id, last.revision), modes = { answered: 'choice', unanswered: 'choice', custom: 'custom', 'not-sure': 'notsure', later: 'later' };
  const ans = Object.fromEntries(last.answers.answers.filter((a) => modes[a.status] && (a.status !== 'unanswered' || a.note || Object.keys(a.perItem).length))
    .map((a) => [a.questionId, { mode: modes[a.status], sel: a.selected, per: a.perItem, exc: a.exceptions, ctext: a.custom, note: a.note, fp: prints[a.questionId] }]));
  return { t: Date.parse(last.storedAt), screen: 'sent', ans, sub: { id: last.submission, state: store.receivedOf(dir, last.submission) ? 'received' : 'stored', revision: last.revision, key: null } };
}
function hostData(meta) {
  return { kind: 'local', agent: meta.origin.agent, decision: meta.id, revision: meta.revision, digest: meta.digest, prints: store.prints(meta.id), draft: draftOf(meta) };
}
function stateOf(id) {
  const { meta, dir } = store.outcome(id);
  const receipts = Object.fromEntries(store.submissionsOf(dir).map((s) => [s.submission, store.receiptFor(id, s.submission)]));
  return { revision: meta.revision, closed: meta.status === 'open' ? null : meta.reason || ' ', receipts };
}

function readBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    let size = 0;
    req.on('data', (chunk) => {
      size += chunk.length;
      if (size > BODY_LIMIT) { reject(new DecideError('Larger than 1 MB', 413)); req.destroy(); } else chunks.push(chunk);
    });
    req.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')));
    req.on('error', reject);
  });
}

export function createHost({ secret = token(), onStop = () => {}, log = () => {} } = {}) {
  let own = '';
  const reply = (res, status, body, headers = {}) => {
    const raw = Buffer.isBuffer(body) || typeof body === 'string';
    res.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'no-referrer',
      'Cross-Origin-Resource-Policy': 'same-origin', ...headers });
    res.end(raw ? body : JSON.stringify(body));
  };
  async function api(req, res, meta, name, query) {
    const route = `${req.method} ${name}`;
    if (route === 'GET state') return reply(res, 200, stateOf(meta.id));
    if (route === 'GET receipt') return reply(res, 200, { receipt: store.receiptFor(meta.id, query.get('submission')) });
    if (route !== 'POST submit' && route !== 'PUT draft') return reply(res, 404, { error: 'Not found' });
    if (String(req.headers['content-type'] ?? '').split(';')[0].trim().toLowerCase() !== 'application/json') return reply(res, 415, { error: 'Send JSON' });
    const body = parseJson(await readBody(req), 'body');
    if (route === 'POST submit') return reply(res, 200, { receipt: store.submit(meta.id, body) });
    const file = path.join(store.decisionDir(meta.id), 'draft.json'), before = readJsonIf(file);
    if (!body || typeof body !== 'object' || typeof body.t !== 'number') return reply(res, 400, { error: 'Not a draft' });
    if (!before || before.t <= body.t) writeJson(file, body); // two pages open: the newest wins
    return reply(res, 200, { ok: true });
  }
  function file(res, meta, name) {
    const base = store.filesDir(meta.id), full = path.join(base, name), type = TYPES[path.extname(name).toLowerCase()];
    if (!type || !full.startsWith(base + path.sep) || !fs.existsSync(full)) return reply(res, 404, { error: 'Not found' });
    // A prototype runs alone: no network, no storage, no way to reach the page around it or its answers.
    const policy = type.startsWith('text/html') ? "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src data:; media-src data:" : "default-src 'none'; style-src 'unsafe-inline'; sandbox";
    return reply(res, 200, fs.readFileSync(full), { 'Content-Type': type, 'Content-Security-Policy': policy, 'Cross-Origin-Resource-Policy': 'cross-origin' });
  }
  async function handle(req, res) {
    const { host, origin } = req.headers;
    if (host !== own || (origin !== undefined && origin !== `http://${own}`)) return reply(res, 403, { error: 'Not from here' });
    const url = new URL(req.url, `http://${own}`), parts = decodeURIComponent(url.pathname).split('/').slice(1);
    if (parts[0] === '_host') {
      if (!same(req.headers['x-decide-secret'] ?? '', secret)) return reply(res, 403, { error: 'Not from here' });
      if (req.method === 'POST' && parts[1] === 'stop') { reply(res, 200, { ok: true }); setImmediate(onStop); return undefined; }
      return reply(res, 200, { decide: VERSION, build: BUILD, pid: process.pid });
    }
    let meta;
    try { meta = store.readMeta(parts[0]); } catch { return reply(res, 404, { error: 'Not found' }); }
    if (!same(parts[1] ?? '', meta.key)) return reply(res, 404, { error: 'Not found' });
    const rest = parts.slice(2).join('/');
    if (rest.startsWith('api/')) return api(req, res, meta, rest.slice(4), url.searchParams);
    if (req.method !== 'GET') return reply(res, 405, { error: 'Not allowed' });
    if (rest !== '') return file(res, meta, rest);
    const nonce = token(16);
    const html = renderRound(store.readRound(meta.id), { host: hostData(meta), nonce });
    return reply(res, 200, html, { 'Content-Type': 'text/html; charset=utf-8',
      'Content-Security-Policy': `default-src 'none'; script-src 'nonce-${nonce}'; style-src 'unsafe-inline'; img-src 'self' data:; font-src data:; connect-src 'self'; frame-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'` });
  }
  const server = http.createServer((req, res) => {
    server.lastUse = Date.now();
    handle(req, res).catch((error) => {
      if (res.headersSent) return res.destroy();
      const refused = error instanceof DecideError;
      if (!refused) log(error);
      return reply(res, !refused ? 500 : error.code === 1 ? 409 : error.code === 413 ? 413 : 400, { error: refused ? error.message : 'Something went wrong on this computer', reason: error.reason });
    });
  });
  server.lastUse = Date.now();
  return { server, secret, start: (port = 0) => new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(port, '127.0.0.1', () => { own = `127.0.0.1:${server.address().port}`; resolve(server.address().port); });
  }) };
}

// `decide host`: the long-running process. Leaves by itself when there is nothing left to answer.
export async function runHost({ idleMs = 15 * 60 * 1000, maxIdleMs = 7 * 24 * 3600 * 1000 } = {}) {
  const old = readJsonIf(hostFile());
  let stop;
  const stopped = new Promise((resolve) => { stop = resolve; });
  const host = createHost({ onStop: () => stop() });
  let port;
  try { port = await host.start(old?.port ?? 0); } catch (error) {
    if (!['EADDRINUSE', 'EACCES'].includes(error.code)) throw error;
    if (await ping(old)) return; // another one is already serving
    const other = createHost({ secret: host.secret, onStop: () => stop() });
    port = await other.start(0); host.server = other.server;
  }
  writeJson(hostFile(), { port, secret: host.secret, pid: process.pid, version: VERSION, build: BUILD, startedAt: new Date().toISOString() });
  const timer = setInterval(() => {
    const idle = Date.now() - host.server.lastUse;
    if (readJsonIf(hostFile())?.pid !== process.pid) return stop(); // replaced
    if (idle > maxIdleMs) return stop();
    if (idle > idleMs && !store.listDecisions().some((m) => { const o = store.outcome(m.id); return m.status === 'open' && !o.taken; })) stop();
    return undefined;
  }, Math.min(idleMs, 30000));
  await stopped;
  clearInterval(timer);
  host.server.closeAllConnections();
  await new Promise((resolve) => { host.server.close(resolve); });
}

const call = (host, method, name) => new Promise((resolve) => {
  if (!host?.port) return resolve(null);
  const req = http.request({ host: '127.0.0.1', port: host.port, method, path: `/_host/${name}`, headers: { 'x-decide-secret': host.secret ?? '', 'content-length': 0 }, timeout: 1500 }, (res) => {
    let text = '';
    res.on('data', (c) => { text += c; });
    res.on('end', () => { try { resolve(res.statusCode === 200 ? JSON.parse(text) : null); } catch { resolve(null); } });
  });
  req.on('timeout', () => req.destroy());
  req.on('error', () => resolve(null));
  return req.end();
});
export const ping = (host) => call(host, 'GET', 'about');
export async function stopHost() {
  const host = readJsonIf(hostFile());
  if (!await ping(host)) return false;
  await call(host, 'POST', 'stop');
  for (let i = 0; i < 50 && await ping(host); i++) await sleep(50);
  return true;
}

// Returns a host that answers, starting one when needed. A waiting session takes any version that answers (keep), so two
// installs never fight over the port; showing a page wants the version that shows it.
export async function ensureHost({ keep = false } = {}) {
  const good = async () => { const host = readJsonIf(hostFile()), about = await ping(host); return about && (keep || about.build === BUILD) ? host : null; };
  let host = await good();
  if (host) return host;
  fs.mkdirSync(store.home(), { recursive: true, mode: 0o700 });
  const starting = path.join(store.home(), 'host.starting');
  for (let i = 0; !createOnce(starting, { pid: process.pid }); i++) { // someone else is starting it: wait for theirs
    let age = 0;
    try { age = Date.now() - fs.statSync(starting).mtimeMs; } catch { continue; }
    if (age > 15000) { fs.rmSync(starting, { force: true }); continue; }
    requireAllowed(i < 300, `Another start of the page server hangs: ${starting}`, 'no-host');
    await sleep(100);
    host = await good();
    if (host) return host;
  }
  try {
    host = await good();
    if (host) return host;
    await stopHost(); // left over from another install
    return await startHost();
  } finally { fs.rmSync(starting, { force: true }); }
}
async function startHost() {
  let host;
  const errors = path.join(store.home(), 'host.log'), out = fs.openSync(errors, 'w', 0o600);
  const child = spawn(process.execPath, [CLI, 'host'], { detached: true, stdio: ['ignore', out, out], windowsHide: true, cwd: store.home(), env: { ...process.env, DECIDE_HOME: store.home() } });
  child.unref();
  fs.closeSync(out);
  for (let i = 0; i < 100; i++) {
    await sleep(100);
    host = readJsonIf(hostFile());
    if ((await ping(host))?.build === BUILD) return host;
  }
  requireAllowed(false, `The page server did not start. ${fs.readFileSync(errors, 'utf8').trim().slice(0, 400)}\nIf this shell is sandboxed, allow it to open a port on 127.0.0.1 and to write to ${store.home()}, or use "chat".`, 'no-host');
  return null;
}
export { hostFile };
