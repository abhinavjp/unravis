// Run the fast gate's command manifest. Each child retains the caller's environment.
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawn, spawnSync } from 'node:child_process'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { copyTree, needsCopy } from './linux-copy.mjs'

export const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..')
export function parseList(text) {
  return text.split(/\r?\n/).flatMap((line, index) => {
    let command = line.trim()
    if (!command || command.startsWith('#')) return []
    const hint = /^@(\d+(?:\.\d+)?)\s+/.exec(command)
    if (hint) command = command.slice(hint[0].length)
    const serial = command.startsWith('serial ')
    if (serial) command = command.slice(7)
    if (!command || command.startsWith('@')) throw new Error(`Invalid command on line ${index + 1}`)
    return [{ command, weight: Number(hint?.[1] ?? 0), serial, index }]
  })
}

// failureLines is the short evidence for a failed command: what each failing test says, without the passing ones. A command that prints no
// test results gives its last lines. The gate shows this and keeps it as the reason of the run, so it must not be the first output that
// happens to be there (four runs on 23 Dec 2026 named a test that had passed on its retry).
export function failureLines(output, max = 40) {
  const lines = output.replace(/\r/g, '').trimEnd().split('\n')
  const found = []
  for (let i = 0; i < lines.length; i++) {
    if (!/^\s*not ok \d+/.test(lines[i])) continue
    const indent = /^\s*/.exec(lines[i])[0]
    let end = i + 1
    while (end < lines.length && lines[end] !== `${indent}  ...` && !/^\s*(?:not )?ok \d+/.test(lines[end])) end++
    const block = lines.slice(i, end)
    if (!block.some(line => /error: '\d+ subtests? failed'/.test(line))) found.push(...block)
    i = end - 1
  }
  if (!found.length) return lines.slice(-max)
  return found.length > max ? [...found.slice(0, max), `(${found.length - max} more lines)`] : found
}

// stopTree ends a command and all it started: a child left behind would keep the output open, and the runner would still wait.
function stopTree(child) {
  if (process.platform === 'win32') spawnSync('taskkill', ['/PID', String(child.pid), '/T', '/F'], { windowsHide: true, stdio: 'ignore' })
  else try { process.kill(-child.pid, 'SIGKILL') } catch { /* it ended */ }
}

// What still runs under a command that is about to be stopped: a test that blocks synchronously prints nothing, so this is
// the only thing that says what it was waiting for. Best effort, never a reason not to stop it.
function describeTree(rootPid) {
  const win = process.platform === 'win32'
  const listed = win
    ? spawnSync('powershell', ['-NoProfile', '-NonInteractive', '-Command', 'Get-CimInstance Win32_Process | ForEach-Object { "$($_.ProcessId) $($_.ParentProcessId) $($_.CommandLine)" }'], { encoding: 'utf8', windowsHide: true, timeout: 30_000, maxBuffer: 16 << 20 })
    : spawnSync('ps', ['-eo', 'pid=,ppid=,args='], { encoding: 'utf8', windowsHide: true, timeout: 30_000, maxBuffer: 16 << 20 })
  const rows = String(listed.stdout ?? '').split('\n').map(line => /^\s*(\d+)\s+(\d+)\s*(.*?)\s*$/.exec(line)).filter(Boolean)
  const tree = new Set([rootPid])
  for (let before = 0; before !== tree.size;) { before = tree.size; for (const [, pid, parent] of rows) if (tree.has(Number(parent))) tree.add(Number(pid)) }
  return rows.filter(([, pid]) => tree.has(Number(pid))).map(([, pid, , args]) => `  ${pid} ${args.slice(0, 200)}`).join('\n')
}

