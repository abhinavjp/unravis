// Which tool tests run on Linux before a push, and how the container's output is read (linux-tool-tests.mjs).
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { failures, select, testFiles } from './linux-tool-tests.mjs'

const text = { 'tools/a/test-a.mjs': "import x from './a.mjs'", 'tools/b/test-b.mjs': "import y from '../a/lib/deep.mjs'", 'tools/c/test-c.mjs': '' }
const pick = (...changed) => select(Object.keys(text), changed, (t) => text[t])

test('a changed test, and a test that names a changed tool, are selected; others are not', () => {
  assert.deepEqual(pick('tools/a/a.mjs'), ['tools/a/test-a.mjs'])
  assert.deepEqual(pick('tools/a/lib/deep.mjs'), ['tools/b/test-b.mjs'])
  assert.deepEqual(pick('tools/c/test-c.mjs'), ['tools/c/test-c.mjs'])
  assert.deepEqual(pick('internal/a.mjs', 'tools/a/README.md', 'web/src/a.ts'), [])
})
test('only node test files of the list are taken, once each', () => {
  assert.deepEqual(testFiles('@2 node --test tools/a/test-a.mjs\nnode tools/a/test-a.mjs\nserial node tools/b/test-b.mjs\nnode tools/x.mjs validate\n'), ['tools/a/test-a.mjs', 'tools/b/test-b.mjs'])
})
test('an output without its end is not a pass', () => {
  assert.equal(failures('ok tools/a/test-a.mjs\n'), null)
  assert.deepEqual(failures('ok a\nlinux-tools: done\n'), [])
  assert.deepEqual(failures('x\nlinux-tools: FAILED tools/b/test-b.mjs\nlinux-tools: done\n'), ['tools/b/test-b.mjs'])
})
