// Splits the module's Go packages into N shards so CI can run `go test` on them in parallel.
//
//   node tools/ci/shard-go-packages.mjs --shard 2 --of 3        prints shard 2's packages, one per line
//   node tools/ci/shard-go-packages.mjs --check --of 3          prints every shard and fails on a gap or overlap
//   --packages <file>   split the packages in this file (one per line) and not `go list ./...`
//   --desktop-packages <file>  desktop package list (default: desktop-packages.json beside this script)
//   --only-desktop / --skip-desktop  filter after planning; --check still checks the complete plan
//   --solo-up-to <n>    when n packages or fewer are listed, shard 1 takes them all and the other shards are empty
//                       (a shard job costs about a minute to start; two of them for a handful of packages only add cost)
//   weights.parts      optional { "package": N }; desktop packages always stay whole
//
// Every shard job computes the split from the same `go list ./...` output and the same weights file,
// so the shards are disjoint and together hold every package. Weights (tools/ci/go-shard-weights.json)
// only balance the load: a stale or missing number makes one shard slower, it never drops a test.
// Test the logic with: node tools/ci/test-shard.mjs
import { execFileSync } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { readDesktopPackages, filterDesktop, checkDesktopPartition } from './desktop-packages.mjs'

const here = dirname(fileURLToPath(import.meta.url))

/** Greedy balance: heaviest package first, onto the lightest shard. Ties break on shard index, then name. */
export function split(packages, weights, defaultWeight, shards, parts = {}, desktop = readDesktopPackages()) {
  parts = Object.fromEntries(Object.entries(parts).filter(([p]) => !desktop.has(p)))
  if (!Number.isInteger(shards) || shards < 1) throw new Error(`shard count must be a positive integer, got ${shards}`)
  const unique = [...new Set(packages)]
  const units = unique.flatMap(p => {
    const n = parts[p] ?? 1
    if (!Number.isInteger(n) || n < 1) throw new Error(`invalid parts for ${p}`)
    return Array.from({ length: n }, (_, i) => n === 1 ? p : `${p}@${i + 1}/${n}`)
  })
  const w = (unit) => {
    const [p, part] = unit.split('@')
    return (Object.hasOwn(weights, p) ? weights[p] : defaultWeight) / (part ? Number(part.split('/')[1]) : 1)
  }
  const ordered = units.sort((a, b) => w(b) - w(a) || (a < b ? -1 : a > b ? 1 : 0))
  const out = Array.from({ length: shards }, () => ({ load: 0, packages: [] }))
  for (const p of ordered) {
    let best = out[0]
    for (const s of out) if (s.load < best.load) best = s
    best.packages.push(p)
    best.load += w(p)
  }
  for (const s of out) {
    // Collapse only a complete set: collapsing a subset for N > 2 would repeat tests elsewhere.
    for (const p of unique) if (parts[p] > 1 && Array.from({ length: parts[p] }, (_, i) => `${p}@${i + 1}/${parts[p]}`).every(u => s.packages.includes(u))) {
      s.packages = s.packages.filter(u => !u.startsWith(`${p}@`))
      s.packages.push(p)
    }
    s.packages.sort()
  }
  return out
}

/** Like split, but a small list stays whole in shard 1 (see --solo-up-to). */
export function splitSolo(packages, weights, defaultWeight, shards, soloUpTo, parts = {}, desktop = readDesktopPackages()) {
  const unique = [...new Set(packages)]
  if (soloUpTo > 0 && unique.length <= soloUpTo) {
    const out = split([], weights, defaultWeight, shards)
    out[0].packages = unique.sort()
    out[0].load = unique.reduce((t, p) => t + (Object.hasOwn(weights, p) ? weights[p] : defaultWeight), 0)
    return out
  }
  return split(packages, weights, defaultWeight, shards, parts, desktop)
}

export function checkPlan(packages, shards, parts = {}) {
  const units = shards.flatMap(s => s.packages)
  const expected = new Set(packages)
  for (const unit of units) if (!expected.has(unit.split('@')[0])) throw new Error(`unexpected unit: ${unit}`)
  for (const p of expected) {
    const actual = units.filter(u => u === p || u.startsWith(`${p}@`)).sort()
    const allParts = Array.from({ length: parts[p] ?? 1 }, (_, i) => `${p}@${i + 1}/${parts[p]}`).sort()
    if (!(actual.length === 1 && actual[0] === p) && !(parts[p] > 1 && JSON.stringify(actual) === JSON.stringify(allParts))) throw new Error(`not in exactly one shard or complete parts: ${p}`)
  }
}

function arg(name, fallback) {
  const i = process.argv.indexOf(`--${name}`)
  return i === -1 ? fallback : process.argv[i + 1]
}

function main() {
  const of = Number(arg('of', '1'))
  const check = process.argv.includes('--check')
  const shard = Number(arg('shard', '0'))
  const weightsFile = arg('weights', join(here, 'go-shard-weights.json'))
  const listFile = arg('packages', '')
  const cfg = JSON.parse(readFileSync(weightsFile, 'utf8'))
  const desktop = readDesktopPackages(arg('desktop-packages', undefined))
  if (process.argv.includes('--only-desktop') && process.argv.includes('--skip-desktop')) throw new Error('desktop filters are mutually exclusive')
  const parts = Object.fromEntries(Object.entries(cfg.parts ?? {}).filter(([p]) => !desktop.has(p)))
  const listing = listFile
    ? readFileSync(listFile, 'utf8')
    : execFileSync('go', ['list', './...'], { windowsHide: true, encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'] })
  const packages = listing.split(/\r?\n/).map((l) => l.trim()).filter(Boolean)
  if (packages.length === 0) throw new Error('no Go packages found')
  const soloUpTo = Number(arg('solo-up-to', '0'))
  const shards = splitSolo(packages, cfg.weights ?? {}, cfg.default ?? 2, of, soloUpTo, parts, desktop)
  const filtered = shards.map(s => {
    const ordinary = filterDesktop(s.packages, desktop, false)
    const locked = filterDesktop(s.packages, desktop, true)
    checkDesktopPartition(s.packages, ordinary, locked)
    return process.argv.includes('--only-desktop') ? locked : process.argv.includes('--skip-desktop') ? ordinary : s.packages
  })

  if (check) {
    checkPlan(packages, shards, parts)
    shards.forEach((s, i) => console.log(`shard ${i + 1}: ${s.packages.length} packages, weight ${s.load}`))
    console.log(`ok: ${packages.length} packages, each whole once or all parts once across ${of} shards`)
    return
  }
  if (!Number.isInteger(shard) || shard < 1 || shard > of) throw new Error(`--shard must be 1..${of}`)
  const known = new Set(Object.keys(cfg.weights ?? {}))
  const unknown = packages.filter((p) => !known.has(p))
  console.error(`shard ${shard}/${of}: ${shards[shard - 1].packages.length} packages, weight ${shards[shard - 1].load} (${unknown.length} packages use the default weight)`)
  if (filtered[shard - 1].length) console.log(filtered[shard - 1].join('\n'))
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) main()
