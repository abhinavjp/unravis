// The Instant impact matrix: Code -> Dependencies -> Features -> User journeys -> Risks -> Test cases.
// Derived on every run from the sources (goidx index, go imports, entrypoints.json, impact-map.json, specs, risk-map.json). Nothing
// here is hand-maintained except risk-map.json and the baseline of known gaps; a new package, route or spec appears by itself.
import fs from 'node:fs';
import path from 'node:path';
import { buildGraph, dirOf } from '../lib/graph.mjs';

const read = (root, p) => fs.readFileSync(path.join(root, p), 'utf8');
const readJson = (root, p) => JSON.parse(read(root, p));
const exists = (root, p) => fs.existsSync(path.join(root, p));
const listDir = (root, p) => (exists(root, p) ? fs.readdirSync(path.join(root, p)) : []);
const sorted = (it) => [...it].sort();

/** "/api/cases/{id}/archive" -> regex over concrete or templated URLs. */
export function routeRegex(pattern) {
  const p = pattern.replace(/^[A-Z]+\s+/, '');
  const re = p.split('/').map((seg) => (/^\{.*\}$/.test(seg) ? '[^/?#]+' : seg.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))).join('/');
  return new RegExp(`^${re}/?$`);
}
const verbOf = (key) => (/^([A-Z]+)\s/.exec(key) || [])[1] || '';
const pathOf = (key) => key.replace(/^[A-Z]+\s+/, '');

