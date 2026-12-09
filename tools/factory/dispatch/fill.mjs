import fs from 'node:fs';
import { buildJudgeBundle } from '../attest/bundle.mjs';

const kinds = new Set(['spec', 'plan', 'review', 'diagnosis', 'round-prep', 'implement', 'check']);
const name = /^[A-Za-z][A-Za-z0-9]*$/u;
const sha = /^[a-f0-9]{40}(?:[a-f0-9]{24})?$/u;
const itemName = /^[a-z0-9][a-z0-9-]*$/u;
const credentialName = /token|secret|password|passwd|pwd|api[_-]?key|auth|credential|cookie|private/iu;
const bindings = new Set(['actionKey', 'rev', 'item', 'packet', 'writeScope', 'proof', 'check', 'backlog']);
const maxFact = 8192;
const maxPrompt = 65536;

function plain(value) {
  return value && typeof value === 'object' && !Array.isArray(value) &&
    [Object.prototype, null].includes(Object.getPrototypeOf(value));
}

function property(value, key) {
  const descriptor = Object.getOwnPropertyDescriptor(value, key);
  if (!descriptor?.enumerable || !Object.hasOwn(descriptor, 'value')) throw new Error(`missing fact: ${key}`);
  return descriptor.value;
}

function present(value) {
  if (typeof value === 'string') return Boolean(value.trim());
  if (Array.isArray(value)) return value.length > 0;
  if (plain(value)) return Reflect.ownKeys(value).length > 0;
  return typeof value === 'boolean' || typeof value === 'number' && Number.isFinite(value);
}

const text = (value) => typeof value === 'string' && Boolean(value.trim());
const textList = (value) => Array.isArray(value) && value.length > 0 && value.every(text);

// Measure the original, not the scrubbed value, without invoking getters or
// toJSON. String facts use their own length; structured facts use JSON length.
function checkFactSize(value, key) {
  let size = 0;
  const ancestors = new Set();
  const add = (length) => {
    size += length;
    if (size > maxFact) throw new Error(`fact exceeds ${maxFact} characters: ${key}`);
  };
  function visit(current, top = false) {
    if (typeof current === 'string') {
      if (current.length > maxFact) add(current.length);
      else add(top ? current.length : JSON.stringify(current).length);
      return;
    }
    if (current === null || typeof current === 'boolean' ||
        typeof current === 'number' && Number.isFinite(current)) {
      add(JSON.stringify(current).length);
      return;
    }
    const array = Array.isArray(current);
    if (!current || typeof current !== 'object' || ancestors.has(current) ||
        (array ? Object.getPrototypeOf(current) !== Array.prototype : !plain(current))) {
      throw new TypeError('Expected JSON data');
    }
    const keys = Reflect.ownKeys(current);
    if (array && keys.length !== current.length + 1) throw new TypeError('Expected a dense JSON array');
    add(2 + Math.max(0, (array ? current.length : keys.length) - 1));
    ancestors.add(current);
    try {
      const names = array ? Array.from({ length: current.length }, (_, index) => String(index)) : keys;
      for (const name of names) {
        if (typeof name !== 'string') throw new TypeError('Expected string keys');
        const descriptor = Object.getOwnPropertyDescriptor(current, name);
        if (!descriptor?.enumerable || !Object.hasOwn(descriptor, 'value')) throw new TypeError('Expected JSON data properties');
        if (!array) {
          if (name.length > maxFact) add(name.length);
          else add(JSON.stringify(name).length + 1);
        }
        visit(descriptor.value);
      }
    } finally {
      ancestors.delete(current);
    }
  }
  visit(value, true);
}

// request is the dispatch store record: actionKey at the top level, all
// remaining facts in context. The first template line declares every fact it
// uses. Missing templates, malformed declarations and missing facts fail closed.
export function fillPrompt(kind, request, { env = process.env } = {}) {
  if (!kinds.has(kind)) throw new Error('unknown prompt kind');
  let template;
  try {
    template = fs.readFileSync(new URL(`../actions/${kind}.md`, import.meta.url), 'utf8');
  } catch {
    throw new Error(`prompt template unavailable: ${kind}`);
  }
  const header = /^<!-- factory-required: ([^\r\n]+) -->\r?\n/u.exec(template);
  const required = header?.[1].split(',').map((value) => value.trim()) ?? [];
  if (!required.length || required.some((value) => !name.test(value)) ||
      new Set(required).size !== required.length || !required.includes('actionKey') || !required.includes('rev')) {
    throw new Error('invalid prompt fact declaration');
  }
  const body = template.slice(header[0].length);
  const placeholders = [...body.matchAll(/\{\{([A-Za-z][A-Za-z0-9]*)\}\}/gu)].map((match) => match[1]);
  if (required.some((key) => !placeholders.includes(key)) ||
      placeholders.some((key) => !required.includes(key)) ||
      /\{\{|\}\}/u.test(body.replace(/\{\{[A-Za-z][A-Za-z0-9]*\}\}/gu, ''))) {
    throw new Error('invalid prompt placeholders');
  }
  if (!plain(request)) throw new Error('missing request facts');
  const context = property(request, 'context');
  if (!plain(context)) throw new Error('missing request context');
  const secrets = Object.fromEntries(Object.entries(env).filter(([key, value]) =>
    credentialName.test(key) && typeof value === 'string' && value.length >= 12));
  const values = new Map();
  for (const key of required) {
    const value = property(key === 'actionKey' ? request : context, key);
    if (!present(value)) throw new Error(`missing fact: ${key}`);
    checkFactSize(value, key);
    if (key === 'actionKey' && !text(value) ||
        key === 'rev' && (typeof value !== 'string' || !sha.test(value)) ||
        key === 'item' && (typeof value !== 'string' || !itemName.test(value)) ||
        key === 'packet' && (!text(value) || value.length > 260 || /[\u0000-\u001f\u007f-\u009f]/u.test(value))) {
      throw new Error(`invalid fact: ${key}`);
    }
    // Identifier syntax avoids free-text heuristics, but known environment
    // secrets must still be refused even if they happen to be valid slugs.
    if (key === 'item' && Object.values(secrets).some((secret) =>
      new RegExp(secret.replace(/[.*+?^${}()|[\]\\]/gu, '\\$&'), 'iu').test(value))) {
      throw new Error(`redacted fact: ${key}`);
    }
    const quoted = (key === 'item' ? JSON.stringify(value) : buildJudgeBundle(value, { env: secrets }).quoted)
      .replace(/\u2028/gu, '\\u2028').replace(/\u2029/gu, '\\u2029');
    const cleaned = JSON.parse(quoted);
    if (cleaned === '[REDACTED]') throw new Error(`redacted fact: ${key}`);
    if (key === 'item' && !text(cleaned) ||
        kind === 'implement' && key === 'writeScope' && !textList(cleaned) ||
        kind === 'implement' && key === 'proof' && !(text(cleaned) || textList(cleaned)) ||
        kind === 'check' && ['check', 'backlog'].includes(key) && !text(cleaned)) {
      throw new Error(`invalid fact: ${key}`);
    }
    // Redaction must not silently change an identity, scope or check to run.
    if (bindings.has(key) && JSON.stringify(cleaned) !== JSON.stringify(value)) {
      throw new Error(`redacted fact: ${key}`);
    }
    values.set(key, quoted);
  }
  const prompt = body.replace(/\{\{([A-Za-z][A-Za-z0-9]*)\}\}/gu, (_, key) => values.get(key));
  if (prompt.length > maxPrompt) throw new Error(`filled prompt exceeds ${maxPrompt} characters`);
  return prompt;
}
