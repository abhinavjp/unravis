// Splits the Playwright spec files into N shards by their estimated run time.
//
//   node tools/ci/shard-e2e-specs.mjs --shard 2 --of 4   prints shard 2's paths, one per line, relative to tools/e2e
//   node tools/ci/shard-e2e-specs.mjs --check --of 4     prints the plan and fails on a gap, overlap, or empty shard
//   --specs-dir <dir>   list specs in this directory instead of tools/e2e/specs
//   --weights <file>    read per-spec seconds from this JSON file instead of tools/ci/e2e-shard-weights.json
//
// The spec directory determines coverage. New files with no recorded time count as 5 seconds.
// Test the split with: node tools/ci/test-shard.mjs
import { readFileSync, readdirSync } from 'node:fs'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'
import { split } from './shard-go-packages.mjs'

const here = dirname(fileURLToPath(import.meta.url))
const e2eDir = join(here, '..', 'e2e')
const defaultWeight = 5

function arg(name, fallback) {
  const i = process.argv.indexOf(`--${name}`)
  return i === -1 ? fallback : process.argv[i + 1]
}

const of = Number(arg('of', '1'))
const check = process.argv.includes('--check')
const shard = Number(arg('shard', '0'))
const specsDir = resolve(arg('specs-dir', join(e2eDir, 'specs')))
const weightsFile = arg('weights', join(here, 'e2e-shard-weights.json'))
const weights = JSON.parse(readFileSync(weightsFile, 'utf8'))
const specs = readdirSync(specsDir, { recursive: true, withFileTypes: true })
  .filter((file) => file.isFile() && file.name.endsWith('.spec.ts'))
  .map((file) => relative(specsDir, join(file.parentPath, file.name)).split(sep).join('/'))

if (specs.length === 0) throw new Error('no e2e spec files found')
const shards = split(specs, weights, defaultWeight, of)

if (check) {
  const seen = new Map()
  const empty = []
  shards.forEach(({ packages: files, load }, i) => {
    console.log(`shard ${i + 1}: ${files.length} spec files, ${load} s`)
    if (files.length === 0) empty.push(i + 1)
    for (const file of files) seen.set(file, (seen.get(file) ?? 0) + 1)
  })
  const bad = specs.filter((file) => seen.get(file) !== 1)
  if (bad.length) console.error(`not in exactly one shard: ${bad.join(', ')}`)
  if (empty.length) console.error(`empty shards: ${empty.join(', ')}`)
  if (bad.length || empty.length) process.exit(1)
  console.log(`ok: ${specs.length} spec files, each in exactly one of ${of} shards`)
} else {
  if (!Number.isInteger(shard) || shard < 1 || shard > of) throw new Error(`--shard must be 1..${of}`)
  const { packages: files, load } = shards[shard - 1]
  if (files.length === 0) throw new Error(`empty shard: ${shard}`)
  const unknown = specs.filter((file) => !Object.hasOwn(weights, file))
  console.error(`shard ${shard}/${of}: ${files.length} spec files, ${load} s (${unknown.length} spec files use the default weight)`)
  console.log(files.map((file) => relative(e2eDir, join(specsDir, file)).split(sep).join('/')).join('\n'))
}
