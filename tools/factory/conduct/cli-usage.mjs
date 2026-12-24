// Usage reading for replenishment (BL-1236) from the claude CLI itself: `claude -p ... --output-format stream-json --verbose` emits a
// rate_limit_event whose rate_limit_info.unifiedWindows.{five_hour,seven_day}.utilization is a fraction 0..1 of the plan's own windows.
// That is the verified source for the account the worker runs as (the hub's /api/usage is only a proxy).
//
// The owner's process reads NO file under a worker-controlled folder for this. It listens on a loopback socket it owns (random port and
// nonce, one connection, bounded bytes), queues one `usage` request through the existing isolation submit path, and the worker's launcher
// runs the fixed one-word claude call with stdout on a pipe and sends only the rate_limit_event lines to that socket. Here they are
// parsed in memory (numbers only) and cached in a file the OWNER writes under the factory state folder. A forged reading can only
// let starts proceed inside the existing start budget; no token is read or printed, no AI monitors anything.
//
//   node tools/factory/conduct/cli-usage.mjs [--no-probe]     prints weekly and 5-hour percent and their age, nothing else
import crypto from 'node:crypto';
import fs from 'node:fs';
import net from 'node:net';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { isolationStatus, readIsolation, stateDirOf, submit as submitIsolated } from '../isolation/isolation.mjs';

export const PROBE_MIN_GAP_MS = 5 * 60_000;
export const MAX_WIRE = 64 * 1024;
const SOURCE = 'claude cli rate_limit_event';
const WINDOWS = Object.freeze({ five_hour: 'pct5h', seven_day: 'pct7d' });

const fraction = (v) => (typeof v === 'number' && Number.isFinite(v) && v >= 0 && v <= 1 ? Math.round(v * 10_000) / 100 : null);
const iso = (v) => { const t = typeof v === 'string' ? Date.parse(v) : NaN; return Number.isFinite(t) ? new Date(t).toISOString() : null; };

/**
 * Pure. Lines of claude stream-json (strings; corrupt ones are ignored). Per window the newest rate_limit_event wins. A window counts only
 * when its utilization is a number between 0 and 1 (a fraction, multiplied by 100); anything else is unverified (null).
 * Returns { pct5h, pct7d, observedAt, resetsAt: { pct5h, pct7d } } or null when no event. observedAt: always the caller's own clock (`observedAt` option,
 * an ISO string; the worker's timestamps are never trusted), else null (which the usage gate refuses).
 */
export function parseCliRateLimit(lines, { observedAt = null } = {}) {
  const found = { pct5h: null, pct7d: null };
  const resets = { pct5h: null, pct7d: null };
  let seen = false;
  let extraUsage = false;
  for (const line of lines ?? []) {
    let event;
    try { event = JSON.parse(String(line)); } catch { continue; }
    if (event?.type !== 'rate_limit_event' || !event.rate_limit_info || typeof event.rate_limit_info !== 'object') continue;
    const info = event.rate_limit_info;
    const entries = info.unifiedWindows && typeof info.unifiedWindows === 'object'
      ? Object.entries(info.unifiedWindows).map(([name, w]) => [name, w])
      : (info.rateLimitType ? [[info.rateLimitType, info]] : []);
    seen = true;
    // Paid extra usage is in use, or would be: any answer other than "rejected" means the account could spend money.
    if (info.isUsingOverage === true || (info.overageStatus !== undefined && info.overageStatus !== 'rejected')) extraUsage = true;
    for (const [name, w] of entries) {
      const key = Object.hasOwn(WINDOWS, name) ? WINDOWS[name] : undefined;
      if (!key || !w || typeof w !== 'object') continue;
      const pct = fraction(w.utilization);
      found[key] = pct; // newest wins, including becoming unverified again
      resets[key] = pct !== null && Number.isFinite(w.resetsAt) ? w.resetsAt : null;
    }
  }
  return seen ? { ...found, observedAt: iso(observedAt), resetsAt: resets, extraUsage } : null;
}

/** The usage-observer envelope replenish's gate reads (observe/usage.mjs shape), or null when the reading is unusable or paid extra usage is possible. */
export function envelopeOf(reading) {
  if (!reading || reading.extraUsage || reading.pct5h === null || reading.pct7d === null || !reading.observedAt) return null;
  return { value: { pct5h: reading.pct5h, pct7d: reading.pct7d, label: 'proxy', resetsAt: reading.resetsAt }, observedAt: reading.observedAt, source: SOURCE };
}

