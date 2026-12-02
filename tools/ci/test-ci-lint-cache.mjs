// Self-test for how .github/workflows/ci.yml keeps the built golangci-lint between runs (RV-CI-2).
// Run: node tools/ci/test-ci-lint-cache.mjs            checks ci.yml, then proves each rule fails when ci.yml is broken on purpose
//      node tools/ci/test-ci-lint-cache.mjs <file.yml>  checks one workflow file: prints its problems and exits 1 when there are any
//
// What it holds in place: the tool is built from source with the module's Go (a released binary refuses a module on a newer Go), so
// the cache key must name BOTH the tool version and the Go version, the install must run only when the cache had no copy, the
// copy must be saved right after the build, and the restore and the save must use one key and one folder. A key without the Go
// version would hand a binary built by an old Go to a job that has a new one; an install that always runs makes the cache pointless.
import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const here = path.dirname(fileURLToPath(import.meta.url))

// The steps (as text blocks) of one job.
export function stepsOf(text, job) {
  const lines = text.split(/\r?\n/)
  const start = lines.findIndex((l) => l === `  ${job}:`)
  if (start < 0) return []
  let end = lines.length
  for (let i = start + 1; i < lines.length; i++) if (/^ {2}[A-Za-z0-9_-]+:\s*$/.test(lines[i])) { end = i; break }
  const steps = []
  let cur = null
  for (const l of lines.slice(start + 1, end)) {
    const m = l.match(/^ {6}- name:\s*(.*)$/)
    if (m) { cur = { name: m[1], text: '' }; steps.push(cur) }
    if (cur) cur.text += l + '\n'
  }
  return steps
}

