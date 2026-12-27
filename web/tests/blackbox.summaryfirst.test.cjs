// Summary first in the Blackbox charts (BL-1009 P-18): the stored per-minute summary is asked before the full read of a long
// range, never beside it; it is dropped when it is slow, empty or stopped; and it is only ever the lines.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');
const { createRangeLoad } = loadTypeScript('src/lib/blackboxRangeLoad.ts');
const sf = loadTypeScript('src/lib/blackboxSummaryFirst.ts');
const { BBC_TEXT } = loadTypeScript('src/lib/copy/blackboxChartsCopy.ts');
const { lintCopy } = loadTypeScript('src/lib/copy/copylint.ts');

const H = 3_600_000;
const T0 = Date.parse('2026-11-18T00:00:00Z');
const iso = (ms) => new Date(ms).toISOString();
const chunk = (from, to) => ({ startMs: T0 + from * H, endMs: T0 + to * H, points: (to - from) * 4 });
// A 3-day range read in three parts of a day, newest first, 15-minute points.
const plan = { fromMs: T0, toMs: T0 + 72 * H, bucketSeconds: 900, chunks: [chunk(48, 72), chunk(24, 48), chunk(0, 24)] };
const line = (key, pts) => ({ key, group: 'host', label: key, unit: 'pct', points: pts });
const full = (c, more = {}) => ({
  start: iso(c.startMs), end: iso(c.endMs), bucketSeconds: 900, intervalSeconds: 15, samples: 10,
  lines: [line('cpu', [[c.startMs, 50, 40, 60, 45, 55], [c.endMs - 900_000, 52, 41, 61, 46, 56]])],
  processes: [{ name: 'w3wp', peakCpuPct: 9, cpu: [[c.startMs, 9, 9, 9]], workingSet: [], privateBytes: [] }],
  eventIds: [], groups: [{ group: 'iis', read: 10, missing: 0, slow: 0, busy: 0 }], gaps: [], markers: [], dumps: [], truncated: false,
  read: { files: 24, samples: 10, torn: 0, dropped: null, missing: null }, ...more
});
// The summary answer of the server: lines and gaps only, an hour apart here.
const summary = (fromH = 0, more = {}) => ({
  start: iso(T0), end: iso(T0 + 72 * H), bucketSeconds: 3600, intervalSeconds: 15, samples: 100, coveredFrom: iso(T0 + fromH * H),
  lines: [line('cpu', Array.from({ length: 72 - fromH }, (_, i) => [T0 + (fromH + i) * H, 30, 20, 40])), line('mem', [[T0 + 60 * H, 70, 70, 70]])],
  groups: [], processes: [], eventIds: [], dumps: [], markers: [], truncated: false,
  gaps: [{ from: iso(T0 + 10 * H), to: iso(T0 + 11 * H), seconds: 3600, cause: 'late' }, { from: iso(T0 + 50 * H), to: iso(T0 + 51 * H), seconds: 3600, cause: 'late' }],
  read: { files: 0, samples: 0, torn: 0, dropped: null, missing: null },
  resolution: 'minute', resolutionMinutes: 60,
  summary: { source: 'mixed', summaryHours: 70, rawHours: [], notIncluded: ['processes'], busiestProcesses: [], say: '', storedOnly: true }, ...more
});
const tick = () => new Promise((r) => setImmediate(r));

// A load as the charts build it, with a log of what was asked in which order.
function rig({ readSummary, readPart, waitMs } = {}) {
  const log = [], states = [];
  const timers = [];
  let load;
  const told = () => states.push({ status: load.state().status, full: !!load.state().answer, summary: !!load.preview() });
  const inner = createRangeLoad(plan, async (c, signal) => { log.push('full:' + (c.startMs - T0) / H); return (readPart ?? ((x) => full(x)))(c, signal); }, told);
  load = sf.createSummaryFirst(inner, {
    plan, onChange: told, waitMs,
    read: readSummary === null ? null : (signal) => { log.push('summary'); return (readSummary ?? (async () => summary()))(signal); },
    setTimer: (run, ms) => { timers.push({ run, ms }); return timers.length - 1; }, clearTimer: (id) => { timers[id].cleared = true; }
  });
  return { load, log, states, timers };
}

