import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { createHash, randomUUID } from 'node:crypto';

const dayMs = 24 * 60 * 60 * 1000;
const maxBytes = 8 * 1024 * 1024;
const maxEntries = 4096;
const object = (value) => value && typeof value === 'object' && !Array.isArray(value);
const unknown = (reason, since) => ({ unknown: true, reason, since });

function instant(now) {
  const date = new Date(now());
  if (!Number.isFinite(date.getTime())) throw new Error('invalid snapshot clock');
  return date.toISOString();
}

function localDir(env) {
  const local = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  if (!path.isAbsolute(local)) throw new Error('LOCALAPPDATA must be absolute');
  return path.join(local, 'Unravis', 'factory');
}

function validDate(date) {
  if (typeof date !== 'string' || !/^\d{4}-\d{2}-\d{2}$/u.test(date)) return false;
  const parsed = Date.parse(`${date}T00:00:00.000Z`);
  return Number.isFinite(parsed) && new Date(parsed).toISOString().slice(0, 10) === date;
}

function jsonText(value) {
  const text = `${JSON.stringify(value, null, 2)}\n`;
  if (Buffer.byteLength(text) > maxBytes) throw new Error('record exceeds size limit');
  return text;
}

function readJson(file) {
  const info = fs.lstatSync(file);
  if (!info.isFile() || info.size > maxBytes) throw new Error('invalid record file');
  const fd = fs.openSync(file, 'r');
  try {
    const stat = fs.fstatSync(fd);
    if (!stat.isFile() || stat.size > maxBytes) throw new Error('invalid record file');
    const buffer = Buffer.allocUnsafe(stat.size + 1);
    let length = 0;
    while (length < buffer.length) {
      const bytes = fs.readSync(fd, buffer, length, buffer.length - length, null);
      if (!bytes) break;
      length += bytes;
    }
    if (length > stat.size) throw new Error('record changed while reading');
    return JSON.parse(buffer.toString('utf8', 0, length));
  } finally {
    fs.closeSync(fd);
  }
}

function entries(dir) {
  const handle = fs.opendirSync(dir);
  const result = [];
  try {
    let entry;
    while ((entry = handle.readSync()) !== null) {
      if (result.length === maxEntries) throw new Error('record directory exceeds entry limit');
      result.push(entry);
    }
  } finally {
    handle.closeSync();
  }
  return result;
}

function stage(file, value, publish) {
  const temporary = path.join(path.dirname(file), `.${path.basename(file)}.${randomUUID()}.tmp`);
  try {
    fs.writeFileSync(temporary, jsonText(value), { flag: 'wx', mode: 0o600, flush: true });
    return publish(temporary);
  } finally {
    fs.rmSync(temporary, { force: true });
  }
}

// Retain today and the preceding 89 UTC dates. Never remove unrelated,
// invalidly named, future, or non-regular files.
function prune(dir, date) {
  const cutoff = Date.parse(`${date}T00:00:00.000Z`) - 90 * dayMs;
  for (const entry of entries(dir)) {
    const match = /^(\d{4}-\d{2}-\d{2})\.json$/u.exec(entry.name);
    if (!entry.isFile() || !match || !validDate(match[1]) ||
        Date.parse(`${match[1]}T00:00:00.000Z`) > cutoff) continue;
    try { fs.unlinkSync(path.join(dir, entry.name)); } catch (error) {
      if (error.code !== 'ENOENT') throw error;
    }
  }
}

// The caller supplies the conductor's observed items, derived gates and health.
// A missing input is explicitly unknown, not an empty or healthy result.
export function writeDailySnapshot(data = {}, { env = process.env, now = Date.now } = {}) {
  if (!object(data)) throw new Error('invalid snapshot');
  const at = instant(now);
  const date = at.slice(0, 10);
  const dir = path.join(localDir(env), 'snapshots');
  const file = path.join(dir, `${date}.json`);
  const snapshot = { date, generatedAt: at };
  for (const key of ['items', 'gates', 'health']) {
    const value = data[key] ?? unknown(`${key} unavailable`, at);
    if (!object(value) && !Array.isArray(value)) throw new Error(`invalid snapshot ${key}`);
    snapshot[key] = value;
  }
  fs.mkdirSync(dir, { recursive: true });
  // Most passes find today's file already published. Still use a hard link
  // when absent so simultaneous first passes cannot replace one another.
  const written = fs.lstatSync(file, { throwIfNoEntry: false }) ? false : stage(file, snapshot, (temporary) => {
    try {
      fs.linkSync(temporary, file);
      return true;
    } catch (error) {
      if (error.code === 'EEXIST') return false;
      throw error;
    }
  });
  try {
    prune(dir, date);
    return { written, file };
  } catch (error) {
    return { written, file, pruneError: error.message };
  }
}

