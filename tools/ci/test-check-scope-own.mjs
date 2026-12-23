import test from 'node:test'
import assert from 'node:assert/strict'
import { asOnGitHub, newProblems, withoutS2 } from './check-scope-own.mjs'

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
