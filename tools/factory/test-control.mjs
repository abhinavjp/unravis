import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { autonomyLevel, effectiveLevel, isPaused, runCommand } from './lib/control.mjs';

const AUTONOMY = 'tools/factory/autonomy.json';
const INVALID_AUTONOMY = ['{', 'null', '3', '{}', '{"level":"1"}', '{"level":4}', '{"level":-1}', '{"level":1.5}'];
const PATHS = [
  'tools/factory/lib', 'tools/factory/conduct',
  'tools/factory/dispatch', 'tools/factory/attest', 'tools/factory/merge',
];
const HASHES = Object.fromEntries(PATHS.map((file, index) => [file, String(index + 1).repeat(40)]));
const PATH_COUNT = [0, 2, 4, 5];

function scratch(t) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'factory-control-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  return root;
}

function fixture(t, level) {
  const root = scratch(t);
  const files = new Map();
  const branch = new Map();
  const refs = new Map([['origin/develop', files], ['HEAD', branch]]);
  const head = new Map(Object.entries(HASHES));
  const checked = [];
  const statusChecks = [];
  const status = { status: 0, stdout: '' };
  if (level !== undefined) files.set(AUTONOMY, JSON.stringify({ level }));
  const options = { root, run: (command, [verb, ...args]) => {
    assert.equal(command, 'git');
    if (verb === 'status') {
      assert.deepEqual(args.slice(0, 3), ['--porcelain', '--untracked-files=all', '--']);
      statusChecks.push(args.slice(3));
      return status;
    }
    const [ref, file] = args[0].split(':');
    let stdout;
    if (verb === 'show') {
      stdout = refs.get(ref)?.get(file);
    } else {
      assert.equal(verb, 'rev-parse');
      assert.equal(ref, 'HEAD');
      checked.push(file);
      stdout = head.get(file);
    }
    return { status: stdout === undefined ? 128 : 0, stdout: stdout ?? '' };
  } };
  function evidence(level, paths = PATHS.slice(0, PATH_COUNT[level])) {
    const treeHash = Object.fromEntries(paths.map((file) => [file, HASHES[file]]));
    files.set(`docs/factory/vision/evidence/autonomy-l${level}.json`, JSON.stringify({ subject: { paths, treeHash } }));
  }
  return { options, files, branch, refs, head, checked, evidence, status, statusChecks };
}

test('paused-detected', (t) => {
  const root = scratch(t);
  const env = { LOCALAPPDATA: root };
  const dir = path.join(root, 'Unravis', 'factory');
  assert.equal(isPaused(env), false);
  fs.mkdirSync(dir, { recursive: true });
  const pause = path.join(dir, 'PAUSE');
  fs.writeFileSync(pause, '');
  assert.equal(isPaused(env), true);
  fs.unlinkSync(pause);
  assert.equal(isPaused(env), false);
});

test('pause-symlink-or-directory-detected', (t) => {
  const root = scratch(t);
  const dir = path.join(root, 'Unravis', 'factory');
  fs.mkdirSync(dir, { recursive: true });
  const pause = path.join(dir, 'PAUSE');
  try {
    fs.symlinkSync(path.join(root, 'absent-target'), pause, 'file');
  } catch (error) {
    if (!['EACCES', 'EPERM', 'ENOSYS', 'ENOTSUP', 'EOPNOTSUPP'].includes(error.code)) throw error;
    t.diagnostic(`Symlinks unavailable (${error.code}); checking a PAUSE directory instead`);
    fs.mkdirSync(pause);
  }
  assert.equal(isPaused({ LOCALAPPDATA: root }), true);
});

test('pause-lstat-error-fails-closed', (t) => {
  t.mock.method(fs, 'lstatSync', () => {
    throw Object.assign(new Error('access denied'), { code: 'EACCES' });
  });
  assert.equal(isPaused({ LOCALAPPDATA: path.resolve('local-app-data') }), true);
});

test('relative-localappdata-is-paused', () => {
  assert.equal(isPaused({ LOCALAPPDATA: 'local-app-data' }), true);
});

test('missing-autonomy-is-level-0', (t) => {
  const { options } = fixture(t);
  assert.equal(autonomyLevel(options), 0);
  assert.equal(effectiveLevel(options), 0);
});

test('invalid-autonomy-is-level-0', (t) => {
  const { options, files } = fixture(t);
  for (const invalid of INVALID_AUTONOMY) {
    files.set(AUTONOMY, invalid);
    assert.equal(autonomyLevel(options), 0);
    assert.equal(effectiveLevel(options), 0);
  }
});

test('level-read', (t) => {
  for (const level of [1, 2, 3]) assert.equal(autonomyLevel(fixture(t, level).options), level);
});

test('raw-level-3-without-evidence-is-0', (t) => {
  const { options } = fixture(t, 3);
  assert.equal(autonomyLevel(options), 3);
  assert.equal(effectiveLevel(options), 0);
});

test('evidence-tree-mismatch-drops-level', (t) => {
  const { options, head, evidence } = fixture(t, 3);
  for (const level of [1, 2, 3]) evidence(level);
  assert.equal(effectiveLevel(options), 3);
  head.set('tools/factory/merge', 'a'.repeat(40));
  assert.equal(effectiveLevel(options), 2);
  head.set('tools/factory/attest', 'b'.repeat(40));
  assert.equal(effectiveLevel(options), 1);
  head.delete('tools/factory/conduct');
  assert.equal(effectiveLevel(options), 0);
});

