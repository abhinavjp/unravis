// FID-22: the Disk space card and detail when more than one drive or path is watched (card words, the grey "Still waiting",
// DEV-12 counting, Another server, the note for an admin).
const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { areaCards, headlineOf, statusRow, needsYou } = loadTypeScript('src/lib/blackboxAreas.ts');
const { detailButtons, detailSay, statusFacts } = loadTypeScript('src/lib/blackboxDetail.ts');
const { noteFor } = loadTypeScript('src/lib/blackboxStatusActions.ts');
const { ageText, placeOf } = loadTypeScript('src/lib/blackboxDisks.ts');
const { DISKS } = loadTypeScript('src/lib/copy/blackboxDisksCopy.ts');

const NOW = Date.parse('2026-12-06T10:04:00Z');
const when = (iso) => 'at ' + iso;
const item = (over = {}, facts = {}, state = {}) => ({ id: 'a', name: 'web-a', kind: 'folder', location: 'D:\\UnravisBlackbox', thisPc: true, state: { state: 'running', tone: 'good', label: 'Running', detail: '', readiness: 'Ready', ...state }, facts: { name: 'web-a', host: 'h', intervalSeconds: 10, state: 'running', files: 12, samples: 5, gaps: 0, freePercent: 63.5, keepDays: 14, minFreePercent: 10, ...facts }, ...over });
const pc = (extra = {}) => ({ available: true, scanned: true, installed: true, running: true, listed: true, sqlInstalled: true, sqlRunning: true, settings: { name: 'web-a', targets: [], minFreePercent: 10, folder: 'D:\\UnravisBlackbox' }, ...extra });
const GB = 1e9;
const drive = (letter, free, total, over = {}) => ({ letter, label: letter === 'C' ? 'Windows' : 'NonWindows', type: 'fixed', state: 'ok', freePercent: Math.round(free / total * 1000) / 10, freeBytes: free * GB, totalBytes: total * GB, lastGoodAt: '2026-12-06T10:00:15Z', ...over });
const D = (over) => drive('D', 349.6, 550.5, { recording: true, ...over });
const share = (over = {}) => ({ path: '\\\\fileserver\\backups', type: 'share', state: 'ok', freePercent: 43.9, freeBytes: 1580 * GB, totalBytes: 3600 * GB, lastGoodAt: '2026-12-06T10:00:15Z', ...over });
const view = (...rows) => ({ disks: { mode: 'selected', rows } });
const disk = (it, v, p = pc()) => areaCards(it, p, when, 'UTC', undefined, v, NOW).find((c) => c.id === 'disk');

test('FID-22 one drive: the card is today\'s card, with or without a disks reading', () => {
  assert.equal(disk(item(), undefined).note, '64% free. Recording stops below 10% free.');
  assert.equal(disk(item(), undefined).disks, undefined);
  assert.equal(disk(item(), view(D())).disks, undefined, 'a single row is the same one-drive card');
  assert.equal(disk(item(), view(D())).word, 'All fine');
});

test('FID-22 three drives: the card says how many places are watched and the recording drive\'s free space', () => {
  const card = disk(item(), view(drive('C', 319.2, 448.6), D(), drive('E', 730, 931.5)));
  assert.equal(card.word, 'All fine');
  assert.equal(card.tone, 'good');
  assert.equal(card.note, '3 drives and paths watched. D: 63% free.');
  assert.equal(card.disks.places.length, 3);
  assert.equal(needsYou(card), false);
});

test('FID-22 nearly full: a non-recording drive is amber and the card says Low on space', () => {
  const full = disk(item(), view(drive('C', 319.2, 448.6), D(), drive('E', 38.2, 931.5)));
  assert.equal(full.tone, 'warn');
  assert.equal(full.word, 'Low on space');
  assert.equal(full.note, '3 drives and paths watched. D: 63% free. Drive E: is low on space.');
  assert.equal(full.disks.quiet, true, 'Check again is offered');
  assert.equal(full.disks.places.find((p) => p.name === 'E:').tone, 'warn');
  assert.equal(full.disks.places.find((p) => p.name === 'E:').word, 'Low on space');
  assert.equal(needsYou(full), true);
  const cards = areaCards(item(), pc(), when, 'UTC', undefined, view(drive('C', 319.2, 448.6), D(), drive('E', 38.2, 931.5)), NOW);
  assert.equal(headlineOf(cards, item()).tone, 'warn');
  assert.notEqual(headlineOf(cards, item()).text, 'Nothing needs you now');
  assert.equal(statusRow(cards, item(), '').tone, 'warn');
  assert.notEqual(statusRow(cards, item(), '').word, 'Nothing needs you');
});

