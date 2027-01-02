const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-1002 / BL-AUD-076: the model behind the "IIS request logs" cards in Open charts, over the same series answer the doors read.
// The key list is the server's fixture (internal/server/testdata/series-iislog-keys.json): the third place of REQ-023.

const m = loadTypeScript('src/lib/blackboxIisLog.ts');
const { IIS_LOG_TEXT: T } = loadTypeScript('src/lib/copy/blackboxIisLogCopy.ts');
const fixture = JSON.parse(fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'server', 'testdata', 'series-iislog-keys.json'), 'utf8'));

const T0 = Date.parse('2026-12-08T10:00:00Z');
const B = 15_000;
const pt = (i, v, lo = v, hi = v) => [T0 + i * B, v, lo, hi];
const line = (key, label, points, unit = 'count') => ({ key, group: 'iisLog', label, unit, points });
const answer = (lines, extra = {}) => ({
  start: new Date(T0).toISOString(), end: new Date(T0 + 10 * B).toISOString(), bucketSeconds: 15, intervalSeconds: 15, samples: 10,
  last: new Date(T0 + 9 * B).toISOString(), lines, groups: [{ group: 'iisLog', read: 10, missing: 0, slow: 0, busy: 0 }],
  processes: [], eventIds: [], dumps: [], gaps: [], markers: [], read: { files: 1, samples: 10, torn: 0, dropped: [], missing: [] }, ...extra
});
const named = (what, id, name) => what + ' (IIS site ' + name + ', ' + id + ')';

test('BL-AUD-076: every key the server answers for a site has a plain name, a unit and a place on a card', () => {
  const fields = new Set(m.IIS_FIELDS.map((f) => f.k));
  assert.deepEqual([...fields].sort(), [...fixture.siteKeys].sort());
  assert.deepEqual(m.IIS_FLAGS.map((f) => f.k).sort(), [...fixture.flagKeys].sort());
  assert.deepEqual(m.drawnSiteKeys().sort(), [...fixture.siteKeys, ...fixture.flagKeys].sort());
  for (const f of m.IIS_FIELDS) {
    assert.notEqual(f.name, f.k, f.k);
    assert.ok(['count', 'ms', 'bytes'].includes(f.unit), f.k);
    assert.ok(m.IIS_STRIPS.some((s) => s.keys.includes(f.k)), f.k + ' is on no strip');
    assert.doesNotMatch(f.name, /percentile|W3SVC|status\d/i, f.k);
  }
  for (const f of m.IIS_FLAGS) assert.match(f.text, /\.$/);
  for (const k of ['leftOutNotDaily', 'leftOutOff', 'leftOutCentral', 'coverSec', 'omitted']) assert.ok(fixture.groupKeys.includes(k), k);
});

