import { validResult } from './attest.mjs';

const marker = 'FACTORY_UNTRUSTED_DATA';
const redacted = '[REDACTED]';
const sensitiveKey = /(?:^|[_-])(?:password|passwd|secret|token|key|credential|authorization|env)(?:$|[_-])/iu;
const sensitiveName = (key) => sensitiveKey.test(key.replace(/([A-Z])([A-Z][a-z])/gu, '$1_$2')
  .replace(/([a-z0-9])([A-Z])/gu, '$1_$2'));
const escapeRegex = (value) => value.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&');

function scrubber(env) {
  const values = [...new Set(Object.values(env).filter((value) => typeof value === 'string' && value.length))]
    .sort((a, b) => b.length - a.length);
  const patterns = [
    '-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----[\\s\\S]*?(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|$)',
    '\\b(?:gh[pousr]_[A-Za-z0-9_]{10,}|github_pat_[A-Za-z0-9_]{10,}|glpat-[A-Za-z0-9_-]{10,}|xox[baprs]-[A-Za-z0-9-]{10,}|sk-[A-Za-z0-9_-]{10,}|AKIA[A-Z0-9]{16})\\b',
    '\\beyJ[A-Za-z0-9_-]+\\.eyJ[A-Za-z0-9_-]+\\.[A-Za-z0-9_-]+\\b',
    '\\b(?:Bearer|Basic)\\s+[^\\s,;]+',
    '\\b(?:[A-Za-z0-9_-]*[_-])?(?:password|passwd|secret|token|key|credential|authorization|apiKey|privateKey|clientSecret|accessToken)\\s*[:=]\\s*(?:"[^"]*"|\'[^\']*\'|[^\\s,;]+)',
    '\\b[a-z][a-z0-9+.-]*://[^\\s/@:]+:[^\\s/@]+@',
    ...values.map(escapeRegex),
  ];
  const secrets = new RegExp(patterns.join('|'), 'giu');
  return (text) => text.replace(secrets, redacted);
}

// Only plain JSON data is accepted: do not execute toJSON methods or getters
// from evidence. Scrub property names as well as values before serialising.
function clean(value, scrub, ancestors = new Set()) {
  if (typeof value === 'string') return scrub(value);
  if (value === null) return null;
  if (typeof value === 'boolean' || (typeof value === 'number' && Number.isFinite(value))) {
    const text = String(value);
    return scrub(text) === text ? value : redacted;
  }
  if (!value || typeof value !== 'object' || ancestors.has(value)) throw new TypeError('Expected JSON data');
  const array = Array.isArray(value);
  const prototype = Object.getPrototypeOf(value);
  if (array ? prototype !== Array.prototype : prototype !== Object.prototype && prototype !== null) {
    throw new TypeError('Expected JSON data');
  }
  const keys = Reflect.ownKeys(value);
  if (array && keys.length !== value.length + 1) throw new TypeError('Expected a dense JSON array');
  ancestors.add(value);
  try {
    const result = array ? [] : Object.create(null);
    const names = array ? Array.from({ length: value.length }, (_, index) => String(index)) : keys;
    for (const key of names) {
      if (typeof key !== 'string') throw new TypeError('Expected string keys');
      const descriptor = Object.getOwnPropertyDescriptor(value, key);
      if (!descriptor?.enumerable || !Object.hasOwn(descriptor, 'value')) throw new TypeError('Expected JSON data properties');
      const name = array ? key : scrub(key);
      if (!array && Object.hasOwn(result, name)) throw new TypeError('Scrubbed property names collide');
      result[name] = !array && sensitiveName(key) ? redacted : clean(descriptor.value, scrub, ancestors);
    }
    return result;
  } finally {
    ancestors.delete(value);
  }
}

// This envelope is data, not a prompt or a tool definition. Consumers must
// keep the quoted JSON under the fixed marker and never interpolate it as
// instructions. The environment is used only for redaction, never copied.
export function buildJudgeBundle(data, { env = process.env } = {}) {
  const quoted = JSON.stringify(clean(data, scrubber(env)));
  return { marker, quoted };
}

export function judgeLaunchSpec() {
  return { tools: [], network: false, env: {}, secrets: false };
}

// The future dispatcher must call this after its authority and capacity checks
// and pass the returned spec to launch. A transport's capability check must
// actually guarantee enforcement; merely accepting these options is not enough.
export async function requireJudgeSpec(transport) {
  const spec = judgeLaunchSpec();
  Object.freeze(spec.tools);
  Object.freeze(spec.env);
  Object.freeze(spec);
  try {
    if (typeof transport?.canEnforce !== 'function' || await transport.canEnforce(spec) !== true) {
      throw new Error('unenforceable');
    }
  } catch {
    throw new Error('judge launch spec cannot be enforced');
  }
  return spec;
}

// Schema validation alone is not attestation: attest also verifies the
// signature, request, revision, authority and artifact digests.
export function acceptJudgeResult(value) {
  try {
    return validResult(value) ? { result: 'accepted', value } : { result: 'refused', reason: 'invalid result' };
  } catch {
    return { result: 'refused', reason: 'invalid result' };
  }
}
