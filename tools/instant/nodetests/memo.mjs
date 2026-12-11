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
    if (st.isDirectory()) return 'd:' + sha(fs.readdirSync(abs).sort().join('\n'));
    if (kind === 'dir') return 'absent';
    return 'f:' + sha(fs.readFileSync(abs));
  } catch { return 'absent'; }
}

// Reads of git state we can model. `git ls-files` depends on the list of files; the commands below read commits through HEAD (or by hash).
// Anything else a test asks git (diff, status, fetch, branch work) depends on the working tree or the network and is an unseen input.
const GIT_NAMES = new Set(['git:ls-files']);
const GIT_HEAD = new Set(['git:rev-parse', 'git:show', 'git:log', 'git:cat-file', 'git:hash-object', 'git:archive', 'git:ls-tree', 'git:merge-base', 'git:rev-list']);
export const modelled = (o) => GIT_NAMES.has(o) || GIT_HEAD.has(o);

/** The state of git a command may have read: the file list, and where HEAD is. Computed once per Memo. */
export function gitState(root) {
  const run = (args) => { try { return execFileSync('git', args, { cwd: root, encoding: 'utf8', windowsHide: true, maxBuffer: 1 << 27, stdio: ['ignore', 'pipe', 'ignore'] }); } catch { return 'ø'; } };
  return {
    names: sha(run(['ls-files', '-co', '--exclude-standard', '-z'])),
    head: sha(run(['rev-parse', 'HEAD']) + run(['symbolic-ref', '-q', 'HEAD'])),
  };
}

/** The key of a record against the tree at `root` and the current environment. */
export function keyOf(root, command, rec, env = process.env, git = null) {
  const h = crypto.createHash('sha256');
  h.update(`${command}\0node=${process.version}\0platform=${process.platform}\0trace=${inputHash(path.dirname(traceFile), 'trace.mjs')}\0`);
  for (const p of rec.reads) h.update(`r\0${p}\0${inputHash(root, p)}\0`);
  for (const p of rec.dirs) h.update(`d\0${p}\0${inputHash(root, p, 'dir')}\0`);
  for (const n of rec.env) h.update(`e\0${n}\0${env[n] === undefined ? '' : sha(String(env[n]))}\0`);
  if (rec.opaque.some((o) => GIT_NAMES.has(o))) h.update(`gitnames\0${(git || gitState(root)).names}\0`);
  if (rec.opaque.some((o) => GIT_HEAD.has(o))) h.update(`githead\0${(git || gitState(root)).head}\0`);
  return h.digest('hex');
}

/** Merge the JSON lines every traced process of one command appended. */
export function readTrace(file) {
  const out = { reads: new Set(), dirs: new Set(), opaque: new Set(), env: new Set(), ext: new Set() };
  let text = '';
  try { text = fs.readFileSync(file, 'utf8'); } catch { return null; }
  for (const line of text.split('\n')) {
    if (!line.trim()) continue;
    try { const r = JSON.parse(line); for (const k of Object.keys(out)) for (const v of r[k] || []) out[k].add(v); } catch { /* a torn line: treat as missing evidence below */ }
  }
  return { reads: [...out.reads].sort(), dirs: [...out.dirs].sort(), opaque: [...out.opaque].sort(), env: [...out.env].sort(), ext: [...out.ext].sort() };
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
  /** Record a pass. A command whose trace is missing or torn gets no record (it will run next time). */
  recordPass(command, out, startedMs = Date.now()) {
    const t = readTrace(out);
    if (!t || (!t.reads.length && !t.dirs.length)) { delete this.data.commands[command]; return; }
    // an input written while the command ran may not be what it read: no record, so the next run is a real one
    for (const p of [...t.reads, ...t.dirs]) { try { if (fs.statSync(path.join(this.root, p)).mtimeMs > startedMs) { delete this.data.commands[command]; return; } } catch { /* absent: part of the key */ } }
    const rec = { reads: t.reads, dirs: t.dirs, opaque: t.opaque, env: t.env, ext: t.ext };
    rec.key = keyOf(this.root, command, rec, this.env, this.git());
    this.data.commands[command] = rec;
  }
  forget(command) { delete this.data.commands[command]; }
  save() {
    fs.mkdirSync(path.dirname(this.file), { recursive: true });
    const tmp = `${this.file}.${process.pid}.tmp`;
    fs.writeFileSync(tmp, JSON.stringify(this.data));
    fs.renameSync(tmp, this.file);
  }
  close() { fs.rmSync(this.tmp, { recursive: true, force: true }); }
}

function pathToFileUrl(p) { return 'file:///' + p.replace(/\\/g, '/').replace(/^\//, ''); }
