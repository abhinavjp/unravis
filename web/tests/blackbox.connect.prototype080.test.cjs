const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BL-AUD-080: words the approved prototype web/prototype/recorder-connect.html shows and the build lacked, where no newer
// approved prototype says otherwise for the same place. Each test checks the prototype still has the line and that the
// built place reads it.
const root = path.join(__dirname, '..');
const read = (p) => fs.readFileSync(path.join(root, p), 'utf8');
const proto = read('prototype/recorder-connect.html');
const { START_TEXT } = loadTypeScript('src/lib/copy/startCopy.ts');
const { TOUR_TEXT } = loadTypeScript('src/lib/copy/blackboxTourCopy.ts');
const { MONGOX_TEXT } = loadTypeScript('src/lib/copy/blackboxMongoConnectCopy.ts');

test('BL-AUD-080 start screen: the create card is called Start with your logs', () => {
  assert.ok(proto.includes('<h3 id="c3">Start with your logs</h3>'));
  assert.ok(read('prototype/scheduled-cadence.html').includes('Start with your logs'), 'the other approved prototype with this card agrees');
  assert.equal(START_TEXT.createTitle, 'Start with your logs');
  assert.equal(START_TEXT.createButton, 'Create a new case', 'the button keeps the prototype word');
  assert.match(read('src/components/StartScreen.svelte'), /<h3 id="card-create">\{START_TEXT\.createTitle\}<\/h3>/);
});

test('BL-AUD-080 tour: Skip tour says Esc closes it and the tour comes back later', () => {
  assert.ok(proto.includes('title="Press Esc to close and see the tour later">Skip tour</button>'));
  assert.equal(TOUR_TEXT.skipHint, 'Press Esc to close and see the tour later');
  assert.match(read('src/components/Tour.svelte'), /class="quiet-button tour-btn tour-skip"[^\n]*title=\{T\.skipHint\}[^\n]*>\{T\.skip\}<\/button>/);
});

test('BL-AUD-080 Mongo connect: a wide user is named truly (more than read), with the prototype advice, and the accept tick still asks', () => {
  // The prototype says "This user can write." but the recorder calls a user wide for any right beyond its read list
  // (internal/bbmongo/privileges.go), not only for writing. So the true "can do more than read" stays; the conflict with
  // the prototype and docs/prototypes/contracts/recorder-connect.md ("wide (Mongo account can write)") is listed for nachi.
  assert.ok(proto.includes("const T_WIDE = 'This user can write. The recorder should have its own read-only user.';"));
  assert.equal(MONGOX_TEXT.wide, 'This MongoDB user can do more than read. The recorder should have its own read-only user. Only continue if you accept that.');
  assert.ok(!/can write/.test(MONGOX_TEXT.wide), 'no claim that the user can write');
  // The popup's own accept tick (docs/prototypes/drift/recorder-connect-mongo.md) still needs its reason next to it.
  assert.match(MONGOX_TEXT.wide, /Only continue if you accept that\.$/);
  const v = read('src/components/BlackboxMongoConnect.svelte');
  assert.match(v, /section\.kind === 'wide' \? T\.wide/);
});
