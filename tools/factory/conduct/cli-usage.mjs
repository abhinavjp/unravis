// Usage reading for replenishment (BL-1236) from the claude CLI itself: `claude -p ... --output-format stream-json --verbose` emits a
// rate_limit_event whose rate_limit_info.unifiedWindows.{five_hour,seven_day}.utilization is a fraction 0..1 of the plan's own windows.
// That is the verified source for the account the worker runs as (the hub's /api/usage is only a proxy). No service, no AI monitoring:
// the reader first looks at the newest event already in the worker's job logs, and only then queues ONE one-word probe through the existing
// isolation submit path, as the worker (which holds the credential; this file never reads, prints or logs a token or any log text).
//
//   node tools/factory/conduct/cli-usage.mjs [--no-probe]     prints weekly and 5-hour percent and their age, nothing else
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { AI_DENIED_TOOLS, aiCommandProblem } from '../watchdog/lib/packets.mjs';
import { inboxFile, jobState as isolatedJobState, outboxFile, readIsolation, stateDirOf, submit as submitIsolated } from '../isolation/isolation.mjs';

export const PROBE_MIN_GAP_MS = 5 * 60_000;
export const PROBE_ID = 'rp-usage-probe';
const MAX_LOG_BYTES = 2 * 1024 * 1024;
const SOURCE = 'claude cli rate_limit_event';
const WINDOWS = { five_hour: 'pct5h', seven_day: 'pct7d' };

const fraction = (v) => (typeof v === 'number' && Number.isFinite(v) && v >= 0 && v <= 1 ? Math.round(v * 10_000) / 100 : null);
const iso = (v) => { const t = typeof v === 'string' ? Date.parse(v) : NaN; return Number.isFinite(t) ? new Date(t).toISOString() : null; };

/**
 * Pure. Lines of claude stream-json (strings; corrupt ones are ignored). Per window the newest rate_limit_event wins. A window counts only
 * when its utilization is a number between 0 and 1 (a fraction, multiplied by 100); anything else is unverified (null).
 * Returns { pct5h, pct7d, observedAt, resetsAt: { pct5h, pct7d } } or null when no event. observedAt: the event's own timestamp, else the
 * caller's (`observedAt` option, an ISO string), else null (which the usage gate refuses).
 */
export function parseCliRateLimit(lines, { observedAt = null } = {}) {
  const found = { pct5h: null, pct7d: null };
  const resets = { pct5h: null, pct7d: null };
  let stamp = null, seen = false;
  for (const line of lines ?? []) {
    let event;
    try { event = JSON.parse(String(line)); } catch { continue; }
    if (event?.type !== 'rate_limit_event' || !event.rate_limit_info || typeof event.rate_limit_info !== 'object') continue;
    const info = event.rate_limit_info;
    const entries = info.unifiedWindows && typeof info.unifiedWindows === 'object'
      ? Object.entries(info.unifiedWindows).map(([name, w]) => [name, w])
      : (info.rateLimitType ? [[info.rateLimitType, info]] : []);
    seen = true;
    for (const [name, w] of entries) {
      const key = WINDOWS[name];
      if (!key || !w || typeof w !== 'object') continue;
      const pct = fraction(w.utilization);
      found[key] = pct; // newest wins, including becoming unverified again
      resets[key] = pct !== null && Number.isFinite(w.resetsAt) ? w.resetsAt : null;
    }
    stamp = iso(event.timestamp ?? event.observedAt) ?? stamp;
  }
  return seen ? { ...found, observedAt: stamp ?? iso(observedAt), resetsAt: resets } : null;
}

/** The usage-observer envelope replenish's gate reads (observe/usage.mjs shape), or null when the reading is unusable. */
export function envelopeOf(reading) {
  if (!reading || reading.pct5h === null || reading.pct7d === null || !reading.observedAt) return null;
  return { value: { pct5h: reading.pct5h, pct7d: reading.pct7d, label: 'proxy', resetsAt: reading.resetsAt }, observedAt: reading.observedAt, source: SOURCE };
}

const tail = (file) => {
  try {
    const fd = fs.openSync(file, 'r');
    try { const size = fs.fstatSync(fd).size, n = Math.min(size, MAX_LOG_BYTES), buf = Buffer.alloc(n); fs.readSync(fd, buf, 0, n, size - n); return buf.toString('utf8').split(/\r?\n/u); }
    finally { fs.closeSync(fd); }
  } catch { return []; }
};
const json = (file) => { try { return JSON.parse(fs.readFileSync(file, 'utf8')); } catch { return null; } };

