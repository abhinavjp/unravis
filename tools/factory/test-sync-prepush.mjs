import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { configureGitIdentity, installGitIdentity } from './git-test-helper.mjs';
import { resultPath } from './lib/gate-result.mjs';
import { init, readState } from './lib/state.mjs';
import { main, sync } from './sync.mjs';

test.after(installGitIdentity());
const cli = fileURLToPath(new URL('./factory.mjs', import.meta.url));
const enforcedEnv = { ...process.env, FACTORY_EVIDENCE_ENFORCED_FROM: '2000-01-01' };
const branch = 'feat/fixture';
const docsSteps = ['1', '2', '3', '4', '13'];
const goSteps = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '11', '13'];
const log = () => {};

function fixture(t, { go = false, start = true, postHook = false } = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'sync-prepush-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true, maxRetries: 5 }));
  const git = (...args) => execFileSync('git', ['-c', 'user.name=Fixture', '-c', 'user.email=fixture@example.invalid',
    '-c', 'commit.gpgsign=false', '-c', 'core.hooksPath=.git/no-hooks', '-c', 'core.autocrlf=false',
    '-c', 'core.excludesFile=.git/info/exclude', ...args], { cwd: root, encoding: 'utf8', windowsHide: true }).trim();
  const head = () => git('rev-parse', 'HEAD');
  const commit = (file) => {
    git('add', '--', file);
    git('commit', '-qm', `Update ${file}`);
    return head();
  };
  const put = (file, text) => {
    const target = path.join(root, file);
    fs.mkdirSync(path.dirname(target), { recursive: true });
    fs.writeFileSync(target, text);
    return commit(file);
  };
  const startItem = () => {
    init(root, 'fixture', 'Fixture', { links: { branch }, stage: 'implement' });
    return commit('.forge/fixture/state.json');
  };

  git('init', '-q', '-b', 'main');
  configureGitIdentity(root);
  let base = put('README.md', 'Base\n');
  if (postHook) base = put('tools/ci/prepush-post/fixture.sh', '#!/bin/sh\nexit 0\n');
  git('checkout', '-qb', branch);
  if (start) startItem();
  put(go ? 'internal/example.go' : 'docs/check.md', go ? 'package example\n' : 'Work\n');
  const tested = head();
  const file = resultPath({ cwd: root });
  fs.mkdirSync(path.dirname(file), { recursive: true });
  const required = go ? goSteps : docsSteps;
  const result = {
    schema: '1', head: tested, base, testedHead: tested, startedAt: '2026-12-09T00:00:00Z', secs: 1,
    verdict: 'pass', scope: 'full', dirty: false, required: [...required], failing: null, runId: 'first-run',
    steps: Array.from({ length: 13 }, (_, i) => {
      const id = String(i + 1);
      return { id, status: required.includes(id) ? 'ok' : 'na', secs: 0, logFile: '' };
    }),
  };
  const write = (changes = {}) => fs.writeFileSync(file, JSON.stringify({ ...result, ...changes }));
  const gates = () => readState(root, 'fixture').stages.implement.gates;
  const evidenceFile = (ref) => {
    const match = /^gate-result:sha256:([0-9a-f]{64})$/u.exec(ref);
    assert.ok(match, `expected a portable reference, received ${ref}`);
    return path.join(path.dirname(file), 'sync-evidence', `${match[1]}.json`);
  };
  const record = (wanted, note, extra = {}) => {
    sync({ root, prepush: true, log, ...extra });
    const gate = gates().at(-1);
    assert.equal(gate.name, 'prepush');
    assert.equal(gate.result, wanted, gate.note);
    if (note) assert.match(gate.note, note);
    const evidence = JSON.parse(fs.readFileSync(evidenceFile(gate.evidence[0]), 'utf8'));
    assert.equal(evidence.result, wanted);
    return { gate, evidence };
  };
  const stepsWith = (id, status) => result.steps.map((step) => step.id === id ? { ...step, status } : step);
  return { root, file, result, write, stepsWith, record, gates, put, startItem, evidenceFile, git };
}

test('prepush-all-ok-pass', (t) => {
  const f = fixture(t);
  f.write({ steps: f.result.steps.map((step) => ({ ...step, status: 'ok' })) });
  const r = spawnSync(process.execPath, [cli, '--root', f.root, 'sync', '--prepush', f.file], { encoding: 'utf8' });
  assert.equal(r.status, 0, r.stderr);
  const { gate, evidence } = f.record('pass');
  assert.equal(gate.rev, f.result.head);
  assert.equal(evidence.observation.runId, f.result.runId);
  assert.equal(f.gates().length, 1);
});

