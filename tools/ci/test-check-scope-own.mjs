import test from 'node:test'
import assert from 'node:assert/strict'
import { asOnGitHub, newProblems, withoutS2, withRepoPaths } from './check-scope-own.mjs'

test('BL-1301: only problems that the base does not have are the branch\'s own', () => {
  assert.deepEqual(newProblems(['old'], ['old', 'BL-1299 is tagged rc.100']), ['BL-1299 is tagged rc.100'])
  assert.deepEqual(newProblems(['old', 'fixed here'], ['old']), [])
  assert.deepEqual(newProblems(['same'], ['same', 'same']), ['same'])
})

test('BL-1301: merged pull requests are looked up on the base, commits that mention an item on the branch', () => {
  const run = asOnGitHub((args) => args.join(' '), 'BASE')
  assert.equal(run(['log', '--first-parent', '--format=%s', 'HEAD']), 'log --first-parent --format=%s BASE')
  assert.equal(run(['log', '--grep=BL-1', 'HEAD']), 'log --grep=BL-1 HEAD')
})

test('BL-1301: the slow rule S2 is not asked for, the others are', () => {
  assert.deepEqual(withoutS2((o) => o.only)({ rc: 1, only: ['S1', 'S2', 'S4'] }), ['S1', 'S4'])
})

test('BL-1301: a message that names the file it read is the same for the base and the branch', () => {
  const at = (dir) => withRepoPaths([`S0 ${dir}/rc-scope.json has no entry for rc.101`], [`${dir}/BACKLOG.md`, `${dir}/rc-scope.json`])
  assert.deepEqual(at('/tmp/x/base'), ['S0 docs/requirements/rc-scope.json has no entry for rc.101'])
  assert.deepEqual(newProblems(at('/tmp/x/base'), at('/tmp/x/head')), [])
})
