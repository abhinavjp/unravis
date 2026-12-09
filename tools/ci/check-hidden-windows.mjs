// Fails when a tool starts a child process that could flash a console window on Windows.
//
// Every child process that non-test code under tools/ starts must pass `windowsHide: true` (spawn, spawnSync, execFile, execFileSync,
// exec, execSync, fork from node:child_process). PowerShell scripts (*.ps1 under tools/ and at the repo root) must run scheduled tasks
// through wscript.exe (New-HiddenTaskAction, or an -Execute that is wscript.exe / $wscript) and start console programs with
// Start-Process -WindowStyle Hidden (or -NoNewWindow).
//
//   node tools/ci/check-hidden-windows.mjs [--json] [--root <folder>]
//
// An options object counts when it holds `windowsHide: true`, or when the call passes a variable (or an object that spreads one) that the same file
// defines with it. The JavaScript parse is text based: strings and comments are blanked, then the balanced argument list of each call is
// read. A call that is fine for another reason carries a comment on the line before it:
//   // hidden-windows: allow <reason>        (PowerShell: # hidden-windows: allow <reason>)
// Skipped: node_modules, tools/e2e/specs, test-*.mjs, *.test.*, fixtures folders. Exit codes: 0 clean, 1 violations found.
import { execFileSync } from 'node:child_process';
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

export const FUNCS = ['spawn', 'spawnSync', 'execFile', 'execFileSync', 'exec', 'execSync', 'fork'];
const NS_DEFAULT = ['cp', 'child_process', 'childProcess'];
const JS_FILE = /\.(mjs|cjs|js|mts|cts|ts)$/i;
const MODULE = `['"](?:node:)?child_process['"]`;
const ALLOW_JS = /^\s*\/\/\s*hidden-windows:\s*allow\s+\S/;
const ALLOW_PS = /^\s*#\s*hidden-windows:\s*allow\s+\S/;

// Installers that another change is converting to hidden tasks (wscript.exe); they are not judged until that change lands. Delete this list then.
const PENDING = new Set([
  'tools/factory/watchdog/Install-Watchdog.ps1',
  'tools/maint/Housekeeping.ps1',
  'tools/maint/Clean-Scratch.ps1',
  'tools/release/Invoke-RcSlot.ps1',
]);

/** Whether a repo-relative path (forward slashes) is checked, and as what: 'js', 'ps' or null. */
export function kindOf(rel) {
  const parts = rel.split('/');
  const base = parts[parts.length - 1];
  if (parts.includes('node_modules') || parts.includes('.git')) return null;
  if (PENDING.has(rel)) return null;
  if (parts.some((p) => /^(__)?fixtures?(__)?$/i.test(p))) return null;
  if (/\.ps1$/i.test(base)) return parts.length === 1 || parts[0] === 'tools' ? 'ps' : null;
  if (parts[0] !== 'tools' || !JS_FILE.test(base)) return null;
  if (rel.startsWith('tools/e2e/specs/')) return null;
  if (/^test-.*\.mjs$/i.test(base) || /\.test\./i.test(base)) return null;
  return 'js';
}

/** The files to check under root: git's list when root is a work tree, else a directory walk. */
export function listFiles(root) {
  let names = null;
  try {
    const out = execFileSync('git', ['ls-files', '-z', '--cached', '--others', '--exclude-standard', '--', 'tools', '*.ps1'], {
      cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'], windowsHide: true, maxBuffer: 64 * 1024 * 1024,
    });
    names = out.split('\0').filter(Boolean);
  } catch {
    names = null;
  }
  if (names === null || (names.length === 0 && !existsSync(join(root, '.git')))) {
    names = [];
    const walk = (dir, rel) => {
      for (const e of readdirSync(dir, { withFileTypes: true })) {
        if (e.name === 'node_modules' || e.name === '.git') continue;
        const r = rel ? `${rel}/${e.name}` : e.name;
        if (e.isDirectory()) walk(join(dir, e.name), r);
        else names.push(r);
      }
    };
    walk(root, '');
  }
  return names.filter((r) => kindOf(r) && existsSync(join(root, r)) && statSync(join(root, r)).isFile()).sort();
}

