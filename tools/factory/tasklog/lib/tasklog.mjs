// Task log core: one text log per task plus an atomically written index.json.
// Node core only: this file is copied next to run-task.mjs on the PC. Logging must never throw into a caller.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export const DEFAULT_MAX_BYTES = 262144;
export const OUTPUT_CAP = 1024 * 1024;
export const MAX_RUNS = 50;
const TAIL_CHARS = 400;

export function resolveFactoryDir(env = process.env) {
  const base = env.LOCALAPPDATA || path.join(os.homedir(), 'AppData', 'Local');
  return path.join(base, 'Unravis', 'factory');
}

export function resolveLogDir(env = process.env) {
  return path.join(resolveFactoryDir(env), 'logs');
}

// Path separators are refused; every other character outside [A-Za-z0-9._-] becomes "_".
export function sanitizeTaskName(name) {
  if (typeof name !== 'string' || name.length === 0) throw new Error('Task name is required');
  if (/[\\/]/u.test(name)) throw new Error(`Task name must not contain path separators: ${name}`);
  const clean = name.replace(/[^A-Za-z0-9._-]/gu, '_');
  if (/^\.+$/u.test(clean)) throw new Error(`Invalid task name: ${name}`);
  return clean;
}

export const logFile = (logDir, task) => path.join(logDir, `${sanitizeTaskName(task)}.log`);
const indexFile = (logDir) => path.join(logDir, 'index.json');
const emptyIndex = () => ({ version: 1, updated: null, tasks: {} });

const sleep = (ms) => Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);

function retrying(action, attempts = 8) {
  for (let i = 0; ; i++) {
    try {
      return action();
    } catch (error) {
      // Windows reports EPERM/EBUSY when another process holds the file for a moment.
      if (i >= attempts - 1 || !['EPERM', 'EBUSY', 'EACCES'].includes(error.code)) throw error;
      sleep(15 * (i + 1));
    }
  }
}

// Missing, unreadable or corrupt index => an empty one. Never throws.
export function readIndex(logDir) {
  try {
    const parsed = JSON.parse(fs.readFileSync(indexFile(logDir), 'utf8'));
    const ok = parsed && typeof parsed === 'object' && !Array.isArray(parsed)
      && parsed.tasks && typeof parsed.tasks === 'object' && !Array.isArray(parsed.tasks);
    if (!ok) return emptyIndex();
    for (const [name, entry] of Object.entries(parsed.tasks)) {
      if (!entry || typeof entry !== 'object' || !Array.isArray(entry.runs)) delete parsed.tasks[name];
    }
    return { version: 1, updated: parsed.updated ?? null, tasks: parsed.tasks };
  } catch {
    return emptyIndex();
  }
}

export function writeIndexAtomic(logDir, index) {
  fs.mkdirSync(logDir, { recursive: true });
  const target = indexFile(logDir);
  const temp = `${target}.${process.pid}.${Math.random().toString(36).slice(2)}.tmp`;
  try {
    fs.writeFileSync(temp, JSON.stringify(index, null, 2));
    retrying(() => fs.renameSync(temp, target));
  } catch (error) {
    fs.rmSync(temp, { force: true });
    throw error;
  }
}

// Cross-process lock for the index read-modify-write; a stale lock (crashed holder) is taken over after 10 s.
function withIndexLock(logDir, action) {
  const lock = path.join(logDir, 'index.lock');
  const deadline = Date.now() + 12000;
  let held = false;
  while (!held) {
    try {
      fs.mkdirSync(lock);
      held = true;
    } catch (error) {
      if (error.code !== 'EEXIST') break;
      try {
        if (Date.now() - fs.statSync(lock).mtimeMs > 10000) fs.rmSync(lock, { recursive: true, force: true });
      } catch { /* the holder released it meanwhile */ }
      if (Date.now() > deadline) break;
      sleep(10 + Math.floor(Math.random() * 20));
    }
  }
  try {
    return action();
  } finally {
    if (held) fs.rmSync(lock, { recursive: true, force: true });
  }
}

// Keep only one rotated file: <task>.log.1 is replaced.
export function rotate(file, maxBytes = DEFAULT_MAX_BYTES) {
  let size;
  try {
    size = fs.statSync(file).size;
  } catch {
    return false;
  }
  if (size <= maxBytes) return false;
  fs.rmSync(`${file}.1`, { force: true });
  retrying(() => fs.renameSync(file, `${file}.1`));
  return true;
}

