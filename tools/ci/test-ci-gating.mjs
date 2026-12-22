// Self-test for how .github/workflows/ci.yml skips jobs for a notes-only pull request (RV-CI-1, BL-461).
// Run: node tools/ci/test-ci-gating.mjs
//
// Every heavy job needs changes and respects both code and reuse. The required gates
// always run and judge the results even if their upstream jobs were skipped.
// The file is read line by line (no YAML library in this repo's tools).
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawnSync } from 'node:child_process'
import { heavyJobs } from './tree-green.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))

// Returns { jobName: { needs: [names], ifExpr: string|null } } for the top-level jobs of a workflow text.
export function readJobs(text) {
  const lines = text.split(/\r?\n/)
  const jobs = {}
  let inJobs = false
  let cur = null
  for (const line of lines) {
    if (/^jobs:\s*$/.test(line)) { inJobs = true; continue }
    if (!inJobs) continue
    if (/^\S/.test(line) && !line.startsWith('#')) break // the next top-level key
    const job = line.match(/^ {2}([A-Za-z0-9_-]+):\s*$/)
    if (job) { cur = (jobs[job[1]] = { needs: [], ifExpr: null }); continue }
    if (!cur) continue
    const needs = line.match(/^ {4}needs:\s*(.*?)\s*$/)
    if (needs) {
      const v = needs[1].replace(/^\[|\]$/g, '')
      cur.needs = v.split(',').map((s) => s.trim()).filter(Boolean)
      continue
    }
    const cond = line.match(/^ {4}if:\s*(.*?)\s*$/)
    if (cond) cur.ifExpr = cond[1]
  }
  return jobs
}

const GATES = ['build', 'linux-gates']
const GATED = "${{ needs.changes.outputs.code == 'true' && needs.changes.outputs.reuse != 'true' }}"
// The Go test jobs may also be skipped by the impact selection on a push to develop (run_go=false); the gates then expect "skipped" for them.
const GATED_GO = GATED.replace(' &&', " && needs.changes.outputs.run_go == 'true' &&")
const GO_JOBS = ['go-tests', 'go-race', 'linux-tests']

// Names of the jobs that break the rule, with the reason.
export function problems(jobs) {
  const bad = []
  if (!jobs.changes) bad.push('there is no `changes` job')
  if (!jobs.build) bad.push('there is no `build` job (the required check)')
  for (const [name, j] of Object.entries(jobs)) {
    if (name === 'changes' || GATES.includes(name)) continue
    if (!j.needs.includes('changes')) bad.push(`${name}: does not need \`changes\``)
    const okIf = GO_JOBS.includes(name) ? [GATED, GATED_GO] : [GATED]
    if (!okIf.includes(j.ifExpr)) bad.push(`${name}: its \`if\` is not ${okIf[okIf.length - 1]} (it is ${j.ifExpr})`)
  }
  for (const g of GATES) {
    if (g !== 'build' && !jobs[g]) continue // linux-gates is asserted below against the real file; the samples below have only build
    const j = jobs[g]
    if (!j) continue
    if (j.ifExpr !== '${{ always() }}') bad.push(`${g}: must run \`if: \${{ always() }}\`, or a skipped job leaves the required check without a result`)
    for (const n of j.needs) {
      if (!jobs[n]) bad.push(`${g}: needs ${n}, which is not a job`)
    }
  }
  return bad
}

// The workflow in the repo.
const real = readJobs(fs.readFileSync(path.join(here, '..', '..', '.github', 'workflows', 'ci.yml'), 'utf8'))
assert.deepEqual(problems(real), [], 'ci.yml gating')
for (const n of ['desktop-sidecar', 'linux-gates', 'powershell-syntax']) {
  assert.ok(real[n], `${n} is still a job of ci.yml`)
  assert.ok(real[n].needs.includes('changes'), `${n} needs changes`)
}
// linux-gates is a gate over the Linux jobs: it must wait for every one of them.
for (const n of ['linux-lint', 'linux-tests']) assert.ok(real['linux-gates'].needs.includes(n), `linux-gates needs ${n}`)