/** Owner-written cache of the last good reading: <stateDir>/replenish/usage-reading.json (never inside the worker's folders). */
const cacheFile = (stateDir) => path.join(stateDir, 'replenish', 'usage-reading.json');
const stateFile = (stateDir) => path.join(stateDir, 'replenish', 'usage-probe.json');
const ownJson = (file) => { try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return null; } };
const writeOwn = (file, value) => { fs.mkdirSync(path.dirname(file), { recursive: true }); fs.writeFileSync(file, `${JSON.stringify(value)}\n`); };

export function readCache(stateDir, now, maxAgeMs = 10 * 60_000) {
  const c = ownJson(cacheFile(stateDir));
  const e = envelopeOf(c && typeof c === 'object' ? { pct5h: c.pct5h, pct7d: c.pct7d, observedAt: iso(c.observedAt), resetsAt: c.resetsAt } : null);
  const at = e ? Date.parse(e.observedAt) : NaN;
  return e && at <= now && now - at <= maxAgeMs ? e : null;
}

/**
 * A one-shot loopback listener. Accepts a single connection from 127.0.0.1 whose first line is the nonce, reads at most MAX_WIRE bytes
 * (more: refused), and resolves with the lines that follow, or null on a wrong nonce, oversize, error or timeout. Nothing else is kept.
 */
export function listenForUsage({ nonce = crypto.randomBytes(16).toString('hex'), timeoutMs = 60_000 } = {}) {
  const server = net.createServer();
  let finish;
  const result = new Promise((resolve) => { finish = resolve; });
  const stop = (value) => { clearTimeout(timer); server.close(); finish(value); };
  const timer = setTimeout(() => stop(null), timeoutMs);
  server.on('error', () => stop(null));
  server.on('connection', (socket) => {
    const peer = socket.remoteAddress;
    if (peer !== '127.0.0.1' && peer !== '::ffff:127.0.0.1' && peer !== '::1') { socket.destroy(); return; }
    let size = 0;
    const chunks = [];
    socket.setTimeout(10_000, () => { socket.destroy(); });
    socket.on('data', (chunk) => {
      size += chunk.length;
      if (size > MAX_WIRE) { socket.destroy(); stop(null); return; }
      chunks.push(chunk);
    });
    socket.on('error', () => {});
    socket.on('end', () => {
      const lines = Buffer.concat(chunks).toString('utf8').split(/\r?\n/u);
      stop(lines[0] === nonce ? lines.slice(1) : null);
    });
  });
  return new Promise((resolve) => server.listen(0, '127.0.0.1', () => resolve({ port: server.address().port, nonce, result })));
}

export const usageRequest = (port, nonce, at) => ({ jobId: `usage.${at}`, kind: 'usage', port, nonce });

/**
 * The cached reading when it is under 10 minutes old; otherwise (probe true) at most one worker probe per PROBE_MIN_GAP_MS: listen,
 * queue the request, wait up to waitMs for the lines, parse in memory, cache. Fails closed: any error, timeout or unusable reading is null.
 */
export async function readCliUsage({ stateDir, iso: isoCfg = readIsolation(stateDir), now = Date.now(), probe = true, waitMs = 40_000,
  submit = submitIsolated, listen = listenForUsage } = {}) {
  const cached = readCache(stateDir, now);
  if (cached || !probe || !isoCfg) return cached;
  try {
    const last = ownJson(stateFile(stateDir));
    if (last && Number.isFinite(Date.parse(last.at)) && now - Date.parse(last.at) < PROBE_MIN_GAP_MS) return null; // rate limited
    writeOwn(stateFile(stateDir), { at: new Date(now).toISOString() });
    const { port, nonce, result } = await listen({ timeoutMs: waitMs });
    submit(isoCfg, usageRequest(port, nonce, now));
    const lines = await result;
    const reading = lines ? parseCliRateLimit(lines.slice(0, 200), { observedAt: new Date(now).toISOString() }) : null;
    const envelope = envelopeOf(reading);
    if (!envelope) return null;
    writeOwn(cacheFile(stateDir), { pct5h: reading.pct5h, pct7d: reading.pct7d, observedAt: reading.observedAt, resetsAt: reading.resetsAt });
    return envelope;
  } catch { /* fail closed */ }
  return null;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const stateDir = stateDirOf();
  const now = Date.now();
  const status = isolationStatus({ stateDir, repo: process.cwd() });
  if (status.problem) { console.log(`worker isolation: ${status.problem}`); process.exit(1); }
  const e = await readCliUsage({ stateDir, now, probe: !process.argv.includes('--no-probe') });
  if (!e) { console.log('no usage reading (fail closed)'); process.exit(1); }
  console.log(`weekly ${e.value.pct7d}%  5-hour ${e.value.pct5h}%  observed ${e.observedAt} (${Math.round((now - Date.parse(e.observedAt)) / 1000)}s ago)  source ${e.source}`);
}
