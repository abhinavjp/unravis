const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// W8: wording and phone fixes of the Connect Mongo popup and its status card.
const read = (p) => fs.readFileSync(path.join(__dirname, '..', p), 'utf8');
const { MONGOX_TEXT: T } = loadTypeScript('src/lib/copy/blackboxMongoConnectCopy.ts');
const { MONGOC_TEXT } = loadTypeScript('src/lib/copy/blackboxMongoCopy.ts');
const { BBS_TEXT } = loadTypeScript('src/lib/copy/blackboxStatusCopy.ts');
const { techCards } = loadTypeScript('src/lib/blackboxStatus.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');
const popup = read('src/components/BlackboxMongoConnect.svelte');

const BUTTONS = ['Test and list databases', 'Test again', 'Check again', 'Connect', 'Fix sign-in', 'Make the read-only user'];
const strings = [...Object.values(MONGOC_TEXT.line), ...Object.values(MONGOC_TEXT.cardLine), T.scriptMissing, T.nextLocked, T.removedNoCheck];

test('no Mongo sentence tells the user to press a button that does not exist', () => {
  for (const s of strings) {
    for (const m of s.matchAll(/[Pp]ress (?:“([^”]+)”|(Connect|Fix sign-in|Check again|Check))/g)) {
      const name = m[1] || m[2];
      assert.ok(BUTTONS.includes(name), s + ' -> ' + name);
    }
  }
});

test('denied says what to do and names the button on screen', () => {
  assert.match(T.scriptMissing, /Ask the owner of the MongoDB server/);
  assert.match(T.scriptMissing, /“Test and list databases”/);
  assert.doesNotMatch(T.scriptMissing, /script is not ready/);
  assert.match(MONGOC_TEXT.line.denied, /Ask the owner of the MongoDB server/);
});

test('not-trusted line is plain: no port, no sorted out', () => {
  assert.match(MONGOC_TEXT.line.notTrusted, /^Something other than MongoDB is answering where MongoDB should be, so the recorder sent no login\./);
  assert.doesNotMatch(MONGOC_TEXT.line.notTrusted, /port|sorted out/i);
});

test('the locked note is hidden once a result shows or the server asked for the tick', () => {
  assert.match(popup, /plan\.note && !\(plan\.note === T\.nextLocked && \(result !== '' \|\| wideAsked\)\)/);
  assert.equal(T.nextLocked, 'Next unlocks after a successful test. Press “Test and list databases” first.');
});

test('the card lines name the card button, and MongoDB reads the same everywhere', () => {
  const pc = { available: true, scanned: true, installed: true, running: true, listed: true, mongoState: 'credential-needed', settings: { name: 'a', targets: [], mongo: { port: 27017 } } };
  const c = techCards({ id: 'a', name: 'a', thisPc: true }, pc, (x) => x).find((x) => x.id === 'mongo');
  assert.equal(c.action.label, 'Connect');
  assert.match(c.note, /Press Connect, then “Make the read-only user”/);
  assert.doesNotMatch(c.note, /below/);
  assert.equal(BBS_TEXT.mongoTitle, 'MongoDB');
  // BBFLOW-5: the short word is gone from every sentence a person reads.
  for (const s of [...strings, BBS_TEXT.mongoNote, ...Object.values(MONGOC_TEXT.chip)]) assert.doesNotMatch(s, /Mongo(?!DB)/, s);
});

test('the new lines pass the copy lint', () => {
  assert.deepEqual(lintScreenStrings(strings.map((text, i) => ({ id: 'w8.' + i, text })), deck.terms), []);
});

test('the result is scrolled into view on the dialog scroll area, focus unchanged', () => {
  assert.match(popup, /resultEl\?\.focus\(\{ preventScroll: true \}\);\s*resultEl\?\.scrollIntoView\(\{ block: 'nearest', behavior: 'auto' \}\)/);
});