test('a long range asks the stored summary first, a range of 2 hours or less never', () => {
  assert.equal(sf.wantsSummary(plan), true);
  assert.deepEqual(sf.summaryRequest(plan, 1280), { start: iso(T0), end: iso(T0 + 72 * H), width: 1280, resolution: 'auto', storedOnly: true });
  const short = (ms) => ({ fromMs: T0, toMs: T0 + ms, bucketSeconds: 15, chunks: [{ startMs: T0, endMs: T0 + ms, points: 480 }] });
  assert.equal(sf.wantsSummary(short(2 * H)), false, 'exactly 2 hours is read as before');
  assert.equal(sf.wantsSummary(short(H)), false);
  assert.equal(sf.wantsSummary(short(2 * H + 60_000)), true);
  assert.equal(sf.wantsSummary({ fromMs: T0, toMs: T0 + H, bucketSeconds: 15, chunks: [] }), false);
});

test('order: the summary is asked, drawn, and only then the full read starts, newest part first', async () => {
  const { load, log, states } = rig();
  await load.run();
  assert.deepEqual(log, ['summary', 'full:48', 'full:24', 'full:0']);
  // Waiting with nothing, the summary alone, then the full parts with the summary still in hand, then done.
  assert.deepEqual(states[0], { status: 'loading', full: false, summary: false });
  assert.ok(states.some((s) => s.summary && !s.full), 'the summary is told before any full part');
  assert.deepEqual(states.at(-1), { status: 'done', full: true, summary: true });
  assert.equal(load.state().answer.processes.length, 1, 'the final answer is the full one');
});

test('the two reads never run at the same time', async () => {
  let summaryRunning = false, overlap = false;
  const { load } = rig({
    readSummary: async () => { summaryRunning = true; await tick(); await tick(); summaryRunning = false; return summary(); },
    readPart: (c) => { overlap = overlap || summaryRunning; return full(c); }
  });
  await load.run();
  assert.equal(overlap, false);
});

test('a summary that is not quick is given up: its read is dropped, the full read starts, and its late answer changes nothing', async () => {
  let late, signalSeen;
  const { load, log, timers } = rig({ waitMs: 1234, readSummary: (signal) => { signalSeen = signal; return new Promise((r) => { late = () => r(summary()); }); } });
  const running = load.run();
  await tick();
  assert.deepEqual(log, ['summary'], 'the full read waits for the summary');
  assert.equal(timers[0].ms, 1234);
  timers[0].run();
  await running;
  assert.equal(signalSeen.aborted, true, 'the slow summary read was dropped');
  assert.deepEqual(log, ['summary', 'full:48', 'full:24', 'full:0']);
  late();
  await tick();
  assert.equal(load.preview(), null, 'a late summary never arrives');
  assert.equal(load.state().status, 'done');
});

test('no summary: a recorder with no stored summaries, a failed ask, a refusal and a wrong shape all go straight to the full read', async () => {
  const none = summary(70, { summary: { source: 'raw', summaryHours: 0, rawHours: [], limited: true, storedOnly: true } });
  for (const [name, readSummary] of [
    ['no stored hour', async () => none],
    ['under half of the range', async () => summary(40)],
    ['failed', async () => { throw new Error('offline'); }],
    ['not a summary answer', async () => full(plan.chunks[0])],
    ['no points', async () => summary(0, { lines: [line('cpu', [])] })],
    ['nonsense', async () => 'x']
  ]) {
    const { load, log, states } = rig({ readSummary });
    await load.run();
    assert.equal(load.preview(), null, name);
    assert.deepEqual(log, ['summary', 'full:48', 'full:24', 'full:0'], name);
    assert.equal(states.some((s) => s.summary), false, name);
    assert.equal(load.state().status, 'done', name);
  }
  // A range that is not long does not ask at all.
  const { load, log } = rig({ readSummary: null });
  await load.run();
  assert.deepEqual(log, ['full:48', 'full:24', 'full:0']);
});

