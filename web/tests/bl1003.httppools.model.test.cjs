const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1003 / BL-AUD-077: the model behind the "Waiting requests per pool" cards in Open charts, over the same series answer the
// doors read. Labels are written the way the server writes them (internal/server/blackbox_series.go, bbQueueLabel).

const m = loadTypeScript('src/lib/blackboxHttpPools.ts');
const { HTTP_POOL_TEXT: T } = loadTypeScript('src/lib/copy/blackboxHttpPoolsCopy.ts');

const T0 = Date.parse('2026-12-08T10:00:00Z');
const B = 60_000;
const pt = (i, v, lo = v, hi = v) => [T0 + i * B, v, lo, hi];
const flat = (v, n = 10) => Array.from({ length: n }, (_, i) => pt(i, v));
const line = (key, label, points, unit = 'count') => ({ key, group: 'http', label, unit, points });
const answer = (lines, extra = {}) => ({
  start: new Date(T0).toISOString(), end: new Date(T0 + 10 * B).toISOString(), bucketSeconds: 60, intervalSeconds: 15, samples: 40,
  last: new Date(T0 + 9 * B).toISOString(), lines, groups: [{ group: 'http', read: 40, missing: 0, slow: 0, busy: 0 }],
  processes: [], eventIds: [], dumps: [], gaps: [], markers: [], read: { files: 1, samples: 40, torn: 0, dropped: [], missing: [] }, ...extra
});
const q = (pool, sites) => 'Requests waiting in queue (pool ' + pool + sites + ')';
const when = (ms) => new Date(ms).toISOString().slice(11, 16);

function demoLike() {
  const orders = [0, 0, 40, 220, 400, 220, 40, 0, 0, 0].map((v, i) => pt(i, v));
  return answer([
    line('http.DefaultAppPool.currentQueueSize', q('DefaultAppPool', ', used by site Default Web Site'), flat(0)),
    line('http.DefaultAppPool.maxQueueItemAge', 'Oldest', [], 'ms'),
    line('http.DefaultAppPool.rejectedRequests', 'Rejected', flat(0)),
    line('http.DefaultAppPool.arrivalRate', 'Arrival', flat(8)),
    line('http.OrdersPool.currentQueueSize', q('OrdersPool', ', used by sites orders.example.com, shop.example.com and api.example.com'), orders),
    line('http.OrdersPool.maxQueueItemAge', 'Oldest', [pt(2, 3), pt(3, 11), pt(4, 20), pt(5, 11), pt(6, 3)], 'ms'),
    line('http.OrdersPool.rejectedRequests', 'Rejected', flat(0)),
    line('http.OrdersPool.arrivalRate', 'Arrival', flat(40)),
    line('http.api.example.com pool.currentQueueSize', q('api.example.com pool', ', used by sites a, b, c and 4 more'), flat(0)),
    line('http.applicationQueueRequests', 'ASP.NET', flat(0)),
    line('http.OrdersPool.poolState', 'App pool state code', flat(3))
  ]);
}

test('BL-AUD-077: pools come from the http keys, busiest first, with the sites the server named; WAS lines are left to the counter list', () => {
  const md = m.httpPoolsModel(demoLike());
  assert.equal(md.present, true);
  assert.deepEqual(md.pools.map((p) => p.name), ['OrdersPool', 'DefaultAppPool', 'api.example.com pool']);
  const orders = md.pools[0];
  assert.deepEqual(orders.sites, ['orders.example.com', 'shop.example.com', 'api.example.com']);
  assert.equal(m.poolWithSites(orders), 'OrdersPool (orders.example.com, shop.example.com, +1 more)');
  assert.equal(m.sitesWords(md.pools[1]), '(Default Web Site)');
  assert.equal(m.sitesWords(md.pools[2]), '(a, b, +5 more)');
  assert.equal(m.sharesQueue(orders), true);
  assert.equal(m.sharesQueue(md.pools[1]), false);
  assert.equal(orders.peak, 400);
  assert.equal(orders.age, 20);
  assert.equal(orders.series.poolState, undefined, 'the WAS pool lines are not queue lines');
  assert.deepEqual(Object.keys(md.machine), ['applicationQueueRequests']);
  assert.equal(md.times.length, 10);
});

test('BL-AUD-077: the status line says who waited, when it ended and how old the oldest was; nothing waited says so', () => {
  const md = m.httpPoolsModel(demoLike());
  const st = m.poolStatus(md, when, 'this time range', T0 + 9 * B);
  assert.equal(st.tone, 'warn');
  assert.equal(st.head, 'OrdersPool (orders.example.com, shop.example.com, +1 more) had up to 400 waiting at 10:04, ended at 10:07.');
  assert.deepEqual(st.lines, ['The oldest waited 20 ms.', T.usually]);
  const quiet = m.httpPoolsModel(answer([line('http.DefaultAppPool.currentQueueSize', q('DefaultAppPool', ''), flat(0))]));
  assert.deepEqual(m.poolStatus(quiet, when, 'the last hour', null), { tone: 'good', head: 'Nothing waited in the last hour.', lines: [] });
});

