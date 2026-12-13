const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { areaCards, headlineOf, needsYou, statusRow } = loadTypeScript('src/lib/blackboxAreas.ts');
const { blackboxStatusCopyEntries } = loadTypeScript('src/lib/copy/blackboxStatusCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const when = (iso) => 'at ' + iso;
const item = (over = {}) => ({ id: 'a', name: 'web-a', thisPc: true, state: { state: 'running', tone: 'good', label: 'Running', detail: '', readiness: 'Ready' }, facts: { name: 'web-a', host: 'h', intervalSeconds: 10, state: 'running', files: 12, samples: 5, gaps: 0, freePercent: 61, keepDays: 14, sql: { enabled: true, state: 'on', lastOK: '2026-11-27T09:00:00Z' } }, ...over });
const pc = (extra = {}, settings = { name: 'web-a', targets: [] }) => ({ available: true, scanned: true, installed: true, running: true, listed: true, sqlInstalled: true, sqlRunning: true, settings, ...extra });
const by = (cards, id) => cards.find((c) => c.id === id);
const cardsOf = (p, it = item()) => areaCards(it, p, when, 'UTC');
const NOT_READ = 'Not read';
const NO_REPORT_NOTE = (n) => `Unravis is set to record ${n}, but the recorder has sent nothing about it lately. Press Check again. If it stays like this, restart the recorder.`;

test('not set up: Not set up, grey, Set up button that opens the Connect pop-up / Redis step, not counted', () => {
  const cards = cardsOf(pc({ redisState: 'unknown', mongoState: 'unknown' }));
  for (const id of ['redis', 'mongo']) {
    const c = by(cards, id);
    assert.deepEqual([c.word, c.tone, c.note, c.action, c.change], ['Not set up', 'idle', 'Not set up on this PC. Set it up only if you use it.', { label: 'Set up' }, id]);
    assert.equal(needsYou(c), false);
  }
  assert.equal(headlineOf(cards, item()).text, 'Nothing needs you now');
  // No state at all behaves the same.
  assert.equal(by(cardsOf(pc()), 'mongo').word, 'Not set up');
  assert.equal(by(cardsOf(pc()), 'redis').word, 'Not set up');
});

test('set up (settings block) but the recorder state is unknown: No report, warn, Check again, counts as needs-you', () => {
  const cards = cardsOf(pc({ redisState: 'unknown', mongoState: 'unknown' }, { name: 'web-a', targets: [], redis: { port: 6379 }, mongo: { port: 27017 } }));
  const redis = by(cards, 'redis'), mongo = by(cards, 'mongo');
  assert.deepEqual([redis.word, redis.tone, redis.note, redis.action], ['No report', 'warn', NO_REPORT_NOTE('Redis'), { label: 'Check again' }]);
  assert.deepEqual([mongo.word, mongo.tone, mongo.note, mongo.action], ['No report', 'warn', NO_REPORT_NOTE('MongoDB'), { label: 'Check again' }]);
  assert.ok(needsYou(redis) && needsYou(mongo));
  const head = headlineOf(cards, item());
  assert.equal(head.tone, 'warn');
  assert.equal(head.text, '2 things need you: Redis and MongoDB');
  assert.equal(statusRow(cards, item(), 'x').word, 'Redis and MongoDB need you');
  // The collector switched on counts as set up too.
  const viaCollector = cardsOf(pc({ redisState: 'unknown' }, { name: 'web-a', targets: [], collectors: { 'redis.info': { on: true } } }));
  assert.equal(by(viaCollector, 'redis').word, 'No report');
});

test('a saved MongoDB login or accepted other server but state unknown: No report', () => {
  assert.equal(by(cardsOf(pc({ mongoState: 'unknown', mongoHasCredential: true })), 'mongo').word, 'No report');
  const remote = cardsOf(pc({ mongoState: undefined, mongoAcceptedRemote: { address: 'uk-01-mongo.example.test:27017' } }));
  assert.equal(by(remote, 'mongo').word, 'No report');
  assert.equal(by(remote, 'mongo').note, NO_REPORT_NOTE('MongoDB'));
  assert.equal(headlineOf(remote, item()).text, '1 thing needs you: MongoDB');
});

test('the recorder says down: the existing No answer is still shown', () => {
  const cards = cardsOf(pc({ redisState: 'down', mongoState: 'down' }, { name: 'web-a', targets: [], redis: { port: 6380 }, mongo: { port: 27018 } }));
  assert.deepEqual([by(cards, 'redis').word, by(cards, 'redis').tone, by(cards, 'redis').note], ['No answer', 'bad', 'Nothing answered at localhost:6380.']);
  assert.equal(by(cards, 'mongo').word, 'No answer');
});

test('the recorder says recording: still Recording', () => {
  const cards = cardsOf(pc({ redisState: 'ok', mongoState: 'ok' }, { name: 'web-a', targets: [], redis: {}, mongo: {} }));
  assert.equal(by(cards, 'redis').word, 'Recording');
  assert.equal(by(cards, 'mongo').word, 'Recording');
});

test('the word Not read never shows on a Redis, MongoDB or SQL card of this PC', () => {
  const fixtures = [
    [pc({ redisState: 'unknown', mongoState: 'unknown' }), item()],
    [pc(), item()],
    [pc({}, { name: 'web-a', targets: [], redis: {}, mongo: {} }), item()],
    [pc({ redisState: 'unknown', mongoState: 'unknown', mongoHasCredential: true }), item()],
    // The app could not read the settings at all.
    [pc({ redisState: 'unknown', mongoState: 'unknown', settings: undefined }), item()],
    // SQL running but with no report from the recorder.
    [pc({ redisState: 'unknown', mongoState: 'unknown' }), item({ facts: undefined })]
  ];
  for (const [p, it] of fixtures) {
    for (const c of cardsOf(p, it).filter((x) => ['sql', 'redis', 'mongo'].includes(x.id))) {
      assert.notEqual(c.word, NOT_READ, c.id);
      assert.ok(!c.note.includes('Nothing was read yet'), c.id);
    }
  }
  // Settings unread: honest "No report" with Check again, never a claim of Not set up.
  const unread = by(cardsOf(pc({ redisState: 'unknown', mongoState: 'unknown', settings: undefined })), 'redis');
  assert.deepEqual([unread.word, unread.tone, unread.action], ['No report', 'idle', { label: 'Check again' }]);
  assert.match(unread.note, /recorder/);
  assert.match(unread.note, /could not read/);
});

test('another server whose facts are unknown keeps Not known from here', () => {
  const cards = cardsOf(pc(), item({ thisPc: false, facts: undefined }));
  for (const id of ['redis', 'mongo']) assert.equal(by(cards, id).word, 'Not known from here');
});

test('the new copy passes the copy lint', () => {
  const entries = blackboxStatusCopyEntries();
  assert.deepEqual(lintScreenStrings(entries, deck.terms), []);
});
