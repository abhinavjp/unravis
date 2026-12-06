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
  assert.equal(copy.textConsentCancel, 'Do not keep it');
  assert.equal(copy.textUntick(true, 7), 'Text already kept is deleted the next time the recorder starts.');
  assert.equal(copy.textUntick(false, 14), 'Text already kept stays until it is older than 14 days.');
});

/* ------------------------------------------------------------------------------- W8 wiring: the request, the consent gate and the untick words */

const picker = loadTypeScript('src/lib/blackboxPicker.ts');
const sqlWords = loadTypeScript('src/lib/blackboxSql.ts');

test('W8 the patch on each base (Standard, Everything, Deep, Custom) carries queryText and the size and keeps the base', () => {
  for (const base of ['standard', 'everything', 'deep']) {
    const out = m.toRecorderSettings(catalog, 'sql', tickText(base, 4000));
    assert.equal(out.profile, base, base);
    assert.equal(out.queryText, true, base);
    assert.equal(out.queryTextMaxChars, 4000, base);
  }
  // Custom: Standard with one check taken off, then text (which ticks Heaviest queries). That matches no set, so it is Custom, still measured from Standard.
  // The text is a flag and never a check.
  let custom = m.toggle(catalog, 'sql', m.selectionFor(catalog, 'sql', 'standard', 500), 'locks', false).selection;
  custom = m.toggle(catalog, 'sql', custom, 'qtext', true).selection;
  const out = m.toRecorderSettings(catalog, 'sql', custom);
  assert.equal(out.profile, 'standard');
  assert.equal(out.queryText, true);
  assert.equal(out.queryTextMaxChars, 500);
  assert.deepEqual(out.checks, ['qhash']);
  assert.equal(m.describeSelection(catalog, 'sql', custom).pick, 'custom');
});

test('W8 consent is required: the request carries nothing for the row until Keep query text was pressed', () => {
  const sel = tickText('standard', 2000);
  assert.equal(m.queryTextNeedsConsent('sql', sel), true);
  const asked = picker.recordRequestOf(catalog, 'sql', sel);
  assert.ok(!('confirmQueryText' in asked) && !('textSize' in asked));
  // The save routine stops on needs-consent before it sends anything (see BlackboxRecordPick.save), so the shape above is never posted.
  assert.match(require('node:fs').readFileSync(require('node:path').join(__dirname, '..', 'src/components/BlackboxRecordPick.svelte'), 'utf8'), /if \(queryTextNeedsConsent\(area, draft\)\) \{[^}]*return false;/);
});

test('W8 request shape: qtext in tick, confirmQueryText true and the size, on every base', () => {
  for (const base of ['standard', 'everything', 'deep']) {
    const sel = m.withTextConsent(tickText(base, 1000), true);
    const body = picker.recordRequestOf(catalog, 'sql', sel);
    assert.equal(body.area, 'sql'); assert.equal(body.startingPoint, base);
    assert.ok(body.tick.includes('qtext'), base);
    assert.equal(body.confirmQueryText, true);
    assert.ok([500, 1000, 2000, 4000].includes(body.textSize));
    assert.equal(body.textSize, 1000);
  }
  const sized = m.withTextConsent(tickText('deep', 4000), true);
  assert.equal(picker.recordRequestOf(catalog, 'sql', sized).textSize, 4000);
  // Unticked: the plain request of before, and the row is not in it.
  const off = picker.recordRequestOf(catalog, 'sql', m.selectionFor(catalog, 'sql', 'deep'));
  assert.deepEqual(Object.keys(off).sort(), ['area', 'startingPoint', 'tick', 'untick']);
  assert.ok(!off.tick.includes('qtext'));
  // Other areas never carry it.
  assert.deepEqual(Object.keys(picker.recordRequestOf(catalog, 'redis', m.selectionFor(catalog, 'redis', 'standard'))).sort(), ['area', 'startingPoint', 'tick', 'untick']);
});

test('W8 the box is tickable on the status screen: query text is no longer held', () => {
  assert.deepEqual(picker.heldIds('sql'), []);
  assert.deepEqual(picker.heldIds('recorder'), ['counters']);
});

test('W8 untick words follow what the recorder reports: deleted at the next start, or kept until it ages out (keepDays, else 7)', () => {
  const purge = { recorderCapabilities: ['sql.perItemChecks', 'sql.textPurge'], settings: { keepDays: 14 } };
  const plain = { recorderCapabilities: ['sql.perItemChecks'], settings: { keepDays: 14 } };
  assert.equal(sqlWords.queryTextLine(true, false, purge), 'Text already kept is deleted the next time the recorder starts.');
  assert.equal(sqlWords.queryTextLine(true, false, plain), 'Text already kept stays until it is older than 14 days.');
  assert.equal(sqlWords.queryTextLine(true, false, { settings: {} }), 'Text already kept stays until it is older than 7 days.');
  assert.equal(sqlWords.queryTextLine(true, false, undefined), 'Text already kept stays until it is older than 7 days.');
  assert.equal(sqlWords.queryTextLine(true, false, { recorderCapabilities: ['sql.textPurge'], settings: { keepDays: 0 } }), 'Text already kept is deleted the next time the recorder starts.');
  assert.equal(sqlWords.queryTextLine(true, false, { settings: { keepDays: 0 } }), 'Text already kept stays until it is older than 7 days.');
});

test('W8 after a save with the box on, the line is "Query text is now recorded."; with no change to the box, nothing is added', () => {
  assert.equal(sqlWords.queryTextLine(false, true), 'Query text is now recorded.');
  assert.equal(sqlWords.queryTextLine(true, true), 'Query text is now recorded.');
  assert.equal(sqlWords.queryTextLine(false, false, { recorderCapabilities: ['sql.textPurge'] }), '');
});
