// Run: node --test tools/ci/test-check-new-ids.mjs
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { definitions, nextFree, sameItem, takenIds } from './check-new-ids.mjs';
import { claim, gitEnv } from '../factory/lib/claims.mjs';

const item = (id, text) => `- [ ] **${id}** [Must, guard] ${text}. Path: \`a.mjs\`.\n`;
const env = { ...gitEnv(), GIT_AUTHOR_NAME: 't', GIT_AUTHOR_EMAIL: 't@example.invalid', GIT_COMMITTER_NAME: 't', GIT_COMMITTER_EMAIL: 't@example.invalid' };
const git = (cwd, ...args) => execFileSync('git', args, { cwd, env, encoding: 'utf8', windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });

function world() {
  const dir = fs.realpathSync.native(fs.mkdtempSync(path.join(os.tmpdir(), 'new-ids-')));
  const [remote, repo, other] = ['remote.git', 'repo', 'other'].map((n) => path.join(dir, n));
  git(dir, 'init', '-q', '--bare', '-b', 'develop', remote);
  git(dir, 'init', '-q', '-b', 'develop', repo);
  const push = (cwd, branch, text, date) => {
    git(cwd, 'checkout', '-q', '-B', branch, ...(branch === 'develop' ? [] : ['origin/develop']));
    fs.mkdirSync(path.join(cwd, 'docs'), { recursive: true });
    fs.writeFileSync(path.join(cwd, 'docs/BACKLOG.md'), text);
    git(cwd, 'add', '-A');
    execFileSync('git', ['commit', '-qm', branch], { cwd, windowsHide: true, env: date ? { ...env, GIT_COMMITTER_DATE: date } : env });
    git(cwd, 'push', '-q', 'origin', branch);
  };
  git(repo, 'remote', 'add', 'origin', remote);
  const start = item('BL-1', 'The first thing works');
  push(repo, 'develop', start);
  git(dir, 'clone', '-q', remote, other);
  return { dir, repo, other, push, start, check: (more = {}) => takenIds({ root: repo, base: 'origin/develop', ...more }), end: () => fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 }) };
}

test('new ids: a number that another pushed branch uses for a different item is refused, with a free one', () => {
  const w = world();
  try {
    w.push(w.other, 'theirs', w.start + item('BL-2', 'Charts show the last seven days of memory use') + item('BL-3', 'Another item of theirs'));
    w.push(w.repo, 'mine', w.start + item('BL-2', 'A stopped release goes on without a person'));
    assert.deepEqual(w.check(), ['BL-2 is already used for another item on branch theirs; BL-4 is free'], 'the other branch is fetched first');
    git(w.repo, 'push', '-q', 'origin', ':mine');
    // The same item carried on in another branch, reworded, is not a clash.
    w.push(w.repo, 'mine2', w.start + item('BL-2', 'Charts show the last seven days of memory use, and the help says so'));
    assert.deepEqual(w.check(), []);
    // Nothing new: nothing to ask, not even the network.
    w.push(w.repo, 'mine3', w.start + 'text\n');
    git(w.repo, 'remote', 'set-url', 'origin', path.join(w.dir, 'gone'));
    const said = [];
    assert.deepEqual(w.check({ log: (l) => said.push(l) }), []);
    assert.deepEqual(said, []);
    // Without a connection the copy on this PC still answers.
    git(w.repo, 'checkout', '-q', 'mine');
    assert.equal(w.check({ log: (l) => said.push(l) }).length, 1);
    assert.equal(said.length, 1);
  } finally { w.end(); }
});

test('new ids: an old forgotten branch and my own earlier push do not count', () => {
  const w = world();
  try {
    w.push(w.other, 'old', w.start + item('BL-2', 'Charts show the last seven days of memory use'), '2026-01-01T00:00:00Z');
    w.push(w.other, 'mine', w.start + item('BL-2', 'Charts show the last seven days of memory use'));
    git(w.repo, 'checkout', '-q', '-b', 'mine');
    fs.writeFileSync(path.join(w.repo, 'docs/BACKLOG.md'), w.start + item('BL-2', 'A stopped release goes on without a person'));
    git(w.repo, 'commit', '-qam', 'mine');
    assert.deepEqual(w.check(), []);
  } finally { w.end(); }
});

