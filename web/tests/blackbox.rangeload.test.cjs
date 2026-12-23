// The part-by-part loader of a long Blackbox range: newest first, halving a part that did not fit, stop, fail and carry on.
const test = require('node:test');
const assert = require('node:assert/strict');
const { loadTypeScript } = require('./helpers/loadTs.cjs');
const { createRangeLoad } = loadTypeScript('src/lib/blackboxRangeLoad.ts');

const MIN = 60_000;
const chunk = (from, to) => ({ startMs: from * MIN, endMs: to * MIN, points: to - from });
const plan = { fromMs: 0, toMs: 6 * MIN, bucketSeconds: 60, chunks: [chunk(4, 6), chunk(2, 4), chunk(0, 2)] };
const answer = (c, more = {}) => ({
  start: new Date(c.startMs).toISOString(), end: new Date(c.endMs).toISOString(), bucketSeconds: 60, intervalSeconds: 15, samples: 1,
  lines: [], processes: [], eventIds: [], groups: [], gaps: [], markers: [], dumps: [], truncated: false,
  read: { files: 1, samples: 1, torn: 0, dropped: null, missing: null }, ...more
});

test('every part is read newest first and reported as it arrives', async () => {
  const asked = [], seen = [];
  const load = createRangeLoad(plan, async (c) => { asked.push(c.startMs / MIN); return answer(c); }, (s) => seen.push([s.status, s.answer?.samples ?? 0]));
  await load.run();
  assert.deepEqual(asked, [4, 2, 0]);
  assert.deepEqual(seen.at(-1), ['done', 3]);
  assert.equal(load.state().progress, 1);
});

test('a part that did not fit one read is read again in halves', async () => {
  const asked = [];
  const load = createRangeLoad(plan, async (c) => {
    asked.push([c.startMs / MIN, c.endMs / MIN]);
    return answer(c, c.endMs - c.startMs > MIN && c.startMs === 4 * MIN ? { coveredFrom: new Date(5 * MIN).toISOString() } : {});
  }, () => {});
  await load.run();
  assert.deepEqual(asked.slice(0, 3), [[4, 6], [5, 6], [4, 5]]);
  assert.equal(load.state().status, 'done');
});

test('a failed part keeps what was loaded, and run() reads only the rest', async () => {
  let fail = true;
  const asked = [];
  const load = createRangeLoad(plan, async (c) => {
    asked.push(c.startMs / MIN);
    if (fail && c.startMs === 2 * MIN) throw new Error('nope');
    return answer(c);
  }, () => {});
  await load.run();
  assert.equal(load.state().status, 'failed');
  assert.equal(load.state().error.message, 'nope');
  assert.equal(load.state().answer.samples, 1);
  fail = false;
  await load.run();
  assert.deepEqual(asked, [4, 2, 2, 0]);
  assert.equal(load.state().answer.samples, 3);
});

test('stop drops the read in flight and keeps the loaded parts', async () => {
  let release;
  const load = createRangeLoad(plan, (c) => c.startMs === 4 * MIN ? Promise.resolve(answer(c)) : new Promise((r) => { release = () => r(answer(c)); }), () => {});
  const running = load.run();
  await new Promise((r) => setImmediate(r));
  load.stop();
  assert.equal(load.state().status, 'stopped');
  release();
  await running;
  assert.equal(load.state().status, 'stopped');
  assert.equal(load.state().answer.samples, 1);
  assert.ok(Math.abs(load.state().progress - 1 / 3) < 0.01);
});

test('parts older than the oldest saved reading are not asked for', async () => {
  const asked = [];
  const load = createRangeLoad(plan, async (c) => { asked.push(c.startMs / MIN); return answer(c, { oldestSaved: new Date(3 * MIN).toISOString() }); }, () => {});
  await load.run();
  assert.deepEqual(asked, [4, 2]);
  assert.equal(load.state().status, 'done');
});
