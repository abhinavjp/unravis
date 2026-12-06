import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { pathToFileURL } from 'node:url'
import { listNames, partRegex } from './go-test-parts.mjs'

export function run(packages, flags) {
  if (!packages.length) throw new Error('empty package list')
  if (flags.some(f => /^-run(?:=|$)/.test(f))) throw new Error('-run is owned by the part runner')
  const whole = [], parts = []
  for (const unit of packages) {
    const m = /^(.*)@(\d+)\/(\d+)$/.exec(unit)
    if (m) parts.push({ pkg: m[1], part: Number(m[2]), of: Number(m[3]) })
    else if (unit.includes('@')) throw new Error(`invalid part: ${unit}`)
    else whole.push(unit)
  }
  const coverIndex = flags.findIndex(f => /^-coverprofile(?:=|$)/.test(f))
  const cover = coverIndex < 0 ? null : flags[coverIndex].includes('=') ? flags[coverIndex].slice('-coverprofile='.length) : flags[coverIndex + 1]
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'go-test-parts-'))
  let code = 0, infrastructureFailure = false
  const calls = whole.length ? [{ pkgs: whole }] : []
  calls.push(...parts.map(p => ({ ...p, pkgs: [p.pkg] })))
  const names = new Map()
  let header = null
  try {
    if (cover) fs.writeFileSync(cover, '')
    for (const [i, call] of calls.entries()) {
      try {
        const args = [...flags]
        if (cover) {
          const profile = path.join(dir, `${i}.cover`)
          args.splice(coverIndex, flags[coverIndex].includes('=') ? 1 : 2, `-coverprofile=${profile}`)
        }
        if (call.pkg) {
          if (!names.has(call.pkg)) names.set(call.pkg, listNames(call.pkg, flags))
          args.push('-run', partRegex(names.get(call.pkg), call.part, call.of))
        }
        const result = spawnSync('go', ['test', ...args, ...call.pkgs], { stdio: 'inherit' })
        if (result.error || result.signal) throw result.error ?? new Error(`go terminated by ${result.signal}`)
        if (!code && result.status) code = result.status
        if (cover) {
          const profile = path.join(dir, `${i}.cover`)
          if (fs.existsSync(profile)) {
            const [mode, ...blocks] = fs.readFileSync(profile, 'utf8').trimEnd().split(/\r?\n/)
            if (!/^mode: (set|count|atomic)$/.test(mode) || (header && header !== mode)) throw new Error('invalid or mismatched coverage mode')
            if (!header) { header = mode; fs.appendFileSync(cover, mode + '\n') }
            // set mode may repeat blocks: diff-cover.mjs ORs duplicates across part profiles.
            if (blocks.length) fs.appendFileSync(cover, blocks.join('\n') + '\n')
          } else if (!result.status) throw new Error('successful go test produced no coverage profile')
        }
      } catch (error) {
        console.error(`go-test-run: ${error.message}`)
        infrastructureFailure = true
      }
    }
  } finally { fs.rmSync(dir, { recursive: true, force: true }) }
  // Baseline jobs accept go's exit 1; listing/runner failures must bypass that allowance.
  return infrastructureFailure ? 2 : code
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const args = process.argv.slice(2), sep = args.indexOf('--')
    if (args[0] !== '--packages-file' || sep !== 2) throw new Error('usage: --packages-file <file|-> -- <go test flags>')
    const packages = fs.readFileSync(args[1] === '-' ? 0 : args[1], 'utf8').trim().split(/\s+/).filter(Boolean)
    process.exitCode = run(packages, args.slice(sep + 1))
  } catch (error) { console.error(`go-test-run: ${error.message}`); process.exitCode = 2 }
}