test('BL-AUD-077: still waiting at the last reading reads "has N waiting now"; turned away comes first and does not claim a count', () => {
  const now = answer([line('http.P.currentQueueSize', q('P', ''), [pt(7, 5), pt(8, 12), pt(9, 9)])]);
  assert.equal(m.poolStatus(m.httpPoolsModel(now), when, 'x', T0 + 9 * B).head, 'P has 9 waiting now (up to 12 at 10:08).');
  const rej = answer([
    line('http.P.currentQueueSize', q('P', ''), [pt(2, 1000), pt(3, 1000)]),
    line('http.P.rejectedRequests', 'Rejected', [pt(2, 0), pt(3, 25)])
  ]);
  const st = m.poolStatus(m.httpPoolsModel(rej), when, 'x', null);
  assert.equal(st.tone, 'bad');
  // Hedged until BL-1003 P-03: a running total would be dated wrongly by "turned requests away at", so the line says when it was
  // first seen above 0, which is true either way.
  assert.equal(st.head, 'P shows requests turned away, first seen at 10:03.');
  assert.deepEqual(st.lines, ['Turned away: count not confirmed yet. Queue reached 1000.']);
  const total = answer([
    line('http.P.currentQueueSize', q('P', ''), [pt(2, 1000), pt(3, 1000), pt(4, 0)]),
    line('http.P.rejectedRequests', 'Rejected', [pt(2, 7), pt(3, 7), pt(4, 9)])
  ]);
  assert.equal(m.poolStatus(m.httpPoolsModel(total), when, 'x', null).head, 'P shows requests turned away, first seen at 10:02.');
});

test('BL-AUD-077: arriving requests are per second; the oldest-age caption says "nothing was waiting" only when nothing waited', () => {
  const a = answer([
    line('http.A.currentQueueSize', q('A', ''), flat(0)),
    line('http.A.arrivalRate', 'Arriving', flat(3)),
    line('http.B.currentQueueSize', q('B', ''), [pt(0, 0), pt(1, 4), pt(2, 0)]),
    line('http.C.currentQueueSize', q('C', ''), [pt(0, 2), pt(1, 2)]),
    line('http.C.maxQueueItemAge', 'Oldest', [pt(0, 80), pt(1, 90)], 'ms')
  ]);
  const md = m.httpPoolsModel(a);
  assert.equal(m.stripUnit(md, 'arrivalRate'), 'perSec');
  assert.equal(m.unitWords(m.stripUnit(md, 'arrivalRate')), 'requests/sec');
  assert.equal(m.poolFieldUnit('arrivalRate', 'perSec'), 'perSec');
  assert.equal(m.poolFieldUnit('rejectedRequests', 'count'), 'count');
  // A never waited and has no age line: named. B waited but has no age line: not "nothing was waiting".
  assert.equal(m.ageGapNote(md, ['A', 'C']), 'No line for A: nothing was waiting.');
  assert.equal(m.ageGapNote(md, ['B', 'C']), null);
  assert.equal(m.ageCaptionHolds(md, ['A']), true);
  assert.equal(m.ageCaptionHolds(md, ['A', 'B']), false);
});

test('BL-AUD-077: busiest five at first, the queueing pools on "Show only queueing pools", and the plain answer', () => {
  const lines = [];
  for (let i = 0; i < 8; i++) lines.push(line('http.Pool' + i + '.currentQueueSize', q('Pool' + i, ''), flat(i < 2 ? 0 : i)));
  const md = m.httpPoolsModel(answer(lines));
  assert.deepEqual(m.firstPools(md), ['Pool7', 'Pool6', 'Pool5', 'Pool4', 'Pool3']);
  const qp = m.queueingPools(md, 'the last hour');
  assert.deepEqual(qp.names, ['Pool7', 'Pool6', 'Pool5', 'Pool4', 'Pool3', 'Pool2']);
  assert.equal(qp.answer, 'Showing 6 queueing pools: Pool7 (7), Pool6 (6), Pool5 (5), Pool4 (4), Pool3 (3), Pool2 (2).');
  const none = m.queueingPools(m.httpPoolsModel(answer([line('http.A.currentQueueSize', q('A', ''), flat(0))])), 'the last hour');
  assert.deepEqual(none, { names: ['A'], answer: 'No pools had waiting requests in the last hour.' });
});

