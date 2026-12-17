// A registered screen's data must sit inside its builtGlobs (drift strike D-2026-12-17-1).
// The Blackbox status screen built its "What to record" list from internal/blackbox/items/catalog.json, a file embedded by a Go package
// that the screen's server code imports. That file was not in the screen's builtGlobs, so a new row reached the owner while the attestation
// still matched. This check reads, for every screen in docs/prototypes/registry.json that names `serverGlobs`:
//   - the Go files of its server code (non-test files matching serverGlobs), their imports of this module's packages, and in each imported
//     package every //go:embed file of its non-test files;
//   - the web files of its builtGlobs and every .json, .txt, .csv or .yaml file they import.
// Every data file found must match one of the screen's builtGlobs, or be named in its `dataExempt` ({ path, reason }) with a reason.
// A screen with built web files and no serverGlobs fails: nobody has said where its data comes from.
//   node tools/prototypes/check-screen-data.mjs [--root .]      exit 0 ok, 1 problems, 2 could not run
import fs from 'node:fs';
import path from 'node:path';
import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { matches } from './treehash.mjs';

const DATA = /\.(json|txt|csv|ya?ml)$/i;

/** The repository packages a Go file imports (module-relative directories), from its import lines. */
export function goImports(text, module) {
  const out = new Set();
  const src = String(text).replace(/\/\*[\s\S]*?\*\//g, '');
  const blocks = [...src.matchAll(/^import\s*\(([\s\S]*?)^\)/gm)].map((m) => m[1]).concat([...src.matchAll(/^import\s+(?:[\w.]+\s+)?("[^"]+")/gm)].map((m) => m[1]));
  for (const b of blocks) for (const m of b.matchAll(/"([^"]+)"/g)) if (m[1] === module || m[1].startsWith(module + '/')) out.add(m[1].slice(module.length + 1));
  return [...out].filter(Boolean);
}

/** The patterns of the //go:embed lines of a Go file. */
export function goEmbeds(text) {
  const out = [];
  for (const m of String(text).matchAll(/^\/\/go:embed\s+(.+)$/gm)) for (const p of m[1].trim().split(/\s+/)) out.push(p.replace(/^all:/, '').replace(/^"|"$/g, ''));
  return out;
}

/** The data files a web source imports (relative specifiers only), as repository paths. */
export function webDataImports(rel, text) {
  const out = [];
  for (const m of String(text).matchAll(/(?:import\s[^'"]*?from\s*|import\s*\(\s*|import\s+|require\s*\(\s*)['"](\.{1,2}\/[^'"]+)['"]/g)) {
    const spec = m[1].replace(/\?.*$/, '');
    if (DATA.test(spec)) out.push(path.posix.normalize(path.posix.join(path.posix.dirname(rel), spec)));
  }
  return out;
}

/**
 * Problems for one screen: string[]. `files` lists every tracked repository path (posix); `read(rel)` returns its text; `module` is the Go
 * module path from go.mod.
 */
export function checkScreen(screen, { files, read, module }) {
  const slug = screen.slug, built = screen.builtGlobs || [], problems = [];
  const inBuilt = (p) => built.some((g) => matches(p, g));
  const exempt = new Map();
  for (const e of screen.dataExempt || []) {
    if (!e || typeof e.path !== 'string' || !e.path.trim() || typeof e.reason !== 'string' || !e.reason.trim()) { problems.push(`${slug}: every dataExempt entry needs a path and a reason`); continue; }
    exempt.set(e.path, e.reason);
  }
  const webBuilt = files.filter((f) => inBuilt(f) && /\.(svelte|ts|js|mjs)$/.test(f));
  const serverGlobs = screen.serverGlobs;
  if (!Array.isArray(serverGlobs) || serverGlobs.length === 0) {
    if (webBuilt.length) problems.push(`${slug}: registry entry has no serverGlobs, so nothing says where the screen's data comes from; name the server files of its API (for example internal/server/blackbox*.go)`);
    return problems;
  }
  const found = new Map(); // data file -> where it was found
  const serverFiles = files.filter((f) => f.endsWith('.go') && !f.endsWith('_test.go') && serverGlobs.some((g) => matches(f, g)));
  if (!serverFiles.length) problems.push(`${slug}: serverGlobs match no Go file`);
  const pkgs = new Set();
  for (const f of serverFiles) {
    for (const p of goImports(read(f), module)) pkgs.add(p);
    pkgs.add(path.posix.dirname(f));
  }
  for (const dir of pkgs) {
    for (const f of files.filter((x) => path.posix.dirname(x) === dir && x.endsWith('.go') && !x.endsWith('_test.go'))) {
      for (const pat of goEmbeds(read(f))) {
        const g = path.posix.join(dir, pat);
        const hits = files.filter((x) => x === g || matches(x, g) || x.startsWith(g + '/'));
        for (const h of hits) if (!found.has(h)) found.set(h, `embedded by ${f}`);
      }
    }
  }
  for (const f of webBuilt) for (const d of webDataImports(f, read(f))) if (!found.has(d)) found.set(d, `imported by ${f}`);
  for (const [d, where] of [...found].sort()) {
    if (inBuilt(d) || exempt.has(d)) continue;
    problems.push(`${slug}: ${d} (${where}) feeds the screen but is not in its builtGlobs; add it to builtGlobs (and re-attest), or to dataExempt with the reason it never shows on the screen`);
  }
  for (const p of exempt.keys()) if (!found.has(p)) problems.push(`${slug}: dataExempt names ${p}, which the screen no longer reads; remove it`);
  return problems;
}

export function checkAll(root) {
  const run = (...a) => execFileSync('git', a, { cwd: root, windowsHide: true, maxBuffer: 64 * 1024 * 1024, stdio: ['ignore', 'pipe', 'pipe'] }).toString();
  const files = run('ls-files', '-z').split('\0').filter(Boolean);
  const module = /^module\s+(\S+)/m.exec(fs.readFileSync(path.join(root, 'go.mod'), 'utf8'))?.[1];
  if (!module) throw new Error('go.mod has no module line');
  const read = (rel) => { try { return fs.readFileSync(path.join(root, rel), 'utf8'); } catch { return ''; } };
  const registry = JSON.parse(fs.readFileSync(path.join(root, 'docs/prototypes/registry.json'), 'utf8'));
  return registry.screens.flatMap((s) => checkScreen(s, { files, read, module }));
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const a = process.argv.slice(2), root = a.includes('--root') ? a[a.indexOf('--root') + 1] : '.';
    const p = checkAll(root);
    for (const x of p) console.error(x);
    if (!p.length) console.log('ok: every registered screen reads its data from files inside its builtGlobs');
    process.exitCode = p.length ? 1 : 0;
  } catch (e) { console.error(`screen data check could not run: ${e.message}`); process.exitCode = 2; }
}
