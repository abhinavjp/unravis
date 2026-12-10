// Offline test for auto-start.mjs: builds temp git repos and runs the CLI and the API in them.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { configureGitIdentity, installGitIdentity } from './git-test-helper.mjs';
import { autoStart, branchToItem, findBacklogIds } from './auto-start.mjs';
import { validateState } from './lib/state.mjs';

const here = dirname(fileURLToPath(import.meta.url));
const script = resolve(here, 'auto-start.mjs');
const dirs = [];
const restoreGitIdentity = installGitIdentity();

const git = (cwd, ...args) => {
  const r = spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', '-c', 'commit.gpgsign=false', ...args], { cwd, encoding: 'utf8' });
  assert.equal(r.status, 0, `git ${args.join(' ')}: ${r.stderr}`);
  return r.stdout;
};
const put = (cwd, file, text = 'x\n') => { mkdirSync(dirname(join(cwd, file)), { recursive: true }); writeFileSync(join(cwd, file), text); };
const readJson = (cwd, file) => JSON.parse(readFileSync(join(cwd, file), 'utf8'));

/** Repo on main with a backlog, then `branch` with `files` committed using `message`. */
function repo({ branch = 'claude/project-thread-abc123', files = { 'internal/x/a.go': 'package x\n' }, message = 'BL-123 do thing' } = {}) {
  const cwd = mkdtempSync(join(tmpdir(), 'autostart-'));
  dirs.push(cwd);
  git(cwd, 'init', '-q', '-b', 'main');
  configureGitIdentity(cwd);
  put(cwd, 'docs/BACKLOG.md', '- [ ] **BL-123** x\n');
  put(cwd, 'README.md');
  mkdirSync(join(cwd, 'tools/factory'), { recursive: true });
  copyFileSync(join(here, 'routing.json'), join(cwd, 'tools/factory/routing.json'));
  git(cwd, 'add', '-A'); git(cwd, 'commit', '-q', '-m', 'base');
  git(cwd, 'checkout', '-q', '-b', branch);
  for (const [p, t] of Object.entries(files)) put(cwd, p, t);
  git(cwd, 'add', '-A'); git(cwd, 'commit', '-q', '-m', message);
  return cwd;
}
const start = (cwd, extra = {}) => autoStart({ root: cwd, base: 'main', ...extra });
const cli = (cwd, ...args) => {
  const r = spawnSync('node', [script, '--base', 'main', '--root', cwd, ...args], { cwd, encoding: 'utf8' });
  return { code: r.status, out: r.stdout + r.stderr };
};

