import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { main } from './hub-job.mjs';

async function run(args, handler, credentials = 'CLOUD_HUB_URL=https://hub.invalid\nCLOUD_HUB_TOKEN=secret-token\n') {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'hub-test-'));
  const env = path.join(dir, 'hub.env');
  if (credentials !== null) fs.writeFileSync(env, credentials);
  const old = { argv: process.argv, fetch: globalThis.fetch, env: process.env.HUB_ENV, log: console.log, error: console.error, exit: process.exitCode };
  const output = [];
  const calls = [];
  try {
    process.argv = ['node', 'hub-job.mjs', ...args.map((a) => a === '$DIR' ? dir : a)];
    process.env.HUB_ENV = env;
    process.exitCode = 0;
    console.log = (...a) => output.push(a.join(' '));
    console.error = (...a) => output.push(a.join(' '));
    globalThis.fetch = async (url, options) => { calls.push({ url, ...options }); return handler(url, options); };
    await main();
    return { output: output.join('\n'), calls, exit: process.exitCode, files: Object.fromEntries(fs.readdirSync(dir).filter((f) => f.startsWith('job-')).map((f) => [f, fs.readFileSync(path.join(dir, f), 'utf8')])) };
  } finally {
    process.argv = old.argv; globalThis.fetch = old.fetch; console.log = old.log; console.error = old.error; process.exitCode = old.exit;
    if (old.env === undefined) delete process.env.HUB_ENV; else process.env.HUB_ENV = old.env;
    fs.rmSync(dir, { recursive: true, force: true });
  }
}
const response = (body, status = 200) => new Response(typeof body === 'string' ? body : JSON.stringify(body), { status });
const done = (url) => response(url.endsWith('/api/jobs/42') ? { status: 'done' } : 'data');

test('trailer-added', async () => {
  const result = await run(['wait', '42', '--out', '$DIR'], done);
  assert.match(result.files['job-42.commit-message.txt'], /^Apply hub job 42\n\nHub-Job: 42\n$/);
  assert.equal(result.exit, 0);
});

test('no-token-in-output', async () => {
  const result = await run(['lanes'], () => response('secret-token', 400));
  assert.equal(result.exit, 1);
  assert.doesNotMatch(result.output, /secret-token/);
  assert.match(result.output, /\[redacted\]/);
});

test('submit-and-status-parity', async () => {
  const prompt = path.join(os.tmpdir(), `hub-prompt-${process.pid}.txt`);
  fs.writeFileSync(prompt, 'make a change');
  try {
    const submit = await run(['submit', '--lane', 'test', '--prompt-file', prompt, '--out', '$DIR'], () => response({ id: 42 }));
    assert.match(submit.output, /job 42 submitted on test/);
    assert.deepEqual(JSON.parse(submit.calls[0].body), { lane: 'test', prompt: 'make a change', repo: '', timeout: 2400, owner: 'claude-code' });
    assert.equal(submit.calls[0].headers.Authorization, 'Bearer secret-token');
    const waited = await run(['wait', '42', '--out', '$DIR'], done);
    assert.match(waited.output, /status done/);
    assert.deepEqual(waited.calls.map((c) => new URL(c.url).pathname), ['/api/jobs/42', '/api/jobs/42/result', '/api/jobs/42/patch', '/api/jobs/42/stderr']);
    assert.equal(waited.files['job-42.patch.diff'], 'data');
  } finally { fs.rmSync(prompt, { force: true }); }
});

test('missing-credentials-clear-error', async () => {
  const result = await run(['lanes'], () => { throw new Error('unexpected fetch'); }, null);
  assert.equal(result.exit, 1);
  assert.match(result.output, /credentials file not found/);
  assert.equal(result.calls.length, 0);
});
