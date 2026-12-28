// The local Linux leg (docs/ci/LOCAL-PIPELINE.md) mounts the checkout from Windows. Tests there are slow, and one that starts background
// processes hung. So a run in that container first makes a copy on the container's own disk, and runs from the copy.
//
// The copy is the working tree, not only HEAD: for a pull request Home Stretch has put the base's content over the protected paths
// (tools/ci and others), and a plain checkout would bring the pull request's own version back. Unchanged files come from git's objects
// (reading them all over the mount took 138 s); every file git cannot say is unchanged is copied. Any failure throws, so a missing copy
// fails the step instead of testing something else.
import fs from 'node:fs'
import path from 'node:path'
import { spawnSync } from 'node:child_process'

// Only the local container has the runner's variable, Linux, and a worktree whose .git is a file. GitHub's checkout, a person's clone and
// the copy itself have a .git folder.
export function needsCopy(root, env = process.env, platform = process.platform) {
  return platform === 'linux' && env.LOCAL_CI_RUNNER === 'true' && fs.statSync(path.join(root, '.git'), { throwIfNoEntry: false })?.isFile() === true
}

function git(dir, ...args) {
  const done = spawnSync('git', ['-C', dir, ...args], { encoding: 'utf8', maxBuffer: 256 << 20, windowsHide: true })
  if (done.error || done.status !== 0) throw new Error(`linux copy: git ${args.join(' ')} failed: ${done.error?.message ?? (done.stderr.trim() || `exit ${done.status}`)}`)
  return done.stdout
}
const list = text => text.split('\0').filter(Boolean)

// copyTree makes `to` a repository with the same files as `from` (deleted, changed and untracked ones too) and the same HEAD, whose index
// is HEAD. Objects are read from the original, so history (HEAD^1) works and nothing is written there.
export function copyTree(from, to) {
  const head = git(from, 'rev-parse', '--verify', 'HEAD^{commit}').trim()
  const common = git(from, 'rev-parse', '--path-format=absolute', '--git-common-dir').trim()
  const origin = spawnSync('git', ['-C', from, 'config', '--get', 'remote.origin.url'], { encoding: 'utf8', windowsHide: true }).stdout.trim()
  fs.mkdirSync(to) // it must be new: files left from before would be tested too
  git(to, 'init', '-q')
  fs.writeFileSync(path.join(to, '.git/objects/info/alternates'), `${path.join(common, 'objects').replaceAll('\\', '/')}\n`)
  if (fs.existsSync(path.join(common, 'shallow'))) fs.copyFileSync(path.join(common, 'shallow'), path.join(to, '.git/shallow'))
  git(to, 'update-ref', '--no-deref', 'HEAD', head)
  if (origin) git(to, 'remote', 'add', 'origin', origin)
  git(to, '-c', 'core.autocrlf=false', 'reset', '-q', '--hard', 'HEAD')

  // What differs from HEAD. diff-index lists every file whose size or time is not the one git recorded, without comparing the content, so
  // a doubt is a copy. checkStat=minimal and trustctime: owner, inode and ctime are never the same through the mount.
  const changed = list(git(from, '-c', 'core.checkStat=minimal', '-c', 'core.trustctime=false', '-c', 'core.fileMode=false', 'diff-index', '--name-only', '--no-renames', '-z', 'HEAD', '--'))
  const files = new Set([...changed, ...list(git(from, 'ls-files', '--others', '-z'))])
  // Every file on a Windows mount looks executable. Git's own record says which are.
  const executable = new Set(list(git(from, 'ls-files', '--stage', '-z')).filter(line => line.startsWith('100755 ')).map(line => line.slice(line.indexOf('\t') + 1)))
  for (const file of files) {
    const target = path.join(to, file)
    fs.rmSync(target, { force: true, recursive: true })
    if (!fs.lstatSync(path.join(from, file), { throwIfNoEntry: false })) continue
    fs.mkdirSync(path.dirname(target), { recursive: true })
    fs.copyFileSync(path.join(from, file), target)
    fs.chmodSync(target, executable.has(file) ? 0o755 : 0o644)
  }
  return { head, copied: files.size }
}