try {
  // pure helpers
  assert.equal(branchToItem('claude/Project_Thread-ABC123'), 'project-thread-abc123');
  assert.equal(branchToItem('feat/'), 'feat');
  assert.equal(branchToItem('fix/a/b'), 'a-b');
  assert.equal(branchToItem('x'.repeat(60)).length, 48);
  assert.match(branchToItem('///'), /^branch-[0-9a-f]{8}$/);
  assert.equal(branchToItem('feat/a', ['a', 'a-2']), 'a-3');
  assert.deepEqual(findBacklogIds(['bl-2 and BL-1 BL-2', 'BL-9'], '- **BL-1**\n- **BL-2**'), ['BL-1', 'BL-2']);
  assert.deepEqual(findBacklogIds(['BL-9'], null), ['BL-9']);

  // product change creates an item
  {
    const cwd = repo({ message: 'BL-123 do thing\n\nalso BL-999' });
    const r = start(cwd);
    assert.equal(r.kind, 'created');
    assert.equal(r.item, 'project-thread-abc123');
    const file = '.forge/project-thread-abc123/state.json';
    const s = readJson(cwd, file);
    assert.equal(s.stage, 'implement');
    assert.equal(s.title, 'BL-123 do thing');
    assert.equal(s.links.branch, 'claude/project-thread-abc123');
    assert.deepEqual(s.links.backlog, ['BL-123']);
    validateState(s);

    // second run: skipped, file unchanged
    const before = readFileSync(join(cwd, file), 'utf8');
    const again = start(cwd);
    assert.equal(again.kind, 'skipped');
    assert.equal(again.item, 'project-thread-abc123');
    assert.equal(readFileSync(join(cwd, file), 'utf8'), before);
    const out = cli(cwd);
    assert.equal(out.code, 0);
    assert.match(out.out, /^auto-start: skipped project-thread-abc123/);
  }

  // docs-only change
  {
    const cwd = repo({ files: { 'docs/a.md': 'a\n' } });
    assert.equal(start(cwd).kind, 'skipped');
    assert.equal(existsSync(join(cwd, '.forge')), false);
  }

  // protected branches
  for (const b of ['main', 'develop']) {
    const cwd = repo({ branch: b === 'main' ? 'other' : b });
    const r = start(cwd, { branch: b });
    assert.equal(r.kind, 'skipped');
    assert.equal(existsSync(join(cwd, '.forge')), false);
  }

  // linked by --pr
  {
    const cwd = repo();
    put(cwd, '.forge/old/state.json', JSON.stringify({ schema: 1, item: 'old', stage: 'done', links: { pr: 42, branch: 'zzz', thread: null, backlog: [] } }));
    put(cwd, '.forge/bad/state.json', '{not json');
    const r = start(cwd, { pr: 42 });
    assert.equal(r.kind, 'skipped');
    assert.equal(r.item, 'old');
    assert.equal(existsSync(join(cwd, '.forge/project-thread-abc123')), false);
    assert.equal(readJson(cwd, '.forge/old/state.json').links.pr, 42);
  }

  // --pr is stored on creation
  {
    const cwd = repo();
    start(cwd, { pr: '7' });
    assert.equal(readJson(cwd, '.forge/project-thread-abc123/state.json').links.pr, 7);
  }

  // name collision
  {
    const cwd = repo();
    put(cwd, '.forge/project-thread-abc123/state.json', JSON.stringify({ schema: 1, item: 'project-thread-abc123', stage: 'plan', links: { pr: null, branch: 'other/branch', thread: null, backlog: [] } }));
    const r = start(cwd);
    assert.equal(r.kind, 'created');
    assert.equal(r.item, 'project-thread-abc123-2');
  }

  // dry run
  {
    const cwd = repo();
    const r = start(cwd, { dryRun: true });
    assert.equal(r.kind, 'dry-run');
    assert.equal(existsSync(join(cwd, '.forge')), false);
    const c = cli(cwd, '--dry-run');
    assert.equal(c.code, 0);
    assert.match(c.out, /dry-run/);
    assert.equal(existsSync(join(cwd, '.forge')), false);
  }

  // --commit touches only the state file
  {
    const cwd = repo();
    put(cwd, 'other.txt', 'staged\n');
    git(cwd, 'add', 'other.txt');
    const count = () => Number(git(cwd, 'rev-list', '--count', 'HEAD').trim());
    const before = count();
    const c = cli(cwd, '--commit');
    assert.equal(c.code, 0, c.out);
    assert.match(c.out, /^auto-start: created project-thread-abc123 at implement \(links: branch, BL-123\)/);
    assert.equal(count(), before + 1);
    assert.equal(git(cwd, 'show', '--name-only', '--format=', 'HEAD').trim(), '.forge/project-thread-abc123/state.json');
    assert.equal(git(cwd, 'diff', '--cached', '--name-only').trim(), 'other.txt');
  }

  // routing check: fails before, passes after
  {
    const cwd = repo();
    const route = () => spawnSync('node', [resolve(here, 'check-routing.mjs'), '--base', 'main', '--head', 'HEAD',
      '--branch', 'claude/project-thread-abc123', '--today', '2099-01-01'], { cwd, encoding: 'utf8' });
    const pre = route();
    assert.equal(pre.status, 1, pre.stdout);
    assert.equal(cli(cwd).code, 0);
    const post = route();
    assert.equal(post.status, 0, post.stdout + post.stderr);
    assert.match(post.stdout, /routing ok/);
  }
} finally {
  for (const d of dirs) rmSync(d, { recursive: true, force: true });
  restoreGitIdentity();
}
console.log('ok');
