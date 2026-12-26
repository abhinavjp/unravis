const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1141: the Windows events table of "What happened" shows the source, the time and the meaning of every row, from the
// series answer's eventProviders. The words come from the server's fixed table; the web keeps no copy of it.

const h = loadTypeScript('src/lib/blackboxHappened.ts');
const s = loadTypeScript('src/lib/blackboxSeries.ts');
const r = loadTypeScript('src/lib/blackboxRange.ts');
const { BBC_TEXT: T } = loadTypeScript('src/lib/copy/blackboxChartsCopy.ts');
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8').replace(/\r\n/g, '\n');

const storvsc = { channel: 1, provider: 64, providerName: 'storvsc', providerPlain: 'Storage driver', meaning: 'The storage driver gave up waiting for a disk and reset it: disk reads and writes stalled (often about 30 seconds or more)', eventId: 129, level: 3, count: 2, firstAt: '2026-12-25T14:08:00Z', lastAt: '2026-12-25T14:16:00Z' };
const clock = { channel: 1, provider: 17, providerName: 'Microsoft-Windows-Time-Service', providerPlain: 'Windows clock', meaning: 'The time service could not find a domain time source', eventId: 129, level: 3, count: 1, firstAt: '2026-12-25T14:10:00Z', lastAt: '2026-12-25T14:10:00Z' };

test('BL-1141 review R-01: two entries that differ only in provider are two rows with two keys', () => {
  const { rows, noSource } = h.eventRows([{ channel: 1, eventId: 129, level: 3, count: 3 }], [storvsc, clock]);
  assert.equal(rows.length, 2);
  assert.notEqual(rows[0].id, rows[1].id);
  assert.equal(new Set(rows.map((x) => x.id)).size, rows.length);
  assert.deepEqual(rows.map((x) => [x.sourcePlain, x.sourceName, x.count]), [['Storage driver', 'storvsc', 2], ['Windows clock', 'Microsoft-Windows-Time-Service', 1]]);
  assert.equal(noSource, false);
});

test('BL-1141: an older line beside a newer one of the same event keeps both rows, and the older one says no source', () => {
  const older = { channel: 1, eventId: 41, level: 1, count: 1, firstAt: '2026-12-25T10:00:00Z', lastAt: '2026-12-25T10:00:00Z' };
  const newer = { ...older, provider: 11, providerName: 'Microsoft-Windows-Kernel-Power', meaning: 'Windows restarted without a clean shutdown (crash, power loss or reset)' };
  const { rows, noSource } = h.eventRows([], [older, newer]);
  assert.equal(rows.length, 2);
  assert.notEqual(rows[0].id, rows[1].id);
  const [none, named] = rows[0].source === 'none' ? rows : [rows[1], rows[0]];
  assert.equal(none.source, 'none');
  assert.match(none.meaning, /^Usually means: /);
  assert.equal(named.source, 'named');
  assert.equal(named.meaning, 'Windows restarted without a clean shutdown');
  assert.equal(named.meaningFull, newer.meaning);
  assert.equal(noSource, true);
});

test('BL-1141: the meaning is the server line without its last bracket; a line that only names the source is no meaning', () => {
  const { rows } = h.eventRows([], [
    storvsc,
    { channel: 1, provider: 5, providerName: 'Microsoft-Windows-WAS', eventId: 5186, level: 4, count: 1, meaning: 'Logged by IIS application pool manager (WAS)' },
    { channel: 1, provider: 255, providerLabel: 'source not read', eventId: 129, level: 3, count: 1, meaning: 'The recorder could not read the name of this event\'s source (a current recording, not an older one)' },
    { channel: 1, provider: 254, providerLabel: 'unlisted source', eventId: 129, level: 3, count: 1, meaning: 'Event 129 from a source the recorder does not list, usually a storage driver resetting a disk (its name is not recorded)' },
    { channel: 1, eventId: 9999, level: 3, count: 1 }
  ]);
  const by = (source, id) => rows.find((x) => x.source === source && x.eventId === id);
  assert.equal(by('named', 129).meaning, 'The storage driver gave up waiting for a disk and reset it: disk reads and writes stalled');
  assert.equal(by('named', 5186).meaning, '');
  assert.equal(by('unread', 129).meaning, '');
  assert.equal(by('unlisted', 129).meaning, 'Event 129 from a source the recorder does not list, usually a storage driver resetting a disk');
  assert.equal(by('none', 9999).meaning, '');
  assert.equal(T.eventNoMeaning(9999), 'Unravis has no meaning for this event. Look up 9999 in Event Viewer.');
});