// The whole run shares one OUTPUT_CAP budget; `limit` is what is left of it.
function capText(text, limit) {
  if (Buffer.byteLength(text) <= limit) return { text, truncated: false };
  return { text: Buffer.from(text).subarray(0, Math.max(0, limit)).toString('utf8'), truncated: true };
}

// run: { start: Date|ISO, end: Date|ISO, exitCode, timedOut, steps: [{ command, exitCode, output }] }
// Returns { ok, bytes } or { ok:false, error }; never throws.
export function appendRun(logDir, task, run, { maxBytes = DEFAULT_MAX_BYTES } = {}) {
  try {
    const name = sanitizeTaskName(task);
    const start = new Date(run.start).toISOString();
    const end = new Date(run.end).toISOString();
    const durationMs = Math.max(0, new Date(end) - new Date(start));
    const steps = run.steps ?? [];
    const parts = [`=== ${start} task=${name} ===\n`];
    let remaining = OUTPUT_CAP;
    let combined = '';
    let noted = false;
    const noteTruncated = () => {
      noted = true;
      return `[output truncated at ${OUTPUT_CAP} bytes]\n`;
    };
    steps.forEach((step, i) => {
      parts.push(`--- step ${i + 1}: ${step.command} ---\n`);
      const full = String(step.output ?? '');
      const { text, truncated } = capText(full, remaining);
      remaining -= Buffer.byteLength(text);
      parts.push(text);
      if (text && !text.endsWith('\n')) parts.push('\n');
      if (truncated) parts.push(noteTruncated());
      combined += text;
    });
    if (run.truncated && !noted) parts.push(noteTruncated());
    parts.push(`=== ${end} exit=${run.exitCode} durationMs=${durationMs} ===\n`);
    const text = parts.join('');
    const bytes = Buffer.byteLength(text);
    fs.mkdirSync(logDir, { recursive: true });
    const file = path.join(logDir, `${name}.log`);
    rotate(file, maxBytes);
    fs.appendFileSync(file, text);
    withIndexLock(logDir, () => {
      const index = readIndex(logDir);
      const entry = index.tasks[name] ?? { log: file, runs: [] };
      entry.log = file;
      entry.runs.push({
        start, end, durationMs, exitCode: run.exitCode, timedOut: Boolean(run.timedOut),
        steps: steps.map((step) => ({ command: step.command, exitCode: step.exitCode })),
        bytes, tail: combined.slice(-TAIL_CHARS),
      });
      entry.runs = entry.runs.slice(-MAX_RUNS);
      index.tasks[name] = entry;
      index.updated = new Date().toISOString();
      writeIndexAtomic(logDir, index);
    });
    return { ok: true, bytes };
  } catch (error) {
    return { ok: false, error: error.message };
  }
}

// Mirrors QuoteArg() in hidden-launch.vbs (CommandLineToArgvW rules); kept here for cross-platform tests.
export function quoteArg(arg) {
  const s = String(arg);
  if (s.length > 0 && !/[ \t"]/u.test(s)) return s;
  let out = '"';
  let slashes = 0;
  for (const ch of s) {
    if (ch === '\\') {
      slashes++;
    } else if (ch === '"') {
      out += '\\'.repeat(slashes * 2 + 1) + '"';
      slashes = 0;
    } else {
      if (slashes > 0) {
        out += '\\'.repeat(slashes);
        slashes = 0;
      }
      out += ch;
    }
  }
  if (slashes > 0) out += '\\'.repeat(slashes * 2);
  return out + '"';
}

// Last n lines of a text (a trailing newline does not count as a line).
export function tailLines(text, n = 40) {
  const lines = String(text).split(/\r?\n/u);
  if (lines.at(-1) === '') lines.pop();
  return n <= 0 ? [] : lines.slice(-n);
}

export function tailFile(file, n = 40) {
  try {
    return tailLines(fs.readFileSync(file, 'utf8'), n);
  } catch {
    return null;
  }
}

export function listTasks(index) {
  return Object.entries(index.tasks).map(([task, entry]) => {
    const last = entry.runs.at(-1) ?? {};
    return {
      task, log: entry.log, runs: entry.runs.length, lastStart: last.start ?? null,
      exitCode: last.exitCode ?? null, durationMs: last.durationMs ?? null,
    };
  }).sort((a, b) => a.task.localeCompare(b.task));
}
