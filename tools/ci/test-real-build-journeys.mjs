// Self-test of tools/ci/check-real-build-journeys.mjs, and the real repo. Run: node tools/ci/test-real-build-journeys.mjs
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { checkJourneySpecs, parseJourneys, idsIn, testsIn, backlogIdsOf, specNumber } from './check-real-build-journeys.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');

const MD = [
  '# Real-build journeys',
  '',
  '| # | Task | Expected clicks | Done when | State |',
  '|---|---|---|---|---|',
  '| 0 | not a journey row: it sits before the Journeys heading | a | b | c |',
  '',
  '## Journeys',
  '',
  '| # | Task (what the person says) | Expected clicks | Done when the person sees | State at 2026-12-02 |',
  '|---|---|---|---|---|',
  '| 1 | "Check it." | Home > More > Blackbox | works | NOT REACHED: BBCHK-3 (REACH-10). The button is not |',
  '| 2 | "Add a file." | Home > More > Add files | listed | Reached. Needs the owner\'s live run (IMPZ-5) |',
  '| 3 | "Update." | Home > More > Updates | the version | Built |',
  '',
  '## Adding a journey',
  '',
  '| 9 | a table row after the section is not a journey either | a | b | c |'
].join('\n');

const BACKLOG = new Set(['BBCHK-3', 'REACH-10', 'IMPZ-5', 'REACH-8']);

const spec1 = `import { test } from '../support/fixtures';
test('REACH-8: journey 1, the boxes answer', async ({ page }) => {});
test.skip('REACH-8: journey 1, on the first screen, BBCHK-3 (REACH-10): not built', async () => {});
`;
const spec2 = `test('REACH-8: journey 2, the file is read', async ({ page }) => {});
test.skip("REACH-8: journey 2, the live run, IMPZ-5: needs the owner's PC", async () => {});
`;
const spec3 = 'test(`REACH-8: journey 3, the version shows`, async ({ page }) => {});\n';
const good = () => [
  { file: 'reach-journey-01.spec.ts', text: spec1 },
  { file: 'reach-journey-02.spec.ts', text: spec2 },
  { file: 'reach-journey-03.spec.ts', text: spec3 }
];
const run = (specs, md = MD, ids = BACKLOG) => checkJourneySpecs({ journeysMd: md, specs, backlogIds: ids }).map((p) => p.code + ':' + p.where);

// Parsing: only rows under "## Journeys" count; the State cell and its ids are kept.
const journeys = parseJourneys(MD);
assert.deepEqual(journeys.map((j) => j.n), [1, 2, 3]);
assert.equal(journeys[0].notReached, true);
assert.deepEqual(journeys[0].ids, ['BBCHK-3', 'REACH-10']);
assert.deepEqual(journeys[1].ids, ['IMPZ-5']);
assert.equal(journeys[1].notReached, false);
assert.deepEqual(journeys[2].ids, []);
assert.throws(() => parseJourneys('# no table here\n'), /no journeys/);
assert.throws(() => parseJourneys('## Journeys\n\n| 1 | a | b | c | d |\n| 1 | a | b | c | d |\n'), /journey 1 is listed twice/);

// Ids, titles, skips, backlog ids and file numbers.
assert.deepEqual(idsIn('BL-CONNAI-3 (BL-CONNAI-3, group connect-ai), IMPZ-2, BL-349 and REACH-8: x; rc.78 is not an id'), ['BL-CONNAI-3', 'IMPZ-2', 'BL-349', 'REACH-8']);
assert.deepEqual(testsIn(spec1).map((t) => [t.title, t.skipped]), [['REACH-8: journey 1, the boxes answer', false], ['REACH-8: journey 1, on the first screen, BBCHK-3 (REACH-10): not built', true]]);
assert.deepEqual(testsIn('test.describe("x", () => {}); test.use({}); test.skip(process.platform !== "win32", "REACH-8 runs on Windows");').map((t) => [t.title, t.skipped, t.reason]),
  [[null, true, 'REACH-8 runs on Windows']]);
assert.deepEqual([...backlogIdsOf('- [ ] **REACH-8** [Guard] x\n- [x] **BL-CONNAI-3** y\nprose **NOT-AN-ITEM** z\n')], ['REACH-8', 'BL-CONNAI-3']);
assert.equal(specNumber('reach-journey-07.spec.ts'), 7);
assert.equal(specNumber('reach-journey-7.spec.ts'), null);
assert.equal(specNumber('other.spec.ts'), null);

