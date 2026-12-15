// Blackbox expectations check: a collection with a missing integration is found even when no code or test names the gap.
// docs/blackbox/collection-expectations.json (hand-written) says, per class of collection, which doors must read it and how each of the nine
// lifecycle stages is answered. This check compares that to docs/blackbox/collection-matrix.json (generated from the code registries).
//   X1 every matrix row belongs to a class          (a new collection with no class fails: someone must say what it needs)
//   X2 every class answers all nine stages           (yes | not_applicable | withheld need a reason; gap needs a backlog id that exists)
//   X3 a computed stage holds on the rows            (collection = implemented; recording and storage = persisted somewhere)
//   X4 every expected door reads every row of the class, or the row says why not (withheld / not_applicable with a reason), or the cell is a
//      KNOWN gap in docs/blackbox/expectations-baseline.json. A cell that is neither fails, named "collection:door". A baseline entry whose gap
//      has closed is reported (lower the baseline with --write-baseline); the baseline never grows by itself.
// Impact-based: with --base it judges only when a Blackbox / ops / MCP / Code Mode / coverage / Salt file, the matrix or the expectations changed
// (the trigger globs of docs/blackbox/matrix-rules.json are reused, not copied). Nothing uses the network and it reads three small files.
//   node tools/ci/check-blackbox-expectations.mjs --base <ref> [--head <ref>]      judge a change (skipped when nothing relevant changed)
//   node tools/ci/check-blackbox-expectations.mjs --full [--ref <sha>]             judge the whole tree (release gate)
//   node tools/ci/check-blackbox-expectations.mjs --full --write-baseline          record today's door gaps as the known ones (only ever to lower)
// Exit 0 = ok or skipped, 1 = a rule failed (printed), 2 = could not run. Docs: docs/blackbox/COLLECTION-EXPECTATIONS.md.
import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { CONFIG_PATH, isTrigger, normalizeConfig } from './check-blackbox-matrix.mjs';

export const EXPECTATIONS_PATH = 'docs/blackbox/collection-expectations.json';
export const BASELINE_PATH = 'docs/blackbox/expectations-baseline.json';
export const BACKLOG_PATH = 'docs/BACKLOG.md';
export const STAGES = ['collection', 'configuration', 'recording', 'storage', 'retrieval', 'visualization', 'investigation', 'diagnosis', 'recovery'];
export const DOORS = ['chart', 'mcp', 'codemode', 'cli', 'opsReader', 'coverage', 'salt'];
const STAGE_STATES = ['yes', 'not_applicable', 'withheld', 'gap'];
const REASON = 12;
const reasonOk = (r) => typeof r === 'string' && r.trim().length >= REASON && /[A-Za-z]{3}/.test(r);
const BL = /^BL-(?:[A-Z]+-)?\d+[a-z]?$/;

/** The class a row belongs to: the first class whose match lists the row's id, or lists its kind. */
export function classOf(row, classes) {
  return classes.find((c) => {
    const m = c.match || {};
    if (Array.isArray(m.ids) && m.ids.includes(row.id)) return true;
    if (Array.isArray(m.kinds) && m.kinds.includes(row.kind)) return true;
    return false;
  }) || null;
}

/** X2: problems with the way one class answers the nine stages. */
export function stageProblems(cls, backlogText) {
  const out = [];
  const stages = cls.stages || {};
  for (const s of STAGES) {
    const a = stages[s];
    if (!a || typeof a !== 'object') { out.push(`class ${cls.id}: stage "${s}" is not answered`); continue; }
    if (!STAGE_STATES.includes(a.state)) { out.push(`class ${cls.id}: stage "${s}" has state "${a.state}" (use ${STAGE_STATES.join(', ')})`); continue; }
    if (a.state !== 'yes' && a.state !== 'gap' && !reasonOk(a.reason)) out.push(`class ${cls.id}: stage "${s}" is ${a.state} and needs a reason of ${REASON}+ characters`);
    if (a.state === 'gap') {
      if (!BL.test(String(a.backlog || ''))) out.push(`class ${cls.id}: stage "${s}" is a gap and needs "backlog": "BL-nnn" (the item that closes it)`);
      else if (!backlogText) out.push(`class ${cls.id}: ${BACKLOG_PATH} could not be read, so the backlog item of stage "${s}" cannot be checked`);
      else if (!backlogText.includes(`**${a.backlog}**`)) out.push(`class ${cls.id}: stage "${s}" names ${a.backlog}, which is not in ${BACKLOG_PATH}`);
    }
  }
  const ne = cls.notExpected || {};
  for (const d of DOORS) {
    const expected = (cls.doors || []).includes(d);
    if (!expected && !reasonOk(ne[d])) out.push(`class ${cls.id}: door "${d}" is neither expected nor in notExpected with a reason of ${REASON}+ characters`);
    if (expected && ne[d]) out.push(`class ${cls.id}: door "${d}" is both expected and in notExpected`);
  }
  for (const k of Object.keys(stages)) if (!STAGES.includes(k)) out.push(`class ${cls.id}: "${k}" is not a lifecycle stage`);
  return out;
}

