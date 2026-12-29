// Small helpers with no dependency outside Node. Error codes: 1 refused by a rule, 2 usage or invalid input.
import fs from 'node:fs';
import path from 'node:path';
import { createHash, randomBytes } from 'node:crypto';

export class DecideError extends Error {
  constructor(message, code = 2, reason) {
    super(message);
    this.code = code;
    if (reason) this.reason = reason;
  }
}
export function requireValid(condition, message, reason) {
  if (!condition) throw new DecideError(message, 2, reason);
}
export function requireAllowed(condition, message, reason) {
  if (!condition) throw new DecideError(message, 1, reason);
}

export const nonempty = (value) => typeof value === 'string' && value.trim().length > 0;
export const itemName = (value) => typeof value === 'string' && /^[a-z0-9][a-z0-9-]*$/u.test(value);

export function utc(value) {
  if (typeof value !== 'string') return false;
  const match = /^(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)(?:\.\d+)?Z$/u.exec(value);
  if (!match) return false;
  const date = new Date(value);
  return Number.isFinite(date.valueOf()) && date.toISOString().startsWith(match[1] + '.');
}

// Windows PowerShell writes UTF-16 and the old ANSI code page: the first is read, the second is refused rather than garbled.
export function decode(bytes, label) {
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return bytes.subarray(2).toString('utf16le');
  if (bytes[0] === 0xfe && bytes[1] === 0xff) return Buffer.from(bytes.subarray(2)).swap16().toString('utf16le');
  try {
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    throw new DecideError(`${label} is not saved as UTF-8. Save it as UTF-8 and try again.`);
  }
}
export const readText = (file) => decode(fs.readFileSync(file), file);

export function parseJson(text, label) {
  try {
    return JSON.parse(String(text).replace(/^\uFEFF/u, ''));
  } catch (error) {
    throw new DecideError(`${label}: ${error.message}`);
  }
}
export const readJson = (file) => parseJson(readText(file), file);
export function readJsonIf(file) {
  try {
    return readJson(file);
  } catch (error) {
    if (error.code === 'ENOENT') return null;
    throw error;
  }
}

// Written beside the target and renamed, so a crash never leaves half a file. Windows refuses the rename while
// another program (a virus scanner, a reader) holds the target, so it is tried again for a moment.
export function writeFile(file, text, mode = 0o600) {
  fs.mkdirSync(path.dirname(file), { recursive: true, mode: 0o700 });
  const temp = `${file}.${randomBytes(6).toString('hex')}.tmp`;
  try {
    fs.writeFileSync(temp, text, { flag: 'wx', mode });
    for (let tries = 0; ; tries++) {
      try {
        fs.renameSync(temp, file);
        return;
      } catch (error) {
        if (tries >= 20 || !['EPERM', 'EACCES', 'EBUSY'].includes(error.code)) throw error;
        pause(25);
      }
    }
  } finally {
    fs.rmSync(temp, { force: true });
  }
}
export const writeJson = (file, value) => writeFile(file, JSON.stringify(value, null, 2) + '\n');

// True when this call made the file, false when it was already there. The one way to say "first come only".
export function createOnce(file, value) {
  fs.mkdirSync(path.dirname(file), { recursive: true, mode: 0o700 });
  const temp = `${file}.${randomBytes(6).toString('hex')}.tmp`;
  try {
    fs.writeFileSync(temp, JSON.stringify(value, null, 2) + '\n', { flag: 'wx', mode: 0o600 });
    fs.linkSync(temp, file); // fails when the target exists, and never shows a half-written file
    return true;
  } catch (error) {
    if (error.code === 'EEXIST') return false;
    if (!['EPERM', 'ENOTSUP', 'EOPNOTSUPP', 'ENOSYS', 'EINVAL', 'EXDEV', 'EMLINK', 'EACCES'].includes(error.code)) throw error;
    try { // a disk without hard links
      fs.writeFileSync(file, JSON.stringify(value, null, 2) + '\n', { flag: 'wx', mode: 0o600 });
      return true;
    } catch (again) {
      if (again.code === 'EEXIST') return false;
      throw again;
    }
  } finally {
    fs.rmSync(temp, { force: true });
  }
}

export const pause = (ms) => Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
export const sleep = (ms) => new Promise((resolve) => { setTimeout(resolve, ms); });

// A lock is a folder. One left behind by a crash is taken over after 15 seconds; the work inside takes milliseconds.
export function withLock(dir, action) {
  const lock = path.join(dir, '.lock');
  fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
  for (let tries = 0; ; tries++) {
    try {
      fs.mkdirSync(lock);
      break;
    } catch (error) {
      if (!['EEXIST', 'EPERM', 'EACCES'].includes(error.code)) throw error;
      let age = 0;
      try { age = Date.now() - fs.statSync(lock).mtimeMs; } catch { if (tries > 50 && error.code !== 'EEXIST') throw error; } // no lock there: this folder can't be written
      if (age > 15000) { fs.rmSync(lock, { recursive: true, force: true }); continue; }
      requireAllowed(tries < 400, `Busy: ${dir}`, 'busy');
      pause(20);
    }
  }
  try {
    return action();
  } finally {
    fs.rmSync(lock, { recursive: true, force: true });
  }
}

const canonical = (value) => JSON.stringify(value, (_, entry) => (entry && typeof entry === 'object' && !Array.isArray(entry)
  ? Object.fromEntries(Object.keys(entry).sort().map((key) => [key, entry[key]])) : entry));
export const digest = (value) => createHash('sha256').update(typeof value === 'string' ? value : canonical(value)).digest('hex');
export const token = (bytes = 18) => randomBytes(bytes).toString('base64url');

export function parseArgs(args, options, count) {
  const values = {};
  const positionals = [];
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (arg === '--') { positionals.push(...args.slice(i + 1)); break; }
    if (!arg.startsWith('--')) { positionals.push(arg); continue; }
    const equals = arg.indexOf('=');
    const name = arg.slice(2, equals < 0 ? undefined : equals);
    const kind = options[name];
    requireValid(kind === 'flag' || kind === 'value', `Unknown option: --${name}`);
    requireValid(!Object.hasOwn(values, name), `Duplicate option: --${name}`);
    if (kind === 'flag') {
      requireValid(equals < 0, `--${name} does not take a value`);
      values[name] = true;
    } else {
      const value = equals < 0 ? args[++i] : arg.slice(equals + 1);
      requireValid(value !== undefined && (equals >= 0 || !value.startsWith('--')), `Missing value for --${name}`);
      values[name] = value;
    }
  }
  const [min, max = min] = count;
  requireValid(positionals.length >= min && positionals.length <= max, 'Wrong number of arguments');
  return { positionals, values };
}