/** The newest usable reading in the worker's job logs already on disk (any packet), by job start time; null when none is within maxAgeMs. */
export function readStreams(isoCfg, now, { maxAgeMs = 10 * 60_000, jobs = 8 } = {}) {
  const dir = path.join(isoCfg.root, 'outbox', 'jobs');
  let names = [];
  try { names = fs.readdirSync(dir); } catch { return null; }
  const started = names.map((name) => ({ name, at: Date.parse(json(path.join(dir, name, 'job.json'))?.startedAt ?? '') }))
    .filter((j) => Number.isFinite(j.at) && now - j.at <= maxAgeMs).sort((a, b) => b.at - a.at).slice(0, jobs);
  for (const j of started) {
    const envelope = envelopeOf(parseCliRateLimit(tail(path.join(dir, j.name, 'log.txt')), { observedAt: new Date(j.at).toISOString() }));
    if (envelope) return envelope;
  }
  return null;
}

/** The fixed one-word probe, as a worker request through the existing implement path (no workspace change, status no-change). */
export function probeRequest(ai, attempt) {
  if (!Array.isArray(ai?.command) || ai.command[0] !== 'claude') throw new Error('continuity.json isolation.claude must run claude by name');
  const base = ['claude', '-p', '--output-format', 'stream-json', '--verbose', '--max-turns', '1', '--permission-mode', 'plan', '--allowedTools', 'Read'];
  const problem = aiCommandProblem(base, os.tmpdir());
  if (problem) throw new Error(`probe command refused: ${problem}`);
  const claude = [...base, '--disallowedTools', ...AI_DENIED_TOOLS, '--setting-sources', 'user', '--strict-mcp-config', 'Reply with the single word: ok'];
  return { jobId: `${PROBE_ID}.implement.${attempt}`, kind: 'implement', id: PROBE_ID, item: 'usage-probe', branch: 'claude/usage-probe-factory',
    bundle: `${PROBE_ID}.bundle`, timeoutMinutes: 5, claude };
}

/**
 * Streams first, then at most one probe per PROBE_MIN_GAP_MS (state: <stateDir>/replenish/usage-probe.json). Fails closed: any error, a
 * probe still running, a worker that is not done within waitMs, or no event in its log gives null.
 */
export async function readCliUsage({ stateDir, iso: isoCfg = readIsolation(stateDir), ai, now = Date.now(), probe = true, waitMs = 4 * 60_000,
  submit = submitIsolated, jobState = isolatedJobState, makeBundle, sleep = (ms) => new Promise((r) => setTimeout(r, ms)), clock = Date.now } = {}) {
  if (!isoCfg) return null;
  const fresh = readStreams(isoCfg, now);
  if (fresh || !probe) return fresh;
  try {
    const stateFile = path.join(stateDir, 'replenish', 'usage-probe.json');
    const last = json(stateFile);
    if (last && Number.isFinite(Date.parse(last.at)) && now - Date.parse(last.at) < PROBE_MIN_GAP_MS) return null; // rate limited
    const attempt = (last?.attempt ?? 0) + 1;
    const request = probeRequest(ai, attempt);
    const mine = jobState(isoCfg, request.jobId, now);
    if (mine.state === 'running' || mine.state === 'queued') return null;
    fs.mkdirSync(path.dirname(stateFile), { recursive: true });
    fs.writeFileSync(stateFile, `${JSON.stringify({ at: new Date(now).toISOString(), attempt, jobId: request.jobId })}\n`);
    if (makeBundle && !makeBundle(inboxFile(isoCfg, request.bundle))) return null;
    submit(isoCfg, request);
    const until = clock() + waitMs;
    while (clock() < until) {
      const s = jobState(isoCfg, request.jobId, clock());
      if (s.state === 'done') {
        const startedAt = Date.parse(s.done?.startedAt ?? '');
        return envelopeOf(parseCliRateLimit(tail(outboxFile(isoCfg, request.jobId, 'log.txt')),
          { observedAt: new Date(Number.isFinite(startedAt) ? startedAt : now).toISOString() }));
      }
      await sleep(5000);
    }
  } catch { /* fail closed */ }
  return null;
}

/** A git bundle of origin/develop for the worker's clone, written by the owner's git in the repository `root`. */
export const developBundle = (root) => (file) => {
  const r = spawnSync('git', ['bundle', 'create', file, 'refs/remotes/origin/develop'], { cwd: root, windowsHide: true, timeout: 180_000 });
  return r.status === 0;
};

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  const stateDir = stateDirOf();
  let ai = null;
  try { ai = { command: JSON.parse(fs.readFileSync(path.join(stateDir, 'continuity.json'), 'utf8')).isolation.claude }; } catch { /* the probe is refused below */ }
  const now = Date.now();
  const e = await readCliUsage({ stateDir, ai, now, probe: !process.argv.includes('--no-probe'), makeBundle: developBundle(process.cwd()) });
  if (!e) { console.log('no usage reading (fail closed)'); process.exit(1); }
  console.log(`weekly ${e.value.pct7d}%  5-hour ${e.value.pct5h}%  observed ${e.observedAt} (${Math.round((now - Date.parse(e.observedAt)) / 1000)}s ago)  source ${e.source}`);
}
