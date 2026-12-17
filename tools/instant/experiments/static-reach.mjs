// Experiment: how many tests does a name-based static call graph select for a random function-body edit?
//   node tools/instant/experiments/static-reach.mjs [--samples 400]
// Result on develop at 766288d3c (11,044 tests): median 10,927; 89 percent of edits reach more than 5,000 tests; 8 percent reach 10 or fewer (400 samples).
// That is why Instant selects tests from recorded coverage (tools/instant/cover) and not from this graph (docs/ci/INSTANT-DESIGN.md).
// The edges are the sound over-approximation: a reference by identifier, by package-qualified name, or by selector name (any method
// or field of that name in the module, because without types the receiver is unknown), plus shared route literals.
import { indexTree } from '../lib/index.mjs';
import { buildGraph, dirOf } from '../lib/graph.mjs';
import fs from 'node:fs';
import path from 'node:path';
import { root } from '../lib/index.mjs';

const samples = Number((process.argv.includes('--samples') ? process.argv[process.argv.indexOf('--samples') + 1] : 400));
const mod = (fs.readFileSync(path.join(root, 'go.mod'), 'utf8').match(/^module\s+(\S+)/m) || [])[1];
const { files } = indexTree();
const g = buildGraph(files, mod);

const dependents = new Map();
const edge = (to, from) => { let s = dependents.get(to); if (!s) dependents.set(to, s = new Set()); s.add(from); };
for (const e of g.decls.values()) {
  const d = e.d;
  for (const n of d.u || []) for (const t of g.byDirName.get(`${e.dir}\0${n}`) || []) if (t !== e.id) edge(t, e.id);
  for (const q of d.q || []) {
    const cut = q.lastIndexOf('.');
    const dir = g.dirByImport(q.slice(0, cut));
    if (dir === null) continue;
    for (const t of g.byDirName.get(`${dir}\0${q.slice(cut + 1)}`) || []) edge(t, e.id);
  }
  for (const n of d.s || []) for (const t of g.methodsByName.get(n) || []) if (t !== e.id) edge(t, e.id);
}

const cands = [...g.decls.values()].filter((e) => !e.test && (e.d.kind === 'func' || e.d.kind === 'method') && !e.dir.startsWith('tools/'));
let seed = 12345;
const rnd = () => (seed = (seed * 1103515245 + 12345) & 0x7fffffff) / 0x7fffffff;
const reach = (id) => {
  const seen = new Set([id]), st = [id];
  let t = 0;
  while (st.length) { const x = st.pop(); for (const d of dependents.get(x) || []) if (!seen.has(d)) { seen.add(d); st.push(d); } }
  for (const x of seen) if (g.decls.get(x)?.d.test === 'Test') t++;
  return t;
};
const r = Array.from({ length: samples }, () => reach(cands[Math.floor(rnd() * cands.length)].id)).sort((a, b) => a - b);
const q = (p) => r[Math.floor(p * (r.length - 1))];
const total = [...g.tests.values()].reduce((a, x) => a + x.length, 0);
console.log(`tests in module: ${total}`);
console.log(`tests reached by one random function-body edit (${samples} samples): p10 ${q(0.1)}, median ${q(0.5)}, p90 ${q(0.9)}, max ${r[r.length - 1]}`);
console.log(`share reaching <= 10 tests: ${((r.filter((x) => x <= 10).length / r.length) * 100).toFixed(0)}%, <= 100: ${((r.filter((x) => x <= 100).length / r.length) * 100).toFixed(0)}%, > 5000: ${((r.filter((x) => x > 5000).length / r.length) * 100).toFixed(0)}%`);
void dirOf;
