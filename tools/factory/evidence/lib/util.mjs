// Small shared helpers: errors, JSON reading, stable output, escaping, path matching.
import { readFileSync } from 'node:fs';
import { sep } from 'node:path';

export class UsageError extends Error {}
export class InputError extends Error {}

export function readJson(file) {
  let text;
  try { text = readFileSync(file, 'utf8'); } catch (e) { throw new InputError(`${file}: cannot read (${e.code ?? e.message})`); }
  try { return JSON.parse(text); } catch (e) { throw new InputError(`${file}: invalid JSON (${e.message})`); }
}

export function sortKeys(value) {
  if (Array.isArray(value)) return value.map(sortKeys);
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.keys(value).sort().map((k) => [k, sortKeys(value[k])]));
  }
  return value;
}
export const stableJson = (value) => JSON.stringify(sortKeys(value), null, 2) + '\n';

export const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
export const posix = (p) => p.split(sep).join('/');
/** A relative path as a URL path: each segment percent-encoded. */
export const hrefOf = (p) => posix(p).split('/').map(encodeURIComponent).join('/');

export const stripAnsi = (s) => String(s).replace(/\u001b\[[0-9;]*[A-Za-z]/g, '');

/** At most `max` lines in total; the last one says how many were cut. */
export function firstLines(text, max) {
  const lines = stripAnsi(text).replace(/\r/g, '').split('\n');
  if (lines.length <= max) return lines.join('\n');
  return [...lines.slice(0, max - 1), `... (${lines.length - max + 1} more lines)`].join('\n');
}

export const normSpec = (p) => String(p).replaceAll('\\', '/').replace(/^\.\//, '');
/** Two spec paths are the same file when one is the other or ends with it at a folder boundary. */
export function specMatch(a, b) {
  const x = normSpec(a), y = normSpec(b);
  return x === y || x.endsWith('/' + y) || y.endsWith('/' + x);
}

export const byText = (...keys) => (a, b) => {
  for (const k of keys) {
    const x = a[k], y = b[k];
    if (x < y) return -1;
    if (x > y) return 1;
  }
  return 0;
};
