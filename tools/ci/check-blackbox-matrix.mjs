// Blackbox collection-matrix check. It WRAPS docs/blackbox/collection-matrix.json (owned by the audit thread, never written here) and keeps
// code from drifting away from it. Six rules, each reported as  R1..R6: ok | FAIL | pending (<why>) | skipped (no relevant change).
//   R1 no literal name lists      R2 state words only in the state package    R3 the matrix moves with the code
//   R4 sentinel test covers every writer                                      R5 a "## Reuse map" in the pull request body
//   R6 every inventory row (COLLECTIONS-STATUS.md) and every matrix row is placed in inventory-crosswalk.json
// Every rule is inert-but-visible ("pending") until the thing it needs exists (matrix, baseline, state words, sentinel test).
//   node tools/ci/check-blackbox-matrix.mjs --base <ref> [--head <ref>] [--pr-body-file <file>]   judge a change (changed files only)
//   node tools/ci/check-blackbox-matrix.mjs --full [--ref <sha>]                                  judge the whole tree (release gate)
//   node tools/ci/check-blackbox-matrix.mjs --full --write-baseline                               arm the R1/R2 ratchets
//   node tools/ci/check-blackbox-matrix.mjs --seed-crosswalk                                      add the missing crosswalk entries (never overwrites)
// Other options: --ref <sha> reads every file at that commit (git cat-file) instead of the working tree; --today YYYY-MM-DD for tests;
// --config <path> (default docs/blackbox/matrix-rules.json).
// Exit 0 = fine, pending or skipped; 1 = a rule failed (printed); 2 = could not run. Docs: docs/blackbox/COLLECTION-MATRIX-CHECK.md.
import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { globMatch } from './fast-scope.mjs';

export const ENFORCE_FROM = '2026-12-18'; // R3 fails from this date (warns before)
export const CONFIG_PATH = 'docs/blackbox/matrix-rules.json';
const REASON = 12;
const WINDOW = 8;

export const DEFAULTS = {
  version: 1, matrix: 'docs/blackbox/collection-matrix.json', nameKeys: ['collection', 'group'],
  lintRoots: ['internal', 'tools/salt'], lintExtensions: ['.go', '.mjs', '.ts'], skipTests: true, allowFiles: [],
  state: { words: [], allowPaths: [] }, triggers: [], sentinel: { test: null, file: null, writers: [] },
  reuseMapRequiredFrom: '2026-12-18', baseline: 'docs/blackbox/matrix-baseline.json', crosswalk: 'docs/blackbox/inventory-crosswalk.json',
};

/** The config with defaults filled in. */
export function normalizeConfig(raw) {
  const c = { ...DEFAULTS, ...(raw || {}) };
  c.state = { ...DEFAULTS.state, ...(c.state || {}) };
  c.sentinel = { ...DEFAULTS.sentinel, ...(c.sentinel || {}) };
  return c;
}

// ---- paths -----------------------------------------------------------------------------------------------------------------------------
const norm = (f) => f.replace(/\\/g, '/');
const escapeRe = (s) => s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

/** Test files and fixtures: never linted (R1 when skipTests, R2 always) and never a trigger. */
export const isTestFile = (f) => /(_test\.go|\.(test|spec)\.(ts|mjs|js))$/.test(f) || /(^|\/)test-[^/]*\.mjs$/.test(f)
  || /(^|\/)(testdata|__tests__|fixtures)\//.test(f);

/** One allow entry: an exact path, a glob (impact.mjs dialect) or a folder prefix. */
export const pathAllowed = (f, spec) => f === spec || globMatch(spec, f) || f.startsWith(spec.endsWith('/') ? spec : `${spec}/`);

/** Triggers are globs; an entry starting with "!" excludes (the config always lists "!**\/*_test.go": a test change cannot move a collection). */
export function isTrigger(f, triggers) {
  const pos = triggers.filter((g) => !g.startsWith('!')), neg = triggers.filter((g) => g.startsWith('!')).map((g) => g.slice(1));
  return pos.some((g) => globMatch(g, f)) && !neg.some((g) => globMatch(g, f));
}

/** Files a lint (R1, R2) looks at: under a lint root, with a lint extension, not the matrix, the config or the baseline. */
export function isLintFile(f, cfg) {
  if (!cfg.lintRoots.some((r) => f.startsWith(r.endsWith('/') ? r : `${r}/`))) return false;
  if (!cfg.lintExtensions.some((e) => f.endsWith(e))) return false;
  return ![cfg.matrix, cfg.baseline, CONFIG_PATH].includes(f);
}