test('mandatory-subject-paths-enforced', (t) => {
  const { options, checked, evidence, statusChecks } = fixture(t, 3);
  evidence(3);
  assert.equal(effectiveLevel(options), 3);
  assert.deepEqual(new Set(checked), new Set(PATHS));
  assert.deepEqual(statusChecks, [PATHS]);
  evidence(3, ['docs/harmless.md']);
  assert.equal(effectiveLevel(options), 0);
});

test('evidence-with-fewer-paths-rejected', (t) => {
  const { options, evidence } = fixture(t, 3);
  for (const level of [1, 2, 3]) {
    const required = PATHS.slice(0, PATH_COUNT[level]);
    for (const missing of required) {
      evidence(level, required.filter((file) => file !== missing));
      assert.equal(effectiveLevel(options), 0, `level ${level} missing ${missing}`);
    }
  }
});

test('effective-level-uses-committed-request-and-evidence', (t) => {
  const { options, evidence, files, branch } = fixture(t, 1);
  const { root } = options;
  const autonomyPath = path.join(root, AUTONOMY);
  fs.mkdirSync(path.dirname(autonomyPath), { recursive: true });
  fs.writeFileSync(autonomyPath, '{"level":3}');
  branch.set(AUTONOMY, '{"level":3}');
  evidence(3);
  const evidenceFile = 'docs/factory/vision/evidence/autonomy-l3.json';
  branch.set(evidenceFile, files.get(evidenceFile));
  assert.equal(autonomyLevel(options), 1);
  assert.equal(effectiveLevel(options), 1);

  const evidencePath = path.join(root, evidenceFile);
  fs.mkdirSync(path.dirname(evidencePath), { recursive: true });
  fs.writeFileSync(evidencePath, files.get(evidenceFile));
  files.delete(evidenceFile);
  assert.equal(effectiveLevel(options), 0);
});

test('missing-origin-develop-is-level-0', (t) => {
  const { options, files, branch, refs, evidence } = fixture(t, 1);
  evidence(1);
  assert.equal(effectiveLevel(options), 1);
  for (const [file, json] of files) branch.set(file, json);
  refs.delete('origin/develop');
  assert.equal(autonomyLevel(options), 0);
  assert.equal(effectiveLevel(options), 0);
});

test('dirty-governed-path-is-level-0', (t) => {
  const { options, evidence, status, statusChecks } = fixture(t, 1);
  evidence(1);
  assert.equal(effectiveLevel(options), 1);
  assert.deepEqual(statusChecks, [PATHS.slice(0, PATH_COUNT[1])]);
  for (const code of [' M', 'M ', '??']) {
    status.stdout = `${code} tools/factory/lib/cli-util.mjs\n`;
    assert.equal(effectiveLevel(options), 0, `porcelain status ${JSON.stringify(code)}`);
  }
});

test('unreadable-governed-status-is-level-0', (t) => {
  const { options, evidence, status } = fixture(t, 1);
  evidence(1);
  status.status = 128;
  assert.equal(effectiveLevel(options), 0);
});

test('working-autonomy-lowering-wins', (t) => {
  const { options, evidence } = fixture(t, 3);
  evidence(3);
  assert.equal(effectiveLevel(options), 3);
  const autonomyPath = path.join(options.root, AUTONOMY);
  fs.mkdirSync(path.dirname(autonomyPath), { recursive: true });
  for (const level of [1, 0]) {
    fs.writeFileSync(autonomyPath, JSON.stringify({ level }));
    assert.equal(autonomyLevel(options), level);
    assert.equal(effectiveLevel(options), level);
  }
});

test('invalid-working-autonomy-is-level-0', (t) => {
  const { options, evidence } = fixture(t, 1);
  evidence(1);
  assert.equal(effectiveLevel(options), 1);
  const autonomyPath = path.join(options.root, AUTONOMY);
  fs.mkdirSync(path.dirname(autonomyPath), { recursive: true });
  for (const invalid of INVALID_AUTONOMY) {
    fs.writeFileSync(autonomyPath, invalid);
    assert.equal(autonomyLevel(options), 0);
    assert.equal(effectiveLevel(options), 0);
  }
});

test('run-command-removes-gh-overrides-and-sets-process-limits', (t) => {
  const overrides = { GH_REPO: 'example/other', GH_HOST: 'example.com' };
  const previous = Object.fromEntries(Object.keys(overrides).map((key) => [key, process.env[key]]));
  t.after(() => {
    for (const [key, value] of Object.entries(previous)) {
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    }
  });
  Object.assign(process.env, overrides);
  const root = process.cwd();
  const result = { status: 0, stdout: '' };
  const spawn = t.mock.fn(() => result);
  assert.equal(runCommand('gh', ['api'], root, spawn), result);
  assert.equal(spawn.mock.callCount(), 1);
  const [command, args, options] = spawn.mock.calls[0].arguments;
  assert.equal(command, 'gh');
  assert.deepEqual(args, ['api']);
  assert.equal(options.cwd, root);
  assert.equal(options.timeout, 30000);
  assert.equal(options.maxBuffer, 16 * 1024 * 1024);
  assert.equal(options.env.GH_PROMPT_DISABLED, '1');
  assert.equal(Object.hasOwn(options.env, 'GH_REPO'), false);
  assert.equal(Object.hasOwn(options.env, 'GH_HOST'), false);
  assert.equal(process.env.GH_REPO, overrides.GH_REPO);
  assert.equal(process.env.GH_HOST, overrides.GH_HOST);
});