test('new ids: a number that another branch claimed is refused before that branch is pushed', () => {
  const w = world();
  try {
    git(w.repo, 'branch', 'theirs');
    claim(w.repo, ['BL-2'], { branch: 'theirs' });
    w.push(w.repo, 'mine', w.start + item('BL-2', 'A stopped release goes on without a person'));
    const [line, ...rest] = w.check();
    assert.match(line, /^BL-2 is already used by a claim of theirs.*; BL-3 is free$/u);
    assert.equal(rest.length, 0);
  } finally { w.end(); }
});

test('new ids: a branch that carries on the claimed item of another branch is not refused', () => {
  const w = world();
  try {
    const theirs = w.start + item('BL-2', 'Charts show the last seven days of memory use');
    claim(w.repo, ['BL-2'], { branch: 'theirs' });
    w.push(w.repo, 'theirs', theirs);
    git(w.repo, 'push', '-q', 'origin', ':theirs'); // only on this PC
    w.push(w.repo, 'mine', theirs + 'more\n');
    assert.deepEqual(w.check(), []);
    w.push(w.repo, 'mine2', w.start + item('BL-2', 'A stopped release goes on without a person'));
    git(w.repo, 'push', '-q', 'origin', ':mine');
    assert.match(w.check()[0], /^BL-2 is already used by a claim of theirs/u, 'another item under that number still is');
  } finally { w.end(); }
});

test('new ids: the branch that holds the claim keeps the number, and the other one is refused', () => {
  const w = world();
  try {
    w.push(w.repo, 'theirs', w.start + item('BL-2', 'Charts show the last seven days of memory use'));
    w.push(w.repo, 'mine', w.start + item('BL-2', 'A stopped release goes on without a person'));
    assert.equal(w.check().length, 1, 'nobody claimed it');
    claim(w.repo, ['BL-2'], { branch: 'mine' });
    const said = [];
    assert.deepEqual(w.check({ log: (l) => said.push(l) }), []);
    assert.match(said.join('\n'), /BL-2 stays yours; branch theirs uses it for another item/u);
    git(w.repo, 'checkout', '-q', 'theirs');
    assert.equal(w.check().length, 1);
  } finally { w.end(); }
});

test('new ids: a branch stacked on the holder is not refused for a third branch that clashes', () => {
  const w = world();
  try {
    const held = w.start + item('BL-2', 'A stopped release goes on without a person');
    w.push(w.repo, 'third', w.start + item('BL-2', 'Charts show the last seven days of memory use'));
    w.push(w.repo, 'holder', held);
    claim(w.repo, ['BL-2'], { branch: 'holder' });
    w.push(w.repo, 'stacked', held + item('BL-3', 'Something of its own'));
    assert.deepEqual(w.check(), []);
  } finally { w.end(); }
});

test('new ids: the base stays where the gate read it, a deleted branch holds nothing, and git settings do not hide a clash', () => {
  const w = world();
  try {
    w.push(w.other, 'theirs', w.start + item('BL-2', 'Charts show the last seven days of memory use'));
    w.push(w.repo, 'mine', w.start + item('BL-2', 'A stopped release goes on without a person'));
    const base = git(w.repo, 'rev-parse', 'origin/develop');
    w.push(w.other, 'develop', w.start + 'later\n');
    for (const name of ['grep.lineNumber', 'grep.column']) git(w.repo, 'config', name, 'true');
    git(w.repo, 'config', 'color.ui', 'always');
    assert.equal(w.check().length, 1);
    assert.equal(git(w.repo, 'rev-parse', 'origin/develop'), base, 'develop moved on origin, not here');
    git(w.other, 'push', '-q', 'origin', ':theirs');
    assert.deepEqual(w.check(), []);
    assert.equal(w.check({ fetch: false }).length, 1, 'without the network the copy here is all there is');
  } finally { w.end(); }
});

test('new ids: the real clash of 23 Dec 2026, and the small helpers', () => {
  const release = '- [ ] **BL-1304** [Must, factory, release blocker, 2026-12-23] A release that stops in its first check for a plainly transient reason runs once more by itself with every check, recorded first.';
  const charts = '- [ ] **BL-1304** [Must, 2026-12-23, BL-1240 area] The collector check compares every chart with the numbers in a real recording and names the ones that differ.';
  assert.equal(sameItem(release, charts), false);
  assert.equal(sameItem(release, release.replace('- [ ]', '- [x]').replace('Must, factory', 'Done')), true);
  assert.deepEqual([...definitions('```\n- [ ] **BL-9** x\n```\nsee BL-8\n### BL-7 Lane\n').keys()], ['BL-7']);
  assert.equal(nextFree(['BL-9', 'BL-10a', 'SWP-99-1']), 'BL-11');
});
