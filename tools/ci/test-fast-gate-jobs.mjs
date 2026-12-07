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
import os from 'node:os'
import { spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { readJobs } from './test-ci-gating.mjs'
import { stepsOf, problems as lintProblems } from './test-ci-lint-cache.mjs'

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
  const mine = stepsOf(text, 'go-tests').find((s) => /^ +id: mine$/m.test(s.text))
  if (!mine || /\[\s+-s\b/.test(mine.text) || !mine.text.includes('if grep -q . "$RUNNER_TEMP/mine.txt"; then echo "any=true"')) bad.push('mine must test package content with grep -q ., never file size (-s)')
  const mat = /shard: \[([^\]]*)\]/.exec(tests)
  if (!mat) bad.push('go-tests has no shard matrix')
  else {
    const n = mat[1].split(',').length
    const list = mat[1].split(',').map((s) => Number(s.trim()))
    if (n !== 4) bad.push('go-tests must have four shards')
    if (list.some((v, i) => v !== i + 1)) bad.push('the go-tests matrix is not 1..N')
    const ofs = [...tests.matchAll(/--of (\d+)/g)].map((x) => Number(x[1]))
    if (ofs.length < 2 || ofs.some((x) => x !== n)) bad.push(`go-tests: every --of must be ${n} (found ${ofs})`)
    const cover = jobText(text, 'go-cover')
    if (Number(/seq 1 (\d+)/.exec(cover)?.[1]) !== n) bad.push('go-cover must require every shard profile')
    if (!cover.includes('[ ! -f "cover/shard-$shard.out" ]')) bad.push('go-cover must reject a missing profile')
    if (!cover.includes('pattern: go-cover-shard-*') || !cover.includes('merge-multiple: true') || !cover.includes('cover/*.out')) bad.push('go-cover must join all shard artifacts')
    if ((tests.match(/--solo-up-to 12/g) ?? []).length !== 2) bad.push('go-tests must keep solo-up-to 12 in both planner calls')
    if (!tests.includes('name: go-cover-shard-${{ matrix.shard }}') || !tests.includes('path: cover/shard-${{ matrix.shard }}.out')) bad.push('coverage upload must match the consumer')
    if (!tests.includes('else : > "cover/shard-${{ matrix.shard }}.out"')) bad.push('empty shards must send an empty profile')
    if (!tests.includes("if: ${{ steps.mine.outputs.any == 'true' }}")) bad.push('empty shards must not run tests')
    if (!tests.includes('node tools/ci/compare-go-failures.mjs --json go-test.json --baseline docs/desktop/baseline-go-tests.txt')) bad.push('go-tests must compare each shard with the baseline')
    if (!tests.includes('name: go-tests (${{ matrix.shard }}/' + n + ')')) bad.push(`the go-tests job name does not show /${n}`)
  }

  const vetSteps = stepsOf(text, 'go').filter((s) => /cross-vet|warm the cache/.test(s.name))
  if (vetSteps.length !== 2) bad.push('both PR and push vet steps must remain')
  for (const step of vetSteps) {
    if (!/^          go vet (?:\$PACKAGES|\.\/\.\.\.) &\n/m.test(step.text) || !/GOOS=windows go vet (?:\$PACKAGES|\.\/\.\.\.) &\n/.test(step.text)) bad.push('both vets must run in parallel')
    for (const pid of ['linux_pid', 'windows_pid']) {
      if (!step.text.includes('wait "$' + pid + '" || status=1')) bad.push('both vet failures must propagate')
    }
    if (!step.text.includes('exit "$status"')) bad.push('vet status must fail the step')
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
  ['mine tests file size', (t) => t.replace('grep -q . "$RUNNER_TEMP/mine.txt"', '[ -s "$RUNNER_TEMP/mine.txt" ]'), /mine must test package content/],
  ['mine accepts a blank line', (t) => t.replace('grep -q . "$RUNNER_TEMP/mine.txt"', 'grep -q "^" "$RUNNER_TEMP/mine.txt"'), /mine must test package content/],
  ['go-tests left out of needs', (t) => t.replace(/needs: \[go, ci-tools, go-tests, web\]/, 'needs: [go, ci-tools, web]'), /does not need go-tests/],
  ['ci-tools left out of needs', (t) => t.replace(/needs: \[go, ci-tools, go-tests, web\]/, 'needs: [go, go-tests, web]'), /does not need ci-tools/],
  ['result of ci-tools not read', (t) => t.replaceAll('needs.ci-tools.result', 'needs.go.result'), /does not read the result of ci-tools/],
  ['always() dropped', (t) => t.replace(/(  fast-build:[\s\S]*?)if: \$\{\{ always\(\) \}\}/, '$1if: ${{ success() }}'), /always\(\)/],
  ['go-cover made a gate', (t) => t.replace(/needs: \[go, ci-tools, go-tests, web\]/, 'needs: [go, ci-tools, go-tests, go-cover, web]'), /advisory/],
  ['matrix grows but --of does not', (t) => t.replace('shard: [1, 2, 3, 4]', 'shard: [1, 2, 3, 4, 5]'), /--of/],
  ['--of changes in one place', (t) => t.replace('--shard ${{ matrix.shard }} --of 4', '--shard ${{ matrix.shard }} --of 3'), /--of/],
  ['coverage loop loses shard 4', (t) => t.replace('seq 1 4', 'seq 1 3'), /every shard profile/],
  ['missing coverage accepted', (t) => t.replace('[ ! -f "cover/shard-$shard.out" ]', 'false'), /reject a missing/],
  ['coverage upload renamed', (t) => t.replace('name: go-cover-shard-${{ matrix.shard }}', 'name: wrong-${{ matrix.shard }}'), /upload must match/],
  ['artifact filter loses shards', (t) => t.replace('pattern: go-cover-shard-*', 'pattern: go-cover-shard-1'), /join all/],
  ['solo selection weakened', (t) => t.replace('--solo-up-to 12', '--solo-up-to 0'), /solo-up-to 12/],
  ['empty profile dropped', (t) => t.replace('else : > "cover/shard-${{ matrix.shard }}.out"', 'else true'), /empty profile/],
  ['baseline compare removed', (t) => t.replace('node tools/ci/compare-go-failures.mjs --json go-test.json --baseline docs/desktop/baseline-go-tests.txt', 'true'), /compare each shard/],
  ['vet step removed', (t) => t.replace('Go - vet (Linux) and cross-vet (Windows) of the affected packages', 'Go - removed'), /vet steps must remain/],
  ['empty shard runs tests', (t) => t.replace("if: ${{ steps.mine.outputs.any == 'true' }}", 'if: ${{ always() }}'), /empty shards must not run/],
  ['Linux vet serialized', (t) => t.replace('go vet $PACKAGES &', 'go vet $PACKAGES'), /parallel/],
  ['Windows vet serialized', (t) => t.replace('GOOS=windows go vet $PACKAGES &', 'GOOS=windows go vet $PACKAGES'), /parallel/],
  ['Linux failure ignored', (t) => t.replace('wait "$linux_pid" || status=1', 'wait "$linux_pid" || true'), /failures must propagate/],
  ['Windows failure ignored', (t) => t.replace('wait "$windows_pid" || status=1', 'wait "$windows_pid" || true'), /failures must propagate/],
  ['push vet failure ignored', (t) => t.replace('[ "$status" = 0 ] || exit "$status"', 'true'), /status must fail/],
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

const bash = process.platform === 'win32' ? path.join(process.env.ProgramFiles ?? 'C:/Program Files', 'Git', 'bin', 'bash.exe') : 'bash'
for (const step of stepsOf(real, 'go').filter((s) => /cross-vet|warm the cache/.test(s.name))) {
  const block = /          go vet [\s\S]*?(?:exit "\$status"|\[ "\$status" = 0 \] \|\| exit "\$status")/.exec(step.text)[0]
  for (const linux of [0, 1]) for (const windows of [0, 1]) {
    const stub = 'go() { echo "vet:$*:${GOOS:-linux}"; if [ "${GOOS:-linux}" = windows ]; then return "$WINDOWS"; else return "$LINUX"; fi; }'
    const result = spawnSync(bash, ['-c', 'set -euo pipefail\n' + stub + '\n' + block], {
      encoding: 'utf8', env: { ...process.env, PACKAGES: 'm/a m/b', LINUX: String(linux), WINDOWS: String(windows) },
    })
    assert.equal(result.status, linux || windows, step.name + ': ' + result.stderr)
    for (const platform of ['linux', 'windows']) assert.ok(result.stdout.includes(':' + platform), platform + ' vet ran even if the other failed')
  }
}
console.log('parallel vet failure semantics: ok')

// Exercise the report's real join: all four profiles, valid empty shards, and each missing shard.
const coverageStep = stepsOf(real, 'go-cover').find((s) => s.name === 'Go - diff coverage (report only)')
const coverageScript = coverageStep.text.split('        run: |\n')[1].replace(/^          /gm, '')
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'fast-gate-cover-'))
try {
  fs.mkdirSync(path.join(dir, 'cover'))
  const runCover = () => spawnSync(bash, ['-c', 'node() { cat go.cover; };\n' + coverageScript], { cwd: dir, encoding: 'utf8' })
  for (const empty of [false, true]) {
    for (let i = 1; i <= 4; i++) fs.writeFileSync(path.join(dir, 'cover', 'shard-' + i + '.out'), empty ? '' : 'mode: set\nm/p' + i + '.go:1.1,2.1 1 1\n')
    const result = runCover()
    assert.equal(result.status, 0, result.stderr)
    if (empty) assert.match(result.stdout, /No test ran/)
    else {
      assert.equal((result.stdout.match(/mode: set/g) ?? []).length, 1, 'one mode header')
      for (let i = 1; i <= 4; i++) assert.ok(result.stdout.includes('m/p' + i + '.go:'), 'shard ' + i + ' was merged')
    }
  }
  for (let i = 1; i <= 4; i++) {
    const profile = path.join(dir, 'cover', 'shard-' + i + '.out')
    fs.unlinkSync(profile)
    const result = runCover()
    assert.equal(result.status, 1, 'missing shard ' + i + ' fails the report')
    assert.match(result.stdout, /Missing coverage profile/)
    fs.writeFileSync(profile, '')
  }
} finally {
  fs.rmSync(dir, { recursive: true, force: true })
}
console.log('coverage profile join and missing shards: ok')
