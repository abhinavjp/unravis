// Any From/To range: typed stamps, the parts a long range is read in, and joining the answers. The parity fixture is the real
// handler's answers for one recording, read once and in three parts (TestBlackboxSeriesPartsFixture writes it).
const test = require('node:test');
const assert = require('node:assert/strict');
const { loadTypeScript } = require('./helpers/loadTs.cjs');
const r = loadTypeScript('src/lib/blackboxRange.ts');
const s = loadTypeScript('src/lib/blackboxSeries.ts');
const fixture = require('./fixtures/blackbox-range-parts.json');

const HOUR = 3_600_000, DAY = 24 * HOUR;
const NOW = Date.parse('2026-12-22T18:00:00Z');

test('From and To are read in the chosen zone; a future To stops at now', () => {
  assert.deepEqual(r.parseRange('2026-12-21T04:00', '2026-12-21T05:00', 'Asia/Dubai', NOW), { startMs: Date.parse('2026-12-21T00:00:00Z'), endMs: Date.parse('2026-12-21T01:00:00Z') });
  assert.equal(r.parseRange('2026-12-21T04:00', '2027-01-01T00:00', 'UTC', NOW).endMs, NOW);
  assert.equal(r.parseRange('', '2026-12-21T05:00', 'UTC', NOW).error, 'missing');
  assert.equal(r.parseRange('2026-13-01T00:00', '2026-12-21T05:00', 'UTC', NOW).error, 'invalid');
  assert.equal(r.parseRange('1969-12-31T00:00', '2026-12-21T05:00', 'UTC', NOW).error, 'invalid');
  assert.equal(r.parseRange('2026-12-21T05:00', '2026-12-21T05:00', 'UTC', NOW).error, 'order');
  assert.equal(r.parseRange('2027-01-01T00:00', '2027-01-02T00:00', 'UTC', NOW).error, 'future');
});

test('a long range is read newest first in parts of a day or less on one grid, over the saved part only', () => {
  const oldestMs = NOW - 8 * DAY, newestMs = NOW - 1000;
  const p = r.planRange(NOW - 365 * DAY, NOW, 15, 600, { oldestMs, newestMs });
  assert.equal(p.fromMs, NOW - 365 * DAY);
  assert.ok(p.chunks.length >= 8 && p.chunks.length <= 10, String(p.chunks.length));
  assert.equal(p.chunks[0].endMs, NOW);
  p.chunks.forEach((c, i) => {
    assert.ok(c.endMs - c.startMs <= r.CHUNK_MS);
    assert.equal(c.endMs - c.startMs, c.points * p.bucketSeconds * 1000);
    if (i) assert.equal(c.endMs, p.chunks[i - 1].startMs);
  });
  const oldest = p.chunks[p.chunks.length - 1];
  assert.ok(oldest.startMs <= oldestMs && oldest.startMs > oldestMs - p.bucketSeconds * 1000);
});

test('a range of a day or less stays one request, as before', () => {
  const p = r.planRange(NOW - 6 * HOUR, NOW, 15, 600);
  const a = s.alignedRequest(NOW - 6 * HOUR, NOW, 15, 600);
  assert.deepEqual(p.chunks, [{ startMs: a.startMs, endMs: a.endMs, points: a.points }]);
});

test('a part one read could not hold is split on the grid into newer and older halves', () => {
  const c = { startMs: 0, endMs: 5 * 60_000, points: 5 };
  assert.deepEqual(r.splitChunk(c), [{ startMs: 2 * 60_000, endMs: 5 * 60_000, points: 3 }, { startMs: 0, endMs: 2 * 60_000, points: 2 }]);
  assert.equal(r.splitChunk({ startMs: 0, endMs: 60_000, points: 1 }), null);
  assert.equal(r.chunkCutShort(c, { coveredFrom: new Date(60_000).toISOString() }), true);
  assert.equal(r.chunkCutShort(c, { coveredFrom: new Date(0).toISOString() }), false);
});

const loaded = () => fixture.parts.map((p) => ({ chunk: { startMs: p.startMs, endMs: p.endMs, points: p.points }, answer: s.readSeriesAnswer(p.answer) }));

