// "Done means reachable" for docs/BACKLOG.md. Run: node tools/ci/check-backlog-reach.mjs [path-to-BACKLOG.md]   (from the repo root)
//
// An item may be ticked [x] only when a person can reach what it built. A newly ticked item tagged UI or backend must say how:
//   Path: Home > More > Blackbox > Check connection      (click path from the home screen; or "CLI: unravis blackbox check", or "MCP: audit_list_sources")
//   Test: web/e2e/blackbox-check.spec.ts                 (an existing test file that follows that path; for a CLI or MCP path, the Go or Node test that calls it)
// An item tagged "backend only" cannot be ticked on its own: it is not done until a UI item reaches it. It may be ticked (with Path: and Test:) in the same edit that ticks the last other part of its Group, when that group has a ticked shipped part that is not itself "backend only" (a prototype alone does not reach it).
// A [prototype], [Docs] or [guard] part is not shipped product: it needs no Path:, also inside a Group.
// Items ticked before this rule came in are listed in tools/ci/backlog-reach-baseline.txt (one id per line) and are not asked again.
// Field format and examples: the header of docs/BACKLOG.md. Release gate for split features: tools/release/check-feature-groups.mjs.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const ITEM = /^(\s*)- \[([ xX~])\] \*{0,2}([A-Z][A-Z0-9]*(?:-[0-9A-Za-z]+)+?)\*{0,2}(?=[\s:.)]|$)(.*)$/;
const FIELD_NAMES = ['Group', 'Path', 'Test', 'Flag', 'Merged'];
const FIELD = new RegExp(`(?:^|[\\s;(])(${FIELD_NAMES.join('|')}):[ \\t]+`, 'g');

