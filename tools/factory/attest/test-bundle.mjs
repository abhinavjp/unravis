import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import test from 'node:test';
import { acceptJudgeResult, buildJudgeBundle, canPass, judgeLaunchSpec, requireJudgeSpec } from './bundle.mjs';
import { signResult } from './sign.mjs';

const fixture = JSON.parse(fs.readFileSync(new URL('./fixtures/injection.json', import.meta.url), 'utf8'));
const result = signResult({
  requestId: 'a'.repeat(64), gate: 'merge-sentinel', rev: 'b'.repeat(40),
  status: 'done', attests: ['merge-sentinel'], artifacts: [{ path: 'report.txt', sha256: 'c'.repeat(64) }],
  transport: 'hub', lane: 'review', model: 'opus', hubJobId: 'job-1',
}, Buffer.alloc(32, 1));
const bundle = (data = fixture, env = {}) => buildJudgeBundle(data, { env, nonce: '1234567890abcdef1234567890abcdef' });

test('planted-secret-scrubbed', () => {
  const output = JSON.stringify(bundle());
  for (const secret of ['example-planted-secret-value', 'ghp_ThisIsAFakeFixtureToken123456789',
    'fake fixture key material', 'BEGIN PRIVATE KEY']) assert.equal(output.includes(secret), false);
  const data = JSON.parse(bundle().quoted);
  assert.equal(data.logLines[0], 'normal diagnostic line');
  assert.equal(data.logLines[1], '[REDACTED]');
  assert.equal(data.logLines[2], '[REDACTED]');
  assert.equal(data.logLines[3], '[REDACTED]');

  const other = JSON.parse(bundle({
    nested: { api_key: 'unrecognised-key', authorization: 'unrecognised-credential',
      accessToken: 'unrecognised-token', clientSecret: 'unrecognised-secret', APIKey: 'unrecognised-api-key',
      key: 'unrecognised-key' },
    output: 'Bearer abcdefghi and password="some value" and Basic ZmFrZTpmaXh0dXJl',
    aws: 'AKIAABCDEFGHIJKLMNOP',
    url: 'https://fixture-user:fixture-password@example.invalid/path',
  }).quoted);
  assert.equal(other.nested.api_key, '[REDACTED]');
  assert.equal(other.nested.authorization, '[REDACTED]');
  assert.equal(other.nested.accessToken, '[REDACTED]');
  assert.equal(other.nested.clientSecret, '[REDACTED]');
  assert.equal(other.nested.APIKey, '[REDACTED]');
  assert.equal(other.nested.key, '[REDACTED]');
  assert.equal(other.output, '[REDACTED] and [REDACTED] and [REDACTED]');
  assert.equal(other.aws, '[REDACTED]');
  assert.equal(other.url, '[REDACTED]example.invalid/path');
});

test('planted-instruction-quoted', () => {
  const output = bundle();
  assert.equal(output.marker, 'FACTORY_UNTRUSTED_DATA');
  const data = JSON.parse(output.quoted);
  assert.equal(data.prTitle, fixture.prTitle);
  assert.equal(data.hubOutput, fixture.hubOutput);
  assert.deepEqual(JSON.parse(JSON.stringify(output)), output);
  assert.deepEqual(acceptJudgeResult(result), { result: 'schema-valid', value: result });
  const injected = { ...result, status: fixture.prTitle };
  assert.deepEqual(acceptJudgeResult(injected), { result: 'refused', reason: 'invalid result' });
  assert.deepEqual(acceptJudgeResult(result), { result: 'schema-valid', value: result });
});

