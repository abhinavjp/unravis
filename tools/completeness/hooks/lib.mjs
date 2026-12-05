// Shared helpers for the completeness Claude Code hooks. Node 22 ESM, no dependencies, no AI.
// Protocol: event JSON on stdin; exit 0 allow; exit 2 block (stderr goes to the model). Every hook fails OPEN on its own errors
// and has a hard time cap (default 9.5 s, under the 10 s hook timeout in .claude/settings.json).
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawn, spawnSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const OWN_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..');
export const PROJECT = path.resolve(process.env.CLAUDE_PROJECT_DIR || process.cwd());
const TEST = process.env.COMPLETENESS_TEST === '1'; // test-only overrides are honoured only with this set
export const HUMAN = process.env.COMPLETENESS_HUMAN === '1'; // the escape hatch: the hook's OWN environment, never the command text

const children = new Set();
export function startCap() {
  const ms = TEST && Number(process.env.COMPLETENESS_HOOK_CAP_MS) > 0 ? Number(process.env.COMPLETENESS_HOOK_CAP_MS) : 9500;
  const t = setTimeout(() => {
    for (const c of children) { try { c.kill('SIGKILL'); } catch { /* gone */ } }
    process.stderr.write(`completeness hook: exceeded ${ms} ms, allowing (fail open)\n`);
    process.exit(0);
  }, ms);
  t.unref();
}

/** Runs fn(event) and maps its result to an exit. fn returns { block: string } | { out: object } | undefined. Fail open on any error. */
export async function runHook(fn) {
  startCap();
  try {
    const event = await readEvent();
    const r = await fn(event);
    if (r?.out) process.stdout.write(JSON.stringify(r.out) + '\n');
    if (r?.block) { process.stderr.write(r.block.endsWith('\n') ? r.block : r.block + '\n'); process.exit(2); }
    process.exit(0);
  } catch (e) {
    process.stderr.write(`completeness hook error (allowing): ${e?.message || e}\n`);
    process.exit(0);
  }
}

async function readEvent() {
  if (process.stdin.isTTY) return {};
  let s = '';
  process.stdin.setEncoding('utf8');
  for await (const chunk of process.stdin) s += chunk;
  try { return JSON.parse(s || '{}'); } catch { return {}; }
}

export function run(cmd, args, opts = {}) {
  return new Promise((resolve) => {
    let out = '', err = '';
    const c = spawn(cmd, args, { cwd: PROJECT, env: process.env, windowsHide: true, ...opts });
    children.add(c);
    c.stdout.on('data', (d) => { out += d; });
    c.stderr.on('data', (d) => { err += d; });
    c.on('error', (e) => { children.delete(c); resolve({ code: -1, out, err: err + e.message }); });
    c.on('close', (code) => { children.delete(c); resolve({ code, out, err }); });
  });
}

/** Files changed in the working tree plus commits ahead of origin/develop (or origin/master). [] means nothing to check; null = unknown. */
export function changedFiles() {
  const git = (...a) => spawnSync('git', a, { cwd: PROJECT, encoding: 'utf8', windowsHide: true });
  const files = new Set();
  const st = git('status', '--porcelain');
  if (st.status !== 0) return null;
  for (const l of st.stdout.split(/\r?\n/)) if (l.trim()) files.add(l.slice(3).replace(/^.* -> /, '').replace(/^"|"$/g, ''));
  for (const base of ['origin/develop', 'origin/master']) {
    if (git('rev-parse', '--verify', '-q', base).status !== 0) continue;
    const d = git('diff', '--name-only', `${base}...HEAD`);
    for (const l of d.stdout.split(/\r?\n/)) if (l.trim()) files.add(l.trim());
    break;
  }
  return [...files];
}

export function checkerPath() {
  if (TEST && process.env.COMPLETENESS_CHECK) return process.env.COMPLETENESS_CHECK;
  return path.join(PROJECT, 'tools', 'completeness', 'check.mjs');
}

/** Runs check.mjs. Returns null when the checker is missing or errors (caller allows), else { ok, questions[], raw }. */
export async function runChecker(mode, extra = []) {
  const file = checkerPath();
  if (!fs.existsSync(file)) return null;
  const r = await run(process.execPath, [file, '--mode', mode, '--json', ...extra]);
  if (r.code === 0) return { ok: true, questions: [], raw: r.out };
  if (r.code !== 1) { process.stderr.write(`completeness: checker exited ${r.code}, allowing. ${r.err.trim().slice(0, 300)}\n`); return null; }
  return { ok: false, questions: parseQuestions(r.out, r.err), raw: r.out };
}

