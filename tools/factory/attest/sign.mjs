import { createHmac } from 'node:crypto';

function encode(value, omitHmac = false) {
  if (value === null || typeof value === 'string' || typeof value === 'boolean') return JSON.stringify(value);
  if (typeof value === 'number' && Number.isFinite(value) && (!Number.isInteger(value) || Number.isSafeInteger(value))) {
    return JSON.stringify(value);
  }
  const property = (key) => {
    const descriptor = Object.getOwnPropertyDescriptor(value, key);
    if (!descriptor?.enumerable || !Object.hasOwn(descriptor, 'value')) throw new TypeError('Expected JSON data properties');
    return encode(descriptor.value);
  };
  if (Array.isArray(value) && Object.getPrototypeOf(value) === Array.prototype) {
    if (Reflect.ownKeys(value).length !== value.length + 1) throw new TypeError('Expected a dense JSON array');
    return `[${Array.from({ length: value.length }, (_, index) => property(index)).join(',')}]`;
  }
  if (value && typeof value === 'object' &&
      (Object.getPrototypeOf(value) === Object.prototype || Object.getPrototypeOf(value) === null)) {
    const keys = Reflect.ownKeys(value).filter((key) => !omitHmac || key !== 'hmac');
    if (keys.some((key) => typeof key !== 'string')) throw new TypeError('Expected string keys');
    return `{${keys.sort().map((key) => `${JSON.stringify(key)}:${property(key)}`).join(',')}}`;
  }
  throw new TypeError('Expected JSON values');
}

// Only the top-level signature is excluded; nested fields remain authenticated.
export function canonicalJson(obj) {
  return encode(obj, true);
}

// The store's sign method can be supplied instead of exporting its key.
export function signResult(result, key) {
  if (!result || typeof result !== 'object' || Array.isArray(result)) throw new TypeError('Expected a result object');
  if (typeof key !== 'function' && (!Buffer.isBuffer(key) || key.length !== 32)) throw new TypeError('Expected a 32-byte key Buffer');
  const payload = canonicalJson(result);
  const hmac = typeof key === 'function' ? key(result) : createHmac('sha256', key).update(payload, 'utf8').digest('hex');
  if (typeof hmac !== 'string' || !/^[a-f0-9]{64}$/u.test(hmac)) throw new TypeError('Invalid result signature');
  return { ...result, hmac };
}
