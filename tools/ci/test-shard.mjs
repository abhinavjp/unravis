// Self-test for shard-go-packages.mjs. Run: node tools/ci/test-shard.mjs
import assert from 'node:assert/strict'
import { split } from './shard-go-packages.mjs'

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
const solo = splitSolo(few, weights, 2, 2, 12)
assert.deepEqual(solo[0].packages, [...few].sort(), 'up to the limit: shard 1 takes all')
assert.deepEqual(solo[1].packages, [], 'up to the limit: shard 2 is empty')
const many = splitSolo(pkgs.slice(0, 13), weights, 2, 2, 12)
assert.ok(many[0].packages.length > 0 && many[1].packages.length > 0, 'over the limit: both shards work')
assert.deepEqual(many.flatMap((x) => x.packages).sort(), pkgs.slice(0, 13).sort(), 'over the limit: every package once')
assert.deepEqual(splitSolo(few, weights, 2, 2, 0), split(few, weights, 2, 2), 'no limit: the plain split')
console.log('shard-go-packages: ok')

// The two weights files are well formed, and every package they name lands in exactly one of 4 shards with a balanced load.
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
const here = path.dirname(fileURLToPath(import.meta.url))
for (const f of ['go-shard-weights.json', 'go-race-shard-weights.json']) {
  const cfg = JSON.parse(fs.readFileSync(path.join(here, f), 'utf8'))
  assert.ok(Number.isFinite(cfg.default) && cfg.default > 0, `${f}: default weight`)
  const names = Object.keys(cfg.weights)
  assert.ok(names.length > 20, `${f}: lists the packages`)
  for (const [p, v] of Object.entries(cfg.weights)) {
    assert.match(p, /^api-audit-explorer(\/|$)/, `${f}: ${p} is a package of this module`)
    assert.ok(Number.isFinite(v) && v > 0, `${f}: ${p} has a positive weight`)
  }
  const shards = split(names, cfg.weights, cfg.default, 4)
  assert.deepEqual(shards.flatMap((s) => s.packages).sort(), [...names].sort(), `${f}: every package in exactly one of 4 shards`)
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
// The shard count comes from the impact selection (needs.changes.outputs), so the full-run default of the `changes` job must be 1..FULL, and every Go job must take
// its matrix, its shard count (OF) and its job name from the same output pair. The weights file the job uses must match its kind.
const FULL = 4
assert.ok(ci.includes('echo "shards_win=[1,2,3,4]"') && ci.includes('echo "of_win=4"'), 'full run: win shards are 1..4 of 4')
assert.ok(ci.includes('echo "shards_race=[1,2,3,4]"') && ci.includes('echo "of_race=4"'), 'full run: race shards are 1..4 of 4')
for (const [job, kind] of [['go-tests', 'win'], ['go-race', 'race'], ['linux-tests', 'race']]) {
  const t = jobText(job)
  assert.ok(t.includes('shard: ${{ fromJSON(needs.changes.outputs.shards_' + kind + ') }}'), `${job}: matrix comes from shards_${kind}`)
  assert.ok(t.includes('OF: ${{ needs.changes.outputs.of_' + kind + ' }}'), `${job}: OF is of_${kind}`)
  assert.ok(t.includes('name: ' + job + ' (${{ matrix.shard }}/${{ needs.changes.outputs.of_' + kind + ' }})'), `${job}: job name shows /of_${kind}`)
  assert.ok(!/--of [0-9]+/.test(t), `${job}: no hard-coded --of`)
  assert.ok(t.split('--of "$OF"').length - 1 >= 2, `${job}: --check and --shard both use OF`)
}
void FULL
assert.match(jobText('go-race'), /--weights tools\/ci\/go-race-shard-weights\.json/, 'go-race uses its own weights')
// The local pipeline keys step settings on the step name, so a renamed shard step must be renamed there too.
const local = fs.readFileSync(path.join(here, '..', '..', '.github', 'local-ci.yml'), 'utf8')
const goTestsN = 4 // the full-run shard count; local-ci.yml names the step with it
assert.ok(local.includes(`Go - tests (shard \${{ matrix.shard }} of ${goTestsN})`), `local-ci.yml names the go-tests step "of ${goTestsN}"`)
console.log('ci shard matrices: ok')
