// Conservative markers: instance/pipe/locator imports (including aliases), tests
// inside their implementation packages or cmd/audit-explorer, CreateMutex calls,
// real Unravis named-object strings, and a process-start/build call in a file
// naming the desktop build or .exe, or directly executing "unravis"/"audit-explorer".
// No exceptions for fakes or private names: list the package with a why instead.
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { readDesktopPackages } from './desktop-packages.mjs'

function marked(file, text) {
  if (/^(cmd\/audit-explorer|internal\/(instance|pipesec|pipesrv|locator))\//.test(file)) return true
  if (/"api-audit-explorer\/internal\/(instance|pipesec|pipesrv|locator)(?:\/[^"\s]+)?"/.test(text)) return true
  if (/\bCreateMutex(?:Ex)?\s*\(/.test(text)) return true
  if (/(?:Local|Global)\\+Unravis(?:Demo)?App\.|\\+\.\\+pipe\\+unravis\.(?:ui|ag)\./i.test(text)) return true
  if (/exec\.Command(?:Context)?\([^)]*["`](?:audit-explorer|unravis)["`]/.test(text)) return true
  return /(?:exec\.Command(?:Context)?|\.Start)\s*\(/.test(text) && /(?:cmd[\\/]audit-explorer|["`][^"`\r\n]*[\\/](?:audit-explorer|unravis)\.exe|["`](?:audit-explorer|unravis)\.exe["`])/.test(text)
}
function check(files, desktop, exists) {
  for (const pkg of desktop) assert.ok(exists(pkg), `listed desktop package does not exist: ${pkg}`)
  for (const [file, text] of files) {
    const pkg = 'api-audit-explorer' + (path.posix.dirname(file) === '.' ? '' : '/' + path.posix.dirname(file))
    if (marked(file, text)) assert.ok(desktop.has(pkg), `${file}: add ${pkg} with a why to tools/ci/desktop-packages.json`)
  }
}
const root = path.resolve(import.meta.dirname, '../..')
const desktop = readDesktopPackages()
// Include untracked tests too; never traverse sql, generated dependencies or secrets.
const names = execFileSync('git', ['ls-files', '-z', '--cached', '--others', '--exclude-standard', '--', '*_test.go', ':!:sql/**'], {cwd: root, encoding:'utf8'}).split('\0').filter(Boolean)
const files = [...new Set(names)].map(file => [file, fs.readFileSync(path.join(root, file), 'utf8')])
check(files, desktop, pkg => {
  const dir = path.join(root, pkg.replace(/^api-audit-explorer\/?/, ''))
  return fs.existsSync(dir) && fs.readdirSync(dir).some(f => f.endsWith('.go'))
})
for (const text of [
  'import alias "api-audit-explorer/internal/instance"',
  'import "api-audit-explorer/internal/pipesec/pipesectest"',
  'windows.CreateMutex(nil, false, name)',
  'exec.Command("go", "build", "./cmd/audit-explorer")',
  'exec.Command("unravis").Start()',
  'const name = `Local\\UnravisApp.SID`',
  'exe := filepath.Join(dir, "unravis.exe"); exec.Command(exe).Start()',
]) {
  assert.throws(() => check([['internal/new/test_test.go',text]], desktop, () => true), /add api-audit-explorer\/internal\/new/)
}
assert.throws(() => check([], new Set(['m/missing']), () => false), /does not exist/)
// Mutant: removing a required entry cannot silently leave it unlocked.
const mutant = new Set(desktop); mutant.delete('api-audit-explorer/cmd/audit-explorer')
assert.throws(() => check(files, mutant, () => true), /add api-audit-explorer\/cmd\/audit-explorer/)
assert.ok(fs.readFileSync(path.join(root,'.github/workflows/fast-gate.yml'),'utf8').includes('node tools/ci/test-desktop-packages.mjs'))
console.log(`desktop packages: ok (${desktop.size} packages, ${files.length} test files scanned)`)
