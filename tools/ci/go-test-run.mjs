import { spawnSync } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { listNames, partRegexes } from './go-test-parts.mjs'
import { readDesktopPackages, commandWords } from './desktop-packages.mjs'

// The factor is localTimeoutFactor in internal/localci/run.go. The floor stays below localTimeoutFloor there (45), so that
// Go's own timeout names the test that hangs before the runner stops the whole job.
const localTimeoutFactor = 4
const localTimeoutFloor = 30 // minutes

export function scaleLocalTestTimeout(args, env) {
  if (env.LOCAL_CI_RUNNER !== 'true') return args
  const scaled = [...args]
  const units = { h: 3600, m: 60, s: 1, ms: 1e-3, us: 1e-6, 'µs': 1e-6, 'μs': 1e-6, ns: 1e-9 }
  for (let i = 0; i < scaled.length; i++) {
    const inline = scaled[i].startsWith('-timeout=')
    if (!inline && scaled[i] !== '-timeout') continue
    const value = inline ? scaled[i].slice('-timeout='.length) : scaled[++i]
    if (typeof value !== 'string') continue
    const parts = [...value.matchAll(/(\d+(?:\.\d*)?|\.\d+)(ms|us|µs|μs|ns|h|m|s)/g)]
    // Leave invalid durations for Go to reject instead of masking a bad flag.
    if (value !== '0' && (!parts.length || parts.map(p => p[0]).join('') !== value)) continue
    const seconds = parts.reduce((sum, p) => sum + Number(p[1]) * units[p[2]], 0)
    // A zero timeout switches go's limit off: scaling it would put a limit where the caller asked for none.
    if (!Number.isFinite(seconds) || seconds === 0) continue
    const duration = `${Math.max(Math.ceil(seconds * localTimeoutFactor / 60), localTimeoutFloor)}m`
    scaled[i] = inline ? `-timeout=${duration}` : duration
  }
  return scaled
}

// A Windows command line holds about 32,000 characters: a change to a package that many others import lists hundreds of packages, and one
// go test call with all of them failed to start (spawnSync ENAMETOOLONG). The ordinary packages go in calls of at most this many characters.
const maxPackageChars = 12000
export function chunkPackages(pkgs, max = maxPackageChars) {
  const chunks = []
  let cur = [], size = 0
  for (const p of pkgs) {
    if (cur.length && size + p.length + 1 > max) { chunks.push(cur); cur = []; size = 0 }
    cur.push(p); size += p.length + 1
  }
  if (cur.length) chunks.push(cur)
  return chunks
}

