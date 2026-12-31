// Unravis Factory: a small local server for the home page (/) and the full status page (/status). No AI. Reads are GET; the only writes
// are the actions in actions.mjs (BL-1235: Home Stretch start, open, recover, diagnose), each audited, single-flight and locked.
//   node tools/factory/dashboard/server.mjs [--port 8791] [--supervise]
// --supervise (the logon task): a parent that keeps one child serving, restarts it after a crash, and restarts it when the checkout it
// runs from moves to another commit, so the page is always the merged build.
// Bound to 127.0.0.1 only. A request must carry Host 127.0.0.1:<port> (refuses DNS rebinding) and, when the browser sends an Origin or
// Sec-Fetch-Site header, it must be this same origin (refuses another web page reading it). GET and HEAD, plus POST /api/action/<id>,
// which also needs: Origin exactly this page, Sec-Fetch-Site same-origin when sent, Content-Type application/json, and the header
// X-Factory-Token with this process's random token (GET /api/session; another site cannot read it). Anything else is 405.
// Every route that is not in OPEN also needs the connection to come from this same Windows account (peer.mjs): other accounts share 127.0.0.1.
// The page is refreshed by the browser every 5 s; the collector reads each source at most as often as its own cache allows (gh: 60 s).
import { spawn } from 'node:child_process';
import { createHash, randomBytes, timingSafeEqual } from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createCollector, realContext } from './collect.mjs';
import { createActions } from './actions.mjs';
import { createTracer } from './trace.mjs';
import { createPeerCheck } from './peer.mjs';

const pageFile = fileURLToPath(new URL('./index.html', import.meta.url));      // the full status page, at /status
const homeFile = fileURLToPath(new URL('./home.html', import.meta.url));       // the home page, at /
const homeScript = fileURLToPath(new URL('./home.js', import.meta.url));
// The home page's IBM Plex fonts are Home Stretch's own copies (cmd/unravis-releases/ui), served by name from a fixed list.
const fontDir = fileURLToPath(new URL('../../../cmd/unravis-releases/ui/', import.meta.url));
const FONTS = new Set(['font-plex-sans-400.woff2', 'font-plex-sans-500.woff2', 'font-plex-sans-600.woff2', 'font-plex-mono-400.woff2']);
// The home page builds its HTML from escaped data; this policy also refuses any inline script or handler, so only home.js runs.
const HOME_CSP = "default-src 'none'; style-src 'unsafe-inline'; script-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'";
// The page files and two health answers hold no data, so any local account may read them. Everything else is the owner's.
const OPEN = /^\/(?:home|home\.js|status|index\.html|healthz|api\/version|fonts\/[a-z0-9-]+\.woff2)?$/u;
export const DEFAULT_PORT = 8791;
export const EXIT_CHANGED = 75; // the code on disk is another build: the supervisor starts it
export const EXIT_PORT_IN_USE = 3;
const repoRoot = fileURLToPath(new URL('../../../', import.meta.url));

// The commit of the checkout this file is in, read from the git files (no process started). '' when it cannot be told.
export function headCommit(root = repoRoot) {
  try {
    let gitDir = path.join(root, '.git');
    if (fs.statSync(gitDir).isFile()) gitDir = path.resolve(root, /^gitdir:\s*(.+)$/mu.exec(fs.readFileSync(gitDir, 'utf8'))[1].trim());
    const head = fs.readFileSync(path.join(gitDir, 'HEAD'), 'utf8').trim();
    const ref = /^ref:\s*(.+)$/u.exec(head)?.[1];
    if (!ref) return head;
    let common = gitDir;
    try { common = path.resolve(gitDir, fs.readFileSync(path.join(gitDir, 'commondir'), 'utf8').trim()); } catch { /* not a linked worktree */ }
    try { return fs.readFileSync(path.join(common, ref), 'utf8').trim(); } catch { /* packed */ }
    return fs.readFileSync(path.join(common, 'packed-refs'), 'utf8').split(/\r?\n/u).find((line) => line.endsWith(` ${ref}`))?.split(' ')[0] ?? '';
  } catch { return ''; }
}

// What is loaded: the commit, plus the bytes of the server modules (a local edit counts too). The pages are read on every request.
export function buildStamp(root = repoRoot) {
  const hash = createHash('sha256').update(headCommit(root));
  for (const name of ['server.mjs', 'peer.mjs', 'collect.mjs']) {
    try { hash.update(fs.readFileSync(path.join(root, 'tools', 'factory', 'dashboard', name))); } catch { hash.update('missing'); }
  }
  return hash.digest('hex');
}

export function supervise(args, { start = (argv) => spawn(process.execPath, argv, { stdio: 'inherit', windowsHide: true }),
  wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms)), now = Date.now } = {}) {
  const crashes = [];
  return new Promise((done) => {
    const run = () => {
      const child = start([fileURLToPath(import.meta.url), ...args, '--child']);
      let over = false;
      const ended = async (code) => {
        if (over) return;
        over = true;
        if (code === 0 || code === EXIT_PORT_IN_USE || code === 2) return done(code);
        if (code !== EXIT_CHANGED) {
          crashes.push(now());
          while (crashes.length && now() - crashes[0] > 10 * 60_000) crashes.shift();
          if (crashes.length > 5) return done(1); // the watchdog reports it
          await wait(5000);
        }
        run();
      };
      child.once('exit', ended);
      child.once('error', () => ended(1));
    };
    run();
  });
}

