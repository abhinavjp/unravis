const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-AUD-081: the What happened words of the approved prototype web/prototype/scheduled-cadence.html (recorder-connect.html
// carries the same view), built on the recorder's real notes (GET /api/blackbox/series markers). Hostile and unknown details
// keep the fixed words and never echo the recorded text.
const root = path.join(__dirname, '..');
const read = (p) => fs.readFileSync(path.join(root, p), 'utf8');
const proto = read('prototype/scheduled-cadence.html');
const h = loadTypeScript('src/lib/blackboxHappened.ts');
const { BBC_TEXT } = loadTypeScript('src/lib/copy/blackboxChartsCopy.ts');
const { seriesTitle } = loadTypeScript('src/lib/blackboxSeries.ts');

const base = (extra = {}) => ({
  start: '2026-11-30T08:00:00Z', end: '2026-11-30T12:00:00Z', bucketSeconds: 15, intervalSeconds: 15, samples: 900,
  lines: [], groups: [], processes: [], eventIds: [], dumps: [], gaps: [], markers: [], truncated: false,
  state: { state: 'running', label: 'Running', detail: '', tone: 'good' },
  read: { files: 1, samples: 900, torn: 0, dropped: null, missing: null }, ...extra
});
const mark = (kind, detail, t = '2026-11-30T10:40:00Z') => ({ t, kind, detail });
const one = (m) => h.happenedItems(base({ markers: [m] })).items[0];

test('BL-AUD-081 held back: a known part is titled Held back: <part>, as the prototype does', () => {
  assert.ok(proto.includes("title: 'Held back: ' + PART[g]"));
  const it = one(mark('throttled', 'own-cpu:proc10'));
  assert.equal(it.title, 'Held back: Watched programs’ processor and memory');
  assert.equal(it.detail, h.HELD_REASONS['own-cpu'].why);
  // A known part with a reason this copy does not know: the part is named, the help says why cannot be shown.
  const unknownReason = one(mark('throttled', 'someday:facts'));
  assert.equal(unknownReason.title, 'Reading held back', 'a reason that does not parse names nothing');
});

test('BL-AUD-081 held back: an unknown or hostile note is Reading held back, and says this copy cannot show which or why', () => {
  assert.ok(proto.includes("const TITLE_UNKNOWN = 'Reading held back';"));
  assert.ok(proto.includes("const WHY_UNKNOWN = 'This copy of Unravis cannot show which reading was held back, or why.';"));
  // A known reason for a part this copy has no name for: the part is not named, the reason and its help still are.
  const noPart = one(mark('throttled', 'own-cpu:zzzNew'));
  assert.equal(noPart.title, 'Reading held back');
  assert.equal(noPart.chip, 'recorder at its limit');
  assert.equal(noPart.detail, h.HELD_REASONS['own-cpu'].why);
  for (const detail of ['<img src=x onerror=alert(1)>', 'own-cpu:<img src=x onerror=alert(1)>', 'someday-new-reason:facts', '', 42, null]) {
    const it = one(mark('throttled', detail));
    assert.equal(it.kind, 'held');
    assert.equal(it.title, 'Reading held back', String(detail));
    assert.equal(it.detail, 'This copy of Unravis cannot show which reading was held back, or why.', String(detail));
    assert.ok(!JSON.stringify(it).includes('onerror'), 'markup is not repeated');
  }
});

test('BL-AUD-081 restart: a clean stop note is Clean stop and restart; a crash keeps its own words', () => {
  assert.ok(proto.includes("const TITLE_RESTART = 'Clean stop and restart';"));
  assert.ok(proto.includes("const WHY_RESTART = 'The earlier run had stopped cleanly. Nothing for you to do.';"));
  const clean = one(mark('restart', 'after-stop'));
  assert.equal(clean.kind, 'restart');
  assert.equal(clean.title, 'Clean stop and restart');
  assert.equal(clean.detail, 'The earlier run had stopped cleanly. Nothing for you to do.');
  const crash = one(mark('restart', 'after-crash'));
  assert.equal(crash.title, 'The recorder started again', 'a start after a crash is not called clean');
  assert.equal(crash.detail, 'The earlier run did not stop cleanly (power cut or forced close).');
  const odd = one(mark('restart', '<b>x</b>'));
  assert.equal(odd.title, 'The recorder started again');
  assert.equal(odd.detail, '');
});

test('BL-AUD-081 timeline: a restart mark says Restart at <time>', () => {
  assert.ok(proto.includes("'Restart at ' + hm(m)"));
  assert.ok(!('restartAt' in BBC_TEXT), 'the words are built by restartMark; no unused copy entry');
  assert.equal(BBC_TEXT.restartMark('08:12', 'Clean stop and restart', 'The earlier run had stopped cleanly. Nothing for you to do.'),
    'Restart at 08:12. Clean stop and restart. The earlier run had stopped cleanly. Nothing for you to do.');
  assert.equal(BBC_TEXT.restartMark('08:12', 'The recorder started again', ''), 'Restart at 08:12. The recorder started again', 'no empty part');
  const v = read('src/components/BlackboxCharts.svelte');
  assert.match(v, /class="bbc-mark restart"[^\n]*aria-label=\{T\.restartMark\(whenText\(it\.t\), it\.title, it\.detail\)\}/);
});

test('BL-AUD-081 Windows events and recording health use the prototype words', () => {
  assert.ok(proto.includes("'Look up event IDs in Event Viewer.'"));
  assert.ok(proto.includes("el('summary', 'bbc-h', 'Recording health')"));
  assert.ok(BBC_TEXT.happenedEventsHint.endsWith('Look up event IDs in Event Viewer.'));
  assert.equal(BBC_TEXT.happenedHealth, 'Recording health');
});

test('BL-AUD-081 charts: the network counter is called Network data in, with the Perfmon name', () => {
  assert.ok(proto.includes("name: 'Network data in', perf: 'Bytes Received/sec'"));
  assert.equal(seriesTitle('netInBps'), 'Network data in (Bytes Received/sec)');
  assert.equal(seriesTitle('netOutBps'), 'Network data out (Bytes Sent/sec)');
});