// ---- R1 / R2 scanning ------------------------------------------------------------------------------------------------------------------
const LITERAL = /"((?:[^"\\\n]|\\.)*)"|'((?:[^'\\\n]|\\.)*)'|`([^`\n]*)`/g;
/** The contents of every quoted string literal on one line (double, single or backtick; a backtick string is read within its line only). */
export function stringLiterals(line) {
  const out = [];
  for (const m of line.matchAll(LITERAL)) out.push(m[1] ?? m[2] ?? m[3] ?? '');
  return out;
}

/** Every string value under a key in nameKeys, anywhere in the matrix (the schema is not fixed). */
export function collectNames(matrix, nameKeys) {
  const keys = new Set(nameKeys), names = new Set();
  const walk = (v, key) => {
    if (Array.isArray(v)) { for (const x of v) walk(x, key); return; }
    if (v && typeof v === 'object') { for (const [k, x] of Object.entries(v)) walk(x, k); return; }
    if (typeof v === 'string' && keys.has(key) && v) names.add(v);
  };
  walk(matrix, '');
  return names;
}

/** The names under the key "writers" anywhere in the matrix: strings in a list, the `name` of an object, or the keys of an object. */
export function collectWriters(matrix) {
  const out = new Set();
  const take = (v) => {
    if (typeof v === 'string') out.add(v);
    else if (Array.isArray(v)) v.forEach(take);
    else if (v && typeof v === 'object') { if (typeof v.name === 'string') out.add(v.name); else Object.keys(v).forEach((k) => out.add(k)); }
  };
  const walk = (v) => {
    if (Array.isArray(v)) v.forEach(walk);
    else if (v && typeof v === 'object') for (const [k, x] of Object.entries(v)) { if (k === 'writers') take(x); else walk(x); }
  };
  walk(matrix);
  return out;
}

/**
 * How many literal lists a file holds: 3 or more DISTINCT matrix names as quoted string literals (whole literal = the name) inside a window of
 * 8 consecutive lines. Windows do not overlap: after a hit the scan continues after that window, so a 30-name list counts as a few, not 30.
 */
export function countLiteralLists(text, names) {
  if (!names.size) return 0;
  const hits = [];
  text.split('\n').forEach((line, i) => { for (const s of stringLiterals(line)) if (names.has(s)) hits.push([i, s]); });
  let count = 0, k = 0;
  while (k < hits.length) {
    const seen = new Set(); let j = k;
    while (j < hits.length && hits[j][0] < hits[k][0] + WINDOW) seen.add(hits[j++][1]);
    if (seen.size >= 3) { count++; k = j; } else k++;
  }
  return count;
}

/** How many quoted string literals in a file are exactly one of the state words. */
export function countWordLiterals(text, words) {
  if (!words.size) return 0;
  let n = 0;
  for (const line of text.split('\n')) for (const s of stringLiterals(line)) if (words.has(s)) n++;
  return n;
}

/** counts (file -> n) over the allowance (file -> n; a missing file is 0). Returns one message per file over. */
export function ratchetProblems(counts, allowed) {
  const out = [];
  for (const [file, n] of [...counts].sort(([a], [b]) => (a < b ? -1 : 1))) {
    const cap = Object.hasOwn(allowed || {}, file) ? allowed[file] : 0;
    if (n > cap) out.push(`${file}: ${n} (allowed ${cap})`);
  }
  return out;
}

// ---- R3 / R4 / R5 ----------------------------------------------------------------------------------------------------------------------
const stripComments = (s) => String(s ?? '').replace(/<!--[\s\S]*?-->/g, '').replace(/\r/g, '');

