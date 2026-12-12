// Self-test of the coverage map and the selector on a small real Go module (real `go test -coverpkg`, real git).   node tools/instant/covmap/test-covmap.mjs
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { buildMap, mergeMaps } from './build.mjs';
import { selectForTree } from './select.mjs';
import { runMutation, mutateText } from './recall.mjs';
import { coveredBlocks, coveredDecls } from './profile.mjs';

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'covmap-test-'));
process.env.INSTANT_HOME = path.join(dir, 'state');
const mod = path.join(dir, 'mod');
fs.mkdirSync(mod);
const g = (...a) => execFileSync('git', a, { cwd: mod, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] });
const W = (f, s) => { fs.mkdirSync(path.dirname(path.join(mod, f)), { recursive: true }); fs.writeFileSync(path.join(mod, f), s); };
const names = { synth: 'synth', 'synth/a': 'a', 'synth/b': 'b', 'synth/c': 'c', 'synth/d': 'd', 'synth/e': 'e' };
let n = 0;
const ok = async (name, fn) => { await fn(); n++; console.log(`ok ${name}`); };
const sel = (reverts) => selectForTree({ cwd: mod, covmap, names, riskOf: () => null });
let covmap;

try {
  await ok('coverage profile lines map to the functions that ran', () => {
    const blocks = coveredBlocks('mode: set\nm/x.go:3.10,5.2 1 1\nm/x.go:9.10,10.2 1 0\nm/x.go:14.2,15.3 1 1\nother/y.go:1.1,2.2 1 1\n', 'm');
    assert.deepEqual([...blocks.keys()], ['x.go']);
    const files = [{ path: 'x.go', decls: [{ kind: 'func', key: 'A', line: 3, end: 6 }, { kind: 'func', key: 'B', line: 8, end: 11 }, { kind: 'method', key: 'T.C', line: 13, end: 16 }] }];
    assert.deepEqual([...coveredDecls(blocks, files)].sort(), ['x.go#A', 'x.go#T.C']);
  });

  W('go.mod', 'module synth\n\ngo 1.21\n');
  W('a/a.go', 'package a\n\nfunc Add(x, y int) int {\n\treturn x + y\n}\n\nfunc Sub(x, y int) int {\n\treturn x - y\n}\n\nfunc Unused() int {\n\treturn 7\n}\n');
  W('a/a_test.go', 'package a\n\nimport "testing"\n\nfunc TestA(t *testing.T) {\n\tif Add(1, 2) != 3 || Sub(3, 1) != 2 {\n\t\tt.Fatal("x")\n\t}\n}\n');
  W('b/b.go', 'package b\n\nimport "synth/a"\n\nfunc Use() int { return a.Add(2, 2) }\n');
  W('b/b_test.go', 'package b\n\nimport "testing"\n\nfunc TestB(t *testing.T) {\n\tif Use() != 4 {\n\t\tt.Fatal("x")\n\t}\n}\n');
  W('c/c.go', 'package c\n\nimport "synth/a"\n\nfunc Use() int { return a.Sub(5, 2) }\n');
  W('c/c_test.go', 'package c\n\nimport "testing"\n\nfunc TestC(t *testing.T) {\n\tif Use() != 3 {\n\t\tt.Fatal("x")\n\t}\n}\n');
  W('d/d.go', 'package d\n\nfunc One() int { return 1 }\n');
  W('d/d_test.go', 'package d\n\nimport (\n\t"os"\n\t"testing"\n)\n\nfunc TestD(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal("x")\n\t}\n}\n\n// reads another package\'s source, like a gate test that greps it\nfunc TestReadsA(t *testing.T) {\n\tif _, err := os.ReadFile("../a/a.go"); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n');
  W('e/e.go', 'package e\n\nimport "synth/a"\n\nfunc Use() int { return a.Sub(9, 1) }\n');
  W('e/e_test.go', 'package e\n\nimport (\n\t"os/exec"\n\t"testing"\n)\n\nfunc TestE(t *testing.T) {\n\t_ = exec.Command("go", "version")\n\tif Use() != 8 {\n\t\tt.Fatal("x")\n\t}\n}\n');
  g('init', '-q'); g('config', 'user.email', 't@t'); g('config', 'user.name', 't'); g('config', 'core.autocrlf', 'false'); g('add', '-A'); g('commit', '-q', '-m', 'base');

  covmap = await buildMap({ cwd: mod, jobs: 2, names });

  await ok('the map records which functions each test package executes (across packages)', () => {
    for (const d of ['a', 'b', 'c', 'd', 'e']) assert.ok(covmap.packages[d]?.ok, `${d} mapped`);
    const of = (d) => new Set(covmap.packages[d].covered.map((i) => covmap.decls[i]));
    assert.ok(of('b').has('a/a.go#Add') && !of('b').has('a/a.go#Sub'), 'b runs Add, not Sub');
    assert.ok(of('c').has('a/a.go#Sub') && !of('c').has('a/a.go#Add'));
    assert.ok(of('a').has('a/a.go#Add') && of('a').has('a/a.go#Sub') && !of('a').has('a/a.go#Unused'));
    assert.ok(![...of('d')].some((s) => s.startsWith('a/')));
  });
  await ok('parts of a map merge into one', () => {
    const half = JSON.parse(JSON.stringify(covmap)); const other = JSON.parse(JSON.stringify(covmap));
    for (const d of Object.keys(half.packages)) { if (d < 'c') delete other.packages[d]; else delete half.packages[d]; }
    const merged = mergeMaps([half, other]);
    assert.deepEqual(Object.keys(merged.packages).sort(), Object.keys(covmap.packages).sort());
    assert.deepEqual(merged.packages.b.covered.map((i) => merged.decls[i]).sort(), covmap.packages.b.covered.map((i) => covmap.decls[i]).sort());
  });

  const reset = () => { g('reset', '-q', '--hard', 'HEAD'); g('clean', '-fdq'); };
  await ok('no change selects nothing', () => { const s = sel(); assert.equal(s.mode, 'selected'); assert.deepEqual(s.packages, []); });
  await ok('a body edit selects only the tests that execute that function (and spawners that import it)', () => {
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8').replace('return x - y', 'return x - y + 0'));
    const s = sel();
    assert.deepEqual(s.packages, ['a', 'c', 'd', 'e'], JSON.stringify(s.reasons));
    assert.ok(s.reasons.e.some((r) => /child processes/.test(r)), JSON.stringify(s.reasons.e));
    reset();
  });
  await ok('another function, another set: Add reaches b and a only', () => {
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8').replace('return x + y', 'return y + x'));
    const s = sel(); assert.deepEqual(s.packages, ['a', 'b', 'd', 'e'], JSON.stringify(s.reasons)); reset();
  });
  await ok('a function nothing executes selects its own package (and spawners that import it)', () => {
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8').replace('return 7', 'return 8'));
    const s = sel(); assert.deepEqual(s.packages, ['a', 'd', 'e'], JSON.stringify(s.reasons)); reset();
  });
  await ok('a comment-only edit selects nothing', () => {
    W('a/a.go', '// note\n' + fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8'));
    assert.deepEqual(sel().packages, []); reset();
  });
  await ok('a changed type or constant widens to the package and every importer', () => {
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8') + '\nconst Limit = 3\n');
    const s = sel(); assert.deepEqual(s.packages, ['a', 'b', 'c', 'd', 'e'], JSON.stringify(s.reasons)); reset();
  });
  await ok('a changed test file selects its package', () => {
    W('d/d_test.go', fs.readFileSync(path.join(mod, 'd/d_test.go'), 'utf8') + '\n// more\n');
    assert.deepEqual(sel().packages, ['d']); reset();
  });
  await ok('a changed file that is not Go makes the selector step aside', () => {
    W('a/data.txt', 'x'); const s = sel(); assert.equal(s.mode, 'fallback'); assert.match(s.reason, /not Go/); reset();
  });
  await ok('a package missing from the map is run when anything it imports changes', () => {
    const partial = JSON.parse(JSON.stringify(covmap)); delete partial.packages.c;
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8').replace('return 7', 'return 8'));
    const s = selectForTree({ cwd: mod, covmap: partial, names, riskOf: () => null });
    assert.ok(s.packages.includes('c'), JSON.stringify(s.reasons)); reset();
  });
  await ok('a critical risk tier adds every importer', () => {
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8').replace('return 7', 'return 8'));
    const s = selectForTree({ cwd: mod, covmap, names, riskOf: (d) => (d === 'a' ? 'critical' : null) });
    assert.deepEqual(s.packages, ['a', 'b', 'c', 'd', 'e']); assert.ok(s.race.includes('a')); reset();
  });
  await ok('mutation recall: every package a broken function fails is in the selection', async () => {
    const decl = { file: 'a/a.go', key: 'Sub', line: 7, end: 9 };
    const r = await runMutation({ cwd: mod, covmap, decl, oracle: 'all', jobs: 2, names });
    assert.equal(r.mode, 'selected');
    assert.deepEqual(r.failing.sort(), ['a', 'c', 'e'], JSON.stringify(r));
    assert.deepEqual(r.missed, []);
    assert.equal(g('status', '--porcelain').trim(), '', 'the mutated file is restored');
  });
  await ok('the recall check can fail: a map that lost a package is caught', async () => {
    const blind = JSON.parse(JSON.stringify(covmap)); blind.packages.c.covered = []; // pretend c never executed Sub
    const r = await runMutation({ cwd: mod, covmap: blind, decl: { file: 'a/a.go', key: 'Sub', line: 7, end: 9 }, oracle: 'all', jobs: 2, names });
    assert.deepEqual(r.missed, ['c'], JSON.stringify(r));
  });
  await ok('a one-line function is not mutated', () => { assert.equal(mutateText('package a\nfunc X() int { return 1 }\n', { line: 2, end: 2 }), null); });
  await ok('a test that reads another package\'s source is selected when that package changes', () => {
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8').replace('return 7', 'return 8'));
    const s = sel(); assert.ok(s.packages.includes('d') && s.reasons.d.some((r) => /reads/.test(r)), JSON.stringify(s.reasons)); reset();
  });
  await ok('a changed signature widens to the importers (compile breakage is not coverage-shaped)', () => {
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8').replace('func Unused() int {', 'func Unused(z int) int {'));
    const s = sel(); assert.deepEqual(s.packages, ['a', 'b', 'c', 'd', 'e'], JSON.stringify(s.reasons)); reset();
  });
  await ok('a removed exported function widens to the importers', () => {
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8').replace(/func Unused\(\) int \{\n\treturn 7\n\}\n/, ''));
    const s = sel(); assert.ok(['b', 'c'].every((d) => s.packages.includes(d)), JSON.stringify(s.reasons)); reset();
  });
  await ok('a renamed and edited file keeps the old path\'s declarations in view', () => {
    g('mv', 'a/a.go', 'a/a2.go');
    W('a/a2.go', fs.readFileSync(path.join(mod, 'a/a2.go'), 'utf8').replace('return x - y', 'return x - y + 0'));
    const s = sel(); assert.ok(['a', 'b', 'c'].every((d) => s.packages.includes(d)), JSON.stringify(s.reasons)); reset();
  });
  await ok('a package that had skipped tests when the map was built is not trusted', () => {
    const skippy = JSON.parse(JSON.stringify(covmap)); skippy.packages.b.skipped = 1;
    W('a/a.go', fs.readFileSync(path.join(mod, 'a/a.go'), 'utf8').replace('return x - y', 'return x - y + 0'));
    const s = selectForTree({ cwd: mod, covmap: skippy, names, riskOf: () => null });
    assert.ok(s.packages.includes('b') && s.reasons.b.some((r) => /skipped/.test(r)), JSON.stringify(s.reasons)); reset();
  });
  await ok('a map from another commit that is not in the clone steps aside', () => {
    const s = selectForTree({ cwd: mod, covmap: { ...covmap, commit: '0'.repeat(40) }, names });
    assert.equal(s.mode, 'fallback');
  });
} finally {
  fs.rmSync(dir, { recursive: true, force: true });
}
console.log(`${n} checks passed`);