// The impact selection (docs/ci/IMPACT-SELECTION.md): only a push to develop selects, and both gates know the Go jobs can then be skipped.
{
  const txt = fs.readFileSync(path.join(here, '..', '..', '.github', 'workflows', 'ci.yml'), 'utf8')
  for (const n of GO_JOBS) assert.equal(real[n].ifExpr, GATED_GO, `${n} is skipped when no package is impacted`)
  assert.ok(txt.includes('if [ "$GITHUB_EVENT_NAME" != "push" ] || [ "$GITHUB_REF" != "refs/heads/develop" ]; then full '), 'selection is only for a push to develop')
  assert.equal((txt.match(/RUN_GO: \$\{\{ needs\.changes\.outputs\.run_go \}\}/g) || []).length, 2, 'build and linux-gates both read run_go')
}

// `cond && 0 || 2` yields 2 in Actions expressions (0 is falsy): the full history the impact base needs must be asked for as the string '0'.
{
  const txt = fs.readFileSync(path.join(here, '..', '..', '.github', 'workflows', 'ci.yml'), 'utf8');
  assert.ok(!txt.includes('&& 0 ||'), "ci.yml: `&& 0 ||` never selects 0 (use '0')");
  assert.ok(txt.includes("&& '0' || '2' }}"), 'changes job fetches full history on a develop push');
}

// The nightly (schedule) run fetches the full history and runs the impact safety net.
{
  const txt = fs.readFileSync(path.join(here, '..', '..', '.github', 'workflows', 'ci.yml'), 'utf8');
  assert.ok(txt.includes("|| github.event_name == 'schedule') && '0' || '2' }}"), 'the nightly fetches full history');
  assert.ok(txt.includes('run: node tools/ci/test-impact.mjs'), 'the nightly runs test-impact');
}

// BL-719: only pull requests cancel a running run; pushes to develop and master queue.
const ciText = fs.readFileSync(path.join(here, '..', '..', '.github', 'workflows', 'ci.yml'), 'utf8')
assert.match(ciText, /^ {2}cancel-in-progress: \$\{\{ github\.event_name == 'pull_request' \}\}\r?$/m, 'ci.yml: only pull request runs cancel')

// Every parallel package job is required, with package's notes-only result rule.
const splitJobs = { package: 'PACKAGE', 'package-checks': 'PACKAGE_CHECKS' }
function splitProblems(text) {
  const jobs = readJobs(text), bad = []
  const gate = text.match(/^  build:\r?\n([\s\S]*?)(?=^  [\w-]+:)/m)?.[1] ?? ''
  for (const [job, env] of Object.entries(splitJobs)) {
    if (!jobs[job] || !jobs.build?.needs.includes(job)) bad.push(`build must need ${job}`)
    if (!gate.includes(`${env}: \${{ needs.${job}.result }}`)) bad.push(`build must read ${job}`)
    if (!gate.includes(`"${job}=$${env}:$want"`)) bad.push(`build must judge ${job}`)
    if (!gate.includes(`${job}=$${env} `) && !gate.includes(`${job}=$${env}"`)) bad.push(`build must summarize ${job}`)
    if (jobs[job]?.ifExpr !== GATED || jobs[job]?.needs.join(',') !== 'changes') bad.push(`${job} must run independently with the package condition`)
  }
  return bad
}
assert.deepEqual(splitProblems(ciText), [])
for (const [job, env] of Object.entries(splitJobs)) {
  for (const [edit, message] of [
    [t => t.replace(`, ${job}]`, ']').replace(`, ${job},`, ','), `need ${job}`],
    [t => t.replace(`${env}: \${{ needs.${job}.result }}`, `${env}: missing`), `read ${job}`],
    [t => t.replace(`"${job}=$${env}:$want"`, ''), `judge ${job}`],
    [t => t.replace(`${job}=$${env} `, '').replace(`${job}=$${env}"`, '"'), `summarize ${job}`],
  ]) {
    const mutant = edit(ciText)
    assert.notEqual(mutant, ciText, `${job} mutant must change the workflow`)
    assert.ok(splitProblems(mutant).some(p => p.includes(message)), `reject missing ${job} wiring: ${message}`)
  }
}

