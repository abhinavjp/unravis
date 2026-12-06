// Merge saved go test text logs: node tools/ci/refresh-go-weights.mjs --weights file.json log1.txt log2.txt
// Repeated samples use their median. Cached/build-only lines are ignored; unobserved packages survive.
// JSON timing artifacts are also accepted: supply every shard from a single run together (their seconds add).
import fs from 'node:fs'
import { fileURLToPath } from 'node:url'

export function refresh(config, logs) {
  const samples = new Map()
  const measured = new Map()
  for (const log of logs) {
    if (log.trimStart().startsWith('{')) {
      // Pass all shard artifacts from ONE run: package halves add without knowing about @.
      for (const [pkg, seconds] of Object.entries(JSON.parse(log))) {
        if (!Number.isFinite(seconds) || seconds < 0) throw new Error(`invalid seconds for ${pkg}`)
        measured.set(pkg, (measured.get(pkg) ?? 0) + seconds)
      }
      continue
    }
    for (const line of log.split(/\r?\n/)) {
      const m = /^(?:\d{4}-\d\d-\d\dT\S+Z\s+)?(?:ok|FAIL)\s+(\S+)\s+(\d+(?:\.\d+)?)s(?:\s|$)/.exec(line)
      if (!m) continue
      const seconds = Number(m[2])
      if (!Number.isFinite(seconds)) continue
      samples.set(m[1], [...(samples.get(m[1]) ?? []), Math.max(0.001, seconds)])
    }
  }
  if (!samples.size && !measured.size) throw new Error('no timed go test package results found')
  const weights = { ...config.weights }
  for (const [pkg, values] of samples) {
    values.sort((a, b) => a - b)
    const i = Math.floor(values.length / 2)
    weights[pkg] = Math.round((values.length % 2 ? values[i] : (values[i - 1] + values[i]) / 2) * 1000) / 1000
  }
  for (const [pkg, seconds] of measured) weights[pkg] = Math.max(0.001, Math.round(seconds * 1000) / 1000)
  return { ...config, weights: Object.fromEntries(Object.entries(weights).sort(([a], [b]) => a.localeCompare(b))) }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const [flag, file, ...logs] = process.argv.slice(2)
  if (flag !== '--weights' || !file || !logs.length) throw new Error('usage: refresh-go-weights.mjs --weights file.json log1.txt [log2.txt ...]')
  const config = JSON.parse(fs.readFileSync(file, 'utf8'))
  const updated = refresh(config, logs.map(p => fs.readFileSync(p, 'utf8')))
  fs.writeFileSync(file, JSON.stringify(updated, null, 2) + '\n')
  console.log(`${file}: ${Object.keys(updated.weights).length} packages (existing packages retained)`)
}
