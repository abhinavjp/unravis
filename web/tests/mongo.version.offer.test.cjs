// BL-AUD-061: the MongoDB version offer, as the approved prototype docs/prototypes/mongo-version-offer draws it (owner answer
// BL-AUD-061.offer, 22 Dec 2026: approved as drawn, with the hold on). The parser takes only the documented shape, so a broken answer
// offers no Accept; the words are the prototype's.
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const { parseMongoChange, mongoChangeWords, mongoAcceptedWords } = loadTypeScript('src/lib/mongoChange.ts');
const repo = path.resolve(__dirname, '..', '..');
const prototype = fs.readFileSync(path.join(repo, 'docs', 'prototypes', 'mongo-version-offer', 'mongo-version-offer-PROTOTYPE.html'), 'utf8');

const good = { key: 'a1b2c3d4e5f60718', label: 'Old payroll Mongo', from: '3.4', to: '4.4', driver: 'the main MongoDB driver' };
const message = 'MongoDB on Old payroll Mongo changed from 3.4 to 4.4. Unravis read it with its MongoDB 3.4 path. MongoDB 4.4 needs the main MongoDB driver. Unravis does not switch drivers without your decision, so the source was not opened.';

test('the offer keeps only the documented shape', () => {
  assert.deepEqual(parseMongoChange(good), good);
  for (const bad of [null, 'x', {}, { ...good, key: 'NOT-HEX' }, { ...good, key: '' }, { ...good, from: '3.4.24' }, { ...good, to: 7 }, { ...good, label: '' }, { ...good, driver: '' }, { ...good, label: 'x'.repeat(201) }]) {
    assert.equal(parseMongoChange(bad), undefined, JSON.stringify(bad));
  }
});

test('the offer and the accepted note read as the prototype draws them', () => {
  const words = mongoChangeWords(good, message);
  assert.equal(words.head, 'MongoDB on Old payroll Mongo changed from 3.4 to 4.4.');
  assert.ok(prototype.includes('<b>' + words.head + '</b>'), 'the bold line is the prototype\'s');
  assert.ok(prototype.includes(words.body), 'the reason is the prototype\'s');
  assert.equal(mongoAcceptedWords(good), 'Accepted. Unravis now reads this server with the main MongoDB driver.');
  assert.ok(prototype.includes(mongoAcceptedWords(good)));
  // A message that does not start with the line is shown whole under it, never cut.
  assert.equal(mongoChangeWords(good, 'Something else.').body, 'Something else.');
});

test('the drawer draws the offer with Accept and open and Not now, and the source list the version line and the notice', () => {
  const drawer = fs.readFileSync(path.join(__dirname, '..', 'src', 'components', 'ConnectionsDrawer.svelte'), 'utf8');
  assert.match(drawer, /data-mongo-accept onclick=\{acceptMongoOffer\}[^>]*>Accept and open</);
  assert.match(drawer, /data-mongo-not-now onclick=\{declineMongoOffer\}[^>]*>Not now</);
  for (const word of ['Accept and open', 'Not now', 'main driver', 'Unravis reads it the same way as before.', 'Unravis reads MongoDB 4.4 or newer, so it cannot read this server. Nothing was changed on the server.']) {
    assert.ok(prototype.includes(word), word);
  }
  const popover = fs.readFileSync(path.join(__dirname, '..', 'src', 'components', 'SourcePopover.svelte'), 'utf8');
  assert.match(popover, /MongoDB \{source\.mongo\.generation\}, \{source\.mongo\.driver\}/);
  assert.match(popover, /data-source-mongo-notice>\{source\.mongo\.notice\}/);
});
