const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// The Blackbox first-run tour: what it remembers (one field in the per-server record), the step tables and their words,
// and the wiring of the components. The pure logic is loaded from TypeScript; the .svelte files are checked as text.

const t = loadTypeScript('src/lib/blackboxTour.ts');
const { TOUR_STEP_COPY, TOUR_TEXT, blackboxTourCopyEntries } = loadTypeScript('src/lib/copy/blackboxTourCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');
const words = (s) => s.trim().split(/\s+/).length;

const START = '2026-11-30T08:12:00Z';
const OTHER = '2026-11-30T09:00:00Z';
const KEY = 'unravis.bbCharts.host-1';
const memory = (init = {}) => {
  const m = new Map(Object.entries(init));
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => { m.set(k, String(v)); }, removeItem: (k) => { m.delete(k); }, m };
};
const throwing = { getItem() { throw new Error('denied'); }, setItem() { throw new Error('denied'); }, removeItem() { throw new Error('denied'); } };
const seenFor = (start) => ({ tourSeen: { recordingStart: start } });

test('the tour opens by itself when the record is new, has another start, or is not usable', () => {
  assert.equal(t.tourSeenDecision(null, START), true, 'no record at all');
  assert.equal(t.tourSeenDecision({}, START), true, 'a record without tourSeen (only chart settings)');
  assert.equal(t.tourSeenDecision({ keys: ['a'], log: true }, START), true);
  assert.equal(t.tourSeenDecision(seenFor(START), START), false, 'seen for this very recording');
  assert.equal(t.tourSeenDecision(seenFor(OTHER), START), true, 'a reset or a new recording has another first reading');
  assert.equal(t.tourSeenDecision(seenFor('2026-11-30T08:12:00.000+00:00'), START), false, 'the same instant written another way');
});

test('without a known first-reading time the tour never opens by itself', () => {
  for (const start of [undefined, null, '', 'not a time', 0, 123, {}, [], 'x'.repeat(200)]) {
    assert.equal(t.tourSeenDecision({}, start), false, String(start));
    assert.equal(t.tourSeenDecision(seenFor(OTHER), start), false, String(start));
  }
});

test('a malformed or hostile record is treated as not seen and never throws', () => {
  const bad = [[], 'seen', 7, true, { tourSeen: 5 }, { tourSeen: 'x' }, { tourSeen: [] }, { tourSeen: {} }, { tourSeen: { recordingStart: 5 } },
    { tourSeen: { recordingStart: null } }, { tourSeen: { recordingStart: 'garbage' } }, { tourSeen: { recordingStart: '' } }, { tourSeen: { recordingStart: 'x'.repeat(100) } },
    { tourSeen: { other: START } }];
  for (const record of bad) assert.equal(t.tourSeenDecision(record, START), true, JSON.stringify(record));
  // A "__proto__" key in stored text is only data: it is an own key of the parsed object, not the prototype, and it grants nothing.
  const proto = JSON.parse('{"__proto__":{"tourSeen":{"recordingStart":"' + START + '"}}}');
  assert.equal(t.tourSeenDecision(proto, START), true);
  const nested = JSON.parse('{"tourSeen":{"__proto__":{"recordingStart":"' + START + '"}}}');
  assert.equal(t.tourSeenDecision(nested, START), true);
  // A value that is only inherited does not count either.
  assert.equal(t.tourSeenDecision(Object.create(seenFor(START)), START), true);
  assert.equal(({}).recordingStart, undefined, 'no prototype was changed');
  assert.equal(t.tourSeenOf(proto), null);
});

test('markTourSeen merges into the latest stored record and keeps the chart settings', () => {
  const store = memory({ [KEY]: JSON.stringify({ keys: ['a', 'b'], log: true, extra: 1 }) });
  assert.equal(t.markTourSeen('host-1', START, store), true);
  assert.deepEqual(JSON.parse(store.m.get(KEY)), { keys: ['a', 'b'], log: true, extra: 1, tourSeen: { recordingStart: START } });
  assert.deepEqual({ ...t.readTourSeen('host-1', store) }, { recordingStart: START });
  assert.equal(t.shouldOpenTour('host-1', START, store), false);
  assert.equal(t.shouldOpenTour('host-1', OTHER, store), true);
  assert.equal(t.shouldOpenTour('host-2', START, store), true, 'a new server has its own record');
  // The record is read again just before every write: settings written in between are kept.
  t.saveChartSettings('host-1', { keys: ['later'], log: false }, store);
  t.markTourSeen('host-1', OTHER, store);
  assert.deepEqual(JSON.parse(store.m.get(KEY)), { keys: ['later'], log: false, extra: 1, tourSeen: { recordingStart: OTHER } });
});

