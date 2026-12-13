#!/usr/bin/env node
// Does the selection ever miss a failing test? Mutation recall: break a sampled function (panic at the top of its body), run an oracle that is
// at least as broad as any selection could need, and check every package that fails is in the selection.
//   node tools/instant/covmap/recall.mjs --map covmap.json [--samples 5] [--seed 1] [--oracle closure|all] [--jobs 2] [--out recall.json]
// closure: the tests of the mutated package and of everything that imports it (what the existing impact scope runs). all: every test package
// (what a release gate runs; the honest oracle, so use it on GitHub). Exit 0 when nothing was missed, 1 on a miss, 2 on usage.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { indexTree, root, moduleOf } from '../lib/index.mjs';
import { buildGraph, dirOf, importClosure } from '../lib/graph.mjs';
import { testDirs } from './build.mjs';
import { selectForTree } from './select.mjs';

const rng = (seed) => () => { seed = (seed + 0x6d2b79f5) | 0; let t = Math.imul(seed ^ (seed >>> 15), 1 | seed); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };

/** Functions that can take a panic at the top of a multi-line body, in files without build constraints. */
export function candidates(files) {
  const out = [];
  for (const f of files) {
    if (f.error || f.path.endsWith('_test.go') || f.build) continue;
    for (const d of f.decls || []) if ((d.kind === 'func' || d.kind === 'method') && d.line && d.end && d.end - d.line >= 3) out.push({ file: f.path, key: d.key, line: d.line, end: d.end });
  }
  return out;
}

