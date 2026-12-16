// Read finished Runner Hub jobs and map them to ledger entries. Never throws to the caller.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { buildEntry, parseEnvFile } from '../ledger-hub.mjs';
import { validateEntry } from '../lib/ledger.mjs';

const USER_AGENT = 'ClaudeCodeHubClient/1.0';
const REQUEST_TIMEOUT_MS = 15000;
const DEFAULT_OWNERS = ['claude-code'];
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const isNum = (value) => typeof value === 'number' && Number.isFinite(value);

export function allowedOwners(env = process.env) {
  const list = String(env.UNRAVIS_HUB_OWNERS ?? '').split(',').map((s) => s.trim()).filter(Boolean);
  return list.length ? list : DEFAULT_OWNERS;
}

function retryDelay(env) {
  const n = Number(env.UNRAVIS_HUB_RETRY_MS);
  return env.UNRAVIS_HUB_RETRY_MS !== undefined && env.UNRAVIS_HUB_RETRY_MS !== '' && n >= 0 ? n : 2000;
}

// Remote hub from the credentials file. Returns { hub } or { reason }.
export function loadRemoteHub(env = process.env) {
  const file = env.HUB_ENV || path.join(os.homedir(), '.fjsecrets', 'cloud_hub.env');
  let values;
  try {
    values = parseEnvFile(fs.readFileSync(file, 'utf8'));
  } catch {
    return { reason: 'no credentials file' };
  }
  if (!values.CLOUD_HUB_URL || !values.CLOUD_HUB_TOKEN) return { reason: 'incomplete credentials' };
  return { hub: { name: 'remote', url: values.CLOUD_HUB_URL.replace(/\/+$/u, ''), token: values.CLOUD_HUB_TOKEN, owners: allowedOwners(env) } };
}

// Local hub; null when the token file is missing (skipped silently).
export function loadLocalHub(env = process.env) {
  const file = env.HUB_TOKEN_FILE || path.join(os.homedir(), '.fjsecrets', 'hub_token');
  let token;
  try {
    token = fs.readFileSync(file, 'utf8').trim();
  } catch {
    return null;
  }
  if (!token) return null;
  return { name: 'local', url: (env.HUB_LOCAL_URL || 'http://127.0.0.1:8080').replace(/\/+$/u, ''), token, owners: allowedOwners(env) };
}

// Read a response body as text; null when it exceeds maxBytes.
async function readCapped(response, maxBytes) {
  if (!Number.isFinite(maxBytes)) return response.text();
  const decoder = new TextDecoder();
  let bytes = 0;
  let text = '';
  for await (const chunk of response.body ?? []) {
    bytes += chunk.byteLength;
    if (bytes > maxBytes) { await response.body.cancel().catch(() => {}); return null; }
    text += decoder.decode(chunk, { stream: true });
  }
  return text + decoder.decode();
}

// GET JSON with one retry on 502/503/504. Returns { ok, data } or { ok:false, reason }.
// Options: timeoutMs (per request cap), maxBytes (response cap), retry (false = single attempt),
// follow (false = never follow redirects), fetchFn (tests).
export async function hubGet(hub, route, { deadline = Infinity, retryMs = 2000, timeoutMs = REQUEST_TIMEOUT_MS,
  maxBytes = Infinity, retry = true, follow = true, fetchFn = fetch } = {}) {
  for (let attempt = 1; attempt <= 2; attempt++) {
    const left = deadline - Date.now();
    if (left <= 0) return { ok: false, reason: 'deadline' };
    let response;
    try {
      response = await fetchFn(hub.url + route, {
        headers: { Authorization: `Bearer ${hub.token}`, 'User-Agent': USER_AGENT },
        signal: AbortSignal.timeout(Math.max(500, Math.min(timeoutMs, left))),
        ...(follow ? {} : { redirect: 'manual' }),
      });
      if (retry && [502, 503, 504].includes(response.status) && attempt === 1) {
        await response.body?.cancel().catch(() => {});
        await sleep(Math.min(retryMs, Math.max(0, deadline - Date.now())));
        continue;
      }
      if (!response.ok) {
        await response.body?.cancel().catch(() => {});
        return { ok: false, reason: `http ${response.status}` };
      }
      const text = await readCapped(response, maxBytes);
      if (text === null) return { ok: false, reason: 'response too large' };
      return { ok: true, data: JSON.parse(text) };
    } catch (error) {
      if (error?.name === 'TimeoutError' || error?.name === 'AbortError') return { ok: false, reason: 'timeout' };
      if (error instanceof SyntaxError) return { ok: false, reason: 'bad json' };
      return { ok: false, reason: `network ${error?.cause?.code ?? error?.name ?? 'error'}` };
    }
  }
  return { ok: false, reason: 'http 5xx' };
}