test('markTourSeen works on an empty, damaged or hostile record, and refuses what it must not store', () => {
  for (const raw of [undefined, '', 'not json', '[]', '"x"', '7', 'null', '{"__proto__":{"polluted":true}}']) {
    const store = memory(raw === undefined ? {} : { [KEY]: raw });
    assert.equal(t.markTourSeen('host-1', START, store), true, String(raw));
    const out = JSON.parse(store.m.get(KEY));
    assert.deepEqual(Object.keys(out), ['tourSeen']);
    assert.equal(({}).polluted, undefined);
  }
  const store = memory();
  assert.equal(t.markTourSeen('host-1', undefined, store), false);
  assert.equal(t.markTourSeen('host-1', 'garbage', store), false);
  assert.equal(t.markTourSeen('', START, store), false);
  assert.equal(t.markTourSeen('intro', START, store), false, "the charts intro strip's key is not a server");
  assert.equal(store.m.size, 0);
});

test('a storage that throws is a convenience that fails quietly', () => {
  assert.equal(t.markTourSeen('host-1', START, throwing), false);
  assert.equal(t.clearTourSeen('host-1', throwing), false);
  assert.equal(t.saveChartSettings('host-1', { keys: [], log: false }, throwing), false);
  assert.equal(t.readTourSeen('host-1', throwing), null);
  assert.equal(t.shouldOpenTour('host-1', START, throwing), true, 'it shows again next time');
  assert.equal(t.markTourSeen('host-1', START, {}), false, 'a storage object without the methods');
});

test('clearTourSeen removes only the seen mark', () => {
  const store = memory({ [KEY]: JSON.stringify({ keys: ['a'], log: true, ...seenFor(START) }) });
  assert.equal(t.clearTourSeen('host-1', store), true);
  assert.deepEqual(JSON.parse(store.m.get(KEY)), { keys: ['a'], log: true });
  assert.equal(t.shouldOpenTour('host-1', START, store), true, 'after a reset it shows again');
  const only = memory({ [KEY]: JSON.stringify(seenFor(START)) });
  t.clearTourSeen('host-1', only);
  assert.equal(only.m.has(KEY), false, 'an empty record is removed');
  const nothing = memory({ [KEY]: 'not json at all' });
  t.clearTourSeen('host-1', nothing);
  assert.equal(nothing.m.get(KEY), 'not json at all', 'a record without a seen mark is left alone');
  assert.equal(t.clearTourSeen('', store), false);
});

test('the chart settings writer keeps tourSeen, and the seen mark keeps the settings', () => {
  const raw = JSON.stringify({ keys: ['a'], log: false, ...seenFor(START) });
  assert.deepEqual(JSON.parse(t.mergeChartSettings(raw, { keys: ['b', 'c'], log: true })), { keys: ['b', 'c'], log: true, tourSeen: { recordingStart: START } });
  assert.deepEqual(JSON.parse(t.mergeChartSettings(null, { keys: [], log: false })), { keys: [], log: false });
  assert.deepEqual(JSON.parse(t.mergeChartSettings('{"__proto__":{"x":1},"tourSeen":{"recordingStart":"' + START + '"}}', { keys: [], log: false })), { keys: [], log: false, tourSeen: { recordingStart: START } });
  const store = memory({ [KEY]: raw });
  assert.equal(t.saveChartSettings('host-1', { keys: ['z'], log: true }, store), true);
  assert.deepEqual(JSON.parse(store.m.get(KEY)), { keys: ['z'], log: true, tourSeen: { recordingStart: START } });
  assert.equal(t.saveChartSettings('intro', { keys: [], log: false }, store), false);
});

test('the open count lets Esc handlers elsewhere stand back while the tour is open', () => {
  assert.equal(t.tourIsOpen(), false);
  const a = t.tourOpened(), b = t.tourOpened();
  assert.equal(t.tourIsOpen(), true);
  a(); a();
  assert.equal(t.tourIsOpen(), true, 'one release counts once');
  b();
  assert.equal(t.tourIsOpen(), false);
});

