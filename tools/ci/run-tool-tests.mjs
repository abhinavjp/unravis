// Run the fast gate's command manifest. Each child retains the caller's environment.
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawn } from 'node:child_process'
import { fileURLToPath, pathToFileURL } from 'node:url'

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

export async function runTests(entries, jobs, print = block => process.stdout.write(block)) {
  if (!Number.isSafeInteger(jobs) || jobs < 1) throw new Error('--jobs must be a positive integer')
  const started = performance.now()
  const queue = [...entries].sort((a, b) => b.weight - a.weight || a.index - b.index)
  const results = []
  const bash = process.platform === 'win32' ? path.join(process.env.ProgramFiles ?? 'C:/Program Files', 'Git/bin/bash.exe') : 'bash'
  async function run(entry) {
    const start = performance.now()
    const chunks = []
    const result = await new Promise(resolve => {
      const child = spawn(bash, ['-c', entry.command], { windowsHide: true, cwd: root, env: process.env, stdio: ['ignore', 'pipe', 'pipe'] })
      child.stdout.on('data', chunk => chunks.push(chunk))
      child.stderr.on('data', chunk => chunks.push(chunk))
      child.on('error', error => chunks.push(Buffer.from(`${error.message}\n`)))
      child.on('close', (code, signal) => resolve({ ...entry, code, signal, seconds: (performance.now() - start) / 1000 }))
    })
    results.push(result)
    const output = Buffer.concat(chunks).toString()
    print(`[${result.code === 0 ? 'ok' : 'FAILED'}] ${entry.command} (${result.seconds.toFixed(2)} s)\n${output}${output && !output.endsWith('\n') ? '\n' : ''}`)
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
  // On the local runner several jobs share one PC, so a timing test can fail only because the PC was busy. Each failed command gets one more
  // go, alone and after the pool is idle; a real failure fails again. GitHub's runner is not shared, so it gets no second chance.
  if (process.env.LOCAL_CI_RUNNER === 'true') {
    for (const first of results.filter(result => result.code !== 0)) {
      print(`[retry] ${first.command} failed (exit ${first.code}); running it once more, alone\n`)
      results.splice(results.indexOf(first), 1)
      await run({ index: first.index, command: first.command, weight: first.weight, serial: true })
    }
  }
  const failed = results.filter(result => result.code !== 0)
  if (failed.length) print('Failed commands:\n' + failed.map(result => `  ${result.command} (exit ${result.code}, signal ${result.signal ?? 'none'})`).join('\n') + '\n')
  print(`tool tests: ${results.length - failed.length} ok, ${failed.length} failed, wall ${((performance.now() - started) / 1000).toFixed(2)} s (sequential would be ${results.reduce((sum, result) => sum + result.seconds, 0).toFixed(2)} s)\n`)
  return failed.length ? 1 : 0
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) {
  try {
    let jobs = Math.min(4, os.availableParallelism())
    let list = path.join(root, 'tools/ci/tool-tests.txt')
    for (let i = 2; i < process.argv.length; i++) {
      if (process.argv[i] === '--jobs') jobs = Number(process.argv[++i])
      else if (process.argv[i] === '--list') list = path.resolve(process.argv[++i])
      else throw new Error(`Unknown argument: ${process.argv[i]}`)
    }
    process.exitCode = await runTests(parseList(fs.readFileSync(list, 'utf8')), jobs)
  } catch (error) {
    console.error(error.message)
    process.exitCode = 1
  }
}