test('BL-1141: first and last time are read, a row without a time has none, and an answer from an older server lists eventIds', () => {
  const { rows } = h.eventRows([], [storvsc, { channel: 2, eventId: 1000, level: 2, count: 1, provider: 6, providerName: 'Application Error', firstAt: 'not a time' }]);
  const st = rows.find((x) => x.eventId === 129);
  assert.equal(st.firstAt, Date.parse('2026-12-25T14:08:00Z'));
  assert.equal(st.lastAt, Date.parse('2026-12-25T14:16:00Z'));
  assert.equal(rows.find((x) => x.eventId === 1000).firstAt, undefined);
  const old = h.eventRows([{ channel: 1, eventId: 7031, level: 2, count: 4 }]);
  assert.equal(old.rows.length, 1);
  assert.equal(old.rows[0].source, 'none');
  assert.equal(old.noSource, false, 'an older server is not an older recorder: no note');
});

test('BL-1141: the series reader keeps only typed fields of eventProviders and leaves the list out when the server sent none', () => {
  const base = { start: '2026-12-25T14:00:00Z', end: '2026-12-25T15:00:00Z', bucketSeconds: 15, samples: 1, lines: [], groups: [], gaps: [], markers: [] };
  const a = s.readSeriesAnswer({ ...base, eventProviders: [{ ...storvsc, providerName: 7, extra: '<b>x</b>' }, { channel: 'x', eventId: 1, level: 1, count: 1 }, null, { channel: 1, eventId: 5, level: 2, count: 1, provider: 0, firstAt: 'x' }] });
  assert.equal(a.eventProviders.length, 2);
  assert.equal(a.eventProviders[0].providerName, undefined);
  assert.equal('extra' in a.eventProviders[0], false);
  assert.equal(a.eventProviders[1].provider, undefined);
  assert.equal(a.eventProviders[1].firstAt, undefined);
  assert.equal(s.readSeriesAnswer(base).eventProviders, undefined);
});

test('BL-1141: the table is keyed by the row id, prints the words as text and takes the rows from eventProviders', () => {
  const svelte = read('src/components/BlackboxCharts.svelte');
  assert.match(svelte, /eventRows\(answer\.eventIds, answer\.eventProviders\)/);
  assert.match(svelte, /\{#each evShown as r \(r\.id\)\}/);
  const table = svelte.slice(svelte.indexOf('bbc-events">'), svelte.indexOf('T.eventsShowFewer'));
  assert.equal(/\{@html/.test(table), false);
  for (const col of ['colLevel', 'colSource', 'colId', 'colEventCount', 'colWhen', 'colMeaningShort']) assert.ok(table.includes('T.' + col), col);
  assert.deepEqual([T.colLevel, T.colSource, T.colId, T.colEventCount, T.colWhen, T.colMeaningShort], ['Level', 'Source', 'Event ID', 'Count', 'When', 'Meaning']);
  assert.equal(T.eventsNoSource, 'Some events have no source. An older recorder did not save it.');
  // No second copy of the server's provider table in the web.
  const lib = read('src/lib/blackboxHappened.ts');
  for (const word of ['storvsc', 'Time-Service', 'Storage driver', 'Website workers']) assert.equal(lib.includes(word), false, word);
});

test('BL-1141: parts of a long range join their source rows, with the earliest first and the latest last time', () => {
  const part = (startH, rows) => ({ chunk: { startMs: Date.parse('2026-12-25T00:00:00Z') + startH * 3600_000, endMs: Date.parse('2026-12-25T00:00:00Z') + (startH + 1) * 3600_000 }, answer: {
    start: new Date(Date.parse('2026-12-25T00:00:00Z') + startH * 3600_000).toISOString(), end: new Date(Date.parse('2026-12-25T00:00:00Z') + (startH + 1) * 3600_000).toISOString(),
    bucketSeconds: 15, intervalSeconds: 15, samples: 1, lines: [], groups: [], processes: [], eventIds: [], eventProviders: rows, dumps: [], gaps: [], markers: [],
    read: { files: 1, samples: 1, torn: 0, dropped: null, missing: null } } });
  const early = { ...storvsc, count: 2, firstAt: '2026-12-25T00:10:00Z', lastAt: '2026-12-25T00:20:00Z' };
  const late = { ...storvsc, count: 3, firstAt: '2026-12-25T01:05:00Z', lastAt: '2026-12-25T01:30:00Z' };
  const got = r.mergeAnswers([part(1, [late, { ...clock, firstAt: '2026-12-25T01:10:00Z', lastAt: '2026-12-25T01:10:00Z' }]), part(0, [early])]);
  assert.equal(got.eventProviders.length, 2);
  const st = got.eventProviders.find((e) => e.provider === 64);
  assert.deepEqual([st.count, st.firstAt, st.lastAt], [5, '2026-12-25T00:10:00Z', '2026-12-25T01:30:00Z']);
  const plain = part(0, []); delete plain.answer.eventProviders;
  assert.equal(r.mergeAnswers([plain]).eventProviders, undefined);
});
