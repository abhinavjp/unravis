const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// What this PC records (BL-1177): the rules of the list under the doctor's verdict.
const copy = loadTypeScript('src/lib/copy/blackboxDoctorCopy.ts');
const C = loadTypeScript('src/lib/blackboxDoctorCollections.ts', { './copy/blackboxDoctorCopy': copy });
const col = (cls, group, state, reason, fix = [], action) => ({ class: cls, group, state, reason, say: 'x', fix, action });

test('a report without the list, or a malformed row, gives no rows', () => {
  assert.deepEqual(C.parseCollections(undefined), []);
  assert.deepEqual(C.parseCollections([null, { group: 'redis' }]), []);
  assert.equal(C.parseCollections([col('redis', 'redis', 'observed', 'recording')]).length, 1);
});

test('a stopped recorder is one card, and MongoDB refusing is one card', () => {
  const down = [col('redis', 'redis', 'stale_or_failed', 'recorder-down'), col('iis-web', 'iis', 'stale_or_failed', 'recorder-down')];
  assert.equal(C.problemsOf(down).length, 1);
  assert.match(C.problemsOf(down)[0].name, /2 collections stopped/);
  const mongo = [col('mongo', 'mongo', 'stale_or_failed', 'source-failed'), col('mongo', 'mongoOps', 'stale_or_failed', 'source-failed')];
  assert.deepEqual(C.problemsOf(mongo).map((p) => [p.key, p.area]), [['mongo', 'mongo']]);
  assert.deepEqual(C.problemsOf([col('redis', 'redis', 'disabled', 'off')]), []);
});

test('tiles and counts: partly, off and not on this PC are told apart', () => {
  const list = [col('iis-web', 'iis', 'observed', 'recording'), col('iis-web', 'iisLog', 'stale_or_failed', 'partial'),
    col('host-counters', 'vm', 'disabled', 'off'), col('host-counters', 'tcp', 'observed', 'recording'), col('redis', 'redis', 'no_data', 'absent')];
  assert.deepEqual(C.areasOf(list).map((a) => [a.id, a.mark, a.on, a.total, a.off]),
    [['host-counters', 'ok', 1, 2, 1], ['iis-web', 'part', 1, 2, 0], ['redis', 'quiet', 0, 1, 1]]);
  assert.equal(C.areasOf(list)[2].word, 'Not on this PC');
  assert.deepEqual(C.countsOf(list), { on: 2, off: 2, broken: 1 });
});

test('a fix line gives the command to copy', () => {
  assert.deepEqual(C.splitStep('Run as administrator: unravis-blackbox start'), { text: 'Run as administrator', command: 'unravis-blackbox start' });
  assert.equal(C.splitStep('unravis-blackbox doctor (to check again)').command, 'unravis-blackbox doctor');
  assert.equal(C.splitStep('In IIS Manager, open Logging for the site.').command, '');
});

test('every class of the recorder has an area name', () => {
  const classes = require('../../docs/blackbox/collection-expectations.json');
  // The doctor answers per recorder group. A class of catalogue entries only (iis-routes, a split inside the iisLog group) has no doctor
  // line, so no area; doctor_collections_test.go holds the group ids to their classes the same way.
  const answered = (c) => !c.match.ids?.length || c.match.ids.some((id) => !id.startsWith('catalogue:'));
  const ids = classes.classes.filter(answered).map((c) => c.id).filter((id) => id !== 'not-built');
  assert.ok(ids.length > 0);
  for (const id of ids) assert.ok(copy.COLLECT.areas.some(([a]) => a === id), id);
});