// The good set passes.
assert.deepEqual(run(good()), []);

// A journey with no spec fails.
assert.deepEqual(run(good().filter((s) => s.file !== 'reach-journey-03.spec.ts')), ['missing-spec:journey 3']);
// A spec for a journey that is not in the file fails, and so does a file in the folder that is not named like a journey spec.
assert.deepEqual(run([...good(), { file: 'reach-journey-18.spec.ts', text: "test('REACH-8: journey 18, x', async () => {});\n" }]), ['unknown-journey:reach-journey-18.spec.ts']);
assert.deepEqual(run([...good(), { file: 'journey-four.spec.ts', text: '' }]), ['bad-name:journey-four.spec.ts']);
// A spec with no test fails.
assert.deepEqual(run(good().map((s) => s.file === 'reach-journey-03.spec.ts' ? { ...s, text: '// nothing yet\n' } : s)), ['no-test:reach-journey-03.spec.ts']);
// Every title says REACH-8 and its own journey number.
assert.deepEqual(run(good().map((s) => s.file === 'reach-journey-03.spec.ts' ? { ...s, text: "test('journey 3, the version shows', async () => {});\n" } : s)), ['bad-title:reach-journey-03.spec.ts']);
assert.deepEqual(run(good().map((s) => s.file === 'reach-journey-03.spec.ts' ? { ...s, text: "test('REACH-8: journey 2, the version shows', async () => {});\n" } : s)), ['wrong-journey:reach-journey-03.spec.ts']);
// A skip must name a backlog id that exists, in its title or its reason.
assert.deepEqual(run(good().map((s) => s.file === 'reach-journey-03.spec.ts' ? { ...s, text: spec3 + "test.skip('REACH-8: journey 3, the live part: later', async () => {});\n" } : s)),
  ['skip-without-id:reach-journey-03.spec.ts']);
assert.deepEqual(run(good().map((s) => s.file === 'reach-journey-03.spec.ts' ? { ...s, text: spec3 + "test.skip('REACH-8: journey 3, the live part, NOPE-99: later', async () => {});\n" } : s)),
  ['unknown-id:reach-journey-03.spec.ts']);
assert.deepEqual(run(good().map((s) => s.file === 'reach-journey-03.spec.ts' ? { ...s, text: spec3 + "test.fixme('REACH-8: journey 3, later', async () => {});\n" } : s)),
  ['skip-without-id:reach-journey-03.spec.ts']);
assert.deepEqual(run(good().map((s) => s.file === 'reach-journey-02.spec.ts' ? { ...s, text: spec2 + "test.skip(true, 'no id here');\n" } : s)), ['skip-without-id:reach-journey-02.spec.ts']);
// An id that the State cell names must be in the spec, so a skip carries it.
assert.deepEqual(run(good().map((s) => s.file === 'reach-journey-02.spec.ts' ? { ...s, text: "test('REACH-8: journey 2, the file is read', async () => {});\n" } : s)), ['state-id-missing:reach-journey-02.spec.ts']);
// A NOT REACHED journey needs a skipped test that names its first id; a comment alone is not enough.
assert.deepEqual(run(good().map((s) => s.file === 'reach-journey-01.spec.ts' ? { ...s, text: "// BBCHK-3 REACH-10\ntest('REACH-8: journey 1, the boxes answer', async () => {});\n" } : s)), ['not-reached-not-skipped:reach-journey-01.spec.ts']);
// Two specs for one journey is not possible with one file name per number; the same number twice in one folder listing is refused.
assert.deepEqual(run([...good(), good()[2]]), ['duplicate-spec:reach-journey-03.spec.ts']);

// The real repo: every journey of docs/prototypes/REAL-BUILD-JOURNEYS.md has its spec in tools/e2e/journeys, and the CLI says so.
const cli = spawnSync(process.execPath, [path.join(root, 'tools/ci/check-real-build-journeys.mjs')], { cwd: root, encoding: 'utf8' });
assert.equal(cli.status, 0, cli.stdout + cli.stderr);
assert.match(cli.stdout, /^real-build journeys: \d+ journeys, \d+ specs, ok\n$/);

console.log('test-real-build-journeys ok');
