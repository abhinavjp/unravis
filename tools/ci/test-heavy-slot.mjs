#!/usr/bin/env node
// Tests of tools/ci/heavy-slot.mjs against the real `homestretch ci exclusive` lock, in a lock folder of its own.
import assert from 'node:assert/strict'
import { execFileSync, spawn, spawnSync } from 'node:child_process'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { after, test as nodeTest } from 'node:test'
import { fileURLToPath } from 'node:url'
import { CUT_OFF, goFlags, NO_SLOT, shortOfMemory, wholeNumber } from './heavy-slot.mjs'

const here = path.dirname(fileURLToPath(import.meta.url))
const helper = path.join(here, 'heavy-slot.mjs')
const dir = mkdtempSync(path.join(os.tmpdir(), 'heavy-slot-test-'))
// A test that waits for ever must fail by name, not use up the whole job: it gets a time limit, and what it left running is stopped.
const test = (name, a, b) => nodeTest(name, { timeout: 120_000, ...(b ? a : {}) }, b ?? a)
const started = []
// A helper that has ended can leave its command running with its output open, which would keep this file waiting: every holder also ends on stopAll.
const stopAll = path.join(dir, 'stop-all')
after(() => {
  writeFileSync(stopAll, '')
  for (const c of started) {
    if (c.exitCode === null && c.signalCode === null) try { killTree(c.pid) } catch { /* it ended */ }
    c.stdout.destroy()
    c.stderr.destroy()
  }
})
after(() => sleep(500)) // the holders look for stopAll every 50 ms, and the next line deletes it
after(() => rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 }))
const hs = process.env.HEAVY_SLOT_TEST_BINARY || path.join(dir, process.platform === 'win32' ? 'homestretch.exe' : 'homestretch')
if (!existsSync(hs)) execFileSync('go', ['build', '-o', hs, './cmd/homestretch'], { cwd: path.join(here, '..', '..'), env: { ...process.env, CGO_ENABLED: '0' } })

// killTree ends a process and everything under it, parents first. Without the children, their open output keeps the caller waiting.
function killTree(pid) {
  if (process.platform === 'win32') { execFileSync('taskkill', ['/PID', String(pid), '/T', '/F'], { stdio: 'ignore' }); return }
  const rows = execFileSync('ps', ['-eo', 'pid=,ppid='], { encoding: 'utf8' }).trim().split('\n').map((l) => l.trim().split(/\s+/).map(Number))
  const tree = [pid]
  for (const p of tree) for (const [id, parent] of rows) if (parent === p) tree.push(id)
  for (const p of tree) try { process.kill(p, 'SIGKILL') } catch { /* it ended */ }
}

let stateNo = 0
const newState = () => path.join(dir, `state-${++stateNo}`)
const sleep = (ms) => new Promise((done) => setTimeout(done, ms))
async function until(check, what, ms = 30_000) {
  for (const end = Date.now() + ms; Date.now() < end; await sleep(50)) if (check()) return
  assert.fail(`timed out waiting for ${what}`)
}
// The gate runs this test inside a slot of its own: its settings must not reach the runs tested here.
// The lock tests must not depend on how busy the PC is, so the memory limits are off unless a test sets them.
const base = { ...Object.fromEntries(Object.entries(process.env).filter(([k]) => !k.startsWith('PREPUSH_') && k !== 'GOFLAGS' && k !== 'GITHUB_ACTIONS')), PREPUSH_MIN_FREE_RAM_GB: '0', PREPUSH_MAX_COMMIT_PCT: '0' }
function start(state, script, env = {}, flags = []) {
  const child = spawn(process.execPath, [helper, '--hs', hs, '--what', 'the test', ...flags, '--', process.execPath, '-e', script],
    { env: { ...base, PREPUSH_LOCK_STATE_DIR: state, ...env }, stdio: ['ignore', 'pipe', 'pipe'] })
  started.push(child)
  const out = { child, stdout: '', stderr: '' }
  child.stdout.on('data', (d) => { out.stdout += d })
  child.stderr.on('data', (d) => { out.stderr += d })
  out.done = new Promise((done) => child.on('close', (code) => done(code)))
  return out
}
// holds writes `name` when it starts and ends when `stop` exists.
const holds = (name, stop) => `const fs=require('fs');fs.writeFileSync(${JSON.stringify(name)},String(process.pid));setInterval(()=>{if(fs.existsSync(${JSON.stringify(stop)})||fs.existsSync(${JSON.stringify(stopAll)}))process.exit(0)},50)`