export function createDashboard({ ctx = realContext(), collector = createCollector(ctx), stamp = buildStamp, actions = null, sameAccount = createPeerCheck() } = {}) {
  const loaded = { commit: headCommit(), stamp: stamp(), startedAt: new Date().toISOString() };
  let cache = null; let inFlight = null;
  let actions0 = actions; const act = (...args) => (actions0 ??= createActions(ctx))(...args);   // made on first use
  const token = randomBytes(24).toString('hex');
  const tokenOk = (value) => { if (typeof value !== 'string') return false; const a = Buffer.from(value); const b = Buffer.from(token); return a.length === b.length && timingSafeEqual(a, b); };   // byte lengths: a non-ASCII header must not throw
  const readBody = (req) => new Promise((resolve, reject) => { let size = 0; const parts = []; req.on('data', (c) => { size += c.length; if (size > 4096) { reject(new Error('too large')); req.destroy(); } else parts.push(c); }); req.on('end', () => resolve(Buffer.concat(parts).toString('utf8'))); req.on('error', reject); });
  const tracer = createTracer(ctx);
  const owners = new WeakMap();   // connection -> promise of true only for this account, asked once when it opens
  const snapshot = () => {
    const now = Date.now();
    if (cache && now - cache.at < 4000) return Promise.resolve(cache.value);
    if (!inFlight) inFlight = collector().then((value) => { cache = { at: Date.now(), value }; return value; }).finally(() => { inFlight = null; });
    return inFlight;
  };
  const send = (res, status, body, type = 'text/plain; charset=utf-8', csp = "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'") => {
    res.writeHead(status, { 'Content-Type': type, 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff', 'X-Frame-Options': 'DENY',
      'Content-Security-Policy': csp });
    res.end(body);
  };
  const server = http.createServer(async (req, res) => {
    try {
      const address = server.address();
      if (!address || req.headers.host !== `127.0.0.1:${address.port}`) return send(res, 403, 'Forbidden');
      if (!OPEN.test((req.url ?? '/').split('?')[0]) && await owners.get(req.socket) !== true) return send(res, 403, 'Forbidden: this page answers only the Windows account it runs as');
      const origin = req.headers.origin;
      const actionRoute = /^\/api\/action\/([a-z]+\.[a-z]+)$/u.exec((req.url ?? '').split('?')[0]);
      if (req.method === 'POST' && actionRoute) {
        const json = (status, body) => send(res, status, JSON.stringify(body), 'application/json; charset=utf-8');
        if (origin !== `http://127.0.0.1:${address.port}`) return json(403, { outcome: 'refused', detail: 'wrong or missing Origin' });
        if (req.headers['sec-fetch-site'] && req.headers['sec-fetch-site'] !== 'same-origin') return json(403, { outcome: 'refused', detail: 'not a same-origin request' });
        if (!/^application\/json\b/u.test(String(req.headers['content-type'] ?? ''))) return json(415, { outcome: 'refused', detail: 'Content-Type must be application/json' });
        if (!tokenOk(req.headers['x-factory-token'])) return json(403, { outcome: 'refused', detail: 'missing or wrong page token: reload the page' });
        let input = {};
        try { const text = await readBody(req); input = text ? JSON.parse(text) : {}; } catch { return json(400, { outcome: 'refused', detail: 'body is not small JSON' }); }
        const key = typeof input.key === 'string' ? input.key.replace(/[^A-Za-z0-9-]/gu, '').slice(0, 40) : null;
        const result = await act(actionRoute[1], { confirm: input.confirm === true, key, origin });
        cache = null;   // the next snapshot shows what the action changed
        return json(result.status, result.body);
      }
      if (req.method !== 'GET' && req.method !== 'HEAD') return send(res, 405, 'Method not allowed');
      if (origin && origin !== `http://127.0.0.1:${address.port}`) return send(res, 403, 'Forbidden');
      const site = req.headers['sec-fetch-site'];
      if (site && !['same-origin', 'none'].includes(site)) return send(res, 403, 'Forbidden');
      const route = (req.url ?? '/').split('?')[0];
      const head = req.method === 'HEAD';
      if (route === '/' || route === '/home') return send(res, 200, head ? '' : fs.readFileSync(homeFile), 'text/html; charset=utf-8', HOME_CSP);
      if (route === '/home.js') return send(res, 200, head ? '' : fs.readFileSync(homeScript), 'text/javascript; charset=utf-8', HOME_CSP);
      if (route === '/status' || route === '/index.html') return send(res, 200, head ? '' : fs.readFileSync(pageFile), 'text/html; charset=utf-8');
      const font = /^\/fonts\/([a-z0-9-]+\.woff2)$/u.exec(route);
      if (font && FONTS.has(font[1])) {
        res.writeHead(200, { 'Content-Type': 'font/woff2', 'Cache-Control': 'max-age=86400', 'X-Content-Type-Options': 'nosniff' });
        return res.end(head ? '' : fs.readFileSync(path.join(fontDir, font[1])));
      }
      if (route === '/api/snapshot') {
        try { return send(res, 200, JSON.stringify(await snapshot()), 'application/json; charset=utf-8'); }
        catch (error) { return send(res, 503, JSON.stringify({ error: 'collector failed' }), 'application/json; charset=utf-8'); }
      }
      // One backlog item traced across its records, read on demand so the snapshot stays small.
      const traced = /^\/api\/item(?:\/(BL-[A-Za-z0-9.-]{1,30}))?$/u.exec(route);
      if (traced) {
        try {
          const value = traced[1] ? await tracer.item(traced[1]) : await tracer.list();
          return send(res, value ? 200 : 404, JSON.stringify(value ?? { error: 'no such backlog item' }), 'application/json; charset=utf-8');
        } catch { return send(res, 503, JSON.stringify({ error: 'the backlog records cannot be read' }), 'application/json; charset=utf-8'); }
      }
      // An open decision round's own page (the standalone wizard the decision pipeline built), read-only from the rounds folder.
      // The id must be an open round's file name as listed by the folder; the page keeps its answers in this origin's storage.
      const round = /^\/round\/([A-Za-z0-9][A-Za-z0-9._-]{0,80})$/u.exec(route);
      if (round) {
        const id = round[1];
        let names = [];
        try { names = fs.readdirSync(ctx.roundsDir); } catch { /* none */ }
        if (id.includes('..') || !names.includes(`${id}.html`) || !names.includes(`${id}.json`)) return send(res, 404, 'No decision page for that round. It may not have been built yet; the round is in the rounds folder.');
        res.writeHead(200, { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff', 'X-Frame-Options': 'DENY',
          'Content-Security-Policy': "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; base-uri 'none'; form-action 'none'" });
        return res.end(req.method === 'HEAD' ? '' : fs.readFileSync(path.join(ctx.roundsDir, `${id}.html`)));
      }
      if (route === '/healthz') return send(res, 200, 'ok');
      if (route === '/api/session') return send(res, 200, JSON.stringify({ token }), 'application/json; charset=utf-8');
      if (route === '/api/version') return send(res, 200, JSON.stringify({ commit: loaded.commit, startedAt: loaded.startedAt, current: stamp() === loaded.stamp }), 'application/json; charset=utf-8');
      return send(res, 404, 'Not found');
    } catch { if (!res.headersSent) send(res, 500, 'Error'); else res.destroy(); }
  });
  server.on('connection', (socket) => {
    owners.set(socket, Promise.resolve(sameAccount({ remoteAddress: socket.remoteAddress, remotePort: socket.remotePort, localPort: socket.localPort })).catch(() => false));
  });
  server.keepAliveTimeout = 65_000;   // longer than the page's 5 s refresh, so the check is made once and not on every read
  return {
    listen: (port = 0) => new Promise((resolve, reject) => { server.once('error', reject); server.listen(port, '127.0.0.1', () => { server.removeListener('error', reject); resolve(server.address()); }); }),
    close: () => new Promise((resolve) => { server.closeAllConnections?.(); server.close(() => resolve()); }),
    snapshot,
    changed: () => stamp() !== loaded.stamp,
  };
}