/** The non-empty lines of the "## Reuse map" section (comments removed), or null when there is no such section. */
export function reuseMapSection(body) {
  const lines = stripComments(body).split('\n');
  const start = lines.findIndex((l) => /^##\s+Reuse map\b/i.test(l));
  if (start < 0) return null;
  const rest = lines.slice(start + 1), end = rest.findIndex((l) => /^##\s/.test(l));
  return (end < 0 ? rest : rest.slice(0, end)).map((l) => l.trim()).filter(Boolean);
}

/** R3: trigger files changed, matrix not. Returns problems. */
export function matrixMoveProblems({ changed, matrixPath, triggers, body }) {
  const hit = changed.filter((f) => isTrigger(f, triggers));
  if (!hit.length || changed.includes(matrixPath)) return [];
  const m = /^\s*Matrix\s*:\s*unchanged\s*,\s*(.+)$/im.exec(stripComments(body));
  if (m) return m[1].trim().length >= REASON ? [] : [`"Matrix: unchanged," needs a reason of ${REASON}+ characters.`];
  return [`${shown(hit)} changed but ${matrixPath} did not. Update the matrix row, or add a line "Matrix: unchanged, <reason>" to the pull request body.`];
}

/** R5: the Reuse map in the pull request body, when a trigger file changed. Returns problems. */
export function reuseMapProblems({ changed, triggers, body }) {
  const hit = changed.filter((f) => isTrigger(f, triggers));
  if (!hit.length) return [];
  const text = stripComments(body);
  const none = /^\s*Reuse map\s*:\s*none\s*,\s*(.+)$/im.exec(text);
  if (none) return none[1].trim().length >= REASON ? [] : [`"Reuse map: none," needs a reason of ${REASON}+ characters.`];
  const how = 'Add a "## Reuse map" section (3 to 6 lines: what you reuse, from where) or one line "Reuse map: none, <reason>".';
  const section = reuseMapSection(body);
  if (!section) return [`${shown(hit)} changed but the pull request has no "## Reuse map" section. ${how}`];
  if (section.length < 3 || section.length > 6) return [`The "## Reuse map" section has ${section.length} non-empty line(s); it needs 3 to 6. ${how}`];
  return [];
}

/** R4: the sentinel test file covers the test and every writer; the config lists every writer the matrix lists. Returns problems. */
export function sentinelProblems({ sentinel, fileText, matrixWriters }) {
  const out = [];
  if (!sentinel.file) return [`sentinel.test is "${sentinel.test}" but sentinel.file is not set.`];
  if (fileText == null) return [`sentinel.file ${sentinel.file} does not exist.`];
  if (!fileText.includes(`func ${sentinel.test}(`)) out.push(`${sentinel.file} has no "func ${sentinel.test}(".`);
  const low = fileText.toLowerCase();
  for (const w of sentinel.writers) if (!low.includes(String(w).toLowerCase())) out.push(`${sentinel.file} does not mention the writer "${w}".`);
  const have = new Set(sentinel.writers.map((w) => String(w).toLowerCase()));
  for (const w of matrixWriters) if (!have.has(w.toLowerCase())) out.push(`the matrix lists the writer "${w}" but sentinel.writers (matrix-rules.json) does not.`);
  return out;
}

const sortKeys = (o) => Object.fromEntries(Object.entries(o).sort(([a], [b]) => (a < b ? -1 : 1)));
function shown(files) { return `${files.slice(0, 3).join(', ')}${files.length > 3 ? `, and ${files.length - 3} more` : ''}`; }

// ---- R6 inventory crosswalk ------------------------------------------------------------------------------------------------------------
export const SELECTOR_REASON = 'selector view: a named selection of SQL kinds that the inventory lists as separate SQL rows';

/** The rows of the inventory table: [{ n (string), name (Collection cell), status }] for every line starting "| <digits> |". */
export function parseInventory(text) {
  const rows = [];
  for (const line of String(text ?? '').replace(/\r/g, '').split('\n')) {
    if (!/^\|\s*\d+\s*\|/.test(line)) continue;
    const cells = line.replace(/^\|/, '').split('|').map((c) => c.trim());
    rows.push({ n: String(Number(cells[0])), name: cells[1] ?? '', status: cells[4] ?? '', line });
  }
  return rows;
}

const matrixRows = (matrix) => (Array.isArray(matrix?.rows) ? matrix.rows : []).filter((r) => r && typeof r.id === 'string');

/** Lookup tables token -> Set(matrix ids) over id, collection, group, enabledBy and legacyIds. */
function matrixIndex(matrix) {
  const idx = new Map();
  const put = (k, id) => { if (typeof k === 'string' && k) { if (!idx.has(k)) idx.set(k, new Set()); idx.get(k).add(id); } };
  for (const r of matrixRows(matrix)) {
    for (const k of [r.id, r.collection, r.group, r.enabledBy]) put(k, r.id);
    for (const k of Array.isArray(r.legacyIds) ? r.legacyIds : []) put(k, r.id);
  }
  return idx;
}

/** Tokens of an inventory row: every backticked token and every "(bb:xxx)" token, each as written and with "bb:" stripped. */
export function inventoryTokens(name) {
  const raw = [...name.matchAll(/`([^`]+)`/g)].map((m) => m[1].trim()).concat([...name.matchAll(/\((bb:[^)\s]+)\)/g)].map((m) => m[1]));
  return [...new Set(raw.flatMap((t) => [t, t.replace(/^bb:/, '')]).filter(Boolean))];
}

const entryKind = (e) => (Array.isArray(e?.matrix) && e.matrix.length ? (e.matrix.length > 1 ? 'grouped' : 'mapped')
  : typeof e?.excluded === 'string' ? 'excluded' : e?.unresolved === true ? 'unresolved' : null);

/** R6: judges the crosswalk against the inventory rows and the matrix. Returns { problems, unresolved: [{n,name,status}], summary }. */
export function crosswalkProblems({ crosswalk, inventory, matrix }) {
  const problems = [], rows = inventory, ids = new Set(matrixRows(matrix).map((r) => r.id));
  const entries = crosswalk && typeof crosswalk.entries === 'object' && crosswalk.entries ? crosswalk.entries : {};
  const only = crosswalk && typeof crosswalk.matrixOnly === 'object' && crosswalk.matrixOnly ? crosswalk.matrixOnly : {};
  const byN = new Map(rows.map((r) => [r.n, r]));
  const tally = { mapped: 0, grouped: 0, excluded: 0, unresolved: 0 }, referenced = new Set(), unresolved = [];
  for (const r of rows) if (!Object.hasOwn(entries, r.n)) problems.push(`inventory row ${r.n} (${r.name}) has no entry in the crosswalk.`);
  for (const [k, e] of Object.entries(entries)) {
    if (!byN.has(k)) { problems.push(`entry "${k}" is not an inventory row (stale).`); continue; }
    const kind = entryKind(e);
    if (typeof e?.excluded === 'string' && e.excluded.trim().length < REASON) problems.push(`entry ${k}: the excluded reason needs ${REASON}+ characters.`);
    if (Array.isArray(e?.matrix)) for (const id of e.matrix) { if (ids.has(id)) referenced.add(id); else problems.push(`entry ${k}: matrix id "${id}" does not exist in the matrix.`); }
    if (!kind) { problems.push(`entry ${k} (${byN.get(k).name}) has none of matrix, excluded or unresolved.`); continue; }
    // a matrix list with only unknown ids still counts as mapped; the unknown id is reported above
    tally[kind]++;
    if (kind === 'unresolved') unresolved.push({ n: k, name: byN.get(k).name, status: byN.get(k).status });
  }
  for (const [id, why] of Object.entries(only)) {
    if (!ids.has(id)) problems.push(`matrixOnly id "${id}" does not exist in the matrix.`);
    else if (typeof why !== 'string' || why.trim().length < REASON) problems.push(`matrixOnly "${id}": the reason needs ${REASON}+ characters.`);
  }
  const orphans = [...ids].filter((id) => !referenced.has(id) && !Object.hasOwn(only, id));
  for (const id of orphans) problems.push(`matrix row ${id} is not referenced by any entry and not in matrixOnly. Map an inventory row to it or add it to matrixOnly with a reason.`);
  const allowed = Number.isInteger(crosswalk?.unresolvedAllowed) ? crosswalk.unresolvedAllowed : 0;
  if (tally.unresolved > allowed) problems.push(`${tally.unresolved} unresolved entries, allowed ${allowed} (the ratchet only goes down: resolve rows, never raise unresolvedAllowed).`);
  unresolved.sort((a, b) => Number(a.n) - Number(b.n));
  const matrixOnlyN = [...ids].filter((id) => !referenced.has(id) && Object.hasOwn(only, id)).length;
  const summary = `inventory ${rows.length} = mapped ${tally.mapped} + grouped ${tally.grouped} + excluded ${tally.excluded} + unresolved ${tally.unresolved}; `
    + `matrix ${ids.size} = referenced ${referenced.size} + matrix-only ${matrixOnlyN}`;
  return { problems, unresolved, summary };
}

/** The crosswalk with the missing entries added (existing entries, matrixOnly reasons and unresolvedAllowed are never changed). */
export function seedCrosswalk({ existing, inventoryPath, inventory, matrix }) {
  const idx = matrixIndex(matrix);
  const out = { version: 1, inventory: inventoryPath, unresolvedAllowed: 0, entries: {}, matrixOnly: {}, ...(existing || {}) };
  out.entries = { ...(out.entries || {}) }; out.matrixOnly = { ...(out.matrixOnly || {}) };
  for (const r of inventory) {
    if (Object.hasOwn(out.entries, r.n)) continue;
    const hit = new Set();
    for (const t of inventoryTokens(r.name)) for (const id of idx.get(t) || []) hit.add(id);
    out.entries[r.n] = hit.size ? { name: r.name, matrix: [...hit].sort() } : { name: r.name, unresolved: true };
  }
  const referenced = new Set(Object.values(out.entries).flatMap((e) => (Array.isArray(e?.matrix) ? e.matrix : [])));
  for (const r of matrixRows(matrix)) if (r.kind === 'sqlselector' && !referenced.has(r.id) && !Object.hasOwn(out.matrixOnly, r.id)) out.matrixOnly[r.id] = SELECTOR_REASON;
  if (!existing || !Number.isInteger(existing.unresolvedAllowed)) out.unresolvedAllowed = Object.values(out.entries).filter((e) => entryKind(e) === 'unresolved').length;
  out.entries = Object.fromEntries(Object.entries(out.entries).sort(([a], [b]) => Number(a) - Number(b)));
  out.matrixOnly = sortKeys(out.matrixOnly);
  return { version: out.version, inventory: out.inventory, unresolvedAllowed: out.unresolvedAllowed, entries: out.entries, matrixOnly: out.matrixOnly };
}

// ---- judging ---------------------------------------------------------------------------------------------------------------------------
/** A rule that may only warn before a date: no problems = ok; before `from` = pending (would fail); no body here = pending; else FAIL. */
function judged(problems, { from, today, bodyKnown = true }) {
  if (!problems.length) return { status: 'ok' };
  if (from && today < from) return { status: 'pending', why: `warn-only, fails from ${from}: ${problems[0]}`, details: problems };
  if (!bodyKnown) return { status: 'pending', why: `no pull request body here, CI judges: ${problems[0]}`, details: problems };
  return { status: 'FAIL', details: problems };
}

/** One pass over the files to judge: counts of literal lists (R1) and state-word literals (R2) per file. Each file is read once; idle rules read nothing. */
export function scan({ cfg, reader, changed, lintAll, names, words }) {
  const counts1 = new Map(), counts2 = new Map();
  if (!names.size && !words.size) return { counts1, counts2 };
  const pool = (lintAll || !Array.isArray(changed) ? reader.list() : changed).map(norm).filter((f) => isLintFile(f, cfg));
  // R2 never looks at tests; R1 skips them unless skipTests is false.
  const files = pool.filter((f) => !isTestFile(f) || (cfg.skipTests === false && names.size > 0));
  const texts = reader.readMany(files);
  for (const f of files) {
    const text = texts.get(f); if (text == null) continue;
    const test = isTestFile(f);
    if (names.size && !cfg.allowFiles.some((a) => pathAllowed(f, a))) { const n = countLiteralLists(text, names); if (n) counts1.set(f, n); }
    if (words.size && !test && !cfg.state.allowPaths.some((a) => pathAllowed(f, a))) { const n = countWordLiterals(text, words); if (n) counts2.set(f, n); }
  }
  return { counts1, counts2 };
}

/**
 * All six rules. Pure: files come through `reader` ({ readMany(paths) -> Map(path -> text|null), list() -> every file path }).
 *   changed  array of changed paths (diff mode) or null (whole tree)      body  pull request text, or null when there is none to read
 *   baseline parsed baseline file or null                                lintAll  judge every file, not only changed ones
 * Returns [{ id, name, status, why?, details? }] in R1..R6 order. Each file is read at most once.
 */
export function evaluate({ cfg, reader, changed, body, today, baseline, lintAll }) {
  const res = [];
  const add = (id, name, r) => { res.push({ id, name, ...r }); return r; };
  const read1 = (p) => reader.readMany([p]).get(p) ?? null;
  const matrixText = read1(cfg.matrix);
  let matrix = null;
  if (matrixText != null) { try { matrix = JSON.parse(matrixText); } catch (e) { throw new Error(`${cfg.matrix} is not valid JSON: ${e.message}`); } }
  const names = matrix ? collectNames(matrix, cfg.nameKeys) : new Set();
  const words = new Set(cfg.state.words);
  const inDiff = Array.isArray(changed);
  const relevantChange = !inDiff || changed.some((f) => isTrigger(f, cfg.triggers) || isLintFile(f, cfg) || f === cfg.matrix || f === CONFIG_PATH || f === cfg.sentinel.file);
  const skipped = { status: 'skipped', why: 'no relevant change' };

  // R1 and R2 share one pass over the files, each file read once.
  const r1Armed = names.size > 0, r2Armed = words.size > 0;
  const { counts1, counts2 } = scan({ cfg, reader, changed, lintAll, names, words });
  const total = (m) => [...m.values()].reduce((a, b) => a + b, 0);
  const ratchet = (id, name, pendingWhy, counts, section) => {
    if (pendingWhy) return add(id, name, { status: 'pending', why: pendingWhy });
    if (!baseline) return add(id, name, { status: 'pending', why: `no baseline file ${cfg.baseline}; now ${total(counts)} in ${counts.size} file(s); arm it with --write-baseline` });
    if (inDiff && !lintAll && !changed.some((f) => isLintFile(f, cfg))) return add(id, name, skipped);
    const bad = ratchetProblems(counts, baseline[section]);
    return add(id, name, bad.length ? { status: 'FAIL', details: bad.map((b) => `${b} ${id === 'R1' ? 'literal list(s) of matrix names' : 'state-word literal(s)'}`) } : { status: 'ok' });
  };
  ratchet('R1', 'no literal name lists', !matrix ? `${cfg.matrix} does not exist yet` : !r1Armed ? `the matrix has no values at ${cfg.nameKeys.join(', ')}` : '', counts1, 'R1');
  ratchet('R2', 'state words only in the state package', r2Armed ? '' : 'state.words is empty (Phase 1 item 1 not landed)', counts2, 'R2');

  // R3
  const bodyKnown = body != null;
  if (!matrix) add('R3', 'matrix moves with the code', { status: 'pending', why: `${cfg.matrix} does not exist yet` });
  else if (!inDiff || !changed.some((f) => isTrigger(f, cfg.triggers))) add('R3', 'matrix moves with the code', skipped);
  else add('R3', 'matrix moves with the code', judged(matrixMoveProblems({ changed, matrixPath: cfg.matrix, triggers: cfg.triggers, body }), { from: ENFORCE_FROM, today, bodyKnown }));

  // R4
  if (!cfg.sentinel.test) add('R4', 'sentinel covers every writer', { status: 'pending', why: 'sentinel.test is null (no sentinel test yet)' });
  else if (inDiff && !relevantChange) add('R4', 'sentinel covers every writer', skipped);
  else {
    const fileText = cfg.sentinel.file ? read1(cfg.sentinel.file) : null;
    const p = sentinelProblems({ sentinel: cfg.sentinel, fileText, matrixWriters: matrix ? collectWriters(matrix) : new Set() });
    add('R4', 'sentinel covers every writer', p.length ? { status: 'FAIL', details: p } : { status: 'ok' });
  }

  // R5
  if (!inDiff || !changed.some((f) => isTrigger(f, cfg.triggers))) add('R5', 'reuse map in the pull request', skipped);
  else add('R5', 'reuse map in the pull request', judged(reuseMapProblems({ changed, triggers: cfg.triggers, body }), { from: cfg.reuseMapRequiredFrom, today, bodyKnown }));
  // R6
  const NAME6 = 'inventory crosswalk';
  const cwText = read1(cfg.crosswalk);
  if (cwText == null) add('R6', NAME6, { status: 'pending', why: `${cfg.crosswalk} does not exist yet` });
  else {
    let cw; try { cw = JSON.parse(cwText); } catch (e) { throw new Error(`${cfg.crosswalk} is not valid JSON: ${e.message}`); }
    const invPath = cw.inventory || 'docs/blackbox/COLLECTIONS-STATUS.md';
    if (!matrix) add('R6', NAME6, { status: 'pending', why: `${cfg.matrix} does not exist yet` });
    else if (inDiff && !changed.some((f) => [invPath, cfg.crosswalk, cfg.matrix].includes(f))) add('R6', NAME6, skipped);
    else {
      const invText = read1(invPath);
      if (invText == null) add('R6', NAME6, { status: 'FAIL', details: [`the inventory ${invPath} does not exist.`] });
      else {
        const j = crosswalkProblems({ crosswalk: cw, inventory: parseInventory(invText), matrix });
        const info = [j.summary];
        if (j.unresolved.length) info.push(`unresolved (${j.unresolved.length}):`, ...j.unresolved.map((u) => `  #${u.n} ${u.name} [${u.status}]`));
        add('R6', NAME6, { status: j.problems.length ? 'FAIL' : 'ok', ...(j.problems.length ? { details: j.problems } : {}), info });
      }
    }
  }
  return res;
}

