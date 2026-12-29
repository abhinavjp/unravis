// Puts decide where the AI tools on this computer look for it. It shows its plan first, touches only its own files and its
// own marked lines, keeps a copy of anything it changes, and can take all of it out again.
//   ~/.decide/app/<version>/        the tool; ~/.decide/decide.mjs starts the installed version
//   <skills folder>/decide/         the skill: loaded by the AI tool only when a decision comes up
//   global instruction files        three marked lines that point to the skill
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { digest, readJson, readJsonIf, requireValid, writeFile, writeJson } from './util.mjs';

const KIT = fileURLToPath(new URL('..', import.meta.url));
const VERSION = readJson(path.join(KIT, 'package.json')).version;
const APP_PARTS = ['package.json', 'README.md', 'bin', 'lib', 'page', 'schema', 'fixtures', 'skill'];
const START = '<!-- decide:start -->', END = '<!-- decide:end -->';
const RULE = `${START}
**Decisions.** When you need my judgment, approval or preference, use the \`decide\` skill instead of a list in chat. Settle what research, the code or an earlier answer can settle, and ask only the rest. One small yes or no can stay in chat. Only an answer that starts with APPROVE approves, and only what it says.
${END}`;

const exists = (p) => fs.existsSync(p);
// What each tool reads, from its own documentation (README.md, "Where it installs").
function places(home, env = process.env) {
  const own = home === os.homedir();
  const claude = (own && env.CLAUDE_CONFIG_DIR) || path.join(home, '.claude'), codex = (own && env.CODEX_HOME) || path.join(home, '.codex');
  const agents = path.join(home, '.agents', 'skills'), gemini = path.join(home, '.gemini'), opencode = path.join(home, '.config', 'opencode');
  return [
    { tool: 'Claude Code', found: exists(claude), skills: path.join(claude, 'skills'), rules: path.join(claude, 'CLAUDE.md') },
    { tool: 'Codex', found: exists(codex), skills: agents, rules: path.join(codex, 'AGENTS.md') },
    { tool: 'Gemini CLI and Antigravity', found: exists(gemini), skills: agents, rules: path.join(gemini, 'GEMINI.md') },
    { tool: 'Copilot CLI', found: exists(path.join(home, '.copilot')), skills: agents },
    { tool: 'Cursor', found: exists(path.join(home, '.cursor')), skills: agents },
    { tool: 'OpenCode', found: exists(opencode), skills: agents, rules: exists(path.join(opencode, 'AGENTS.md')) ? path.join(opencode, 'AGENTS.md') : undefined },
  ];
}
const filesIn = (dir) => fs.readdirSync(dir, { recursive: true, withFileTypes: true }).filter((e) => e.isFile()).map((e) => path.join(e.parentPath ?? e.path, e.name)).sort();
const hashFile = (file) => digest(fs.readFileSync(file).toString('base64'));

function kitFiles() {
  return APP_PARTS.map((p) => path.join(KIT, p)).filter(exists).flatMap((p) => (fs.statSync(p).isDirectory() ? filesIn(p) : [p])).map((p) => path.relative(KIT, p));
}
// The skill's files, with the command it should run written in.
function skillFiles(command) {
  const base = path.join(KIT, 'skill');
  return Object.fromEntries(filesIn(base).map((f) => [path.relative(base, f), fs.readFileSync(f, 'utf8').replaceAll('{{DECIDE}}', command)]));
}

const withRule = (text) => {
  const eol = text.includes('\r\n') ? '\r\n' : '\n', rule = RULE.replaceAll('\n', eol), from = text.indexOf(START), to = text.indexOf(END);
  if (from >= 0 && to > from) return text.slice(0, from) + rule + text.slice(to + END.length);
  return text + (text === '' ? '' : text.endsWith('\n') ? eol : eol + eol) + rule + eol;
};
const withoutRule = (text) => {
  const from = text.indexOf(START), to = text.indexOf(END);
  return from < 0 || to < from ? text : text.slice(0, from).replace(/(\r?\n)\r?\n$/u, '$1') + text.slice(to + END.length).replace(/^\r?\n/u, '');
};
const real = (file) => (exists(file) ? fs.realpathSync(file) : file); // follow a link instead of replacing it

