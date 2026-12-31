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
  // BL-1008f: no block, but the recorder said the group does not apply here: none installed, not "not recorded".
  const absent = answer({ groups: [{ group: 'services', read: 0, missing: 0, slow: 0, busy: 0, partial: 0, absent: 240 }] });
  assert.equal(m.servicesModel(absent, start, end).kind, 'empty');
  // An older recorder that never says it stays not recorded, and a count of 0 says nothing.
  assert.equal(m.servicesModel(answer({ groups: [{ group: 'services', read: 0, missing: 0, slow: 0, busy: 0, partial: 0 }] }), start, end).kind, 'not-recorded');
  assert.equal(m.servicesModel(answer({ groups: [{ group: 'services', read: 0, missing: 0, slow: 0, busy: 0, partial: 0, absent: 0 }] }), start, end).kind, 'not-recorded');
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

test('BL-1008-16 marks group on the real bar width: a narrow bar never draws two 24 px marks closer than 24 px', () => {
  // Two changes 3 minutes apart in 6 hours: 7.5 px apart on a 900 px bar, 1.25 px on a 150 px one, 12.5 px on a 1500 px one.
  const t1 = start + 3 * H, t2 = t1 + 10 * MIN;
  const a = answer({ lines: [line('W3SVC', () => 4)], serviceChanges: [{ t: new Date(t1).toISOString(), service: 'W3SVC', state: 7, from: 4 }, { t: new Date(t2).toISOString(), service: 'W3SVC', state: 4, from: 7 }] });
  const row = m.servicesModel(a, start, end).rows[0];
  // 10 minutes in 6 hours is 25 px at 900 px: apart on the prototype's width.
  assert.equal(m.marks({ ...ctx(a), barPx: 900, markPx: 900 }, row).length, 2);
  // The prototype's estimate says 900 px, but the bar is only 300 px (8.3 px apart): one grouped mark, never two overlapping buttons.
  const narrow = { ...ctx(a), barPx: 300, markPx: 900 };
  assert.equal(m.spacingPx(narrow), 300);
  const marks = m.marks(narrow, row);
  assert.equal(marks.length, 1);
  assert.equal(marks[0].count, 2);
  // Every pair of marks left on a bar is at least 24 px apart there.
  for (const barPx of [240, 320, 480, 640, 760, 900]) {
    const xs = m.marks({ ...ctx(a), barPx, markPx: 900 }, row).map((x) => (x.left / 100) * barPx);
    for (let i = 1; i < xs.length; i++) assert.ok(xs[i] - xs[i - 1] >= 24, barPx + ' px: ' + xs.join(', '));
  }
});

test('BL-1008-17 a change with no "from" and no restart reads as left and came back, never "running → running"', () => {
  const t = start + 4 * H;
  // internal/server/blackbox_series_services.go: a new change time, the state the same and no restart counted: restart false, no from.
  const a = answer({ lines: [line('W3SVC', () => 4)], serviceChanges: [{ t: new Date(t).toISOString(), service: 'W3SVC', state: 4, restart: false }] });
  const c = m.servicesModel(a, start, end).rows[0].changes[0];
  assert.equal(m.changeWord(c), 'left running and came back between two readings');
  assert.equal(m.changeCell(c), 'left running and came back between two readings');
  assert.match(m.changeDetails(ctx(a), c).sub, /changed it back between two readings, with no restart counted/);
  assert.ok(!/running → running/.test(m.changeWord(c) + m.changeCell(c)));
});

