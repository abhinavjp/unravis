// Whose Docker a tool would talk to (docker-owner.mjs), and that every tool that starts Docker asks first.
import assert from 'node:assert/strict'
import fs from 'node:fs'
import net from 'node:net'
import os from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import { dockerOwner } from './docker-owner.mjs'
import { execFileSync } from 'node:child_process'

const env = { USERDOMAIN: 'PC', USERNAME: 'owner' }
const state = async (o) => (await dockerOwner({ platform: 'win32', env: { ...env, DOCKER_HOST: 'npipe:////./pipe/engine' }, ask: async () => '42', run: async () => '"docker.exe","42","x"', ...o })).state

test('only a pipe served by this account is mine; nothing served is absent; the rest is refused', async () => {
  assert.equal(await state({}), 'mine')
  assert.equal(await state({ run: async () => 'INFO: none' }), 'refused')
  assert.equal(await state({ ask: async () => 'absent' }), 'absent')
  assert.equal(await state({ ask: async () => { throw new Error('5') } }), 'refused')
  assert.equal(await state({ ask: async () => '' }), 'refused')
  for (const host of ['tcp://127.0.0.1:2375', "npipe:////./pipe/a'b", 'npipe:////server/pipe/engine']) assert.equal(await state({ env: { ...env, DOCKER_HOST: host } }), 'refused', host)
  assert.equal(await state({ env: { DOCKER_HOST: 'npipe:////./pipe/engine' } }), 'refused')
  assert.equal(await state({ env, run: async () => { throw Object.assign(new Error('x'), { code: 'ENOENT' }) } }), 'absent')
  assert.equal(await state({ env, run: async () => { throw new Error('x') } }), 'refused')
})

test('a real pipe: mine for this account, refused for another, absent when nobody serves it', { skip: process.platform !== 'win32' && 'Windows pipes' }, async (t) => {
  const name = `unravis-owner-${process.pid}`
  const real = (extra = {}) => dockerOwner({ env: { ...process.env, DOCKER_HOST: `npipe:////./pipe/${name}`, ...extra } })
  assert.equal((await real()).state, 'absent')
  const server = net.createServer((s) => s.on('error', () => {})); await new Promise((r) => server.listen(`\\\\.\\pipe\\${name}`, r)); t.after(() => server.close())
  assert.deepEqual(await real(), { state: 'mine', reason: `process ${process.pid}` })
  assert.equal((await real({ USERDOMAIN: 'NT AUTHORITY', USERNAME: 'SYSTEM' })).state, 'refused')
})

const WITHOUT = {
  'tools/security/check-action-pins.mjs': 'only reads the text of workflow files, never starts Docker',
  'tools/ci/Update-LiveCiAgent.ps1': 'only asks whether Docker answers, to start it; sends nothing and trusts no result',
  'tools/factory/watchdog/lib/deps.mjs': 'only asks whether Docker answers, to start it; sends nothing and trusts no result',
}
// Sees that a check is there, not that it runs first; that is for the review.
test('every tool that calls Docker checks whose it is, or says why not', () => {
  const root = path.resolve(import.meta.dirname, '../..')
  const found = {}
  const walk = (dir) => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const file = path.join(dir, e.name); const rel = path.relative(root, file).replaceAll('\\', '/')
      if (e.isDirectory()) { if (e.name !== 'node_modules') walk(file); continue }
      if (!/\.(?:mjs|cjs|js|ts|ps1|sh|py)$/u.test(e.name) || /^test[-_]|\.(?:test|spec)\./iu.test(e.name) || rel === 'tools/ci/docker-owner.mjs') continue
      const code = fs.readFileSync(file, 'utf8').split('\n').map((l) => (/^\s*(?:\/\/|#)/u.test(l) ? '' : l)).join('\n')
      const call = code.search(/(?:spawn|spawnSync|execFile|execFileSync|run|Test-Answers)\(?\s*(?:exe,\s*\[\s*'version'|['"]docker(?:\.exe)?['"])|(?:^|[\s;&|('])docker (?:run|exec|info|image|ps|pull|build|cp|inspect|logs|rm|version|compose)\b/mu)
      if (call >= 0) found[rel] = /await dockerOwner\(|docker-owner\.mjs" \|\| exit 2|& node \$dockerOwnerCheck\b/u.test(code)
    }
  }
  walk(path.join(root, 'tools'))
  assert.deepEqual(Object.keys(found).filter((f) => !found[f]).sort(), Object.keys(WITHOUT).sort())
  assert.ok(Object.values(found).filter(Boolean).length >= 5, JSON.stringify(found))
})

test('the check also runs when the script is reached through a junction', { skip: process.platform !== 'win32' }, (t) => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'unravis-owner-'))
  const link = path.join(dir, 'tools')
  t.after(() => { fs.unlinkSync(link); fs.rmdirSync(dir) })
  fs.symlinkSync(path.join(import.meta.dirname, '..'), link, 'junction')
  assert.throws(() => execFileSync(process.execPath, [path.join(link, 'ci', 'docker-owner.mjs')], { env: { ...process.env, DOCKER_HOST: 'tcp://127.0.0.1:1' }, stdio: 'ignore' }), { status: 1 })
})