/** URL literals in a source text, templated parts normalised: `/api/cases/${id}/archive` -> /api/cases/x/archive. */
export function urlLiterals(text) {
  const out = new Set();
  for (const m of text.matchAll(/(['"`])(\/api\/[^'"`\n]*)\1/g)) {
    const u = m[2].replace(/\$\{[^}]*\}/g, 'x').replace(/%[sdvq]/g, 'x').split('?')[0];
    out.add(u);
  }
  return out;
}

export function buildMatrix({ root, index, modulePath, risk, entry, map, specs, webSources }) {
  const g = buildGraph(index, modulePath);
  const pkgs = new Map();
  const dirs = sorted(g.dirs.keys());
  for (const dir of dirs) {
    const di = g.dirs.get(dir);
    const nonTest = di.files.filter((f) => !f.endsWith('_test.go'));
    pkgs.set(dir, {
      dir, files: nonTest.length, testFiles: di.files.length - nonTest.length,
      tests: sorted((g.tests.get(dir) || []).map((t) => t.name)),
      deps: sorted(g.pkgImportsNonTest?.get(dir) || []), rdeps: [], risks: [], features: [],
    });
  }
  // dependencies from non-test imports, so a test-only import does not make a package a dependency of production code
  const nonTestImports = new Map();
  for (const f of index) {
    if (f.error || f.path.endsWith('_test.go')) continue;
    const dir = dirOf(f.path);
    const set = nonTestImports.get(dir) || nonTestImports.set(dir, new Set()).get(dir);
    for (const p of Object.values(f.imports || {})) { const d = g.dirByImport(p); if (d !== null && d !== dir) set.add(d); }
  }
  for (const [dir, p] of pkgs) p.deps = sorted(nonTestImports.get(dir) || []);
  for (const [dir, p] of pkgs) for (const d of p.deps) pkgs.get(d)?.rdeps.push(dir);
  for (const p of pkgs.values()) p.rdeps.sort();

  // risks
  const matched = new Map(); // rule id -> dirs
  const crypto = new Set(risk.cryptoImportsMakeSensitive || []);
  for (const f of index) {
    if (f.error || f.path.endsWith('_test.go')) continue;
    const p = pkgs.get(dirOf(f.path));
    if (!p) continue;
    for (const imp of Object.values(f.imports || {})) if (crypto.has(imp) && !p.cryptoUse) p.cryptoUse = true;
  }
  for (const rule of risk.rules) {
    const hit = [];
    for (const dir of rule.dirs) { const p = pkgs.get(dir); if (p) { hit.push(dir); p.risks.push({ rule: rule.id, tag: rule.tag, policy: rule.policy }); } }
    matched.set(rule.id, hit);
  }
  for (const p of pkgs.values()) {
    if (p.cryptoUse && !p.risks.length) p.risks.push({ rule: 'crypto-import', tag: 'security', policy: 'sensitive', auto: true });
    delete p.cryptoUse;
  }

  // features: routes of entrypoints.json joined to the handler declarations found in the index
  const regs = []; // { pattern, dir, decl, refs }
  for (const f of index) {
    if (f.error || f.path.endsWith('_test.go')) continue;
    for (const d of f.decls) for (const r of d.routes || []) regs.push({ pattern: r.pattern, file: f.path, dir: dirOf(f.path), decl: d.key, refs: r.refs });
  }
  const byFull = new Map(), byPath = new Map();
  for (const r of regs) { (byFull.get(r.pattern) || byFull.set(r.pattern, []).get(r.pattern)).push(r); (byPath.get(pathOf(r.pattern)) || byPath.set(pathOf(r.pattern), []).get(pathOf(r.pattern))).push(r); }
  const features = [];
  const addFeature = (kind, key, ui, extra = {}) => features.push({ kind, key, ui: ui || null, ...extra });
  for (const [key, v] of Object.entries(entry.routes || {})) {
    const found = byFull.get(key) || (verbOf(key) ? [] : byPath.get(key)) || byPath.get(pathOf(key)) || [];
    const handlerDirs = sorted(new Set(found.map((r) => r.dir)));
    const handlers = sorted(new Set(found.flatMap((r) => r.refs.filter((n) => g.byDirName.has(`${r.dir}\0${n}`) || g.methodsByName.has(n)).map((n) => `${r.dir}:${n}`))));
    addFeature('route', key, v.ui, { dirs: handlerDirs, handlers, registered: found.length > 0 });
  }
  for (const [key, v] of Object.entries(entry.mcpTools || {})) addFeature('mcp', key, null, { cli: v.cli || null });
  for (const [key, v] of Object.entries(entry.cliCommands || {})) addFeature('cli', key, v.ui || null, { cli: v.cli || null });
  for (const [key, v] of Object.entries(entry.collectors || {})) addFeature('collector', key, v.ui || null);
  for (const f of features) if (f.kind === 'route') for (const d of f.dirs) pkgs.get(d)?.features.push(f.key);
  for (const p of pkgs.values()) p.features = sorted(new Set(p.features));

  // journeys: e2e specs (areas from impact-map, routes found in the spec source), uiaudit areas
  const routeFeatures = features.filter((f) => f.kind === 'route');
  const routeRes = routeFeatures.map((f) => ({ f, re: routeRegex(f.key), verb: verbOf(f.key) }));
  const journeys = [];
  for (const [name, text] of Object.entries(specs)) {
    const areas = map.e2e?.specs?.[name] || [];
    const lits = urlLiterals(text);
    const routes = new Set();
    for (const u of lits) for (const r of routeRes) if (r.re.test(u)) routes.add(r.f.key);
    const tests = (text.match(/^\s*test\(/gm) || []).length;
    journeys.push({ kind: 'e2e', id: name, areas: [...areas].sort(), routes: sorted(routes), tests, urlLiterals: lits.size });
  }
  for (const [area, screens] of Object.entries(map.uiaudit?.areas || {})) journeys.push({ kind: 'uiaudit', id: area, areas: [area], screens: screens.length });
  const routeJourneys = new Map();
  for (const j of journeys) for (const r of j.routes || []) (routeJourneys.get(r) || routeJourneys.set(r, []).get(r)).push(j.id);
  for (const f of routeFeatures) f.journeys = sorted(routeJourneys.get(f.key) || []);

  // Go tests that name a route (a test is a journey too: a request against the real handler)
  const goRouteTests = new Map();
  for (const f of index) {
    if (f.error || !f.path.endsWith('_test.go')) continue;
    for (const d of f.decls) {
      if (!d.test) continue;
      for (const u of d.str || []) {
        const url = u.replace(/^[A-Z]+\s+/, '').replace(/%[sdvq]/g, 'x').split('?')[0];
        for (const r of routeRes) if (r.re.test(url)) (goRouteTests.get(r.f.key) || goRouteTests.set(r.f.key, new Set()).get(r.f.key)).add(`${dirOf(f.path)}:${d.name}`);
      }
    }
  }
  for (const f of routeFeatures) f.goTests = sorted(goRouteTests.get(f.key) || []);

  // web modules -> routes they call
  const web = [];
  for (const [p, text] of Object.entries(webSources || {})) {
    const lits = urlLiterals(text);
    const routes = new Set();
    for (const u of lits) for (const r of routeRes) if (r.re.test(u)) routes.add(r.f.key);
    web.push({ path: p, routes: sorted(routes) });
  }

  return {
    schema: 1,
    counts: { packages: pkgs.size, goTests: [...pkgs.values()].reduce((a, p) => a + p.tests.length, 0), features: features.length, journeys: journeys.length, webModules: web.length, decls: g.decls.size },
    packages: [...pkgs.values()],
    features: features.sort((a, b) => (a.kind + a.key).localeCompare(b.kind + b.key)),
    journeys: journeys.sort((a, b) => (a.kind + a.id).localeCompare(b.kind + b.id)),
    web: web.sort((a, b) => a.path.localeCompare(b.path)),
    ruleHits: Object.fromEntries(matched),
    _graph: g,
  };
}

/** Problems in the matrix: hard failures (never baselined) and ratchet gaps (compared with baseline.json). */
export function checkMatrix(m, { map, risk, root }) {
  const hard = [], gaps = new Set();
  // wrong mappings: things the maps name that no longer exist
  for (const rule of risk.rules) if (!(m.ruleHits[rule.id] || []).length) hard.push(`risk rule ${rule.id}: none of its dirs is a package any more (${rule.dirs.join(', ')})`);
  for (const rule of risk.rules) for (const d of rule.dirs) if (!m.packages.some((p) => p.dir === d)) hard.push(`risk rule ${rule.id}: ${d} is not a package (renamed or removed?)`);
  const specNames = new Set(m.journeys.filter((j) => j.kind === 'e2e').map((j) => j.id));
  for (const s of Object.keys(map.e2e?.specs || {})) if (!specNames.has(s)) hard.push(`impact-map e2e.specs names ${s}, which does not exist`);
  for (const r of map.reads || []) for (const p of r.paths || []) if (!/[*?]/.test(p) && !exists(root, p)) hard.push(`impact-map reads names ${p}, which does not exist`);
  for (const d of Object.values(map.consumers?.sidecar?.packages || [])) if (!exists(root, d)) hard.push(`impact-map consumers.sidecar names ${d}, which does not exist`);
  // security-critical packages without tests
  for (const p of m.packages) if (p.risks.some((r) => r.policy === 'critical') && p.tests.length === 0) hard.push(`${p.dir} is security-critical and has no tests`);
  // ratchet gaps
  for (const p of m.packages) {
    if (p.files > 0 && p.tests.length === 0 && !/(^|\/)(testdata|.*test.*)$/.test(p.dir) && !p.dir.startsWith('tools/')) gaps.add(`pkg-no-tests:${p.dir}`);
  }
  for (const f of m.features) {
    if (f.kind !== 'route') continue;
    if (!f.registered) gaps.add(`route-unregistered:${f.key}`);
    else if (!f.journeys.length && !f.goTests.length) gaps.add(`route-untested:${f.key}`);
  }
  for (const j of m.journeys) if (j.kind === 'e2e' && j.tests > 0 && j.routes.length === 0 && j.areas.length === 0) gaps.add(`spec-unmapped:${j.id}`);
  return { hard, gaps: sorted(gaps) };
}

/** Everything the matrix knows about changed files: the chain Code -> ... -> Test cases. */
export function explain(m, files, index = []) {
  const out = [];
  for (const f of files) {
    const dir = f.endsWith('.go') ? dirOf(f) : null;
    const p = dir ? m.packages.find((x) => x.dir === dir) : null;
    const web = m.web.find((w) => w.path === f);
    const chain = { file: f };
    if (p) {
      chain.package = p.dir;
      chain.dependents = p.rdeps;
      const rec = index.find((r) => r.path === f);
      const names = new Set((rec?.decls || []).map((d) => d.name));
      const direct = m.features.filter((x) => x.kind === 'route' && x.handlers.some((h) => h.startsWith(`${dir}:`) && names.has(h.slice(dir.length + 1)))).map((x) => x.key);
      // a file whose declarations are handlers names its routes; any other file in a handler package falls back to the package's routes
      chain.features = direct.length ? sorted(direct) : p.features;
      chain.featuresAre = direct.length ? 'routes this file\'s handlers serve' : 'every route served from this package (file has no handler of its own)';
      chain.risks = p.risks;
      chain.journeys = sorted(new Set(m.features.filter((x) => x.kind === 'route' && chain.features.includes(x.key)).flatMap((x) => x.journeys)));
      chain.tests = { inPackage: p.tests.length };
    } else if (web) {
      chain.webRoutes = web.routes;
      chain.journeys = sorted(new Set(m.features.filter((x) => web.routes.includes(x.key)).flatMap((x) => x.journeys || [])));
    } else chain.note = 'not code the matrix tracks (tests of the CI tools and docs have their own selection)';
    out.push(chain);
  }
  return out;
}

/** The inputs read from disk, so tests can feed fixtures instead. */
export function loadInputs(root, index, modulePath) {
  const specs = {};
  for (const n of listDir(root, 'tools/e2e/specs')) if (n.endsWith('.spec.ts')) specs[n] = read(root, `tools/e2e/specs/${n}`);
  const webSources = {};
  const walk = (d) => { for (const e of fs.readdirSync(path.join(root, d), { withFileTypes: true })) { const p = `${d}/${e.name}`; if (e.isDirectory()) walk(p); else if (/\.(svelte|ts|js)$/.test(e.name) && !/\.(test|spec)\./.test(e.name)) webSources[p] = read(root, p); } };
  if (exists(root, 'web/src')) walk('web/src');
  return {
    root, index, modulePath,
    risk: readJson(root, 'tools/instant/risk-map.json'),
    entry: readJson(root, 'docs/ui/entrypoints.json'),
    map: readJson(root, 'tools/ci/impact-map.json'),
    specs, webSources,
  };
}
