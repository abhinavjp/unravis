import http from 'node:http';
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { findRoot, parseArgs, requireValid } from '../lib/cli-util.mjs';
import { registerActions } from './actions.mjs';
import { guardConnections } from '../dashboard/peer.mjs';
import { reportDir } from '../conduct/hourly-report.mjs';

const uiDir = fileURLToPath(new URL('./ui/', import.meta.url));
const types = {
  '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8', '.svg': 'image/svg+xml',
  '.png': 'image/png', '.ico': 'image/x-icon', '.woff2': 'font/woff2',
};

// The collector is a separate task. Do not substitute sample data if it is absent.
async function collect(options) {
  const module = await import('./collect.mjs');
  if (typeof module.collectSnapshot !== 'function') throw new Error('Snapshot collector unavailable');
  return module.collectSnapshot(options);
}

function pathname(target) {
  if (typeof target !== 'string' || !target.startsWith('/') || target.startsWith('//')) return null;
  let decoded;
  try { decoded = decodeURIComponent(target.split('?')[0]); } catch { return null; }
  if (/[\x00-\x1f\x7f\\:%]/u.test(decoded) || decoded.startsWith('//') ||
      decoded.split('/').some((part) => part === '.' || part === '..')) return null;
  return decoded;
}

function inside(root, file) {
  const relative = path.relative(root, file);
  return relative !== '' && relative !== '..' && !relative.startsWith(`..${path.sep}`) && !path.isAbsolute(relative);
}

function reply(res, status, body, type = 'text/plain; charset=utf-8', headers = {}) {
  res.writeHead(status, { 'Content-Type': type, 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff', ...headers });
  res.end(body);
}

export function createBoardServer({ root, getSnapshot = collect, staticDir = uiDir, now = Date.now, actionOptions = {}, peer = {} } = {}) {
  const routes = new Map();
  let cache, inFlight;
  function snapshot() {
    const at = now();
    if (cache && at >= cache.at && at - cache.at < 20000) return Promise.resolve(cache.value);
    if (!inFlight) {
      inFlight = Promise.resolve().then(() => getSnapshot({ root })).then((value) => {
        if (!value || typeof value !== 'object' || Array.isArray(value)) throw new Error('Invalid snapshot');
        const completedAt = now();
        const capturedAt = Date.parse(value.capturedAt);
        cache = { value, at: Number.isFinite(capturedAt) && capturedAt <= completedAt ? capturedAt : completedAt };
        return value;
      }).finally(() => { inFlight = undefined; });
    }
    return inFlight;
  }
  const register = (method, route, handler) => {
    if (typeof method !== 'string' || !/^[A-Z]+$/u.test(method) ||
        typeof route !== 'string' || pathname(route) !== route || typeof handler !== 'function') {
      throw new Error('Invalid route');
    }
    const key = `${method} ${route}`;
    if (routes.has(key)) throw new Error('Route already registered');
    routes.set(key, handler);
  };
  register('GET', '/api/snapshot', async (_req, res) => {
    try {
      const value = await snapshot();
      reply(res, 200, JSON.stringify(value), 'application/json; charset=utf-8',
        { 'X-Board-Revision': actions.revision(value) });
    } catch {
      reply(res, 503, 'Snapshot unavailable');
    }
  });

  const actions = registerActions({ ...actionOptions, root, register, snapshot, now,
    refresh: async () => {
      // Do not let an older in-flight collection overwrite a fresh one.
      if (inFlight) await inFlight;
      cache = undefined;
      return snapshot();
    } });

  // The latest hourly report written by conduct/hourly-report.mjs.
  routes.set('GET /report', async (req, res) => {
    try { reply(res, 200, await fs.readFile(path.join(reportDir(), 'latest.md'))); }
    catch { reply(res, 404, 'No report written yet'); }
  });

  const server = http.createServer(async (req, res) => {
    try {
      // Refuse DNS-rebinding hosts even though the listener is loopback-only.
      const address = server.address();
      if (!address || req.headers.host !== `127.0.0.1:${address.port}`) return reply(res, 403, 'Forbidden');
      // The page carries the token its buttons need, and every account on this PC can reach 127.0.0.1.
      if (!await allowed(req)) return reply(res, 403, 'Forbidden: this page answers only the Windows account it runs as');
      const route = pathname(req.url);
      if (route === null) return reply(res, req.method === 'GET' ? 400 : 405, 'Invalid path');
      const handler = routes.get(`${req.method} ${route}`);
      if (handler) {
        try { return await handler(req, res); } catch {
          if (!res.headersSent) return reply(res, 500, 'Route unavailable');
          return res.destroy();
        }
      }
      if (req.method !== 'GET') return reply(res, 405, 'Method not allowed');
      if (route === '/api' || route.startsWith('/api/')) return reply(res, 404, 'Not found');
      const name = route === '/' ? '/index.html' : route;
      const rootPath = await fs.realpath(staticDir);
      const file = path.resolve(rootPath, `.${name}`);
      if (!inside(rootPath, file)) return reply(res, 403, 'Forbidden');
      const realFile = await fs.realpath(file);
      if (!inside(rootPath, realFile)) return reply(res, 403, 'Forbidden');
      const stat = await fs.stat(realFile);
      if (!stat.isFile()) return reply(res, 404, 'Not found');
      const contents = await fs.readFile(realFile);
      const headers = staticDir === uiDir && name === '/index.html'
        ? { 'X-Board-Token': actions.token, 'X-Frame-Options': 'DENY' } : {};
      return reply(res, 200, contents, types[path.extname(realFile).toLowerCase()] ?? 'application/octet-stream', headers);
    } catch {
      if (!res.headersSent) reply(res, 404, 'Not found');
      else res.destroy();
    }
  });
  const allowed = guardConnections(server, peer);
  // Expose only a fixed loopback listener, not the underlying server's listen().
  return {
    register,
    listen: (port = 0) => new Promise((resolve, reject) => {
      server.once('error', reject);
      server.listen(port, '127.0.0.1', () => {
        server.removeListener('error', reject);
        resolve(server.address());
      });
    }),
    close: () => new Promise((resolve, reject) => {
      actions.close();
      server.close((error) => error ? reject(error) : resolve());
    }),
  };
}

export async function main(args, options = {}) {
  const { positionals: [command], values } = parseArgs(args, { port: 'value' }, [1]);
  requireValid(command === 'serve', 'Usage: factory board serve [--port N] [--root DIR]');
  const port = values.port === undefined ? 0 : Number(values.port);
  requireValid(Number.isInteger(port) && port >= 0 && port <= 65535 && values.port !== '', 'Invalid port');
  const root = findRoot(values.root);
  const board = createBoardServer({ ...options, root });
  const address = await board.listen(port);
  console.log(`Factory board: http://127.0.0.1:${address.port}/`);
  return board;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  main(process.argv.slice(2)).catch((error) => { console.error(error.message); process.exitCode = 2; });
}
