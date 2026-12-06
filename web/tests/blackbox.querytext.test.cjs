const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// W8 (FID-10): Text of the heaviest queries is a real tick, with a size and a consent step. Model part only, on a small stand-in catalog
// (the server's catalog.json is not needed). The e2e twin (tick, confirm, save, untick) is not here: it needs the running app.

const m = loadTypeScript('src/lib/blackboxChecks.ts');
const copy = loadTypeScript('src/lib/copy/blackboxChecksCopy.ts').CK_TEXT;

const item = (id, kind, extra = {}) => ({ id, kind, group: kind === 'always' ? '' : 'g', label: id, plain: id + '.', cost: 'Light', cadence: '', figures: [], needs: [], needsRight: '', mergedNote: '', ...extra });
const catalog = { areas: {
  sql: {
    startingPoints: [
      { id: 'standard', label: 'Standard', plain: '', itemIds: ['locks'] },
      { id: 'everything', label: 'Everything', plain: '', itemIds: ['locks', 'qhash', 'x'] },
      { id: 'deep', label: 'Deep', plain: '', itemIds: ['locks', 'qhash', 'y'] }
    ],
    groups: [{ id: 'g', label: 'G' }],
    items: [item('base', 'always'), item('locks', 'check'), item('qhash', 'check'), item('x', 'check'), item('y', 'check'), item('qtext', 'flag', { needs: ['qhash'] })]
  },
  redis: { startingPoints: [{ id: 'standard', label: 'Standard', plain: '', itemIds: [] }], groups: [], items: [] },
  mongo: { startingPoints: [{ id: 'standard', label: 'Standard', plain: '', itemIds: [] }], groups: [], items: [] },
  recorder: { startingPoints: [{ id: 'standard', label: 'Standard', plain: '', itemIds: [] }], groups: [], items: [] }
} };
const tickText = (base, size) => {
  let sel = m.selectionFor(catalog, 'sql', base);
  if (size) sel = m.withTextSize(sel, size);
  return m.toggle(catalog, 'sql', sel, 'qtext', true).selection;
};

test('W8 text ticked on Standard keeps the person\'s base, never Deep, and carries qhash and the size', () => {
  const out = m.toRecorderSettings(catalog, 'sql', tickText('standard', 2000));
  assert.equal(out.profile, 'standard');
  assert.equal(out.queryText, true);
  assert.equal(out.queryTextMaxChars, 2000);
  assert.ok(out.checks.includes('qhash'));
  assert.ok(!out.checks.includes('qtext'));
});

test('W8 text ticked on Everything and on Deep keeps that profile with the size', () => {
  for (const base of ['everything', 'deep']) {
    assert.deepEqual(m.toRecorderSettings(catalog, 'sql', tickText(base, 500)), { profile: base, queryText: true, queryTextMaxChars: 500 });
  }
});

test('W8 no text means no text keys, and unticking text that was on writes queryText false', () => {
  const sel = m.selectionFor(catalog, 'sql', 'standard');
  assert.deepEqual(m.toRecorderSettings(catalog, 'sql', sel), { profile: 'standard' });
  assert.deepEqual(m.toRecorderSettings(catalog, 'sql', sel, { textWasOn: true }), { profile: 'standard', queryText: false });
  assert.deepEqual(m.toRecorderSettings(catalog, 'sql', sel, { textWasOn: false }), { profile: 'standard' });
});

test('W8 consent: nothing is sent until Keep query text was pressed, then confirmQueryText and the size', () => {
  const sel = tickText('standard', 4000);
  assert.equal(m.queryTextNeedsConsent('sql', sel), true);
  assert.deepEqual(m.queryTextRequest('sql', sel), {});
  const kept = m.withTextConsent(sel, true);
  assert.equal(m.queryTextNeedsConsent('sql', kept), false);
  assert.deepEqual(m.queryTextRequest('sql', kept), { confirmQueryText: true, textSize: 4000 });
});

test('W8 consent is asked again after the row is unticked and ticked, and never sent for an unticked row or another area', () => {
  const kept = m.withTextConsent(tickText('deep'), true);
  const off = m.toggle(catalog, 'sql', kept, 'qtext', false).selection;
  assert.deepEqual(m.queryTextRequest('sql', off), {});
  assert.equal(m.queryTextNeedsConsent('sql', off), false);
  const again = m.toggle(catalog, 'sql', off, 'qtext', true).selection;
  assert.equal(m.queryTextNeedsConsent('sql', again), true);
  assert.deepEqual(m.queryTextRequest('redis', kept), {});
});

test('W8 consent is not read back from saved settings', () => {
  const sel = m.fromRecorderSettings(catalog, 'sql', { sql: { profile: 'deep', queryText: true, queryTextMaxChars: 2000 } });
  assert.equal(sel.ticks.qtext, true);
  assert.equal(sel.textSize, 2000);
  assert.ok(!sel.textConsent);
});

test('W8 qtext is no longer held, whatever the screen passes; other held rows stay held', () => {
  assert.deepEqual(m.lockedIds(['qtext', 'counters']), ['counters']);
  assert.equal(copy.heldNote.qtext, undefined);
});

test('W8 words: the consent note is the catalogue sentence, plain, with the two buttons and the done line', () => {
  assert.match(copy.textConsent, /^Query text can show what people searched for or typed\./);
  assert.match(copy.textConsent, /Table and column names still show\.$/);
  assert.equal(copy.textConsentKeep, 'Keep query text');
  assert.equal(copy.textKept, 'Query text is now recorded.');
  assert.match(copy.textUntick(7), /older than 7 days\.$/);
  assert.doesNotMatch(copy.textUntick(null), /stays/);
});