test('the step tables have the approved counts, words and order', () => {
  assert.equal(t.HAPPENED_STEPS.length, 3);
  assert.equal(t.FULL_STEPS.length, 8);
  assert.deepEqual(t.HAPPENED_STEPS.map((s) => s.id), ['happened-notes', 'normal-gaps', 'held-example']);
  assert.deepEqual(t.FULL_STEPS.map((s) => s.id), ['blackbox-button', 'server-card', 'recording-status', 'charts', 'happened-notes', 'normal-gaps', 'held-example', 'end']);
  assert.deepEqual(t.FULL_STEPS.map((s) => s.title), ['Meet Blackbox', 'Find your server', 'Check recording status', 'Read the charts', 'See what happened', 'Spot normal gaps', 'Why readings are held back', 'That is it']);
  assert.equal(t.FULL_STEPS[7].body, 'That is it. We will close these panels. Press Start the tutorial any time to see this again.');
  assert.equal(t.FULL_STEPS[7].target, '[data-tour="tutorial-happened"]');
  assert.deepEqual(t.FULL_STEPS.map((s) => s.layer), ['header', 'panel', 'status', 'charts', 'happened', 'happened', 'happened', 'happened']);
  for (const s of [...t.FULL_STEPS, t.END_NO_CHARTS_STEP]) {
    assert.ok(words(s.title) <= 5, s.id + ' title');
    assert.ok(words(s.body) <= 25, s.id + ' body is ' + words(s.body) + ' words');
    assert.match(s.target, t.TOUR_TARGET, s.id);
  }
  for (const [id, c] of Object.entries(TOUR_STEP_COPY)) { assert.ok(words(c.title) <= 5, id); assert.ok(words(c.body) <= 25, id); }
  assert.deepEqual(t.HAPPENED_STEPS.map((s) => !!s.optional), [false, true, true]);
});

test('with no chart to open the full path keeps what exists and says so in plain words', () => {
  assert.equal(t.fullStepsFor(true).length, 8);
  const short = t.fullStepsFor(false);
  assert.deepEqual(short.map((s) => s.id), ['blackbox-button', 'server-card', 'recording-status', 'end-no-charts']);
  assert.match(short[3].body, /No server has a recording to chart yet/);
  assert.ok(!short.some((s) => s.layer === 'charts' || s.layer === 'happened'));
});

test('the step filter leaves out an optional step whose target is missing', () => {
  const present = (names) => (sel) => names.some((n) => sel === '[data-tour="' + n + '"]');
  assert.deepEqual(t.filterSteps(t.HAPPENED_STEPS, present(['happened-notes', 'normal-gaps', 'held-example'])).map((s) => s.id), ['happened-notes', 'normal-gaps', 'held-example']);
  assert.deepEqual(t.filterSteps(t.HAPPENED_STEPS, present(['happened-notes', 'normal-gaps'])).map((s) => s.id), ['happened-notes', 'normal-gaps'], 'no held-back note: no row step');
  assert.deepEqual(t.filterSteps(t.HAPPENED_STEPS, present(['happened-notes', 'held-example'])).map((s) => s.id), ['happened-notes', 'held-example'], 'no by-design disclosure');
  assert.deepEqual(t.filterSteps(t.HAPPENED_STEPS, present([])).map((s) => s.id), ['happened-notes'], 'a step that is not optional stays');
  const odd = [{ id: 'x', title: 'x', body: 'x', target: 'body > *', layer: 'happened' }];
  assert.deepEqual(t.filterSteps(odd, () => true), [], 'a selector not of the table shape is never used');
});

test('every new string passes the copy lint, with no double spaces and no jargon words', () => {
  const entries = blackboxTourCopyEntries();
  assert.ok(entries.length >= 25);
  assert.equal(TOUR_TEXT.skip, 'Skip tour');
  assert.match(TOUR_TEXT.skipHint, /Esc/);
  assert.equal(TOUR_TEXT.start, 'Start the tutorial');
  assert.equal(TOUR_TEXT.startScreen, 'Start the tutorial: this screen');
  assert.deepEqual(lintScreenStrings(entries, []), []);
  for (const e of entries) {
    assert.ok(!/\s{2,}/.test(e.text) && e.text === e.text.trim(), e.id);
    assert.doesNotMatch(e.text, /\b(sample|samples|probe|collector|agent|throttl\w*)\b/i, e.id + ' uses a code word');
  }
});

