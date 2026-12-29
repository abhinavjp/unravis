#!/usr/bin/env node
// Runs one heavy command under a machine-wide slot, so several pre-push runs on one PC take turns instead of starving it (BL-1250).
//
//   node tools/ci/heavy-slot.mjs --hs <homestretch binary> [--what "text"] [--out file] [--caller pid] -- command args...
//
// The slots are the existing cross-process lock, `homestretch ci exclusive`, under the names prepush-heavy-1..N. Lock order is always
// slot first, desktop-first-instance second: nothing that holds the desktop lock may ask for a slot.
//
// --caller names the process this work is for: once it is gone, a waiting run gives up and starts nothing.
// --out sends the command's stdout and stderr to a file; the waiting lines still go to the terminal.
//
//   PREPUSH_HEAVY_SLOTS      how many heavy commands may run at once on this PC (default 2; 0 turns the limit off)
//   PREPUSH_HEAVY_WAIT_SECS  how long to wait for a slot (default 5400: longer than a holder's own wait for the desktop lock plus its tests; 0 = no limit)
//   PREPUSH_MIN_FREE_GB      free space needed to start, on the drives of the temp folder and the current folder (default 8 on a Windows PC,
//                            off elsewhere; 0 = off). A run that fills the drive breaks everything else on the PC too.
//   PREPUSH_LOCK_STATE_DIR   lock folder, for tests
//
// Exit code: the command's own. NO_SLOT (76) means the command was never started (the wait ran out, the lock failed, or the caller is gone).
// CUT_OFF (77) means it started and was stopped before it ended, so its output is incomplete. Neither is ever a pass.
import { spawn, spawnSync } from 'node:child_process'
import { closeSync, existsSync, mkdtempSync, openSync, readFileSync, rmSync, statfsSync, writeFileSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

export const NO_SLOT = 76
export const CUT_OFF = 77
const LOCK_BUSY = 75
const self = fileURLToPath(import.meta.url)

export function wholeNumber(name, fallback, env = process.env) {
  const text = env[name]
  if (text === undefined || text === '') return fallback
  if (!/^\d+$/.test(text)) throw new Error(`${name} must be a whole number, not "${text}"`)
  return Number(text)
}

// goFlags keeps the caller's own -p, else shares the cores between the slots.
export function goFlags(current = '', slots, cores = os.availableParallelism()) {
  if (/(^|\s)-p[= ]/.test(current)) return current
  return `${current} -p=${Math.max(2, Math.floor(cores / slots))}`.trim()
}

const wait = (ms) => new Promise((done) => setTimeout(done, ms))

function run(cmd, args, options) {
  return new Promise((done, fail) => {
    const child = spawn(cmd, args, { windowsHide: true, ...options })
    child.on('error', fail)
    if (options.onStderr) child.stderr.on('data', options.onStderr)
    const end = (code, signal) => done(code ?? (signal ? CUT_OFF : 0))
    child.on('close', end)
    // A program the command left behind may keep the error pipe open for ever: after the exit, wait only a moment for the last lines.
    child.on('exit', (code, signal) => setTimeout(() => { child.stderr?.destroy(); end(code, signal) }, 2000).unref())
  })
}

export function alive(pid) {
  try { process.kill(pid, 0); return true } catch (err) { return err.code === 'EPERM' }
}

// direct runs the command itself, with its output in the file `out` when one is named.
async function direct(out, [cmd, ...args]) {
  if (!out) return run(cmd, args, { stdio: 'inherit' })
  const fd = openSync(out, 'w')
  try { return await run(cmd, args, { stdio: ['inherit', fd, fd] }) } finally { closeSync(fd) }
}

// inner runs while the slot is held. The marker tells the outer process that the command started, so the command's own exit 75 is
// never mistaken for a busy slot. The result file tells it that the command ended by itself: a killed lock holder exits 1, which looks
// like an ordinary failed check.
async function inner(marker, caller, out, command) {
  if (caller && !alive(caller)) return NO_SLOT
  writeFileSync(marker, String(process.pid))
  try { os.setPriority(os.constants.priority.PRIORITY_BELOW_NORMAL) } catch { /* not allowed here: run at normal priority */ }
  const code = await direct(out, command)
  writeFileSync(`${marker}.result`, String(code))
  return code
}

// shortOfSpace names the first drive with less than the needed free space, or null. A drive that cannot be read stops nothing.
function shortOfSpace() {
  const need = wholeNumber('PREPUSH_MIN_FREE_GB', process.platform === 'win32' && !process.env.GITHUB_ACTIONS ? 8 : 0)
  if (!need) return null
  for (const at of new Set([os.tmpdir(), process.cwd()].map((d) => path.parse(path.resolve(d)).root))) {
    let free
    try { const s = statfsSync(at); free = (s.bavail * s.bsize) / 2 ** 30 } catch { continue }
    if (free < need) return `${at} has ${free.toFixed(1)} GB free and ${need} GB is needed`
  }
  return null
}

// shortOfMemory says why no new heavy check should start now, or null. Running checks are left alone. Windows only by
// default. The limits match internal/localci/memory.go; once held, it takes a margin to start again.
export function shortOfMemory(held, read = readMemory, env = process.env, totalGB = os.totalmem() / 2 ** 30) {
  const on = process.platform === 'win32' && !env.GITHUB_ACTIONS
  const minFree = wholeNumber('PREPUSH_MIN_FREE_RAM_GB', on ? Math.min(8, Math.max(1, Math.floor(totalGB / 8))) : 0, env)
  const maxCommit = wholeNumber('PREPUSH_MAX_COMMIT_PCT', on ? 88 : 0, env)
  if (!minFree && !maxCommit) return null
  const { freeGB, commitPct } = read(maxCommit > 0)
  if (minFree && freeGB < minFree + (held ? 2 : 0)) return `${freeGB.toFixed(1)} GB of memory is free and ${minFree + (held ? 2 : 0)} GB is needed`
  if (maxCommit && commitPct !== null && commitPct > maxCommit - (held ? 3 : 0)) return `${commitPct}% of memory is committed (limit ${maxCommit - (held ? 3 : 0)}%)`
  return null
}

// A reading that cannot be had (commitPct null) holds nothing by itself. The commit reading starts PowerShell, so it is
// kept for 30 s.
let commitRead = { at: -Infinity, pct: null }
function readMemory(commit) {
  let commitPct = commitRead.pct
  if (commit && process.platform === 'win32' && Date.now() - commitRead.at >= 30_000) {
    commitPct = null
    const r = spawnSync('powershell.exe', ['-NoProfile', '-NonInteractive', '-Command',
      '$o = Get-CimInstance Win32_OperatingSystem; [int][math]::Floor(100 * ($o.TotalVirtualMemorySize - $o.FreeVirtualMemory) / $o.TotalVirtualMemorySize)'],
    { encoding: 'utf8', timeout: 20_000, windowsHide: true })
    if (/^\d+\s*$/.test(r.stdout ?? '')) commitPct = Number(r.stdout)
    commitRead = { at: Date.now(), pct: commitPct }
  }
  return { freeGB: os.freemem() / 2 ** 30, commitPct }
}

async function outer(hs, what, caller, out, command) {
  const full = process.env.PREPUSH_HEAVY_SLOT_HELD ? null : shortOfSpace()
  if (full) {
    console.error(`heavy-slot: ${what} was NOT run: ${full}. Free some space and run it again.`)
    return NO_SLOT
  }
  const slots = wholeNumber('PREPUSH_HEAVY_SLOTS', 2)
  const limit = wholeNumber('PREPUSH_HEAVY_WAIT_SECS', 5400)
  if (slots === 0 || process.env.PREPUSH_HEAVY_SLOT_HELD) return direct(out, command)
  const state = process.env.PREPUSH_LOCK_STATE_DIR ? ['--state', process.env.PREPUSH_LOCK_STATE_DIR] : []
  const env = { ...process.env, PREPUSH_HEAVY_SLOT_HELD: '1', GOFLAGS: goFlags(process.env.GOFLAGS, slots) }
  const dir = mkdtempSync(path.join(os.tmpdir(), 'heavy-slot-'))
  const marker = path.join(dir, 'started')
  const start = Date.now()
  let told = -Infinity
  const last = new Map() // slot -> what the lock said at the last try
  const staleTold = new Set()
  let short = null
  try {
    for (;;) {
      if (caller && !alive(caller)) {
        console.error(`heavy-slot: ${what} was NOT run: the run that asked for it (pid ${caller}) is gone.`)
        return NO_SLOT
      }
      short = shortOfMemory(short !== null)
      for (let n = 1; !short && n <= slots; n++) {
        // Lock messages are kept back until the command starts: a busy slot is normal here and gets one line below, not one per try.
        let held = []
        const code = await run(hs, ['ci', 'exclusive', `prepush-heavy-${n}`, '--max-wait', '1s', '--no-steal', ...state, '--',
          process.execPath, self, '--inner', marker, ...(caller ? ['--caller', String(caller)] : []), ...(out ? ['--out', out] : []), '--', ...command], {
          env, stdio: ['inherit', 'inherit', 'pipe'],
          onStderr(chunk) {
            if (!existsSync(marker)) { held.push(chunk); return }
            for (const c of held) process.stderr.write(c)
            held = []
            process.stderr.write(chunk)
          },
        }).catch((err) => {
          console.error(`heavy-slot: ${what} was NOT run: the slot command could not be started (${err.message}).`)
          return null
        })
        if (code === null) return NO_SLOT
        const started = existsSync(marker)
        if (started || code !== LOCK_BUSY) {
          for (const c of held) process.stderr.write(c)
          if (!started && code === 0) throw new Error('the slot command ended without starting the work')
          if (!started) {
            console.error(`heavy-slot: ${what} was NOT run: the slot lock failed before it could start (exit ${code}).`)
            return NO_SLOT
          }
          const result = existsSync(`${marker}.result`) ? readFileSync(`${marker}.result`, 'utf8') : ''
          if (/^\d+$/.test(result)) return Number(result)
          console.error(`heavy-slot: ${what} was CUT OFF: it started and was stopped before it ended (the slot command exited ${code}).`)
          return CUT_OFF
        }
        // A lock that looks left behind never frees itself, so say so at once: it needs a person.
        const said = Buffer.concat(held).toString().trim()
        last.set(n, said)
        if (/looks stale/.test(said) && !staleTold.has(n)) { staleTold.add(n); console.error(said) }
      }
      const waited = Math.round((Date.now() - start) / 1000)
      if (limit > 0 && waited >= limit) {
        console.error(short ? `heavy-slot: ${what} was NOT run: memory stayed short for ${waited}s: ${short}.`
          : `heavy-slot: ${what} was NOT run: all ${slots} heavy slots on this PC stayed busy for ${waited}s (PREPUSH_HEAVY_WAIT_SECS).`)
        for (const said of last.values()) if (said) console.error(said)
        return NO_SLOT
      }
      if (Date.now() - told >= 60_000) {
        told = Date.now()
        console.error(short ? `heavy-slot: ${what} waits for memory on this PC: ${short}, ${waited}s so far.`
          : `heavy-slot: ${what} waits for one of ${slots} heavy slots on this PC, ${waited}s so far (gives up at ${limit || 'no limit'}${limit ? 's' : ''}).`)
      }
      await wait(2000)
    }
  } finally {
    rmSync(dir, { recursive: true, force: true })
  }
}

async function main(argv) {
  const cut = argv.indexOf('--')
  const command = argv.slice(cut + 1)
  if (cut < 0 || command.length === 0) throw new Error('usage: heavy-slot.mjs --hs <homestretch binary> [--what text] [--out file] -- command args...')
  const flags = argv.slice(0, cut)
  const value = (name) => (flags.includes(name) ? flags[flags.indexOf(name) + 1] : undefined)
  const caller = value('--caller') === undefined ? 0 : Number(value('--caller'))
  if (!Number.isInteger(caller) || caller < 0) throw new Error(`--caller must be a process id, not "${value('--caller')}"`)
  if (flags[0] === '--inner') return inner(flags[1], caller, value('--out'), command)
  if (!value('--hs')) throw new Error('--hs <homestretch binary> is required')
  return outer(value('--hs'), value('--what') ?? command[0], caller, value('--out'), command)
}

if (process.argv[1] && path.resolve(process.argv[1]) === self) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code }, (err) => {
    console.error(`heavy-slot: ${err.message}`)
    process.exitCode = 2
  })
}
