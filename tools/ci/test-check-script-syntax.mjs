import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'

const script = fileURLToPath(new URL('./check-script-syntax.mjs', import.meta.url))
const repo = fileURLToPath(new URL('../../', import.meta.url))
// Keep this check in a required job with the compiler installed, even on e2e-only changes.
function wiringProblems(text) {
  const web = /^  web:\r?\n([\s\S]*?)(?=^  [\w-]+:|$(?![\s\S]))/m.exec(text)?.[1] ?? ''
  const steps = web.split(/^      - name: /m).slice(1)
  const install = steps.find(s => s.startsWith('Web - install\n') || s.startsWith('Web - install\r\n')) ?? ''
  const setup = steps.find(s => s.startsWith('Set up Node\n') || s.startsWith('Set up Node\r\n')) ?? ''
  const guard = steps.find(s => s.startsWith('Scripts - syntax guard and mutant self-test\n') || s.startsWith('Scripts - syntax guard and mutant self-test\r\n')) ?? ''
  const bad = []
  if (!install.includes('run: npm ci') || !install.includes('working-directory: web') || /^        if:/m.test(install)) bad.push('web install must be unconditional')
  if (!setup || /^        if:/m.test(setup)) bad.push('Node setup must be unconditional')
  if (!guard.includes('node tools/ci/check-script-syntax.mjs') || !guard.includes('node tools/ci/test-check-script-syntax.mjs') || /^        (?:if:|continue-on-error:|working-directory:)/m.test(guard)) bad.push('syntax guard must run unconditionally from the repo and fail the job')
  if (steps.indexOf(guard) <= steps.indexOf(install)) bad.push('syntax guard must follow install')
  return bad
}
for (const name of ['fast-gate.yml', 'ci.yml']) {
  const text = fs.readFileSync(path.join(repo, '.github/workflows', name), 'utf8')
  assert.deepEqual(wiringProblems(text), [], name)
  for (const [before, after] of [
    ['      - name: Web - install\n', '      - name: Web - install\n        if: false\n'],
    ['      - name: Set up Node\n', '      - name: Set up Node\n        if: false\n'],
    ['      - name: Scripts - syntax guard and mutant self-test\n', '      - name: Scripts - syntax guard and mutant self-test\n        continue-on-error: true\n'],
    ['node tools/ci/check-script-syntax.mjs', 'echo guard removed'],
    ['node tools/ci/test-check-script-syntax.mjs', 'echo self-test removed'],
  ]) {
    const normalized = text.replaceAll('\r\n', '\n')
    const start = normalized.indexOf('  web:\n')
    const mutant = normalized.slice(0, start) + normalized.slice(start).replace(before, after)
    assert.notEqual(mutant, normalized)
    assert.ok(wiringProblems(mutant).length, `${name}: reject ${after}`)
  }
}
console.log('script syntax workflow wiring and mutants: ok')
// The compiler comes from web/node_modules. CI always installs it first; a bare local worktree may not have it.
if (!fs.existsSync(path.join(repo, 'web/node_modules/typescript/package.json')) && !process.env.CI) {
  console.log('script syntax self-test: compiler cases SKIPPED (web/node_modules not installed; CI runs them)')
  process.exit(0)
}
const temp = fs.mkdtempSync(path.join(os.tmpdir(), 'script-syntax-'))
const run = root => {
  const result = spawnSync(process.execPath, [script, root], { encoding: 'utf8' })
  assert.ifError(result.error)
  return result
}
try {
  const fixtures = ['tools/e2e/specs/test.ts', 'tools/e2e/playwright.config.ts', 'tools/uiaudit/lib/test.js', 'tools/screens/test.mjs']
  for (const file of fixtures) {
    fs.mkdirSync(path.dirname(path.join(temp, file)), { recursive: true })
    fs.writeFileSync(path.join(temp, file), 'const good = "ok";\n')
  }
  // Unresolved names and incompatible types must pass: this is syntax only.
  fs.appendFileSync(path.join(temp, fixtures[0]), 'const value: number = "string"; missingFunction();\n')
  const good = run(temp)
  assert.equal(good.status, 0, good.stderr)
  for (const file of fixtures) {
    const target = path.join(temp, file), good = fs.readFileSync(target, 'utf8')
    fs.writeFileSync(target, 'const broken = "unterminated\n')
    const mutant = run(temp)
    assert.equal(mutant.status, 1, mutant.stderr)
    assert.ok(mutant.stderr.includes(`${file}:1:`), mutant.stderr)
    assert.match(mutant.stderr, /:\d+:\d+ Unterminated string literal/)
    fs.writeFileSync(target, good)
  }
  const real = run(repo)
  assert.equal(real.status, 0, real.stderr)
  console.log(real.stdout.trim())
} finally {
  fs.rmSync(temp, { recursive: true, force: true })
}
console.log('script syntax self-test: ok')