test('two run at once, the third waits and runs when a slot comes free', async () => {
  const state = newState()
  const f = (n) => path.join(dir, `third-${n}`)
  const a = start(state, holds(f('a'), f('stop-a')))
  const b = start(state, holds(f('b'), f('stop-b')))
  await until(() => existsSync(f('a')) && existsSync(f('b')), 'both slots to be taken')
  const c = start(state, holds(f('c'), f('stop-c')))
  await until(() => c.stderr.includes('waits for one of 2 heavy slots'), 'the third to say it waits')
  assert.equal(existsSync(f('c')), false, 'the third must not start while both slots are held')
  writeFileSync(f('stop-a'), '')
  await until(() => existsSync(f('c')), 'the third to start')
  writeFileSync(f('stop-b'), ''); writeFileSync(f('stop-c'), '')
  assert.deepEqual(await Promise.all([a.done, b.done, c.done]), [0, 0, 0])
})

test('no slot in time: the command is not run and the exit code is not a pass', async () => {
  const state = newState()
  const f = (n) => path.join(dir, `limit-${n}`)
  const env = { PREPUSH_HEAVY_SLOTS: '1', PREPUSH_HEAVY_WAIT_SECS: '2' }
  const a = start(state, holds(f('a'), f('stop')), env)
  await until(() => existsSync(f('a')), 'the slot to be taken')
  const b = start(state, holds(f('b'), f('stop')), env)
  assert.equal(await b.done, NO_SLOT)
  assert.match(b.stderr, /was NOT run/)
  assert.equal(existsSync(f('b')), false)
  writeFileSync(f('stop'), '')
  assert.equal(await a.done, 0)
})

test('the command own exit codes, 75 included, come back after one run', async () => {
  const state = newState()
  for (const code of [0, 3, 75, 76]) {
    const log = path.join(dir, `code-${code}`)
    const r = start(state, `require('fs').appendFileSync(${JSON.stringify(log)},'x');console.log('out');console.error('err');process.exit(${code})`)
    assert.equal(await r.done, code)
    assert.equal(readFileSync(log, 'utf8'), 'x', `exit ${code} must run once`)
    assert.equal(r.stdout, 'out\n', 'stdout must be the command output only')
    assert.match(r.stderr, /err/)
  }
})

test('--out puts the command output in the file, with and without a slot', async () => {
  for (const env of [{}, { PREPUSH_HEAVY_SLOTS: '0' }]) {
    const file = path.join(dir, `out-${env.PREPUSH_HEAVY_SLOTS ?? 'slot'}`)
    const r = start(newState(), "console.log('out');console.error('err');process.exit(3)", env, ['--out', file])
    assert.equal(await r.done, 3)
    assert.equal(readFileSync(file, 'utf8'), 'out\nerr\n')
    assert.equal(r.stdout, '')
  }
})

test('a killed holder frees its slot', async () => {
  const state = newState()
  const env = { PREPUSH_HEAVY_SLOTS: '1', PREPUSH_HEAVY_WAIT_SECS: '40' }
  const f = (n) => path.join(dir, `kill-${n}`)
  const a = start(state, holds(f('a'), f('stop')), env)
  await until(() => existsSync(f('a')), 'the slot to be taken')
  killTree(a.child.pid)
  const b = start(state, `require('fs').writeFileSync(${JSON.stringify(f('b'))},'')`, env)
  assert.equal(await b.done, 0, b.stderr)
  assert.equal(existsSync(f('b')), true)
})

test('a run stopped halfway is reported as cut off, not as a failed check', async () => {
  const state = newState()
  const f = (n) => path.join(dir, `cut-${n}`)
  const a = start(state, holds(f('a'), f('stop')))
  await until(() => existsSync(f('a')), 'the work to start')
  killTree(Number(readFileSync(path.join(state, 'locks', 'prepush-heavy-1.lock'), 'utf8').split(' ')[0]))
  assert.equal(await a.done, CUT_OFF, a.stderr)
  assert.match(a.stderr, /was CUT OFF/)
})

