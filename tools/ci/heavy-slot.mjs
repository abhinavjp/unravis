#!/usr/bin/env node
// Runs one heavy command under a machine-wide slot, so several pre-push runs on one PC take turns instead of starving it (BL-1240).
//
//   node tools/ci/heavy-slot.mjs --hs <homestretch binary> [--what "text"] [--out file] -- command args...
//
// The slots are the existing cross-process lock, `homestretch ci exclusive`, under the names prepush-heavy-1..N. Lock order is always
// slot first, desktop-first-instance second: nothing that holds the desktop lock may ask for a slot.
//
// --out sends the command's stdout and stderr to a file; the waiting lines still go to the terminal.
//
//   PREPUSH_HEAVY_SLOTS      how many heavy commands may run at once on this PC (default 2; 0 turns the limit off)
//   PREPUSH_HEAVY_WAIT_SECS  how long to wait for a slot (default 2700; 0 = no limit)
//   PREPUSH_LOCK_STATE_DIR   lock folder, for tests
//
// Exit code: the command's own. NO_SLOT (76) means the wait ran out and the command was never started: not run, never a pass.
import { spawn } from 'node:child_process'
import { closeSync, existsSync, mkdtempSync, openSync, rmSync, writeFileSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

export const NO_SLOT = 76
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
    child.on('close', (code, signal) => done(code ?? (signal ? 1 : 0)))
  })
}

// direct runs the command itself, with its output in the file `out` when one is named.
async function direct(out, [cmd, ...args]) {
  if (!out) return run(cmd, args, { stdio: 'inherit' })
  const fd = openSync(out, 'w')
  try { return await run(cmd, args, { stdio: ['inherit', fd, fd] }) } finally { closeSync(fd) }
}

// inner runs while the slot is held. The marker tells the outer process that the command started, so the command's own exit 75 is
// never mistaken for a busy slot.
async function inner(marker, out, command) {
  writeFileSync(marker, String(process.pid))
  try { os.setPriority(os.constants.priority.PRIORITY_BELOW_NORMAL) } catch { /* not allowed here: run at normal priority */ }
  return direct(out, command)
}

async function outer(hs, what, out, command) {
  const slots = wholeNumber('PREPUSH_HEAVY_SLOTS', 2)
  const limit = wholeNumber('PREPUSH_HEAVY_WAIT_SECS', 2700)
  if (slots === 0 || process.env.PREPUSH_HEAVY_SLOT_HELD) return direct(out, command)
  const state = process.env.PREPUSH_LOCK_STATE_DIR ? ['--state', process.env.PREPUSH_LOCK_STATE_DIR] : []
  const env = { ...process.env, PREPUSH_HEAVY_SLOT_HELD: '1', GOFLAGS: goFlags(process.env.GOFLAGS, slots) }
  const dir = mkdtempSync(path.join(os.tmpdir(), 'heavy-slot-'))
  const marker = path.join(dir, 'started')
  const start = Date.now()
  let told = -Infinity
  try {
    for (;;) {
      for (let n = 1; n <= slots; n++) {
        // Lock messages are kept back until the command starts: a busy slot is normal here and gets one line below, not one per try.
        let held = []
        const code = await run(hs, ['ci', 'exclusive', `prepush-heavy-${n}`, '--max-wait', '1s', '--no-steal', ...state, '--',
          process.execPath, self, '--inner', marker, ...(out ? ['--out', out] : []), '--', ...command], {
          env, stdio: ['inherit', 'inherit', 'pipe'],
          onStderr(chunk) {
            if (!existsSync(marker)) { held.push(chunk); return }
            for (const c of held) process.stderr.write(c)
            held = []
            process.stderr.write(chunk)
          },
        })
        const started = existsSync(marker)
        if (started || code !== LOCK_BUSY) {
          for (const c of held) process.stderr.write(c)
          if (!started && code === 0) throw new Error('the slot command ended without starting the work')
          return code
        }
      }
      const waited = Math.round((Date.now() - start) / 1000)
      if (limit > 0 && waited >= limit) {
        console.error(`heavy-slot: ${what} was NOT run: all ${slots} heavy slots on this PC stayed busy for ${waited}s (PREPUSH_HEAVY_WAIT_SECS).`)
        return NO_SLOT
      }
      if (Date.now() - told >= 60_000) {
        told = Date.now()
        console.error(`heavy-slot: ${what} waits for one of ${slots} heavy slots on this PC, ${waited}s so far (gives up at ${limit || 'no limit'}${limit ? 's' : ''}).`)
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
  if (flags[0] === '--inner') return inner(flags[1], value('--out'), command)
  if (!value('--hs')) throw new Error('--hs <homestretch binary> is required')
  return outer(value('--hs'), value('--what') ?? command[0], value('--out'), command)
}

if (process.argv[1] && path.resolve(process.argv[1]) === self) {
  main(process.argv.slice(2)).then((code) => { process.exitCode = code }, (err) => {
    console.error(`heavy-slot: ${err.message}`)
    process.exitCode = 2
  })
}