test('the shared Tour component: plain text only, top layer, keys, no timers, listeners removed', () => {
  const v = read('src/components/Tour.svelte');
  assert.doesNotMatch(v, /\{@html|innerHTML|setInterval|setTimeout|MutationObserver|IntersectionObserver/);
  // One ResizeObserver is allowed: it only re-places the ring when the target changes size (a chart that is still drawing), and it is disconnected on every step and on close.
  assert.match(v, /watcher\?\.disconnect\(\)/);
  assert.match(v, /popover="manual"/);
  assert.match(v, /dialog:modal/, 'it moves inside an open modal dialog, which makes the rest of the page unreachable');
  assert.match(v, /aria-live="polite"/);
  assert.match(v, /title=\{T\.skipHint\}/);
  assert.match(v, /key === 'Escape'/);
  assert.match(v, /key === 'ArrowRight'/);
  assert.match(v, /key === 'ArrowLeft'/);
  assert.match(v, /@media \(prefers-reduced-motion: no-preference\)/);
  assert.match(v, /@media \(max-width: 600px\) \{\s*\.tour-btn \{ min-height: 44px/);
  for (const ev of ['keydown', 'resize', 'scroll']) {
    assert.equal((v.match(new RegExp("addEventListener\\('" + ev + "'", 'g')) || []).length, 1, ev + ' added once');
    assert.equal((v.match(new RegExp("removeEventListener\\('" + ev + "'", 'g')) || []).length, 1, ev + ' removed once');
  }
  assert.match(v, /cancelAnimationFrame/);
  assert.doesNotMatch(v, /localStorage|markTourSeen/, 'the tour changes no state; the host saves the seen mark');
});

test('the components are wired as the spec says', () => {
  const charts = read('src/components/BlackboxCharts.svelte');
  assert.match(charts, /saveChartSettings\(item\.id, \{ keys, log \}\)/);
  assert.doesNotMatch(charts, /localStorage\.setItem\(STORE/);
  for (const name of ['happened-notes', 'normal-gaps', 'held-example', 'tutorial-happened', 'charts']) assert.match(charts, new RegExp('data-tour="' + name + '"|\'' + name + '\''), name);
  assert.match(charts, /!tourIsOpen\(\)/, 'Esc closes the tour first');
  assert.match(charts, /markTourSeen\(item\.id, facts\.firstSample\)/);
  assert.match(charts, /function endTour\(seen: boolean\)/);
  assert.match(charts, /onLater=\{\(\) => endTour\(false\)\}/, 'Esc does not save');
  assert.match(charts, /\.bbc-tutorial \{ min-height: 44px; \}/);
  const remove = read('src/components/BlackboxRemove.svelte');
  assert.equal((remove.match(/clearTourSeen\(item\.id\)/g) || []).length, 2, 'after forget and after a delete of the recordings');
  assert.ok(remove.indexOf('blackboxApi.forget(item.id)') < remove.indexOf('clearTourSeen(item.id); // a reset'), 'only after the call succeeded');
  assert.ok(remove.indexOf('await blackboxApi.remove(deleting, typed)') < remove.indexOf('if (deleting) clearTourSeen'), 'only after the call succeeded');
  const panel = read('src/components/BlackboxPanel.svelte');
  assert.match(panel, /data-tour="tutorial-panel"/);
  assert.match(panel, /startFullTour\(e\.currentTarget\)/);
  assert.match(panel, /if \(run\?\.openedPanel\) onClose\(\)/, 'it closes the panel only when the tour opened it');
  const cards = read('src/components/BlackboxStatusOverview.svelte');
  assert.match(panel, /startFullTour\(e\.currentTarget, connectStepOf\(item\) !== null\)/);
  assert.match(cards, /data-tour="recording-status"/);
  assert.match(read('src/components/AppHeader.svelte'), /data-tour="blackbox-button"/);
  const run = read('src/lib/blackboxTourRun.svelte.ts');
  assert.match(run, /openSidePanel\('blackbox'\)/);
  assert.doesNotMatch(run, /setTimeout|setInterval|addEventListener/);
});