/** X3: the stages the matrix can prove, checked on every row of the class. */
export function computedStageProblems(cls, rows) {
  const out = [];
  const st = (n) => (cls.stages || {})[n]?.state;
  for (const r of rows) {
    if (st('collection') === 'yes' && r.implemented !== true) out.push(`${r.id}: class ${cls.id} says collection = yes, the matrix says it is not implemented`);
    if (st('configuration') === 'yes' && (r.kind === 'group' || r.kind === 'catalogue') && !r.enabledBy) out.push(`${r.id}: class ${cls.id} says configuration = yes, the matrix names no collector setting for it (enabledBy)`);
    if ((st('recording') === 'yes' || st('storage') === 'yes') && !r.persisted && r.kind !== 'sqlselector') out.push(`${r.id}: class ${cls.id} says recording/storage = yes, the matrix says nothing persists it`);
  }
  return out;
}

/** The cells of one row that do not read: door -> why. A door that says withheld / not_applicable with a reason of 12+ characters is answered. */
export function doorGaps(row, cls) {
  const out = [];
  const expected = cls.doors || [];
  for (const d of expected) {
    const cell = (row.doors || {})[d];
    if (!cell) { out.push(`${row.id}:${d}`); continue; }
    if (cell.state === 'yes') continue;
    if ((cell.state === 'withheld' || cell.state === 'not_applicable') && reasonOk(cell.reason)) continue;
    out.push(`${row.id}:${d}`);
  }
  return out;
}

/** The whole judgment. expect/matrix/baseline are parsed JSON (baseline may be null), backlogText the text of docs/BACKLOG.md or ''. */
export function evaluate({ expect, matrix, baseline, backlogText, baseBaseline = null }) {
  const problems = [], notes = [];
  const classes = Array.isArray(expect?.classes) ? expect.classes : [];
  if (!Array.isArray(matrix?.rows) || !matrix.rows.length) problems.push('the matrix has no rows (an empty or malformed matrix proves nothing)');
  const rows = Array.isArray(matrix?.rows) ? matrix.rows : [];
  if (!classes.length) problems.push('the expectations file has no classes');
  const seenIds = new Set();
  for (const c of classes) {
    if (!c.id || seenIds.has(c.id)) problems.push(`class id "${c.id}" is missing or repeated`);
    seenIds.add(c.id);
    for (const d of c.doors || []) if (!DOORS.includes(d)) problems.push(`class ${c.id}: "${d}" is not a door (${DOORS.join(', ')})`);
    problems.push(...stageProblems(c, backlogText));
  }
  const byClass = new Map(classes.map((c) => [c.id, []]));
  const gaps = [];
  for (const r of rows) {
    const c = classOf(r, classes);
    if (!c) { problems.push(`${r.id}: no class in ${EXPECTATIONS_PATH} covers this collection (add it to a class, or make a class: say which doors and stages it needs)`); continue; }
    byClass.get(c.id).push(r);
    gaps.push(...doorGaps(r, c));
  }
  const rowIds = new Set(rows.map((r) => r.id));
  for (const c of classes) for (const id of c.match?.ids || []) if (!rowIds.has(id)) problems.push(`class ${c.id}: expects ${id}, the matrix has no such collection (removed? then remove it from the class on purpose, in this change)`);
  for (const c of classes) problems.push(...computedStageProblems(c, byClass.get(c.id) || []));
  const known = new Set(Array.isArray(baseline?.doorGaps) ? baseline.doorGaps : []);
  const fresh = gaps.filter((g) => !known.has(g));
  if (!baseline) notes.push(`no ${BASELINE_PATH}: every door gap counts as new (arm it with --write-baseline once the gaps are accepted as known)`);
  for (const g of fresh) problems.push(`door gap ${g}: the class expects this door to read the collection and the matrix says it does not (fix it, or give the row a withheld / not_applicable reason)`);
  if (baseBaseline) {
    const was = new Set(baseBaseline.doorGaps || []);
    const grown = [...known].filter((g) => !was.has(g));
    if (grown.length) problems.push(`the baseline grew by ${grown.length} entry(ies) (${grown.slice(0, 3).join(', ')}): known gaps may only be removed, a new gap is fixed or given a reason on its row`);
  }
  const closed = [...known].filter((g) => !gaps.includes(g));
  if (closed.length) notes.push(`${closed.length} known gap(s) closed, lower the baseline with --write-baseline: ${closed.slice(0, 5).join(', ')}${closed.length > 5 ? ', ...' : ''}`);
  return { problems, notes, gaps: [...new Set(gaps)].sort(), rows: rows.length, classes: classes.length, known: known.size };
}

