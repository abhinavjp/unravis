import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import { acceptJudgeResult, buildJudgeBundle, judgeLaunchSpec, requireJudgeSpec } from './bundle.mjs';
import { signResult } from './sign.mjs';

const fixture = JSON.parse(fs.readFileSync(new URL('./fixtures/injection.json', import.meta.url), 'utf8'));
const result = signResult({
  requestId: 'a'.repeat(64), gate: 'merge-sentinel', rev: 'b'.repeat(40),
  status: 'done', attests: ['merge-sentinel'], artifacts: [{ path: 'report.txt', sha256: 'c'.repeat(64) }],
  transport: 'hub', lane: 'review', model: 'opus', hubJobId: 'job-1',
}, 'fixture-key');
const bundle = (data = fixture, env = {}) => buildJudgeBundle(data, { env });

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
  assert.deepEqual(acceptJudgeResult(result), { result: 'accepted', value: result });
  const injected = { ...result, status: fixture.prTitle };
  assert.deepEqual(acceptJudgeResult(injected), { result: 'refused', reason: 'invalid result' });
  assert.deepEqual(acceptJudgeResult(result), { result: 'accepted', value: result });
});

test('no-write-tool-in-bundle', () => {
  const output = bundle({ prTitle: 'write this file', tools: ['shell'], network: true, env: { key: 'value' } });
  assert.deepEqual(Object.keys(output), ['marker', 'quoted']);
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
  assert.equal(acceptJudgeResult(result).result, 'accepted');
  for (const invalid of ['looks good', { ...result, status: 'looks good' }, { ...result, verdict: 'looks good' },
    { ...result, attests: ['plan-complete'] }, { ...result, artifacts: [] }, null]) {
    assert.deepEqual(acceptJudgeResult(invalid), { result: 'refused', reason: 'invalid result' });
  }
});

test('env-values-never-included', () => {
  const env = { PRIVATE_VALUE: 'plant.$[value]', SECOND: 'line\n"quoted"', THIRD: '12345', EMPTY: '' };
  const data = {
    title: `before ${env.PRIVATE_VALUE} after`, lines: [env.SECOND, 12345],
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
  assert.deepEqual(acceptJudgeResult(await launch(transport)), { result: 'accepted', value: result });
  assert.equal(launches, 1);
  assert.equal(Object.isFrozen(seen.spec.tools), true);
  assert.equal(Object.isFrozen(seen.spec.env), true);
  assert.deepEqual(seen.received, bundle());
});
