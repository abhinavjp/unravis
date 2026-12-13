// Content-addressed memo for Node tool tests. A command that PASSED is skipped when every input it was seen to use is byte-identical:
// the repository files it read, the listings of the directories it listed, the environment variables it looked at, its own command line.
// The inputs are learned by tracing the run (trace.mjs), so the record rewrites itself whenever the command runs again; nothing is
// hand-maintained and nothing can be stale in the dangerous direction: a changed input changes the key, and a command with an input we
// cannot see (a non-Node child working in the repository, state outside it) is never skipped.
//
// Local only. A result recorded here is evidence for this machine's next run, never for CI, and only a pass is recorded.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import crypto from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
export const traceFile = path.join(here, 'trace.mjs');
const sha = (b) => crypto.createHash('sha256').update(b).digest('hex');

/** Hash of one input as it is on disk right now: file bytes, a directory listing, or 'absent'. */
export function inputHash(root, rel, kind = 'file') {
  const abs = path.join(root, rel);
  try {
    const st = fs.statSync(abs);
    // a directory that was only stat-ed (an existence check, a path walk) depends on nothing inside it; only a listing does
    if (st.isDirectory()) return kind === 'dir' ? 'd:' + sha(fs.readdirSync(abs).sort().join('\n')) : 'D';
    if (kind === 'dir') return 'absent';
    return 'f:' + sha(fs.readFileSync(abs));
  } catch { return 'absent'; }
}

const live = new Set();
process.on('exit', () => { for (const m of live) m.close(); });
const TREE_LIMIT = 3000;
/** Hash of a whole subtree (names and bytes), or null when it is too big to be worth checking: such a record is not kept. */
export function treeHash(root, rel) {
  const h = crypto.createHash('sha256');
  let n = 0;
  const walk = (dir) => {
    let ents;
    try { ents = fs.readdirSync(path.join(root, dir), { withFileTypes: true }).sort((a, b) => (a.name < b.name ? -1 : 1)); } catch { h.update(`x\0${dir}\0`); return true; }
    for (const e of ents) {
      if (e.name === '.git' || e.name === 'node_modules') continue;
      const r = dir === '.' ? e.name : `${dir}/${e.name}`;
      if (++n > TREE_LIMIT) return false;
      if (e.isDirectory()) { h.update(`d\0${r}\0`); if (!walk(r)) return false; } else { h.update(`f\0${r}\0${inputHash(root, r)}\0`); }
    }
    return true;
  };
  return walk(rel) ? h.digest('hex') : null;
}

// Reads of git state we can model. `git ls-files` depends on the list of files; the commands below read commits through HEAD (or by hash).
// The tracer labels only exact argument shapes: `ls-files [-z -c -o --exclude-standard ...] [paths]` and `rev-parse HEAD`-like questions. Every other
// git use (show, log, diff, cat-file, status ... or flags that read the content or the index) carries a label ending in `!` and is never skipped.
const GIT_NAMES = new Set(['git:ls-files']);
const GIT_HEAD = new Set(['git:rev-parse-head']);
export const modelled = (o) => GIT_NAMES.has(o) || GIT_HEAD.has(o);

/** The state of git a command may have read: the file list, and where HEAD is. Computed once per Memo. */
export function gitState(root) {
  const run = (args) => { try { return execFileSync('git', args, { cwd: root, encoding: 'utf8', windowsHide: true, maxBuffer: 1 << 27, stdio: ['ignore', 'pipe', 'ignore'] }); } catch { return '~'; } };
  return {
    names: sha(run(['ls-files', '-co', '--exclude-standard', '-z'])),
    head: sha(run(['rev-parse', 'HEAD']) + run(['symbolic-ref', '-q', 'HEAD'])),
  };
}

/**
 * What about the folder the repository sits in could change a test's result: not its name (the same tests pass in every worktree and on every CI
 * runner), but a very long path (Windows path limits) and spaces or non-ASCII characters in it. A pass recorded in one worktree is evidence for
 * another worktree of the same class holding identical inputs; a deeper or oddly named folder is a different class and runs the test again.
 */
export function rootClass(root) {
  const r = path.resolve(root);
  return `${r.length >= 70 ? 'long' : 'short'}-${/[^\x21-\x7e/\\:]/.test(r) ? 'odd' : 'plain'}`;
}

/** The key of a record against the tree at `root` and the current environment. */
export function keyOf(root, command, rec, env = process.env, git = null) {
  const h = crypto.createHash('sha256');
  // the day is part of the key: a test with an expiry or staleness rule must be looked at again tomorrow
  h.update(`${command}\0node=${process.version}\0platform=${process.platform}\0root=${rootClass(root)}\0tz=${env.TZ || ''}\0day=${new Date().toDateString()}\0trace=${inputHash(path.dirname(traceFile), 'trace.mjs')}\0`);
  for (const p of rec.reads) h.update(`r\0${p}\0${inputHash(root, p)}\0`);
  for (const p of rec.dirs) h.update(`d\0${p}\0${inputHash(root, p, 'dir')}\0`);
  for (const p of rec.trees || []) h.update(`t\0${p}\0${treeHash(root, p)}\0`);
  for (const n of rec.env) h.update(`e\0${n}\0${env[n] === undefined ? '' : sha(String(env[n]))}\0`);
  if (rec.opaque.some((o) => GIT_NAMES.has(o))) h.update(`gitnames\0${(git || gitState(root)).names}\0`);
  if (rec.opaque.some((o) => GIT_HEAD.has(o))) h.update(`githead\0${(git || gitState(root)).head}\0`);
  return h.digest('hex');
}

