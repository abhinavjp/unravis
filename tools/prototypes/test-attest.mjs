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
test('a real gate report needs one matching verdict per state, and approved deviations', () => {
  const states = [{ id: 'a', theme: 'dark', viewport: '1440', status: 'PASS', pairHash: 'p1', builtHash: 'b1' }, { id: 'b', theme: 'dark', viewport: '1440', status: 'PASS', pairHash: 'p2', builtHash: 'b2' }];
  const real = { mode: 'compare', incomplete: false, states, uncoveredControls: [], capsHit: [], summary: { states: 2, pass: 2, fail: 0, missing: 0, unreproducible: 0 }, deviations: [{ id: 'DEV-1', approved: true }] };
  const verdicts = { 'a|dark|1440': { verdict: 'matches', pairHash: 'p1', builtHash: 'b1' }, 'b|dark|1440': { verdict: 'matches', pairHash: 'p2', builtHash: 'b2' } };
  assert.equal(buildAttestation(screen, real, verdicts, 'r').gate.verdictsMatches, 2);
  assert.throws(() => buildAttestation(screen, { ...real, deviations: [{ id: 'DEV-1', approved: false }] }, verdicts, 'r'), /awaiting approval/);
  assert.throws(() => buildAttestation(screen, real, { ...verdicts, 'b|dark|1440': { verdict: 'matches', pairHash: 'old', builtHash: 'b2' } }, 'r'));
  assert.throws(() => buildAttestation(screen, { ...real, incomplete: true }, verdicts, 'r'));
});
test('structural-only verdicts count separately and still need every deviation approved', () => {
  const flat = { states: 2, pass: 2, fail: 0, missing: 0, unreproducible: 0, uncoveredControls: 0, capsHit: 0 };
  const ok = buildAttestation(screen, flat, ['matches', 'structural'], 'x');
  assert.equal(ok.gate.verdictsMatches, 1); assert.equal(ok.gate.verdictsStructural, 1);
  assert.throws(() => buildAttestation(screen, { ...flat, deviations: [{ id: 'DEV-1', approved: false }] }, ['matches', 'structural'], 'x'), /DEV-1/);
  assert.throws(() => buildAttestation(screen, flat, ['matches', ''], 'x'));
});