test('prepush-skipped-uncertain', (t) => {
  const f = fixture(t, { go: true });
  f.write({ steps: f.stepsWith('8', 'skipped') });
  f.record('uncertain', /8 \(skipped\)/u);
});

test('prepush-ended-early-uncertain', (t) => {
  const f = fixture(t);
  f.write({ steps: f.stepsWith('13', 'ended-early') });
  f.record('uncertain', /13 \(ended-early\)/u);
});

test('prepush-head-mismatch-uncertain', (t) => {
  const f = fixture(t);
  f.write();
  f.put('docs/later.md', 'New HEAD\n');
  f.record('uncertain', /head does not match/u, { head: f.result.head });
});

test('prepush-failed-names-step', (t) => {
  const f = fixture(t);
  f.write({ verdict: 'fail', steps: f.stepsWith('4', 'failed'), failing: { step: '4', class: 'other', tail: ['problem'] } });
  f.record('fail', /step 4 failed/u);
});

test('prepush-missing-file-uncertain', (t) => {
  const f = fixture(t);
  f.record('uncertain', /gate-result\.json is missing/u);
});

test('na-steps-do-not-block-pass', (t) => {
  const f = fixture(t);
  f.write();
  const { evidence } = f.record('pass');
  assert.equal(evidence.observation.steps.find(({ id }) => id === '8').status, 'na');
});

test('dirty-tree-uncertain', (t) => {
  const f = fixture(t);
  f.write({ dirty: true });
  f.record('uncertain', /dirty tree/u);
});

test('running-marker-uncertain', (t) => {
  const f = fixture(t);
  f.write({ verdict: 'running' });
  f.record('uncertain', /still running/u);
});

test('later-skip-run-overrides-earlier-pass', (t) => {
  const f = fixture(t, { go: true });
  f.write();
  const { gate: passing } = f.record('pass');
  f.write({ runId: 'skip-tests-run', verdict: 'uncertain', steps: f.stepsWith('9', 'skipped') });
  const { gate: skipped } = f.record('uncertain', /9 \(skipped\)/u);
  assert.equal(skipped.rev, passing.rev);
  assert.notDeepEqual(skipped.evidence, passing.evidence);
  assert.deepEqual(f.gates().map(({ result }) => result), ['pass', 'uncertain']);
  const original = JSON.parse(fs.readFileSync(f.evidenceFile(passing.evidence[0]), 'utf8'));
  assert.equal(original.observation.runId, 'first-run');
});

test('truncated-result-uncertain', (t) => {
  const f = fixture(t);
  fs.writeFileSync(f.file, '{"head":');
  f.record('uncertain', /truncated/u);
  fs.writeFileSync(f.file, JSON.stringify({ head: f.result.head, verdict: 'pass' }));
  f.record('uncertain', /invalid gate-result\.json/u);
});

test('failure-class-and-tail-kept', (t) => {
  const f = fixture(t);
  const failing = { step: '13', class: 'windows-lock', tail: ['omitted', 'also omitted\r\nline 2', 'EBUSY', 'line 4'] };
  f.write({ verdict: 'fail', steps: f.stepsWith('13', 'failed'), failing });
  const { gate, evidence } = f.record('fail');
  assert.equal(gate.note, 'prepush step 13 failed (windows-lock)\nline 2\nEBUSY\nline 4');
  assert.deepEqual(evidence.observation.failing, failing);
});

test('scoped-result-not-full-gate', (t) => {
  const f = fixture(t);
  f.write({ scope: 'scoped' });
  f.record('uncertain', /scoped/u);
});

test('auto-start-commit-still-passes', (t) => {
  const f = fixture(t, { start: false });
  const head = f.startItem();
  assert.notEqual(head, f.result.testedHead);
  f.write({ head });
  assert.equal(f.record('pass').gate.rev, head);
});

test('other-head-change-uncertain', (t) => {
  const f = fixture(t);
  const head = f.put('docs/later.md', 'Even docs changes require a new run\n');
  f.write({ head });
  f.record('uncertain', /tested head changed/u);
});

test('empty-required-uncertain', (t) => {
  const f = fixture(t);
  f.write({ required: [] });
  f.record('uncertain', /required steps do not match/u);
});

