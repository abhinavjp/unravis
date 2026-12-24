import { test } from 'node:test';
import assert from 'node:assert/strict';
import { matches, treeHash } from './treehash.mjs';
import { buildAttestation, checkPackets } from './attest.mjs';
import { mkdtempSync, writeFileSync, mkdirSync, readFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { sha256 } from './treehash.mjs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
const screen = { slug: 'test', prototype: 'docs/prototypes/registry.json', builtGlobs: ['tools/prototypes/treehash.mjs'] };
const report = { states: 2, pass: 2, fail: 0, missing: 0, unreproducible: 0, uncoveredControls: 0, capsHit: 0 };
test('globs distinguish directories and support recursive patterns', () => {
  assert.ok(matches('a/b/c.ts', 'a/**/*.ts')); assert.ok(matches('a/c.ts', 'a/**/*.ts'));
  assert.ok(!matches('a/b/c.ts', 'a/*.ts')); assert.ok(!matches('a/fileXts', 'a/*.ts'));
});
test('clean report produces attestation and all dirty reports refuse', () => {
  const result = buildAttestation(screen, report, ['matches','matches'], 'local-report');
  assert.equal(result.gate.verdictsTotal, 2); assert.equal(result.builtTreeHash, treeHash(screen.builtGlobs, 'HEAD'));
  for (const k of ['fail','missing','unreproducible','uncoveredControls','capsHit']) assert.throws(() => buildAttestation(screen, {...report, [k]: 1}, ['matches','matches'], 'x'));
  assert.throws(() => buildAttestation(screen, report, ['matches','different'], 'x'));
  assert.throws(() => buildAttestation(screen, report, ['matches'], 'x'));
});
test('a real gate report needs one matching verdict per state, and approved deviations', () => {
  const states = [{ id: 'a', theme: 'dark', viewport: '1440', status: 'PASS', pairHash: 'p1', builtHash: 'b1' }, { id: 'b', theme: 'dark', viewport: '1440', status: 'PASS', pairHash: 'p2', builtHash: 'b2' }];
  const real = { mode: 'compare', incomplete: false, protoSha256: sha256(readFileSync(screen.prototype)), states, uncoveredControls: [], capsHit: [], summary: { states: 2, pass: 2, fail: 0, missing: 0, unreproducible: 0 }, deviations: [{ id: 'DEV-1', approved: true }] };
  const verdicts = { 'a|dark|1440': { verdict: 'matches', pairHash: 'p1', builtHash: 'b1' }, 'b|dark|1440': { verdict: 'matches', pairHash: 'p2', builtHash: 'b2' } };
  assert.equal(buildAttestation(screen, real, verdicts, 'r').gate.verdictsMatches, 2);
  assert.throws(() => buildAttestation(screen, { ...real, deviations: [{ id: 'DEV-1', approved: false }] }, verdicts, 'r'), /awaiting approval/);
  assert.throws(() => buildAttestation(screen, real, { ...verdicts, 'b|dark|1440': { verdict: 'matches', pairHash: 'old', builtHash: 'b2' } }, 'r'));
  // A stale verdict for b that carries a's hashes (a has the same pictures b used to have) is not a verdict on b's current pictures.
  assert.throws(() => buildAttestation(screen, real, { ...verdicts, 'b|dark|1440': { verdict: 'matches', pairHash: 'p1', builtHash: 'b1' } }, 'r'), /state b\|dark\|1440 was given for other pictures/);
  assert.throws(() => buildAttestation(screen, { ...real, incomplete: true }, verdicts, 'r'));
  assert.throws(() => buildAttestation(screen, { ...real, protoSha256: 'another prototype' }, verdicts, 'r'), /different prototype/);
  assert.throws(() => buildAttestation(screen, { ...real, protoSha256: undefined }, verdicts, 'r'), /different prototype/);
  // The counts are read from the states: a summary that says everything passed cannot hide a failing state.
  const failing = { ...real, states: [{ ...states[0], status: 'FAIL' }, states[1]] };
  assert.throws(() => buildAttestation(screen, failing, verdicts, 'r'));
});
test('a run that reused earlier states is attested only when git said what changed, from a clean tree, at HEAD', () => {
  const states = [{ id: 'a', theme: 'dark', viewport: '1440', status: 'PASS', pairHash: 'p1', builtHash: 'b1', reused: true }];
  const verdicts = { 'a|dark|1440': { verdict: 'matches', pairHash: 'p1', builtHash: 'b1' } };
  const head = execFileSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
  const run = (incremental, extra = {}) => ({ mode: 'compare', incomplete: false, protoSha256: sha256(readFileSync(screen.prototype)), states, uncoveredControls: [], capsHit: [],
    summary: { states: 1 }, deviations: [], builtCommit: head, builtDirty: false, incremental, ...extra });
  assert.equal(buildAttestation(screen, run({ used: true, changedSource: 'git' }), verdicts, 'r').gate.states, 1);
  assert.equal(buildAttestation(screen, run({ used: false }), verdicts, 'r').gate.states, 1);
  assert.throws(() => buildAttestation(screen, run({ used: true, changedSource: 'file' }), verdicts, 'r'), /hand-written/);
  assert.throws(() => buildAttestation(screen, run({ used: true }), verdicts, 'r'), /hand-written/);
  assert.throws(() => buildAttestation(screen, run({ used: true, changedSource: 'git' }, { builtDirty: true }), verdicts, 'r'), /dirty/);
  assert.throws(() => buildAttestation(screen, run({ used: true, changedSource: 'git' }, { builtCommit: 'abc' }), verdicts, 'r'), /another commit/);
});
test('structural-only verdicts count separately and still need every deviation approved', () => {
  const flat = { states: 2, pass: 2, fail: 0, missing: 0, unreproducible: 0, uncoveredControls: 0, capsHit: 0 };
  const ok = buildAttestation(screen, flat, ['matches', 'structural'], 'x', undefined, true);
  assert.equal(ok.gate.verdictsMatches, 1); assert.equal(ok.gate.verdictsStructural, 1);
  assert.throws(() => buildAttestation(screen, { ...flat, deviations: [{ id: 'DEV-1', approved: false }] }, ['matches', 'structural'], 'x', undefined, true), /DEV-1/);
  assert.throws(() => buildAttestation(screen, flat, ['matches', ''], 'x'));
});
test('structural verdicts need an approved review scope', () => {
  const flat = { states: 2, pass: 2, fail: 0, missing: 0, unreproducible: 0, uncoveredControls: 0, capsHit: 0 };
  assert.throws(() => buildAttestation(screen, flat, ['matches', 'structural'], 'x'), /review scope/);
  assert.throws(() => buildAttestation(screen, flat, ['matches', 'structural'], 'x', undefined, false), /review scope/);
  assert.equal(buildAttestation(screen, flat, ['matches', 'structural'], 'x', undefined, true).gate.reviewScopeApproved, true);
  assert.ok(!('reviewScopeApproved' in buildAttestation(screen, flat, ['matches', 'matches'], 'x', undefined, true).gate));
});
function packetsFixture(rows, { strike = true } = {}) {
  const dir = mkdtempSync(join(tmpdir(), 'packets-'));
  const driftDir = join(dir, 'drift'); mkdirSync(driftDir);
  if (strike) writeFileSync(join(driftDir, 'D-2026-01-01-1-x.md'), '---\nid: D-2026-01-01-1\nstatus: open\n---\n# strike\n');
  const path = join(dir, 'x.packets.json');
  if (rows) writeFileSync(path, JSON.stringify({ slug: 'x', packets: rows }));
  return { s: { slug: 'x', packets: path }, driftDir };
}
test('packets: hubJob rows and lapse+review rows with a strike file pass', () => {
  const { s, driftDir } = packetsFixture([{ id: 'a', hubJob: 5 }, { id: 'b', lapse: 'D-2026-01-01-1', hubReviewJob: 7 }]);
  assert.deepEqual(checkPackets(s, driftDir), { count: 2, withHubJob: 1, withLapse: 1 });
  assert.equal(buildAttestation(screen, report, ['matches', 'matches'], 'r', { count: 2, withHubJob: 1, withLapse: 1 }).packets.count, 2);
});
test('packets: missing ledger, empty ledger, incomplete rows, unknown lapse and bad job ids fail', () => {
  let f = packetsFixture(null); assert.throws(() => checkPackets(f.s, f.driftDir), /missing/);
  f = packetsFixture([]); assert.throws(() => checkPackets(f.s, f.driftDir), /no packets/);
  f = packetsFixture([{ id: 'a' }]); assert.throws(() => checkPackets(f.s, f.driftDir), /needs hubJob/);
  f = packetsFixture([{ id: 'a', lapse: 'D-2026-01-01-1' }]); assert.throws(() => checkPackets(f.s, f.driftDir), /needs hubJob/);
  f = packetsFixture([{ id: 'a', lapse: 'D-9999-01-01-1', hubReviewJob: 7 }]); assert.throws(() => checkPackets(f.s, f.driftDir), /no strike file/);
  f = packetsFixture([{ id: 'a', lapse: 'D-2026-01-01-1', hubReviewJob: 7 }], { strike: false }); assert.throws(() => checkPackets(f.s, f.driftDir), /no strike file/);
  for (const bad of ['12', 1.5, 0, -3, null]) { f = packetsFixture([{ id: 'a', hubJob: bad }]); assert.throws(() => checkPackets(f.s, f.driftDir), /positive integer/); }
  f = packetsFixture([{ id: 'a', lapse: 'D-2026-01-01-1', hubReviewJob: 'x' }]); assert.throws(() => checkPackets(f.s, f.driftDir), /needs hubJob/);
});
test('packets: path defaults from the attestation path', () => {
  assert.throws(() => checkPackets({ slug: 'z', attestation: 'nowhere/z.attest.json' }), /nowhere\/z\.packets\.json/);
});
test('registry: the doctor journey is its own screen and every doctor file is in its own globs', async () => {
  const { readFileSync, existsSync } = await import('node:fs');
  const { execFileSync } = await import('node:child_process');
  const registry = JSON.parse(readFileSync('docs/prototypes/registry.json', 'utf8'));
  const doctor = registry.screens.find((s) => s.slug === 'blackbox-doctor-journey');
  assert.ok(doctor, 'blackbox-doctor-journey is registered');
  for (const key of ['prototype', 'contract']) assert.ok(existsSync(doctor[key]), key + ' exists');
  assert.equal(doctor.attestation, 'docs/prototypes/fidelity/blackbox-doctor-journey.attest.json');
  const files = execFileSync('git', ['ls-files', '-z', 'web/src'], { encoding: 'utf8' }).split('\0').filter(Boolean);
  const doctorFiles = files.filter((p) => /^web\/src\/(components\/BlackboxDoctor[^/]*\.svelte|lib\/blackboxDoctor[^/]*\.ts|lib\/copy\/blackboxDoctorCopy\.ts)$/.test(p));
  assert.ok(doctorFiles.length >= 11, 'the doctor files are found');
  // Taking a doctor file out of the screen's own globs (even while the wider blackbox-status globs still match it) fails here.
  for (const file of doctorFiles) assert.ok(doctor.builtGlobs.some((glob) => matches(file, glob)), file + ' is in the doctor screen builtGlobs');
  for (const glob of doctor.builtGlobs) assert.ok(files.some((p) => matches(p, glob)), glob + ' matches a file');
});
test('BL-1323: the hash of a committed screen reads every file with a fixed number of git programs', () => {
  const globs = ['tools/prototypes/**/*.mjs', 'tools/prototypes/testdata/**'];
  const show = (p) => execFileSync('git', ['show', `HEAD:${p}`], { windowsHide: true, maxBuffer: 64 * 1024 * 1024 });
  const paths = execFileSync('git', ['ls-tree', '-r', '-z', '--name-only', 'HEAD', 'tools/prototypes/'], { windowsHide: true }).toString().split('\0')
    .filter((p) => p && globs.some((g) => matches(p, g))).sort();
  assert.ok(paths.length > 20);
  const trace = join(mkdtempSync(join(tmpdir(), 'treehash-')), 'trace.txt');
  const before = process.env.GIT_TRACE2_EVENT;
  process.env.GIT_TRACE2_EVENT = trace;
  let hash;
  try { hash = treeHash(globs, 'HEAD'); } finally { if (before === undefined) delete process.env.GIT_TRACE2_EVENT; else process.env.GIT_TRACE2_EVENT = before; }
  assert.equal(hash, sha256(paths.map((p) => p + '\0' + sha256(show(p))).join('\n')));
  assert.equal(readFileSync(trace, 'utf8').split('\n').filter((l) => l.includes('"event":"start"')).length, 2);
});
test('BL-1323: file names that cannot be read are refused, not left out', () => {
  const dir = mkdtempSync(join(tmpdir(), 'treehash-names-'));
  // Its own GIT_DIR: an inherited one (a hook, a rebase) would point these commands at the real repository.
  const git = (args, input) => execFileSync('git', args, { cwd: dir, env: { ...process.env, GIT_DIR: dir }, input, windowsHide: true, stdio: ['pipe', 'pipe', 'pipe'] });
  git(['init', '-q', '--bare']);
  const entry = (byte, text) => Buffer.concat([Buffer.from(`100644 blob ${git(['hash-object', '-w', '--stdin'], text).toString().trim()}\tx`), Buffer.from([byte, 0])]);
  const tree = git(['mktree', '-z'], Buffer.concat([entry(0xfe, 'one'), entry(0xff, 'two')])).toString().trim();
  const before = process.env.GIT_DIR;
  process.env.GIT_DIR = dir;
  try { assert.throws(() => treeHash(['**'], tree), /not UTF-8/); } finally { if (before === undefined) delete process.env.GIT_DIR; else process.env.GIT_DIR = before; }
});
test('BL-1323: a screen pattern that matches no committed file still has a hash, and an unknown commit is refused', () => {
  assert.equal(treeHash(['no/such/folder/**'], 'HEAD'), sha256(''));
  assert.throws(() => treeHash(screen.builtGlobs, 'no-such-commit'));
});
