// Self-test and guards for tools/ci/impact.mjs and tools/ci/impact-map.json. Run from the repo root: node tools/ci/test-impact.mjs
//   1. the map is well formed and every e2e spec is mapped (a new spec without an entry fails here);
//   2. selection rules on made-up changes (wide, notes, unknown path, one area, a spec itself);
//   3. static scan (5b): every Go test that reads a file outside its own folder is selected when that file changes;
//   4. property test (5c): for a sample of real commits the Go selection holds every package that depends on a changed one (`go list -deps`).
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { computeImpact, loadContext, selectE2e, weigh } from './impact.mjs';
import { classify, withDependents, globMatch } from './fast-scope.mjs';

const root = process.cwd();
const ctx = loadContext(root);
const { map, allSpecs, dirOf, graph } = ctx;
const git = (...a) => execFileSync('git', a, { encoding: 'utf8', maxBuffer: 64 << 20 });
const tracked = git('ls-files').split('\n').filter(Boolean);

// 1. the map
assert.ok(allSpecs.length > 50, 'found the e2e specs');
const unmapped = allSpecs.filter((s) => !Object.hasOwn(map.e2e.specs, s));
assert.deepEqual(unmapped, [], `e2e specs missing from impact-map.json e2e.specs (add each spec with the areas it exercises): ${unmapped.join(', ')}`);
const gone = Object.keys(map.e2e.specs).filter((s) => !allSpecs.includes(s));
assert.deepEqual(gone, [], `impact-map.json maps specs that do not exist: ${gone.join(', ')}`);
for (const [s, areas] of Object.entries(map.e2e.specs)) {
  assert.ok(areas.length > 0, `${s}: maps to no area`);
  for (const a of areas) assert.ok(Object.hasOwn(map.e2e.areas, a), `${s}: unknown area ${a}`);
}
for (const a of Object.keys(map.uiaudit.areas)) assert.ok(Object.hasOwn(map.e2e.areas, a), `uiaudit area ${a} has no e2e area`);
const exact = (g) => !/[*?]/.test(g);
for (const g of [...map.reads.flatMap((r) => r.paths), ...Object.values(map.e2e.areas).flatMap((a) => a.paths), ...map.e2e.sharedPaths]) {
  if (exact(g) && !g.endsWith('/')) assert.ok(tracked.includes(g) || fs.existsSync(path.join(root, g)), `impact-map.json names a path that does not exist: ${g}`);
}
for (const r of map.reads) for (const d of r.dirs || []) assert.ok(dirOf.has(d), `reads names a package folder that does not exist: ${d}`);

// 2. rules
const imp = (files) => computeImpact(files, ctx);
assert.equal(imp(['go.mod']).widen, true, 'go.mod widens');
assert.equal(imp(['.github/workflows/ci.yml']).widen, true, 'a workflow widens');
assert.equal(imp(['tools/ci/impact.mjs']).widen, true, 'tools/ci widens');
assert.equal(imp(['some/unknown/file.bin']).widen, true, 'an unknown path widens');
for (const f of ['tools/ci/tool-tests.txt', 'tools/ci/run-tool-tests.mjs', 'tools/ci/prepush.sh']) assert.equal(imp([f]).widen, false, `${f} is run by no Go, web or e2e job: it does not widen`);
for (const f of ['tools/ci/shard-go-packages.mjs', 'tools/ci/go-test-run.mjs', 'tools/ci/fast-scope.mjs', 'tools/ci/go-shard-weights.json']) assert.equal(imp([f]).widen, true, `${f} drives the Go jobs: it widens`);
for (const f of ['tools/factory/board.mjs', 'tools/blackbox-reliability/x.mjs', 'tools/salt/x.mjs']) { const r = imp([f]); assert.ok(!r.widen && r.packages.length === 0, `${f} is Node tooling that no Go test reads: no Go package is selected`); }
assert.equal(imp(['tools/prototypes/x.html']).widen, true, 'a folder a Go test reads (tools/prototypes) still widens');
assert.equal(imp([]).widen, true, 'an empty diff widens');
{
  const n = imp(['docs/ci/CI-SPEED.md']);
  assert.ok(n.notes && !n.go && !n.web && !n.exe && n.e2e.specs.length === 0 && n.docsCheck, 'a note runs only docs-check');
}
{
  const p = imp(['web/src/components/Pulse.svelte']);
  assert.ok(!p.widen && p.web && !p.go && p.e2e.specs.length > 0 && p.e2e.specs.length < allSpecs.length, 'a web component selects some specs, no Go');
}
{
  const s = imp(['tools/e2e/specs/blackbox.spec.ts']);
  assert.deepEqual(s.e2e.specs, ['blackbox.spec.ts'], 'a spec selects itself');
}
{
  const g = imp(['internal/store/query.go']);
  assert.ok(g.go && g.packages.length > 0 && g.packages.every((p) => ctx.allPackages.includes(p)), 'a Go file selects its package and the dependents');
}
assert.ok(weigh({ default: 2, weights: { a: 10 } }, ['a', 'b']) === 12, 'weigh sums the weights and counts the rest as the default');
assert.ok(selectE2e(['web/src/app.css'], map, allSpecs).all, 'a shared stylesheet selects every spec');

