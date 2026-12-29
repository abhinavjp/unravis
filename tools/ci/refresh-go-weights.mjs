// Refresh the shard weights from saved go test logs:
//   node tools/ci/refresh-go-weights.mjs --weights file.json [--serial 2] --run shard1.txt shard2.txt ... [--run ...]
// Every --run lists the logs of all shards of ONE run: the parts of a split package add up there, and the median is taken over the runs.
// Without --run each log counts as its own sample; that is refused for a package that runs in parts, whose weight must be the whole.
// A run without all its shards, or with a log that was cut off (time limit, cancelled), is refused: the parts it lacks would look cheap.
// --serial N multiplies packages that run alone (the desktop packages and those in parts): the others run N at a time (go test -p N).
// Cached/build-only lines are ignored; unobserved packages keep their weight.
// The N is kept in the weights file ("serial") and used again when --serial is left out: a race refresh without it made three slow parts
// look cheap, and the one shard that held them all ran into the job's time limit.
// JSON timing artifacts (go-timings-*-shardK.json) are also accepted, with or without --run: supply every shard of one run together (their
// seconds add). They do not say which shard they are, so with --run give --shards N, and take them only from a green run.
import fs from 'node:fs'
import { fileURLToPath } from 'node:url'
import { readDesktopPackages } from './desktop-packages.mjs'

const CUT_OFF = /##\[error\]\s*(?:The operation was canceled|The job (?:running on runner .* )?has exceeded the maximum execution time)/

const seconds3 = seconds => Math.max(0.001, Math.round(seconds * 1000) / 1000)
const median = values => {
  const v = [...values].sort((a, b) => a - b), i = Math.floor(v.length / 2)
  return v.length % 2 ? v[i] : (v[i - 1] + v[i]) / 2
}

// The timed results of one text log, in order: [package, seconds].
function timed(log) {
  const out = []
  for (const line of log.split(/\r?\n/)) {
    if (CUT_OFF.test(line)) throw new Error('a log was cut off before its tests finished: use a complete run')
    const m = /^(?:\d{4}-\d\d-\d\dT\S+Z\s+)?(?:ok|FAIL)\s+(\S+)\s+(\d+(?:\.\d+)?)s(?:\s|$)/.exec(line)
    if (m) out.push([m[1], Number(m[2])])
  }
  return out
}

// Every log says which shard it is (shard-go-packages.mjs prints `shard 2/4: ...`); one run needs each of them exactly once.
function checkWholeRun(logs) {
  const seen = logs.map(log => /(?:^|\s)shard (\d+)\/(\d+): \d+ packages/m.exec(log)?.slice(1).map(Number))
  if (seen.some(s => !s)) throw new Error('a log does not say which shard it is (no "shard k/n:" line)')
  const of = seen[0][1], have = seen.map(([k]) => k).sort((a, b) => a - b)
  if (seen.some(s => s[1] !== of) || have.length !== of || have.some((k, i) => k !== i + 1)) throw new Error(`a run needs the logs of all ${of} shards, once each; got ${have.join(', ')}`)
}

const isTimings = log => log.trimStart().startsWith('{')
function artifact(log) {
  const out = Object.entries(JSON.parse(log))
  for (const [pkg, seconds] of out) if (!Number.isFinite(seconds) || seconds < 0) throw new Error(`invalid seconds for ${pkg}`)
  return out
}

const sorted = (config, weights) => ({ ...config, weights: Object.fromEntries(Object.entries(weights).sort(([a], [b]) => a.localeCompare(b))) })

export function refresh(config, logs) {
  const samples = new Map()
  const measured = new Map()
  for (const log of logs) {
    if (isTimings(log)) {
      // Pass all shard artifacts from ONE run: package halves add without knowing about @.
      if ((config.serial ?? 1) > 1) throw new Error('these weights count packages that run alone more: give the artifacts after --run')
      for (const [pkg, seconds] of artifact(log)) measured.set(pkg, (measured.get(pkg) ?? 0) + seconds)
      continue
    }
    for (const [pkg, seconds] of timed(log)) {
      if ((config.parts?.[pkg] ?? 1) > 1) throw new Error(`${pkg} runs in ${config.parts[pkg]} parts: give all logs of one run after --run, so the parts add up`)
      samples.set(pkg, [...(samples.get(pkg) ?? []), seconds])
    }
  }
  if (!samples.size && !measured.size) throw new Error('no timed go test package results found')
  const weights = { ...config.weights }
  for (const [pkg, values] of samples) weights[pkg] = seconds3(median(values))
  for (const [pkg, seconds] of measured) weights[pkg] = seconds3(seconds)
  return sorted(config, weights)
}

// runs: one array of log texts per run.
export function refreshRuns(config, runs, { serial = config.serial ?? 1, desktop = new Set(), shards = 0 } = {}) {
  if (!(serial >= 1)) throw new Error('--serial takes a number of 1 or more')
  const samples = new Map()
  for (const logs of runs) {
    if (!logs.length) throw new Error('--run without logs')
    const json = logs.filter(isTimings).length
    if (json && json !== logs.length) throw new Error('a run is either text logs or timing artifacts, not both')
    if (!json) checkWholeRun(logs)
    else if (!Number.isInteger(shards) || shards < 1 || logs.length !== shards) throw new Error(`timing artifacts need --shards N and all N files of the run; got ${logs.length} files and --shards ${shards || 'missing'}`)
    else if (new Set(logs.map(l => l.trim())).size !== logs.length) throw new Error('the same timing file was given twice for one run, so another shard is missing')
    const total = new Map()
    for (const log of logs) for (const [pkg, seconds] of json ? artifact(log) : timed(log)) total.set(pkg, (total.get(pkg) ?? 0) + seconds)
    if (!total.size) throw new Error('no timed go test package results found in a run')
    for (const [pkg, seconds] of total) samples.set(pkg, [...(samples.get(pkg) ?? []), seconds])
  }
  if (!samples.size) throw new Error('no timed go test package results found')
  const weights = { ...config.weights }
  for (const [pkg, values] of samples) {
    const alone = desktop.has(pkg) || (config.parts?.[pkg] ?? 1) > 1
    weights[pkg] = seconds3(median(values) * (alone ? serial : 1))
  }
  return sorted(serial > 1 ? { ...config, serial } : config, weights)
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const [flag, file, ...rest] = process.argv.slice(2)
  const serial = rest[0] === '--serial' ? Number(rest.splice(0, 2)[1]) : undefined
  const shards = rest[0] === '--shards' ? Number(rest.splice(0, 2)[1]) : undefined
  const byRun = rest[0] === '--run'
  if (flag !== '--weights' || !file || !rest.length || ((serial !== undefined || shards !== undefined) && !byRun)) throw new Error('usage: refresh-go-weights.mjs --weights file.json [--serial N] [--shards N] --run log1.txt log2.txt ... [--run ...]')
  const read = p => fs.readFileSync(p, 'utf8')
  const config = JSON.parse(read(file))
  let next
  if (byRun) {
    const runs = []
    for (const a of rest) a === '--run' ? runs.push([]) : runs.at(-1).push(read(a))
    next = refreshRuns(config, runs, { serial, shards, desktop: readDesktopPackages() })
  } else next = refresh(config, rest.map(read))
  fs.writeFileSync(file, `${JSON.stringify(next, null, 2)}\n`)
  console.log(`${file}: ${Object.keys(next.weights).length} packages (existing packages retained)`)
}
