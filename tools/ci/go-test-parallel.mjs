// Runs the part calls of go-test-run.mjs a few at a time, as `go test -p 2` already does for whole packages (BL-1370).
//   node tools/ci/go-test-parallel.mjs <spec.json>      spec: { jobs, calls: [{ group, argv }] }
// Calls with the same group (one package) never run together. Each call's output is printed whole when it ends.
// Exit: 0, the first failing call's status, or 2 when a call could not be started or was killed.
import fs from 'node:fs'
import { spawn } from 'node:child_process'

const { jobs, calls } = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'))
const waiting = [...calls], busy = new Set()
let running = 0, code = 0, broken = false

function start() {
  while (running < jobs) {
    const i = waiting.findIndex(c => !busy.has(c.group))
    if (i < 0) break
    const [call] = waiting.splice(i, 1)
    running++; busy.add(call.group)
    const out = []
    let failed = null
    const child = spawn(call.argv[0], call.argv.slice(1), { windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] })
    child.stdout.on('data', d => out.push(d))
    child.stderr.on('data', d => out.push(d))
    child.on('error', e => { failed = e.message })
    child.on('close', (status, signal) => {
      running--; busy.delete(call.group)
      process.stdout.write(Buffer.concat(out))
      if (failed || signal) { broken = true; console.error(`go-test-parallel: ${call.group}: ${failed ?? `go terminated by ${signal}`}`) }
      else if (!code && status) code = status
      start()
      if (!running && !waiting.length) process.exitCode = broken ? 2 : code
    })
  }
}
start()