test('a summary of part of the range says from when, and one that starts at the oldest saved reading is whole', () => {
  const part = sf.readSummaryPreview(summary(20), plan);
  assert.equal(part.fromMs, T0 + 20 * H);
  assert.equal(part.whole, false);
  assert.equal(sf.readSummaryPreview(summary(0), plan).whole, true);
  // Nothing is saved before hour 20: a summary from there holds everything there is.
  const young = sf.readSummaryPreview(summary(20, { oldestSaved: iso(T0 + 20 * H) }), plan);
  assert.equal(young.whole, true);
});

test('cancel: a stop while the summary is asked drops it, tells stopped at once, and nothing of it arrives later', async () => {
  let late, signalSeen;
  const { load, log, states } = rig({ readSummary: (signal) => { signalSeen = signal; return new Promise((r) => { late = () => r(summary()); }); } });
  const running = load.run();
  await tick();
  assert.equal(load.state().status, 'loading');
  load.stop();
  assert.equal(load.state().status, 'stopped', 'stopped at once, as a full load is');
  assert.equal(states.at(-1).status, 'stopped');
  await running;
  assert.equal(signalSeen.aborted, true);
  late();
  await tick();
  assert.equal(load.preview(), null);
  assert.deepEqual(log, ['summary'], 'a stopped load reads nothing more');
  // Carrying on reads every reading; the summary is not asked a second time.
  await load.run();
  assert.deepEqual(log, ['summary', 'full:48', 'full:24', 'full:0']);
  assert.equal(load.state().status, 'done');
});

test('cancel: a stop in the same moment the summary answers still stops, and no read of every reading starts', async () => {
  let answer;
  const { load, log } = rig({ readSummary: () => new Promise((r) => { answer = () => r(summary()); }) });
  const running = load.run();
  await tick();
  // The answer settles first, the stop comes before the load has carried on.
  answer();
  await Promise.resolve();
  load.stop();
  await running;
  assert.deepEqual(log, ['summary']);
  assert.equal(load.state().status, 'stopped');
  assert.equal(load.preview(), null);
});

test('when the summary arrives the load never says it has stopped', async () => {
  const { load, states } = rig();
  await load.run();
  assert.equal(states.some((s) => s.status === 'stopped'), false, 'the screen would drop what it shows');
});

test('cancel: a stop during the full read keeps the loaded parts and the summary before them', async () => {
  let release;
  const { load } = rig({ readPart: (c) => (c.startMs === T0 + 48 * H ? full(c) : new Promise((r) => { release = () => r(full(c)); })) });
  const running = load.run();
  for (let i = 0; i < 6 && !release; i++) await tick();
  assert.ok(release, 'the second part is being read');
  load.stop();
  const st = load.state();
  assert.equal(st.status, 'stopped');
  const view = sf.summaryChart(st.answer, st.status, T0 + 48 * H, load.preview());
  assert.equal(view.stage, 'mixed');
  release();
  await running;
  assert.equal(load.state().status, 'stopped', 'the dropped part does not arrive');
});

test('failure: the full read fails after the summary was drawn, and the summary stays', async () => {
  const { load, states } = rig({ readPart: () => { throw new Error('nope'); } });
  await load.run();
  const st = load.state();
  assert.equal(st.status, 'failed');
  assert.equal(st.answer, null);
  assert.deepEqual(states.at(-1), { status: 'failed', full: false, summary: true });
  const view = sf.summaryChart(st.answer, st.status, NaN, load.preview());
  assert.equal(view.stage, 'summary');
  assert.equal(view.answer.lines[0].points.length, 72);
  // Trying again reads every reading and does not ask the summary again.
  assert.match(BBC_TEXT.summaryOnlyFailed('The recording could not be read.'), /per-minute figures, not every reading\. Every reading could not be loaded: The recording could not be read\./);
});

