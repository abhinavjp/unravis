#!/usr/bin/env node
// Choose the Go test packages a change needs, from the recorded coverage map (build.mjs). Never narrower than the evidence allows:
// anything it cannot reason about widens the run, and a map it cannot trust returns mode "fallback" (the caller keeps its own, broader scope).
//   node tools/instant/covmap/select.mjs --map covmap.json [--rev <rev>] [--json]       exit 0 selected, 3 fallback, 2 usage
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { indexTree, indexAt, git, root, moduleOf } from '../lib/index.mjs';
import { buildGraph, diffIndex, dirOf, importClosure } from '../lib/graph.mjs';
import { testDirs } from './build.mjs';
import { buildMatrix, loadInputs } from '../matrix/matrix.mjs';

const uniq = (a) => [...new Set(a)];

/** Test packages whose tests (or the code they use) may run an `os/exec` child: coverage cannot see inside it, so the map is not evidence for them. */
export function spawnerDirs(files) {
  const out = new Set();
  for (const f of files) if (!f.error && f.path.endsWith('_test.go') && Object.values(f.imports || {}).includes('os/exec')) out.add(dirOf(f.path));
  return out;
}

/**
 * Pure selection. `covmap` is the parsed map; `diff` is diffIndex(base, head) for the changed Go files; `files` are all head index records;
 * `riskOf(dir)` returns 'critical' | 'sensitive' | null.
 */
export function selectPackages({ covmap, diff, changedGo, files, modulePath, riskOf = () => null, readText = () => '' }) {
  if (covmap.module !== modulePath) return { mode: 'fallback', reason: 'the map is for a different module' };
  if (diff.uncertain.length) return { mode: 'fallback', reason: `cannot classify: ${diff.uncertain.slice(0, 3).join('; ')}` };
  const g = buildGraph(files, modulePath);
  const tests = new Set(testDirs(files));
  const spawners = spawnerDirs(files);
  const gated = platformGatedDirs(files); // tests that only run on another OS: a Linux run is no evidence for them
  const readers = sourceReaders(files, g, readText); // test dir -> package dirs whose source its tests read
  const byPath = new Map(files.map((f) => [f.path, f]));
  const reasons = new Map();
  const add = (dir, why) => { if (!tests.has(dir)) return; const r = reasons.get(dir) || reasons.set(dir, []).get(dir); if (r.length < 6 && !r.includes(why)) r.push(why); };

  const idIndex = new Map(covmap.decls.map((s, i) => [s, i]));
  const coveredBy = new Map(); // decl id -> [dir]
  const mapped = new Set(), partial = new Set();
  for (const [dir, e] of Object.entries(covmap.packages)) {
    if (!e.ok) continue;
    mapped.add(dir);
    if (e.skipped > 0 || gated.has(dir)) partial.add(dir); // skipped or other-OS tests did not run when the map was built
    for (const i of e.covered) { const a = coveredBy.get(i); if (a) a.push(dir); else coveredBy.set(i, [dir]); }
  }

  const changedDirs = new Set(changedGo.map(dirOf));
  const widen = new Map(pkgLevelEntries(diff.pkgLevel)); // dir -> why: the package and everything importing it
  for (const s of diff.seeds) {
    const f = byPath.get(s.file);
    if (f && f.build) widen.set(dirOf(s.file), `${s.file} has a build constraint (the map is from one platform)`);
    const id = idIndex.get(`${s.file}#${s.key}`);
    add(dirOf(s.file), `own package of ${s.key} (${s.why})`);
    if (id !== undefined) for (const t of coveredBy.get(id) || []) add(t, `its tests execute ${s.key}`);
  }
  for (const p of changedGo) if (p.endsWith('_test.go')) add(dirOf(p), `${p} is a test file`);

  for (const [dir, why] of widen) {
    add(dir, why);
    for (const d of importClosure(g, [dir])) add(d, `imports ${dir}, which changed in a way coverage cannot map (${why})`);
  }

  // packages the map is no evidence for: run them when anything they import (or they themselves) changed
  // a comment-only edit (no changed declaration) touches nothing; a changed test file is handled above
  const touched = new Set([...diff.seeds.map((x) => dirOf(x.file)), ...widen.keys()]);
  const reach = (start) => { const seen = new Set([start]), q = [start]; while (q.length) { const d = q.pop(); for (const n of g.pkgImports?.get(d) || []) if (!seen.has(n)) { seen.add(n); q.push(n); } } return seen; };
  for (const t of tests) {
    const r = reach(t);
    for (const d of readers.get(t) || []) r.add(d);
    const why = !mapped.has(t) ? 'not in the coverage map' : spawners.has(t) ? 'runs child processes (coverage cannot see inside them)' : partial.has(t) ? 'some of its tests were skipped or are for another OS when the map was built' : (readers.get(t) || new Set()).size ? 'reads the source of other packages' : null;
    if (!why) continue;
    for (const d of touched) if (r.has(d)) { add(t, `${why}, and it imports or reads changed code`); break; }
  }

  // risk tiers only widen
  const race = new Set();
  for (const dir of uniq([...changedDirs, ...reasons.keys()])) {
    const tier = riskOf(dir);
    if (!tier) continue;
    race.add(dir);
    add(dir, `risk tier ${tier}`);
    if (tier === 'critical') for (const d of importClosure(g, [dir])) { add(d, `imports ${dir} (critical)`); race.add(d); }
  }

  const packages = [...reasons.keys()].sort();
  return { mode: 'selected', packages, race: [...race].filter((d) => reasons.has(d)).sort(), reasons: Object.fromEntries(packages.map((d) => [d, reasons.get(d)])), totalTestPackages: tests.size, unmapped: [...tests].filter((t) => !mapped.has(t)).length, partial: partial.size };
}