/** Merge the JSON lines every traced process of one command appended. Null when the trace cannot be trusted: no lines, a torn line,
 *  or a process that started and never wrote its end line (killed: what it read after the last write is unknown). */
export function readTrace(file) {
  const out = { reads: new Set(), dirs: new Set(), trees: new Set(), opaque: new Set(), env: new Set(), ext: new Set() };
  let text = '';
  try { text = fs.readFileSync(file, 'utf8'); } catch { return null; }
  const open = new Set();
  let lines = 0;
  for (const line of text.split('\n')) {
    if (!line.trim()) continue;
    let r;
    try { r = JSON.parse(line); } catch { return null; }
    lines++;
    if (r.start) { open.add(r.pid); continue; }
    if (r.end) { open.delete(r.pid); for (const k of Object.keys(out)) for (const v of r[k] || []) out[k].add(v); }
  }
  if (!lines || open.size) return null;
  const arr = (k) => [...out[k]].sort();
  return { reads: arr('reads'), dirs: arr('dirs'), trees: arr('trees'), opaque: arr('opaque'), env: arr('env'), ext: arr('ext') };
}

/** Where the memo lives: Instant's state folder, never the repository (INSTANT_HOME overrides, like the rest of Instant). */
export function defaultMemoFile() {
  const d = process.env.INSTANT_HOME
    || (process.platform === 'win32' ? path.join(process.env.LOCALAPPDATA || os.homedir(), 'Unravis', 'instant') : path.join(process.env.XDG_CACHE_HOME || path.join(os.homedir(), '.cache'), 'unravis-instant'));
  return path.join(d, 'nodetests.json');
}

export class Memo {
  constructor({ root, file, env = process.env }) {
    this.root = root; this.file = file; this.env = env;
    try { this.data = JSON.parse(fs.readFileSync(file, 'utf8')); } catch { this.data = {}; }
    if (this.data.schema !== 1) this.data = { schema: 1, commands: {} };
    this.tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'instant-trace-'));
    this.touched = new Set();
    live.add(this); // an interrupted run leaves no trace folders behind
  }
  git() { return (this._git ||= gitState(this.root)); }
  /** Why this command must run, or null when a recorded pass proves it would pass again. */
  decide(command) {
    const r = this.data.commands[command];
    if (!r) return 'no record';
    const unseen = [...r.opaque.filter((o) => !modelled(o)), ...r.ext];
    if (unseen.length) return `unseen input (${unseen.join(', ')})`;
    if (keyOf(this.root, command, r, this.env, this.git()) !== r.key) return 'an input changed';
    return null;
  }
  /** Environment for one traced command: Node preloads the tracer, which appends to a private file. */
  traceEnv(command, id) {
    const out = path.join(this.tmp, `${id}.jsonl`);
    const opt = `${this.env.NODE_OPTIONS ? this.env.NODE_OPTIONS + ' ' : ''}--import ${pathToFileUrl(traceFile)}`;
    return { out, env: { NODE_OPTIONS: opt, INSTANT_TRACE_OUT: out, INSTANT_TRACE_ROOT: this.root } };
  }
  /** Record a pass. A command whose trace is missing, torn or incomplete gets no record (it will run next time). */
  recordPass(command, out, startedMs = Date.now()) {
    this.touched.add(command);
    const none = () => { delete this.data.commands[command]; };
    const t = readTrace(out);
    if (!t || (!t.reads.length && !t.dirs.length && !t.trees.length)) return none();
    // an input written while the command ran may not be what it read: no record, so the next run is a real one
    for (const p of [...t.reads, ...t.dirs, ...t.trees]) { try { if (fs.statSync(path.join(this.root, p)).mtimeMs > startedMs) return none(); } catch { /* absent: part of the key */ } }
    if (t.trees.some((p) => treeHash(this.root, p) === null)) return none();
    // git state is read once per run for the check; a command that changed it (or ran while it changed) is not recorded
    if (t.opaque.some(modelled)) { const g = gitState(this.root); const s0 = this.git(); if (g.names !== s0.names || g.head !== s0.head) return none(); }
    const rec = { reads: t.reads, dirs: t.dirs, trees: t.trees, opaque: t.opaque, env: t.env, ext: t.ext };
    rec.key = keyOf(this.root, command, rec, this.env, this.git());
    this.data.commands[command] = rec;
    this.save();
  }
  forget(command) { this.touched.add(command); delete this.data.commands[command]; this.save(); }
  /** Write this run's changes into whatever is on disk now (another runner may have added records). Never throws: a memo that cannot be saved is a memo that is empty next time. */
  save() {
    try {
      let disk = {};
      try { disk = JSON.parse(fs.readFileSync(this.file, 'utf8')); } catch { /* none yet */ }
      const commands = disk.schema === 1 && disk.commands ? disk.commands : {};
      for (const c of this.touched) { if (this.data.commands[c]) commands[c] = this.data.commands[c]; else delete commands[c]; }
      fs.mkdirSync(path.dirname(this.file), { recursive: true });
      const tmp = `${this.file}.${process.pid}.tmp`;
      fs.writeFileSync(tmp, JSON.stringify({ schema: 1, commands }));
      try { fs.renameSync(tmp, this.file); } catch { try { fs.rmSync(this.file, { force: true }); fs.renameSync(tmp, this.file); } catch { fs.rmSync(tmp, { force: true }); } }
    } catch { /* ignore */ }
  }
  close() { live.delete(this); try { fs.rmSync(this.tmp, { recursive: true, force: true }); } catch { /* ignore */ } }
}

function pathToFileUrl(p) { return 'file:///' + p.replace(/\\/g, '/').replace(/^\//, ''); }
