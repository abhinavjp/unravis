// node --test tools/ci/test-pr-text.mjs
import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { CHECKS, argsFor, exitCode, main, report, runAll } from './pr-text.mjs';

const read = (f) => fs.readFileSync(new URL(`../../${f}`, import.meta.url), 'utf8').replace(/\r/g, '');
const fake = (codes) => async (args) => ({ code: codes[args[0].split('/').pop()] ?? 0, out: `out of ${args[0]}` });
const opts = { base: 'b', head: 'h', title: 't', bodyFile: 'body.md' };

test('a problem in one check does not hide the next one', async () => {
  const results = await runAll(opts, fake({ 'check-pr-backlog-id.mjs': 1, 'check-parity-answer.mjs': 1 }));
  assert.equal(results.length, CHECKS.length);
  const text = report(results);
  assert.match(text, /out of tools\/ci\/check-pr-backlog-id\.mjs/);
  assert.match(text, /out of tools\/ci\/check-parity-answer\.mjs/);
  assert.match(text, /2 of 7 checks need an answer/);
  assert.equal(exitCode(results), 1);
});

test('all fine is 0; a check that could not run is 2, never 1 and never 0', async () => {
  assert.equal(exitCode(await runAll(opts, fake({}))), 0);
  assert.equal(exitCode(await runAll(opts, fake({ 'check-parity-answer.mjs': 1, 'check-fidelity-attest.mjs': 3 }))), 2);
});

test('the text reaches the checks that read it, and only those', () => {
  const by = (n) => argsFor(CHECKS.find((c) => c.script.endsWith(n)), opts);
  assert.deepEqual(by('check-pr-backlog-id.mjs').slice(1), ['--base', 'b', '--head', 'h', '--title', 't', '--pr-body-file', 'body.md']);
  assert.ok(!by('check-blackbox-expectations.mjs').includes('--pr-body-file'));
  assert.ok(!by('check-parity-answer.mjs').includes('--title'));
});

test('bad input is 2, not a pass', async () => {
  const log = () => {};
  assert.equal(await main([], { log }), 2);
  assert.equal(await main(['--base', 'b', '--pr-body-file', path.join(os.tmpdir(), 'no-such-file-pr-text')], { log }), 2);
  assert.equal(await main(['--base', 'b', '--bogus', 'x'], { log }), 2);
});

test('the outline asks with an empty text, names the gaps and does not fail on them', async () => {
  const seen = [], lines = [];
  const code = await main(['--base', 'b', '--outline'], { log: (l) => lines.push(l), run: async (args) => {
    seen.push(args[0]);
    assert.equal(fs.readFileSync(args[args.indexOf('--pr-body-file') + 1], 'utf8'), '');
    return { code: args[0].endsWith('check-parity-answer.mjs') ? 1 : 0, out: 'say the parity' };
  } });
  assert.equal(code, 0);
  assert.match(lines.join('\n'), /must answer: Parity[\s\S]*say the parity/);
  assert.ok(seen.some((s) => s.includes('fidelity-attest')));
  assert.equal(await main(['--base', 'b', '--outline'], { log: () => {}, run: async () => ({ code: 2, out: 'x' }) }), 2);
});

test('the outline names a stale attestation apart from the gaps in the text, and does not fail on it', async () => {
  const lines = [];
  const code = await main(['--base', 'b', '--outline'], { log: (l) => lines.push(l), run: async (args) => (args[0].includes('fidelity-attest') ? { code: 1, out: 'home: stale' } : { code: 0, out: '' }) });
  assert.equal(code, 0);
  assert.match(lines.join('\n'), /needs no extra section[\s\S]*also needs: Fidelity attestation[\s\S]*home: stale/);
});

test('the outline fails for a matrix rule that no text can answer, and not for a missing reuse map', async () => {
  const outline = (out) => main(['--base', 'b', '--outline'], { log: () => {}, run: async (args) => (args[0].includes('blackbox-matrix') ? { code: 1, out } : { code: 0, out: '' }) });
  assert.equal(await outline('R3: FAIL\n  - x\nR5: ok'), 1);
  assert.equal(await outline('R3: ok\nR5: FAIL'), 0);
});

test('the outline reads a description given with --pr-body-file, and an empty one without it', async () => {
  const f = path.join(fs.mkdtempSync(path.join(os.tmpdir(), 'pr-text-test-')), 'body.md');
  fs.writeFileSync(f, 'Matrix: unchanged, regenerated with no difference');
  const run = async (args) => (args[0].includes('blackbox-matrix') && !/Matrix: unchanged/.test(fs.readFileSync(args[args.indexOf('--pr-body-file') + 1], 'utf8'))
    ? { code: 1, out: 'R3: FAIL' } : { code: 0, out: '' });
  assert.equal(await main(['--base', 'b', '--outline'], { log: () => {}, run }), 1);
  assert.equal(await main(['--base', 'b', '--outline', '--pr-body-file', f], { log: () => {}, run }), 0);
  fs.rmSync(path.dirname(f), { recursive: true, force: true });
});

test('the fast gate runs this script with the text as it is now, and not the event copy alone', () => {
  const yml = read('.github/workflows/fast-gate.yml');
  const job = yml.slice(yml.indexOf('\n  ci-tools:'), yml.indexOf('\n  web', yml.indexOf('\n  ci-tools:')));
  assert.match(job, /pull-requests: read/);
  assert.match(job, /pr="repos\/\$GITHUB_REPOSITORY\/pulls\/\$PR_NUMBER"[\s\S]*gh api "\$pr" --jq '\.body/);
  assert.match(job, /node tools\/ci\/pr-text\.mjs --base HEAD\^1 --head HEAD/);
  for (const c of CHECKS) assert.ok(!job.includes(`node ${c.script}`), `${c.script} runs through pr-text.mjs, so its result cannot hide another`);
  assert.equal(job.split('github.event.pull_request.body').length - 1, 1, 'only the step that reads the text uses the event copy');
});

test('the template offers every section a check can demand', () => {
  const t = read('.github/PULL_REQUEST_TEMPLATE.md');
  assert.match(t, /^## Parity\b/m);
  assert.match(t, /^## Reuse map\b/m);
});

test('the outline takes the Matrix line from the commit messages, and nothing else from them', async () => {
  let body = null;
  await main(['--base', 'b', '--outline'], {
    log: () => {},
    commits: () => 'Subject\n\n## Reuse map\n- x\nMatrix: unchanged, only file permissions change\n',
    run: async (args) => { if (args[0].includes('blackbox-matrix')) body = fs.readFileSync(args[args.indexOf('--pr-body-file') + 1], 'utf8'); return { code: 0, out: '' }; },
  });
  assert.equal(body, 'Matrix: unchanged, only file permissions change');
});
