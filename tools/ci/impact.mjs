// Impact selection: what a change touches, so a run checks only that (the full run on master and the promotion pull request ignores it).
//   node tools/ci/impact.mjs [--base <ref>] [--head <ref>] [--files <list file>] [--map tools/ci/impact-map.json]
//                            [--report impact-report.json] [--history impact-history.jsonl] [--label <text>]
// Prints key=value lines (also written to $GITHUB_OUTPUT), a table on $GITHUB_STEP_SUMMARY, the JSON report and one line of history.
// It builds on fast-scope.mjs (classify, withDependents, loadGoGraph): the Go package selection is the same function, the data (what a test
// reads outside its folder, what widens everything, which web file feeds which e2e spec) lives in impact-map.json.
// Rule: when in doubt, widen. A path the map does not know selects everything. Self-test: tools/ci/test-impact.mjs.
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { classify, withDependents, loadGoGraph, globMatch } from './fast-scope.mjs';

const here = path.dirname(fileURLToPath(import.meta.url));
export const loadMap = (p = path.join(here, 'impact-map.json')) => JSON.parse(fs.readFileSync(p, 'utf8'));
/** Seconds of work one shard should carry; fewer packages get fewer shards. */
export const SHARD_TARGET_SECONDS = 300;
const any = (globs, f) => (globs || []).some((g) => globMatch(g, f));

/** Seconds a package list takes, from a weights file ({default, weights}); packages not listed count as the default. */
export function weigh(cfg, pkgs) {
  const w = cfg?.weights || {};
  return pkgs.reduce((t, p) => t + (Object.hasOwn(w, p) ? w[p] : cfg?.default ?? 2), 0);
}

/** The e2e specs and UI-audit screens a set of changed files affects. Returns { all, specs:Set, screens:Set, areas:Set, reasons }. */
export function selectE2e(files, map, allSpecs) {
  const out = { all: false, specs: new Set(), screens: new Set(), areas: new Set(), reasons: [] };
  const e = map.e2e;
  const specDir = 'tools/e2e/specs/';
  for (const f of files) {
    if (any(e.ignore, f)) continue;
    if (f.startsWith(specDir)) {
      const n = f.slice(specDir.length);
      if (allSpecs.includes(n)) { out.specs.add(n); out.reasons.push(`${f}: the spec itself`); continue; }
    }
    if (any(e.sharedPaths, f) || any(map.uiaudit.shared, f)) { out.all = true; out.reasons.push(`${f}: shared by every screen`); continue; }
    let hit = false;
    for (const [area, a] of Object.entries(e.areas)) if (any(a.paths, f)) { out.areas.add(area); hit = true; }
    if (hit) continue;
    out.all = true; out.reasons.push(`${f}: no e2e area knows this path`);
  }
  if (out.all) { for (const s of allSpecs) out.specs.add(s); }
  else {
    for (const [spec, areas] of Object.entries(e.specs)) if (areas.some((a) => out.areas.has(a))) out.specs.add(spec);
    for (const a of out.areas) for (const g of map.uiaudit.areas[a] || []) out.screens.add(g);
  }
  return out;
}

