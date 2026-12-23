// Run: node tools/ci/test-job-timeouts.mjs. No YAML dependency: like test-ci-gating,
// read the block-style jobs used by this repo; reject unsupported job declarations.
import assert from 'node:assert/strict'
import fs from 'node:fs'

const ceilings = {
  'ci.yml': { changes: 3, web: 8, 'go-tests': 18, package: 12, 'package-checks': 8, build: 3,
    'desktop-sidecar': 8, 'linux-lint': 6, 'linux-tests': 10, 'linux-gates': 2, 'go-race': 12, 'powershell-syntax': 6 },
  'fast-gate.yml': { go: 5, 'go-tests': 8, 'go-tests-windows': 12, 'go-cover': 3, 'ci-tools': 5, web: 5, 'web-crlf': 5, 'release-scripts': 8, lint: 5, 'fast-build': 2 },
  'ui-audit.yml': { shard: 12, csp: 8, merge: 5 },
  'nightly-e2e.yml': { e2e: 14, verdict: 3 },
}

function readJobs(text) {
  const jobs = new Map()
  let inJobs = false, current
  for (const line of text.split(/\r?\n/)) {
    if (/^jobs:\s*(?:#.*)?$/.test(line)) { inJobs = true; continue }
    if (!inJobs || /^\s*(?:#.*)?$/.test(line)) continue
    if (/^\S/.test(line)) break
    const job = /^ {2}([\w-]+):\s*(?:#.*)?$/.exec(line)
    if (job) {
      assert.ok(!jobs.has(job[1]), `duplicate job ${job[1]}`)
      current = []
      jobs.set(job[1], current)
    } else {
      assert.ok(!/^ {2}\S/.test(line), `unsupported job declaration: ${line}`)
      if (current) current.push(line)
    }
  }
  return jobs
}

function seconds(value) {
  const units = { h: 3600, m: 60, s: 1, ms: 0.001, us: 0.000001, 'µs': 0.000001, ns: 0.000000001 }
  const parts = [...value.matchAll(/(\d+(?:\.\d+)?)(ms|us|µs|ns|h|m|s)/g)]
  if (parts.map(p => p[0]).join('') !== value || !parts.length) return NaN
  return parts.reduce((sum, p) => sum + Number(p[1]) * units[p[2]], 0)
}

function problems(file, text) {
  const jobs = readJobs(text) // Read every workflow; enforce the budgets on these four.
  const limits = ceilings[file]
  const bad = []
  // Even workflows without a budget table cannot use timeout expressions.
  if (!limits) return [...jobs].flatMap(([job, lines]) =>
    lines.filter(l => /^ {4}timeout-minutes:/.test(l) && l.includes('${{'))
      .map(() => `${file}/${job}: timeout-minutes expressions are allowed only for nightly-e2e.yml/e2e`))
  if (!jobs.size) bad.push(`${file}: no jobs found`)
  for (const [job, lines] of jobs) {
    const label = `${file}/${job}`
    const limit = limits[job]
    if (limit === undefined) bad.push(`${label}: add a measured job ceiling to the table`)
    const values = lines.filter(l => /^ {4}timeout-minutes:/.test(l))
      .map(l => l.replace(/^ {4}timeout-minutes:\s*/, '').replace(/\s+#.*$/, '').trim())
    if (values.length !== 1) bad.push(`${label}: needs exactly one job-level timeout-minutes`)
    else if (values[0].includes('${{')) {
      const triage = /^\$\{\{ inputs\.max_failures == '0' && (\d+) \|\| (\d+) \}\}$/.exec(values[0])
      if (file !== 'nightly-e2e.yml' || job !== 'e2e' || !triage) {
        bad.push(`${label}: timeout-minutes must be a positive integer or the supported triage expression; unsupported timeout-minutes expression; only nightly-e2e.yml/e2e may use \${{ inputs.max_failures == '0' && 60 || 14 }}`)
      } else {
        if (!(Number(triage[2]) > 0 && Number(triage[2]) <= limit))
          bad.push(`${label}: timeout-minutes default must be a positive integer <= ${limit}, got ${triage[2]}`)
        if (!(Number(triage[1]) > 0 && Number(triage[1]) <= 60))
          bad.push(`${label}: timeout-minutes triage must be a positive integer <= 60, got ${triage[1]}`)
      }
    } else if (!/^\d+$/.test(values[0]) || Number(values[0]) <= 0 || Number(values[0]) > limit) {
      bad.push(`${label}: timeout-minutes must be a positive integer <= ${limit}, got ${values[0]}`)
    }
    // Includes go-test-run.mjs's forwarded flags as well as direct go test calls.
    const commands = lines.filter(l => !/^\s*#/.test(l)).join('\n').replace(/\\\r?\n\s*/g, ' ')
    for (const flag of commands.matchAll(/(?:^|\s)--?timeout(?:=|\s+)(?:"([^"]*)"|'([^']*)'|([^\s;|&]+))/g)) {
      const value = flag[1] ?? flag[2] ?? flag[3]
      const duration = seconds(value)
      if (!(duration > 0 && duration <= 600)) bad.push(`${label}: Go test -timeout must be positive and <= 10m, got ${value}`)
    }
  }
  return bad
}

const fixture = (value = '12') => `name: fixture
jobs:
  go-tests:
    runs-on: ubuntu-24.04
${value === null ? '' : `    timeout-minutes: ${value}\n`}    steps:
      - run: go test -timeout 8m ./...
`
assert.deepEqual(problems('ci.yml', fixture()), [])
assert.deepEqual(problems('ci.yml', fixture().replaceAll('\n', '\r\n')), [])
for (const value of ['45', '0', '${{ inputs.timeout }}']) {
  assert.match(problems('ci.yml', fixture(value)).join('\n'), /timeout-minutes must be/)
}
assert.match(problems('ci.yml', fixture(null)).join('\n'), /job-level timeout-minutes/)
assert.match(problems('ci.yml', fixture(null).replace('- run:', '  timeout-minutes: 8\n      - run:')).join('\n'), /job-level timeout-minutes/)
for (const value of ['25m', '30m', '601s', '1h', '10m1s', '0', '$TIMEOUT']) {
  assert.match(problems('ci.yml', fixture().replace('-timeout 8m', `-timeout=${value}`)).join('\n'), /Go test -timeout/)
}
for (const value of ['8m', '10m', '600s', '9m59s']) {
  assert.deepEqual(problems('ci.yml', fixture().replace('-timeout 8m', `-timeout '${value}'`)), [])
}
assert.match(problems('ci.yml', fixture().replace('go-tests:', 'new-job:')).join('\n'), /measured job ceiling/)
assert.throws(() => problems('ci.yml', 'jobs:\n  go-tests: {timeout-minutes: 45}\n'), /unsupported job/)
for (const [file, limits] of Object.entries(ceilings)) {
  for (const [job, limit] of Object.entries(limits)) {
    const sample = fixture(String(limit)).replace('go-tests:', `${job}:`)
    assert.deepEqual(problems(file, sample), [], `${file}/${job}: ceiling is allowed`)
    assert.match(problems(file, sample.replace(`timeout-minutes: ${limit}`, `timeout-minutes: ${limit + 1}`)).join('\n'), /timeout-minutes must be/)
    assert.match(problems(file, sample.replace('go test -timeout 8m', 'node tools/ci/go-test-run.mjs -- -timeout 30m')).join('\n'), /Go test -timeout/)
  }
}

const triageTimeout = "${{ inputs.max_failures == '0' && 60 || 14 }}"
const triageFixture = (value = triageTimeout) => fixture(value).replace('go-tests:', 'e2e:')
assert.deepEqual(problems('nightly-e2e.yml', triageFixture()), [])
for (const [value, message] of [
  [triageTimeout.replace('|| 14', '|| 15'), /default must be a positive integer <= 14/],
  [triageTimeout.replace('&& 60', '&& 61'), /triage must be a positive integer <= 60/],
  [triageTimeout.replace('&& 60', '&& 0'), /triage must be a positive integer <= 60/],
  [triageTimeout.replace('|| 14', '|| 0'), /default must be a positive integer <= 14/],
  [triageTimeout.replace("== '0'", "== '6'"), /unsupported timeout-minutes expression/],
  [triageTimeout.replace('&& 60', '&& 1.5'), /unsupported timeout-minutes expression/],
]) assert.match(problems('nightly-e2e.yml', triageFixture(value)).join('\n'), message)
assert.match(problems('nightly-e2e.yml', triageFixture().replace('e2e:', 'verdict:')).join('\n'), /unsupported timeout-minutes expression/)
assert.match(problems('ci.yml', fixture(triageTimeout)).join('\n'), /unsupported timeout-minutes expression/)
assert.match(problems('other.yml', triageFixture()).join('\n'), /expressions are allowed only/)

const dir = new URL('../../.github/workflows/', import.meta.url)
const files = fs.readdirSync(dir).filter(f => f.endsWith('.yml'))
for (const file of Object.keys(ceilings)) assert.ok(files.includes(file), `${file} exists`)
const bad = files.flatMap(file => problems(file, fs.readFileSync(new URL(file, dir), 'utf8')))
assert.deepEqual(bad, [], bad.join('\n'))
console.log(`job timeouts: ok (${files.length} workflows read; four budget tables; missing, oversized and Go timeout mutants rejected)`)
