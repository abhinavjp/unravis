import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { createStatuses } from './lib/statuses.mjs';

const OLD = '1'.repeat(40);
const NEW = '2'.repeat(40);
const URL = 'https://example.com/evidence';
const GATE = { context: 'factory/prepush', state: 'success', description: 'passed', target_url: URL };
const HEARTBEAT = { context: 'factory/conductor', state: 'success', description: 'alive' };
const REQUIRED = ['tools/factory/lib', 'tools/factory/conduct'];
const HASHES = Object.fromEntries(REQUIRED.map((file, index) => [file, String(index + 3).repeat(40)]));

const ok = (stdout) => ({ status: 0, stdout });
const failed = () => ({ status: 1, stdout: '', stderr: 'private diagnostic' });

function fixture(t, { act, level = 1, evidence = true, files = ['docs/notes.md'], paused = false } = {}) {
  const local = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-statuses-'));
  t.after(() => fs.rmSync(local, { recursive: true, force: true }));
  const env = { LOCALAPPDATA: local };
  const pause = () => {
    const dir = path.join(local, 'Unravis', 'factory');
    fs.mkdirSync(dir, { recursive: true });
    fs.writeFileSync(path.join(dir, 'PAUSE'), '');
  };
  if (paused) pause();

  const pages = new Map();
  const writes = [];
  const diffs = [];
  const faults = {};
  function run(command, args) {
    if (command === 'git') {
      const [verb, subject] = args;
      if (verb === 'diff') {
        diffs.push(args);
        if (faults.diff) return failed();
        return ok(files.map((file) => file + '\0').join(''));
      }
      if (verb === 'show' && subject === 'origin/develop:tools/factory/autonomy.json') {
        faults.onAuthorityRead?.();
        return ok(JSON.stringify({ level }));
      }
      if (verb === 'show' && subject === 'origin/develop:docs/factory/vision/evidence/autonomy-l1.json' && evidence) {
        return ok(JSON.stringify({ subject: { treeHash: HASHES } }));
      }
      if (verb === 'rev-parse' && subject.startsWith('HEAD:') && Object.hasOwn(HASHES, subject.slice(5))) {
        return ok(HASHES[subject.slice(5)] + '\n');
      }
      if (verb === 'status') {
        assert.deepEqual(args, ['status', '--porcelain', '--untracked-files=all', '--', ...REQUIRED]);
        return ok('');
      }
      return failed();
    }

    const [verb, endpoint, ...flags] = args;
    assert.equal(command, 'gh');
    assert.equal(verb, 'api');
    if (flags[0] === '--method') {
      assert.equal(flags[1], 'POST');
      const sha = /^repos\/\{owner\}\/\{repo\}\/statuses\/([0-9a-f]+)$/u.exec(endpoint)[1];
      const status = {};
      for (let i = 2; i < flags.length; i += 2) {
        assert.equal(flags[i], '-f');
        const field = flags[i + 1];
        const equals = field.indexOf('=');
        status[field.slice(0, equals)] = field.slice(equals + 1);
      }
      if (faults.write) return failed();
      writes.push({ sha, status });
      const current = pages.get(sha) ?? [[]];
      pages.set(sha, [[status, ...current[0]], ...current.slice(1)]);
      return ok(JSON.stringify(status));
    }

    assert.deepEqual(flags, ['--paginate', '--slurp']);
    const sha = /^repos\/\{owner\}\/\{repo\}\/commits\/([0-9a-f]+)\/statuses\?per_page=100$/u.exec(endpoint)[1];
    if (faults.read) return failed();
    faults.onRead?.(sha);
    return ok(faults.json ?? JSON.stringify(pages.get(sha) ?? [[]]));
  }
  return { ...createStatuses({ root: local, act, run, env }), pages, writes, diffs, faults, pause };
}

test('set-and-read', (t) => {
  const f = fixture(t, { act: true });
  assert.deepEqual(f.setStatus(OLD, 'prepush', 'success', 'passed', URL), { result: 'written' });
  assert.deepEqual(f.writes, [{ sha: OLD, status: GATE }]);
  assert.deepEqual(f.getStatuses(OLD), { result: 'ok', statuses: [GATE] });
});

