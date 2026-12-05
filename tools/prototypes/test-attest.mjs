import { test } from 'node:test';
import assert from 'node:assert/strict';
import { matches, treeHash } from './treehash.mjs';
import { buildAttestation } from './attest.mjs';
const screen = { slug: 'test', prototype: 'docs/prototypes/registry.json', builtGlobs: ['tools/prototypes/treehash.mjs'] };
const report = { states: 2, pass: 2, fail: 0, missing: 0, unreproducible: 0, uncoveredControls: 0, capsHit: 0 };
test('globs distinguish directories and support recursive patterns', () => {
  assert.ok(matches('a/b/c.ts', 'a/**/*.ts')); assert.ok(matches('a/c.ts', 'a/**/*.ts'));
  assert.ok(!matches('a/b/c.ts', 'a/*.ts')); assert.ok(!matches('a/fileXts', 'a/*.ts'));
});
test('clean report produces attestation and all dirty reports refuse', () => {
  const result = buildAttestation(screen, report, ['matches','matches'], 'local-report');
  assert.equal(result.gate.verdictsTotal, 2); assert.equal(result.builtTreeHash, treeHash(screen.builtGlobs));
  for (const k of ['fail','missing','unreproducible','uncoveredControls','capsHit']) assert.throws(() => buildAttestation(screen, {...report, [k]: 1}, ['matches','matches'], 'x'));
  assert.throws(() => buildAttestation(screen, report, ['matches','different'], 'x'));
  assert.throws(() => buildAttestation(screen, report, ['matches'], 'x'));
});
test('object-map verdicts, structural counts, and unapproved deviations', () => {
  const map = { a: { verdict: 'matches' }, b: { verdict: 'structural' } };
  const ok = buildAttestation(screen, { ...report, deviations: [{ id: 'DEV-1', approved: true }] }, map, 'x');
  assert.equal(ok.gate.verdictsMatches, 1); assert.equal(ok.gate.verdictsStructural, 1);
  assert.throws(() => buildAttestation(screen, { ...report, deviations: [{ id: 'DEV-1', approved: false }] }, map, 'x'), /DEV-1/);
  assert.throws(() => buildAttestation(screen, report, { a: { verdict: 'matches' }, b: { verdict: '' } }, 'x'));
});