test('BL-AUD-076: one card per site, busiest first, named from the configuration or "Site N"', () => {
  const a = answer([
    line('iisLog.W3SVC1.requests', named('Requests logged in the sample window', 'W3SVC1', 'Default Web Site, staging'), [pt(0, 5), pt(1, 5)]),
    line('iisLog.W3SVC2.requests', 'Requests logged in the sample window (IIS W3SVC2)', [pt(0, 40), pt(1, 50)]),
    line('iisLog.W3SVC2.status5xx', 'x (IIS W3SVC2)', [pt(0, 0), pt(1, 0)]),
    line('iisLog.W3SVC2.flagReset', 'A point means ... (IIS W3SVC2)', [pt(3, 1)]),
    line('iisLog.coverSec', 'Seconds', [pt(0, 15), pt(1, 15, 15, 30)]),
    line('iisLog.leftOutNotDaily', 'x', [pt(1, 2)]),
    line('iisLog.leftOutOff', 'x', [pt(1, 1)]),
    { key: 'cpu', group: 'host', label: 'cpu', unit: 'pct', points: [pt(0, 3)] }
  ]);
  const model = m.iisLogModel(a);
  assert.equal(model.present, true);
  assert.deepEqual(model.sites.map((s) => s.id), ['W3SVC2', 'W3SVC1']);
  assert.equal(model.sites[1].title, 'Default Web Site, staging');
  assert.equal(model.sites[0].title, 'Site 2');
  // BL-1045: the id goes beside the name on the card and its picker entry.
  assert.equal(m.siteFullLabel(model.sites[1]), 'Default Web Site, staging (W3SVC1)');
  assert.equal(m.siteFullLabel(model.sites[0]), 'Site 2 (W3SVC2)');
  assert.deepEqual(model.sites[0].flags.flagReset, [T0 + 3 * B]);
  assert.deepEqual(model.cover, { lo: 15, hi: 30 });
  assert.equal(m.windowWords(model, 15), 'Every 15 to 30 s.');
  assert.deepEqual(model.leftOut, { notDaily: 2, off: 1, central: 0 });
  assert.equal(m.leftOutSentence(model.leftOut), 'Not read: 2 sites have no log file for today. 1 site has logging turned off.');
  assert.equal(m.badgeText(model), '2 of 5 sites read');
  assert.equal(m.isIisLogLine(a.lines[0]), true);
  assert.equal(m.isIisLogLine(a.lines[7]), false);
});

test('BL-AUD-076: a gap is a gap, a zero is a zero, and a flag explains the gap', () => {
  const a = answer([
    line('iisLog.W3SVC1.requests', 'x (IIS W3SVC1)', [pt(0, 10), pt(2, 0)]),
    line('iisLog.W3SVC1.flagReset', 'x (IIS W3SVC1)', [pt(1, 1)])
  ]);
  const s = m.iisLogModel(a).sites[0];
  assert.equal(m.valueAt(s, 'requests', T0), 10);
  assert.equal(m.valueAt(s, 'requests', T0 + B), null);
  assert.equal(m.valueAt(s, 'requests', T0 + 2 * B), 0);
  assert.equal(m.gapReason(s, T0 + B), 'The recorder just started reading this log, so nothing was counted yet.');
  assert.equal(m.gapReason(s, T0 + 2 * B), null);
});

test('BL-AUD-076: the verdict never says "No failures" over a server error, and names the slowest request otherwise', () => {
  const when = (ms) => 'T' + (ms - T0) / B;
  const site = (series) => ({ id: 'W3SVC1', name: '', title: 'Site 1', series, flags: {}, total: 0, cut: false });
  assert.equal(m.siteVerdict(site({ status5xx: [pt(0, 0), pt(1, 3)] }), when), 'Failures: 3 at T1.');
  assert.equal(m.siteVerdict(site({ status5xx: [pt(0, 0)], over5s: [pt(2, 6)] }), when), 'Slow: 6 over 5 s at T2.');
  assert.equal(m.siteVerdict(site({ status5xx: [pt(0, 0)], maxMs: [pt(0, 300), pt(1, 2400)] }), when), 'No failures. Slowest request 2.4 s at T1.');
  assert.equal(m.siteVerdict(site({ status5xx: [pt(0, 0)], p95Ms: [pt(0, 300)] }), when), 'No failures. Slowest 5% 300 ms at T0.');
  assert.equal(m.siteVerdict(site({ requests: [pt(0, 4)] }), when), T.okNoTimes);
});

