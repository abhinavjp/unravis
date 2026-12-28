const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1120: the model of the slow command, latency spike and MongoDB operation lists.
const m = loadTypeScript('src/lib/blackboxRows.ts');
const T0 = '2026-10-20T08:00:00Z';
const answer = (rows, extra = {}) => ({
  start: T0, groups: [{ group: 'redis', read: 4 }, { group: 'mongoOps', read: 4 }], read: {},
  rows: { slowCommands: [], latencySpikes: [], mongoOperations: [], counts: {}, truncated: false, ...rows }, ...extra
});

test('BL-1120: rows are read with their figures and the full counts', () => {
  const v = m.readRows(answer({
    slowCommands: [{ t: T0, command: 'keys', durationMs: 1840 }, { t: 'junk', command: 'x', durationMs: 1 }],
    latencySpikes: [{ t: T0, event: 'command', lastMs: 3, maxMs: 9 }],
    mongoOperations: [{ firstSeen: T0, op: 'query', secs: 14, waiting: true, yields: 2 }],
    counts: { slowCommands: 80 }
  }));
  assert.equal(v.slow.length, 1);
  assert.equal(v.total.slow, 80);
  assert.equal(v.mongo[0].plan, '');
  assert.deepEqual([v.redisState, v.spikeState, v.mongoState], ['rows', 'rows', 'rows']);
});

test('BL-1120: empty lists say why: nothing slow, not recorded, or not readable', () => {
  assert.equal(m.readRows(answer({})).redisState, 'none');
  assert.equal(m.readRows(answer({}, { groups: [{ group: 'redis', read: 0 }] })).redisState, 'notRecorded');
  const v = m.readRows(answer({}, { groups: [], notRead: ['mongo'] }));
  assert.deepEqual([v.redisState, v.mongoState], ['notRecorded', 'notRead']);
});

test('BL-1120: an answer with no rows is not an empty list, and a cut read is said', () => {
  assert.equal(m.readRows({ groups: [] }), null);
  assert.equal(m.readRows(answer({}, { coveredFrom: '2026-10-20T08:30:00Z' })).incomplete, true);
  assert.equal(m.readRows(answer({}, { read: { dropped: ['a'] } })).incomplete, true);
  assert.equal(m.readRows(answer({})).incomplete, false);
  assert.equal(m.msWords(1840), '1.8 s');
  assert.equal(m.msWords(42.5), '43 ms');
});
