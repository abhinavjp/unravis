#!/usr/bin/env node
// Reads `go test -json` output (a file) and prints {"<package>": seconds} for the package-level results.
// Used by the Linux and race jobs of ci.yml to keep per-package timings as an artifact, so the shard weights
// (tools/ci/go-race-shard-weights.json) can be refreshed from measured numbers instead of estimates.
// Usage: node tools/ci/go-test-timings.mjs go-test.json > go-timings.json
import { readFileSync } from 'node:fs'
import { pathToFileURL } from 'node:url'

export function timings(text) {
  const out = {}
  for (const line of String(text).split('\n')) {
    if (!line.startsWith('{')) continue
    let e
    try { e = JSON.parse(line) } catch { continue }
    if (!e || e.Test || !e.Package || typeof e.Elapsed !== 'number') continue
    if (e.Action !== 'pass' && e.Action !== 'fail') continue
    // Multiple part runs in this shard add; refresh-go-weights adds the shard artifacts.
    out[e.Package] = (out[e.Package] ?? 0) + e.Elapsed
  }
  return Object.fromEntries(Object.entries(out).map(([p, seconds]) => [p, Math.round(seconds * 10) / 10]))
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const file = process.argv[2]
  if (!file) { console.error('usage: node go-test-timings.mjs <go-test.json>'); process.exit(2) }
  process.stdout.write(JSON.stringify(timings(readFileSync(file, 'utf8')), null, 1) + '\n')
}
