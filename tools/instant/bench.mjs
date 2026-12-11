#!/usr/bin/env node
// Instant benchmark harness: honest wall-clock numbers for the routine-change feedback loop.
//   node tools/instant/bench.mjs [--only id,id] [--runs 5] [--cold] [--heavy] [--json out.json] [--list]
//
// Rules this harness keeps (docs/ci/INSTANT-BASELINE.md):
//  * wall-clock of the whole command including process start, never a number printed by the tool itself;
//  * scenarios are interleaved (run 1 of every scenario, then run 2 ...), so drift on a busy PC hits all of them alike;
//  * median, min and max of N runs, plus the CPU load of the machine before each round;
//  * warm runs use the shared Go cache read-only; cold runs use a throw-away GOCACHE next to the repo and delete it;
//  * it runs below-normal priority, never runs a package listed in tools/ci/desktop-packages.json (those need the
//    machine-wide desktop-first-instance lock), and never runs a full unlocked suite;
//  * an edit scenario changes one tracked file and always restores it (git checkout) in a finally block.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawnSync, execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
export const root = path.resolve(here, '../..');

/** Median, min, max, mean of a number list. Pure. */
export function stats(xs) {
  if (!xs.length) return { n: 0, median: null, min: null, max: null, mean: null };
  const s = [...xs].sort((a, b) => a - b);
  const mid = s.length >> 1;
  const median = s.length % 2 ? s[mid] : (s[mid - 1] + s[mid]) / 2;
  return { n: s.length, median, min: s[0], max: s[s.length - 1], mean: s.reduce((a, b) => a + b, 0) / s.length };
}

/** CPU busy fraction (0..1) of the whole machine over `ms`, from os.cpus() tick deltas. */
export function cpuLoad(ms = 300) {
  const snap = () => os.cpus().reduce((a, c) => { const t = c.times; a.idle += t.idle; a.total += t.user + t.nice + t.sys + t.idle + t.irq; return a; }, { idle: 0, total: 0 });
  const a = snap();
  const until = Date.now() + ms;
  while (Date.now() < until) { /* spin lightly */ Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, 20); }
  const b = snap();
  const total = b.total - a.total;
  return total > 0 ? 1 - (b.idle - a.idle) / total : 0;
}

/** Spawn a command, wall-time it. Returns { seconds, status, out }. */
export function timed(cmd, args, opts = {}) {
  const t0 = process.hrtime.bigint();
  const r = spawnSync(cmd, args, { cwd: opts.cwd || root, env: opts.env || process.env, encoding: 'utf8', maxBuffer: 1 << 28, windowsHide: true });
  const seconds = Number(process.hrtime.bigint() - t0) / 1e9;
  return { seconds, status: r.status, out: (r.stdout || '') + (r.stderr || ''), error: r.error ? String(r.error.message) : '' };
}

const readJson = (p) => JSON.parse(fs.readFileSync(p, 'utf8'));
const git = (...a) => execFileSync('git', a, { cwd: root, encoding: 'utf8', windowsHide: true, maxBuffer: 1 << 26 }).trim();

function desktopPackages() {
  const f = path.join(root, 'tools/ci/desktop-packages.json');
  return fs.existsSync(f) ? readJson(f).packages.map((p) => p.package) : [];
}

function goEnv(cold) {
  const env = { ...process.env };
  if (cold) env.GOCACHE = cold; else env.GOCACHE = process.env.INSTANT_GOCACHE || process.env.GOCACHE || execFileSync('go', ['env', 'GOCACHE'], { encoding: 'utf8', windowsHide: true }).trim();
  return env;
}

/** Packages that are safe to run unlocked: everything except the desktop packages and tools/. */
export function safePackages() {
  const mod = (fs.readFileSync(path.join(root, 'go.mod'), 'utf8').match(/^module\s+(\S+)/m) || [])[1];
  const skip = new Set(desktopPackages());
  const all = execFileSync('go', ['list', './...'], { cwd: root, encoding: 'utf8', windowsHide: true, env: goEnv() }).trim().split(/\r?\n/);
  return all.filter((p) => !skip.has(p) && !p.startsWith(`${mod}/tools/`));
}