test('a waiting run gives up when its caller is gone', async () => {
  const state = newState()
  const env = { PREPUSH_HEAVY_SLOTS: '1', PREPUSH_HEAVY_WAIT_SECS: '60' }
  const f = (n) => path.join(dir, `caller-${n}`)
  const a = start(state, holds(f('a'), f('stop')), env)
  await until(() => existsSync(f('a')), 'the slot to be taken')
  const caller = spawn(process.execPath, ['-e', 'setInterval(()=>{},1000)'], { stdio: 'ignore' })
  const b = start(state, holds(f('b'), f('stop')), env, ['--caller', String(caller.pid)])
  await until(() => b.stderr.includes('waits for one of'), 'the second to wait')
  caller.kill('SIGKILL')
  assert.equal(await b.done, NO_SLOT, b.stderr)
  assert.match(b.stderr, /the run that asked for it .* is gone/)
  writeFileSync(f('stop'), '')
  assert.equal(await a.done, 0)
  assert.equal(existsSync(f('b')), false)
})

test('a lock that names a live process it cannot belong to does not block the slot', { skip: process.platform !== 'win32' }, async () => {
  const state = newState()
  const folder = path.join(state, 'locks')
  mkdirSync(folder, { recursive: true })
  // This test process began long after the lock was taken, so its id is a reused one.
  writeFileSync(path.join(folder, 'prepush-heavy-1.lock'), `${process.pid} ${Math.floor(Date.now() / 1000) - 7 * 3600}`)
  const r = start(state, '', { PREPUSH_HEAVY_SLOTS: '1', PREPUSH_HEAVY_WAIT_SECS: '15' })
  assert.equal(await r.done, 0, r.stderr)
})

test('several runs that find the same dead lock still take turns', async () => {
  const state = newState()
  mkdirSync(path.join(state, 'locks'), { recursive: true })
  writeFileSync(path.join(state, 'locks', 'prepush-heavy-1.lock'), `${0x7ffffff0} ${Math.floor(Date.now() / 1000)}`)
  const log = path.join(dir, 'turns')
  const script = `const fs=require('fs'),f=${JSON.stringify(log)};fs.appendFileSync(f,'<');setTimeout(()=>fs.appendFileSync(f,'>'),500)`
  const runs = Array.from({ length: 5 }, () => start(state, script, { PREPUSH_HEAVY_SLOTS: '1', PREPUSH_HEAVY_WAIT_SECS: '90' }))
  for (const r of runs) assert.equal(await r.done, 0, r.stderr)
  assert.equal(readFileSync(log, 'utf8'), '<>'.repeat(5), 'two runs had the only slot at once')
})

test('a lock that cannot be used is reported as not run, not as a failed check', async () => {
  const state = newState()
  mkdirSync(state, { recursive: true })
  writeFileSync(path.join(state, 'locks'), 'a file where the folder must be')
  const r = start(state, 'process.exit(0)')
  assert.equal(await r.done, NO_SLOT, r.stderr)
  assert.match(r.stderr, /was NOT run: the slot lock failed/)
})

test('a program left behind by the command does not hang the step', async () => {
  const pidFile = path.join(dir, 'left-behind')
  const script = `const c=require('child_process').spawn(process.execPath,['-e','setTimeout(()=>{},60000)'],{detached:true,stdio:['ignore','ignore','inherit']});require('fs').writeFileSync(${JSON.stringify(pidFile)},String(c.pid));c.unref()`
  const r = start(newState(), script)
  const code = await Promise.race([new Promise((done) => r.child.on('exit', done)), sleep(20_000).then(() => 'hung')])
  try { process.kill(Number(readFileSync(pidFile, 'utf8'))) } catch { /* it ended */ }
  assert.equal(code, 0)
})