test('required-mismatch-uncertain', (t) => {
  const f = fixture(t, { go: true });
  f.write({ required: docsSteps });
  f.record('uncertain', /required steps do not match/u);
  f.write({ required: f.result.required.map((id) => id === '9' ? '99' : id) });
  f.record('uncertain', /required steps do not match/u);
});

test('legacy-literal-prepush-arg-refused', (t) => {
  const f = fixture(t);
  f.write();
  const previous = process.env.FACTORY_EVIDENCE_ENFORCED_FROM;
  t.after(() => {
    if (previous === undefined) delete process.env.FACTORY_EVIDENCE_ENFORCED_FROM;
    else process.env.FACTORY_EVIDENCE_ENFORCED_FROM = previous;
  });
  process.env.FACTORY_EVIDENCE_ENFORCED_FROM = enforcedEnv.FACTORY_EVIDENCE_ENFORCED_FROM;
  for (const value of ['pass', 'fail']) {
    assert.throws(() => main(['--root', f.root, '--prepush', value]), { code: 2, message: /requires gate-result\.json/u });
    const r = spawnSync(process.execPath, [cli, '--root', f.root, 'sync', '--prepush', value], { encoding: 'utf8', env: enforcedEnv });
    assert.equal(r.status, 2);
    assert.match(r.stderr, /requires gate-result\.json/u);
    assert.match(r.stderr.trim(), /^sync: [^\r\n]+--prepush <path-to-gate-result\.json>[^\r\n]*$/u);
    assert.equal(r.stdout, '');
  }
  assert.equal(f.gates().length, 0);
});

test('legacy-literal-prepush-arg-accepted-during-shadow', (t) => {
  const f = fixture(t);
  f.write({ verdict: 'running' });
  for (const value of ['pass', 'fail']) {
    const r = spawnSync(process.execPath, [cli, '--root', f.root, 'sync', '--prepush', value], { encoding: 'utf8' });
    assert.equal(r.status, 0, r.stderr);
    assert.match(r.stdout, new RegExp(`sync: fixture prepush ${value} \\(prepush:${f.result.head.slice(0, 7)}\\)`, 'u'));
  }
  assert.deepEqual(f.gates().map(({ result }) => result), ['pass', 'fail']);
  assert.equal(fs.existsSync(path.join(path.dirname(f.file), 'sync-evidence')), false);
});

test('committed-result-evidence-valid-in-fresh-clone', (t) => {
  const f = fixture(t);
  f.git('config', 'core.hooksPath', '.git/no-hooks');
  f.write();
  const r = spawnSync(process.execPath, [cli, '--root', f.root, 'sync', '--prepush', f.file, '--commit'],
    { encoding: 'utf8', env: enforcedEnv });
  assert.equal(r.status, 0, r.stderr);
  assert.match(r.stdout, /committed \.forge\/fixture\/state\.json/u);
  const [ref] = f.gates()[0].evidence;
  const digest = createHash('sha256').update(fs.readFileSync(f.evidenceFile(ref))).digest('hex');
  assert.equal(ref, `gate-result:sha256:${digest}`);

  const clone = fs.mkdtempSync(path.join(os.tmpdir(), 'sync-clone-'));
  t.after(() => fs.rmSync(clone, { recursive: true, force: true, maxRetries: 5 }));
  f.git('clone', '-q', f.root, clone);
  configureGitIdentity(clone);
  assert.equal(fs.existsSync(path.join(clone, '.git', 'factory')), false);
  const validate = spawnSync(process.execPath, [cli, '--root', clone, 'validate'], { encoding: 'utf8', env: enforcedEnv });
  assert.equal(validate.status, 0, validate.stderr);
  assert.match(validate.stdout, /Validated 1 state file/u);
  assert.deepEqual(readState(clone, 'fixture').stages.implement.gates, f.gates());
});

test('non-executable-post-hook-is-required-at-head', (t) => {
  const f = fixture(t, { postHook: true });
  assert.match(f.git('ls-tree', 'HEAD', '--', 'tools/ci/prepush-post/fixture.sh'), /^100644 blob /u);
  f.write();
  f.record('uncertain', /required steps do not match/u);
  const post = { id: 'post/fixture.sh', status: 'ok', secs: 0, logFile: '' };
  f.write({ required: [...f.result.required, post.id], steps: [...f.result.steps, post] });
  f.record('pass');
});