// only: 'ordinary' runs everything but the desktop packages, 'desktop' runs just those, so a caller can wait for the desktop lock
// without holding anything else (prepush.sh). A half with no packages passes: the other half has them.
export function run(packages, flags, desktop = readDesktopPackages(), only = '') {
  if (!packages.length) throw new Error('empty package list')
  if (!['', 'ordinary', 'desktop'].includes(only)) throw new Error(`--only takes ordinary or desktop, not ${only}`)
  if (flags.some(f => /^-run(?:=|$)/.test(f))) throw new Error('-run is owned by the part runner')
  const whole = [], parts = []
  for (const unit of packages) {
    const m = /^(.*)@(\d+)\/(\d+)$/.exec(unit)
    if (m && desktop.has(m[1])) throw new Error(`desktop package cannot be split: ${unit}`)
    if (m) parts.push({ pkg: m[1], part: Number(m[2]), of: Number(m[3]) })
    else if (unit.includes('@')) throw new Error(`invalid part: ${unit}`)
    else whole.push(unit)
  }
  const coverIndex = flags.findIndex(f => /^-coverprofile(?:=|$)/.test(f))
  const cover = coverIndex < 0 ? null : flags[coverIndex].includes('=') ? flags[coverIndex].slice('-coverprofile='.length) : flags[coverIndex + 1]
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'go-test-parts-'))
  let code = 0, infrastructureFailure = false
  const ordinary = whole.filter(p => !desktop.has(p)), locked = whole.filter(p => desktop.has(p))
  const calls = chunkPackages(ordinary).map(pkgs => ({ pkgs }))
  calls.push(...parts.map(p => ({ ...p, pkgs: [p.pkg] })))
  if (locked.length) calls.push({ pkgs: locked, desktop: true })
  if (only) calls.splice(0, calls.length, ...calls.filter(c => Boolean(c.desktop) === (only === 'desktop')))
  const names = new Map()
  let header = null
  try {
    if (cover) fs.writeFileSync(cover, '')
    // UNRAVIS_CI_PARTS_JOBS runs the parts of different packages side by side. Not with -coverprofile or -json, whose output
    // each part writes to the same place.
    const jobs = cover || flags.includes('-json') ? 1 : Number(process.env.UNRAVIS_CI_PARTS_JOBS || 1)
    for (let i = 0; i < calls.length; i++) {
      const call = calls[i]
      try {
        if (jobs > 1 && call.pkg && calls.filter(c => c.pkg).length > 1) {
          const together = calls.filter(c => c.pkg)
          calls.splice(0, calls.length, ...calls.filter(c => !c.pkg))
          i--
          const spec = together.flatMap(c => {
            if (!names.has(c.pkg)) names.set(c.pkg, listNames(c.pkg, flags))
            return partRegexes(names.get(c.pkg), c.part, c.of).map(regex => ({ group: c.pkg, argv: ['go', 'test', ...scaleLocalTestTimeout([...flags, '-run', regex], process.env), ...c.pkgs] }))
          })
          const file = path.join(dir, 'parallel.json')
          fs.writeFileSync(file, JSON.stringify({ jobs, calls: spec }))
          const result = spawnSync(process.execPath, [fileURLToPath(new URL('./go-test-parallel.mjs', import.meta.url)), file], { windowsHide: true, stdio: 'inherit' })
          if (result.error || result.signal || result.status === 2) throw result.error ?? new Error('a part could not run')
          if (!code && result.status) code = result.status
          continue
        }
        const args = [...flags]
        if (cover) {
          const profile = path.join(dir, `${i}.cover`)
          args.splice(coverIndex, flags[coverIndex].includes('=') ? 1 : 2, `-coverprofile=${profile}`)
        }
        if (call.pkg) {
          if (!names.has(call.pkg)) names.set(call.pkg, listNames(call.pkg, flags))
          const regexes = call.regex ? [call.regex] : partRegexes(names.get(call.pkg), call.part, call.of)
          // A part whose -run would not fit on a command line runs as several calls, each with its own slice of the names.
          if (regexes.length > 1) calls.splice(i + 1, 0, ...regexes.slice(1).map(regex => ({ ...call, regex })))
          args.push('-run', regexes[0])
        }
        const prefix = call.desktop && process.env.UNRAVIS_CI_EXCLUSIVE_CMD ? commandWords(process.env.UNRAVIS_CI_EXCLUSIVE_CMD) : []
        const argv = [...prefix, 'go', 'test', ...scaleLocalTestTimeout(args, process.env), ...call.pkgs]
        const result = spawnSync(argv[0], argv.slice(1), { windowsHide: true, stdio: 'inherit' })
        if (result.error || result.signal) throw result.error ?? new Error(`go terminated by ${result.signal}`)
        if (prefix.length && result.status === 75) {
          console.error('go-test-run: desktop-first-instance lock was not free in time (exit 75)')
          return 75
        }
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
    const args = process.argv.slice(2)
    let only = ''
    if (args[0] === '--only') { only = args[1] || 'nothing'; args.splice(0, 2) }
    const sep = args.indexOf('--')
    if (args[0] !== '--packages-file' || ![2, 4].includes(sep) || (sep === 4 && args[2] !== '--desktop-packages')) throw new Error('usage: [--only ordinary|desktop] --packages-file <file|-> [--desktop-packages <file>] -- <go test flags>')
    const packages = fs.readFileSync(args[1] === '-' ? 0 : args[1], 'utf8').trim().split(/\s+/).filter(Boolean)
    process.exitCode = run(packages, args.slice(sep + 1), readDesktopPackages(sep === 4 ? args[3] : undefined), only)
  } catch (error) { console.error(`go-test-run: ${error.message}`); process.exitCode = 2 }
}
