const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { areaCards, headlineOf } = loadTypeScript('src/lib/blackboxAreas.ts');
const { blackboxAreasCopyEntries } = loadTypeScript('src/lib/copy/blackboxAreasCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const when = (iso) => 'at ' + iso;
const item = (over = {}, facts = {}, state = {}) => ({ id: 'a', name: 'web-a', thisPc: true, state: { state: 'running', tone: 'good', label: 'Running', detail: '', readiness: 'Ready', ...state }, facts: { name: 'web-a', host: 'h', intervalSeconds: 10, state: 'running', files: 12, samples: 5, gaps: 0, freePercent: 61, keepDays: 14, ...facts }, ...over });
const pc = (extra = {}) => ({ available: true, scanned: true, installed: true, running: true, listed: true, sqlInstalled: true, sqlRunning: true, settings: { name: 'web-a', targets: [] }, ...extra });
const ids = (cards) => cards.map((c) => c.id);

test('BBST-1 the cards come in the approved order: recorder first, the area cards after the databases', () => {
  const cards = areaCards(item({}, { sql: { enabled: true, state: 'on', lastOK: '2026-11-27T09:00:00Z' } }), pc({ redisState: 'ok', mongoState: 'ok' }), when, 'London time (GMT+0)');
  assert.deepEqual(ids(cards).slice(0, 4), ['recorder', 'sql', 'redis', 'mongo']);
  assert.deepEqual(ids(cards).slice(4, 8), ['disk', 'gaps', 'tz', 'files']);
  assert.equal(ids(cards)[ids(cards).length - 1], 'sites');
});

test('BBST-1 a part that was not read gets no card, and a Blackbox with no facts keeps only the recorder and the zone', () => {
  const cards = areaCards(item({ facts: undefined, thisPc: false }), pc(), when, 'UTC');
  assert.ok(ids(cards).includes('recorder') && ids(cards).includes('tz'));
  assert.ok(!ids(cards).includes('disk') && !ids(cards).includes('gaps') && !ids(cards).includes('files'));
});

test('BBST-1 disk space: warns under 20 percent free and is bad when the recorder stopped for the drive', () => {
  const card = (facts, state) => areaCards(item({}, facts, state), pc(), when, 'UTC').find((c) => c.id === 'disk');
  assert.equal(card({ freePercent: 61 }).tone, 'good');
  assert.equal(card({ freePercent: 12 }).tone, 'warn');
  assert.equal(card({ freePercent: 4 }, { state: 'disk-low', tone: 'bad' }).word, 'Too full');
  assert.equal(card({ freePercent: undefined }), undefined);
});

test('BBST-1 gaps and files read the recorder facts only', () => {
  const find = (id, facts) => areaCards(item({}, facts), pc(), when, 'UTC').find((c) => c.id === id);
  assert.equal(find('gaps', { gaps: 0 }).word, 'None');
  assert.match(find('gaps', { gaps: 2 }).note, /2 stretches/);
  assert.match(find('files', { files: 12, keepDays: 14 }).note, /12 files, kept 14 days/);
  assert.equal(find('files', { unread: 1 }).tone, 'warn');
});

test('BBST-1 the headline names what needs the person and never hides a stopped recorder', () => {
  const head = (it, p) => { const cards = areaCards(it, p, when, 'UTC'); return headlineOf(cards, it); };
  assert.equal(head(item(), pc()).text, 'Nothing needs you now');
  const stopped = head(item({}, {}, { state: 'stopped', tone: 'bad' }), pc({ redisState: 'password-refused' }));
  assert.equal(stopped.text, 'Recording is stopped');
  assert.match(stopped.sub, /Also needs you: Redis/);
  const one = head(item(), pc({ redisState: 'password-refused' }));
  assert.equal(one.text, '1 thing needs you: Redis');
  const two = head(item(), pc({ redisState: 'password-refused', mongoState: 'auth-refused' }));
  assert.equal(two.text, '2 things need you: Redis and MongoDB');
});

test('BBST-1 the copy passes the copy lint', () => {
  assert.deepEqual(lintScreenStrings(blackboxAreasCopyEntries(), deck.terms), []);
});