/** The text printed for a result list: one line per rule (details under a FAIL or a warning), then the one-line coverage map. */
export function render(results) {
  const lines = [];
  for (const r of results) {
    lines.push(`${r.id}: ${r.status}${r.why ? ` (${r.why})` : ''}`);
    if (r.status === 'FAIL' || r.status === 'pending') for (const d of r.details || []) lines.push(`  - ${d}`);
    for (const i of r.info || []) lines.push(i.startsWith(' ') ? i : `  ${i}`);
  }
  lines.push(`coverage: ${results.map((r) => `${r.id} ${r.name}=${r.status}`).join(' | ')}`);
  return lines.join('\n');
}

// ---- git -------------------------------------------------------------------------------------------------------------------------------
function git(args, { cwd, input } = {}) {
  const r = spawnSync('git', args, { cwd, input, windowsHide: true, maxBuffer: 1 << 28 });
  if (r.status !== 0) throw new Error(`git ${args.join(' ')} failed: ${String(r.stderr ?? '').trim() || r.error?.message || r.status}`);
  return r.stdout;
}

/** Reads files from the working tree (ref null) or from a commit (one `git cat-file --batch` process for any number of files). */
export function makeReader({ cwd = process.cwd(), ref = null } = {}) {
  return {
    readMany(paths) {
      const out = new Map();
      if (!paths.length) return out;
      if (!ref) {
        for (const p of paths) { const f = path.join(cwd, p); out.set(p, existsSync(f) ? readFileSync(f, 'utf8') : null); }
        return out;
      }
      const buf = git(['cat-file', '--batch'], { cwd, input: paths.map((p) => `${ref}:${p}\n`).join('') });
      let pos = 0;
      for (const p of paths) {
        const nl = buf.indexOf(10, pos);
        const header = buf.toString('utf8', pos, nl).split(' ');
        pos = nl + 1;
        if (header[1] !== 'blob') { out.set(p, null); continue; } // "<spec> missing", or a tree
        const size = Number(header[2]);
        out.set(p, buf.toString('utf8', pos, pos + size));
        pos += size + 1;
      }
      return out;
    },
    list() {
      const raw = ref ? git(['ls-tree', '-r', '--name-only', '-z', ref], { cwd }) : git(['ls-files', '-z', '-c', '-o', '--exclude-standard'], { cwd });
      return raw.toString('utf8').split('\0').filter(Boolean);
    },
  };
}