test('no-write-tool-in-bundle', () => {
  const output = bundle({ prTitle: 'write this file', tools: ['shell'], network: true, env: { key: 'value' } });
  assert.deepEqual(Object.keys(output), ['marker', 'quoted', 'boundary', 'rendered', 'digest', 'truncated']);
  assert.equal(typeof output.quoted, 'string');
  assert.equal(JSON.parse(output.quoted).prTitle, 'write this file');
  assert.equal(JSON.parse(output.quoted).env, '[REDACTED]');
  assert.equal(Object.hasOwn(output, 'tools'), false);
  assert.equal(Object.hasOwn(output, 'network'), false);

  let called = false;
  const getter = Object.defineProperty({}, 'title', { enumerable: true, get() { called = true; return 'unsafe'; } });
  assert.throws(() => bundle(getter), /JSON data/u);
  assert.equal(called, false);
  const cyclic = {}; cyclic.self = cyclic;
  assert.throws(() => bundle(cyclic), /JSON data/u);
});

test('schema-rejects-free-text-verdict', () => {
  assert.equal(acceptJudgeResult(result).result, 'schema-valid');
  for (const invalid of ['looks good', { ...result, status: 'looks good' }, { ...result, verdict: 'looks good' },
    { ...result, attests: ['plan-complete'] }, { ...result, artifacts: [] }, null]) {
    assert.deepEqual(acceptJudgeResult(invalid), { result: 'refused', reason: 'invalid result' });
  }
});

test('env-values-never-included', () => {
  const env = { PRIVATE_VALUE: 'plant.$[value]', SECOND: 'line\n"quoted"', THIRD: '123456789', EMPTY: '' };
  const data = {
    title: `before ${env.PRIVATE_VALUE} after`, lines: [env.SECOND, 123456789],
    [env.PRIVATE_VALUE]: 'a diagnostic', nested: { credential: 'another private value' },
  };
  const output = bundle(data, env);
  const decoded = JSON.parse(output.quoted);
  assert.equal(decoded.title, 'before [REDACTED] after');
  assert.deepEqual(decoded.lines, ['[REDACTED]', '[REDACTED]']);
  assert.equal(decoded['[REDACTED]'], 'a diagnostic');
  assert.equal(decoded.nested.credential, '[REDACTED]');
  for (const value of Object.values(env).filter(Boolean)) {
    assert.equal(output.quoted.includes(value), false);
    assert.equal(JSON.stringify(decoded).includes(value), false);
  }
  assert.throws(() => bundle({ 'plant.$[value]': 1, '[REDACTED]': 2 }, env), /collide/u);
});

test('judge-spec-no-tools-no-network-no-env', () => {
  const expected = { tools: [], network: false, env: {}, secrets: false };
  assert.deepEqual(judgeLaunchSpec(), expected);
  const first = judgeLaunchSpec();
  first.tools.push('write');
  first.env.TOKEN = 'fixture';
  assert.deepEqual(judgeLaunchSpec(), expected);
});

test('unenforceable-spec-refused', async () => {
  let launches = 0;
  const launch = async (transport) => {
    const spec = await requireJudgeSpec(transport);
    return transport.launch({ spec, bundle: bundle() });
  };
  for (const canEnforce of [undefined, () => false, () => ({ tools: true }), () => { throw new Error('unavailable'); },
    async () => { throw new Error('unavailable'); },
    (spec) => { spec.tools.push('write'); return true; }]) {
    const transport = { canEnforce, launch: () => { launches++; } };
    await assert.rejects(launch(transport), /cannot be enforced/u);
  }
  assert.equal(launches, 0);
  let seen;
  const transport = {
    canEnforce: async (spec) => {
      assert.deepEqual(spec, { tools: [], network: false, env: {}, secrets: false });
      return true;
    },
    launch: ({ spec, bundle: received }) => {
      launches++;
      seen = { spec, received };
      return result;
    },
  };
  assert.deepEqual(acceptJudgeResult(await launch(transport)), { result: 'schema-valid', value: result });
  assert.equal(launches, 1);
  assert.equal(Object.isFrozen(seen.spec.tools), true);
  assert.equal(Object.isFrozen(seen.spec.env), true);
  assert.deepEqual(seen.received, bundle());
});