/** Everything one change selects. `ctx`: { map, graph, dirOf, pkgDirs, allPackages, weights:{tests,race}, allSpecs, modulePath }. Pure. */
export function computeImpact(rawFiles, ctx) {
  const { map, graph, dirOf, pkgDirs } = ctx;
  const files = [...new Set(rawFiles.map((f) => f.replace(/\\/g, '/')))].sort();
  const reasons = [];
  const r = { files, widen: false, notes: false, reasons };
  const c = classify(files, pkgDirs, map.reads);
  const wideFiles = files.filter((f) => any(map.wide, f));
  r.widen = c.all || wideFiles.length > 0 || files.length === 0;
  for (const f of wideFiles) reasons.push(`${f}: can affect everything (impact-map wide)`);
  if (files.length === 0) reasons.push('no changed files found: everything');
  r.notes = !r.widen && c.notes;
  reasons.push(...c.reasons.filter((x) => !x.endsWith(': notes')));

  const all = ctx.allPackages;
  let pkgs;
  if (r.widen) pkgs = [...all];
  else {
    const seeds = [...c.dirs].map((d) => dirOf.get(d)).filter(Boolean);
    pkgs = seeds.length ? withDependents(graph, seeds).filter((p) => all.includes(p)) : [];
  }
  r.go = pkgs.length > 0 || r.widen || c.gofiles.length > 0;
  r.packages = pkgs;
  r.web = r.widen || c.web;

  const e2e = r.widen ? { all: true, specs: new Set(ctx.allSpecs), screens: new Set(), reasons: [] } : selectE2e(files, map, ctx.allSpecs);
  r.e2e = { all: e2e.all, specs: [...e2e.specs].sort(), screens: e2e.all ? ['all'] : [...e2e.screens].sort() };
  if (!r.widen) reasons.push(...e2e.reasons);

  const code = r.widen || !c.notes;
  const exeDirs = ['.', 'cmd/audit-explorer', 'cmd/unravis'].map((d) => dirOf.get(d)).filter(Boolean); // the packages the demo and real exes are built from
  const touchedExe = r.widen || c.web || exeDirs.some((p) => pkgs.includes(p));
  const sc = map.consumers;
  r.docsCheck = r.widen || files.some((f) => any(sc.docsCheck.paths, f));
  r.screenshots = r.widen || files.some((f) => any(sc.screenshots.paths, f)) || touchedExe;
  r.exe = code && touchedExe;
  r.sidecar = r.widen || files.some((f) => any(sc.sidecar.paths, f)) || sc.sidecar.packages.some((d) => pkgs.includes(dirOf.get(d)));
  r.powershell = r.widen || files.some((f) => any(sc.powershell.paths, f));
  r.race = r.go ? pkgs : [];
  r.lint = r.widen || c.gofiles.length > 0 || files.some((f) => /\.golangci/.test(f));

  const total = all.length;
  const skippedPk = all.filter((p) => !pkgs.includes(p));
  r.counts = { packages: [pkgs.length, total], specs: [r.e2e.specs.length, ctx.allSpecs.length] };
  r.savedSeconds = {
    tests: Math.round(weigh(ctx.weights.tests, skippedPk)),
    race: Math.round(weigh(ctx.weights.race, skippedPk)),
  };
  r.skipped = { packages: skippedPk.length, specs: ctx.allSpecs.length - r.e2e.specs.length };
  return r;
}

function git(...a) { return execFileSync('git', a, { encoding: 'utf8', maxBuffer: 64 << 20 }); }
const readJson = (p) => (fs.existsSync(p) ? JSON.parse(fs.readFileSync(p, 'utf8')) : null);

export function loadContext(root = process.cwd(), mapPath) {
  const { graph, dirOf, pkgDirs } = loadGoGraph();
  const mod = (fs.readFileSync(path.join(root, 'go.mod'), 'utf8').match(/^module\s+(\S+)/m) || [])[1];
  const allPackages = [...graph.keys()].sort();
  const specDir = path.join(root, 'tools/e2e/specs');
  const allSpecs = fs.existsSync(specDir) ? fs.readdirSync(specDir).filter((n) => /\.spec\.ts$/.test(n)).sort() : [];
  return {
    map: loadMap(mapPath), graph, dirOf, pkgDirs, allPackages, allSpecs, modulePath: mod,
    weights: { tests: readJson(path.join(here, 'go-shard-weights.json')), race: readJson(path.join(here, 'go-race-shard-weights.json')) },
  };
}

export function summaryTable(r, label = '') {
  const n = (a) => `${a[0]} of ${a[1]}`;
  const lines = [
    `### Impact selection${label ? ` (${label})` : ''}`, '',
    r.widen ? '**Everything runs** (a change that can affect all of it).' : r.notes ? 'Only notes changed: nothing to run.' : 'Only the impacted parts run.', '',
    '| What | Selected |', '|---|---|',
    `| Go packages | ${n(r.counts.packages)} |`, `| e2e specs | ${n(r.counts.specs)} |`,
    `| web | ${r.web} |`, `| lint | ${r.lint} |`, `| docs-check | ${r.docsCheck} |`, `| screenshots | ${r.screenshots} |`,
    `| exe build | ${r.exe} |`, `| desktop sidecar | ${r.sidecar} |`, `| powershell tests | ${r.powershell} |`,
    `| estimated runner seconds saved | tests ${r.savedSeconds.tests}, race ${r.savedSeconds.race} |`, '',
    `Changed files: ${r.files.length}. Why:`, '', ...r.reasons.slice(0, 40).map((x) => `- ${x}`),
  ];
  if (r.reasons.length > 40) lines.push(`- ... and ${r.reasons.length - 40} more`);
  return lines.join('\n') + '\n';
}