function plan({ home = os.homedir(), 'no-rules': noRules } = {}) {
  const root = home === os.homedir() && process.env.DECIDE_HOME ? path.resolve(process.env.DECIDE_HOME) : path.join(home, '.decide');
  const launcher = path.join(root, 'decide.mjs'), before = readJsonIf(path.join(root, 'install.json')) ?? { files: {}, rules: {} };
  const found = places(home).filter((p) => p.found), steps = [], notes = [];
  const app = path.join(root, 'app', VERSION);
  for (const file of kitFiles()) steps.push({ kind: 'file', file: path.join(app, file), from: path.join(KIT, file) });
  steps.push({ kind: 'file', file: launcher, text: `// Starts the installed version of decide. Written by "decide install".\nawait import('./app/${VERSION}/bin/decide.mjs');\n` });
  for (const dir of new Set(found.map((p) => p.skills))) {
    const target = path.join(dir, 'decide'), mine = Object.keys(before.files).some((f) => f.startsWith(target + path.sep));
    if (exists(target) && !mine) { notes.push(`left alone: ${target} exists and was not made by this installer`); continue; }
    for (const [name, text] of Object.entries(skillFiles(`node "${launcher.split(path.sep).join('/')}"`))) steps.push({ kind: 'file', file: path.join(target, name), text });
  }
  if (!noRules) for (const p of found.filter((x) => x.rules)) steps.push({ kind: 'rule', file: p.rules, tool: p.tool });
  return { root, before, found, steps, notes, missing: places(home).filter((p) => !p.found) };
}

export function install(options = {}) {
  const { root, before, found, steps, notes, missing } = plan(options), backup = path.join(root, 'backups', new Date().toISOString().replace(/[:.]/gu, '-'));
  const lines = [], next = { version: VERSION, at: new Date().toISOString(), files: {}, rules: { ...before.rules } };
  const keepCopy = (file) => { const to = path.join(backup, path.relative(path.parse(file).root, file)); fs.mkdirSync(path.dirname(to), { recursive: true }); fs.copyFileSync(file, to); return to; };
  const skills = [...new Set(steps.filter((s) => s.file.endsWith(`${path.sep}SKILL.md`) && !s.from).map((s) => path.dirname(s.file)))];
  lines.push(`decide ${VERSION}`, `tool:   ${root}`, ...skills.map((s) => `skill:  ${s}`), ...steps.filter((s) => s.kind === 'rule').map((s) => `rule:   3 marked lines in ${s.file} (${s.tool})`),
    ...notes, `found:  ${found.map((p) => p.tool).join(', ') || 'no AI tool'}`, `not found: ${missing.map((p) => p.tool).join(', ') || 'none'}`);
  if (!options.yes) return [...lines, '', 'Nothing was changed. Run it again with --yes to do this.'];
  requireValid(found.length, 'No AI tool that decide knows was found for this account');
  for (const s of steps) {
    const target = real(s.file);
    if (s.kind === 'rule') {
      const old = exists(target) ? fs.readFileSync(target, 'utf8') : '', text = withRule(old);
      if (text !== old) { if (old) lines.push(`kept a copy: ${keepCopy(target)}`); writeFile(target, text); }
      next.rules[s.file] ??= { created: old === '' };
      continue;
    }
    const data = s.from ? fs.readFileSync(s.from) : Buffer.from(s.text);
    if (exists(target)) {
      const now = hashFile(target);
      if (now !== digest(data.toString('base64')) && before.files[s.file] !== now) lines.push(`you had changed ${s.file}; kept a copy: ${keepCopy(target)}`);
    }
    writeFile(target, data);
    next.files[s.file] = hashFile(target);
  }
  // Files of an older version that this one no longer has, if nobody changed them.
  for (const [file, was] of Object.entries(before.files)) if (!next.files[file] && exists(file)) { if (hashFile(file) === was) removeFile(file, root); else next.files[file] = was; }
  writeJson(path.join(root, 'install.json'), next);
  return [...lines, '', `Installed. AI tools that are already open see the skill in their next session.`];
}

