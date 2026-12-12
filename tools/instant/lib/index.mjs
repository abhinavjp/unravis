// Go source index with a per-file cache: only files whose bytes changed are parsed again (by tools/instant/goidx).
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import { execFileSync, spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
export const root = path.resolve(here, '../../..');
export const sha1 = (b) => crypto.createHash('sha1').update(b).digest('hex');

/** Where Instant keeps its state (never inside the repository). INSTANT_HOME overrides. */
export function stateDir() {
  const d = process.env.INSTANT_HOME
    || (process.platform === 'win32' ? path.join(process.env.LOCALAPPDATA || os.homedir(), 'Unravis', 'instant') : path.join(process.env.XDG_CACHE_HOME || path.join(os.homedir(), '.cache'), 'unravis-instant'));
  fs.mkdirSync(d, { recursive: true });
  return d;
}

export function git(args, cwd = root) { return execFileSync('git', args, { cwd, encoding: 'utf8', windowsHide: true, maxBuffer: 1 << 28 }); }

/** Build the indexer once per version of its source; returns the executable path. */
export function ensureGoidx(dir = stateDir()) {
  const srcFile = path.join(here, '../goidx/main.go');
  const tag = sha1(fs.readFileSync(srcFile)).slice(0, 12);
  const exe = path.join(dir, `goidx-${tag}${process.platform === 'win32' ? '.exe' : ''}`);
  if (fs.existsSync(exe)) return exe;
  // Build under a private name and rename: two runs at once never execute a half-written file, and the loser of the rename race just uses the winner's.
  const tmp = `${exe}.tmp-${process.pid}${process.platform === 'win32' ? '.exe' : ''}`;
  const r = spawnSync('go', ['build', '-o', tmp, './tools/instant/goidx'], { cwd: root, encoding: 'utf8', windowsHide: true });
  if (r.status !== 0) { fs.rmSync(tmp, { force: true }); throw new Error(`building goidx failed: ${r.stderr || r.stdout}`); }
  try { fs.renameSync(tmp, exe); } catch { fs.rmSync(tmp, { force: true }); if (!fs.existsSync(exe)) throw new Error('could not install the goidx build'); }
  // old builds are removed when nothing runs them (a running exe cannot be deleted on Windows: that is fine, the next run retries)
  for (const f of fs.readdirSync(dir)) if (/^goidx-[0-9a-f]{12}(\.exe)?$/.test(f) && path.join(dir, f) !== exe) { try { fs.rmSync(path.join(dir, f), { force: true }); } catch { /* in use */ } }
  return exe;
}

export function moduleOf(cwd = root) { return (fs.readFileSync(path.join(cwd, 'go.mod'), 'utf8').match(/^module\s+(\S+)/m) || [])[1]; }

/** import path -> package name, read from the index records (non-test files only). Pure. */
export function namesFromRecords(recs, mod) {
  const out = {};
  for (const r of recs) {
    if (!r || r.error || !r.pkg || r.path.endsWith('_test.go')) continue;
    const i = r.path.lastIndexOf('/');
    const dir = i < 0 ? '' : r.path.slice(0, i);
    out[dir ? `${mod}/${dir}` : mod] = r.pkg;
  }
  return out;
}

/** import path -> package name for the module's own packages (go list). */
export function packageNames() {
  const out = execFileSync('go', ['list', '-json=ImportPath,Name', './...'], { cwd: root, encoding: 'utf8', windowsHide: true, maxBuffer: 1 << 26 });
  const names = {};
  for (const m of out.matchAll(/\{[^}]*\}/g)) { const j = JSON.parse(m[0]); names[j.ImportPath] = j.Name; }
  return names;
}