// Execute the real Bash verdicts, including the extra job results used only for reuse.
const bash = process.platform === 'win32' ? path.join(process.env.ProgramFiles ?? 'C:/Program Files', 'Git/bin/bash.exe') : 'bash'
function testVerdict(text, step, normalJobs, goJobs, reuseSkippedJobs = [], reuseSuccessJobs = []) {
  const lines = text.replaceAll('\r\n', '\n').split('\n')
  const start = lines.indexOf(`      - name: ${step}`) + 3
  const end = lines.findIndex((line, i) => i > start && line && !line.startsWith('          '))
  const gateScript = lines.slice(start, end).map(l => l.replace(/^ {10}/, '')).join('\n')
  const results = (jobs, value) => Object.fromEntries(jobs.map(job => [job, value]))
  const passed = results([...normalJobs, ...goJobs], 'success')
  const skipped = results([...normalJobs, ...goJobs], 'skipped')
  const reuseSkipped = results([...normalJobs, ...goJobs, ...reuseSkippedJobs], 'skipped')
  const reuse = { REUSE: 'true', ...reuseSkipped, ...results(reuseSuccessJobs, 'success') }
  const baseEnv = { CHANGES: 'success', CODE: 'true', RUN_GO: 'true', REUSE: '',
    ...passed, ...results([...reuseSkippedJobs, ...reuseSuccessJobs], 'success') }
  const cases = [
    [{}, true], [{ CODE: 'false', ...skipped }, true],
    [{ RUN_GO: 'false', ...results(goJobs, 'skipped') }, true], [reuse, true],
  ]
  for (const job of ['CHANGES', ...Object.keys(passed)]) {
    for (const state of ['failure', 'cancelled', 'skipped', '']) cases.push([{ [job]: state }, false])
  }
  for (const job of Object.keys(reuseSkipped)) {
    for (const state of ['failure', 'cancelled', 'success', '']) cases.push([{ ...reuse, [job]: state }, false])
  }
  for (const job of [...reuseSkippedJobs, ...reuseSuccessJobs]) {
    for (const state of ['failure', 'cancelled', 'skipped', '']) cases.push([{ [job]: state }, true])
  }
  for (const job of reuseSuccessJobs) {
    for (const state of ['failure', 'cancelled', 'skipped', '']) cases.push([{ ...reuse, [job]: state }, false])
  }
  const script = cases.map(([overrides, pass], i) => {
    const env = { ...baseEnv, ...overrides }
    return `if (\n${Object.entries(env).map(([k, v]) => `${k}='${v}'`).join('\n')}\n${gateScript}\n); then actual=0; else actual=1; fi\n[ "$actual" = "${pass ? 0 : 1}" ] || { echo 'verdict case ${i} failed'; exit 1; }`
  }).join('\n')
  return spawnSync(bash, ['-s'], { input: script, encoding: 'utf8' })
}
const envName = job => job.toUpperCase().replaceAll('-', '_')
const advisory = ['desktop-sidecar', 'linux-lint', 'linux-tests', 'powershell-syntax']
const buildGo = GO_JOBS.filter(job => !advisory.includes(job))
const buildVerdict = text => testVerdict(text, 'Every gate passed',
  heavyJobs.filter(job => !advisory.includes(job) && !buildGo.includes(job)).map(envName),
  buildGo.map(envName), advisory.map(envName), ['LINUX_GATES'])
for (const verdict of [buildVerdict(ciText), testVerdict(ciText, 'Every Linux gate passed', ['LINT'], ['TESTS'])]) {
  assert.equal(verdict.status, 0, `${verdict.error ?? ''}\n${verdict.stdout}\n${verdict.stderr}`)
}
for (const [from, to] of [
  ['"desktop-sidecar=$DESKTOP_SIDECAR:skipped" ', ''],
  ['"${extra[@]}"; do', '"${extra[@]}" "powershell-syntax=$POWERSHELL_SYNTAX:$want"; do'],
]) {
  const mutant = ciText.replace(from, to)
  assert.notEqual(mutant, ciText)
  const verdict = buildVerdict(mutant)
  assert.equal(verdict.status, 1, from)
  assert.match(verdict.stdout, /verdict case \d+ failed/, from)
}

// Also run the split-step and refresh guards wherever this existing CI wiring self-test runs.
await import('./test-ci-package.mjs')
await import('./test-refresh-go-weights.mjs')

