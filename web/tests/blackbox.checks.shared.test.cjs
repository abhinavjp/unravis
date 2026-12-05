const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const test = require('node:test');
const { loadTypeScript } = require('./helpers/loadTs.cjs');

// BBCK-7 cross-check: the web model and the Go port (internal/blackbox/items/selection_test.go) run the same cases from
// internal/blackbox/items/testdata/selection-cases.json. This side proves the file still says what the web model does, so the two
// ports cannot drift apart without one of the two tests failing. Stand-in data only: no recorder was involved.

const dir = path.resolve(__dirname, '..', '..', 'internal', 'blackbox', 'items');
const catalog = JSON.parse(fs.readFileSync(path.join(dir, 'catalog.json'), 'utf8'));
const cases = JSON.parse(fs.readFileSync(path.join(__dirname, '../../internal/blackbox/items/testdata/selection-cases.json'), 'utf8'));
const m = loadTypeScript('src/lib/blackboxChecks.ts');
const ticked = (sel) => Object.keys(sel.ticks).filter((k) => sel.ticks[k]).sort();

for (const c of cases.fromSettings) {
  test('BBCK-7 shared case, read: ' + c.name, () => {
    const s = m.fromRecorderSettings(catalog, c.area, c.saved);
    assert.deepEqual({ basedOn: s.basedOn, ticked: ticked(s), textSize: s.textSize }, c.expect);
  });
}

for (const c of cases.toSettings) {
  test('BBCK-7 shared case, write: ' + c.name, () => {
    const ticks = Object.fromEntries(catalog.areas[c.area].items.filter((i) => i.kind !== 'always').map((i) => [i.id, c.ticked.includes(i.id)]));
    const out = m.toRecorderSettings(catalog, c.area, { basedOn: c.basedOn, pinned: false, ticks, textSize: 1000 });
    assert.deepEqual(out, c.expect);
  });
}
