import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { refresh, refreshRuns } from './refresh-go-weights.mjs'

const config = { _note: 'keep metadata', default: 2, weights: { 'm/old': 42, 'm/a': 10 } }
const logs = ['2026-12-05T19:12:33.7674815Z ok  \tm/a\t2.5s\r\nFAIL\tm/new\t4s\n? m/no [no test files]\nok m/cached (cached)', 'ok m/a 7.5s coverage: 20%\nok m/zero 0.000s\nFAIL m/new 2s\nFAIL m/bad [build failed]']
const result = refresh(config, logs)
assert.deepEqual(result.weights, { 'm/a': 5, 'm/new': 3, 'm/old': 42, 'm/zero': 0.001 })
assert.equal(result.default, 2)
assert.equal(result._note, config._note)
assert.equal(config.weights['m/a'], 10, 'does not mutate input')
assert.deepEqual(Object.keys(refresh(result, ['ok m/a 1s']).weights), Object.keys(result.weights), 'partial refresh never drops packages')
assert.throws(() => refresh(config, ['ok m/a (cached)\nFAIL m/b [build failed]']), /no timed/)
assert.deepEqual(refresh(config, ['{"m/a":12.3,"m/zero":0}', '{"m/a":7.4}']).weights, {'m/a':19.7,'m/old':42,'m/zero':0.001}, 'halves from all shards in one run add')
assert.throws(()=>refresh(config,['{"m/a":-1}']),/invalid seconds/)

// BL-1320: a package in parts was stored as the median of ONE part (internal/server 20 s instead of 168 s), so its shard ran past the limit.
const split = { ...config, parts: { 'm/split': 3 } }
const runA = ['shard 1/2: 2 packages, weight 9\nok m/split 50s\nok m/a 4s', '2026-12-24T01:03:20.8213068Z shard 2/2: 3 packages, weight 9\nok m/split 55s\nok m/split 60s\nok m/desk 10s'], runB = ['shard 1/1: 3 packages, weight 9\nok m/split 170s\nok m/a 6s\nok m/desk 12s']
assert.deepEqual(refreshRuns(split, [runA, runB]).weights, { 'm/a': 5, 'm/desk': 11, 'm/old': 42, 'm/split': 167.5 }, 'parts add up inside a run, the median is over runs')
assert.deepEqual(refreshRuns(split, [runA, runB], { serial: 2, desktop: new Set(['m/desk']) }).weights, { 'm/a': 5, 'm/desk': 22, 'm/old': 42, 'm/split': 335 }, 'packages that run alone count double when others run two at a time')
assert.throws(() => refresh(split, runA), /m\/split runs in 3 parts/)
const cut = 'shard 1/1: 1 packages, weight 1\nok m/a 4s\n2026-12-24T01:03:20.8213068Z ##[error]The operation was canceled.'
assert.throws(() => refreshRuns(split, [[cut]]), /cut off/)
assert.throws(() => refresh(config, [cut]), /cut off/)
for (const said of ['The job has exceeded the maximum execution time of 12m0s', 'The job running on runner GitHub Actions 7 has exceeded the maximum execution time of 12 minutes.']) assert.throws(() => refresh(config, [`ok m/a 4s\n2026-12-24T01:03:20Z ##[error]${said}`]), /cut off/)
assert.throws(() => refreshRuns(split, [[runA[0]]]), /all 2 shards.*got 1$/, 'one shard is not a run')
assert.throws(() => refreshRuns(split, [[runA[0], runA[0]]]), /all 2 shards/)
assert.throws(() => refreshRuns(split, [['ok m/split 50s']]), /which shard/)
assert.throws(() => refreshRuns(split, [runA, []]), /without logs/)
assert.throws(() => refreshRuns(split, [runA], { serial: Number('x') }), /--serial/)

// BL-1659: the race weights come from timing artifacts, and those were taken without the --serial factor.
const art = ['{"m/split":100,"m/a":4}', '{"m/split":70}'], art2 = ['{"m/split":90,"m/a":8}', '{"m/split":60}']
assert.deepEqual(refreshRuns(split, [art, art2], { serial: 2, shards: 2 }).weights, { 'm/a': 6, 'm/old': 42, 'm/split': 320 }, 'timing artifacts add up inside a run, the median is over runs')
assert.equal(refreshRuns(split, [art], { serial: 2, shards: 2 }).serial, 2, 'the factor is kept in the file')
assert.equal(refreshRuns({ ...split, serial: 2 }, [art], { shards: 2 }).weights['m/split'], 340, 'the kept factor is used when none is given')
assert.equal(refreshRuns(split, [runA]).serial, undefined, 'no factor, no field')
assert.throws(() => refreshRuns(split, [art]), /--shards missing/)
assert.throws(() => refreshRuns(split, [[art[0]]], { shards: 2 }), /got 1 files/, 'a missing shard would make its parts look cheap')
assert.throws(() => refreshRuns(split, [[art[0], art[0] + '\n']], { shards: 2 }), /given twice/, 'the right count with one shard twice is not a run')
assert.throws(() => refreshRuns(split, [[art[0], runA[0]]], { shards: 2 }), /not both/)
assert.throws(() => refreshRuns(split, [['{"m/a":-1}']], { shards: 1 }), /invalid seconds/)
assert.throws(() => refresh({ ...split, serial: 2 }, art), /after --run/)
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'refresh-weights-'))
try {
  const file = path.join(dir, 'weights.json'), log = path.join(dir, 'log.txt')
  fs.writeFileSync(file, JSON.stringify(config)); fs.writeFileSync(log, logs.join('\n'))
  const run = (...args) => spawnSync(process.execPath, ['tools/ci/refresh-go-weights.mjs', ...args], { encoding: 'utf8' })
  assert.equal(run('--weights', file, log).status, 0)
  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')), result)
  const before = fs.readFileSync(file, 'utf8')
  fs.writeFileSync(log, 'no results')
  assert.notEqual(run('--weights', file, log).status, 0)
  assert.equal(fs.readFileSync(file, 'utf8'), before, 'bad log must not overwrite weights')
  fs.writeFileSync(file, JSON.stringify(split)); fs.writeFileSync(log, runA[0]); fs.writeFileSync(log + '1', runA[1]); fs.writeFileSync(log + '2', runB[0])
  assert.equal(run('--weights', file, '--serial', '2', '--run', log, log + '1', '--run', log + '2').status, 0)
  assert.equal(JSON.parse(fs.readFileSync(file, 'utf8')).weights['m/split'], 335)
  assert.notEqual(run('--weights', file, '--serial', '2', log).status, 0, '--serial needs --run')
  fs.writeFileSync(log, art[0]); fs.writeFileSync(log + '1', art[1])
  assert.equal(run('--weights', file, '--shards', '2', '--run', log, log + '1').status, 0)
  assert.equal(JSON.parse(fs.readFileSync(file, 'utf8')).weights['m/split'], 340, 'the factor of the refresh before is used again')
  assert.notEqual(run('--weights', file, '--shards', '2', log).status, 0, '--shards needs --run')
  assert.notEqual(run().status, 0, 'missing arguments fail')
} finally { fs.rmSync(dir, { recursive: true, force: true }) }
console.log('refresh-go-weights: ok')
