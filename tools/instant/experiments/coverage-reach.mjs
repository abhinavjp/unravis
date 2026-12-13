// Experiment: how many importer packages actually execute a function of a heavily imported package?
// For package X: run each importer's tests with -coverpkg=X, read which functions of X ran (go tool cover -func), report per function
// the share of importers that execute it. This is the precision a coverage-based selection would have over "run every importer".
//   node tools/instant/experiments/coverage-reach.mjs <import path of X> [jobs]
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

const target = process.argv[2];
const jobs = Number(process.argv[3] || 3);
if (!target) { console.error('usage: coverage-reach.mjs <import path> [jobs]'); process.exit(2); }
const sh = (cmd, args, opts = {}) => spawnSync(cmd, args, { encoding: 'utf8', maxBuffer: 1 << 28, windowsHide: true, ...opts });

// importers = packages whose package, test or external test imports X
const list = sh('go', ['list', '-test', '-f', '{{.ImportPath}}\t{{join .Imports " "}} {{join .TestImports " "}} {{join .XTestImports " "}}', './...']).stdout.split('\n').filter(Boolean);
const importers = new Set();
for (const l of list) {
  const [p, rest] = l.split('\t');
  const base = p.replace(/ \[.*\]$/, '').replace(/\.test$/, '').replace(/_test$/, '');
  if (base === target) continue;
  if ((rest || '').split(' ').includes(target)) importers.add(base);
}
const pkgs = [...importers].sort();
console.error(`${pkgs.length} importers of ${target}`);

const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'covreach-'));
const funcs = new Map(); // func -> {pct max, importers executing it}
const times = [];
let next = 0;
const run1 = (pkg) => new Promise((resolve) => {
  const prof = path.join(dir, pkg.replace(/[^\w]/g, '_') + '.out');
  const t0 = performance.now();
  const p = spawn('go', ['test', '-count=1', `-coverpkg=${target}`, `-coverprofile=${prof}`, pkg], { stdio: 'ignore', windowsHide: true });
  p.on('exit', (code) => {
    times.push((performance.now() - t0) / 1000);
    if (code === 0 && fs.existsSync(prof)) {
      const out = sh('go', ['tool', 'cover', `-func=${prof}`]).stdout.split('\n');
      for (const l of out) {
        const m = l.match(/^(\S+?):(\d+):\s+(\S+)\s+([\d.]+)%$/);
        if (!m) continue;
        const key = `${m[1]}:${m[3]}`;
        const e = funcs.get(key) || { n: 0, who: [] };
        if (Number(m[4]) > 0) { e.n++; e.who.push(pkg); }
        funcs.set(key, e);
      }
    } else console.error(`  ${pkg}: exit ${code} (not counted)`);
    resolve();
  });
});
await Promise.all(Array.from({ length: jobs }, async () => { while (next < pkgs.length) await run1(pkgs[next++]); }));
const rows = [...funcs.entries()].map(([k, v]) => ({ func: k, executedBy: v.n })).sort((a, b) => b.executedBy - a.executedBy);
const total = pkgs.length;
const buckets = { '0': 0, '1-3': 0, '4-10': 0, '11-25%': 0, '26-50%': 0, '>50%': 0 };
for (const r of rows) {
  const n = r.executedBy;
  if (n === 0) buckets['0']++; else if (n <= 3) buckets['1-3']++; else if (n <= 10) buckets['4-10']++; else if (n <= total * 0.25) buckets['11-25%']++; else if (n <= total * 0.5) buckets['26-50%']++; else buckets['>50%']++;
}
const mean = rows.reduce((a, r) => a + r.executedBy, 0) / (rows.length || 1);
console.log(JSON.stringify({ target, importers: total, functions: rows.length, meanImportersPerFunction: +mean.toFixed(1), meanSharePercent: +(100 * mean / total).toFixed(1), buckets, medianTestSeconds: +[...times].sort((a, b) => a - b)[Math.floor(times.length / 2)]?.toFixed(1), totalSeconds: +times.reduce((a, b) => a + b, 0).toFixed(0), top: rows.slice(0, 5), sampleLeast: rows.filter((r) => r.executedBy > 0).slice(-5) }, null, 1));
fs.rmSync(dir, { recursive: true, force: true });
