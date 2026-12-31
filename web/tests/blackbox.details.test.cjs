const assert = require('node:assert/strict');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

const catalog = require('../../internal/blackbox/items/catalog.json');
const { RECORD_GROUPS } = loadTypeScript('src/lib/blackboxCatalogue.ts');
const { lintScreenStrings } = loadTypeScript('src/lib/copy/copylint.ts');
const { deck } = loadTypeScript('src/lib/copy/deck.ts');

test('BL-132: the Details sentences of every area pass the screen copy lint', () => {
  const entries = [];
  for (const [area, { items }] of Object.entries(catalog.areas)) {
    for (const item of items) {
      item.details.forEach((d, i) => {
        for (const part of ['what', 'why', 'watch', 'stored']) entries.push({ id: `${area}.${item.id}.${i}.${part}`, text: d[part] });
      });
    }
  }
  assert.deepEqual(lintScreenStrings(entries, deck), []);
});

test('BL-132: the recorder rows say the same as the recorder catalogue', () => {
  const known = new Map(RECORD_GROUPS.flatMap((g) => g.figures).map((f) => [f.label, f.details]));
  let same = 0;
  for (const item of catalog.areas.recorder.items) {
    item.figures.forEach((label, i) => {
      if (!known.has(label)) return;
      assert.deepEqual(item.details[i], { ...known.get(label) }, label);
      same++;
    });
  }
  assert.ok(same > 30);
});