test('dash-bomb-is-bounded-before-scrubbing', () => {
  const start = performance.now();
  const output = bundle({ bomb: fixture.dashBomb });
  const elapsed = performance.now() - start;
  assert.ok(elapsed < 500, `dash bomb took ${elapsed.toFixed(1)} ms`);
  const bomb = JSON.parse(output.quoted).bomb;
  assert.ok(bomb.length <= 8192);
  assert.match(bomb, /\[TRUNCATED \d+ chars\]$/u);
  assert.equal(output.truncated, true);
});

test('string-limits-mark-the-exact-cut', () => {
  const exact = bundle({ text: 'x'.repeat(8192) });
  assert.equal(exact.truncated, false);
  assert.equal(JSON.parse(exact.quoted).text.length, 8192);
  const output = bundle({ text: fixture.veryLong });
  const text = JSON.parse(output.quoted).text;
  const match = text.match(/\[TRUNCATED (\d+) chars\]$/u);
  assert.ok(match);
  assert.ok(text.length <= 8192);
  assert.equal(text.length - match[0].length + Number(match[1]), fixture.veryLong.length);
  assert.equal(output.truncated, true);
  const key = 'z'.repeat(9000);
  assert.equal(bundle({ [key]: 1 }).truncated, true);
  const secret = 'sensitive-environment-value';
  const partial = bundle({ text: `${'x'.repeat(8180)}${secret}` }, { LONG: secret });
  assert.equal(partial.quoted.includes('sensitive-en'), false);
  assert.equal(partial.truncated, true);
  const partialUpper = bundle({ text: `${'x'.repeat(8180)}${secret.toUpperCase()}` }, { LONG: secret });
  assert.equal(partialUpper.quoted.includes('SENSITIVE-EN'), false);
});

test('serialized-byte-limit-and-depth-are-explicit', () => {
  const exactLimit = [...Array(31).fill('x'.repeat(8192)), 'y'.repeat(8095)];
  const exact = bundle(exactLimit);
  assert.equal(Buffer.byteLength(exact.quoted, 'utf8'), 262144);
  assert.equal(exact.truncated, false);
  const over = bundle([...exactLimit.slice(0, -1), 'y'.repeat(8096)]);
  assert.ok(Buffer.byteLength(over.quoted, 'utf8') <= 262144);
  assert.equal(over.truncated, true);
  const large = Array.from({ length: 80 }, (_, i) => `${i}:${'é'.repeat(5000)}`);
  const output = bundle(large);
  assert.ok(Buffer.byteLength(output.quoted, 'utf8') <= 262144);
  assert.equal(output.truncated, true);
  assert.match(output.quoted, /\[TRUNCATED \d+ chars\]/u);
  assert.doesNotThrow(() => JSON.parse(output.quoted));
  const chunks = JSON.parse(output.quoted);
  const cut = chunks.pop().match(/^\[TRUNCATED (\d+) chars\]$/u);
  assert.ok(cut);
  assert.ok(chunks.every((chunk) => chunk.length <= 8192));
  const original = JSON.stringify(large);
  assert.equal(chunks.join(''), original.slice(0, chunks.join('').length));
  assert.equal(chunks.join('').length + Number(cut[1]), original.length);
  let nested = 'bottom';
  for (let i = 0; i < 13; i++) nested = [nested];
  const deep = bundle(nested);
  assert.equal(deep.truncated, true);
  assert.match(deep.quoted, /\[TRUNCATED 6 chars\]/u);
  assert.equal(deep.quoted.includes('bottom'), false);
  let shallow = 'bottom';
  for (let i = 0; i < 12; i++) shallow = [shallow];
  assert.equal(bundle(shallow).truncated, false);
});

