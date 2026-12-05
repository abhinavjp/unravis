// Self-test for how .github/workflows/ci.yml skips jobs for a notes-only pull request (RV-CI-1, BL-461).
// Run: node tools/ci/test-ci-gating.mjs
//
// The rule it holds in place: every job except `changes` (which decides) and the gates `build` and `linux-gates` (required checks, which
// report a result on every run) needs `changes` and runs only when `needs.changes.outputs.code == 'true'`. A job added later without that line would run on a
// docs-only pull request and cost Windows minutes for nothing. And the gate `build` must keep running when jobs are skipped
// (`if: always()`) and must not be able to wait for a job that never starts. The file is read line by line (no YAML library in this repo's tools).
import assert from 'node:assert/strict'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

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
const GATED = '${{ needs.changes.outputs.code == \'true\' }}'
// The Go test jobs may also be skipped by the impact selection on a push to develop (run_go=false); the gates then expect "skipped" for them.
const GATED_GO = '${{ needs.changes.outputs.code == \'true\' && needs.changes.outputs.run_go == \'true\' }}'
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

// The checker itself: it must catch what it is for.
const sample = (extra) => `name: CI
jobs:
  changes:
    runs-on: x
  web:
    needs: changes
    if: \${{ needs.changes.outputs.code == 'true' }}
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