test('the parts joined are the single read: lines, gaps across the part edges, counts and processes', () => {
  const one = s.readSeriesAnswer(fixture.single);
  const got = r.mergeAnswers(loaded());
  assert.equal(got.samples, one.samples);
  assert.equal(got.bucketSeconds, one.bucketSeconds);
  assert.equal(got.first, one.first);
  assert.equal(got.last, one.last);
  assert.equal(Date.parse(got.coveredFrom), Date.parse(one.coveredFrom));
  const at = (gaps) => gaps.map((g) => [Date.parse(g.from), Date.parse(g.to), g.seconds]);
  assert.ok(one.gaps.length >= 1, 'the recording has a hole');
  assert.deepEqual(at(got.gaps), at(one.gaps));
  const byKey = (a) => Object.fromEntries(a.lines.map((l) => [l.key, l.points]));
  const want = byKey(one), have = byKey(got);
  assert.deepEqual(Object.keys(have).sort(), Object.keys(want).sort());
  for (const [key, points] of Object.entries(want)) {
    // The first reading of a part has no earlier one to make a network rate from.
    if (/net(In|Out)Bps/.test(key)) continue;
    assert.deepEqual(have[key], points, key);
  }
  assert.deepEqual(got.processes.map((p) => [p.name, p.peakCpuPct, p.cpu.length]), one.processes.map((p) => [p.name, p.peakCpuPct, p.cpu.length]));
  assert.deepEqual(got.groups, one.groups);
  assert.deepEqual(got.eventIds, one.eventIds);
});

test('parts join in any order, and a part not loaded is never turned into a gap', () => {
  const [newest, , oldest] = loaded();
  const got = r.mergeAnswers([oldest, newest]);
  assert.equal(Date.parse(got.coveredFrom), newest.chunk.startMs);
  const bare = (p) => ({ ...p, answer: { ...p.answer, gaps: [] } });
  assert.deepEqual(r.mergeAnswers([bare(oldest), bare(newest)]).gaps, [], 'no gap is made across the unread middle');
  assert.equal(r.mergeAnswers([]), null);
  assert.equal(r.mergeAnswers([newest, { ...oldest, answer: { ...oldest.answer, bucketSeconds: 1 } }]), null);
});

test('two parts: target states add up by kind, name and state, and unread parts are joined', () => {
  const [newest, , oldest] = loaded();
  const state = (name, samples, word = 'ambiguous') => ({ kind: 'appPool', name, state: word, samples });
  const cover = (unread) => [{ group: 'iis', read: 2, missing: 0, slow: 0, busy: 0, ...(unread ? { unread } : {}) }];
  const part = (p, targetStates, unread) => ({ ...p, answer: { ...p.answer, targetStates, groups: cover(unread) } });
  const got = r.mergeAnswers([part(oldest, [state('A', 3), state('B', 1, 'not-running')], ['cpu']), part(newest, [state('A', 2)], ['cpu', 'queue'])]);
  assert.deepEqual(got.targetStates, [state('A', 5), state('B', 1, 'not-running')]);
  assert.deepEqual(got.groups[0].unread.slice().sort(), ['cpu', 'queue']);
  assert.equal(got.groups[0].read, 4);
});

test('BL-1008f two parts: the not-applying readings add up, whichever part carries them', () => {
  const [newest, , oldest] = loaded();
  const svc = (absent) => [{ group: 'services', read: 0, missing: 0, slow: 0, busy: 0, partial: 0, ...(absent === undefined ? {} : { absent }) }];
  const part = (p, absent) => ({ ...p, answer: { ...p.answer, groups: svc(absent) } });
  assert.equal(r.mergeAnswers([part(oldest, 2880), part(newest, 2880)]).groups[0].absent, 5760);
  assert.equal(r.mergeAnswers([part(oldest, undefined), part(newest, 2880)]).groups[0].absent, 2880, 'an oldest part from an older recorder');
  assert.equal(r.mergeAnswers([part(oldest, 2880), part(newest, undefined)]).groups[0].absent, 2880);
  assert.equal(r.mergeAnswers([part(oldest, undefined), part(newest, undefined)]).groups[0].absent, undefined, 'never made up as 0');
});

test('the coverage strip names what is recorded, what is not and what is not loaded', () => {
  const { coverageSegments } = r;
  const got = coverageSegments(0, 100, 60, 20, [{ from: new Date(70).toISOString(), to: new Date(80).toISOString() }]);
  assert.deepEqual(got.map((s) => [s.kind, s.startMs, s.endMs]), [['none', 0, 20], ['unloaded', 20, 60], ['saved', 60, 70], ['none', 70, 80], ['saved', 80, 100]]);
});