// 3. static scan of Go tests for reads outside their own folder (5b)
const LIT = /"((?:\\.|[^"\\\n])*)"|`([^`\n]*)`/g;
function reads(file) {
  const text = fs.readFileSync(path.join(root, file), 'utf8');
  const dir = path.posix.dirname(file);
  const found = new Set();
  const add = (segs) => {
    if (!segs.length || segs[0] !== '..') return;
    const resolved = path.posix.normalize(path.posix.join(dir, ...segs));
    if (resolved.startsWith('..') || resolved === dir) return;
    found.add(resolved);
  };
  for (const m of text.matchAll(/filepath\.(?:Join|FromSlash)\(([^)]*)\)/g)) {
    const segs = [];
    for (const l of m[1].matchAll(LIT)) segs.push(...(l[1] ?? l[2]).split('/').filter((x) => x && x !== '.'));
    add(segs);
  }
  for (const m of text.matchAll(LIT)) {
    const v = m[1] ?? m[2];
    if (/^(\.\.\/)+[\w.@-]/.test(v)) add(v.split('/').filter((x) => x && x !== '.'));
  }
  return found;
}
const known = new Set(Object.values(JSON.parse(fs.readFileSync(new URL('./impact-reads-allow.json', import.meta.url), 'utf8')).allow || []));
const holes = [];
for (const f of tracked.filter((x) => x.endsWith('_test.go'))) {
  const dir = path.posix.dirname(f);
  const self = dirOf.get(dir);
  if (!self) continue;
  for (const target of reads(f)) {
    if (known.has(`${f} -> ${target}`)) continue;
    if (target.includes('node_modules')) continue;
    const abs = path.join(root, target);
    if (!fs.existsSync(abs)) continue; // a name the test creates itself
    const probes = fs.statSync(abs).isDirectory() ? [`${target}/zz_probe.txt`, `${target}/zz_probe.go`] : [target];
    const results = probes.map((p) => imp([p]));
    if (results.some((r) => r.widen || r.packages.includes(self))) continue;
    const r = results[0];
    holes.push(`${f} reads ${target}: a change there selects ${r.packages.length} packages but not ${self}`);
  }
}
assert.deepEqual(holes, [], `Go tests read files that the impact map does not tie to them. Add a "reads" entry (paths + dirs) to tools/ci/impact-map.json, or list the pair in tools/ci/impact-reads-allow.json when the read is only a comment or the target is inside the reader's own dependents:\n${holes.join('\n')}`);