test('BL-AUD-076: chips and notes follow the flags (unreadable, counts only, catching up with bytes unread)', () => {
  const s = (flags, series = { requests: [pt(9, 1)] }) => ({ id: 'W3SVC1', name: '', title: 'Site 1', series, flags, total: 0, cut: false });
  const last = T0 + 9 * B;
  assert.equal(m.siteChip(s({ flagUnreadable: [last] }), last).text, 'Not readable');
  assert.equal(m.siteChip(s({ flagNoTimeTaken: [last] }), last).text, 'Counts only');
  assert.equal(m.siteChip(s({ flagBehind: [last] }), last).text, 'Catching up');
  assert.equal(m.siteChip(s({}), last).text, 'Log read OK');
  assert.equal(m.siteChip(s({}, { requests: [pt(2, 1)] }), last).text, 'No reading');
  const behind = s({ flagBehind: [T0 + 4 * B, T0 + 5 * B] }, { requests: [pt(9, 1)], behindBytes: [pt(9, 3_400_000)] });
  const notes = m.siteNotes(behind, B, (ms) => 'T' + (ms - T0) / B);
  assert.equal(notes.length, 1);
  assert.equal(notes[0].head, 'Catching up since T4.');
  assert.match(notes[0].text, /About 3\.4 MB is still unread\.$/);
  assert.deepEqual(m.flagRuns([T0, T0 + B, T0 + 5 * B], B), [[T0, T0 + B], [T0 + 5 * B, T0 + 5 * B]]);
});

test('BL-AUD-076: strips drawn at first are requests, failed requests and response time; counts only keeps the time strip with its reason', () => {
  const s = { id: 'W3SVC1', name: '', title: 'Site 1', series: { requests: [], status4xx: [], status5xx: [], p95Ms: [], maxMs: [], over1s: [] }, flags: {}, total: 0, cut: false };
  assert.deepEqual(m.siteStrips(s, m.defaultPicks(s)).map((x) => x.id), ['req', 'fail', 'time']);
  const noTimes = { ...s, series: { requests: [], status5xx: [] }, flags: { flagNoTimeTaken: [T0] } };
  assert.deepEqual(m.siteStrips(noTimes, m.defaultPicks(noTimes)).map((x) => x.id), ['req', 'fail', 'time']);
});

test('BL-AUD-076: the group stopping before the window ends is the switched-off state, not when it was skipped to stay light', () => {
  const lines = [line('iisLog.W3SVC1.requests', 'x (IIS W3SVC1)', [pt(0, 1)]), line('iisLog.coverSec', 'x', [pt(0, 15)])];
  const long = answer(lines, { end: new Date(T0 + 100 * B).toISOString(), last: new Date(T0 + 99 * B).toISOString() });
  const model = m.iisLogModel(long);
  assert.equal(m.switchedOff(model, long.last, long.groups[0]), true);
  assert.equal(m.switchedOff(model, long.last, { group: 'iisLog', read: 1, missing: 0, slow: 4, busy: 0 }), false);
  assert.equal(m.switchedOff(m.iisLogModel(answer(lines)), new Date(T0 + 9 * B).toISOString(), long.groups[0]), false);
});

test('BL-AUD-076: no group, no cards; IIS on the server is told from its other groups', () => {
  const none = answer([], { groups: [{ group: 'iisLog', read: 0, missing: 0, slow: 0, busy: 0 }] });
  assert.equal(m.iisLogModel(none).present, false);
  assert.equal(m.iisOnServer(none), false);
  assert.equal(m.iisOnServer({ ...none, groups: [{ group: 'http', read: 3, missing: 0, slow: 0, busy: 0 }] }), true);
  assert.equal(m.iisLogModel(null).present, false);
});