// ---- files -----------------------------------------------------------------------------------------------------------------------------
function git(args, cwd) {
  const r = spawnSync('git', args, { cwd, encoding: 'utf8', windowsHide: true, maxBuffer: 64 * 1024 * 1024 });
  if (r.status !== 0) throw new Error(`git ${args.join(' ')} failed: ${r.stderr}`);
  return r.stdout;
}
/** A reader of repo files: from the working tree, or at a commit through git when ref is given. null when the file is absent. */
export function makeReader({ cwd = process.cwd(), ref = null } = {}) {
  return (rel) => {
    if (ref) { const r = spawnSync('git', ['show', `${ref}:${rel}`], { cwd, encoding: 'utf8', windowsHide: true, maxBuffer: 64 * 1024 * 1024 }); return r.status === 0 ? r.stdout : null; }
    const p = path.join(cwd, rel);
    return existsSync(p) ? readFileSync(p, 'utf8') : null;
  };
}
const parse = (text, what) => { try { return JSON.parse(text); } catch (e) { throw new Error(`${what} is not valid JSON: ${e.message}`); } };

export function render(res, skipped) {
  if (skipped) return `X: skipped (${skipped})`;
  const lines = [];
  lines.push(`X: ${res.problems.length ? 'FAIL' : 'ok'} (${res.rows} collection(s), ${res.classes} class(es), ${res.gaps.length} door gap(s), ${res.known} known)`);
  for (const p of res.problems) lines.push(`  - ${p}`);
  for (const n of res.notes) lines.push(`  note: ${n}`);
  return lines.join('\n');
}

export function main(argv, { cwd = process.cwd(), out = (s) => console.log(s), err = (s) => console.error(s) } = {}) {
  const opt = (n) => { const i = argv.indexOf(n); return i < 0 ? '' : argv[i + 1]; };
  const full = argv.includes('--full'), base = opt('--base'), ref = opt('--ref') || null, head = opt('--head') || 'HEAD';
  if (!full && !base) { err('usage: check-blackbox-expectations.mjs --base <ref> [--head <ref>] | --full [--ref <sha>] [--write-baseline]'); return 2; }
  try {
    const read = makeReader({ cwd, ref: ref || (!full && head !== 'HEAD' ? head : null) });
    const cfgText = read(CONFIG_PATH);
    const cfg = normalizeConfig(cfgText ? parse(cfgText, CONFIG_PATH) : {});
    if (!full) {
      const changed = git(['diff', '--name-only', `${base}...${head}`], cwd).split('\n').map((f) => f.trim()).filter(Boolean);
      const watched = changed.filter((f) => isTrigger(f, cfg.triggers) || [EXPECTATIONS_PATH, cfg.matrix, BASELINE_PATH, 'tools/ci/check-blackbox-expectations.mjs'].includes(f));
      if (!watched.length) { out(render(null, 'no relevant change')); return 0; }
    }
    const matrixText = read(cfg.matrix);
    if (!matrixText) { err(`${cfg.matrix} is missing: the expectations have nothing to be checked against (generate it: go test ./internal/blackbox/matrix -run TestMatrixFile -update)`); return 1; }
    const expectText = read(EXPECTATIONS_PATH);
    if (!expectText) { err(`${EXPECTATIONS_PATH} is missing`); return 2; }
    const baselineText = read(BASELINE_PATH);
    let baseBaseline = null;
    if (!full) {
      const r = spawnSync('git', ['show', `${base}:${BASELINE_PATH}`], { cwd, encoding: 'utf8', windowsHide: true });
      if (r.status === 0) baseBaseline = parse(r.stdout, `${BASELINE_PATH} at ${base}`);
    }
    const res = evaluate({
      expect: parse(expectText, EXPECTATIONS_PATH), matrix: parse(matrixText, cfg.matrix),
      baseline: baselineText ? parse(baselineText, BASELINE_PATH) : null, backlogText: read(BACKLOG_PATH) || '', baseBaseline,
    });
    if (argv.includes('--write-baseline')) {
      if (!full) { err('--write-baseline needs --full'); return 2; }
      const other = res.problems.filter((p) => !p.startsWith('door gap '));
      if (other.length) { err(`fix these first, a baseline written over them would hide them:\n  - ${other.join('\n  - ')}`); return 1; }
      const old = baselineText ? parse(baselineText, BASELINE_PATH).doorGaps || [] : null;
      const grown = old ? res.gaps.filter((g) => !old.includes(g)) : [];
      if (grown.length) { err(`the baseline never grows by itself: ${grown.length} new gap(s) (${grown.slice(0, 3).join(', ')}); fix them or add a reason to the row`); return 1; }
      writeFileSync(path.join(cwd, BASELINE_PATH), `${JSON.stringify({ version: 1, doorGaps: res.gaps }, null, 2)}\n`);
      out(`wrote ${BASELINE_PATH}: ${res.gaps.length} known door gap(s)`);
      return 0;
    }
    out(render(res));
    return res.problems.length ? 1 : 0;
  } catch (e) { err(String(e.message || e)); return 2; }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) process.exit(main(process.argv.slice(2)));