/** Same-length copy of JavaScript source with comments and string text blanked (newlines kept); `${}` code in templates stays. */
export function maskJs(src) {
  const out = src.split('');
  const stack = [];
  const n = src.length;
  const blank = (a, b) => { for (let k = a; k < b && k < n; k++) if (out[k] !== '\n' && out[k] !== '\r') out[k] = ' '; };
  let i = 0;
  while (i < n) {
    const top = stack[stack.length - 1];
    const c = src[i];
    const d = src[i + 1];
    if (top && top.type === 'tpl') {
      if (c === '\\') { blank(i, i + 2); i += 2; continue; }
      if (c === '`') { stack.pop(); blank(i, i + 1); i++; continue; }
      if (c === '$' && d === '{') { blank(i, i + 2); stack.push({ type: 'expr', depth: 0 }); i += 2; continue; }
      blank(i, i + 1); i++; continue;
    }
    if (c === '/' && d === '/') { let e = src.indexOf('\n', i); if (e < 0) e = n; blank(i, e); i = e; continue; }
    if (c === '/' && d === '*') { let e = src.indexOf('*/', i + 2); e = e < 0 ? n : e + 2; blank(i, e); i = e; continue; }
    if (c === '"' || c === "'") {
      let j = i + 1;
      while (j < n && src[j] !== c && src[j] !== '\n') { if (src[j] === '\\') j++; j++; }
      blank(i, j + 1); i = j + 1; continue;
    }
    if (c === '`') { stack.push({ type: 'tpl' }); blank(i, i + 1); i++; continue; }
    if (top && top.type === 'expr') {
      if (c === '{') top.depth++;
      else if (c === '}') {
        if (top.depth === 0) { stack.pop(); blank(i, i + 1); i++; continue; }
        top.depth--;
      }
    }
    i++;
  }
  return out.join('');
}

/** The names a file binds from child_process: bare function names (local -> original) and namespace names. */
function bindings(src) {
  const bare = new Map();
  const ns = new Set(NS_DEFAULT);
  const specifiers = (list, sep) => {
    for (const part of list.split(',')) {
      const m = part.trim().match(new RegExp(`^(\\w+)(?:\\s*${sep}\\s*(\\w+))?$`));
      if (!m) continue;
      const orig = m[1];
      const local = m[2] || m[1];
      if (FUNCS.includes(orig)) bare.set(local, orig);
    }
  };
  let m;
  const named = new RegExp(`import\\s*\\{([^}]*)\\}\\s*from\\s*${MODULE}`, 'g');
  while ((m = named.exec(src))) specifiers(m[1], 'as');
  const dflt = new RegExp(`import\\s+(?:\\*\\s+as\\s+)?(\\w+)\\s*(?:,\\s*\\{([^}]*)\\})?\\s*from\\s*${MODULE}`, 'g');
  while ((m = dflt.exec(src))) { ns.add(m[1]); if (m[2]) specifiers(m[2], 'as'); }
  const destr = new RegExp(`(?:const|let|var)\\s*\\{([^}]*)\\}\\s*=\\s*(?:await\\s+)?(?:require|import)\\(\\s*${MODULE}\\s*\\)`, 'g');
  while ((m = destr.exec(src))) specifiers(m[1], ':');
  const whole = new RegExp(`(?:const|let|var)\\s+(\\w+)\\s*=\\s*(?:await\\s+)?(?:require|import)\\(\\s*${MODULE}\\s*\\)`, 'g');
  while ((m = whole.exec(src))) ns.add(m[1]);
  // const execFileP = promisify(execFile): the wrapper is a call of the same kind.
  const prom = /(?:const|let|var)\s+(\w+)\s*=\s*(?:\w+\.)?promisify\(\s*(?:(\w+)\.)?(\w+)\s*\)/g;
  while ((m = prom.exec(src))) {
    const fn = m[3];
    if (m[2] ? ns.has(m[2]) && FUNCS.includes(fn) : bare.has(fn)) bare.set(m[1], m[2] ? fn : bare.get(fn));
  }
  return { bare, ns };
}

/** Index of the bracket that closes the one at `open`, or -1. */
function closeOf(text, open) {
  let depth = 0;
  for (let i = open; i < text.length; i++) {
    const c = text[i];
    if (c === '(' || c === '[' || c === '{') depth++;
    else if (c === ')' || c === ']' || c === '}') { depth--; if (depth === 0) return i; }
  }
  return -1;
}