test('a nested run and a switched-off limit take no slot', async () => {
  const state = newState()
  for (const env of [{ PREPUSH_HEAVY_SLOT_HELD: '1' }, { PREPUSH_HEAVY_SLOTS: '0' }]) {
    const r = start(state, 'process.exit(4)', env)
    assert.equal(await r.done, 4)
    assert.equal(existsSync(state), false, 'no lock folder may be made')
  }
})

test('settings: whole numbers only, and the caller own -p wins', () => {
  assert.equal(wholeNumber('X', 2, {}), 2)
  assert.throws(() => wholeNumber('X', 2, { X: 'two' }), /whole number/)
  assert.equal(goFlags('', 2, 32), '-p=16')
  assert.equal(goFlags('-mod=mod', 2, 32), '-mod=mod -p=16')
  assert.equal(goFlags('-p=3', 2, 32), '-p=3')
  assert.equal(goFlags('', 4, 4), '-p=2')
})

test('a slot command that cannot be started means NOT run, not a failed check', () => {
  const env = { ...base, PREPUSH_LOCK_STATE_DIR: newState(), PREPUSH_HEAVY_SLOTS: '1' }
  const r = spawnSync(process.execPath, [helper, '--hs', path.join(dir, 'no-such-program.exe'), '--what', 'the test', '--', process.execPath, '-e', ''], { env, encoding: 'utf8' })
  assert.equal(r.status, NO_SLOT)
  assert.match(r.stderr, /the test was NOT run: the slot command could not be started/)
})

test('a nearly full drive: the command is not run, and the message says which drive', () => {
  const marker = path.join(dir, 'ran-on-a-full-drive')
  const run = (free) => spawnSync(process.execPath, [helper, '--hs', path.join(dir, 'no-such-program.exe'), '--what', 'the test', '--', process.execPath, '-e', `require('fs').writeFileSync(${JSON.stringify(marker)}, '')`],
    { env: { ...base, PREPUSH_LOCK_STATE_DIR: newState(), PREPUSH_HEAVY_SLOTS: '0', PREPUSH_MIN_FREE_GB: free }, encoding: 'utf8' })
  const full = run('100000000')
  assert.equal(full.status, NO_SLOT)
  assert.match(full.stderr, /the test was NOT run: .+ GB free and 100000000 GB is needed/)
  assert.equal(existsSync(marker), false)
  assert.equal(run('0').status, 0)
  assert.equal(existsSync(marker), true)
})

// The memory reading exists on Windows only; on a GitHub runner it is off by design.
const onlyWindows = { skip: process.platform !== 'win32' && 'Windows only' }

test('short memory: no new work starts, and the limit has a margin before it starts again', onlyWindows, () => {
  const env = { PREPUSH_MIN_FREE_RAM_GB: '8', PREPUSH_MAX_COMMIT_PCT: '88' }
  const at = (freeGB, commitPct, held = false) => shortOfMemory(held, () => ({ freeGB, commitPct }), env, 63.7)
  assert.equal(at(20, 60), null)
  assert.match(at(7, 60), /7\.0 GB of memory is free and 8 GB is needed/)
  assert.match(at(20, 89), /89% of memory is committed \(limit 88%\)/)
  assert.equal(at(9, 60), null)
  assert.match(at(9, 60, true), /10 GB is needed/)
  assert.match(at(20, 87, true), /limit 85%/)
  assert.equal(at(20, null, true), null)
})

test('a run waits for memory, is not run when there is none in time, and runs when there is', onlyWindows, async () => {
  const marker = path.join(dir, 'ran-short-of-memory')
  const script = `require('fs').writeFileSync(${JSON.stringify(marker)}, '')`
  const short = start(newState(), script, { PREPUSH_MIN_FREE_RAM_GB: '100000', PREPUSH_HEAVY_WAIT_SECS: '5' })
  assert.equal(await short.done, NO_SLOT)
  assert.match(short.stderr, /waits for memory on this PC/)
  assert.match(short.stderr, /the test was NOT run: memory stayed short/)
  assert.equal(existsSync(marker), false)
  const room = start(newState(), script, { PREPUSH_MIN_FREE_RAM_GB: '1' })
  assert.equal(await room.done, 0)
  assert.equal(existsSync(marker), true)
})