test('what is drawn: the summary alone, then full points with the summary before them, then the full answer alone', () => {
  const pv = sf.readSummaryPreview(summary(), plan);
  const alone = sf.summaryChart(null, undefined, NaN, pv);
  assert.equal(alone.stage, 'summary');
  assert.equal(alone.answer.processes.length, 0);

  const newest = full(plan.chunks[0]);
  const mixed = sf.summaryChart(newest, 'loading', T0 + 48 * H, pv);
  assert.equal(mixed.stage, 'mixed');
  assert.equal(mixed.fullFromMs, T0 + 48 * H);
  const cpu = mixed.answer.lines.find((l) => l.key === 'cpu');
  assert.equal(cpu.points.length, 48 + 2, 'the 48 summary hours before the loaded day, then its own points');
  assert.ok(cpu.points.every((p, i) => i === 0 || p[0] > cpu.points[i - 1][0]), 'in time order, no point twice');
  assert.equal(cpu.points[47][0], T0 + 47 * H, 'no summary point reaches into the loaded part');
  assert.equal(cpu.points[48].length, 6, 'the loaded part keeps its own points');
  assert.equal(mixed.answer.lines.some((l) => l.key === 'mem'), false, 'a summary line with nothing before the loaded part adds nothing');
  assert.deepEqual(mixed.answer.gaps.map((g) => g.from), [iso(T0 + 10 * H)], 'only the summary gaps before the loaded part');
  assert.equal(mixed.answer.processes, newest.processes, 'everything but the lines and gaps is the full answer');
  assert.equal(mixed.answer.groups, newest.groups);
  assert.equal(newest.lines[0].points.length, 2, 'the full answer itself is not changed');

  // A summary gap that reaches into the loaded part ends where that part starts, so the line still breaks there.
  const across = sf.summaryChart(newest, 'loading', T0 + 50.5 * H, pv);
  assert.deepEqual(across.answer.gaps.map((g) => [g.from, g.to, g.seconds]), [[iso(T0 + 10 * H), iso(T0 + 11 * H), 3600], [iso(T0 + 50 * H), iso(T0 + 50.5 * H), 1800]]);
  // A line only the summary has is drawn before the loaded part.
  const older = sf.summaryChart(newest, 'loading', T0 + 66 * H, pv);
  assert.equal(older.answer.lines.find((l) => l.key === 'mem').points.length, 1);

  assert.equal(sf.summaryChart(newest, 'done', T0, pv), null, 'done: nothing of the summary is left');
  assert.equal(sf.summaryChart(newest, 'loading', T0, pv), null, 'the full read reaches as far back as the summary');
  assert.equal(sf.summaryChart(newest, 'loading', T0 + 48 * H, null), null, 'no summary: the answer as before');
  const part = sf.readSummaryPreview(summary(30), plan);
  assert.equal(sf.summaryChart(newest, 'loading', T0 + 24 * H, part), null, 'a summary that starts later than the loaded part adds nothing');
});

test('the lines drawn from a summary are the person\'s picks, or the usual first lines when the summary has none of them', () => {
  const lines = summary().lines;
  const defaults = (ls) => ls.slice(0, 1).map((l) => l.key);
  assert.deepEqual(sf.summaryKeys(['mem', 'gone'], lines, defaults), ['mem', 'gone']);
  assert.deepEqual(sf.summaryKeys(['gone'], lines, defaults), ['cpu']);
  assert.deepEqual(sf.summaryKeys([], lines, defaults), ['cpu']);
});

test('the words are plain, in the copy file, and the charts wire the summary only into the lines', () => {
  const words = [BBC_TEXT.summaryWhile, BBC_TEXT.summaryWhileFrom('18 Nov 06:00'), BBC_TEXT.summaryBefore, BBC_TEXT.summaryOnlyFailed('x')];
  for (const w of words) {
    assert.match(w, /per-minute/);
    assert.doesNotMatch(w, /roll-?up|resolution|handle|downsampl|aggregat|stored only|raw/i, w);
  }
  assert.deepEqual(lintCopy(words.map((text, id) => ({ id: 'summary' + id, text })), []).filter((f) => f.severity === 'error'), []);
  const src = fs.readFileSync(path.join(__dirname, '..', 'src/components/BlackboxCharts.svelte'), 'utf8');
  assert.match(src, /createSummaryFirst\(createRangeLoad\(/);
  assert.match(src, /role="status" data-bbc-summary=/);
  assert.match(src, /const answer = \$derived\(shown\?\.answer \?\? null\)/, 'the answer every panel reads is still only the full one');
});
