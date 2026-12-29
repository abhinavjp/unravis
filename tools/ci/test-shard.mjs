// Self-test for the Go and e2e shard planners. Run: node tools/ci/test-shard.mjs
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { split, checkPlan } from './shard-go-packages.mjs'

const pkgs = Array.from({ length: 40 }, (_, i) => `m/p${String(i).padStart(2, '0')}`)
const weights = { 'm/p00': 130, 'm/p01': 120, 'm/p02': 110, 'm/p03': 80, 'm/p04': 70 }

for (const n of [1, 2, 3, 4, 7, 60]) {
  const shards = split(pkgs, weights, 2, n)
  assert.equal(shards.length, n)
  const all = shards.flatMap((s) => s.packages).sort()
  assert.deepEqual(all, [...pkgs].sort(), `every package exactly once for ${n} shards`)
}

// Same input, same answer, whatever the input order.
const a = split(pkgs, weights, 2, 3)
const b = split([...pkgs].reverse(), weights, 2, 3)
assert.deepEqual(a, b, 'order of the package list does not change the split')

// Balanced: the heaviest shard is within the heaviest single package of the lightest.
const loads = a.map((s) => s.load)
assert.ok(Math.max(...loads) - Math.min(...loads) <= 130, `balanced, loads ${loads}`)

// Duplicates in the list are collapsed; unknown packages use the default weight.
const dup = split(['m/a', 'm/a', 'm/b'], {}, 5, 2)
assert.equal(dup.flatMap((s) => s.packages).length, 2)
assert.equal(dup.reduce((t, s) => t + s.load, 0), 10)

assert.throws(() => split(pkgs, weights, 2, 0))

// --solo-up-to: a short list stays whole in shard 1, a longer one is split as usual; either way every package appears exactly once.
import { splitSolo } from './shard-go-packages.mjs'
const few = pkgs.slice(0, 12)
for (const n of [2, 4]) {
  const solo = splitSolo(few, weights, 2, n, 12)
  assert.deepEqual(solo[0].packages, [...few].sort(), 'up to the limit: shard 1 takes all')
  for (const shard of solo.slice(1)) assert.deepEqual(shard.packages, [], 'other shards are empty')
  const many = splitSolo(pkgs.slice(0, 13), weights, 2, n, 12)
  assert.ok(many.every((s) => s.packages.length > 0), 'over the limit: every shard works')
  assert.deepEqual(many.flatMap((x) => x.packages).sort(), pkgs.slice(0, 13).sort(), 'every package once')
  assert.deepEqual(splitSolo(few, weights, 2, n, 0), split(few, weights, 2, n), 'no limit: the plain split')
}
console.log('shard-go-packages: ok')

