import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { spawnSync } from 'node:child_process'
import { refresh } from './refresh-go-weights.mjs'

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
  assert.notEqual(run().status, 0, 'missing arguments fail')
} finally { fs.rmSync(dir, { recursive: true, force: true }) }
console.log('refresh-go-weights: ok')