// Pick finished jobs of allowed owners from the raw response. Pure.
export function selectJobs(data, { owners = null, since = 0 } = {}) {
  const list = Array.isArray(data) ? data : Array.isArray(data?.items) ? data.items : [];
  const finished = list.filter((job) => job && typeof job === 'object' && (job.id !== undefined && job.id !== null)
    && ['done', 'failed'].includes(job.status) && isNum(job.finished) && (!owners || owners.includes(job.owner)));
  const newest = finished.reduce((max, job) => Math.max(max, job.finished), -Infinity);
  return { jobs: finished.filter((job) => job.finished >= since), newest: Number.isFinite(newest) ? newest : null };
}

// Fetch the newest jobs of one hub. Returns { ok, jobs, newest } or { ok:false, reason }.
export async function collectJobs(hub, { since, deadline, retryMs }) {
  const res = await hubGet(hub, '/api/jobs?limit=60', { deadline, retryMs });
  if (!res.ok) return res;
  return { ok: true, ...selectJobs(res.data, { owners: hub.owners, since }) };
}

const firstLine = (value) => String(value ?? '').split(/\r?\n/u).find((l) => l.trim() !== '')?.trim().slice(0, 120) ?? '';

// Ledger entry for one hub job (reuses the ledger-hub record mapping).
export function jobToEntry(source, job) {
  const id = String(job.id);
  const title = typeof job.title === 'string' && job.title.trim() !== '' ? job.title : `hub job ${id}`;
  const base = buildEntry(id, job, { task: title, outcome: 'unreviewed', 'task-type': 'other' });
  let notes = `hub:${source}:${id}`;
  if (job.status === 'failed') {
    const error = firstLine(job.error);
    notes += error ? ` failed: ${error}` : ' failed';
  }
  return validateEntry({ ...base, id: `hub-${source}-${id}`, outcome: 'unreviewed', firstPassAccepted: null, notes });
}

// Index of jobs already recorded: our ids, the hub:<source>:<id> marker, and ledger-hub entries
// (id "<date>-hub-<jobId>", notes "Hub job <jobId>. ...").
export function knownIndex(entries) {
  const ids = new Set();
  const markers = new Set();
  const legacy = new Set();
  for (const entry of entries) {
    ids.add(entry.id);
    const legacyId = /-hub-([^\s]+)$/u.exec(entry.id ?? '');
    if (legacyId && !entry.id.startsWith('hub-')) legacy.add(legacyId[1]);
    for (const text of [entry.task, entry.notes]) {
      if (typeof text !== 'string') continue;
      for (const m of text.matchAll(/hub:(remote|local):([^\s]+)/gu)) markers.add(`${m[1]}:${m[2]}`);
    }
    const note = /^Hub job ([^\s]+?)\./u.exec(entry.notes ?? '');
    if (note) legacy.add(note[1]);
  }
  return {
    has: (source, jobId) => ids.has(`hub-${source}-${jobId}`) || markers.has(`${source}:${jobId}`) || legacy.has(String(jobId)),
    add: (source, jobId) => ids.add(`hub-${source}-${jobId}`),
  };
}

// Usage percentages from GET /api/usage: max over runners named claude*.
export function parseUsage(data) {
  const lanes = []; // one { five, seven } per claude runner
  const pct = (v) => {
    if (isNum(v)) return v;
    if (v && typeof v === 'object') {
      for (const key of ['percent', 'pct', 'used_percent', 'percent_used', 'utilization', 'usage_percent']) if (isNum(v[key])) return v[key];
    }
    return null;
  };
  const take = (node) => {
    const five = pct(node.five_hour ?? node.fiveHour);
    const seven = pct(node.seven_day ?? node.sevenDay);
    if (five !== null || seven !== null) lanes.push({ five, seven });
  };
  const walk = (node, name, depth) => {
    if (!node || typeof node !== 'object' || depth > 6) return;
    const label = typeof node.runner === 'string' ? node.runner : typeof node.id === 'string' ? node.id : typeof node.name === 'string' ? node.name : name;
    if (!Array.isArray(node) && /^claude/iu.test(label ?? '')) take(node.usage && typeof node.usage === 'object' ? node.usage : node);
    for (const [key, value] of Object.entries(node)) walk(value, Array.isArray(node) ? undefined : key, depth + 1);
  };
  walk(data, undefined, 0);
  const max = (key) => { const v = lanes.map((lane) => lane[key]).filter((x) => x !== null); return v.length ? Math.max(...v) : null; };
  // Flag only when no claude lane has headroom: shared lanes belong to other people, one full lane is not a limit.
  const full = (lane) => (lane.five ?? 0) >= 90 || (lane.seven ?? 0) >= 90;
  return { fiveHourPct: max('five'), sevenDayPct: max('seven'), limitFlag: lanes.length === 0 ? null : lanes.every(full) };
}

// Remote usage snapshot. All null on any failure.
export async function fetchUsage({ env = process.env, deadline = Infinity, retryMs } = {}) {
  const none = { limitFlag: null, fiveHourPct: null, sevenDayPct: null };
  try {
    const { hub } = loadRemoteHub(env);
    if (!hub) return none;
    const res = await hubGet(hub, '/api/usage', { deadline, retryMs: retryMs ?? retryDelay(env) });
    return res.ok ? parseUsage(res.data) : none;
  } catch {
    return none;
  }
}

export { retryDelay };