test('idempotent-rewrite', (t) => {
  const f = fixture(t, { act: true });
  f.pages.set(OLD, [[{ context: 'ci' }], [GATE, { ...GATE, state: 'failure' }]]);
  assert.deepEqual(f.getStatuses(OLD).statuses, [GATE]);
  assert.equal(f.setStatus(OLD, GATE.context, 'success', 'passed', URL).result, 'unchanged');
  assert.equal(f.writes.length, 0);
  assert.equal(f.setStatus(OLD, 'prepush', 'failure', 'passed', URL).result, 'written');
  assert.equal(f.setStatus(OLD, 'prepush', 'failure', 'failed', URL).result, 'written');
  assert.equal(f.setStatus(OLD, 'prepush', 'failure', 'failed', `${URL}/other`).result, 'written');
  assert.equal(f.writes.length, 3);
});

test('reason-truncated-140', (t) => {
  const f = fixture(t, { act: true });
  const first140 = 'x'.repeat(139) + '🧪';
  assert.equal(f.setStatus(OLD, 'prepush', 'success', first140 + 'x', URL).result, 'written');
  assert.equal(f.writes[0].status.description, first140);
  assert.equal(Array.from(f.writes[0].status.description).length, 140);
  assert.equal(f.setStatus(OLD, 'prepush', 'success', first140 + 'different suffix', URL).result, 'unchanged');
  assert.equal(f.writes.length, 1);
});

test('new-sha-has-none', (t) => {
  const f = fixture(t, { act: true });
  f.pages.set(OLD, [[GATE]]);
  assert.deepEqual(f.getStatuses(OLD).statuses, [GATE]);
  assert.deepEqual(f.getStatuses(NEW), { result: 'ok', statuses: [] });
});

test('invalid-shas-are-refused-without-running-a-command', (t) => {
  const run = t.mock.fn(failed);
  const { setStatus, getStatuses, carryForward } = createStatuses({ act: true, run });
  const invalid = { result: 'refused', reason: 'invalid SHA' };
  for (const sha of ['--help', 'A'.repeat(40), 'a'.repeat(39)]) {
    assert.deepEqual(setStatus(sha, 'prepush', 'success'), invalid);
    assert.deepEqual(getStatuses(sha), invalid);
    assert.deepEqual(carryForward(sha, NEW), invalid);
    assert.deepEqual(carryForward(OLD, sha), invalid);
    assert.equal(run.mock.callCount(), 0);
  }
});

test('invalid-gates-and-state-are-refused-without-running-a-command', (t) => {
  const run = t.mock.fn(failed);
  const { setStatus } = createStatuses({ act: true, run });
  const invalid = { result: 'refused', reason: 'invalid commit status' };
  for (const name of ['a/b', 'x=y', '-f', 'Conductor']) {
    assert.deepEqual(setStatus(OLD, name, 'success'), invalid);
    assert.equal(run.mock.callCount(), 0);
  }
  assert.deepEqual(setStatus(OLD, 'prepush', 'passed'), invalid);
  assert.equal(run.mock.callCount(), 0);
});

test('carry-forward-docs-only', (t) => {
  const f = fixture(t, { act: true, files: ['docs/a note.md', '.forge/work/notes.md'] });
  f.pages.set(OLD, [[{ ...GATE, description: 'x'.repeat(140) }, HEARTBEAT, { context: 'ci' }]]);
  const result = f.carryForward(OLD, NEW);
  const prefix = `carried-from ${OLD}: `;
  assert.deepEqual(result, { result: 'ok', carried: [GATE.context] });
  assert.deepEqual(f.writes, [{ sha: NEW, status: { ...GATE, description: prefix + 'x'.repeat(140 - prefix.length) } }]);
  assert.deepEqual(f.carryForward(OLD, NEW), { result: 'ok', carried: [] });
  assert.equal(f.writes.length, 1);
});

test('carry-forward-refused-code', (t) => {
  const f = fixture(t, { act: true, files: ['docs/renamed.md', 'src/renamed.md', 'docs-other/notes.md'] });
  f.pages.set(OLD, [[GATE]]);
  assert.deepEqual(f.carryForward(OLD, NEW), { result: 'refused', reason: 'changes outside docs/ or .forge/' });
  assert.equal(f.writes.length, 0);
});

