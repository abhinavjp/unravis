import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { answered, heldElsewhere, names, onGitHub, readElsewhere } from './lib/elsewhere.mjs';
import { claimsDir, readClaims } from './lib/claims.mjs';

const FACTORY = fileURLToPath(new URL('./factory.mjs', import.meta.url));
const pull = (number, headRefName, title, body = '') => ({ number, headRefName, title, body });
const seen = (more) => ({ open: [], merged: [], branches: [], ...more });

test('an id is found in titles and branch names, never inside a longer id', () => {
  for (const text of ['BL-12: fix', 'external2/bl-12-r2', 'x-BL-12', 'fix (BL-12)']) assert.ok(names(text, 'BL-12'), text);
  for (const text of ['BL-123', 'bl-12a', 'SBL-12', '', undefined]) assert.ok(!names(text, 'BL-12'), String(text));
});

test('another open or merged pull request holds the item; the own branch does not', () => {
  const all = seen({ open: [pull(5, 'external/bl-1', 'work'), pull(6, 'mine', 'BL-1 mine')], merged: [pull(4, 'old', 'BL-1: first part')] });
  const { holders } = heldElsewhere(all, 'BL-1', 'mine');
  assert.equal(holders.length, 2);
  assert.match(holders[0].text, /pull request 5 \(open, external\/bl-1\)/);
  assert.match(holders[1].text, /pull request 4 \(merged, old\)/);
  assert.deepEqual(heldElsewhere(all, 'BL-2', 'mine'), { holders: [], notes: [] });
  assert.ok(!answered(holders, 'the owner asked for it'), 'a reason about something else does not hide the other work');
  assert.ok(!answered(holders, '4 left the chart open'), 'an open pull request must be named');
  assert.ok(!answered(holders, 'after 15'));
  assert.ok(answered(holders, 'agreed with 5: the chart is mine'));
  assert.ok(!answered(holders, 'blocked by BL-5') && !answered(holders, 'for rc.5'), 'a backlog id or a release is not a pull request number');
  assert.ok(answered(holders.slice(1), '4 left the chart open') && !answered(holders.slice(1), undefined) && answered([], undefined));
});

test('a mention in a body and a branch without a pull request are notes only', () => {
  const all = seen({ open: [pull(7, 'other', 'Something', 'follow-up: BL-1')], branches: ['cloud/bl-1', 'other', 'mine'] });
  const { holders, notes } = heldElsewhere(all, 'BL-1', 'mine');
  assert.deepEqual(holders, []);
  assert.equal(notes.length, 2);
});

test('an unreadable or cut-off answer is unknown, never "nobody has it"', () => {
  const answer = (open, heads = 'a\trefs/heads/x\n') => (cmd, args) => cmd === 'git' ? heads : args.includes('open') ? open : '[]';
  assert.deepEqual(readElsewhere('.', answer('[]')).branches, ['x']);
  assert.equal(readElsewhere('.', () => null), null);
  assert.equal(readElsewhere('.', answer('{}')), null);
  assert.equal(readElsewhere('.', answer('[]', null)), null);
  assert.equal(readElsewhere('.', answer(JSON.stringify(Array(1000).fill(pull(1, 'a', 'b'))))), null);
});

test('claim, start and link refuse a new claim while GitHub cannot be read, unless the reason is given and kept', (t) => {
  const dir = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'elsewhere-')));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 }));
  const env = { ...process.env, GIT_CONFIG_GLOBAL: '', GIT_CONFIG_NOSYSTEM: '1', GH_CONFIG_DIR: path.join(dir, 'no-login'), GH_TOKEN: '', GITHUB_TOKEN: '' };
  for (const key of Object.keys(env)) if (/^(GIT_DIR|GIT_WORK_TREE|GIT_INDEX_FILE|FACTORY_ROOT)$/u.test(key)) delete env[key];
  const run = (command, ...args) => { const r = spawnSync(command, args, { cwd: dir, encoding: 'utf8', env, windowsHide: true }); return { status: r.status, out: r.stdout + r.stderr }; };
  const factory = (...args) => run(process.execPath, FACTORY, ...args);
  run('git', 'init', '-b', 'feat/a');
  fs.mkdirSync(path.join(dir, 'docs'));
  fs.mkdirSync(path.join(dir, '.forge'));
  fs.writeFileSync(path.join(dir, 'docs', 'BACKLOG.md'), '## Planned now\n- [ ] **BL-1** [Must, urgent] one\n- [ ] **BL-2** [Must, urgent] two\n');
  run('git', 'add', '-A');
  assert.equal(run('git', '-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', 'commit', '-m', 'x').status, 0);
  run('git', 'remote', 'add', 'origin', 'https://github.com/example/example.git');
  assert.ok(claimsDir(dir));
  for (const args of [['claim', 'add', '--bl', 'BL-1'], ['start', 'x', '--title', 'X', '--bl', 'BL-1']]) {
    const r = factory(...args);
    assert.equal(r.status, 1, r.out);
    assert.match(r.out, /GitHub could not be read/);
  }
  assert.deepEqual(readClaims(dir), []);
  assert.equal(factory('claim', 'add', '--bl', 'BL-1', '--reason', 'GitHub is down').status, 0);
  assert.equal(readClaims(dir)[0].priorityReason, 'GitHub is down');
  assert.equal(factory('claim', 'add', '--bl', 'BL-1').status, 0, 'a claim this branch holds is renewed without a question');
  assert.equal(factory('start', 'y', '--title', 'Y', '--branch', 'feat/a').status, 0, 'no backlog id, nothing to look up');
  assert.match(factory('link', 'y', '--bl', 'BL-2').out, /GitHub could not be read/);
});

