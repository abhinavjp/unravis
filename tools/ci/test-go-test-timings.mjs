import assert from 'node:assert/strict'
import { timings } from './go-test-timings.mjs'

const sample = [
  '{"Action":"run","Package":"a/b"}',
  '{"Action":"pass","Package":"a/b","Test":"TestX","Elapsed":9}',
  '{"Action":"pass","Package":"a/b","Elapsed":12.34}',
  '{"Action":"fail","Package":"a/c","Elapsed":0.04}',
  '{"Action":"skip","Package":"a/d","Elapsed":0}',
  'not json',
  '{"Action":"pass","Package":"a/e"}',
].join('\n')
assert.deepEqual(timings(sample), { 'a/b': 12.3, 'a/c': 0 })
assert.deepEqual(timings(''), {})
console.log('test-go-test-timings ok')
