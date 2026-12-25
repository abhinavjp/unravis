#!/usr/bin/env node
// Step 14 evidence gate: refuses to let an ENHANCEMENT prototype be presented for approval on stale or thin evidence.
// Usage: node tools/prototypes/spec-check.mjs docs/prototypes/<slug> [--ref origin/develop] [--repo <dir>]
// Reads <slug>/BASELINE.md (and SPEC.md for the status line). Exit 0 = ok, 1 = refused (reasons printed), 2 = tooling error.
import { readFileSync, existsSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { readdirSync } from 'node:fs';

const section = (md, name) => {
  const m = md.match(new RegExp(`^##\\s+${name}\\b[^\\n]*\\n([\\s\\S]*?)(?=^##\\s|(?![\\s\\S]))`, 'im'));
  return m ? m[1] : null;
};
const items = (body) => (body || '').split('\n').map((l) => l.trim()).filter((l) => /^([-*]|\d+\.)\s+\S/.test(l) && !/^[-*]\s*(none|n\/a)\.?$/i.test(l));
const CITE = /((?:web\/src|internal|cmd|tools|src)\/[\w./@-]+?\.\w+):(\d+)/g;

function checkBaseline(dir, { ref = 'origin/develop', repo = process.cwd() } = {}) {
  const errs = [];
  const git = (...a) => execFileSync('git', ['-C', repo, ...a], { windowsHide: true, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }).trim();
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

const SIZES = ['1920x1080', '1536x864', '1366x768', '1280x720'];
const THEMES = ['dark', 'light'];
const ROUNDS = [['review-round-1-first-time.md', /first[- ]time/i], ['review-round-2-adversarial.md', /adversarial/i], ['review-round-3-polish-accessibility.md', /(polish|accessib)/i]];
const hashOf = (f) => createHash('sha256').update(readFileSync(f, 'utf8').replace(/\r\n/g, '\n')).digest('hex');
const listItems = (body) => (body || '').split('\n').map((l) => l.trim()).filter((l) => /^([-*]|\d+\.)\s+\S/.test(l));
const stateList = (specMd) => listItems(section(specMd, 'States')).map((l) => l.replace(/^([-*]|\d+\.)\s+/, '').replace(/[*`]/g, '').replace(/\s+[-:\u2013\u2014]\s.*$/, '').trim());

// UX and responsiveness evidence (PIPELINE.md Step 8/14, owner 2026-12-21): a prototype cannot be presented without it.
export function checkUx(dir) {
  const errs = [];
  const sp = path.join(dir, 'SPEC.md');
  if (!existsSync(sp)) return [`${sp} is missing: UX evidence is checked against the states listed in SPEC.md`];
  const spec = readFileSync(sp, 'utf8');
  const htmlName = (spec.match(/^\s*HTML:\s*`?([^\s`]+\.html)`?\s*$/im) || [])[1] || readdirSync(dir).find((f) => /\.html$/i.test(f));
  const htmlPath = htmlName && path.join(dir, htmlName);
  if (!htmlPath || !existsSync(htmlPath)) return [`no prototype HTML found in ${dir} (add "HTML: <file>.html" to SPEC.md)`];
  const hash = hashOf(htmlPath);
  const states = stateList(spec);
  if (!states.length) errs.push('SPEC.md has no "## States" list: every state of the prototype must be listed, one bullet each');
  const ev = path.join(dir, 'evidence');
  const stale = (what, h) => { if (h !== hash) errs.push(`stale evidence: ${what} was recorded for a different version of ${htmlName}; re-run it after the last change`); };

  // (1) viewport matrix
  const vp = path.join(ev, 'viewports.json');
  if (!existsSync(vp)) errs.push(`missing evidence/viewports.json: run "node tools/prototypes/viewport-run.mjs ${htmlName} --steps <steps.mjs>" (all states x ${SIZES.join(', ')} x dark and light)`);
  else {
    let j; try { j = JSON.parse(readFileSync(vp, 'utf8')); } catch { j = null; }
    if (!j || !Array.isArray(j.results)) errs.push('evidence/viewports.json is not valid (no results list)');
    else {
      stale('viewports.json', j.htmlSha256);
      const got = new Map(j.results.map((r) => [`${r.state}|${r.width}x${r.height}|${r.theme}`, r]));
      const bad = [];
      for (const s of states) for (const z of SIZES) for (const t of THEMES) {
        const r = got.get(`${s}|${z}|${t}`); const at = `state "${s}" at ${z} ${t}`;
        if (!r) { bad.push(`${at}: not run`); continue; }
        if (r.error) bad.push(`${at}: run error ${r.error}`);
        if (r.unrun) bad.push(`${at}: no step script drives this state`);
        if (r.pageScrollX) bad.push(`${at}: page scrolls sideways`);
        if (r.nestedScrollCount > 1) bad.push(`${at}: ${r.nestedScrollCount} nested scroll areas (${(r.nestedScroll || []).join(', ')}); at most one contained scroll`);
        if ((r.clipped || []).length) bad.push(`${at}: clipped or overflowing: ${r.clipped.join(', ')}`);
        if (!r.primaryFound) bad.push(`${at}: no primary action marked (data-primary or .primary)`);
        else if (!r.primaryVisible) bad.push(`${at}: primary action is not visible without scrolling`);
        if (r.navFound && r.navVisible === false) bad.push(`${at}: navigation is not visible without scrolling`);
        if (r.focusVisible !== true) bad.push(`${at}: no visible focus ring on the first tab stop`);
        if (r.contrastFailures > 0) bad.push(`${at}: ${r.contrastFailures} text contrast failure(s) below AA (${(r.contrastSamples || []).join(', ')})`);
        if (r.consoleErrors > 0) bad.push(`${at}: ${r.consoleErrors} console error(s)`);
        if (r.expandedPrimaryVisible === false) bad.push(`${at}: primary action leaves the view after an expand`);
        if (r.layoutShiftPx > 80) bad.push(`${at}: layout jumps ${r.layoutShiftPx}px on expand/collapse`);
      }
      if (bad.length) errs.push(`viewport matrix failed (${bad.length}): ${bad.slice(0, 6).join('; ')}${bad.length > 6 ? '; ...' : ''}`);
    }
  }

  // (2) keyboard run
  const kp = path.join(ev, 'keyboard.json');
  if (!existsSync(kp)) errs.push('missing evidence/keyboard.json (tab order and focus return): written by viewport-run.mjs');
  else {
    let k; try { k = JSON.parse(readFileSync(kp, 'utf8')); } catch { k = null; }
    if (!k || !Array.isArray(k.tabOrder) || !k.tabOrder.length) errs.push('evidence/keyboard.json has an empty tab order: nothing can be reached by keyboard');
    else {
      stale('keyboard.json', k.htmlSha256);
      for (const f of (k.focusReturn || []).filter((x) => !x.returned)) errs.push(`focus does not return to "${f.opener}" after its dialog closes`);
    }
  }

  // (3) three distinct review rounds
  for (const [file, kind] of ROUNDS) {
    const rp = path.join(ev, file);
    if (!existsSync(rp)) { errs.push(`missing evidence/${file}: three distinct review rounds are required (first-time user, adversarial, polish and accessibility)`); continue; }
    const md = readFileSync(rp, 'utf8'); const head = md.split('\n').slice(0, 14).join('\n');
    const field = (n) => (head.match(new RegExp(`^\\s*${n}\\s*:\\s*(.+)$`, 'im')) || [])[1]?.trim();
    const reviewer = field('Reviewer'), date = field('Date'), count = field('Findings'), status = field('Status'), h = field('html-sha256');
    if (!reviewer || !kind.test(reviewer)) errs.push(`${file}: header needs "Reviewer: <type>" matching this round`);
    if (!date || !/^\d{4}-\d{2}-\d{2}/.test(date)) errs.push(`${file}: header needs "Date: YYYY-MM-DD"`);
    if (count === undefined || !/^\d+$/.test(count)) errs.push(`${file}: header needs "Findings: <number>"`);
    if (!status || !/^(all fixed|open items)\b/i.test(status)) errs.push(`${file}: header needs "Status: all fixed" or "Status: open items"`);
    if (!h) errs.push(`${file}: header needs "html-sha256: <hash of the reviewed HTML>"`); else stale(file, h.toLowerCase());
    const boxes = md.split('\n').filter((l) => /^\s*[-*]\s+\[[ xX]\]/.test(l));
    if (/^\d+$/.test(count || '') && Number(count) !== boxes.length) errs.push(`${file}: header says ${count} findings but ${boxes.length} checklist lines ("- [x] ..." or "- [ ] ...") are listed`);
    const open = boxes.filter((l) => /\[ \]/.test(l));
    const unaccepted = open.filter((l) => !/accepted residual\s*:\s*\S{8,}/i.test(l));
    if (unaccepted.length) errs.push(`${file}: ${unaccepted.length} open review item(s) remain (fix them, or list as "Accepted residual: <reason>"): ${unaccepted[0].trim().slice(0, 80)}`);
    else if (/^all fixed/i.test(status || '') && open.length) errs.push(`${file}: says "all fixed" but ${open.length} item(s) are open`);
  }

  // (4) Simulated vs Verified, Acceptance tests
  const sv = section(spec, 'Simulated vs Verified');
  if (sv === null || sv.replace(/\s+/g, ' ').trim().length < 20) errs.push('SPEC.md needs a non-empty "## Simulated vs Verified" section: say what is real and what is only simulated in the prototype');
  const at = section(spec, 'Acceptance tests');
  const lines = listItems(at);
  if (at === null || !lines.length) errs.push('SPEC.md needs "## Acceptance tests" with one line per state');
  else for (const s of states) if (!lines.some((l) => l.toLowerCase().includes(s.toLowerCase()))) errs.push(`Acceptance tests has no line for state "${s}"`);

  // (5) before/after when an existing screen changes
  if (/^\s*Changes existing screen:\s*yes\b/im.test(spec)) {
    const ba = path.join(dir, 'BEFORE-AFTER.md');
    if (!existsSync(ba) || readFileSync(ba, 'utf8').trim().length < 40) errs.push('SPEC.md says it changes an existing screen: BEFORE-AFTER.md (before and after evidence per changed screen) is missing or empty');
  }
  return errs;
}

export function checkSpec(dir, opts = {}) { return [...checkBaseline(dir, opts), ...checkUx(dir)]; }

if (process.argv[1] && path.resolve(process.argv[1]) === path.resolve(new URL(import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1'))) {
  const a = process.argv.slice(2);
  const opt = (n, d) => (a.includes(n) ? a[a.indexOf(n) + 1] : d);
  if (!a[0]) { console.error('usage: node tools/prototypes/spec-check.mjs docs/prototypes/<slug> [--ref origin/develop]'); process.exit(2); }
  let errs;
  try { errs = checkSpec(a[0], { ref: opt('--ref', 'origin/develop'), repo: opt('--repo', process.cwd()) }); } catch (e) { console.error(`ERROR spec-check - ${e.message}`); process.exit(2); }
  if (errs.length) { for (const e of errs) console.log(`REFUSED ${e}`); process.exit(1); }
  console.log(`OK spec-check - ${a[0]}: baseline fresh, trace declared, scope declared, UX evidence complete`);
}