test('BL-1008-18 a hole shorter than a gap at the start or the end of the window is drawn with its state, never blank', () => {
  // The first point starts 40 s after the window and the last one ends about 30 s before it: shorter than a gap (here 51 s: a point and a reading).
  const pts = [];
  for (let t = start + 40_000; t + bucket * 1000 <= end - 20_000; t += bucket * 1000) pts.push([t, 4, 4, 4, 4, 4]);
  assert.ok(end - (pts[pts.length - 1][0] + bucket * 1000) < 51_000);
  const a = answer({ lines: [{ key: 'services.W3SVC.state', group: 'services', label: 'W3SVC', unit: 'state', points: pts }] });
  const segs = m.servicesModel(a, start, end).rows[0].segs;
  assert.equal(segs.length, 1, JSON.stringify(segs));
  assert.equal(segs[0].a, start);
  assert.equal(segs[0].b, end);
  assert.equal(segs[0].s, 4);
  // A longer hole at the start is a gap, drawn as one.
  const late = answer({ lines: [{ key: 'services.W3SVC.state', group: 'services', label: 'W3SVC', unit: 'state', points: pts.filter((p) => p[0] >= start + 10 * MIN) }] });
  const lateSegs = m.servicesModel(late, start, end).rows[0].segs;
  assert.equal(lateSegs[0].s, null);
  assert.equal(lateSegs[0].a, start);
  assert.equal(lateSegs[1].s, 4);
});

test('BL-1008-19 a cut change list (serviceChangesTruncated) is said, and the counts made from it say "at least"', () => {
  const a = answer({ lines: [line('W3SVC', (t) => (t >= stop && t < back ? 1 : 4))], serviceChangesTruncated: true,
    serviceChanges: [{ t: new Date(stop).toISOString(), service: 'W3SVC', state: 1, from: 4, restart: false, exitCode: 1067 }, { t: new Date(back).toISOString(), service: 'W3SVC', state: 4, from: 1, restart: true }] });
  assert.equal(a.serviceChangesTruncated, true);
  const model = m.servicesModel(a, start, end);
  assert.equal(model.truncated, true);
  const c = { ...ctx(a), cut: model.truncated };
  const said = m.notes(c, model, false).map((n) => n.text);
  assert.ok(said.includes('Showing the newest 2 changes. Older changes in this range are not listed: zoom in to a shorter range to see them.'), said.join(' | '));
  assert.equal(m.SV_TEXT.changesSummary(2, true), 'All changes (newest 2)');
  assert.equal(m.SV_TEXT.changed(1, true), 'at least 1 changed');
  const d = m.rowDetails(c, model.rows[0]);
  assert.equal(d.lines[0], 'At least 2 changes in the last 6 hours.');
  assert.match(d.lines[1], /^Restarted at least once/);
  // Not cut: the counts are plain.
  const whole = m.servicesModel(answer({ ...a, serviceChangesTruncated: false, lines: a.lines }), start, end);
  assert.equal(whole.truncated, false);
  assert.equal(m.notes(ctx(a), whole, false).length, 0);
});

test('BL-1008-20 the error card writes no sentence for a refusal with no reason, and keeps every specific one', () => {
  const { BB_REFUSAL } = loadTypeScript('src/lib/copy/blackboxCopy.ts');
  const { refusalText, BlackboxError } = loadTypeScript('src/lib/blackbox.ts');
  const words = (e) => m.laneReason(e, refusalText(e, BB_REFUSAL));
  // A 500, 413 or 400 the server did not explain: reason "other", no "what". The generic sentence (it speaks of "Check again") is not shown.
  for (const status of [500, 413, 400]) {
    const e = new BlackboxError({ status, error: 'The Blackbox request failed (' + status + ').', reason: 'other' });
    assert.equal(refusalText(e, BB_REFUSAL), BB_REFUSAL.other, 'the generic sentence is what the table gives for ' + status);
    assert.equal(words(e), '', 'no sentence in the card for ' + status);
  }
  // A reason of its own is kept: the server's "what", or a reason the table has words for.
  const what = new BlackboxError({ status: 500, error: 'x', reason: 'other', what: 'The recording folder is locked.' });
  assert.equal(words(what), 'The recording folder is locked.');
  const rate = new BlackboxError({ status: 429, error: 'x', reason: 'rate' });
  assert.equal(words(rate), BB_REFUSAL.rate);
  // Not a refusal at all (the network failed): the table's "offline" words are a reason too.
  assert.equal(words(new TypeError('Failed to fetch')), BB_REFUSAL.offline);
  // Nothing to say stays nothing.
  assert.equal(m.laneReason(rate, ''), '');
});
