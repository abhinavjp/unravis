const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const L = loadTypeScript('src/lib/tracing/bbLanes.ts');
const { BBL_TEXT, BBL_LANE_TEXT } = loadTypeScript('src/lib/copy/bbLanesCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const mongoSrc = () => fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'bbsource', 'mongo.go'), 'utf8');
const redisSrc = () => fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'redis', 'commands.go'), 'utf8');
const sqlSrc = () => fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'bbsource', 'groups.go'), 'utf8');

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

test('running totals have no lane; their rates do, off by default, in per-sec', () => {
  const metrics = L.LANES.map((l) => (/attr\.metric=([^;]+)/.exec(l.sel) || [])[1]);
  for (const k of ['mongo.asserts', 'evicted_keys', 'rejected_connections', 'expired_keys', 'keyspace_hits', 'keyspace_hits_per_sec', 'keyspace_misses_per_sec', 'total_connections_received_per_sec']) assert.equal(metrics.includes(k), false, k);
  for (const [id, k] of [['rev', 'evicted_keys_per_sec'], ['rrj', 'rejected_connections_per_sec'], ['rex', 'expired_keys_per_sec'], ['masr', 'mongo.asserts_per_sec']]) {
    const def = L.laneById(id);
    assert.ok(def, id);
    assert.equal(def.sel.endsWith('attr.metric=' + k), true, id);
    assert.equal(def.unit, 'perSec', id);
    assert.equal(def.wire, 'per-sec', id);
    assert.equal(def.on, undefined, id);
    assert.ok(BBL_LANE_TEXT[id].name && BBL_LANE_TEXT[id].what, id);
  }
});

test('a service-state event picks a fixed sentence from its service and state; an unknown word keeps the generic one', () => {
  const src = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'bbsource', 'servicestate.go'), 'utf8');
  const words = (name) => [...new RegExp(name + ' += fixedWords\\(([^)]*)\\)').exec(src)[1].matchAll(/"([^"]+)"/g)].map((m) => m[1]);
  const entries = [];
  for (const [service, name] of [['redis', 'redisStateWords'], ['mongo', 'mongoStateWords']]) {
    const list = words(name);
    assert.ok(list.length >= 6, service);
    for (const state of list) {
      const text = L.eventText('service-state', { service, state });
      assert.ok(text !== '' && text !== BBL_TEXT.evServiceState, service + ' ' + state);
      assert.equal(text.toLowerCase().includes(state), false, 'the raw word shows: ' + state);
      entries.push({ id: 'st.' + service + '.' + state, text });
    }
  }
  assert.deepEqual(lintScreenStrings(entries, deck.terms), []);
  for (const attrs of [{ service: 'redis', state: 'brand-new' }, { service: 'mongo', state: 'unknown' }, { service: 'sql', state: 'ok' }, { service: 'redis' }, { state: 'down' }, {}, undefined, { service: 'redis', state: 'constructor' }]) {
    assert.equal(L.eventText('service-state', attrs), BBL_TEXT.evServiceState, JSON.stringify(attrs));
  }
  assert.equal(L.eventText('service-state'), BBL_TEXT.evServiceState);
  assert.equal(L.eventText('deadlock', { service: 'redis', state: 'down' }), BBL_TEXT.evDeadlock);
});

test('the events reader keeps the evidence id and the string attributes, and drops other values', async () => {
  const rows = [
    { kind: 'service-state', start: '2026-01-01T00:00:02Z', end: '2026-01-01T00:00:02Z', evidenceId: 'ev-1', attrs: { service: 'redis', state: 'down', n: 5, o: { a: 1 }, nul: null } },
    { kind: 'deadlock', start: '2026-01-01T00:00:01Z', evidenceId: 7, attrs: [1, 2] },
    { kind: 'start', start: '2026-01-01T00:00:03Z', attrs: { n: 1 } }
  ];
  const api = loadTypeScript('src/lib/tracing/bbLanesApi.ts', {
    '../cases': { casePath: (id, p) => '/' + id + p, fetchSeries: async () => ({}), json: async (r) => r, listImports: async () => [], send: async () => ({ events: rows }) },
    '../resource': {}
  });
  const { events } = await api.fetchBbEvents('c', 0, 10);
  assert.deepEqual(events.map((e) => e.kind), ['deadlock', 'service-state', 'start']);
  assert.deepEqual(events[1].attrs, { service: 'redis', state: 'down' });
  assert.equal(events[1].evidenceId, 'ev-1');
  assert.equal('attrs' in events[0] || 'evidenceId' in events[0], false);
  assert.equal('attrs' in events[2], false);
});

test('every new event kind has a sentence that passes the copy lint, and the timeline asks the server for it', () => {
  const src = fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'bbsource', 'mongo.go'), 'utf8') + redisSrc() + fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'sqlserver', 'xe.go'), 'utf8');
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
  assert.ok(fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'importer', 'bbsource', 'servicestate.go'), 'utf8').includes('KindServiceState = "service-state"'));
  assert.ok(L.EVENT_KINDS.includes('service-state'));
  assert.equal(L.eventText('service-state'), BBL_TEXT.evServiceState);
  assert.deepEqual(lintScreenStrings([{ id: 'ev.service-state', text: L.eventText('service-state') }], deck.terms), []);
  // An unknown kind stays unmarked.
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
  assert.equal(BBL_TEXT.unitChanged, 'Not drawn: its unit changed during this window, so the figures cannot share one scale. Choose a shorter window to see it.');
  assert.equal(L.scaleLine(L.laneView(def, undefined)), BBL_TEXT.noData);
});

test('the new lane units are written in words', () => {
  assert.equal(L.formatLaneValue('ratio', 1.5), '1.50');
  assert.equal(L.formatLaneValue('pctCore', 42), '42 % of one core');
});