/** The text of one item: its line plus the indented continuation lines below it. */
function collectItems(text) {
  const items = [];
  let fenced = false;
  let cur = null;
  text.split(/\r?\n/).forEach((line, i) => {
    if (/^\s*```/.test(line)) { fenced = !fenced; cur = null; return; }
    if (fenced) return;
    const m = ITEM.exec(line);
    if (m) {
      cur = { id: m[3], mark: m[2].toLowerCase(), line: i + 1, indent: m[1].length, body: m[4] };
      items.push(cur);
      return;
    }
    if (cur && /^\s+\S/.test(line) && !/^\s*#/.test(line)) cur.body += ' ' + line.trim();
    else cur = null;
  });
  return items;
}

/** The tag words of an item: the first [bracket] after the id, split on commas, lower case. "deferred: ..." keeps only the word before the colon. */
export function tagsOf(body) {
  const m = /^\s*\[([^\]]*)\]/.exec(body);
  if (!m) return [];
  // Everything after the first ":" is free text ("deferred: needs approval, then more"), not more tags.
  const colon = m[1].indexOf(':');
  const tagText = colon >= 0 ? m[1].slice(0, colon) : m[1];
  return tagText.split(',').map((t) => t.trim().toLowerCase()).filter(Boolean);
}

/** Tags of a part that is not shipped product: a prototype, a document, a guard (check, test or process). Such a part needs no Path: when ticked, and does not make a group "partly merged". */
export const NON_SHIPPED_TAGS = ['prototype', 'docs', 'doc', 'guard'];
export function isNonShipped(tags) {
  return tags.some((t) => NON_SHIPPED_TAGS.includes(t)) && !tags.includes('backend only') && !tags.includes('ui') && !tags.includes('backend');
}

/** The "Name: value" fields of an item. A value ends at ";" or at the end of the line; a trailing "(done ...)" and a final "." are dropped. */
export function fieldsOf(body) {
  const out = {};
  const hits = [];
  let m;
  FIELD.lastIndex = 0;
  while ((m = FIELD.exec(body))) hits.push({ name: m[1], start: m.index + m[0].length });
  for (const h of hits) {
    if (out[h.name] !== undefined) continue;
    let rest = body.slice(h.start);
    const semi = rest.indexOf(';');
    if (semi >= 0) rest = rest.slice(0, semi);
    rest = rest.replace(/\s*\((?:done|live-verified|demo-only)[^)]*\).*$/, '').trim().replace(/[.\s]+$/, '');
    // A value may be wrapped in backticks.
    out[h.name] = rest.replace(/^`([^`]*)`$/, '$1').trim();
  }
  return out;
}

/** A click path starts at the home screen; a CLI or MCP path names the command or tool. */
export function validPath(value) {
  const v = String(value || '').trim();
  if (/^home\s*>\s*\S/i.test(v)) return true;
  if (/^(cli|mcp):\s*\S/i.test(v)) return true;
  return false;
}

/** Test files named in a Test: value (separated by commas or spaces; backticks allowed). */
export function testFilesOf(value) {
  return String(value || '').split(/[\s,]+/).map((s) => s.replace(/^`|`$/g, '').replace(/#.*$/, '').trim()).filter(Boolean);
}

/**
 * Pure check. opts.baselineIds: Set of ids ticked before the rule. opts.fileExists(relPath): boolean.
 * Returns [{id, line, problem}] for every newly ticked item that is not reachable or not proven.
 */
export function checkBacklogReach(text, opts = {}) {
  const baseline = opts.baselineIds || new Set();
  const fileExists = opts.fileExists || (() => true);
  const problems = [];
  const items = collectItems(text);
  // The other live parts of each Group: a "backend only" item may be ticked once every one of them is ticked (the UI that reaches it is done).
  const groups = new Map();
  for (const it of items) {
    const g = fieldsOf(it.body).Group;
    if (g === undefined) continue;
    if (!groups.has(g.trim())) groups.set(g.trim(), []);
    groups.get(g.trim()).push(it);
  }
  for (const it of items) {
    if (it.mark !== 'x') continue;
    if (baseline.has(it.id)) continue;
    const tags = tagsOf(it.body);
    const f = fieldsOf(it.body);
    const backendOnly = tags.includes('backend only');
    if (backendOnly) {
      const others = f.Group === undefined ? [] : (groups.get(f.Group.trim()) || []).filter((o) => o !== it && o.mark !== '~');
      // Every other live part is ticked AND at least one of them is shipped UI or feature work that is not itself "backend only" (a prototype or a document is not what reaches it).
      const reaching = others.some((o) => { const ot = tagsOf(o.body); return o.mark === 'x' && !isNonShipped(ot) && !ot.includes('backend only'); });
      if (!reaching || others.some((o) => o.mark !== 'x')) {
        problems.push({ id: it.id, line: it.line, problem: 'is tagged "backend only", so it cannot be ticked on its own. Leave it open until the UI item that reaches it is done. When every other part of its Group is ticked, and at least one of them is the shipped UI (not a prototype or a document), tick it in the same edit with a Path: and a Test: (the tag may stay)' });
        continue;
      }
    }
    // A prototype, a document or a guard is not shipped product: it needs no Path:, whatever Group it belongs to.
    const needs = !isNonShipped(tags) && (tags.includes('ui') || tags.includes('backend') || backendOnly || f.Group !== undefined);
    if (!needs) continue;
    if (!f.Path) { problems.push({ id: it.id, line: it.line, problem: 'is ticked but has no "Path:" (home > ... click path, or CLI: / MCP: path). Done means reachable' }); continue; }
    if (!validPath(f.Path)) { problems.push({ id: it.id, line: it.line, problem: `has Path "${f.Path}": write "Home > ... " (clicks from the home screen), "CLI: <command>" or "MCP: <tool>"` }); continue; }
    if (!f.Test) { problems.push({ id: it.id, line: it.line, problem: 'is ticked but has no "Test:" naming the spec that starts at home and follows the Path' }); continue; }
    const files = testFilesOf(f.Test);
    const missing = files.filter((p) => !fileExists(p));
    if (!files.length || missing.length) problems.push({ id: it.id, line: it.line, problem: `names Test "${f.Test}" but ${missing.length ? missing.join(', ') + ' does not exist' : 'no file'}` });
  }
  return problems;
}

/** Ids that are ticked right now: what to write into the baseline file the first time. */
export function tickedIds(text) {
  return collectItems(text).filter((i) => i.mark === 'x').map((i) => i.id);
}

export function loadBaseline(file) {
  try {
    return new Set(fs.readFileSync(file, 'utf8').split(/\r?\n/).map((s) => s.replace(/#.*$/, '').trim()).filter(Boolean));
  } catch { return new Set(); }
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const here = path.dirname(fileURLToPath(import.meta.url));
  const root = path.resolve(here, '..', '..');
  const args = process.argv.slice(2);
  if (args[0] === '--write-baseline') {
    const file = path.join(here, 'backlog-reach-baseline.txt');
    const ids = tickedIds(fs.readFileSync(path.join(root, 'docs', 'BACKLOG.md'), 'utf8'));
    fs.writeFileSync(file, '# Ticked before "done means reachable" (docs/BACKLOG.md header). Not asked for Path: and Test:. Do not add ids here to dodge the rule.\n' + ids.join('\n') + '\n');
    console.log(`wrote ${ids.length} ids to ${file}`);
    process.exit(0);
  }
  const file = args[0] || path.join(root, 'docs', 'BACKLOG.md');
  const problems = checkBacklogReach(fs.readFileSync(file, 'utf8'), {
    baselineIds: loadBaseline(path.join(here, 'backlog-reach-baseline.txt')),
    fileExists: (p) => fs.existsSync(path.join(root, p)),
  });
  if (problems.length) {
    for (const p of problems) console.error(`${file}:${p.line}: ${p.id} ${p.problem}`);
    console.error('Done means reachable from the home screen by clicks (or by a CLI or MCP call), proven by a test that starts there. See the header of docs/BACKLOG.md.');
    process.exit(1);
  }
  console.log(`backlog reach ok: every newly ticked UI or backend item in ${file} has a Path and a Test`);
}
