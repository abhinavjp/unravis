// "Every button is clicked" gate. Run (from the repo root):  node tools/ci/check-button-coverage.mjs [--list] [--json]
//
// Why: the owner found Blackbox "Fix" and "Set it up" buttons that led to the wrong place (a Servers screen, a drawer hidden behind a
// modal). The UI gate only checked that screens render, not that every button goes somewhere right. This gate makes it impossible to
// ship a control that no test ever clicked.
//
// What it does (static, no browser, no npm install):
//   1. Reads every .svelte file in the directories listed in WATCHED (a constant below: widen it to widen the gate) and lists every
//      control a person can press: <button>, <a href>, <input type=button|submit|reset>, any element with onclick / on:click, any element
//      with role=button|link|menuitem|tab.
//   2. Each control must carry a stable `data-*` hook (data-testid, data-check-fix, data-card-action, data-act, ...). A control with none
//      is "unaddressable": a test cannot name it without guessing at text or CSS classes, so it fails.
//   3. Each hook must be clicked by some Playwright spec under tools/e2e/specs, with a check after the click. Evidence, either:
//        - the hook string appears in a spec, a click (.click( / clickAll( / ...) is within WINDOW lines of it, and an expect( follows
//          that click within WINDOW lines; or
//        - the spec says so on purpose, with a manifest comment:   // covers: data-check-fix, data-testid=bb-place-open
//          (use it where a click-matrix spec loops over a table of hooks and the hook string is not next to the click).
//   4. Known gaps live in tools/ci/button-coverage-allow.json as {hook, reason, backlogId}. The list may only SHRINK:
//      `--check-allow --base <ref>` compares it with the base ref's copy and fails when an entry was added (the label `gate-change`
//      sets BUTTON_GATE_CHANGE=1 and lets it grow once, the same way the completeness baseline works).
//
// Hook ids: `data-testid=bb-place-open` (a fixed value), or the bare attribute name `data-check-fix` (valueless, or the value is computed).
// Unaddressable controls are named `<file>::<tag> <text>` (with `#2`, `#3` for a repeat in the same file); that name is what an allow entry
// holds for them. Adding a hook to the control removes the need for the entry (a stale entry is reported; `--prune-allow` removes it).
//
// Other modes: --seed-allow (write the allow list from today's failures; refuses when an allow list already exists),
// --prune-allow (drop entries that are no longer needed; never adds), --check-allow --base <ref> (the shrink-only rule).
// Docs: docs/ci/THREAD-GATE.md and docs/prototypes/PIPELINE.md, section "Every button is clicked".
import fs from 'node:fs';
import path from 'node:path';
import { spawnSync } from 'node:child_process';
import { fileURLToPath, pathToFileURL } from 'node:url';

