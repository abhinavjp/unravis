const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1008 P-11: the Windows services lane of the Blackbox charts. The word and colour table, and the rows, status line and notes made from
// an answer shaped like internal/server/blackbox_series_services.go sends it. The words are the approved prototype's
// (web/prototype/blackbox-charts-services-PROTOTYPE.html).
const m = loadTypeScript('src/lib/blackboxServices.ts');
const { readSeriesAnswer, seriesName } = loadTypeScript('src/lib/blackboxSeries.ts');

const WORDS = ['not installed', 'stopped', 'starting', 'stopping', 'running', 'resuming', 'pausing', 'paused'];

test('BL-1008-11 every state number 0 to 7 has a word, a colour and a tooltip, and no number is shown alone', () => {
  for (let n = 0; n <= 7; n++) {
    assert.equal(m.STATE_WORDS[n], WORDS[n], 'word of ' + n);
    assert.ok(!/\d/.test(m.STATE_WORDS[n]), 'the word of ' + n + ' holds no number');
    assert.equal(m.pieceWord(n), WORDS[n]);
    const look = m.STATE_LOOKS[String(n)];
    assert.ok(look && /^--[a-z0-9-]+$/.test(look.colour) && look.pattern, 'colour and pattern of ' + n);
    assert.ok(m.STATE_MEANS[n] && !/\b\d\b/.test(m.STATE_MEANS[n]), 'meaning of ' + n);
    // Windows' number only in the tooltip, and only beside its word.
    const tip = m.pieceTip(n);
    assert.ok(tip.startsWith(WORDS[n] + ' '), 'the tooltip of ' + n + ' starts with its word: ' + tip);
    assert.ok(tip.includes(String(n)), 'the tooltip of ' + n + ' gives the number');
  }
  // Two states never share both a colour and a pattern unless they are the same kind of moving state.
  const looks = Object.entries(m.STATE_LOOKS).map(([k, v]) => [k, v.colour + '/' + v.pattern]);
  assert.notEqual(m.STATE_LOOKS['1'].colour, m.STATE_LOOKS['0'].colour, 'stopped and not installed differ');
  assert.notEqual(m.STATE_LOOKS['1'].colour, m.STATE_LOOKS.gap.colour, 'stopped and a gap differ');
  assert.notEqual(m.STATE_LOOKS['1'].pattern, m.STATE_LOOKS.unread.pattern, 'stopped and could not be read differ');
  assert.ok(looks.length >= 10);
  // A gap and an unreadable range have their own words, never "stopped".
  assert.equal(m.pieceWord(null), 'no reading');
  assert.equal(m.pieceWord('unread'), 'could not be read');
  assert.ok(!m.pieceTip(null).includes('stopped,') && m.pieceTip(null).includes('never stopped'));
  assert.equal(m.pieceKey(null), 'gap');
});

test('BL-1008-12 the picked-line names say Windows services words, never "Service state"', () => {
  const s = seriesName('services.W3SVC.state'), r = seriesName('services.W3SVC.restarts');
  assert.equal(s.group, 'services');
  assert.equal(s.where, 'IIS web sites');
  assert.ok(!/Service state|exit code/.test(s.name + r.name));
  assert.match(s.name, /What happened shows the word/);
  assert.match(r.name, /came up again/);
});

const H = 3_600_000, MIN = 60_000;
const start = Date.parse('2026-12-27T08:30:00Z'), end = start + 6 * H, bucket = 36;
function line(name, at) {
  const points = [];
  for (let t = start; t < end; t += bucket * 1000) { const s = at(t); if (s !== null) points.push([t, s, s, s, s, s]); }
  return { key: 'services.' + name + '.state', group: 'services', label: name, unit: 'state', points };
}
const answer = (more) => readSeriesAnswer({
  start: new Date(start).toISOString(), end: new Date(end).toISOString(), bucketSeconds: bucket, intervalSeconds: 15, samples: 600,
  lines: [], groups: [{ group: 'services', read: 600, missing: 0, slow: 0, busy: 0, partial: 0 }], gaps: [], ...more
});
const stop = start + 4.5 * H, back = stop + 39 * MIN;
const ctx = (a, range = 'the last 6 hours') => ({ zone: 'Europe/London', zoneShort: 'London time', startMs: Date.parse(a.start), endMs: Date.parse(a.end), range, barPx: 900, narrow: false });