/** Tracked and untracked (not ignored) Go files, as slash paths, in the working tree. */
export function goFiles(cwd = root) {
  const out = git(['ls-files', '-co', '--exclude-standard', '-z', '--', '*.go'], cwd);
  return [...new Set(out.split('\0'))].filter((f) => f && !/(^|\/)(vendor|node_modules|testdata|dist)\//.test(f) && fs.existsSync(path.join(cwd, f))).sort();
}

function runGoidx(exe, namesFile, specs, cwd) {
  const listFile = path.join(path.dirname(namesFile), `list-${process.pid}.txt`);
  fs.writeFileSync(listFile, specs.map(([label, p]) => `${label}=${p}`).join('\n'));
  try {
    const r = spawnSync(exe, ['-names', namesFile, '-list', listFile], { cwd, encoding: 'utf8', maxBuffer: 1 << 29, windowsHide: true });
    if (r.status !== 0) throw new Error(`goidx failed: ${r.stderr || r.error}`);
    return JSON.parse(r.stdout);
  } finally { fs.rmSync(listFile, { force: true }); }
}

/**
 * Index the working tree. Cache: { path: { size, mtimeMs, sha, rec } } in the state dir; a file is parsed again only when its
 * size or mtime changed AND its content hash changed. Returns { files, parsed, total, seconds }.
 */
export function indexTree({ cwd = root, dir = stateDir(), names } = {}) {
  const t0 = process.hrtime.bigint();
  const exe = ensureGoidx(dir);
  const cacheFile = path.join(dir, `index-${sha1(Buffer.from(cwd.toLowerCase())).slice(0, 8)}.json`);
  let cache = {};
  try { cache = JSON.parse(fs.readFileSync(cacheFile, 'utf8')); } catch { cache = {}; }
  if (cache.exe !== path.basename(exe)) cache = { exe: path.basename(exe), files: {} };
  const known = cache.files;
  const files = goFiles(cwd);
  const todo = [];
  const next = {};
  for (const f of files) {
    const abs = path.join(cwd, f);
    const st = fs.statSync(abs);
    const k = known[f];
    if (k && k.size === st.size && k.mtimeMs === st.mtimeMs) { next[f] = k; continue; }
    const sha = sha1(fs.readFileSync(abs));
    if (k && k.sha === sha) { next[f] = { ...k, size: st.size, mtimeMs: st.mtimeMs }; continue; }
    todo.push([f, abs, st, sha]);
  }
  const namesFile = path.join(dir, 'names.json');
  const parse = (list, nm) => {
    fs.writeFileSync(namesFile, JSON.stringify(nm));
    const recs = runGoidx(exe, namesFile, list.map(([f, abs]) => [f, abs]), cwd);
    const byPath = new Map(recs.map((r) => [r.path, r]));
    for (const [f, , st, sha] of list) next[f] = { size: st.size, mtimeMs: st.mtimeMs, sha, rec: byPath.get(f) };
  };
  if (todo.length) {
    cache.names = names || cache.names || packageNames();
    parse(todo, cache.names);
  }
  // Import aliases were resolved with package names that came from `go list`. A package added or renamed since then would leave every
  // importer's records resolved with a stale name, so compare with the names the records themselves now carry (their package clauses);
  // on a difference parse everything again with the fresh names. Cheap in the common case: no go list, one pass over the records.
  const fresh = namesFromRecords(files.map((f) => next[f].rec), moduleOf(cwd));
  if (!names && Object.entries(fresh).some(([ip, n]) => cache.names[ip] !== n)) {
    cache.names = { ...cache.names, ...fresh };
    const all = files.map((f) => { const abs = path.join(cwd, f); const st = fs.statSync(abs); return [f, abs, st, sha1(fs.readFileSync(abs))]; });
    parse(all, cache.names);
  }
  cache.files = next;
  fs.writeFileSync(cacheFile, JSON.stringify(cache));
  return { files: files.map((f) => next[f].rec), parsed: todo.length, total: files.length, seconds: Number(process.hrtime.bigint() - t0) / 1e9 };
}

/** Index files as they were at a git revision (for the base side of a diff). Only the listed paths are read. */
export function indexAt(rev, paths, { cwd = root, dir = stateDir(), names } = {}) {
  const exe = ensureGoidx(dir);
  const namesFile = path.join(dir, 'names.json');
  if (names) fs.writeFileSync(namesFile, JSON.stringify(names)); else if (!fs.existsSync(namesFile)) fs.writeFileSync(namesFile, JSON.stringify(packageNames()));
  const tmp = fs.mkdtempSync(path.join(dir, 'base-'));
  try {
    const specs = [];
    for (const p of paths) {
      const r = spawnSync('git', ['show', `${rev}:${p}`], { cwd, maxBuffer: 1 << 26, windowsHide: true });
      if (r.status !== 0) continue; // the file did not exist at the base
      const tp = path.join(tmp, sha1(Buffer.from(p)) + '.go');
      fs.writeFileSync(tp, r.stdout);
      specs.push([p, tp]);
    }
    return specs.length ? runGoidx(exe, namesFile, specs, cwd) : [];
  } finally { fs.rmSync(tmp, { recursive: true, force: true }); }
}