// The two weights files are well formed, and every package they name lands in exactly one of 4 shards with a balanced load.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
const here = path.dirname(fileURLToPath(import.meta.url))
// Empty shards must produce zero bytes; exercise the workflow's actual mine.txt decision too.
const emptyDir = fs.mkdtempSync(path.join(here, '.empty-shards-'))
try {
  const tool = path.join(here, 'shard-go-packages.mjs')
  const list = path.join(emptyDir, 'packages.txt'), cfg = path.join(emptyDir, 'weights.json')
  fs.writeFileSync(list, 'm/a\nm/b\nm/c\n')
  fs.writeFileSync(cfg, JSON.stringify({ default: 2, weights: {} }))
  const run = (planner, ...args) => spawnSync(process.execPath, [planner, '--of', '4', '--packages', list, '--weights', cfg, ...args], { encoding: 'utf8' })
  const check = run(tool, '--check')
  assert.equal(check.status, 0, check.stderr)
  assert.match(check.stdout, /shard 4: 0 packages/)
  assert.match(check.stdout, /ok: 3 packages/)
  const assertEmpty = (result) => {
    assert.equal(result.status, 0, result.stderr)
    assert.equal(result.stdout, '', 'an empty shard prints zero bytes, not a blank line')
  }
  assertEmpty(run(tool, '--shard', '4'))
  assertEmpty(run(tool, '--shard', '4', '--solo-up-to', '12'))
  const workflow = fs.readFileSync(path.join(here, '../../.github/workflows/fast-gate.yml'), 'utf8')
  const decision = workflow.match(/^ +if .*mine\.txt.*any=true.*$/m)?.[0].trim()
  assert.ok(decision, 'mine step has an any decision')
  const bash = process.platform === 'win32' ? path.join(process.env.ProgramFiles ?? 'C:/Program Files', 'Git/bin/bash.exe') : 'bash'
  const decide = (output) => {
    fs.writeFileSync(path.join(emptyDir, 'mine.txt'), output)
    fs.writeFileSync(path.join(emptyDir, 'decision.txt'), '')
    const result = spawnSync(bash, ['-c', 'set -euo pipefail\n' + decision], {
      cwd: emptyDir, encoding: 'utf8', env: { ...process.env, RUNNER_TEMP: '.', GITHUB_OUTPUT: 'decision.txt' },
    })
    assert.equal(result.status, 0, result.stderr)
    return fs.readFileSync(path.join(emptyDir, 'decision.txt'), 'utf8')
  }
  for (let shard = 1; shard <= 4; shard++) {
    const result = run(tool, '--shard', String(shard))
    assert.equal(result.status, 0, result.stderr)
    assert.equal(result.stdout, shard === 4 ? '' : `m/${'abc'[shard - 1]}\n`)
    assert.equal(decide(result.stdout), shard === 4 ? '' : 'any=true\n')
  }
  assert.equal(decide('\n'), '', 'a legacy blank line must not select tests')
  // CLI mutant restores the old output and must fail the same zero-byte assertion.
  const source = fs.readFileSync(tool, 'utf8').replace('./desktop-packages.mjs', new URL('./desktop-packages.mjs', import.meta.url).href)
  const mutant = source.replace('if (filtered[shard - 1].length) console.log', 'console.log')
  assert.notEqual(mutant, source, 'blank-line mutant changes the planner')
  const mutantTool = path.join(emptyDir, 'planner.mjs')
  fs.writeFileSync(mutantTool, mutant)
  const result = run(mutantTool, '--shard', '4')
  assert.equal(result.status, 0, result.stderr)
  assert.equal(result.stdout, '\n', 'mutant reproduces the original blank line')
  assert.throws(() => assertEmpty(result), /zero bytes/)
} finally { fs.rmSync(emptyDir, { recursive: true, force: true }) }
console.log('empty Go shards and mine.txt decision: ok')

for (const f of ['go-shard-weights.json', 'go-race-shard-weights.json', 'go-linux-shard-weights.json']) {
  const cfg = JSON.parse(fs.readFileSync(path.join(here, f), 'utf8'))
  assert.ok(Number.isFinite(cfg.default) && cfg.default > 0, `${f}: default weight`)
  const names = Object.keys(cfg.weights)
  assert.ok(names.length > 20, `${f}: lists the packages`)
  for (const [p, v] of Object.entries(cfg.weights)) {
    assert.match(p, /^api-audit-explorer(\/|$)/, `${f}: ${p} is a package of this module`)
    assert.ok(Number.isFinite(v) && v > 0, `${f}: ${p} has a positive weight`)
  }
  const shards = split(names, cfg.weights, cfg.default, 4, cfg.parts)
  checkPlan(names, shards, cfg.parts)
  const heaviest = Math.max(...Object.values(cfg.weights))
  const ls = shards.map((s) => s.load)
  assert.ok(Math.max(...ls) - Math.min(...ls) <= heaviest, `${f}: balanced, loads ${ls}`)
}