/** The top-level arguments of the call whose '(' is at `open`. */
function argsOf(text, open) {
  const end = closeOf(text, open);
  if (end < 0) return null;
  const args = [];
  let depth = 0;
  let start = open + 1;
  for (let i = open + 1; i < end; i++) {
    const c = text[i];
    if (c === '(' || c === '[' || c === '{') depth++;
    else if (c === ')' || c === ']' || c === '}') depth--;
    else if (c === ',' && depth === 0) { args.push(text.slice(start, i)); start = i + 1; }
  }
  args.push(text.slice(start, end));
  return args.filter((a) => a.trim() !== '');
}

const HIDE = /\bwindowsHide\s*:\s*true\b/;

/** Whether the file defines `name` as a value holding windowsHide: true. */
function variableHides(masked, name) {
  const re = new RegExp(`(?:const|let|var)\\s+${name}\\s*(?::[^=]+)?=\\s*`, 'g');
  let m;
  while ((m = re.exec(masked))) {
    const from = m.index + m[0].length;
    let end;
    if (masked[from] === '{') end = closeOf(masked, from) + 1;
    else {
      end = from;
      let depth = 0;
      while (end < masked.length) {
        const c = masked[end];
        if (c === '(' || c === '[' || c === '{') depth++;
        else if (c === ')' || c === ']' || c === '}') depth--;
        else if ((c === ';' || c === '\n') && depth <= 0) break;
        end++;
      }
    }
    if (HIDE.test(masked.slice(from, end))) return true;
  }
  return false;
}

function lineOf(text, index) {
  let line = 1;
  for (let i = 0; i < index; i++) if (text.charCodeAt(i) === 10) line++;
  return line;
}

/** The violations in one JavaScript or TypeScript source: [{ line, call, open }] (open: index of the call's '('). */
export function checkJs(src) {
  if (!/child_process/.test(src)) return [];
  const masked = maskJs(src);
  const lines = src.split('\n');
  const { bare, ns } = bindings(src);
  const found = [];
  const names = [...bare.keys()];
  const nsNames = [...ns];
  const parts = [];
  if (names.length) parts.push(`(?<![\\w$.])(${names.join('|')})`);
  if (nsNames.length) parts.push(`(?<![\\w$.])(${nsNames.join('|')})\\s*\\.\\s*(${FUNCS.join('|')})`);
  const re = new RegExp(`(?:${parts.join('|')})\\s*\\(`, 'g');
  let m;
  while ((m = re.exec(masked))) {
    const call = m[2] ? `${m[2]}.${m[3]}` : m[1];
    if (!m[2] && /\bfunction\s*\*?\s*$/.test(masked.slice(Math.max(0, m.index - 20), m.index))) continue; // a declaration, not a call
    const open = m.index + m[0].length - 1;
    const line = lineOf(masked, m.index);
    if (line > 1 && ALLOW_JS.test(lines[line - 2])) continue;
    const args = argsOf(masked, open);
    if (args === null) { found.push({ line, call, open }); continue; }
    let ok = args.some((a) => HIDE.test(a));
    if (!ok) {
      for (const a of args) {
        const names = [...(a.trim().match(/^[A-Za-z_$][\w$]*$/) || []), ...[...a.matchAll(/\.\.\.\s*([A-Za-z_$][\w$]*)/g)].map((x) => x[1])];
        if (names.some((n) => variableHides(masked, n))) { ok = true; break; }
      }
    }
    if (!ok) found.push({ line, call, open });
  }
  return found;
}

