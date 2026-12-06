// Derived test impact matrix: backlog id -> spec -> area (journey) -> modules (web paths) -> screens (UI states).
// Pure over file contents: everything is read through `io` ({ readFile(path) -> string, listDir(path) -> names }), paths relative to the root.
import fs from 'node:fs';
import path from 'node:path';
import { globMatch } from '../../../ci/fast-scope.mjs';
import { parseBacklog } from '../../../completeness/lib/backlog.mjs';

export const MAP = 'tools/ci/impact-map.json';
export const SCREENS = 'tools/screens/screens.json';
export const EXTRA_SCREENS = 'tools/uiaudit/extra-screens.json';
export const SPEC_DIR = 'tools/e2e/specs';
export const BACKLOG_FILE = 'docs/BACKLOG.md';
export const NO_E2E = 'no-e2e';

export function fsIo(root) {
  return {
    readFile: (p) => fs.readFileSync(path.join(root, p), 'utf8'),
    listDir: (p) => fs.readdirSync(path.join(root, p)),
  };
}

const uniqSorted = (xs) => [...new Set(xs)].sort();
const SPEC_PATH = new RegExp(`^${SPEC_DIR.replace(/\//g, '\\/')}\\/([^/]+\\.spec\\.ts)$`);

/** The repo paths in a `Test:` field (comma separated; backticks, trailing dots and prose such as test names are dropped). */
export function testPaths(field) {
  const tokens = field.split(/[,\s]+/).map((t) => t.replace(/[`*()]/g, '').replace(/[.;:]+$/, ''));
  return uniqSorted(tokens.filter((t) => /^[\w.-]+(\/[\w.-]+)*\.(ts|go|mjs|js|svelte)$/.test(t) && t.includes('/')));
}

export function buildMatrix(root, io = fsIo(root)) {
  const map = JSON.parse(io.readFile(MAP));
  const e2e = map.e2e || {};
  const areaGlobs = e2e.areas || {};
  const specMap = e2e.specs || {};
  const uiAreas = (map.uiaudit || {}).areas || {};

  const listing = new Map();
  const exists = (p) => {
    const dir = path.posix.dirname(p);
    if (!listing.has(dir)) { let names = []; try { names = io.listDir(dir); } catch { /* missing folder: nothing exists */ } listing.set(dir, new Set(names)); }
    return listing.get(dir).has(path.posix.basename(p));
  };

  let files = [];
  try { files = io.listDir(SPEC_DIR); } catch { /* no spec folder */ }
  const specFiles = uniqSorted(files.filter((f) => f.endsWith('.spec.ts')));

  // Screens: screens.json plus extra-screens.json, one entry per id.
  const screenIds = new Set();
  for (const file of [SCREENS, EXTRA_SCREENS]) for (const s of JSON.parse(io.readFile(file)).screens || []) screenIds.add(s.id);

  // The uiaudit globs of an area are screen id globs.
  const screenAreas = (id) => Object.keys(uiAreas).filter((a) => uiAreas[a].some((g) => globMatch(g, id))).sort();
  const specsOfArea = (a) => Object.keys(specMap).filter((s) => specMap[s].includes(a) && specFiles.includes(s)).sort();

  // Backlog items that cite a Test:.
  const backlog = parseBacklog(io.readFile(BACKLOG_FILE)).filter((it) => it.fields.Test !== undefined).map((it) => {
    const tests = testPaths(it.fields.Test);
    const specs = uniqSorted(tests.map((t) => SPEC_PATH.exec(t)?.[1]).filter(Boolean));
    return {
      id: it.id, ticked: it.ticked, backend: it.backend, tests,
      testsMissing: tests.filter((t) => !exists(t)),
      specs, areas: uniqSorted(specs.flatMap((s) => specMap[s] || [])),
    };
  }).sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : a.ticked - b.ticked));

  const backlogOfSpec = (s) => uniqSorted(backlog.filter((b) => b.specs.includes(s)).map((b) => b.id));
  const allSpecs = uniqSorted([...specFiles, ...Object.keys(specMap)]);
  const specs = allSpecs.map((spec) => ({ spec, areas: uniqSorted(specMap[spec] || []), backlog: backlogOfSpec(spec) }));

  const screens = [...screenIds].sort().map((id) => {
    const areas = screenAreas(id);
    return { id, areas, specs: uniqSorted(areas.flatMap(specsOfArea)) };
  });

  const areaNames = uniqSorted([...Object.keys(areaGlobs), ...Object.keys(uiAreas)]);
  const areas = areaNames.map((area) => ({
    area,
    modules: [...(areaGlobs[area]?.paths || [])].sort(),
    specs: specsOfArea(area),
    screens: screens.filter((s) => s.areas.includes(area)).map((s) => s.id),
    backlog: uniqSorted(backlog.filter((b) => b.areas.includes(area)).map((b) => b.id)),
  }));

  const gaps = {
    specUnmapped: specFiles.filter((s) => !(s in specMap)),
    specUnknownArea: uniqSorted(Object.keys(specMap).flatMap((s) => specMap[s].filter((a) => !(a in areaGlobs)).map((a) => `${s}:${a}`))),
    screenUnmapped: screens.filter((s) => s.areas.length === 0).map((s) => s.id),
    areaScreensNoSpec: areas.filter((a) => a.area !== NO_E2E && a.screens.length > 0 && a.specs.length === 0).map((a) => a.area),
    specNoBacklog: specFiles.filter((s) => backlogOfSpec(s).length === 0),
    backlogTestMissing: backlog.flatMap((b) => b.testsMissing.map((t) => `${b.id}:${t}`)),
    mapStaleSpec: Object.keys(specMap).filter((s) => !specFiles.includes(s)).sort(),
  };
  for (const k of Object.keys(gaps)) gaps[k] = uniqSorted(gaps[k]);
  return { schema: 1, areas, specs, screens, backlog, gaps };
}

/** Stable JSON text of a matrix (keys sorted at every level; arrays are already sorted by buildMatrix). */
export function stringify(matrix) {
  const sort = (v) => Array.isArray(v) ? v.map(sort)
    : v && typeof v === 'object' ? Object.fromEntries(Object.keys(v).sort().map((k) => [k, sort(v[k])])) : v;
  return JSON.stringify(sort(matrix), null, 2) + '\n';
}