test('BL-AUD-077: a gap is not a zero; flat zero folds; an empty oldest-age line gets the words, not a line at 0', () => {
  const md = m.httpPoolsModel(demoLike());
  const def = md.pools.find((p) => p.name === 'DefaultAppPool');
  assert.equal(m.valueAt(def.series.currentQueueSize, T0 + 3 * B), 0);
  assert.equal(m.valueAt(md.pools[0].series.maxQueueItemAge, T0), null, 'no point is a gap');
  assert.equal(m.flatZero([def.series.currentQueueSize]), true);
  assert.equal(m.flatZero([md.pools[0].series.currentQueueSize]), false);
  assert.equal(m.flatZero([[]]), false);
  assert.equal(m.noReading([def.series.maxQueueItemAge]), true);
  assert.equal(m.ageGapNote(md, ['OrdersPool', 'DefaultAppPool']), 'No line for DefaultAppPool: nothing was waiting.');
  assert.equal(m.ageGapNote(md, ['DefaultAppPool']), null, 'all empty: the caption says it, not the note');
  // The fixture reads one machine line only: a line with no reading is not a 0, so the card must not say all three stayed at 0.
  assert.equal(m.machineAllZero(md), false);
  assert.equal(m.machineState(md), 'unread');
  const full = () => { const x = m.httpPoolsModel(demoLike()); const pts = x.machine.applicationQueueRequests; for (const f of m.HTTP_MACHINE) x.machine[f.f] = pts.map((p) => [...p]); return x; };
  assert.equal(m.machineAllZero(full()), true);
  assert.equal(m.machineState(full()), 'zero');
  const empty = full(); empty.machine.blockedAsyncIORequests = [];
  assert.equal(m.machineState(empty), 'unread', 'an empty line is not a 0 either');
  const up = full(); up.machine.blockedAsyncIORequests[0] = [up.machine.blockedAsyncIORequests[0][0], 3, 3, 3];
  assert.equal(m.machineState(up), 'some');
  const st = m.lineStats(md.pools[0].series.currentQueueSize, T0 + 9 * B);
  assert.deepEqual(st, { last: 0, avg: 92, low: 0, high: 400, highAt: T0 + 4 * B });
});

test('BL-AUD-077: not readable, and no IIS at all, are told apart from an empty window', () => {
  const unread = answer([], { groups: [{ group: 'http', read: 0, missing: 40, slow: 0, busy: 0 }] });
  assert.equal(m.httpPoolsModel(unread).unreadable, true);
  const noIis = answer([], { groups: [{ group: 'http', read: 40, missing: 0, slow: 0, busy: 0 }] });
  assert.equal(m.noIis(noIis, m.httpPoolsModel(noIis)), true);
  const other = answer([], { groups: [{ group: 'tcp', read: 40, missing: 0, slow: 0, busy: 0 }] });
  assert.equal(m.noIis(other, m.httpPoolsModel(other)), false, 'a server whose recorder never asked for the http group is not "no IIS"');
  assert.equal(m.httpPoolsModel(null).present, false);
});

test('BL-AUD-077: the words are the approved prototype words', () => {
  const proto = fs.readFileSync(path.join(__dirname, '..', 'prototype', 'blackbox-charts-iisqueue-PROTOTYPE.html'), 'utf8');
  const words = [T.poolsTitle, T.intro, T.machineTitle, T.machineCap, T.capEmpty, T.showChart, T.hideChart, T.thin, T.showAll, T.rejectedCount, T.multiNote, T.cmd, T.cmdNote, T.noIisTitle, T.noIisText, T.machineZero, T.usually, ...T.help];
  for (const f of [...m.HTTP_FIELDS, ...m.HTTP_MACHINE]) words.push(f.title, f.zeroMsg, f.counter, ...(f.sub ? [f.sub] : []));
  for (const w of words) assert.ok(proto.includes(w), w);
  assert.ok(proto.includes("'Choose pools ('"));
  assert.ok(proto.includes("'Show only queueing pools: '"));
});

test('BL-1003: the machine card says for the ASP.NET line, in every row state, that 0 is normal in Integrated mode', () => {
  const read = (f) => require('node:fs').readFileSync(require('node:path').join(__dirname, '..', f), 'utf8');
  const note = 'For Waiting inside ASP.NET, 0 is normal in Integrated pipeline mode.';
  assert.ok(read('src/lib/copy/blackboxHttpPoolsCopy.ts').includes(note));
  assert.ok(read('prototype/blackbox-charts-iisqueue-PROTOTYPE.html').includes(note));
  assert.match(read('src/components/BlackboxHttpPoolCards.svelte'), /\{T\.machineCap\}<\/p>\s*<p[^>]*>\{T\.machineNote\}<\/p>\s*\{#if machineState/);
});
