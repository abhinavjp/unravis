const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { createRequire } = require('node:module');
const test = require('node:test');
const ts = require('typescript');

// GAP-09: the suspect verdict rules also live in Go (internal/tracingview/suspects.go), behind POST /api/cases/{id}/suspects, so the command line, the AI
// tools and Code mode read the same verdicts as the screen. This test runs a set of made-up tracing answers (dates in 2001, no real data) through the
// screen's own rules and compares them with internal/tracingview/testdata/suspects-golden.json, which the Go test runs through the Go rules. The two
// copies cannot drift apart without one of the two tests failing. To rewrite the golden file after a deliberate change to the rules:
//   SUSPECTS_GOLDEN_UPDATE=1 node --test web/tests/timelineE.suspectsParity.test.cjs   (then run: go test ./internal/tracingview)

const root = path.resolve(__dirname, '..');
const goldenFile = path.join(root, '..', 'internal', 'tracingview', 'testdata', 'suspects-golden.json');
const loaded = new Map();
function loadTypeScript(relativePath) {
  const filename = path.join(root, relativePath);
  if (loaded.has(filename)) return loaded.get(filename).exports;
  const source = fs.readFileSync(filename, 'utf8');
  const output = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true } }).outputText;
  const module = { exports: {} };
  loaded.set(filename, module);
  const nodeRequire = createRequire(filename);
  const load = (request) => /^\.\.?\//.test(request) && fs.existsSync(path.join(path.dirname(filename), request + '.ts'))
    ? loadTypeScript(path.relative(root, path.join(path.dirname(filename), request + '.ts')))
    : nodeRequire(request);
  new Function('require', 'module', 'exports', output)(load, module, module.exports);
  return module.exports;
}
const { parseTracing } = loadTypeScript('src/lib/tracing/model.ts');
const { evaluateSuspects, suspectsView, anyLaneRead } = loadTypeScript('src/lib/tracing/suspects.ts');

const START = Date.parse('2001-03-04T10:00:00Z');
const BAR = 300;
const iso = (ms) => new Date(ms).toISOString();
const windowOf = (bars = 12, over = {}) => ({ start: iso(START), end: iso(START + bars * BAR * 1000), axisStart: iso(START), axisEnd: iso(START + bars * BAR * 1000), bucketSeconds: BAR, buckets: bars, ...over });

// A lane as the route sends it: every field the route always writes, and the optional ones only when given.
function lane(key, counts, extra = {}, timing = null, bucketOver = null) {
  return {
    key, label: key, state: 'events', origin: key === 'audit' ? 'live' : 'case', asOf: iso(START), complete: true, truncated: false, reasonCode: '', reason: '',
    scanned: 0, consistency: 'stored-as-of', sources: [], hidden: 0,
    buckets: counts.map((count, i) => ({
      start: iso(START + i * BAR * 1000), count, ...(timing ? timing(i, count) : {}), complete: true, ...(bucketOver ? bucketOver(i) : {})
    })),
    ...extra
  };
}
const answer = (lanes, bars = 12, win = {}) => ({ caseId: 'aaaaaaaaaaaaaaaaaaaaaaaaab', asOf: iso(START), window: windowOf(bars, win), lanes, sources: [], warnings: [], truncated: false, mixedConsistency: false, allLanesStored: false });
const step = (n, before, after) => Array.from({ length: n }, (_, i) => (i < n / 2 ? before : after));
const flat = (n, v) => Array.from({ length: n }, () => v);
const times = (before, after, field = 'p95Ms') => (i, count) => ({ timedCount: count, [field]: i < 6 ? before : after });
const both = (b50, a50, b95, a95) => (i, count) => ({ timedCount: count, p50Ms: i < 6 ? b50 : a50, p95Ms: i < 6 ? b95 : a95 });
const empty = (key, state, extra = {}) => lane(key, [], { state, ...extra });

const cases = [];
const add = (name, response) => cases.push({ name, raw: response });