function main() {
  const a = process.argv.slice(2);
  const opt = (k, d) => { const i = a.indexOf(k); return i < 0 ? d : a[i + 1]; };
  const base = opt('--base', 'HEAD^1'), head = opt('--head', 'HEAD');
  const filesFrom = opt('--files', '');
  const files = filesFrom
    ? fs.readFileSync(filesFrom, 'utf8').split('\n').map((s) => s.trim()).filter(Boolean)
    : git('diff', '--no-renames', '--name-only', base, head).split('\n').map((s) => s.trim()).filter(Boolean);
  const ctx = loadContext(process.cwd(), opt('--map'));
  const r = computeImpact(files, ctx);
  const label = opt('--label', '');
  const emit = (k, v) => { console.log(`${k}=${v}`); if (process.env.GITHUB_OUTPUT) fs.appendFileSync(process.env.GITHUB_OUTPUT, `${k}=${v}\n`); };
  const total = ctx.allPackages.length;
  emit('widen', r.widen); emit('notes', r.notes); emit('go', r.go); emit('web', r.web);
  emit('packages', r.widen || r.packages.length === total ? 'all' : r.packages.join(' '));
  emit('packages_selected', r.packages.length); emit('packages_total', total);
  emit('e2e', r.e2e.specs.length > 0); emit('e2e_all', r.e2e.all); emit('e2e_specs', r.e2e.all ? 'all' : r.e2e.specs.join(' '));
  emit('uiaudit_screens', r.e2e.screens.join(' '));
  emit('docs_check', r.docsCheck); emit('screenshots', r.screenshots); emit('exe', r.exe); emit('sidecar', r.sidecar);
  emit('powershell', r.powershell); emit('lint', r.lint);
  // Jobs and shards: a shard job costs about a minute to start, so a small selection gets fewer shards (never zero: the job's `if` skips it).
  const pkgs = r.widen ? ctx.allPackages : r.packages;
  const shards = (cfg) => { const n = r.widen ? 4 : Math.min(4, Math.max(1, Math.ceil(weigh(cfg, pkgs) / SHARD_TARGET_SECONDS))); return { n, list: JSON.stringify(Array.from({ length: n }, (_, i) => i + 1)) }; };
  const sw = shards(ctx.weights.tests), sr = shards(ctx.weights.race);
  emit('run_go', r.widen || r.packages.length > 0); emit('run_web', r.web); emit('run_sidecar', r.sidecar); emit('run_powershell', r.powershell);
  emit('shards_win', sw.list); emit('of_win', sw.n); emit('shards_race', sr.list); emit('of_race', sr.n);
  const report = { label, base, head, at: new Date().toISOString(), ...r, e2e: { ...r.e2e, total: ctx.allSpecs.length }, packages: r.packages };
  const rp = opt('--report', '');
  if (rp) fs.writeFileSync(rp, JSON.stringify(report, null, 1));
  const hp = opt('--history', '');
  if (hp) {
    const prev = fs.existsSync(hp) ? fs.readFileSync(hp, 'utf8').split('\n').filter(Boolean) : [];
    const line = JSON.stringify({ at: report.at, label, head, files: r.files.length, widen: r.widen, packages: r.counts.packages, specs: r.counts.specs, saved: r.savedSeconds });
    fs.writeFileSync(hp, [...prev, line].slice(-200).join('\n') + '\n');
  }
  const table = summaryTable(r, label);
  console.log(table);
  if (process.env.GITHUB_STEP_SUMMARY) fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY, table);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main();