export function readDailySnapshot(date, { env = process.env, now = Date.now } = {}) {
  const at = instant(now);
  if (!validDate(date)) return unknown('invalid snapshot date', at);
  const file = path.join(localDir(env), 'snapshots', `${date}.json`);
  try {
    const value = readJson(file);
    if (!object(value) || value.date !== date || typeof value.generatedAt !== 'string' ||
        !Number.isFinite(Date.parse(value.generatedAt)) || value.generatedAt.slice(0, 10) !== date ||
        ['items', 'gates', 'health'].some((key) => !Object.hasOwn(value, key) || value[key] == null)) {
      throw new Error('invalid snapshot');
    }
    return { value, source: file, observedAt: at };
  } catch (error) {
    return unknown(error.code === 'ENOENT' ? 'snapshot missing' : 'snapshot unreadable or invalid', at);
  }
}

const sessionId = (episode) => {
  const id = episode?.subject?.sessionId ?? episode?.sessionId ??
    (typeof episode?.id === 'string' && episode.id.startsWith('session:') ? episode.id.slice(8) : null);
  return typeof id === 'string' && /^[a-zA-Z0-9_.-]{1,128}$/u.test(id) && id !== '.' && id !== '..' && !id.endsWith('.') ? id : null;
};
const sessionFile = (dir, id) => path.join(dir, `${createHash('sha256').update(id).digest('hex')}.json`);
const timestamp = (value) => {
  const ms = typeof value === 'number' ? value : typeof value === 'string' ? Date.parse(value) : NaN;
  return Number.isFinite(ms) && Number.isFinite(new Date(ms).getTime()) ? new Date(ms).toISOString() : null;
};
const validUnknown = (value) => object(value) && value.unknown === true && typeof value.reason === 'string' &&
  typeof value.since === 'string' && Number.isFinite(Date.parse(value.since));
const validSession = (value, id) => object(value) && value.id === id &&
  ['start', 'end'].every((key) => validUnknown(value[key]) || typeof value[key] === 'string' && timestamp(value[key]) === value[key]) &&
  (validUnknown(value.owner) || typeof value.owner === 'string' && value.owner.length > 0) &&
  (validUnknown(value.itemsTouched) || Array.isArray(value.itemsTouched) &&
    value.itemsTouched.every((item) => typeof item === 'string' && item.length > 0));

function pruneSessions(dir, at) {
  const cutoff = Date.parse(at) - 30 * dayMs;
  const handle = fs.opendirSync(dir);
  try {
    let entry;
    while ((entry = handle.readSync()) !== null) {
      if (!entry.isFile() || !/^[a-f0-9]{64}\.json$/u.test(entry.name)) continue;
      const file = path.join(dir, entry.name);
      let value;
      try {
        if (fs.lstatSync(file).mtimeMs >= cutoff) continue;
        value = readJson(file);
      } catch (error) {
        if (error.code && error.code !== 'ENOENT') throw error;
        continue;
      }
      const id = sessionId({ sessionId: value?.id });
      if (!id || id !== value.id || sessionFile(dir, id) !== file || !validSession(value, id)) continue;
      try { fs.unlinkSync(file); } catch (error) {
        if (error.code !== 'ENOENT') throw error;
      }
    }
  } finally {
    handle.closeSync();
  }
}

// firstSeen and closedAt in watchdog.json describe an incident, not a
// session's lifetime. Do not turn incident times or a session name into
// session start/end or owner. The watchdog currently omits these fields.
export function writeSessionRecord(episode, { env = process.env, now = Date.now } = {}) {
  const at = instant(now);
  const id = sessionId(episode);
  if (!id || typeof episode.id === 'string' && episode.id.startsWith('session:') && episode.id !== `session:${id}`) {
    throw new Error('invalid session episode');
  }
  const dir = path.join(localDir(env), 'sessions');
  const file = sessionFile(dir, id);
  const subject = object(episode.subject) ? episode.subject : {};
  const missing = (field) => unknown(`session ${field} unavailable`, at);
  const previous = readSessionRecord(id, { env, now: () => Date.parse(at) });
  if (previous.unknown && previous.reason !== 'session record missing') throw new Error('existing session record unreadable or invalid');
  const old = previous.value;
  const supplied = (key) => episode[key] ?? subject[key];
  const timeField = (key) => timestamp(supplied(key)) ?? old?.[key] ?? missing(key);
  const owner = supplied('owner');
  const items = supplied('itemsTouched');
  const record = {
    id, start: timeField('start'), end: timeField('end'),
    itemsTouched: Array.isArray(items) && items.every((item) => typeof item === 'string' && item.length)
      ? [...new Set([...(Array.isArray(old?.itemsTouched) ? old.itemsTouched : []), ...items])]
      : old?.itemsTouched ?? missing('items touched'),
    owner: typeof owner === 'string' && owner.length ? owner : old?.owner ?? missing('owner'),
  };
  fs.mkdirSync(dir, { recursive: true });
  const written = !old || JSON.stringify(old) !== JSON.stringify(record);
  if (written) {
    stage(file, record, (temporary) => {
      fs.utimesSync(temporary, new Date(at), new Date(at));
      fs.renameSync(temporary, file);
    });
  }
  pruneSessions(dir, at);
  return { value: record, source: file, observedAt: at, written };
}

