import assert from 'node:assert/strict'
import { partNames, partRegex, checkParts } from './go-test-parts.mjs'
const names = ['TestZ', 'TestA', 'ExampleFoo', 'FuzzBar', 'TestC']
for (const n of [1, 2, 3, 5]) {
  assert.deepEqual(Array.from({length:n}, (_, i) => partNames(names, i+1, n)).flat().sort(), [...names].sort())
  for (let k=1;k<=n;k++) {
    assert.equal(partRegex(names,k,n), partRegex([...names].reverse(),k,n))
    assert.deepEqual(names.filter(x=>new RegExp(partRegex(names,k,n)).test(x)).sort(), partNames(names,k,n))
  }
  assert.equal(checkParts(names,n).reduce((a,b)=>a+b), names.length)
}
assert.equal(partNames(names,1,1).length,names.length)
assert.throws(()=>partRegex([],1,2),/empty/)
assert.throws(()=>checkParts(['TestA'],2),/empty/)
for (const n of [0, -1, 1.5, NaN]) assert.throws(()=>partRegex(names,1,n))
for (const n of [0, -1, 1.5, NaN]) assert.throws(()=>checkParts(names,n))
assert.throws(()=>partRegex(names,3,2))
const odd = ['TestA+B', 'Test[Q]', 'Test.X', 'Test$Z', 'Test\\W']
for(const x of odd) assert.ok(new RegExp(partRegex(odd,1,1)).test(x))
assert.ok(!new RegExp(partRegex(odd,1,1)).test('TestAX B'))
assert.ok(!new RegExp(partRegex(names,1,1)).test('prefixTestA'))
console.log('go-test-parts: ok')