function editLoop(pkgDir, mode) {
  return () => {
    const rel = fs.readdirSync(path.join(root, pkgDir)).filter((f) => f.endsWith('.go') && !f.endsWith('_test.go')).sort()[0];
    const file = path.join(pkgDir, rel).replace(/\\/g, '/');
    if (git('status', '--porcelain', '--', file)) throw new Error(`${file} has local changes: refusing to edit it`);
    const abs = path.join(root, file);
    try {
      fs.appendFileSync(abs, `\n// instant-bench ${process.hrtime.bigint()}\n`);
      const env = goEnv();
      if (mode === 'vet') return timed('go', ['vet', `./${pkgDir}`], { env });
      if (mode === 'link') return timed('go', ['test', '-count=1', '-run', '^$', `./${pkgDir}`], { env });
      return timed('go', ['test', '-count=1', `./${pkgDir}`], { env });
    } finally {
      git('checkout', '--', file);
    }
  };
}

/** Scenario registry. `cold` ones are only run with --cold; `heavy` ones only with --heavy. */
export function buildScenarios() {
  const S = [];
  const add = (id, group, label, run, flags = {}) => S.push({ id, group, label, run, ...flags });
  const env = () => goEnv();

  add('go-list', 'Go tool floor', 'go list ./... (package names)', () => timed('go', ['list', './...'], { env: env() }));
  add('go-list-graph', 'Go tool floor', 'go list -deps -test -json ./... (full graph)', () => timed('go', ['list', '-deps', '-test', '-json', './...'], { env: env() }));
  add('go-build-warm', 'Go tool floor', 'go build ./... (nothing changed)', () => timed('go', ['build', './...'], { env: env() }));
  add('go-vet-warm', 'Go tool floor', 'go vet, all safe packages (nothing changed)', () => timed('go', ['vet', ...safePackages()], { env: env() }));
  for (const n of [1, 20]) add(`go-test-cached-${n}`, 'Go test, everything cached', `go test, ${n} package(s), all results cached`, () => timed('go', ['test', ...safePackages().slice(0, n)], { env: env() }));
  add('go-test-cached-all', 'Go test, everything cached', 'go test, all safe packages, all results cached', () => timed('go', ['test', ...safePackages()], { env: env() }), { heavy: true });

  for (const [pkg, tag] of [['internal/clock', 'small'], ['internal/store', 'medium']]) {
    add(`edit-${tag}-vet`, 'One edit, one package', `edit ${pkg}, go vet`, editLoop(pkg, 'vet'));
    add(`edit-${tag}-link`, 'One edit, one package', `edit ${pkg}, compile and link only`, editLoop(pkg, 'link'));
  }
  add('edit-small-test', 'One edit, one package', 'edit internal/clock, compile, link and run its tests', editLoop('internal/clock', 'test'));
  add('edit-medium-test', 'One edit, one package', 'edit internal/store, compile, link and run its tests', editLoop('internal/store', 'test'), { heavy: true });

  const set = readJson(path.join(here, 'commit-set.json')).commits;
  for (const c of set) {
    add(`select-${c.id}`, 'Selection tool (impact.mjs) on the fixed commits', `impact.mjs, ${c.id}: ${c.class}`, () => {
      const r = timed('node', ['tools/ci/impact.mjs', '--base', `${c.sha}^1`, '--head', c.sha], { env: env() });
      const kv = Object.fromEntries(r.out.split(/\r?\n/).filter((l) => /^[a-z_0-9]+=/.test(l)).map((l) => [l.slice(0, l.indexOf('=')), l.slice(l.indexOf('=') + 1)]));
      r.info = { widen: kv.widen, packages: `${kv.packages_selected} of ${kv.packages_total}`, e2eSpecs: kv.e2e_all === 'true' ? 'all' : (kv.e2e_specs || '').split(' ').filter(Boolean).length };
      return r;
    });
  }

  const coldCache = () => path.join(path.dirname(root), `instant-cold-cache-${process.pid}`);
  const cold = (fn) => () => { const dir = coldCache(); try { return fn(dir); } finally { fs.rmSync(dir, { recursive: true, force: true }); } };
  add('cold-build-small', 'Cold Go cache (throw-away GOCACHE)', 'go build ./internal/clock, empty cache', cold((d) => timed('go', ['build', './internal/clock'], { env: goEnv(d) })), { cold: true });
  add('cold-test-small', 'Cold Go cache (throw-away GOCACHE)', 'go test ./internal/clock, empty cache', cold((d) => timed('go', ['test', '-count=1', './internal/clock'], { env: goEnv(d) })), { cold: true });
  add('cold-build-all', 'Cold Go cache (throw-away GOCACHE)', 'go build ./..., empty cache', cold((d) => timed('go', ['build', './...'], { env: goEnv(d) })), { cold: true, heavy: true });
  return S;
}

