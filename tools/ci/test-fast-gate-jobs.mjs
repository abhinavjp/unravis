// Self-test for the shape of .github/workflows/fast-gate.yml (CI-SPEED, docs/ci/CI-SPEED.md). Run: node tools/ci/test-fast-gate-jobs.mjs
//
// The Go work of the fast gate runs in parallel jobs. The required check is `fast-build`, so a job that judges the change but is not listed
// in its `needs` (or whose result it does not read) would stop gating without anyone noticing. This holds in place:
//   - every job except the advisory ones (lint, go-cover) is needed by fast-build, and fast-build reads each one's result;
//   - fast-build keeps `if: always()` (a skipped or failed job must still produce a result);
//   - go-tests is a 1..N matrix and every --of in it is N (a shard left out would drop packages);
//   - every job that reads HEAD^1 merges develop first for manual runs, through the one shared script.
// A mutation run proves each rule fails when the file is broken on purpose.
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { readJobs } from './test-ci-gating.mjs'
import { problems as lintProblems } from './test-ci-lint-cache.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const ADVISORY = new Set(['lint', 'go-cover'])

const jobText = (text, name) => {
  const m = new RegExp(String.raw`^  ${name}:\r?\n([\s\S]*?)(?=^  [A-Za-z0-9_-]+:\r?\n|(?![\s\S]))`, 'm').exec(text)
  return m ? m[1] : ''
}

export function problems(text) {
  const bad = []
  const jobs = readJobs(text)
  const gate = jobs['fast-build']
  if (!gate) return ['fast-build is missing']
  if (!/^\$\{\{\s*always\(\)\s*\}\}$/.test(gate.ifExpr ?? '')) bad.push('fast-build does not run with if: always()')
  const gateText = jobText(text, 'fast-build')
  for (const name of Object.keys(jobs)) {
    if (name === 'fast-build' || ADVISORY.has(name)) continue
    if (!gate.needs.includes(name)) bad.push(`fast-build does not need ${name}`)
    if (!new RegExp(`needs\.${name}\.result`).test(gateText)) bad.push(`fast-build does not read the result of ${name}`)
  }
  for (const name of gate.needs) if (!jobs[name]) bad.push(`fast-build needs ${name}, which is not a job`)
  for (const name of ADVISORY) if (gate.needs.includes(name)) bad.push(`${name} is advisory and must not gate fast-build`)

  const tests = jobText(text, 'go-tests')
  const mat = /shard: \[([^\]]*)\]/.exec(tests)
  if (!mat) bad.push('go-tests has no shard matrix')
  else {
    const n = mat[1].split(',').length
    const list = mat[1].split(',').map((s) => Number(s.trim()))
    if (list.some((v, i) => v !== i + 1)) bad.push('the go-tests matrix is not 1..N')
    const ofs = [...tests.matchAll(/--of (\d+)/g)].map((x) => Number(x[1]))
    if (ofs.length < 2 || ofs.some((x) => x !== n)) bad.push(`go-tests: every --of must be ${n} (found ${ofs})`)
    if (!tests.includes('name: go-tests (${{ matrix.shard }}/' + n + ')')) bad.push(`the go-tests job name does not show /${n}`)
  }

  for (const name of Object.keys(jobs)) {
    const t = jobText(text, name)
    if (!/HEAD\^1/.test(t) && !/fast-scope/.test(t) && !/diff-cover/.test(t)) continue
    if (!/bash tools\/ci\/fast-gate-merge-develop\.sh/.test(t)) bad.push(`${name} reads HEAD^1 but does not merge develop for manual runs`)
    if (!/fetch-depth: 2/.test(t) && name !== 'lint') bad.push(`${name} reads HEAD^1 but does not fetch 2 commits`)
  }
  for (const p of lintProblems(text, 'lint')) bad.push(`lint: ${p}`)
  return bad
}

const file = process.argv[2]
const real = fs.readFileSync(file ? path.resolve(file) : path.join(here, '..', '..', '.github', 'workflows', 'fast-gate.yml'), 'utf8')
assert.deepEqual(problems(real), [], 'fast-gate.yml')

const mutants = [
  ['go-tests left out of needs', (t) => t.replace(/needs: \[go, ci-tools, go-tests, web\]/, 'needs: [go, ci-tools, web]'), /does not need go-tests/],
  ['ci-tools left out of needs', (t) => t.replace(/needs: \[go, ci-tools, go-tests, web\]/, 'needs: [go, go-tests, web]'), /does not need ci-tools/],
  ['result of ci-tools not read', (t) => t.replaceAll('needs.ci-tools.result', 'needs.go.result'), /does not read the result of ci-tools/],
  ['always() dropped', (t) => t.replace(/(  fast-build:[\s\S]*?)if: \$\{\{ always\(\) \}\}/, '$1if: ${{ success() }}'), /always\(\)/],
  ['go-cover made a gate', (t) => t.replace(/needs: \[go, ci-tools, go-tests, web\]/, 'needs: [go, ci-tools, go-tests, go-cover, web]'), /advisory/],
  ['matrix grows but --of does not', (t) => t.replace('shard: [1, 2]', 'shard: [1, 2, 3]'), /--of/],
  ['--of changes in one place', (t) => t.replace('--shard ${{ matrix.shard }} --of 2', '--shard ${{ matrix.shard }} --of 3'), /--of/],
  ['merge script dropped from ci-tools', (t) => t.replace(/(  ci-tools:[\s\S]*?)bash tools\/ci\/fast-gate-merge-develop\.sh/, '$1true'), /ci-tools reads HEAD\^1/],
]
if (!file) {
  for (const [label, edit, rule] of mutants) {
    const mutated = edit(real)
    assert.notEqual(mutated, real, `${label}: the edit changed nothing, so it proves nothing (update the mutant)`)
    assert.match(problems(mutated).join('\n'), rule, `${label}: not caught with the sentence for this rule`)
  }
}
console.log('fast-gate jobs: ok')