test('gh is told the repository, whatever the address of the remote looks like', () => {
  for (const url of ['https://github.com/o/r.git\n', 'http://local_proxy@127.0.0.1:1234/git/o/r', 'git@github.com:o/r', 'work-github:o/r.git']) {
    const asked = [];
    assert.ok(readElsewhere('.', (cmd, args) => { if (cmd === 'gh') { asked.push(args); return '[]'; } return args[0] === 'remote' ? url : ''; }));
    assert.equal(asked.length, 2);
    for (const args of asked) assert.equal(args[args.indexOf('--repo') + 1], 'o/r', url);
  }
});

test('in a clone of a fork the pull requests and branches of upstream are read', () => {
  const asked = [];
  const url = { origin: 'https://github.com/me/r.git', upstream: 'https://github.com/o/r.git' };
  assert.ok(readElsewhere('.', (cmd, args) => { if (args[0] === 'remote') return url[args[2]]; asked.push(args); return cmd === 'gh' ? '[]' : ''; }));
  for (const args of asked.slice(0, 2)) assert.equal(args[args.indexOf('--repo') + 1], 'o/r');
  assert.deepEqual(asked[2], ['ls-remote', '--heads', 'upstream']);
});

test('only no remote, or a folder as the remote, means nobody else can have the work', () => {
  const at = (url, remotes = 'origin\n') => onGitHub('.', (_cmd, args) => (args.length === 1 ? remotes : url));
  for (const url of ['https://github.com/o/r.git\n', 'http://local_proxy@127.0.0.1:1234/git/o/r', 'git@github.com:o/r', 'work-github:o/r']) assert.ok(at(url), url);
  for (const url of ['C:\\repos\\r', 'C:/repos/r', '/srv/r.git', '../r', 'file:///srv/r']) assert.ok(!at(url), url);
  assert.ok(!at(null, ''));
  assert.ok(at(null) && at(null, null), 'an address that cannot be read is not "nobody"');
});

test('a push that claims an item without looking says so, and goes on', (t) => {
  const dir = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'elsewhere-push-')));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 }));
  const env = { ...process.env, GIT_CONFIG_GLOBAL: '', GIT_CONFIG_NOSYSTEM: '1', GH_CONFIG_DIR: path.join(dir, 'no-login'), GH_TOKEN: '', GITHUB_TOKEN: '' };
  for (const key of Object.keys(env)) if (/^(GIT_DIR|GIT_WORK_TREE|GIT_INDEX_FILE|FACTORY_ROOT)$/u.test(key)) delete env[key];
  const run = (command, ...args) => spawnSync(command, args, { cwd: dir, encoding: 'utf8', env, windowsHide: true });
  const commit = (m) => { run('git', 'add', '-A'); assert.equal(run('git', '-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', 'commit', '-m', m).status, 0); };
  run('git', 'init', '-b', 'main');
  fs.mkdirSync(path.join(dir, 'docs'));
  fs.writeFileSync(path.join(dir, 'docs', 'BACKLOG.md'), '## Planned now\n- [ ] **BL-1** [Must, urgent] one\n');
  commit('base');
  run('git', 'switch', '-c', 'feat/a');
  fs.mkdirSync(path.join(dir, 'internal'));
  fs.writeFileSync(path.join(dir, 'internal', 'a.go'), 'package x\n');
  commit('BL-1 one');
  run('git', 'remote', 'add', 'origin', 'https://github.com/example/example.git');
  const push = () => run(process.execPath, fileURLToPath(new URL('./auto-start.mjs', import.meta.url)), '--base', 'main');
  const first = push();
  assert.equal(first.status, 0, first.stderr);
  assert.match(first.stderr, /GitHub could not be read/u);
  assert.equal(readClaims(dir)[0]?.id, 'BL-1');
  assert.doesNotMatch(push().stderr, /GitHub could not be read/u, 'the next push of the same branch does not ask again');
});
