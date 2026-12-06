// Offline self-test of the matrix builder and checker, on a fake tree. node tools/factory/matrix/test-matrix.mjs
import assert from 'node:assert/strict';
import { buildMatrix, stringify, testPaths } from './lib/matrix.mjs';
import { check, ratchetGaps } from './check-matrix.mjs';

const MAP = {
  e2e: {
    areas: { alpha: { paths: ['web/src/a/**', 'web/src/a.ts'] }, beta: { paths: ['web/src/b/**'] }, 'no-e2e': { paths: ['web/lite/**'] } },
    specs: { 'one.spec.ts': ['alpha'], 'two.spec.ts': ['alpha', 'beta'] },
  },
  uiaudit: { areas: { alpha: ['a-*'], beta: ['b-*'], 'no-e2e': ['r-*'] } },
};
// Backlog: BL-1 ticked cites one.spec; BL-2 unticked cites a missing Go test; BL-3 has no Test.
const BACKLOG = [
  '## Section',
  '- [x] **BL-1** Shipped. Path: home > A; Test: tools/e2e/specs/one.spec.ts, internal/x/x_test.go',
  '- [ ] **BL-2** Open. Path: CLI: x; Test: internal/y/y_test.go',
  '- [ ] **BL-3** No test here.',
].join('\n');

function tree(over = {}) {
  const files = {
    'tools/ci/impact-map.json': JSON.stringify(over.map || MAP),
    'tools/screens/screens.json': JSON.stringify({ screens: [{ id: 'a-home' }, { id: 'b-list' }, ...(over.screens || [])] }),
    'tools/uiaudit/extra-screens.json': JSON.stringify({ macros: {}, screens: [{ id: 'r-lite' }, { id: 'b-list' }] }),
    'docs/BACKLOG.md': over.backlog || BACKLOG,
  };
  const dirs = { 'tools/e2e/specs': over.specs || ['one.spec.ts', 'two.spec.ts', 'three.spec.ts'], 'internal/x': ['x_test.go'] };
  const io = {
    readFile: (p) => { if (!(p in files)) throw new Error(`no ${p}`); return files[p]; },
    listDir: (p) => { if (!(p in dirs)) throw new Error(`no dir ${p}`); return dirs[p]; },
  };
  return buildMatrix('/fake', io);
}

const m = tree();
// every gap kind on the base tree (three.spec.ts is unmapped; one backlog test missing but unticked)
assert.deepEqual(m.gaps.specUnmapped, ['three.spec.ts']);
assert.deepEqual(m.gaps.specUnknownArea, []);
assert.deepEqual(m.gaps.screenUnmapped, []);
assert.deepEqual(m.gaps.mapStaleSpec, []);
assert.deepEqual(m.gaps.backlogTestMissing, ['BL-2:internal/y/y_test.go']);
assert.deepEqual(m.gaps.specNoBacklog, ['three.spec.ts', 'two.spec.ts']);
assert.deepEqual(m.gaps.areaScreensNoSpec, []);
// links
assert.deepEqual(m.backlog.map((b) => b.id), ['BL-1', 'BL-2']);
assert.deepEqual(m.backlog[0].specs, ['one.spec.ts']);
assert.deepEqual(m.backlog[0].areas, ['alpha']);
const alpha = m.areas.find((a) => a.area === 'alpha');
assert.deepEqual(alpha.specs, ['one.spec.ts', 'two.spec.ts']);
assert.deepEqual(alpha.screens, ['a-home']);
assert.deepEqual(alpha.backlog, ['BL-1']);
assert.deepEqual(alpha.modules, ['web/src/a.ts', 'web/src/a/**']);
assert.deepEqual(m.screens.find((s) => s.id === 'b-list'), { id: 'b-list', areas: ['beta'], specs: ['two.spec.ts'] });
assert.equal(m.screens.filter((s) => s.id === 'b-list').length, 1); // deduped across the two lists
assert.equal(m.areas.find((a) => a.area === 'no-e2e').specs.length, 0);
assert.deepEqual(testPaths('`tools/e2e/specs/a.spec.ts`, internal/q/q_test.go. TestFoo'), ['internal/q/q_test.go', 'tools/e2e/specs/a.spec.ts']);

// hard failures
const noBaseline = (x) => check(x, JSON.stringify({ schema: 1, gaps: Object.fromEntries(ratchetGaps(x).map((k) => [k, 'n'])) }));
const kinds = (r) => r.problems.map((p) => p.kind).sort();
assert.deepEqual(kinds(noBaseline(m)), ['specUnmapped']);
assert.equal(noBaseline(m).warnings.length, 1); // unticked missing test only warns
const unknown = tree({ map: { ...MAP, e2e: { ...MAP.e2e, specs: { ...MAP.e2e.specs, 'three.spec.ts': ['ghost'] } } } });
assert.deepEqual(unknown.gaps.specUnknownArea, ['three.spec.ts:ghost']);
assert.deepEqual(kinds(noBaseline(unknown)), ['specUnknownArea']);
const orphan = tree({ screens: [{ id: 'zzz' }] });
assert.deepEqual(orphan.gaps.screenUnmapped, ['zzz']);
assert.deepEqual(kinds(noBaseline(orphan)), ['screenUnmapped', 'specUnmapped']);
const stale = tree({ specs: ['one.spec.ts', 'three.spec.ts'] });
assert.deepEqual(stale.gaps.mapStaleSpec, ['two.spec.ts']);
assert.ok(kinds(noBaseline(stale)).includes('mapStaleSpec'));
const ticked = tree({ backlog: BACKLOG.replace('- [ ] **BL-2**', '- [x] **BL-2**') });
assert.ok(kinds(noBaseline(ticked)).includes('backlogTestMissing'));

// ratchet: new gap fails, a gone gap fails, an exact baseline passes
const clean = tree({ specs: ['one.spec.ts', 'two.spec.ts'] });
assert.deepEqual(clean.gaps.specNoBacklog, ['two.spec.ts']);
assert.deepEqual(ratchetGaps(clean), ['specNoBacklog:two.spec.ts']);
const base = (gaps) => JSON.stringify({ schema: 1, gaps });
assert.deepEqual(check(clean, base({ 'specNoBacklog:two.spec.ts': 'n' })).problems, []);
assert.deepEqual(kinds(check(clean, base({}))), ['new specNoBacklog']);
const gone = check(clean, base({ 'specNoBacklog:two.spec.ts': 'n', 'areaScreensNoSpec:beta': 'n' }));
assert.deepEqual(kinds(gone), ['staleBaseline']);
assert.match(gone.problems[0].question, /remove it from baseline\.json/);
const noSpecArea = tree({ specs: ['one.spec.ts'], map: { ...MAP, e2e: { ...MAP.e2e, specs: { 'one.spec.ts': ['alpha'] } } } });
assert.deepEqual(noSpecArea.gaps.areaScreensNoSpec, ['beta']); // no-e2e has screens but is exempt
assert.deepEqual(kinds(check(clean, null)), ['baselineMissing']);
assert.deepEqual(kinds(check(clean, '{nope')), ['baselineInvalid']);

// stable output: same bytes whatever the order of the inputs
const shuffled = tree({ specs: ['three.spec.ts', 'two.spec.ts', 'one.spec.ts'], backlog: BACKLOG.split('\n').reverse().join('\n') });
assert.equal(stringify(shuffled), stringify(m));
assert.equal(stringify(tree()), stringify(tree()));
assert.ok(stringify(m).indexOf('"areas"') < stringify(m).indexOf('"backlog"')); // keys sorted

console.log('test-matrix ok');
