#!/usr/bin/env node
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkLiveness, main } from './check-factory-liveness.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const workflow = fs.readFileSync(path.resolve(root, '.github/workflows/factory-liveness.yml'), 'utf8');
const at = Date.parse('2026-12-09T12:00:00Z');
const sha = 'a'.repeat(40);
const heartbeat = (age, state = 'success') => ({
  context: 'factory/conductor', state, created_at: new Date(at - age).toISOString(),
});
const ok = (data) => ({ status: 0, stdout: JSON.stringify(data) });

function fixture(pages) {
  const calls = [];
  const run = (cmd, args, options) => {
    calls.push({ cmd, args, options });
    return calls.length === 1 ? ok({ sha }) : ok(pages);
  };
  return { calls, run, repo: 'owner/repo', now: () => at };
}

// Parse only the mapping and sequence subset used by this workflow. Reject
// unsupported YAML rather than silently treating it as a valid workflow.
function parseWorkflow(text) {
  const lines = [];
  for (const raw of text.split(/\r?\n/u)) {
    if (!raw.trim() || /^\s*#/u.test(raw)) continue;
    assert.ok(!raw.includes('\t'), 'tabs are not allowed');
    const indent = raw.match(/^ */u)[0].length;
    assert.equal(indent % 2, 0, 'indent must use pairs of spaces');
    let content = raw.slice(indent).replace(/\s+#.*$/u, '').trimEnd();
    if (content.startsWith('- ')) {
      lines.push({ indent, content: '-' });
      content = content.slice(2);
      lines.push({ indent: indent + 2, content });
    } else lines.push({ indent, content });
  }
  let index = 0;
  function block(indent) {
    assert.equal(lines[index]?.indent, indent, 'unexpected indentation');
    const array = lines[index].content === '-';
    const value = array ? [] : {};
    while (index < lines.length && lines[index].indent === indent) {
      const line = lines[index++];
      if (array) {
        assert.equal(line.content, '-', 'mixed mapping and sequence');
        value.push(block(indent + 2));
      } else {
        const match = /^([A-Za-z0-9_-]+):(?: (.*))?$/u.exec(line.content);
        assert.ok(match, `invalid mapping: ${line.content}`);
        const [, key, raw] = match;
        assert.ok(!Object.hasOwn(value, key), `duplicate key: ${key}`);
        if (raw === undefined) value[key] = block(indent + 2);
        else if (/^'[^']*'$/u.test(raw)) value[key] = raw.slice(1, -1);
        else {
          assert.ok(!/^[\[\]{}&*!|>'"]/u.test(raw), 'unsupported YAML scalar');
          value[key] = raw === 'true' ? true : raw === 'false' ? false : /^\d+$/u.test(raw) ? Number(raw) : raw;
        }
      }
    }
    return value;
  }
  const result = block(0);
  assert.equal(index, lines.length, 'unexpected indentation or trailing content');
  return result;
}

const keys = (object, expected) => assert.deepEqual(Object.keys(object).sort(), [...expected].sort());

function validCron(cron) {
  if (typeof cron !== 'string') return false;
  const fields = cron.trim().split(/\s+/u);
  const bounds = [[0, 59], [0, 23], [1, 31], [1, 12], [0, 6]];
  return fields.length === 5 && fields.every((field, i) => field === '*' ||
    field.split(',').every((part) => /^\d+$/u.test(part) && Number(part) >= bounds[i][0] && Number(part) <= bounds[i][1]));
}

function validateWorkflow(text) {
  const parsed = parseWorkflow(text);
  keys(parsed, ['name', 'on', 'permissions', 'jobs']);
  assert.equal(typeof parsed.name, 'string');
  keys(parsed.on, ['schedule']);
  assert.ok(Array.isArray(parsed.on.schedule) && parsed.on.schedule.length > 0);
  for (const schedule of parsed.on.schedule) {
    keys(schedule, ['cron']);
    assert.ok(validCron(schedule.cron), 'invalid schedule');
  }
  keys(parsed.permissions, ['contents', 'statuses']);
  assert.deepEqual(parsed.permissions, { contents: 'read', statuses: 'read' });
  keys(parsed.jobs, ['liveness']);
  const job = parsed.jobs.liveness;
  keys(job, ['runs-on', 'timeout-minutes', 'steps']);
  assert.equal(job['runs-on'], 'ubuntu-24.04');
  assert.ok(Number.isInteger(job['timeout-minutes']) && job['timeout-minutes'] > 0);
  assert.equal(job.steps.length, 2);
  const [checkout, check] = job.steps;
  keys(checkout, ['uses', 'with']);
  assert.match(checkout.uses, /^actions\/checkout@[a-f0-9]{40}$/u);
  keys(checkout.with, ['ref', 'persist-credentials']);
  assert.deepEqual(checkout.with, { ref: 'develop', 'persist-credentials': false });
  keys(check, ['name', 'env', 'run']);
  keys(check.env, ['GH_TOKEN']);
  assert.equal(check.env.GH_TOKEN, '${{ github.token }}');
  assert.equal(check.run, 'node tools/ci/check-factory-liveness.mjs');
  assert.doesNotMatch(text, /\bsecrets\b|\b(?:claude|openai|anthropic|copilot)\b/iu);
  return parsed;
}

test('fresh-ok', () => {
  const f = fixture([[{ context: 'other' }, heartbeat(60_000)]]);
  assert.deepEqual(checkLiveness(f), { result: 'ok', reason: 'factory/conductor is fresh (60s)', ageSeconds: 60 });
  assert.deepEqual(f.calls.map(({ cmd, args }) => [cmd, args]), [
    ['gh', ['api', 'repos/owner/repo/commits/develop']],
    ['gh', ['api', `repos/owner/repo/commits/${sha}/statuses?per_page=100`, '--paginate', '--slurp']],
  ]);
  assert.ok(f.calls.every(({ options }) => options.windowsHide && options.timeout === 30000));
  assert.equal(checkLiveness(fixture([[heartbeat(2 * 60 * 60 * 1000)]])).result, 'ok');
  assert.equal(checkLiveness(fixture([[heartbeat(0), heartbeat(3 * 60 * 60 * 1000)]])).result, 'ok');
  assert.equal(main({ ...fixture([[heartbeat(0)]]), out: () => assert.ok(true) }), 0);
});

test('older-than-2h-fails', () => {
  const old = 2 * 60 * 60 * 1000 + 1;
  const result = checkLiveness(fixture([[{ context: 'other' }], [heartbeat(old), heartbeat(0)]]));
  assert.equal(result.result, 'stale');
  assert.match(result.reason, /older than 2 hours/u);
  const messages = [];
  assert.equal(main({ ...fixture([[heartbeat(old)]]), error: (message) => messages.push(message) }), 1);
  assert.match(messages[0], /stale.*older than 2 hours/u);
  assert.equal(checkLiveness(fixture([[heartbeat(0, 'failure')]])).result, 'failure');
  assert.equal(checkLiveness(fixture([[heartbeat(0, 'pending')]])).result, 'failure');
});

test('missing-status-fails-with-reason', () => {
  const messages = [];
  const result = checkLiveness(fixture([[{ context: 'other' }], []]));
  assert.equal(result.result, 'missing');
  assert.match(result.reason, /factory\/conductor status missing on develop head/u);
  assert.equal(main({ ...fixture([[]]), error: (message) => messages.push(message) }), 1);
  assert.match(messages[0], /missing/u);
});

test('api-error-is-unknown-not-ok', () => {
  const output = [];
  const broken = { repo: 'owner/repo', now: () => at, run: () => ({ status: 1, stderr: 'secret content' }) };
  assert.equal(checkLiveness(broken).result, 'unknown');
  assert.equal(main({ ...broken, error: (message) => output.push(message) }), 1);
  assert.match(output[0], /unknown.*develop head/u);
  assert.doesNotMatch(output[0], /secret content/u);
  const response = fixture(null);
  assert.equal(checkLiveness(response).result, 'unknown');
  let calls = 0;
  assert.match(checkLiveness({ ...fixture([[]]), run: () => ++calls === 1 ? ok({ sha }) : { status: 1 } }).reason, /statuses/u);
  assert.equal(checkLiveness({ ...fixture([[]]), run: () => ok({ sha: 'bad' }) }).result, 'unknown');
  assert.equal(checkLiveness({ ...fixture([[]]), run: () => ({ status: 0, stdout: '{' }) }).result, 'unknown');
  assert.equal(checkLiveness(fixture([[{ ...heartbeat(0), created_at: 'invalid' }]])).result, 'unknown');
  assert.equal(checkLiveness(fixture([[heartbeat(0, 'invalid')]])).result, 'unknown');
  assert.equal(checkLiveness(fixture([[heartbeat(-1000)]])).result, 'unknown');
  assert.equal(checkLiveness(fixture([[null]])).result, 'unknown');
  assert.equal(checkLiveness({ ...fixture([[]]), repo: 'bad/../repo' }).result, 'unknown');
  assert.equal(checkLiveness({ ...fixture([[]]), repo: 'owner/..' }).result, 'unknown');
  assert.equal(checkLiveness({ ...fixture([[]]), now: () => NaN }).result, 'unknown');
  assert.equal(checkLiveness({ ...fixture([[]]), now: () => { throw new Error('unavailable'); } }).result, 'unknown');
  assert.equal(checkLiveness({ ...fixture([[]]), run: () => { throw new Error('unavailable'); } }).result, 'unknown');
});

test('workflow-has-schedule', () => {
  const parsed = validateWorkflow(workflow);
  assert.ok(parsed.on.schedule.some(({ cron }) => validCron(cron)));
  assert.throws(() => validateWorkflow(workflow.replace("'17,47 * * * *'", "'99 * * * *'")));
  assert.throws(() => validateWorkflow(workflow.replace('  schedule:', '  push:')));
});

test('workflow-permissions-read-only', () => {
  assert.deepEqual(validateWorkflow(workflow).permissions, { contents: 'read', statuses: 'read' });
  assert.throws(() => validateWorkflow(workflow.replace('statuses: read', 'statuses: write')));
  assert.throws(() => validateWorkflow(workflow.replace('statuses: read', 'statuses: read\n  actions: read')));
  assert.throws(() => validateWorkflow(workflow.replace('github.token', 'secrets.TOKEN')));
});

test('workflow-calls-check-script', () => {
  const { jobs } = validateWorkflow(workflow);
  assert.equal(jobs.liveness.steps[1].run, 'node tools/ci/check-factory-liveness.mjs');
  assert.throws(() => validateWorkflow(workflow.replace('node tools/ci/check-factory-liveness.mjs', 'echo ok')));
  assert.throws(() => validateWorkflow(workflow.replace('node tools/ci/check-factory-liveness.mjs', 'claude run')));
  assert.throws(() => validateWorkflow(workflow.replace('ref: develop', 'ref: master')));
});

test('workflow-yaml-keys-valid', () => {
  const parsed = validateWorkflow(workflow);
  assert.deepEqual(Object.keys(parsed.jobs), ['liveness']);
  assert.throws(() => validateWorkflow(workflow.replace('  liveness:', '  liveness:\n    permissions:\n      statuses: write')));
  assert.throws(() => validateWorkflow(workflow.replace('jobs:', 'jobs:\n  extra:\n    runs-on: ubuntu-24.04')));
  assert.throws(() => validateWorkflow(workflow.replace('  contents: read', '  contents: read\n  contents: read')));
  assert.throws(() => validateWorkflow(workflow.replace('    - cron:', '     - cron:')));
});