// ci.yml: a matrix of N shards must call the split with --of N everywhere, so a change 3 -> 4 cannot be half done (a shard left out would drop packages).
const ci = fs.readFileSync(path.join(here, '..', '..', '.github', 'workflows', 'ci.yml'), 'utf8')
const jobText = (name) => {
  const m = new RegExp(String.raw`^  ${name}:\r?\n([\s\S]*?)(?=^  [A-Za-z0-9_-]+:\r?\n)`, 'm').exec(ci)
  assert.ok(m, `${name} is a job of ci.yml`)
  return m[1]
}
function checkMatrix(job, t) {
  const mat = /shard: \[([^\]]*)\]/.exec(t)
  assert.ok(mat, `${job}: has a shard matrix`)
  const n = mat[1].split(',').length
  assert.deepEqual(mat[1].split(',').map((s) => Number(s.trim())), Array.from({ length: n }, (_, i) => i + 1), `${job}: matrix is 1..N`)
  const ofs = [...t.matchAll(/--of (\d+)/g)].map((x) => Number(x[1]))
  assert.ok(ofs.length >= 2, `${job}: --check and --shard both name the shard count`)
  assert.ok(ofs.every((x) => x === n), `${job}: every --of is ${n} (found ${ofs})`)
  assert.ok(t.includes('name: ' + job + ' (${{ matrix.shard }}/' + n + ')'), `${job}: job name shows /${n}`)
}
for (const job of ['go-tests', 'go-race', 'linux-tests']) checkMatrix(job, jobText(job))
for (const job of ['go-tests', 'go-race', 'linux-tests']) {
  const text = jobText(job)
  const n = /shard: \[([^\]]*)\]/.exec(text)[1].split(',').length
  const badCount = text.replace(`--of ${n}`, '--of 3')
  assert.notEqual(text, badCount, `${job}: shard-count mutant changes the file`)
  assert.throws(() => checkMatrix(job, badCount), `${job}: reject planner/matrix mismatch`)
  assert.throws(() => checkMatrix(job, text.replace(/shard: \[[^\]]*\]/, 'shard: [1, 2, 4]')), `${job}: reject missing matrix leg`)
}
assert.match(jobText('go-race'), /--weights tools\/ci\/go-race-shard-weights\.json/, 'go-race uses its own weights')
assert.match(jobText('linux-tests'), /--weights tools\/ci\/go-linux-shard-weights\.json/, 'linux-tests uses measured Linux weights')
// A partial refresh must never limit the planner to packages present in the weights.
const unknownPlan = split(['m/known', 'm/new'], { 'm/known': 100 }, 2, 2)
assert.deepEqual(unknownPlan.flatMap(s => s.packages).sort(), ['m/known', 'm/new'])
assert.deepEqual(unknownPlan.map(s => s.load), [100, 2])
// The local pipeline keys step settings on the step name, so a renamed shard step must be renamed there too.
const local = fs.readFileSync(path.join(here, '..', '..', '.github', 'local-ci.yml'), 'utf8')
const goTestsN = /--of (\d+)/.exec(jobText('go-tests'))[1]
assert.ok(local.includes(`Go - tests (shard \${{ matrix.shard }} of ${goTestsN})`), `local-ci.yml names the go-tests step "of ${goTestsN}"`)
// BL-1656: every job and step that local-ci.yml names must exist. A name that matches nothing is ignored without a word: the race step
// left its Linux container that way when its shards went from 4 to 5, ran on the Windows host and failed there while GitHub passed.
const workflowText = (file) => {
  const at = path.join(here, '..', '..', '.github', 'workflows', file)
  return fs.existsSync(at) ? fs.readFileSync(at, 'utf8') : null
}
const unquote = (s) => s.trim().replace(/^(["'])(.*)\1$/, '$2')
const jobsOf = (text) => {
  const jobs = new Map()
  let inJobs = false
  let steps = null
  for (const line of text.split(/\r?\n/)) {
    if (/^\S/.test(line) && !line.startsWith('#')) inJobs = /^jobs:/.test(line)
    if (!inJobs) continue
    const job = /^ {2}([\w-]+):\s*(?:#.*)?$/.exec(line)
    if (job) jobs.set(job[1], steps = new Set())
    const step = /^ {6}(?:- | {2})name: (.+)$/.exec(line)
    if (step && steps) steps.add(unquote(step[1]))
  }
  return jobs
}
// The reader takes the plain layout of local-ci.yml only. A line it cannot place is an error, so it never skips a name that the Go loader would use.
const localNames = (text) => {
  const names = []
  let inJobs = false
  let file, job, inSteps
  for (const line of text.split(/\r?\n/)) {
    if (/^\s*(#|$)/.test(line)) continue
    if (/^\S/.test(line)) {
      inJobs = /^["']?jobs\b/.test(line)
      assert.ok(!inJobs || /^jobs:\s*(#.*)?$/.test(line), `local-ci.yml: cannot read "${line}"`)
      continue
    }
    if (!inJobs) continue
    const [, pad, key, value] = /^( *)("[^"\\]*"|[\w.-]+):(?:\s+(.*))?$/.exec(line) ?? []
    const open = !value || value.startsWith('#')
    const known = key !== undefined && (
      (pad.length === 2 && open) || (pad.length === 4 && open && file) ||
      (pad.length === 6 && job && open === key.startsWith('step-')) ||
      (pad.length === 8 && inSteps && key.startsWith('"')) || (pad.length === 10 && inSteps && !open))
    assert.ok(known, `local-ci.yml: cannot read "${line.trim()}"; keep the layout of the other entries (step names in double quotes)`)
    if (pad.length === 2) { file = key; job = undefined; inSteps = false }
    if (pad.length === 4) { names.push({ file, job: job = key }); inSteps = false }
    if (pad.length === 6) inSteps = open
    if (pad.length === 8) names.push({ file, job, step: unquote(key) })
  }
  return names
}
const strayNames = (text) => localNames(text).filter(({ file, job, step }) => {
  const steps = jobsOf(workflowText(file) ?? '').get(job)
  return !steps || (step !== undefined && !steps.has(step))
}).map(({ file, job, step }) => [file, job, step].filter(Boolean).join(' > '))
assert.ok(localNames(local).filter((n) => n.step).length >= 20, 'the reader finds the step settings of local-ci.yml')
assert.deepEqual(strayNames(local), [], 'local-ci.yml names a job or step that its workflow does not have (renamed?)')
const raceN = /--of (\d+)/.exec(jobText('go-race'))[1]
// The step name has no shard count: local-ci.yml finds the step by its name, so each change of the count could break the match (it did on
// master, where the workflow said 5 and local-ci.yml 4, and the race step of a release pull request ran on the Windows host).
const raceStep = 'Go - race detector (shard ${{ matrix.shard }}, compared with the baselines)'
assert.ok(local.includes(`"${raceStep}":`) && jobText('go-race').includes(`- name: ${raceStep}\n`.replace('\n', ci.includes('\r\n') ? '\r\n' : '\n')), 'the race step has the same name in both files, without a shard count')
// The build cache is saved once per key: the key must change with the split, or a new split compiles the moved packages in every run.
const checkRaceCache = (text) => {
  const keys = [...text.matchAll(/^ +key: (go-race-build-.+?)\r?$/gm)].map(m => m[1])
  assert.equal(keys.length, 2, 'the race cache is restored and saved')
  assert.equal(keys[0], keys[1], 'the race cache is saved under the key it is looked up by')
  assert.ok(keys[0].includes(`of${raceN}-`) && keys[0].includes("hashFiles('tools/ci/go-race-shard-weights.json')"), 'the race cache key names the split')
}
checkRaceCache(jobText('go-race'))
assert.throws(() => checkRaceCache(jobText('go-race').replaceAll(`of${raceN}-`, '-')), /names the split/)
assert.throws(() => checkRaceCache(jobText('go-race').replace(`of${raceN}-`, 'of99-')), /saved under the key/)
const oldRace = local.replace('race detector (shard ${{ matrix.shard }},', 'race detector (shard ${{ matrix.shard }} of 99,')
assert.deepEqual(strayNames(oldRace), ['ci.yml > go-race > Go - race detector (shard ${{ matrix.shard }} of 99, compared with the baselines)'], 'a renamed step is reported')
for (const bad of [
  '\n  ci.yml: {nope: {skip: x}}', '\n  ci.yml:\n    nope: {skip: x}', '\n  ci.yml:\n    go-race:\n      step-watch: {"Nope": cmd}',
  '\n  ci.yml:\n    go-race:\n      step-env:\n          "Nope":\n            A: b', '\n  ci.yml:\n    go-race:\n      step-watch:\n        Nope step: cmd',
]) assert.throws(() => localNames(`jobs:${bad}\n`), /cannot read/, `a layout the reader does not know is refused: ${bad}`)
assert.throws(() => localNames('jobs: {ci.yml: {nope: {skip: x}}}\n'), /cannot read/)
assert.deepEqual(strayNames(local.replace('\n    go-race:', '\n    go-raced:')).map((n) => n.split(' > ')[1]), ['go-raced', 'go-raced'], 'a renamed job is reported')
console.log('ci shard matrices: ok')

const e2eTool = path.join(here, 'shard-e2e-specs.mjs')
const e2eDir = path.join(here, '..', 'e2e')
const e2eSpecs = fs.readdirSync(path.join(e2eDir, 'specs'), { recursive: true, withFileTypes: true })
  .filter((file) => file.isFile() && file.name.endsWith('.spec.ts'))
  .map((file) => path.relative(e2eDir, path.join(file.parentPath, file.name)).split(path.sep).join('/'))
  .sort()
const e2eWeights = JSON.parse(fs.readFileSync(path.join(here, 'e2e-shard-weights.json'), 'utf8'))
for (const [file, seconds] of Object.entries(e2eWeights)) {
  assert.ok(Number.isInteger(seconds) && seconds >= 0, `${file}: weight is in whole seconds`)
}
const runE2eShard = (...args) => spawnSync(process.execPath, [e2eTool, ...args], { encoding: 'utf8' })
const e2eWeight = (file) => e2eWeights[file.slice('specs/'.length)] ?? 5
for (const n of [1, 2, 3, 4, 5, 6]) {
  const results = Array.from({ length: n }, (_, i) => runE2eShard('--shard', i + 1, '--of', n))
  for (const result of results) assert.equal(result.status, 0, result.stderr)
  const files = results.map((result) => result.stdout.trim().split(/\r?\n/))
  assert.deepEqual(files.flat().sort(), e2eSpecs, `every e2e spec exactly once for ${n} shards`)
  if (n === 4 || n === 6) {
    const loads = files.map((shard) => shard.reduce((sum, file) => sum + e2eWeight(file), 0))
    const mean = loads.reduce((sum, load) => sum + load, 0) / n
    const biggest = Math.max(...e2eSpecs.map(e2eWeight))
    assert.ok(loads.every((load) => Math.abs(load - mean) <= biggest), `balanced e2e shards, loads ${loads}`)
    if (n === 6) assert.ok(Math.max(...loads) - Math.min(...loads) <= 1, `six shards within one second: ${loads}`)
    const again = runE2eShard('--shard', 2, '--of', n)
    assert.equal(again.status, 0, again.stderr)
    assert.equal(again.stdout, results[1].stdout, 'the e2e shard files are deterministic')
  }
}
const emptyShard = runE2eShard('--check', '--of', e2eSpecs.length + 1)
assert.equal(emptyShard.status, 1, 'an empty e2e shard fails the check')
assert.match(emptyShard.stderr, /empty shards:/)
const badShard = runE2eShard('--shard', 5, '--of', 4)
assert.equal(badShard.status, 1, 'an out-of-range e2e shard fails')
assert.match(badShard.stderr, /--shard must be 1\.\.4/)
console.log('shard-e2e-specs: ok')

// Fast-gate uses a stable step name for every matrix leg's local lock and window watcher.
const fast = fs.readFileSync(path.join(here, '..', '..', '.github', 'workflows', 'fast-gate.yml'), 'utf8')
const fastLocal = local.split('  ci.yml:')[0].replaceAll('\r\n', '\n') // a Windows checkout has CRLF; replace() below must see the same newlines as `mapping`
assert.ok(!fastLocal.includes('step-exclusive:'), 'Go test step no longer holds the whole-step lock')
for (const platform of ['Linux', 'Windows']) {
  const stepName = platform === 'Windows' ? 'Go - tests of the affected packages (Windows)' : 'Go - tests of the affected packages (Linux, compared with the baseline)'
  assert.ok(fast.includes('- name: ' + stepName))
  for (const key of ['step-watch']) {
    const mapping = key + ':\n        "' + stepName + '":'
    const matches = (text) => text.replaceAll('\r\n', '\n').includes(mapping)
    assert.ok(matches(fastLocal), key + ' names the fast test step')
    assert.ok(!matches(fastLocal.replace(mapping, key + ':\n        "renamed":')), key + ': a stale step name is caught')
  }
}
const fastJobText = name => new RegExp(`^  ${name}:\\r?\\n([\\s\\S]*?)(?=^  [\\w-]+:|$(?![\\s\\S]))`, 'm').exec(fast)?.[1] ?? ''
const winLocal = /^    go-tests-windows:\n([\s\S]*?)(?=^    [\w-]+:|$(?![\s\S]))/m.exec(fastLocal)?.[1] ?? ''
assert.ok(winLocal.includes('step-watch:'), 'Windows local job has its own watcher mapping')
assert.doesNotMatch(winLocal, /^\s*(?:exclusive|step-exclusive|skip|advisory):/m, 'Windows local job must gate and leave locking to go-test-run')

// BL-1659: parts run one after another, each alone; the race weights must say so (serial), or one shard gets three parts and runs out of time.
{
  const cfg = JSON.parse(fs.readFileSync(path.join(here, 'go-race-shard-weights.json'), 'utf8'))
  assert.ok(cfg.serial > 1, 'race weights count packages in parts as running alone')
  const shards = Number(/--of (\d+) --weights tools\/ci\/go-race-shard-weights\.json/.exec(jobText('go-race'))?.[1])
  assert.ok(shards > 1, 'the race job says how many shards it has')
  // The fault itself: old weights gave one shard three of the eight parts. No shard may get more than its even share.
  const parts = weights => split(Object.keys(cfg.weights), weights, cfg.default, shards, cfg.parts).map(s => s.packages.filter(p => p.includes('@')).length)
  const most = Math.ceil(Object.values(cfg.parts).reduce((a, b) => a + b, 0) / shards)
  assert.ok(Math.max(...parts(cfg.weights)) <= most, `no race shard gets more than ${most} parts: ${parts(cfg.weights)}`)
  // And the planned time must come out even: one big package that is not split would show here.
  const loads = weights => split(Object.keys(cfg.weights), weights, cfg.default, shards, cfg.parts).map(s => s.packages.reduce((sum, unit) => {
    const [p, part] = unit.split('@')
    return sum + cfg.weights[p] / cfg.serial / (part ? cfg.parts[p] : 1)
  }, 0))
  const spread = l => (Math.max(...l) - Math.min(...l)) / Math.max(...l)
  assert.ok(spread(loads(cfg.weights)) < 0.1, `race shards take about the same time: ${loads(cfg.weights).map(Math.round)}`)
}

// Mutants exercise the same validator used by --check.
const partConfig = {'m/a':2}
const plan = split(['m/a','m/b'], {'m/a':100}, 2, 4, partConfig)
checkPlan(['m/a','m/b'],plan,partConfig)
assert.throws(()=>checkPlan(['m/a','m/b'],plan.map(s=>({...s,packages:s.packages.filter(p=>p!=='m/a@1/2')})),partConfig), /complete parts/)
assert.throws(()=>checkPlan(['m/a','m/b'],[...plan,{packages:['m/a']}],partConfig), /complete parts/)
assert.throws(()=>checkPlan(['m/a','m/b'],[...plan,{packages:['m/a@1/2']}],partConfig), /complete parts/)
assert.deepEqual(split(['m/a'],{},2,1,partConfig)[0].packages,['m/a'])
assert.deepEqual(splitSolo(['m/a'],{},2,4,12,partConfig)[0].packages,['m/a'])
assert.deepEqual(split(['m/b'],{},2,4,partConfig), split(['m/b'],{},2,4))
const mutantDir = fs.mkdtempSync(path.join(here, '.shard-mutants-'))
try {
  const source = fs.readFileSync(path.join(here,'shard-go-packages.mjs'),'utf8')
  const planner = path.join(mutantDir,'planner.mjs'), list = path.join(mutantDir,'packages.txt'), cfg = path.join(mutantDir,'weights.json')
  fs.writeFileSync(list,'m/a\nm/b\n'); fs.writeFileSync(cfg,JSON.stringify({default:2,weights:{'m/a':100},parts:partConfig}))
  for (const mutation of [
    "shards.forEach(s => { s.packages = s.packages.filter(p => p !== 'm/a@1/2') })",
    "shards[0].packages.push('m/a')",
  ]) {
    fs.writeFileSync(planner,source.replace('./desktop-packages.mjs', new URL('./desktop-packages.mjs', import.meta.url).href).replace('if (check) {',`if (check) { ${mutation};`))
    const result=spawnSync(process.execPath,[planner,'--check','--of','4','--packages',list,'--weights',cfg],{encoding:'utf8'})
    assert.equal(result.status,1); assert.match(result.stderr,/complete parts/)
  }
} finally { fs.rmSync(mutantDir,{recursive:true,force:true}) }

function checkRunner(text, weights) {
  assert.match(text, /node tools\/ci\/go-test-run\.mjs --packages-file "\$RUNNER_TEMP\/test-packages.txt" (?:--desktop-packages tools\/ci\/desktop-packages\.json )?-- /)
  assert.ok(text.includes('printf \'%s\\n\' "$packages" > "$RUNNER_TEMP/test-packages.txt"'))
  if (weights) assert.equal((text.match(new RegExp(`--weights tools/ci/${weights.replaceAll('.', '\\.')}`, 'g')) ?? []).length, 2)
}
for (const [text, weights] of [
  [jobText('go-tests'), null],
  [jobText('linux-tests'), 'go-linux-shard-weights.json'],
  [jobText('go-race'), 'go-race-shard-weights.json'],
  [fastJobText('go-tests'), 'go-linux-shard-weights.json'],
  [fastJobText('go-tests-windows'), 'go-shard-weights.json'],
]) {
  checkRunner(text, weights)
  assert.throws(()=>checkRunner(text.replace('go-test-run.mjs','removed.mjs'),weights))
  assert.throws(()=>checkRunner(text.replace('printf \'%s\\n\' "$packages"','printf \'%s\\n\' ""'),weights))
  if(weights) assert.throws(()=>checkRunner(text.replace(`--weights tools/ci/${weights}`,''),weights))
}
const toolTests = fs.readFileSync(path.join(here, 'tool-tests.txt'), 'utf8')
assert.ok(fast.includes('node tools/ci/run-tool-tests.mjs'), 'the fast gate runs the tool tests through the runner')
for(const test of ['test-go-test-parts.mjs','test-go-test-run.mjs']) assert.ok(toolTests.includes(`node tools/ci/${test}`))

// Desktop packages remain whole, even if a future weights refresh supplies parts.
import { readDesktopPackages, filterDesktop, checkDesktopPartition } from './desktop-packages.mjs'
const desktopSet = readDesktopPackages()
const desktopPkg = [...desktopSet][0]
const desktopPlan = split([desktopPkg,'m/a','m/b'], {[desktopPkg]:100}, 2, 4, {[desktopPkg]:4})
assert.equal(desktopPlan.flatMap(s=>s.packages).filter(p=>p===desktopPkg).length,1)
assert.ok(!desktopPlan.flatMap(s=>s.packages).some(p=>p.startsWith(desktopPkg+'@')))
for (const shard of desktopPlan) {
  const ordinary = filterDesktop(shard.packages,desktopSet,false)
  const locked = filterDesktop(shard.packages,desktopSet,true)
  checkDesktopPartition(shard.packages,ordinary,locked)
  if(shard.packages.length) assert.throws(()=>checkDesktopPartition(shard.packages,ordinary.filter(p=>p!==shard.packages[0]),locked.filter(p=>p!==shard.packages[0])),/partition/)
}
const desktopDir=fs.mkdtempSync(path.join(here,'.desktop-shards-'))
try {
  const list=path.join(desktopDir,'packages.txt'), weights=path.join(desktopDir,'weights.json'), desktop=path.join(desktopDir,'desktop.json')
  fs.writeFileSync(list,'m/a\nm/b\nm/c\nm/d\n')
  fs.writeFileSync(weights,JSON.stringify({weights:{'m/a':100},parts:{'m/a':4,'m/b':2}}))
  fs.writeFileSync(desktop,JSON.stringify({packages:[{package:'m/a',why:'fixture'}]}))
  const tool=path.join(here,'shard-go-packages.mjs')
  const run=(...args)=>spawnSync(process.execPath,[tool,'--of','4','--packages',list,'--weights',weights,'--desktop-packages',desktop,...args],{encoding:'utf8'})
  const lines=r=>{assert.equal(r.status,0,r.stderr); return r.stdout.trim().split(/\s+/).filter(Boolean)}
  for(let i=1;i<=4;i++) {
    const all=lines(run('--shard',String(i)))
    const ordinary=lines(run('--shard',String(i),'--skip-desktop'))
    const locked=lines(run('--shard',String(i),'--only-desktop'))
    checkDesktopPartition(all,ordinary,locked)
    assert.ok(locked.every(p=>p==='m/a')); assert.ok(!ordinary.includes('m/a'))
  }
  assert.equal(run('--check','--only-desktop').status,0,'--check validates the unfiltered plan')
  assert.notEqual(run('--only-desktop','--skip-desktop').status,0)
  // CLI mutant: lose a package between the two filters, before --check.
  const source=fs.readFileSync(tool,'utf8').replace('./desktop-packages.mjs',new URL('./desktop-packages.mjs',import.meta.url).href)
  const mutant=path.join(desktopDir,'planner.mjs')
  fs.writeFileSync(mutant,source.replace('const locked = filterDesktop(s.packages, desktop, true)','const locked = filterDesktop(s.packages, desktop, true).filter(p => false)'))
  const result=spawnSync(process.execPath,[mutant,'--check','--of','4','--packages',list,'--weights',weights,'--desktop-packages',desktop],{encoding:'utf8'})
  assert.equal(result.status,1); assert.match(result.stderr,/partition/)
} finally {fs.rmSync(desktopDir,{recursive:true,force:true})}
for (const text of [jobText('go-tests'), fastJobText('go-tests'), fastJobText('go-tests-windows')]) {
  const required=/go-test-run\.mjs[^\n]*--desktop-packages tools\/ci\/desktop-packages\.json -- /
  assert.match(text,required)
  assert.doesNotMatch(text.replace('--desktop-packages tools/ci/desktop-packages.json ',''),required)
}
console.log('desktop shard partitions: ok')