for (const file of [
  'docs/ci/gate-policy.md',
  'docs/factory/vision/evidence/autonomy-l1.json',
  '.forge/x/state.json',
  'tools/factory/autonomy.json',
]) {
  test(`carry-forward-refuses-${file}`, (t) => {
    const f = fixture(t, { act: true, files: ['docs/notes.md', file] });
    f.pages.set(OLD, [[GATE]]);
    assert.deepEqual(f.carryForward(OLD, NEW), { result: 'refused', reason: 'changes touch gate or authority files' });
    assert.equal(f.writes.length, 0);
  });
}

test('carry-forward-same-sha-carries-nothing', (t) => {
  const f = fixture(t, { act: true, files: [] });
  f.pages.set(OLD, [[GATE]]);
  f.faults.read = true;
  assert.deepEqual(f.carryForward(OLD, OLD), { result: 'ok', carried: [] });
  assert.equal(f.writes.length, 0);
});

test('carry-forward-empty-diff-to-different-sha-carries', (t) => {
  const f = fixture(t, { act: true, files: [] });
  f.pages.set(OLD, [[GATE]]);
  assert.deepEqual(f.carryForward(OLD, NEW), { result: 'ok', carried: [GATE.context] });
  assert.deepEqual(f.writes, [{ sha: NEW, status: { ...GATE, description: `carried-from ${OLD}: passed` } }]);
});

test('dry-run-writes-nothing', (t) => {
  for (const act of [undefined, false, 'true']) {
    const f = fixture(t, { act });
    f.pages.set(OLD, [[GATE]]);
    assert.equal(f.setStatus(NEW, 'prepush', 'success', 'passed', URL).result, 'dry-run');
    assert.equal(f.carryForward(OLD, NEW).result, 'dry-run');
    assert.equal(f.writes.length, 0);
  }
});

test('gh-error-is-unknown', (t) => {
  const f = fixture(t, { act: true });
  f.faults.read = true;
  const unknown = { result: 'unknown', reason: 'could not read commit statuses' };
  assert.deepEqual(f.getStatuses(OLD), unknown);
  assert.deepEqual(f.setStatus(OLD, 'prepush', 'success', 'passed', URL), unknown);
  assert.deepEqual(f.carryForward(OLD, NEW), unknown);
  assert.equal(f.writes.length, 0);

  f.faults.read = false;
  f.faults.json = '[]';
  assert.equal(f.getStatuses(OLD).result, 'unknown');
  delete f.faults.json;
  f.faults.write = true;
  assert.deepEqual(f.setStatus(OLD, 'prepush', 'success', 'passed', URL), {
    result: 'unknown', reason: 'could not write commit status',
  });
});

test('carry-forward-computes-own-diff', (t) => {
  const f = fixture(t, { act: true });
  f.pages.set(OLD, [[GATE]]);
  assert.deepEqual(f.carryForward(OLD, NEW), { result: 'ok', carried: [GATE.context] });
  assert.deepEqual(f.diffs, [['diff', '--name-only', '-z', '--no-renames', '--no-ext-diff',
    '--ignore-submodules=none', '--no-relative', OLD, NEW, '--']]);
  f.faults.diff = true;
  assert.equal(f.carryForward(OLD, NEW).result, 'unknown');
  assert.equal(f.writes.length, 1);
});

test('forged-caller-list-ignored', (t) => {
  const f = fixture(t, { act: true, files: ['src/index.js'] });
  f.pages.set(OLD, [[GATE]]);
  assert.equal(f.carryForward(OLD, NEW, ['docs/notes.md'], 'carried-from approved').result, 'refused');
  assert.equal(f.writes.length, 0);

  const docs = fixture(t, { act: true });
  docs.pages.set(OLD, [[GATE]]);
  assert.equal(docs.carryForward(OLD, NEW, ['src/index.js'], 'forged note').result, 'ok');
  assert.equal(docs.writes[0].status.description, `carried-from ${OLD}: passed`);
});

test('paused-blocks-gate-status', (t) => {
  const f = fixture(t, { act: true, paused: true });
  f.pages.set(OLD, [[GATE]]);
  const paused = { result: 'refused', reason: 'paused' };
  assert.deepEqual(f.setStatus(NEW, 'prepush', 'success', 'passed', URL), paused);
  assert.deepEqual(f.carryForward(OLD, NEW), paused);
  assert.equal(f.writes.length, 0);

  const interrupted = fixture(t, { act: true });
  interrupted.faults.onRead = interrupted.pause;
  assert.deepEqual(interrupted.setStatus(NEW, 'prepush', 'success', 'passed', URL), paused);
  assert.equal(interrupted.writes.length, 0);

  const validating = fixture(t, { act: true });
  validating.faults.onRead = () => { validating.faults.onAuthorityRead = validating.pause; };
  assert.deepEqual(validating.setStatus(NEW, 'prepush', 'success', 'passed', URL), paused);
  assert.equal(validating.writes.length, 0);
});

