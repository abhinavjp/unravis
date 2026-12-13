const assert = require('node:assert/strict');
const test = require('node:test');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { areaCards } = loadTypeScript('src/lib/blackboxAreas.ts');
const { mongoRemoteLine } = loadTypeScript('src/lib/blackboxMongo.ts');
const { BBA_TEXT, blackboxAreasCopyEntries } = loadTypeScript('src/lib/copy/blackboxAreasCopy.ts');
const { FORM } = loadTypeScript('src/lib/copy/blackboxConnectionCopy.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

// BL-1040: the "Another server (accepted)" mark and paragraph. The words are the approved prototype's.
const ADDR = 'uk-01-mongo.example.test:27017';
const when = (iso) => (iso ? '3 Dec, 16:14' : '');
const item = (thisPc = true) => ({ id: 'a', name: 'web-a', thisPc, state: { state: 'running', tone: 'good', label: 'Running', detail: '', readiness: 'Ready' }, facts: { name: 'web-a', host: 'h', intervalSeconds: 10, state: 'running', files: 12, samples: 5, gaps: 0, freePercent: 61, keepDays: 14 } });
const pc = (extra = {}) => ({ available: true, scanned: true, installed: true, running: true, listed: true, settings: { name: 'web-a', targets: [] }, mongoState: 'ok', ...extra });
const mongo = (p, it = item()) => areaCards(it, p, when, 'UTC').find((c) => c.id === 'mongo');

test('the card says Another server (accepted) only while the answer carries mongoAcceptedRemote', () => {
  assert.equal(BBA_TEXT.mongoRemoteMark, 'Another server (accepted)');
  assert.equal(mongo(pc({ mongoAcceptedRemote: { address: ADDR } })).mark, 'Another server (accepted)');
  assert.equal(mongo(pc()).mark, undefined);
  assert.equal(areaCards(item(), pc({ mongoAcceptedRemote: { address: ADDR } }), when, 'UTC').filter((c) => c.mark).length, 1);
});

test('the mark follows the card in every state and never shows for another server\'s Blackbox', () => {
  const r = { address: ADDR };
  assert.equal(mongo(pc({ mongoState: 'down', mongoAcceptedRemote: r })).mark, 'Another server (accepted)');
  assert.equal(mongo(pc({ mongoState: 'auth-refused', mongoAcceptedRemote: r })).mark, 'Another server (accepted)');
  assert.equal(mongo(pc({ mongoAcceptedRemote: r }), item(false)).mark, undefined);
});

test('the paragraph names the address, the Encryption words and the date', () => {
  const at = '2026-12-03T16:14:00Z';
  for (const [mode, words] of Object.entries(FORM.encWords)) {
    assert.equal(mongoRemoteLine(pc({ mongoAcceptedRemote: { address: ADDR, tlsMode: mode, acceptedAt: at } }), when),
      `This PC reads ${ADDR} over the network. ${words}. Processor and disk figures are still this PC’s. Accepted on 3 Dec.`);
  }
});

test('a date or mode that is not given is left out, never guessed', () => {
  const line = (r) => mongoRemoteLine(pc({ mongoAcceptedRemote: r }), when);
  assert.equal(line({ address: ADDR }), `This PC reads ${ADDR} over the network. Processor and disk figures are still this PC’s.`);
  assert.equal(line({ address: ADDR, tlsMode: 'surprise' }), line({ address: ADDR }));
  assert.equal(line({ address: ADDR, acceptedAt: '2026-12-03T16:14:00Z' }), `This PC reads ${ADDR} over the network. Processor and disk figures are still this PC’s. Accepted on 3 Dec.`);
  assert.equal(mongoRemoteLine(pc(), when), '');
  assert.equal(mongoRemoteLine(undefined, when), '');
});

test('the words pass the copy lint and the screen shows them (mark on the card, paragraph in the detail)', () => {
  assert.deepEqual(lintScreenStrings(blackboxAreasCopyEntries(), deck.terms), []);
  const read = (f) => fs.readFileSync(path.join(__dirname, '..', 'src', 'components', f), 'utf8');
  assert.match(read('BlackboxStatusOverview.svelte'), /\{#if card\.mark\}<span class="mark">\{card\.mark\}<\/span>\{\/if\}/);
  assert.match(read('BlackboxStatusDetail.svelte'), /id === 'mongo' && remoteLine/);
});