/** Test packages with a test file that only builds or runs on another OS (a file suffix or a build constraint). */
export function platformGatedDirs(files) {
  const out = new Set();
  for (const f of files) if (!f.error && f.path.endsWith('_test.go') && (f.build || /_(windows|darwin|plan9)_test\.go$/.test(f.path))) out.add(dirOf(f.path));
  return out;
}

/**
 * Tests that read the SOURCE of other packages (a gate test that greps another package's .go files, a doc check): coverage cannot see that
 * edge. Found by looking at the string literals of test files for paths that point into a package directory.
 * Returns Map(test dir -> Set(package dirs)).
 */
export function sourceReaders(files, g, readText) {
  const out = new Map();
  const known = [...g.dirs.keys()];
  const nearest = (p) => { // the longest package directory that is a prefix of the path
    let best = null;
    for (const d of known) if (d !== '.' && (p === d || p.startsWith(d + '/')) && (!best || d.length > best.length)) best = d;
    return best;
  };
  for (const f of files) {
    if (f.error || !f.path.endsWith('_test.go')) continue;
    const dir = dirOf(f.path);
    const text = readText(f.path);
    if (!text || !/ReadFile|ReadDir|Glob|WalkDir|Walk\(|os\.Open|filepath/.test(text)) continue;
    for (const m of text.matchAll(/"((?:\.\.\/)+[^"\n]*|(?:internal|cmd|tools|web|docs|scripts)\/[^"\n]*)"/g)) {
      let p = m[1];
      if (p.startsWith('../')) { const parts = (dir === '.' ? [] : dir.split('/')); while (p.startsWith('../')) { p = p.slice(3); parts.pop(); } p = [...parts, p].filter(Boolean).join('/'); }
      p = p.replace(/\/\*.*$/, '').replace(/\/$/, '');
      const d = nearest(p);
      if (d && d !== dir) { const s = out.get(dir) || out.set(dir, new Set()).get(dir); s.add(d); }
    }
  }
  return out;
}

function pkgLevelEntries(m) { return m instanceof Map ? [...m.entries()] : Object.entries(m || {}); }

/** Selection for the working tree at `cwd` against the commit the map was built at (or `rev`). Reads git and the Go sources. */
export function selectForTree({ cwd = root, covmap, rev = covmap.commit, names, riskOf = null }) {
  if (covmap.schema !== 1) return { mode: 'fallback', reason: 'unknown map schema' };
  try { git(['cat-file', '-e', `${rev}^{commit}`], cwd); } catch { return { mode: 'fallback', reason: `commit ${String(rev).slice(0, 10)} is not in this clone` }; }
  if (rev !== covmap.commit) return { mode: 'fallback', reason: 'the map is for another commit than the one asked for (changes in between would be lost)' };
  // --no-renames: a moved file is a removal plus an addition, so the old path's declarations are classified too
  const changed = uniq([...git(['diff', '--no-renames', '--name-only', '-z', rev], cwd).split('\0'), ...git(['ls-files', '-o', '--exclude-standard', '-z'], cwd).split('\0')].filter(Boolean));
  const nonGo = changed.filter((p) => !p.endsWith('.go'));
  if (nonGo.length) return { mode: 'fallback', reason: `${nonGo.length} changed file(s) are not Go (first: ${nonGo[0]}); tests may read them` };
  const idx = indexTree({ cwd, names });
  const headByPath = new Map(idx.files.map((f) => [f.path, f]));
  const head = changed.map((p) => headByPath.get(p)).filter(Boolean);
  const base = indexAt(rev, changed, { cwd, names });
  const diff = diffIndex(base, head);
  const mod = moduleOf(cwd);
  return selectPackages({ covmap, diff, changedGo: changed, files: idx.files, modulePath: mod, riskOf: riskOf || riskLookup(idx.files, mod, cwd), readText: (p) => { try { return fs.readFileSync(path.join(cwd, p), 'utf8'); } catch { return ''; } } });
}

function main() {
  const a = process.argv.slice(2);
  const opt = (k, d) => { const i = a.indexOf(k); return i < 0 ? d : a[i + 1]; };
  if (!opt('--map')) { console.error('usage: select.mjs --map covmap.json [--rev <rev>] [--json]'); process.exit(2); }
  const covmap = JSON.parse(fs.readFileSync(opt('--map'), 'utf8'));
  const sel = selectForTree({ covmap, rev: opt('--rev', covmap.commit) });
  if (sel.mode === 'fallback') { console.log(a.includes('--json') ? JSON.stringify(sel) : `fallback: ${sel.reason}`); process.exit(3); }
  if (a.includes('--json')) console.log(JSON.stringify(sel, null, 1));
  else console.log(`${sel.packages.length} of ${sel.totalTestPackages} test packages (${sel.unmapped} not in the map)\n` + sel.packages.map((d) => `  ${d}  - ${sel.reasons[d][0]}`).join('\n'));
}

/** Risk tier per package directory, from the same rules the matrix uses (tools/instant/risk-map.json). */
function riskLookup(files, mod, cwd = root) {
  if (!fs.existsSync(path.join(cwd, 'tools/instant/risk-map.json'))) return () => null; // a module without the risk map (a test fixture)
  const inputs = loadInputs(cwd, files, mod);
  const m = buildMatrix(inputs);
  const tier = new Map();
  for (const p of m.packages) { const pol = p.risks.map((r) => r.policy); if (pol.includes('critical')) tier.set(p.dir, 'critical'); else if (pol.includes('sensitive')) tier.set(p.dir, 'sensitive'); }
  return (dir) => tier.get(dir) || null;
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) main();