test('BL-AUD-076: the words of the screen are the approved prototype\'s', () => {
  const proto = fs.readFileSync(path.join(__dirname, '..', 'prototype', 'blackbox-charts-iislog-PROTOTYPE.html'), 'utf8');
  for (const s of [T.whichMissing, T.chipOk, T.emptyTitle, T.switchedOff, T.capTitle, T.helpScale, T.helpCap, T.recOff, T.quick, T.noted]) {
    assert.ok(proto.includes(s.replace(/'/g, "\\'")) || proto.includes(s), s);
  }
  for (const f of m.IIS_FLAGS) assert.ok(proto.includes(f.text) || proto.includes(f.text.replace(/'/g, "\\'")), f.text);
});

test('the What to record row says whether IIS log numbers are recorded, with the row cadence', () => {
  assert.equal(m.iisRecordNote(true, 'Every 15 s'), 'On. The recorder reads the logs about every 15 seconds.');
  assert.equal(m.iisRecordNote(true, 'Every 30 s'), 'On. The recorder reads the logs about every 30 seconds.');
  assert.equal(m.iisRecordNote(false, 'Every 15 s'), T.recOff);
  const cat = JSON.parse(fs.readFileSync(path.join(__dirname, '..', '..', 'internal', 'blackbox', 'items', 'catalog.json'), 'utf8'));
  const row = cat.areas.recorder.items.find((i) => i.id === 'iisLog');
  assert.ok(row, 'recorder area has the iisLog row');
  // The row's words live in the catalog (every door reads them there); these are the prototype's words.
  assert.equal(row.label, 'IIS request logs (numbers only)');
  assert.equal(row.cadence, 'Every 15 s');
});

test('BL-AUD-076: a left-out count from an older reading is not counted, and every site left out is not "no websites"', () => {
  // Left out at bucket 1, read at bucket 2: the site is no longer missing.
  const stale = m.iisLogModel(answer([
    line('iisLog.W3SVC1.requests', 'x (IIS W3SVC1)', [pt(0, 5), pt(2, 5)]),
    line('iisLog.leftOutNotDaily', 'x', [pt(1, 1)])
  ]));
  assert.equal(stale.leftOut, null);
  assert.equal(m.badgeText(stale), '1 site read');
  // Every site left out at the newest reading: the badge and the left-out note show, not the "No IIS websites were found" state.
  const allOut = m.iisLogModel(answer([line('iisLog.coverSec', 'Seconds', [pt(2, 15)]), line('iisLog.leftOutNotDaily', 'x', [pt(2, 2)])]));
  assert.equal(allOut.sites.length, 0);
  assert.equal(m.showsEmpty(allOut), false);
  assert.equal(m.badgeText(allOut), '0 of 2 sites read');
  assert.match(m.leftOutSentence(allOut.leftOut), /2 sites have no log file for today/);
  assert.equal(m.showsEmpty(m.iisLogModel(answer([line('iisLog.coverSec', 'Seconds', [pt(2, 15)])]))), true);
});

test('SWP-1206-4: the Not readable card names a linked log folder, and What to check says to look for one (owner, round 5)', () => {
  // Owner decision ws3-decisions R5 rev1, SWP-1206-4.words (cmsg_01DwkXosespyiK2P96Piv7XHJ5tRLr5enQohmrZZdF2XET), 25 Dec 2026.
  const said = 'The recorder could not read this log (a missing permission, the file is gone, or its folder is a link).';
  const folder = "The site's own log folder (such as W3SVC12) is a real folder, not a link or junction.";
  assert.equal(m.IIS_FLAG.flagUnreadable.text, said);
  const checks = [T.check1, T.check2, T.checkFolder, T.check3];
  assert.deepEqual(checks, ["The recorder account can read the site's log folder.", 'The log file still exists.', folder, 'Wait one reading, then look again.']);
  const card = fs.readFileSync(path.join(__dirname, '..', 'src', 'components', 'BlackboxIisLogCards.svelte'), 'utf8');
  assert.match(card, /<ol><li>\{T\.check1\}<\/li><li>\{T\.check2\}<\/li><li>\{T\.checkFolder\}<\/li><li>\{T\.check3\}<\/li><\/ol>/, 'the card lists the four checks in this order');
  const proto = fs.readFileSync(path.join(__dirname, '..', 'prototype', 'blackbox-charts-iislog-PROTOTYPE.html'), 'utf8');
  const esc = (s) => s.replace(/'/g, "\\'");
  assert.ok(proto.includes(said), 'the prototype has the new sentence');
  assert.ok(proto.includes('<ol>' + checks.map((c) => '<li>' + esc(c) + '</li>').join('') + '</ol>'), 'the prototype lists the same four checks in the same order');
});