function removeFile(file, root) {
  fs.rmSync(file, { force: true });
  for (let dir = path.dirname(file); path.basename(dir) !== 'skills' && dir !== root && path.dirname(dir) !== dir; dir = path.dirname(dir)) {
    try { fs.rmdirSync(dir); } catch { break; }
  }
}
export function uninstall({ home = os.homedir(), yes } = {}) {
  const { root, before } = plan({ home });
  requireValid(Object.keys(before.files).length, `Nothing installed by decide in ${root}`);
  const lines = [];
  const rules = Object.entries(before.rules), files = Object.entries(before.files);
  if (!yes) return [`would remove ${files.length} files and the marked lines in: ${rules.map(([f]) => f).join(', ') || 'none'}`, `would keep the decisions in ${path.join(root, 'data')}`, 'Nothing was changed. Run it again with --yes to do this.'];
  for (const [file, { created }] of rules) {
    if (!exists(file)) continue;
    const target = real(file), text = withoutRule(fs.readFileSync(target, 'utf8'));
    if (created && text.trim() === '') fs.rmSync(target); else writeFile(target, text);
    lines.push(`took the marked lines out of ${file}`);
  }
  let kept = 0;
  for (const [file, was] of files) {
    if (!exists(file)) continue;
    if (hashFile(file) === was) removeFile(file, root); else { kept++; lines.push(`kept, you changed it: ${file}`); }
  }
  fs.rmSync(path.join(root, 'install.json'), { force: true });
  return [...lines, `Removed ${files.length - kept} files. Your decisions are still in ${path.join(root, 'data')}.`];
}

// One folder that holds the skill and the tool together, for places that take a skill as an upload (claude.ai).
export function pack(out) {
  const target = path.join(path.resolve(out), 'decide');
  requireValid(!exists(target), `${target} exists already`);
  for (const [name, text] of Object.entries(skillFiles('node <this skill\'s folder>/app/bin/decide.mjs'))) writeFile(path.join(target, name), text);
  for (const file of kitFiles().filter((f) => !f.startsWith('skill'))) writeFile(path.join(target, 'app', file), fs.readFileSync(path.join(KIT, file)));
  return target;
}

export async function doctor({ home = os.homedir() } = {}) {
  const { ensureHost, ping } = await import('./server.mjs');
  const { root, before } = plan({ home }), lines = [], check = (ok, good, bad) => { lines.push(`${ok ? 'ok ' : 'NO '} ${ok ? good : bad}`); return ok; };
  const all = [check(Number(process.versions.node.split('.')[0]) >= 20, `Node ${process.versions.node}`, `Node ${process.versions.node} is too old: 20 or newer`)];
  const files = Object.entries(before.files);
  all.push(check(files.length > 0, `installed version ${before.version} in ${root}`, `not installed in ${root}`));
  const off = files.filter(([f, was]) => !exists(f) || hashFile(f) !== was).map(([f]) => f);
  if (files.length) all.push(check(!off.length, `${files.length} files as installed`, `changed or missing: ${off.join(', ')}`));
  for (const file of Object.keys(before.rules)) all.push(check(exists(file) && fs.readFileSync(file, 'utf8').includes(START), `pointer in ${file}`, `pointer missing in ${file}`));
  try {
    const about = await ping(await ensureHost());
    all.push(check(Boolean(about), `page server answers on 127.0.0.1 (version ${about?.decide})`, 'page server does not answer'));
  } catch (error) { all.push(check(false, '', error.message)); }
  return { ok: all.every(Boolean), lines };
}
