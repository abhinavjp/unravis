import http from 'node:http';
import { FactoryError } from '../../factory/lib/cli-util.mjs';
import { guardConnections } from '../../factory/dashboard/peer.mjs';
import { renderRound } from './render.mjs';
import { readRound, submitAnswers } from './store.mjs';

export const BODY_LIMIT = 1024 * 1024;
// setTimeout runs a longer delay at once (with a TimeoutOverflowWarning), which would stop the server the moment it started.
export const MAX_TIMEOUT_MS = 2 ** 31 - 1;
export const MAX_TIMEOUT_MIN = Math.floor(MAX_TIMEOUT_MS / 60000);

function send(res, status, body, type = 'application/json; charset=utf-8') {
  const text = typeof body === 'string' ? body : JSON.stringify(body);
  res.writeHead(status, { 'Content-Type': type, 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff' });
  res.end(text);
}

function tooLarge(req, res) {
  res.setHeader('Connection', 'close');
  res.once('finish', () => req.destroy());
  send(res, 413, { ok: false, error: 'Request body is larger than 1 MB' });
}

function readBody(req) {
  return new Promise((resolve, reject) => {
    const chunks = [];
    let size = 0;
    req.on('data', (chunk) => {
      size += chunk.length;
      if (size > BODY_LIMIT) reject(new FactoryError('Request body is larger than 1 MB', 413));
      else chunks.push(chunk);
    });
    req.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')));
    req.on('error', reject);
  });
}

// Starts the server and resolves { port, url, done, close }. `done` resolves with 'submitted', 'timeout' or 'closed'.
export function startServer({ root, item, roundId, port = 0, keep = false, timeoutMin = 120, peer = {} }) {
  const html = renderRound(readRound(root, item, roundId));
  let own = '';
  let finish;
  const done = new Promise((resolve) => { finish = resolve; });
  let timer = null;

  function close(reason) {
    clearTimeout(timer);
    server.close(() => finish(reason));
    server.closeAllConnections();
  }

  function sameOrigin(req) {
    const { host, origin } = req.headers;
    return (host === undefined || host === own) && (origin === undefined || origin === `http://${own}`);
  }

  async function postAnswers(req, res) {
    const type = String(req.headers['content-type'] ?? '').split(';')[0].trim().toLowerCase();
    if (type !== 'application/json') return send(res, 415, { ok: false, error: 'Content-Type must be application/json' });
    if (Number(req.headers['content-length'] ?? 0) > BODY_LIMIT) return tooLarge(req, res);
    let answers;
    try {
      answers = JSON.parse(await readBody(req));
    } catch (error) {
      if (error.code === 413) return tooLarge(req, res);
      return send(res, 400, { ok: false, error: 'Body is not valid JSON' });
    }
    // The page is for one round: answers for another round of the item are not this server's to store.
    // Other shapes (an array, no roundId) are left to submitAnswers, which answers 400 "Invalid round id".
    if (answers !== null && typeof answers === 'object' && typeof answers.roundId === 'string' && answers.roundId !== roundId) {
      return send(res, 409, { ok: false, error: `This page is for round ${roundId}, not ${answers.roundId}` });
    }
    try {
      const { path } = submitAnswers(root, item, answers);
      send(res, 200, { ok: true, path });
      if (!keep) setImmediate(() => close('submitted'));
    } catch (error) {
      if (!(error instanceof FactoryError)) throw error;
      send(res, error.code === 1 ? 409 : 400, { ok: false, error: error.message });
    }
  }

  const server = http.createServer(async (req, res) => {
    if (!sameOrigin(req)) return send(res, 403, { ok: false, error: 'Foreign origin or host' });
    // An answer is recorded as the owner's, and every account on this PC can reach 127.0.0.1.
    if (!await allowed(req)) return send(res, 403, { ok: false, error: 'This page answers only the Windows account it runs as' });
    let pathname;
    try {
      pathname = new URL(req.url, 'http://127.0.0.1').pathname;
    } catch {
      return send(res, 400, { ok: false, error: 'Bad request path' }); // a throw here would end the whole server
    }
    const route = `${req.method} ${pathname}`;
    if (route === 'GET /') return send(res, 200, html, 'text/html; charset=utf-8');
    if (route === 'GET /api/ping') return send(res, 200, { ok: true });
    if (route === 'POST /api/answers') {
      return postAnswers(req, res).catch((error) => send(res, 500, { ok: false, error: error.message }));
    }
    send(res, 404, { ok: false, error: 'Not found' });
  });

  const allowed = guardConnections(server, peer);

  return new Promise((resolve, reject) => {
    server.once('error', reject);
    server.listen(port, '127.0.0.1', () => {
      own = `127.0.0.1:${server.address().port}`;
      timer = setTimeout(() => close('timeout'), Math.min(timeoutMin * 60 * 1000, MAX_TIMEOUT_MS));
      resolve({ port: server.address().port, url: `http://${own}/`, done, close: () => close('closed') });
    });
  });
}