// The checker itself: it must catch what it is for.
const sample = (extra) => `name: CI
jobs:
  changes:
    runs-on: x
  web:
    needs: changes
    if: ${GATED}
${extra}  build:
    needs: [changes, web]
    if: \${{ always() }}
`
assert.deepEqual(problems(readJobs(sample(''))), [])
assert.match(problems(readJobs(sample('  extra:\n    runs-on: x\n'))).join('\n'), /extra: does not need `changes`/)
assert.match(problems(readJobs(sample('  extra:\n    needs: changes\n    runs-on: x\n'))).join('\n'), /extra: its `if` is not/)
assert.match(problems(readJobs(sample('').replace('always()', 'success()'))).join('\n'), /build: must run/)
assert.match(problems(readJobs(sample('').replace('[changes, web]', '[changes, web, ghost]'))).join('\n'), /ghost, which is not a job/)
// CRLF text reads the same.
assert.deepEqual(readJobs(sample('').replace(/\n/g, '\r\n')), readJobs(sample('')))
console.log('ci gating: ok')

// GitHub rejects a workflow whose job-level `env:` reads the `runner` context (it exists only inside steps), and the run then fails at once
// with no log: this is how the first push of the e2e and UI audit sharding broke both workflows. Every workflow is checked, LF and CRLF.
{
  const dir = path.join(here, '..', '..', '.github', 'workflows')
  const jobEnvRunner = (text) => [...text.replaceAll('\r\n', '\n').matchAll(/^ {4}env:\n((?: {6}.*\n)+)/gm)].filter((m) => /\$\{\{[^}]*\brunner\./.test(m[1]))
  for (const f of fs.readdirSync(dir).filter((n) => n.endsWith('.yml'))) {
    assert.equal(jobEnvRunner(fs.readFileSync(path.join(dir, f), 'utf8')).length, 0, `${f}: a job-level env reads the runner context`)
  }
  const bad = '  job:\n    env:\n      X: ${{ runner.temp }}/x\n    steps:\n'
  assert.equal(jobEnvRunner(bad).length, 1, 'the guard catches a job-level env that reads runner')
  assert.equal(jobEnvRunner(bad.replaceAll('\n', '\r\n')).length, 1, 'and on CRLF text')
  assert.equal(jobEnvRunner('  job:\n    steps:\n      - run: x\n        env:\n          X: ${{ runner.temp }}\n').length, 0, 'a step-level env is fine')
  console.log('ci gating: no job-level env reads the runner context')
}

// An unquoted YAML value ends at " #" (a comment). Inside ${{ }} that cuts the expression off, and GitHub rejects the whole workflow without
// running one job: from PR 1312 on (22 Dec 2026) develop had no full CI for that reason, while the fast gate stayed green.
function cutExpressions(text) {
  const bad = []
  let block = -1 // indent of the key whose block scalar (| or >) we are in; a " #" there is plain text
  for (const [i, line] of text.split(/\r?\n/).entries()) {
    if (!line.trim()) continue
    const indent = line.search(/\S/)
    if (block >= 0 && indent > block) continue
    block = -1
    const m = line.match(/^(\s*(?:- +)?)[\w.-]+:\s+(.*)$/)
    if (!m) continue
    if (/^[|>][+-]?\d*\s*(?:#.*)?$/.test(m[2])) { block = m[1].length; continue }
    if (/^["']/.test(m[2])) continue
    const seen = m[2].replace(/\s#.*$/, '')
    if (seen.split('${{').length !== seen.split('}}').length) bad.push(`line ${i + 1}: ${line.trim().slice(0, 80)}`)
  }
  return bad
}
{
  const dir = path.join(here, '../../.github/workflows')
  for (const f of fs.readdirSync(dir).filter((n) => /\.ya?ml$/.test(n))) {
    assert.deepEqual(cutExpressions(fs.readFileSync(path.join(dir, f), 'utf8')), [], `${f}: an unquoted value with " #" cuts an expression off; put the value in double quotes`)
  }
  const cut = "concurrency:\n  group: ci-${{ contains(github.event.head_commit.message, 'request #') && github.sha }}\n"
  assert.equal(cutExpressions(cut).length, 1, 'the guard catches a cut expression')
  assert.equal(cutExpressions(cut.replaceAll('\n', '\r\n')).length, 1, 'and on CRLF text')
  assert.equal(cutExpressions(cut.replace('group: ', 'group: "').replace('}}\n', '}}"\n')).length, 0, 'a quoted value is fine')
  assert.equal(cutExpressions('  - if: ${{ always() }} # why\n').length, 0, 'a comment after the expression is fine')
  assert.equal(cutExpressions("      - run: |\n          x: ${{ 'a #b' }}\n").length, 0, 'a block scalar is text')
  console.log('ci gating: no workflow expression is cut off by a YAML comment')
}
