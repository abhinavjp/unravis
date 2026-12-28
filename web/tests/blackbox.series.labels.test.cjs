const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The plain label layer of the "What happened" charts for Redis and MongoDB. The server draws the lines from every numeric field;
// these tests make sure each field the recorder writes has a plain name, a group title and the unit the server gives it.
const { seriesName, seriesTitle, seriesUnit, GROUP_TITLES, GROUP_ORDER } = loadTypeScript('src/lib/blackboxSeries.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const read = (p) => fs.readFileSync(path.join(__dirname, '..', '..', p), 'utf8');

// The numeric fields of the Mongo blocks, read from the json tags of the recorder's own parse types.
function mongoFields(struct) {
  const src = read('internal/bbmongo/parse.go');
  const body = new RegExp('type ' + struct + ' struct \\{([\\s\\S]*?)\\n\\}').exec(src)[1];
  return [...body.matchAll(/\*float64\s+`json:"(\w+)/g)].map((m) => m[1]);
}
const redisFields = () => [.../var InfoNumbers = \[\]string\{([\s\S]*?)\n\}/.exec(read('internal/bbredis/parse.go'))[1].matchAll(/"(\w+)"/g)].map((m) => m[1]);

test('the Redis and MongoDB groups have plain titles', () => {
  assert.equal(GROUP_TITLES.redis, 'Redis');
  assert.equal(GROUP_TITLES.mongo, 'MongoDB');
  assert.equal(GROUP_TITLES.mongoOps, 'MongoDB: slow work');
  for (const g of ['redis', 'mongo', 'mongoOps']) assert.ok(GROUP_ORDER.includes(g), g);
  assert.equal(seriesTitle('mongo.cache.cacheUsedPct'), 'MongoDB cache full: cache');
});

test('every Mongo figure the recorder writes has a plain name, not its raw field', () => {
  const keys = [
    ...mongoFields('Status').map((f) => 'mongo.status.' + f),
    ...mongoFields('Cache').map((f) => 'mongo.cache.' + f),
    ...mongoFields('Repl').map((f) => 'mongo.repl.' + f),
    ...mongoFields('Member').map((f) => 'mongo.repl.members.' + f),
    'mongo.serverStatusMs', 'mongoOps.ops', 'mongoOps.longestMs', 'mongoOps.profileLevel', 'mongoOps.slowCount', 'mongoOps.slowMaxMs'
  ];
  assert.ok(keys.length >= 35, 'the field lists were read: ' + keys.length);
  for (const k of keys) {
    const n = seriesName(k);
    assert.notEqual(n.name, k.split('.').pop(), k + ' still shows its raw field name');
    assert.ok(n.group === 'mongo' || n.group === 'mongoOps', k);
  }
});

test('every Redis figure has a plain name', () => {
  const fields = redisFields();
  assert.ok(fields.length >= 25);
  for (const f of fields) {
    const n = seriesName('redis.numbers.' + f);
    assert.notEqual(n.name, f, f);
    assert.equal(n.group, 'redis');
  }
});

test('the named Mongo labels read as the plan says', () => {
  const name = (k) => seriesName(k).name;
  assert.equal(name('mongo.status.connCurrent'), 'MongoDB connections used');
  assert.equal(name('mongo.cache.cacheUsedPct'), 'MongoDB cache full');
  assert.equal(name('mongo.repl.members.lagSec'), 'Replica lag');
  assert.equal(name('mongo.cache.ticketsReadAvail'), 'Read slots free');
  assert.equal(name('mongo.status.queueReaders'), 'Reads waiting');
});

test('units pass through as the server gives them, an unknown one is a count', () => {
  assert.equal(seriesUnit('mongo.cache.cacheUsedPct', 'pct'), 'pct');
  assert.equal(seriesUnit('mongo.repl.members.lagSec', 'sec'), 'sec');
  assert.equal(seriesUnit('mongo.status.queryPerSec', 'perSec'), 'perSec');
  assert.equal(seriesUnit('mongo.status.netInBytesPerSec', 'bytesPerSec'), 'bytesPerSec');
  assert.equal(seriesUnit('mongo.status.memResidentBytes', 'bytes'), 'bytes');
  assert.equal(seriesUnit('mongoOps.longestMs', 'ms'), 'ms');
  assert.equal(seriesUnit('mongo.status.connCurrent', 'weird'), 'count');
});

test('the new labels and titles pass the copy lint', () => {
  const src = read('web/src/lib/blackboxSeries.ts');
  const names = [GROUP_TITLES.redis, GROUP_TITLES.mongo, GROUP_TITLES.mongoOps, ...[...src.matchAll(/(?:^|[ ,])(\w+): '([^']+)'/gm)].map((m) => m[2])]
    .filter((t, i, a) => a.indexOf(t) === i);
  const mine = names.filter((t) => /Mongo|Redis|Replica|slots|Reads|Writes/.test(t));
  assert.ok(mine.length > 40);
  assert.deepEqual(lintScreenStrings(mine.map((text, i) => ({ id: 'series.' + i, text })), []), []);
});

test('BL-1362: figures seen as raw names on a real recording have plain names', () => {
  assert.equal(seriesTitle('volumes.C.f'), 'Free space: drive C');
  assert.equal(seriesTitle('facts.dns.count'), 'DNS settings (number of entries)');
  for (const k of ['memCommitLimit', 'procExits', 'diskCpu.cpu.perfPct']) assert.notEqual(seriesName(k).name, k.split('.').pop(), k);
  assert.equal(GROUP_TITLES.volumes, 'Drive free space');
  assert.equal(GROUP_TITLES.facts, 'Server details (counts)');
});

test('BL-1363: labels that would print over each other are left out', () => {
  const { spreadLabels } = loadTypeScript('src/lib/blackboxSeries.ts');
  assert.deepEqual(spreadLabels([50, 0, 55, 100], 10), [true, true, false, true]);
});

test('BL-1376: busiest core and time sync figures have plain names', () => {
  assert.equal(seriesName('diskCpu.cpu.maxCorePct').name, 'Busiest core: processor time');
  assert.deepEqual([seriesName('diskCpu.timeSync.offsetUs').name, seriesName('diskCpu.timeSync.offsetUs').where], ['Clock offset from the time source', '']);
});

test('BL-1376: watched targets, unnamed web queues and disks have plain names', () => {
  assert.equal(seriesName('proc10.svc:EmailSvc.cpuPct').where, 'service EmailSvc');
  assert.equal(seriesName('proc10.pool:DefaultAppPool.cpuPct').where, 'app pool DefaultAppPool');
  assert.equal(seriesName('http.---1.currentQueueSize').where, 'unnamed queue 1');
  assert.equal(seriesName('diskCpu.0 C: D:.readMs').where, 'disk 0 (C: D:)');
  assert.equal(seriesName('diskCpu.1.readMs').where, 'disk 1');
  assert.equal(seriesName('diskCpu.C:.readMs').where, 'C:');
  for (const g of ['iisLog', 'extraCounters', 'dumps']) assert.ok(GROUP_TITLES[g], g);
});

test('BL-1376: a shaded stretch is named only where the name fits inside it', () => {
  const { chartLabels } = loadTypeScript('src/lib/blackboxSeries.ts');
  const DAY = 86_400_000;
  // 7 days on a phone (about 270 px of plot): a short stop has no room for its name, a long one has.
  assert.deepEqual(chartLabels([[0, 3_600_000], [2 * DAY, 5 * DAY]], [6 * DAY], 7 * DAY, 270), [false, true, true]);
  // Zoomed to the short stop, its name fits.
  assert.deepEqual(chartLabels([[0, 3_600_000]], [], 7_200_000, 270), [true]);
});
