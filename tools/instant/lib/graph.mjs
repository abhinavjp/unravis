// Package structure and declaration-level change classification over goidx output. Pure functions, no I/O.
//
// What this module does NOT do: follow references from a changed declaration to the tests that reach it. That was built and measured
// first (docs/ci/INSTANT-DESIGN.md, "Why not a static call graph"): with name-based edges 89 percent of random function edits reach
// 5,000 or more of the 11,044 tests, so the walk is sound but useless. Which tests execute a declaration is learned from coverage
// (tools/instant/cover), and this module only says WHAT changed and whether it is a structural change that coverage cannot cover.
//
// A file is the goidx File record; `dirOf(path)` is its package directory ('.' for the module root).

const UNIVERSE = new Set(['append', 'cap', 'clear', 'close', 'complex', 'copy', 'delete', 'imag', 'len', 'make', 'max', 'min', 'new', 'panic', 'print', 'println', 'real', 'recover',
  'bool', 'byte', 'complex64', 'complex128', 'error', 'float32', 'float64', 'int', 'int8', 'int16', 'int32', 'int64', 'rune', 'string', 'uint', 'uint8', 'uint16', 'uint32', 'uint64', 'uintptr',
  'true', 'false', 'iota', 'nil', 'any', 'comparable']);

export const dirOf = (p) => { const i = p.lastIndexOf('/'); return i < 0 ? '.' : p.slice(0, i); };
const isTestFile = (p) => p.endsWith('_test.go');

/** Build the graph from indexed files. Returns lookups used by the walk. */
export function buildGraph(files, modulePath) {
  const decls = new Map(); // id -> { id, dir, file, d }
  const byDirName = new Map(); // `${dir}\0${name}` -> [id] (package-level, non-method)
  const methodsByName = new Map(); // name -> [id]  (methods, and types that have a field or interface method of that name)
  const tests = new Map(); // dir -> [{ id, name, file }]
  const pkgImports = new Map(); // dir -> Set(dir) (module-local imports, tests included)
  const dirs = new Map(); // dir -> { files: [], testMain: bool, special: Set }
  const dirByImport = (p) => (p === modulePath ? '.' : p.startsWith(modulePath + '/') ? p.slice(modulePath.length + 1) : null);
  const push = (m, k, v) => { const a = m.get(k); if (a) a.push(v); else m.set(k, [v]); };

  for (const f of files) {
    if (f.error) continue;
    const dir = dirOf(f.path);
    const di = dirs.get(dir) || dirs.set(dir, { files: [], testMain: false, special: new Set() }).get(dir);
    di.files.push(f.path);
    di.testMain ||= !!f.testMain;
    for (const s of f.special || []) di.special.add(s);
    const imp = pkgImports.get(dir) || pkgImports.set(dir, new Set()).get(dir);
    for (const p of [...Object.values(f.imports || {}), ...(f.blanks || [])]) { const d = dirByImport(p); if (d !== null) imp.add(d); }
    for (const d of f.decls || []) {
      const id = `${f.path}\0${d.key}`;
      decls.set(id, { id, dir, file: f.path, d, test: isTestFile(f.path) });
      if (d.kind === 'method') push(methodsByName, d.name, id);
      else {
        push(byDirName, `${dir}\0${d.name}`, id);
        for (const fl of d.fields || []) push(methodsByName, fl, id);
      }
      if (d.test === 'Test' || d.test === 'Example' || d.test === 'Fuzz') push(tests, dir, { id, name: d.name, file: f.path });
    }
  }

  // reverse import graph between package directories
  const importers = new Map();
  for (const [dir, set] of pkgImports) for (const d of set) { let s = importers.get(d); if (!s) importers.set(d, s = new Set()); s.add(dir); }

  return { decls, byDirName, methodsByName, tests, importers, dirs, dirByImport, modulePath, pkgImports };
}

/** Packages that import `dir`, directly or not (not including dir itself). */
export function importClosure(g, dirsIn) {
  const seen = new Set(dirsIn);
  const q = [...dirsIn];
  while (q.length) {
    const d = q.pop();
    for (const p of g.importers.get(d) || []) if (!seen.has(p)) { seen.add(p); q.push(p); }
  }
  return seen;
}

/**
 * Compare two indexes of the same files (base vs head). Returns what changed and what the walk must treat as structural.
 * `base` and `head` are arrays of goidx File records; a file missing on one side is added or deleted.
 */