// limitSecs (0 = none): a command that runs longer is stopped and fails by name. Without it one hanging test uses up the whole CI job,
// and the job's log does not say which test it was (PR 1345, BL-1250).
export async function runTests(entries, jobs, print = block => process.stdout.write(block), quiet = false, retry = process.env.LOCAL_CI_RUNNER === 'true', nice = false, memo = null, limitSecs = 0) {
  if (!Number.isSafeInteger(jobs) || jobs < 1) throw new Error('--jobs must be a positive integer')
  const started = performance.now()
  const queue = [...entries].sort((a, b) => b.weight - a.weight || a.index - b.index)
  const results = []
  const bash = process.platform === 'win32' ? path.join(process.env.ProgramFiles ?? 'C:/Program Files', 'Git/bin/bash.exe') : 'bash'
  async function run(entry) {
    // memo (local only, tools/instant/nodetests/memo.mjs): a command that passed with byte-identical inputs is not run again
    if (memo && !entry.forceRun) {
      const why = memo.decide(entry.command)
      if (!why) {
        results.push({ ...entry, code: 0, signal: null, seconds: 0, skipped: true })
        if (!quiet) print(`[skipped] ${entry.command} (passed before with identical inputs)\n`)
        return
      }
    }
    const start = performance.now()
    const startedMs = Date.now()
    const traced = memo ? memo.traceEnv(entry.command, `${entry.index}-${results.length}`) : null
    const chunks = []
    const result = await new Promise(resolve => {
      const child = spawn(bash, ['-c', entry.command], { windowsHide: true, cwd: root, env: traced ? { ...process.env, ...traced.env } : process.env, stdio: ['ignore', 'pipe', 'pipe'], detached: limitSecs > 0 && process.platform !== 'win32' })
      let timedOut = false
      const timer = limitSecs > 0 ? setTimeout(() => { timedOut = true; chunks.push(Buffer.from(`\nrun-tool-tests: still running at the limit:\n${describeTree(child.pid)}\n`)); stopTree(child); setTimeout(() => { child.stdout.destroy(); child.stderr.destroy() }, 2000).unref() }, limitSecs * 1000) : null
      // nice: below-normal priority, so a pool on a shared PC yields to the person and to other threads (best effort)
      if (nice && child.pid) { try { os.setPriority(child.pid, os.constants.priority.PRIORITY_BELOW_NORMAL) } catch { /* not allowed: run at normal priority */ } }
      child.stdout.on('data', chunk => chunks.push(chunk))
      child.stderr.on('data', chunk => chunks.push(chunk))
      child.on('error', error => chunks.push(Buffer.from(`${error.message}\n`)))
      child.on('close', (code, signal) => {
        clearTimeout(timer)
        if (timedOut) chunks.push(Buffer.from(`\nrun-tool-tests: stopped after ${limitSecs} s, the limit for one command: it hung, or it is too slow for this job.\n`))
        resolve({ ...entry, timedOut, code: timedOut ? 1 : code, signal, seconds: (performance.now() - start) / 1000 })
      })
    })
    results.push(result)
    if (memo) { if (result.code === 0) memo.recordPass(entry.command, traced.out, startedMs); else memo.forget(entry.command) }
    const output = Buffer.concat(chunks).toString()
    if (result.code !== 0) result.output = output
    // quiet: a passing command prints nothing, a failing one prints in full (its output is the evidence)
    if (!quiet || result.code !== 0) print(`[${result.code === 0 ? 'ok' : 'FAILED'}] ${entry.command} (${result.seconds.toFixed(2)} s)\n${output}${output && !output.endsWith('\n') ? '\n' : ''}`)
  }
  // A serial entry is exclusive: drain the pool before it, then resume parallel work.
  while (queue.length) {
    if (queue[0].serial) { await run(queue.shift()); continue }
    const batch = []
    while (queue.length && !queue[0].serial) batch.push(queue.shift())
    let next = 0
    await Promise.all(Array.from({ length: Math.min(jobs, batch.length) }, async () => {
      while (next < batch.length) await run(batch[next++])
    }))
  }
  // On the local runner several jobs share one PC, so a timing test can fail only because the PC was busy (the watchdog tests that wait
  // 60 s on supervisors failed in four develop runs while go-tests ran beside them, and each passes alone in 95 s). Each failed command gets
  // up to two more goes, alone and after the pool is idle; a real failure fails every time. GitHub's runner is not shared: no second chance.
  const flaky = []
  if (retry) {
    // A command stopped at the limit is not a busy-PC flake: two more waits of that length would use up the job.
    for (const first of results.filter(result => result.code !== 0 && !result.timedOut)) {
      results.splice(results.indexOf(first), 1)
      for (let attempt = 1; attempt <= 2; attempt++) {
        print(`[retry] ${first.command} failed (exit ${results.at(-1)?.command === first.command ? results.at(-1).code : first.code}); running it once more, alone (retry ${attempt} of 2)\n`)
        await run({ index: first.index, command: first.command, weight: first.weight, serial: true, forceRun: true })
        if (results.at(-1)?.code === 0) { flaky.push(first.command); if (memo) memo.forget(first.command); break } // a flake is not a proof: it runs again next time
        if (attempt < 2) results.pop()
      }
    }
  }
  const failed = results.filter(result => result.code !== 0)
  const skipped = results.filter(result => result.skipped).length
  if (memo) memo.save()
  // a pass on the retry is still a flake: say so where it cannot be missed (the first failure's output is printed above)
  for (const command of flaky) print(`[flaky] ${command} failed, then passed on retry\n`)
  if (failed.length) print('Failed commands:\n' + failed.map(result => `  ${result.command} (exit ${result.code}, signal ${result.signal ?? 'none'})`).join('\n') + '\n')
  if (quiet) for (const result of failed) print(`Why ${result.command} failed (its last run):\n${failureLines(result.output).map(line => `  ${line}`).join('\n')}\n`)
  if (quiet) print('slowest: ' + [...results].sort((a, b) => b.seconds - a.seconds).slice(0, 4).map(result => `${result.command.replace(/^node (--test )?/, '')} ${result.seconds.toFixed(0)} s`).join(', ') + '\n')
  print(`tool tests: ${results.length - failed.length} ok${skipped ? ` (${skipped} skipped: identical inputs to a recorded pass)` : ''}, ${failed.length} failed, wall ${((performance.now() - started) / 1000).toFixed(2)} s (sequential would be ${results.reduce((sum, result) => sum + result.seconds, 0).toFixed(2)} s)\n`)
  return failed.length ? 1 : 0
}

