#!/usr/bin/env node
// Build the coverage map: for every Go test package, which functions its tests execute anywhere in the module.
//   node tools/instant/covmap/build.mjs --out covmap.json [--packages file] [--shard i/n] [--jobs 2] [--skip regex] [--pkgs dir,dir]
//   node tools/instant/covmap/build.mjs --merge part1.json part2.json ... --out covmap.json
// Heavy (one instrumented test run per package): meant for the nightly GitHub job, not for a developer machine. A package whose run fails,
// times out or yields no profile is recorded as unmapped; selection treats an unmapped package as "run it when anything it imports changed".
import { spawn, spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { indexTree, root, git, moduleOf } from '../lib/index.mjs';
import { dirOf } from '../lib/graph.mjs';
import { coveredBlocks, coveredDecls } from './profile.mjs';

const SCHEMA = 1;

export function testDirs(files) {
  const dirs = new Set();
  for (const f of files) if (!f.error && f.path.endsWith('_test.go') && (f.decls || []).some((d) => d.test)) dirs.add(dirOf(f.path));
  return [...dirs].sort();
}

/** Compose parts (shards) into one map. A package present in two parts keeps the mapped one. */
export function mergeMaps(parts) {
  const first = parts[0];
  const out = { schema: SCHEMA, commit: first.commit, module: first.module, go: first.go, built: first.built, decls: [], packages: {} };
  const ids = new Map();
  const idOf = (s) => { let i = ids.get(s); if (i === undefined) { i = out.decls.length; ids.set(s, i); out.decls.push(s); } return i; };
  for (const p of parts) {
    if (p.commit !== first.commit || p.module !== first.module) throw new Error('map parts come from different commits');
    for (const [dir, e] of Object.entries(p.packages)) {
      if (out.packages[dir]?.ok && !e.ok) continue;
      out.packages[dir] = e.ok ? { ok: true, seconds: e.seconds, skipped: e.skipped || 0, covered: e.covered.map((i) => idOf(p.decls[i])).sort((a, b) => a - b) } : e;
    }
  }
  return out;
}

/** Build the map for the module at `cwd`. `only` limits the test packages (dirs); `names` overrides the package-name lookup (tests). */
export async function buildMap({ cwd = root, jobs = 2, skip = '', only = null, shard = null, names, onlyFile = null } = {}) {
  const mod = moduleOf(cwd);
  const idx = indexTree({ cwd, names });
  let dirs = testDirs(idx.files);
  if (onlyFile) { const want = new Set(fs.readFileSync(onlyFile, 'utf8').split(/\s+/).filter(Boolean).map((p) => (p.startsWith(mod + '/') ? p.slice(mod.length + 1) : p === mod ? '.' : p))); dirs = dirs.filter((d) => want.has(d)); }
  if (only) { const want = new Set(only); dirs = dirs.filter((d) => want.has(d)); }
  if (shard) dirs = dirs.filter((_, i) => i % shard[1] === shard[0] - 1);
  console.error(`${dirs.length} test packages, ${jobs} at a time`);
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'covmap-'));
  const ids = new Map(), table = [];
  const idOf = (s) => { let i = ids.get(s); if (i === undefined) { i = table.length; ids.set(s, i); table.push(s); } return i; };
  const packages = {};
  let next = 0;
  const runOne = (dir) => new Promise((resolve) => {
    const prof = path.join(tmp, dir.replace(/[^\w]/g, '_') + '.out');
    const t0 = performance.now();
    const args = ['test', '-json', '-count=1', '-timeout', '8m', '-covermode=set', `-coverpkg=${mod}/...`, `-coverprofile=${prof}`];
    if (skip) args.push('-skip', skip);
    args.push(dir === '.' ? mod : `${mod}/${dir}`);
    const p = spawn('go', args, { cwd, stdio: ['ignore', 'pipe', 'ignore'], windowsHide: true, env: { ...process.env, CGO_ENABLED: process.env.CGO_ENABLED ?? '0' } });
    // a skipped test did not run: the package's recorded coverage is not evidence for what the skip hides
    let skipped = 0, rest = '';
    p.stdout.on('data', (d) => { rest += d; let i; while ((i = rest.indexOf('\n')) >= 0) { const l = rest.slice(0, i); rest = rest.slice(i + 1); if (l.includes('"Action":"skip"') && l.includes('"Test":')) skipped++; } });
    p.on('exit', (code) => {
      const seconds = +((performance.now() - t0) / 1000).toFixed(1);
      if (code === 0 && fs.existsSync(prof)) {
        const ok = [...coveredDecls(coveredBlocks(fs.readFileSync(prof, 'utf8'), mod), idx.files)].map(idOf).sort((x, y) => x - y);
        packages[dir] = { ok: true, seconds, skipped, covered: ok };
      } else packages[dir] = { ok: false, seconds, why: `go test exit ${code}` };
      fs.rmSync(prof, { force: true });
      resolve();
    });
  });
  await Promise.all(Array.from({ length: jobs }, async () => { while (next < dirs.length) await runOne(dirs[next++]); }));
  fs.rmSync(tmp, { recursive: true, force: true });
  return { schema: SCHEMA, commit: git(['rev-parse', 'HEAD'], cwd).trim(), module: mod, go: spawnSync('go', ['env', 'GOVERSION'], { encoding: 'utf8', windowsHide: true }).stdout.trim(), built: new Date().toISOString(), decls: table, packages };
}

async function main() {
  const a = process.argv.slice(2);
  const opt = (k, d) => { const i = a.indexOf(k); return i < 0 ? d : a[i + 1]; };
  const outFile = opt('--out', 'covmap.json');
  if (a.includes('--merge')) {
    const parts = a.slice(a.indexOf('--merge') + 1).filter((x) => !x.startsWith('--') && x !== outFile).map((f) => JSON.parse(fs.readFileSync(f, 'utf8')));
    fs.writeFileSync(outFile, JSON.stringify(mergeMaps(parts)));
    console.log(`merged ${parts.length} parts into ${outFile}`);
    return;
  }
  const sh = /^(\d+)\/(\d+)$/.exec(opt('--shard', ''));
  const map = await buildMap({ jobs: Number(opt('--jobs', 2)), skip: opt('--skip', ''), only: opt('--pkgs') ? opt('--pkgs').split(',') : null, shard: sh ? [Number(sh[1]), Number(sh[2])] : null, onlyFile: opt('--packages') });
  fs.writeFileSync(outFile, JSON.stringify(map));
  const ok = Object.values(map.packages).filter((p) => p.ok).length;
  console.log(`covmap: ${ok} of ${Object.keys(map.packages).length} packages mapped, ${map.decls.length} functions, ${(fs.statSync(outFile).size / 1e6).toFixed(1)} MB -> ${outFile}`);
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) main();