export function diffIndex(base, head) {
  const bm = new Map(base.map((f) => [f.path, f]));
  const hm = new Map(head.map((f) => [f.path, f]));
  const seeds = []; // changed decls (ids in the HEAD graph, or BASE graph for removed ones): { file, key, why }
  const pkgLevel = new Map(); // dir -> reason (the walk widens to everything that imports it)
  const uncertain = [];
  const mark = (dir, why) => { if (!pkgLevel.has(dir)) pkgLevel.set(dir, why); };

  for (const path of new Set([...bm.keys(), ...hm.keys()])) {
    const b = bm.get(path), h = hm.get(path), dir = dirOf(path);
    const f = h || b;
    if (f.error || (b && b.error) || (h && h.error)) { uncertain.push(`${path}: not parseable`); mark(dir, `${path}: not parseable`); continue; }
    if (!b || !h) {
      // a whole file appeared or vanished: its decls are added/removed; build constraints, embeds and specials decide
      const only = h || b;
      if (only.build) mark(dir, `${path}: ${b ? 'removed' : 'added'} file with a build constraint`);
      if ((only.embeds || []).length) mark(dir, `${path}: ${b ? 'removed' : 'added'} file with go:embed`);
      if ((only.special || []).length) mark(dir, `${path}: ${b ? 'removed' : 'added'} file using ${only.special.join(',')}`);
      if (only.pragmas) mark(dir, `${path}: ${b ? 'removed' : 'added'} file with compiler directives`);
      if ((only.blanks || []).length) mark(dir, `${path}: ${b ? 'removed' : 'added'} file with a blank import (it changes what the package links)`);
      for (const d of only.decls) classifyAddRemove(dir, path, d, b ? 'removed' : 'added', seeds, mark, !!b);
      continue;
    }
    if (b.pkg !== h.pkg) mark(dir, `${path}: package clause changed`);
    if (b.impHash !== h.impHash) mark(dir, `${path}: imports changed`);
    if ((b.build || '') !== (h.build || '')) mark(dir, `${path}: build constraint changed`);
    if (JSON.stringify(b.embeds || []) !== JSON.stringify(h.embeds || [])) mark(dir, `${path}: go:embed changed`);
    if (JSON.stringify(b.special || []) !== JSON.stringify(h.special || [])) mark(dir, `${path}: special directives changed`);
    if ((b.pragmas || '') !== (h.pragmas || '')) mark(dir, `${path}: a compiler directive or the cgo preamble changed`);
    if ((b.effectOrder || '') !== (h.effectOrder || '')) mark(dir, `${path}: the order or content of load-time declarations changed (init order is behaviour)`);
    const bd = new Map(b.decls.map((d) => [d.key, d]));
    const hd = new Map(h.decls.map((d) => [d.key, d]));
    for (const [key, d] of hd) {
      const o = bd.get(key);
      if (!o) { classifyAddRemove(dir, path, d, 'added', seeds, mark, false); continue; }
      if (o.hash === d.hash) continue;
      if (d.effect || o.effect) mark(dir, `${path}: ${key} runs at load time (init or initialised var)`);
      // a changed signature breaks every caller at compile time, including callers in code the tests never run: coverage records execution, not references
      if ((d.kind === 'func' || d.kind === 'method') && o.sig && d.sig && o.sig !== d.sig) mark(dir, `${path}: ${key} changed its signature (callers must still compile)`);
      if (d.kind === 'method' && o.kind === 'method' && !!d.ptr !== !!o.ptr) mark(dir, `${path}: ${key} changed receiver kind (moves the method set of its type)`);
      // Coverage can only be recorded for code that executes. A type, const or var has no statements, so a change to one cannot be mapped to
      // tests by coverage (interface method lists, embedded fields, struct tags, constant values, tables): widen to the package.
      if (d.kind !== 'func' && d.kind !== 'method') mark(dir, `${path}: ${d.kind} ${key} changed (not a function: coverage cannot map it)`);
      seeds.push({ file: path, key, why: 'changed' });
    }
    for (const [key, d] of bd) if (!hd.has(key)) classifyAddRemove(dir, path, d, 'removed', seeds, mark, true);
  }
  return { seeds, pkgLevel, uncertain };
}

function classifyAddRemove(dir, path, d, what, seeds, mark, inBase) {
  if (d.kind === 'method') { mark(dir, `${path}: method ${d.key} ${what} (may change which interfaces a type satisfies)`); return; }
  if (d.effect) { mark(dir, `${path}: ${d.key} ${what} and runs at load time`); return; }
  if (d.kind !== 'func') { mark(dir, `${path}: ${d.kind} ${d.key} ${what} (not a function: coverage cannot map it)`); return; }
  if (what === 'removed' && /^[A-Z]/.test(d.name)) { mark(dir, `${path}: exported function ${d.key} removed (importers must still compile)`); return; }
  if (UNIVERSE.has(d.name)) { mark(dir, `${path}: ${d.key} ${what} and shadows a predeclared name`); return; }
  seeds.push({ file: path, key: d.key, why: what, inBase });
}

/** Total test entry points, to report precision. */
export function countTests(g) {
  let n = 0; for (const a of g.tests.values()) n += a.length; return n;
}
