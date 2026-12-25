#!/usr/bin/env node
// GitHub Actions is being left (owner direction 25 December 2026, docs/ci/ACTIONS-EXIT.md): new work runs in Home Stretch, and
// spending stays zero. So the workflows may only shrink. This refuses a new workflow, a new trigger on an old one, and any runner
// that is not a standard GitHub-hosted one (a larger runner is billed even on a public repository).
//
//   node tools/ci/check-actions-frozen.mjs [repo root]     exit 0 ok, 1 refused (one reason per line)
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
export const BASELINE = path.join(HERE, 'actions-baseline.json');
/** Standard GitHub-hosted labels already in use. Adding one needs proof that it costs nothing. */
export const STANDARD = new Set(['ubuntu-24.04', 'windows-2022', 'windows-2025']);

const bare = (v) => v.replace(/\s+#.*$/u, '').trim().replace(/^(['"])(.*)\1$/u, '$2');
const list = (v) => (v.startsWith('[') ? v.slice(1, -1).split(',') : [v]).map(bare).filter(Boolean);

/** Triggers and runner labels of one workflow text. Pure. A shape it cannot read becomes a label that is refused. */
export function read(text) {
  const lines = text.split(/\r?\n/u).filter((l) => !/^\s*(#|$)/u.test(l));
  const triggers = [];
  const runners = [];
  let inOn = false;
  let onIndent = 0;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const on = /^(?:on|'on'|"on"):\s*(.*)$/u.exec(line);
    if (on) {
      inOn = true;
      onIndent = 0;
      triggers.push(...list(bare(on[1])));
      continue;
    }
    if (inOn) {
      if (/^\S/u.test(line)) inOn = false;
      else {
        const indent = line.length - line.trimStart().length;
        onIndent ||= indent;
        if (indent === onIndent) triggers.push(line.trim().replace(/^- /u, '').split(':')[0]);
        continue;
      }
    }
    const key = /^(\s*)(?:- )?(runs-on|os):\s*(.*)$/u.exec(line);
    if (key) {
      const value = bare(key[3]);
      if (value === '${{ matrix.os }}') continue; // the matrix's os lists are read on their own lines
      if (value) runners.push(...list(value));
      else {
        for (let j = i + 1; j < lines.length && lines[j].length - lines[j].trimStart().length > key[1].length; j++) {
          runners.push(bare(lines[j].trim().replace(/^- /u, '')));
        }
      }
    }
    // A job that calls a workflow of another repository runs on runners this file does not name.
    const call = /^ {4}uses:\s*(.+)$/u.exec(line);
    if (call) runners.push(`reusable:${bare(call[1])}`);
  }
  return { triggers: [...new Set(triggers)].sort(), runners: [...new Set(runners)].sort() };
}

/** found: {file: {triggers, runners}}; baseline: {file: triggers[]}. Returns the reasons to refuse. Pure. */
export function problems(found, baseline) {
  const out = [];
  for (const [file, w] of Object.entries(found)) {
    if (!baseline[file]) out.push(`${file}: a new GitHub Actions workflow. Run it in Home Stretch instead.`);
    else for (const t of w.triggers) if (!baseline[file].includes(t)) out.push(`${file}: new trigger "${t}". Triggers may only be removed.`);
    for (const r of w.runners) if (!STANDARD.has(r)) out.push(`${file}: runner "${r}" is not a standard GitHub-hosted runner, so it may cost money.`);
  }
  for (const [file, triggers] of Object.entries(baseline)) {
    if (!found[file]) out.push(`${file}: the workflow is gone. Remove it from tools/ci/actions-baseline.json so it cannot come back.`);
    else for (const t of triggers) if (!found[file].triggers.includes(t)) out.push(`${file}: trigger "${t}" is gone. Remove it from tools/ci/actions-baseline.json.`);
  }
  return out.sort();
}

export function scan(root) {
  const dir = path.join(root, '.github', 'workflows');
  return Object.fromEntries(fs.readdirSync(dir).filter((f) => /\.ya?ml$/u.test(f)).sort().map((f) => [f, read(fs.readFileSync(path.join(dir, f), 'utf8'))]));
}

if (import.meta.url === pathToFileURL(process.argv[1] ?? '').href) {
  const root = process.argv[2] ?? path.resolve(HERE, '..', '..');
  const bad = problems(scan(root), JSON.parse(fs.readFileSync(BASELINE, 'utf8')));
  for (const line of bad) console.error(line);
  if (bad.length === 0) console.log('GitHub Actions: nothing new, standard runners only.');
  process.exit(bad.length ? 1 : 0);
}