// A small record of where the page is, so the start script and a person can find it. Holds no secret.
function writeInfo(address) {
  try {
    const local = process.env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
    const dir = path.join(local, 'Unravis', 'factory', 'dashboard');
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'server.json'), JSON.stringify({ pid: process.pid, port: address.port, url: `http://127.0.0.1:${address.port}/`, startedAt: new Date().toISOString() }));
  } catch { /* a courtesy */ }
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const i = process.argv.indexOf('--port');
  const port = i > 0 ? Number(process.argv[i + 1]) : Number(process.env.UNRAVIS_DASHBOARD_PORT ?? DEFAULT_PORT);
  if (!Number.isInteger(port) || port < 0 || port > 65535) { console.error('Invalid --port'); process.exit(2); }
  if (process.argv.includes('--supervise')) process.exit(await supervise(['--port', String(port)]));
  const dash = createDashboard();
  dash.listen(port).then((address) => {
    writeInfo(address);
    console.log(`Unravis Factory status page: http://127.0.0.1:${address.port}/`);
    if (!process.argv.includes('--child')) return;
    const parent = process.ppid;
    setInterval(() => {
      try { process.kill(parent, 0); } catch { process.exit(0); } // the task was stopped: do not keep the port
      if (dash.changed()) dash.close().then(() => process.exit(EXIT_CHANGED));
    }, 30_000);
  }).catch((error) => {
    console.error(error.code === 'EADDRINUSE' ? `Port ${port} is already in use (is the page already running?)` : error.message);
    process.exit(error.code === 'EADDRINUSE' ? EXIT_PORT_IN_USE : 1);
  });
}
