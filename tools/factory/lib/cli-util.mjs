import fs from 'node:fs';
import path from 'node:path';
import { DecideError as FactoryError } from '../../decide/lib/util.mjs';

// One error class with the decision kit, whose validators are used here: code 1 refused by a rule, 2 invalid.
export { FactoryError };

export function requireValid(condition, message) {
  if (!condition) throw new FactoryError(message);
}

export function requireAllowed(condition, message) {
  if (!condition) throw new FactoryError(message, 1);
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

export function exactKeys(value, keys, label) {
  requireValid(value !== null && typeof value === 'object' && !Array.isArray(value), `${label} must be an object`);
  for (const key of keys) requireValid(Object.hasOwn(value, key), `${label} missing key: ${key}`);
  for (const key of Object.keys(value)) requireValid(keys.includes(key), `${label} unknown key: ${key}`);
}

export function parseJson(text, label) {
  try {
    return JSON.parse(text);
  } catch (error) {
    throw new FactoryError(`${label}: ${error.message}`);
  }
}

export function lstat(file) {
  try {
    return fs.lstatSync(file);
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
  }
}

export function findRoot(explicit, environment = process.env.FACTORY_ROOT, cwd = process.cwd()) {
  const chosen = explicit ?? environment;
  if (chosen !== undefined) {
    requireValid(nonempty(chosen), 'Root must be a directory path');
    const root = fs.realpathSync(chosen);
    requireValid(fs.statSync(root).isDirectory(), `Root is not a directory: ${root}`);
    return root;
  }
  let root = fs.realpathSync(cwd);
  while (!lstat(path.join(root, '.forge'))?.isDirectory()) {
    const parent = path.dirname(root);
    requireValid(parent !== root, 'Cannot find .forge. Use --root or FACTORY_ROOT.');
    root = parent;
  }
  return root;
}

export function localPath(root, ...segments) {
  let file = root;
  for (const [index, segment] of segments.entries()) {
    file = path.join(file, segment);
    const stat = lstat(file);
    requireValid(!stat?.isSymbolicLink(), `Symbolic link in factory path: ${file}`);
    if (stat && index < segments.length - 1) {
      requireValid(stat.isDirectory(), `Expected a directory: ${file}`);
    }
  }
  return file;
}

export function withLock(file, action) {
  const lock = file + '.lock';
  try {
    fs.mkdirSync(lock);
  } catch (error) {
    if (error.code === 'EEXIST') throw new FactoryError(`File is locked: ${file}`, 1);
    throw error;
  }
  try {
    return action();
  } finally {
    fs.rmdirSync(lock);
  }
}

export function parseArgs(args, options, count) {
  const values = { evidence: [] };
  const positionals = [];
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (arg === '--') {
      positionals.push(...args.slice(i + 1));
      break;
    }
    if (!arg.startsWith('--')) {
      positionals.push(arg);
      continue;
    }
    const equals = arg.indexOf('=');
    const name = arg.slice(2, equals < 0 ? undefined : equals);
    const kind = name === 'root' ? 'value' : options[name];
    requireValid(kind === 'flag' || kind === 'value' || kind === 'repeat', `Unknown option: --${name}`);
    if (kind !== 'repeat') requireValid(!Object.hasOwn(values, name), `Duplicate option: --${name}`);
    if (kind === 'flag') {
      requireValid(equals < 0, `--${name} does not take a value`);
      values[name] = true;
    } else {
      const value = equals < 0 ? args[++i] : arg.slice(equals + 1);
      requireValid(value !== undefined && (equals >= 0 || !value.startsWith('--')), `Missing value for --${name}`);
      if (kind === 'repeat') values[name].push(value);
      else values[name] = value;
    }
  }
  const [min, max = min] = count;
  requireValid(positionals.length >= min && positionals.length <= max, 'Wrong number of arguments');
  return { positionals, values };
}