function main() {
  const a = process.argv.slice(2);
  const opt = (k, d) => { const i = a.indexOf(k); return i < 0 ? d : a[i + 1]; };
  const flag = (k) => a.includes(k);
  const scenarios = buildScenarios();
  if (flag('--list')) { for (const s of scenarios) console.log(`${s.id}\t${s.cold ? 'cold ' : ''}${s.heavy ? 'heavy ' : ''}${s.label}`); return; }
  const only = (opt('--only', '') || '').split(',').filter(Boolean);
  const runs = Number(opt('--runs', '5'));
  const picked = scenarios.filter((s) => (only.length ? only.includes(s.id) : true) && (!s.cold || flag('--cold') || only.includes(s.id)) && (!s.heavy || flag('--heavy') || only.includes(s.id)));
  try { os.setPriority(os.constants.priority.PRIORITY_BELOW_NORMAL); } catch { /* not allowed: fine */ }
  const results = new Map(picked.map((s) => [s.id, { id: s.id, group: s.group, label: s.label, cold: !!s.cold, seconds: [], status: [], info: null }]));
  const loads = [];
  for (let i = 0; i < runs; i++) {
    const load = cpuLoad();
    loads.push(load);
    for (const s of picked) {
      let r;
      try { r = s.run(); } catch (e) { r = { seconds: NaN, status: -1, out: String(e.message), error: String(e.message) }; }
      const row = results.get(s.id);
      if (Number.isFinite(r.seconds)) row.seconds.push(r.seconds);
      row.status.push(r.status);
      if (r.info) row.info = r.info;
      process.stderr.write(`run ${i + 1}/${runs} ${s.id.padEnd(26)} ${Number.isFinite(r.seconds) ? r.seconds.toFixed(2) : 'ERR'} s (exit ${r.status}, machine load before this round ${(load * 100).toFixed(0)}%)\n`);
    }
  }
  const out = {
    meta: {
      at: new Date().toISOString(), host: os.hostname(), cores: os.cpus().length, platform: `${os.platform()} ${os.release()}`,
      go: execFileSync('go', ['version'], { encoding: 'utf8', windowsHide: true }).trim(), node: process.version,
      commit: git('rev-parse', 'HEAD'), runs, loadBeforeRounds: loads.map((l) => Math.round(l * 100)), priority: 'below normal',
    },
    scenarios: [...results.values()].map((r) => ({ ...r, ...stats(r.seconds) })),
  };
  const jp = opt('--json', '');
  if (jp) fs.writeFileSync(jp, JSON.stringify(out, null, 1) + '\n');
  console.log(`\n| Scenario | n | median s | min s | max s | exit codes |\n|---|---|---|---|---|---|`);
  for (const r of out.scenarios) console.log(`| ${r.label} | ${r.n} | ${r.median?.toFixed(2)} | ${r.min?.toFixed(2)} | ${r.max?.toFixed(2)} | ${[...new Set(r.status)].join(',')} |`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) main();