/** Directories (or single files) of web/src to scan, relative to web/src. Add a line to widen the gate. */
export const WATCHED = [
  'components/Blackbox',        // a name prefix: components/Blackbox*.svelte
  'components/blackboxCheck/',  // a folder: everything below it
  'components/ConnectionsDrawer.svelte',
  'components/sources/',
  'components/wizard/',
];
export const WEB_SRC = 'web/src';
export const SPEC_DIRS = ['tools/e2e/specs'];
export const ALLOW_FILE = 'tools/ci/button-coverage-allow.json';
/** Lines around a hook mention that count as "next to" the click, and that an expect( must follow the click within. */
export const WINDOW = 12;
/** data-* attributes that describe state or anchor a tour; they do not name a control, so they are not hooks. */
export const NON_HOOK_ATTRS = new Set([
  'data-tone', 'data-state', 'data-status', 'data-kind', 'data-label', 'data-tour', 'data-pending', 'data-locked',
  'data-check-state', 'data-check-scope', 'data-verdict', 'data-word', 'data-today', 'data-tz', 'data-echo',
]);
export const BUTTON_ROLES = new Set(['button', 'link', 'menuitem', 'tab']);
const CLICK_RE = /(?:\.|\b)(?:click|dblclick|tap|clickAll|clickEach|clickHook|clickControl|dispatchEvent)\s*\(/;
const EXPECT_RE = /\bexpect(?:\.\w+)?\s*[(.]/;
const COVERS_RE = /\/\/\s*covers:\s*(.+)$/;

// ---------------------------------------------------------------------------------------------------------------------------------
// Svelte tag scanner: tolerant, dependency-free. Finds every start tag outside <script>, <style> and comments, with its attributes.

function skipExpr(src, i) { // src[i] === '{'; returns the index after the matching '}'
  let depth = 0;
  while (i < src.length) {
    const c = src[i];
    if (c === '"' || c === "'" || c === '`') { i = skipString(src, i); continue; }
    if (c === '/' && src[i + 1] === '/') { while (i < src.length && src[i] !== '\n') i++; continue; }
    if (c === '/' && src[i + 1] === '*') { const e = src.indexOf('*/', i + 2); i = e < 0 ? src.length : e + 2; continue; }
    if (c === '{') depth++;
    else if (c === '}') { depth--; if (depth === 0) return i + 1; }
    i++;
  }
  return i;
}
function skipString(src, i) {
  const q = src[i]; i++;
  while (i < src.length && src[i] !== q) {
    if (src[i] === '\\') i++;
    else if (q === '`' && src[i] === '$' && src[i + 1] === '{') { i = skipExpr(src, i + 1); continue; }
    i++;
  }
  return i + 1;
}

/** Parses one start tag at src[start] === '<'. Returns {name, attrs:[{name,value,raw}], end, selfClosing} or null if it is not a tag. */
function parseTag(src, start) {
  let i = start + 1;
  const nm = /^[A-Za-z][\w.:-]*/.exec(src.slice(i, i + 80));
  if (!nm) return null;
  const name = nm[0]; i += name.length;
  const attrs = [];
  while (i < src.length) {
    while (i < src.length && /\s/.test(src[i])) i++;
    if (src[i] === '>') return { name, attrs, end: i + 1, selfClosing: false };
    if (src[i] === '/' && src[i + 1] === '>') return { name, attrs, end: i + 2, selfClosing: true };
    if (src[i] === '{') { const e = skipExpr(src, i); attrs.push({ name: '...', value: src.slice(i, e), dynamic: true }); i = e; continue; }
    const an = /^[^\s=>/{]+/.exec(src.slice(i, i + 200));
    if (!an) { i++; continue; }
    const aname = an[0]; i += aname.length;
    while (i < src.length && /[ \t]/.test(src[i])) i++;
    if (src[i] !== '=') { attrs.push({ name: aname, value: null, dynamic: false }); continue; }
    i++;
    while (i < src.length && /\s/.test(src[i])) i++;
    let value; let dynamic = false;
    if (src[i] === '"' || src[i] === "'") {
      const q = src[i]; let j = i + 1;
      while (j < src.length && src[j] !== q) { if (src[j] === '{') j = skipExpr(src, j); else j++; }
      value = src.slice(i + 1, j); i = j + 1;
      dynamic = value.includes('{');
    } else if (src[i] === '{') {
      const e = skipExpr(src, i); value = src.slice(i, e); i = e; dynamic = true;
    } else {
      const vm = /^[^\s>]+/.exec(src.slice(i)); value = vm ? vm[0] : ''; i += value.length;
    }
    attrs.push({ name: aname, value, dynamic });
  }
  return null;
}

const lineOf = (src, idx) => { let n = 1; for (let i = 0; i < idx; i++) if (src.charCodeAt(i) === 10) n++; return n; };

/** All start tags of a .svelte source, with the text that follows them up to the next tag start (used for the control's label). */
export function scanTags(src) {
  const tags = [];
  let i = 0;
  while (i < src.length) {
    const c = src[i];
    if (c === '<') {
      if (src.startsWith('<!--', i)) { const e = src.indexOf('-->', i + 4); i = e < 0 ? src.length : e + 3; continue; }
      const raw = /^<(script|style)\b/i.exec(src.slice(i, i + 12));
      if (raw) { const e = src.toLowerCase().indexOf('</' + raw[1].toLowerCase(), i); i = e < 0 ? src.length : e + 2; continue; }
      const t = parseTag(src, i);
      if (t) { tags.push({ ...t, start: i }); i = t.end; continue; }
    } else if (c === '{') {
      // A template expression: skip it whole so a "<" inside {a < b} is not read as a tag.
      i = skipExpr(src, i); continue;
    }
    i++;
  }
  return tags;
}

/** Text of an element: what a person reads. Template expressions are kept as `{expr}`; tags are dropped. */
function innerText(src, tag, closeIndex) {
  const body = src.slice(tag.end, closeIndex);
  return body.replace(/<!--[\s\S]*?-->/g, '').replace(/<[^>]*>/g, ' ').replace(/\{#[^}]*\}|\{\/[^}]*\}|\{:[^}]*\}/g, ' ').replace(/\s+/g, ' ').trim();
}

function closeOf(src, tag) {
  if (tag.selfClosing) return tag.end;
  const re = new RegExp('</' + tag.name.replace(/[.]/g, '\\.') + '\\s*>', 'ig');
  re.lastIndex = tag.end;
  // A nested element of the same name is rare for buttons and links; the first close is the right one for them.
  const m = re.exec(src);
  return m ? m.index : Math.min(src.length, tag.end + 200);
}

const attrOf = (tag, name) => tag.attrs.find((a) => a.name === name);

/** Is this start tag a control a person can press? Returns the reason or ''. */
export function controlKind(tag) {
  const n = tag.name;
  const type = String(attrOf(tag, 'type')?.value || '').toLowerCase();
  const role = String(attrOf(tag, 'role')?.value || '').toLowerCase();
  if (role === 'presentation' || role === 'none') return '';
  if (n === 'button') return 'button';
  if (n === 'a' && attrOf(tag, 'href')) return 'link';
  if (n === 'input' && ['button', 'submit', 'reset'].includes(type)) return 'input';
  if (tag.attrs.some((a) => a.name === 'onclick' || a.name === 'on:click')) return 'onclick';
  if (BUTTON_ROLES.has(role)) return 'role';
  return '';
}

/** The hook of a control: the first data-* attribute that names it (data-testid wins). {id, attr, value}. */
export function hookOf(tag) {
  const cands = tag.attrs.filter((a) => /^data-[a-z0-9-]+$/.test(a.name) && !NON_HOOK_ATTRS.has(a.name));
  if (!cands.length) return null;
  const a = cands.find((x) => x.name === 'data-testid') || cands[0];
  const fixed = a.value !== null && !a.dynamic && a.value !== '';
  return { attr: a.name, value: fixed ? a.value : null, id: fixed ? `${a.name}=${a.value}` : a.name };
}

function labelOf(src, tag, closeIndex) {
  const text = innerText(src, tag, closeIndex);
  if (text) return text.length > 60 ? text.slice(0, 57) + '...' : text;
  for (const k of ['aria-label', 'title', 'alt']) { const a = attrOf(tag, k); if (a && a.value) return a.value.length > 60 ? a.value.slice(0, 57) + '...' : a.value; }
  const h = attrOf(tag, 'onclick') || attrOf(tag, 'on:click') || attrOf(tag, 'href');
  return h && h.value ? h.value.replace(/\s+/g, ' ').slice(0, 40) : '(no text)';
}

// ---------------------------------------------------------------------------------------------------------------------------------
// Enumerate the controls of the watched files.

export function listWatchedFiles(root, watched = WATCHED) {
  const base = path.join(root, WEB_SRC);
  const out = new Set();
  const walk = (dir) => {
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, e.name);
      if (e.isDirectory()) walk(p); else if (e.name.endsWith('.svelte')) out.add(p);
    }
  };
  for (const w of watched) {
    if (w.endsWith('/')) { const d = path.join(base, w); if (fs.existsSync(d)) walk(d); continue; }
    const full = path.join(base, w);
    if (w.endsWith('.svelte')) { if (fs.existsSync(full)) out.add(full); continue; }
    const dir = path.dirname(full); const prefix = path.basename(full);
    if (fs.existsSync(dir)) for (const e of fs.readdirSync(dir)) if (e.startsWith(prefix) && e.endsWith('.svelte')) out.add(path.join(dir, e));
  }
  return [...out].sort().map((p) => path.relative(root, p).split(path.sep).join('/'));
}

/** Pure: the controls of one .svelte source. [{file, line, tag, kind, text, hook, name}] where `name` is the allow-list key for an unaddressable one. */
export function enumerateControlsInSource(file, src) {
  const rel = file.startsWith(WEB_SRC + '/') ? file.slice(WEB_SRC.length + 1) : file;
  const seen = new Map();
  const out = [];
  for (const tag of scanTags(src)) {
    const kind = controlKind(tag);
    if (!kind) continue;
    const close = closeOf(src, tag);
    const text = labelOf(src, tag, close);
    const hook = hookOf(tag);
    let name = null;
    if (!hook) {
      const key = `${rel}::${tag.name} ${text}`;
      const n = (seen.get(key) || 0) + 1; seen.set(key, n);
      name = n === 1 ? key : `${key} #${n}`;
    }
    out.push({ file, line: lineOf(src, tag.start), tag: tag.name, kind, text, hook, name });
  }
  return out;
}

export function enumerateControls(root, watched = WATCHED) {
  return listWatchedFiles(root, watched).flatMap((f) => enumerateControlsInSource(f, fs.readFileSync(path.join(root, f), 'utf8')));
}

// ---------------------------------------------------------------------------------------------------------------------------------
// Spec evidence.

const esc = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/**
 * Does `line` mention the hook? A data-testid hook is named by its value (a whole word; `-` counts as part of a word). Any other fixed-value
 * hook is named as attr="value" (a selector like [data-card-action="fix"]) or attr="${...}", because a bare value such as "fix" is far too
 * common. A bare hook is named by its attribute name.
 */
export function mentionsHook(line, hook) {
  const word = (t) => new RegExp('(?<![\\w-])' + esc(t) + '(?![\\w-])');
  if (hook.value === null) return word(hook.attr).test(line);
  if (hook.attr === 'data-testid') return word(hook.value).test(line);
  const eq = esc(hook.attr) + '\\s*[~|^$*]?=\\s*\\\\?["\']?';
  // [data-card-action="${kind}"] in a template literal names every value of the attribute, so it names this one.
  return new RegExp(eq + esc(hook.value) + '(?![\\w-])').test(line) || new RegExp(eq + '\\$\\{').test(line);
}

/** Pure: given spec sources [{file, text}], decide how a hook is covered. Returns {file, line, how} or null. */
export function coverageOf(hook, specs, window = WINDOW) {
  for (const spec of specs) {
    const lines = spec.text.split(/\r?\n/);
    // 1. A manifest line: // covers: data-check-fix, data-testid=bb-place-open  (data-testid= may be left off)
    for (let i = 0; i < lines.length; i++) {
      const m = COVERS_RE.exec(lines[i]);
      if (!m) continue;
      const names = m[1].split(/[,\s]+/).map((s) => s.trim()).filter(Boolean);
      if (names.includes(hook.id) || (hook.attr === 'data-testid' && names.includes(hook.value))) return { file: spec.file, line: i + 1, how: 'covers manifest' };
    }
    // 2. The hook next to a click, with an expect after the click.
    for (let i = 0; i < lines.length; i++) {
      if (!mentionsHook(lines[i], hook)) continue;
      for (let c = Math.max(0, i - window); c <= Math.min(lines.length - 1, i + window); c++) {
        if (!CLICK_RE.test(lines[c])) continue;
        const after = lines[c].slice(lines[c].search(CLICK_RE));
        if (EXPECT_RE.test(after)) return { file: spec.file, line: i + 1, how: 'click and expect' };
        for (let e = c + 1; e <= Math.min(lines.length - 1, c + window); e++) if (EXPECT_RE.test(lines[e])) return { file: spec.file, line: i + 1, how: 'click and expect' };
      }
    }
  }
  return null;
}

export function loadSpecs(root, dirs = SPEC_DIRS) {
  const out = [];
  const walk = (dir) => {
    if (!fs.existsSync(dir)) return;
    for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
      const p = path.join(dir, e.name);
      if (e.isDirectory()) walk(p);
      else if (/\.spec\.[cm]?[jt]s$/.test(e.name)) out.push({ file: path.relative(root, p).split(path.sep).join('/'), text: fs.readFileSync(p, 'utf8') });
    }
  };
  for (const d of dirs) walk(path.join(root, d));
  return out;
}

// ---------------------------------------------------------------------------------------------------------------------------------
// The allow list.

export function readAllow(text) {
  if (!text) return { entries: [] };
  const j = JSON.parse(text);
  return { ...j, entries: Array.isArray(j.entries) ? j.entries : [] };
}
export function loadAllow(root) {
  try { return readAllow(fs.readFileSync(path.join(root, ALLOW_FILE), 'utf8')); } catch (e) { if (e.code === 'ENOENT') return null; throw e; }
}

/** Allow-list hygiene: every entry needs a hook, a reason and a backlog id; no duplicates. Returns problem strings. */
export function allowProblems(allow, backlogIds = null) {
  const problems = [];
  const seen = new Set();
  for (const [i, e] of allow.entries.entries()) {
    const where = `${ALLOW_FILE} entry ${i + 1}${e && e.hook ? ` (${e.hook})` : ''}`;
    if (!e || typeof e.hook !== 'string' || !e.hook.trim()) { problems.push(`${where}: has no "hook"`); continue; }
    if (typeof e.reason !== 'string' || e.reason.trim().length < 8) problems.push(`${where}: needs a "reason" (why this control has no click test yet)`);
    if (typeof e.backlogId !== 'string' || !/^[A-Z][A-Z0-9]*-[0-9A-Za-z]+$/.test(e.backlogId)) problems.push(`${where}: needs a "backlogId" (the backlog item that closes the gap, for example BBMX-1)`);
    else if (backlogIds && !backlogIds.has(e.backlogId)) problems.push(`${where}: backlogId ${e.backlogId} is not an item in docs/BACKLOG.md`);
    if (seen.has(e.hook)) problems.push(`${where}: listed twice`);
    seen.add(e.hook);
  }
  return problems;
}

/** The shrink-only rule. Entries in `now` that are not in `before` (by hook) are growth. Pure. */
export function allowGrowth(before, now) {
  const had = new Set(before.entries.map((e) => e.hook));
  return now.entries.filter((e) => !had.has(e.hook)).map((e) => e.hook);
}

// ---------------------------------------------------------------------------------------------------------------------------------
// The check.

/**
 * Pure. controls: from enumerateControlsInSource. specs: [{file,text}]. allow: {entries}.
 * Returns {failures:[{file,line,text,hook,problem}], stale:[hook], covered, allowed, controls, hooks}.
 */
export function checkCoverage(controls, specs, allow, window = WINDOW) {
  const allowed = new Map(allow.entries.map((e) => [e.hook, e]));
  const failures = [];
  const used = new Set();
  const hookState = new Map(); // hook id -> {hook, evidence}
  let covered = 0;
  for (const c of controls) {
    if (!c.hook) {
      if (allowed.has(c.name)) { used.add(c.name); continue; }
      failures.push({ file: c.file, line: c.line, text: c.text, hook: c.name, problem: `unaddressable: this ${c.tag} has no data-* hook, so no test can name it. Add one (data-testid="...") and click it in a spec` });
      continue;
    }
    if (!hookState.has(c.hook.id)) hookState.set(c.hook.id, { hook: c.hook, evidence: coverageOf(c.hook, specs, window) });
    const st = hookState.get(c.hook.id);
    if (st.evidence) { covered++; continue; }
    if (allowed.has(c.hook.id)) { used.add(c.hook.id); continue; }
    failures.push({ file: c.file, line: c.line, text: c.text, hook: c.hook.id, problem: `no test clicks it: no spec under ${SPEC_DIRS.join(', ')} has "${c.hook.value ?? c.hook.attr}" next to a .click( with an expect( after it. Click it and assert the destination, or write "// covers: ${c.hook.id}" in the spec that does` });
  }
  // An allowed entry whose control is now covered or gone is stale (it should be removed: the list may only shrink).
  const stale = allow.entries.map((e) => e.hook).filter((h) => !used.has(h));
  return { failures, stale, covered, allowed: used.size, controls: controls.length, hooks: hookState.size };
}

/** Manifest hooks that name nothing in the code any more (a renamed hook would otherwise keep "covering" for free). */
export function staleManifest(controls, specs) {
  const ids = new Set(controls.filter((c) => c.hook).map((c) => c.hook.id));
  const values = new Set(controls.filter((c) => c.hook && c.hook.value !== null).map((c) => c.hook.value));
  const out = [];
  for (const s of specs) {
    s.text.split(/\r?\n/).forEach((line, i) => {
      const m = COVERS_RE.exec(line);
      if (!m) return;
      for (const n of m[1].split(/[,\s]+/).map((x) => x.trim()).filter(Boolean)) if (!ids.has(n) && !values.has(n) && /^data-/.test(n)) out.push(`${s.file}:${i + 1}: covers "${n}", but no watched control has that hook`);
    });
  }
  return out;
}

function backlogIdsOf(root) {
  try {
    const text = fs.readFileSync(path.join(root, 'docs', 'BACKLOG.md'), 'utf8');
    return new Set([...text.matchAll(/^\s*- \[[ xX~]\] \*{0,2}([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+?)\*{0,2}(?=[\s:.)]|$)/gm)].map((m) => m[1]));
  } catch { return null; }
}

function git(root, args) { return spawnSync('git', args, { windowsHide: true, cwd: root, encoding: 'utf8' }); }

function seedEntries(failures) {
  const first = new Map();
  for (const f of failures) if (!first.has(f.hook)) first.set(f.hook, f); // a hook shared by several controls is one entry
  return [...first.values()].map((f) => ({
    hook: f.hook,
    reason: f.problem.startsWith('unaddressable')
      ? 'No data-* hook yet and no click test (listed when the gate landed; add a hook and a click test, then delete this entry)'
      : 'Has a hook but no click-and-expect test yet (listed when the gate landed; click it in a spec, then delete this entry)',
    backlogId: 'BBMX-1',
  }));
}

function writeAllow(root, entries) {
  fs.writeFileSync(path.join(root, ALLOW_FILE), JSON.stringify({
    schema: 1,
    note: 'Known gaps in tools/ci/check-button-coverage.mjs. This list may only shrink: CI compares it with the base branch. Add a hook and a click test, then delete the entry.',
    entries,
  }, null, 2) + '\n');
}

export function main(argv, root) {
  const has = (f) => argv.includes(f);
  const arg = (f) => { const i = argv.indexOf(f); return i >= 0 ? argv[i + 1] : undefined; };
  const controls = enumerateControls(root);
  const specs = loadSpecs(root);
  const allowOnDisk = loadAllow(root);
  const allow = allowOnDisk || { entries: [] };

  if (has('--list')) {
    for (const c of controls) console.log(`${c.file}:${c.line}\t${c.kind}\t${c.hook ? c.hook.id : '(no hook)'}\t${c.text}`);
    console.log(`${controls.length} controls, ${controls.filter((c) => c.hook).length} with a hook`);
    return 0;
  }

  if (has('--check-allow')) {
    const base = arg('--base');
    if (!base) { console.error('--check-allow needs --base <ref>'); return 2; }
    const r = git(root, ['show', `${base}:${ALLOW_FILE}`]);
    // No allow list on the base yet: this change introduces the gate and seeds the list once.
    if (r.status !== 0) { console.log(`button coverage: no ${ALLOW_FILE} on ${base}; the first list is accepted`); return 0; }
    const grown = allowGrowth(readAllow(r.stdout), allow);
    if (grown.length && process.env.BUTTON_GATE_CHANGE !== '1') {
      for (const h of grown) console.error(`${ALLOW_FILE}: "${h}" was added to the allow list. The list may only shrink: add a hook and a click test instead, or get a gate-change approval (label gate-change)`);
      return 1;
    }
    console.log(`button coverage: allow list has ${allow.entries.length} entries; ${grown.length ? 'growth allowed by gate-change' : 'none added since ' + base}`);
    return 0;
  }

  const result = checkCoverage(controls, specs, allow);

  if (has('--seed-allow')) {
    if (allowOnDisk) { console.error(`${ALLOW_FILE} already exists. Seeding is for the first run only; the list may only shrink.`); return 1; }
    writeAllow(root, seedEntries(result.failures));
    const n = seedEntries(result.failures).length; console.log(`wrote ${n} entries to ${ALLOW_FILE}`);
    return 0;
  }
  if (has('--prune-allow')) {
    const keep = allow.entries.filter((e) => !result.stale.includes(e.hook));
    writeAllow(root, keep);
    console.log(`removed ${allow.entries.length - keep.length} stale entries; ${keep.length} left in ${ALLOW_FILE}`);
    return 0;
  }

  const problems = [...allowProblems(allow, backlogIdsOf(root)), ...staleManifest(controls, specs)];
  if (has('--json')) { console.log(JSON.stringify({ ...result, problems }, null, 2)); return result.failures.length || problems.length ? 1 : 0; }

  for (const s of result.stale) console.warn(`note: allow entry "${s}" is no longer needed (covered or gone). Remove it: node tools/ci/check-button-coverage.mjs --prune-allow`);
  for (const f of result.failures) console.error(`${f.file}:${f.line}: [${f.text}] ${f.hook}\n    ${f.problem}`);
  for (const p of problems) console.error(p);
  if (result.failures.length || problems.length) {
    console.error(`\nbutton coverage FAILED: ${result.failures.length} control(s) with no click test, ${problems.length} list problem(s). ${result.controls} controls checked in ${listWatchedFiles(root).length} files, ${result.covered} covered, ${result.allowed} allowed. Every button must be clicked by a test: docs/ci/THREAD-GATE.md, "Every button is clicked".`);
    return 1;
  }
  console.log(`button coverage ok: ${result.controls} controls, ${result.covered} clicked by a spec, ${result.allowed} on the allow list${result.stale.length ? `, ${result.stale.length} stale allow entries to remove` : ''}`);
  return 0;
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');
  process.exit(main(process.argv.slice(2), root));
}