test('level-0-blocks-gate-status', (t) => {
  for (const level of [0, 3]) {
    const f = fixture(t, { act: true, level, evidence: false });
    f.pages.set(OLD, [[GATE]]);
    const blocked = { result: 'refused', reason: 'effective autonomy below level 1' };
    assert.deepEqual(f.setStatus(NEW, 'prepush', 'success', 'passed', URL), blocked);
    assert.deepEqual(f.carryForward(OLD, NEW), blocked);
    assert.equal(f.writes.length, 0);
  }
});

test('heartbeat-allowed-at-level-0', (t) => {
  const f = fixture(t, { act: true, level: 0 });
  assert.equal(f.setStatus(OLD, 'conductor', 'success', 'alive').result, 'written');
  assert.deepEqual(f.writes, [{ sha: OLD, status: HEARTBEAT }]);
  assert.equal(f.setStatus(OLD, 'conductor-check', 'success', 'alive').result, 'refused');
  assert.equal(f.writes.length, 1);
});

test('heartbeat-says-paused', (t) => {
  const f = fixture(t, { paused: true, level: 0 });
  assert.equal(f.setStatus(OLD, 'factory/conductor', 'success', 'alive').result, 'written');
  assert.deepEqual(f.writes, [{ sha: OLD, status: { ...HEARTBEAT, description: 'paused' } }]);
});

test('heartbeat-written-in-dry-run', (t) => {
  const f = fixture(t, { act: false });
  assert.equal(f.setStatus(OLD, 'prepush', 'success', 'passed', URL).result, 'dry-run');
  assert.equal(f.setStatus(OLD, 'conductor', 'success', 'alive').result, 'written');
  assert.equal(f.setStatus(OLD, 'conductor', 'success', 'alive').result, 'unchanged');
  assert.deepEqual(f.writes, [{ sha: OLD, status: HEARTBEAT }]);
});

test('carry-forward-preserves-a-status-already-on-the-new-sha', (t) => {
  const f = fixture(t, { act: true });
  const latest = { ...GATE, state: 'failure', description: 'failed at new head' };
  f.pages.set(OLD, [[GATE]]);
  f.pages.set(NEW, [[latest]]);
  assert.deepEqual(f.carryForward(OLD, NEW), { result: 'ok', carried: [] });
  assert.deepEqual(f.getStatuses(NEW).statuses, [latest]);
  assert.equal(f.writes.length, 0);
});

test('carry-forward-preserves-a-status-that-appears-before-a-later-write', (t) => {
  const f = fixture(t, { act: true });
  const review = { ...GATE, context: 'factory/review' };
  const latest = { ...review, state: 'failure', description: 'failed at new head' };
  f.pages.set(OLD, [[GATE, review]]);
  let targetReads = 0;
  f.faults.onRead = (sha) => {
    if (sha === NEW && ++targetReads === 3) f.pages.get(NEW)[0].unshift(latest);
  };
  assert.deepEqual(f.carryForward(OLD, NEW), { result: 'ok', carried: [GATE.context] });
  const carried = { ...GATE, description: `carried-from ${OLD}: passed` };
  assert.deepEqual(f.writes, [{ sha: NEW, status: carried }]);
  assert.deepEqual(f.getStatuses(NEW).statuses, [latest, carried]);
});

test('carry-forward-returns-a-failed-reread-and-partial-progress', (t) => {
  const f = fixture(t, { act: true });
  f.pages.set(OLD, [[GATE, { ...GATE, context: 'factory/review' }]]);
  let targetReads = 0;
  f.faults.onRead = (sha) => {
    if (sha === NEW && ++targetReads === 3) f.faults.json = '[]';
  };
  assert.deepEqual(f.carryForward(OLD, NEW), {
    result: 'unknown', reason: 'invalid commit status response', carried: [GATE.context],
  });
  assert.deepEqual(f.writes, [{ sha: NEW, status: { ...GATE, description: `carried-from ${OLD}: passed` } }]);
});
