const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { areaCards, headlineOf, statusRow } = loadTypeScript('src/lib/blackboxAreas.ts');
const { blackboxAreasCopyEntries } = loadTypeScript('src/lib/copy/blackboxAreasCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const when = (iso) => 'at ' + iso;
const item = (over = {}, facts = {}, state = {}) => ({ id: 'a', name: 'web-a', thisPc: true, state: { state: 'running', tone: 'good', label: 'Running', detail: '', readiness: 'Ready', ...state }, facts: { name: 'web-a', host: 'h', intervalSeconds: 10, state: 'running', files: 12, samples: 5, gaps: 0, freePercent: 61, keepDays: 14, ...facts }, ...over });
const pc = (extra = {}) => ({ available: true, scanned: true, installed: true, running: true, listed: true, sqlInstalled: true, sqlRunning: true, settings: { name: 'web-a', targets: [] }, ...extra });
const ids = (cards) => cards.map((c) => c.id);

test('BBST-1 the cards come in the approved order: recorder first, the area cards after the databases', () => {
  const cards = areaCards(item({}, { sql: { enabled: true, state: 'on', lastOK: '2026-11-27T09:00:00Z' } }), pc({ redisState: 'ok', mongoState: 'ok' }), when, 'London time (GMT+0)');
  assert.deepEqual(ids(cards), ['recorder', 'sql', 'redis', 'mongo', 'disk', 'gaps', 'files', 'tz']);
});

test('BBST-1 old recorders keep all eight cards and mark readings they do not provide', () => {
  const cards = areaCards(item({ facts: undefined, thisPc: false }), pc(), when, 'UTC');
  assert.equal(cards.length, 8);
  assert.deepEqual(cards.filter((c) => c.word === 'Not read').map((c) => c.id), ['disk', 'gaps', 'files']);
});

test('BBST-1 disk space: warns under 20 percent free and is bad when the recorder stopped for the drive', () => {
  const card = (facts, state) => areaCards(item({}, facts, state), pc(), when, 'UTC').find((c) => c.id === 'disk');
  assert.equal(card({ freePercent: 61 }).tone, 'good');
  assert.equal(card({ freePercent: 12 }).tone, 'warn');
  assert.equal(card({ freePercent: 4 }, { state: 'disk-low', tone: 'bad' }).word, 'Too full');
  assert.equal(card({ freePercent: 12 }, { state: 'disk-low', tone: 'warn' }).word, 'Getting full');
  assert.equal(card({ freePercent: undefined }).word, 'Not read');
});

test('BBST-1 gaps and files read the recorder facts only', () => {
  const find = (id, facts) => areaCards(item({}, facts), pc(), when, 'UTC').find((c) => c.id === id);
  assert.equal(find('gaps', { gaps: 0 }).word, 'None');
  assert.equal(find('gaps', { gaps: 2 }).note, '2 gaps.');
  assert.equal(find('gaps', { gaps: 2, longestGapSeconds: 180 }).note, '2 gaps, longest 3 min.');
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

test('BBST-1 the drawer uses the short headline and the reading and storage figures', () => {
  const local = item({}, { bytes: 104857600, maxGB: 2, sql: { state: 'denied' } });
  const cards = areaCards(local, pc(), when, 'UTC');
  assert.equal(headlineOf(cards, local).text, '1 thing needs you: SQL Server');
  assert.deepEqual(statusRow(cards, local, '3 Dec, 16:14'), {
    word: 'SQL needs you', tone: 'bad', on: true, line: 'Last reading 3 Dec, 16:14. 100 MB of 2 GB used.'
  });
});

test('BBST-1 the copy passes the copy lint', () => {
  assert.deepEqual(lintScreenStrings(blackboxAreasCopyEntries(), deck.terms), []);
});

test('LIM-2 another server never takes this PC\'s SQL, Redis or MongoDB trouble, and never reads Redis or MongoDB facts a remote Blackbox does not send', () => {
  // This PC is in trouble on all three; the other server reports SQL off and (as a future payload would) Redis and MongoDB facts.
  const remote = item({ thisPc: false }, { sql: { enabled: false, state: 'off' }, redis: { state: 'refused' }, mongo: { state: 'down' } });
  const cards = areaCards(remote, pc({ sqlState: 'needs-grant', redisState: 'password-refused', mongoState: 'auth-refused' }), when, 'UTC');
  const by = (id) => cards.find((c) => c.id === id);
  assert.notEqual(by('sql').word, 'No access', 'this PC\'s missing SQL grant must not paint another server\'s SQL card');
  assert.equal(by('sql').tone === 'bad', false);
  for (const id of ['redis', 'mongo']) {
    assert.match(by(id).word, /Not known from here/);
    assert.equal(by(id).tone, 'idle');
  }
});