/** Counts for --write-baseline: the whole tree, same selection as the rules. Returns { R1, R2 } as plain objects. */
export function baselineCounts({ cfg, reader }) {
  const matrixText = reader.readMany([cfg.matrix]).get(cfg.matrix);
  if (matrixText == null) throw new Error(`${cfg.matrix} does not exist yet; arm the ratchets after the matrix lands`);
  const names = collectNames(JSON.parse(matrixText), cfg.nameKeys);
  const { counts1, counts2 } = scan({ cfg, reader, changed: null, lintAll: true, names, words: new Set(cfg.state.words) });
  return { version: 1, R1: sortKeys(Object.fromEntries(counts1)), R2: sortKeys(Object.fromEntries(counts2)) };
}

export function main(argv, { cwd = process.cwd(), out = (s) => console.log(s), err = (s) => console.error(s) } = {}) {
  const arg = (name) => { const i = argv.indexOf(name); return i >= 0 ? argv[i + 1] : undefined; };
  const has = (name) => argv.includes(name);
  const base = arg('--base'), head = arg('--head') ?? 'HEAD', ref = arg('--ref') ?? null;
  const full = has('--full') || !base;
  if (!base && !has('--full') && !ref && !has('--seed-crosswalk')) { err('usage: check-blackbox-matrix.mjs (--base <ref> [--head <ref>] [--pr-body-file <file>] | --full [--ref <sha>] [--write-baseline] | --seed-crosswalk) [--today YYYY-MM-DD]'); return 2; }
  const today = arg('--today') ?? new Date().toISOString().slice(0, 10);
  if (!/^\d{4}-\d{2}-\d{2}$/.test(today)) { err('check-blackbox-matrix: --today must be YYYY-MM-DD'); return 2; }
  try {
    const reader = makeReader({ cwd, ref: ref ?? (full ? null : head) });
    const cfgPath = arg('--config') ?? CONFIG_PATH;
    const cfgText = reader.readMany([cfgPath]).get(cfgPath);
    if (cfgText == null) { out(`blackbox matrix: ${cfgPath} not found${ref ? ` at ${ref}` : ''}; nothing to check.\nR1-R6: pending (no config)`); return 0; }
    let raw; try { raw = JSON.parse(cfgText); } catch (e) { err(`check-blackbox-matrix: ${cfgPath} is not valid JSON: ${e.message}`); return 2; }
    const cfg = normalizeConfig(raw);
    if (has('--write-baseline')) {
      const b = baselineCounts({ cfg, reader: makeReader({ cwd, ref }) });
      mkdirSync(path.dirname(path.join(cwd, cfg.baseline)), { recursive: true });
      writeFileSync(path.join(cwd, cfg.baseline), `${JSON.stringify(b, null, 2)}\n`);
      out(`wrote ${cfg.baseline}: R1 ${Object.keys(b.R1).length} file(s), R2 ${Object.keys(b.R2).length} file(s)`);
      return 0;
    }
    if (has('--seed-crosswalk')) {
      const wd = makeReader({ cwd });
      const matrixText = wd.readMany([cfg.matrix]).get(cfg.matrix);
      if (matrixText == null) { err(`check-blackbox-matrix: ${cfg.matrix} does not exist yet; nothing to seed from`); return 2; }
      const old = wd.readMany([cfg.crosswalk]).get(cfg.crosswalk);
      const existing = old == null ? null : JSON.parse(old);
      const inventoryPath = existing?.inventory ?? 'docs/blackbox/COLLECTIONS-STATUS.md';
      const invText = wd.readMany([inventoryPath]).get(inventoryPath);
      if (invText == null) { err(`check-blackbox-matrix: the inventory ${inventoryPath} does not exist`); return 2; }
      const cw = seedCrosswalk({ existing, inventoryPath, inventory: parseInventory(invText), matrix: JSON.parse(matrixText) });
      mkdirSync(path.dirname(path.join(cwd, cfg.crosswalk)), { recursive: true });
      writeFileSync(path.join(cwd, cfg.crosswalk), `${JSON.stringify(cw, null, 2)}\n`);
      out(`wrote ${cfg.crosswalk}: ${Object.keys(cw.entries).length} entries, ${Object.keys(cw.matrixOnly).length} matrix-only, unresolvedAllowed ${cw.unresolvedAllowed}`);
      return 0;
    }
    let changed = null;
    if (!full) {
      const d = git(['diff', '--name-only', '--no-renames', '-z', `${base}...${head}`], { cwd });
      changed = d.toString('utf8').split('\0').filter(Boolean).map(norm);
    }
    const bodyFile = arg('--pr-body-file');
    const body = bodyFile ? (existsSync(bodyFile) ? readFileSync(bodyFile, 'utf8') : '') : null;
    const bText = reader.readMany([cfg.baseline]).get(cfg.baseline);
    let baseline = null;
    if (bText != null) { try { baseline = JSON.parse(bText); } catch (e) { err(`check-blackbox-matrix: ${cfg.baseline} is not valid JSON: ${e.message}`); return 2; } }
    const results = evaluate({ cfg, reader, changed, body, today, baseline, lintAll: full || !!ref });
    out(render(results));
    return results.some((r) => r.status === 'FAIL') ? 1 : 0;
  } catch (e) { err(`check-blackbox-matrix: ${e.message}`); return 2; }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exitCode = main(process.argv.slice(2));
