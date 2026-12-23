// Conservative markers: instance/pipe/locator imports (including aliases), tests
// inside their implementation packages or cmd/audit-explorer, CreateMutex calls,
// real Unravis named-object strings, and a process-start/build call in a file
// naming the desktop build or .exe, or directly executing "unravis"/"audit-explorer".
// A package with such a file is listed with a why. The one exception is "runsUnlocked" (BL-1257): files, named one by one, that were
// proven to use only private names. A new marked file in the same package fails until it was checked too, and a named file that
// starts to use the app's real names fails at once.
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { execFileSync } from 'node:child_process'
import { defaultDesktopFile, readDesktopPackages } from './desktop-packages.mjs'

function marked(file, text) {
  if (/^(cmd\/audit-explorer|internal\/(instance|pipesec|pipesrv|locator))\//.test(file)) return true
  if (/"api-audit-explorer\/internal\/(instance|pipesec|pipesrv|locator)(?:\/[^"\s]+)?"/.test(text)) return true
  if (/\bCreateMutex(?:Ex)?\s*\(/.test(text)) return true
  if (/(?:Local|Global)\\+Unravis(?:Demo)?App\.|\\+\.\\+pipe\\+unravis\.(?:ui|ag)\./i.test(text)) return true
  if (/exec\.Command(?:Context)?\([^)]*["`](?:audit-explorer|unravis)["`]/.test(text)) return true
  return /(?:exec\.Command(?:Context)?|\.Start)\s*\(/.test(text) && /(?:cmd[\\/]audit-explorer|["`][^"`\r\n]*[\\/](?:audit-explorer|unravis)\.exe|["`](?:audit-explorer|unravis)\.exe["`])/.test(text)
}
const realNames = /\bCurrentNames\s*\(|(?:Local|Global)\\+Unravis(?:Demo)?App\.|Global\\+UnravisSetupRun|\bListenPipe\s*\(|\bpipes(?:rv|ec)\.(?:Listen|Dial)\w*\s*\(/i
function check(files, desktop, exists, unlocked = []) {
  const free = new Set()
  for (const u of unlocked) {
    assert.ok(u.package && u.why?.trim() && u.files?.length, 'a runsUnlocked entry needs package, why and files')
    assert.ok(!desktop.has(u.package), `${u.package} is both locked and unlocked in tools/ci/desktop-packages.json`)
    for (const f of u.files) free.add(u.package.replace(/^api-audit-explorer\//, '') + '/' + f)
  }
  const seen = new Set(files.map(([file]) => file))
  for (const f of free) assert.ok(seen.has(f), `runsUnlocked names a file that does not exist: ${f}`)
  for (const pkg of desktop) assert.ok(exists(pkg), `listed desktop package does not exist: ${pkg}`)
  for (const [file, text] of files) {
    const pkg = 'api-audit-explorer' + (path.posix.dirname(file) === '.' ? '' : '/' + path.posix.dirname(file))
    if (free.has(file)) assert.ok(!realNames.test(text), `${file}: uses a real shared name of the app, so ${pkg} needs the desktop lock again`)
    // The real system object of the setup, then its machine-wide lock or quit event: no name shows in the test text.
    if (!desktop.has(pkg)) assert.ok(!/\bsetupLock\s*\(/.test(text) && !(/\bNewOSSystem\s*\(/.test(text) && /\.(?:AskQuit|Lock)\s*\(/.test(text)), `${file}: uses the real setup lock or quit event, so ${pkg} needs the desktop lock again`)
    if (!free.has(file) && marked(file, text)) assert.ok(desktop.has(pkg), `${file}: add ${pkg} with a why to tools/ci/desktop-packages.json`)
  }
}
const root = path.resolve(import.meta.dirname, '../..')
const desktop = readDesktopPackages()
const unlocked = JSON.parse(fs.readFileSync(defaultDesktopFile, 'utf8')).runsUnlocked
// Include untracked tests too; never traverse sql, generated dependencies or secrets.
const names = execFileSync('git', ['ls-files', '-z', '--cached', '--others', '--exclude-standard', '--', '*_test.go', ':!:sql/**'], {cwd: root, encoding:'utf8'}).split('\0').filter(Boolean)
const files = [...new Set(names)].map(file => [file, fs.readFileSync(path.join(root, file), 'utf8')])
check(files, desktop, pkg => {
  const dir = path.join(root, pkg.replace(/^api-audit-explorer\/?/, ''))
  return fs.existsSync(dir) && fs.readdirSync(dir).some(f => f.endsWith('.go'))
}, unlocked)
// runsUnlocked covers the named files only.
const one = [{package: 'api-audit-explorer/internal/new', why: 'fixture', files: ['a_test.go']}], uses = 'import "api-audit-explorer/internal/instance"'
const tryUnlocked = (list, u = one, d = desktop) => () => check(list, d, () => true, u)
assert.doesNotThrow(tryUnlocked([['internal/new/a_test.go', uses]]))
assert.throws(tryUnlocked([['internal/new/a_test.go', uses], ['internal/new/b_test.go', uses]]), /b_test\.go: add api-audit-explorer\/internal\/new/)
assert.throws(tryUnlocked([['internal/new/a_test.go', uses + '\nn, _ := instance.CurrentNames(app)']]), /real shared name/)
assert.throws(tryUnlocked([['internal/new/a_test.go', 'const n = `Global\\UnravisSetupRun`']]), /real shared name/)
assert.throws(tryUnlocked([['internal/new/a_test.go', 'l, err := pipesrv.Listen(name)']]), /real shared name/)
assert.throws(tryUnlocked([['internal/new/a_test.go', uses], ['internal/new/b_test.go', 's, err := NewOSSystem()\ns.Lock()']]), /real setup lock or quit event/)
assert.doesNotThrow(tryUnlocked([['internal/new/a_test.go', uses], ['internal/new/b_test.go', 's, err := NewOSSystem()\nif s.AskQuit == nil {']]))
assert.throws(tryUnlocked([['internal/new/a_test.go', uses], ['internal/other/b_test.go', 's, err := setup.NewOSSystem()\ns.Lock()']]), /internal\/other needs the desktop lock/)
assert.throws(tryUnlocked([['internal/new/a_test.go', uses], ['internal/new/b_test.go', 'free, err := setupLock()']]), /real setup lock or quit event/)
// A pipe path as plain data in a record opens nothing.
assert.doesNotThrow(tryUnlocked([['internal/new/a_test.go', uses + ' // `\\\\.\\pipe\\unravis.ui.` + nonce']]))
assert.throws(tryUnlocked([]), /does not exist: internal\/new\/a_test\.go/)
assert.throws(tryUnlocked([['internal/new/a_test.go', uses]], one, new Set([one[0].package])), /both locked and unlocked/)
assert.throws(tryUnlocked([['internal/new/a_test.go', uses]], [{...one[0], why: ' '}]), /needs package, why and files/)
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
assert.ok(fs.readFileSync(path.join(root,'tools/ci/tool-tests.txt'),'utf8').includes('node tools/ci/test-desktop-packages.mjs'))
console.log(`desktop packages: ok (${desktop.size} packages, ${files.length} test files scanned)`)