/** Same-length copy of PowerShell source with comments and here-strings blanked (newlines kept). */
export function maskPs(src) {
  const out = src.split('');
  const blank = (a, b) => { for (let k = a; k < b; k++) if (out[k] !== '\n' && out[k] !== '\r') out[k] = ' '; };
  for (const re of [/<#[\s\S]*?#>/g, /@(['"])[ \t]*\r?\n[\s\S]*?\r?\n\1@/g]) {
    let m;
    while ((m = re.exec(src))) blank(m.index, m.index + m[0].length);
  }
  // Line comments: a # outside quotes.
  let i = 0;
  while (i < src.length) {
    const eol = src.indexOf('\n', i);
    const end = eol < 0 ? src.length : eol;
    let quote = null;
    for (let k = i; k < end; k++) {
      const c = src[k];
      if (out[k] === ' ' && c !== ' ') continue;
      if (quote) { if (c === quote) quote = null; continue; }
      if (c === '"' || c === "'") quote = c;
      else if (c === '#' && (k === i || /[\s;({|]/.test(src[k - 1]))) { blank(k, end); break; }
    }
    i = end + 1;
  }
  return out.join('');
}

/** The statement that starts at line index `at` (0-based): follows backtick continuations and open brackets. */
function statement(lines, at) {
  let text = lines[at];
  let k = at;
  const open = (t) => (t.match(/[({]/g) || []).length - (t.match(/[)}]/g) || []).length;
  while (k + 1 < lines.length && k - at < 25 && (/`\s*$/.test(lines[k]) || open(text) > 0)) { k++; text += '\n' + lines[k]; }
  return text;
}

const GUI_TARGET = /^(?:https?:|explorer|notepad|msedge|chrome|firefox|code|mshta|wscript|\$wscript)/i;

/** The violations in one PowerShell source: [{ line, call }]. */
export function checkPs(src) {
  const lines = src.split('\n');
  const masked = maskPs(src).split('\n');
  const found = [];
  for (let i = 0; i < masked.length; i++) {
    const line = masked[i];
    const allowed = i > 0 && ALLOW_PS.test(lines[i - 1]);
    const act = /(?<![\w-])New-ScheduledTaskAction(?![\w-])/i.exec(line);
    if (act && !allowed && !/^\s*function\s/i.test(line)) {
      const st = statement(masked, i).slice(act.index);
      const ex = st.match(/-Execute\s+(?:"([^"]*)"|'([^']*)'|(\$[\w:]+)|([^\s`]+))/i);
      const value = ex ? (ex[1] ?? ex[2] ?? ex[3] ?? ex[4]) : '';
      const hidden = /New-HiddenTaskAction/i.test(st) || /^(?:\$wscript\w*|(?:.*[\\/])?wscript(?:\.exe)?)$/i.test(value);
      if (!hidden) found.push({ line: i + 1, call: 'New-ScheduledTaskAction' });
    }
    const sp = /(?<![\w-])Start-Process(?![\w-])/i.exec(line);
    if (sp && !allowed) {
      const st = statement(masked, i).slice(sp.index);
      if (/-WindowStyle\s+['"]?Hidden/i.test(st) || /-NoNewWindow\b/i.test(st)) continue;
      const target = (st.match(/-FilePath\s+(?:"([^"]*)"|'([^']*)'|([^\s`]+))/i) || st.match(/Start-Process\s+(?:"([^"]*)"|'([^']*)'|([^\s`-][^\s`]*))/i) || []).slice(1).find(Boolean) || '';
      const name = target.replace(/^.*[\\/]/, '');
      if (GUI_TARGET.test(target) || GUI_TARGET.test(name)) continue;
      found.push({ line: i + 1, call: 'Start-Process' });
    }
  }
  return found;
}

/** Scans root and returns { scanned, violations: [{ file, line, call }] }. */
export function scan(root) {
  const files = listFiles(root);
  const violations = [];
  for (const rel of files) {
    const src = readFileSync(join(root, rel), 'utf8');
    const hits = kindOf(rel) === 'ps' ? checkPs(src) : checkJs(src);
    for (const h of hits) violations.push({ file: rel, line: h.line, call: h.call });
  }
  return { scanned: files.length, violations };
}

function main(argv) {
  let json = false;
  let root = null;
  for (let i = 0; i < argv.length; i++) {
    if (argv[i] === '--json') json = true;
    else if (argv[i] === '--root' && argv[i + 1]) root = resolve(argv[++i]);
    else { console.error(`unknown option: ${argv[i]}`); return 2; }
  }
  if (root === null) {
    root = process.cwd();
    try {
      root = execFileSync('git', ['rev-parse', '--show-toplevel'], { cwd: root, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'], windowsHide: true }).trim();
    } catch { /* not a work tree: scan the folder as it is */ }
  }
  const { scanned, violations } = scan(root);
  if (json) {
    console.log(JSON.stringify({ ok: violations.length === 0, scanned, violations }, null, 2));
  } else if (violations.length) {
    for (const v of violations) console.log(`${v.file}:${v.line}: ${v.call} without windowsHide: true (or -WindowStyle Hidden / wscript.exe); add it, or a "hidden-windows: allow <reason>" comment on the line before`);
    console.log(`${violations.length} call(s) can flash a console window on Windows (${scanned} file(s) scanned).`);
  } else {
    console.log(`ok: every child process in ${scanned} file(s) is started hidden.`);
  }
  return violations.length ? 1 : 0;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) process.exitCode = main(process.argv.slice(2));