/** Insert the panic after the line that opens the body. Returns the new text, or null when the shape is not a plain multi-line function. */
export function mutateText(text, decl) {
  const lines = text.split('\n');
  for (let i = decl.line - 1; i < Math.min(decl.end, decl.line + 12); i++) {
    const t = lines[i].replace(/\r$/, '').trimEnd();
    if (/^\s*\/\//.test(t)) continue;
    if (t.endsWith('{')) { lines.splice(i + 1, 0, '\tpanic("instant-mutant")'); return lines.join('\n'); }
    if (t.endsWith('}')) return null;
  }
  return null;
}

function goTest(cwd, pkgs, jobs, skip = '') {
  return new Promise((resolve) => {
    if (!pkgs.length) return resolve([]);
    let out = '';
    const p = spawn('go', ['test', '-count=1', '-timeout', '8m', '-p', String(jobs), ...(skip ? ['-skip', skip] : []), ...pkgs], { cwd, windowsHide: true, env: { ...process.env, CGO_ENABLED: process.env.CGO_ENABLED ?? '0' } });
    p.stdout.on('data', (d) => { out += d; });
    p.stderr.on('data', (d) => { out += d; });
    p.on('exit', () => resolve([...new Set([...out.matchAll(/^FAIL[ \t]+(\S+)/gm)].map((m) => m[1]))]));
  });
}

/** One mutation: returns { decl, mode, selected, oracle, failing, missed }. Restores the file whatever happens. */
export async function runMutation({ cwd = root, covmap, decl, oracle = 'closure', jobs = 2, names, skip = '', baseline = new Set() }) {
  const abs = path.join(cwd, decl.file);
  const original = fs.readFileSync(abs, 'utf8');
  const mutated = mutateText(original, decl);
  if (mutated === null) return { decl, skipped: 'not a plain multi-line function' };
  const mod = moduleOf(cwd);
  const toPkg = (d) => (d === '.' ? mod : `${mod}/${d}`);
  restoring.add(() => fs.writeFileSync(abs, original));
  try {
    fs.writeFileSync(abs, mutated);
    const sel = selectForTree({ cwd, covmap, names });
    const idx = indexTree({ cwd, names });
    const tests = new Set(testDirs(idx.files));
    const g = buildGraph(idx.files, mod);
    const dir = dirOf(decl.file);
    const oracleDirs = oracle === 'all' ? [...tests] : [...new Set([dir, ...importClosure(g, [dir])])].filter((d) => tests.has(d));
    // packages that already fail on this platform without any mutation (the Linux baseline) say nothing about the selection
    const failing = (await goTest(cwd, oracleDirs.map(toPkg), jobs, skip)).map((p) => (p === mod ? '.' : p.startsWith(mod + '/') ? p.slice(mod.length + 1) : p)).filter((d) => !baseline.has(d));
    const selected = sel.mode === 'selected' ? new Set(sel.packages) : null; // a fallback runs the caller's own, broader scope: nothing can be missed
    const missed = selected ? failing.filter((d) => !selected.has(d)) : [];
    return { decl: `${decl.file}#${decl.key}`, mode: sel.mode, selected: selected ? sel.packages.length : null, oracle: oracleDirs.length, failing, missed };
  } finally { fs.writeFileSync(abs, original); restoring.clear(); }
}

// Ctrl-C or a kill in the middle of a mutation must not leave a panic in somebody's source file.
const restoring = new Set();
const restoreAll = () => { for (const f of restoring) { try { f(); } catch { /* best effort */ } } };
process.on('exit', restoreAll);
for (const sig of ['SIGINT', 'SIGTERM']) process.on(sig, () => { restoreAll(); process.exit(130); });

async function main() {
  const a = process.argv.slice(2);
  const opt = (k, d) => { const i = a.indexOf(k); return i < 0 ? d : a[i + 1]; };
  if (!opt('--map')) { console.error('usage: recall.mjs --map covmap.json [--samples 5] [--seed 1] [--oracle closure|all]'); process.exit(2); }
  const covmap = JSON.parse(fs.readFileSync(opt('--map'), 'utf8'));
  const idx = indexTree();
  const cands = candidates(idx.files);
  const mod = moduleOf();
  // packages with a known failure on this platform (docs/desktop/baseline-go-tests.txt: `pkg.TestName` per line)
  const baseline = new Set();
  try { for (const l of fs.readFileSync(path.join(root, 'docs/desktop/baseline-go-tests.txt'), 'utf8').split('\n')) { const m = /^(\S+?)\.(?:Test|Example|Fuzz)\w*/.exec(l.trim()); if (m) baseline.add(m[1] === mod ? '.' : m[1].startsWith(mod + '/') ? m[1].slice(mod.length + 1) : m[1]); } } catch { /* no baseline file: nothing subtracted */ }
  const rand = rng(Number(opt('--seed', 1)));
  const results = [];
  const want = Number(opt('--samples', 5));
  const tried = new Set();
  while (results.length < want && tried.size < cands.length) {
    const c = cands[Math.floor(rand() * cands.length)];
    const id = `${c.file}#${c.key}`;
    if (tried.has(id)) continue;
    tried.add(id);
    const r = await runMutation({ covmap, decl: c, oracle: opt('--oracle', 'closure'), jobs: Number(opt('--jobs', 2)), skip: opt('--skip', ''), baseline });
    if (r.skipped) continue;
    results.push(r);
    console.error(`${r.decl}: selected ${r.selected ?? 'fallback'}, oracle ${r.oracle}, failing ${r.failing.length}, missed ${r.missed.length}`);
  }
  const missed = results.filter((r) => r.missed.length);
  const fellBack = results.filter((r) => r.mode !== 'selected').length;
  const summary = { commit: covmap.commit, oracle: opt('--oracle', 'closure'), samples: results.length, killed: results.filter((r) => r.failing.length).length, missedCount: missed.length, results };
  if (opt('--out')) fs.writeFileSync(opt('--out'), JSON.stringify(summary, null, 1));
  if (fellBack) console.log(`${fellBack} of ${results.length} mutations fell back to the caller's scope (nothing was tested for them)`);
  console.log(`recall: ${results.length} mutations, ${summary.killed} caught by some test, ${missed.length} with a failing package outside the selection`);
  for (const m of missed) console.log(`  MISSED ${m.decl}: ${m.missed.join(', ')}`);
  // a run where every sample fell back proved nothing: that is a failure, not a pass
  process.exit(missed.length || !results.length || fellBack === results.length ? 1 : 0);
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) main();
