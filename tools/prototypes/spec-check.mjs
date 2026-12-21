#!/usr/bin/env node
// Step 14 evidence gate: refuses to let an ENHANCEMENT prototype be presented for approval on stale or thin evidence.
// Usage: node tools/prototypes/spec-check.mjs docs/prototypes/<slug> [--ref origin/develop] [--repo <dir>]
// Reads <slug>/BASELINE.md (and SPEC.md for the status line). Exit 0 = ok, 1 = refused (reasons printed), 2 = tooling error.
import { readFileSync, existsSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import path from 'node:path';

const section = (md, name) => {
  const m = md.match(new RegExp(`^##\\s+${name}\\b[^\\n]*\\n([\\s\\S]*?)(?=^##\\s|(?![\\s\\S]))`, 'im'));
  return m ? m[1] : null;
};
const items = (body) => (body || '').split('\n').map((l) => l.trim()).filter((l) => /^([-*]|\d+\.)\s+\S/.test(l) && !/^[-*]\s*(none|n\/a)\.?$/i.test(l));
const CITE = /((?:web\/src|internal|cmd|tools|src)\/[\w./@-]+?\.\w+):(\d+)/g;

export function checkSpec(dir, { ref = 'origin/develop', repo = process.cwd() } = {}) {
  const errs = [];
  const git = (...a) => execFileSync('git', ['-C', repo, ...a], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
  const bp = path.join(dir, 'BASELINE.md');
  if (!existsSync(bp)) return [`${bp} is missing: a spec needs a baseline of the current app before approval is requested`];
  const md = readFileSync(bp, 'utf8');
  const sp = path.join(dir, 'SPEC.md');
  const spec = existsSync(sp) ? readFileSync(sp, 'utf8') : '';

  // (e) the Baseline verified section must exist, and name the render set
  const bv = section(md, 'Baseline verified');
  if (bv === null || !bv.trim()) errs.push('no "## Baseline verified" section: approval cannot be requested until the real current app has been inspected');
  else if (!/render set\s*:\s*\S+/i.test(bv)) errs.push('"Baseline verified" must name the "Render set: <folder or list of screenshots>" taken from the running build');

  // (a) baseline commit
  const sha = (md.match(/^\s*Baseline commit:\s*`?([0-9a-f]{7,40})`?\s*$/im) || [])[1];
  if (!sha) errs.push('no "Baseline commit: <sha>" line: the source revision the baseline renders came from must be recorded');

  // (d) scope: enhancement unless explicitly approved as redesign
  const scope = (md.match(/^\s*Scope:\s*(.+)$/im) || spec.match(/^\s*Scope:\s*(.+)$/im) || [])[1] || '';
  const redesign = /^redesign\b/i.test(scope);
  if (redesign && !/^redesign\s*\(owner approval\s+\S+\)/i.test(scope)) errs.push('"Scope: redesign" needs "(owner approval <message id>)"');
  if (!redesign) {
    const delta = section(md, 'Delta');
    const rows = (delta || '').split('\n').filter((l) => /^\s*\|/.test(l) && !/^\s*\|[\s:|-]+\|?\s*$/.test(l)).slice(1);
    if (delta === null) errs.push('no "## Delta" table: list every change from the current app with its reason (or declare "Scope: redesign (owner approval <id>)")');
    for (const r of rows) {
      const cells = r.split('|').slice(1, -1).map((c) => c.trim());
      if (cells.length < 3 || !cells[cells.length - 1] || /^(tbd|todo|-|n\/a)$/i.test(cells[cells.length - 1])) errs.push(`undeclared change, no justification: ${cells[0] || r.trim()}`);
    }
  }

  // (c) backend trace
  const backend = (md.match(/^\s*Backend:\s*(yes|no)\b/im) || [])[1];
  if (!backend) errs.push('no "Backend: yes|no" line: say whether the journey calls the backend');
  else if (backend.toLowerCase() === 'yes') {
    const trace = section(md, 'Backend trace');
    const traced = [...(trace || '').matchAll(CITE)].length;
    const unv = items(section(md, 'Unverified')).length;
    if (!traced && !unv) errs.push('journey calls the backend but "Backend trace" has no file:line entries and "Unverified" lists nothing: trace the endpoints or list what is unverified');
    if (!traced && unv && /\bverified\b/i.test(spec.split('\n').find((l) => /^\s*status/i.test(l)) || '') && !/unverified/i.test((spec.match(/^\s*status.*$/im) || [''])[0])) errs.push('spec claims verified with an empty backend trace');
  }

  // (b) freshness: sha on ref, and cited files unchanged since
  if (sha) {
    try {
      git('cat-file', '-e', `${sha}^{commit}`);
      git('rev-parse', '--verify', '-q', ref);
    } catch { errs.push(`cannot resolve baseline ${sha} or ref ${ref} in this repo (fetch first)`); return errs; }
    let onRef = true;
    try { git('merge-base', '--is-ancestor', sha, ref); } catch { onRef = false; }
    if (!onRef) errs.push(`baseline ${sha} is not on ${ref}: renders must come from a build whose commit is merged`);
    const cited = [...new Set([...md.matchAll(CITE)].map((m) => m[1]).concat([...md.matchAll(/`((?:web\/src|internal)\/[\w./@-]+\.\w+)`/g)].map((m) => m[1])))];
    if (!cited.length) errs.push('baseline cites no source files (web/src/... or internal/... with file:line): nothing ties the renders to the source');
    else if (onRef) {
      const changed = git('diff', '--name-only', `${sha}..${ref}`, '--', ...cited).split('\n').filter(Boolean);
      if (changed.length) errs.push(`stale baseline: ${changed.length} cited file(s) changed since ${sha} on ${ref}: ${changed.join(', ')}`);
    }
  }
  return errs;
}

if (process.argv[1] && path.resolve(process.argv[1]) === path.resolve(new URL(import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'))) {
  const a = process.argv.slice(2);
  const opt = (n, d) => (a.includes(n) ? a[a.indexOf(n) + 1] : d);
  if (!a[0]) { console.error('usage: node tools/prototypes/spec-check.mjs docs/prototypes/<slug> [--ref origin/develop]'); process.exit(2); }
  let errs;
  try { errs = checkSpec(a[0], { ref: opt('--ref', 'origin/develop'), repo: opt('--repo', process.cwd()) }); } catch (e) { console.error(`ERROR spec-check - ${e.message}`); process.exit(2); }
  if (errs.length) { for (const e of errs) console.log(`REFUSED ${e}`); process.exit(1); }
  console.log(`OK spec-check - ${a[0]}: baseline fresh, trace declared, scope declared`);
}
