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
  const r = spawnSync('go', ['build', '-o', exe, './tools/instant/goidx'], { cwd: root, encoding: 'utf8', windowsHide: true });
  if (r.status !== 0) throw new Error(`building goidx failed: ${r.stderr || r.stdout}`);
  for (const f of fs.readdirSync(dir)) if (f.startsWith('goidx-') && path.join(dir, f) !== exe) fs.rmSync(path.join(dir, f), { force: true });
  return exe;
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
  return out.split('\0').filter((f) => f && !/(^|\/)(vendor|node_modules|testdata|dist)\//.test(f) && fs.existsSync(path.join(cwd, f))).sort();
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
  if (todo.length) {
    const namesFile = path.join(dir, 'names.json');
    const nm = names || cache.names || packageNames();
    fs.writeFileSync(namesFile, JSON.stringify(nm));
    cache.names = nm;
    const recs = runGoidx(exe, namesFile, todo.map(([f, abs]) => [f, abs]), cwd);
    const byPath = new Map(recs.map((r) => [r.path, r]));
    for (const [f, , st, sha] of todo) next[f] = { size: st.size, mtimeMs: st.mtimeMs, sha, rec: byPath.get(f) };
  }
  cache.files = next;
  fs.writeFileSync(cacheFile, JSON.stringify(cache));
  return { files: files.map((f) => next[f].rec), parsed: todo.length, total: files.length, seconds: Number(process.hrtime.bigint() - t0) / 1e9 };
}

/** Index files as they were at a git revision (for the base side of a diff). Only the listed paths are read. */
export function indexAt(rev, paths, { cwd = root, dir = stateDir() } = {}) {
  const exe = ensureGoidx(dir);
  const namesFile = path.join(dir, 'names.json');
  if (!fs.existsSync(namesFile)) fs.writeFileSync(namesFile, JSON.stringify(packageNames()));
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
