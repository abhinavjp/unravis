#!/usr/bin/env node
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { checkLiveness, main } from './check-factory-liveness.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
const workflow = fs.readFileSync(path.resolve(root, '.github/workflows/factory-liveness.yml'), 'utf8');
const at = Date.parse('2026-12-09T12:00:00Z');
const sha = 'a'.repeat(40);
const hour = 60 * 60 * 1000;
const commit = (age, id = sha) => ({ sha: id, commit: { committer: { date: new Date(at - age).toISOString() } } });
const commitId = (index) => index.toString(16).padStart(40, '0');
const heartbeat = (age, state = 'success') => ({
  context: 'factory/conductor', state, created_at: new Date(at - age).toISOString(),
});
const ok = (data) => ({ status: 0, stdout: JSON.stringify(data) });

function fixture(pages, commits = [commit(60_000)], statuses = {}) {
  const calls = [];
  // A straight line of commits, unless the test gives the parents itself.
  if (Array.isArray(commits)) commits = commits.map((c, i) => ({ parents: commits[i + 1] ? [{ sha: commits[i + 1].sha }] : [], ...c }));
  const run = (cmd, args, options) => {
    calls.push({ cmd, args, options });
    if (calls.length === 1) return ok(commits);
    if (args[1] !== 'graphql') return ok(pages);
    const query = args[args.indexOf('-f') + 1];
    const objects = {};
    for (const [, key, oid] of query.matchAll(/(c\d+):\s*object\(expression:\s*"([a-f0-9]+)"\)/gu)) {
      const status = statuses[oid];
      objects[key] = {
        __typename: 'Commit', oid,
        status: status ? { context: { context: status.context, state: status.state.toUpperCase(), createdAt: status.created_at } } : null,
      };
    }
    return ok({ data: { repository: objects } });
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
        // A plain word is a list value, such as a branch name; anything else must be a mapping.
        value.push(/^[a-z]+$/u.test(lines[index]?.content ?? '') ? lines[index++].content : block(indent + 2));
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
  keys(parsed.on, ['schedule', 'push']);
  assert.deepEqual(parsed.on.push, { branches: ['develop'] });
  assert.ok(Array.isArray(parsed.on.schedule) && parsed.on.schedule.length > 0);
  for (const schedule of parsed.on.schedule) {
    keys(schedule, ['cron']);
    assert.ok(validCron(schedule.cron), 'invalid schedule');
  }
  keys(parsed.permissions, ['contents', 'statuses']);
  assert.deepEqual(parsed.permissions, { contents: 'read', statuses: 'read' });
  keys(parsed.jobs, ['liveness']);
  const job = parsed.jobs.liveness;
  keys(job, ['if', 'runs-on', 'timeout-minutes', 'steps']);
  assert.equal(job.if, "${{ vars.FACTORY_LIVENESS_WATCH == 'on' }}");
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
    ['gh', ['api', 'repos/owner/repo/commits?sha=develop&per_page=100']],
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
  assert.match(result.reason, /newest commit.*60s/u);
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
  assert.match(checkLiveness({ ...fixture([[]]), run: () => ++calls === 1 ? ok([commit(0)]) : { status: 1 } }).reason, /statuses/u);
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

test('merge-finds-previous-commit-and-stops', () => {
  const commits = Array.from({ length: 10 }, (_, i) => commit((i + 1) * 60_000, commitId(i)));
  const f = fixture([[]], commits, { [commits[1].sha]: heartbeat(120_000) });
  assert.equal(checkLiveness(f).result, 'ok');
  assert.equal(f.calls.length, 3);
  assert.equal(f.calls[1].args[1], `repos/owner/repo/commits/${commits[0].sha}/statuses?per_page=100`);
  const query = f.calls[2].args[f.calls[2].args.indexOf('-f') + 1];
  assert.match(query, /context\(name:\s*"factory\/conductor"\)/u);
  assert.match(query, new RegExp(commits[1].sha, 'u'));
  assert.doesNotMatch(query, new RegExp(commits[4].sha, 'u'));
});

test('searches-ten-commits-within-five-gh-calls', () => {
  const commits = Array.from({ length: 12 }, (_, i) => commit((i + 1) * 60_000, commitId(i)));
  const f = fixture([[]], commits, { [commits[9].sha]: heartbeat(11 * 60_000) });
  assert.equal(checkLiveness(f).result, 'ok');
  assert.equal(f.calls.length, 5);
  assert.ok(f.calls.every(({ cmd, options }) => cmd === 'gh' && options.windowsHide && options.timeout === 30000));
  const queries = f.calls.slice(2).map(({ args }) => args[args.indexOf('-f') + 1]).join('\n');
  for (const entry of commits.slice(1, 10)) assert.match(queries, new RegExp(entry.sha, 'u'));
  assert.doesNotMatch(queries, new RegExp(commits[10].sha, 'u'));
  const absent = fixture([[]], commits, { [commits[10].sha]: heartbeat(60_000) });
  const result = checkLiveness(absent);
  assert.equal(result.result, 'missing');
  assert.match(result.reason, /newest commit.*60s/u);
  assert.equal(absent.calls.length, 5);
  const extraOlderCommit = [...commits.slice(0, 10), commit(2 * hour + 1, commitId(10))];
  const limited = fixture([[]], extraOlderCommit);
  assert.equal(checkLiveness(limited).result, 'missing');
  assert.equal(limited.calls.length, 5);
});

test('a-merged-branch-with-many-commits-does-not-hide-the-heartbeat', () => {
  const commits = Array.from({ length: 20 }, (_, i) => commit((i + 1) * 60_000, commitId(i)));
  commits[0].parents = [{ sha: commitId(15) }, { sha: commitId(1) }];
  const f = fixture([[]], commits, { [commits[15].sha]: heartbeat(5 * 60_000) });
  assert.equal(checkLiveness(f).result, 'ok');
  assert.equal(f.calls.length, 3);
});

test('a-merge-after-a-quiet-time-does-not-hide-the-heartbeat-on-the-head-before-it', () => {
  const quiet = [commit(20_000, commitId(0)), commit(40_000, commitId(1)), commit(9 * hour, commitId(2)), commit(10 * hour, commitId(3))];
  const f = fixture([[]], quiet, { [commitId(2)]: heartbeat(5 * 60_000) });
  assert.equal(checkLiveness(f).result, 'ok');
  assert.doesNotMatch(f.calls[2].args.join(' '), new RegExp(commitId(3), 'u'));
  assert.equal(checkLiveness(fixture([[]], quiet, { [commitId(2)]: heartbeat(3 * hour) })).result, 'stale');
  // The head before it may be older than the hundred commits that were listed.
  const unlisted = [{ ...commit(20_000, commitId(0)), parents: [{ sha: commitId(9) }] }];
  assert.equal(checkLiveness(fixture([[]], unlisted, { [commitId(9)]: heartbeat(60_000) })).result, 'ok');
});

test('a-merged-branch-commit-with-a-status-is-not-the-heartbeat-of-develop', () => {
  const commits = [commit(10_000, commitId(0)), commit(20_000, commitId(1)), commit(30_000, commitId(2))];
  commits[0].parents = [{ sha: commitId(2) }, { sha: commitId(1) }];
  assert.equal(checkLiveness(fixture([[]], commits, { [commitId(1)]: heartbeat(3 * hour), [commitId(2)]: heartbeat(60_000) })).result, 'ok');
});

test('commit-window-boundaries-and-missing-condition', () => {
  const commits = [commit(10_000, commitId(0)), commit(3 * hour, commitId(1)), commit(3 * hour + 1, commitId(2)), commit(3 * hour + 2, commitId(3))];
  const f = fixture([[]], commits, { [commits[1].sha]: heartbeat(2 * hour + 1000), [commits[2].sha]: heartbeat(0) });
  assert.equal(checkLiveness(f).result, 'stale');
  const query = f.calls[2].args[f.calls[2].args.indexOf('-f') + 1];
  assert.match(query, new RegExp(commits[2].sha, 'u'));
  assert.doesNotMatch(query, new RegExp(commits[3].sha, 'u'));
  const oldWithoutStatus = fixture([[]], commits);
  assert.equal(checkLiveness(oldWithoutStatus).result, 'unknown');
  const exactlyTwoHours = fixture([[]], [commit(2 * hour)]);
  assert.equal(checkLiveness(exactlyTwoHours).result, 'missing');
  assert.equal(checkLiveness(fixture([[]], [commit(2 * hour + 1)])).result, 'unknown');
});

test('quiet-develop-head-can-have-a-fresh-heartbeat', () => {
  const f = fixture([[heartbeat(60_000)]], [commit(4 * hour)]);
  assert.equal(checkLiveness(f).result, 'ok');
  assert.equal(f.calls.length, 2);
  assert.equal(checkLiveness(fixture([[heartbeat(2 * hour + 1000)]], [commit(4 * hour)])).result, 'stale');
  assert.equal(checkLiveness(fixture([[]], [commit(4 * hour)])).result, 'missing');
});

test('first-status-is-authoritative-across-commits', () => {
  const commits = [commit(10_000, commitId(0)), commit(20_000, commitId(1)), commit(30_000, commitId(2))];
  assert.equal(checkLiveness(fixture([[heartbeat(2 * hour + 1)]], commits, { [commits[1].sha]: heartbeat(0) })).result, 'stale');
  assert.equal(checkLiveness(fixture([[]], commits, { [commits[1].sha]: heartbeat(1, 'failure'), [commits[2].sha]: heartbeat(0) })).result, 'failure');
  assert.equal(checkLiveness(fixture([[]], commits, { [commits[1].sha]: heartbeat(-1), [commits[2].sha]: heartbeat(0) })).result, 'unknown');
});

test('invalid-commit-list-and-batch-fail-closed', () => {
  for (const commits of [[], null, [{ sha: 'bad' }], [{ sha, commit: { committer: { date: 'invalid' } } }], [commit(-1000)]]) {
    assert.equal(checkLiveness(fixture([[]], commits)).result, 'unknown');
  }
  const commits = [commit(0, commitId(0)), commit(1000, commitId(1))];
  for (const response of [null, {}, { errors: [{ message: 'secret content' }] }, { data: { repository: {} } }]) {
    const f = fixture([[]], commits);
    const base = f.run;
    f.run = (cmd, args, options) => args[1] === 'graphql' ? ok(response) : base(cmd, args, options);
    const output = [];
    assert.equal(main({ ...f, error: (message) => output.push(message) }), 1);
    assert.match(output[0], /unknown/u);
    assert.doesNotMatch(output[0], /secret content/u);
  }
});

test('command-entry-point-rejects-invalid-input-without-secrets', () => {
  const processResult = spawnSync(process.execPath, [path.join(root, 'tools/ci/check-factory-liveness.mjs')], {
    encoding: 'utf8', windowsHide: true,
    env: { ...process.env, GITHUB_REPOSITORY: 'bad/../repo', GH_TOKEN: 'secret content' },
  });
  assert.equal(processResult.status, 1);
  assert.equal(processResult.stdout, '');
  assert.match(processResult.stderr, /unknown: invalid repository/u);
  assert.doesNotMatch(processResult.stderr, /secret content/u);
});

test('workflow-job-is-opt-in', () => {
  for (const text of [workflow.replace(/\r?\n/gu, '\n'), workflow.replace(/\r?\n/gu, '\r\n')]) {
    assert.equal(validateWorkflow(text).jobs.liveness.if, "${{ vars.FACTORY_LIVENESS_WATCH == 'on' }}");
    assert.throws(() => validateWorkflow(text.replace("    if: ${{ vars.FACTORY_LIVENESS_WATCH == 'on' }}", '')));
    assert.throws(() => validateWorkflow(text.replace("== 'on'", "!= 'on'")));
  }
});

test('workflow-has-schedule', () => {
  const parsed = validateWorkflow(workflow);
  assert.ok(parsed.on.schedule.some(({ cron }) => validCron(cron)));
  assert.throws(() => validateWorkflow(workflow.replace("'3,13,23,33,43,53 * * * *'", "'99 * * * *'")));
  assert.throws(() => validateWorkflow(workflow.replace('  schedule:', '  other:')));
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