// 4. property test (5c): reverse dependencies against `go list -deps`
const buildable = new Map();
function depsOf(goos) {
  const out = execFileSync('go', ['list', '-test', '-f', '{{.ImportPath}}|{{join .Deps " "}}|{{len .GoFiles}} {{len .TestGoFiles}} {{len .XTestGoFiles}}', './...'], { encoding: 'utf8', maxBuffer: 256 << 20, env: { ...process.env, GOOS: goos } });
  const strip = (s) => s.replace(/ \[[^\]]*\]$/, '');
  const m = new Map();
  const empty = [];
  for (const line of out.split('\n').filter(Boolean)) {
    const [ip, deps, counts] = line.split('|');
    // Only the ordinary package row matches the non-test go list used by the buildability guard.
    if (ctx.allPackages.includes(ip) && counts.split(' ').every((n) => Number(n) === 0)) empty.push(ip);
    if (ip.endsWith('.test')) { // the test binary of X: its Deps are X's (and its tests') dependencies
      const owner = strip(ip).replace(/\.test$/, '');
      if (!m.has(owner)) m.set(owner, new Set());
      for (const d of (deps || '').split(' ').filter(Boolean)) m.get(owner).add(strip(d));
      continue;
    }
    const k = strip(ip);
    if (!m.has(k)) m.set(k, new Set());
    for (const d of (deps || '').split(' ').filter(Boolean)) m.get(k).add(strip(d));
  }
  buildable.set(goos, empty);
  return m;
}
const deps = [depsOf('linux'), depsOf('windows')];
const sample = Number(process.env.IMPACT_SAMPLE || 40);
const commits = git('log', '--no-merges', '-n', '400', '--format=%H', '--', '*.go').split('\n').filter(Boolean).slice(0, sample);
// Keep the same sampled SHAs and diff semantics (including root commits), with one Git process.
const changes = new Map(commits.map((h) => [h, []]));
if (commits.length) {
  const out = execFileSync('git', ['diff-tree', '--stdin', '--format=%x00%H%x00', '--name-only', '--no-renames', '-r'], {
    input: commits.join('\n') + '\n', encoding: 'utf8', maxBuffer: 64 << 20,
  });
  let files;
  for (const line of out.split('\n').filter(Boolean)) {
    // NUL cannot occur in a filename, so even a path named after a sampled SHA stays a path.
    if (line.startsWith('\0')) {
      const h = line.slice(1, -1);
      assert.ok(line.endsWith('\0') && changes.has(h), 'diff-tree returned an unexpected commit');
      files = changes.get(h);
    }
    else { assert.ok(files, 'diff-tree output must start with a sampled commit'); files.push(line); }
  }
}
let checked = 0;
for (const h of commits) {
  const files = changes.get(h);
  const r = imp(files);
  if (r.widen) continue;
  const changed = new Set();
  for (const f of files.filter((x) => x.endsWith('.go'))) {
    const parts = f.split('/');
    for (let n = parts.length - 1; n >= 0; n--) {
      const d = n === 0 ? '.' : parts.slice(0, n).join('/');
      if (dirOf.has(d) && (d !== '.' || parts.length === 1)) { changed.add(dirOf.get(d)); break; }
    }
  }
  const sel = new Set(r.packages);
  for (const d of deps) for (const [pkg, ds] of d) {
    if (!ctx.allPackages.includes(pkg)) continue;
    for (const c of changed) if (ds.has(c) && !sel.has(pkg)) assert.fail(`commit ${h.slice(0, 9)}: ${c} changed and ${pkg} depends on it, but the selection leaves ${pkg} out`);
  }
  for (const c of changed) assert.ok(sel.has(c), `commit ${h.slice(0, 9)}: the changed package ${c} is not selected`);
  checked++;
}
// A shallow checkout (the fast gate fetches 2 commits) has too little history to sample: say so rather than fail. Full clones (pre-push, nightly) still enforce it.
const shallow = git('rev-parse', '--is-shallow-repository').trim() === 'true';
if (shallow && checked === 0) console.log('impact property test: shallow checkout, no commit to sample (runs on a full clone)');
else assert.ok(checked > 0 || commits.length === 0, 'the property test looked at no commit');
// 5. a selected push hands the same package list to the Windows and the Linux jobs: an explicit import path whose files are all excluded by build
// constraints on one OS makes `go test` fail there ("build constraints exclude all Go files"), where `./...` would skip it. None may exist.
for (const goos of ['linux', 'windows']) {
  const empty = buildable.get(goos);
  assert.deepEqual(empty, [], `packages with no buildable Go file on ${goos} would fail a selected run there`);
}
console.log(`impact tests ok (${allSpecs.length} specs mapped, ${checked} sampled commits)`);
