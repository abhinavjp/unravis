// Checks that the doctor gate's /fixes catalogue (built-fixtures.mjs FIX_CATALOGUE)
// matches internal/blackbox/doctor_fix.go (fixCatalogue) in actions, order, and titles.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { FIX_CATALOGUE } from './gates/blackbox-doctor-journey/built-fixtures.mjs';

const goPath = new URL('../../internal/blackbox/doctor_fix.go', import.meta.url);
const goSrc = readFileSync(goPath, 'utf8');

// Read Fix... constant values (e.g. FixStartRecorder FixAction = "start-recorder").
const actionConsts = new Map();
for (const m of goSrc.matchAll(/\b(Fix[A-Za-z0-9]+)\s+FixAction\s*=\s*"([^"]+)"/g)) {
  actionConsts.set(m[1], m[2]);
}
assert.ok(actionConsts.size > 0, 'No FixAction constants found in doctor_fix.go');

// Slice the var fixCatalogue = []FixSpec{ ... } block.
const startIdx = goSrc.indexOf('var fixCatalogue = []FixSpec{');
assert.ok(startIdx >= 0, 'fixCatalogue not found in doctor_fix.go');
const endIdx = goSrc.indexOf('\n}', startIdx);
assert.ok(endIdx > startIdx, 'End of fixCatalogue not found in doctor_fix.go');
const block = goSrc.slice(startIdx, endIdx);

// Extract each entry's Action constant and Title string in file order.
const goEntries = [];
for (const m of block.matchAll(/Action:\s*(Fix[A-Za-z0-9]+),[\s\S]*?Title:\s*"((?:\\.|[^"\\])*)"/g)) {
  const action = actionConsts.get(m[1]);
  assert.ok(action, `Unknown FixAction constant: ${m[1]}`);
  const title = JSON.parse(`"${m[2]}"`);
  goEntries.push({ action, title });
}

assert.ok(goEntries.length > 0, 'No entries parsed from fixCatalogue');

const builtEntries = FIX_CATALOGUE.map(({ action, title }) => ({ action, title }));

assert.deepEqual(
  builtEntries,
  goEntries,
  'built-fixtures.mjs FIX_CATALOGUE does not match internal/blackbox/doctor_fix.go fixCatalogue'
);

console.log(`ok: doctor gate FIX_CATALOGUE matches doctor_fix.go (${goEntries.length} actions)`);
