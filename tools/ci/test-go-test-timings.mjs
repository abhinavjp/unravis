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
assert.deepEqual(timings(sample + '\n' + '{"Action":"fail","Package":"a/b","Elapsed":3.34}'), { 'a/b': 15.7, 'a/c': 0 }, 'part results sum before rounding, including failures')
console.log('test-go-test-timings ok')
