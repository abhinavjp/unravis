const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The contract between the importer and the lanes. internal/importer/bbsource/testdata/lane-names.json holds each
// (metric, unit) the Blackbox importer writes for Redis and Mongo (a Go test regenerates it with -update). A lane that
// names a metric must name one that exists, and say the unit the importer writes.
const L = loadTypeScript('src/lib/tracing/bbLanes.ts');
const written = JSON.parse(fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'bbsource', 'testdata', 'lane-names.json'), 'utf8'));
const unitOf = new Map(written.map((w) => [w.metric, w.unit]));

const laneMetric = (l) => {
  const m = /(?:^|;)attr\.metric=([^;]+)/.exec(l.sel || '');
  return m ? m[1] : '';
};
const metricLanes = L.LANES.filter((l) => laneMetric(l));

// Figures the importer writes that no lane shows. A new importer figure fails the test until it is shown by a lane or added
// here on purpose.
const NOT_SHOWN = [
  'aof_rewrite_in_progress', 'evicted_keys', 'expired_keys', 'keyspace_hits', 'keyspace_hits_per_sec', 'keyspace_misses',
  'keyspace_misses_per_sec', 'latest_fork_usec', 'maxmemory', 'rdb_bgsave_in_progress', 'rejected_connections',
  'total_connections_received', 'total_connections_received_per_sec', 'used_memory_peak', 'used_memory_rss',
  'aof_rewrite_in_progress',
  'mongo.activeReaders', 'mongo.activeWriters', 'mongo.asserts', 'mongo.cacheBytes', 'mongo.cacheDirtyBytes',
  'mongo.cacheMaxBytes', 'mongo.connAvailable', 'mongo.electionCount', 'mongo.longestMs', 'mongo.memResidentBytes',
  'mongo.memVirtualBytes', 'mongo.memberPingMs', 'mongo.memberState', 'mongo.myState', 'mongo.netInBytesPerSec',
  'mongo.netOutBytesPerSec', 'mongo.pageFaultsPerSec', 'mongo.profileLevel', 'mongo.serverStatusMs', 'mongo.slowCount',
  'mongo.slowMaxMs', 'mongo.ticketsReadAvail', 'mongo.ticketsReadOut', 'mongo.ticketsWriteAvail', 'mongo.ticketsWriteOut',
];

test('the file of importer names is not empty and gives each metric one unit', () => {
  assert.ok(written.length > 40);
  assert.equal(unitOf.size, written.length, 'a metric is listed in two units');
  for (const w of written) assert.ok(w.metric && w.unit, JSON.stringify(w));
});

test('every lane that names a metric names one the importer writes, in the unit the lane says', () => {
  for (const l of metricLanes) {
    const m = laneMetric(l);
    assert.ok(unitOf.has(m), `${l.id}: the importer does not write ${m}`);
    assert.ok(l.wire, `${l.id}: the lane says no wire unit for ${m}`);
    assert.equal(l.wire, unitOf.get(m), `${l.id}: ${m} is written in ${unitOf.get(m)}, the lane expects ${l.wire}`);
  }
});

test('every importer figure is on a lane or on the explicit not-shown list', () => {
  const shown = new Set(metricLanes.map(laneMetric));
  const allowed = new Set(NOT_SHOWN);
  const hidden = written.map((w) => w.metric).filter((m) => !shown.has(m));
  console.log('importer figures no lane shows (' + hidden.length + '): ' + hidden.join(', '));
  const undecided = hidden.filter((m) => !allowed.has(m));
  assert.deepEqual(undecided, [], 'a new importer figure: show it on a lane or add it to NOT_SHOWN');
  const gone = NOT_SHOWN.filter((m) => !unitOf.has(m));
  assert.deepEqual(gone, [], 'NOT_SHOWN names a figure the importer no longer writes');
});