test('FID-22 the recording drive\'s fullness is a real problem as today', () => {
  const rows = [drive('C', 319.2, 448.6), D({ freePercent: 8, freeBytes: 44.5 * GB })];
  const low = disk(item({}, { freePercent: 8 }, { state: 'disk-low', tone: 'bad' }), view(...rows));
  assert.equal(low.tone, 'bad');
  assert.equal(low.word, 'Too full');
  assert.match(low.note, /^2 drives and paths watched\. D: 8% free\. Recording stopped\./);
  assert.equal(needsYou(low), true);
  const warn = disk(item(), view(drive('C', 319.2, 448.6), D({ freePercent: 15, freeBytes: 82 * GB })));
  assert.equal(warn.word, 'Getting full');
  assert.equal(needsYou(warn), true);
  // Too full by the number alone, even before the recorder says it stopped.
  assert.equal(disk(item({}, {}, {}), view(drive('C', 319.2, 448.6), D({ freePercent: 8, freeBytes: 44 * GB }))).word, 'Too full');
});

test('FID-22 LOAD NOT DURATION: a share that is waiting is grey with its last good value and age, never red, never "needs you"', () => {
  const slow = disk(item(), view(D(), share({ state: 'waiting', lastGoodAt: '2026-12-06T10:00:00Z' })));
  assert.equal(slow.tone, 'good');
  assert.equal(slow.word, 'All fine');
  assert.equal(slow.note, '2 drives and paths watched. D: 63% free. 1 still waiting (last read 43% free, 4 min ago).');
  const place = slow.disks.places.find((p) => p.name.startsWith('\\\\'));
  assert.equal(place.tone, 'idle');
  assert.equal(place.word, 'Still waiting');
  assert.equal(place.unreadable, false);
  assert.equal(place.age, '4 min ago');
  assert.equal(needsYou(slow), false);
  assert.match(slow.disks.say, /slow to answer\. Blackbox keeps waiting and shows the last reading\. Recording is not affected\.$/);
  assert.doesNotMatch(slow.note + slow.disks.say, /Not reachable|can't be read/i);
  // A share that never answered yet has no value to show: still grey, still no error.
  const first = disk(item(), view(D(), share({ state: 'waiting', freePercent: undefined, freeBytes: undefined, totalBytes: undefined, lastGoodAt: undefined })));
  assert.equal(first.note, '2 drives and paths watched. D: 63% free. 1 still waiting.');
  assert.equal(first.disks.places[1].tone, 'idle');
});

test('FID-22 a share Windows says no to is "Could not read" (amber), and only that state says it', () => {
  const gone = disk(item(), view(D(), share({ state: 'unreachable', reason: 'notFound', freePercent: undefined, freeBytes: undefined, totalBytes: undefined, lastGoodAt: undefined })));
  assert.equal(gone.tone, 'warn');
  assert.equal(gone.word, 'Could not read');
  assert.equal(gone.note, '2 drives and paths watched. D: 63% free. Could not read \\\\fileserver\\backups.');
  const place = gone.disks.places[1];
  assert.equal(place.tone, 'warn');
  assert.equal(place.word, "Can't read");
  assert.equal(place.why, 'not found');
  assert.equal(needsYou(gone), true);
  assert.equal(gone.disks.say, "\\\\fileserver\\backups can't be read (Windows says: not found). Recording is not affected.");
  assert.equal(placeOf(share({ state: 'unreachable', reason: 'accessDenied' }), { now: NOW }).why, 'access denied');
  assert.equal(placeOf(share({ state: 'unreachable', reason: 'unavailable' }), { now: NOW }).why, 'unavailable');
  assert.equal(placeOf(share({ state: 'unreachable', reason: 'notReady' }), { now: NOW }).why, 'not ready');
});

test('FID-22 low non-recording drive leads over unreadable share on the card', () => {
  const both = disk(item(), view(D(), drive('E', 38.2, 931.5), share({ state: 'unreachable', reason: 'notFound', freePercent: undefined, freeBytes: undefined, totalBytes: undefined, lastGoodAt: undefined })));
  assert.equal(both.tone, 'warn');
  assert.equal(both.word, 'Low on space');
  assert.equal(both.note, '3 drives and paths watched. D: 63% free. Drive E: is low on space. Could not read \\\\fileserver\\backups.');
});

test('FID-22 the sentence on the detail names the recording drive first, then the quiet extras', () => {
  const it = item({}, { freePercent: 8 }, { state: 'disk-low', tone: 'bad' });
  const cards = areaCards(it, pc(), when, 'UTC', undefined, view(D({ freePercent: 8, freeBytes: 44.5 * GB }), drive('E', 38.2, 931.5), share({ state: 'unreachable', reason: 'notFound' })), NOW);
  const card = cards.find((c) => c.id === 'disk');
  assert.equal(detailSay(card, it, pc(), 'unknown', 'disk'), "Recording stopped: less than 10% free on drive D. Drive E: is low on space. \\\\fileserver\\backups can't be read (Windows says: not found). Only D: can stop the recording.");
});

test('FID-22 the detail: facts without Drive or Free, "Open the recordings folder", Check again for quiet problems', () => {
  const it = item();
  const card = disk(it, view(D(), drive('E', 38.2, 931.5)));
  const facts = statusFacts(card, { ...it, facts: { ...it.facts, bytes: 1.2e9, maxGB: 20 } }, pc(), 'unknown', 'on', 'UTC', (v) => v ?? '', {});
  assert.deepEqual(facts.map(([name]) => name), ['Recordings use', 'Stops writing below', 'Kept for']);
  assert.equal(facts[1][1], '10% free on D:');
  const keys = detailButtons(card, it, pc(), 'unknown', 'on', false).map((b) => b.key + ':' + b.label);
  assert.deepEqual(keys, ['disk-check:Check again', 'copy-path:Copy the folder path', 'open-folder:Open the recordings folder']);
  const calm = detailButtons(disk(it, view(D(), drive('C', 319.2, 448.6))), it, pc(), 'unknown', 'on', false).map((b) => b.key);
  assert.deepEqual(calm, ['copy-path', 'open-folder']);
  const one = detailButtons(disk(it, undefined), it, pc(), 'unknown', 'on', false).find((b) => b.key === 'open-folder');
  assert.equal(one.label, 'Open the folder');
});

test('FID-22 Another server: no picker words, today\'s wording without drive rows, the drive lines in the admin note with them', () => {
  const other = item({ thisPc: false, kind: 'url', location: 'http://other:9000' }, { freePercent: 61 });
  const plain = areaCards(other, pc(), when, 'UTC', undefined, null, NOW).find((c) => c.id === 'disk');
  assert.equal(plain.note, '61% free. Recording stops below 10% free.');
  assert.equal(plain.disks, undefined);
  const facts = statusFacts(plain, other, pc(), 'unknown', 'unknown', 'UTC', (v) => v ?? '', {});
  assert.equal(facts[0][1], 'Not named by the recorder', 'today\'s other-server wording');
  assert.deepEqual(detailButtons(plain, other, pc(), 'unknown', 'unknown', false).map((b) => b.key), ['admin']);
  // This PC's drives route is never read for another server; its own status rows are.
  const withRows = { ...other, facts: { ...other.facts, disks: { mode: 'selected', rows: [D(), share({ state: 'unreachable', reason: 'notFound', freePercent: undefined, freeBytes: undefined, totalBytes: undefined })] } } };
  const card = areaCards(withRows, pc(), when, 'UTC', undefined, view(drive('Z', 1, 2)), NOW).find((c) => c.id === 'disk');
  assert.equal(card.disks.places.length, 2);
  assert.equal(card.disks.places[0].name, 'D:');
  const note = noteFor('web-b', [card]);
  assert.match(note, /Drives and paths watched \(2\):/);
  assert.match(note, /\\\\fileserver\\backups can't be read \(Windows says: not found\)/);
  assert.match(note, /Recording stops only if D: is below 10% free\./);
  assert.match(note, /cannot be read from the recorder PC\. Please check the share name/);
});

test('FID-22 ages read like the prototype', () => {
  assert.equal(ageText('2026-12-06T10:03:30Z', NOW), 'just now');
  assert.equal(ageText('2026-12-06T10:00:00Z', NOW), '4 min ago');
  assert.equal(ageText('2026-12-06T07:00:00Z', NOW), '3 h ago');
  assert.equal(ageText('2026-12-03T10:00:00Z', NOW), '3 days ago');
  assert.equal(ageText(undefined, NOW), '');
});

test('free space is floored: 349.6 of 550.5 GB is 63%, never 64%', () => {
  const { testResult } = loadTypeScript('src/lib/blackboxDisks.ts');
  const r = testResult({ path: 'D:\\x', type: 'folder', state: 'ok', freeBytes: 349.6 * GB, totalBytes: 550.5 * GB }, { recording: 'x' });
  assert.match(r.text, /63%/);
  assert.doesNotMatch(r.text, /64%/);
});
