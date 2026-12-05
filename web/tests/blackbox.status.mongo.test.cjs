const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { techCards } = loadTypeScript('src/lib/blackboxStatus.ts');
const { blackboxStatusCopyEntries, BBS_TEXT } = loadTypeScript('src/lib/copy/blackboxStatusCopy.ts');
const { MONGOC_TEXT } = loadTypeScript('src/lib/copy/blackboxMongoCopy.ts');
const { BB_REFUSAL } = loadTypeScript('src/lib/copy/blackboxCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

const when = (iso) => 'at ' + iso;
const read = (...p) => fs.readFileSync(path.join(__dirname, '..', ...p), 'utf8');
const item = (thisPc = true) => ({ id: 'a', name: 'web-a', thisPc });
const pc = (extra = {}, mongo = { port: 27018 }) => ({ available: true, scanned: true, installed: true, running: true, listed: true, settings: { name: 'web-a', targets: [], redis: { port: 6379 }, mongo }, ...extra });
const card = (p, it = item()) => techCards(it, p, when).find((c) => c.id === 'mongo');

const CASES = [
  ['ok', 'recording', 'good', 'Manage'],
  ['no-credential-needed', 'recording', 'good', 'Manage'],
  ['credential-needed', 'none', 'warn', 'Connect'],
  ['auth-refused', 'refused', 'warn', 'Fix sign-in'],
  ['down', 'down', 'warn', 'Check again'],
  ['wide', 'wide', 'warn', 'Fix sign-in'],
  ['denied', 'denied', 'warn', 'Fix sign-in'],
  ['not-trusted', 'notTrusted', 'warn', 'Check again']
];

for (const [state, key, tone, label] of CASES) {
  test('Mongo card for state ' + state, () => {
    const c = card(pc({ mongoState: state }));
    assert.equal(c.word, MONGOC_TEXT.chip[key]);
    assert.equal(c.tone, tone);
    assert.equal(c.sub, 'Port 27018');
    assert.equal(c.note, MONGOC_TEXT.cardLine[key] ?? MONGOC_TEXT.line[key]);
    assert.deepEqual(c.action, { label });
  });
}

test('not-installed and unknown show no card unless the settings name Mongo', () => {
  for (const state of ['not-installed', 'unknown', undefined]) {
    assert.equal(card(pc({ mongoState: state }, null)), undefined, String(state));
    const c = card(pc({ mongoState: state }));
    assert.equal(c.word, BBS_TEXT.mongoSet); assert.equal(c.tone, 'idle'); assert.equal(c.action, undefined);
  }
});

test('the card is for this PC only, and sits between redis and sites', () => {
  const remote = card(pc({ mongoState: 'ok' }), item(false));
  assert.equal(remote.word, 'Not known from here', 'another server never shows this PC state, only that it is not known');
  assert.equal(remote.action, undefined); assert.equal(remote.help, 'mongo'); assert.equal(remote.change, undefined);
  assert.deepEqual(techCards(item(), pc({ mongoState: 'ok' }), when).map((c) => c.id).filter((i) => i !== 'sql'), ['redis', 'mongo', 'sites']);
});

test('the last good read is formatted by the callback', () => {
  const c = card(pc({ mongoState: 'ok', mongoSay: 'Mongo answered.', mongoLastOK: '2026-12-01T09:00:00Z' }));
  assert.equal(c.note, 'Mongo answered.');
  assert.equal(c.sub, 'Port 27018 · Last good read at 2026-12-01T09:00:00Z');
});

test('the new copy passes the copy lint', () => {
  const entries = blackboxStatusCopyEntries();
  entries.push({ id: 'refusal.mongo-not-trusted', text: BB_REFUSAL['mongo-not-trusted'] }, { id: 'mongoc.notTrusted', text: MONGOC_TEXT.line.notTrusted }, { id: 'mongoc.notTrustedChip', text: MONGOC_TEXT.chip.notTrusted });
  assert.deepEqual(lintScreenStrings(entries, deck.terms), []);
});

test('the cards and the panel mount the Mongo popup like the Redis one', () => {
  const cards = read('src', 'components', 'BlackboxStatusDetail.svelte');
  assert.match(cards, /\{#if c\.action && onMongo && c\.id === 'mongo'\}/);
  assert.match(cards, /data-card-action="mongo"/);
  const panel = read('src', 'components', 'BlackboxPanel.svelte');
  assert.match(panel, /import MongoConnect from '\.\/BlackboxMongoConnect\.svelte'/);
  assert.match(panel, /onMongo=\{\(el\) => \{ mongoOpener = el; mongoFix = false; mongoOpen = true; \}\}/);
  assert.match(panel, /<MongoConnect \{thisPc\} open=\{mongoOpen\} fixEdit=\{mongoFix\}/);
  assert.match(panel, /mongoOpener\?\.focus\(\)/);
  assert.match(panel, /if \(!\(editItem\?\.thisPc && thisPc\.installed\)\) mongoOpen = false;/);
});