// Home Stretch runs a pull request with tools/ci taken from its base, so a test the pull request adds to the list is not in the
// list that is read. Such a line is added from HEAD's list, and only in this shape: one test file outside tools/ci (inside it,
// the new test would run against the base's scripts). It only ever adds: no line of the base list can be removed or changed.
const ADDABLE = /^(?:@\d+ )?node (?:--test )?(tools\/(?!ci\/)[\w./-]*\/test-[\w.-]+\.mjs)$/
export function addedByHead(entries, headText) {
  const known = new Set(entries.map(entry => entry.command))
  const lines = headText.split(/\r?\n/).map(line => line.trim()).filter(line => { const m = ADDABLE.exec(line); return m && !m[1].includes('..') })
  return parseList(lines.join('\n')).filter(entry => !known.has(entry.command)).map((entry, i) => ({ ...entry, index: entries.length + i }))
}

// runInCopy runs this same command in a copy of the checkout on the container's own disk (linux-copy.mjs) and returns its exit code.
function runInCopy(args) {
  const base = fs.mkdtempSync(path.join(os.tmpdir(), 'tool-tests-'))
  const copy = path.join(base, 'work')
  const temp = path.join(base, 'temp')
  const started = performance.now()
  fs.mkdirSync(temp)
  const { head, copied } = copyTree(root, copy)
  console.log(`tool tests run on the container's disk: ${head} and ${copied} changed files, copied in ${((performance.now() - started) / 1000).toFixed(1)} s`)
  const env = { ...process.env, GITHUB_WORKSPACE: copy, RUNNER_TEMP: temp }
  const done = spawnSync(process.execPath, [path.join(copy, 'tools/ci/run-tool-tests.mjs'), ...args], { windowsHide: true, cwd: copy, env, stdio: 'inherit' })
  if (done.error) throw done.error
  return done.status ?? 1
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  if (needsCopy(root)) {
    try { process.exit(runInCopy(process.argv.slice(2))) } catch (error) { console.error(error.message); process.exit(1) }
  }
  try {
    let jobs = Math.min(4, os.availableParallelism())
    let list = path.join(root, 'tools/ci/tool-tests.txt')
    let quiet = false
    let nice = false
    // On GitHub the slowest command takes about 70 s and the job ends at 300 s. On the local runner a busy PC makes tests slow
    // (slowest measured: 294 s), but with no limit one hang used up the whole 45 minute job and the log never named it.
    let limitSecs = process.env.GITHUB_ACTIONS === 'true' && process.env.LOCAL_CI_RUNNER !== 'true' ? 150 : 900
    let memoFile = null
    let retry = process.env.LOCAL_CI_RUNNER === 'true'
    for (let i = 2; i < process.argv.length; i++) {
      if (process.argv[i] === '--jobs') jobs = Number(process.argv[++i])
      else if (process.argv[i] === '--quiet') quiet = true
      else if (process.argv[i] === '--retry-failed') retry = true
      else if (process.argv[i] === '--nice') nice = true
      else if (process.argv[i] === '--limit') {
        limitSecs = Number(process.argv[++i])
        if (!Number.isSafeInteger(limitSecs) || limitSecs < 1) throw new Error('--limit must be a positive number of whole seconds')
      }
      else if (process.argv[i] === '--memo') memoFile = process.argv[i + 1] && !process.argv[i + 1].startsWith('--') ? path.resolve(process.argv[++i]) : 'default'
      else if (process.argv[i] === '--list') list = path.resolve(process.argv[++i])
      else throw new Error(`Unknown argument: ${process.argv[i]}`)
    }
    let memo = null
    if (memoFile) {
      const { Memo, defaultMemoFile } = await import('../instant/nodetests/memo.mjs')
      memo = new Memo({ root, file: memoFile === 'default' ? defaultMemoFile() : memoFile })
      process.on('exit', () => memo.close())
    }
    const entries = parseList(fs.readFileSync(list, 'utf8'))
    if (process.env.LOCAL_CI_RUNNER === 'true' && list === path.join(root, 'tools/ci/tool-tests.txt')) {
      const head = spawnSync('git', ['show', 'HEAD:tools/ci/tool-tests.txt'], { cwd: root, encoding: 'utf8', windowsHide: true })
      const added = head.status === 0 ? addedByHead(entries, head.stdout) : []
      for (const entry of added) console.log(`added by this change: ${entry.command}`)
      entries.push(...added)
    }
    process.exitCode = await runTests(entries, jobs, undefined, quiet, retry, nice, memo, limitSecs)
  } catch (error) {
    console.error(error.message)
    process.exitCode = 1
  }
}