export function readSessionRecord(id, { env = process.env, now = Date.now } = {}) {
  const at = instant(now);
  if (sessionId({ sessionId: id }) !== id) return unknown('invalid session id', at);
  const file = sessionFile(path.join(localDir(env), 'sessions'), id);
  try {
    const value = readJson(file);
    if (!validSession(value, id)) throw new Error('invalid session record');
    return { value, source: file, observedAt: at };
  } catch (error) {
    return unknown(error.code === 'ENOENT' ? 'session record missing' : 'session record unreadable or invalid', at);
  }
}

// Consumes the observer's watchdog envelopes or the watchdog's direct run
// result (which also includes healthy classifications), without re-reading
// sources or inferring session completion from a resolved incident. The
// conductor's single-flight lock serializes calls that update a session.
export function recordWatchdogSessions(sessions, options = {}) {
  const at = instant(options.now ?? Date.now);
  const state = sessions?.episodes;
  const classifications = Array.isArray(sessions?.classifications) ? sessions.classifications : null;
  if (state?.unknown && !classifications) return state;
  if ((!object(state?.value?.subjects) || !Array.isArray(state.value.history)) && !classifications) {
    return unknown('watchdog episodes unavailable', at);
  }
  const byId = new Map();
  for (const [id, entry] of Object.entries(state?.value?.subjects ?? {})) {
    if (id.startsWith('session:') && object(entry)) byId.set(id, { ...entry, id });
  }
  for (const entry of Array.isArray(state?.value?.history) ? state.value.history : []) {
    if (typeof entry?.id === 'string' && entry.id.startsWith('session:') && !byId.has(entry.id)) byId.set(entry.id, entry);
  }
  for (const entry of classifications ?? []) {
    if (entry?.kind === 'session' && typeof entry.id === 'string' && entry.id.startsWith('session:')) {
      byId.set(entry.id, { ...byId.get(entry.id), ...entry });
    }
  }
  const escalation = sessions?.escalation;
  if (Array.isArray(escalation?.value?.open)) {
    for (const entry of escalation.value.open) {
      if (typeof entry?.id === 'string' && entry.id.startsWith('session:')) {
        byId.set(entry.id, { ...byId.get(entry.id), ...entry });
      }
    }
  }
  const records = [];
  let written = 0, skipped = 0, failed = 0;
  for (const entry of byId.values()) {
    try {
      const record = writeSessionRecord(entry, options);
      records.push(record);
      if (record.written) written++;
      else skipped++;
    } catch {
      failed++;
    }
  }
  return { value: records.map((entry) => entry.value), observedAt: at,
    written, skipped, failed,
    coverage: unknown(classifications ? 'watchdog cannot see unregistered sessions' : 'watchdog episodes omit sessions without incidents', at),
    ...(state?.unknown ? { episodesUnknown: state } : {}),
    ...(escalation?.unknown ? { escalationUnknown: escalation } : {}) };
}

export function readSessionRecords({ env = process.env, now = Date.now } = {}) {
  const at = instant(now);
  const dir = path.join(localDir(env), 'sessions');
  try {
    const candidates = [];
    const handle = fs.opendirSync(dir);
    try {
      let entry;
      while ((entry = handle.readSync()) !== null) {
        if (!/^[a-f0-9]{64}\.json$/u.test(entry.name)) continue;
        if (!entry.isFile()) throw new Error('invalid session file');
        candidates.push({ name: entry.name, mtime: fs.lstatSync(path.join(dir, entry.name)).mtimeMs });
      }
    } finally {
      handle.closeSync();
    }
    candidates.sort((a, b) => b.mtime - a.mtime || a.name.localeCompare(b.name));
    const truncated = candidates.length > maxEntries;
    const values = [];
    for (const entry of candidates.slice(0, maxEntries)) {
      const value = readJson(path.join(dir, entry.name));
      if (sessionId({ sessionId: value?.id }) !== value.id ||
          path.basename(sessionFile(dir, value.id)) !== entry.name || !validSession(value, value.id)) {
        throw new Error('invalid session record');
      }
      values.push(value);
    }
    values.sort((a, b) => a.id.localeCompare(b.id));
    return { value: values, source: dir, observedAt: at, truncated,
      coverage: unknown('session inventory completeness unavailable', at) };
  } catch (error) {
    return unknown(error.code === 'ENOENT' ? 'session records missing' : 'session records unreadable or invalid', at);
  }
}