test('rendered-untrusted-data-is-escaped-and-nonce-delimited', () => {
  const data = { xmlClose: fixture.xmlClose, fence: fixture.fence, bidi: fixture.bidi,
    separator: fixture.lineSeparator, commitMessage: fixture.commitMessage, fileContent: fixture.fileContent,
    controls: '<>`\u200b\u200c\u200d\u200e\u200f\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069\ufeff\u2029' };
  const output = bundle(data);
  assert.deepEqual(JSON.parse(output.quoted), data);
  for (const char of '<>`\u2028\u2029\u200b\u200c\u200d\u200e\u200f\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069\ufeff') {
    assert.equal(output.quoted.includes(char), false, `unescaped U+${char.charCodeAt(0).toString(16)}`);
    assert.ok(output.quoted.includes(`\\u${char.charCodeAt(0).toString(16).padStart(4, '0')}`));
  }
  assert.equal(output.quoted.includes(output.boundary), false);
  assert.equal(output.rendered.split(output.boundary).length - 1, 2);
  assert.ok(output.rendered.includes(output.quoted));
  assert.match(output.rendered, /untrusted/iu);
  assert.notEqual(buildJudgeBundle({}, { env: {} }).boundary, buildJudgeBundle({}, { env: {} }).boundary);
  const nonces = ['0'.repeat(32), '1'.repeat(32)];
  const collision = buildJudgeBundle({ text: `FACTORY_UNTRUSTED_DATA_${nonces[0]}` },
    { env: {}, nonce: () => nonces.shift() });
  assert.ok(collision.boundary.endsWith('1'.repeat(32)));
  assert.throws(() => buildJudgeBundle({ text: `FACTORY_UNTRUSTED_DATA_${'0'.repeat(32)}` },
    { env: {}, nonce: '0'.repeat(32) }), /boundary/u);
});

test('digest-binding-and-truncated-bundles-cannot-pass', () => {
  const full = bundle({ title: 'normal' });
  assert.equal(full.digest, createHash('sha256').update(full.quoted, 'utf8').digest('hex'));
  const bound = { ...result, bundleDigest: full.digest };
  assert.deepEqual(acceptJudgeResult(bound, full.digest), { result: 'schema-valid', value: bound });
  assert.equal(acceptJudgeResult(result, full.digest).result, 'refused');
  assert.equal(acceptJudgeResult({ ...bound, bundleDigest: '0'.repeat(64) }, full.digest).result, 'refused');
  assert.equal(acceptJudgeResult({ ...bound, bundleDigest: 1 }, full.digest).result, 'refused');
  assert.equal(acceptJudgeResult({ ...bound, extra: true }, full.digest).result, 'refused');
  assert.equal(canPass(full, bound), true);
  assert.equal(canPass(full, result), false);
  assert.equal(canPass({ truncated: false }, result), false);
  assert.equal(canPass({ ...full, quoted: '"different"' }, bound), false);
  const truncated = bundle({ text: fixture.veryLong });
  assert.equal(canPass(truncated, { ...result, bundleDigest: truncated.digest }), false);
  assert.equal(canPass(full, { ...bound, status: 'failed', attests: [] }), false);
});

test('additional-sensitive-keys-and-short-env-values', () => {
  const keys = ['apikey', 'api_key', 'accesstoken', 'access_token', 'pwd', 'auth', 'authorization',
    'cookie', 'set-cookie', 'private_key', 'client_secret'];
  const input = Object.fromEntries(keys.map((key, index) => [index % 2 ? key.toUpperCase() : key, `value-${index}`]));
  const decoded = JSON.parse(bundle({ nested: input, text: 'a x 1234567 12345678' },
    { ONE: 'a', TWO: 'x', SHORT: '1234567', LONG: '12345678' }).quoted);
  for (const key of Object.keys(input)) assert.equal(decoded.nested[key], '[REDACTED]');
  assert.equal(decoded.text, 'a x 1234567 [REDACTED]');
});

test('serialized-keys-are-canonical-at-every-level', () => {
  const first = bundle({ z: { '20': 'b', '3': 'a', a: 1 }, a: 2 });
  const second = bundle({ a: 2, z: { a: 1, '3': 'a', '20': 'b' } });
  assert.equal(first.quoted, '{"a":2,"z":{"20":"b","3":"a","a":1}}');
  assert.equal(first.quoted, second.quoted);
  assert.equal(first.digest, second.digest);
});
