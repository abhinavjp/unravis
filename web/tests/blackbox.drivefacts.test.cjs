const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { driveLetterOf, readDrive, withDriveFacts } = loadTypeScript('src/lib/blackboxDriveFacts.ts');
const { areaCards } = loadTypeScript('src/lib/blackboxAreas.ts');

// The drives of the owner's PC as the app read them on 5 Dec (D: is the recordings drive).
const drives = [
  { letter: 'C', label: 'Windows', type: 'fixed', system: true, freeBytes: 21611188224, totalBytes: 448572420096 },
  { letter: 'D', label: 'NonWindows', type: 'fixed', system: false, freeBytes: 312272900096, totalBytes: 550501347328 }
];
const item = (facts) => ({ id: 'w', name: 'web', kind: 'folder', location: 'D:\UnravisBlackbox', canon: 'x', thisPc: true, hasKey: false, addedAt: '', state: { state: 'running', tone: 'good', label: 'Running', detail: '' }, facts });
const pc = { available: true, scanned: true, installed: true, running: true, listed: true, settings: { folder: 'D:\UnravisBlackbox', minFreePercent: 10 } };
const when = (iso) => iso;
const folderOf = (i) => pc.settings.folder ?? i.location;
const diskCard = (i) => areaCards(i, pc, when, 'UTC').find((c) => c.id === 'disk');

test('FID-5 a drive letter is read from a folder, a share has none', () => {
  assert.equal(driveLetterOf('D:\UnravisBlackbox'), 'D');
  assert.equal(driveLetterOf('d:/x'), 'D');
  assert.equal(driveLetterOf('\\srv\share'), '');
  assert.equal(driveLetterOf(undefined), '');
});

test('FID-5 free space of a listed drive is a percent and GB, an unlisted or unsized drive is nothing', () => {
  assert.deepEqual(readDrive(drives, 'd'), { letter: 'D', freePercent: 56.7, freeGB: 312.3 });
  assert.equal(readDrive(drives, 'E'), undefined);
  assert.equal(readDrive([{ ...drives[1], totalBytes: null }], 'D'), undefined);
});

test('FID-5 a status without the recorder\'s free-space reading gets the drive\'s, so the card is not "Not read" beside a known drive', () => {
  const missing = item({ name: 'web', intervalSeconds: 15, bytes: 141632680, maxGB: 2 });
  assert.equal(diskCard(missing).word, 'Not read');
  const filled = withDriveFacts([missing], readDrive(drives, 'D'), folderOf)[0];
  assert.equal(filled.facts.freePercent, 56.7);
  assert.equal(filled.facts.freeGB, 312.3);
  const card = diskCard(filled);
  assert.notEqual(card.word, 'Not read');
  assert.match(card.note, /57%/);
});

test('FID-5 the recorder\'s own reading wins, another drive and a Blackbox that is not this PC are left alone', () => {
  const own = item({ name: 'web', freePercent: 40.2, freeGB: 100 });
  assert.equal(withDriveFacts([own], readDrive(drives, 'D'), folderOf)[0].facts.freePercent, 40.2);
  const elsewhere = { ...item({ name: 'web' }), thisPc: false };
  assert.equal(withDriveFacts([elsewhere], readDrive(drives, 'D'), folderOf)[0].facts.freePercent, undefined);
  const otherDrive = item({ name: 'web' });
  assert.equal(withDriveFacts([otherDrive], readDrive(drives, 'C'), folderOf)[0].facts.freePercent, undefined);
  assert.equal(withDriveFacts([item(undefined)], readDrive(drives, 'D'), folderOf)[0].facts, undefined);
});

const { detailSay } = loadTypeScript('src/lib/blackboxDetail.ts');
const cardOf = (state, id, ...rest) => areaCards(item({ freePercent: 57 }), { ...pc, settings: rest.length ? rest[0] : pc.settings, redisState: state, mongoState: state }, when, 'UTC').find((c) => c.id === id);

test('FID-5 the Redis detail does not say "Not found" while its card says the recorder has not reported', () => {
  // Settings read, nothing set up: "Not set up" with the Set up button, never "Not read".
  const unset = cardOf('unknown', 'redis');
  assert.equal(unset.word, 'Not set up');
  assert.equal(unset.action.label, 'Set up');
  // Set up but silent: "No report", amber, Check again.
  const silent = cardOf('unknown', 'redis', { ...pc.settings, redis: { port: 6379 } });
  assert.equal(silent.word, 'No report');
  assert.equal(silent.tone, 'warn');
  assert.equal(silent.action.label, 'Check again');
  // Settings unreadable: "No report", idle.
  const unread = cardOf('unknown', 'redis', undefined);
  assert.equal(unread.word, 'No report');
  assert.equal(unread.tone, 'idle');
  assert.equal(unread.action.label, 'Check again');
  for (const card of [silent, unread]) {
    assert.notEqual(card.word, 'Not read');
    const say = detailSay(card, item({ freePercent: 57 }), pc, 'setup', 'on');
    assert.match(say, /has not reported on Redis yet/);
    assert.doesNotMatch(say, /Not found/);
  }
});

test('FID-5 a service the recorder found absent still says "Not found on this PC"', () => {
  const absent = cardOf('not-installed', 'mongo');
  assert.equal(absent.word, 'Not set up');
  assert.match(detailSay(absent, item({ freePercent: 57 }), pc, 'setup', 'on'), /^Not found on this PC\./);
});

const { statusFacts } = loadTypeScript('src/lib/blackboxDetail.ts');

test('FID-5 another server that reports free space but no drive letter does not show "Drive: Not read"', () => {
  const remote = { ...item({ freePercent: 63, freeGB: 349.6 }), thisPc: false, kind: 'url', location: 'http://10.0.0.5:7788' };
  const card = areaCards(remote, pc, when, 'UTC').find((c) => c.id === 'disk');
  const row = statusFacts(card, remote, pc, 'setup', 'on', 'UTC', when, {}).find(([name]) => name === 'Drive');
  assert.ok(row, 'the Drive row is still there, as in the prototype');
  assert.equal(row[1], 'Not named by the recorder');
});
