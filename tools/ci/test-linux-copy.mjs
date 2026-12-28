// Tests of linux-copy.mjs: the copy the tool tests run from in the local Linux container is the working tree, not a new checkout.
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import test from 'node:test'
import { copyTree, needsCopy } from './linux-copy.mjs'

const git = (dir, ...args) => {
  const r = spawnSync('git', ['-C', dir, '-c', 'user.name=t', '-c', 'user.email=t@example.invalid', '-c', 'core.autocrlf=false', '-c', 'commit.gpgsign=false', ...args], { encoding: 'utf8', windowsHide: true })
  assert.equal(r.status, 0, r.stderr)
  return r.stdout.trim()
}

// A worktree of a repository with two commits, like the checkout of a Home Stretch job.
function worktree(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'linux-copy-'))
  t.after(() => fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5 }))
  const main = path.join(dir, 'main')
  fs.mkdirSync(path.join(main, 'sub'), { recursive: true })
  git(main, 'init', '-q')
  git(main, 'config', 'core.fileMode', 'false') // like Git for Windows, which makes the real checkouts
  const put = files => { for (const [name, text] of Object.entries(files)) fs.writeFileSync(path.join(main, name), text) }
  put({ same: 'same\n', 'run.sh': 'one\n', gone: 'gone\n', 'sub/protected': 'base\n', '.gitignore': 'ignored\n' })
  git(main, 'add', '.')
  git(main, 'update-index', '--chmod=+x', 'run.sh')
  git(main, 'commit', '-qm', 'base')
  put({ 'sub/protected': 'pull request\n' })
  git(main, 'commit', '-qam', 'change')
  git(main, 'remote', 'add', 'origin', 'https://example.invalid/r.git')
  const wt = path.join(dir, 'wt')
  git(main, 'worktree', 'add', '-q', '--detach', wt)
  return { dir, wt, read: name => fs.readFileSync(path.join(dir, 'copy', name), 'utf8') }
}

test('only the local container needs the copy', t => {
  const { dir, wt } = worktree(t)
  const local = { LOCAL_CI_RUNNER: 'true' }
  assert.equal(needsCopy(wt, local, 'linux'), true)
  assert.equal(needsCopy(wt, {}, 'linux'), false, 'GitHub')
  assert.equal(needsCopy(wt, local, 'win32'), false, 'the Windows host')
  assert.equal(needsCopy(path.join(dir, 'main'), local, 'linux'), false, 'a clone, and so the copy itself')
  assert.equal(needsCopy(path.join(dir, 'none'), local, 'linux'), false)
})

test('the copy has the working tree: base content over the pull request, deletions and new files, at the same commit', t => {
  const { dir, wt, read } = worktree(t)
  git(wt, 'checkout', '-q', 'HEAD^1', '--', 'sub/protected') // how the runner puts the base's content back
  fs.writeFileSync(path.join(wt, 'run.sh'), 'two\n') // same size as before: only the time and content differ
  fs.utimesSync(path.join(wt, 'run.sh'), new Date(), new Date(Date.now() + 5000))
  fs.rmSync(path.join(wt, 'gone'))
  fs.mkdirSync(path.join(wt, 'new dir'))
  fs.writeFileSync(path.join(wt, 'new dir/new'), 'new\n')
  fs.writeFileSync(path.join(wt, 'ignored'), 'ignored\n')
  if (process.platform !== 'win32') fs.chmodSync(path.join(wt, 'sub/protected'), 0o755) // as every file looks through the mount
  const head = git(wt, 'rev-parse', 'HEAD')
  const before = git(wt, 'status', '--short')

  const copy = path.join(dir, 'copy')
  assert.equal(copyTree(wt, copy).head, head)

  assert.equal(read('sub/protected'), 'base\n')
  assert.equal(read('run.sh'), 'two\n')
  assert.equal(read('same'), 'same\n')
  assert.equal(read('new dir/new'), 'new\n')
  assert.equal(read('ignored'), 'ignored\n')
  assert.equal(fs.existsSync(path.join(copy, 'gone')), false)
  assert.equal(git(copy, 'rev-parse', 'HEAD'), head)
  assert.equal(git(copy, 'show', 'HEAD:sub/protected'), 'pull request', 'HEAD is the merge under test')
  assert.equal(git(copy, 'show', 'HEAD^1:sub/protected'), 'base', 'history is there')
  assert.equal(git(copy, 'remote', 'get-url', 'origin'), 'https://example.invalid/r.git')
  assert.equal(git(copy, 'diff', '--cached', '--name-only'), '', 'the index is HEAD')
  assert.equal(git(wt, 'status', '--short'), before, 'the original is as it was')
  if (process.platform !== 'win32') {
    assert.equal(fs.statSync(path.join(copy, 'run.sh')).mode & 0o111, 0o111)
    assert.equal(fs.statSync(path.join(copy, 'sub/protected')).mode & 0o111, 0)
  }
})

test('a copy that cannot be made is an error, never a pass', t => {
  const { dir, wt } = worktree(t)
  fs.mkdirSync(path.join(dir, 'copy'))
  assert.throws(() => copyTree(wt, path.join(dir, 'copy')), /EEXIST/u)
  const nested = path.join(wt, 'nested') // git lists another repository as one name, which cannot be copied as a file
  fs.mkdirSync(nested)
  git(nested, 'init', '-q')
  git(nested, 'commit', '-q', '--allow-empty', '-m', 'nested')
  assert.throws(() => copyTree(wt, path.join(dir, 'third')), { syscall: /copyfile/u })
  assert.throws(() => copyTree(path.join(dir, 'none'), path.join(dir, 'other')), /linux copy: git .* failed/u)
})