add('steady everywhere', answer([lane('audit', flat(12, 20)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('audit count rises twofold', answer([lane('audit', step(12, 20, 50)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('audit count rises from nothing', answer([lane('audit', step(12, 0, 30)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('rise begins before the midpoint', answer([lane('audit', [10, 10, 10, 10, 30, 30, 30, 30, 30, 30, 30, 30]), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('a single spike is dated at its own bar', answer([lane('audit', [10, 10, 10, 10, 10, 10, 10, 10, 60, 10, 60, 60]), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('exactly 1.5 times counts', answer([lane('audit', step(12, 20, 30)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('just under 1.5 times', answer([lane('audit', step(12, 20, 29)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('too few events', answer([lane('audit', step(12, 1, 2)), lane('sql', flat(12, 1)), lane('iis', flat(12, 1))]));
add('too few bars', answer([lane('audit', [30, 40, 50]), lane('sql', [30, 40, 50]), lane('iis', [30, 40, 50])], 3));
add('only the audit lane is in the answer', answer([lane('audit', step(12, 20, 50))]));
add('no lanes at all', answer([]));
add('no file for the database and the web server', answer([lane('audit', step(12, 20, 50)), empty('sql', 'no-data'), empty('iis', 'no-data')]));
add('files never imported and set aside', answer([lane('audit', step(12, 20, 50)), empty('sql', 'no-data', { reasonCode: 'not-imported', reason: 'The files for this lane were never imported.' }), empty('iis', 'no-data', { reasonCode: 'import-skipped', reason: 'Set aside.' })]));
add('file left out by the source cap', answer([lane('audit', step(12, 20, 50)), empty('sql', 'no-data', { reasonCode: 'capped', reason: 'Left out by the cap.' }), lane('iis', flat(12, 40))]));
add('audit has no source', answer([empty('audit', 'no-data', { reason: 'No audit source was read.' }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('a lane switched off for its time zone', answer([lane('audit', step(12, 20, 50)), lane('sql', flat(12, 5)), lane('iis', [], { state: 'clock-unchecked', disabled: 'time-zone', reason: 'Confirm the time zone of the file.' })]));
add('a switched off lane with no sentence', answer([lane('audit', flat(12, 20)), lane('sql', [], { state: 'clock-unchecked', disabled: 'time-zone' }), lane('iis', flat(12, 40))]));
add('lanes out of range and none seen', answer([lane('audit', step(12, 20, 50)), empty('sql', 'out-of-range'), empty('iis', 'none-seen')]));
add('out of range with its own sentence', answer([lane('audit', flat(12, 20)), empty('sql', 'out-of-range', { reason: 'Files cover 1 Mar to 2 Mar.' }), empty('iis', 'none-seen', { reason: 'Nothing was seen.' })]));
add('only none-seen lanes', answer([empty('audit', 'none-seen'), empty('sql', 'none-seen'), empty('iis', 'none-seen')]));
add('nothing could be read', answer([empty('audit', 'no-data'), empty('sql', 'no-data'), empty('iis', 'no-data')]));
add('the audit read timed out', answer([lane('audit', step(12, 20, 50), { state: 'incomplete', reasonCode: 'timeout', reason: 'timed out' }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('the audit would not read a broad window', answer([lane('audit', [], { state: 'incomplete', reasonCode: 'broad-scan' }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('row cap and read error', answer([lane('audit', [], { state: 'incomplete', reasonCode: 'rowcap' }), lane('sql', [], { state: 'incomplete', reasonCode: 'error' }), lane('iis', [], { state: 'incomplete', reason: 'The route said this.' })]));
add('incomplete with no sentence', answer([lane('audit', [], { state: 'incomplete' }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('events lane cut short by a time limit', answer([lane('audit', step(12, 20, 50), { reasonCode: 'timeout' }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('a state the screen does not know', answer([lane('audit', step(12, 20, 50), { state: 'surprising' }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('a chunked read that stopped early', answer([lane('audit', step(12, 20, 50), { chunksTotal: 4, chunksRead: 2, readThrough: iso(START + 6 * BAR * 1000) }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('a chunked read that read nothing', answer([lane('audit', step(12, 20, 50), { chunksTotal: 3, chunksRead: 0 }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('a chunked read that finished', answer([lane('audit', step(12, 20, 50), { chunksTotal: 3, chunksRead: 3 }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('read through the middle with complete cells', answer([lane('audit', step(12, 20, 50), { readThrough: iso(START + 9 * BAR * 1000) }), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('a bucket the route marked incomplete', answer([lane('audit', step(12, 20, 50), {}, null, (i) => (i === 7 ? { complete: false } : {})), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('slow end and median both rise', answer([lane('audit', flat(12, 20), {}, both(100, 300, 400, 1200)), lane('sql', flat(12, 20), {}, (i, c) => ({ avgMs: i < 6 ? 80 : 240, timedCount: c })), lane('iis', flat(12, 40), {}, times(300, 900))]));
add('slow end rises and the median holds', answer([lane('audit', flat(12, 20), {}, both(100, 105, 400, 1200)), lane('sql', flat(12, 20), {}, (i, c) => ({ avgMs: i < 6 ? 80 : 240, timedCount: c })), lane('iis', flat(12, 40), {}, times(300, 900))]));
add('the database held', answer([lane('audit', flat(12, 20), {}, both(100, 300, 400, 1200)), lane('sql', flat(12, 20), {}, (i, c) => ({ avgMs: 100, timedCount: c })), lane('iis', flat(12, 40), {}, times(300, 900))]));
add('the web server held', answer([lane('audit', flat(12, 20), {}, both(100, 300, 400, 1200)), lane('sql', flat(12, 20), {}, (i, c) => ({ avgMs: i < 6 ? 80 : 240, timedCount: c })), lane('iis', flat(12, 40), {}, times(300, 310))]));
add('call times from zero', answer([lane('audit', flat(12, 20), {}, both(0, 0, 0, 500)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('call times flat at zero', answer([lane('audit', flat(12, 20), {}, both(0, 0, 0, 0)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('too few timed requests', answer([lane('audit', flat(12, 20), {}, (i) => ({ timedCount: i === 3 ? 4 : 0, p95Ms: 100 })), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('timed requests in too few bars', answer([lane('audit', flat(12, 20), {}, (i) => (i < 3 ? { timedCount: 20, p95Ms: 100 + i } : {})), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('timed count missing falls back to the count', answer([lane('audit', flat(12, 20), {}, (i) => ({ p95Ms: i < 6 ? 200 : 700, p50Ms: 90 })), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('call times of a second and more', answer([lane('audit', flat(12, 20), {}, both(1000, 1000, 1125, 12345)), lane('sql', flat(12, 20), {}, (i, c) => ({ avgMs: i < 6 ? 999.5 : 100000, timedCount: c })), lane('iis', flat(12, 40), {}, times(1234567, 5000000))]));
add('call times with odd halves', answer([lane('audit', flat(12, 20), {}, (i) => ({ timedCount: 10 + i, p95Ms: i < 5 ? 150.4 : 450.6, p50Ms: 50 + i })), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('a negative and a missing time', answer([lane('audit', flat(12, 20), {}, (i) => (i % 2 ? { timedCount: 20, p95Ms: -5 } : { timedCount: 20 })), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('the audit share of web requests fell', answer([lane('audit', step(12, 40, 12)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('the audit share of web requests held', answer([lane('audit', step(12, 40, 38)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('the audit share at the edge of a fall', answer([lane('audit', step(12, 40, 28)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('no web requests in a half', answer([lane('audit', step(12, 40, 12)), lane('sql', flat(12, 5)), lane('iis', step(12, 40, 0))]));
add('the database counts only', answer([lane('audit', flat(12, 20)), lane('sql', step(12, 4, 20)), lane('iis', flat(12, 40))]));
add('a window inside a wider axis', answer([lane('audit', [0, ...step(10, 20, 60), 0], {}, null), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))], 12, { start: iso(START + BAR * 1000), end: iso(START + 11 * BAR * 1000) }));
add('a window that does not start on a bar', answer([lane('audit', step(12, 20, 60)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))], 12, { start: iso(START + 60 * 1000), end: iso(START + 12 * BAR * 1000 - 60 * 1000) }));
add('an axis that ends where it starts', answer([lane('audit', step(12, 20, 50))], 12, { axisEnd: iso(START) }));
add('an axis of more than 2000 bars', answer([lane('audit', step(12, 20, 50))], 12, { axisEnd: iso(START + 2500 * BAR * 1000) }));
add('buckets outside the axis are ignored', answer([lane('audit', [...step(12, 20, 50), 99, 99]), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('two buckets in one cell are summed', (() => { const l = lane('audit', step(12, 20, 50)); l.buckets = l.buckets.flatMap((b) => [{ ...b, count: b.count - 5 }, { ...b, count: 5 }]); return answer([l, lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]); })());
add('a lane listed twice', answer([lane('audit', step(12, 20, 50)), lane('audit', flat(12, 20)), lane('sql', flat(12, 5)), lane('iis', flat(12, 40))]));
add('the clock reading with only unreadable lanes', answer([lane('audit', [], { state: 'incomplete' }), empty('sql', 'no-data'), empty('iis', 'out-of-range')]));
add('events state with no counts at all', answer([lane('audit', flat(12, 0)), lane('sql', flat(12, 0)), lane('iis', flat(12, 0))]));
add('large counts', answer([lane('audit', step(12, 1234, 98765)), lane('sql', step(12, 3, 4)), lane('iis', step(12, 999999, 1000001))]));

// A deterministic spread of messy answers, so a rule that only differs on an awkward number is still caught.
let seed = 20010304;
const rand = () => { seed = (seed * 1103515245 + 12345) & 0x7fffffff; return seed / 0x7fffffff; };
const pick = (list) => list[Math.floor(rand() * list.length)];
for (let k = 0; k < 5; k++) {
  const bars = pick([4, 5, 7, 12, 13, 24]);
  const make = (key) => {
    const kind = pick(['flat', 'rise', 'fall', 'noisy', 'noisy', 'rise']);
    const base = Math.floor(rand() * 40) + 1;
    const counts = Array.from({ length: bars }, (_, i) => {
      const half = i < bars / 2;
      const scale = kind === 'rise' ? (half ? 1 : 1 + rand() * 3) : kind === 'fall' ? (half ? 1 : rand()) : kind === 'noisy' ? 0.5 + rand() * 1.5 : 1;
      return Math.round(base * scale);
    });
    const withTimes = rand() < 0.7;
    const tm = withTimes ? (i, c) => ({ ...(rand() < 0.8 ? { timedCount: Math.ceil(c) } : {}), p50Ms: Math.round(rand() * 400 * 10) / 10, p95Ms: Math.round(rand() * 3000 * 10) / 10, ...(key === 'sql' && rand() < 0.5 ? { avgMs: Math.round(rand() * 900 * 10) / 10 } : {}) }) : null;
    const extra = {};
    const roll = rand();
    if (roll < 0.06) extra.state = 'no-data';
    else if (roll < 0.1) extra.state = 'incomplete';
    else if (roll < 0.14) { extra.state = 'clock-unchecked'; extra.disabled = 'time-zone'; }
    else if (roll < 0.18) extra.state = 'out-of-range';
    else if (roll < 0.2) extra.state = 'none-seen';
    else if (roll < 0.24) { extra.chunksTotal = 4; extra.chunksRead = Math.floor(rand() * 4); extra.readThrough = iso(START + Math.floor(rand() * bars) * BAR * 1000); }
    if (rand() < 0.05) extra.reasonCode = pick(['timeout', 'rowcap', 'error', 'broad-scan']);
    return lane(key, counts, extra, tm, rand() < 0.08 ? (i) => (i === 1 ? { complete: false } : {}) : null);
  };
  const lanes = ['audit', 'sql', 'iis'].filter(() => rand() < 0.9).map(make);
  add('generated ' + k, answer(lanes, bars));
}

const json = (value) => JSON.parse(JSON.stringify(value));
// What the golden file keeps of one verdict: the sentences that depend on the data. The fixed text of the catalogue (titles, checks, signal labels) is kept once
// in `catalogue`, because it is the same for every answer.
const verdictOf = (s) => ({ id: s.id, colour: s.colour, result: s.result, why: s.why, evidence: s.evidence.map((e) => ({ role: e.role, value: e.value, why: e.why })), momentSlot: s.momentSlot, momentLane: s.momentLane, momentWhat: s.momentWhat, order: s.order });
const fixedOf = (s) => ({ id: s.id, group: s.group, title: s.title, check: s.check, overturn: s.overturn, needs: s.needs, signals: s.evidence.map((e) => [e.signal, e.role]) });
const ids = (list) => list.map((s) => s.id);
const viewOf = (v) => ({ total: v.total, counts: v.counts, pinned: ids(v.pinned), shown: ids(v.shown), green: ids(v.green), more: v.more, anyRanked: v.anyRanked });
const expectedOf = (raw) => {
  const response = parseTracing(JSON.parse(JSON.stringify(raw)));
  const list = evaluateSuspects(response);
  return { suspects: list.map(verdictOf), view: viewOf(suspectsView(list, false)), viewAll: viewOf(suspectsView(list, true)), anyLaneRead: anyLaneRead(response) };
};
const fixedAll = (raw) => evaluateSuspects(parseTracing(JSON.parse(JSON.stringify(raw)))).map(fixedOf);

test('the Go suspect rules and the screen rules agree on every case in the golden file', () => {
  const catalogue = fixedAll(cases[0].raw);
  for (const c of cases) assert.deepEqual(fixedAll(c.raw), catalogue, c.name + ': the fixed text of the catalogue changed between answers');
  // The same sentences and times come back in almost every case, so the file keeps each long string of the answers and the verdicts once, in `texts`, and the cases name it as "~<number>".
  const texts = [];
  const seen = new Map();
  const intern = (value) => {
    if (typeof value === 'string') {
      assert.ok(!value.startsWith('~'), 'a verdict string starts with the marker of the golden file: ' + value);
      if (value.length < 16) return value;
      if (!seen.has(value)) { seen.set(value, texts.length); texts.push(value); }
      return '~' + seen.get(value);
    }
    if (Array.isArray(value)) return value.map(intern);
    if (value && typeof value === 'object') return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, intern(v)]));
    return value;
  };
  // A verdict that reads the same in many cases is kept once, in `verdicts`, and a case lists the numbers of its verdicts in catalogue order.
  const verdicts = [];
  const verdictAt = new Map();
  const shrink = (expected) => ({ ...expected, suspects: expected.suspects.map((v) => {
    const key = JSON.stringify(v);
    if (!verdictAt.has(key)) { verdictAt.set(key, verdicts.length); verdicts.push(intern(v)); }
    return verdictAt.get(key);
  }) });
  const made = { note: 'Made by web/tests/timelineE.suspectsParity.test.cjs from the screen rules (web/src/lib/tracing/suspects.ts). Do not edit by hand. A case lists the numbers of its verdicts (entries of verdicts); a string written as "~<number>" is an entry of texts.', catalogue, cases: cases.map((c) => ({ name: c.name, raw: intern(c.raw), expected: shrink(expectedOf(c.raw)) })), verdicts, texts };
  if (process.env.SUSPECTS_GOLDEN_UPDATE === '1') {
    fs.mkdirSync(path.dirname(goldenFile), { recursive: true });
    fs.writeFileSync(goldenFile, JSON.stringify(made) + '\n');
    return;
  }
  const have = JSON.parse(fs.readFileSync(goldenFile, 'utf8'));
  assert.deepEqual(JSON.parse(JSON.stringify(made)), have, 'the screen rules and the golden file differ: run with SUSPECTS_GOLDEN_UPDATE=1, read the diff, and run go test ./internal/tracingview');
});

test('the golden cases reach every colour, every reading and every sentence the rules can say', () => {
  const all = cases.map((c) => expectedOf(c.raw).suspects).flat();
  for (const colour of ['green', 'orange', 'grey']) assert.ok(all.some((s) => s.colour === colour), 'no case reaches ' + colour);
  assert.ok(all.some((s) => s.momentSlot !== null && s.momentWhat === 'time'), 'no case dates a rise in call time');
  assert.ok(all.some((s) => s.momentSlot !== null && s.momentWhat === 'count'), 'no case dates a rise in count');
  const whys = new Set(all.flatMap((s) => s.evidence.map((e) => e.why.replace(/[0-9.,]+/g, '#'))));
  assert.ok(whys.size >= 40, 'only ' + whys.size + ' different sentences are reached');
});
