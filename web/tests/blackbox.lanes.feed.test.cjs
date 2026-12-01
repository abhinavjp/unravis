const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const L = loadTypeScript('src/lib/tracing/bbLanes.ts');
const { BBL_TEXT, BBL_LANE_TEXT } = loadTypeScript('src/lib/copy/bbLanesCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const importerDir = path.join(__dirname, '..', '..', 'internal', 'importer');
const read = (...p) => fs.readFileSync(path.join(importerDir, ...p), 'utf8');
const mongoSrc = () => read('bbsource', 'mongo.go');
const redisSrc = () => read('redis', 'commands.go');
const sqlSrc = () => read('bbsource', 'groups.go');

const NEW_MONGO = ['mcon', 'mcu', 'mcd', 'mqry', 'mins', 'mupd', 'mdel', 'mgm', 'mcmd', 'mqr', 'mqw', 'mops', 'mlag', 'mhl', 'mup'];
const NEW_REDIS = ['rcn', 'rcs', 'rcu', 'rup', 'rfr'];
const NEW_SQL = ['uc', 'lw', 'comp', 'recomp'];
const NEW = [...NEW_MONGO, ...NEW_REDIS, ...NEW_SQL];
const NEW_KINDS = ['slow-command', 'latency-spike', 'redis-start', 'inflight-op', 'wait'];

test('every added lane exists, has a copy label, and its selector literal is in the importer source', () => {
  for (const id of NEW) {
    const def = L.laneById(id);
    assert.ok(def, id);
    assert.ok(BBL_LANE_TEXT[id] && BBL_LANE_TEXT[id].name && BBL_LANE_TEXT[id].what, id + ' copy');
  }
  for (const id of NEW_MONGO) {
    assert.equal(L.laneById(id).group, 'mongo', id);
    const key = L.laneById(id).sel.match(/attr\.metric=mongo\.([A-Za-z]+)/)[1];
    assert.ok(mongoSrc().includes('"' + key + '"'), id + ': ' + key);
  }
  for (const id of NEW_REDIS) {
    const key = L.laneById(id).sel.match(/attr\.metric=([a-z_]+)/)[1];
    assert.ok(redisSrc().includes('key: "' + key + '"'), id + ': ' + key);
  }
  for (const id of NEW_SQL) {
    const sel = L.laneById(id).sel;
    for (const m of sel.matchAll(/attr\.(object|counter|instance)=([^;]+)/g)) assert.ok(sqlSrc().includes('"' + m[2] + '"'), id + ': ' + m[2]);
  }
  assert.ok(L.GROUPS.some((g) => g.id === 'mongo'));
});

test('the importer unit word of each metric lane is the unit the importer writes for that figure', () => {
  for (const id of [...NEW_MONGO, ...NEW_REDIS]) {
    const def = L.laneById(id);
    const key = def.sel.match(/attr\.metric=(?:mongo\.)?([A-Za-z_]+)/)[1];
    const goKey = key === 'uptimeSec' ? 'mongoUptimeKey' : '"' + key + '"';
    const re = new RegExp('(?:\\{' + goKey + ',\\s*|key: "' + key + '",\\s*unit: |opt\\([^"]*"' + key + '",\\s*)"([a-z-]+)"');
    const m = (mongoSrc() + redisSrc()).match(re);
    assert.ok(m, key);
    assert.equal(def.wire, m[1], id);
  }
});

test('no added lane is on by default', () => {
  for (const id of NEW) assert.equal(L.laneById(id).on, undefined, id);
  assert.deepEqual(L.defaultLaneIds(), ['cpu', 'mem', 'disk', 'blk', 'dl', 'hq', 'wr', 'rmem']);
});

test('figures that are running totals with no rate have no lane', () => {
  const sels = L.LANES.map((l) => l.sel).join('\n');
  for (const k of ['mongo.asserts', 'evicted_keys', 'rejected_connections', 'expired_keys', 'keyspace_hits']) assert.equal(sels.includes(k), false, k);
});

test('every new event kind has a sentence that passes the copy lint, and the timeline asks the server for it', () => {
  const src = read('bbsource', 'mongo.go') + redisSrc() + read('sqlserver', 'xe.go');
  const entries = [];
  for (const k of NEW_KINDS) {
    assert.ok(src.includes('"' + k + '"'), k + ' is written by the importer');
    assert.ok(L.eventText(k) !== '', k);
    assert.ok(L.EVENT_KINDS.includes(k), k);
    entries.push({ id: 'ev.' + k, text: L.eventText(k) });
  }
  assert.deepEqual(lintScreenStrings(entries, deck.terms), []);
});

test('the recorder service-state event has one generic sentence, is asked for, and the importer writes the kind', () => {
  assert.ok(read('bbsource', 'servicestate.go').includes('KindServiceState = "service-state"'));
  assert.ok(L.EVENT_KINDS.includes('service-state'));
  assert.equal(L.eventText('service-state'), BBL_TEXT.evServiceState);
  assert.deepEqual(lintScreenStrings([{ id: 'ev.service-state', text: L.eventText('service-state') }], deck.terms), []);
  // The event's state word does not reach the web (BbEvent has kind, start and end), so an unknown kind stays unmarked.
  assert.equal(L.eventText('service-state-new'), '');
});

test('a lane with an importer unit draws nothing from an answer in another unit, and says so', () => {
  const def = L.laneById('mcd');
  const item = (unit, unitMixed = false) => ({ sel: def.sel, unit, unitMixed, count: 1, points: [{ t: 0, min: 5, mean: 5, max: 5, count: 1 }] });
  const ok = L.laneView(def, item('percent'));
  assert.equal(ok.points.length, 1);
  for (const bad of [item('count'), item('percent', true)]) {
    const v = L.laneView(def, bad);
    assert.deepEqual(v.points, []);
    assert.equal(L.scaleLine(v), BBL_TEXT.unitChanged);
  }
  assert.equal(BBL_TEXT.unitChanged, "This lane's units changed, so it is not drawn.");
  assert.equal(L.scaleLine(L.laneView(def, undefined)), BBL_TEXT.noData);
});

test('the new lane units are written in words', () => {
  assert.equal(L.formatLaneValue('ratio', 1.5), '1.50');
  assert.equal(L.formatLaneValue('pctCore', 42), '42 % of one core');
});
