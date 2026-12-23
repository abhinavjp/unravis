import test from 'node:test'
import assert from 'node:assert/strict'
import { changedIds, ownProblems } from './check-scope-own.mjs'

const diff = [
  '--- a/docs/BACKLOG.md', '+++ b/docs/BACKLOG.md', '@@ -349,0 +350 @@',
  '+- [ ] **BL-1299** [Must, found on rc.100] A stopped promotion. See BL-1234.',
  '-- [ ] **BL-AUD-048** [Should] Old wording.',
].join('\n')

test('BL-1301: the ids are those of the changed items, not the ones they mention', () => {
  assert.deepEqual([...changedIds(diff)].sort(), ['BL-1299', 'BL-AUD-048'])
})

test('BL-1301: a problem of a changed item is reported, one that was there before is not', () => {
  const own = 'S1 BL-1299 is tagged rc.100 in the backlog but is neither in the rc.100 scope nor deferred'
  assert.deepEqual(ownProblems([own, 'BL-77 is a NOT-STARTED BLOCKER for rc.100', 'BL-12999 is something else'], changedIds(diff)), [own])
})
