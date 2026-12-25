// Shared helpers for the completeness Claude Code hooks. Node 22 ESM, no dependencies, no AI.
// Protocol: event JSON on stdin; exit 0 allow; exit 2 block (stderr goes to the model). Hooks fail OPEN on their own errors
// and have a hard time cap (default 9.5 s, under the 10 s hook timeout in .claude/settings.json). The exception is a push or PR
// command: once pre-bash.mjs calls guard(), an error or the cap refuses it. Its cap is --cap-ms, under its own timeout there.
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
const MAX_CAP_MS = 55_000; // the hook must answer before the 60 s timeout, because a hook that is cut off counts as allowed
function capMs() {
  if (TEST && Number(process.env.COMPLETENESS_HOOK_CAP_MS) > 0) return Number(process.env.COMPLETENESS_HOOK_CAP_MS);
  const at = process.argv.indexOf('--cap-ms');
  const asked = at > 0 ? Number(process.argv[at + 1]) : 0;
  return asked > 0 ? Math.min(asked, MAX_CAP_MS) : 9500;
}

let guarded = false; // a push or PR command is being checked
let suspect = null; // pre-bash: does this raw text look like one? Asked only while guard() has not been reached
let received = '';
let capTimer;
/** From here on, an error or the time cap refuses the command instead of allowing it. */
export const guard = () => { guarded = true; };

function giveUp(reason, allowed) {
  for (const c of children) { try { c.kill('SIGKILL'); } catch { /* gone */ } }
  if (guarded || suspect?.(received)) {
    fs.writeSync(2, `COMPLETENESS GATE could not check this command, so it is refused: ${reason}. Try again; if it repeats, run: node tools/completeness/check.mjs --mode pr\n`);
    process.exit(2);
  }
  fs.writeSync(2, allowed + '\n');
  process.exit(0);
}

export function startCap(ms = capMs(), note = '') {
  clearTimeout(capTimer);
  capTimer = setTimeout(() => giveUp(`it did not finish in ${ms} ms`, `completeness hook: exceeded ${ms} ms, allowing (fail open)${note && ': ' + note}`), ms);
  capTimer.unref();
}
/** Shortens the time left for an optional look that must not refuse anything. */
export function limitTo(ms, note) { guarded = false; suspect = null; startCap(Math.min(ms, capMs()), note); }

/** Runs fn(event) and maps its result to an exit. fn returns { block: string } | { out: object } | undefined. Fails open unless guarded. */
export async function runHook(fn, { strict } = {}) {
  suspect = strict ?? null;
  startCap();
  try {
    const event = await readEvent();
    const r = await fn(event);
    if (r?.out) process.stdout.write(JSON.stringify(r.out) + '\n');
    if (r?.block) { process.stderr.write(r.block.endsWith('\n') ? r.block : r.block + '\n'); process.exit(2); }
    process.exit(0);
  } catch (e) {
    giveUp(e?.message || e, `completeness hook error (allowing): ${e?.message || e}`);
  }
}

async function readEvent() {
  if (process.stdin.isTTY) return {};
  process.stdin.setEncoding('utf8');
  for await (const chunk of process.stdin) received += chunk;
  try { return JSON.parse(received || '{}'); } catch (e) { if (suspect) throw e; return {}; }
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

export function checkerPath(root = PROJECT) {
  if (TEST && process.env.COMPLETENESS_CHECK) return process.env.COMPLETENESS_CHECK;
  return path.join(root, 'tools', 'completeness', 'check.mjs');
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

/** Runs the pr-mode checker of the tree at root. Returns { ok, questions } or { failed: why }, never "unknown, so fine". */
export async function runCheckerIn(root, extra) {
  const file = checkerPath(root);
  if (!fs.existsSync(file)) return { failed: `The checker is missing: ${file}` };
  const r = await run(process.execPath, [file, '--mode', 'pr', '--json', ...extra], { cwd: root });
  if (r.code === 0) {
    let said;
    try { said = JSON.parse(r.out); } catch { /* not json */ }
    return Array.isArray(said?.questions) ? { ok: true, questions: [] } : { failed: 'The checker ended without a result.' };
  }
  if (r.code !== 1) return { failed: `The checker stopped with exit ${r.code}. ${r.err.trim().slice(0, 300)}` };
  return { ok: false, questions: parseQuestions(r.out, r.err) };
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

/** Reads a PR body from --body/-b/--body-file/-F in a token list; returns { file, cleanup } or null. */
export function bodyFile(toks, locate = (file) => path.resolve(PROJECT, file)) {
  for (let i = 0; i < toks.length; i++) {
    const t = toks[i];
    let file = null, text = null;
    const eq = /^(--body-file|--body)=(.*)$/.exec(t);
    if (eq) { if (eq[1] === '--body-file') file = eq[2]; else text = eq[2]; }
    else if ((t === '--body-file' || t === '-F') && toks[i + 1]) file = toks[i + 1];
    else if ((t === '--body' || t === '-b') && toks[i + 1] !== undefined) text = toks[i + 1];
    else if (/^-F./.test(t)) file = t.slice(2);
    else if (/^-b./.test(t)) text = t.slice(2);
    if (file && file !== '-') {
      const p = locate(file);
      return p && fs.existsSync(p) ? { file: p, cleanup() {} } : null;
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