test('BL-1008-13 stopped and back: the rows, the words and the marks come from the lines and serviceChanges', () => {
  const a = answer({
    lines: [line('W3SVC', (t) => (t >= stop && t < back ? 1 : 4)), line('WAS', () => 4)],
    serviceChanges: [{ t: new Date(stop).toISOString(), service: 'W3SVC', state: 1, from: 4, restart: false, exitCode: 1067 }, { t: new Date(back).toISOString(), service: 'W3SVC', state: 4, from: 1, restart: true }]
  });
  assert.equal(a.serviceChanges.length, 2);
  const model = m.servicesModel(a, start, end), c = ctx(a);
  assert.equal(model.kind, 'ok');
  const rows = m.orderRows(c, model.rows, false);
  assert.deepEqual(rows.map((r) => m.serviceLabel(r.name)), ['IIS web sites', 'IIS process activation (app pools)']);
  assert.deepEqual(m.pieces(c, rows[0]).map((p) => p.word), ['running', 'stopped', 'running']);
  const s = m.statusLine(c, model);
  assert.equal(s.tone, 'warn');
  assert.equal(s.head, 'IIS web sites was stopped for 39 minutes.');
  assert.equal(s.text, '13:00:00 to 13:39:00, running again now. Stop code 1067: a crash.');
  assert.equal(s.code, 1067);
  assert.equal(m.changeWord(rows[0].changes[1]), 'stopped → running, back after 39 minutes down');
  assert.deepEqual(m.counts(c, model.rows), { watched: 2, changed: 1, stopped: 0 });
  assert.deepEqual(m.marks(c, rows[0]).map((x) => x.kind), ['ch', 'rs']);
  assert.deepEqual(m.legendKeys(c, rows), ['4', '1', 'change', 'restart']);
});

test('BL-1008-14 a gap stays a gap, unreadable is its own row, and the notes name what was not found or left out', () => {
  const gapFrom = start + 2 * H, gapTo = gapFrom + 22 * MIN;
  const a = answer({
    lines: [line('W3SVC', (t) => (t >= gapFrom && t < gapTo ? null : 4)), line('MSSQL$REPORTING', (t) => (t >= gapFrom && t < gapTo ? null : 4))],
    groups: [{ group: 'services', read: 600, missing: 0, slow: 0, busy: 0, partial: 0, unread: ['MSSQL$REPORTING', 'SQLAgent$REPORTING'] }],
    gaps: [{ from: new Date(gapFrom).toISOString(), to: new Date(gapTo).toISOString(), seconds: 22 * 60, cause: 'stopped' }],
    serviceNotes: { notFound: ['OrdersWorker'], leftOut: ['MSSQL$TENANT06'] }
  });
  const model = m.servicesModel(a, start, end), c = ctx(a);
  const w3 = model.rows.find((r) => r.name === 'W3SVC');
  assert.deepEqual(w3.segs.map((g) => g.s), [4, null, 4]);
  assert.equal(model.rows.find((r) => r.name === 'MSSQL$REPORTING').unread, 'part');
  assert.equal(model.rows.find((r) => r.name === 'SQLAgent$REPORTING').unread, 'all');
  const s = m.statusLine(c, model);
  assert.equal(s.tone, 'idle');
  assert.equal(s.head, 'No readings 10:30 to 10:52, every service.');
  assert.ok(s.text.startsWith('State unknown in that gap, not stopped'));
  assert.deepEqual(m.notes(c, model, s.gapSaid).map((n) => n.text), [
    'Added to the watch list, but not on this server: OrdersWorker.', 'Left out because more than 16 matched: SQL Server instance TENANT06.'
  ]);
});

test('BL-1008-15 none installed, not recorded, and a restart between two readings', () => {
  assert.equal(m.servicesModel(answer({}), start, end).kind, 'empty');
  assert.equal(m.servicesModel(answer({ groups: [] }), start, end).kind, 'not-recorded');
  const quick = start + 5 * H;
  const a = answer({ lines: [line('Memurai', () => 4)], serviceChanges: [{ t: new Date(quick).toISOString(), service: 'Memurai', state: 4, from: 4, restart: true }] });
  const model = m.servicesModel(a, start, end), c = ctx(a);
  assert.equal(m.changeWord(model.rows[0].changes[0]), 'restarted between two readings');
  assert.equal(m.statusLine(c, model).head, 'Memurai (Redis for Windows) changed state.');
  // An entry with no "from" whose state did not change is the same state: stopped and started between two readings.
  const b = answer({ lines: [line('W3SVC', () => 4)], serviceChanges: [{ t: new Date(quick).toISOString(), service: 'W3SVC', state: 4, restart: true }] });
  assert.equal(m.changeWord(m.servicesModel(b, start, end).rows[0].changes[0]), 'restarted between two readings');
  // A long instance name is cut in the middle on the row; the title keeps it whole.
  assert.equal(m.rowName('MSSQL$LONGINSTANCENAMEFORREPORTING2019', false), 'SQL Server instance LONGINSTA…RTING2019');
  assert.equal(m.fullName('MSSQL$LONGINSTANCENAMEFORREPORTING2019'), 'SQL Server instance LONGINSTANCENAMEFORREPORTING2019 (MSSQL$LONGINSTANCENAMEFORREPORTING2019)');
  assert.equal(m.rowName('Contoso.Orders.Background-Worker#2-and-more', false), 'Contoso.Orders.…ker#2-and-more');
});