// Problems with the lint-tool steps of a job, as sentences.
export function problems(text, job = 'linux-gates') {
  const bad = []
  const steps = stepsOf(text, job)
  const find = (re) => steps.find((s) => re.test(s.name))
  const where = find(/lint tool, which version/)
  const restore = find(/lint tool, restore/)
  const install = find(/install golangci-lint/)
  const save = find(/lint tool, save/)
  const check = find(/lint tool, check the restored copy/)
  if (!where || !restore || !check || !install || !save) return [`${job}: a step is missing (found: ${steps.map((s) => s.name).join(' | ')})`]
  const order = [where, restore, check, install, save].map((s) => steps.indexOf(s))
  if (order.some((v, i) => i > 0 && v <= order[i - 1])) bad.push('the steps are not in the order where, restore, check, install, save')
  if (steps.indexOf(install) > steps.findIndex((s) => /^Go - lint \(/.test(s.name))) bad.push('the lint step runs before the install')
  if (!/\$\(go env GOVERSION\)/.test(where.text)) bad.push('the key does not hold the Go version (go env GOVERSION)')
  if (!/key=golangci-lint-\$\{version\}-/.test(where.text)) bad.push('the key does not hold the tool version')
  if (!/version=v\d+\.\d+\.\d+/.test(where.text)) bad.push('the tool version is not written once as vX.Y.Z')
  if (!/GITHUB_PATH/.test(where.text)) bad.push('the cached folder is not put on PATH (it must be, on a hit and on a miss)')
  // Install: on a miss, or when the restored copy failed the check. Save: only on a miss (never under the key of a bad copy), only on a
  // master or develop push (like the other cache saves: a pull request never writes the shared cache), and only when the job is still green.
  if (!/if:\s*\$\{\{\s*steps\.golangci-cache\.outputs\.cache-hit != 'true' \|\| steps\.golangci-check\.outputs\.ok != 'true'\s*\}\}/.test(install.text)) bad.push('the install does not run only on a cache miss or a failed check')
  if (!/steps\.golangci-cache\.outputs\.cache-hit != 'true'/.test(save.text) || /golangci-check/.test(save.text)) bad.push('the save does not run only on a cache miss')
  if (!/if:[^\n]*github\.ref == 'refs\/heads\/master' \|\| github\.ref == 'refs\/heads\/develop'/.test(save.text)) bad.push('the save has no master/develop ref guard')
  if (!/if:[^\n]*success\(\)/.test(save.text)) bad.push('the save does not require success()')
  if (!/if:\s*\$\{\{\s*steps\.golangci-cache\.outputs\.cache-hit == 'true'\s*\}\}/.test(check.text)) bad.push('the check does not run on a cache hit')
  if (!/golangci-lint"? version/.test(check.text) || !/GOLANGCI_LINT_VERSION#v/.test(check.text)) bad.push('the check does not compare `golangci-lint version` with the expected version without the leading v')
  if (!/grep -qxF /.test(check.text)) bad.push('the check does not match the version as a whole word (2.1.6 must not match 2.1.60)')
  if (!/head -n 1/.test(check.text)) bad.push('the check does not cut the tool output to one line before it goes into a ::warning:: text')
  if (!/ok=false/.test(check.text) || !/ok=true/.test(check.text)) bad.push('the check does not report ok=true or ok=false')
  if (!/\$\{RUNNER_ARCH\}/.test(where.text)) bad.push('the key does not hold the runner CPU (RUNNER_ARCH)')
  if (!/\$\{ImageOS/.test(where.text)) bad.push('the key does not hold the runner image (ImageOS)')
  if (!/GOBIN:\s*\$\{\{\s*steps\.golangci\.outputs\.bin\s*\}\}/.test(install.text)) bad.push('the install does not build into the cached folder (GOBIN)')
  if (!/@\$\{GOLANGCI_LINT_VERSION\}/.test(install.text)) bad.push('the install does not read the version the key was made from')
  for (const [what, s] of [['restore', restore], ['save', save]]) {
    if (!/path:\s*\$\{\{\s*steps\.golangci\.outputs\.bin\s*\}\}/.test(s.text)) bad.push(`${what} does not use the cached folder`)
    if (!/key:\s*\$\{\{\s*steps\.golangci\.outputs\.key\s*\}\}/.test(s.text)) bad.push(`${what} does not use the key from the where step`)
    if (!/uses:\s*actions\/cache\/(restore|save)@[0-9a-f]{40}\b/.test(s.text)) bad.push(`${what} is not pinned to a commit`)
  }
  return bad
}

const ciPath = path.join(here, '..', '..', '.github', 'workflows', 'ci.yml')
const target = process.argv[2]

// One file: the real check, with an exit code (this is what the mutation runs below execute).
if (target) {
  const found = problems(fs.readFileSync(path.resolve(target), 'utf8'))
  if (found.length > 0) { console.error(found.join('\n')); process.exit(1) }
  console.log('ci lint cache: ok')
  process.exit(0)
}

const ci = fs.readFileSync(ciPath, 'utf8')
assert.deepEqual(problems(ci), [], 'ci.yml lint tool cache')

// The checker catches what it is for (BL-666): each edit breaks a copy of ci.yml on purpose, and the real script is run on that copy in
// a child process. The run must fail (exit 1) with the sentence for that rule. An edit that changes nothing proves nothing, so it fails the test too.
const mutants = [
  ['Go version left out of the key', (t) => t.replace('noimage}-$(go env GOVERSION)', 'noimage}'), /Go version/],
  ['install always runs', (t) => t.replace(/ \|\| steps\.golangci-check\.outputs\.ok != 'true'/, ''), /install does not run only on a cache miss or a failed check/],
  ['save has no ref guard', (t) => t.replace(/ \&\& \(github\.ref == 'refs\/heads\/master' \|\| github\.ref == 'refs\/heads\/develop'\) \&\& steps\.golangci-cache/, ' && steps.golangci-cache'), /ref guard/],
  ['runner CPU left out of the key', (t) => t.replace('-${RUNNER_ARCH}-', '-'), /RUNNER_ARCH/],
  ['leading v kept in the version compare', (t) => t.replace('GOLANGCI_LINT_VERSION#v', 'GOLANGCI_LINT_VERSION'), /expected version without the leading v/],
  ['version not matched as a whole word', (t) => t.replace('grep -qxF ', 'grep -qF '), /whole word/],
  ['tool output not cut to one line', (t) => t.replace('head -n 1', 'cat'), /one line/],
  ['check step renamed', (t) => t.replace('Go - lint tool, check the restored copy', 'Go - something else'), /a step is missing/],
  ['install not built into the cached folder', (t) => t.replace('GOBIN: ${{ steps.golangci.outputs.bin }}', 'X: 1'), /GOBIN/],
  ['tool version left out of the key', (t) => t.replace('key=golangci-lint-${version}-', 'key=golangci-lint-'), /tool version/],
  ['cached folder not put on PATH', (t) => t.replace(/echo "\$\{bin\}" >> "\$GITHUB_PATH"/, 'true'), /PATH/],
  ['save step renamed', (t) => t.replace('Go - lint tool, save', 'Go - something else'), /a step is missing/],
]
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'lint-cache-mutant-'))
const runScript = (file) => spawnSync(process.execPath, [fileURLToPath(import.meta.url), file], { encoding: 'utf8' })
try {
  // The real file passes through the same command line.
  const clean = runScript(ciPath)
  assert.equal(clean.status, 0, `the script rejects ci.yml: ${clean.stderr}`)
  mutants.forEach(([label, edit, rule], n) => {
    const mutated = edit(ci)
    assert.notEqual(mutated, ci, `${label}: the edit changed nothing in ci.yml, so it proves nothing (update the mutant)`)
    const file = path.join(dir, `ci-${n}.yml`)
    fs.writeFileSync(file, mutated)
    const r = runScript(file)
    assert.equal(r.status, 1, `${label}: the script accepted a broken ci.yml (exit ${r.status})`)
    assert.match(r.stderr, rule, `${label}: the script failed, but not with the sentence for this rule`)
  })
} finally {
  fs.rmSync(dir, { recursive: true, force: true })
}
console.log('ci lint cache: ok')