export function parseQuestions(out, err = '') {
  try {
    const j = JSON.parse(out);
    const list = j.questions || j.gaps || j.findings || j.errors;
    if (Array.isArray(list) && list.length) {
      const open = list.filter((q) => !(q && q.baselined));
      if (open.length) return open.map((q) => (typeof q === 'string' ? q : (q.question || q.message || JSON.stringify(q)) + (q.close ? ` To close: ${q.close}` : '')));
    }
  } catch { /* not json */ }
  const t = (out.trim() || err.trim());
  return t ? [t] : ['The completeness checker reported new gaps (no detail given).'];
}

export const formatQuestions = (title, qs) => `${title}\n${qs.map((q, i) => `${i + 1}. ${q}`).join('\n')}`;

// ---------- Bash command parsing ----------
export const stripQuoted = (s) => s.replace(/"(?:\\.|[^"\\])*"|'[^']*'/g, '""');
export const segments = (cmd) => cmd.split(/&&|\|\||;|\||\r?\n/).map((s) => s.trim()).filter(Boolean);
export const stripEnv = (seg) => seg.replace(/^(?:[A-Za-z_][A-Za-z0-9_]*=\S*\s+)+/, '');

export function tokens(seg) {
  const out = [];
  const re = /"((?:\\.|[^"\\])*)"|'([^']*)'|(\S+)/g;
  let m;
  while ((m = re.exec(seg))) out.push(m[1] ?? m[2] ?? m[3]);
  return out;
}

/** Reads a PR body from --body/-b/--body-file/-F in a token list; returns { file, cleanup } or null. */
export function bodyFile(toks) {
  for (let i = 0; i < toks.length; i++) {
    const t = toks[i];
    let file = null, text = null;
    const eq = /^(--body-file|--body)=(.*)$/.exec(t);
    if (eq) { if (eq[1] === '--body-file') file = eq[2]; else text = eq[2]; }
    else if ((t === '--body-file' || t === '-F') && toks[i + 1]) file = toks[i + 1];
    else if ((t === '--body' || t === '-b') && toks[i + 1] !== undefined) text = toks[i + 1];
    if (file && file !== '-') {
      const p = path.resolve(PROJECT, file);
      return fs.existsSync(p) ? { file: p, cleanup() {} } : null;
    }
    if (text !== null) {
      const p = path.join(os.tmpdir(), `unravis-prbody-${process.pid}-${Date.now()}.md`);
      fs.writeFileSync(p, text);
      return { file: p, cleanup() { try { fs.rmSync(p, { force: true }); } catch { /* ignore */ } } };
    }
  }
  return null;
}

// ---------- protected paths ----------
export const PROTECTED_SRC = String.raw`(?:\.claude[\\/]settings(?:\.local)?\.json|tools[\\/]completeness(?:[\\/]|\b))`;
export const PROTECTED_RE = new RegExp(PROTECTED_SRC, 'i');
export function isProtectedPath(p) {
  if (!p) return false;
  const rel = path.relative(PROJECT, path.resolve(PROJECT, p)).split(path.sep).join('/');
  if (rel.startsWith('..')) return false;
  return /^\.claude\/settings(\.local)?\.json$/i.test(rel) || /^tools\/completeness(\/|$)/i.test(rel);
}

export const DENY_REASON = 'the gate guards itself; ask nachi or edit in a PR labelled gate-change';

/** Lazily loads the factory adapter; null when it is not there yet. */
export async function loadFactory() {
  try {
    const f = path.join(PROJECT, 'tools', 'completeness', 'lib', 'factory.mjs');
    if (!fs.existsSync(f)) return null;
    return await import(pathToFileURL(f).href);
  } catch { return null; }
}

/** A repo file, preferring the project, falling back to the repo these hooks live in. */
export function repoFile(rel) {
  for (const root of [PROJECT, OWN_ROOT]) { const p = path.join(root, rel); if (fs.existsSync(p)) return p; }
  return null;
}
