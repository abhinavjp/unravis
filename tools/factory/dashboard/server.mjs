// Unravis Factory status page: a small read-only local server. No AI, no actions, no writes.
//   node tools/factory/dashboard/server.mjs [--port 8791]
// Bound to 127.0.0.1 only. A request must carry Host 127.0.0.1:<port> (refuses DNS rebinding) and, when the browser sends an Origin or
// Sec-Fetch-Site header, it must be this same origin (refuses another web page reading it). Only GET and HEAD; anything else is 405.
// The page is refreshed by the browser every 5 s; the collector reads each source at most as often as its own cache allows (gh: 60 s).
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createCollector, realContext } from './collect.mjs';

const pageFile = fileURLToPath(new URL('./index.html', import.meta.url));
export const DEFAULT_PORT = 8791;

export function createDashboard({ ctx = realContext(), collector = createCollector(ctx) } = {}) {
  let cache = null; let inFlight = null;
  const snapshot = () => {
    const now = Date.now();
    if (cache && now - cache.at < 4000) return Promise.resolve(cache.value);
    if (!inFlight) inFlight = collector().then((value) => { cache = { at: Date.now(), value }; return value; }).finally(() => { inFlight = null; });
    return inFlight;
  };
  const send = (res, status, body, type = 'text/plain; charset=utf-8') => {
    res.writeHead(status, { 'Content-Type': type, 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff', 'X-Frame-Options': 'DENY',
      'Content-Security-Policy': "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'" });
    res.end(body);
  };
  const server = http.createServer(async (req, res) => {
    try {
      const address = server.address();
      if (!address || req.headers.host !== `127.0.0.1:${address.port}`) return send(res, 403, 'Forbidden');
      if (req.method !== 'GET' && req.method !== 'HEAD') return send(res, 405, 'Method not allowed');
      const origin = req.headers.origin;
      if (origin && origin !== `http://127.0.0.1:${address.port}`) return send(res, 403, 'Forbidden');
      const site = req.headers['sec-fetch-site'];
      if (site && !['same-origin', 'none'].includes(site)) return send(res, 403, 'Forbidden');
      const route = (req.url ?? '/').split('?')[0];
      if (route === '/' || route === '/index.html') return send(res, 200, req.method === 'HEAD' ? '' : fs.readFileSync(pageFile), 'text/html; charset=utf-8');
      if (route === '/api/snapshot') {
        try { return send(res, 200, JSON.stringify(await snapshot()), 'application/json; charset=utf-8'); }
        catch (error) { return send(res, 503, JSON.stringify({ error: 'collector failed' }), 'application/json; charset=utf-8'); }
      }
      if (route === '/healthz') return send(res, 200, 'ok');
      return send(res, 404, 'Not found');
    } catch { if (!res.headersSent) send(res, 500, 'Error'); else res.destroy(); }
  });
  return {
    listen: (port = 0) => new Promise((resolve, reject) => { server.once('error', reject); server.listen(port, '127.0.0.1', () => { server.removeListener('error', reject); resolve(server.address()); }); }),
    close: () => new Promise((resolve) => { server.closeAllConnections?.(); server.close(() => resolve()); }),
    snapshot,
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
  const dash = createDashboard();
  dash.listen(port).then((address) => { writeInfo(address); console.log(`Unravis Factory status page: http://127.0.0.1:${address.port}/`); })
    .catch((error) => { console.error(error.code === 'EADDRINUSE' ? `Port ${port} is already in use (is the page already running?)` : error.message); process.exit(1); });
}
